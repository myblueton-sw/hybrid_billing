package reconcile

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

func rev(id string, revision int, currency string) RunSpec {
	spec := doc(id, revision, currency, "10", 1)
	spec.Rounding = "0"
	return spec
}

func fix(from, to int) Correction {
	return Correction{Issuer: "aws", Account: "acct-1", Document: "inv-100", From: from, To: to}
}

func allowed(actor string) bool { return actor != "carol" }

func (h *harness) settle(id, total string) {
	h.t.Helper()
	h.post(id, bill("p-"+id, total))
	h.close(id)
}

func TestARevisionOpenedTooHighIsCorrectedByTwoPersons(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("true-1", 1, "USD"))
	h.settle("true-1", "10")
	h.open(rev("wrong-7", 7, "USD"))
	wantErr(t, second(h.r.Open(rev("again-1", 1, "EUR"))), ErrRejected, "a revision below the known one")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrRejected, "a run open above the target")
	h.settle("wrong-7", "9")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(6, 1), "alice")), ErrConflict, "a from that is not the known revision")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 7), "alice")), ErrInvalid, "a to that does not lower it")
	wantErr(t, second(h.r.ProposeCorrection("ws2", fix(7, 1), "alice")), ErrNotFound, "another workspace")
	proposed, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice")
	if err != nil || proposed.State != CorrectionProposed {
		t.Fatal(proposed, err)
	}
	if again, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil || !again.Proposed.Equal(proposed.Proposed) {
		t.Fatal(again, err)
	}
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 2), "alice")), ErrConflict, "a second correction")
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "alice", allowAll)), ErrRejected, "self-approval")
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "bob", func(actor string) bool { return actor != "alice" })), ErrRejected, "a proposer who lost the right")
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "carol", allowed)), ErrRejected, "an approver without the right")
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 2), "bob", allowAll)), ErrConflict, "another correction")
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "bob", nil)), ErrInvalid, "no right check")
	wantErr(t, h.r.WithdrawCorrection("ws1", fix(7, 1), "bob"), ErrRejected, "a withdrawal by another person")
	if h.view("wrong-7").State != Closed {
		t.Fatal("a refused approval voided the run")
	}
	h.clock.advance(time.Minute)
	done, err := h.r.ApproveCorrection("ws1", fix(7, 1), "bob", allowed)
	if err != nil || done.State != CorrectionApproved || len(done.Voided) != 1 || done.Voided[0] != "wrong-7" || !done.Decided.After(done.Proposed) {
		t.Fatal(done, err)
	}
	if again, err := h.r.ApproveCorrection("ws1", fix(7, 1), "bob", allowed); err != nil || fmt.Sprint(again) != fmt.Sprint(done) {
		t.Fatal(again, err)
	}
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "dave", allowAll)), ErrNotFound, "a decided correction approved by another person")
	if view := h.view("wrong-7"); view.State != Voided || view.VoidReason != WrongRevision {
		t.Fatal(view)
	}
	if view := h.view("true-1"); !view.Superseded || h.ready("true-1") != "not_ready[superseded] undetermined" {
		t.Fatal("the correction undid a supersession", view)
	}
	h.open(rev("again-1", 1, "EUR"))
	wantErr(t, second(h.r.Open(rev("twice-1", 1, "USD"))), ErrConflict, "the subject the superseded run holds")
	current, err := h.r.Current("ws1", "aws", "acct-1", "inv-100")
	if err != nil || current.Revision != 1 || len(current.Runs) != 1 || current.Runs[0].ID != "again-1" || current.Superseded.Total != 1 {
		t.Fatalf("%+v %v", current, err)
	}
	open, history, err := h.r.Corrections("ws1", "aws", "acct-1", "inv-100")
	if err != nil || open != nil || len(history) != 1 || history[0].Approver != "bob" {
		t.Fatal(open, history, err)
	}
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.state(t) != h.r.state(t) {
		t.Fatal("the correction does not replay", err)
	}
}

func TestACorrectionNeverGoesBelowACompletedRevision(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r2", 2, "USD"))
	h.settle("r2", "10")
	h.open(rev("r5", 5, "USD"))
	h.settle("r5", "10")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(5, 1), "alice")), ErrRejected, "below a closed revision")
	if _, err := h.r.ProposeCorrection("ws1", fix(5, 2), "alice"); err != nil {
		t.Fatal(err)
	}
	h.open(rev("r5e", 5, "EUR"))
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(5, 2), "bob", allowAll)), ErrRejected, "a run opened above the target after the proposal")
	if err := h.r.Void("ws1", "r5e", VoidedBy); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveCorrection("ws1", fix(5, 2), "bob", allowAll); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Void("ws1", "r2", WrongFigures); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeCorrection("ws1", fix(2, 1), "alice"); err != nil {
		t.Fatal("a voided run is not a completion", err)
	}
	if err := h.r.WithdrawCorrection("ws1", fix(2, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.WithdrawCorrection("ws1", fix(2, 1), "alice"), ErrNotFound, "a withdrawn correction")
	wantErr(t, h.r.Void("ws1", "r2", WrongRevision), ErrInvalid, "wrong_revision outside a correction")
}

func TestAnUnexplainedRunIsCompleted(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("d1", 1, "USD"))
	h.post("d1", bill("p1", "8"))
	if h.close("d1") != Unexplained {
		t.Fatal("not unexplained")
	}
	if state, err := h.r.Complete("ws1", "d1"); err != nil || state != Open {
		t.Fatal(state, err)
	}
	if state, err := h.r.Complete("ws1", "d1"); err != nil || state != Open {
		t.Fatal("a repeated completion", state, err)
	}
	wantErr(t, second(h.r.Post("ws1", "d1", bill("p2", "2"))), ErrRejected, "a part after the first close")
	if h.ready("d1") != "not_ready[not_closed] undetermined" {
		t.Fatal(h.ready("d1"))
	}
	h.explain("d1", explain("l1", Support, "1", "support-1"))
	if h.close("d1") != Unexplained {
		t.Fatal("half explained")
	}
	if parts, err := h.r.Parts("ws1", "d1", 0, 5); err != nil || len(parts) != 1 {
		t.Fatal(parts, err)
	}
	if lines, err := h.r.Lines("ws1", "d1", 0, 5); err != nil || len(lines) != 1 {
		t.Fatal(lines, err)
	}
	if _, err := h.r.Complete("ws1", "d1"); err != nil {
		t.Fatal(err)
	}
	h.explain("d1", explain("l2", Tax, "1", "tax-1"))
	if h.close("d1") != Explained || h.ready("d1") != "ready[] determined" {
		t.Fatal(h.ready("d1"))
	}
	closes, err := h.r.Closes("ws1", "d1")
	if err != nil || len(closes) != 3 || closes[0].Verdict != Unexplained || closes[0].Residual != "2" || closes[1].Residual != "1" || closes[2].Verdict != Explained || closes[2].Lines != 2 {
		t.Fatalf("%+v %v", closes, err)
	}
	lines, err := h.r.Lines("ws1", "d1", 0, 5)
	if err != nil || len(lines) != 2 || lines[0].ID != "l1" || lines[1].ID != "l2" {
		t.Fatal("the line pages are stale", lines, err)
	}
	sum := zero()
	for _, made := range lines {
		amount, _ := parse(h.r.profile, made.Amount)
		sum.add(amount, 1)
	}
	if view := h.view("d1"); sum.text() != view.Explained || view.Explained != "2" {
		t.Fatal("the listed lines differ from the explained sum", sum.text(), view.Explained)
	}
	if parts := h.view("d1").Posted; parts != 1 {
		t.Fatal(parts)
	}
	wantErr(t, second(h.r.Complete("ws1", "d1")), ErrRejected, "an explained run")
	h.open(rev("d2", 1, "EUR"))
	wantErr(t, second(h.r.Complete("ws1", "d2")), ErrRejected, "an open run")
	h.post("d2", Part{ID: "e1", Amount: "1", Currency: "EUR", Kind: Billed, Source: "e"})
	h.close("d2")
	h.open(rev("d3", 2, "USD"))
	wantErr(t, second(h.r.Complete("ws1", "d2")), ErrRejected, "a superseded run")
	h.open(priced("price"))
	wantErr(t, second(h.r.Complete("ws1", "price")), ErrRejected, "another basis")
	h.post("d3", bill("p3", "1"))
	h.close("d3")
	if err := h.r.Void("ws1", "d3", WrongFigures); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.Complete("ws1", "d3")), ErrRejected, "a voided run")
	wantErr(t, second(h.r.Complete("ws9", "d3")), ErrNotFound, "another workspace")
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.state(t) != h.r.state(t) {
		t.Fatal("completion does not replay", err)
	}
	ops := journal.ops(t)
	for index, op := range ops {
		if op.Kind == OpComplete {
			damaged := append(append(append([]Op(nil), ops[:index+1]...), op), ops[index+1:]...)
			if _, _, err := restart(t, h.clock, damaged, testSettings()); !errors.Is(err, ErrJournal) {
				t.Fatal("a repeated completion record replays", err)
			}
			break
		}
	}
}

func TestCorrectionsNeverGoBelowACompletion(t *testing.T) {
	random := rand.New(rand.NewSource(1931))
	reached := map[string]int{}
	for round := 0; round < 200; round++ {
		h, journal := journaled(t)
		superseded := map[string]bool{}
		var ids []string
		for step := 0; step < 50; step++ {
			h.clock.advance(time.Duration(random.Intn(30)) * time.Second)
			pick := "none"
			if len(ids) > 0 {
				pick = ids[random.Intn(len(ids))]
			}
			from, to := 1+random.Intn(6), 1+random.Intn(5)
			if random.Intn(2) == 0 {
				if view, err := h.r.Current("ws1", "aws", "acct-1", "inv-100"); err == nil {
					from = view.Revision
				}
			}
			actor := []string{"alice", "bob", "carol"}[random.Intn(3)]
			kind, err := "", error(nil)
			switch random.Intn(10) {
			case 0, 1:
				kind = "open"
				id := fmt.Sprintf("r%d", step)
				_, err = h.r.Open(rev(id, 1+random.Intn(6), []string{"USD", "EUR"}[random.Intn(2)]))
				if err == nil {
					ids = append(ids, id)
				}
			case 2:
				kind = "post"
				view, _ := h.r.Run("ws1", pick)
				_, err = h.r.Post("ws1", pick, Part{ID: "p", Amount: []string{"10", "7"}[random.Intn(2)], Currency: view.Spec.Currency, Kind: Billed, Source: "s-" + pick})
			case 3:
				kind = "explain"
				view, _ := h.r.Run("ws1", pick)
				_, err = h.r.Explain("ws1", pick, Line{ID: fmt.Sprintf("l%d", step), Category: Tax, Amount: "3", Currency: view.Spec.Currency, ItemType: InternalItem, Item: fmt.Sprintf("i%d", step), Evidence: "e"})
			case 4:
				kind = "close"
				_, _, err = h.r.Close("ws1", pick)
			case 5:
				kind = "void"
				err = h.r.Void("ws1", pick, VoidedBy)
			case 6:
				kind = "complete"
				_, err = h.r.Complete("ws1", pick)
			case 7:
				kind = "propose"
				_, err = h.r.ProposeCorrection("ws1", fix(from, to), actor)
			case 8:
				kind = "approve"
				stated := fix(from, to)
				if open, _, _ := h.r.Corrections("ws1", "aws", "acct-1", "inv-100"); open != nil && random.Intn(4) > 0 {
					stated = open.Correction
				}
				_, err = h.r.ApproveCorrection("ws1", stated, actor, allowed)
			default:
				kind = "withdraw"
				if open, _, _ := h.r.Corrections("ws1", "aws", "acct-1", "inv-100"); open != nil {
					err = h.r.WithdrawCorrection("ws1", open.Correction, actor)
				}
			}
			reached[kind+" "+errName(err)]++
			if errName(err) == "unknown" || errors.Is(err, ErrJournal) {
				t.Fatalf("round %d step %d %s: %v", round, step, kind, err)
			}
			current, err := h.r.Current("ws1", "aws", "acct-1", "inv-100")
			if err != nil {
				continue
			}
			for _, id := range ids {
				view := h.view(id)
				if view.WasClosed && view.State != Voided && view.Spec.Revision > current.Revision {
					t.Fatalf("round %d step %d: the known revision %d is below completed run %s at %d", round, step, current.Revision, id, view.Spec.Revision)
				}
				if view.State == Open && view.Spec.Revision > current.Revision {
					t.Fatalf("round %d step %d: open run %s above the known revision", round, step, id)
				}
				if superseded[id] && !view.Superseded {
					t.Fatalf("round %d step %d: the supersession of %s was undone", round, step, id)
				}
				superseded[id] = superseded[id] || view.Superseded
			}
		}
		restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
		if err != nil || restarted.state(t) != h.r.state(t) {
			t.Fatalf("round %d does not replay: %v", round, err)
		}
	}
	for _, kind := range []string{"approve ok", "approve rejected", "propose ok", "propose rejected", "propose conflict", "complete ok", "withdraw ok"} {
		if reached[kind] == 0 {
			t.Errorf("no round reached %q: %v", kind, reached)
		}
	}
}
