package server

import (
	"errors"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	referenceBundle      = "bundle"
	referenceArtifact    = "artifact"
	referenceHeld        = "held"
	referenceNotHeld     = "not_held"
	referenceNotFound    = "not_found"
	referenceUnavailable = "unavailable"
	coverageNotChecked   = "not_checked"
	followUpUnverified   = "unverified"
	ownerMember          = "member"
	ownerLost            = "lost"
	ownerUnknown         = "unknown"
)

var contractOwnerOperator = identity.Operator{Reference: "system:contract-gap-owner", Reason: "contract gap owner recheck"}

func referenceParts(reference string) (string, string, bool) {
	kind, id, found := strings.Cut(reference, ":")
	return kind, id, found && validWorkspace(reference) && validWorkspace(id) && (kind == referenceBundle || kind == referenceArtifact)
}

func (s *Server) referenceStanding(workspace, reference string) string {
	kind, id, valid := referenceParts(reference)
	switch {
	case !valid:
		return referenceNotFound
	case s.faulty("contract-reference") || s.preserve == nil:
		return referenceUnavailable
	}
	held, err := false, error(nil)
	if kind == referenceBundle {
		var view evidence.BundleView
		view, err = s.preserve.registry.Bundle(workspace, id)
		held = view.State == evidence.Confirmed
	} else {
		var view evidence.ArtifactView
		view, err = s.preserve.registry.Artifact(workspace, id)
		held = view.State == evidence.Registered
	}
	switch {
	case errors.Is(err, evidence.ErrNotFound):
		return referenceNotFound
	case err != nil:
		return referenceUnavailable
	case held:
		return referenceHeld
	}
	return referenceNotHeld
}

func requireHeld(standing string) error {
	switch standing {
	case referenceHeld:
		return nil
	case referenceUnavailable:
		return refuse(commands.DependencyUnavailable)
	}
	return refuse(commands.PrerequisiteFailed)
}

func latestSecured(settlement contracts.Settlement) (contracts.EvidenceRecord, bool) {
	for index := len(settlement.Evidence) - 1; index >= 0; index-- {
		if settlement.Evidence[index].Evidence.Kind == contracts.Secured {
			return settlement.Evidence[index], true
		}
	}
	return contracts.EvidenceRecord{}, false
}

func (s *Server) settlementReference(workspace string, settlement contracts.Settlement) string {
	if latest, found := latestSecured(settlement); found {
		return s.referenceStanding(workspace, latest.Evidence.Reference)
	}
	return referenceNotFound
}

func (s *Server) ownerStanding(workspace, owner string) string {
	if s.faulty("contract-owner") {
		return ownerUnknown
	}
	member, joined, err := s.identity.Installation().Member(contractOwnerOperator, workspace, owner)
	switch {
	case errors.Is(err, identity.ErrInvalid):
		return ownerLost
	case err != nil:
		return ownerUnknown
	case joined && member.Effective && member.UserState == identity.Active:
		return ownerMember
	}
	return ownerLost
}
