package server

import (
	"errors"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/egress"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	destinationTarget = "webhook-destination:"

	destProposeKind = "destination_propose"
	destApproveKind = "destination_approve"
	destStopKind    = "destination_stop"
	destRevokeKind  = "destination_revoke"
)

var egressRight = map[string]gate.Action{
	destProposeKind: gate.AdministerChannels,
	destApproveKind: gate.ApproveChannels,
	destStopKind:    gate.StopChannels,
	destRevokeKind:  gate.StopChannels,
}

func mapEgress(err error) error {
	var refusal egress.Refusal
	switch {
	case err == nil:
		return nil
	case errors.As(err, &refusal):
		switch refusal.Reason {
		case egress.ReasonSelfApproval:
			return refuse(commands.PrerequisiteFailed)
		case egress.ReasonAINotAllowed, egress.ReasonNotHuman:
			return refuse(commands.InternalError)
		}
		return refuse(commands.InvalidStage)
	case errors.Is(err, egress.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, egress.ErrNotFound), errors.Is(err, egress.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, egress.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.InternalError)
}

type egressHandler struct {
	s    *Server
	kind string
}

func (h egressHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	found := false
	if h.kind == destProposeKind {
		found = target == webhooksTarget
	} else if id, ok := strings.CutPrefix(target, destinationTarget); ok {
		_, err := s.egress.Destination(workspace, id)
		found = err == nil
	}
	if workspace != s.bootWorkspace || !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func destinationResult(v egress.View) integrationResult {
	id := v.Destination.ID
	return integrationResult{state: v.State, fields: map[string]string{"destination": id, "target": destinationTarget + id}}
}

func (s *Server) destinationPropose(ctx commands.Context, actor egress.Actor) (integrationResult, error) {
	url := ctx.Fields["url"]
	if _, _, ok := egress.ParseURL(url); !ok {
		return integrationResult{}, refuse(commands.InvalidRequest, "url")
	}
	allowlist, ok := egress.ParseAllowlist(ctx.Fields["allowlist"])
	if !ok {
		return integrationResult{}, refuse(commands.InvalidRequest, "allowlist")
	}
	v, err := s.egress.Propose(s.bootWorkspace, egress.Destination{ID: ctx.Fields["destination"], URL: url, PrivateAllowlist: allowlist}, actor)
	if err != nil {
		return integrationResult{}, mapEgress(err)
	}
	return destinationResult(v), nil
}

func (s *Server) destinationApprove(ctx commands.Context, id string, actor egress.Actor) (integrationResult, error) {
	if ctx.Client != ConsoleClient {
		return integrationResult{}, refuse(commands.PermissionDenied)
	}
	current, err := s.egress.Destination(s.bootWorkspace, id)
	switch {
	case err != nil:
		return integrationResult{}, mapEgress(err)
	case current.Pending == nil || current.State == egress.StateRevoked:
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	gone, err := s.starterCheck(current.Proposer, gate.AdministerChannels)
	if err != nil {
		return integrationResult{}, err
	}
	if gone {
		if _, err := s.egress.Close(s.bootWorkspace, id, egress.ReasonRequesterLostRight); err != nil {
			return integrationResult{}, mapEgress(err)
		}
		return closedResult(ctx.Target), nil
	}
	v, err := s.egress.Approve(s.bootWorkspace, id, actor)
	if err != nil {
		return integrationResult{}, mapEgress(err)
	}
	return destinationResult(v), nil
}

func (h egressHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if len(ctx.Rationale) > maxRationale {
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	}
	actor := egress.Actor{ID: ctx.User, Kind: egress.KindHuman}
	id := strings.TrimPrefix(ctx.Target, destinationTarget)
	var result integrationResult
	var err error
	switch h.kind {
	case destProposeKind:
		result, err = s.destinationPropose(ctx, actor)
	case destApproveKind:
		result, err = s.destinationApprove(ctx, id, actor)
	default:
		end := s.egress.Stop
		if h.kind == destRevokeKind {
			end = s.egress.Revoke
		}
		var v egress.View
		if v, err = end(s.bootWorkspace, id, actor); err == nil {
			result = destinationResult(v)
		}
		err = mapEgress(err)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: result.state, Fields: result.fields}, nil
}

func (s *Server) egressDefinitions() []commands.Definition {
	define := func(kind string, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: integrationCommand + kind, Permission: commands.Permission{Action: egressRight[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: f, Handler: egressHandler{s: s, kind: kind}}
	}
	return []commands.Definition{
		define(destProposeKind, commands.Field{Name: "destination", Type: commands.ID, Required: true},
			commands.Field{Name: "url", Type: commands.Text, Required: true}, commands.Field{Name: "allowlist", Type: commands.Text, Required: false}),
		define(destApproveKind),
		define(destStopKind),
		define(destRevokeKind),
	}
}
