package server

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const (
	reconcileVoidPropose      = "reconciliation_void_propose"
	reconcileVoidApprove      = "reconciliation_void_approve"
	reconcileVoidWithdraw     = "reconciliation_void_withdraw"
	reconcileCorrectPropose   = "document_revision_correct_propose"
	reconcileCorrectApprove   = "document_revision_correct_approve"
	reconcileCorrectWithdraw  = "document_revision_correct_withdraw"
	reconcileProfilePropose   = "reconcile_profile_propose"
	reconcileProfileApprove   = "reconcile_profile_approve"
	reconcileProfileWithdraw  = "reconcile_profile_withdraw"
	reconcileProposalClosed   = "closed"
	reconcileProposalPending  = "proposed"
	reconcileProposalWithdraw = "withdrawn"
)

var reconcileApprovalKinds = []string{reconcileVoidPropose, reconcileVoidApprove, reconcileVoidWithdraw, reconcileCorrectPropose, reconcileCorrectApprove, reconcileCorrectWithdraw,
	reconcileProfilePropose, reconcileProfileApprove, reconcileProfileWithdraw}

func reconcileCollection(kind string) bool {
	return kind == reconcileOpenKind || strings.HasPrefix(kind, "document_revision_correct_") || strings.HasPrefix(kind, "reconcile_profile_")
}

func reconcileTwoPerson(kind string) bool {
	for _, known := range reconcileApprovalKinds {
		if kind == known {
			return true
		}
	}
	return false
}

func (s *Server) reconcileEntitled(workspace string) func(actor string) bool {
	return func(actor string) bool {
		return workspace == s.bootWorkspace && s.holdsRight(actor, gate.ApproveReconciliation, s.clock())
	}
}

func mapReconcileApproval(err error) error {
	if errors.Is(err, reconcile.ErrConflict) {
		return refuse(commands.ApprovalStale)
	}
	return mapReconcile(err)
}

func lostRight(fields map[string]string) map[string]string {
	fields["state"], fields["reason"] = reconcileProposalClosed, reconcile.RequesterLostRight
	return fields
}

func (s *Server) reconcileApproval(ctx commands.Context, kind string) (map[string]string, error) {
	switch {
	case strings.HasPrefix(kind, "reconciliation_void_"):
		return s.reconcileVoid(ctx, kind, strings.TrimPrefix(ctx.Target, reconcileRunTarget))
	case strings.HasPrefix(kind, "document_revision_correct_"):
		return s.reconcileCorrection(ctx, kind)
	}
	if ctx.Workspace != s.bootWorkspace {
		return nil, refuse(commands.PermissionDenied)
	}
	return s.reconcileProfile(ctx, kind)
}

func (s *Server) reconcileVoid(ctx commands.Context, kind, id string) (map[string]string, error) {
	r := s.reconciliation
	reason := reconcile.VoidReason(ctx.Fields["reason"])
	fields := map[string]string{"run": id, "reason": string(reason)}
	switch kind {
	case reconcileVoidPropose:
		view, err := r.ProposeVoid(ctx.Workspace, id, reason, ctx.User)
		if err != nil {
			return nil, mapReconcile(err)
		}
		fields["state"], fields["proposer"] = string(view.State), view.Proposer
	case reconcileVoidWithdraw:
		if err := r.WithdrawVoid(ctx.Workspace, id, reason, ctx.User); err != nil {
			return nil, mapReconcile(err)
		}
		fields["state"] = reconcileProposalWithdraw
	default:
		pending, err := r.PendingVoid(ctx.Workspace, id)
		switch {
		case err != nil:
			return nil, mapReconcile(err)
		case pending == nil || pending.Reason != reason:
			return nil, refuse(commands.InvalidStage)
		case pending.Proposer == ctx.User:
			return nil, refuse(commands.SelfApprovalDenied)
		}
		entitled := s.reconcileEntitled(ctx.Workspace)
		if !entitled(pending.Proposer) {
			if _, err := r.CloseVoid(ctx.Workspace, id, reason, ctx.User, entitled); err != nil {
				return nil, mapReconcileApproval(err)
			}
			s.log.Info("reconciliation_void_closed", "run", id, "reason", reconcile.RequesterLostRight, "proposer", pending.Proposer, "user", ctx.User)
			return lostRight(map[string]string{"run": id}), nil
		}
		view, err := r.ApproveVoid(ctx.Workspace, id, reason, ctx.User, entitled)
		if err != nil {
			return nil, mapReconcileApproval(err)
		}
		fields["state"], fields["proposer"] = string(reconcile.Voided), view.Proposer
	}
	s.log.Info("reconciliation_void", "kind", kind, "run", id, "user", ctx.User)
	return fields, nil
}

func (s *Server) statedCorrection(f map[string]string) (reconcile.Correction, error) {
	from, err := strconv.Atoi(f["from"])
	if err != nil || from < 1 {
		return reconcile.Correction{}, refuse(commands.InvalidRequest, "from")
	}
	to, err := strconv.Atoi(f["to"])
	if err != nil || to < 1 || to >= from {
		return reconcile.Correction{}, refuse(commands.InvalidRequest, "to")
	}
	return reconcile.Correction{Issuer: f["issuer"], Account: f["account"], Document: f["document"], From: from, To: to}, nil
}

func (s *Server) reconcileCorrection(ctx commands.Context, kind string) (map[string]string, error) {
	r := s.reconciliation
	stated, err := s.statedCorrection(ctx.Fields)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{"issuer": stated.Issuer, "account": stated.Account, "document": stated.Document, "from": strconv.Itoa(stated.From), "to": strconv.Itoa(stated.To)}
	switch kind {
	case reconcileCorrectPropose:
		view, err := r.ProposeCorrection(ctx.Workspace, stated, ctx.User)
		if err != nil {
			return nil, mapReconcile(err)
		}
		fields["state"], fields["proposer"] = string(view.State), view.Proposer
	case reconcileCorrectWithdraw:
		if err := r.WithdrawCorrection(ctx.Workspace, stated, ctx.User); err != nil {
			return nil, mapReconcile(err)
		}
		fields["state"] = reconcileProposalWithdraw
	default:
		pending, _, err := r.Corrections(ctx.Workspace, stated.Issuer, stated.Account, stated.Document)
		switch {
		case err != nil:
			return nil, mapReconcile(err)
		case pending == nil || pending.Correction != stated:
			return nil, refuse(commands.InvalidStage)
		case pending.Proposer == ctx.User:
			return nil, refuse(commands.SelfApprovalDenied)
		}
		entitled := s.reconcileEntitled(ctx.Workspace)
		if !entitled(pending.Proposer) {
			if _, err := r.CloseCorrection(ctx.Workspace, stated, ctx.User, entitled); err != nil {
				return nil, mapReconcileApproval(err)
			}
			s.log.Info("reconciliation_correction_closed", "document", stated.Document, "reason", reconcile.RequesterLostRight, "proposer", pending.Proposer, "user", ctx.User)
			return lostRight(fields), nil
		}
		view, err := r.ApproveCorrection(ctx.Workspace, stated, ctx.User, entitled)
		if err != nil {
			return nil, mapReconcileApproval(err)
		}
		fields["state"], fields["proposer"], fields["voided"] = string(view.State), view.Proposer, strings.Join(view.Voided, ",")
	}
	s.log.Info("reconciliation_correction", "kind", kind, "document", stated.Document, "user", ctx.User)
	return fields, nil
}

func statedBases(text string) ([]reconcile.Basis, bool) {
	var out []reconcile.Basis
	for _, name := range strings.Split(text, ",") {
		basis := reconcile.Basis(name)
		if basis != reconcile.ProviderDocument && basis != reconcile.IndependentPrice && basis != reconcile.InternalCost || slices.Contains(out, basis) {
			return nil, false
		}
		out = append(out, basis)
	}
	return out, true
}

func (s *Server) reconcileProfile(ctx commands.Context, kind string) (map[string]string, error) {
	r := s.reconciliation
	f := ctx.Fields
	if kind == reconcileProfilePropose {
		base, err := strconv.Atoi(f["base"])
		if err != nil || base < 1 {
			return nil, refuse(commands.InvalidRequest, "base")
		}
		bases, ok := statedBases(f["bases"])
		if !ok {
			return nil, refuse(commands.InvalidRequest, "bases")
		}
		stated := reconcile.DefaultProfile()
		stated.Bases = bases
		view, err := r.ProposeProfile(base, stated, ctx.User)
		if errors.Is(err, reconcile.ErrInvalid) {
			return nil, refuse(commands.InvalidRequest, "bases")
		}
		if err != nil {
			return nil, mapReconcile(err)
		}
		s.log.Info("reconciliation_profile", "kind", kind, "version", view.Version, "user", ctx.User)
		return map[string]string{"state": string(view.State), "version": strconv.Itoa(view.Version), "proposer": view.Proposer}, nil
	}
	number, err := strconv.Atoi(f["version"])
	if err != nil || number < 2 {
		return nil, refuse(commands.InvalidRequest, "version")
	}
	stated, ok := statedBases(f["bases"])
	if !ok {
		return nil, refuse(commands.InvalidRequest, "bases")
	}
	fields := map[string]string{"version": strconv.Itoa(number)}
	if kind == reconcileProfileWithdraw {
		if err := r.WithdrawProfile(number, stated, ctx.User); err != nil {
			return nil, mapReconcile(err)
		}
		fields["state"] = reconcileProposalWithdraw
		return fields, nil
	}
	pending, err := r.PendingProfile()
	switch {
	case errors.Is(err, reconcile.ErrNotFound), err == nil && pending.Version != number:
		return nil, refuse(commands.InvalidStage)
	case err != nil:
		return nil, mapReconcile(err)
	case pending.Proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	}
	if !sameBases(pending.Profile.Bases, stated) {
		return nil, refuse(commands.ApprovalStale)
	}
	entitled := s.reconcileEntitled(ctx.Workspace)
	if !entitled(pending.Proposer) {
		if _, err := r.CloseProfile(number, ctx.User, entitled); err != nil {
			return nil, mapReconcileApproval(err)
		}
		s.log.Info("reconciliation_profile_closed", "version", number, "reason", reconcile.RequesterLostRight, "proposer", pending.Proposer, "user", ctx.User)
		return lostRight(fields), nil
	}
	view, err := r.ApproveProfile(number, stated, ctx.User, entitled)
	if err != nil {
		return nil, mapReconcileApproval(err)
	}
	s.log.Info("reconciliation_profile", "kind", kind, "version", number, "user", ctx.User)
	fields["state"], fields["proposer"] = string(view.State), view.Proposer
	return fields, nil
}

func sameBases(held, stated []reconcile.Basis) bool {
	if len(held) != len(stated) {
		return false
	}
	for _, basis := range stated {
		if !slices.Contains(held, basis) {
			return false
		}
	}
	return true
}

func (s *Server) reconcileApprovalDefinitions(define func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition) []commands.Definition {
	id := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.ID, Required: true} }
	integer := func(name string) commands.Field {
		return commands.Field{Name: name, Type: commands.Integer, Required: true}
	}
	reason := commands.Field{Name: "reason", Type: commands.Enum, Required: true, Values: []string{string(reconcile.VoidedBy)}}
	correction := []commands.Field{id("issuer"), id("account"), id("document"), integer("from"), integer("to")}
	approvals := []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}
	bases := commands.Field{Name: "bases", Type: commands.Text, Required: true}
	return []commands.Definition{
		define(reconcileVoidPropose, nil, reason),
		define(reconcileVoidApprove, approvals, reason),
		define(reconcileVoidWithdraw, nil, reason),
		define(reconcileCorrectPropose, nil, correction...),
		define(reconcileCorrectApprove, approvals, correction...),
		define(reconcileCorrectWithdraw, nil, correction...),
		define(reconcileProfilePropose, nil, integer("base"), bases),
		define(reconcileProfileApprove, approvals, integer("version"), bases),
		define(reconcileProfileWithdraw, nil, integer("version"), bases),
	}
}
