package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const (
	eligibilityGained = "gained"
	eligibilityLost   = "lost"
	eligibilityAbsent = "absent"
)

type eligibilityRow struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Responsible    string `json:"provider_payment_responsible"`
	SellerBillable bool   `json:"seller_billable"`
	Proposed       bool   `json:"proposed"`
	Eligibility    string `json:"eligibility"`
	Previous       string `json:"previous_eligibility"`
	Change         string `json:"change"`
}

type termsChangeRow struct {
	Revision       uint64           `json:"revision"`
	Customer       string           `json:"customer"`
	Seller         string           `json:"seller"`
	Path           string           `json:"path"`
	PreviousNumber uint64           `json:"previous_revision"`
	PreviousSeller string           `json:"previous_seller"`
	PreviousPath   string           `json:"previous_path"`
	Components     []eligibilityRow `json:"components"`
}

type proposalRow struct {
	Kind          string         `json:"kind"`
	State         string         `json:"state"`
	Digest        string         `json:"digest"`
	Proposer      string         `json:"proposer"`
	ProposerLogin string         `json:"proposer_login"`
	MayApprove    bool           `json:"viewer_may_approve"`
	Terms         termsChangeRow `json:"terms"`
}

func eligibilityOf(revision organizations.ContractRevision, id string) organizations.Decision {
	for _, c := range revision.Components {
		if c.ID == id {
			return organizations.SellingEligibility(revision, id, revision.SellerID)
		}
	}
	return organizations.Decision{Reason: eligibilityAbsent}
}

func (s *Server) termsChange(workspace string, terms revisionRecord) termsChangeRow {
	proposed := terms.revision()
	row := termsChangeRow{Revision: terms.Revision, Customer: terms.Customer, Seller: terms.Seller, Path: terms.Path, Components: []eligibilityRow{}}
	previous, err := s.orgs.ContractRevision(workspace, terms.Contract, terms.Revision-1)
	if err == nil {
		row.PreviousNumber, row.PreviousSeller, row.PreviousPath = previous.Revision, previous.SellerID, string(previous.Path)
	}
	add := func(c organizations.Component, present bool) {
		now, before := eligibilityOf(proposed, c.ID), eligibilityOf(previous, c.ID)
		line := eligibilityRow{ID: c.ID, Kind: string(c.Kind), Responsible: c.ProviderPaymentResponsibleID, SellerBillable: c.SellerBillable, Proposed: present,
			Eligibility: string(now.Reason), Previous: string(before.Reason)}
		switch {
		case now.Eligible && !before.Eligible:
			line.Change = eligibilityGained
		case before.Eligible && !now.Eligible:
			line.Change = eligibilityLost
		}
		row.Components = append(row.Components, line)
	}
	for _, c := range proposed.Components {
		add(c, true)
	}
	for _, c := range previous.Components {
		if eligibilityOf(proposed, c.ID).Reason == eligibilityAbsent {
			add(c, false)
		}
	}
	return row
}

func (r termsChangeRow) changes() (int, int) {
	gained, lost := 0, 0
	for _, c := range r.Components {
		switch c.Change {
		case eligibilityGained:
			gained++
		case eligibilityLost:
			lost++
		}
	}
	return gained, lost
}

func (s *Server) proposalRows(m *contractMeta, viewer string, rights map[string]bool) []proposalRow {
	rows := []proposalRow{}
	for _, p := range s.contracts.proposals[planKey(m.workspace, m.id)] {
		if p.state != proposalProposed {
			continue
		}
		rows = append(rows, proposalRow{Kind: p.kind, State: p.state, Digest: p.digest, Proposer: p.proposer, ProposerLogin: s.loginOf(p.proposer),
			MayApprove: rights[string(gate.ApproveContractChanges)] && viewer != p.proposer, Terms: s.termsChange(m.workspace, p.terms)})
	}
	return rows
}
