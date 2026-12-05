package claims

import (
	"strings"
	"testing"
)

func fingerprint(tail string) string {
	return strings.Repeat("a", 64-len(tail)) + tail
}

func printedUsage(id, contract, src, quantity, amount, print string) Application {
	a := usage(id, contract, src, quantity, amount)
	a.Fingerprint = print
	return a
}

func TestRestatementUnderANewSourceLine(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	billed(t, r, printedUsage("orig", "c1", "line-1", "10", "5", fingerprint("1")))
	if reason := refused(t, r, printedUsage("new", "c1", "line-2", "10", "5", fingerprint("1"))); reason != ReasonUsageRestated {
		t.Fatalf("same fingerprint under a new line: %s", reason)
	}
	reserved(t, r, printedUsage("other", "c1", "line-3", "1", "1", fingerprint("2")))
	reserved(t, r, printedUsage("more", "c1", "line-1", "5", "2", fingerprint("1")))
	reserved(t, r, usage("blank", "c1", "line-3", "1", "1"))
	if _, err := r.Reverse("ws", Reversal{ID: "rv", Application: "orig", Quantity: "10", Amount: "5"}, "clerk-1"); err != nil {
		t.Fatal(err)
	}
	pendingFix := printedUsage("fix-0", "c1", "line-2", "10", "5", fingerprint("1"))
	pendingFix.CorrectsKind, pendingFix.Corrects = CorrectsReversal, "rv"
	if _, err := r.Reserve("ws", pendingFix, "runner-1"); kind(err) != "rejected" {
		t.Fatalf("a pending reversal does not correct: %v", err)
	}
	r.Release("ws", "more", "runner-1")
	if _, err := r.ApproveReversal("ws", "rv", "lead-1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.Application("ws", "orig"); v.State != StateReversed {
		t.Fatal("reversed")
	}
	reserved(t, r, pendingFix)
}

func TestCorrectsNamesAnEffectiveReversalOfTheOriginal(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	billed(t, r, printedUsage("orig", "c1", "line-1", "10", "5", fingerprint("1")))
	billed(t, r, printedUsage("else", "c1", "line-3", "10", "5", fingerprint("3")))
	reverse(t, r, "rv-else", "else", "1", "1")
	reverse(t, r, "rv", "orig", "4", "2")
	wrong := printedUsage("fix-1", "c1", "line-2", "4", "2", fingerprint("1"))
	wrong.CorrectsKind, wrong.Corrects = CorrectsReversal, "rv-else"
	if reason := refused(t, r, wrong); reason != ReasonUsageRestated {
		t.Fatalf("a reversal of another line: %s", reason)
	}
	fix := wrong
	fix.ID, fix.Corrects = "fix-2", "rv"
	if d := reserve(t, r, fix); d.Reason != "" {
		t.Fatalf("an effective reversal of the original, still partly active: %+v", d)
	}
}

func TestDismissals(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	billed(t, r, printedUsage("orig", "c1", "line-1", "10", "5", fingerprint("1")))
	again := printedUsage("new", "c1", "line-2", "10", "5", fingerprint("1"))
	v, err := r.DismissRestatement("ws", "line-2", "line-1", "clerk-1")
	if err != nil || v.State != DismissalPending || v.Source != "line-1" || v.Other != "line-2" {
		t.Fatalf("record: %v %+v", err, v)
	}
	if reason := refused(t, r, again); reason != ReasonUsageRestated {
		t.Fatalf("one person does not dismiss: %s", reason)
	}
	if _, err := r.ApproveDismissal("ws", "line-1", "line-2", "clerk-1"); kind(err) != "rejected" {
		t.Fatalf("the author approving: %v", err)
	}
	if v, err := r.DismissRestatement("ws", "line-1", "line-2", "clerk-1"); err != nil || v.State != DismissalPending {
		t.Fatalf("repeat in either order: %v", err)
	}
	if _, err := r.DismissRestatement("ws", "line-1", "line-2", "clerk-2"); kind(err) != "conflict" {
		t.Fatalf("another author: %v", err)
	}
	if v, err := r.ApproveDismissal("ws", "line-2", "line-1", "lead-1"); err != nil || v.State != DismissalEffective || v.Approver != "lead-1" {
		t.Fatalf("approve: %v %+v", err, v)
	}
	if _, err := r.ApproveDismissal("ws", "line-1", "line-2", "lead-1"); err != nil {
		t.Fatal("repeat approval")
	}
	if _, err := r.ApproveDismissal("ws", "line-1", "line-2", "lead-2"); kind(err) != "conflict" {
		t.Fatal("another approver")
	}
	if v, err := r.Dismissal("ws", "line-2", "line-1"); err != nil || v.State != DismissalEffective {
		t.Fatalf("read: %v", err)
	}
	reserved(t, r, again)
	billed(t, r, printedUsage("third", "c1", "line-5", "1", "1", fingerprint("9")))
	if reason := refused(t, r, printedUsage("fourth", "c1", "line-6", "1", "1", fingerprint("1"))); reason != ReasonUsageRestated {
		t.Fatalf("a dismissal covers only its pair: %s", reason)
	}
	for _, c := range []struct{ ws, a, b, actor, want string }{{"bad ws", "line-1", "line-2", "x", "invalid"}, {"ws", "line-1", "line-1", "x", "invalid"},
		{"ws", "", "line-2", "x", "invalid"}, {"ws", "line-1", "", "x", "invalid"}, {"ws", "line-1", "line-2", "", "invalid"},
		{"other", "line-1", "line-2", "x", "not_found"}, {"ws", "line-8", "line-9", "x", "not_found"}} {
		if _, err := r.DismissRestatement(c.ws, c.a, c.b, c.actor); kind(err) != c.want {
			t.Fatalf("record %+v: %v", c, err)
		}
	}
	for _, c := range []struct{ ws, a, b, actor, want string }{{"bad ws", "line-1", "line-2", "x", "invalid"}, {"ws", "line-1", "line-1", "x", "invalid"},
		{"ws", "", "line-2", "x", "invalid"}, {"ws", "line-1", "", "x", "invalid"}, {"ws", "line-1", "line-2", "", "invalid"},
		{"other", "line-1", "line-2", "x", "not_found"}, {"ws", "line-1", "line-9", "x", "not_found"}} {
		if _, err := r.ApproveDismissal(c.ws, c.a, c.b, c.actor); kind(err) != c.want {
			t.Fatalf("approve %+v: %v", c, err)
		}
		if c.actor != "" {
			if _, err := r.Dismissal(c.ws, c.a, c.b); kind(err) != c.want {
				t.Fatalf("read %+v: %v", c, err)
			}
		}
	}
	limited := testLimits()
	limited.Dismissals = 1
	small, _ := NewRegistry(testProfile(t), limited, r.clock)
	eligible(t, small, "c1", 1, resale())
	billed(t, small, printedUsage("o", "c1", "line-1", "1", "1", fingerprint("1")))
	if _, err := small.DismissRestatement("ws", "line-1", "line-2", "clerk-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := small.DismissRestatement("ws", "line-1", "line-3", "clerk-1"); kind(err) != "limit" {
		t.Fatalf("limit: %v", err)
	}
}

func TestOrderOfTheRestatementReason(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	eligible(t, r, "c2", 1, resale())
	billed(t, r, printedUsage("orig", "c1", "line-1", "10", "5", fingerprint("1")))
	reserved(t, r, printedUsage("elsewhere", "c2", "line-2", "1", "1", fingerprint("7")))
	if reason := refused(t, r, printedUsage("a", "c1", "line-2", "1", "1", fingerprint("1"))); reason != ReasonSourceInOtherScope {
		t.Fatalf("source_in_other_scope first: %s", reason)
	}
	if reason := refused(t, r, printedUsage("b", "c1", "line-3", "101", "1", fingerprint("1"))); reason != ReasonUsageRestated {
		t.Fatalf("usage_restated before capacity_exceeded on a new source: %s", reason)
	}
	reserved(t, r, printedUsage("c", "c1", "line-4", "90", "40", fingerprint("4")))
	if reason := refused(t, r, printedUsage("d", "c1", "line-4", "20", "1", fingerprint("1"))); reason != ReasonUsageRestated {
		t.Fatalf("usage_restated before capacity_exceeded on a bound source: %s", reason)
	}
	if reason := refused(t, r, printedUsage("e", "c1", "line-4", "20", "1", fingerprint("4"))); reason != ReasonCapacityExceeded {
		t.Fatalf("capacity_exceeded: %s", reason)
	}
}

func TestFingerprintForms(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	short := printedUsage("a", "c1", "line-1", "1", "1", "abc")
	upper := printedUsage("b", "c1", "line-1", "1", "1", strings.ToUpper(fingerprint("1")))
	letter := printedUsage("b2", "c1", "line-1", "1", "1", fingerprint("g"))
	interval := monthly("c", "c1", "fee-1", "2026-01-01", "2026-02-01", "1")
	interval.Fingerprint = fingerprint("1")
	for _, a := range []Application{short, upper, letter, interval} {
		if _, err := r.Reserve("ws", a, "runner-1"); kind(err) != "invalid" {
			t.Fatalf("%s: %v", a.ID, err)
		}
	}
	reserved(t, r, printedUsage("d", "c1", "line-1", "1", "1", fingerprint("0123456789abcdef")))
}

func TestReleasedApplicationsRestateNothing(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	reserved(t, r, printedUsage("orig", "c1", "line-1", "10", "5", fingerprint("1")))
	if _, err := r.Release("ws", "orig", "runner-1"); err != nil {
		t.Fatal(err)
	}
	reserved(t, r, printedUsage("new", "c1", "line-2", "10", "5", fingerprint("1")))
}
