package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const claimsApplicationText = 2048

var claimsAnchorKinds = map[string]bool{erpledger.AnchorSalesOrder: true, erpledger.AnchorContract: true, erpledger.AnchorPrepaid: true}

func claimsApplicationShape(text, contract string) (claims.Application, error) {
	var a claims.Application
	if len(text) > claimsApplicationText || strictDecode([]byte(text), &a) != nil || a.Scope.Contract != contract || a.Mode != claims.ModeSource {
		return claims.Application{}, refuse(commands.InvalidRequest, claimsApplicationField)
	}
	return a, nil
}

func (s *Server) claimsAnchorFits(workspace, contract, reference string) bool {
	ledger := s.erpLedger()
	terms, err := s.claimsTermsOf(workspace, contract)
	if ledger == nil || err != nil {
		return false
	}
	anchor, err := ledger.AnchorOf(workspace, reference)
	if err != nil || !claimsAnchorKinds[anchor.Kind] || anchor.Customer != terms.revision.CustomerID {
		return false
	}
	connection, err := ledger.ConnectionOf(workspace, anchor.Connection)
	return err == nil && connection.Connection.Entity == terms.issuer
}

func (h claimsOperator) external(ctx commands.Context, actor claimsActor) (map[string]string, error) {
	s, ws := h.s, ctx.Workspace
	var decision claims.Decision
	if h.kind == claimsExternalRecord {
		a, err := claimsApplicationShape(ctx.Fields[claimsApplicationField], ctx.Target)
		if err != nil {
			return nil, err
		}
		reference := ctx.Fields["reference"]
		if !s.claimsAnchorFits(ws, ctx.Target, reference) {
			return nil, refuse(commands.PermissionDenied)
		}
		err = h.write(ctx, actor, gate.AuthorClaimRoutes, func(r *claims.Registry) (err error) {
			decision, err = r.RecordExternal(ws, a, reference, claims.Term{}, actor.ID)
			return err
		})
		return claimsDecisionFields(decision, err)
	}
	stored, err := s.claims.registry.Application(ws, ctx.Target)
	if err != nil {
		return nil, err
	}
	switch {
	case stored.Application.Origin != claims.OriginExternal:
		return nil, refuse(commands.InvalidStage)
	case stored.ReservedBy == actor.ID:
		return nil, refuse(commands.SelfApprovalDenied)
	case stored.Digest != ctx.Fields[claimsDigestField]:
		return nil, refuse(commands.EvidenceStale, claimsDigestField)
	case !s.claimsAnchorFits(ws, stored.Application.Scope.Contract, stored.Application.Reference):
		return nil, refuse(commands.PermissionDenied)
	case stored.State == claims.StatePending && !s.holdsRight(stored.ReservedBy, gate.AuthorClaimRoutes, s.clock()):
		return nil, refuse(commands.PrerequisiteFailed, claimsAuthorRevoked)
	}
	err = h.write(ctx, actor, gate.ApproveClaimChanges, func(r *claims.Registry) (err error) {
		decision, err = r.ApproveExternal(ws, ctx.Target, actor.ID)
		return err
	})
	return claimsDecisionFields(decision, err)
}

func claimsDecisionFields(d claims.Decision, err error) (map[string]string, error) {
	if err != nil {
		return nil, err
	}
	if d.Reason != "" {
		return nil, refuse(commands.InvalidStage, d.Reason)
	}
	return claimsApplicationFields(d.Application), nil
}
