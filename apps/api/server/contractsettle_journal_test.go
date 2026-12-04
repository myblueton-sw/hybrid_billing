package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func settleState(f world, a actor, ids []string) string {
	f.t.Helper()
	parts := []string{amendState(f, a, ids)}
	for _, id := range ids {
		for _, p := range f.s.contracts.proposals[planKey(SampleWorkspace, id)] {
			parts = append(parts, p.contract+"/"+p.kind+"/"+p.state+"/"+contractSettleDigest(p.settle))
		}
	}
	return strings.Join(parts, "\n")
}

func TestSettlementRecordsReplayAndArePinned(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	id := "sample-contract-03"
	root, second := f.settleableContract03()
	withdrawn := ok(t, "propose", f.proposeSettle(root, id, "2026-11-30"))["digest"].(string)
	ok(t, "withdraw", f.decideAmend(root, settleWithdraw, id, withdrawn))
	digest := ok(t, "propose again", f.proposeSettle(second, id, "2026-11-30"))["digest"].(string)
	ok(t, "approve", f.decideAmend(root, settleApprove, id, digest))
	ok(t, "reopen", f.run(root, "contract.reopen", id, map[string]string{"reason": "late_source"}))
	ok(t, "a new held reference", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03d"), "covered_until": "2026-10-01"}))
	ok(t, "a pending settlement", f.proposeSettle(root, id, "2026-11-30"))
	ids := []string{id}
	want := settleState(f, root, ids)
	f.must(f.s.Close())
	kinds := []string{}
	for _, entry := range contractJournalEntries(t, dir) {
		if entry.Kind != recordContractCommand {
			continue
		}
		command := contractCommandOf(t, entry)
		if command.Proposal == nil || command.Proposal.Kind != proposalSettle {
			continue
		}
		kind := command.Proposal.Decision
		if command.Op != nil {
			kind += "+" + string(command.Op.Record.Kind)
		}
		kinds = append(kinds, kind)
	}
	if got := strings.Join(kinds, " "); got != "proposed withdrawn proposed approved+settle proposed" {
		t.Fatalf("settlement records %s", got)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	g.advance(14 * 24 * time.Hour)
	g.held("final-03")
	g.held("final-03d")
	if got := settleState(g, g.as(AdminLogin), ids); got != want {
		t.Fatalf("after restart\n%s\nwant\n%s", got, want)
	}
	g.must(g.s.Close())
	record := contractSettleRecord{Contract: "c1", Workspace: "ws", Sequence: 3, AsOf: contractDay(2026, 11, 30)}
	if got := contractSettleDigest(record); got != "3b2323d4733631e9ef14f6f6675e1e77294b407dd5b774d19e698ada7d78b96a" {
		t.Errorf("settle digest %s", got)
	}
	encoded, _ := encodeContractEntry(contractEntry{Actor: "u1", Reason: "r", Proposal: &proposalRecord{Kind: proposalSettle, Decision: proposalProposed, Workspace: "ws",
		Contract: "c1", Digest: "d", Settle: &record}})
	if string(encoded) != `{"actor":"u1","reason":"r","proposal":{"kind":"settle","decision":"proposed","workspace":"ws","contract":"c1","digest":"d","settle":{"contract":"c1","workspace":"ws","sequence":3,"as_of":"2026-11-30"}}}` {
		t.Errorf("settle proposal %s", encoded)
	}
}

func TestADamagedSettlementRecordStopsTheStart(t *testing.T) {
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	approval := func(p contractEntry) contractEntry {
		decision := &proposalRecord{Kind: proposalSettle, Decision: proposalApproved, Workspace: p.Proposal.Workspace, Contract: p.Proposal.Contract, Digest: p.Proposal.Digest}
		settle := p.Proposal.Settle
		record := contracts.Record{Sequence: settle.Sequence + 1, At: at, Write: "cw-x", Kind: contracts.WriteSettle, AsOf: settle.AsOf, State: contracts.Settled}
		return contractEntry{Actor: SampleAdmin2, Reason: "r", Op: &contracts.Op{Workspace: SampleWorkspace, Contract: p.Proposal.Contract, Record: record}, Proposal: decision}
	}
	cases := map[string]struct {
		damage func(p contractEntry) contractEntry
		reason string
	}{
		"approved by the proposer": {func(p contractEntry) contractEntry { a := approval(p); a.Actor = p.Actor; return a }, "an approval by the proposer"},
		"another as_of": {func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.AsOf = contractDay(2026, 11, 29)
			return a
		}, "other than the proposed settlement"},
		"after another write": {func(p contractEntry) contractEntry { a := approval(p); a.Op.Record.Sequence++; return a }, "other than the proposed settlement"},
		"a reopening instead": {func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.Kind, a.Op.Record.AsOf, a.Op.Record.Reopen = contracts.WriteReopen, contracts.Day{}, contracts.LateSource
			return a
		}, "other than the proposed settlement"},
		"an evidence write with the proposed day": {func(p contractEntry) contractEntry {
			a := approval(p)
			a.Op.Record.Kind = contracts.WriteEvidence
			return a
		},
			"other than the proposed settlement"},
		"without its write": {func(p contractEntry) contractEntry { a := approval(p); a.Op = nil; return a }, "without its lifecycle write"},
		"a digest that does not match": {func(p contractEntry) contractEntry {
			p.Proposal.Digest = strings.Repeat("0", 64)
			return p
		}, "a second pending proposal"},
		"a settlement of another contract": {func(p contractEntry) contractEntry {
			s := *p.Proposal.Settle
			s.Contract = "sample-contract-02"
			p.Proposal.Settle, p.Proposal.Digest, p.Proposal.Contract = &s, contractSettleDigest(s), "sample-contract-01"
			return p
		}, "content of another contract"},
		"a settlement with a policy": {func(p contractEntry) contractEntry {
			p.Proposal.Policy, p.Proposal.Contract = &contractPolicyRecord{}, "sample-contract-01"
			return p
		}, "without its content"},
	}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
		root, _ := f.settleableContract03()
		ok(t, name, f.proposeSettle(root, "sample-contract-03", "2026-11-30"))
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

func TestSettlementRecordsFitTheirCapacityClass(t *testing.T) {
	id := func(c string) string { return strings.Repeat(c, 128) }
	reason := strings.Repeat(`"`, maxRationale)
	far := contractDay(9999, 12, 31)
	digest := strings.Repeat("d", 64)
	settle := contractSettleRecord{Contract: id("c"), Workspace: id("w"), Sequence: ^uint64(0), AsOf: far}
	record := contracts.Record{Sequence: ^uint64(0), At: time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC), Write: id("x"), Kind: contracts.WriteSettle, AsOf: far,
		State: contracts.Settled}
	entries := map[string]contractEntry{
		"settle proposal": {Actor: id("a"), Reason: reason, Proposal: &proposalRecord{Kind: proposalSettle, Decision: proposalProposed, Workspace: id("w"), Contract: id("c"),
			Digest: digest, Settle: &settle}},
		"settle approval": {Actor: id("a"), Reason: reason, Proposal: &proposalRecord{Kind: proposalSettle, Decision: proposalApproved, Workspace: id("w"), Contract: id("c"),
			Digest: digest}, Op: &contracts.Op{Workspace: id("w"), Contract: id("c"), Record: record}},
	}
	for batch := 1; batch <= 64; batch++ {
		log := &contractJournal{batch: batch}
		for name, entry := range entries {
			encoded, err := encodeContractEntry(entry)
			if err != nil {
				t.Fatal(err)
			}
			if maximum := log.maximum(entry); maximum != contractStartMaximum || len(encoded) > maximum || reservable(entry) {
				t.Fatalf("batch %d %s: %d bytes, maximum %d", batch, name, len(encoded), maximum)
			}
			if batch == 8 {
				t.Logf("%s: %d bytes of %d", name, len(encoded), contractStartMaximum)
			}
		}
	}
}
