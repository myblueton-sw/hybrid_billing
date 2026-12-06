package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

const pricingReadPage = 1000

type pricingRecordSummary struct {
	ID         string    `json:"id"`
	Kind       string    `json:"kind"`
	Family     string    `json:"family"`
	Version    int       `json:"version"`
	State      string    `json:"state"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Digest     string    `json:"digest"`
	ProposedBy string    `json:"proposed_by"`
	ProposedAt time.Time `json:"proposed_at"`
}

type pricingRefRead struct {
	ID      string `json:"id"`
	Version int    `json:"version,omitempty"`
	Digest  string `json:"digest"`
}

type pricingDecisionRead struct {
	Actor  string    `json:"actor"`
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

type pricingScopeRead struct {
	Customer       string `json:"customer"`
	Entity         string `json:"entity"`
	Contract       string `json:"contract"`
	BillingProfile string `json:"billing_profile"`
}

type pricingRuleRead struct {
	ID     string `json:"id"`
	Level  string `json:"level"`
	Type   string `json:"type"`
	Source string `json:"source"`
}

type pricingTargetRead struct {
	ContractRevision uint64 `json:"contract_revision"`
	BillingRevision  uint64 `json:"billing_revision"`
	Currency         string `json:"currency"`
	Path             string `json:"path"`
	Fingerprint      string `json:"fingerprint"`
	Current          string `json:"current"`
}

type pricingLinkRead struct {
	Run            string    `json:"run"`
	Account        string    `json:"account"`
	From           string    `json:"from"`
	To             string    `json:"to"`
	BindingVersion int       `json:"binding_version"`
	BindingDigest  string    `json:"binding_digest"`
	Actor          string    `json:"actor"`
	At             time.Time `json:"at"`
}

type pricingRecordRead struct {
	pricingRecordSummary
	Scope        *pricingScopeRead      `json:"scope,omitempty"`
	Supersedes   *pricingRefRead        `json:"supersedes,omitempty"`
	SupersededBy *pricingRefRead        `json:"superseded_by,omitempty"`
	Template     *pricingRefRead        `json:"template,omitempty"`
	Approval     *pricingDecisionRead   `json:"approval,omitempty"`
	Revocation   *pricingDecisionRead   `json:"revocation,omitempty"`
	Versions     []pricingRecordSummary `json:"versions"`
	Rules        []pricingRuleRead      `json:"rules,omitempty"`
	Target       *pricingTargetRead     `json:"target,omitempty"`
	Mapping      *chargeBindingRequest  `json:"mapping,omitempty"`
	Links        *[]pricingLinkRead     `json:"links,omitempty"`
}

type pricingReadBody struct {
	Schema   int                     `json:"schema"`
	ReadOnly bool                    `json:"read_only"`
	Mode     string                  `json:"mode"`
	Count    int                     `json:"count"`
	Records  *[]pricingRecordSummary `json:"records,omitempty"`
	Record   *pricingRecordRead      `json:"record,omitempty"`
	Next     string                  `json:"next,omitempty"`
}

func pricingKindOf(record pricingpolicy.Record) string {
	if record.Proposal.Kind == "" {
		return pricingpolicy.KindPolicy
	}
	return record.Proposal.Kind
}

func pricingSummaryOf(record pricingpolicy.Record) pricingRecordSummary {
	p := record.Proposal
	to := p.Spec.To
	if !record.Until.IsZero() {
		to = record.Until
	}
	return pricingRecordSummary{ID: p.ID, Kind: pricingKindOf(record), Family: p.Family, Version: p.Number, State: record.State, From: p.Spec.From.UTC().Format(time.DateOnly),
		To: to.UTC().Format(time.DateOnly), Digest: record.Digest, ProposedBy: p.Proposer, ProposedAt: record.ProposedAt}
}

func pricingRefOf(ref *pricingpolicy.Ref) *pricingRefRead {
	if ref == nil {
		return nil
	}
	return &pricingRefRead{ID: ref.ID, Version: ref.Number, Digest: ref.Digest}
}

func pricingDecisionOf(decision *pricingpolicy.Decision) *pricingDecisionRead {
	if decision == nil {
		return nil
	}
	return &pricingDecisionRead{Actor: decision.Actor, Reason: decision.Rationale, At: decision.At}
}

func (s *Server) pricingListRead(kind, workspace string, r *http.Request) (pricingReadBody, error) {
	limit := pricingReadPage
	if text := r.URL.Query().Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || strconv.Itoa(n) != text || n < 1 || n > pricingReadPage {
			return pricingReadBody{}, pricingpolicy.ErrInvalid
		}
		limit = n
	}
	after := r.URL.Query().Get("after")
	if after != "" && !validRequestID(after) {
		return pricingReadBody{}, pricingpolicy.ErrInvalid
	}
	records, err := s.chargeProducer.pricingPolicies.Records(workspace)
	if err != nil {
		return pricingReadBody{}, err
	}
	rows := []pricingRecordSummary{}
	out := pricingReadBody{Schema: 1, ReadOnly: true, Mode: "synthetic"}
	for _, record := range records {
		if pricingKindOf(record) != kind || record.Proposal.ID <= after {
			continue
		}
		if len(rows) == limit {
			out.Next = rows[len(rows)-1].ID
			break
		}
		rows = append(rows, pricingSummaryOf(record))
	}
	out.Count, out.Records = len(rows), &rows
	return out, nil
}

func (s *Server) pricingDetailRead(kind, workspace, id string) (pricingReadBody, error) {
	if !validRequestID(id) {
		return pricingReadBody{}, pricingpolicy.ErrInvalid
	}
	registry := s.chargeProducer.pricingPolicies
	record, err := registry.Record(workspace, id)
	if err == nil && pricingKindOf(record) != kind {
		err = pricingpolicy.ErrNotFound
	}
	if err != nil {
		return pricingReadBody{}, err
	}
	p := record.Proposal
	out := pricingRecordRead{pricingRecordSummary: pricingSummaryOf(record), Supersedes: pricingRefOf(p.Supersedes), SupersededBy: pricingRefOf(record.SupersededBy), Template: pricingRefOf(p.Template),
		Approval: pricingDecisionOf(record.Approval), Revocation: pricingDecisionOf(record.Revocation), Versions: []pricingRecordSummary{}}
	records, err := registry.Records(workspace)
	if err != nil {
		return pricingReadBody{}, err
	}
	for _, other := range records {
		if p.Family != "" && other.Proposal.Family == p.Family && pricingKindOf(other) == kind {
			out.Versions = append(out.Versions, pricingSummaryOf(other))
		}
	}
	if kind != pricingpolicy.KindTemplate {
		scope := p.Spec.Scope
		out.Scope = &pricingScopeRead{Customer: scope.Customer, Entity: scope.Entity, Contract: scope.Contract, BillingProfile: scope.BillingProfile}
	}
	if kind != pricingpolicy.KindBinding {
		out.Rules = []pricingRuleRead{}
		for _, rule := range p.Spec.Policy.Rules {
			out.Rules = append(out.Rules, pricingRuleRead{ID: rule.ID, Level: string(rule.Level), Type: string(rule.Type), Source: rule.Source})
		}
	}
	if kind == pricingpolicy.KindPolicy {
		t := p.Target
		out.Target = &pricingTargetRead{ContractRevision: t.ContractRevision, BillingRevision: t.BillingRevision, Currency: t.Currency, Path: string(t.Path), Fingerprint: t.Fingerprint, Current: "unavailable"}
		if current, err := (candidatePricingTargets{s.chargeProducer}).Current(p.Spec.Scope, p.Spec.From, p.Spec.To); err == nil {
			out.Target.Current = "changed"
			if current == t {
				out.Target.Current = "matched"
			}
		}
	}
	if kind == pricingpolicy.KindBinding && p.Binding != nil {
		mapping := chargeBindingRequestOf(p.Spec, *p.Binding)
		out.Mapping = &mapping
		links, err := registry.Links(workspace)
		if err != nil {
			return pricingReadBody{}, err
		}
		recorded := []pricingLinkRead{}
		for _, link := range links {
			if link.Binding.ID == id {
				recorded = append(recorded, pricingLinkRead{Run: link.Run, Account: link.Account, From: link.From.Format(time.DateOnly), To: link.To.Format(time.DateOnly),
					BindingVersion: link.Binding.Number, BindingDigest: link.Binding.Digest, Actor: link.Actor, At: link.At})
			}
		}
		out.Links = &recorded
	}
	return pricingReadBody{Schema: 1, ReadOnly: true, Mode: "synthetic", Count: 1, Record: &out}, nil
}

func (s *Server) pricingEvidenceReader(w http.ResponseWriter, r *http.Request) (string, bool) {
	request := r.Header.Get("X-Request-Id")
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return "", false
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return "", false
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return "", false
	}
	decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: gate.ViewCost, Kind: pricingauthority.ResourceKind, Fields: []string{pricingauthority.EvidenceField},
		Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
	if !decision.Allowed {
		code := commands.PermissionDenied
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
		failCode(w, code, request)
		return "", false
	}
	return answer.Workspace(), true
}

func (s *Server) pricingRecordsRead(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.RLock()
		defer s.domain.RUnlock()
		workspace, ok := s.pricingEvidenceReader(w, r)
		if !ok {
			return
		}
		query := r.URL.Query()
		id := r.PathValue("id")
		for name := range query {
			if id != "" || name != "after" && name != "limit" || len(query[name]) != 1 {
				failCode(w, commands.InvalidRequest, request)
				return
			}
		}
		if s.pricing == nil || s.chargeProducer == nil || s.chargeProducer.pricingPolicies == nil || !s.pricingUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		var body pricingReadBody
		var err error
		if id == "" {
			body, err = s.pricingListRead(kind, workspace, r)
		} else {
			body, err = s.pricingDetailRead(kind, workspace, id)
		}
		switch {
		case errors.Is(err, pricingpolicy.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, pricingpolicy.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func (s *Server) pricingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/pricing-policies", s.pricingRecordsRead(pricingpolicy.KindPolicy))
	mux.HandleFunc("GET /api/v1/pricing-policies/{id}", s.pricingRecordsRead(pricingpolicy.KindPolicy))
	mux.HandleFunc("GET /api/v1/pricing-templates", s.pricingRecordsRead(pricingpolicy.KindTemplate))
	mux.HandleFunc("GET /api/v1/pricing-templates/{id}", s.pricingRecordsRead(pricingpolicy.KindTemplate))
	mux.HandleFunc("GET /api/v1/charge-bindings", s.pricingRecordsRead(pricingpolicy.KindBinding))
	mux.HandleFunc("GET /api/v1/charge-bindings/{id}", s.pricingRecordsRead(pricingpolicy.KindBinding))
}

func pricingReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	page := []any{map[string]any{"name": "after", "in": "query", "schema": text},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": pricingReadPage}}}
	id := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}}
	entry := func(operation, description string, params []any, detail bool) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the pricing journal is absent or has failed, as for the pricing commands; authority_unavailable"
		query := "after and limit only; any other parameter is 422 invalid_request"
		if detail {
			responses["404"] = readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand))
			query = "all query parameters refused"
		}
		return map[string]any{"get": map[string]any{"operationId": operation, "x-action": string(gate.ViewCost), "x-kind": pricingauthority.ResourceKind, "x-field": pricingauthority.EvidenceField,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query, "x-complete-list-bound": pricingReadPage,
			"x-detail-bounds": "a detail's versions are bounded by the pricing_versions setting; a binding's links grow by one per linked period and are not paged",
			"x-scope":         "the session's workspace only; another workspace's record, a record of another kind and a missing record are 404 unsupported_command, byte-identical",
			"responses":       responses}}
	}
	list := "one page of records of this kind ordered by identifier: id, kind, family, version, state, from, to (the shortened end of a superseded version), digest, proposed_by, proposed_at; next is the last identifier when the page is full"
	return map[string]any{
		"/pricing-policies": entry("pricing.policies.list", list, page, false),
		"/pricing-policies/{id}": entry("pricing.policies.detail", "the summary, scope, lineage (supersedes, superseded_by, template with version and digest), approval and revocation, every version of the family, "+
			"each rule with its level, type and source (template or contract for a composed policy, empty for the policy's own rule) and the recorded target with current matched, changed or unavailable", id, true),
		"/pricing-templates":      entry("pricing.templates.list", list, page, false),
		"/pricing-templates/{id}": entry("pricing.templates.detail", "the summary, lineage, approval and revocation, every version of the family and each rule with its level, type and source", id, true),
		"/charge-bindings":        entry("charge.bindings.list", list, page, false),
		"/charge-bindings/{id}": entry("charge.bindings.detail", "the summary, scope, lineage, approval and revocation, every version of the family, the mapping (provider, source version, mapping revision, accounts, fields, classes, usage, outcome) "+
			"and the links recorded against this version (run, account, period, version, digest, actor, time)", id, true),
	}
}
