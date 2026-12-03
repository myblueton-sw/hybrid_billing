package reconcile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestAVoidNeedsTwoPeople(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	wantErr(t, second(h.r.ProposeVoid("ws1", "r1", "later", "alice")), ErrInvalid, "an unknown reason")
	wantErr(t, second(h.r.ProposeVoid("ws2", "r1", VoidedBy, "alice")), ErrNotFound, "another workspace")
	wantErr(t, second(h.r.ProposeVoid("ws1", "r9", VoidedBy, "alice")), ErrNotFound, "a missing run")
	proposed, err := h.r.ProposeVoid("ws1", "r1", VoidedBy, "alice")
	if err != nil || proposed.State != VoidProposed || proposed.Proposer != "alice" {
		t.Fatal(proposed, err)
	}
	if again, err := h.r.ProposeVoid("ws1", "r1", VoidedBy, "alice"); err != nil || again != proposed {
		t.Fatal("an identical repeat", again, err)
	}
	wantErr(t, second(h.r.ProposeVoid("ws1", "r1", VoidedBy, "bob")), ErrConflict, "a second proposer")
	wantErr(t, second(h.r.ProposeVoid("ws1", "r1", WrongFigures, "alice")), ErrConflict, "another reason")
	if view := h.view("r1"); view.State != Closed {
		t.Fatal("a proposal voided the run", view)
	}
	wantErr(t, second(h.r.ApproveVoid("ws1", "r1", VoidedBy, "alice", allowAll)), ErrRejected, "self-approval")
	wantErr(t, second(h.r.ApproveVoid("ws1", "r1", VoidedBy, "bob", func(actor string) bool { return actor != "alice" })), ErrRejected, "a proposer who lost the right")
	wantErr(t, second(h.r.ApproveVoid("ws1", "r1", VoidedBy, "carol", allowed)), ErrRejected, "an approver without the right")
	wantErr(t, second(h.r.ApproveVoid("ws1", "r1", WrongFigures, "bob", allowAll)), ErrConflict, "another reason")
	wantErr(t, second(h.r.ApproveVoid("ws1", "r1", VoidedBy, "bob", nil)), ErrInvalid, "no right check")
	wantErr(t, h.r.WithdrawVoid("ws1", "r1", VoidedBy, "bob"), ErrRejected, "a withdrawal by another person")
	if h.view("r1").State != Closed {
		t.Fatal("a refused approval voided the run")
	}
	h.clock.advance(time.Minute)
	done, err := h.r.ApproveVoid("ws1", "r1", VoidedBy, "bob", allowed)
	if err != nil || done.State != VoidApproved || done.Approver != "bob" || !done.Decided.After(done.Proposed) {
		t.Fatal(done, err)
	}
	if again, err := h.r.ApproveVoid("ws1", "r1", VoidedBy, "bob", allowed); err != nil || again != done {
		t.Fatal("an identical repeat", again, err)
	}
	wantErr(t, second(h.r.ApproveVoid("ws1", "r1", VoidedBy, "dave", allowAll)), ErrNotFound, "a decided void approved by another person")
	if view := h.view("r1"); view.State != Voided || view.VoidReason != VoidedBy {
		t.Fatal(view)
	}
	wantErr(t, second(h.r.ProposeVoid("ws1", "r1", VoidedBy, "alice")), ErrRejected, "a voided run")
	wantErr(t, second(h.r.ProposeVoid("ws1", "r1", WrongFigures, "alice")), ErrConflict, "a voided run with another reason")
	h.open(rev("r2", 1, "EUR"))
	if _, err := h.r.ProposeVoid("ws1", "r2", VoidedBy, "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.WithdrawVoid("ws1", "r2", VoidedBy, "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.WithdrawVoid("ws1", "r2", VoidedBy, "alice"), ErrNotFound, "a second withdrawal")
	wantErr(t, second(h.r.ApproveVoid("ws1", "r2", VoidedBy, "bob", allowAll)), ErrNotFound, "an approval after the withdrawal")
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.state(t) != h.r.state(t) {
		t.Fatal("the voids do not replay", err)
	}
	ops := journal.ops(t)
	for index, op := range ops {
		if strings.HasPrefix(op.Kind, "void_") {
			repeated := append(append(append([]Op(nil), ops[:index+1]...), op), ops[index+1:]...)
			if _, _, err := restart(t, h.clock, repeated, testSettings()); !errors.Is(err, ErrJournal) {
				t.Fatalf("a repeated %s record replays: %v", op.Kind, err)
			}
		}
	}
}

func TestAVoidIsRefusedForASealedLinkedOrBalancedRun(t *testing.T) {
	h, journal := journaled(t)
	bundles := &citedBundles{cited: map[string]bool{}}
	if err := h.r.UseSealedBundles(bundles); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"sealed", "linked", "balanced", "cited", "late"} {
		spec := rev(id, 1, "USD")
		spec.Document = "inv-" + id
		h.open(spec)
		h.settle(id, "10")
	}
	for _, id := range []string{"sealed", "linked", "cited"} {
		if _, err := h.r.LinkBilling("ws1", id, billed("rc-"+id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.MarkSealed("ws1", "sealed", "bundle-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.recordPool("ws1", "balanced", &PoolBalance{Ref: PoolRef{Kind: CostPool, Pool: "dc", Version: 1}, Total: "10", Allocated: "10", Residual: "0", Shares: 1, Digest: "d1", At: h.clock.at}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeVoid("ws1", "late", VoidedBy, "alice"); err != nil {
		t.Fatal(err)
	}
	bundles.cited["ws1/rc-cited"] = true
	for id, want := range map[string]error{"sealed": ErrSealedBundle, "linked": ErrBillingLinked, "balanced": ErrPoolHeld, "cited": ErrSealedBundle} {
		wantErr(t, second(h.r.ProposeVoid("ws1", id, VoidedBy, "alice")), want, id)
	}
	if _, err := h.r.LinkBilling("ws1", "late", billed("rc-late")); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.ApproveVoid("ws1", "late", VoidedBy, "bob", allowAll)), ErrBillingLinked, "a run linked after the proposal")
	bundles.cited["ws1/rc-late"] = true
	wantErr(t, second(h.r.ApproveVoid("ws1", "late", VoidedBy, "bob", allowAll)), ErrSealedBundle, "a run cited after the proposal")
	bundles.cited, bundles.err = map[string]bool{}, errors.New("evidence unavailable")
	wantErr(t, second(h.r.ApproveVoid("ws1", "late", VoidedBy, "bob", allowAll)), ErrInputsUnavailable, "an unreadable evidence registry")
	if view := h.view("late"); view.State != Closed {
		t.Fatal("a refused approval voided the run", view)
	}
	ops := journal.ops(t)
	at := len(ops) - 1
	forged := append(append([]Op(nil), ops...), Op{Kind: OpVoidApprove, At: ops[at].At, Workspace: "ws1", ID: "late", Void: VoidedBy, Actor: "bob"})
	if _, _, err := restart(t, h.clock, forged, testSettings()); !errors.Is(err, ErrJournal) || !strings.Contains(err.Error(), "billing_linked") {
		t.Fatalf("an approval over a linked run replays: %v", err)
	}
	pooled := append(append([]Op(nil), ops...), Op{Kind: OpVoidPropose, At: ops[at].At, Workspace: "ws1", ID: "balanced", Void: VoidedBy, Actor: "alice"})
	if _, _, err := restart(t, h.clock, pooled, testSettings()); !errors.Is(err, ErrJournal) || !strings.Contains(err.Error(), "pool_balanced") {
		t.Fatalf("a proposal over a balanced run replays: %v", err)
	}
}

func TestAPendingVoidReplaysAndStaysOutOfRunView(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	encode := func(r *Registry) string {
		view, err := r.Run("ws1", "r1")
		ready, readyErr := r.Readiness("ws1", "r1")
		if err != nil || readyErr != nil {
			t.Fatal(err, readyErr)
		}
		data, _ := json.Marshal([]any{view, ready})
		return string(data)
	}
	before := encode(h.r)
	if pending, err := h.r.PendingVoid("ws1", "r1"); err != nil || pending != nil {
		t.Fatal(pending, err)
	}
	if _, err := h.r.ProposeVoid("ws1", "r1", VoidedBy, "alice"); err != nil {
		t.Fatal(err)
	}
	if after := encode(h.r); after != before {
		t.Fatalf("a pending void changed the run view:\n%s\n%s", before, after)
	}
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() || encode(restarted) != before {
		t.Fatal("a pending void does not replay", err)
	}
	pending, err := restarted.PendingVoid("ws1", "r1")
	if err != nil || pending == nil || pending.Proposer != "alice" || pending.State != VoidProposed {
		t.Fatal(pending, err)
	}
	if got := restarted.PendingProposers("ws1"); fmt.Sprint(got) != "[alice]" {
		t.Fatal(got)
	}
	if got := restarted.PendingProposers("ws2"); len(got) != 0 {
		t.Fatal("another workspace sees the proposal", got)
	}
	wantErr(t, second(h.r.PendingVoid("ws2", "r1")), ErrNotFound, "another workspace")
}

type closingFlow struct {
	name    string
	propose func(r *Registry) error
	close   func(r *Registry, entitled func(string) bool) error
	pending func(r *Registry) bool
}

func closingFlows() []closingFlow {
	return []closingFlow{
		{"void", func(r *Registry) error { return second(r.ProposeVoid("ws1", "r7", VoidedBy, "alice")) },
			func(r *Registry, entitled func(string) bool) error {
				return second(r.CloseVoid("ws1", "r7", VoidedBy, "bob", entitled))
			},
			func(r *Registry) bool { pending, _ := r.PendingVoid("ws1", "r7"); return pending != nil }},
		{"correction", func(r *Registry) error { return second(r.ProposeCorrection("ws1", fix(7, 1), "alice")) },
			func(r *Registry, entitled func(string) bool) error {
				return second(r.CloseCorrection("ws1", fix(7, 1), "bob", entitled))
			},
			func(r *Registry) bool {
				open, _, _ := r.Corrections("ws1", "aws", "acct-1", "inv-100")
				return open != nil
			}},
		{"profile", func(r *Registry) error { return second(r.ProposeProfile(1, only(ProviderDocument), "alice")) },
			func(r *Registry, entitled func(string) bool) error { return second(r.CloseProfile(2, "bob", entitled)) },
			func(r *Registry) bool { _, err := r.PendingProfile(); return err == nil }},
	}
}

func TestALostRightClosesTheProposal(t *testing.T) {
	lost := func(actor string) bool { return actor != "alice" }
	for _, flow := range closingFlows() {
		h, journal := journaled(t)
		h.open(rev("r1", 1, "USD"))
		h.settle("r1", "10")
		h.open(rev("r7", 7, "USD"))
		h.settle("r7", "10")
		wantErr(t, flow.close(h.r, lost), ErrNotFound, flow.name+": nothing pending")
		if err := flow.propose(h.r); err != nil {
			t.Fatal(flow.name, err)
		}
		before := h.r.dump() + h.r.profileDump()
		wantErr(t, flow.close(h.r, allowAll), ErrRejected, flow.name+": a proposer who holds the right")
		wantErr(t, flow.close(h.r, nil), ErrInvalid, flow.name+": no right check")
		if after := h.r.dump() + h.r.profileDump(); after != before || !flow.pending(h.r) {
			t.Fatalf("%s: a refused closing changed the state", flow.name)
		}
		h.clock.advance(time.Minute)
		if err := flow.close(h.r, lost); err != nil {
			t.Fatal(flow.name, err)
		}
		if flow.pending(h.r) {
			t.Fatalf("%s: the proposal is still pending", flow.name)
		}
		if h.view("r7").State != Closed {
			t.Fatalf("%s: a closing voided the run", flow.name)
		}
		wantErr(t, flow.close(h.r, lost), ErrNotFound, flow.name+": a second closing")
		ops := journal.ops(t)
		last := ops[len(ops)-1]
		if !closing(last.Kind) || last.Reason != RequesterLostRight || last.Actor != "bob" {
			t.Fatalf("%s: %+v", flow.name, last)
		}
		restarted, _, err := restart(t, h.clock, ops, testSettings())
		if err != nil || restarted.state(t) != h.r.state(t) {
			t.Fatal(flow.name, "the closing does not replay", err)
		}
		if err := flow.propose(restarted); err != nil {
			t.Fatal(flow.name, "a new proposal after the closing", err)
		}
		for name, change := range map[string]func(*Op){
			"another reason": func(op *Op) { op.Reason = "withdrawn" },
			"no reason":      func(op *Op) { op.Reason = "" },
			"another kind": func(op *Op) {
				op.Kind = map[string]string{"void": OpVoidWithdraw, "correction": OpCorrectWithdraw, "profile": OpProfileWithdraw}[flow.name]
			},
			"another proposal": func(op *Op) {
				op.Version, op.ID = 5, "r1"
				if op.Correction != nil {
					op.Correction = &Correction{Issuer: "aws", Account: "acct-1", Document: "inv-100", From: 7, To: 2}
				}
			},
		} {
			damaged := append([]Op(nil), ops...)
			copied := last
			change(&copied)
			damaged[len(damaged)-1] = copied
			if _, _, err := restart(t, h.clock, damaged, testSettings()); !errors.Is(err, ErrJournal) {
				t.Fatalf("%s: a closing with %s replays: %v", flow.name, name, err)
			}
		}
		withoutProposal := append([]Op(nil), ops[:len(ops)-2]...)
		withoutProposal = append(withoutProposal, last)
		if _, _, err := restart(t, h.clock, withoutProposal, testSettings()); !errors.Is(err, ErrJournal) {
			t.Fatalf("%s: a closing without a pending proposal replays: %v", flow.name, err)
		}
		repeated := append(append([]Op(nil), ops...), last)
		if _, _, err := restart(t, h.clock, repeated, testSettings()); !errors.Is(err, ErrJournal) {
			t.Fatalf("%s: a repeated closing replays: %v", flow.name, err)
		}
		reasoned := append([]Op(nil), ops...)
		for index, op := range reasoned {
			if op.Kind == OpClose {
				op.Reason = RequesterLostRight
				reasoned[index] = op
				break
			}
		}
		if _, _, err := restart(t, h.clock, reasoned, testSettings()); !errors.Is(err, ErrJournal) {
			t.Fatalf("%s: a closing reason on another record replays: %v", flow.name, err)
		}
	}
}

func TestAClosedCorrectionStaysInTheHistory(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	h.open(rev("r7", 7, "USD"))
	h.settle("r7", "10")
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.CloseCorrection("ws1", fix(7, 2), "bob", denyAll)), ErrConflict, "another correction")
	closed, err := h.r.CloseCorrection("ws1", fix(7, 1), "bob", denyAll)
	if err != nil || closed.State != CorrectionClosed || closed.Closer != "bob" || closed.Closing != RequesterLostRight || closed.Approver != "" {
		t.Fatal(closed, err)
	}
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "bob", allowAll)), ErrNotFound, "an approval after the closing")
	open, history, err := h.r.Corrections("ws1", "aws", "acct-1", "inv-100")
	if err != nil || open != nil || len(history) != 1 || history[0].State != CorrectionClosed {
		t.Fatal(open, history, err)
	}
	if _, err := h.r.ProposeProfile(1, only(ProviderDocument), "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.CloseProfile(3, "bob", denyAll)), ErrConflict, "another version")
	profile, err := h.r.CloseProfile(2, "bob", denyAll)
	if err != nil || profile.State != ProfileClosed || profile.Proposer != "alice" || profile.Version != 2 {
		t.Fatal(profile, err)
	}
	if active, err := h.r.ActiveProfile(); err != nil || active.Version != 1 {
		t.Fatal(active, err)
	}
}

func TestAFailedVoidOrClosingWriteStopsTheRegistry(t *testing.T) {
	for name, act := range map[string]func(h *harness) error{
		"void propose":     func(h *harness) error { return second(h.r.ProposeVoid("ws1", "r1", VoidedBy, "carol")) },
		"void approve":     func(h *harness) error { return second(h.r.ApproveVoid("ws1", "r7", VoidedBy, "bob", allowAll)) },
		"void withdraw":    func(h *harness) error { return h.r.WithdrawVoid("ws1", "r7", VoidedBy, "alice") },
		"void close":       func(h *harness) error { return second(h.r.CloseVoid("ws1", "r7", VoidedBy, "bob", denyAll)) },
		"correction close": func(h *harness) error { return second(h.r.CloseCorrection("ws1", fix(7, 1), "bob", denyAll)) },
		"profile close":    func(h *harness) error { return second(h.r.CloseProfile(2, "bob", denyAll)) },
	} {
		h, journal := journaled(t)
		h.open(rev("r1", 1, "USD"))
		h.settle("r1", "10")
		h.open(rev("r7", 7, "USD"))
		h.settle("r7", "10")
		for _, step := range []error{second(h.r.ProposeVoid("ws1", "r7", VoidedBy, "alice")), second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")),
			second(h.r.ProposeProfile(1, only(ProviderDocument), "alice"))} {
			if step != nil {
				t.Fatal(name, step)
			}
		}
		kept := journal.ops(t)
		journal.fail = true
		if err := act(h); !errors.Is(err, ErrJournal) || !h.r.Failed() {
			t.Fatalf("%s: %v", name, err)
		}
		journal.fail = false
		for index, refused := range []error{second(h.r.PendingVoid("ws1", "r7")), second(h.r.ProposeVoid("ws1", "r1", VoidedBy, "alice")), second(h.r.Run("ws1", "r7")),
			second(h.r.PendingProfile())} {
			if !errors.Is(refused, ErrJournal) {
				t.Errorf("%s: call %d after a failed write: %v", name, index, refused)
			}
		}
		if len(journal.ops(t)) != len(kept) {
			t.Fatalf("%s: a stopped registry wrote", name)
		}
		restored, _, err := restart(t, h.clock, kept, testSettings())
		if err != nil {
			t.Fatal(name, err)
		}
		pending, err := restored.PendingVoid("ws1", "r7")
		profile, profileErr := restored.PendingProfile()
		open, _, correctionErr := restored.Corrections("ws1", "aws", "acct-1", "inv-100")
		if err != nil || pending == nil || profileErr != nil || profile.Version != 2 || correctionErr != nil || open == nil || restored.dump() == "" {
			t.Fatalf("%s: the restart holds the change that was not written", name)
		}
	}
}

type journalBeforeStep11 struct {
	Kind       string         `json:"kind,omitempty"`
	At         time.Time      `json:"at,omitempty"`
	Workspace  string         `json:"workspace,omitempty"`
	ID         string         `json:"id,omitempty"`
	Settings   *Settings      `json:"settings,omitempty"`
	Version    int            `json:"version,omitempty"`
	Profile    *Profile       `json:"profile,omitempty"`
	Actor      string         `json:"actor,omitempty"`
	Spec       *RunSpec       `json:"spec,omitempty"`
	Part       *Part          `json:"part,omitempty"`
	Line       *Line          `json:"line,omitempty"`
	Void       VoidReason     `json:"void,omitempty"`
	Correction *Correction    `json:"correction,omitempty"`
	Document   *DocumentLink  `json:"document,omitempty"`
	Counted    *CountedLink   `json:"counted,omitempty"`
	Checked    *LineCheck     `json:"checked,omitempty"`
	Billing    *BillingRecord `json:"billing,omitempty"`
	Pool       *PoolBalance   `json:"pool,omitempty"`
	Gone       []string       `json:"gone,omitempty"`
}

func TestAJournalWrittenBeforeStep11ReplaysUnchanged(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	h.open(rev("r7", 7, "USD"))
	h.settle("r7", "10")
	if err := h.r.Void("ws1", "r7", WrongFigures); err != nil {
		t.Fatal(err)
	}
	h.open(rev("r8", 8, "USD"))
	h.settle("r8", "10")
	steps := []error{
		second(h.r.ProposeCorrection("ws1", fix(8, 1), "alice")), h.r.WithdrawCorrection("ws1", fix(8, 1), "alice"),
		second(h.r.ProposeCorrection("ws1", fix(8, 1), "alice")), second(h.r.ApproveCorrection("ws1", fix(8, 1), "bob", allowAll)),
		second(h.r.ProposeProfile(1, only(ProviderDocument), "alice")), h.r.WithdrawProfile(2, []Basis{ProviderDocument}, "alice"),
		second(h.r.ProposeProfile(1, only(ProviderDocument, InternalCost), "alice")), second(h.r.ApproveProfile(2, []Basis{ProviderDocument, InternalCost}, "bob", allowAll)),
	}
	for index, err := range steps {
		if err != nil {
			t.Fatal(index, err)
		}
	}
	journal.mu.Lock()
	lines := append([][]byte(nil), journal.lines...)
	journal.mu.Unlock()
	kinds := map[string]bool{}
	for _, line := range lines {
		var old journalBeforeStep11
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&old); err != nil {
			t.Fatalf("a record does not decode as written before step 11: %v %s", err, line)
		}
		encoded, err := json.Marshal(old)
		if err != nil || !bytes.Equal(encoded, line) {
			t.Fatalf("a record's bytes differ from the encoding before step 11:\n%s\n%s", line, encoded)
		}
		kinds[old.Kind] = true
	}
	for _, kind := range []string{OpCorrectPropose, OpCorrectApprove, OpCorrectWithdraw, OpProfilePropose, OpProfileApprove, OpProfileWithdraw, OpVoid} {
		if !kinds[kind] {
			t.Fatalf("the journal holds no %s record", kind)
		}
	}
	once, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || once.state(t) != h.r.state(t) {
		t.Fatal("a journal written before step 11 does not replay", err)
	}
	twice, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || twice.state(t) != once.state(t) {
		t.Fatal("a second restart", err)
	}
}
