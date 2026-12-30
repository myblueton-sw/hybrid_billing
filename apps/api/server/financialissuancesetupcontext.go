package server

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/protectedauthority"
)

type issuanceSetupContextCommand struct {
	s    *Server
	kind string
}

func (s *Server) issuanceSetupBoundary(command string, call commands.Call) commands.Code {
	kind := strings.TrimPrefix(command, "issuance_setup.")
	step, _, attestation := setupAttestationCommand(kind)
	write, writing := protectedWriteCommand(kind)
	term, terming := termWriteCommand(kind)
	terming = terming || kind == "terms"
	if command != "issuance_setup.context" && command != "issuance_setup.configurations" && command != "issuance_setup.options" && command != "issuance_setup.action" && !(command == "issuance_setup."+kind && setupProtectedRead(kind)) && !(command == "issuance_setup."+kind && setupMutation(kind)) && !(command == "issuance_setup."+kind && (attestation || writing || terming)) {
		return ""
	}
	if s.cfg.Seed != SeedSample || s.financialIssuance == nil {
		return commands.UnsupportedCapability
	}
	if call.Client != ConsoleClient {
		return commands.PermissionDenied
	}
	if terming {
		var err error
		if kind == "terms" {
			err = s.financialIssuance.termReadCaller(call.Answer.Workspace(), call.Answer.User())
		} else {
			err = s.financialIssuance.termCaller(call.Answer.Workspace(), call.Answer.User(), term.Capability)
		}
		if err != nil {
			if kind != "terms" {
				err = termWriteError(term.Self, err)
			}
			var failure *commands.Failure
			if errors.As(err, &failure) {
				return failure.Code
			}
			return commands.DependencyUnavailable
		}
		return ""
	}
	if writing {
		if err := s.financialIssuance.protectedWriteCaller(write, call.Answer.Workspace(), call.Answer.User()); err != nil {
			var failure *commands.Failure
			if errors.As(protectedWriteError(write, err), &failure) {
				return failure.Code
			}
			return commands.DependencyUnavailable
		}
		return ""
	}
	if attestation {
		if err := s.financialIssuance.protectedCaller(call.Answer.Workspace(), call.Answer.User(), step.Capability); err != nil {
			var failure *commands.Failure
			if errors.As(err, &failure) {
				return failure.Code
			}
			return commands.DependencyUnavailable
		}
		return ""
	}
	if err := s.financialIssuance.protectedReadCaller(call.Answer.Workspace(), call.Answer.User()); err != nil {
		var failure *commands.Failure
		if errors.As(err, &failure) {
			return failure.Code
		}
		return commands.DependencyUnavailable
	}
	if setupMutation(kind) {
		fields := map[string]string{}
		for _, v := range call.Fields {
			fields[v.Name] = v.Value
		}
		if err := s.financialIssuance.setupMutationIdentity(call.Answer.Workspace(), call.Answer.User(), kind, call.Target, call.Rationale, fields); err != nil {
			var failure *commands.Failure
			if errors.As(configurationPublicError(err, nil), &failure) {
				return failure.Code
			}
			return commands.DependencyUnavailable
		}
	}
	return ""
}

func (h issuanceSetupContextCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if workspace != h.s.bootWorkspace || !validRequestID(target) {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func (h issuanceSetupContextCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	if h.s.cfg.Seed != SeedSample || h.s.financialIssuance == nil {
		return commands.Outcome{}, commands.Fail(commands.UnsupportedCapability)
	}
	if setupMutation(h.kind) {
		return h.s.financialIssuance.applySetupMutation(h.kind, ctx)
	}
	if _, terming := termWriteCommand(h.kind); terming {
		return h.s.financialIssuance.applyTermWrite(h.kind, ctx)
	}
	if h.kind == "terms" {
		fields, err := h.s.financialIssuance.setupTermFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields)
		if err != nil {
			return commands.Outcome{}, err
		}
		return commands.Outcome{Fields: fields}, nil
	}
	if _, writing := protectedWriteCommand(h.kind); writing {
		return h.s.financialIssuance.applyProtectedWrite(h.kind, ctx)
	}
	if _, _, attestation := setupAttestationCommand(h.kind); attestation {
		return h.s.financialIssuance.applySetupAttestation(h.kind, ctx)
	}
	var fields map[string]string
	var err error
	if h.kind == "attestations" {
		fields, err = h.s.financialIssuance.setupAttestationFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields)
	} else if h.kind == "references" {
		fields, err = h.s.financialIssuance.setupReferenceFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields)
	} else if setupProtectedRead(h.kind) {
		fields, err = h.s.financialIssuance.setupProtectedFields(ctx.Workspace, ctx.User, ctx.Target, h.kind, ctx.Fields)
	} else if h.kind == "configurations" {
		fields, err = h.s.financialIssuance.setupConfigurationFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields["after"], ctx.Fields["snapshot"])
	} else if h.kind == "action" {
		fields, err = h.s.financialIssuance.setupActionFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields)
	} else if h.kind == "options" {
		fields, err = h.s.financialIssuance.setupOptionFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields["on"], ctx.Fields["scope_digest"])
	} else {
		fields, err = h.s.financialIssuance.setupContextFields(ctx.Workspace, ctx.User, ctx.Target, ctx.Fields["on"])
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{Fields: fields}, nil
}

func (s *Server) issuanceSetupDefinitions() []commands.Definition {
	permission := commands.Permission{Action: gate.ViewCost, Kind: protectedauthority.ResourceKind, Fields: []string{protectedauthority.EvidenceField}}
	scope := []commands.Field{{Name: "configuration", Type: commands.Text, Required: true}, {Name: "digest", Type: commands.Text, Required: true}}
	page := []commands.Field{{Name: "after", Type: commands.Text}, {Name: "snapshot", Type: commands.Text}}
	return []commands.Definition{
		{ID: "issuance_setup.attestations", Permission: permission, Fields: slices.Concat(scope, page), Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "attestations"}},
		{ID: "issuance_setup.references", Permission: permission, Fields: scope, Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "references"}},
		{ID: "issuance_setup.protected", Permission: permission, Fields: scope, Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "protected"}},
		{ID: "issuance_setup.protected_channels", Permission: permission, Fields: slices.Concat(scope, page), Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "protected_channels"}},
		{ID: "issuance_setup.protected_changes", Permission: permission, Fields: slices.Concat(scope, []commands.Field{{Name: "field", Type: commands.Text, Required: true}}, page), Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "protected_changes"}},
		{ID: "issuance_setup.action", Permission: permission, Fields: []commands.Field{{Name: "operation", Type: commands.Text, Required: true}, {Name: "configuration", Type: commands.Text, Required: true}, {Name: "on", Type: commands.Text}, {Name: "scope_digest", Type: commands.Text}, {Name: "digest", Type: commands.Text}}, Handler: issuanceSetupContextCommand{s: s, kind: "action"}},
		{ID: "issuance_setup.options", Permission: permission, Fields: []commands.Field{{Name: "on", Type: commands.Text, Required: true}, {Name: "scope_digest", Type: commands.Text, Required: true}}, Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "options"}},
		{ID: "issuance_setup.context", Permission: permission, Fields: []commands.Field{{Name: "on", Type: commands.Text, Required: true}}, Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "context"}},
		{ID: "issuance_setup.configurations", Permission: permission, Fields: []commands.Field{{Name: "after", Type: commands.Text}, {Name: "snapshot", Type: commands.Text}}, Refusals: []commands.Code{commands.EvidenceStale}, Handler: issuanceSetupContextCommand{s: s, kind: "configurations"}},
	}
}

func (a *financialIssuance) setupContextFields(workspace, actor, id, rawDate string) (map[string]string, error) {
	if err := a.protectedReadCaller(workspace, actor); err != nil {
		return nil, err
	}
	on, valid := parseContractDay(rawDate)
	if !valid || !validRequestID(id) {
		return nil, commands.Fail(commands.InvalidRequest)
	}
	s := a.server
	if s.contracts == nil || s.lifecycles == nil || s.orgs == nil {
		return nil, commands.Fail(commands.DependencyUnavailable)
	}
	meta := s.contracts.get(workspace, id)
	if meta == nil {
		return nil, commands.Fail(commands.PermissionDenied)
	}
	if meta.workspace != workspace || meta.id != id || !validRequestID(meta.profile) {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	view, err := s.contractRead(workspace, id, on)
	if err != nil {
		return nil, commands.Fail(commands.DependencyUnavailable)
	}
	if view.position.State != contracts.Active {
		return nil, commands.Fail(commands.PrerequisiteFailed)
	}
	if view.position.Revision == 0 || view.seq == 0 {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	_, version, err := s.orgs.BillingProfile(workspace, meta.profile)
	if err != nil || version == 0 {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	spec := financialConfigurationSpec{Contract: id, ContractRevision: view.position.Revision, BillingProfile: meta.profile, BillingRevision: version}
	scope, err := a.configurationScope(workspace, spec)
	if err != nil {
		return nil, err
	}
	digest, err := financialEvidenceDigest("issuance_setup_scope_v1", struct {
		Workspace, Contract, Profile, On string
		Sequence                         uint64
		Position                         contracts.Position
		Scope                            financialConfigurationScope
	}{workspace, id, meta.profile, rawDate, view.seq, view.position, scope})
	if err != nil {
		return nil, commands.Fail(commands.DependencyUnavailable)
	}
	fields := map[string]string{
		"schema": "hb_issuance_setup_context_v1", "contract": id, "contract_name": meta.name, "on": rawDate,
		"lifecycle_sequence": strconv.FormatUint(view.seq, 10), "contract_revision": strconv.FormatUint(view.position.Revision, 10),
		"billing_profile": meta.profile, "billing_profile_name": a.server.orgLabel(workspace, meta.profile), "billing_revision": strconv.FormatUint(version, 10),
		"buyer": scope.BillingProfile.BuyerID, "payer": scope.BillingProfile.PayerID, "issuer": scope.BillingProfile.IssuerID,
		"currency": scope.BillingProfile.Currency, "scope_digest": digest, "profile_basis": "current", "current_eligibility": "unchecked",
	}
	if err := a.boundedDraftFields(fields); err != nil {
		return nil, err
	}
	return fields, nil
}

func setupProtectedRead(kind string) bool {
	return kind == "protected" || kind == "protected_channels" || kind == "protected_changes" || kind == "attestations" || kind == "references"
}
