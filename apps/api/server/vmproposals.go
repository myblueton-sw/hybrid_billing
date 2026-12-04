package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

type vmCommand struct {
	s      *Server
	family string
	step   string
}

func vmDigest(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (s *Server) vmRegistry() *vmhistory.Registry {
	if s.vmHistory == nil || s.vmHistory.registry.Failed() {
		return nil
	}
	return s.vmHistory.registry
}

func (h vmCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	r := s.vmRegistry()
	if r == nil || vmBillingFamily(h.family) && (s.energyUse == nil || s.energyUse.ledger.Failed()) {
		return commands.Target{}, commands.Unavailable
	}
	if vmWorkspaceFamily(h.family) {
		if target != vmWorkspaceTarget {
			return commands.Target{}, commands.NotFound
		}
		if _, err := r.Zones(workspace); err != nil && h.family == vmFamilyZone {
			return commands.Target{}, commands.NotFound
		}
		return commands.Target{Revision: s.Revision(), Key: vmWorkspaceTarget}, commands.Found
	}
	source, ok := strings.CutPrefix(target, vmSourceTarget)
	if !ok {
		return commands.Target{}, commands.NotFound
	}
	if _, err := r.Assets(workspace, source, "", 1); err != nil {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: source}, commands.Found
}

func mapVMHistory(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, vmhistory.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, vmhistory.ErrJournal), errors.Is(err, vmhistory.ErrUnavailable), errors.Is(err, vmhistory.ErrRunning), errors.Is(err, vmhistory.ErrNotDue),
		errors.Is(err, vmhistory.ErrEnergyUnavailable), errors.Is(err, vmhistory.ErrUsePending), errors.Is(err, vmhistory.ErrQuantityUnavailable):
		return refuse(commands.DependencyUnavailable)
	case errors.Is(err, vmhistory.ErrLimit), errors.Is(err, vmhistory.ErrCapacity):
		return refuse(commands.PrerequisiteFailed)
	case errors.Is(err, vmhistory.ErrConflict):
		return refuse(commands.RevisionConflict)
	case errors.Is(err, vmhistory.ErrNotFound), errors.Is(err, vmhistory.ErrRejected):
		return refuse(commands.InvalidStage)
	}
	return refuse(commands.DependencyUnavailable)
}

func mapVMApproval(err error) error {
	if errors.Is(err, vmhistory.ErrConflict) {
		return refuse(commands.ApprovalStale)
	}
	return mapVMHistory(err)
}

func (s *Server) vmEntitled(workspace string) func(actor string) bool {
	return func(actor string) bool {
		return workspace == s.bootWorkspace && s.holdsRight(actor, gate.ApproveVMHistoryChanges, s.clock())
	}
}

func vmClosed(fields map[string]string) map[string]string {
	fields["state"], fields["reason"] = string(vmhistory.ProposalClosed), vmhistory.RequesterLostRight
	return fields
}

func (h vmCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case s.vmRegistry() == nil:
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	var fields map[string]string
	var err error
	switch h.family {
	case vmFamilyZone:
		fields, err = s.vmZone(ctx, h.step)
	case vmFamilyProfile:
		fields, err = s.vmProfile(ctx, h.step)
	case vmFamilyStatement:
		fields, err = s.vmSeal(ctx)
	case vmFamilyQuantity:
		fields, err = s.vmQuantitySeal(ctx)
	case vmFamilyAttribution, vmFamilyEnergy:
		fields, err = s.vmBilling(ctx, h.family, h.step)
	default:
		fields, err = s.vmProposal(ctx, h.family, h.step, strings.TrimPrefix(ctx.Target, vmSourceTarget))
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	s.log.Info("vm_history_command", "family", h.family, "step", h.step, "state", fields["state"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func vmInstant(f map[string]string, name string) (time.Time, error) {
	if f[name] == "" {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339, f[name])
	if err != nil {
		return time.Time{}, refuse(commands.InvalidRequest, name)
	}
	return at, nil
}

func vmStated(family string, f map[string]string) (vmhistory.Proposal, error) {
	from, err := vmInstant(f, "from")
	if err != nil {
		return vmhistory.Proposal{}, err
	}
	to, err := vmInstant(f, "to")
	if err != nil {
		return vmhistory.Proposal{}, err
	}
	p := vmhistory.Proposal{ID: f["proposal"]}
	switch family {
	case vmFamilyVoid:
		p.Kind, p.Target, p.Reason = vmVoidKinds[f["kind"]], f["fact"], vmhistory.VoidReason(f["reason"])
	case vmFamilyLoss:
		p.Kind, p.Loss = vmhistory.ProposeAcceptLoss, &vmhistory.AcceptLoss{ID: f["loss"], Asset: f["asset"], Group: f["group"], From: from, To: to, Reference: f["reference"]}
	case vmFamilyGroup:
		p.Kind, p.Group = vmhistory.ProposeMeterGroup, &vmhistory.MeterGroup{ID: f["meter_group"], Asset: f["asset"], Group: f["group"], Members: strings.Split(f["members"], ","),
			Additive: f["additive"] == "true"}
	case vmFamilyScope:
		p.Kind, p.Scope = vmhistory.ProposeHostScope, &vmhistory.HostScope{ID: f["scope"], Host: f["host"], Scope: vmhistory.ScopeNone, From: from, To: to}
	case vmFamilyMap:
		p.Kind, p.Map = vmhistory.ProposeOrgMap, &vmhistory.OrgMap{ID: f["map"], Key: f["key"], Organization: f["organization"], From: from, To: to}
	}
	return p, nil
}

func vmProposalFields(view vmhistory.ProposalView) map[string]string {
	return map[string]string{"state": string(view.State), "proposal": view.Proposal.ID, "kind": string(view.Proposal.Kind), "digest": vmDigest(view.Proposal), "proposer": view.Proposer}
}

func (s *Server) vmProposal(ctx commands.Context, family, step, source string) (map[string]string, error) {
	r := s.vmRegistry()
	if step == vmPropose {
		var view vmhistory.ProposalView
		var err error
		if family == vmFamilyAggregate {
			view, err = r.ProposeAggregate(ctx.Workspace, source, ctx.Fields["proposal"], ctx.Fields["asset"], ctx.Fields["day"], ctx.User)
		} else {
			var stated vmhistory.Proposal
			if stated, err = vmStated(family, ctx.Fields); err != nil {
				return nil, err
			}
			view, err = r.Propose(ctx.Workspace, source, stated, ctx.User)
		}
		if err != nil {
			return nil, mapVMHistory(err)
		}
		return vmProposalFields(view), nil
	}
	id := ctx.Fields["proposal"]
	pending, err := r.ProposalOf(ctx.Workspace, source, id)
	switch {
	case errors.Is(err, vmhistory.ErrNotFound), err == nil && (!slices.Contains(vmFamilyKinds[family], pending.Proposal.Kind) || pending.State != vmhistory.ProposalPending):
		return nil, refuse(commands.InvalidStage)
	case err != nil:
		return nil, mapVMHistory(err)
	}
	fields := vmProposalFields(pending)
	if step == vmWithdraw {
		view, err := r.WithdrawProposal(ctx.Workspace, source, id, ctx.User)
		if err != nil {
			return nil, mapVMHistory(err)
		}
		fields["state"] = string(view.State)
		return fields, nil
	}
	switch {
	case pending.Proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	case fields["digest"] != ctx.Fields["digest"]:
		return nil, refuse(commands.ApprovalStale)
	}
	entitled := s.vmEntitled(ctx.Workspace)
	if !entitled(pending.Proposer) {
		if _, err := r.CloseProposal(ctx.Workspace, source, id, ctx.User, entitled); err != nil {
			return nil, mapVMApproval(err)
		}
		s.log.Info("vm_history_proposal_closed", "proposal", id, "reason", vmhistory.RequesterLostRight, "proposer", pending.Proposer, "user", ctx.User)
		return vmClosed(fields), nil
	}
	view, err := r.ApproveProposal(ctx.Workspace, source, id, ctx.User, entitled)
	if err != nil {
		return nil, mapVMApproval(err)
	}
	fields["state"], fields["approver"] = string(view.State), view.Approver
	return fields, nil
}

type vmPendingItem struct {
	vmhistory.PendingProposal
	profile int
}

func (s *Server) vmPending() []vmPendingItem {
	if s.vmHistory == nil {
		return nil
	}
	r := s.vmHistory.registry
	listed, _ := r.PendingProposals(s.bootWorkspace)
	out := make([]vmPendingItem, 0, len(listed)+1)
	for _, item := range listed {
		out = append(out, vmPendingItem{PendingProposal: item})
	}
	if pending, err := r.PendingProfile(); err == nil {
		out = append(out, vmPendingItem{PendingProposal: vmhistory.PendingProposal{Proposer: pending.Proposer}, profile: pending.Version})
	}
	return out
}

func (s *Server) vmCloseLost(trigger string) (int, int) {
	r := s.vmRegistry()
	entitled := s.vmEntitled(s.bootWorkspace)
	closed, failed := 0, 0
	for _, item := range s.vmPending() {
		if entitled(item.Proposer) {
			continue
		}
		if r == nil {
			failed++
			continue
		}
		var err error
		switch {
		case item.profile > 0:
			_, err = r.CloseProfile(item.profile, trigger, entitled)
		case item.Zone > 0:
			_, err = r.CloseZone(s.bootWorkspace, item.Zone, trigger, entitled)
		default:
			_, err = r.CloseProposal(s.bootWorkspace, item.Source, item.ID, trigger, entitled)
		}
		if err != nil {
			s.log.Error("vm_history_proposal_close_failed", "source", item.Source, "proposal", item.ID, "zone", item.Zone, "profile", item.profile, "error", err.Error())
			failed++
			continue
		}
		closed++
		s.log.Info("vm_history_proposal_closed", "source", item.Source, "proposal", item.ID, "zone", item.Zone, "profile", item.profile,
			"reason", vmhistory.RequesterLostRight, "proposer", item.Proposer, "user", trigger)
	}
	return closed, failed
}
