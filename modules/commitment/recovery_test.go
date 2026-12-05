package commitment

import (
	"errors"
	"fmt"
	"testing"
)

func entry(id, customer, amount string) RecoveryEntry {
	return RecoveryEntry{ID: id, Customer: customer, Amount: amount, Currency: "USD", Evidence: Evidence{Kind: EvidenceIssuedDocument, Reference: "inv-" + id}}
}

func refusal(err error) string {
	var refused Refusal
	if errors.As(err, &refused) {
		return refused.Reason
	}
	return kind(err)
}

func ledgerOf(t *testing.T) *Registry {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "300", RecoveryCharged))
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	return r
}

func TestTheRecoveryLedgerIsTwoPerson(t *testing.T) {
	r := ledgerOf(t)
	first, err := r.RecordRecovery("ws", "c1", entry("e1", "A", "100.00"), "alice")
	if err != nil || first.Status != RecoveryPending || first.Entry.Amount != "100" {
		t.Fatalf("record: %+v %v", first, err)
	}
	checks := map[string][2]string{}
	_, err = r.RecordRecovery("ws", "c1", entry("e1", "A", "100"), "alice")
	checks["an identical repeat"] = [2]string{kind(err), "ok"}
	_, err = r.RecordRecovery("ws", "c1", entry("e1", "A", "101"), "alice")
	checks["another amount"] = [2]string{kind(err), "conflict"}
	_, err = r.RecordRecovery("ws", "c1", entry("e1", "A", "100"), "bob")
	checks["another author"] = [2]string{kind(err), "conflict"}
	euro := entry("e9", "A", "1")
	euro.Currency = "EUR"
	_, err = r.RecordRecovery("ws", "c1", euro, "alice")
	checks["another currency"] = [2]string{kind(err), "rejected"}
	_, err = r.ApproveRecovery("ws", "c1", "e1", "alice")
	checks["self approval"] = [2]string{kind(err), "rejected"}
	_, err = r.ApproveRecovery("ws", "c1", "e8", "bob")
	checks["a missing entry"] = [2]string{kind(err), "not_found"}
	_, err = r.ApproveRecovery("other", "c1", "e1", "bob")
	checks["another workspace"] = [2]string{kind(err), "not_found"}
	_, err = r.ReverseRecovery("ws", "c1", "e1", "bob")
	checks["reversing a pending entry"] = [2]string{kind(err), "rejected"}
	_, err = r.ApproveReversal("ws", "c1", "e1", "bob")
	checks["approving a reversal never asked"] = [2]string{kind(err), "rejected"}
	approvedEntry, err := r.ApproveRecovery("ws", "c1", "e1", "bob")
	checks["approval by another"] = [2]string{kind(err), "ok"}
	_, err = r.ApproveRecovery("ws", "c1", "e1", "bob")
	checks["a repeated approval"] = [2]string{kind(err), "ok"}
	_, err = r.ApproveRecovery("ws", "c1", "e1", "carol")
	checks["a second approver"] = [2]string{kind(err), "conflict"}
	r.RecordRecovery("ws", "c1", entry("e2", "B", "10"), "alice")
	_, err = r.ApproveRecovery("ws", "c1", "e2", "bob")
	checks["a customer not recovered"] = [2]string{refusal(err), RefusalCustomerNotRecovered}
	r.RecordRecovery("ws", "c1", entry("e3", "A", "200.01"), "alice")
	_, err = r.ApproveRecovery("ws", "c1", "e3", "bob")
	checks["beyond the purchase"] = [2]string{refusal(err), RefusalRecoveryExceedsPurchase}
	checks["a refusal is rejected"] = [2]string{kind(err), "rejected"}
	r.RecordRecovery("ws", "c1", entry("e4", "A", "200"), "alice")
	_, err = r.ApproveRecovery("ws", "c1", "e4", "bob")
	checks["up to the purchase"] = [2]string{kind(err), "ok"}
	for name, got := range checks {
		if got[0] != got[1] {
			t.Errorf("%s: %s, want %s", name, got[0], got[1])
		}
	}
	if approvedEntry.Status != RecoveryApproved || approvedEntry.Approver != "bob" {
		t.Fatalf("approved: %+v", approvedEntry)
	}
	ledger, err := r.Recovery("ws", "c1")
	if err != nil || ledger.Basis != "300" || ledger.Recovered != "300" || ledger.Unrecovered != "0" || len(ledger.Entries) != 4 || ledger.Currency != "USD" {
		t.Fatalf("ledger: %+v %v", ledger, err)
	}
	if len(ledger.Customers) != 2 || ledger.Customers[0].Customer != "A" || ledger.Customers[0].Recovered != "300" || ledger.Customers[1].Recovered != "0" {
		t.Fatalf("per customer: %+v", ledger.Customers)
	}
	reversing, err := r.ReverseRecovery("ws", "c1", "e4", "alice")
	if err != nil || reversing.Status != RecoveryReversalPending {
		t.Fatalf("reverse: %+v %v", reversing, err)
	}
	if _, err := r.ReverseRecovery("ws", "c1", "e4", "carol"); kind(err) != "conflict" {
		t.Fatal("a second reversal author")
	}
	if ledger, _ := r.Recovery("ws", "c1"); ledger.Recovered != "300" {
		t.Fatal("a pending reversal still counts")
	}
	if _, err := r.ApproveReversal("ws", "c1", "e4", "alice"); kind(err) != "rejected" {
		t.Fatal("a self-approved reversal")
	}
	reversed, err := r.ApproveReversal("ws", "c1", "e4", "bob")
	if err != nil || reversed.Status != RecoveryReversed || reversed.ReversalApprover != "bob" {
		t.Fatalf("reversed: %+v %v", reversed, err)
	}
	if _, err := r.ApproveReversal("ws", "c1", "e4", "bob"); err != nil {
		t.Fatal("a repeated reversal approval")
	}
	if _, err := r.ApproveReversal("ws", "c1", "e4", "carol"); kind(err) != "conflict" {
		t.Fatal("a second reversal approver")
	}
	if _, err := r.ReverseRecovery("ws", "c1", "e4", "alice"); err != nil {
		t.Fatal("a repeated reversal by its author")
	}
	if ledger, _ := r.Recovery("ws", "c1"); ledger.Recovered != "100" || ledger.Unrecovered != "200" {
		t.Fatalf("after the reversal: %+v", ledger)
	}
	r.RecordRecovery("ws", "c1", entry("e5", "A", "200"), "alice")
	if _, err := r.ApproveRecovery("ws", "c1", "e5", "bob"); err != nil {
		t.Fatalf("room after a reversal: %v", err)
	}
}

func TestRecoveryEntryForms(t *testing.T) {
	r := ledgerOf(t)
	for name, change := range map[string]func(*RecoveryEntry){
		"zero":      func(e *RecoveryEntry) { e.Amount = "0" },
		"negative":  func(e *RecoveryEntry) { e.Amount = "-1" },
		"id":        func(e *RecoveryEntry) { e.ID = "" },
		"customer":  func(e *RecoveryEntry) { e.Customer = "a a" },
		"currency":  func(e *RecoveryEntry) { e.Currency = "usd" },
		"kind":      func(e *RecoveryEntry) { e.Evidence.Kind = "email" },
		"reference": func(e *RecoveryEntry) { e.Evidence.Reference = "" },
	} {
		e := entry("e1", "A", "1")
		change(&e)
		if _, err := r.RecordRecovery("ws", "c1", e, "alice"); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	external := entry("e1", "A", "1")
	external.Evidence.Kind = EvidenceExternal
	if _, err := r.RecordRecovery("ws", "c1", external, "alice"); err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"author":   func() error { _, err := r.RecordRecovery("ws", "c1", entry("e2", "A", "1"), ""); return err },
		"approver": func() error { _, err := r.ApproveRecovery("ws", "c1", "e1", ""); return err },
		"entry":    func() error { _, err := r.ReverseRecovery("ws", "c1", "", "bob"); return err },
		"ledger":   func() error { _, err := r.Recovery("ws", ""); return err },
	} {
		if kind(call()) != "invalid" {
			t.Errorf("%s", name)
		}
	}
	if _, err := r.RecordRecovery("ws", "c9", entry("e2", "A", "1"), "alice"); kind(err) != "not_found" {
		t.Fatal("a missing commitment")
	}
	if _, err := r.Recovery("other", "c1"); kind(err) != "not_found" {
		t.Fatal("another workspace")
	}
}

func TestAnExchangeInRaisesTheRecoveryBasis(t *testing.T) {
	r := exchanged(t)
	approved(t, r, "ws", "c2", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	r.RecordRecovery("ws", "c2", entry("e1", "A", "350"), "alice")
	if _, err := r.ApproveRecovery("ws", "c2", "e1", "bob"); refusal(err) != RefusalRecoveryExceedsPurchase {
		t.Fatalf("before the exchange in: %v", err)
	}
	put(t, r, "c2", "2026-06", 1, monthly("c2", "i", "0", "", swap(AdjustExchangeIn, "x", "300", "c1")))
	if ledger, _ := r.Recovery("ws", "c2"); ledger.Basis != "400" {
		t.Fatalf("basis: %+v", ledger)
	}
	if _, err := r.ApproveRecovery("ws", "c2", "e1", "bob"); err != nil {
		t.Fatalf("after the exchange in: %v", err)
	}
}

func TestUnrecoveredBalancesPerCustomer(t *testing.T) {
	r := ledgerOf(t)
	write(t, r, "c1", "2026-03", 1, "20", "150", used("l1", "acct-a", "10", "100", "150"), used("l2", "acct-b", "10", "50", "80"))
	write(t, r, "c1", "2026-04", 1, "0", "40", used("l3", "acct-a", "0", "40", "50"))
	write(t, r, "c1", "2026-02", 1, "0", "70", used("l4", "acct-a", "0", "70", "80"))
	february, _ := Allocate(sealed(t, r, "c1", "2026-02", 1), accounts(), bear(BearMSP, ""))
	march, _ := Allocate(sealed(t, r, "c1", "2026-03", 1), accounts(), bear(BearMSP, ""))
	april, _ := Allocate(sealed(t, r, "c1", "2026-04", 1), accounts(), bear(BearMSP, ""))
	ledger, _ := r.Recovery("ws", "c1")
	balances, err := ledger.balances(march, april, february)
	if err != nil || len(balances) != 1 || balances[0] != (CustomerRecovery{Customer: "A", Share: "140", Recovered: "0", Unrecovered: "140"}) {
		t.Fatalf("no entries: %+v %v", balances, err)
	}
	r.RecordRecovery("ws", "c1", entry("e1", "A", "100"), "alice")
	r.ApproveRecovery("ws", "c1", "e1", "bob")
	r.RecordRecovery("ws", "c1", entry("e2", "A", "40"), "alice")
	ledger, _ = r.Recovery("ws", "c1")
	balances, _ = ledger.balances(march, april)
	if balances[0] != (CustomerRecovery{Customer: "A", Share: "140", Recovered: "100", Unrecovered: "40"}) {
		t.Fatalf("a ledger below the share: %+v", balances)
	}
	r.ApproveRecovery("ws", "c1", "e2", "bob")
	ledger, _ = r.Recovery("ws", "c1")
	if balances, _ = ledger.balances(march, april); balances[0].Unrecovered != "0" {
		t.Fatalf("fully recovered: %+v", balances)
	}
	held, _ := Allocate(sealed(t, r, "c1", "2026-03", 1), Attribution{ID: "attr", Version: "1", Mappings: accounts().Mappings[:1]}, bear(BearMSP, ""))
	other := open(t)
	record(t, other, commitmentOf("c2", PaymentAll, "300", RecoveryCharged))
	write(t, other, "c2", "2026-03", 1, "0", "1", Line{Source: "o", Kind: LineUsed, Commitment: "c2", Account: "acct-a", Recurring: "0", Amortized: "1", List: "1"})
	foreign, _ := Allocate(sealed(t, other, "c2", "2026-03", 1), accounts(), bear(BearMSP, ""))
	for name, allocations := range map[string][]Allocation{"a month twice": {march, march}, "a held allocation": {held}, "another commitment": {foreign}, "an empty allocation": {{}}} {
		if _, err := ledger.balances(allocations...); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAMonthWithAllCustomersAndAListRecoversEveryone(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryRecovered))
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-03-10", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	for _, month := range []string{"2026-03", "2026-04"} {
		write(t, r, "c1", month, 1, "20", "150", used("l1"+month, "acct-a", "10", "100", "150"), used("l2"+month, "acct-b", "10", "50", "80"))
	}
	want := map[string]string{
		"2026-03": "A=10 B=10 | total 20 cost 20 recovered 150 result 0 below false priced true",
		"2026-04": "A=10 B=60 | total 70 cost 70 recovered 100 result 0 below false priced true",
	}
	for month, line := range want {
		if got := sell(t, sealed(t, r, "c1", month, 1), bear(BearMSP, ""), costPlus("A", "0", false), costPlus("B", "0", false)); got != line {
			t.Errorf("%s: %s", month, got)
		}
	}
}

func TestBothRecoveryModesAgree(t *testing.T) {
	results := []string{}
	for _, listed := range []bool{false, true} {
		r := open(t)
		recovery := RecoveryRecovered
		if listed {
			recovery = RecoveryCharged
		}
		record(t, r, commitmentOf("c1", PaymentAll, "1200", recovery))
		if listed {
			approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A", "B"}})
		}
		lines := []Line{used("l1", "acct-a", "10", "100", "150"), used("l2", "acct-b", "10", "50", "80")}
		lines[0].Usage, lines[1].Usage = "u1", "u2"
		f := Facts{Recurring: "20", Amortized: "150", Lines: lines, Adjustments: []Adjustment{credit("k1", PartAmortized, "30", "l1"), credit("k2", PartRecurring, "5", "l2")}}
		if _, err := r.RecordPeriod("ws", "c1", "2026-03", 1, f); err != nil {
			t.Fatal(err)
		}
		a, _ := Allocate(sealed(t, r, "c1", "2026-03", 1), accounts(), bear(BearMSP, ""))
		s, _ := Sell(a, []SalePolicy{costPlus("A", "0.1", false), costPlus("B", "0.1", false)})
		results = append(results, fmt.Sprintf("%s %s %v", s.CostCompared, s.Recovered, s.BelowCost))
	}
	if results[0] != results[1] || results[0] != "15 120 false" {
		t.Fatalf("all customers %s, every customer listed %s", results[0], results[1])
	}
}

func TestTheRecoveryBasisIsNetOfRefunds(t *testing.T) {
	r := open(t)
	record(t, r, commitmentOf("c1", PaymentAll, "1200", RecoveryCharged))
	approved(t, r, "ws", "c1", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	put(t, r, "c1", "2026-03", 1, monthly("c1", "m", "0", "", refund("r1", "300")))
	if ledger, _ := r.Recovery("ws", "c1"); ledger.Basis != "900" {
		t.Fatalf("basis: %s", ledger.Basis)
	}
	r.RecordRecovery("ws", "c1", entry("e1", "A", "900.01"), "alice")
	if _, err := r.ApproveRecovery("ws", "c1", "e1", "bob"); refusal(err) != RefusalRecoveryExceedsPurchase {
		t.Fatalf("beyond 900: %v", err)
	}
	r.RecordRecovery("ws", "c1", entry("e2", "A", "900"), "alice")
	if _, err := r.ApproveRecovery("ws", "c1", "e2", "bob"); err != nil {
		t.Fatalf("up to 900: %v", err)
	}
	r2 := exchanged(t)
	approved(t, r2, "ws", "c2", Version{Number: 2, From: "2026-03-01", Payer: "payer-1", Scope: ScopePayerShared, End: "2026-12-31", State: TermActive, Author: "alice", RecoveredCustomers: []string{"A"}})
	put(t, r2, "c1", "2026-06", 1, monthly("c1", "o", "0", "", swap(AdjustExchangeOut, "x", "200", "c2")))
	if ledger, _ := r2.Recovery("ws", "c1"); ledger.Basis != "1000" {
		t.Fatalf("an exchange out lowers the basis: %s", ledger.Basis)
	}
}
