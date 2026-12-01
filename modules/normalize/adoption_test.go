package normalize

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func bare(entries []Entry) []Entry {
	out := make([]Entry, len(entries))
	for index, entry := range entries {
		entry.Meaning, entry.Unit, entry.Sign, entry.SourceRef = "", "", "", ""
		out[index] = entry
	}
	return out
}

func TestEntriesStateTheirMeaning(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.DeclareTarget(testTarget()); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		change func([]Entry)
		want   error
	}{
		"a cost entry without meaning":     {func(e []Entry) { e[0].Meaning, e[0].Unit, e[0].Sign, e[0].SourceRef = "", "", "", "" }, ErrRejected},
		"a cost entry with half a meaning": {func(e []Entry) { e[0].Unit = "" }, ErrInvalid},
		"an unknown sign":                  {func(e []Entry) { e[0].Sign = "negative" }, ErrInvalid},
		"a malformed source reference":     {func(e []Entry) { e[3].SourceRef = "column Usage" }, ErrInvalid},
		"a meaning on a missing field":     {func(e []Entry) { e[2].Meaning, e[2].Unit, e[2].Sign, e[2].SourceRef = "m", "u", PositiveCharge, "r" }, ErrInvalid},
		"a sale source into a cost field":  {func(e []Entry) { e[0].SourceCost = Sale }, ErrRejected},
	}
	for name, c := range cases {
		entries := testEntries()
		c.change(entries)
		before := h.r.dump()
		_, err := h.r.DeclareMapping(mapping, 0, entries)
		wantErr(t, err, c.want, name)
		h.unchanged(before, name)
	}
	plain := testEntries()
	plain[3].Meaning, plain[3].Unit, plain[3].Sign, plain[3].SourceRef = "", "", "", ""
	if number, err := h.r.DeclareMapping(mapping, 0, plain); err != nil || number != 1 {
		t.Fatal("a quantity entry may omit its meaning", number, err)
	}
	view, err := h.r.Revision(mapping, 1)
	if err != nil || view.Entries[0].Meaning != "synthetic-billed" || view.Entries[0].Sign != PositiveCharge || view.Entries[0].SourceRef != "column:BilledCost" {
		t.Fatalf("%+v %v", view.Entries[0], err)
	}
	_, err = h.r.DeclareRecordedMapping(mapping, 1, testEntries())
	wantErr(t, err, ErrInvalid, "a recorded revision states no meaning")
	if number, err := h.r.DeclareRecordedMapping(mapping, 1, bare(testEntries())); err != nil || number != 2 {
		t.Fatal("a revision recorded before meanings", number, err)
	}
	if number, err := h.r.DeclareMapping(mapping, 2, plain); err != nil || number != 3 {
		t.Fatal("the meaning is part of the revision", number, err)
	}
}

func TestMeaningsEnterTheEncodingOnlyWhenStated(t *testing.T) {
	old, err := json.Marshal(bare(testEntries())[:1])
	if err != nil {
		t.Fatal(err)
	}
	if string(old) != `[{"Field":"billed","Source":"BilledCost","SourceKind":"cost","SourceCost":"billed","Transform":"copy","Power":0,"Missing":""}]` {
		t.Fatalf("an entry without meaning encodes differently: %s", old)
	}
	stated, err := json.Marshal(testEntries()[:1])
	if err != nil {
		t.Fatal(err)
	}
	if string(stated) != strings.TrimSuffix(string(old), "}]")+`,"Meaning":"synthetic-billed","Unit":"as-stated","Sign":"positive_is_charge","SourceRef":"column:BilledCost"}]` {
		t.Fatalf("the meaning is not encoded: %s", stated)
	}
}

func TestAdoptionNeedsTwoEntitledPersons(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.DeclareTarget(testTarget()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.DeclareMapping(mapping, 0, fullEntries()); err != nil {
		t.Fatal(err)
	}
	_, err := h.r.ProposeAdoption("ws1", mapping, 2, "alice")
	wantErr(t, err, ErrNotFound, "an undeclared revision")
	for name, call := range map[string]func() error{
		"workspace": func() error { _, err := h.r.ProposeAdoption("", mapping, 1, "alice"); return err },
		"proposer":  func() error { _, err := h.r.ProposeAdoption("ws1", mapping, 1, "a lice"); return err },
		"revision":  func() error { _, err := h.r.ProposeAdoption("ws1", mapping, 0, "alice"); return err },
		"no check":  func() error { _, err := h.r.ApproveAdoption("ws1", mapping, 1, "bob", nil); return err },
		"approver":  func() error { _, err := h.r.ApproveAdoption("ws1", mapping, 1, "", allowed); return err },
	} {
		wantErr(t, call(), ErrInvalid, name)
	}
	_, err = h.r.ApproveAdoption("ws1", mapping, 1, "bob", allowed)
	wantErr(t, err, ErrNotFound, "nothing proposed")
	proposed, err := h.r.ProposeAdoption("ws1", mapping, 1, "alice")
	if err != nil || proposed.State != AdoptionProposed || proposed.Proposer != "alice" || !proposed.Proposed.Equal(start) {
		t.Fatalf("%+v %v", proposed, err)
	}
	if again, err := h.r.ProposeAdoption("ws1", mapping, 1, "alice"); err != nil || again != proposed {
		t.Fatal("an identical proposal repeats", err)
	}
	_, err = h.r.ProposeAdoption("ws1", mapping, 1, "carol")
	wantErr(t, err, ErrConflict, "another proposer")
	before := h.r.dump()
	_, err = h.r.ApproveAdoption("ws1", mapping, 1, "alice", allowed)
	wantErr(t, err, ErrRejected, "self-approval")
	lost := func(actor string) bool { return actor != "alice" }
	_, err = h.r.ApproveAdoption("ws1", mapping, 1, "bob", lost)
	wantErr(t, err, ErrRejected, "a proposer who lost the right")
	unentitled := func(actor string) bool { return actor != "bob" }
	_, err = h.r.ApproveAdoption("ws1", mapping, 1, "bob", unentitled)
	wantErr(t, err, ErrRejected, "an approver without the right")
	_, err = h.r.ApproveAdoption("ws1", mapping, 2, "bob", allowed)
	wantErr(t, err, ErrConflict, "another revision")
	_, err = h.r.ApproveAdoption("ws2", mapping, 1, "bob", allowed)
	wantErr(t, err, ErrNotFound, "another workspace")
	h.unchanged(before, "refused approvals")
	if adopted, pending, err := h.r.Adoption("ws1", mapping); err != nil || adopted != nil || pending == nil || *pending != proposed {
		t.Fatal(adopted, pending, err)
	}
	h.clock.advance(60e9)
	adopted, err := h.r.ApproveAdoption("ws1", mapping, 1, "bob", allowed)
	if err != nil || adopted.State != AdoptionAdopted || adopted.Approver != "bob" || adopted.Proposer != "alice" || !adopted.Adopted.Equal(start.Add(60e9)) {
		t.Fatalf("%+v %v", adopted, err)
	}
	if again, err := h.r.ApproveAdoption("ws1", mapping, 1, "bob", allowed); err != nil || again != adopted {
		t.Fatal("an identical approval repeats", err)
	}
	if held, pending, err := h.r.Adoption("ws1", mapping); err != nil || held == nil || *held != adopted || pending != nil {
		t.Fatal(held, pending, err)
	}
	if again, err := h.r.ProposeAdoption("ws1", mapping, 1, "carol"); err != nil || again != adopted {
		t.Fatal("proposing the adopted revision", err)
	}
	if held, pending, err := h.r.Adoption("ws2", mapping); err != nil || held != nil || pending != nil {
		t.Fatal("another workspace sees the adoption", held, pending, err)
	}
}

func TestOpenUsesOnlyTheAdoptedRevision(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(testEntries())
	if _, err := h.r.DeclareMapping(mapping, 1, fullEntries()); err != nil {
		t.Fatal(err)
	}
	newer := spec("r2", 1, 1)
	newer.Revision = 2
	before := h.r.dump()
	_, err := h.r.Open(newer)
	wantErr(t, err, ErrRejected, "the latest revision without an adoption")
	_, err = h.r.Open(in("ws2", spec("r1", 1, 1)))
	wantErr(t, err, ErrRejected, "a workspace that adopted nothing")
	h.unchanged(before, "unadopted opens")
	h.adopt("ws2", mapping, 2)
	_, err = h.r.Open(newer)
	wantErr(t, err, ErrRejected, "another workspace's adoption")
	_, err = h.r.Open(in("ws2", spec("r1", 1, 1)))
	wantErr(t, err, ErrRejected, "ws2 adopted the newer revision only")
	h.open(spec("r1", 1, 1))
	h.open(in("ws2", newer))
	h.adopt("ws1", mapping, 2)
	_, err = h.r.Open(spec("r3", 1, 1))
	wantErr(t, err, ErrRejected, "the earlier adoption was replaced")
	if state, err := h.r.Open(spec("r1", 1, 1)); err != nil || state != Open {
		t.Fatal("a run keeps the revision it was opened on", state, err)
	}
	h.open(newer)
}

func TestConcurrentApprovalsAdoptOnce(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.DeclareTarget(testTarget()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.DeclareMapping(mapping, 0, fullEntries()); err != nil {
		t.Fatal(err)
	}
	for round := 0; round < 20; round++ {
		workspace := fmt.Sprintf("ws%d", round)
		if _, err := h.r.ProposeAdoption(workspace, mapping, 1, "alice"); err != nil {
			t.Fatal(err)
		}
		var wait sync.WaitGroup
		var adopted, conflicts atomic.Int64
		for worker := 0; worker < 6; worker++ {
			wait.Add(1)
			go func(worker int) {
				defer wait.Done()
				_, err := h.r.ApproveAdoption(workspace, mapping, 1, fmt.Sprintf("approver-%d", worker), allowed)
				switch err {
				case nil:
					adopted.Add(1)
				case ErrConflict, ErrNotFound:
					conflicts.Add(1)
				}
			}(worker)
		}
		wait.Wait()
		held, pending, err := h.r.Adoption(workspace, mapping)
		if err != nil || held == nil || pending != nil || adopted.Load() != 1 || adopted.Load()+conflicts.Load() != 6 {
			t.Fatal(workspace, held, pending, adopted.Load(), conflicts.Load(), err)
		}
	}
}

func TestTheProposerWithdrawsAStaleProposal(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(testEntries())
	if _, err := h.r.DeclareMapping(mapping, 1, fullEntries()); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeAdoption("ws1", mapping, 2, "alice"); err != nil {
		t.Fatal(err)
	}
	_, err := h.r.ProposeAdoption("ws1", mapping, 2, "carol")
	wantErr(t, err, ErrConflict, "a stale proposal blocks the key")
	before := h.r.dump()
	for name, c := range map[string]struct {
		ws       string
		revision uint64
		actor    string
		want     error
	}{
		"another person":    {"ws1", 2, "carol", ErrRejected},
		"another revision":  {"ws1", 1, "alice", ErrConflict},
		"another workspace": {"ws2", 2, "alice", ErrNotFound},
		"no proposer":       {"ws1", 2, "", ErrInvalid},
	} {
		wantErr(t, h.r.WithdrawAdoption(c.ws, mapping, c.revision, c.actor), c.want, name)
	}
	h.unchanged(before, "refused withdrawals")
	if err := h.r.WithdrawAdoption("ws1", mapping, 2, "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.WithdrawAdoption("ws1", mapping, 2, "alice"), ErrNotFound, "withdrawn twice")
	_, err = h.r.ApproveAdoption("ws1", mapping, 2, "bob", allowed)
	wantErr(t, err, ErrNotFound, "approving a withdrawn proposal")
	if held, pending, err := h.r.Adoption("ws1", mapping); err != nil || pending != nil || held == nil || held.Revision != 1 {
		t.Fatal("the adopted revision stays", held, pending, err)
	}
	if _, err := h.r.ProposeAdoption("ws1", mapping, 2, "carol"); err != nil {
		t.Fatal("the key is free again", err)
	}
}
