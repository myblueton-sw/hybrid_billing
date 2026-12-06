package server

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const claimsHuman = "human"

var errClaimsDenied = errors.New("the claims write is not permitted to this actor")

var claimsWriteRights = map[gate.Action]bool{gate.AuthorClaimRoutes: true, gate.ApproveClaimChanges: true, gate.OperateClaims: true}

type claimsActor struct {
	ID     string
	Kind   string
	Client string
}

func (s *Server) claimsAllowed(workspace string, actor claimsActor, right gate.Action) bool {
	if actor.Kind != claimsHuman || actor.Client != ConsoleClient || actor.ID == "" {
		return false
	}
	return workspace == s.bootWorkspace && s.holdsRight(actor.ID, right, s.clock())
}

func (s *Server) claimsWrite(workspace string, actor claimsActor, right gate.Action, reason string, call func(*claims.Registry) error) error {
	if !s.claimsUsable() {
		return claims.ErrJournal
	}
	if !claimsWriteRights[right] || !s.claimsAllowed(workspace, actor, right) {
		return errClaimsDenied
	}
	h := s.claims
	h.mu.Lock()
	defer h.mu.Unlock()
	h.actor, h.workspace, h.reason = actor.ID, workspace, reason
	defer func() { h.actor, h.workspace, h.reason = "", "", "" }()
	return call(h.registry)
}
