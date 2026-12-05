package costpool

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

var (
	charge  = Consumer{Kind: ChargeBasis, ID: "candidate-1"}
	sale    = Consumer{Kind: CostOfSale, ID: "run-1"}
	balance = Consumer{Kind: PoolBalance, ID: "run-2"}
	gone    = Stranded{ConsumerMissing: true, ClaimsClear: true}
)

func used(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	h.put(1, cost("fee", Facility, "1000"))
	h.basis(1, shares("50", "20", "20", "10"))
	h.record(1)
	return h
}

func (h *harness) use(number int, consumer Consumer, targets ...string) Counted {
	h.t.Helper()
	out, err := h.r.UseShares("ws1", "dc-1", number, targets, consumer, "operator-1")
	if err != nil {
		h.t.Fatalf("use %v: %v", consumer, err)
	}
	return out
}

func TestASharePerKeyHasOneUse(t *testing.T) {
	h := used(t)
	_, sequence := h.counting(10)
	if got := h.use(1, charge, "t2", "t1"); got.Version != 1 || got.Sequence != sequence {
		t.Fatalf("%+v %d", got, sequence)
	}
	before := h.r.dump()
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, []string{"t1"}, sale, "operator-1")), ErrShareInUse, "cost of sale on a used share")
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, []string{"t2"}, Consumer{Kind: ChargeBasis, ID: "candidate-2"}, "operator-1")), ErrShareInUse, "a second charge basis")
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, nil, balance, "operator-1")), ErrShareInUse, "a pool balance over a used share")
	h.unchanged(before, "refused uses")
	if got := h.use(1, charge, "t1", "t2"); got.Sequence != sequence {
		t.Fatal("a repeat returns the recorded sequence")
	}
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, []string{"t1"}, charge, "operator-1")), ErrConflict, "the consumer with other shares")
	for name, targets := range map[string][]string{"msp": {"t3"}, "unattributed": {"t4"}, "an organisation and msp": {"t1", "t3"}, "outside the basis": {"t9"}} {
		wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, targets, sale, "operator-1")), ErrRejected, name)
		if name != "outside the basis" {
			wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, targets, Consumer{Kind: ChargeBasis, ID: "c9"}, "operator-1")), ErrRejected, "charge basis on "+name)
		}
	}
	h.unchanged(before, "refused bearers")
	page, err := h.r.Uses("ws1", "dc-1", 1)
	if err != nil || len(page) != 2 || page[0].Target != "t1" || page[1].Target != "t2" || page[0].Consumer != charge || page[0].Sequence != sequence || page[0].Actor != "operator-1" {
		t.Fatalf("%+v %v", page, err)
	}
	if got, proposer, err := h.r.UseOf("ws1", charge); err != nil || len(got) != 2 || proposer != "" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, _, err := h.r.UseOf("ws1", sale); !errors.Is(err, ErrNotFound) {
		t.Fatal("no use", err)
	}
	if released, err := h.r.ReleaseShares("ws1", charge, "server"); err != nil || len(released.Uses) != 2 || released.Actor != "server" || released.Reason != ConsumerEvent || released.Consumer != charge {
		t.Fatal(released, err)
	}
	if released, err := h.r.ReleaseShares("ws1", charge, "server"); err != nil || len(released.Uses) != 0 {
		t.Fatal("a repeated release", released, err)
	}
	taken := h.use(1, balance)
	if page, _ := h.r.Uses("ws1", "dc-1", 1); len(page) != 4 || taken.Sequence != sequence {
		t.Fatalf("a pool balance takes the whole version: %+v", page)
	}
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, []string{"t1"}, charge, "operator-1")), ErrShareInUse, "a share under a pool balance")
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
}

func TestUseForms(t *testing.T) {
	h := used(t)
	before := h.r.dump()
	for name, c := range map[string]struct {
		targets  []string
		consumer Consumer
		number   int
		want     error
	}{
		"a kind":                 {[]string{"t1"}, Consumer{Kind: "fee", ID: "x"}, 1, ErrInvalid},
		"a consumer form":        {[]string{"t1"}, Consumer{Kind: ChargeBasis, ID: "x y"}, 1, ErrInvalid},
		"no targets":             {nil, charge, 1, ErrInvalid},
		"targets of a balance":   {[]string{"t1"}, balance, 1, ErrInvalid},
		"a target twice":         {[]string{"t1", "t1"}, charge, 1, ErrInvalid},
		"a target form":          {[]string{"t 1"}, charge, 1, ErrInvalid},
		"no version":             {[]string{"t1"}, charge, 2, ErrNotFound},
		"version zero":           {[]string{"t1"}, charge, 0, ErrInvalid},
		"targets over the bound": {[]string{"a", "b", "c", "d", "e", "f", "g"}, charge, 1, ErrLimit},
	} {
		wantErr(t, second(h.r.UseShares("ws1", "dc-1", c.number, c.targets, c.consumer, "operator-1")), c.want, name)
	}
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, []string{"t1"}, charge, "")), ErrInvalid, "no actor")
	wantErr(t, second(h.r.ReleaseShares("ws1", Consumer{}, "server")), ErrInvalid, "release form")
	wantErr(t, second(h.r.Uses("ws1", "dc-1", 9)), ErrNotFound, "uses of no version")
	h.unchanged(before, "forms")
}

func TestOnlyACurrentVersionIsUsed(t *testing.T) {
	h := used(t)
	h.open(header(2, 10, 0))
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 2, []string{"t1"}, charge, "operator-1")), ErrRejected, "a draft")
	h.fill(header(3, 10, 1), "2000")
	h.record(3)
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, []string{"t1"}, charge, "operator-1")), ErrRejected, "a superseded version")
	if err := h.r.Withdraw("ws1", "dc-1", 2, ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 2, []string{"t1"}, charge, "operator-1")), ErrRejected, "a withdrawn version")
	h.use(3, charge, "t1")
}

func TestAUsedVersionIsNeitherWithdrawnNorSuperseded(t *testing.T) {
	h := used(t)
	h.use(1, sale, "t1")
	h.fill(header(2, 10, 1), "2000")
	before := h.r.dump()
	wantErr(t, h.r.Withdraw("ws1", "dc-1", 1, EnteredInError, "operator-1"), ErrShareInUse, "withdraw")
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 2, approved)), ErrShareInUse, "supersede")
	h.unchanged(before, "refused while used")
	if got, _ := h.counting(10); got != 1 {
		t.Fatal("still counting", got)
	}
	if _, err := h.r.ReleaseShares("ws1", sale, "server"); err != nil {
		t.Fatal(err)
	}
	h.record(2)
	h.use(2, sale, "t1")
	wantErr(t, h.r.Withdraw("ws1", "dc-1", 2, ByOperator, "operator-1"), ErrShareInUse, "withdraw the successor")
	h.r.ReleaseShares("ws1", sale, "server")
	if err := h.r.Withdraw("ws1", "dc-1", 2, ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
}

func TestTheShareKeyIsIndependentOfTheVersion(t *testing.T) {
	h := used(t)
	h.use(1, charge, "t1")
	h.r.ReleaseShares("ws1", charge, "server")
	h.fill(header(2, 10, 1), "2000")
	h.record(2)
	h.use(2, sale, "t1")
	if page, _ := h.r.Uses("ws1", "dc-1", 1); len(page) != 0 {
		t.Fatalf("a superseded version lists no use: %+v", page)
	}
	h.whole(header(3, 11, 0), "500")
	h.use(3, Consumer{Kind: ChargeBasis, ID: "november"}, "t1")
}

func TestAStrandedUseIsReleasedByTwoPersons(t *testing.T) {
	h := used(t)
	h.use(1, charge, "t1", "t2")
	before := h.r.dump()
	for name, facts := range map[string]Stranded{"the consumer exists": {ClaimsClear: true}, "a claim depends on it": {ConsumerMissing: true}, "neither": {}} {
		wantErr(t, h.r.ProposeRelease("ws1", charge, facts, "proposer-1"), ErrNotStranded, name)
	}
	wantErr(t, h.r.ProposeRelease("ws1", sale, gone, "proposer-1"), ErrNotFound, "no use")
	wantErr(t, h.r.ProposeRelease("ws9", charge, gone, "proposer-1"), ErrNotFound, "another workspace")
	wantErr(t, h.r.ProposeRelease("ws1", charge, gone, ""), ErrInvalid, "no actor")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "approver-1")), ErrRejected, "no proposal")
	h.unchanged(before, "refused proposals")
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-1"); err != nil {
		t.Fatal("a repeated proposal", err)
	}
	wantErr(t, h.r.ProposeRelease("ws1", charge, gone, "proposer-2"), ErrConflict, "another proposer")
	if _, proposer, _ := h.r.UseOf("ws1", charge); proposer != "proposer-1" {
		t.Fatal(proposer)
	}
	proposed := h.r.dump()
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "proposer-1")), ErrSelfApproval, "the proposer approves")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, Stranded{ConsumerMissing: true}, "approver-1")), ErrNotStranded, "a claim appeared")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, Stranded{ClaimsClear: true}, "approver-1")), ErrNotStranded, "the consumer returned")
	h.unchanged(proposed, "refused approvals")
	release, err := h.r.ApproveRelease("ws1", charge, gone, "approver-1")
	if err != nil || release.Proposer != "proposer-1" || release.Approver != "approver-1" || release.Reason != ConsumerMissing || release.Consumer != charge || len(release.Uses) != 2 {
		t.Fatalf("%+v %v", release, err)
	}
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "approver-1")), ErrNotFound, "released")
	h.use(1, sale, "t1")
	h.r.ReleaseShares("ws1", sale, "server")
	h.use(1, charge, "t1")
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-1"); err != nil {
		t.Fatal(err)
	}
	h.r.ReleaseShares("ws1", charge, "server")
	h.use(1, charge, "t1")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "approver-1")), ErrRejected, "a proposal ends with its uses")
	if err := h.r.audited(); err != nil {
		t.Fatal(err)
	}
}

func TestTwoConsumersRaceForOneShare(t *testing.T) {
	for round := 0; round < 50; round++ {
		h := used(t)
		var wg sync.WaitGroup
		results := make([]error, 8)
		for index := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				kind := []UseKind{ChargeBasis, CostOfSale}[index%2]
				_, results[index] = h.r.UseShares("ws1", "dc-1", 1, []string{"t1"}, Consumer{Kind: kind, ID: fmt.Sprint("c", index)}, "operator-1")
			}()
		}
		wg.Wait()
		won := 0
		for _, err := range results {
			switch {
			case err == nil:
				won++
			case !errors.Is(err, ErrShareInUse):
				t.Fatal(err)
			}
		}
		if won != 1 {
			t.Fatalf("%d won", won)
		}
	}
}

func TestTheAuditFindsBrokenUses(t *testing.T) {
	for name, breakIt := range map[string]func(h *harness, ledger *book){
		"a use of a withdrawn version":  func(h *harness, _ *book) { h.r.find("ws1", "dc-1", 1).state = Withdrawn },
		"a use of a superseded version": func(h *harness, _ *book) { h.r.find("ws1", "dc-1", 1).superseded = true },
		"a use of no version":           func(_ *harness, ledger *book) { ledger.consumers[charge][0].Version = 7 },
		"a key without its use":         func(_ *harness, ledger *book) { ledger.keys[shareKey{target: "x"}] = ledger.consumers[charge][0] },
		"a use without its key": func(_ *harness, ledger *book) {
			delete(ledger.keys, keyOf(ledger.consumers[charge][0]))
		},
		"a consumer without uses":       func(_ *harness, ledger *book) { ledger.consumers[sale] = []*Use{} },
		"a use under another consumer":  func(_ *harness, ledger *book) { ledger.consumers[charge][0].Consumer = sale },
		"a use of another period start": func(_ *harness, ledger *book) { rekey(ledger, func(use *Use) { use.Start = use.Start.Add(day) }) },
		"a use of another period end":   func(_ *harness, ledger *book) { rekey(ledger, func(use *Use) { use.End = use.End.Add(day) }) },
		"a key holding a copy": func(_ *harness, ledger *book) {
			use := *ledger.consumers[charge][0]
			ledger.keys[keyOf(&use)] = &use
		},
		"a charge on an msp share": func(_ *harness, ledger *book) {
			use := ledger.consumers[charge][0]
			delete(ledger.keys, keyOf(use))
			use.Target = "t3"
			ledger.keys[keyOf(use)] = use
		},
		"a use of a share outside the version": func(_ *harness, ledger *book) {
			use := ledger.consumers[charge][0]
			delete(ledger.keys, keyOf(use))
			use.Target = "t9"
			ledger.keys[keyOf(use)] = use
		},
		"a proposal without uses":       func(_ *harness, ledger *book) { ledger.proposals[sale] = "a" },
		"a proposal without a proposer": func(_ *harness, ledger *book) { ledger.proposals[charge] = "" },
		"a sequence not yet reached":    func(_ *harness, ledger *book) { ledger.consumers[charge][0].Sequence = 1 << 40 },
		"a consumer over two versions": func(h *harness, ledger *book) {
			h.whole(header(2, 11, 0), "500")
			use := &Use{Pool: "dc-1", Version: 2, Start: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), End: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Target: "t2", Consumer: charge}
			ledger.consumers[charge] = append(ledger.consumers[charge], use)
			ledger.keys[keyOf(use)] = use
		},
		"a consumer over two pools": func(h *harness, ledger *book) {
			other := pooled(header(1, 10, 0), "dc-2")
			if _, err := h.r.Open(other, "operator-1"); err != nil {
				h.t.Fatal(err)
			}
			h.r.PutComponent("ws1", "dc-2", 1, cost("fee", Facility, "10"), "operator-1")
			h.r.SetBasis("ws1", "dc-2", 1, shares("60", "20", "20"), "operator-1")
			if _, err := h.r.RecordApproval("ws1", "dc-2", 1, approved); err != nil {
				h.t.Fatal(err)
			}
			use := *ledger.consumers[charge][0]
			use.Pool, use.Target = "dc-2", "t2"
			ledger.consumers[charge] = append(ledger.consumers[charge], &use)
			ledger.keys[keyOf(&use)] = &use
		},
		"targets out of order": func(h *harness, ledger *book) {
			use := *ledger.consumers[charge][0]
			use.Target = "t0"
			ledger.consumers[charge] = append(ledger.consumers[charge], &use)
			ledger.keys[keyOf(&use)] = &use
		},
		"a target twice": func(h *harness, ledger *book) {
			use := *ledger.consumers[charge][0]
			ledger.consumers[charge] = append(ledger.consumers[charge], &use)
			ledger.keys[shareKey{target: "spare"}] = &use
		},
	} {
		h := used(t)
		h.use(1, charge, "t1")
		if err := h.r.ProposeRelease("ws1", charge, gone, "a"); err != nil {
			t.Fatal(err)
		}
		if err := h.r.audited(); err != nil {
			t.Fatal(err)
		}
		breakIt(h, h.r.uses["ws1"])
		if err := h.r.audited(); err == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
	h := used(t)
	h.use(1, balance)
	if err := h.r.audited(); err != nil {
		t.Fatalf("a pool balance holds msp and unattributed shares: %v", err)
	}
	use := h.r.uses["ws1"].consumers[balance][0]
	delete(h.r.uses["ws1"].keys, keyOf(use))
	use.Target = "t9"
	h.r.uses["ws1"].keys[keyOf(use)] = use
	if err := h.r.audited(); err == nil {
		t.Fatal("a pool balance on a share outside the version")
	}
}

func rekey(ledger *book, change func(*Use)) {
	use := ledger.consumers[charge][0]
	delete(ledger.keys, keyOf(use))
	change(use)
	ledger.keys[keyOf(use)] = use
}

func TestAConsumerRepeatsOnlyItsOwnUse(t *testing.T) {
	h := used(t)
	h.whole(header(2, 11, 0), "500")
	h.use(1, charge, "t1")
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 2, []string{"t1"}, charge, "operator-1")), ErrConflict, "the same targets of another version")
}

func TestASupersededVersionIsWithdrawnWhileItsSuccessorIsUsed(t *testing.T) {
	h := used(t)
	h.fill(header(2, 10, 1), "2000")
	h.record(2)
	h.use(2, charge, "t1")
	if page, _ := h.r.Uses("ws1", "dc-1", 1); len(page) != 0 {
		t.Fatal("the superseded version holds no use")
	}
	if err := h.r.Withdraw("ws1", "dc-1", 1, ByOperator, "operator-1"); err != nil {
		t.Fatalf("the superseded version is not in use: %v", err)
	}
	wantErr(t, h.r.Withdraw("ws1", "dc-1", 2, ByOperator, "operator-1"), ErrShareInUse, "the used successor")
}

func TestAPoolBalanceNeedsShares(t *testing.T) {
	h := used(t)
	held := h.r.find("ws1", "dc-1", 1)
	kept := held.shares
	held.shares = nil
	wantErr(t, second(h.r.UseShares("ws1", "dc-1", 1, nil, balance, "operator-1")), ErrRejected, "a balance of no shares")
	held.shares = kept
	h.use(1, balance)
}

func TestTheProposerCancels(t *testing.T) {
	h := used(t)
	wantErr(t, h.r.CancelRelease("ws1", charge, "a"), ErrNotFound, "no use")
	h.use(1, charge, "t1")
	before := h.r.dump()
	if err := h.r.CancelRelease("ws1", charge, "a"); err != nil {
		t.Fatal("no proposal", err)
	}
	h.unchanged(before, "a cancel without a proposal")
	if err := h.r.ProposeRelease("ws1", charge, gone, "a"); err != nil {
		t.Fatal(err)
	}
	proposed := h.r.dump()
	wantErr(t, h.r.CancelRelease("ws1", charge, "b"), ErrRejected, "another actor")
	wantErr(t, h.r.CancelRelease("ws1", charge, ""), ErrInvalid, "no actor")
	wantErr(t, h.r.CancelRelease("ws1", Consumer{}, "a"), ErrInvalid, "no consumer")
	wantErr(t, h.r.CancelRelease("ws9", charge, "a"), ErrNotFound, "another workspace")
	h.unchanged(proposed, "refused cancels")
	if err := h.r.CancelRelease("ws1", charge, "a"); err != nil {
		t.Fatal(err)
	}
	if _, proposer, _ := h.r.UseOf("ws1", charge); proposer != "" {
		t.Fatal(proposer)
	}
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "b")), ErrRejected, "a cancelled proposal")
	if err := h.r.ProposeRelease("ws1", charge, gone, "b"); err != nil {
		t.Fatal("another proposer after a cancel", err)
	}
	if release, err := h.r.ReleaseShares("ws1", charge, "server"); err != nil || release.Proposer != "b" || release.Actor != "server" || len(release.Uses) != 1 {
		t.Fatalf("%+v %v", release, err)
	}
}
