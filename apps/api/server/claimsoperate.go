package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	claimsExternalRecord   = "external_record"
	claimsExternalApprove  = "external_approve"
	claimsReversalRecord   = "reversal_record"
	claimsReversalApprove  = "reversal_approve"
	claimsReversalCancel   = "reversal_cancel"
	claimsRelease          = "release"
	claimsDismiss          = "restatement_dismiss"
	claimsDismissApprove   = "dismiss_approve"
	claimsReversalField    = "reversal"
	claimsOtherField       = "other"
	claimsDigestField      = "digest"
	claimsApplicationField = "application"
	claimsPinnedField      = "pinned"
	claimsCancelRule       = "the reversal's author cancels with operate_claims; anyone else needs approve_claim_changes and must not be the author; the declared permission view_claims only admits the call"
)

type claimsOperation struct {
	right    gate.Action
	target   string
	fields   []commands.Field
	refusals []commands.Code
}

var claimsOperations = func() map[string]claimsOperation {
	id := func(name string) commands.Field { return commands.Field{Name: name, Type: commands.ID, Required: true} }
	text := func(name string) commands.Field {
		return commands.Field{Name: name, Type: commands.Text, Required: true}
	}
	approve := []commands.Code{commands.SelfApprovalDenied, commands.EvidenceStale}
	return map[string]claimsOperation{
		claimsExternalRecord:  {gate.AuthorClaimRoutes, claimsContractTarget, []commands.Field{text(claimsApplicationField), id("reference")}, nil},
		claimsExternalApprove: {gate.ApproveClaimChanges, claimsApplicationTarget, []commands.Field{id(claimsDigestField)}, approve},
		claimsReversalRecord:  {gate.OperateClaims, claimsApplicationTarget, []commands.Field{id(claimsReversalField), id("quantity"), id("amount")}, nil},
		claimsReversalApprove: {gate.ApproveClaimChanges, claimsApplicationTarget, []commands.Field{id(claimsReversalField), id(claimsDigestField)}, approve},
		claimsReversalCancel:  {gate.ViewClaims, claimsApplicationTarget, []commands.Field{id(claimsReversalField)}, nil},
		claimsRelease:         {gate.OperateClaims, claimsApplicationTarget, nil, nil},
		claimsDismiss:         {gate.AuthorClaimRoutes, claimsSourceTarget, []commands.Field{id(claimsOtherField)}, nil},
		claimsDismissApprove:  {gate.ApproveClaimChanges, claimsSourceTarget, []commands.Field{id(claimsOtherField)}, []commands.Code{commands.SelfApprovalDenied}},
	}
}()

var claimsOperationOrder = []string{claimsExternalRecord, claimsExternalApprove, claimsReversalRecord, claimsReversalApprove, claimsReversalCancel, claimsRelease,
	claimsDismiss, claimsDismissApprove}

const (
	claimsContractTarget    = "contract"
	claimsApplicationTarget = "application"
	claimsSourceTarget      = "source"
)

type claimsOperator struct {
	s    *Server
	kind string
}

func (s *Server) claimsOperationDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range claimsOperationOrder {
		op := claimsOperations[kind]
		out = append(out, commands.Definition{ID: claimsCommand + kind, Permission: commands.Permission{Action: op.right, Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: op.fields, Refusals: op.refusals, Handler: claimsOperator{s: s, kind: kind}})
	}
	return out
}

func (h claimsOperator) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace {
		return commands.Target{}, commands.NotFound
	}
	if !s.claimsUsable() {
		return commands.Target{}, commands.Unavailable
	}
	var found bool
	switch claimsOperations[h.kind].target {
	case claimsContractTarget:
		found = s.contracts.get(workspace, target) != nil
	case claimsApplicationTarget:
		_, err := s.claims.registry.Application(workspace, target)
		found = err == nil
	case claimsSourceTarget:
		_, err := s.claims.registry.Source(workspace, target)
		found = err == nil
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func (h claimsOperator) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.claimsUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	kind := ""
	if s.answer.Kind() == identity.Human {
		kind = claimsHuman
	}
	actor := claimsActor{ID: ctx.User, Kind: kind, Client: ctx.Client}
	fields, err := h.operate(ctx, actor)
	if err != nil {
		return commands.Outcome{}, claimsRefusal(err)
	}
	s.log.Info("claims_command", "kind", h.kind, "target", ctx.Target, "state", fields["state"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (h claimsOperator) write(ctx commands.Context, actor claimsActor, right gate.Action, call func(*claims.Registry) error) error {
	return h.s.claimsWrite(ctx.Workspace, actor, right, ctx.Rationale, call)
}

func claimsApplicationFields(v claims.ApplicationView) map[string]string {
	return map[string]string{claimsApplicationField: v.Application.ID, "state": v.State, claimsDigestField: v.Digest}
}

func claimsReversalFields(v claims.ReversalView) map[string]string {
	return map[string]string{claimsApplicationField: v.Reversal.Application, claimsReversalField: v.Reversal.ID, "state": v.State, claimsDigestField: v.Digest}
}

func (h claimsOperator) operate(ctx commands.Context, actor claimsActor) (map[string]string, error) {
	switch h.kind {
	case claimsExternalRecord, claimsExternalApprove:
		return h.external(ctx, actor)
	case claimsRelease:
		view, err := h.s.claims.registry.Application(ctx.Workspace, ctx.Target)
		if err != nil {
			return nil, err
		}
		if view.Application.Pinned {
			return nil, refuse(commands.InvalidStage, claimsPinnedField)
		}
		err = h.write(ctx, actor, gate.OperateClaims, func(r *claims.Registry) (err error) {
			view, err = r.Release(ctx.Workspace, ctx.Target, actor.ID)
			return err
		})
		return claimsApplicationFields(view), err
	case claimsDismiss, claimsDismissApprove:
		return h.dismissal(ctx, actor)
	}
	return h.reversal(ctx, actor)
}

func (h claimsOperator) storedReversal(ctx commands.Context) (claims.ReversalView, error) {
	views, err := h.s.claims.registry.Reversals(ctx.Workspace, ctx.Target)
	if err != nil {
		return claims.ReversalView{}, err
	}
	for _, v := range views {
		if v.Reversal.ID == ctx.Fields[claimsReversalField] {
			return v, nil
		}
	}
	return claims.ReversalView{}, refuse(commands.InvalidStage, claimsReversalField)
}

func (h claimsOperator) reversal(ctx commands.Context, actor claimsActor) (map[string]string, error) {
	s, ws := h.s, ctx.Workspace
	var view claims.ReversalView
	if h.kind == claimsReversalRecord {
		rev := claims.Reversal{ID: ctx.Fields[claimsReversalField], Application: ctx.Target, Quantity: ctx.Fields["quantity"], Amount: ctx.Fields["amount"]}
		err := h.write(ctx, actor, gate.OperateClaims, func(r *claims.Registry) (err error) {
			view, err = r.Reverse(ws, rev, actor.ID)
			return err
		})
		return claimsReversalFields(view), err
	}
	stored, err := h.storedReversal(ctx)
	if err != nil {
		return nil, err
	}
	if h.kind == claimsReversalCancel {
		right := gate.OperateClaims
		if stored.Author != actor.ID {
			right = gate.ApproveClaimChanges
		}
		err = h.write(ctx, actor, right, func(r *claims.Registry) (err error) {
			view, err = r.CancelReversal(ws, stored.Reversal.ID, actor.ID)
			return err
		})
		return claimsReversalFields(view), err
	}
	switch {
	case stored.Author == actor.ID:
		return nil, refuse(commands.SelfApprovalDenied)
	case stored.Digest != ctx.Fields[claimsDigestField]:
		return nil, refuse(commands.EvidenceStale, claimsDigestField)
	case stored.State == claims.ReversalPending && !s.holdsRight(stored.Author, gate.OperateClaims, s.clock()):
		return nil, refuse(commands.PrerequisiteFailed, claimsAuthorRevoked)
	}
	err = h.write(ctx, actor, gate.ApproveClaimChanges, func(r *claims.Registry) (err error) {
		view, err = r.ApproveReversal(ws, stored.Reversal.ID, actor.ID)
		return err
	})
	return claimsReversalFields(view), err
}

func (h claimsOperator) dismissal(ctx commands.Context, actor claimsActor) (map[string]string, error) {
	s, ws, other := h.s, ctx.Workspace, ctx.Fields[claimsOtherField]
	var view claims.DismissalView
	if h.kind == claimsDismiss {
		err := h.write(ctx, actor, gate.AuthorClaimRoutes, func(r *claims.Registry) (err error) {
			view, err = r.DismissRestatement(ws, ctx.Target, other, actor.ID)
			return err
		})
		return claimsDismissalFields(view), err
	}
	stored, err := s.claims.registry.Dismissal(ws, ctx.Target, other)
	if err != nil {
		return nil, err
	}
	switch {
	case stored.Author == actor.ID:
		return nil, refuse(commands.SelfApprovalDenied)
	case stored.Approver == "" && !s.holdsRight(stored.Author, gate.AuthorClaimRoutes, s.clock()):
		return nil, refuse(commands.PrerequisiteFailed, claimsAuthorRevoked)
	}
	err = h.write(ctx, actor, gate.ApproveClaimChanges, func(r *claims.Registry) (err error) {
		view, err = r.ApproveDismissal(ws, ctx.Target, other, actor.ID)
		return err
	})
	return claimsDismissalFields(view), err
}

func claimsDismissalFields(v claims.DismissalView) map[string]string {
	return map[string]string{"source": v.Source, claimsOtherField: v.Other, "state": v.State}
}
