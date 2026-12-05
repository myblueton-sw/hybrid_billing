package sharedpool

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/shareuse"
)

var (
	charge  = Consumer{Kind: ChargeBasis, ID: "candidate-1"}
	sale    = Consumer{Kind: CostOfSale, ID: "sale-1"}
	balance = Consumer{Kind: PoolBalance, ID: "reconcile-1"}
	gone    = Stranded{ConsumerMissing: true, ClaimsClear: true}
	first   = RunRef{Version: 1, Run: "c1"}
)

func charged(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, nil)
	h.pool(capped(1, 10, "100", ""))
	h.pool(capped(2, 10, "200", ""))
	h.sealedRun(1, "c1", Chargeback, w("a", Organization, "1"), w("b", Organization, "1"), w("m", MSP, "1"), w("u", Unattributed, "1"))
	return h
}

func (h *harness) take(ref RunRef, consumer Consumer, targets ...string) Taken {
	h.t.Helper()
	taken, err := h.r.UseShares("ws1", "shared-1", ref, targets, consumer, false, "operator-1")
	if err != nil {
		h.t.Fatalf("use %v by %v: %v", targets, consumer, err)
	}
	h.audited()
	return taken
}

func (h *harness) audited() {
	h.t.Helper()
	h.r.mu.Lock()
	err := h.r.auditUses()
	h.r.mu.Unlock()
	if err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) active(version int, id string) int {
	h.t.Helper()
	uses, err := h.r.Uses("ws1", "shared-1", version, id)
	if err != nil {
		h.t.Fatal(err)
	}
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	if held := h.r.lookup("ws1", "shared-1", version, id); held.active != len(uses) {
		h.t.Fatalf("%s: active %d, uses %d", id, held.active, len(uses))
	}
	return len(uses)
}

func TestTheRefusalsOfShareUses(t *testing.T) {
	for _, err := range []error{ErrEvidenceStale, ErrNotStranded, ErrShareInUse, ErrSelfApproval} {
		if !errors.Is(err, ErrRejected) || errors.Is(err, shareuse.ErrRejected) {
			t.Fatal(err)
		}
	}
	if !strings.HasSuffix(ErrEvidenceStale.Error(), ": evidence_stale") || !strings.HasSuffix(ErrNotStranded.Error(), ": invalid_stage") {
		t.Fatal("wire names")
	}
	for from, to := range map[error]error{shareuse.ErrInvalid: ErrSelfCheck, shareuse.ErrNotFound: ErrNotFound, shareuse.ErrConflict: ErrConflict, shareuse.ErrRejected: ErrRejected, shareuse.ErrShareInUse: ErrShareInUse,
		shareuse.ErrNotStranded: ErrNotStranded, shareuse.ErrSelfApproval: ErrSelfApproval, errors.New("other"): ErrSelfCheck, nil: nil} {
		if refused(from) != to {
			t.Fatalf("%v maps to %v", from, refused(from))
		}
	}
}

func TestAUseNeedsThePublishedChargebackOfItsPeriod(t *testing.T) {
	h := charged(t)
	before := h.r.dump()
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, false, "operator-1")), ErrRejected, "a sealed run")
	h.publish(1, "c1")
	h.whole(2, "s2", Showback, w("a", Organization, "1"))
	before = h.r.dump()
	for name, use := range map[string]func() error{
		"no actor": func() error { return second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, false, "")) },
		"no workspace": func() error {
			return second(h.r.UseShares("", "shared-1", first, []string{"a"}, charge, false, "operator-1"))
		},
		"no pool": func() error {
			return second(h.r.UseShares("ws1", "", first, []string{"a"}, charge, false, "operator-1"))
		},
		"no version": func() error {
			return second(h.r.UseShares("ws1", "shared-1", RunRef{Run: "c1"}, []string{"a"}, charge, false, "operator-1"))
		},
		"no run": func() error {
			return second(h.r.UseShares("ws1", "shared-1", RunRef{Version: 1}, []string{"a"}, charge, false, "operator-1"))
		},
		"an unknown kind": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, Consumer{Kind: "x", ID: "1"}, false, "operator-1"))
		},
		"no consumer id": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, Consumer{Kind: ChargeBasis}, false, "operator-1"))
		},
		"targets on a balance": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, balance, false, "operator-1"))
		},
		"no targets for a charge": func() error { return second(h.r.UseShares("ws1", "shared-1", first, nil, charge, false, "operator-1")) },
		"a target twice": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a", "a"}, charge, false, "operator-1"))
		},
		"a malformed target": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a", "b c"}, charge, false, "operator-1"))
		},
		"another workspace": func() error {
			return second(h.r.UseShares("ws2", "shared-1", first, []string{"a"}, charge, false, "operator-1"))
		},
		"an unknown run": func() error {
			return second(h.r.UseShares("ws1", "shared-1", RunRef{Version: 1, Run: "c9"}, []string{"a"}, charge, false, "operator-1"))
		},
		"a showback run": func() error {
			return second(h.r.UseShares("ws1", "shared-1", RunRef{Version: 2, Run: "s2"}, []string{"a"}, charge, false, "operator-1"))
		},
		"a stale run": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, true, "operator-1"))
		},
		"an msp share": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"m"}, charge, false, "operator-1"))
		},
		"an unattributed share": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a", "u"}, sale, false, "operator-1"))
		},
		"the residual share": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{residualID}, sale, false, "operator-1"))
		},
		"a share outside the run": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, []string{"a", "z"}, charge, false, "operator-1"))
		},
		"more targets than allowed": func() error {
			return second(h.r.UseShares("ws1", "shared-1", first, strings.Split("a b c d e f g h i", " "), charge, false, "operator-1"))
		},
	} {
		want := map[string]error{"another workspace": ErrNotFound, "an unknown run": ErrNotFound, "a showback run": ErrRejected, "a stale run": ErrEvidenceStale, "an msp share": ErrRejected, "an unattributed share": ErrRejected,
			"the residual share": ErrRejected, "a share outside the run": ErrRejected, "more targets than allowed": ErrLimit}[name]
		if want == nil {
			want = ErrInvalid
		}
		err := use()
		wantErr(t, err, want, name)
		if want == ErrRejected && err != ErrRejected {
			t.Fatalf("%s: %v", name, err)
		}
	}
	h.unchanged(before, "refused uses")
	if _, _, err := h.r.UseOf("ws1", charge); err != ErrNotFound {
		t.Fatal("a refused use left a book", err)
	}
	_, sequence := h.billed(10)
	taken := h.take(first, charge, "b", "a")
	if taken != (Taken{Version: 1, Run: "c1", Sequence: sequence}) || h.active(1, "c1") != 2 {
		t.Fatalf("%+v", taken)
	}
	uses, proposer, err := h.r.UseOf("ws1", charge)
	if err != nil || proposer != "" || len(uses) != 2 || uses[0].Target != "a" || uses[1].Target != "b" || uses[0].Sequence != sequence || uses[0].Pool != "shared-1" || uses[0].Version != 1 || uses[0].Actor != "operator-1" || !uses[0].Taken.Equal(start) {
		t.Fatalf("%+v %q %v", uses, proposer, err)
	}
	from, to := month(10)
	if !uses[0].Start.Equal(from) || !uses[0].End.Equal(to) {
		t.Fatalf("%+v", uses[0])
	}
}

func TestOneUsePerKeyOfAnyKind(t *testing.T) {
	h := charged(t)
	h.publish(1, "c1")
	h.take(first, charge, "a")
	before := h.r.dump()
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, sale, false, "operator-1")), ErrShareInUse, "cost of sale on a used share")
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a", "b"}, Consumer{Kind: ChargeBasis, ID: "candidate-2"}, false, "operator-1")), ErrShareInUse, "a second charge basis, all or none")
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, nil, balance, false, "operator-1")), ErrShareInUse, "a reconcile balance over a used share")
	h.unchanged(before, "refused uses of used shares")
	if taken, err := h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, true, "operator-1"); err != nil || taken.Run != "c1" {
		t.Fatal("a repeat on a stale run", taken, err)
	}
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"b"}, charge, false, "operator-1")), ErrConflict, "the consumer with other targets")
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a", "b"}, charge, false, "operator-1")), ErrConflict, "the consumer with more targets")
	h.take(first, sale, "b")
	if h.active(1, "c1") != 2 {
		t.Fatal("two consumers")
	}
	if release, err := h.r.ReleaseShares("ws1", charge, "server"); err != nil || len(release.Uses) != 1 || release.Reason != ConsumerEvent || release.Actor != "server" {
		t.Fatal(release, err)
	}
	if release, err := h.r.ReleaseShares("ws1", charge, "server"); err != nil || release.Uses != nil {
		t.Fatal("a second release", release, err)
	}
	h.audited()
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, nil, balance, false, "operator-1")), ErrShareInUse, "a balance over the remaining use")
	h.r.ReleaseShares("ws1", sale, "server")
	taken := h.take(first, balance)
	if taken.Run != "c1" || h.active(1, "c1") != 5 {
		t.Fatalf("a balance takes every share of the run, the residual included: %d", h.active(1, "c1"))
	}
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, false, "operator-1")), ErrShareInUse, "a charge under a balance")
	if again := h.take(first, balance); again != taken {
		t.Fatal(again)
	}
}

func TestAUsedRunIsNeitherWithdrawnNorSuperseded(t *testing.T) {
	h := charged(t)
	h.publish(1, "c1")
	h.take(first, charge, "a")
	h.sealedRun(2, "c2", Chargeback, w("a", Organization, "3"), w("b", Organization, "1"))
	approval := h.approved(2, "c2")
	approval.Supersedes = first
	before := h.r.dump()
	wantErr(t, h.r.Withdraw("ws1", "shared-1", 1, "c1", ByOperator, "operator-1"), ErrShareInUse, "a withdrawal while used")
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 2, "c2", approval)), ErrShareInUse, "a supersede while used")
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", RunRef{Version: 2, Run: "c2"}, []string{"b"}, sale, false, "operator-1")), ErrRejected, "the unpublished replacement")
	h.unchanged(before, "a stuck period")
	if run, _ := h.billed(10); run != "c1" {
		t.Fatal(run)
	}
	h.r.ReleaseShares("ws1", charge, "server")
	if state, err := h.r.Publish("ws1", "shared-1", 2, "c2", approval); err != nil || state != Published {
		t.Fatal(state, err)
	}
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, false, "operator-1")), ErrRejected, "the superseded run")
	h.take(RunRef{Version: 2, Run: "c2"}, charge, "a")
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", RunRef{Version: 2, Run: "c2"}, []string{"a"}, sale, false, "operator-1")), ErrShareInUse, "the replacement's used key")
	if h.active(1, "c1") != 0 || h.active(2, "c2") != 1 {
		t.Fatal("the uses moved with the run")
	}
	wantErr(t, h.r.Withdraw("ws1", "shared-1", 2, "c2", EnteredInError, "operator-1"), ErrShareInUse, "the replacement while used")
}

func TestARepeatNamesTheRunItsUsesHold(t *testing.T) {
	h := charged(t)
	h.publish(1, "c1")
	h.take(first, charge, "a")
	h.r.ReleaseShares("ws1", charge, "server")
	h.sealedRun(1, "c3", Chargeback, w("a", Organization, "1"))
	approval := h.approved(1, "c3")
	approval.Supersedes = first
	if _, err := h.r.Publish("ws1", "shared-1", 1, "c3", approval); err != nil {
		t.Fatal(err)
	}
	h.take(RunRef{Version: 1, Run: "c3"}, charge, "a")
	wantErr(t, second(h.r.UseShares("ws1", "shared-1", first, []string{"a"}, charge, false, "operator-1")), ErrConflict, "a repeat naming the superseded run of the same version")
	if uses, err := h.r.Uses("ws1", "shared-1", 1, "c1"); err != nil || len(uses) != 0 {
		t.Fatal("the superseded run shows the uses of its replacement", uses, err)
	}
	if h.active(1, "c3") != 1 {
		t.Fatal("the replacement")
	}
}

func TestTheStrandedReleaseNeedsTwoPeople(t *testing.T) {
	h := charged(t)
	h.publish(1, "c1")
	wantErr(t, h.r.ProposeRelease("ws1", charge, gone, "a"), ErrNotFound, "a proposal without uses")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "b")), ErrNotFound, "an approval without uses")
	wantErr(t, h.r.CancelRelease("ws1", charge, "a"), ErrNotFound, "a cancel without uses")
	h.take(first, charge, "a", "b")
	for name, call := range map[string]func() error{
		"propose without an actor": func() error { return h.r.ProposeRelease("ws1", charge, gone, "") },
		"approve without an actor": func() error { return second(h.r.ApproveRelease("ws1", charge, gone, "")) },
		"cancel without an actor":  func() error { return h.r.CancelRelease("ws1", charge, "") },
		"release without an actor": func() error { return second(h.r.ReleaseShares("ws1", charge, "")) },
		"propose an unknown kind":  func() error { return h.r.ProposeRelease("ws1", Consumer{Kind: "x", ID: "1"}, gone, "a") },
		"approve an unknown kind":  func() error { return second(h.r.ApproveRelease("ws1", Consumer{Kind: "x", ID: "1"}, gone, "b")) },
		"cancel an unknown kind":   func() error { return h.r.CancelRelease("ws1", Consumer{Kind: "x", ID: "1"}, "a") },
		"release an unknown kind":  func() error { return second(h.r.ReleaseShares("ws1", Consumer{Kind: "x", ID: "1"}, "server")) },
		"read an unknown kind":     func() error { return third(h.r.UseOf("ws1", Consumer{Kind: "x", ID: "1"})) },
		"propose in no workspace":  func() error { return h.r.ProposeRelease("", charge, gone, "a") },
		"approve in no workspace":  func() error { return second(h.r.ApproveRelease("", charge, gone, "b")) },
		"cancel in no workspace":   func() error { return h.r.CancelRelease("", charge, "a") },
		"release in no workspace":  func() error { return second(h.r.ReleaseShares("", charge, "server")) },
		"read in no workspace":     func() error { return third(h.r.UseOf("", charge)) },
	} {
		wantErr(t, call(), ErrInvalid, name)
	}
	for name, facts := range map[string]Stranded{"the consumer exists": {ClaimsClear: true}, "a claim depends on it": {ConsumerMissing: true}} {
		wantErr(t, h.r.ProposeRelease("ws1", charge, facts, "a"), ErrNotStranded, name)
	}
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "b")), ErrRejected, "an approval without a proposal")
	if err := h.r.ProposeRelease("ws1", charge, gone, "a"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ProposeRelease("ws1", charge, gone, "a"); err != nil {
		t.Fatal("a repeated proposal", err)
	}
	wantErr(t, h.r.ProposeRelease("ws1", charge, gone, "b"), ErrConflict, "a second proposer")
	wantErr(t, h.r.CancelRelease("ws1", charge, "b"), ErrRejected, "a cancel by another")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, gone, "a")), ErrSelfApproval, "the proposer approves")
	wantErr(t, second(h.r.ApproveRelease("ws1", charge, Stranded{ConsumerMissing: true}, "b")), ErrNotStranded, "a claim appeared")
	if _, proposer, err := h.r.UseOf("ws1", charge); err != nil || proposer != "a" {
		t.Fatal(proposer, err)
	}
	if err := h.r.CancelRelease("ws1", charge, "a"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.CancelRelease("ws1", charge, "a"); err != nil {
		t.Fatal("a cancel without a proposal", err)
	}
	if err := h.r.ProposeRelease("ws1", charge, gone, "b"); err != nil {
		t.Fatal(err)
	}
	release, err := h.r.ApproveRelease("ws1", charge, gone, "a")
	if err != nil || release.Proposer != "b" || release.Approver != "a" || release.Actor != "a" || release.Reason != ConsumerMissing || len(release.Uses) != 2 || release.Consumer != charge {
		t.Fatal(release, err)
	}
	if h.active(1, "c1") != 0 {
		t.Fatal("the release kept the uses")
	}
	h.audited()
	if err := h.r.Withdraw("ws1", "shared-1", 1, "c1", ByOperator, "operator-1"); err != nil {
		t.Fatal("a released run is withdrawn", err)
	}
}

func third[A, B any](_ A, _ B, err error) error { return err }

func TestTheAuditFindsBrokenUses(t *testing.T) {
	rekey := func(h *harness, change func(*Use)) {
		ledger := h.r.uses["ws1"]
		use := ledger.Consumers[charge][0]
		delete(ledger.Keys, shareuse.KeyOf(use))
		change(use)
		ledger.Keys[shareuse.KeyOf(use)] = use
	}
	for name, breakIt := range map[string]func(h *harness){
		"an active count above the book":       func(h *harness) { h.r.lookup("ws1", "shared-1", 1, "c1").active++ },
		"an active count below the book":       func(h *harness) { h.r.lookup("ws1", "shared-1", 1, "c1").active-- },
		"an active count on another run":       func(h *harness) { h.r.lookup("ws1", "shared-1", 2, "s2").active = 1 },
		"a use of a withdrawn run":             func(h *harness) { h.r.lookup("ws1", "shared-1", 1, "c1").state = Withdrawn },
		"a use of no chargeback":               func(h *harness) { h.r.workspaces["ws1"]["shared-1"].charged = nil },
		"a use of no pool":                     func(h *harness) { delete(h.r.workspaces["ws1"], "shared-1") },
		"a use of another start":               func(h *harness) { rekey(h, func(use *Use) { use.Start = use.Start.Add(day) }) },
		"a use of another end":                 func(h *harness) { rekey(h, func(use *Use) { use.End = use.End.Add(day) }) },
		"a use of a later sequence":            func(h *harness) { h.r.uses["ws1"].Consumers[charge][0].Sequence = 1 << 40 },
		"a charge on an msp share":             func(h *harness) { rekey(h, func(use *Use) { use.Target = "m" }) },
		"a use of a share outside the run":     func(h *harness) { rekey(h, func(use *Use) { use.Target = "z" }) },
		"a book that breaks its own structure": func(h *harness) { h.r.uses["ws1"].Consumers[sale] = []*Use{} },
	} {
		h := charged(t)
		h.publish(1, "c1")
		h.whole(2, "s2", Showback, w("a", Organization, "1"))
		h.take(first, charge, "a")
		h.r.mu.Lock()
		breakIt(h)
		err := h.r.auditUses()
		h.r.mu.Unlock()
		if err == nil {
			t.Errorf("%s: the audit passed", name)
		}
	}
	h := charged(t)
	h.publish(1, "c1")
	h.take(first, balance)
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	if err := h.r.auditUses(); err != nil {
		t.Fatalf("a balance holds msp, unattributed and residual shares: %v", err)
	}
	ledger := h.r.uses["ws1"]
	use := ledger.Consumers[balance][len(ledger.Consumers[balance])-1]
	delete(ledger.Keys, shareuse.KeyOf(use))
	use.Target = "z"
	ledger.Keys[shareuse.KeyOf(use)] = use
	if err := h.r.auditUses(); err == nil {
		t.Fatal("a balance on a share outside the run")
	}
}

func TestConcurrentUsesAndPublicationsKeepOneUsePerKey(t *testing.T) {
	for round := 0; round < 20; round++ {
		h := charged(t)
		h.publish(1, "c1")
		h.sealedRun(2, "c2", Chargeback, w("a", Organization, "1"))
		approval := h.approved(2, "c2")
		approval.Supersedes = first
		var group sync.WaitGroup
		results := make([]error, 8)
		var published error
		for index := range results {
			group.Add(1)
			go func() {
				defer group.Done()
				kind := []UseKind{ChargeBasis, CostOfSale}[index%2]
				_, results[index] = h.r.UseShares("ws1", "shared-1", first, []string{"a"}, Consumer{Kind: kind, ID: string(rune('p' + index))}, false, "operator-1")
			}()
		}
		group.Add(1)
		go func() {
			defer group.Done()
			_, published = h.r.Publish("ws1", "shared-1", 2, "c2", approval)
		}()
		group.Wait()
		won := 0
		for _, err := range results {
			switch {
			case err == nil:
				won++
			case !errors.Is(err, ErrShareInUse) && err != ErrRejected:
				t.Fatal(err)
			}
		}
		h.audited()
		run, _ := h.billed(10)
		switch {
		case published == nil && (won != 0 || run != "c2"):
			t.Fatalf("a supersede beside %d uses", won)
		case published != nil && (published != ErrShareInUse || won != 1 || run != "c1" || h.active(1, "c1") != 1):
			t.Fatalf("%v with %d uses", published, won)
		}
	}
}

func TestUsesCountPerPoolAndKeepTheCallersTargets(t *testing.T) {
	h := charged(t)
	h.publish(1, "c1")
	other := capped(1, 10, "100", "")
	other.Pool = "shared-2"
	h.pool(other)
	if _, err := h.r.StartRun("ws1", "shared-2", 1, RunSpec{ID: "c1", Purpose: Chargeback, Chunks: 1}, "starter"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.StageChunk("ws1", "shared-2", 1, "c1", 1, []Weight{w("a", Organization, "1")}, "starter"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Seal("ws1", "shared-2", 1, "c1", "starter"); err != nil {
		t.Fatal(err)
	}
	digest, err := h.r.Review("ws1", "shared-2", 1, "c1", "reviewer")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Publish("ws1", "shared-2", 1, "c1", Approval{Approver: "reviewer", Digest: digest}); err != nil {
		t.Fatal(err)
	}
	targets := []string{"b", "a"}
	h.take(first, charge, targets...)
	if targets[0] != "b" {
		t.Fatal("the caller's targets were sorted")
	}
	if _, err := h.r.UseShares("ws1", "shared-2", first, []string{"a"}, sale, false, "operator-1"); err != nil {
		t.Fatal("the same key in another pool", err)
	}
	h.audited()
	if h.active(1, "c1") != 2 {
		t.Fatal("a use in another pool counted here")
	}
	uses, err := h.r.Uses("ws1", "shared-2", 1, "c1")
	if err != nil || len(uses) != 1 || uses[0].Consumer != sale {
		t.Fatal(uses, err)
	}
}

func TestABalanceTakesEachTargetOnceInOrder(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(stepped("300", weighed(Direct, "200"), Step{Kind: Common, Amount: "100", ResidualBearer: MSP}))
	if _, err := h.r.StartRun("ws1", "shared-1", 1, RunSpec{ID: "sim", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Common, 0}}}, "starter"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.StageStep("ws1", "shared-1", 1, "sim", Direct, 1, []Weight{w("z", Organization, "1"), w("a", Organization, "1")}, "starter"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Seal("ws1", "shared-1", 1, "sim", "starter"); err != nil {
		t.Fatal(err)
	}
	h.r.mu.Lock()
	held := h.r.lookup("ws1", "shared-1", 1, "sim")
	held.shares = append(held.shares, Share{Step: Common, Target: "a", Bearer: Organization})
	whole := held.whole()
	h.r.mu.Unlock()
	if strings.Join(whole, ",") != strings.Join([]string{residualID + ":common", residualID + ":direct", "a", "z"}, ",") {
		t.Fatalf("%q", whole)
	}
}
