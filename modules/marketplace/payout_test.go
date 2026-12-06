package marketplace

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func unrecorded(v SettlementView) bool {
	return !v.Received && reflect.DeepEqual(v.Findings, []string{FindingPayoutUnrecorded})
}

func paidFacts(gross, fee, net, payout string) SettlementFacts {
	f := reportedFacts(gross, fee, net)
	f.State, f.Payout, f.Received = SettlementPaid, payout, net
	return f
}

func entry(settlement string, revision int, amount string) PayoutEntry {
	return PayoutEntry{Transaction: "tx-1", Settlement: settlement, Revision: revision, Amount: amount}
}

func payout(id, amount string, members, clawbacks []PayoutEntry) Payout {
	return Payout{ID: id, Provider: "aws", Currency: "USD", Date: "2026-04-15", Amount: amount, Members: members, Clawbacks: clawbacks, Evidence: evidenceA}
}

func recordPayout(t testing.TB, r *Registry, p Payout) PayoutView {
	t.Helper()
	v, err := r.RecordPayout("ws", p)
	if err != nil {
		t.Fatalf("payout %s: %v", p.ID, err)
	}
	return v
}

func view(t testing.TB, r *Registry, id string) SettlementView {
	t.Helper()
	v, err := r.Settlement("ws", "tx-1", id)
	if err != nil {
		t.Fatalf("settlement %s: %v", id, err)
	}
	return v
}

func acceptanceRegistry(t testing.TB) *Registry {
	r := settlementRegistry(t)
	recordSettlement(t, r, "s1", 1, paidFacts("800", "24", "776", "pay-1"))
	recordSettlement(t, r, "s2", 1, paidFacts("300", "0", "300", "pay-1"))
	recordSettlement(t, r, "s3", 1, reportedFacts("100", "150", "-50"))
	return r
}

func TestAPayoutOfTwoSettlementsAndAClawback(t *testing.T) {
	r := acceptanceRegistry(t)
	if !unrecorded(view(t, r, "s1")) || view(t, r, "s3").Disposition != DispositionOpen {
		t.Fatalf("before the payout: %+v", view(t, r, "s1"))
	}
	p := payout("pay-1", "1026.00", []PayoutEntry{entry("s2", 1, "300"), entry("s1", 1, "776.0")}, []PayoutEntry{entry("s3", 1, "50")})
	v := recordPayout(t, r, p)
	pin := printed("marketplace_payout_v1", "ws", "pay-1", "aws", "USD", "2026-04-15", "1026", "2", "tx-1", "s1", "1", "776", "tx-1", "s2", "1", "300", "1", "tx-1", "s3", "1", "50", evidenceA)
	if v.Judged != JudgedConsistent || v.Expected != "1026" || len(v.Findings) != 0 || v.Digest != pin || v.Payout.Members[0].Settlement != "s1" || v.Payout.Amount != "1026" {
		t.Fatalf("payout: %+v", v)
	}
	for _, id := range []string{"s1", "s2"} {
		if s := view(t, r, id); !s.Received || len(s.Findings) != 0 || s.Judged != JudgedConsistent {
			t.Fatalf("member %s: %+v", id, s)
		}
	}
	if s := view(t, r, "s3"); s.Disposition != DispositionOffset || s.Received || len(s.Findings) != 0 {
		t.Fatalf("clawback: %+v", s)
	}
	p.Members = []PayoutEntry{entry("s1", 1, "776"), entry("s2", 1, "300")}
	if again, err := r.RecordPayout("ws", p); err != nil || again.Digest != v.Digest {
		t.Fatalf("a repeat in another order: %v", err)
	}
	p.Evidence = evidenceB
	if _, err := r.RecordPayout("ws", p); kind(err) != "conflict" {
		t.Fatalf("a changed repeat: %v", err)
	}
	if got, err := r.Payout("ws", "pay-1"); err != nil || got.Digest != v.Digest {
		t.Fatalf("read back: %v", err)
	}
	for _, id := range []string{"pay-2", "pay-0"} {
		recordSettlement(t, r, "m-"+id, 1, paidFacts("10", "0", "10", id))
		recordPayout(t, r, payout(id, "10", []PayoutEntry{entry("m-"+id, 1, "10")}, nil))
	}
	if list, err := r.Payouts("ws", ""); err != nil || len(list) != 3 || list[1].Digest != v.Digest || list[0].Payout.ID != "pay-0" || list[2].Payout.ID != "pay-2" {
		t.Fatalf("list: %v %+v", err, list)
	}
	for _, amount := range []string{"1025", "1027", "1026.0001", "1076", "0"} {
		q := acceptanceRegistry(t)
		held := recordPayout(t, q, payout("pay-1", amount, []PayoutEntry{entry("s1", 1, "776"), entry("s2", 1, "300")}, []PayoutEntry{entry("s3", 1, "50")}))
		if held.Judged != JudgedHeld || !reflect.DeepEqual(held.Findings, []string{FindingPayoutDiffers}) || held.Expected != "1026" {
			t.Fatalf("amount %s: %+v", amount, held)
		}
		if s := view(t, q, "s1"); s.Received || !reflect.DeepEqual(s.Findings, []string{FindingPayoutDiffers}) {
			t.Fatalf("a member of a differing payout %s: %+v", amount, s)
		}
		if s := view(t, q, "s3"); s.Disposition != DispositionOpen || !reflect.DeepEqual(s.Findings, []string{FindingPayoutDiffers}) {
			t.Fatalf("a clawback of a differing payout %s: %+v", amount, s)
		}
		if _, err := q.Remit("ws", "tx-1", "s3", 1, evidenceA, "author-1"); err != nil {
			t.Fatalf("a held offset lets a remittance proceed %s: %v", amount, err)
		}
		if s := view(t, q, "s3"); s.Disposition != DispositionOpen {
			t.Fatalf("a pending remittance keeps the held offset %s: %+v", amount, s)
		}
		if _, err := q.ApproveRemit("ws", "tx-1", "s3", 1, "approver-1"); err != nil {
			t.Fatalf("an approval voids a held offset %s: %v", amount, err)
		}
		if s := view(t, q, "s3"); s.Disposition != DispositionRemitted || len(s.Findings) != 0 {
			t.Fatalf("remitted after a held offset %s: %+v", amount, s)
		}
		if _, err := q.RecordSettlement("ws", "tx-1", "s3", 2, reportedFacts("100", "160", "-60")); kind(err) != "rejected" {
			t.Fatalf("a remitted settlement keeps its figures %s: %v", amount, err)
		}
	}
}

func TestPayoutForms(t *testing.T) {
	r := acceptanceRegistry(t)
	recordSettlement(t, r, "s0", 1, reportedFacts("50", "50", "0"))
	good := payout("pay-1", "1026", []PayoutEntry{entry("s1", 1, "776"), entry("s2", 1, "300")}, []PayoutEntry{entry("s3", 1, "50")})
	for name, change := range map[string]func(*Payout){
		"id": func(p *Payout) { p.ID = "" }, "provider": func(p *Payout) { p.Provider = "a b" }, "currency": func(p *Payout) { p.Currency = "usd" },
		"date": func(p *Payout) { p.Date = "2026-02-30" }, "date form": func(p *Payout) { p.Date = "2026-4-15" }, "early date": func(p *Payout) { p.Date = "1999-12-31" },
		"amount": func(p *Payout) { p.Amount = "-1" }, "amount text": func(p *Payout) { p.Amount = "x" }, "evidence": func(p *Payout) { p.Evidence = "" },
		"no member":     func(p *Payout) { p.Members = nil },
		"member amount": func(p *Payout) { p.Members = []PayoutEntry{entry("s1", 1, "-776"), entry("s2", 1, "300")} },
		"member id":     func(p *Payout) { p.Members = []PayoutEntry{entry("", 1, "776"), entry("s2", 1, "300")} },
		"member tx": func(p *Payout) {
			p.Members = []PayoutEntry{{Settlement: "s1", Revision: 1, Amount: "776"}, entry("s2", 1, "300")}
		},
		"revision":            func(p *Payout) { p.Members = []PayoutEntry{entry("s1", 0, "776"), entry("s2", 1, "300")} },
		"revision high":       func(p *Payout) { p.Members = []PayoutEntry{entry("s1", 1001, "776"), entry("s2", 1, "300")} },
		"twice":               func(p *Payout) { p.Members = []PayoutEntry{entry("s1", 1, "776"), entry("s1", 1, "776")} },
		"member and clawback": func(p *Payout) { p.Clawbacks = []PayoutEntry{entry("s3", 1, "50"), entry("s1", 1, "776")} },
		"clawback amount":     func(p *Payout) { p.Clawbacks = []PayoutEntry{entry("s3", 1, "-50")} },
		"clawback id":         func(p *Payout) { p.Clawbacks = []PayoutEntry{entry("s 3", 1, "50")} },
	} {
		p := good
		change(&p)
		if _, err := r.RecordPayout("ws", p); kind(err) != "invalid" {
			t.Errorf("form %s: %v", name, err)
		}
	}
	if _, err := r.RecordPayout("w s", good); kind(err) != "invalid" {
		t.Fatalf("workspace: %v", err)
	}
	for name, change := range map[string]func(*Payout){
		"member amount":   func(p *Payout) { p.Members = []PayoutEntry{entry("s1", 1, "775"), entry("s2", 1, "300")} },
		"clawback amount": func(p *Payout) { p.Clawbacks = []PayoutEntry{entry("s3", 1, "49")} },
		"currency":        func(p *Payout) { p.Currency = "EUR" },
		"positive clawback": func(p *Payout) {
			p.Members, p.Clawbacks = []PayoutEntry{entry("s2", 1, "300")}, []PayoutEntry{entry("s1", 1, "776")}
		},
		"negative member": func(p *Payout) {
			p.Members, p.Clawbacks = []PayoutEntry{entry("s1", 1, "776"), entry("s3", 1, "50")}, nil
		},
		"zero clawback": func(p *Payout) { p.Clawbacks = []PayoutEntry{entry("s0", 1, "0")} },
	} {
		p := good
		change(&p)
		if _, err := r.RecordPayout("ws", p); kind(err) != "invalid" {
			t.Errorf("against the settlement %s: %v", name, err)
		}
	}
	if list, _ := r.Payouts("ws", ""); len(list) != 0 {
		t.Fatalf("a refused payout is not recorded: %+v", list)
	}
}

func TestPayoutMembershipRules(t *testing.T) {
	r := acceptanceRegistry(t)
	gcp := deal("tx-g", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)
	gcp.Provider = "gcp"
	record(t, r, gcp)
	if _, err := r.RecordSettlement("ws", "tx-g", "g1", 1, paidFacts("10", "0", "10", "pay-1")); err != nil {
		t.Fatal(err)
	}
	recordSettlement(t, r, "s4", 1, reportedFacts("50", "5", "45"))
	recordSettlement(t, r, "s5", 1, paidFacts("50", "5", "45", "pay-9"))
	recordSettlement(t, r, "s6", 1, paidFacts("50", "5", "45", "pay-1"))
	recordSettlement(t, r, "s6", 2, paidFacts("50", "5", "45", "pay-1"))
	recordSettlement(t, r, "s7", 1, paidFacts("50", "50", "0", "pay-1"))
	for name, test := range map[string]struct {
		members []PayoutEntry
		want    string
	}{
		"missing transaction":  {[]PayoutEntry{{Transaction: "tx-9", Settlement: "s1", Revision: 1, Amount: "776"}}, "not_found"},
		"missing settlement":   {[]PayoutEntry{entry("s9", 1, "776")}, "not_found"},
		"missing revision":     {[]PayoutEntry{entry("s1", 2, "776")}, "not_found"},
		"another provider":     {[]PayoutEntry{{Transaction: "tx-g", Settlement: "g1", Revision: 1, Amount: "10"}}, "rejected"},
		"not paid":             {[]PayoutEntry{entry("s4", 1, "45")}, "rejected"},
		"another payout":       {[]PayoutEntry{entry("s5", 1, "45")}, "rejected"},
		"superseded revision":  {[]PayoutEntry{entry("s6", 1, "45")}, "rejected"},
		"zero net":             {[]PayoutEntry{entry("s7", 1, "0")}, "invalid"},
		"one refused, one not": {[]PayoutEntry{entry("s1", 1, "776"), entry("s4", 1, "45")}, "rejected"},
	} {
		if _, err := r.RecordPayout("ws", payout("pay-1", "0", test.members, nil)); kind(err) != test.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if s := view(t, r, "s1"); s.Judged != JudgedConsistent || !unrecorded(s) {
		t.Fatalf("a refused payout claims nothing: %+v", s)
	}
	recordPayout(t, r, payout("pay-1", "1076", []PayoutEntry{entry("s1", 1, "776"), entry("s2", 1, "300")}, nil))
	if _, err := r.RecordTransaction("other", deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordPayout("other", payout("pay-1", "776", []PayoutEntry{entry("s1", 1, "776")}, nil)); kind(err) != "not_found" {
		t.Fatalf("a settlement of another workspace: %v", err)
	}
	if _, err := r.RecordPayout("nobody", payout("pay-1", "776", []PayoutEntry{entry("s1", 1, "776")}, nil)); kind(err) != "not_found" {
		t.Fatalf("an unknown workspace: %v", err)
	}
	if _, err := r.Payout("other", "pay-1"); kind(err) != "not_found" {
		t.Fatalf("a payout read from another workspace: %v", err)
	}
	if list, err := r.Payouts("nobody", ""); err != nil || len(list) != 0 {
		t.Fatalf("an unknown workspace list: %v", err)
	}
	if _, err := r.Payout("ws", "pay-2"); kind(err) != "not_found" {
		t.Fatalf("a missing payout: %v", err)
	}
	recordSettlement(t, r, "s1", 2, paidFacts("800", "24", "776", "pay-2"))
	if s := view(t, r, "s1"); !unrecorded(s) {
		t.Fatalf("a newer revision names another payout: %+v", s)
	}
	if _, err := r.RecordPayout("ws", payout("pay-2", "776", []PayoutEntry{entry("s1", 2, "776")}, nil)); kind(err) != "rejected" {
		t.Fatalf("payout_member_reused across revisions: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s2", 2, paidFacts("310", "10", "300", "pay-1")); kind(err) != "rejected" {
		t.Fatalf("a member keeps its figures: %v", err)
	}
	for name, f := range map[string]SettlementFacts{"gross": paidFacts("301", "1", "300", "pay-1"), "net": paidFacts("300", "0", "299", "pay-1")} {
		if _, err := r.RecordSettlement("ws", "tx-1", "s2", 2, f); kind(err) != "rejected" {
			t.Errorf("a member keeps its %s: %v", name, err)
		}
	}
	kept := paidFacts("300", "0", "300", "pay-1")
	kept.Report = "rep-2"
	recordSettlement(t, r, "s2", 2, kept)
	if s := view(t, r, "s2"); s.Received || !reflect.DeepEqual(s.Findings, []string{FindingPayoutMemberMissing}) {
		t.Fatalf("a newer revision after membership: %+v", s)
	}
	if s, _ := r.RecordSettlement("ws", "tx-1", "s2", 1, paidFacts("300", "0", "300", "pay-1")); s.Received || !reflect.DeepEqual(s.Findings, []string{FindingPayoutMemberMissing}) {
		t.Fatalf("the named revision is superseded: %+v", s)
	}
	recordSettlement(t, r, "s8", 1, paidFacts("20", "0", "20", "pay-1"))
	if s := view(t, r, "s8"); s.Received || !reflect.DeepEqual(s.Findings, []string{FindingPayoutMemberMissing}) || s.Judged != JudgedConsistent {
		t.Fatalf("a settlement the payout omits: %+v", s)
	}
}

func TestAPayoutRecordExplainsASharedPayoutID(t *testing.T) {
	r := settlementRegistry(t)
	recordSettlement(t, r, "s1", 1, paidFacts("800", "24", "776", "pay-1"))
	shared := recordSettlement(t, r, "s2", 1, paidFacts("300", "0", "300", "pay-1"))
	held := recordSettlement(t, r, "s4", 1, paidFacts("100", "0", "90", "pay-1"))
	if !reflect.DeepEqual(shared.Reasons, []string{ReasonPayoutReused}) || !reflect.DeepEqual(held.Reasons, []string{ReasonNetNotPreserved, ReasonPayoutReused}) {
		t.Fatalf("before the record: %+v %+v", shared, held)
	}
	recordPayout(t, r, payout("pay-1", "1166", []PayoutEntry{entry("s1", 1, "776"), entry("s2", 1, "300"), entry("s4", 1, "90")}, nil))
	if s := view(t, r, "s2"); !s.Received || s.Judged != JudgedConsistent || len(s.Reasons) != 0 {
		t.Fatalf("a shared payout ID with a record: %+v", s)
	}
	if s := view(t, r, "s4"); s.Received || s.Judged != JudgedHeld || !reflect.DeepEqual(s.Reasons, []string{ReasonNetNotPreserved}) {
		t.Fatalf("other reasons stay: %+v", s)
	}
	if s := recordSettlement(t, r, "s5", 1, paidFacts("20", "0", "20", "pay-1")); s.Judged != JudgedConsistent || !reflect.DeepEqual(s.Findings, []string{FindingPayoutMemberMissing}) {
		t.Fatalf("a settlement after the record: %+v", s)
	}
}

func TestOffsetIsAClosingDisposition(t *testing.T) {
	r := settlementRegistry(t)
	short := reportedFacts("100", "200", "-100")
	recordSettlement(t, r, "s1", 1, short)
	recordSettlement(t, r, "r1", 1, negated(short, "s1", 1))
	recordSettlement(t, r, "s2", 1, reportedFacts("100", "200", "-99"))
	recordSettlement(t, r, "s3", 1, short)
	r.Remit("ws", "tx-1", "s3", 1, evidenceA, "author-1")
	r.ApproveRemit("ws", "tx-1", "s3", 1, "approver-1")
	recordSettlement(t, r, "s4", 1, short)
	recordSettlement(t, r, "s4", 2, reportedFacts("100", "210", "-110"))
	recordSettlement(t, r, "m1", 1, paidFacts("500", "0", "500", "pay-1"))
	for name, test := range map[string]PayoutEntry{
		"reversed": entry("s1", 1, "100"), "held": entry("s2", 1, "99"), "remitted": entry("s3", 1, "100"), "superseded": entry("s4", 1, "100"),
	} {
		if _, err := r.RecordPayout("ws", payout("pay-1", "400", []PayoutEntry{entry("m1", 1, "500")}, []PayoutEntry{test})); kind(err) != "rejected" {
			t.Errorf("%s: %v", name, err)
		}
	}
	recordSettlement(t, r, "s5", 1, short)
	r.Remit("ws", "tx-1", "s5", 1, evidenceA, "author-1")
	recordPayout(t, r, payout("pay-1", "290", []PayoutEntry{entry("m1", 1, "500")}, []PayoutEntry{entry("s4", 2, "110"), entry("s5", 1, "100")}))
	if _, err := r.ApproveRemit("ws", "tx-1", "s5", 1, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("a remittance approval after an offset: %v", err)
	}
	if _, err := r.Remit("ws", "tx-1", "s4", 2, evidenceA, "author-1"); kind(err) != "rejected" {
		t.Fatalf("a remittance after an offset: %v", err)
	}
	if s := view(t, r, "s5"); s.Disposition != DispositionOffset {
		t.Fatalf("offset: %+v", s)
	}
	if v, _ := r.RecordSettlement("ws", "tx-1", "s4", 1, short); v.Disposition != DispositionOpen {
		t.Fatalf("a revision before the clawback stays open: %+v", v)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s4", 3, reportedFacts("100", "211", "-111")); kind(err) != "rejected" {
		t.Fatalf("an offset settlement keeps its figures: %v", err)
	}
	kept := reportedFacts("100", "210", "-110")
	kept.Report = "rep-3"
	if v := recordSettlement(t, r, "s4", 3, kept); v.Disposition != DispositionOffset {
		t.Fatalf("a figure-preserving revision stays offset: %+v", v)
	}
	recordSettlement(t, r, "m2", 1, paidFacts("500", "0", "500", "pay-2"))
	if _, err := r.RecordPayout("ws", payout("pay-2", "390", []PayoutEntry{entry("m2", 1, "500")}, []PayoutEntry{entry("s4", 3, "110")})); kind(err) != "rejected" {
		t.Fatalf("a second clawback across revisions: %v", err)
	}
	if v := recordSettlement(t, r, "r4", 1, negated(kept, "s4", 3)); v.Disposition != "" || v.Facts.Net != "110" {
		t.Fatalf("a reversal of an offset settlement: %+v", v)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s4", 4, kept); kind(err) != "rejected" {
		t.Fatalf("a reversed settlement is final: %v", err)
	}
}

func TestReconciliationComparesGrossWithCharges(t *testing.T) {
	r := settlementRegistry(t)
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	s := sealed(t, r, "tx-1", "2026-03", 1)
	approve(t, r, terms("pol", "1", "tx-1", "0.2", []string{KindSoftware, KindInfrastructure}, Excluded))
	before := compute(t, s, policyFor(t, r, "tx-1", "2026-03"))
	recordSettlement(t, r, "s1", 1, reportedFacts("1000", "30", "970"))
	recordSettlement(t, r, "s2", 1, reportedFacts("1010", "30", "980"))
	recordSettlement(t, r, "s3", 1, reportedFacts("990", "30", "960"))
	if v, err := r.ReconcileSettlement("ws", "tx-1", "s1"); err != nil || !v.Complete || v.Charges != "1000" || v.GrossDifference != "0" || v.Credits != "0" || v.RefundDifference != "0" || len(v.Findings) != 0 || v.StatementRevision != 1 ||
		v.StatementDigest != s.View().Digest {
		t.Fatalf("equal: %v %+v", err, v)
	}
	for id, difference := range map[string]string{"s2": "10", "s3": "-10"} {
		v, err := r.ReconcileSettlement("ws", "tx-1", id)
		if err != nil || !v.Complete || v.GrossDifference != difference || !reflect.DeepEqual(v.Findings, []string{FindingGrossDiffersFromCharges}) || v.Month != "2026-03" {
			t.Fatalf("%s: %v %+v", id, err, v)
		}
		if v.Settlement != id || v.Revision != 1 || v.Currency != "USD" || v.Transaction != "tx-1" || v.Charges != "1000" {
			t.Fatalf("%s: %+v", id, v)
		}
	}
	recordSettlement(t, r, "p1", 1, paidFacts("10", "0", "10", "pay-1"))
	recordSettlement(t, r, "c1", 1, reportedFacts("10", "15", "-5"))
	recordPayout(t, r, payout("pay-1", "5", []PayoutEntry{entry("p1", 1, "10")}, []PayoutEntry{entry("c1", 1, "5")}))
	if after := compute(t, s, policyFor(t, r, "tx-1", "2026-03")); after.Digest != before.Digest {
		t.Fatalf("a reconciliation or a payout changed a charge")
	}
	if v := view(t, r, "s2"); v.Judged != JudgedConsistent || len(v.Findings) != 0 || len(v.Reasons) != 0 {
		t.Fatalf("the finding is not stored on the settlement: %+v", v)
	}
	write(t, r, "tx-1", "2026-03", 2, Facts{Lines: append(exampleFacts().Lines, credit("sw-1c", KindSoftware, "100", notApplied()))})
	if v, _ := r.ReconcileSettlement("ws", "tx-1", "s1"); v.Complete || v.Charges != "" || v.GrossDifference != "" || v.Credits != "" || v.RefundDifference != "" || len(v.Findings) != 0 {
		t.Fatalf("an unsealed highest revision: %+v", v)
	}
	april := reportedFacts("10", "0", "10")
	april.Month = "2026-04"
	recordSettlement(t, r, "s4", 1, april)
	if v, err := r.ReconcileSettlement("ws", "tx-1", "s4"); err != nil || v.Complete || len(v.Findings) != 0 {
		t.Fatalf("a month without a statement: %v %+v", err, v)
	}
	plain := reportedFacts("10", "0", "10")
	plain.Month = ""
	recordSettlement(t, r, "s5", 1, plain)
	recordSettlement(t, r, "r1", 1, negated(reportedFacts("1000", "30", "970"), "s1", 1))
	record(t, r, deal("tx-s", RoleSeller, ChannelMarketplace, TypePublic, CollectorMarketplace))
	if _, err := r.RecordSettlement("ws", "tx-s", "s1", 1, reportedFacts("10", "0", "10")); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string][3]string{
		"no month": {"ws", "tx-1", "s5"}, "reversal": {"ws", "tx-1", "r1"}, "seller": {"ws", "tx-s", "s1"},
	} {
		if _, err := r.ReconcileSettlement(test[0], test[1], test[2]); kind(err) != "rejected" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, test := range map[string][3]string{
		"missing settlement": {"ws", "tx-1", "s9"}, "missing transaction": {"ws", "tx-9", "s1"}, "another workspace": {"other", "tx-1", "s1"},
	} {
		if _, err := r.ReconcileSettlement(test[0], test[1], test[2]); kind(err) != "not_found" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.ReconcileSettlement("ws", "tx-1", strings.Repeat("s", 200)); kind(err) != "invalid" {
		t.Fatalf("a malformed settlement: %v", err)
	}
	q := settlementRegistry(t)
	second := Facts{Lines: []Line{line("a", KindOther, "100", notApplied()), credit("c", KindOther, "30", notApplied())}}
	refunded := refundedStatement(t, q, "tx-1", "2026-03", lines(line("a", KindOther, "100", notApplied()), line("o", KindOther, "30", notApplied())), second, map[string]string{"c": "o"})
	clean := reportedFacts("100", "0", "70")
	clean.Refund = "30"
	recordSettlement(t, q, "s1", 1, clean)
	if v, err := q.ReconcileSettlement("ws", "tx-1", "s1"); err != nil || !v.Complete || v.Charges != "100" || v.Credits != "30" || v.Refund != "30" || v.GrossDifference != "0" ||
		v.RefundDifference != "0" || len(v.Findings) != 0 || v.StatementRevision != 2 || v.StatementDigest != refunded.View().Digest {
		t.Fatalf("a month with a refund credit reconciles: %v %+v", err, v)
	}
	for id, test := range map[string]struct {
		gross, refund, net string
		findings           []string
	}{
		"s2": {"100", "20", "80", []string{FindingRefundDiffersFromCredits}},
		"s3": {"70", "0", "70", []string{FindingGrossDiffersFromCharges, FindingRefundDiffersFromCredits}},
		"s4": {"130", "30", "100", []string{FindingGrossDiffersFromCharges}},
	} {
		f := reportedFacts(test.gross, "0", test.net)
		f.Refund = test.refund
		recordSettlement(t, q, id, 1, f)
		if v, err := q.ReconcileSettlement("ws", "tx-1", id); err != nil || !v.Complete || !reflect.DeepEqual(v.Findings, test.findings) {
			t.Fatalf("%s: %v %+v", id, err, v)
		}
	}
	if v, _ := q.ReconcileSettlement("ws", "tx-1", "s2"); v.RefundDifference != "-10" || v.GrossDifference != "0" {
		t.Fatalf("the refund difference: %+v", v)
	}
}

func TestPayoutLimits(t *testing.T) {
	r := open(t)
	many := []PayoutEntry{}
	for index := 0; index < 9; index++ {
		many = append(many, entry(fmt.Sprintf("x%d", index), 1, "1"))
	}
	record(t, r, deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP))
	if _, err := r.RecordPayout("ws", payout("pay-x", "9", many, nil)); kind(err) != "limit" {
		t.Fatalf("entries: %v", err)
	}
	for count := 0; count < 7; count++ {
		tx, id := fmt.Sprintf("tx-%d", 1+count/3), fmt.Sprintf("pay-%d", count)
		if count%3 == 0 && count > 0 {
			record(t, r, deal(tx, RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP))
		}
		if _, err := r.RecordSettlement("ws", tx, fmt.Sprintf("s%d", count%3), 1, paidFacts("10", "0", "10", id)); err != nil {
			t.Fatal(err)
		}
		_, err := r.RecordPayout("ws", Payout{ID: id, Provider: "aws", Currency: "USD", Date: "2026-04-15", Amount: "10", Evidence: evidenceA,
			Members: []PayoutEntry{{Transaction: tx, Settlement: fmt.Sprintf("s%d", count%3), Revision: 1, Amount: "10"}}})
		if want := map[bool]string{true: "ok", false: "limit"}[count < 6]; kind(err) != want {
			t.Fatalf("payout %d: %v", count, err)
		}
	}
}

func TestPayoutsArePagedAfterACursor(t *testing.T) {
	r := settlementRegistry(t)
	ids := []string{}
	for index := 0; index < 10; index++ {
		id := fmt.Sprintf("pay-%02d", 9-index)
		recordSettlement(t, r, "s-"+id, 1, paidFacts("10", "0", "10", id))
		recordPayout(t, r, payout(id, "10", []PayoutEntry{entry("s-"+id, 1, "10")}, nil))
		ids = append([]string{id}, ids...)
	}
	listed := []string{}
	after := ""
	for page := 0; page < 3; page++ {
		list, err := r.Payouts("ws", after)
		if err != nil || page < 2 && len(list) != map[int]int{0: 8, 1: 2}[page] || page == 2 && len(list) != 0 {
			t.Fatalf("page %d after %q: %v %d", page, after, err, len(list))
		}
		for _, v := range list {
			listed = append(listed, v.Payout.ID)
			after = v.Payout.ID
		}
	}
	if !reflect.DeepEqual(listed, ids) {
		t.Fatalf("pages: %v", listed)
	}
	if list, _ := r.Payouts("ws", "pay-04"); len(list) != 5 || list[0].Payout.ID != "pay-05" {
		t.Fatalf("after an ID: %+v", list)
	}
	if list, _ := r.Payouts("ws", "pay-035"); len(list) != 6 || list[0].Payout.ID != "pay-04" {
		t.Fatalf("after a missing ID: %+v", list)
	}
	if _, err := r.Payouts("ws", "a b"); kind(err) != "invalid" {
		t.Fatalf("a malformed cursor: %v", err)
	}
}
