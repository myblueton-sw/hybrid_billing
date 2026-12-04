package server

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type fxStatus struct {
	Format       string   `json:"format"`
	State        string   `json:"state"`
	Bytes        int64    `json:"bytes"`
	JournalMiB   int      `json:"journal_mib"`
	ReserveMiB   int      `json:"journal_reserve_mib"`
	DroppedBytes int64    `json:"torn_bytes_dropped"`
	Quanta       []string `json:"currency_quanta"`
	Offset       int      `json:"offset_minutes"`
	Workspace    fx.Stats `json:"workspace"`
}

type fxObservationRead struct {
	Revisions []fx.RevisionView     `json:"revisions"`
	Attempts  []fx.FetchAttemptView `json:"attempts"`
}

type fxSnapshotPage struct {
	Snapshots []fx.Listed `json:"snapshots"`
	Next      string      `json:"next"`
}

func (s *Server) fxRead(read func(registry *fx.Registry, workspace string, r *http.Request) (any, error)) http.HandlerFunc {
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
		if s.fx == nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body, err := read(s.fx.registry, answer.Workspace(), r)
		switch {
		case errors.Is(err, fx.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, fx.ErrInvalid), errors.Is(err, fx.ErrLimit):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func fxIntact(read func(registry *fx.Registry, workspace string, r *http.Request) (any, error)) func(*fx.Registry, string, *http.Request) (any, error) {
	return func(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
		if registry.Failed() {
			return nil, fx.ErrJournal
		}
		return read(registry, workspace, r)
	}
}

func (s *Server) fxReadStatus(registry *fx.Registry, workspace string, _ *http.Request) (any, error) {
	state := "ok"
	if registry.Failed() {
		state = "failed_outcome_unknown"
	}
	return fxStatus{Format: FXJournalFormat, State: state, Bytes: s.fx.journal.Size(), JournalMiB: s.cfg.Access.FXJournalMiB, ReserveMiB: s.cfg.Access.FXJournalReserveMiB,
		DroppedBytes: s.fx.dropped, Quanta: registry.Quanta(), Offset: registry.Offset(), Workspace: registry.Stats(workspace)}, nil
}

func (s *Server) fxReadSnapshots(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	query := r.URL.Query()
	limit := s.cfg.Access.FXPage
	if text := query.Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || strconv.Itoa(n) != text || n < 1 {
			return nil, fx.ErrInvalid
		}
		limit = n
	}
	list, err := registry.Snapshots(workspace, query.Get("after"), limit)
	if err != nil {
		return nil, err
	}
	page := fxSnapshotPage{Snapshots: list}
	if len(list) == limit {
		page.Next = list[len(list)-1].ID
	}
	return page, nil
}

func fxReadSnapshot(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	return registry.Snapshot(workspace, r.PathValue("id"))
}

func fxReadPolicy(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	return registry.Policy(workspace, r.PathValue("id"))
}

func fxReadCalendar(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	return registry.Calendar(workspace, r.PathValue("id"))
}

func fxReadObservation(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	query := r.URL.Query()
	key := fx.Key{Source: query.Get("source"), Series: query.Get("series"), Base: query.Get("base"), Quote: query.Get("quote"), Date: query.Get("date")}
	revisions, err := registry.Observation(workspace, key)
	if err != nil && !errors.Is(err, fx.ErrNotFound) {
		return nil, err
	}
	attempts, fetched := registry.Attempts(workspace, key)
	if fetched != nil && !errors.Is(fetched, fx.ErrNotFound) {
		return nil, fetched
	}
	if err != nil && fetched != nil {
		return nil, fx.ErrNotFound
	}
	if revisions == nil {
		revisions = []fx.RevisionView{}
	}
	if attempts == nil {
		attempts = []fx.FetchAttemptView{}
	}
	return fxObservationRead{Revisions: revisions, Attempts: attempts}, nil
}

func (s *Server) fxRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/fx/status", s.fxRead(s.fxReadStatus))
	mux.HandleFunc("GET /api/v1/fx/snapshots", s.fxRead(fxIntact(s.fxReadSnapshots)))
	mux.HandleFunc("GET /api/v1/fx/snapshots/{id}", s.fxRead(fxIntact(fxReadSnapshot)))
	mux.HandleFunc("GET /api/v1/fx/policies/{id}", s.fxRead(fxIntact(fxReadPolicy)))
	mux.HandleFunc("GET /api/v1/fx/calendars/{id}", s.fxRead(fxIntact(fxReadCalendar)))
	mux.HandleFunc("GET /api/v1/fx/observations", s.fxRead(fxIntact(fxReadObservation)))
}

func fxReadPaths() map[string]any {
	text := map[string]any{"type": "string"}
	inPath := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}}
	key := []any{}
	for _, name := range []string{"source", "series", "base", "quote", "date"} {
		key = append(key, map[string]any{"name": name, "in": "query", "required": true, "schema": text})
	}
	page := []any{map[string]any{"name": "after", "in": "query", "schema": text}, map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "x-maximum-setting": "fx_page", "x-default-setting": "fx_page"}}}
	entry := func(id, description string, params []any, found bool) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}
		if found {
			responses["404"] = readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand))
		}
		get := map[string]any{"operationId": id, "x-admission": []string{string(gate.AdministerInstallation)}, "x-workspace": "the session's workspace only; another workspace's item or a missing item is 404 unsupported_command, byte-identical",
			"x-refused-parameters": map[string]any{"workspace": string(commands.InvalidRequest)}, "responses": responses}
		if len(params) > 0 {
			get["parameters"] = params
		}
		return map[string]any{"get": get}
	}
	return map[string]any{
		"/fx/status":         entry("fx.status", "journal format, state (ok or failed_outcome_unknown), bytes, torn bytes dropped at start, currency quanta, offset and the workspace's counts and index links", nil, false),
		"/fx/snapshots":      entry("fx.snapshots", "one page of snapshots ordered by id; next is the last id when the page is full", page, false),
		"/fx/snapshots/{id}": entry("fx.snapshot", "the snapshot with its entries, state, release, withdrawal, mark and changed needs", inPath, true),
		"/fx/policies/{id}":  entry("fx.policy", "the policy with its versions, digests, approvals and withdrawals", inPath, true),
		"/fx/calendars/{id}": entry("fx.calendar", "the calendar with its revisions and approvals", inPath, true),
		"/fx/observations":   entry("fx.observation", "the revisions and fetch attempts of one key", key, true),
	}
}
