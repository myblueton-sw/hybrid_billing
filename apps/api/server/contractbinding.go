package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const (
	bindingBound             = "bound"
	bindingBroken            = "broken"
	bindingProfile           = "profile"
	bindingRevision          = "revision"
	bindingInvoiceParties    = "invoice_parties"
	bindingChargebackParties = "chargeback_parties"
	bindingWorkspace         = "workspace"
)

type contractBinding struct {
	State string `json:"state"`
	Rule  string `json:"rule"`
}

func (b contractBinding) bound() bool { return b.State == bindingBound }

type bindingSource interface {
	Workspace(id string) (organizations.Workspace, uint64, error)
	BillingProfile(workspaceID, id string) (organizations.BillingProfile, uint64, error)
	ContractRevision(workspaceID, contractID string, revision uint64) (organizations.ContractRevision, error)
	Party(workspaceID, id string) (organizations.Party, uint64, error)
	LegalEntityOf(workspaceID, partyID string) (string, error)
}

func referencedRevisions(src bindingSource, workspace, contract string, events []contracts.Event) ([]organizations.ContractRevision, bool) {
	seen := map[uint64]bool{}
	out := []organizations.ContractRevision{}
	for _, e := range events {
		if (e.Kind != contracts.Start && e.Kind != contracts.Change) || seen[e.Revision] {
			continue
		}
		seen[e.Revision] = true
		revision, err := src.ContractRevision(workspace, contract, e.Revision)
		if err != nil || revision.WorkspaceID != workspace || revision.ContractID != contract || revision.Revision != e.Revision {
			return nil, false
		}
		out = append(out, revision)
	}
	return out, true
}

func chargebackParties(src bindingSource, workspace string, profile organizations.BillingProfile, revision organizations.ContractRevision) bool {
	if profile.IssuerID != revision.CustomerID {
		return false
	}
	buyer, _, err := src.Party(workspace, profile.BuyerID)
	if err != nil || buyer.WorkspaceID != workspace || buyer.Kind != organizations.InternalUnit {
		return false
	}
	entity, err := src.LegalEntityOf(workspace, profile.BuyerID)
	return err == nil && entity == revision.CustomerID
}

func revisionParties(src bindingSource, workspace string, profile organizations.BillingProfile, revision organizations.ContractRevision) string {
	switch {
	case profile.Path == organizations.ExternalInvoice && (profile.BuyerID != revision.CustomerID || revision.SellerID != "" && profile.IssuerID != revision.SellerID):
		return bindingInvoiceParties
	case profile.Path == organizations.InternalChargeback && !chargebackParties(src, workspace, profile, revision):
		return bindingChargebackParties
	}
	return ""
}

type withRevisions struct {
	bindingSource
	added []organizations.ContractRevision
}

func (w withRevisions) ContractRevision(workspaceID, contractID string, revision uint64) (organizations.ContractRevision, error) {
	for _, added := range w.added {
		if added.WorkspaceID == workspaceID && added.ContractID == contractID && added.Revision == revision {
			return added, nil
		}
	}
	return w.bindingSource.ContractRevision(workspaceID, contractID, revision)
}

func bindingRule(src bindingSource, workspace, contract, profileID string, events []contracts.Event) string {
	profile, _, err := src.BillingProfile(workspace, profileID)
	if err != nil || profile.WorkspaceID != workspace || profile.State != organizations.Active ||
		(profile.Path != organizations.ExternalInvoice && profile.Path != organizations.InternalChargeback) {
		return bindingProfile
	}
	revisions, found := referencedRevisions(src, workspace, contract, events)
	if !found {
		return bindingRevision
	}
	for _, revision := range revisions {
		if rule := revisionParties(src, workspace, profile, revision); rule != "" {
			return rule
		}
	}
	space, _, err := src.Workspace(workspace)
	if err != nil || space.ID != workspace || space.State != organizations.Active {
		return bindingWorkspace
	}
	return ""
}

func (s *Server) bindingOf(m *contractMeta, events []contracts.Event) contractBinding {
	if rule := bindingRule(s.orgs, m.workspace, m.id, m.profile, events); rule != "" {
		return contractBinding{State: bindingBroken, Rule: rule}
	}
	return contractBinding{State: bindingBound}
}

func (s *Server) requireBound(m *contractMeta, events []contracts.Event) error {
	if !s.bindingOf(m, events).bound() {
		return refuse(commands.PrerequisiteFailed)
	}
	return nil
}

func lowersBilling(kind contracts.Kind) bool {
	return kind == contracts.End || kind == contracts.Suspend
}

func shortens(event contracts.Event) bool {
	return event.Kind == contracts.Renew && event.TermEnd.Valid()
}

func withdrawalLowersBilling(withdrawn contracts.Kind) bool {
	return withdrawn == contracts.Resume
}
