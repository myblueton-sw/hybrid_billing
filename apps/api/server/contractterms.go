package server

import (
	"errors"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const (
	contractsTarget  = "contracts"
	termsPropose     = "terms_propose"
	termsApprove     = "terms_approve"
	termsWithdraw    = "terms_withdraw"
	maxTermsTuples   = 32
	termsTupleFields = 4
)

type termsCommand struct {
	s    *Server
	kind string
}

func (h termsCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case s.contractsUnavailable():
		return commands.Target{}, commands.Unavailable
	case workspace != s.bootWorkspace, target != contractsTarget && s.contracts.get(workspace, target) == nil:
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func (h termsCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	contract := ctx.Fields["contract"]
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case contract == contractsTarget, ctx.Target == contractsTarget && s.contracts.get(ctx.Workspace, contract) != nil,
		ctx.Target != contractsTarget && ctx.Target != contract:
		return commands.Outcome{}, refuse(commands.InvalidRequest, "contract")
	}
	var fields map[string]string
	var err error
	switch h.kind {
	case termsPropose:
		fields, err = s.proposeTerms(ctx, contract)
	case termsApprove:
		fields, err = s.approveTerms(ctx, contract)
	default:
		fields, err = s.withdrawTerms(ctx, contract)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	fields["contract"] = contract
	s.log.Info("contract_terms", "kind", h.kind, "contract", contract, "state", fields["state"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func statedComponents(text string) ([]componentRecord, bool) {
	tuples := strings.Split(text, ";")
	if len(tuples) > maxTermsTuples {
		return nil, false
	}
	out := []componentRecord{}
	for _, tuple := range tuples {
		parts := strings.Split(tuple, ",")
		if len(parts) != termsTupleFields || !validWorkspace(parts[0]) || (parts[2] != "" && !validWorkspace(parts[2])) ||
			(parts[1] != string(organizations.ProviderCharge) && parts[1] != string(organizations.SellerService)) || (parts[3] != "true" && parts[3] != "false") {
			return nil, false
		}
		out = append(out, componentRecord{ID: parts[0], Kind: parts[1], Responsible: parts[2], SellerBillable: parts[3] == "true"})
	}
	return out, true
}

func (s *Server) revisionCount(workspace, contract string) uint64 {
	n := uint64(0)
	for {
		if _, err := s.orgs.ContractRevision(workspace, contract, n+1); err != nil {
			return n
		}
		n++
	}
}

func (s *Server) statedTerms(workspace, contract string, f map[string]string) (revisionRecord, string) {
	components, valid := statedComponents(f["components"])
	if !valid {
		return revisionRecord{}, "components"
	}
	return revisionRecord{Contract: contract, Revision: s.revisionCount(workspace, contract) + 1, Workspace: workspace, ProviderRef: f["provider_ref"], Customer: f["customer"],
		Seller: f["seller"], Path: f["path"], Components: components}, ""
}

func (s *Server) termsRoom(workspace, contract string) error {
	access := s.cfg.Access
	if s.contracts.proposalRecords(workspace, contract)+2 > access.ContractProposals ||
		!s.contracts.known(workspace, contract) && s.contracts.contractIDs(workspace) >= access.ContractContracts {
		return refuse(commands.PrerequisiteFailed)
	}
	return nil
}

func (s *Server) termsChecks(workspace, contract string, terms revisionRecord, moved commands.Code) error {
	revision := terms.revision()
	err := s.orgs.CheckContractRevisions(revision)
	switch {
	case errors.Is(err, organizations.ErrConflict):
		return refuse(moved)
	case err != nil:
		return refuse(commands.InvalidStage)
	case revision.Revision > uint64(s.cfg.Access.ContractRevisions):
		return refuse(commands.PrerequisiteFailed)
	}
	m := s.contracts.get(workspace, contract)
	if m == nil {
		return nil
	}
	profile, _, err := s.orgs.BillingProfile(workspace, m.profile)
	if err != nil || profile.WorkspaceID != workspace || revisionParties(s.orgs, workspace, profile, revision) != "" {
		return refuse(commands.PrerequisiteFailed)
	}
	return nil
}

func mapTermsAppend(err error) error {
	if errors.Is(err, contracts.ErrState) {
		return refuse(commands.InvalidStage)
	}
	return mapContract(err, commands.InvalidStage)
}

func (s *Server) proposeTerms(ctx commands.Context, contract string) (map[string]string, error) {
	terms, bad := s.statedTerms(ctx.Workspace, contract, ctx.Fields)
	if bad != "" {
		return nil, refuse(commands.InvalidRequest, bad)
	}
	if s.contracts.pending(ctx.Workspace, contract, proposalTerms) != nil {
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.termsRoom(ctx.Workspace, contract); err != nil {
		return nil, err
	}
	if err := s.termsChecks(ctx.Workspace, contract, terms, commands.RevisionConflict); err != nil {
		return nil, err
	}
	digest := termsDigest(terms)
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &proposalRecord{Kind: proposalTerms, Decision: proposalProposed, Workspace: ctx.Workspace,
		Contract: contract, Digest: digest, Terms: &terms}}
	if err := s.contractAppend(entry, ctx.Workspace, contract); err != nil {
		return nil, mapTermsAppend(err)
	}
	view := s.termsChange(ctx.Workspace, terms)
	gained, lost := view.changes()
	return map[string]string{"state": proposalProposed, "revision": strconv.FormatUint(terms.Revision, 10), "digest": digest, "proposer": ctx.User,
		"eligibility_gained": strconv.Itoa(gained), "eligibility_lost": strconv.Itoa(lost)}, nil
}

func (s *Server) contractsEntitled(actor string) bool {
	return s.holdsRight(actor, gate.OperateContractLifecycle, s.clock())
}

func (s *Server) approveTerms(ctx commands.Context, contract string) (map[string]string, error) {
	pending := s.contracts.pending(ctx.Workspace, contract, proposalTerms)
	switch {
	case pending == nil:
		return nil, refuse(commands.InvalidStage)
	case pending.proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	case pending.digest != ctx.Fields["digest"]:
		return nil, refuse(commands.ApprovalStale)
	}
	decision := proposalRecord{Kind: proposalTerms, Decision: proposalApproved, Workspace: ctx.Workspace, Contract: contract, Digest: pending.digest}
	fields := map[string]string{"digest": pending.digest, "revision": strconv.FormatUint(pending.terms.Revision, 10), "proposer": pending.proposer}
	if !s.contractsEntitled(pending.proposer) {
		decision.Decision, decision.Reason = proposalClosed, requesterLostRight
		if err := s.contractAppend(contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, ctx.Workspace, contract); err != nil {
			return nil, mapTermsAppend(err)
		}
		fields["state"], fields["reason"] = proposalClosed, requesterLostRight
		return fields, nil
	}
	if pending.terms.Revision != s.revisionCount(ctx.Workspace, contract)+1 {
		return nil, refuse(commands.ApprovalStale)
	}
	if err := s.termsChecks(ctx.Workspace, contract, pending.terms, commands.ApprovalStale); err != nil {
		return nil, err
	}
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Revisions: []revisionRecord{pending.terms}, Proposal: &decision}
	if err := s.contractAppend(entry, ctx.Workspace, contract); err != nil {
		return nil, mapTermsAppend(err)
	}
	fields["state"] = proposalApproved
	return fields, nil
}

func (s *Server) withdrawTerms(ctx commands.Context, contract string) (map[string]string, error) {
	pending := s.contracts.pending(ctx.Workspace, contract, proposalTerms)
	switch {
	case pending == nil, pending.proposer != ctx.User:
		return nil, refuse(commands.InvalidStage)
	case pending.digest != ctx.Fields["digest"]:
		return nil, refuse(commands.RevisionConflict)
	}
	decision := proposalRecord{Kind: proposalTerms, Decision: proposalWithdrawn, Workspace: ctx.Workspace, Contract: contract, Digest: pending.digest}
	if err := s.contractAppend(contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, ctx.Workspace, contract); err != nil {
		return nil, mapTermsAppend(err)
	}
	return map[string]string{"state": proposalWithdrawn, "digest": pending.digest}, nil
}

func (s *Server) termsDefinitions() []commands.Definition {
	define := func(kind string, right gate.Action, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: contractCommand + kind, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: f, Refusals: refusals, Handler: termsCommand{s: s, kind: kind}}
	}
	id := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.ID, Required: required}
	}
	digest := commands.Field{Name: "digest", Type: commands.Text, Required: true}
	return []commands.Definition{
		define(termsPropose, gate.OperateContractLifecycle, nil, id("contract", true), id("provider_ref", true), id("customer", true), id("seller", false),
			commands.Field{Name: "path", Type: commands.Enum, Required: true, Values: []string{string(organizations.Direct), string(organizations.Resale)}},
			commands.Field{Name: "components", Type: commands.Text, Required: true}),
		define(termsApprove, gate.ApproveContractChanges, []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}, id("contract", true), digest),
		define(termsWithdraw, gate.OperateContractLifecycle, nil, id("contract", true), digest),
	}
}
