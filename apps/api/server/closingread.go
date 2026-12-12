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
	closingReadPage  = 100
	closingReadAfter = "after"
)

var closingReadRights = []gate.Action{gate.OperateClosing, gate.ApproveClosing, gate.AdministerInstallation}

type closingPolicyRead struct {
	CalendarApproval string    `json:"calendar_approval"`
	ChangedBy        string    `json:"changed_by,omitzero"`
	ChangedAt        time.Time `json:"changed_at,omitzero"`
}

type closingCloseRead struct {
	State      string    `json:"state"`
	Proposer   string    `json:"proposer"`
	ProposedAt time.Time `json:"proposed_at"`
	Approver   string    `json:"approver,omitzero"`
	ApprovedAt time.Time `json:"approved_at,omitzero"`
	Digest     string    `json:"digest"`
	Customers  int       `json:"customers"`
}

type closingProgressRead struct {
	Sequence    int       `json:"sequence"`
	Denominator int       `json:"denominator"`
	Targets     int       `json:"targets"`
	Done        int       `json:"done"`
	Waived      int       `json:"waived"`
	Held        int       `json:"held"`
	Open        int       `json:"open"`
	OpenPastDue int       `json:"open_past_due"`
	HeldPastDue int       `json:"held_past_due"`
	DoneLate    int       `json:"done_late"`
	OriginalDue time.Time `json:"original_due"`
	CurrentDue  time.Time `json:"current_due"`
}

type closingStageRead struct {
	Stage    string              `json:"stage"`
	Days     int                 `json:"days"`
	Business bool                `json:"business"`
	Basis    string              `json:"basis"`
	Progress closingProgressRead `json:"progress"`
}

type closingEventRead struct {
	Kind              string    `json:"kind"`
	Actor             string    `json:"actor"`
	At                time.Time `json:"at"`
	Reason            string    `json:"reason,omitzero"`
	EvidenceKind      string    `json:"evidence_kind,omitzero"`
	EvidenceReference string    `json:"evidence_reference,omitzero"`
}

type closingWaiverRead struct {
	Reason   string `json:"reason"`
	Evidence string `json:"evidence"`
}

type closingItemRead struct {
	Contract  string             `json:"contract"`
	Stage     string             `json:"stage"`
	State     string             `json:"state"`
	Waiver    *closingWaiverRead `json:"waiver"`
	Events    int                `json:"events"`
	LastEvent closingEventRead   `json:"last_event"`
}

type closingCycleRead struct {
	ID               string             `json:"id"`
	Period           string             `json:"period"`
	Calendar         string             `json:"calendar"`
	CalendarRevision int                `json:"calendar_revision"`
	Opener           string             `json:"opener"`
	OpenedAt         time.Time          `json:"opened_at"`
	Sequence         int                `json:"sequence"`
	Targets          int                `json:"targets"`
	Close            *closingCloseRead  `json:"close"`
	Stages           []closingStageRead `json:"stages,omitempty"`
	Items            *[]closingItemRead `json:"items,omitempty"`
}

type closingReadBody struct {
	Schema   int                 `json:"schema"`
	ReadOnly bool                `json:"read_only"`
	Policy   closingPolicyRead   `json:"policy"`
	Cycles   *[]closingCycleRead `json:"cycles,omitempty"`
	Cycle    *closingCycleRead   `json:"cycle,omitempty"`
	Next     string              `json:"next,omitzero"`
}

func (s *Server) closingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/closing/cycles", s.closingRead(closingCyclesRead))
	mux.HandleFunc("GET /api/v1/closing/cycles/{id}", s.closingRead(closingCycleDetail))
}

type closingReader func(h *closingHost, workspace string, now time.Time, r *http.Request) (closingReadBody, error)

func closingPage(r *http.Request, keys []string) (int, int, string, error) {
	start := 0
	if after := r.URL.Query().Get(closingReadAfter); after != "" {
		start = sort.SearchStrings(keys, after)
		if start == len(keys) || keys[start] != after {
			return 0, 0, "", closing.ErrInvalid
		}
		start++
	}
	end := min(start+closingReadPage, len(keys))
	next := ""
	if end < len(keys) {
		next = keys[end-1]
	}
	return start, end, next, nil
}

func closingQueryAllowed(r *http.Request) bool {
	query := r.URL.Query()
	for name, values := range query {
		if name != closingReadAfter || len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

func closingPolicyOf(h *closingHost, workspace string) closingPolicyRead {
	p := h.policy(workspace)
	return closingPolicyRead{CalendarApproval: p.Value, ChangedBy: p.Actor, ChangedAt: p.At}
}

func closingCloseOf(h *closingHost, workspace, cycle string) *closingCloseRead {
	c := h.close(workspace, cycle)
	if c == nil {
		return nil
	}
	return &closingCloseRead{State: c.State, Proposer: c.Proposer, ProposedAt: c.Proposed, Approver: c.Approver, ApprovedAt: c.Approved, Digest: c.Digest, Customers: len(c.Customers)}
}

func closingCycleOf(h *closingHost, workspace string, v closing.CycleView) closingCycleRead {
	return closingCycleRead{ID: v.Cycle.ID, Period: v.Cycle.Period, Calendar: v.Cycle.Calendar, CalendarRevision: v.Cycle.Revision, Opener: v.Opener, OpenedAt: v.Opened,
		Sequence: v.Sequence, Targets: len(v.Targets), Close: closingCloseOf(h, workspace, v.Cycle.ID)}
}

func closingCyclesRead(h *closingHost, workspace string, _ time.Time, r *http.Request) (closingReadBody, error) {
	ids, err := h.registry.Cycles(workspace)
	if err != nil {
		return closingReadBody{}, err
	}
	sort.Strings(ids)
	start, end, next, err := closingPage(r, ids)
	if err != nil {
		return closingReadBody{}, err
	}
	rows := []closingCycleRead{}
	for _, id := range ids[start:end] {
		v, err := h.registry.CycleOf(workspace, id)
		if err != nil {
			return closingReadBody{}, err
		}
		rows = append(rows, closingCycleOf(h, workspace, v))
	}
	return closingReadBody{Schema: 1, ReadOnly: true, Policy: closingPolicyOf(h, workspace), Cycles: &rows, Next: next}, nil
}

func closingItemOf(v closing.ItemView) closingItemRead {
	out := closingItemRead{Contract: v.Target, Stage: v.Stage, State: v.State, Events: len(v.History)}
	if v.Waiver != nil {
		out.Waiver = &closingWaiverRead{Reason: v.Waiver.Reason, Evidence: v.Waiver.Evidence}
	}
	if n := len(v.History); n > 0 {
		e := v.History[n-1]
		out.LastEvent = closingEventRead{Kind: e.Kind, Actor: e.Actor, At: e.At, Reason: e.Reason, EvidenceKind: e.Evidence.Kind, EvidenceReference: e.Evidence.Reference}
	}
	return out
}

func closingCycleDetail(h *closingHost, workspace string, now time.Time, r *http.Request) (closingReadBody, error) {
	id := r.PathValue("id")
	if !closingID(id) {
		return closingReadBody{}, closing.ErrNotFound
	}
	v, err := h.registry.CycleOf(workspace, id)
	if err != nil {
		return closingReadBody{}, err
	}
	out := closingCycleOf(h, workspace, v)
	out.Stages = []closingStageRead{}
	for _, st := range v.Stages {
		p, err := h.registry.Progress(workspace, id, st.Spec.Stage, closing.AsOf{At: now})
		if err != nil {
			return closingReadBody{}, err
		}
		out.Stages = append(out.Stages, closingStageRead{Stage: st.Spec.Stage, Days: st.Spec.Rule.Days, Business: st.Spec.Rule.Business, Basis: st.Spec.Basis,
			Progress: closingProgressRead{Sequence: p.Sequence, Denominator: p.Denominator, Targets: p.Targets, Done: p.Done, Waived: p.Waived, Held: p.Held, Open: p.Open,
				OpenPastDue: p.OpenPastDue, HeldPastDue: p.HeldPastDue, DoneLate: p.DoneLate, OriginalDue: p.OriginalDue, CurrentDue: p.CurrentDue}})
	}
	targets := append([]string(nil), v.Targets...)
	sort.Strings(targets)
	start, end, next, err := closingPage(r, targets)
	if err != nil {
		return closingReadBody{}, err
	}
	items := []closingItemRead{}
	for _, target := range targets[start:end] {
		for _, st := range v.Stages {
			item, err := h.registry.Item(workspace, id, target, st.Spec.Stage, now)
			if err != nil {
				return closingReadBody{}, err
			}
			items = append(items, closingItemOf(item))
		}
	}
	out.Items = &items
	return closingReadBody{Schema: 1, ReadOnly: true, Policy: closingPolicyOf(h, workspace), Cycle: &out, Next: next}, nil
}

func (s *Server) closingRead(read closingReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.RLock()
		defer s.domain.RUnlock()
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
		if !closingQueryAllowed(r) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.closingUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body, err := read(s.closing, answer.Workspace(), s.clock().UTC().Round(0), r)
		switch {
		case errors.Is(err, closing.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, closing.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func (s *Server) closingReadAllowed(answer gate.Answer) commands.Code {
	code := commands.PermissionDenied
	for _, action := range closingReadRights {
		decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: action, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
		if decision.Allowed {
			return ""
		}
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
	}
	return code
}

func closingReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	after := map[string]any{"name": closingReadAfter, "in": "query", "required": false, "schema": text}
	rights := []string{}
	for _, right := range closingReadRights {
		rights = append(rights, string(right))
	}
	entry := func(operation, description, bounds string, params []any) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the closing journal is absent, has failed or does not restore; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": "after at most once and not empty; any other parameter is 422 invalid_request", "x-detail-bounds": bounds,
			"x-scope":   "the session's workspace only; another workspace's cycle and a missing cycle answer the same 404 body, which differs only in request_id",
			"x-policy":  "policy is the workspace's calendar approval policy: calendar_approval on (a second person approves a calendar) or off (the proposer may approve alone), with changed_by and changed_at of the last closing.approval_policy_set; both are absent while the default on has never been changed",
			"x-close":   "close is null without a close record, else state pending or closed, proposer, proposed_at, approver and approved_at once closed, digest of the close snapshot that bill_run.close_approve must name, and the number of customers in the snapshot",
			"responses": responses}}
	}
	return map[string]any{
		"/closing/cycles": entry("closing.cycles", "the workspace's bill-run cycles in identifier order, each with period, calendar, calendar_revision, opener, opened_at, sequence, the number of targets and close; and policy",
			"pages of at most 100 cycles; next names the last cycle of a page that has more, and after=next returns the following page; an after that names no cycle is 422 invalid_request; at most 1200 cycles per installation",
			[]any{after}),
		"/closing/cycles/{id}": entry("closing.cycles.detail", "the cycle with close and policy, every stage with days, business, basis and progress (the module's progress view: sequence, denominator, targets, done, waived, held, open, open_past_due, held_past_due, done_late, original_due, current_due, past due measured at the read), "+
			"and items: one row per target and stage with contract, stage, state (open, done, waived or held), waiver (reason and evidence while a waiver is pending, else null), the number of events and the last event with kind, actor, at, reason and evidence",
			"items are paged by target: at most 100 targets in contract order per page, each with every stage; next names the last target of a page that has more, and after=next returns the following page; an after that names no target is 422 invalid_request",
			[]any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}, after}),
	}
}
