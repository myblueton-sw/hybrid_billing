package marketplace

import (
	"fmt"
	"reflect"
	"testing"
)

func credit(source, lineKind, charged string, discount Benefit) Line {
	l := line(source, lineKind, charged, discount)
	l.Credit = true
	return l
}

func refundOf(id, source, original, amount string) Event {
	return Event{ID: id, Transaction: "tx-1", Kind: EventRefund, Month: "2026-04", Source: source, Amount: amount, Currency: "USD",
		Original: Original{Month: "2026-03", Revision: 1, Source: original}, Evidence: evidenceA}
}

func plainEvent(id, eventKind, month, source string) Event {
	return Event{ID: id, Transaction: "tx-1", Kind: eventKind, Month: month, Source: source, Evidence: evidenceB}
}

func refundedStatement(t testing.TB, r *Registry, id, month string, first, second Facts, of map[string]string) Statement {
	t.Helper()
	write(t, r, id, month, 1, first)
	sealed(t, r, id, month, 1)
	tx, _ := r.Transaction("ws", id)
	for _, l := range second.Lines {
		if l.Credit {
			recordEvent(t, r, Event{ID: "ev-" + l.Source, Transaction: id, Kind: EventRefund, Month: month, Source: l.Source, Amount: l.Charged, Currency: tx.Term.Currency,
				Original: Original{Month: month, Revision: 1, Source: of[l.Source]}, Evidence: evidenceA})
		}
	}
	write(t, r, id, month, 2, second)
	return sealed(t, r, id, month, 2)
}

func refundCharge(t testing.TB, currency string, first, second Facts, of map[string]string, p PolicyTerms) Charge {
	t.Helper()
	r := open(t)
	tx := buyerPrivate("tx-1")
	tx.Term.Currency = currency
	record(t, r, tx)
	s := refundedStatement(t, r, "tx-1", "2026-03", first, second, of)
	approve(t, r, p)
	c, err := ComputeCharge(s, policyFor(t, r, "tx-1", "2026-03"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func lines(l ...Line) Facts { return Facts{Lines: l} }

func refundSetup(t testing.TB) *Registry {
	t.Helper()
	limits := testLimits()
	limits.Revisions = 10
	r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read)
	if err != nil {
		t.Fatal(err)
	}
	record(t, r, buyerPrivate("tx-1"))
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	sealed(t, r, "tx-1", "2026-03", 1)
	return r
}

func recordEvent(t testing.TB, r *Registry, e Event) EventState {
	t.Helper()
	state, err := r.RecordEvent("ws", e)
	if err != nil {
		t.Fatalf("event %s: %v", e.ID, err)
	}
	return state
}

func taskStates(t testing.TB, r *Registry) map[string]string {
	t.Helper()
	tasks, err := r.Tasks("ws", TaskFilter{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, task := range tasks {
		out[task.Event] = task.State + " " + task.Resolution
	}
	return out
}

func TestACreditLineIsMarkedAndSigned(t *testing.T) {
	r := open(t)
	record(t, r, buyerPrivate("tx-1"))
	if _, err := r.RecordStatement("ws", "tx-1", "2026-03", 1, Facts{Lines: []Line{credit("c", KindOther, "0.000", notApplied())}}); kind(err) != "invalid" {
		t.Fatalf("a zero credit: %v", err)
	}
	if _, err := r.RecordStatement("ws", "tx-1", "2026-03", 1, Facts{Lines: []Line{credit("c", KindOther, "-1", notApplied())}}); kind(err) != "invalid" {
		t.Fatalf("a negative credit: %v", err)
	}
	second := Facts{Lines: []Line{line("a", KindOther, "100", notApplied()), credit("c", KindOther, "30", notApplied())}, Recognitions: []Recognition{recognized("70")}}
	refundedStatement(t, r, "tx-1", "2026-03", lines(line("a", KindOther, "100", notApplied()), line("o", KindOther, "30", notApplied())), second, map[string]string{"c": "o"})
	write(t, r, "tx-1", "2026-04", 1, lines(line("b", KindOther, "100", notApplied()), line("p", KindOther, "30", notApplied())))
	sealed(t, r, "tx-1", "2026-04", 1)
	refund := Event{ID: "ev-d", Transaction: "tx-1", Kind: EventRefund, Month: "2026-04", Source: "d", Amount: "30", Currency: "USD", Original: Original{Month: "2026-04", Revision: 1, Source: "p"}, Evidence: evidenceA}
	recordEvent(t, r, refund)
	write(t, r, "tx-1", "2026-04", 2, Facts{Lines: []Line{line("b", KindOther, "100", notApplied()), credit("d", KindOther, "30", notApplied())},
		Recognitions: []Recognition{recognized("70.01")}})
	if state := seal(t, r, "tx-1", "2026-04", 2); state.State != StateHeld || !reflect.DeepEqual(state.Reasons, []string{ReasonRecognitionExceedsCharge}) {
		t.Fatalf("a credit reduces the charged total: %+v", state)
	}
	write(t, r, "tx-1", "2026-05", 1, Facts{Lines: []Line{line("e", KindOther, "100", notApplied()), credit("f", KindOther, "30", notApplied())}})
	if _, err := r.RecordStatement("ws", "tx-1", "2026-05", 1, Facts{Lines: []Line{line("e", KindOther, "100", notApplied()), line("f", KindOther, "30", notApplied())}}); kind(err) != "conflict" {
		t.Fatalf("the credit marker is a fact: %v", err)
	}
}

func TestTheStatementV2DigestIsPinnedAndOnlyForCredits(t *testing.T) {
	r := open(t)
	record(t, r, buyerPrivate("tx-1"))
	facts := Facts{Lines: []Line{line("a", KindOther, "100", notApplied()), credit("c", KindOther, "30", notApplied())}}
	state, err := r.RecordStatement("ws", "tx-1", "2026-03", 1, facts)
	if err != nil {
		t.Fatal(err)
	}
	tx := []string{"tx-1", "aws", "agr-1", RoleBuyer, ChannelMarketplace, TypePrivate, CollectorMSP, "isv-1", "isv-1", "", "aws", "", "prod-1", "offer-1", "", "",
		"2026-01", "2026-01", "2026-12", "USD"}
	fields := append([]string{"marketplace_statement_v2", "ws"}, tx...)
	fields = append(fields, "2026-03", "1", "2",
		"a", KindOther, "acct-1", "100", "", NotApplied, "", evidenceA, "charge",
		"c", KindOther, "acct-1", "30", "", NotApplied, "", evidenceA, "credit", "0")
	if state.Digest != printed(fields...) {
		t.Fatalf("statement v2 digest %s", state.Digest)
	}
	plain := Facts{Lines: []Line{line("a", KindOther, "100", notApplied()), line("c", KindOther, "30", notApplied())}}
	v1, _ := r.RecordStatement("ws", "tx-1", "2026-04", 1, plain)
	if v1.Digest != statementDigest("ws", buyerPrivate("tx-1"), "2026-04", 1, plain) || v1.Digest == state.Digest {
		t.Fatal("a statement without credits keeps the v1 label")
	}
	fields[0] = "marketplace_statement_v1"
	if printed(fields...) == state.Digest {
		t.Fatal("the label")
	}
	seen := map[string]bool{state.Digest: true, v1.Digest: true}
	for index, lines := range [][]Line{
		{credit("a", KindOther, "100", notApplied()), line("c", KindOther, "30", notApplied())},
		{credit("a", KindOther, "100", notApplied()), credit("c", KindOther, "30", notApplied())},
		{line("a", KindOther, "100", notApplied()), credit("c", KindOther, "31", notApplied())},
	} {
		d := statementDigest("ws", buyerPrivate("tx-1"), "2026-03", 1, Facts{Lines: lines})
		if seen[d] {
			t.Errorf("variant %d", index)
		}
		seen[d] = true
	}
}

func TestCreditChargesAndTheNegativeTotal(t *testing.T) {
	p := terms("pol", "1", "tx-1", "0.2", []string{KindInfrastructure}, Excluded)
	a := line("a", KindInfrastructure, "800", notApplied())
	ofA := map[string]string{"r": "a"}
	c := refundCharge(t, "USD", lines(a), lines(a, credit("r", KindInfrastructure, "800", notApplied())), ofA, p)
	v := c.View()
	want := []ChargeLine{{Source: "a", Kind: KindInfrastructure, Charged: "800", Discount: "160", Amount: "640"}, {Source: "r", Kind: KindInfrastructure, Charged: "-800", Discount: "-160", Amount: "-640"}}
	if v.Hold != "" || !reflect.DeepEqual(v.Lines, want) || v.Total != "0" || v.ChargedTotal != "0" || v.Margin != "0" {
		t.Fatalf("a full refund nets to zero: %+v", v)
	}
	partial := refundCharge(t, "USD", lines(a), lines(a, credit("r", KindInfrastructure, "100.005", notApplied())), ofA, p)
	pv := mustRound(t, partial).View()
	if pv.Lines[1] != (ChargeLine{Source: "r", Kind: KindInfrastructure, Charged: "-100.005", Discount: "-20", Exact: "-80.005", Amount: "-80", Residue: "-0.005"}) ||
		pv.Total != "560" || pv.ExactTotal != "559.995" || pv.Residue != "-0.005" || pv.Margin != "-139.995" {
		t.Fatalf("a partial credit rounds toward zero: %+v", pv)
	}
	if cv, err := ViewForCustomer(mustRound(t, partial)); err != nil || cv.Lines[1].Amount != "-80" || cv.Total != "560" {
		t.Fatalf("a credit line in a positive month: %+v %v", cv, err)
	}
	rest := line("a", KindOther, "7.99", notApplied())
	only := refundCharge(t, "USD", lines(line("o", KindInfrastructure, "10", notApplied()), rest),
		Facts{Lines: []Line{credit("r", KindInfrastructure, "10", notApplied()), rest}, Recognitions: []Recognition{{Program: "macc-1", State: Unknown}}}, map[string]string{"r": "o"}, p)
	ov := only.View()
	if ov.Hold != HoldNegativeTotal || len(ov.Lines) != 0 || len(ov.Recognitions) != 0 || ov.Total != "" || ov.ChargedTotal != "" || ov.Margin != "" {
		t.Fatalf("a negative month holds: %+v", ov)
	}
	if ov.Digest != chargeDigest(ov) || ov.Label != ChargeLabel {
		t.Fatal("the held digest")
	}
	if _, err := ViewForCustomer(only); kind(err) != "rejected" {
		t.Fatalf("customer use of a negative month: %v", err)
	}
	if _, err := ConversionLines(only); kind(err) != "rejected" {
		t.Fatalf("conversion of a negative month: %v", err)
	}
	held := mustRound(t, only).View()
	if held.Hold != HoldNegativeTotal || held.Label != ChargeLabelV2 || len(held.Lines) != 0 || held.Total != "" || held.Quantum != "" {
		t.Fatalf("the hold survives rounding: %+v", held)
	}
	zero := terms("pol", "1", "tx-1", "0", []string{KindOther}, Excluded)
	sa, sb := line("a", KindOther, "0.009", notApplied()), line("b", KindOther, "0.009", notApplied())
	small := refundCharge(t, "USD", lines(sa, sb, line("o", KindOther, "0.01", notApplied())), lines(sa, sb, credit("r", KindOther, "0.01", notApplied())), map[string]string{"r": "o"}, zero)
	if sv := small.View(); sv.Hold != "" || sv.Total != "0.008" {
		t.Fatalf("the exact total is positive: %+v", sv)
	}
	roundedOut := mustRound(t, small)
	rv := roundedOut.View()
	if rv.Hold != HoldNegativeTotal || len(rv.Lines) != 0 || rv.Total != "" || rv.ExactTotal != "" || rv.Residue != "" || rv.Margin != "" || rv.ChargedTotal != "" ||
		rv.Quantum != "" || rv.QuantaVersion != "q1" || rv.Digest != chargeDigestV2(rv) {
		t.Fatalf("a rounded total below zero holds: %+v", rv)
	}
	if _, err := ViewForCustomer(roundedOut); kind(err) != "rejected" {
		t.Fatal("customer use of a rounded negative month")
	}
	if _, err := ConversionLines(roundedOut); kind(err) != "rejected" {
		t.Fatal("conversion of a rounded negative month")
	}
	ea := line("a", KindOther, "0.01", notApplied())
	edge := refundCharge(t, "USD", lines(ea), lines(ea, credit("r", KindOther, "0.01", notApplied())), ofA, zero)
	if ev := mustRound(t, edge).View(); ev.Hold != "" || ev.Total != "0" {
		t.Fatalf("a zero total is not negative: %+v", ev)
	}
}

func TestAgreementSumsAreSignedAndHeldGroupsHaveNoTotal(t *testing.T) {
	r := open(t)
	record(t, r, buyerPrivate("tx-1"))
	record(t, r, buyerPrivate("tx-2"))
	seller := deal("tx-3", RoleSeller, ChannelMarketplace, TypePublic, CollectorMarketplace)
	record(t, r, seller)
	refundedStatement(t, r, "tx-1", "2026-03", lines(line("a", KindOther, "100", notApplied()), line("o", KindOther, "130", notApplied())),
		lines(line("a", KindOther, "100", notApplied()), credit("c", KindOther, "130", notApplied())), map[string]string{"c": "o"})
	write(t, r, "tx-3", "2026-03", 1, Facts{Lines: []Line{line("s", KindSoftware, "7", notApplied())}})
	sealed(t, r, "tx-3", "2026-03", 1)
	v, _ := r.AgreementCharges("ws", "aws", "agr-1", "2026-03")
	if v.Complete || v.Entries[0].Sums != (KindSums{"0", "0", "-30"}) || !reflect.DeepEqual(v.Groups, []GroupSums{{RoleSeller, "USD", KindSums{"7", "0", "0"}}}) {
		t.Fatalf("a group with a missing member: %+v", v)
	}
	write(t, r, "tx-2", "2026-03", 1, Facts{Lines: []Line{line("b", KindOther, "5", notApplied())}})
	if v, _ := r.AgreementCharges("ws", "aws", "agr-1", "2026-03"); v.Complete || len(v.Groups) != 1 {
		t.Fatalf("a group with an unjudged member: %+v", v)
	}
	sealed(t, r, "tx-2", "2026-03", 1)
	v, _ = r.AgreementCharges("ws", "aws", "agr-1", "2026-03")
	if !v.Complete || !reflect.DeepEqual(v.Groups, []GroupSums{{RoleBuyer, "USD", KindSums{"0", "0", "-25"}}, {RoleSeller, "USD", KindSums{"7", "0", "0"}}}) {
		t.Fatalf("complete: %+v", v)
	}
}

func TestEventForms(t *testing.T) {
	r := refundSetup(t)
	good := refundOf("e1", "refund-1", "sw-1", "100")
	invalid := []func(*Event){
		func(e *Event) { e.ID = "" }, func(e *Event) { e.Transaction = "a b" }, func(e *Event) { e.Kind = "credit" },
		func(e *Event) { e.Month = "2026-13" }, func(e *Event) { e.Source = "" }, func(e *Event) { e.Evidence = "x" },
		func(e *Event) { e.Amount = "" }, func(e *Event) { e.Amount = "0" }, func(e *Event) { e.Amount = "-1" }, func(e *Event) { e.Currency = "usd" },
		func(e *Event) { e.Due = "2026-05" }, func(e *Event) { e.Original.Month = "" }, func(e *Event) { e.Original.Month = "2026-05" },
		func(e *Event) { e.Original.Revision = 0 }, func(e *Event) { e.Original.Revision = 1001 }, func(e *Event) { e.Original.Source = "" },
		func(e *Event) { e.Source = "sw-1" }, func(e *Event) { e.Currency = "EUR" },
	}
	for index, change := range invalid {
		e := good
		change(&e)
		if _, err := r.RecordEvent("ws", e); kind(err) != "invalid" {
			t.Errorf("refund variant %d: %v", index, err)
		}
	}
	if _, err := r.RecordEvent("", good); kind(err) != "invalid" {
		t.Error("workspace")
	}
	others := []Event{
		{ID: "x", Transaction: "tx-1", Kind: EventEnd, Month: "2026-05", Source: "s", Evidence: evidenceA, Amount: "1"},
		{ID: "x", Transaction: "tx-1", Kind: EventEnd, Month: "2026-05", Source: "s", Evidence: evidenceA, Currency: "USD"},
		{ID: "x", Transaction: "tx-1", Kind: EventEnd, Month: "2026-05", Source: "s", Evidence: evidenceA, Due: "2026-06"},
		{ID: "x", Transaction: "tx-1", Kind: EventExcess, Month: "2026-05", Source: "s", Evidence: evidenceA, Original: Original{Revision: 1}},
		{ID: "x", Transaction: "tx-1", Kind: EventRenewal, Month: "2026-05", Source: "s", Evidence: evidenceA},
		{ID: "x", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-05", Source: "s", Evidence: evidenceA, Due: "2026-06"},
		{ID: "x", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-05", Source: "s", Evidence: evidenceA, Amount: "5", Currency: "USD"},
		{ID: "x", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-05", Source: "s", Evidence: evidenceA, Amount: "5", Due: "2026-06"},
		{ID: "x", Transaction: "tx-1", Kind: "credit", Month: "2026-05", Source: "s", Evidence: evidenceA},
	}
	for index, e := range others {
		if _, err := r.RecordEvent("ws", e); kind(err) != "invalid" {
			t.Errorf("other variant %d: %v", index, err)
		}
	}
	refused := []Event{
		plainEvent("x", EventEnd, "2025-12", "s"), plainEvent("x", EventEnd, "2027-01", "s"),
		{ID: "x", Transaction: "tx-1", Kind: EventRenewal, Month: "2026-05", Source: "s", Evidence: evidenceA, Due: "2027-01"},
		{ID: "x", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-05", Source: "s", Amount: "1", Currency: "USD", Evidence: evidenceA, Due: "2027-01"},
		{ID: "x", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-05", Source: "s", Amount: "1", Currency: "USD", Evidence: evidenceA, Due: "2025-12"},
	}
	for index, e := range refused {
		if _, err := r.RecordEvent("ws", e); kind(err) != "rejected" {
			t.Errorf("refused %d: %v", index, err)
		}
	}
	state := recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "100.000"))
	if state.Event.Amount != "100" || state.Digest != eventDigest("ws", state.Event) || !state.WrittenAt.Equal(start) {
		t.Fatalf("canonical: %+v", state)
	}
	if again, err := r.RecordEvent("ws", refundOf("e1", "refund-1", "sw-1", "100")); err != nil || again != state {
		t.Fatalf("repeat: %v", err)
	}
	if _, err := r.RecordEvent("ws", refundOf("e1", "refund-1", "sw-1", "101")); kind(err) != "conflict" {
		t.Fatalf("a different fact under the same ID: %v", err)
	}
	if _, err := r.RecordEvent("ws", plainEvent("e1", EventEnd, "2026-05", "s")); kind(err) != "conflict" {
		t.Fatal("an ID is written once")
	}
}

func TestRefundsNameASealedLineAndNeverExceedIt(t *testing.T) {
	r := refundSetup(t)
	write(t, r, "tx-1", "2026-04", 1, Facts{Lines: []Line{line("open-1", KindOther, "50", notApplied())}})
	write(t, r, "tx-1", "2026-05", 1, Facts{Lines: []Line{line("dup", KindOther, "50", notApplied())}})
	write(t, r, "tx-1", "2026-06", 1, Facts{Lines: []Line{line("dup", KindOther, "50", notApplied())}})
	seal(t, r, "tx-1", "2026-06", 1)
	r.RecordTransaction("ws2", buyerPrivate("tx-1"))
	cases := []struct {
		name string
		e    Event
		want string
	}{
		{"no statement", refundOf("x", "r", "sw-1", "1"), "not_found"},
		{"no revision", refundOf("x", "r", "sw-1", "1"), "not_found"},
		{"no line", refundOf("x", "r", "sw-9", "1"), "not_found"},
		{"not sealed", refundOf("x", "r", "open-1", "1"), "rejected"},
		{"held", refundOf("x", "r", "dup", "1"), "rejected"},
		{"over", refundOf("x", "r", "sw-1", "800.00000001"), "rejected"},
	}
	cases[0].e.Original.Month, cases[1].e.Original.Revision = "2026-02", 2
	cases[3].e.Original.Month, cases[4].e.Original.Month = "2026-04", "2026-06"
	cases[3].e.Month, cases[4].e.Month = "2026-06", "2026-06"
	for _, c := range cases {
		if _, err := r.RecordEvent("ws", c.e); kind(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	for _, ws := range []string{"ws2", "ws3"} {
		if _, err := r.RecordEvent(ws, refundOf("x", "r", "sw-1", "1")); kind(err) != "not_found" {
			t.Errorf("%s: %v", ws, err)
		}
	}
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "500"))
	if _, err := r.RecordEvent("ws", refundOf("e2", "refund-1", "infra-1", "1")); kind(err) != "rejected" {
		t.Fatalf("one credit source per refund: %v", err)
	}
	if _, err := r.RecordEvent("ws", refundOf("e2", "refund-2", "sw-1", "300.00000001")); kind(err) != "rejected" {
		t.Fatalf("the sum exceeds the line: %v", err)
	}
	recordEvent(t, r, refundOf("e2", "refund-2", "sw-1", "300"))
	recordEvent(t, r, refundOf("e3", "refund-3", "infra-1", "200"))
	recordEvent(t, r, plainEvent("e4", EventExcess, "2026-04", "refund-9"))
	write(t, r, "tx-1", "2026-03", 2, Facts{Lines: []Line{line("sw-1", KindSoftware, "900", notApplied())}})
	sealed(t, r, "tx-1", "2026-03", 2)
	over := refundOf("e5", "refund-5", "sw-1", "100.00000001")
	over.Original.Revision = 2
	if _, err := r.RecordEvent("ws", over); kind(err) != "rejected" {
		t.Fatalf("refunds of a line count across revisions: %v", err)
	}
	over.Amount = "100"
	recordEvent(t, r, over)
	events, err := r.Events("ws", "tx-1")
	if err != nil || len(events) != 5 || events[0].Event.ID != "e1" || events[4].Event.ID != "e5" {
		t.Fatalf("events: %v %+v", err, events)
	}
	for _, ws := range []string{"ws2", "ws3"} {
		if _, err := r.Events(ws, "tx-1"); ws == "ws3" && kind(err) != "not_found" {
			t.Errorf("events %s: %v", ws, err)
		}
		if got, _ := r.Events(ws, "tx-1"); len(got) != 0 {
			t.Errorf("events leak into %s", ws)
		}
	}
}

func TestARefundTaskResolvesOnlyWithItsSealedCredit(t *testing.T) {
	r := refundSetup(t)
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "100"))
	holds := func(month string) []string {
		h, err := r.EventHolds("ws", "tx-1", month)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if got := taskStates(t, r)["e1"]; got != "open " {
		t.Fatalf("a refund without a credit: %q", got)
	}
	if !reflect.DeepEqual(holds("2026-03"), []string{HoldRefundUnapplied}) || len(holds("2026-04")) != 0 {
		t.Fatal("the original month holds refund_unapplied")
	}
	base := exampleFacts()
	wrong := []Line{
		credit("refund-1", KindSoftware, "100.01", applied("200")),
		credit("refund-1", KindOther, "100", applied("200")),
		credit("refund-1", KindSoftware, "100", notApplied()),
		line("refund-1", KindSoftware, "100", applied("200")),
		credit("refund-2", KindSoftware, "100", applied("200")),
	}
	for index, l := range wrong {
		facts := base
		facts.Lines = append(append([]Line{}, base.Lines...), l)
		write(t, r, "tx-1", "2026-03", index+2, facts)
		seal(t, r, "tx-1", "2026-03", index+2)
		if got := taskStates(t, r)["e1"]; got != "open " {
			t.Errorf("variant %d resolved: %q", index, got)
		}
	}
	r = refundSetup(t)
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "100"))
	write(t, r, "tx-1", "2026-04", 1, Facts{Lines: []Line{credit("refund-1", KindSoftware, "100", applied("200"))}})
	seal(t, r, "tx-1", "2026-04", 1)
	if got := taskStates(t, r)["e1"]; got != "open " {
		t.Fatalf("a credit in the event month does not apply: %q", got)
	}
	r = refundSetup(t)
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "100"))
	facts := base
	facts.Lines = append(append([]Line{}, base.Lines...), credit("refund-1", KindSoftware, "100.000", applied("200")))
	write(t, r, "tx-1", "2026-03", 2, facts)
	if got := taskStates(t, r)["e1"]; got != "open " {
		t.Fatalf("an unsealed credit: %q", got)
	}
	seal(t, r, "tx-1", "2026-03", 2)
	if got := taskStates(t, r)["e1"]; got != "resolved statement:2026-03:2" || len(holds("2026-03")) != 0 {
		t.Fatalf("a sealed credit resolves: %q", got)
	}
	write(t, r, "tx-1", "2026-03", 3, base)
	if got := taskStates(t, r)["e1"]; got != "open " {
		t.Fatalf("a newer revision without the credit reopens: %q", got)
	}
}

func TestOtherTasksResolveByTheirRecord(t *testing.T) {
	r := refundSetup(t)
	tx := buyerPrivate("tx-1")
	recordEvent(t, r, Event{ID: "renew", Transaction: "tx-1", Kind: EventRenewal, Month: "2026-10", Source: "notice-1", Due: "2026-12", Evidence: evidenceA})
	recordEvent(t, r, plainEvent("end", EventEnd, "2026-09", "notice-2"))
	recordEvent(t, r, plainEvent("excess", EventExcess, "2026-04", "over-1"))
	recordEvent(t, r, Event{ID: "inst", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-03", Source: "plan-1", Amount: "250", Currency: "USD", Due: "2026-05", Evidence: evidenceA})
	want := map[string]string{"renew": "open ", "end": "open ", "excess": "open ", "inst": "open "}
	if got := taskStates(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("all open: %v", got)
	}
	shorter := nextVersion(tx, 2, "2026-06")
	shorter.TermEnd = "2026-10"
	approveVersion(t, r, shorter)
	want["end"] = "open "
	if got := taskStates(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("an end after the event month: %v", got)
	}
	ended := nextVersion(tx, 3, "2026-07")
	ended.TermEnd = "2026-09"
	approveVersion(t, r, ended)
	want["end"] = "resolved version:3"
	if got := taskStates(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("end: %v", got)
	}
	renewed := nextVersion(tx, 4, "2026-08")
	renewed.TermEnd = "2026-12"
	approveVersion(t, r, renewed)
	if got := taskStates(t, r)["renew"]; got != "open " {
		t.Fatalf("a term end not later than at recording: %q", got)
	}
	renewed = nextVersion(tx, 5, "2026-08")
	renewed.TermEnd = "2027-12"
	if _, err := r.ProposeVersion("ws", renewed, "author-1"); err != nil {
		t.Fatal(err)
	}
	if got := taskStates(t, r)["renew"]; got != "open " {
		t.Fatalf("a pending version: %q", got)
	}
	r.ApproveVersion("ws", "tx-1", 5, "approver-1")
	want["renew"], want["end"] = "resolved version:5", "open "
	if got := taskStates(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("renewal: %v", got)
	}
	write(t, r, "tx-1", "2026-04", 1, Facts{Lines: []Line{line("over-1", KindSoftware, "5", notApplied())}})
	seal(t, r, "tx-1", "2026-04", 1)
	if got := taskStates(t, r)["excess"]; got != "open " {
		t.Fatalf("excess needs a line of kind other: %q", got)
	}
	write(t, r, "tx-1", "2026-04", 2, Facts{Lines: []Line{credit("over-1", KindOther, "5", notApplied())}})
	seal(t, r, "tx-1", "2026-04", 2)
	if got := taskStates(t, r)["excess"]; got != "open " {
		t.Fatalf("excess needs a charge line of kind other: %q", got)
	}
	write(t, r, "tx-1", "2026-04", 3, Facts{Lines: []Line{line("over-1", KindOther, "5", notApplied())}})
	if got := taskStates(t, r)["excess"]; got != "open " {
		t.Fatalf("excess needs a sealed line: %q", got)
	}
	seal(t, r, "tx-1", "2026-04", 3)
	want["excess"] = "resolved statement:2026-04:3"
	write(t, r, "tx-1", "2026-05", 1, Facts{Lines: []Line{line("m5", KindOther, "1", notApplied())}})
	if got := taskStates(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("an instalment needs its due month sealed: %v", got)
	}
	seal(t, r, "tx-1", "2026-05", 1)
	want["inst"] = "resolved statement:2026-05:1"
	if got := taskStates(t, r); !reflect.DeepEqual(got, want) {
		t.Fatalf("instalment: %v", got)
	}
	if renew := recordEvent(t, r, Event{ID: "renew-2", Transaction: "tx-1", Kind: EventRenewal, Month: "2027-06", Source: "n", Due: "2027-12", Evidence: evidenceA}); renew.Event.Month != "2027-06" {
		t.Fatal("events follow the renewed term")
	}
}

func TestTasksFilterAndKeepTheTenantBoundary(t *testing.T) {
	r := refundSetup(t)
	record(t, r, buyerPrivate("tx-0"))
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "100"))
	recordEvent(t, r, Event{ID: "inst", Transaction: "tx-1", Kind: EventInstalment, Month: "2026-02", Source: "plan-1", Amount: "250", Currency: "USD", Due: "2026-03", Evidence: evidenceA})
	end := plainEvent("e0", EventEnd, "2026-05", "n")
	end.Transaction = "tx-0"
	recordEvent(t, r, end)
	all, err := r.Tasks("ws", TaskFilter{})
	want := []Task{
		{Transaction: "tx-0", Event: "e0", Kind: EventEnd, Source: "n", Due: "2026-05", State: TaskOpen},
		{Transaction: "tx-1", Event: "e1", Kind: EventRefund, Source: "refund-1", Due: "2026-03", State: TaskOpen},
		{Transaction: "tx-1", Event: "inst", Kind: EventInstalment, Source: "plan-1", Due: "2026-03", State: TaskResolved, Resolution: "statement:2026-03:1"},
	}
	if err != nil || !reflect.DeepEqual(all, want) {
		t.Fatalf("tasks: %v %+v", err, all)
	}
	for _, c := range []struct {
		filter TaskFilter
		want   []Task
	}{
		{TaskFilter{Transaction: "tx-1"}, want[1:]},
		{TaskFilter{Kind: EventEnd}, want[:1]},
		{TaskFilter{State: TaskResolved}, want[2:]},
		{TaskFilter{Transaction: "tx-1", State: TaskOpen}, want[1:2]},
		{TaskFilter{Transaction: "tx-0", Kind: EventRefund}, []Task{}},
	} {
		if got, err := r.Tasks("ws", c.filter); err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%+v: %v %+v", c.filter, err, got)
		}
	}
	for _, f := range []TaskFilter{{Transaction: "a b"}, {Kind: "credit"}, {State: "done"}} {
		if _, err := r.Tasks("ws", f); kind(err) != "invalid" {
			t.Errorf("%+v: %v", f, err)
		}
	}
	if _, err := r.Tasks("", TaskFilter{}); kind(err) != "invalid" {
		t.Error("workspace")
	}
	r.RecordTransaction("ws2", buyerPrivate("tx-9"))
	for _, ws := range []string{"ws2", "ws3"} {
		if got, err := r.Tasks(ws, TaskFilter{}); err != nil || len(got) != 0 {
			t.Errorf("%s tasks: %v %+v", ws, err, got)
		}
		calls := map[string]func() error{
			"tasks":  func() error { _, err := r.Tasks(ws, TaskFilter{Transaction: "tx-1"}); return err },
			"holds":  func() error { _, err := r.EventHolds(ws, "tx-1", "2026-03"); return err },
			"events": func() error { _, err := r.Events(ws, "tx-1"); return err },
			"record": func() error { _, err := r.RecordEvent(ws, plainEvent("z", EventEnd, "2026-05", "n")); return err },
		}
		for name, call := range calls {
			if err := call(); kind(err) != "not_found" {
				t.Errorf("%s %s: %v", ws, name, err)
			}
		}
	}
	for _, call := range []func() error{
		func() error { _, err := r.EventHolds("ws", "tx-1", "2026-3"); return err },
		func() error { _, err := r.EventHolds("ws", "", "2026-03"); return err },
		func() error { _, err := r.EventHolds("", "tx-1", "2026-03"); return err },
		func() error { _, err := r.Events("ws", ""); return err },
		func() error { _, err := r.Events("", "tx-1"); return err },
	} {
		if err := call(); kind(err) != "invalid" {
			t.Errorf("invalid read: %v", err)
		}
	}
}

func TestEventsAfterAVoidAndAtTheLimit(t *testing.T) {
	r := refundSetup(t)
	for index := 0; index < testLimits().Lines; index++ {
		recordEvent(t, r, plainEvent(string(rune('a'+index)), EventEnd, "2026-05", "n"))
	}
	if _, err := r.RecordEvent("ws", plainEvent("z", EventEnd, "2026-05", "n")); kind(err) != "limit" {
		t.Fatalf("limit: %v", err)
	}
	if _, err := r.RecordEvent("ws", plainEvent("a", EventEnd, "2026-05", "n")); err != nil {
		t.Fatalf("a repeat at the limit: %v", err)
	}
	q := refundSetup(t)
	recordEvent(t, q, plainEvent("a", EventEnd, "2026-05", "n"))
	if _, err := q.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-1"); err != nil {
		t.Fatal(err)
	}
	recordEvent(t, q, plainEvent("b", EventEnd, "2026-05", "n"))
	if _, err := q.ApproveVoid("ws", "tx-1", "approver-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.RecordEvent("ws", plainEvent("c", EventEnd, "2026-05", "n")); kind(err) != "rejected" {
		t.Fatalf("a voided transaction: %v", err)
	}
	if _, err := q.RecordEvent("ws", plainEvent("a", EventEnd, "2026-05", "n")); err != nil {
		t.Fatalf("a repeat after the void: %v", err)
	}
	if tasks, _ := q.Tasks("ws", TaskFilter{}); len(tasks) != 2 {
		t.Fatal("tasks of a voided transaction stay readable")
	}
}

func TestTheEventDigestIsPinnedAndEveryFieldChangesIt(t *testing.T) {
	base := refundOf("e1", "refund-1", "sw-1", "100")
	pinned := recordEvent(t, refundSetup(t), base).Digest
	if pinned != printed("marketplace_event_v1", "ws", "tx-1", "e1", EventRefund, "2026-04", "refund-1", "100", "USD", "2026-03", "1", "sw-1", "", evidenceA) {
		t.Fatalf("event digest %s", pinned)
	}
	seen := map[string]bool{pinned: true, eventDigest("ws2", base): true}
	if len(seen) != 2 {
		t.Fatal("workspace")
	}
	variants := []func(*Event){
		func(e *Event) { e.ID = "e2" }, func(e *Event) { e.Transaction = "tx-2" }, func(e *Event) { e.Kind = EventInstalment },
		func(e *Event) { e.Month = "2026-05" }, func(e *Event) { e.Source = "refund-2" }, func(e *Event) { e.Amount = "99" },
		func(e *Event) { e.Currency = "EUR" }, func(e *Event) { e.Original.Month = "2026-02" }, func(e *Event) { e.Original.Revision = 2 },
		func(e *Event) { e.Original.Source = "infra-1" }, func(e *Event) { e.Due = "2026-06" }, func(e *Event) { e.Evidence = evidenceB },
	}
	for index, change := range variants {
		e := base
		change(&e)
		d := eventDigest("ws", e)
		if seen[d] {
			t.Errorf("variant %d", index)
		}
		seen[d] = true
	}
}

func TestARenewalAfterAShorterTermNeedsANewerVersion(t *testing.T) {
	r := refundSetup(t)
	shorter := nextVersion(buyerPrivate("tx-1"), 2, "2026-04")
	shorter.TermEnd = "2026-08"
	approveVersion(t, r, shorter)
	recordEvent(t, r, Event{ID: "renew", Transaction: "tx-1", Kind: EventRenewal, Month: "2026-06", Source: "n", Due: "2026-08", Evidence: evidenceA})
	if got := taskStates(t, r)["renew"]; got != "open " {
		t.Fatalf("an earlier longer version does not renew: %q", got)
	}
	same := nextVersion(buyerPrivate("tx-1"), 3, "2026-05")
	same.TermEnd = "2026-08"
	approveVersion(t, r, same)
	if got := taskStates(t, r)["renew"]; got != "open " {
		t.Fatalf("an equal term end does not renew: %q", got)
	}
	longer := nextVersion(buyerPrivate("tx-1"), 4, "2026-05")
	longer.TermEnd = "2026-09"
	approveVersion(t, r, longer)
	if got := taskStates(t, r)["renew"]; got != "resolved version:4" {
		t.Fatalf("renewed: %q", got)
	}
}

func TestARefundLineIsItsMonthAndSource(t *testing.T) {
	r := refundSetup(t)
	recordEvent(t, r, plainEvent("x", EventExcess, "2026-04", "refund-1"))
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "800"))
	write(t, r, "tx-1", "2026-03", 2, Facts{Lines: []Line{line("infra-1", KindInfrastructure, "200", notApplied())}})
	sealed(t, r, "tx-1", "2026-03", 2)
	write(t, r, "tx-1", "2026-04", 1, Facts{Lines: []Line{line("sw-1", KindSoftware, "800", notApplied())}})
	sealed(t, r, "tx-1", "2026-04", 1)
	again := refundOf("e2", "refund-2", "sw-1", "800")
	again.Original.Month = "2026-04"
	recordEvent(t, r, again)
	if _, err := r.RecordEvent("ws", refundOf("e3", "refund-3", "sw-1", "0.00000001")); kind(err) != "rejected" {
		t.Fatalf("the first line is fully refunded: %v", err)
	}
}

func TestACreditLineNeedsAMatchingRefund(t *testing.T) {
	r := refundSetup(t)
	recordEvent(t, r, refundOf("e1", "refund-1", "sw-1", "100"))
	recordEvent(t, r, plainEvent("e2", EventExcess, "2026-03", "refund-9"))
	other := refundSetup(t)
	recordEvent(t, other, refundOf("e1", "refund-1", "sw-1", "100"))
	write(t, other, "tx-1", "2026-04", 1, lines(line("x", KindOther, "500", notApplied()), credit("refund-1", KindSoftware, "100", applied("200"))))
	if state := seal(t, other, "tx-1", "2026-04", 1); !reflect.DeepEqual(state.Reasons, []string{ReasonCreditUnmatched}) {
		t.Fatalf("a credit in another month than the refund's original: %+v", state)
	}
	base := exampleFacts()
	base.Recognitions = nil
	for index, l := range []Line{
		credit("refund-9", KindSoftware, "100", applied("200")),
		credit("refund-1", KindSoftware, "100.01", applied("200")),
		credit("refund-1", KindSoftware, "99.99", applied("200")),
		credit("refund-1", KindOther, "100", applied("200")),
		credit("refund-1", KindSoftware, "100", notApplied()),
	} {
		facts := base
		facts.Lines = append(append([]Line{}, base.Lines...), l)
		write(t, r, "tx-1", "2026-03", index+2, facts)
		if state := seal(t, r, "tx-1", "2026-03", index+2); state.State != StateHeld || !reflect.DeepEqual(state.Reasons, []string{ReasonCreditUnmatched}) {
			t.Errorf("variant %d: %+v", index, state)
		}
	}
	facts := base
	facts.Lines = append(append([]Line{}, base.Lines...), credit("refund-1", KindSoftware, "100.000", applied("200")))
	write(t, r, "tx-1", "2026-03", 7, facts)
	sealed(t, r, "tx-1", "2026-03", 7)
	creditLine := refundOf("e3", "refund-3", "refund-1", "1")
	creditLine.Original.Revision = 7
	if _, err := r.RecordEvent("ws", creditLine); kind(err) != "rejected" {
		t.Fatalf("a credit line is not refunded: %v", err)
	}
}

func TestARefundCitesTheCurrentRevision(t *testing.T) {
	r := refundSetup(t)
	write(t, r, "tx-1", "2026-05", 1, lines(line("x", KindOther, "100", notApplied())))
	sealed(t, r, "tx-1", "2026-05", 1)
	write(t, r, "tx-1", "2026-05", 2, lines(line("x", KindOther, "50", notApplied())))
	cite := func(revision int, amount string) error {
		e := refundOf("e1", "refund-1", "x", amount)
		e.Month, e.Original.Month, e.Original.Revision = "2026-05", "2026-05", revision
		_, err := r.RecordEvent("ws", e)
		return err
	}
	if err := cite(1, "10"); kind(err) != "rejected" {
		t.Fatalf("a revision that is no longer the highest: %v", err)
	}
	if err := cite(2, "10"); kind(err) != "rejected" {
		t.Fatalf("an unsealed highest revision: %v", err)
	}
	sealed(t, r, "tx-1", "2026-05", 2)
	if err := cite(1, "60"); kind(err) != "rejected" {
		t.Fatalf("a superseded revision: %v", err)
	}
	if err := cite(2, "60"); kind(err) != "rejected" {
		t.Fatalf("the current line caps the refund: %v", err)
	}
	if err := cite(2, "50"); err != nil {
		t.Fatalf("within the current line: %v", err)
	}
}

func TestTasksArePagedWithoutATransaction(t *testing.T) {
	r := open(t)
	want := []string{}
	for index, id := range []string{"tx-a", "tx-b", "tx-c"} {
		record(t, r, buyerPrivate(id))
		for n := 0; n < 5-2*(index/2); n++ {
			e := plainEvent(fmt.Sprintf("e%d", n), EventEnd, "2026-05", "n")
			e.Transaction = id
			recordEvent(t, r, e)
			want = append(want, id+"/"+e.ID)
		}
	}
	got := []string{}
	pages := 0
	filter := TaskFilter{}
	for {
		page, err := r.Tasks("ws", filter)
		if err != nil || len(page) > testLimits().Lines {
			t.Fatalf("page %d: %v %d", pages, err, len(page))
		}
		if len(page) == 0 {
			break
		}
		pages++
		for _, task := range page {
			got = append(got, task.Transaction+"/"+task.Event)
		}
		last := page[len(page)-1]
		filter.AfterTransaction, filter.AfterEvent = last.Transaction, last.Event
	}
	if !reflect.DeepEqual(got, want) || pages != 2 || len(want) != 13 {
		t.Fatalf("pages %d: %v", pages, got)
	}
	if page, _ := r.Tasks("ws", TaskFilter{AfterTransaction: "tx-b"}); len(page) != 8 || page[0].Transaction != "tx-b" || page[0].Event != "e0" {
		t.Fatalf("after a transaction: %+v", page)
	}
	if page, _ := r.Tasks("ws", TaskFilter{Transaction: "tx-a", AfterTransaction: "tx-a", AfterEvent: "e2"}); len(page) != 2 || page[0].Event != "e3" {
		t.Fatalf("a cursor within a transaction: %+v", page)
	}
	for _, f := range []TaskFilter{{AfterEvent: "e1"}, {AfterTransaction: "a b"}, {AfterTransaction: "tx-a", AfterEvent: "a b"}} {
		if _, err := r.Tasks("ws", f); kind(err) != "invalid" {
			t.Errorf("%+v: %v", f, err)
		}
	}
}
