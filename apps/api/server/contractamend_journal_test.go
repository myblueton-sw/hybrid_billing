package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func amendState(f world, a actor, ids []string) string {
	f.t.Helper()
	parts := f.contractReads(a)
	for _, id := range ids {
		for _, p := range f.s.contracts.proposals[planKey(SampleWorkspace, id)] {
			parts = append(parts, strings.Join([]string{p.contract, p.kind, p.digest, p.proposer, p.state, p.decider, p.reason, contractChangeDigest(p.change),
				contractPolicyDigest(p.policy)}, "/"))
		}
		policies, _ := f.s.lifecycles.Policies(SampleWorkspace, id, uint64(len(f.lifecycleRecords(id))))
		for _, p := range policies {
			parts = append(parts, id+" policy "+p.From.String()+" "+string(p.Cycle)+" "+itoa(p.GraceDays))
		}
		parts = append(parts, withoutRevision(f.contract(a, id, "?from=2026-11-01&until=2027-11-01")), withoutRevision(f.contractProposals(a, id)))
	}
	return strings.Join(parts, "\n")
}

func (f world) lifecycleRecords(id string) []contracts.Record {
	records, _ := f.s.lifecycles.Records(SampleWorkspace, id)
	return records
}

func TestChangeAndPolicyRecordsReplayAndArePinned(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	change := ok(t, "change", f.proposeContractChange(root, "sample-contract-01", nil))["digest"].(string)
	ok(t, "approve the change", f.decideAmend(second, changeApprove, "sample-contract-01", change))
	policy := ok(t, "policy", f.proposeContractPolicy(second, "sample-contract-01", nil))["digest"].(string)
	ok(t, "approve the policy", f.decideAmend(root, policyApprove, "sample-contract-01", policy))
	withdrawn := ok(t, "policy of 02", f.proposeContractPolicy(root, "sample-contract-02", nil))["digest"].(string)
	ok(t, "withdraw it", f.decideAmend(root, policyWithdraw, "sample-contract-02", withdrawn))
	ok(t, "a pending renew", f.proposeContractChange(root, "sample-contract-02", map[string]string{"revision": "", "term_end": "2027-09-01"}))
	ids := []string{"sample-contract-01", "sample-contract-02"}
	want := amendState(f, root, ids)
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	kinds := []string{}
	for _, entry := range entries[9:] {
		command := contractCommandOf(t, entry)
		kind := command.Proposal.Kind + ":" + command.Proposal.Decision
		if command.Op != nil {
			kind += "+" + string(command.Op.Record.Kind)
		}
		kinds = append(kinds, kind)
	}
	if got := strings.Join(kinds, " "); got != "change:proposed change:approved+batch policy:proposed policy:approved+policy policy:proposed policy:withdrawn change:proposed" {
		t.Fatalf("records %s", got)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	if got := amendState(g, g.as(AdminLogin), ids); got != want {
		t.Fatalf("after restart\n%s\nwant\n%s", got, want)
	}
	g.must(g.s.Close())
	record := contractChangeRecord{Contract: "c1", Workspace: "ws", Sequence: 3, From: contractDay(2026, 12, 1), Revision: 2, TermEnd: contractDay(2027, 6, 1)}
	if got := contractChangeDigest(record); got != "65b4ea45b5f9e963c9fc0d33e74cd45dda0aaab9cec4d060a20262fb074c6ed0" {
		t.Errorf("change digest %s", got)
	}
	encoded, _ := encodeContractEntry(contractEntry{Actor: "u1", Reason: "r", Proposal: &proposalRecord{Kind: proposalChange, Decision: proposalProposed, Workspace: "ws",
		Contract: "c1", Digest: "d", Change: &record}})
	if string(encoded) != `{"actor":"u1","reason":"r","proposal":{"kind":"change","decision":"proposed","workspace":"ws","contract":"c1","digest":"d","change":{"contract":"c1","workspace":"ws","sequence":3,"from":"2026-12-01","revision":2,"term_end":"2027-06-01"}}}` {
		t.Errorf("change proposal %s", encoded)
	}
	version := contractPolicyRecord{Contract: "c1", Workspace: "ws", Sequence: 3, Policy: *defaultContractPolicy()}
	version.Policy.From = contractDay(2027, 1, 1)
	if got := contractPolicyDigest(version); got != "3212a63094d125de09561c6de2b21e24b5becaf5145da9d42028e866c01ef32a" {
		t.Errorf("policy digest %s", got)
	}
	encoded, _ = encodeContractEntry(contractEntry{Actor: "u1", Reason: "r", Proposal: &proposalRecord{Kind: proposalPolicy, Decision: proposalProposed, Workspace: "ws",
		Contract: "c1", Digest: "d", Policy: &version}})
	if string(encoded) != `{"actor":"u1","reason":"r","proposal":{"kind":"policy","decision":"proposed","workspace":"ws","contract":"c1","digest":"d","policy":{"contract":"c1","workspace":"ws","sequence":3,"policy":{"from":"2027-01-01","day_basis":"actual_days","suspended":"skip_suspended","remainder":"credit_on_approval","grace_days":60,"billing_cycle":"monthly"}}}}` {
		t.Errorf("policy proposal %s", encoded)
	}
}

func TestADamagedChangeOrPolicyRecordStopsTheStart(t *testing.T) {
	at := time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)
	approval := func(p contractEntry) contractEntry {
		decision := &proposalRecord{Kind: p.Proposal.Kind, Decision: proposalApproved, Workspace: p.Proposal.Workspace, Contract: p.Proposal.Contract, Digest: p.Proposal.Digest}
		record := contracts.Record{At: at, Write: "cw-x", State: contracts.NoSettlement}
		if c := p.Proposal.Change; c != nil {
			record.Sequence, record.Kind, record.Events = c.Sequence+1, contracts.WriteBatch, []contracts.Event{c.event("ev-x")}
		} else {
			version := p.Proposal.Policy.Policy
			record.Sequence, record.Kind, record.Policy, record.Today = p.Proposal.Policy.Sequence+1, contracts.WritePolicy, &version, contractDay(2026, 11, 16)
		}
		return contractEntry{Actor: SampleAdmin2, Reason: "r", Op: &contracts.Op{Workspace: SampleWorkspace, Contract: p.Proposal.Contract, Record: record}, Proposal: decision}
	}
	cases := map[string]struct {
		policy bool
		damage func(p contractEntry) contractEntry
		reason string
	}{
		"a change approved by the proposer": {false, func(p contractEntry) contractEntry { a := approval(p); a.Actor = p.Actor; return a }, "an approval by the proposer"},
		"another change day": {false, func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.Events[0].From = contractDay(2026, 12, 2)
			return a
		}, "other than the proposed change"},
		"a change after another write": {false, func(p contractEntry) contractEntry { a := approval(p); a.Op.Record.Sequence++; return a }, "other than the proposed change"},
		"another policy": {true, func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.Policy.GraceDays = 1
			return a
		}, "other than the proposed policy"},
		"a policy approval without its write": {true, func(p contractEntry) contractEntry { a := approval(p); a.Op = nil; return a }, "without its lifecycle write"},
		"a policy whose digest does not match": {true, func(p contractEntry) contractEntry {
			p.Proposal.Digest = strings.Repeat("0", 64)
			return p
		}, "a second pending proposal"},
		"a change of another contract": {false, func(p contractEntry) contractEntry {
			c := *p.Proposal.Change
			c.Contract = "sample-contract-02"
			p.Proposal.Change, p.Proposal.Digest = &c, contractChangeDigest(c)
			p.Proposal.Contract = "sample-contract-03"
			return p
		}, "content of another contract"},
		"a change with a policy": {false, func(p contractEntry) contractEntry {
			p.Proposal.Policy, p.Proposal.Contract = &contractPolicyRecord{}, "sample-contract-03"
			return p
		}, "without its content"},
		"a policy of a contract without a lifecycle": {true, func(p contractEntry) contractEntry {
			v := *p.Proposal.Policy
			v.Contract = "no-lifecycle"
			p.Proposal.Policy, p.Proposal.Contract, p.Proposal.Digest = &v, v.Contract, contractPolicyDigest(v)
			return p
		}, "without a lifecycle"},
	}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
		root := f.as(AdminLogin)
		if c.policy {
			ok(t, name, f.proposeContractPolicy(root, "sample-contract-01", nil))
		} else {
			ok(t, name, f.proposeContractChange(root, "sample-contract-01", nil))
		}
		f.must(f.s.Close())
		entries := contractJournalEntries(t, dir)
		appendContractRecord(t, dir, recordContractCommand, c.damage(contractCommandOf(t, entries[len(entries)-1])))
		s, err := startContracts(t, dir, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: %v", name, err)
		}
		if s.contractLog != nil || len(s.contracts.proposals) != 0 {
			t.Errorf("%s: a failed start kept partial contract state", name)
		}
	}
}
