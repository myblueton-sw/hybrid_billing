package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"sync/atomic"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/setupstore"
)

const (
	focusConnRegisterKind = "connection_register"
	focusConnCheckKind    = "connection_check"
	focusConnJournalDir   = "focusconn"
	focusConnJournalName  = "journal"
	focusConnJournalMiB   = 64
	focusConnSampleSource = "sample-provider-01"
	focusConnSender       = "AWS Data Exports"
)

var errFocusConnStopped = errors.New("the connection journal failed and connections are stopped")

type FocusSettings struct {
	Secrets   string
	Downloads string
	Source    string
}

func (f FocusSettings) configured() bool {
	return f.Secrets != "" && f.Downloads != "" && f.Source != ""
}

type focusConnHost struct {
	failed  atomic.Bool
	store   *focusconn.Store
	record  func(focusconn.Op) error
	journal *appendjournal.Journal
	wake    chan struct{}
}

func newFocusConnHost() *focusConnHost {
	return &focusConnHost{store: focusconn.New(), wake: make(chan struct{}, 1)}
}

func (h *focusConnHost) commit(op focusconn.Op) error {
	if h.failed.Load() || h.record == nil {
		return errFocusConnStopped
	}
	if err := h.record(op); err != nil {
		h.failed.Store(true)
		return errFocusConnStopped
	}
	if err := h.store.Apply(op); err != nil {
		h.failed.Store(true)
		return errFocusConnStopped
	}
	return nil
}

func (h *focusConnHost) nudge() {
	select {
	case h.wake <- struct{}{}:
	default:
	}
}

func (s *Server) checkFocusDirs() error {
	f := s.cfg.Focus
	if f == (FocusSettings{}) {
		return nil
	}
	if !f.configured() {
		return fmt.Errorf("%w: focus-secrets-dir, focus-downloads-dir and focus-source-dir are given together; the S3 transport is not available to the server until egress approval exists", ErrConfig)
	}
	if err := focusread.CheckDirs(focusread.Dirs{Secrets: f.Secrets, Downloads: f.Downloads, Data: s.cfg.Data, Source: f.Source}); err != nil {
		return fmt.Errorf("%w: %v", ErrConfig, err)
	}
	return nil
}

func (s *Server) openFocusConnJournal() (bool, error) {
	if s.focusConns == nil {
		return false, nil
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, focusConnJournalDir), Name: focusConnJournalName, MaxBytes: focusConnJournalMiB * mib})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: connection journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: connection journal: %w", ErrConfig, err)
	}
	for _, entry := range entries {
		var op focusconn.Op
		if entry.Kind != recordOp {
			journal.Close()
			return false, fmt.Errorf("%w: connection journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		if err := strictDecode(entry.Body, &op); err != nil || op.At.IsZero() || op.Workspace != s.Workspace() {
			journal.Close()
			return false, fmt.Errorf("%w: connection journal record %d does not decode", ErrConfig, entry.Seq)
		}
		if err := s.focusConns.store.Apply(op); err != nil {
			journal.Close()
			return false, fmt.Errorf("%w: connection journal record %d does not replay: %v", ErrConfig, entry.Seq, err)
		}
	}
	s.focusConns.record = func(op focusconn.Op) error { return journal.Append(recordOp, op) }
	s.focusConns.journal = journal
	return false, nil
}

func (s *Server) releaseFocusConnJournal() {
	if s.focusConns != nil && s.focusConns.journal != nil {
		s.focusConns.journal.Close()
		s.focusConns.journal = nil
		s.focusConns.record = nil
	}
}

func (s *Server) registeredConnection(workspace string, uploader intake.Actor, user string) bool {
	if uploader.Kind != intake.Connection || s.focusConns == nil {
		return false
	}
	registrant, found := s.focusConns.store.Registrant(workspace, uploader.ID)
	return found && registrant == user
}

func (s *Server) loggedScope(workspace, scope string) any {
	if s.focusConns != nil && s.focusConns.store.Covers(workspace, scope) {
		return listAccount(scope)
	}
	return scope
}

func (s *Server) focusSourceName() string {
	if s.cfg.Seed == SeedSample {
		return focusConnSampleSource
	}
	return focusread.ProviderAWS
}

type focusConnHandler struct {
	s    *Server
	kind string
}

func (h focusConnHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case s.focusConns == nil || s.setups == nil:
		return commands.Target{}, commands.NotFound
	case s.focusConns.failed.Load() || s.setups.failed.Load():
		return commands.Target{}, commands.Unavailable
	case h.kind == focusConnRegisterKind && s.setups.store.Has(workspace, target):
		return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
	case h.kind == focusConnCheckKind && s.focusConns.store.Has(workspace, target):
		return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
	}
	return commands.Target{}, commands.NotFound
}

func mapFocusConn(err error) error {
	var overlap *focusconn.OverlapError
	switch {
	case errors.As(err, &overlap):
		return refuse(commands.PrerequisiteFailed, "overlap_"+overlap.Reason)
	case errors.Is(err, focusconn.ErrLimit):
		return refuse(commands.PrerequisiteFailed, "connection_limit")
	case errors.Is(err, focusconn.ErrNotFound):
		return refuse(commands.PermissionDenied)
	case errors.Is(err, focusconn.ErrInvalid):
		return refuse(commands.InvalidRequest)
	}
	return refuse(commands.DependencyUnavailable)
}

func (s *Server) registrationRequest(ctx commands.Context) (focusconn.Request, error) {
	expected, err := strconv.ParseUint(ctx.Fields["expected"], 10, 64)
	if err != nil {
		return focusconn.Request{}, refuse(commands.InvalidRequest, "expected")
	}
	setup, found := s.setups.store.Get(ctx.Workspace, ctx.Target)
	switch {
	case !found:
		return focusconn.Request{}, refuse(commands.PermissionDenied)
	case setup.State != setupstore.StateOpen:
		return focusconn.Request{}, refuse(commands.InvalidStage)
	case setup.Seq != expected:
		return focusconn.Request{}, refuse(commands.ApprovalStale)
	case setup.Cloud != focusread.ProviderAWS:
		return focusconn.Request{}, refuse(commands.InvalidStage, "cloud_not_read")
	}
	view := s.setups.store.Evaluate(setup)
	if view.CloudRemoved || view.Result.Next == nil || view.Result.Next.Outcome == "" || !s.setups.store.Recipe(view.Result.Next.Outcome) {
		return focusconn.Request{}, refuse(commands.InvalidStage, "recipe_not_reached")
	}
	account := setup.Values[setupstore.AccountID]
	scope, _ := setupScope(setup.Cloud, view).(string)
	if account == "" {
		return focusconn.Request{}, refuse(commands.PrerequisiteFailed, "account_missing")
	}
	return focusconn.Request{Workspace: ctx.Workspace, Actor: ctx.User, Setup: setup.ID, SetupSeq: setup.Seq, Cloud: setup.Cloud, Label: setup.Label,
		Provider: s.focusSourceName(), Account: account, Scope: scope, SourceVersion: focusExport, Target: focusTarget, At: ctx.At}, nil
}

func (h focusConnHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if ctx.Client != ConsoleClient || s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	store := s.focusConns.store
	var op focusconn.Op
	var err error
	if h.kind == focusConnRegisterKind {
		var req focusconn.Request
		if req, err = s.registrationRequest(ctx); err != nil {
			return commands.Outcome{}, err
		}
		op, err = store.Register(req)
	} else {
		if !s.cfg.Focus.configured() {
			return commands.Outcome{}, refuse(commands.PrerequisiteFailed, "reader_not_configured")
		}
		op, err = store.Resume(ctx.Workspace, ctx.Target, ctx.User, ctx.At)
		if errors.Is(err, focusconn.ErrPending) {
			s.focusConns.nudge()
			view, _ := store.Get(ctx.Workspace, ctx.Target, ctx.At)
			fields := map[string]string{"connection": ctx.Target, "seq": strconv.FormatUint(view.Seq, 10), "state": "requested", "status": view.Status}
			return commands.Outcome{ResultRevision: s.Next(), BusinessState: "requested", Fields: fields}, nil
		}
	}
	if err != nil {
		return commands.Outcome{}, mapFocusConn(err)
	}
	if err := s.focusConns.commit(op); err != nil {
		s.log.Error("focus_connection_stopped", "kind", h.kind, "connection", op.Connection)
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	view, _ := store.Get(ctx.Workspace, op.Connection, ctx.At)
	s.log.Info("focus_connection_changed", "kind", h.kind, "connection", op.Connection, "seq", op.Seq, "user", ctx.User)
	fields := map[string]string{"connection": op.Connection, "seq": strconv.FormatUint(op.Seq, 10), "state": view.Connection.State, "status": view.Status}
	if h.kind == focusConnRegisterKind {
		c := view.Connection
		fields["setup"], fields["grain"], fields["window_start"], fields["domain_count"] = c.Setup, c.Grain, c.WindowStart, strconv.Itoa(len(c.Domains))
		fields["lateness_seconds"], fields["replacement_limit"] = strconv.FormatInt(c.Lateness, 10), strconv.Itoa(c.Replacements)
		fields["credential"] = focusread.CredentialRef(ctx.Workspace, op.Connection)
	} else {
		fields["state"] = "requested"
		s.focusConns.nudge()
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (s *Server) focusConnDefinitions() []commands.Definition {
	define := func(kind string, f ...commands.Field) commands.Definition {
		d := commands.Definition{ID: setupCommand + kind, Permission: commands.Permission{Action: gate.AdministerInstallation, Kind: gate.InstallationKind},
			Mutating: true, Fields: f, Handler: focusConnHandler{s: s, kind: kind}}
		if kind == focusConnRegisterKind {
			d.Refusals = []commands.Code{commands.ApprovalStale}
			d.Reasons = []string{"overlap_" + focusconn.OverlapSameAccount, "overlap_" + focusconn.OverlapOrganization, "connection_limit", "account_missing"}
		} else {
			d.Reasons = []string{"reader_not_configured"}
		}
		return d
	}
	return []commands.Definition{
		define(focusConnRegisterKind, commands.Field{Name: "expected", Type: commands.Integer, Required: true}),
		define(focusConnCheckKind),
	}
}

func (s *Server) registerFocusConns() error {
	for _, d := range s.focusConnDefinitions() {
		if err := s.Register(d); err != nil {
			return err
		}
	}
	return nil
}
