package marketplace

import (
	"reflect"
	"strings"
	"testing"
)

func reportedFacts(gross, fee, net string) SettlementFacts {
	return SettlementFacts{Month: "2026-03", State: SettlementReported, Currency: "USD", Gross: gross, Fee: fee, Refund: "0", Tax: "0", Hold: "0", Net: net, Report: "rep"}
}

func negated(f SettlementFacts, of string, revision int) SettlementFacts {
	out := f
	out.Kind, out.Reverses = KindReversal, SettlementRef{Settlement: of, Revision: revision}
	for _, text := range []*string{&out.Gross, &out.Fee, &out.Refund, &out.Tax, &out.Hold, &out.Net} {
		switch {
		case *text == "0":
		case strings.HasPrefix(*text, "-"):
			*text = (*text)[1:]
		default:
			*text = "-" + *text
		}
	}
	return out
}

func settlementRegistry(t testing.TB, options ...Option) *Registry {
	t.Helper()
	limits := feeLimits()
	limits.Settlements, limits.Revisions = 10, 10
	r, err := NewRegistry(testProfile(t), limits, (&testClock{now: start}).read, options...)
	if err != nil {
		t.Fatal(err)
	}
	record(t, r, deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP))
	return r
}

func recordSettlement(t testing.TB, r *Registry, id string, number int, f SettlementFacts) SettlementView {
	t.Helper()
	v, err := r.RecordSettlement("ws", "tx-1", id, number, f)
	if err != nil {
		t.Fatalf("settlement %s %d: %v", id, number, err)
	}
	return v
}

func TestSettlementDigestsKeepV1AndPinV2(t *testing.T) {
	r := settlementRegistry(t)
	plain := reportedFacts("800", "24", "776")
	plain.Month = ""
	v := recordSettlement(t, r, "s1", 1, plain)
	v1 := []string{"ws", "tx-1", "aws", "agr-1", "s1", "1", SettlementReported, "USD", "800", "24", "0", "0", "0", "776", "rep", "", ""}
	if v.Digest != printed(append([]string{"marketplace_settlement_v1"}, v1...)...) || v.Disposition != "" {
		t.Fatalf("v1 digest %s", v.Digest)
	}
	negative := reportedFacts("100", "110", "-10")
	negative.Kind = KindSettlement
	nv := recordSettlement(t, r, "s2", 1, negative)
	v2 := []string{"ws", "tx-1", "aws", "agr-1", "s2", "1", SettlementReported, "USD", "100", "110", "0", "0", "0", "-10", "rep", "", "", "", "2026-03", "", "0"}
	if nv.Digest != printed(append([]string{"marketplace_settlement_v2"}, v2...)...) || nv.Facts.Kind != "" {
		t.Fatalf("v2 digest %s", nv.Digest)
	}
	negative.Kind = ""
	if again, err := r.RecordSettlement("ws", "tx-1", "s2", 1, negative); err != nil || again.Digest != nv.Digest {
		t.Fatalf("an explicit settlement kind and an empty kind are one form: %v", err)
	}
	plain.Kind = KindSettlement
	if again, err := r.RecordSettlement("ws", "tx-1", "s1", 1, plain); err != nil || again.Digest != v.Digest {
		t.Fatalf("an explicit settlement kind keeps v1: %v", err)
	}
	base := reportedFacts("800", "24", "776")
	base.Month = ""
	seen := map[string]bool{settlementDigest("ws", deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP), "s1", 1, base): true}
	for name, change := range map[string]func(*SettlementFacts){
		"reversal": func(f *SettlementFacts) { f.Kind = KindReversal },
		"month":    func(f *SettlementFacts) { f.Month = "2026-03" },
		"target":   func(f *SettlementFacts) { f.Reverses.Settlement = "s0" },
		"revision": func(f *SettlementFacts) { f.Reverses.Revision = 1 },
		"negative": func(f *SettlementFacts) { f.Net, f.Fee = "-776", "1576" },
	} {
		f := base
		change(&f)
		d := settlementDigest("ws", deal("tx-1", RoleReseller, ChannelMarketplace, TypePrivate, CollectorMSP), "s1", 1, f)
		if seen[d] {
			t.Errorf("%s", name)
		}
		seen[d] = true
	}
}

func TestANegativeNetIsNeverPaid(t *testing.T) {
	r := settlementRegistry(t)
	v := recordSettlement(t, r, "s1", 1, reportedFacts("100", "110", "-10"))
	if v.Judged != JudgedConsistent || v.Received || v.Disposition != DispositionOpen {
		t.Fatalf("a negative net: %+v", v)
	}
	paid := reportedFacts("100", "110", "-10")
	paid.State, paid.Payout, paid.Received = SettlementPaid, "pay-1", "0"
	if _, err := r.RecordSettlement("ws", "tx-1", "s1", 2, paid); kind(err) != "rejected" {
		t.Fatalf("a negative net paid: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s9", 1, paid); kind(err) != "rejected" {
		t.Fatalf("a first revision paid with a negative net: %v", err)
	}
	zero := reportedFacts("100", "100", "0")
	zero.State, zero.Payout, zero.Received = SettlementPaid, "pay-2", "0"
	if z := recordSettlement(t, r, "s2", 1, zero); !unrecorded(z) || z.Disposition != "" {
		t.Fatalf("a zero net can be paid: %+v", z)
	}
	held := reportedFacts("100", "110", "-9")
	if h := recordSettlement(t, r, "s3", 1, held); h.Judged != JudgedHeld || !reflect.DeepEqual(h.Reasons, []string{ReasonNetNotPreserved}) {
		t.Fatalf("a signed net is still preserved: %+v", h)
	}
	gross := reportedFacts("-100", "0", "-100")
	if _, err := r.RecordSettlement("ws", "tx-1", "s4", 1, gross); kind(err) != "invalid" {
		t.Fatalf("a settlement gross is never negative: %v", err)
	}
}

func TestSettlementV2Forms(t *testing.T) {
	r := settlementRegistry(t)
	good := reportedFacts("800", "24", "776")
	for name, change := range map[string]func(*SettlementFacts){
		"kind":              func(f *SettlementFacts) { f.Kind = "refund" },
		"month":             func(f *SettlementFacts) { f.Month = "2026-13" },
		"reverses":          func(f *SettlementFacts) { f.Reverses = SettlementRef{Settlement: "s0", Revision: 1} },
		"reverses revision": func(f *SettlementFacts) { f.Reverses.Revision = 1 },
		"reversal alone":    func(f *SettlementFacts) { f.Kind = KindReversal },
		"reversal target": func(f *SettlementFacts) {
			f.Kind, f.Reverses = KindReversal, SettlementRef{Settlement: "a b", Revision: 1}
		},
		"reversal zero": func(f *SettlementFacts) { f.Kind, f.Reverses = KindReversal, SettlementRef{Settlement: "s0"} },
		"reversal above": func(f *SettlementFacts) {
			f.Kind, f.Reverses = KindReversal, SettlementRef{Settlement: "s0", Revision: 1001}
		},
		"reversal figure": func(f *SettlementFacts) {
			f.Kind, f.Reverses, f.Fee = KindReversal, SettlementRef{Settlement: "s0", Revision: 1}, "x"
		},
		"fee":    func(f *SettlementFacts) { f.Fee = "-24" },
		"refund": func(f *SettlementFacts) { f.Refund = "-1" },
		"tax":    func(f *SettlementFacts) { f.Tax = "-1" },
		"hold":   func(f *SettlementFacts) { f.Hold = "-1" },
		"net":    func(f *SettlementFacts) { f.Net = strings.Repeat("0", 64) + "1" },
	} {
		f := good
		change(&f)
		if _, err := r.RecordSettlement("ws", "tx-1", "s1", 1, f); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReversalsNegateTheirOriginal(t *testing.T) {
	r := settlementRegistry(t)
	original := reportedFacts("800", "24", "776")
	original.Refund, original.Tax, original.Hold, original.Net = "10", "20", "30", "716"
	recordSettlement(t, r, "s1", 1, original)
	reversal := negated(original, "s1", 1)
	for name, change := range map[string]func(*SettlementFacts){
		"gross": func(f *SettlementFacts) { f.Gross = "-801" }, "fee": func(f *SettlementFacts) { f.Fee = "-23" },
		"refund": func(f *SettlementFacts) { f.Refund = "-11" }, "tax": func(f *SettlementFacts) { f.Tax = "20" },
		"hold": func(f *SettlementFacts) { f.Hold = "-31" }, "net": func(f *SettlementFacts) { f.Net = "-715" },
	} {
		f := reversal
		change(&f)
		if _, err := r.RecordSettlement("ws", "tx-1", "r1", 1, f); kind(err) != "invalid" {
			t.Errorf("reversal_mismatch %s: %v", name, err)
		}
	}
	missing := negated(original, "s9", 1)
	if _, err := r.RecordSettlement("ws", "tx-1", "r1", 1, missing); kind(err) != "not_found" {
		t.Fatalf("a missing original: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "r1", 1, negated(original, "s1", 2)); kind(err) != "not_found" {
		t.Fatalf("a missing revision: %v", err)
	}
	v := recordSettlement(t, r, "r1", 1, reversal)
	if v.Judged != JudgedConsistent || v.Disposition != DispositionOpen || !strings.HasPrefix(v.Facts.Net, "-") {
		t.Fatalf("reversal: %+v", v)
	}
	for _, pair := range [][2]string{{original.Gross, v.Facts.Gross}, {original.Fee, v.Facts.Fee}, {original.Refund, v.Facts.Refund}, {original.Tax, v.Facts.Tax},
		{original.Hold, v.Facts.Hold}, {original.Net, v.Facts.Net}} {
		if r.sum(pair[0]).Plus(r.sum(pair[1])).Sign() != 0 {
			t.Errorf("P5: %v", pair)
		}
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "r2", 1, reversal); kind(err) != "rejected" {
		t.Fatalf("a second reversal of one revision: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "r2", 1, negated(reversal, "r1", 1)); kind(err) != "rejected" {
		t.Fatalf("a reversal of a reversal: %v", err)
	}
	later := reversal
	later.State, later.Report = SettlementReported, "rep-2"
	recordSettlement(t, r, "r1", 2, later)
	revised := original
	revised.Report = "rep-2"
	if _, err := r.RecordSettlement("ws", "tx-1", "s1", 2, revised); kind(err) != "rejected" {
		t.Fatalf("a reversed settlement is final: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "r3", 1, negated(revised, "s1", 2)); kind(err) != "not_found" {
		t.Fatalf("a reversal at another revision: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "r3", 1, negated(revised, "s1", 1)); kind(err) != "rejected" {
		t.Fatalf("one reversal per settlement: %v", err)
	}
	third := reportedFacts("50", "5", "45")
	recordSettlement(t, r, "s3", 1, third)
	third.Report = "rep-2"
	recordSettlement(t, r, "s3", 2, third)
	first := reportedFacts("50", "5", "45")
	if _, err := r.RecordSettlement("ws", "tx-1", "r4", 1, negated(first, "s3", 1)); kind(err) != "rejected" {
		t.Fatalf("a reversal of a superseded revision: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s3", 3, negated(third, "s3", 2)); kind(err) != "rejected" {
		t.Fatalf("a settlement cannot turn into a reversal: %v", err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "r1", 3, negated(third, "s3", 2)); kind(err) != "rejected" {
		t.Fatalf("a reversal keeps its target: %v", err)
	}
	asSettlement := original
	asSettlement.Report = "rep-4"
	if _, err := r.RecordSettlement("ws", "tx-1", "r1", 3, asSettlement); kind(err) != "rejected" {
		t.Fatalf("a reversal cannot turn into a settlement: %v", err)
	}
	recordSettlement(t, r, "r4", 1, negated(third, "s3", 2))
	third.Report = "rep-3"
	if _, err := r.RecordSettlement("ws", "tx-1", "s3", 3, third); kind(err) != "rejected" {
		t.Fatalf("a reversed settlement is final after several revisions: %v", err)
	}
	if again, err := r.RecordSettlement("ws", "tx-1", "r1", 1, reversal); err != nil || again.Revision != 1 {
		t.Fatalf("a repeat: %v", err)
	}
	q := settlementRegistry(t)
	short := reportedFacts("100", "110", "-10")
	recordSettlement(t, q, "s1", 1, short)
	back := negated(short, "s1", 1)
	back.State, back.Payout, back.Received = SettlementPaid, "pay-1", "10"
	if b := recordSettlement(t, q, "r1", 1, back); !unrecorded(b) || b.Disposition != "" || b.Facts.Gross != "-100" || b.Facts.Net != "10" {
		t.Fatalf("a reversal of a negative net can be paid: %+v", b)
	}
}

func TestAVoidKeepsProviderSettlementFacts(t *testing.T) {
	r := settlementRegistry(t)
	original := reportedFacts("800", "24", "776")
	recordSettlement(t, r, "s1", 1, original)
	if _, err := r.VoidTransaction("ws", "tx-1", VoidReasonWithdrawn, evidenceA, "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveVoid("ws", "tx-1", "approver-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordSettlement("ws", "tx-1", "s2", 1, original); kind(err) != "rejected" {
		t.Fatalf("a new settlement after a void: %v", err)
	}
	next := original
	next.Report = "rep-2"
	recordSettlement(t, r, "s1", 2, next)
	recordSettlement(t, r, "r1", 1, negated(next, "s1", 2))
}

func TestRemittanceIsTwoPerson(t *testing.T) {
	r := settlementRegistry(t)
	recordSettlement(t, r, "s1", 1, reportedFacts("100", "110", "-10"))
	recordSettlement(t, r, "pos", 1, reportedFacts("100", "10", "90"))
	recordSettlement(t, r, "held", 1, reportedFacts("100", "110", "-9"))
	for name, call := range map[string]func() error{
		"positive": func() error { _, err := r.Remit("ws", "tx-1", "pos", 1, evidenceA, "author-1"); return err },
		"held":     func() error { _, err := r.Remit("ws", "tx-1", "held", 1, evidenceA, "author-1"); return err },
		"approve":  func() error { _, err := r.ApproveRemit("ws", "tx-1", "s1", 1, "approver-1"); return err },
	} {
		want := "rejected"
		if name == "approve" {
			want = "not_found"
		}
		if err := call(); kind(err) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, call := range []func() error{
		func() error { _, err := r.Remit("ws", "tx-1", "s1", 1, "x", "author-1"); return err },
		func() error { _, err := r.Remit("", "tx-1", "s1", 1, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "", "s1", 1, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "tx-1", "", 1, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "tx-1", "s1", 0, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "tx-1", "s1", 1001, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "tx-1", "s1", 1, evidenceA, ""); return err },
		func() error { _, err := r.ApproveRemit("ws", "tx-1", "s1", 1, ""); return err },
	} {
		if err := call(); kind(err) != "invalid" {
			t.Errorf("invalid: %v", err)
		}
	}
	for _, call := range []func() error{
		func() error { _, err := r.Remit("ws", "tx-1", "s9", 1, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "tx-1", "s1", 2, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws", "tx-9", "s1", 1, evidenceA, "author-1"); return err },
		func() error { _, err := r.Remit("ws2", "tx-1", "s1", 1, evidenceA, "author-1"); return err },
		func() error { _, err := r.ApproveRemit("ws2", "tx-1", "s1", 1, "approver-1"); return err },
	} {
		if err := call(); kind(err) != "not_found" {
			t.Errorf("not found: %v", err)
		}
	}
	pending, err := r.Remit("ws", "tx-1", "s1", 1, evidenceA, "author-1")
	if err != nil || pending.State != RemitPending || pending.Evidence != evidenceA || pending.Revision != 1 || !pending.WrittenAt.Equal(start) {
		t.Fatalf("pending: %+v %v", pending, err)
	}
	if v, _ := r.Settlement("ws", "tx-1", "s1"); v.Disposition != DispositionOpen {
		t.Fatal("a pending remittance settles nothing")
	}
	if again, err := r.Remit("ws", "tx-1", "s1", 1, evidenceA, "author-1"); err != nil || again != pending {
		t.Fatalf("repeat: %v", err)
	}
	for _, author := range []string{"author-2", ""} {
		evidence := evidenceA
		if author == "" {
			author, evidence = "author-1", evidenceB
		}
		if _, err := r.Remit("ws", "tx-1", "s1", 1, evidence, author); kind(err) != "conflict" {
			t.Errorf("conflict %s: %v", author, err)
		}
	}
	if _, err := r.ApproveRemit("ws", "tx-1", "s1", 1, "author-1"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	done, err := r.ApproveRemit("ws", "tx-1", "s1", 1, "approver-1")
	if err != nil || done.State != RemitApproved || done.Approver != "approver-1" {
		t.Fatalf("approve: %+v %v", done, err)
	}
	if again, err := r.ApproveRemit("ws", "tx-1", "s1", 1, "approver-1"); err != nil || again != done {
		t.Fatalf("repeat approval: %v", err)
	}
	if _, err := r.ApproveRemit("ws", "tx-1", "s1", 1, "approver-2"); kind(err) != "conflict" {
		t.Fatalf("another approver: %v", err)
	}
	if v, _ := r.Settlement("ws", "tx-1", "s1"); v.Disposition != DispositionRemitted || v.Received {
		t.Fatalf("remitted: %+v", v)
	}
	newer := reportedFacts("100", "112", "-12")
	newer.Report = "rep-2"
	if _, err := r.RecordSettlement("ws", "tx-1", "s1", 2, newer); kind(err) != "rejected" {
		t.Fatalf("a remitted settlement keeps its figures: %v", err)
	}
	for name, change := range map[string]func(*SettlementFacts){
		"gross": func(f *SettlementFacts) { f.Gross, f.Fee = "101", "111" }, "fee": func(f *SettlementFacts) { f.Fee, f.Refund = "100", "10" },
		"refund": func(f *SettlementFacts) { f.Refund, f.Fee = "1", "109" }, "tax": func(f *SettlementFacts) { f.Tax, f.Fee = "1", "109" },
		"hold": func(f *SettlementFacts) { f.Hold, f.Fee = "1", "109" }, "net": func(f *SettlementFacts) { f.Net = "-11" },
	} {
		f := reportedFacts("100", "110", "-10")
		f.Report = "rep-2"
		change(&f)
		if _, err := r.RecordSettlement("ws", "tx-1", "s1", 2, f); kind(err) != "rejected" {
			t.Errorf("a remitted settlement keeps its %s: %v", name, err)
		}
	}
	kept := reportedFacts("100", "110", "-10.00")
	kept.Report = "rep-2"
	if v := recordSettlement(t, r, "s1", 2, kept); v.Disposition != DispositionRemitted {
		t.Fatalf("a figure-preserving revision stays remitted: %+v", v)
	}
	if _, err := r.Remit("ws", "tx-1", "s1", 2, evidenceB, "author-2"); kind(err) != "rejected" {
		t.Fatalf("a second remittance of one settlement: %v", err)
	}
	if v, _ := r.RecordSettlement("ws", "tx-1", "s1", 1, reportedFacts("100", "110", "-10")); v.Disposition != DispositionRemitted {
		t.Fatalf("the remitted revision keeps its disposition: %+v", v)
	}
	if _, err := r.Remit("ws", "tx-1", "s1", 1, evidenceA, "author-1"); err != nil {
		t.Fatalf("a repeat after a newer revision: %v", err)
	}
	early := settlementRegistry(t)
	recordSettlement(t, early, "s1", 1, reportedFacts("100", "110", "-10"))
	recordSettlement(t, early, "s1", 2, kept)
	early.Remit("ws", "tx-1", "s1", 2, evidenceA, "author-1")
	early.ApproveRemit("ws", "tx-1", "s1", 2, "approver-1")
	if v, _ := early.Settlement("ws", "tx-1", "s1"); v.Disposition != DispositionRemitted {
		t.Fatalf("remitted at the second revision: %+v", v)
	}
	if v, _ := early.RecordSettlement("ws", "tx-1", "s1", 1, reportedFacts("100", "110", "-10")); v.Disposition != DispositionOpen {
		t.Fatalf("an earlier revision than the remittance stays open: %+v", v)
	}
	recordSettlement(t, r, "s2", 1, reportedFacts("100", "110", "-10"))
	r.Remit("ws", "tx-1", "s2", 1, evidenceA, "author-1")
	recordSettlement(t, r, "s2", 2, newer)
	if _, err := r.ApproveRemit("ws", "tx-1", "s2", 1, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("approval of a superseded revision: %v", err)
	}
	if _, err := r.Remit("ws", "tx-1", "s2", 1, evidenceB, "author-2"); kind(err) != "conflict" {
		t.Fatalf("one remittance per revision: %v", err)
	}
	short := reportedFacts("200", "300", "-100")
	recordSettlement(t, r, "s4", 1, short)
	recordSettlement(t, r, "r4", 1, negated(short, "s4", 1))
	if _, err := r.Remit("ws", "tx-1", "s4", 1, evidenceA, "author-1"); kind(err) != "rejected" {
		t.Fatalf("a remittance of a reversed settlement: %v", err)
	}
	recordSettlement(t, r, "s5", 1, short)
	r.Remit("ws", "tx-1", "s5", 1, evidenceA, "author-1")
	recordSettlement(t, r, "r5", 1, negated(short, "s5", 1))
	if _, err := r.ApproveRemit("ws", "tx-1", "s5", 1, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("an approval after a reversal: %v", err)
	}
	if again, err := r.Remit("ws", "tx-1", "s5", 1, evidenceA, "author-1"); err != nil || again.State != RemitPending {
		t.Fatalf("a repeat of the pending remittance: %v", err)
	}
	recordSettlement(t, r, "s3", 1, reportedFacts("100", "110", "-10"))
	recordSettlement(t, r, "s3", 2, newer)
	if _, err := r.Remit("ws", "tx-1", "s3", 1, evidenceA, "author-1"); kind(err) != "rejected" {
		t.Fatalf("a remittance of a superseded revision: %v", err)
	}
}

func TestChargesIgnoreEverySettlementState(t *testing.T) {
	r := settlementRegistry(t)
	write(t, r, "tx-1", "2026-03", 1, exampleFacts())
	s := sealed(t, r, "tx-1", "2026-03", 1)
	approve(t, r, terms("pol", "1", "tx-1", "0.2", []string{KindSoftware, KindInfrastructure}, Excluded))
	before := compute(t, s, policyFor(t, r, "tx-1", "2026-03"))
	expected := reportedFacts("800", "24", "776")
	expected.State, expected.Report = SettlementExpected, ""
	recordSettlement(t, r, "s1", 1, expected)
	recordSettlement(t, r, "s1", 2, reportedFacts("800", "24", "776"))
	paid := reportedFacts("800", "24", "776")
	paid.State, paid.Payout, paid.Received = SettlementPaid, "pay-1", "776"
	recordSettlement(t, r, "s1", 3, paid)
	back := negated(paid, "s1", 3)
	back.State, back.Payout, back.Received = SettlementReported, "", ""
	recordSettlement(t, r, "r1", 1, back)
	recordSettlement(t, r, "s2", 1, reportedFacts("100", "110", "-10"))
	r.Remit("ws", "tx-1", "s2", 1, evidenceA, "author-1")
	r.ApproveRemit("ws", "tx-1", "s2", 1, "approver-1")
	after := compute(t, s, policyFor(t, r, "tx-1", "2026-03"))
	if !reflect.DeepEqual(before, after) {
		t.Fatal("P4: a settlement changed a charge")
	}
}

func TestFeeChecksUseTheSettlementMonthAndAConsistentRevision(t *testing.T) {
	r := settlementRegistry(t, WithQuanta(testQuanta(t)))
	approveFee(t, r, schedule("fee-1", "1", FeeAny, FeeAny, FeeAny, "0.03", "0.5"))
	plain := reportedFacts("800", "24", "776")
	plain.Month = ""
	recordSettlement(t, r, "s0", 1, plain)
	if _, err := r.CheckFee("ws", "tx-1", "s0"); kind(err) != "rejected" {
		t.Fatalf("a settlement without a month: %v", err)
	}
	recordSettlement(t, r, "s1", 1, reportedFacts("800", "24.5", "775.5"))
	held := reportedFacts("800", "24.5", "770")
	held.Report = "rep-2"
	recordSettlement(t, r, "s1", 2, held)
	if _, err := r.CheckFee("ws", "tx-1", "s1"); kind(err) != "rejected" {
		t.Fatalf("a held highest revision: %v", err)
	}
	recordSettlement(t, r, "s2", 1, reportedFacts("800", "24.5", "775.5"))
	reversal := negated(reportedFacts("800", "24.5", "775.5"), "s2", 1)
	recordSettlement(t, r, "r2", 1, reversal)
	c, err := r.CheckFee("ws", "tx-1", "r2")
	if err != nil || c.Expectation.Expected != "-24.5" || c.Reported != "-24.5" || len(c.Findings) != 0 || c.Expectation.Month != "2026-03" {
		t.Fatalf("a reversal's fee: %+v %v", c, err)
	}
	fine := schedule("fee-2", "1", "agr-1", FeeAny, FeeAny, "0.03", "0.005")
	if _, err := r.ProposeFee("ws", fine, "author-1"); kind(err) != "invalid" {
		t.Fatalf("a fixed fee finer than the quantum: %v", err)
	}
	fine.Currency = "CHF"
	if _, err := r.ProposeFee("ws", fine, "author-1"); err != nil {
		t.Fatalf("an unknown quantum keeps the fixed fee: %v", err)
	}
	fine.ID, fine.Currency, fine.Fixed = "fee-3", "JPY", "1.0"
	if _, err := r.ProposeFee("ws", fine, "author-1"); err != nil {
		t.Fatalf("a whole fixed fee in a whole-unit currency: %v", err)
	}
	fine.ID, fine.Fixed = "fee-4", "1.5"
	if _, err := r.ProposeFee("ws", fine, "author-1"); kind(err) != "invalid" {
		t.Fatalf("a fractional fixed fee in a whole-unit currency: %v", err)
	}
}
