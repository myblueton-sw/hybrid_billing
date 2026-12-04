package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func forgedContractJournal(t *testing.T) (string, uint64, []contractEntry) {
	t.Helper()
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
	f.settleableContract03()
	seq, err := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-03")
	f.must(err)
	f.must(f.s.Close())
	var commands []contractEntry
	for _, entry := range contractJournalEntries(t, dir) {
		if entry.Kind == recordContractCommand {
			commands = append(commands, contractCommandOf(t, entry))
		}
	}
	return dir, seq, commands
}

func forgedSettle(actor string, seq uint64) contractEntry {
	record := contracts.Record{Sequence: seq + 1, At: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), Write: "cw-forged", Kind: contracts.WriteSettle,
		AsOf: contractDay(2026, 11, 30), State: contracts.Settled}
	return contractEntry{Actor: actor, Reason: "r", Op: &contracts.Op{Workspace: SampleWorkspace, Contract: "sample-contract-03", Record: record}}
}

func TestAProposalLessSettlementPolicyOrStartByAMemberStopsTheStart(t *testing.T) {
	cases := map[string]struct {
		forge  func(seq uint64, commands []contractEntry) contractEntry
		reason string
	}{
		"settlement": {func(seq uint64, _ []contractEntry) contractEntry { return forgedSettle(SampleAdmin, seq) }, "a settlement of sample-contract-03 by " + SampleAdmin},
		"policy version": {func(seq uint64, _ []contractEntry) contractEntry {
			policy := *defaultContractPolicy()
			policy.From = contractDay(2027, 1, 1)
			record := contracts.Record{Sequence: seq + 1, At: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), Write: "cw-forged", Kind: contracts.WritePolicy, Policy: &policy,
				Today: contractDay(2026, 11, 30)}
			return contractEntry{Actor: SampleAdmin2, Reason: "r", Op: &contracts.Op{Workspace: SampleWorkspace, Contract: "sample-contract-03", Record: record}}
		}, "a policy version of sample-contract-03 by " + SampleAdmin2},
		"start": {func(_ uint64, commands []contractEntry) contractEntry {
			first := commands[0]
			op := *first.Op
			op.Contract = "forged-contract"
			revisions := append([]revisionRecord(nil), first.Revisions...)
			for i := range revisions {
				revisions[i].Contract = "forged-contract"
			}
			return contractEntry{Actor: SampleAdmin, Reason: "r", Op: &op, Contract: first.Contract, Revisions: revisions}
		}, "a start of forged-contract by " + SampleAdmin},
		"terms change": {func(seq uint64, _ []contractEntry) contractEntry {
			change := contracts.Event{ID: "ev-forged", Kind: contracts.Change, From: contractDay(2026, 12, 1), Revision: 1}
			record := contracts.Record{Sequence: seq + 1, At: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC), Write: "cw-forged", Kind: contracts.WriteBatch,
				Events: []contracts.Event{change}}
			return contractEntry{Actor: SampleAdmin, Reason: "r", Op: &contracts.Op{Workspace: SampleWorkspace, Contract: "sample-contract-01", Record: record}}
		}, "a terms change of sample-contract-01 by " + SampleAdmin},
	}
	for name, c := range cases {
		dir, seq, commands := forgedContractJournal(t)
		if commands[0].Actor != contractSeedActor || commands[0].Op.Record.Sequence != 1 || commands[0].Contract == nil {
			t.Fatalf("the first command is not a seed start: %+v", commands[0])
		}
		appendContractRecord(t, dir, recordContractCommand, c.forge(seq, commands))
		s, err := startContracts(t, dir, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.reason+" without an approved proposal") {
			t.Errorf("%s: %v", name, err)
		}
		if s.contractLog != nil {
			t.Errorf("%s: a refused start kept the contracts journal open", name)
		}
	}
}

func TestTheSeedBatchReplaysAndASeedWriteOutsideItStopsTheStart(t *testing.T) {
	dir, seq, commands := forgedContractJournal(t)
	settles := 0
	for _, c := range commands {
		if c.Actor == contractSeedActor && c.Op != nil && c.Op.Record.Kind == contracts.WriteSettle {
			settles++
		}
	}
	if settles == 0 {
		t.Fatal("the seed batch holds no settlement to replay")
	}
	s, err := startContracts(t, dir, nil)
	if err != nil {
		t.Fatalf("the seed batch followed by live writes no longer replays: %v", err)
	}
	if s.contracts.get(SampleWorkspace, "sample-contract-03") == nil {
		t.Fatal("the seeded contracts were not restored")
	}
	appendContractRecord(t, dir, recordContractCommand, forgedSettle(contractSeedActor, seq))
	if _, err := startContracts(t, dir, nil); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "a seed write outside the seed batch") {
		t.Errorf("a seed-actor settlement after a member's write: %v", err)
	}
}

func TestOnlyTheSeedBatchMayCarryTheSeedActor(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	first := contractCommandOf(t, entries[1])
	other := first
	other.Reason = "not the seed"
	if err := f.s.replayContractEntry(other, true); err == nil || !strings.Contains(err.Error(), "outside the seed batch") {
		t.Errorf("a seed-actor write with another reason: %v", err)
	}
	if err := f.s.replayContractEntry(first, false); err == nil || !strings.Contains(err.Error(), "outside the seed batch") {
		t.Errorf("a seed-actor write after the seed batch: %v", err)
	}
	proposing := contractEntry{Actor: contractSeedActor, Reason: contractSeedReason, Proposal: &proposalRecord{Kind: proposalSettle, Decision: proposalProposed}}
	if err := f.s.replayContractEntry(proposing, true); err == nil || !strings.Contains(err.Error(), "outside the seed batch") {
		t.Errorf("a seed-actor proposal: %v", err)
	}
}

func TestProposalLessReplayIsJudgedOnlyForSettlementPolicyFirstWritesAndChanges(t *testing.T) {
	op := func(kind contracts.WriteKind, sequence uint64) *contracts.Op {
		return &contracts.Op{Workspace: SampleWorkspace, Contract: "c", Record: contracts.Record{Kind: kind, Sequence: sequence}}
	}
	for _, kind := range []contracts.WriteKind{contracts.WriteBatch, contracts.WriteEvidence, contracts.WriteReopen, contracts.WriteVoid} {
		if err := proposalLessReplays(contractEntry{Actor: SampleAdmin, Op: op(kind, 2)}); err != nil {
			t.Errorf("a single-person %s write is refused: %v", kind, err)
		}
	}
	changed := op(contracts.WriteBatch, 2)
	changed.Record.Events = []contracts.Event{{Kind: contracts.Renew}, {Kind: contracts.Change}}
	renewed := op(contracts.WriteBatch, 2)
	renewed.Record.Events = []contracts.Event{{Kind: contracts.Renew}, {Kind: contracts.Suspend}}
	if err := proposalLessReplays(contractEntry{Actor: SampleAdmin, Op: renewed}); err != nil {
		t.Errorf("a single-person renew is refused: %v", err)
	}
	for _, o := range []*contracts.Op{op(contracts.WriteSettle, 2), op(contracts.WritePolicy, 2), op(contracts.WriteBatch, 1), changed} {
		if proposalLessReplays(contractEntry{Actor: SampleAdmin, Op: o}) == nil {
			t.Errorf("a member's proposal-less %s write at %d is accepted", o.Record.Kind, o.Record.Sequence)
		}
	}
	for _, o := range []*contracts.Op{op(contracts.WriteSettle, 3), op(contracts.WriteEvidence, 2), op(contracts.WriteBatch, 1)} {
		if err := proposalLessReplays(contractEntry{Actor: contractSeedActor, Op: o}); err != nil {
			t.Errorf("the seed's %s write at %d is refused: %v", o.Record.Kind, o.Record.Sequence, err)
		}
	}
	seededChange := op(contracts.WriteBatch, 1)
	seededChange.Record.Events = []contracts.Event{{Kind: contracts.Start}, {Kind: contracts.Change}}
	if err := proposalLessReplays(contractEntry{Actor: contractSeedActor, Op: seededChange}); err != nil {
		t.Errorf("the seed's first write with a change is refused: %v", err)
	}
	for _, o := range []*contracts.Op{op(contracts.WritePolicy, 2), op(contracts.WriteBatch, 2), op(contracts.WriteReopen, 2), op(contracts.WriteVoid, 2), changed} {
		if proposalLessReplays(contractEntry{Actor: contractSeedActor, Op: o}) == nil {
			t.Errorf("a seed-actor %s write at %d the seed batch never writes is accepted", o.Record.Kind, o.Record.Sequence)
		}
	}
}
