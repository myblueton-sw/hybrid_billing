package reconcile

import (
	"errors"
	"testing"
)

func billed(artifact string) BillingRecord {
	return BillingRecord{Customer: "cust-1", Period: "2026-10", Artifact: artifact}
}

func TestBillingLinksAndSealedBundles(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("r1", 1, "USD"))
	wantErr(t, second(h.r.LinkBilling("ws1", "r1", billed("rc-1"))), ErrRejected, "an open run")
	h.settle("r1", "10")
	h.open(rev("r7", 7, "USD"))
	wantErr(t, second(h.r.LinkBilling("ws1", "r1", billed("rc-1"))), ErrRejected, "a superseded run")
	h.settle("r7", "10")
	if _, err := h.r.LinkBilling("ws1", "r7", billed("rc-7")); err != nil {
		t.Fatal(err)
	}
	if again, err := h.r.LinkBilling("ws1", "r7", billed("rc-7")); err != nil || again.Artifact != "rc-7" {
		t.Fatal("an identical repeat", again, err)
	}
	wantErr(t, second(h.r.LinkBilling("ws1", "r7", BillingRecord{Customer: "cust-2", Period: "2026-10", Artifact: "rc-7"})), ErrConflict, "another customer")
	wantErr(t, second(h.r.LinkBilling("ws1", "r7", BillingRecord{Customer: "cust-1", Period: "2026-10", Artifact: "rc-7", Bundle: "b"})), ErrInvalid, "a bundle on a link")
	wantErr(t, second(h.r.LinkBilling("ws2", "r7", billed("rc-7"))), ErrNotFound, "another workspace")
	wantErr(t, h.r.MarkSealed("ws1", "r1", "bundle-1"), ErrNotFound, "a run without a link")
	if links, err := h.r.BillingLinks("ws2", "cust-1", "2026-10"); err != nil || len(links) != 0 {
		t.Fatal("another workspace sees the link", links, err)
	}
	if links, err := h.r.BillingLinks("ws1", "cust-1", "2026-11"); err != nil || len(links) != 0 {
		t.Fatal("another period sees the link", links, err)
	}
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal("a linked but unsealed run can still be corrected", err)
	}
	if err := h.r.WithdrawCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.MarkSealed("ws1", "r7", "bundle-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.MarkSealed("ws1", "r7", "bundle-1"); err != nil {
		t.Fatal("a repeated seal", err)
	}
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrSealedBundle, "a correction that touches a sealed run")
	links, err := h.r.BillingLinks("ws1", "cust-1", "2026-10")
	if err != nil || len(links) != 1 || links[0].Run != "r7" || len(links[0].Bundles) != 1 {
		t.Fatal(links, err)
	}
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() {
		t.Fatal("billing links do not replay", err)
	}
	if again, _ := restarted.BillingLinks("ws1", "cust-1", "2026-10"); len(again) != 1 || again[0].Bundles[0] != "bundle-1" {
		t.Fatal(again)
	}
	wantErr(t, second(restarted.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrSealedBundle, "after a restart")
	ops := journal.ops(t)
	for index, op := range ops {
		if op.Kind == OpBillingSealed || op.Kind == OpBillingLink {
			repeated := append(append(append([]Op(nil), ops[:index+1]...), op), ops[index+1:]...)
			if _, _, err := restart(t, h.clock, repeated, testSettings()); !errors.Is(err, ErrJournal) {
				t.Fatalf("a repeated %s record replays: %v", op.Kind, err)
			}
		}
	}
}

func TestACorrectionBeforeSealingVoidsTheLinkedRun(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	h.open(rev("r7", 7, "USD"))
	h.settle("r7", "10")
	if _, err := h.r.LinkBilling("ws1", "r7", billed("rc-7")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveCorrection("ws1", fix(7, 1), "bob", allowAll); err != nil {
		t.Fatal(err)
	}
	if got := h.ready("r7"); got != "not_ready[voided] undetermined" {
		t.Fatal("a linked run voided by a correction:", got)
	}
	wantErr(t, h.r.MarkSealed("ws1", "r7", "bundle-1"), ErrRejected, "a seal that would cite a voided run")
}

type citedBundles struct {
	cited map[string]bool
	err   error
	calls int
}

func (c *citedBundles) Cited(workspaceID string, artifacts []string) (bool, error) {
	c.calls++
	if c.err != nil {
		return false, c.err
	}
	for _, artifact := range artifacts {
		if c.cited[workspaceID+"/"+artifact] {
			return true, nil
		}
	}
	return false, nil
}

func TestASealedBundleIsFoundEvenWithoutTheMark(t *testing.T) {
	h, journal := journaled(t)
	bundles := &citedBundles{cited: map[string]bool{}}
	if err := h.r.UseSealedBundles(bundles); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.UseSealedBundles(bundles), ErrConflict, "a second source")
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	h.open(rev("r7", 7, "USD"))
	h.settle("r7", "10")
	if _, err := h.r.LinkBilling("ws1", "r7", billed("rc-7")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	bundles.cited["ws1/rc-7"] = true
	wantErr(t, second(h.r.ApproveCorrection("ws1", fix(7, 1), "bob", allowAll)), ErrSealedBundle, "a bundle sealed after the proposal, never marked")
	if err := h.r.WithdrawCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrSealedBundle, "a proposal over an unmarked sealed run")
	bundles.cited, bundles.err = map[string]bool{"ws2/rc-7": true}, nil
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal("a bundle of another workspace", err)
	}
	if err := h.r.WithdrawCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	bundles.err = errors.New("evidence unavailable")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrInputsUnavailable, "an unreadable evidence registry")
	bundles.err, bundles.cited = nil, map[string]bool{"ws1/rc-7": true}
	clock := h.clock
	profile := testSettings()
	restarted, _, err := restart(t, clock, journal.ops(t), profile)
	if err != nil {
		t.Fatal(err)
	}
	if err := restarted.UseSealedBundles(bundles); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(restarted.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrSealedBundle, "after a restart without any mark")
}
