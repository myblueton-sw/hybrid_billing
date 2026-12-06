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
	Provider     string   `json:"provider"`
	Decisions    string   `json:"owner_decisions"`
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

type fxObservationPage struct {
	Observations []fx.KeyListed `json:"observations"`
	Next         string         `json:"next"`
}

type fxFetchPage struct {
	Fetches []fx.FetchListed `json:"fetches"`
	Next    string           `json:"next"`
}

type fxPolicyPage struct {
	Policies []fx.PolicyListed `json:"policies"`
	Next     string            `json:"next"`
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
		DroppedBytes: s.fx.dropped, Quanta: registry.Quanta(), Offset: registry.Offset(), Provider: s.cfg.Access.FXProvider, Decisions: s.cfg.Access.FXOwnerDecisions, Workspace: registry.Stats(workspace)}, nil
}

func (s *Server) fxLimit(r *http.Request) (string, int, error) {
	query := r.URL.Query()
	limit := s.cfg.Access.FXPage
	if text := query.Get("limit"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || strconv.Itoa(n) != text || n < 1 {
			return "", 0, fx.ErrInvalid
		}
		limit = n
	}
	return query.Get("after"), limit, nil
}

func fxNext[T any](list []T, limit int, cursor func(T) string) string {
	if len(list) == limit {
		return cursor(list[len(list)-1])
	}
	return ""
}

func (s *Server) fxReadSnapshots(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	after, limit, err := s.fxLimit(r)
	if err != nil {
		return nil, err
	}
	list, err := registry.Snapshots(workspace, after, limit)
	if err != nil {
		return nil, err
	}
	return fxSnapshotPage{Snapshots: list, Next: fxNext(list, limit, func(item fx.Listed) string { return item.ID })}, nil
}

func (s *Server) fxReadObservations(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	after, limit, err := s.fxLimit(r)
	if err != nil {
		return nil, err
	}
	list, err := registry.Observations(workspace, after, limit)
	if err != nil {
		return nil, err
	}
	return fxObservationPage{Observations: list, Next: fxNext(list, limit, func(item fx.KeyListed) string { return item.Cursor })}, nil
}

func (s *Server) fxReadFetches(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	after, limit, err := s.fxLimit(r)
	if err != nil {
		return nil, err
	}
	list, err := registry.Fetches(workspace, after, limit)
	if err != nil {
		return nil, err
	}
	return fxFetchPage{Fetches: list, Next: fxNext(list, limit, func(item fx.FetchListed) string { return item.Cursor })}, nil
}

func (s *Server) fxReadPolicies(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	after, limit, err := s.fxLimit(r)
	if err != nil {
		return nil, err
	}
	list, err := registry.Policies(workspace, after, limit)
	if err != nil {
		return nil, err
	}
	return fxPolicyPage{Policies: list, Next: fxNext(list, limit, func(item fx.PolicyListed) string { return item.ID })}, nil
}

func fxReadPolicy(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	return registry.Policy(workspace, r.PathValue("id"))
}

func fxReadCalendar(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	return registry.Calendar(workspace, r.PathValue("id"))
}

func fxReadObservation(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	key := fx.Key{Source: r.PathValue("source"), Series: r.PathValue("series"), Base: r.PathValue("base"), Quote: r.PathValue("quote"), Date: r.PathValue("date")}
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
	mux.HandleFunc("GET /api/v1/fx/snapshots/{id}", s.fxRead(fxIntact(s.fxReadSnapshot)))
	mux.HandleFunc("GET /api/v1/fx/policies", s.fxRead(fxIntact(s.fxReadPolicies)))
	mux.HandleFunc("GET /api/v1/fx/policies/{id}", s.fxRead(fxIntact(fxReadPolicy)))
	mux.HandleFunc("GET /api/v1/fx/calendars/{id}", s.fxRead(fxIntact(fxReadCalendar)))
	mux.HandleFunc("GET /api/v1/fx/observations", s.fxRead(fxIntact(s.fxReadObservations)))
	mux.HandleFunc("GET /api/v1/fx/observations/{source}/{series}/{base}/{quote}/{date}", s.fxRead(fxIntact(fxReadObservation)))
	mux.HandleFunc("GET /api/v1/fx/fetches", s.fxRead(fxIntact(s.fxReadFetches)))
}

func fxReadPaths() map[string]any {
	text := map[string]any{"type": "string"}
	inPath := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}}
	key := []any{}
	for _, name := range []string{"source", "series", "base", "quote", "date"} {
		key = append(key, map[string]any{"name": name, "in": "path", "required": true, "schema": text})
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
		"/fx/snapshots/{id}": entry("fx.snapshot", "the snapshot with its entries, state, release, withdrawal, mark and changed needs; bound_candidates with id, digest and a state label current, awaiting_reapproval or would_differ; would_differ only labels an approved candidate whose snapshot is no longer released with the recorded digests, and no amount difference is computed; recheck, for a recheck_pending snapshot, with its job, task state and the hold recheck_not_running when no live task covers it", inPath, true),
		"/fx/policies":       entry("fx.policies", "one page of policies ordered by id, each with its attributes, version count and latest version; next is the last id when the page is full", page, false),
		"/fx/policies/{id}":  entry("fx.policy", "the policy with its versions, digests, approvals and withdrawals", inPath, true),
		"/fx/calendars/{id}": entry("fx.calendar", "the calendar with its revisions and approvals", inPath, true),
		"/fx/observations":   entry("fx.observations", "one page of observation keys ordered by source, series, base, quote and date, each with its cursor, revision count and latest revision; after and next are a cursor source/series/base/quote/date", page, false),
		"/fx/observations/{source}/{series}/{base}/{quote}/{date}": entry("fx.observation", "the revisions of one key, each with the R22 reference it was recorded and approved against (recorded_against, approved_against: source feed_same_key, approved_earlier_date or none, the reference key, revision, unit and value, bps and lookback_days; null when no bound applied), and the key's fetch attempts", key, true),
		"/fx/fetches": entry("fx.fetches", "one page of fetched keys ordered like observations, each with its cursor, attempt count and latest outcome; after and next are a cursor source/series/base/quote/date", page, false),
	}
}
