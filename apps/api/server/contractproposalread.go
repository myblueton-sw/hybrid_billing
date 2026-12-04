package server

import (
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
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

type startRow struct {
	Name         string           `json:"name"`
	Profile      string           `json:"profile"`
	Revision     uint64           `json:"revision"`
	From         string           `json:"from"`
	Continuation string           `json:"continuation"`
	TermEnd      string           `json:"term_end"`
	Policy       contracts.Policy `json:"policy"`
}

type contractChangeRow struct {
	Sequence  uint64 `json:"contract_sequence"`
	From      string `json:"from"`
	Revision  uint64 `json:"revision"`
	TermEnd   string `json:"term_end"`
	EventKind string `json:"event_kind"`
}

type contractPolicyRow struct {
	Sequence uint64           `json:"contract_sequence"`
	Policy   contracts.Policy `json:"policy"`
}

type contractSettleRow struct {
	Sequence uint64 `json:"contract_sequence"`
	AsOf     string `json:"as_of"`
}

type proposalRow struct {
	Kind          string             `json:"kind"`
	State         string             `json:"state"`
	Digest        string             `json:"digest"`
	Proposer      string             `json:"proposer"`
	ProposerLogin string             `json:"proposer_login"`
	MayApprove    bool               `json:"viewer_may_approve"`
	MayWithdraw   bool               `json:"viewer_may_withdraw"`
	Terms         termsChangeRow     `json:"terms"`
	Start         *startRow          `json:"start,omitzero"`
	Change        *contractChangeRow `json:"change,omitzero"`
	Policy        *contractPolicyRow `json:"policy,omitzero"`
	Settle        *contractSettleRow `json:"settle,omitzero"`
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
	previous, _ := s.orgs.ContractRevision(workspace, terms.Contract, terms.Revision-1)
	return eligibilityChange(terms.revision(), previous)
}

func (s *Server) startChange(start startRecord) termsChangeRow {
	bound, _ := s.orgs.ContractRevision(start.Workspace, start.Contract, start.Revision)
	if bound.Revision != start.Revision {
		bound = organizations.ContractRevision{Revision: start.Revision}
	}
	return eligibilityChange(bound, organizations.ContractRevision{})
}

func eligibilityChange(proposed, previous organizations.ContractRevision) termsChangeRow {
	row := termsChangeRow{Revision: proposed.Revision, Customer: proposed.CustomerID, Seller: proposed.SellerID, Path: string(proposed.Path), Components: []eligibilityRow{}}
	if previous.Revision > 0 {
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

func (s *Server) proposalRows(workspace, contract, viewer string, rights map[string]bool) []proposalRow {
	rows := []proposalRow{}
	for _, p := range s.contracts.proposals[planKey(workspace, contract)] {
		if p.state != proposalProposed {
			continue
		}
		row := proposalRow{Kind: p.kind, State: p.state, Digest: p.digest, Proposer: p.proposer, ProposerLogin: s.loginOf(p.proposer),
			MayApprove: rights[string(gate.ApproveContractChanges)] && viewer != p.proposer, MayWithdraw: rights[string(gate.OperateContractLifecycle)] && viewer == p.proposer}
		switch p.kind {
		case proposalStart:
			st := p.start
			row.Terms = s.startChange(st)
			row.Start = &startRow{Name: st.Name, Profile: st.Profile, Revision: st.Revision, From: st.From.String(), Continuation: st.Continuation,
				TermEnd: st.TermEnd.String(), Policy: st.Policy}
		case proposalChange:
			c := p.change
			row.Terms = s.changeView(s.heldEvents(workspace, contract), c)
			row.Change = &contractChangeRow{Sequence: c.Sequence, From: c.From.String(), Revision: c.Revision, TermEnd: c.TermEnd.String(), EventKind: string(c.event("").Kind)}
		case proposalSettle:
			row.Terms = termsChangeRow{Components: []eligibilityRow{}}
			row.Settle = &contractSettleRow{Sequence: p.settle.Sequence, AsOf: p.settle.AsOf.String()}
		case proposalPolicy:
			row.Terms = termsChangeRow{Components: []eligibilityRow{}}
			row.Policy = &contractPolicyRow{Sequence: p.policy.Sequence, Policy: p.policy.Policy}
		default:
			row.Terms = s.termsChange(workspace, p.terms)
		}
		rows = append(rows, row)
	}
	return rows
}

func (s *Server) heldEvents(workspace, contract string) []contracts.Event {
	seq, err := s.lifecycles.Sequence(workspace, contract)
	if err != nil {
		return nil
	}
	events, _ := s.lifecycles.Lifecycle(workspace, contract, seq)
	return events
}

type contractProposalsPage struct {
	Revision  string          `json:"revision"`
	Contract  string          `json:"contract"`
	Lifecycle bool            `json:"lifecycle"`
	Rights    map[string]bool `json:"viewer_rights"`
	Count     int             `json:"count"`
	Proposals []proposalRow   `json:"proposals"`
	Next      string          `json:"next"`
}

func (s *Server) readContractProposals(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	q, bad := parseContractRows(r)
	if bad != "" {
		failRead(w, commands.InvalidRequest, request, bad)
		return
	}
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	workspace, id := answer.Workspace(), r.PathValue("id")
	if !s.contracts.known(workspace, id) {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	rights, code := s.contractViewerRights(answer)
	if code != "" {
		failCode(w, code, request)
		return
	}
	revision := s.Revision()
	all := s.proposalRows(workspace, id, answer.User(), rights)
	rows, next, fresh := pageRows(all, q, contractRowsMark("proposals", id, "", revision))
	if !fresh {
		failRead(w, commands.RevisionConflict, request, "after")
		return
	}
	writeJSON(w, http.StatusOK, request, contractProposalsPage{Revision: revision, Contract: id, Lifecycle: s.contracts.get(workspace, id) != nil, Rights: rights,
		Count: len(all), Proposals: rows, Next: next})
}
