package server

import (
	"errors"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	eventSourcesTarget = "event-sources"
	eventSourceTarget  = "event-source:"

	sourceBindKind    = "event_source_bind"
	sourceApproveKind = "event_source_approve"
	sourceUnbindKind  = "event_source_unbind"
)

var sourceRight = map[string]gate.Action{
	sourceBindKind:    gate.AdministerChannels,
	sourceApproveKind: gate.ApproveChannels,
	sourceUnbindKind:  gate.StopChannels,
}

type sourceHandler struct {
	s    *Server
	kind string
}

func (s *Server) sourceOf(workspace, target string) (events.Binding, bool) {
	source, ok := strings.CutPrefix(target, eventSourceTarget)
	if !ok {
		return events.Binding{}, false
	}
	b, err := s.events.SourceOf(workspace, source)
	return b, err == nil
}

func (h sourceHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	found := target == eventSourcesTarget
	if h.kind != sourceBindKind {
		_, found = s.sourceOf(workspace, target)
	}
	if workspace != s.bootWorkspace || !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func mapSource(err error) error {
	var refusal events.Refusal
	switch {
	case errors.As(err, &refusal) && refusal.Reason == events.ReasonSelfApproval:
		return refuse(commands.SelfApprovalDenied)
	case errors.As(err, &refusal) && (refusal.Reason == events.ReasonAINotAllowed || refusal.Reason == events.ReasonNotHuman):
		return refuse(commands.PermissionDenied)
	case errors.As(err, &refusal), errors.Is(err, events.ErrNotFound), errors.Is(err, events.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, events.ErrInvalid):
		return refuse(commands.InvalidRequest, "source")
	case errors.Is(err, events.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func sourceResult(b events.Binding) integrationResult {
	return integrationResult{state: b.State, fields: map[string]string{"source": b.Source, "connection": b.Connection, "target": eventSourceTarget + b.Source}}
}

func (s *Server) bindSource(ctx commands.Context, actor events.Actor) (integrationResult, error) {
	source, connection := ctx.Fields["source"], ctx.Fields["connection"]
	ledger := s.erpLedger()
	if ledger == nil {
		return integrationResult{}, refuse(commands.DependencyUnavailable)
	}
	if _, err := ledger.ConnectionOf(ctx.Workspace, connection); err != nil {
		return integrationResult{}, refuse(commands.InvalidRequest, "connection")
	}
	var b events.Binding
	if err := s.eventCall("bind", func() (err error) { b, err = s.events.BindSource(ctx.Workspace, source, connection, actor); return }); err != nil {
		return integrationResult{}, mapSource(err)
	}
	s.log.Info("event_source_proposed", "source", source, "connection", connection, "user", ctx.User)
	return sourceResult(b), nil
}

func (s *Server) approveSource(ctx commands.Context, current events.Binding, actor events.Actor) (integrationResult, error) {
	switch {
	case current.State != events.StateProposed:
		return integrationResult{}, refuse(commands.InvalidStage)
	case current.Proposer == ctx.User:
		return integrationResult{}, refuse(commands.SelfApprovalDenied)
	}
	gone, err := s.starterCheck(current.Proposer, gate.AdministerChannels)
	if err != nil {
		return integrationResult{}, err
	}
	if gone {
		if err := s.eventCall("close_source", func() (err error) { _, err = s.events.UnbindSource(ctx.Workspace, current.Source, actor); return }); err != nil {
			return integrationResult{}, mapSource(err)
		}
		s.log.Info("event_source_closed", "source", current.Source, "reason", blockedLostRight, "user", ctx.User)
		return closedResult(ctx.Target), nil
	}
	ledger := s.erpLedger()
	if ledger == nil {
		return integrationResult{}, refuse(commands.DependencyUnavailable)
	}
	if _, err := ledger.ConnectionOf(ctx.Workspace, current.Connection); err != nil {
		return integrationResult{}, refuse(commands.PrerequisiteFailed)
	}
	var b events.Binding
	if err := s.eventCall("approve_source", func() (err error) { b, err = s.events.ApproveSource(ctx.Workspace, current.Source, actor); return }); err != nil {
		return integrationResult{}, mapSource(err)
	}
	s.log.Info("event_source_approved", "source", b.Source, "connection", b.Connection, "proposer", b.Proposer, "user", ctx.User)
	return sourceResult(b), nil
}

func (s *Server) unbindSource(ctx commands.Context, current events.Binding, actor events.Actor) (integrationResult, error) {
	if current.State == events.StateRevoked {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	var b events.Binding
	if err := s.eventCall("unbind", func() (err error) { b, err = s.events.UnbindSource(ctx.Workspace, current.Source, actor); return }); err != nil {
		return integrationResult{}, mapSource(err)
	}
	s.log.Info("event_source_unbound", "source", b.Source, "connection", b.Connection, "user", ctx.User)
	return sourceResult(b), nil
}

func (h sourceHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	actor := events.Actor{ID: ctx.User, Kind: events.KindHuman}
	var result integrationResult
	var err error
	if h.kind == sourceBindKind {
		result, err = s.bindSource(ctx, actor)
	} else {
		current, found := s.sourceOf(ctx.Workspace, ctx.Target)
		switch {
		case !found:
			err = refuse(commands.InvalidStage)
		case h.kind == sourceApproveKind:
			result, err = s.approveSource(ctx, current, actor)
		default:
			result, err = s.unbindSource(ctx, current, actor)
		}
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: result.state, Fields: result.fields}, nil
}

func (s *Server) sourceDefinitions() []commands.Definition {
	define := func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: integrationCommand + kind, Permission: commands.Permission{Action: sourceRight[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: f, Refusals: refusals, Handler: sourceHandler{s: s, kind: kind}}
	}
	return []commands.Definition{
		define(sourceBindKind, nil, commands.Field{Name: "source", Type: commands.Text, Required: true}, commands.Field{Name: "connection", Type: commands.ID, Required: true}),
		define(sourceApproveKind, []commands.Code{commands.SelfApprovalDenied}),
		define(sourceUnbindKind, nil),
	}
}
