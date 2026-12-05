package commitment

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

func scanPayerMonth(s *space, provider, payer, month string) []string {
	out := []string{}
	for id, st := range s.commitments {
		if st.c.Provider != provider || st.outsideTerm(month) {
			continue
		}
		for _, record := range st.inForce(month) {
			if record.v.Payer == payer {
				out = append(out, id)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

func TestThePayerMonthIndexEqualsAScan(t *testing.T) {
	random := rand.New(rand.NewSource(2115))
	for round := 0; round < 40; round++ {
		w := bareWorld(t)
		record(t, w.r, onPayer("anchor", "payer-2"))
		count := 0
		for step := 0; step < 10; step++ {
			switch random.Intn(3) {
			case 0:
				count++
				c := commitmentOf(fmt.Sprintf("c%d", count), PaymentNone, "0", RecoveryCharged)
				c.PayerAccount = []string{"payer-1", "payer-2"}[random.Intn(2)]
				c.First, c.Last = monthOf(random.Intn(6)), monthOf(6+random.Intn(6))
				if _, err := w.r.RecordCommitment("ws", c); err != nil && kind(err) != "limit" {
					t.Fatal(err)
				}
			default:
				if count == 0 {
					continue
				}
				id := fmt.Sprintf("c%d", 1+random.Intn(count))
				st := w.r.workspaces["ws"].commitments[id]
				if st == nil {
					continue
				}
				day := fmt.Sprintf("%s-%02d", monthOf(random.Intn(12)), 1+random.Intn(28))
				v := move(len(st.versions)+1, day, []string{"payer-1", "payer-2"}[random.Intn(2)])
				if random.Intn(2) == 0 {
					v.End = lastDay(monthOf(random.Intn(12)))
					v.State = TermCancelled
				}
				if _, err := w.r.ProposeVersion("ws", id, v); err == nil {
					if _, err := w.r.ApproveVersion("ws", id, v.Number, "bob"); err != nil {
						t.Fatal(err)
					}
				} else {
					w.r.WithdrawVersion("ws", id, v.Number, "alice")
				}
			}
		}
		s := w.r.workspaces["ws"]
		for _, payer := range []string{"payer-1", "payer-2"} {
			for index := 0; index < 12; index++ {
				month := monthOf(index)
				if got, want := strings.Join(s.payerMonth("aws", payer, month), ","), strings.Join(scanPayerMonth(s, "aws", payer, month), ","); got != want {
					t.Fatalf("round %d %s %s: index %s scan %s", round, payer, month, got, want)
				}
			}
		}
	}
}

func TestTheVersionChangedMarkerIsPrinted(t *testing.T) {
	w := ready(t)
	plain := w.prepare(march)
	approved(t, w.r, "ws", "c1", Version{Number: 2, From: "2026-03-15", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a", "acct-b"}, End: "2026-12-31", State: TermActive, Author: "alice"})
	w.period("c1", "2026-03", 2, factsOf(baseLines()))
	view := w.prepare(march)
	if !view.Complete || !view.Commitments[0].VersionChanged || plain.Commitments[0].VersionChanged || view.EvidenceDigest == plain.EvidenceDigest {
		t.Fatalf("marker: %s %+v", reasonsIn(view), view.Commitments)
	}
	month, err := w.r.PayerMonth("ws", march)
	if err != nil || len(month.Commitments) != 1 || !month.Commitments[0].VersionChanged || month.Commitments[0].Current != CurrentSealed {
		t.Fatalf("payer-month read: %+v %v", month, err)
	}
	april, _ := w.r.PayerMonth("ws", SnapshotKey{Provider: "aws", Payer: "payer-1", Month: "2026-04"})
	if april.Commitments[0].VersionChanged || april.Commitments[0].Current != CurrentNotRecorded {
		t.Fatalf("april: %+v", april.Commitments)
	}
	if _, err := w.r.PayerMonth("ws", SnapshotKey{Provider: "aws", Payer: "payer-9", Month: "2026-04"}); kind(err) != "not_found" {
		t.Fatalf("an unknown payer: %v", err)
	}
}

func TestTheSnapshotDigestIgnoresAnswerOrder(t *testing.T) {
	w := ready(t)
	w.rec.answers["ws/aws/payer-1/2026-03/USD"] = ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "rc-1", Verdict: "matched"}, {ID: "rc-2", Verdict: "matched"}}}
	first := w.prepare(march)
	w.rows("payer-1", UsageRow{Key: "u2", ListCost: "50.0", Commitment: "c1"}, UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"})
	w.rec.answers["ws/aws/payer-1/2026-03/USD"] = ReconcileAnswer{Ready: true, Runs: []ReconcileRun{{ID: "rc-2", Verdict: "matched"}, {ID: "rc-1", Verdict: "matched"}}}
	second := w.prepare(march)
	if first.Digest != second.Digest {
		t.Fatal("answer order changes the digest")
	}
	w.rows("payer-1", UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u0", ListCost: "1"})
	if third := w.prepare(march); third.Digest == first.Digest || !third.Complete {
		t.Fatal("every usage row is printed, and a row without a commitment is not a finding")
	}
	other := ready(t)
	other.r.RecordCommitment("ws", commitmentOf("c0", PaymentNone, "0", RecoveryCharged))
	other.period("c0", "2026-03", 1, factsOf([]Line{usedOn("c0", "l0", "acct-a", "1", "0", "1", "u0")}))
	other.rows("payer-1", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u0", ListCost: "1", Commitment: "c0"})
	view := other.prepare(march)
	if !view.Complete || len(view.Allocations) != 2 || view.Allocations[0].Commitment != "c0" {
		t.Fatalf("commitments in order: %s %d", reasonsIn(view), len(view.Allocations))
	}
}

func TestReleasedSnapshotsStayCurrentAndAllocateEachLineOnce(t *testing.T) {
	random := rand.New(rand.NewSource(5))
	for round := 0; round < 25; round++ {
		w := bareWorld(t)
		record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
		record(t, w.r, onPayer("c9", "payer-2"))
		approved(t, w.r, "ws", "c1", move(2, "2026-03-10", "payer-2"))
		w.period("c1", "2026-03", 1, factsOf(baseLines()))
		w.period("c9", "2026-03", 1, factsOf([]Line{usedOn("c9", "l9", "acct-b", "5", "0", "5", "u9")}))
		w.inputs("payer-1", InputAttribution, InputAllocation, InputSale)
		w.inputs("payer-2", InputAttribution, InputAllocation, InputSale)
		w.rows("payer-1")
		w.rows("payer-2", UsageRow{Key: "u1", ListCost: "100", Commitment: "c1"}, UsageRow{Key: "u2", ListCost: "50", Commitment: "c1"}, UsageRow{Key: "u9", ListCost: "5", Commitment: "c9"})
		keys := []SnapshotKey{march, {Provider: "aws", Payer: "payer-2", Month: "2026-03"}}
		revisions := map[string]int{"c1": 1, "c9": 1}
		numbers := map[string]int{InputSale + "payer-1": 1, InputSale + "payer-2": 1}
		assigned, added := false, false
		for step := 0; step < 14; step++ {
			switch random.Intn(6) {
			case 5:
				if !added {
					record(t, w.r, onPayer("c7", []string{"payer-1", "payer-2"}[random.Intn(2)]))
					added = true
				}
			case 0:
				id := []string{"c1", "c9"}[random.Intn(2)]
				if revisions[id] == 3 {
					continue
				}
				revisions[id]++
				lines := baseLines()
				if id == "c9" {
					lines = []Line{usedOn("c9", "l9", "acct-b", "5", "0", "5", "u9")}
				}
				if _, err := w.r.RecordPeriod("ws", id, "2026-03", revisions[id], factsOf(lines)); err != nil {
					t.Fatal(err)
				}
				if random.Intn(2) == 0 {
					w.r.Seal("ws", id, "2026-03", revisions[id])
				}
			case 1:
				payer := []string{"payer-1", "payer-2"}[random.Intn(2)]
				key := InputSale + payer
				in := Input{Kind: InputSale, Provider: "aws", Payer: payer, Number: numbers[key] + 1, Supersedes: numbers[key], From: "2026-01", To: "2026-12",
					Sales: []SalePolicy{costPlus("A", fmt.Sprintf("0.%d", 1+random.Intn(8)), false), costPlus("B", "0.1", false)}, Author: "alice"}
				w.input(in)
				numbers[key]++
			case 2:
				if !assigned {
					d := Dismissal{Provider: "aws", Payer: "payer-1", Month: "2026-03", Finding: HoldPayerMoved, Key: "c1", Code: CodeAssignToPayer, AssignTo: []string{"payer-1", "payer-2"}[random.Intn(2)], Author: "alice"}
					view, err := w.r.DismissFinding("ws", d, w.ports)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := w.r.ApproveDismissal("ws", d, view.Digest, "bob", w.ports); err != nil {
						t.Fatal(err)
					}
					assigned = true
				}
			case 3:
				w.r.Restale("ws", []string{"count-1", "usage-payer-2", "rc-payer-1"}[random.Intn(3)], "port_changed")
			default:
				view := w.prepare(keys[random.Intn(2)])
				if view.Complete {
					if _, err := w.release(view, []string{"carol", "dave"}[random.Intn(2)], false); err != nil {
						t.Fatalf("round %d: %v", round, err)
					}
				}
			}
			s := w.r.workspaces["ws"]
			for key, snap := range s.released {
				if snap.state != SnapshotReleased || s.evidence(key).digest != snap.ev.digest {
					t.Fatalf("round %d step %d: a released snapshot cites a changed input", round, step)
				}
			}
			for _, list := range s.snapshots {
				live := 0
				for _, snap := range list {
					if snap.state == SnapshotReleased {
						live++
					}
				}
				if live > 1 {
					t.Fatalf("round %d: two released snapshots", round)
				}
			}
			if twice := allocatedTwice(w); twice != "" {
				t.Fatalf("round %d: %s allocated twice", round, twice)
			}
		}
	}
}

func TestAMovedMonthCountsTowardsLaterBalances(t *testing.T) {
	w := bareWorld(t)
	record(t, w.r, commitmentOf("c1", PaymentAll, "300", RecoveryCharged))
	record(t, w.r, onPayer("c9", "payer-2"))
	approved(t, w.r, "ws", "c1", move(2, "2026-02-10", "payer-2"))
	for index, month := range []string{"2026-01", "2026-02", "2026-03"} {
		f := factsOf([]Line{usedOn("c1", "s"+month, "acct-a", "0", "100", "100", "u1")})
		f.Remaining = []string{"200", "100", "0"}[index]
		state := w.period("c1", month, 1, f)
		if want := map[string]string{"2026-02": ReasonPayerMovedInMonth}[month]; strings.Join(state.Reasons, ",") != want {
			t.Fatalf("%s: %v", month, state.Reasons)
		}
	}
}

func TestConcurrentPrepareReleaseAndWritesStayConsistent(t *testing.T) {
	for round := 0; round < 20; round++ {
		w := ready(t)
		view := w.prepare(march)
		in := saleInput(2, "2026-01", "2026-12")
		in.Supersedes = 1
		var released, superseded error
		race(
			func() { _, released = w.release(view, "carol", false) },
			func() { w.r.PrepareSnapshot("ws", march, "olga", w.ports) },
			func() {
				proposedView, err := w.r.ProposeInput("ws", in, w.ports)
				if err == nil {
					_, superseded = approveInput(w.r, w.ports, proposedView, "bob")
				}
			},
		)
		if superseded != nil {
			t.Fatal(superseded)
		}
		s := w.r.workspaces["ws"]
		for key, snap := range s.released {
			if s.evidence(key).digest != snap.ev.digest {
				t.Fatalf("round %d: a released snapshot cites a superseded input", round)
			}
		}
		if released != nil && refusal(released) != ReasonEvidenceStale && kind(released) != "rejected" {
			t.Fatalf("release: %v", released)
		}
	}
}

func TestAnotherWorkspaceIsUntouched(t *testing.T) {
	w := ready(t)
	w.rights.set("other", "olga", RightOperate, true)
	record(t, w.r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	if _, err := w.r.RecordCommitment("other", commitmentOf("c1", PaymentNone, "0", RecoveryCharged)); err != nil {
		t.Fatal(err)
	}
	before, _ := w.r.PayerMonth("other", march)
	view := w.released("carol")
	w.r.Restale("ws", "count-1", "x")
	after, _ := w.r.PayerMonth("other", march)
	if fmt.Sprint(before) != fmt.Sprint(after) || view.SnapshotKey != march {
		t.Fatal("another workspace changed")
	}
	if _, err := w.r.Snapshot("other", march, 1); kind(err) != "not_found" {
		t.Fatalf("another workspace's snapshot: %v", err)
	}
}
