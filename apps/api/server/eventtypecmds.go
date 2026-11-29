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
	eventTypeTarget     = "event-type:"
	eventTypeRevokeKind = "event_type_revoke"
	eventTypeRevoked    = "revoked"
)

func (s *Server) typeRecordOf(target string) *typeRecord {
	rest, ok := strings.CutPrefix(target, eventTypeTarget)
	name, version, split := strings.Cut(rest, ":")
	if !ok || !split {
		return nil
	}
	for index := range s.integ.types {
		if t := &s.integ.types[index]; t.name == name && t.version == version {
			return t
		}
	}
	return nil
}

type eventTypeHandler struct{ s *Server }

func (h eventTypeHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if workspace != h.s.bootWorkspace || h.s.typeRecordOf(target) == nil {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func mapEventType(err error) error {
	var refusal events.Refusal
	switch {
	case errors.As(err, &refusal):
		return refuse(commands.InternalError)
	case errors.Is(err, events.ErrNotFound):
		return refuse(commands.InvalidStage)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h eventTypeHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	t := s.typeRecordOf(ctx.Target)
	if t.revoker != "" {
		return commands.Outcome{}, refuse(commands.InvalidStage)
	}
	err := s.eventCall("revoke", func() error {
		_, err := s.events.RevokeType(s.bootWorkspace, t.name, t.version, events.Actor{ID: ctx.User, Kind: events.KindHuman})
		return err
	})
	if err != nil {
		return commands.Outcome{}, mapEventType(err)
	}
	t.revoker = ctx.User
	s.log.Info("event_type_revoked", "type", t.name, "version", t.version, "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: eventTypeRevoked,
		Fields: map[string]string{"type": t.name, "version": t.version, "target": ctx.Target}}, nil
}

func (s *Server) eventTypeDefinitions() []commands.Definition {
	return []commands.Definition{{ID: integrationCommand + eventTypeRevokeKind, Permission: commands.Permission{Action: gate.StopChannels, Kind: gate.InstallationKind},
		Mutating: true, Rationale: true, Handler: eventTypeHandler{s: s}}}
}
