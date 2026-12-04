package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
)

const (
	proposalTerms      = "terms"
	proposalStart      = "start"
	proposalProposed   = "proposed"
	proposalApproved   = "approved"
	proposalWithdrawn  = "withdrawn"
	proposalClosed     = "closed"
	requesterLostRight = "requester_lost_right"
)

type proposalRecord struct {
	Kind      string                `json:"kind"`
	Decision  string                `json:"decision"`
	Workspace string                `json:"workspace"`
	Contract  string                `json:"contract"`
	Digest    string                `json:"digest"`
	Reason    string                `json:"reason,omitzero"`
	Terms     *revisionRecord       `json:"terms,omitzero"`
	Start     *startRecord          `json:"start,omitzero"`
	Change    *contractChangeRecord `json:"change,omitzero"`
	Policy    *contractPolicyRecord `json:"policy,omitzero"`
	Settle    *contractSettleRecord `json:"settle,omitzero"`
}

func (p proposalRecord) contents() int {
	n := 0
	for _, held := range []bool{p.Terms != nil, p.Start != nil, p.Change != nil, p.Policy != nil, p.Settle != nil} {
		if held {
			n++
		}
	}
	return n
}

func (p proposalRecord) amendsLifecycle() bool {
	return p.Decision == proposalApproved && (p.Kind == proposalStart || p.Kind == proposalChange || p.Kind == proposalPolicy || p.Kind == proposalSettle)
}

type contractProposal struct {
	kind      string
	workspace string
	contract  string
	digest    string
	proposer  string
	terms     revisionRecord
	start     startRecord
	change    contractChangeRecord
	policy    contractPolicyRecord
	settle    contractSettleRecord
	state     string
	decider   string
	reason    string
}

func termsDigest(terms revisionRecord) string {
	encoded, _ := json.Marshal(struct {
		Kind  string         `json:"kind"`
		Terms revisionRecord `json:"terms"`
	}{proposalTerms, terms})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func startDigest(start startRecord) string {
	encoded, _ := json.Marshal(struct {
		Kind  string      `json:"kind"`
		Start startRecord `json:"start"`
	}{proposalStart, start})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func (c *contractStore) pending(workspace, contract, kind string) *contractProposal {
	for _, p := range c.proposals[planKey(workspace, contract)] {
		if p.kind == kind && p.state == proposalProposed {
			return p
		}
	}
	return nil
}

func (c *contractStore) proposalRecords(workspace, contract string) int {
	n := 0
	for _, p := range c.proposals[planKey(workspace, contract)] {
		n++
		if p.state != proposalProposed {
			n++
		}
	}
	return n
}

func (c *contractStore) known(workspace, contract string) bool {
	return c.byKey[planKey(workspace, contract)] != nil || len(c.proposals[planKey(workspace, contract)]) > 0
}

func (c *contractStore) contractIDs(workspace string) int {
	n := 0
	for _, m := range c.byKey {
		if m.workspace == workspace {
			n++
		}
	}
	for _, list := range c.proposals {
		if list[0].workspace == workspace && c.byKey[planKey(workspace, list[0].contract)] == nil {
			n++
		}
	}
	return n
}

func (c *contractStore) pendingProposals(workspace string) []*contractProposal {
	out := []*contractProposal{}
	for _, list := range c.proposals {
		for _, p := range list {
			if p.workspace == workspace && p.state == proposalProposed {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].contract+"\x00"+out[a].kind < out[b].contract+"\x00"+out[b].kind })
	return out
}

func (c *contractStore) decide(actor string, record proposalRecord) {
	key := planKey(record.Workspace, record.Contract)
	if record.Decision == proposalProposed {
		p := &contractProposal{kind: record.Kind, workspace: record.Workspace, contract: record.Contract, digest: record.Digest, proposer: actor, state: proposalProposed}
		if record.Terms != nil {
			p.terms = *record.Terms
		}
		if record.Start != nil {
			p.start = *record.Start
		}
		if record.Change != nil {
			p.change = *record.Change
		}
		if record.Policy != nil {
			p.policy = *record.Policy
		}
		if record.Settle != nil {
			p.settle = *record.Settle
		}
		c.proposals[key] = append(c.proposals[key], p)
		return
	}
	p := c.pending(record.Workspace, record.Contract, record.Kind)
	p.state, p.decider, p.reason = record.Decision, actor, record.Reason
}

func (c *contractStore) over(access AccessSettings) (string, string) {
	workspaces := map[string]bool{}
	for _, m := range c.byKey {
		workspaces[m.workspace] = true
	}
	keys := make([]string, 0, len(c.proposals))
	for key, list := range c.proposals {
		workspaces[list[0].workspace] = true
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		list := c.proposals[key]
		if n := c.proposalRecords(list[0].workspace, list[0].contract); n > access.ContractProposals {
			return "contract_proposals", fmt.Sprintf("contract %s has %d proposal records", list[0].contract, n)
		}
	}
	names := make([]string, 0, len(workspaces))
	for ws := range workspaces {
		names = append(names, ws)
	}
	sort.Strings(names)
	for _, ws := range names {
		if n := c.contractIDs(ws); n > access.ContractContracts {
			return "contract_contracts", "workspace " + ws + " has " + strconv.Itoa(n) + " contracts with terms or a lifecycle"
		}
	}
	return "", ""
}

func (s *Server) replayProposal(entry contractEntry) error {
	p := entry.Proposal
	if p.Kind != proposalTerms && p.Kind != proposalStart && p.Kind != proposalChange && p.Kind != proposalPolicy && p.Kind != proposalSettle {
		return fmt.Errorf("an unknown proposal kind %q", p.Kind)
	}
	if p.Workspace != s.bootWorkspace || entry.Contract != nil && (p.Kind != proposalStart || p.Decision != proposalApproved) {
		return fmt.Errorf("a proposal of %s outside the boot workspace or with contract metadata", p.Contract)
	}
	if p.Reason != "" && p.Decision != proposalClosed {
		return fmt.Errorf("a reason on a %s decision of %s", p.Decision, p.Contract)
	}
	pending := s.contracts.pending(p.Workspace, p.Contract, p.Kind)
	var err error
	switch {
	case p.Decision == proposalProposed && p.Kind == proposalStart:
		err = s.proposedStartReplays(entry, pending)
	case p.Decision == proposalProposed && p.Kind != proposalTerms:
		err = s.proposedAmendReplays(entry, pending)
	case p.Decision == proposalProposed:
		err = proposedReplays(entry, pending)
		if err == nil && p.Terms.Revision != s.revisionCount(p.Workspace, p.Contract)+1 {
			err = errors.New("a proposed revision number that does not follow")
		}
	case pending == nil || pending.digest != p.Digest || p.contents() > 0:
		err = errors.New("a decision without its pending proposal")
	case p.Decision == proposalApproved && p.Kind == proposalStart:
		err = startApprovalReplays(entry, pending)
	case p.Decision == proposalApproved && p.Kind != proposalTerms:
		err = amendApprovalReplays(entry, pending)
	case entry.Op != nil:
		err = errors.New("a lifecycle write with a decision other than a start approval")
	case p.Decision == proposalApproved:
		if entry.Actor == pending.proposer || len(entry.Revisions) != 1 || termsDigest(entry.Revisions[0]) != p.Digest {
			err = errors.New("an approval by the proposer or with other terms than proposed")
		}
	case len(entry.Revisions) > 0:
		err = errors.New("a revision without an approval")
	case p.Decision == proposalWithdrawn:
		if entry.Actor != pending.proposer {
			err = errors.New("a withdrawal by another member than the proposer")
		}
	case p.Decision != proposalClosed || p.Reason != requesterLostRight:
		err = fmt.Errorf("an unknown decision %q or closing reason %q", p.Decision, p.Reason)
	}
	if err != nil {
		return fmt.Errorf("%s of %s: %w", p.Kind, p.Contract, err)
	}
	write := ""
	if entry.Op != nil {
		write = entry.Op.Record.Write
	}
	return s.applyContractEntry(entry, p.Workspace, p.Contract, write)
}

func proposedReplays(entry contractEntry, pending *contractProposal) error {
	p := entry.Proposal
	switch {
	case pending != nil:
		return errors.New("a second pending proposal")
	case p.Terms == nil || p.contents() != 1 || len(entry.Revisions) > 0:
		return errors.New("a proposal without its terms or with a revision")
	case p.Terms.Workspace != p.Workspace || p.Terms.Contract != p.Contract:
		return errors.New("terms of another contract")
	case termsDigest(*p.Terms) != p.Digest:
		return errors.New("a digest that does not match the terms")
	}
	return nil
}
