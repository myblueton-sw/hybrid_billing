package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/cloudsetup"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/setupstore"
)

const (
	setupCommand     = "onboarding."
	setupTarget      = "setups"
	setupJournalDir  = "setup"
	setupJournalName = "journal"
	setupJournalMiB  = 64
	setupPageMost    = 100
	setupPageDefault = 50

	setupStartKind  = "setup_start"
	setupAnswerKind = "setup_answer"
	setupExitKind   = "setup_exit"
	setupRetireKind = "setup_retire"
)

var setupReadRights = []gate.Action{gate.AdministerInstallation, gate.ImportSources, gate.DeclareMappings, gate.RunNormalization, gate.RunReconciliation,
	gate.VerifyExtractions, gate.PublishInputs, gate.AdoptMappings}

var errSetupsStopped = errors.New("the setup journal failed and setups are stopped")

type setupHost struct {
	failed  atomic.Bool
	store   *setupstore.Store
	record  func(setupstore.Op) error
	journal *appendjournal.Journal
}

func newSetupHost() (*setupHost, error) {
	store, err := setupstore.Embedded()
	if err != nil {
		return nil, err
	}
	return &setupHost{store: store}, nil
}

func (h *setupHost) commit(op setupstore.Op) error {
	if h.failed.Load() || h.record == nil {
		return errSetupsStopped
	}
	if err := h.record(op); err != nil {
		h.failed.Store(true)
		return errSetupsStopped
	}
	if err := h.store.Apply(op); err != nil {
		h.failed.Store(true)
		return errSetupsStopped
	}
	return nil
}

func (s *Server) openSetupJournal() (bool, error) {
	if s.setups == nil {
		return false, nil
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, setupJournalDir), Name: setupJournalName, MaxBytes: setupJournalMiB * mib})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: setup journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: setup journal: %w", ErrConfig, err)
	}
	for _, entry := range entries {
		var op setupstore.Op
		if entry.Kind != recordOp {
			journal.Close()
			return false, fmt.Errorf("%w: setup journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		if err := strictDecode(entry.Body, &op); err != nil || op.At.IsZero() || op.Workspace != s.Workspace() {
			journal.Close()
			return false, fmt.Errorf("%w: setup journal record %d does not decode", ErrConfig, entry.Seq)
		}
		if err := s.setups.store.Apply(op); err != nil {
			journal.Close()
			return false, fmt.Errorf("%w: setup journal record %d does not replay: %v", ErrConfig, entry.Seq, err)
		}
	}
	s.setups.record = func(op setupstore.Op) error { return journal.Append(recordOp, op) }
	s.setups.journal = journal
	return false, nil
}

func (s *Server) releaseSetupJournal() {
	if s.setups != nil && s.setups.journal != nil {
		s.setups.journal.Close()
		s.setups.journal = nil
		s.setups.record = nil
	}
}

type setupHandler struct {
	s    *Server
	kind string
}

func (h setupHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	host := h.s.setups
	switch {
	case host == nil:
		return commands.Target{}, commands.NotFound
	case host.failed.Load():
		return commands.Target{}, commands.Unavailable
	case h.kind == setupStartKind && target == setupTarget:
		return commands.Target{Revision: h.s.Revision()}, commands.Found
	case h.kind != setupStartKind && host.store.Has(workspace, target):
		return commands.Target{Revision: h.s.Revision(), Key: target}, commands.Found
	}
	return commands.Target{}, commands.NotFound
}

func mapSetup(err error) error {
	var named *setupstore.InvalidError
	switch {
	case errors.As(err, &named):
		return refuse(commands.InvalidRequest, named.Field)
	case errors.Is(err, setupstore.ErrStale):
		return refuse(commands.ApprovalStale)
	case errors.Is(err, setupstore.ErrStage):
		return refuse(commands.InvalidStage)
	case errors.Is(err, setupstore.ErrNotFound):
		return refuse(commands.PermissionDenied)
	case errors.Is(err, setupstore.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h setupHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if ctx.Client != ConsoleClient || s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	store := s.setups.store
	var op setupstore.Op
	var res *cloudsetup.Result
	var err error
	if h.kind == setupStartKind {
		op, err = store.Start(ctx.Workspace, ctx.User, ctx.Fields["cloud"], ctx.Fields["label"], ctx.At)
	} else {
		expected, perr := strconv.ParseUint(ctx.Fields["expected"], 10, 64)
		if perr != nil {
			return commands.Outcome{}, refuse(commands.InvalidRequest, "expected")
		}
		switch h.kind {
		case setupAnswerKind:
			var values map[string]string
			if text, given := ctx.Fields["values"]; given {
				if values, err = setupstore.ParseValues(text); err != nil {
					return commands.Outcome{}, mapSetup(err)
				}
			}
			var walked cloudsetup.Result
			op, walked, err = store.Answer(ctx.Workspace, ctx.Target, ctx.User, expected, ctx.Fields["question"], ctx.Fields["option"], values, ctx.At)
			res = &walked
		case setupExitKind:
			var walked cloudsetup.Result
			op, walked, err = store.Exit(ctx.Workspace, ctx.Target, ctx.User, expected, ctx.Fields["exit"], ctx.At)
			res = &walked
		default:
			op, err = store.Retire(ctx.Workspace, ctx.Target, ctx.User, expected, ctx.At)
		}
	}
	if err != nil {
		return commands.Outcome{}, mapSetup(err)
	}
	if err := s.setups.commit(op); err != nil {
		s.log.Error("onboarding_setup_stopped", "kind", h.kind, "setup", op.Setup)
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	stored, _ := store.Get(ctx.Workspace, op.Setup)
	s.log.Info("onboarding_setup_changed", "kind", h.kind, "setup", op.Setup, "seq", op.Seq, "user", ctx.User)
	fields := map[string]string{"setup": op.Setup, "seq": strconv.FormatUint(op.Seq, 10), "state": stored.State}
	if res != nil {
		fields["evaluation"] = string(res.Canonical())
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: stored.State, Fields: fields}, nil
}

func (s *Server) setupDefinitions() []commands.Definition {
	define := func(kind string, f ...commands.Field) commands.Definition {
		d := commands.Definition{ID: setupCommand + kind, Permission: commands.Permission{Action: gate.AdministerInstallation, Kind: gate.InstallationKind},
			Mutating: true, Fields: f, Handler: setupHandler{s: s, kind: kind}}
		if kind != setupStartKind {
			d.Refusals = []commands.Code{commands.ApprovalStale}
		}
		return d
	}
	expected := commands.Field{Name: "expected", Type: commands.Integer, Required: true}
	return []commands.Definition{
		define(setupStartKind, commands.Field{Name: "cloud", Type: commands.Enum, Required: true, Values: s.setups.store.Clouds()},
			commands.Field{Name: "label", Type: commands.Text, Required: true}),
		define(setupAnswerKind, expected, commands.Field{Name: "question", Type: commands.ID}, commands.Field{Name: "option", Type: commands.ID},
			commands.Field{Name: "values", Type: commands.Text}),
		define(setupExitKind, expected, commands.Field{Name: "exit", Type: commands.Enum, Required: true, Values: []string{setupstore.ExitUseDetected, setupstore.ExitGoBack}}),
		define(setupRetireKind, expected),
	}
}

func (s *Server) registerSetups() error {
	for _, d := range s.setupDefinitions() {
		if err := s.Register(d); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) setupReader(w http.ResponseWriter, r *http.Request, params ...string) (string, bool, bool) {
	request := r.Header.Get("X-Request-Id")
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return "", false, false
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return "", false, false
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return "", false, false
	}
	for name := range r.URL.Query() {
		known := false
		for _, param := range params {
			known = known || param == name
		}
		if !known {
			failCode(w, commands.InvalidRequest, request)
			return "", false, false
		}
	}
	admitted, full, unavailable := false, false, false
	if answer.Role() == identity.Administrator {
		for _, right := range setupReadRights {
			decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
			admitted = admitted || decision.Allowed
			full = full || decision.Allowed && right == gate.AdministerInstallation
			unavailable = unavailable || decision.Code == gate.AuthorityUnavailable
		}
	}
	if !admitted {
		code := commands.PermissionDenied
		if unavailable {
			code = commands.AuthorityUnavailable
		}
		failCode(w, code, request)
		return "", false, false
	}
	if s.setups == nil || s.setups.failed.Load() {
		failCode(w, commands.DependencyUnavailable, request)
		return "", false, false
	}
	return answer.Workspace(), full, true
}

func maskAccount(value string) string {
	if len(value) <= 4 {
		return strings.Repeat("*", len(value))
	}
	return strings.Repeat("*", len(value)-4) + value[len(value)-4:]
}

func listAccount(value string) any {
	if len(value) < 4 {
		return nil
	}
	return "••" + value[len(value)-4:]
}

func setupScope(cloud string, view setupstore.View) any {
	if view.CloudRemoved {
		return nil
	}
	for _, step := range view.Result.Path {
		if step.Question == cloud+".scope" {
			return step.Answer
		}
	}
	return nil
}

func setupNext(view setupstore.View) (any, any) {
	var question, outcome any
	if view.Result.Current != nil {
		question = view.Result.Current.Question
	}
	if view.Result.Next != nil && view.Result.Next.Outcome != "" {
		outcome = view.Result.Next.Outcome
	}
	return question, outcome
}

func (s *Server) readSetups(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, _, ok := s.setupReader(w, r, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, setupPageMost)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if r.URL.Query().Get("limit") == "" {
		limit = setupPageDefault
	}
	store := s.setups.store
	all := store.List(workspace)
	rows := []any{}
	for index := after; index < len(all) && index < after+limit; index++ {
		setup := all[index]
		view := store.Evaluate(setup)
		question, outcome := setupNext(view)
		rows = append(rows, map[string]any{"id": setup.ID, "cloud": setup.Cloud, "label": setup.Label, "state": setup.State, "seq": setup.Seq,
			"created_at": intakeTime(setup.CreatedAt), "created_by": setup.CreatedBy, "question": question, "outcome": outcome, "cloud_removed": view.CloudRemoved,
			"rules_changed": view.RulesChanged, "scope": setupScope(setup.Cloud, view), "account_last4": listAccount(setup.Values[setupstore.AccountID])})
	}
	page := map[string]any{"total": len(all), "after": after, "limit": limit}
	if after+limit < len(all) {
		page["next"] = after + limit
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"revision": s.Revision(), "page": page, "setups": rows})
}

func (s *Server) readSetup(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, full, ok := s.setupReader(w, r)
	if !ok {
		return
	}
	store := s.setups.store
	setup, found := store.Get(workspace, r.PathValue("id"))
	if !found {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	view := store.Evaluate(setup)
	values := map[string]any{}
	for name, value := range setup.Values {
		if !full && name == setupstore.AccountID {
			value = maskAccount(value)
		}
		values[name] = value
	}
	var evaluation any
	if !view.CloudRemoved {
		evaluation = json.RawMessage(view.Result.Canonical())
	}
	question, outcome := setupNext(view)
	writeJSON(w, http.StatusOK, request, map[string]any{"revision": s.Revision(), "id": setup.ID, "cloud": setup.Cloud, "label": setup.Label, "state": setup.State,
		"seq": setup.Seq, "created_at": intakeTime(setup.CreatedAt), "created_by": setup.CreatedBy, "answers": setup.Answers, "values": values, "values_masked": !full,
		"rules_schema": setup.RulesSchema, "rules_digest": setup.RulesDigest, "rules_changed": view.RulesChanged, "cloud_removed": view.CloudRemoved,
		"invalidated": view.Invalidated, "stale_facts": view.StaleFacts, "question": question, "outcome": outcome, "evaluation": evaluation})
}

func setupReadPaths() map[string]any {
	rights := []string{}
	for _, right := range setupReadRights {
		rights = append(rights, string(right))
	}
	read := func(operation, description string, parameters []any) map[string]any {
		return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": rights, "x-role": string(identity.Administrator),
			"parameters": parameters, "x-tenant": "the workspace comes from the session; another workspace's setup answers 404",
			"x-masking": "aws_account_id is returned in full only to holders of administer_installation; other admitted readers see its last four digits; the list field account_last4 is always masked to the last four digits, and scope is the evaluated scope answer or null",
			"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated),
				"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)), "404": readError(commands.UnsupportedCommand),
				"422": readError(commands.InvalidRequest),
				"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
	}
	page := []any{map[string]any{"name": "after", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 0}},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": setupPageMost, "default": setupPageDefault}}}
	path := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}}}
	return map[string]any{
		"/onboarding/setups": read("onboarding_setups.list", "open and retired cloud connection setups of this workspace ordered by ID, with the current question or outcome", page),
		"/onboarding/setups/{id}": read("onboarding_setups.read",
			"one setup with its answers, values and an evaluation computed with the current embedded rules; rules_changed, invalidated, stale_facts and cloud_removed report differences without changing the setup", path),
	}
}
