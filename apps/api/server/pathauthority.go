package server

import (
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/accesschange"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pathauthority"
)

const pathRevokeKind = "revoke"

var pathCapabilityRights = map[string]gate.Action{
	pathauthority.ImportSources:     gate.ImportSources,
	pathauthority.VerifyExtractions: gate.VerifyExtractions,
	pathauthority.PublishInputs:     gate.PublishInputs,
	pathauthority.DeclareMappings:   gate.DeclareMappings,
	pathauthority.AdoptMappings:     gate.AdoptMappings,
	pathauthority.RunNormalization:  gate.RunNormalization,
	pathauthority.RunReconciliation: gate.RunReconciliation,
}

func pathAuthorityTerms(workspace, capability string) (gate.Terms, error) {
	right, ok := pathCapabilityRights[capability]
	if !ok {
		return gate.Terms{}, inputauthority.ErrInvalid
	}
	return gate.Terms{Action: right, Kind: gate.InstallationKind, Scope: gate.Scope{WorkspaceID: workspace, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}, Period: gate.AnyPeriod()}, nil
}

func pathReleaseKind(capability string) string {
	return "release_" + string(pathCapabilityRights[capability])
}

type pathRevokeCommand struct {
	s          *Server
	capability string
}

func (h pathRevokeCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if _, _, ok := h.s.pathGrant(workspace, target); !ok {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func (s *Server) pathGrant(workspace, id string) (inputauthority.Spec, gate.GrantView, bool) {
	a := s.pathAuthority
	if a == nil || workspace != s.bootWorkspace {
		return inputauthority.Spec{}, gate.GrantView{}, false
	}
	spec, known := a.bindings[id]
	g, found := s.grantView(id)
	if !known || !found || spec.Workspace != workspace || !a.sameGrant(g, id, spec) {
		return inputauthority.Spec{}, gate.GrantView{}, false
	}
	return spec, g, true
}

func (s *Server) pathCascade(ceilingID string, ceiling inputauthority.Spec) []gate.GrantView {
	out := []gate.GrantView{}
	for id, spec := range s.pathAuthority.bindings {
		if spec.Kind != inputauthority.Human || spec.CeilingID != ceilingID || spec.Workspace != ceiling.Workspace || spec.Capability != ceiling.Capability {
			continue
		}
		if g, found := s.grantView(id); found && !g.Closed && s.pathAuthority.sameGrant(g, id, spec) {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (h pathRevokeCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if len(ctx.Rationale) > maxRationale {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest)
	}
	if err := s.humanActor(ctx.User); err != nil {
		return commands.Outcome{}, err
	}
	spec, g, ok := s.pathGrant(ctx.Workspace, ctx.Target)
	if !ok {
		return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
	}
	if h.capability == "" {
		if err := s.governorCaller(ctx.Workspace, ctx.User); err != nil {
			return commands.Outcome{}, inputAuthorityError(err)
		}
	} else if spec.Kind != inputauthority.Human || spec.Recipient != ctx.User || g.SubjectID != ctx.User || spec.Capability != h.capability {
		return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
	}
	if g.Closed {
		return commands.Outcome{}, commands.Fail(commands.InvalidStage)
	}
	cascade := []gate.GrantView{}
	if spec.Kind == inputauthority.Console {
		cascade = s.pathCascade(ctx.Target, spec)
	}
	v, err := s.changes.Revoke(accesschange.Revocation{Workspace: ctx.Workspace, Target: accesschange.Target{Kind: accesschange.TargetGrant, ID: g.ID, Version: g.Version},
		RequestedBy: ctx.User}, s.grantEffects(g, cascade...))
	if err != nil {
		if len(cascade) > 0 {
			ended, remaining := []string{}, []string{}
			for _, c := range cascade {
				if now, found := s.grantView(c.ID); found && now.Closed {
					ended = append(ended, c.ID)
				} else {
					remaining = append(remaining, c.ID)
				}
			}
			s.log.Error("path_ceiling_cascade_failed", "ceiling", g.ID, "ended", ended, "remaining", remaining)
		}
		return commands.Outcome{}, err
	}
	if len(v.EndedGrants) > 0 {
		s.log.Info("path_ceiling_cascade", "revocation", v.ID, "ceiling", g.ID, "ended", v.EndedGrants)
	}
	return commands.Outcome{Accepted: true, JobID: v.ID, Fields: map[string]string{"revocation": v.ID}}, nil
}

func (s *Server) pathAuthorityDefinitions() []commands.Definition {
	out := s.grantAuthorityDefinitions(pathGrantAuthority)
	out = append(out, commands.Definition{ID: "path_authority." + pathRevokeKind, Permission: commands.Permission{Action: gate.AdministerInstallation, Kind: gate.InstallationKind},
		Mutating: true, Rationale: true, Handler: pathRevokeCommand{s: s}})
	for _, capability := range pathauthority.Capabilities() {
		out = append(out, commands.Definition{ID: "path_authority." + pathReleaseKind(capability), Permission: commands.Permission{Action: pathCapabilityRights[capability], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Handler: pathRevokeCommand{s: s, capability: capability}})
	}
	return out
}
