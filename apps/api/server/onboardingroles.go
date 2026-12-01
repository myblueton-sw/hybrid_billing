package server

import (
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

const (
	sourceRoleVersion    = "hb-source-roles-1"
	sourceRoleProjects   = 1000
	sourceRoleWrites     = 100000
	sourceRoleJournalMiB = 64
	sampleConnection     = "conn-sim"
	sampleCollector      = "collector:conn-sim"
	collectReaderMissing = "reader_not_granted"
	guidanceUnknown      = "unknown"
	guidanceSynthetic    = "synthetic_placeholder"
)

var (
	errRoleDenied    = errors.New("the actor may not grant or withdraw source roles here")
	errRoleAssistant = errors.New("a source role is never granted to an assistant")
)

var sourceRoleSettings = []AccessSetting{
	{"role_setup_days", "role-setup-days", "days", 7, 1, 30, func(s *AccessSettings) *int { return &s.RoleSetupDays }},
	{"role_reader_days", "role-reader-days", "days", 365, 1, 3650, func(s *AccessSettings) *int { return &s.RoleReaderDays }},
}

func SourceRoleSettingList() []AccessSetting {
	return append([]AccessSetting(nil), sourceRoleSettings...)
}

type roleClock struct {
	mu     sync.Mutex
	base   func() time.Time
	replay time.Time
}

func (c *roleClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.replay.IsZero() {
		return c.replay
	}
	return c.base()
}

func (c *roleClock) at(moment time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.replay = moment
}

var errRolesStopped = errors.New("the source role journal failed and source roles are stopped")

type sourceRoles struct {
	failed   atomic.Bool
	mu       sync.Mutex
	registry *onboarding.Registry
	clock    *roleClock
	setup    time.Duration
	reader   time.Duration
	record   func(roleOp) error
}

func newSourceRoles(settings AccessSettings, clock func() time.Time) (*sourceRoles, error) {
	setup := time.Duration(settings.RoleSetupDays) * 24 * time.Hour
	shared := &roleClock{base: clock}
	registry, err := onboarding.NewRegistry(onboarding.Limits{Projects: sourceRoleProjects, Writes: sourceRoleWrites, Reserve: 1, MaxValidity: 24 * time.Hour, MaxSetup: setup}, sourceRoleVersion, shared.now)
	if err != nil {
		return nil, err
	}
	return &sourceRoles{registry: registry, clock: shared, setup: setup, reader: time.Duration(settings.RoleReaderDays) * 24 * time.Hour}, nil
}

type roleOp struct {
	Kind       string          `json:"kind"`
	At         time.Time       `json:"at"`
	Workspace  string          `json:"workspace"`
	Connection string          `json:"connection"`
	Provider   string          `json:"provider,omitempty"`
	Role       onboarding.Role `json:"role,omitempty"`
	Holder     string          `json:"holder,omitempty"`
	Expected   uint64          `json:"expected,omitempty"`
	Write      string          `json:"write,omitempty"`
	Duration   time.Duration   `json:"duration,omitempty"`
}

func (r *sourceRoles) apply(op roleOp) error {
	switch op.Kind {
	case "create":
		_, err := r.registry.Create(op.Workspace, op.Connection, op.Provider, onboarding.ExistingAccount, "connection")
		return err
	case "grant":
		condition := onboarding.Condition("")
		if op.Role == onboarding.Setup {
			condition = onboarding.AfterSetupComplete
		}
		result, err := r.registry.GrantRole(op.Workspace, op.Connection, op.Expected, op.Write, op.Role, op.Holder, op.Duration, condition)
		if err == nil && result.Replay {
			return errors.New("a recorded grant repeated")
		}
		return err
	case "withdraw":
		_, err := r.registry.WithdrawRole(op.Workspace, op.Connection, op.Write, op.Role)
		return err
	}
	return errors.New("an unknown source role record")
}

func (r *sourceRoles) commit(op roleOp) error {
	if r.failed.Load() {
		return errRolesStopped
	}
	if err := r.apply(op); err != nil {
		return err
	}
	if r.record == nil {
		return nil
	}
	if err := r.record(op); err != nil {
		r.failed.Store(true)
		return errRolesStopped
	}
	return nil
}

func (r *sourceRoles) grant(workspace, connection, provider string, role onboarding.Role, holder string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := r.clock.now()
	if _, err := r.registry.Readiness(workspace, connection); errors.Is(err, onboarding.ErrNotFound) {
		if err := r.commit(roleOp{Kind: "create", At: at, Workspace: workspace, Connection: connection, Provider: provider}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	view, err := r.registry.Readiness(workspace, connection)
	if err != nil {
		return err
	}
	if role == onboarding.CollectorReader && r.lapsed(view, at) {
		lapsed := roleOp{Kind: "withdraw", At: at, Workspace: workspace, Connection: connection, Role: role, Write: "withdraw-" + strconv.FormatUint(view.Sequence+1, 10)}
		if err := r.commit(lapsed); err != nil {
			return err
		}
		if view, err = r.registry.Readiness(workspace, connection); err != nil {
			return err
		}
	}
	duration := time.Duration(0)
	if role == onboarding.Setup {
		duration = r.setup
	}
	write := "grant-" + strconv.FormatUint(view.Sequence+1, 10)
	return r.commit(roleOp{Kind: "grant", At: at, Workspace: workspace, Connection: connection, Role: role, Holder: holder, Expected: view.Sequence, Write: write, Duration: duration})
}

func (r *sourceRoles) withdraw(workspace, connection string, role onboarding.Role) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	view, err := r.registry.Readiness(workspace, connection)
	if err != nil {
		return err
	}
	write := "withdraw-" + strconv.FormatUint(view.Sequence+1, 10)
	return r.commit(roleOp{Kind: "withdraw", At: r.clock.now(), Workspace: workspace, Connection: connection, Role: role, Write: write})
}

func (r *sourceRoles) lapsed(view onboarding.Readiness, at time.Time) bool {
	for _, role := range view.Roles {
		if role.Role == onboarding.CollectorReader && role.Active && !at.Before(role.At.Add(r.reader)) {
			return true
		}
	}
	return false
}

func (r *sourceRoles) reading(workspace, connection string) bool {
	if r.failed.Load() {
		return false
	}
	view, err := r.registry.Readiness(workspace, connection)
	if err != nil {
		return false
	}
	at := r.clock.now()
	for _, role := range view.Roles {
		if role.Role == onboarding.CollectorReader && role.Active && at.Before(role.At.Add(r.reader)) {
			return true
		}
	}
	return false
}

func (s *Server) grantSourceRole(actor, actorKind, workspace, connection, provider string, role onboarding.Role, holder, holderKind string) error {
	if workspace != s.bootWorkspace || actorKind == actorAssistant || !s.holdsRight(actor, gate.AdministerSourceRoles, s.clock()) {
		return errRoleDenied
	}
	if holderKind == actorAssistant {
		return errRoleAssistant
	}
	return s.roles.grant(workspace, connection, provider, role, holder)
}

func (s *Server) withdrawSourceRole(actor, actorKind, workspace, connection string, role onboarding.Role) error {
	if workspace != s.bootWorkspace || actorKind == actorAssistant || !s.holdsRight(actor, gate.AdministerSourceRoles, s.clock()) {
		return errRoleDenied
	}
	return s.roles.withdraw(workspace, connection, role)
}

func (s *Server) seedSourceRoles() error {
	if s.roles.reading(s.Workspace(), sampleConnection) {
		return nil
	}
	return s.roles.grant(s.Workspace(), sampleConnection, sourcesim.Provider, onboarding.CollectorReader, sampleCollector)
}

type guidanceValue struct {
	State string `json:"state"`
	Value string `json:"value,omitempty"`
	Label string `json:"label,omitempty"`
}

type sourceGuidance struct {
	Provider       string        `json:"provider"`
	StorageCost    guidanceValue `json:"storage_cost"`
	QueryCost      guidanceValue `json:"query_cost"`
	ExpectedPeriod guidanceValue `json:"expected_period"`
}

func guidanceFor(provider string) sourceGuidance {
	unknown := guidanceValue{State: guidanceUnknown}
	out := sourceGuidance{Provider: provider, StorageCost: unknown, QueryCost: unknown, ExpectedPeriod: unknown}
	if provider == sourcesim.Provider {
		label := "Synthetic placeholder, not a provider price or schedule"
		out.StorageCost = guidanceValue{State: guidanceSynthetic, Value: "0 USD per month", Label: label}
		out.QueryCost = guidanceValue{State: guidanceSynthetic, Value: "0 USD per query", Label: label}
		out.ExpectedPeriod = guidanceValue{State: guidanceSynthetic, Value: "first export within 1 day", Label: label}
	}
	return out
}
