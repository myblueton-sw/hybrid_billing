package server

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	explainCandidateMax = 20
	explainLinePage     = 100
	explainWithheld     = "permission"
)

var (
	explainLineMax    = 2000
	explainAccountMax = 200
	explainRunMax     = 10000
)

var (
	errExplainInvalid     = errors.New("the period, customer or cursor is malformed")
	errExplainNotFound    = errors.New("no such customer in the period's bill run")
	errExplainAuthority   = errors.New("the authority cannot decide a viewer right")
	errExplainUnavailable = errors.New("a dependency of the charge explanation cannot be read")
)

type explainTop struct {
	billRunRowRead
	Approval string `json:"approval_state"`
	AsOf     string `json:"as_of"`
}

type explainCandidateRef struct {
	Candidate string `json:"candidate"`
	Account   string `json:"account"`
	Provider  string `json:"provider"`
}

type explainLayer struct {
	ProviderName string   `json:"provider_name,omitempty"`
	Services     []string `json:"services,omitempty"`
	explainCandidateRef
	Currency string           `json:"currency"`
	Held     bool             `json:"has_held_rule"`
	Traces   []candidateTrace `json:"traces"`
	FX       map[string]any   `json:"fx,omitempty"`
}

type explainSourceDigests struct {
	Manifest    uint64 `json:"manifest"`
	Content     string `json:"content_digest"`
	Attribution string `json:"attribution_digest"`
}

type explainEvidence struct {
	explainCandidateRef
	Digest          string                  `json:"digest"`
	Approval        string                  `json:"approval,omitzero"`
	Run             string                  `json:"normalization_run"`
	SourceVersion   string                  `json:"source_version"`
	Target          string                  `json:"target"`
	MappingRevision uint64                  `json:"mapping_revision"`
	Manifest        uint64                  `json:"manifest_reference"`
	Profile         string                  `json:"profile"`
	ProfileRevision string                  `json:"profile_revision"`
	MappingDigest   string                  `json:"mapping_digest"`
	TargetDigest    string                  `json:"target_digest"`
	Source          explainSourceDigests    `json:"source"`
	Input           *candidateRecordedInput `json:"recorded_input"`
	Binding         *candidateRecordedBind  `json:"recorded_binding"`
}

type explainLineCut struct {
	Candidate string `json:"candidate"`
	Listed    int    `json:"listed"`
	Total     int    `json:"total"`
}

type explainBounds struct {
	CandidateMax    int              `json:"candidates_max"`
	LineMax         int              `json:"lines_max_per_candidate"`
	AccountMax      int              `json:"accounts_max"`
	Candidates      int              `json:"candidates"`
	Listed          int              `json:"candidates_listed"`
	Truncated       bool             `json:"truncated"`
	LinesTruncated  []explainLineCut `json:"lines_truncated"`
	AccountsTrimmed bool             `json:"accounts_truncated"`
}

type explainBody struct {
	Schema      int                `json:"schema"`
	ReadOnly    bool               `json:"read_only"`
	AmountBasis string             `json:"amount_basis"`
	CostRule    string             `json:"cost_rule"`
	Period      string             `json:"period"`
	Cycle       string             `json:"cycle"`
	Top         explainTop         `json:"top"`
	Layers      []explainLayer     `json:"layers"`
	Withheld    string             `json:"withheld,omitzero"`
	Lines       *explainLines      `json:"lines,omitempty"`
	Excluded    *[]explainExcluded `json:"excluded,omitempty"`
	Unattached  *[]explainCharge   `json:"unattached_charges,omitempty"`
	NotCharged  []explainAccount   `json:"accounts_not_charged"`
	Evidence    *[]explainEvidence `json:"evidence,omitempty"`
	Bounds      explainBounds      `json:"bounds"`
}

func (s *Server) billRunExplainRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/bill-runs/{period}/customers/{id}", s.billRunExplainRead)
}

func explainAccountOf(ref closingCandidateRef) explainCandidateRef {
	b := ref.view.Envelope.Input.Normalized.Binding
	return explainCandidateRef{Candidate: ref.id, Account: b.Scope, Provider: b.Provider}
}

func explainApproval(row billRunRowRead) string {
	if len(row.Candidates) == 0 {
		return billRunApprovalNone
	}
	approved := true
	for _, c := range row.Candidates {
		if c.ApprovalState == billRunApprovalPending {
			return billRunApprovalPending
		}
		approved = approved && c.ApprovalState == billRunApprovalApproved
	}
	if approved {
		return billRunApprovalApproved
	}
	return billRunApprovalNone
}

func explainOrdered(current []closingCandidateRef) []closingCandidateRef {
	out := append([]closingCandidateRef(nil), current...)
	sort.SliceStable(out, func(a, b int) bool {
		x, y := out[a].view.Envelope.Input.Normalized.Binding, out[b].view.Envelope.Input.Normalized.Binding
		if x.Scope != y.Scope {
			return x.Scope < y.Scope
		}
		if x.Provider != y.Provider {
			return x.Provider < y.Provider
		}
		return out[a].id < out[b].id
	})
	return out
}

func explainSections(ref closingCandidateRef, account explainCandidateRef, approval string) (explainLayer, explainEvidence) {
	detail, result := detailCandidate(ref.view, candidateSummary{}), ref.view.Envelope.Result
	p := detail.Provenance
	layer := explainLayer{explainCandidateRef: account, Currency: result.Currency, Held: !result.NoRuleHeld, Traces: detail.Traces, FX: explainFXFacts(ref.view)}
	evidence := explainEvidence{explainCandidateRef: account, Digest: ref.digest, Approval: approval, Run: p.Run, SourceVersion: p.SourceVersion, Target: p.Target, MappingRevision: p.MappingRevision,
		Manifest: p.Manifest, Profile: p.Profile, ProfileRevision: p.ProfileRevision, MappingDigest: p.MappingDigest, TargetDigest: p.TargetDigest,
		Source: explainSourceDigests{Manifest: p.Source.Manifest, Content: p.Source.Content, Attribution: p.Source.Attribution}, Input: p.InputEligibility, Binding: p.Binding}
	return layer, evidence
}

func (s *Server) billRunExplain(viewer explainViewer, period, target, after string, now time.Time) (explainBody, error) {
	workspace := viewer.workspace
	if !closingPeriodForm.MatchString(period) || !validRequestID(target) {
		return explainBody{}, errExplainNotFound
	}
	cycle, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
	if errors.Is(err, closing.ErrNotFound) {
		return explainBody{}, errExplainNotFound
	}
	if err != nil {
		return explainBody{}, err
	}
	known := false
	for _, t := range cycle.Targets {
		known = known || t == target
	}
	if !known {
		return explainBody{}, errExplainNotFound
	}
	row, _, _, err := s.billRunRow(workspace, cycle, target, now)
	if err != nil {
		return explainBody{}, err
	}
	_, current, stale, err := s.billRunTargetCandidates(workspace, target, period)
	if err != nil {
		return explainBody{}, err
	}
	approvals := map[string]string{}
	for _, c := range row.Candidates {
		approvals[c.ID] = c.Approval
	}
	ordered := explainOrdered(current)
	out := explainBody{Schema: 1, ReadOnly: true, AmountBasis: billRunAmountRule, CostRule: billRunCostRule, Period: period, Cycle: cycle.Cycle.ID,
		Top:    explainTop{billRunRowRead: row, Approval: explainApproval(row), AsOf: stamp(now)},
		Layers: []explainLayer{},
		Bounds: explainBounds{CandidateMax: explainCandidateMax, LineMax: explainLineMax, AccountMax: explainAccountMax, Candidates: len(ordered), LinesTruncated: []explainLineCut{}}}
	listed := ordered[:min(len(ordered), explainCandidateMax)]
	out.Bounds.Listed, out.Bounds.Truncated = len(listed), len(listed) < len(ordered)
	evidence := []explainEvidence{}
	for _, ref := range listed {
		layer, proof := explainSections(ref, explainAccountOf(ref), approvals[ref.id])
		out.Layers, evidence = append(out.Layers, layer), append(evidence, proof)
	}
	seesCost, err := s.explainSeesCost(viewer)
	if err != nil {
		return explainBody{}, err
	}
	if seesCost {
		joined, err := explainJoin(listed, &out.Bounds)
		if err != nil {
			return explainBody{}, err
		}
		lines, err := explainPage(joined, explainFingerprint(workspace, target, period, listed), after)
		if err != nil {
			return explainBody{}, err
		}
		remaining := 4096
		for idx, ref := range listed {
			names := s.chargeProducer.productNames(workspace, ref.view.Envelope.Input, &remaining, &out.Layers[idx])
			for i, item := range lines.Items {
				if item.Candidate == ref.id {
					lines.Items[i].ProductName = names[item.ID]
				}
			}
		}
		out.Lines, out.Excluded, out.Unattached, out.Evidence = &lines, &joined.excluded, &joined.unattached, &evidence
	} else {
		total := 0
		for _, ref := range listed {
			total += min(len(ref.view.Envelope.Input.Lines), explainLineMax)
		}
		if _, err := explainOffset(explainFingerprint(workspace, target, period, listed), after, total); err != nil {
			return explainBody{}, err
		}
		out.Withheld = explainWithheld
	}
	if out.NotCharged, out.Bounds.AccountsTrimmed, err = s.explainNotCharged(viewer, row, period, current, stale); err != nil {
		return explainBody{}, err
	}
	return out, nil
}

func (s *Server) explainSeesCost(viewer explainViewer) (bool, error) {
	decision := s.gate.Decide(viewer.answer, ConsoleClient, gate.Request{Action: gate.ViewCost, Kind: candidateKind, Fields: []string{candidateField}, Resource: gate.Resource{WorkspaceID: viewer.workspace}})
	if decision.Code == gate.AuthorityUnavailable {
		return false, errExplainAuthority
	}
	return decision.Allowed, nil
}

func explainFailure(w http.ResponseWriter, err error, request string) {
	switch {
	case errors.Is(err, errExplainNotFound):
		failCode(w, commands.UnsupportedCommand, request)
	case errors.Is(err, errExplainInvalid):
		failCode(w, commands.InvalidRequest, request)
	case errors.Is(err, errExplainAuthority):
		failCode(w, commands.AuthorityUnavailable, request)
	default:
		failCode(w, commands.DependencyUnavailable, request)
	}
}

func (s *Server) billRunExplainRead(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return
	}
	if code := s.closingReadAllowed(answer); code != "" {
		failCode(w, code, request)
		return
	}
	period, target := r.PathValue("period"), r.PathValue("id")
	if !closingQueryAllowed(r) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if !s.closingUsable() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	body, err := s.billRunExplain(explainViewer{workspace: answer.Workspace(), answer: answer}, period, target, r.URL.Query().Get(closingReadAfter), s.clock().UTC().Round(0))
	if err != nil {
		explainFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, body)
}
