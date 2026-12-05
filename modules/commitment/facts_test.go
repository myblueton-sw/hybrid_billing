package commitment

import (
	"strings"
	"testing"
)

func monthly(id, source, amortized, remaining string, adjustments ...Adjustment) Facts {
	line := Line{Source: source, Kind: LineUsed, Commitment: id, Account: "acct-a", Recurring: "0", Amortized: amortized, List: "1", Usage: "u-" + source}
	return Facts{Recurring: "0", Amortized: amortized, Lines: []Line{line}, Adjustments: adjustments, Remaining: remaining}
}

func put(t *testing.T, r *Registry, id, month string, number int, f Facts) RevisionState {
	t.Helper()
	if _, err := r.RecordPeriod("ws", id, month, number, f); err != nil {
		t.Fatalf("period %s %s %d: %v", id, month, number, err)
	}
	return seal(t, r, id, month, number)
}

func credit(source, part, amount, line string) Adjustment {
	return Adjustment{Source: source, Kind: AdjustCredit, Part: part, Amount: amount, Line: line}
}

func refund(source, amount string) Adjustment {
	return Adjustment{Source: source, Kind: AdjustRefund, Part: PartPrepaid, Amount: amount}
}

func swap(kind, source, amount, counterpart string) Adjustment {
	return Adjustment{Source: source, Kind: kind, Part: PartPrepaid, Amount: amount, Counterpart: counterpart}
}

func monthOf(index int) string {
	return "2026-" + []string{"01", "02", "03", "04", "05", "06", "07", "08", "09", "10", "11", "12"}[index]
}

func TestAdjustmentAndFactForms(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
	record(t, r, commitmentOf("c2", PaymentAll, "100", RecoveryCharged))
	base := func() Facts { return monthly("c1", "s1", "1", "") }
	for name, change := range map[string]func(*Facts){
		"a credit of part prepaid": func(f *Facts) { f.Adjustments = []Adjustment{credit("k", PartPrepaid, "1", "")} },
		"a refund of part amortized": func(f *Facts) {
			f.Adjustments = []Adjustment{{Source: "k", Kind: AdjustRefund, Part: PartAmortized, Amount: "1"}}
		},
		"an exchange of part recurring": func(f *Facts) {
			f.Adjustments = []Adjustment{{Source: "k", Kind: AdjustExchangeOut, Part: PartRecurring, Amount: "1", Counterpart: "c2"}}
		},
		"a kind": func(f *Facts) {
			f.Adjustments = []Adjustment{{Source: "k", Kind: "rebate", Part: PartRecurring, Amount: "1"}}
		},
		"a part":                  func(f *Facts) { f.Adjustments = []Adjustment{credit("k", "tax", "1", "")} },
		"a negative amount":       func(f *Facts) { f.Adjustments = []Adjustment{credit("k", PartRecurring, "-1", "")} },
		"an amount":               func(f *Facts) { f.Adjustments = []Adjustment{credit("k", PartRecurring, "one", "")} },
		"a source":                func(f *Facts) { f.Adjustments = []Adjustment{credit("", PartRecurring, "1", "")} },
		"a source twice":          func(f *Facts) { f.Adjustments = []Adjustment{credit("k", PartRecurring, "1", ""), refund("k", "1")} },
		"a credit naming no line": func(f *Facts) { f.Adjustments = []Adjustment{credit("k", PartRecurring, "1", "s9")} },
		"a refund naming a line": func(f *Facts) {
			f.Adjustments = []Adjustment{{Source: "k", Kind: AdjustRefund, Part: PartPrepaid, Amount: "1", Line: "s1"}}
		},
		"an exchange without a counterpart": func(f *Facts) { f.Adjustments = []Adjustment{swap(AdjustExchangeOut, "k", "1", "")} },
		"a credit with a counterpart": func(f *Facts) {
			f.Adjustments = []Adjustment{{Source: "k", Kind: AdjustCredit, Part: PartRecurring, Amount: "1", Counterpart: "c2"}}
		},
		"a counterpart form": func(f *Facts) { f.Adjustments = []Adjustment{swap(AdjustExchangeOut, "k", "1", "c 2")} },
		"a usage key form":   func(f *Facts) { f.Lines[0].Usage = "u 1" },
		"a usage key on an unused line": func(f *Facts) {
			f.Lines = append(f.Lines, Line{Source: "s2", Kind: LineUnused, Commitment: "c1", Recurring: "0", Amortized: "0", Usage: "u"})
		},
		"a negative remaining":       func(f *Facts) { f.Remaining = "-1" },
		"a remaining form":           func(f *Facts) { f.Remaining = "1,000" },
		"a partial source reference": func(f *Facts) { f.Source = SourceRef{CountKey: "k", Run: "r"} },
		"a source reference form":    func(f *Facts) { f.Source = SourceRef{CountKey: "k", Run: "r", Manifest: "m n"} },
		"a credit naming an unused line": func(f *Facts) {
			f.Lines = append(f.Lines, Line{Source: "s2", Kind: LineUnused, Commitment: "c1", Recurring: "0", Amortized: "0"})
			f.Adjustments = []Adjustment{credit("k", PartRecurring, "1", "s2")}
		},
		"an exchange into the commitment":  func(f *Facts) { f.Adjustments = []Adjustment{swap(AdjustExchangeOut, "k", "1", "c1")} },
		"an adjustment without usage keys": func(f *Facts) { f.Lines[0].Usage, f.Adjustments = "", []Adjustment{refund("k", "1")} },
		"a remaining without usage keys":   func(f *Facts) { f.Lines[0].Usage, f.Remaining = "", "1" },
		"a source reference without usage keys": func(f *Facts) {
			f.Lines[0].Usage, f.Source = "", SourceRef{CountKey: "k", Run: "r", Manifest: "m"}
		},
		"a source run form":       func(f *Facts) { f.Source = SourceRef{CountKey: "k", Run: "r r", Manifest: "m"} },
		"a source count key form": func(f *Facts) { f.Source = SourceRef{CountKey: "k k", Run: "r", Manifest: "m"} },
		"one used line without a usage key": func(f *Facts) {
			f.Lines = append(f.Lines, Line{Source: "s2", Kind: LineUsed, Commitment: "c1", Account: "acct-a", Recurring: "0", Amortized: "0", List: "1"})
		},
	} {
		f := base()
		change(&f)
		if _, err := r.RecordPeriod("ws", "c1", "2026-01", 1, f); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	plain := Facts{Recurring: "1", Amortized: "0", Lines: []Line{used("p", "acct-a", "1", "0", "1")}}
	plain.Lines[0].Usage = "u"
	if _, err := r.RecordPeriod("ws", "c1", "2026-01", 1, plain); err != nil {
		t.Fatalf("a usage key alone makes the revision extended: %v", err)
	}
	many := base()
	for index := 0; index < 9; index++ {
		many.Adjustments = append(many.Adjustments, credit("k"+monthOf(index), PartRecurring, "0", ""))
	}
	if _, err := r.RecordPeriod("ws", "c1", "2026-02", 1, many); kind(err) != "limit" {
		t.Fatalf("too many adjustments: %v", err)
	}
	seal(t, r, "c1", "2026-01", 1)
	put(t, r, "c1", "2026-02", 1, monthly("c1", "f", "0", ""))
	given := monthly("c1", "s1", "1.50", "98.00", refund("r", "0.50"), credit("k", PartRecurring, "1.0", "s1"))
	given.Source = SourceRef{CountKey: "key", Run: "run", Manifest: "man"}
	if _, err := r.RecordPeriod("ws", "c1", "2026-03", 1, given); err != nil {
		t.Fatal(err)
	}
	reordered := monthly("c1", "s1", "1.5", "98", credit("k", PartRecurring, "1", "s1"), refund("r", "0.5"))
	reordered.Source = given.Source
	if _, err := r.RecordPeriod("ws", "c1", "2026-03", 1, reordered); err != nil {
		t.Fatalf("an identical repeat in another order: %v", err)
	}
	period := sealed(t, r, "c1", "2026-03", 1).View()
	if period.Facts.Adjustments[0].Source != "k" || period.Facts.Adjustments[0].Amount != "1" || period.Facts.Remaining != "98" {
		t.Fatalf("canonical facts: %+v", period.Facts)
	}
	period.Facts.Adjustments[0].Amount = "999"
	if again := sealed(t, r, "c1", "2026-03", 1).View(); again.Facts.Adjustments[0].Amount != "1" {
		t.Fatal("a view shares its adjustments")
	}
	for name, change := range map[string]func(*Facts){
		"another remaining": func(f *Facts) { f.Remaining = "97" },
		"no remaining":      func(f *Facts) { f.Remaining = "" },
		"another source":    func(f *Facts) { f.Source.Run = "run2" },
		"another amount":    func(f *Facts) { f.Adjustments[0].Amount = "2" },
		"another usage":     func(f *Facts) { f.Lines[0].Usage = "u-x" },
		"one adjustment":    func(f *Facts) { f.Adjustments = f.Adjustments[:1] },
	} {
		f := reordered
		f.Lines = append([]Line{}, reordered.Lines...)
		f.Adjustments = append([]Adjustment{}, reordered.Adjustments...)
		change(&f)
		if _, err := r.RecordPeriod("ws", "c1", "2026-03", 1, f); kind(err) != "conflict" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheStatedBalanceOverATerm(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	for index := 0; index < 12; index++ {
		remaining := []string{"1100", "1000", "900", "800", "700", "600", "500", "400", "300", "200", "100", "0"}[index]
		if index == 4 {
			remaining = ""
		}
		if got := put(t, r, "c1", monthOf(index), 1, monthly("c1", "s"+monthOf(index), "100", remaining)); len(got.Reasons) != 0 {
			t.Fatalf("%s: %v", monthOf(index), got.Reasons)
		}
	}
	view, err := r.PrepaidBalance("ws", "c1")
	if err != nil || !view.Complete || view.Closing != "0" || view.EndMonth != "2026-12" || len(view.Months) != 12 {
		t.Fatalf("balance: %+v %v", view, err)
	}
	may := view.Months[4]
	if may.StatedState != NotProvidedBySource || may.Stated != "" || may.Difference != "" || may.Computed != "700" {
		t.Fatalf("a missing statement: %+v", may)
	}
	if march := view.Months[2]; march.StatedState != StatedProvided || march.Stated != "900" || march.Difference != "0" || march.Computed != "900" || !march.Sealed {
		t.Fatalf("march: %+v", march)
	}
	if view.Months[11].Stated != "0" || view.Months[11].StatedState != StatedProvided {
		t.Fatal("a stated zero is provided")
	}
	if got := put(t, r, "c1", "2026-06", 2, monthly("c1", "s2026-06", "100", "650")); strings.Join(got.Reasons, ",") != ReasonPrepaidBalanceDiffers {
		t.Fatalf("a stated balance that differs: %v", got.Reasons)
	}
	view, _ = r.PrepaidBalance("ws", "c1")
	if june := view.Months[5]; june.Revision != 1 || june.Sealed || june.Difference != "0" || view.Complete {
		t.Fatalf("a held correction leaves the sealed revision current and the term incomplete: %+v", june)
	}
	r2 := open(t)
	record(t, r2, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	put(t, r2, "c1", "2026-01", 1, monthly("c1", "a", "100", "1100"))
	if got := put(t, r2, "c1", "2026-02", 1, monthly("c1", "b", "100", "1050")); strings.Join(got.Reasons, ",") != ReasonPrepaidBalanceDiffers {
		t.Fatalf("1,050: %v", got.Reasons)
	}
	view, _ = r2.PrepaidBalance("ws", "c1")
	if view.Complete || view.Months[1].Difference != "50" || view.Months[1].Computed != "1000" || view.Months[1].Sealed {
		t.Fatalf("difference: %+v", view)
	}
	if _, err := r2.PrepaidBalance("ws", "c9"); kind(err) != "not_found" {
		t.Fatal("a missing commitment")
	}
	if _, err := r2.PrepaidBalance("other", "c1"); kind(err) != "not_found" {
		t.Fatal("another workspace")
	}
	if _, err := r2.PrepaidBalance("ws", ""); kind(err) != "invalid" {
		t.Fatal("an identifier")
	}
}

func TestAStatedBalanceNeedsEverySealedEarlierMonth(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	if _, err := r.RecordPeriod("ws", "c1", "2026-01", 1, monthly("c1", "a", "100", "")); err != nil {
		t.Fatal(err)
	}
	if got := put(t, r, "c1", "2026-02", 1, monthly("c1", "b", "100", "1000")); strings.Join(got.Reasons, ",") != ReasonPrepaidBalanceDiffers {
		t.Fatalf("an earlier month written and not sealed: %v", got.Reasons)
	}
	view, _ := r.PrepaidBalance("ws", "c1")
	if view.Months[0].Sealed || view.Months[0].Computed != "1100" || view.Months[1].Computed != "1000" {
		t.Fatalf("unsealed figures are shown: %+v", view.Months)
	}
	if got := put(t, r, "c1", "2026-04", 1, monthly("c1", "d", "100", "900")); strings.Join(got.Reasons, ",") != ReasonPrepaidBalanceDiffers {
		t.Fatalf("an earlier month missing: %v", got.Reasons)
	}
	seal(t, r, "c1", "2026-01", 1)
	if got := put(t, r, "c1", "2026-02", 2, monthly("c1", "b", "100", "1000")); len(got.Reasons) != 0 {
		t.Fatalf("every earlier month sealed: %v", got.Reasons)
	}
	if got := put(t, r, "c1", "2026-03", 1, monthly("c1", "c", "100", "")); len(got.Reasons) != 0 {
		t.Fatalf("no statement needs no earlier month: %v", got.Reasons)
	}
}

func TestASealedMonthUnderChangedVersionsIsNotSealedInTheBalance(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
	c := commitmentOf("c1", PaymentAll, "100", RecoveryCharged)
	c.Last = "2026-01"
	r2 := open(t)
	record(t, r2, c)
	put(t, r2, "c1", "2026-01", 1, monthly("c1", "a", "100", ""))
	if view, _ := r2.PrepaidBalance("ws", "c1"); !view.Months[0].Sealed || !view.Complete {
		t.Fatalf("a sealed one-month term: %+v", view)
	}
	approved(t, r2, "ws", "c1", Version{Number: 2, From: "2026-01-20", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a"}, End: "2026-01-31", State: TermActive, Author: "alice"})
	if view, _ := r2.PrepaidBalance("ws", "c1"); view.Months[0].Sealed || view.Complete {
		t.Fatalf("a scope change after the seal: %+v", view)
	}
	put(t, r, "c1", "2026-01", 1, monthly("c1", "a", "10", ""))
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-02-01", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a"}, End: "2026-12-31", State: TermActive, Author: "alice"})
	if view, _ := r.PrepaidBalance("ws", "c1"); !view.Months[0].Sealed {
		t.Fatalf("a version from a later month leaves january sealed: %+v", view.Months[0])
	}
	r3 := open(t)
	record(t, r3, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
	put(t, r3, "c1", "2026-01", 1, monthly("c1", "a", "10", ""))
	approved(t, r3, "ws", "c1", Version{Number: 2, From: "2026-01-20", Payer: "payer-1", Scope: ScopeAccounts, Accounts: []string{"acct-a"}, End: "2026-12-31", State: TermActive, Author: "alice"})
	if view, _ := r3.PrepaidBalance("ws", "c1"); view.Months[0].Sealed || view.Complete {
		t.Fatalf("month 1 after a scope change within it: %+v", view.Months[0])
	}
}

func TestARefundLowersTheAllowedAmortizedTotal(t *testing.T) {
	for _, withRefund := range []bool{false, true} {
		r := open(t)
		record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
		for index := 0; index < 10; index++ {
			f := monthly("c1", "s"+monthOf(index), "100", "")
			if index == 2 && withRefund {
				f.Adjustments = []Adjustment{refund("ref", "300")}
			}
			got := put(t, r, "c1", monthOf(index), 1, f)
			exceeded := hasReason(got, ReasonPrepaidExceeded)
			if exceeded != (withRefund && index == 9) {
				t.Fatalf("refund %v, %s: %v", withRefund, monthOf(index), got.Reasons)
			}
		}
	}
}

func TestACreditSourceRepeatedInAnotherPeriod(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "100", RecoveryCharged))
	record(t, r, onPayer("c2", "payer-2"))
	gcp := commitmentOf("c3", PaymentNone, "0", RecoveryCharged)
	gcp.Provider = "gcp"
	record(t, r, gcp)
	if _, err := r.RecordCommitment("other", commitmentOf("c1", PaymentAll, "100", RecoveryCharged)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordPeriod("other", "c1", "2026-02", 1, monthly("c1", "o", "0", "", credit("k", PartRecurring, "1", ""))); err != nil {
		t.Fatal(err)
	}
	put(t, r, "c1", "2026-01", 1, monthly("c1", "a", "0", "", credit("k", PartRecurring, "1", "a")))
	for name, check := range map[string]struct {
		id, month string
		f         Facts
		want      bool
	}{
		"another month":                    {"c1", "2026-02", monthly("c1", "b", "0", "", credit("k", PartAmortized, "2", "")), true},
		"a refund of the same source":      {"c1", "2026-03", monthly("c1", "c", "0", "", refund("k", "0")), true},
		"another identity payer":           {"c2", "2026-02", monthly("c2", "d", "0", "", credit("k", PartRecurring, "1", "")), true},
		"another provider":                 {"c3", "2026-02", monthly("c3", "e", "0", "", credit("k", PartRecurring, "1", "")), false},
		"a line with the source":           {"c1", "2026-04", monthly("c1", "k", "0", ""), false},
		"an exchange role with the source": {"c1", "2026-05", monthly("c1", "f", "0", "", credit("k2", PartRecurring, "1", "")), false},
	} {
		got := put(t, r, check.id, check.month, 1, check.f)
		if hasReason(got, ReasonDuplicateSource) != check.want {
			t.Errorf("%s: %v", name, got.Reasons)
		}
	}
	if got := put(t, r, "c1", "2026-01", 2, monthly("c1", "a", "0", "")); hasReason(got, ReasonDuplicateSource) {
		t.Fatalf("a correction of the holding month: %v", got.Reasons)
	}
}

func TestOneUsageKeyInTwoCommitments(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentNone, "0", RecoveryCharged))
	record(t, r, commitmentOf("c2", PaymentNone, "0", RecoveryCharged))
	for _, id := range []string{"c1", "c2"} {
		f := monthly(id, "row-"+id, "0", "")
		f.Lines[0].Usage = "usage-1"
		if got := put(t, r, id, "2026-01", 1, f); len(got.Reasons) != 0 {
			t.Fatalf("%s: %v", id, got.Reasons)
		}
	}
	holders := r.workspaces["ws"].usages[usageKey{provider: "aws", month: "2026-01", usage: "usage-1"}]
	if len(holders) != 2 {
		t.Fatalf("both commitments under the usage key: %d", len(holders))
	}
	count := func(usage string) int {
		return len(r.workspaces["ws"].usages[usageKey{provider: "aws", month: "2026-01", usage: usage}])
	}
	f := monthly("c1", "row-c1", "0", "")
	f.Lines[0].Usage = "usage-2"
	if _, err := r.RecordPeriod("ws", "c1", "2026-01", 2, f); err != nil {
		t.Fatal(err)
	}
	if count("usage-1") != 2 || count("usage-2") != 1 {
		t.Fatal("the last sealed revision keeps its usage key beside the highest")
	}
	seal(t, r, "c1", "2026-01", 2)
	if count("usage-1") != 1 || count("usage-2") != 1 {
		t.Fatal("a revision no longer held leaves the index")
	}
}

func TestTheFactsSourceHasNoFloatingPointOrComments(t *testing.T) {
	for _, file := range []string{"facts.go", "prepaid.go"} {
		body := readSource(file)
		if body == "" {
			t.Fatalf("%s not read", file)
		}
		for _, word := range []string{"float", "Float", "big.Rat", "//", "/*", "1e"} {
			if strings.Contains(body, word) {
				t.Errorf("%s contains %q", file, word)
			}
		}
	}
}
