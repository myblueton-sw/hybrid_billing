package reconcile

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func standingRun(h *harness, id string, revision int, settle bool) {
	spec := rev(id, revision, "USD")
	spec.Document = "inv-" + id
	h.open(spec)
	if settle {
		h.settle(id, "10")
	}
}

func voidRefusal(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInputsUnavailable):
		return InputsUnavailable
	case errors.Is(err, ErrSealedBundle):
		return "sealed"
	case errors.Is(err, ErrBillingLinked):
		return RefusedLinked
	case errors.Is(err, ErrPoolHeld):
		return RefusedPool
	case errors.Is(err, ErrRejected):
		return "rejected"
	}
	return err.Error()
}

func firstRefusal(reasons []string) string {
	if len(reasons) == 0 {
		return ""
	}
	switch reasons[0] {
	case RefusedSealed, RefusedCited:
		return "sealed"
	case IsVoided, RefusedOpen, RefusedSuperseded:
		return "rejected"
	}
	return reasons[0]
}

func TestTheRefusalStandingMatchesWhatTheCommandsRefuse(t *testing.T) {
	h := newHarness(t, nil)
	bundles := &citedBundles{cited: map[string]bool{}}
	if err := h.r.UseSealedBundles(bundles); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"plain", "linked", "sealed", "cited", "balanced", "voided"} {
		standingRun(h, id, 2, true)
	}
	standingRun(h, "open", 2, false)
	for _, id := range []string{"linked", "sealed", "cited"} {
		if _, err := h.r.LinkBilling("ws1", id, billed("rc-"+id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.MarkSealed("ws1", "sealed", "bundle-1"); err != nil {
		t.Fatal(err)
	}
	bundles.cited["ws1/rc-cited"] = true
	if _, err := h.r.recordPool("ws1", "balanced", &PoolBalance{Ref: PoolRef{Kind: CostPool, Pool: "dc", Version: 1}, Total: "10", Allocated: "10", Residual: "0", Shares: 1, Digest: "d1", At: h.clock.at}); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Void("ws1", "voided", VoidedBy); err != nil {
		t.Fatal(err)
	}
	want := map[string]Refusals{
		"plain":    {},
		"open":     {Correction: []string{RefusedOpen}},
		"linked":   {Void: []string{RefusedLinked}, Correction: []string{RefusedLinked}},
		"sealed":   {Void: []string{RefusedSealed, RefusedLinked}, Correction: []string{RefusedSealed, RefusedLinked}},
		"cited":    {Void: []string{RefusedCited, RefusedLinked}, Correction: []string{RefusedCited, RefusedLinked}},
		"balanced": {Void: []string{RefusedPool}},
		"voided":   {Void: []string{IsVoided}},
	}
	check := func(stage string) {
		for id, expected := range want {
			got, err := h.r.Refusals("ws1", id)
			if err != nil || fmt.Sprint(got.Void) != fmt.Sprint(expected.Void) || fmt.Sprint(got.Correction) != fmt.Sprint(expected.Correction) {
				t.Fatalf("%s %s: %+v %v", stage, id, got, err)
			}
			_, voidErr := h.r.ProposeVoid("ws1", id, VoidedBy, "alice")
			if voidRefusal(voidErr) != firstRefusal(got.Void) {
				t.Errorf("%s %s: the void answers %v, the read shows %v", stage, id, voidErr, got.Void)
			}
			if voidErr == nil {
				if err := h.r.WithdrawVoid("ws1", id, VoidedBy, "alice"); err != nil {
					t.Fatal(err)
				}
			}
			fixed := Correction{Issuer: "aws", Account: "acct-1", Document: "inv-" + id, From: 2, To: 1}
			_, correctErr := h.r.ProposeCorrection("ws1", fixed, "alice")
			if voidRefusal(correctErr) != firstRefusal(got.Correction) {
				t.Errorf("%s %s: the correction answers %v, the read shows %v", stage, id, correctErr, got.Correction)
			}
			if correctErr == nil {
				if err := h.r.WithdrawCorrection("ws1", fixed, "alice"); err != nil {
					t.Fatal(err)
				}
			}
			if id != "plain" && id != "open" && voidErr == nil && correctErr == nil {
				t.Errorf("%s %s: nothing refused", stage, id)
			}
		}
	}
	check("live")
	bundles.err = errors.New("evidence unavailable")
	for id, reasons := range map[string][]string{"linked": {InputsUnavailable, RefusedLinked}, "sealed": {InputsUnavailable, RefusedSealed, RefusedLinked},
		"cited": {InputsUnavailable, RefusedLinked}} {
		want[id] = Refusals{Void: reasons, Correction: reasons}
	}
	check("evidence unavailable")
	wantErr(t, second(h.r.Refusals("ws2", "plain")), ErrNotFound, "another workspace")
	wantErr(t, second(h.r.Refusals("ws1", "never")), ErrNotFound, "a missing run")
	wantErr(t, second(h.r.Refusals("ws1", "")), ErrInvalid, "an empty id")
}

func TestTheCorrectionBlockersMatchWhatACorrectionRefuses(t *testing.T) {
	h := newHarness(t, nil)
	for revision := 1; revision <= 3; revision++ {
		h.open(rev(fmt.Sprintf("r%d", revision), revision, "USD"))
		h.settle(fmt.Sprintf("r%d", revision), "10")
	}
	blockers, err := h.r.CorrectionBlockers("ws1", "aws", "acct-1", "inv-100")
	if err != nil || blockers.Total != 2 || fmt.Sprint(blockers.Runs) != "[{r1 1 false [superseded]} {r2 2 false [superseded]}]" {
		t.Fatalf("%+v %v", blockers, err)
	}
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(3, 1), "alice")), ErrRejected, "a correction over a superseded run")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(3, 2), "alice")), nil, "a correction above every blocker")
	if err := h.r.WithdrawCorrection("ws1", fix(3, 2), "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Void("ws1", "r2", VoidedBy); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Evict(h.clock.at.Add(48*time.Hour), time.Hour, func(held Held) bool { return held.Run != "r1" }); err != nil {
		t.Fatal(err)
	}
	blockers, _ = h.r.CorrectionBlockers("ws1", "aws", "acct-1", "inv-100")
	if fmt.Sprint(blockers.Runs) != "[{r1 1 true [evicted]}]" {
		t.Fatalf("%+v", blockers)
	}
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(3, 1), "bob")), nil, "a correction above the evicted run")
	if err := h.r.WithdrawCorrection("ws1", fix(3, 1), "bob"); err != nil {
		t.Fatal(err)
	}
	for _, currency := range []string{"EUR", "GBP", "JPY", "KRW"} {
		h.open(rev("many-"+currency, 4, currency))
	}
	blockers, _ = h.r.CorrectionBlockers("ws1", "aws", "acct-1", "inv-100")
	if blockers.Total != 6 || len(blockers.Runs) != h.r.limits.Listed || blockers.Runs[0].Run != "r1" {
		t.Fatalf("the list is not capped: %+v", blockers)
	}
	wantErr(t, second(h.r.CorrectionBlockers("ws2", "aws", "acct-1", "inv-100")), ErrNotFound, "another workspace")
	wantErr(t, second(h.r.CorrectionBlockers("ws1", "aws", "acct-1", "inv-none")), ErrNotFound, "a missing document")
}

func TestTheRunBillingLinkIsReadPerWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	standingRun(h, "r1", 1, true)
	if link, err := h.r.RunBilling("ws1", "r1"); err != nil || link != nil {
		t.Fatal(link, err)
	}
	if _, err := h.r.LinkBilling("ws1", "r1", billed("rc-1")); err != nil {
		t.Fatal(err)
	}
	if err := h.r.MarkSealed("ws1", "r1", "bundle-1"); err != nil {
		t.Fatal(err)
	}
	link, err := h.r.RunBilling("ws1", "r1")
	if err != nil || link == nil || link.Artifact != "rc-1" || fmt.Sprint(link.Bundles) != "[bundle-1]" {
		t.Fatal(link, err)
	}
	link.Bundles[0] = "changed"
	if again, _ := h.r.RunBilling("ws1", "r1"); again.Bundles[0] != "bundle-1" {
		t.Fatal("the read shares the stored bundles")
	}
	wantErr(t, second(h.r.RunBilling("ws2", "r1")), ErrNotFound, "another workspace")
	wantErr(t, second(h.r.RunBilling("ws1", "r9")), ErrNotFound, "a missing run")
}
