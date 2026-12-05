package commitment

import (
	"strings"
	"testing"
)

func exchangeOf(number int, into string) Version {
	return Version{Number: number, From: "2026-06-15", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-06-15", State: TermExchanged, Exchange: into, Author: "alice"}
}

func exchanged(t *testing.T) *Registry {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	record(t, r, commitmentOf("c2", PaymentAll, "100", RecoveryCharged))
	record(t, r, commitmentOf("c3", PaymentAll, "100", RecoveryCharged))
	approved(t, r, "ws", "c1", exchangeOf(2, "c2"))
	return r
}

func TestExchangeAdjustmentsPairWithinTheWorkspace(t *testing.T) {
	r := exchanged(t)
	if _, err := r.RecordCommitment("other", commitmentOf("c4", PaymentAll, "100", RecoveryCharged)); err != nil {
		t.Fatal(err)
	}
	for name, check := range map[string]struct {
		id   string
		a    Adjustment
		want string
	}{
		"an exchange out without the version":   {"c2", swap(AdjustExchangeOut, "x", "1", "c1"), "rejected"},
		"an exchange in without the link":       {"c1", swap(AdjustExchangeIn, "x", "1", "c2"), "rejected"},
		"an exchange out to another commitment": {"c1", swap(AdjustExchangeOut, "x", "1", "c3"), "rejected"},
		"an exchange in from another":           {"c2", swap(AdjustExchangeIn, "x", "1", "c3"), "rejected"},
		"a missing counterpart":                 {"c1", swap(AdjustExchangeOut, "x", "1", "c9"), "not_found"},
		"a counterpart of another workspace":    {"c1", swap(AdjustExchangeOut, "x", "1", "c4"), "not_found"},
		"an exchange into itself":               {"c1", swap(AdjustExchangeOut, "x", "1", "c1"), "invalid"},
	} {
		if _, err := r.RecordPeriod("ws", check.id, "2026-06", 1, monthly(check.id, "s", "0", "", check.a)); kind(err) != check.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	out := put(t, r, "c1", "2026-06", 1, monthly("c1", "o", "100", "", swap(AdjustExchangeOut, "x", "300", "c2")))
	if strings.Join(out.Reasons, ",") != ReasonExchangeUnpaired {
		t.Fatalf("an exchange out before its pair: %v", out.Reasons)
	}
	in := put(t, r, "c2", "2026-06", 1, monthly("c2", "i", "400", "", swap(AdjustExchangeIn, "x", "300", "c1")))
	if len(in.Reasons) != 0 {
		t.Fatalf("the pair with the same source and amount: %v", in.Reasons)
	}
	if got := put(t, r, "c1", "2026-06", 2, monthly("c1", "o", "100", "", swap(AdjustExchangeOut, "x", "300", "c2"))); len(got.Reasons) != 0 {
		t.Fatalf("an exchange out recorded again after its pair: %v", got.Reasons)
	}
	view, _ := r.PrepaidBalance("ws", "c2")
	if view.Months[0].Computed != "0" {
		t.Fatalf("an exchange in raises the basis: %+v", view.Months[0])
	}
	view, _ = r.PrepaidBalance("ws", "c1")
	if view.Months[0].Computed != "800" || view.EndMonth != "2026-06" {
		t.Fatalf("an exchange out lowers the balance: %+v", view)
	}
	if got := put(t, r, "c2", "2026-07", 1, monthly("c2", "j", "1", "", swap(AdjustExchangeIn, "x", "300", "c1"))); !hasReason(got, ReasonDuplicateSource) {
		t.Fatalf("one exchange source in two periods: %v", got.Reasons)
	}
}

func TestAnExchangePairsPerSource(t *testing.T) {
	for name, check := range map[string]struct {
		in              []Adjustment
		inHeld, outHeld bool
	}{
		"paired per source":          {[]Adjustment{swap(AdjustExchangeIn, "x", "100", "c1"), swap(AdjustExchangeIn, "y", "200", "c1")}, false, false},
		"the amounts across sources": {[]Adjustment{swap(AdjustExchangeIn, "x", "200", "c1"), swap(AdjustExchangeIn, "y", "100", "c1")}, true, true},
		"one source missing":         {[]Adjustment{swap(AdjustExchangeIn, "x", "100", "c1")}, false, true},
		"another source":             {[]Adjustment{swap(AdjustExchangeIn, "x", "100", "c1"), swap(AdjustExchangeIn, "z", "200", "c1")}, true, true},
	} {
		r := exchanged(t)
		if _, err := r.RecordPeriod("ws", "c1", "2026-06", 1, monthly("c1", "o", "0", "", swap(AdjustExchangeOut, "x", "100", "c2"), swap(AdjustExchangeOut, "y", "200", "c2"))); err != nil {
			t.Fatal(err)
		}
		in := put(t, r, "c2", "2026-06", 1, monthly("c2", "i", "0", "", check.in...))
		out := seal(t, r, "c1", "2026-06", 1)
		if hasReason(in, ReasonExchangeUnpaired) != check.inHeld || hasReason(out, ReasonExchangeUnpaired) != check.outHeld {
			t.Errorf("%s: in %v, out %v", name, in.Reasons, out.Reasons)
		}
	}
}

func TestAnExchangePairNamesBothCommitments(t *testing.T) {
	r := exchanged(t)
	approved(t, r, "ws", "c3", exchangeOf(2, "c2"))
	if _, err := r.RecordPeriod("ws", "c2", "2026-06", 1, monthly("c2", "i", "0", "", swap(AdjustExchangeIn, "x", "100", "c3"))); err != nil {
		t.Fatal(err)
	}
	if got := put(t, r, "c1", "2026-06", 1, monthly("c1", "o", "0", "", swap(AdjustExchangeOut, "x", "100", "c2"))); !hasReason(got, ReasonExchangeUnpaired) {
		t.Fatalf("a pair from another source commitment: %v", got.Reasons)
	}
	if got := put(t, r, "c3", "2026-06", 1, monthly("c3", "p", "0", "", swap(AdjustExchangeOut, "x", "100", "c2"))); hasReason(got, ReasonExchangeUnpaired) {
		t.Fatalf("the pair it names: %v", got.Reasons)
	}
}

func TestATermAcrossAYearIsComplete(t *testing.T) {
	r := open(t)
	c := commitmentOf("c1", PaymentAll, "40", RecoveryCharged)
	c.First, c.Last = "2026-11", "2027-02"
	record(t, r, c)
	for index, month := range []string{"2026-11", "2026-12", "2027-01", "2027-02"} {
		put(t, r, "c1", month, 1, monthly("c1", month, "10", ""))
		view, _ := r.PrepaidBalance("ws", "c1")
		if view.Complete != (index == 3) {
			t.Fatalf("%s: complete %v", month, view.Complete)
		}
	}
}

func TestAnExchangeCounterpartMustBeActive(t *testing.T) {
	r := exchanged(t)
	if _, err := r.ProposeVersion("ws", "c2", exchangeOf(2, "c1")); kind(err) != "rejected" {
		t.Fatalf("an exchange back into its source: %v", err)
	}
	approved(t, r, "ws", "c2", exchangeOf(2, "c3"))
	if _, err := r.ProposeVersion("ws", "c3", exchangeOf(2, "c1")); kind(err) != "rejected" {
		t.Fatalf("a cycle of three: %v", err)
	}
	r2 := open(t)
	record(t, r2, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
	record(t, r2, commitmentOf("c2", PaymentAll, "100", RecoveryCharged))
	if _, err := r2.ProposeVersion("ws", "c1", exchangeOf(2, "c2")); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.ProposeVersion("ws", "c2", exchangeOf(2, "c1")); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.ApproveVersion("ws", "c2", 2, "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := r2.ApproveVersion("ws", "c1", 2, "bob"); kind(err) != "rejected" {
		t.Fatalf("approval after the counterpart was exchanged: %v", err)
	}
	r3 := open(t)
	record(t, r3, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
	record(t, r3, commitmentOf("c2", PaymentAll, "100", RecoveryCharged))
	if _, err := r3.ProposeVersion("ws", "c1", exchangeOf(2, "c2")); err != nil {
		t.Fatal(err)
	}
	approved(t, r3, "ws", "c2", Version{Number: 2, From: "2026-04-10", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-04-10", State: TermCancelled, Author: "alice"})
	if _, err := r3.ApproveVersion("ws", "c1", 2, "bob"); kind(err) != "rejected" {
		t.Fatalf("approval after the counterpart was cancelled: %v", err)
	}
	if listed, _ := r3.Versions("ws", "c2"); len(listed.ExchangedFrom) != 0 {
		t.Fatal("a refused approval linked")
	}
}

func TestPrepaidEqualityAtACancellationEndMonth(t *testing.T) {
	for name, march := range map[string]string{"equal": "100", "short": "90"} {
		r := open(t)
		c := commitmentOf("c1", PaymentAll, "300", RecoveryCharged)
		c.First, c.Last = "2027-01", "2027-12"
		record(t, r, c)
		if _, err := r.RecordPeriod("ws", "c1", "2027-05", 1, monthly("c1", "may", "50", "")); err != nil {
			t.Fatal(err)
		}
		approved(t, r, "ws", "c1", Version{Number: 2, From: "2027-03-14", Payer: "payer-1", Scope: ScopePayerShared, End: "2027-03-14", State: TermCancelled, Author: "alice"})
		for index, month := range []string{"2027-01", "2027-02", "2027-03"} {
			amount := "100"
			if index == 2 {
				amount = march
			}
			put(t, r, "c1", month, 1, monthly("c1", month, amount, ""))
		}
		view, err := r.PrepaidBalance("ws", "c1")
		if err != nil || view.EndMonth != "2027-03" || !view.Complete || len(view.Months) != 3 {
			t.Fatalf("%s: %+v %v", name, view, err)
		}
		if (view.Closing == "0") != (name == "equal") || (name == "short" && view.Closing != "10") {
			t.Fatalf("%s: closing %s", name, view.Closing)
		}
		if got := seal(t, r, "c1", "2027-05", 1); !hasReason(got, ReasonOutsideTerm) {
			t.Fatalf("%s: may after the cancellation: %v", name, got.Reasons)
		}
	}
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "300", RecoveryCharged))
	put(t, r, "c1", "2026-01", 1, monthly("c1", "a", "100", ""))
	if view, _ := r.PrepaidBalance("ws", "c1"); view.Complete || view.Closing != "200" {
		t.Fatalf("an incomplete term: %+v", view)
	}
}

func TestTheExtendedPeriodDigestCoversEveryNewField(t *testing.T) {
	c := commitmentOf("c1", PaymentAll, "100", RecoveryCharged)
	one := []VersionStamp{{Number: 1, Digest: "d"}}
	base := func() Facts {
		f := monthly("c1", "s", "1", "5", credit("k", PartRecurring, "1", "s"), swap(AdjustExchangeOut, "x", "2", "c2"))
		f.Source = SourceRef{CountKey: "key", Run: "run", Manifest: "man"}
		return f
	}
	plain := Facts{Recurring: "1", Amortized: "0", Lines: []Line{used("s", "acct-a", "1", "0", "1")}}
	if periodDigest("ws", c, "2026-01", 1, plain, one) != printed("commitment_period_v1", "ws", "c1", "aws", "payer-1", KindSavings, "USD", "2026-01", "2026-12", PaymentAll, "100", "0.01", RecoveryCharged,
		"2026-01", "1", "1", "0", "1", "s", "used", "c1", "acct-a", "1", "0", "1") {
		t.Fatal("facts without new members keep the v1 print")
	}
	f := base()
	want := printed("commitment_period_v2", "ws", "c1", "aws", "payer-1", KindSavings, "USD", "2026-01", "2026-12", PaymentAll, "100", "0.01", RecoveryCharged,
		"2026-01", "1", "0", "1", "1", "s", "used", "c1", "acct-a", "0", "1", "1",
		"1", "1", "d", "key", "run", "man", "1", "u-s", "2", "k", AdjustCredit, PartRecurring, "1", "s", "", "x", AdjustExchangeOut, PartPrepaid, "2", "", "c2", StatedProvided, "5")
	if periodDigest("ws", c, "2026-01", 1, f, one) != want {
		t.Fatal("the extended print")
	}
	seen := map[string]string{want: "base"}
	for name, change := range map[string]func(*Facts){
		"usage":             func(f *Facts) { f.Lines[0].Usage = "u-t" },
		"count key":         func(f *Facts) { f.Source.CountKey = "key2" },
		"run":               func(f *Facts) { f.Source.Run = "run2" },
		"manifest":          func(f *Facts) { f.Source.Manifest = "man2" },
		"adjustment source": func(f *Facts) { f.Adjustments[0].Source = "j" },
		"adjustment kind":   func(f *Facts) { f.Adjustments[1].Kind = AdjustExchangeIn },
		"adjustment part":   func(f *Facts) { f.Adjustments[0].Part = PartAmortized },
		"adjustment amount": func(f *Facts) { f.Adjustments[0].Amount = "3" },
		"adjustment line":   func(f *Facts) { f.Adjustments[0].Line = "" },
		"counterpart":       func(f *Facts) { f.Adjustments[1].Counterpart = "c3" },
		"one adjustment":    func(f *Facts) { f.Adjustments = f.Adjustments[:1] },
		"remaining":         func(f *Facts) { f.Remaining = "6" },
		"no remaining":      func(f *Facts) { f.Remaining = "" },
		"a stated zero":     func(f *Facts) { f.Remaining = "0" },
		"a byte moved": func(f *Facts) {
			f.Source.CountKey, f.Source.Run = "keyr", "un"
		},
	} {
		f := base()
		change(&f)
		got := periodDigest("ws", c, "2026-01", 1, f, one)
		if earlier, ok := seen[got]; ok {
			t.Errorf("%s has the digest of %s", name, earlier)
		}
		seen[got] = name
	}
}
