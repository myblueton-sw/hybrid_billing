package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	claimsPlatform    = "platform"
	claimsExternal    = "external_order"
	claimsUnknown     = "route_unknown"
	claimsNotBillable = "not_billable"
	claimsPending     = "pending_approval"
)

type claimsComponentRead struct {
	claims.Component
	Billing string `json:"billing"`
}

type claimsRevisionRead struct {
	Number      int                   `json:"number"`
	From        string                `json:"from"`
	To          string                `json:"to"`
	EffectiveTo string                `json:"effective_to"`
	Path        string                `json:"path"`
	State       string                `json:"state"`
	Author      string                `json:"author"`
	Approver    string                `json:"approver,omitzero"`
	Digest      string                `json:"digest"`
	WrittenAt   time.Time             `json:"written_at"`
	ApprovedAt  time.Time             `json:"approved_at,omitzero"`
	WithdrawnBy string                `json:"withdrawn_by,omitzero"`
	WithdrawnAt time.Time             `json:"withdrawn_at,omitzero"`
	Components  []claimsComponentRead `json:"components"`
}

type claimsReversalRead struct {
	claims.Reversal
	State       string    `json:"state"`
	Author      string    `json:"author"`
	Approver    string    `json:"approver,omitzero"`
	CancelledBy string    `json:"cancelled_by,omitzero"`
	Digest      string    `json:"digest"`
	WrittenAt   time.Time `json:"written_at"`
	ApprovedAt  time.Time `json:"approved_at,omitzero"`
	CancelledAt time.Time `json:"cancelled_at,omitzero"`
}

type claimsApplicationRead struct {
	Application      claims.Application    `json:"application"`
	State            string                `json:"state"`
	Expiry           time.Time             `json:"expiry,omitzero"`
	ReversedQuantity string                `json:"reversed_quantity"`
	ReversedAmount   string                `json:"reversed_amount"`
	ReservedBy       string                `json:"reserved_by,omitzero"`
	ReservedAt       time.Time             `json:"reserved_at,omitzero"`
	ConfirmedBy      string                `json:"confirmed_by,omitzero"`
	ConfirmedAt      time.Time             `json:"confirmed_at,omitzero"`
	ReleasedBy       string                `json:"released_by,omitzero"`
	ReleasedAt       time.Time             `json:"released_at,omitzero"`
	ReplacedBy       string                `json:"replaced_by,omitzero"`
	ReplacedAt       time.Time             `json:"replaced_at,omitzero"`
	Digest           string                `json:"digest"`
	Reversals        *[]claimsReversalRead `json:"reversals,omitempty"`
}

type claimsRemainingRead struct {
	Application string       `json:"application"`
	Scope       claims.Scope `json:"scope"`
	Quantity    string       `json:"quantity"`
	Amount      string       `json:"amount"`
}

type claimsSourceRead struct {
	Source       string                `json:"source"`
	Quantity     string                `json:"quantity"`
	Amount       string                `json:"amount"`
	Currency     string                `json:"currency"`
	UsedQuantity string                `json:"used_quantity"`
	UsedAmount   string                `json:"used_amount"`
	Remaining    []claimsRemainingRead `json:"remaining"`
}

type claimsHoldRead struct {
	ID           string       `json:"id"`
	Kind         string       `json:"kind"`
	State        string       `json:"state"`
	Scope        claims.Scope `json:"scope"`
	Start        string       `json:"start"`
	End          string       `json:"end"`
	Calculation  string       `json:"calculation,omitzero"`
	Candidate    string       `json:"candidate,omitzero"`
	Applications []string     `json:"applications"`
	Reason       string       `json:"reason,omitzero"`
	Count        int          `json:"count"`
	FirstSeen    time.Time    `json:"first_seen,omitzero"`
	LastSeen     time.Time    `json:"last_seen,omitzero"`
	RecordedBy   string       `json:"recorded_by,omitzero"`
	ResolvedBy   string       `json:"resolved_by,omitzero"`
	ApprovedBy   string       `json:"approved_by,omitzero"`
	ApprovedAt   time.Time    `json:"approved_at,omitzero"`
}

type claimsReadBody struct {
	Schema       int                      `json:"schema"`
	ReadOnly     bool                     `json:"read_only"`
	Contract     string                   `json:"contract,omitzero"`
	Scope        *claims.Scope            `json:"scope,omitempty"`
	Revisions    *[]claimsRevisionRead    `json:"revisions,omitempty"`
	Application  *claimsApplicationRead   `json:"application,omitempty"`
	Applications *[]claimsApplicationRead `json:"applications,omitempty"`
	Source       *claimsSourceRead        `json:"source,omitempty"`
	Holds        *[]claimsHoldRead        `json:"holds,omitempty"`
	Next         string                   `json:"next,omitzero"`
}

const (
	claimsPage  = 100
	claimsAfter = "after"
)

func claimsPaged[T any](r *http.Request, rows []T, key func(T) string, ordered bool) ([]T, string, error) {
	start := 0
	if after := r.URL.Query().Get(claimsAfter); after != "" {
		start = -1
		for index, row := range rows {
			if key(row) == after {
				start = index + 1
				break
			}
			if ordered && key(row) > after {
				start = index
				break
			}
		}
		if ordered && start < 0 {
			start = len(rows)
		}
		if start < 0 {
			return nil, "", claims.ErrInvalid
		}
	}
	rows = rows[start:]
	if len(rows) <= claimsPage {
		return rows, "", nil
	}
	return rows[:claimsPage], key(rows[claimsPage-1]), nil
}

func claimsApplicationKey(row claimsApplicationRead) string { return row.Application.ID }

type claimsReader func(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error)

func claimsBilling(state string, c claims.Component) string {
	switch {
	case state == claimsWithdrawn:
		return claimsWithdrawn
	case state != claimsApproved:
		return claimsPending
	case !c.Billable:
		return claimsNotBillable
	case c.Route == claims.RouteExternal:
		return claimsExternal
	case c.Route == claims.RouteUnknown:
		return claimsUnknown
	}
	return claimsPlatform
}

func claimsRevisionViews(registry *claims.Registry, workspace, contract string) ([]claims.EligibilityView, error) {
	out := []claims.EligibilityView{}
	for number := 1; number <= claimsRevisions; number++ {
		view, err := registry.Eligibility(workspace, contract, number)
		if errors.Is(err, claims.ErrNotFound) {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}

func claimsApplicationOf(view claims.ApplicationView) claimsApplicationRead {
	return claimsApplicationRead{Application: view.Application, State: view.State, Expiry: view.Expiry, ReversedQuantity: view.ReversedQuantity, ReversedAmount: view.ReversedAmount,
		ReservedBy: view.ReservedBy, ReservedAt: view.ReservedAt, ConfirmedBy: view.ConfirmedBy, ConfirmedAt: view.ConfirmedAt, ReleasedBy: view.ReleasedBy, ReleasedAt: view.ReleasedAt,
		ReplacedBy: view.ReplacedBy, ReplacedAt: view.ReplacedAt, Digest: view.Digest}
}

func claimsContractRead(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error) {
	contract := r.PathValue("id")
	views, err := claimsRevisionViews(registry, workspace, contract)
	if err != nil {
		return claimsReadBody{}, err
	}
	if len(views) == 0 {
		return claimsReadBody{}, claims.ErrNotFound
	}
	revisions := []claimsRevisionRead{}
	for _, v := range views {
		state := claims.StatePending
		switch {
		case v.WithdrawnBy != "":
			state = claimsWithdrawn
		case v.Approver != "":
			state = claimsApproved
		}
		components := []claimsComponentRead{}
		for _, c := range v.Revision.Components {
			components = append(components, claimsComponentRead{Component: c, Billing: claimsBilling(state, c)})
		}
		revisions = append(revisions, claimsRevisionRead{Number: v.Number, From: v.Revision.From, To: v.Revision.To, EffectiveTo: v.EffectiveTo, Path: v.Revision.Path, State: state,
			Author: v.Author, Approver: v.Approver, Digest: v.Digest, WrittenAt: v.WrittenAt, ApprovedAt: v.ApprovedAt, WithdrawnBy: v.WithdrawnBy, WithdrawnAt: v.WithdrawnAt, Components: components})
	}
	return claimsReadBody{Schema: 1, ReadOnly: true, Contract: contract, Revisions: &revisions}, nil
}

func claimsApplicationDetail(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error) {
	id := r.PathValue("id")
	view, err := registry.Application(workspace, id)
	if err != nil {
		return claimsReadBody{}, err
	}
	reversals, err := registry.Reversals(workspace, id)
	if err != nil {
		return claimsReadBody{}, err
	}
	out := claimsApplicationOf(view)
	rows := []claimsReversalRead{}
	for _, v := range reversals {
		rows = append(rows, claimsReversalRead{Reversal: v.Reversal, State: v.State, Author: v.Author, Approver: v.Approver, CancelledBy: v.CancelledBy, Digest: v.Digest,
			WrittenAt: v.WrittenAt, ApprovedAt: v.ApprovedAt, CancelledAt: v.CancelledAt})
	}
	out.Reversals = &rows
	return claimsReadBody{Schema: 1, ReadOnly: true, Application: &out}, nil
}

func claimsCoverageRead(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error) {
	query := r.URL.Query()
	scope := claims.Scope{Contract: query.Get("contract"), Component: query.Get("component"), Instance: query.Get("instance")}
	views, err := registry.Coverage(workspace, scope)
	if err != nil {
		return claimsReadBody{}, err
	}
	rows := []claimsApplicationRead{}
	for _, v := range views {
		rows = append(rows, claimsApplicationOf(v))
	}
	rows, next, err := claimsPaged(r, rows, claimsApplicationKey, false)
	if err != nil {
		return claimsReadBody{}, err
	}
	return claimsReadBody{Schema: 1, ReadOnly: true, Scope: &scope, Applications: &rows, Next: next}, nil
}

func claimsSourceDetail(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error) {
	view, err := registry.Source(workspace, r.PathValue("id"))
	if err != nil {
		return claimsReadBody{}, err
	}
	out := claimsSourceRead{Source: view.Source, Quantity: view.Quantity, Amount: view.Amount, Currency: view.Currency, UsedQuantity: view.UsedQuantity, UsedAmount: view.UsedAmount,
		Remaining: []claimsRemainingRead{}}
	for _, row := range view.Remaining {
		out.Remaining = append(out.Remaining, claimsRemainingRead{Application: row.Application, Scope: row.Scope, Quantity: row.Quantity, Amount: row.Amount})
	}
	return claimsReadBody{Schema: 1, ReadOnly: true, Source: &out}, nil
}

func claimsHoldsRead(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error) {
	contract := r.URL.Query().Get("contract")
	views, err := registry.Holds(workspace, contract)
	if err != nil {
		return claimsReadBody{}, err
	}
	rows := []claimsHoldRead{}
	for _, v := range views {
		applications := v.Applications
		if applications == nil {
			applications = []string{}
		}
		rows = append(rows, claimsHoldRead{ID: v.ID, Kind: v.Kind, State: v.State, Scope: v.Scope, Start: v.Start, End: v.End, Calculation: v.Calculation, Candidate: v.Candidate,
			Applications: applications, Reason: v.Reason, Count: v.Count, FirstSeen: v.FirstSeen, LastSeen: v.LastSeen, RecordedBy: v.RecordedBy, ResolvedBy: v.ResolvedBy,
			ApprovedBy: v.ApprovedBy, ApprovedAt: v.ApprovedAt})
	}
	rows, next, err := claimsPaged(r, rows, func(row claimsHoldRead) string { return row.ID }, true)
	if err != nil {
		return claimsReadBody{}, err
	}
	return claimsReadBody{Schema: 1, ReadOnly: true, Contract: contract, Holds: &rows, Next: next}, nil
}

func claimsExternalsRead(registry *claims.Registry, workspace string, r *http.Request) (claimsReadBody, error) {
	contract := r.URL.Query().Get("contract")
	views, err := claimsRevisionViews(registry, workspace, contract)
	if err != nil {
		return claimsReadBody{}, err
	}
	rows := []claimsApplicationRead{}
	seen := map[claims.Scope]bool{}
	for _, v := range views {
		for _, c := range v.Revision.Components {
			if c.Route != claims.RouteExternal {
				continue
			}
			for _, instance := range c.Instances {
				scope := claims.Scope{Contract: contract, Component: c.ID, Instance: instance}
				if seen[scope] {
					continue
				}
				seen[scope] = true
				covered, err := registry.Coverage(workspace, scope)
				if errors.Is(err, claims.ErrNotFound) {
					continue
				}
				if err != nil {
					return claimsReadBody{}, err
				}
				for _, app := range covered {
					if app.Application.Origin == claims.OriginExternal {
						rows = append(rows, claimsApplicationOf(app))
					}
				}
			}
		}
	}
	rows, next, err := claimsPaged(r, rows, claimsApplicationKey, false)
	if err != nil {
		return claimsReadBody{}, err
	}
	return claimsReadBody{Schema: 1, ReadOnly: true, Contract: contract, Applications: &rows, Next: next}, nil
}

func claimsQueryAllowed(r *http.Request, names ...string) bool {
	query := r.URL.Query()
	paged := len(query[claimsAfter])
	if paged > 1 || paged == 1 && (len(names) == 0 || query.Get(claimsAfter) == "") || len(query) != len(names)+paged {
		return false
	}
	for _, name := range names {
		if len(query[name]) != 1 {
			return false
		}
	}
	return true
}

func (s *Server) claimsRead(read claimsReader, names ...string) http.HandlerFunc {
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
		decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: gate.ViewClaims, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
		if !decision.Allowed {
			code := commands.PermissionDenied
			if decision.Code == gate.AuthorityUnavailable {
				code = commands.AuthorityUnavailable
			}
			failCode(w, code, request)
			return
		}
		if !claimsQueryAllowed(r, names...) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.claimsUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body, err := read(s.claims.registry, answer.Workspace(), r)
		switch {
		case errors.Is(err, claims.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, claims.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func (s *Server) claimsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/claims/contracts/{id}", s.claimsRead(claimsContractRead))
	mux.HandleFunc("GET /api/v1/claims/applications/{id}", s.claimsRead(claimsApplicationDetail))
	mux.HandleFunc("GET /api/v1/claims/coverage", s.claimsRead(claimsCoverageRead, "contract", "component", "instance"))
	mux.HandleFunc("GET /api/v1/claims/sources/{id}", s.claimsRead(claimsSourceDetail))
	mux.HandleFunc("GET /api/v1/claims/holds", s.claimsRead(claimsHoldsRead, "contract"))
	mux.HandleFunc("GET /api/v1/claims/externals", s.claimsRead(claimsExternalsRead, "contract"))
}

func claimsReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	param := func(name, in string) map[string]any {
		return map[string]any{"name": name, "in": in, "required": true, "schema": text}
	}
	id := []any{param("id", "path")}
	entry := func(operation, description, query, bounds string, params []any) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the claims journal is absent, has failed or does not restore; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-action": string(gate.ViewClaims), "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query, "x-detail-bounds": bounds,
			"x-scope":   "the session's workspace only; another workspace's record and a missing record answer the same body, which differs only in request_id",
			"responses": responses}}
	}
	none := "all query parameters refused"
	paged := "pages of at most 100 rows; next names the last row of a page that has more, and after=next returns the following page; an after that names no row of the list is 422 invalid_request"
	after := map[string]any{"name": claimsAfter, "in": "query", "required": false, "schema": text}
	return map[string]any{
		"/claims/contracts/{id}": entry("claims.contracts.detail", "every revision of the contract's eligibility in number order: number, from, to, effective_to, path, state (pending or approved), author, approver, digest, "+
			"times and each component with its kind, billable flag, route, reference, instances, rule bindings and billing (platform, external_order, route_unknown, not_billable or pending_approval); 404 when the contract has no revision",
			none, "at most 100 revisions of at most 100 components", id),
		"/claims/applications/{id}": entry("claims.applications.detail", "the application, its state, expiry, reversed quantity and amount, who reserved, confirmed, released or replaced it and when, its digest and every reversal with its state",
			none, "reversals are bounded by the claims_reversals setting", id),
		"/claims/coverage": entry("claims.coverage", "the active applications of one contract, component and instance ordered by start and identifier; 404 when the scope has none",
			"contract, component and instance, each exactly once, and after at most once; any other parameter is 422 invalid_request", paged,
			[]any{param("contract", "query"), param("component", "query"), param("instance", "query"), after}),
		"/claims/sources/{id}": entry("claims.sources.detail", "the source capacity, the used quantity and amount and the remaining claim of each active application on it",
			none, "bounded by the applications on one source", id),
		"/claims/holds": entry("claims.holds", "the route and conflict holds that touch the contract, ordered by identifier; an empty list when there are none, also for a contract of another workspace",
			"contract exactly once and after at most once; any other parameter is 422 invalid_request", "pages of at most 100 rows in identifier order; next names the last row of a page that has more, and after=next returns the holds whose identifier sorts after it, so a hold that has left the list does not break the cursor", []any{param("contract", "query"), after}),
		"/claims/externals": entry("claims.externals", "the active external applications on every external-route component instance of the contract's revisions; an empty list when there are none, also for a contract of another workspace",
			"contract exactly once and after at most once; any other parameter is 422 invalid_request", paged, []any{param("contract", "query"), after}),
	}
}
