package server

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type formulaSetItem struct {
	Set       string `json:"set"`
	Active    int    `json:"active_revision"`
	Digest    string `json:"active_digest"`
	Epoch     int    `json:"epoch"`
	Revisions int    `json:"revisions"`
}

type formulaSetsPage struct {
	Sets []formulaSetItem `json:"sets"`
	Next string           `json:"next"`
}

type formulaRevisionItem struct {
	Revision int    `json:"revision"`
	State    string `json:"state"`
}

type formulaSetRead struct {
	Set       string                `json:"set"`
	Active    int                   `json:"active_revision"`
	Digest    string                `json:"active_digest"`
	Epoch     int                   `json:"epoch"`
	Revisions []formulaRevisionItem `json:"revisions"`
	Next      string                `json:"next"`
}

type formulaApprovalRead struct {
	Request   string    `json:"request"`
	Policy    string    `json:"policy"`
	Requester string    `json:"requester"`
	Approvers []string  `json:"approvers"`
	Subject   string    `json:"subject_digest"`
	Amount    string    `json:"amount"`
	At        time.Time `json:"at"`
}

type formulaRequestRead struct {
	Request   string `json:"request"`
	State     string `json:"state"`
	Policy    int    `json:"policy_revision"`
	Requester string `json:"requester"`
	Amount    string `json:"amount"`
	Currency  string `json:"currency"`
	Digest    string `json:"request_digest"`
}

type formulaImpactSummary struct {
	Manifest     string               `json:"manifest"`
	Epoch        int                  `json:"epoch"`
	Current      bool                 `json:"current"`
	Coverage     string               `json:"coverage"`
	Evaluated    int                  `json:"evaluated"`
	Changed      int                  `json:"changed"`
	WithoutValue int                  `json:"without_value"`
	Failed       int                  `json:"failed"`
	Listed       int                  `json:"listed"`
	Currency     string               `json:"currency"`
	Absolute     string               `json:"absolute"`
	Requester    string               `json:"requester"`
	Subject      string               `json:"subject_digest"`
	RecordedBy   string               `json:"recorded_by"`
	At           time.Time            `json:"at"`
	Approval     *formulaApprovalRead `json:"approval"`
	Request      *formulaRequestRead  `json:"approval_request"`
}

type formulaRevisionRead struct {
	Set             string                `json:"set"`
	Revision        int                   `json:"revision"`
	State           string                `json:"state"`
	Digest          string                `json:"digest"`
	Epoch           int                   `json:"epoch"`
	Print           string                `json:"print"`
	Findings        []string              `json:"findings"`
	Author          string                `json:"author"`
	CheckedBy       string                `json:"checked_by"`
	ActivatedBy     string                `json:"activated_by"`
	WithdrawnBy     string                `json:"withdrawn_by"`
	Withdrawal      string                `json:"withdrawal"`
	Profile         string                `json:"profile"`
	ProfileRevision string                `json:"profile_revision"`
	Limits          formula.Limits        `json:"limits"`
	EffectiveFrom   string                `json:"effective_from"`
	Times           map[string]time.Time  `json:"times"`
	Impact          *formulaImpactSummary `json:"impact"`
	History         int                   `json:"replaced_impacts"`
	ViewerRights    map[string]bool       `json:"viewer_rights"`
	MayApprove      bool                  `json:"viewer_may_approve"`
}

type formulaDifferenceRead struct {
	Subject  string `json:"subject"`
	Digest   string `json:"subject_digest"`
	State    string `json:"state"`
	Baseline string `json:"baseline"`
	New      string `json:"new"`
	Delta    string `json:"delta"`
	Label    string `json:"label"`
}

type formulaImpactPage struct {
	Set         string                  `json:"set"`
	Revision    int                     `json:"revision"`
	Digest      string                  `json:"digest"`
	Epoch       int                     `json:"epoch"`
	Differences []formulaDifferenceRead `json:"differences"`
	Next        string                  `json:"next"`
}

type formulaReader func(s *Server, workspace, user string, r *http.Request) (any, error)

func (s *Server) formulaRead(read formulaReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.RLock()
		defer s.domain.RUnlock()
		_, answer, ok := s.admitted(w, r)
		if !ok {
			return
		}
		if r.URL.Query().Has("workspace") {
			failRead(w, commands.InvalidRequest, request, "workspace")
			return
		}
		if s.formula == nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body, err := read(s, answer.Workspace(), answer.User(), r)
		switch {
		case errors.Is(err, formula.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, formula.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func (s *Server) formulaPage(r *http.Request) (int, error) {
	text := r.URL.Query().Get("limit")
	if text == "" {
		return s.cfg.Access.FormulaPage, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || strconv.Itoa(n) != text || n < 1 || n > s.cfg.Access.FormulaPage {
		return 0, formula.ErrInvalid
	}
	return n, nil
}

func formulaAfter(r *http.Request) (int, error) {
	text := r.URL.Query().Get("after")
	if text == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || strconv.Itoa(n) != text || n < 0 {
		return 0, formula.ErrInvalid
	}
	return n, nil
}

func formulaReadSets(s *Server, workspace, _ string, r *http.Request) (any, error) {
	limit, err := s.formulaPage(r)
	if err != nil {
		return nil, err
	}
	list, err := s.formula.registry.Sets(workspace, r.URL.Query().Get("after"), limit)
	if err != nil {
		return nil, err
	}
	page := formulaSetsPage{Sets: []formulaSetItem{}}
	for _, item := range list {
		page.Sets = append(page.Sets, formulaSetItem(item))
	}
	if len(list) == limit {
		page.Next = list[len(list)-1].Set
	}
	return page, nil
}

func formulaReadSet(s *Server, workspace, _ string, r *http.Request) (any, error) {
	limit, err := s.formulaPage(r)
	if err != nil {
		return nil, err
	}
	after, err := formulaAfter(r)
	if err != nil {
		return nil, err
	}
	set := r.PathValue("set")
	active, err := s.formula.registry.Active(workspace, set)
	if err != nil {
		return nil, err
	}
	list, err := s.formula.registry.Revisions(workspace, set, after, limit)
	if err != nil {
		return nil, err
	}
	out := formulaSetRead{Set: set, Active: active.Revision, Digest: active.Digest, Epoch: active.Epoch, Revisions: []formulaRevisionItem{}}
	for _, item := range list {
		out.Revisions = append(out.Revisions, formulaRevisionItem{Revision: item.Number, State: item.State})
	}
	if len(list) == limit {
		out.Next = strconv.Itoa(list[len(list)-1].Number)
	}
	return out, nil
}

func formulaRevisionOf(s *Server, workspace string, r *http.Request) (formula.RevisionView, formula.ActiveView, error) {
	number, err := strconv.Atoi(r.PathValue("revision"))
	if err != nil || strconv.Itoa(number) != r.PathValue("revision") || number < 1 {
		return formula.RevisionView{}, formula.ActiveView{}, formula.ErrInvalid
	}
	view, err := s.formula.registry.Revision(workspace, r.PathValue("set"), number)
	if err != nil {
		return formula.RevisionView{}, formula.ActiveView{}, err
	}
	active, err := s.formula.registry.Active(workspace, r.PathValue("set"))
	return view, active, err
}

func formulaReadRevision(s *Server, workspace, user string, r *http.Request) (any, error) {
	view, active, err := formulaRevisionOf(s, workspace, r)
	if err != nil {
		return nil, err
	}
	content, err := s.formula.registry.Content(workspace, view.Set, view.Number)
	if err != nil {
		return nil, err
	}
	out := formulaRevisionRead{Set: view.Set, Revision: view.Number, State: view.State, Digest: view.Digest, Epoch: active.Epoch, Print: formula.Print(content),
		Findings: []string{}, Author: view.Author, CheckedBy: view.CheckedBy, ActivatedBy: view.ActivatedBy, WithdrawnBy: view.WithdrawnBy, Withdrawal: view.Withdrawal,
		Profile: view.ProfileID, ProfileRevision: view.ProfileRevision, Limits: view.Limits, History: len(view.History), ViewerRights: s.formulaViewerRights(user, s.clock()),
		Times: map[string]time.Time{}}
	for _, finding := range view.Findings {
		out.Findings = append(out.Findings, findingsText([]formula.Finding{finding}, formula.MaxTextBytes))
	}
	if !view.EffectiveFrom.IsZero() {
		out.EffectiveFrom = view.EffectiveFrom.Format(time.DateOnly)
	}
	for name, at := range map[string]time.Time{"drafted": view.DraftedAt, "checked": view.CheckedAt, "activated": view.ActivatedAt, "superseded": view.SupersededAt,
		"withdrawn": view.WithdrawnAt} {
		if !at.IsZero() {
			out.Times[name] = at
		}
	}
	if record := view.Impact; record != nil {
		impact := record.Impact
		out.Impact = &formulaImpactSummary{Manifest: impact.Manifest, Epoch: impact.Epoch, Current: view.Current, Coverage: impact.Coverage, Evaluated: impact.Evaluated,
			Changed: impact.Changed, WithoutValue: impact.WithoutValue, Failed: impact.Failed, Listed: len(impact.Differences), Currency: impact.Currency,
			Absolute: impact.Absolute, Requester: impact.Requester, Subject: record.Subject, RecordedBy: record.RecordedBy, At: record.At}
		if approval := record.Approval; approval != nil {
			out.Impact.Approval = &formulaApprovalRead{Request: approval.Request, Policy: approval.Policy, Requester: approval.Requester,
				Approvers: append([]string{}, approval.Approvers...), Subject: approval.Subject, Amount: approval.Amount, At: approval.At}
		}
		if s.approvals != nil {
			if request, err := s.approvals.RequestOf(workspace, formulaRequestID(record.Subject)); err == nil && request.Subject.Stage == approvals.StageFormula {
				out.Impact.Request = &formulaRequestRead{Request: request.Subject.ID, State: request.State, Policy: request.Policy, Requester: request.Requester,
					Amount: request.Subject.Amount, Currency: request.Subject.Currency, Digest: request.Digest}
				out.MayApprove = s.formulaMayApprove(workspace, user, view, request)
			}
		}
	}
	return out, nil
}

func formulaReadImpact(s *Server, workspace, _ string, r *http.Request) (any, error) {
	limit, err := s.formulaPage(r)
	if err != nil {
		return nil, err
	}
	after, err := formulaAfter(r)
	if err != nil {
		return nil, err
	}
	view, active, err := formulaRevisionOf(s, workspace, r)
	if err != nil {
		return nil, err
	}
	if view.Impact == nil {
		return nil, formula.ErrNotFound
	}
	differences := view.Impact.Impact.Differences
	page := formulaImpactPage{Set: view.Set, Revision: view.Number, Digest: view.Digest, Epoch: active.Epoch, Differences: []formulaDifferenceRead{}}
	end := min(len(differences), after+limit)
	for index := min(after, end); index < end; index++ {
		d := differences[index]
		page.Differences = append(page.Differences, formulaDifferenceRead{Subject: d.Subject, Digest: d.SubjectDigest, State: d.State, Baseline: d.Baseline, New: d.New,
			Delta: d.Delta, Label: "would_differ"})
	}
	if end < len(differences) {
		page.Next = strconv.Itoa(end)
	}
	return page, nil
}

func (s *Server) formulaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/formulas", s.formulaRead(formulaReadSets))
	mux.HandleFunc("GET /api/v1/formulas/{set}", s.formulaRead(formulaReadSet))
	mux.HandleFunc("GET /api/v1/formulas/{set}/revisions/{revision}", s.formulaRead(formulaReadRevision))
	mux.HandleFunc("GET /api/v1/formulas/{set}/revisions/{revision}/impact", s.formulaRead(formulaReadImpact))
}

func formulaReadPaths() map[string]any {
	text := map[string]any{"type": "string"}
	set := map[string]any{"name": "set", "in": "path", "required": true, "schema": text}
	revision := map[string]any{"name": "revision", "in": "path", "required": true, "schema": map[string]any{"type": "integer", "minimum": 1}}
	page := []any{map[string]any{"name": "after", "in": "query", "schema": text},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "x-maximum-setting": "formula_page", "x-default-setting": "formula_page"}}}
	entry := func(id, description string, params []any, found bool) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}
		if found {
			responses["404"] = readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand))
		}
		return map[string]any{"get": map[string]any{"operationId": id, "x-admission": []string{string(gate.AdministerInstallation)},
			"x-workspace":          "the session's workspace only; another workspace's set or a missing set is 404 unsupported_command, byte-identical",
			"x-refused-parameters": map[string]any{"workspace": string(commands.InvalidRequest)}, "parameters": params, "responses": responses}}
	}
	return map[string]any{
		"/formulas": entry("formulas.sets", "one page of formula sets ordered by name, each with its active revision, active digest and epoch; next is the last set when the page is full",
			page, false),
		"/formulas/{set}": entry("formulas.set", "the set's active revision, active digest, epoch and one page of its revisions; after is a revision number",
			append([]any{set}, page...), true),
		"/formulas/{set}/revisions/{revision}": entry("formulas.revision",
			"state, digest, epoch, canonical print, findings, actors, recorded limits and profile, impact summary with its approval and approval request, viewer_rights and viewer_may_approve", []any{set, revision}, true),
		"/formulas/{set}/revisions/{revision}/impact": entry("formulas.impact",
			"one page of the recorded impact's listed differences in manifest order, each labelled would_differ; after is a position; 404 when no impact is recorded",
			append([]any{set, revision}, page...), true),
	}
}
