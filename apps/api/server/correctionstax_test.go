package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/corrections"
	"strings"
	"testing"
)

func mixedCreditDoc(id string, net, tax int64) correctionDoc {
	d := correctionTestDoc(id, "candidate-"+id, net, tax, 11000, 1100)
	d.TaxBasis = &creditBasis{Rule: creditRule, Approval: strings.Repeat("b", 64), Profile: strings.Repeat("c", 64), Components: []creditComponent{
		{creditFacts{"a", "2026-10-01", "test", "taxable", "inclusive"}, 0, 1},
		{creditFacts{"b", "2026-10-02", "test", "taxable", "exclusive"}, 2, 3},
	}}
	return d
}

func taxCreditRequest(id string, d correctionDoc) correctionRecord {
	return correctionRecord{Op: recordCorrectionRequest, Actor: "requester-1", ID: id, Reason: corrections.ReasonPriceError, Kind: correctionKindCredit, Original: &d, Evidence: "case-" + id, Lines: []correctionLineRecord{line(0, "10"), line(1, "1")}}
}

func TestCorrectionTaxContinuity(t *testing.T) {
	b := newCorrectionTestBed(t)
	o := mixedCreditDoc("original", 10000, 1000)
	run := func(r correctionRecord, ok bool) {
		t.Helper()
		if _, err := b.run(r); (err == nil) != ok {
			t.Fatal(r.ID, err)
		}
	}
	approve := func(id string) {
		t.Helper()
		if _, err := b.approve(id); err != nil {
			t.Fatal(id, err)
		}
	}
	run(taxCreditRequest("first", o), true)
	approve("first")
	sp := b.reopen().space(SampleWorkspace)
	st := sp.docs[o.Draft]
	if st.remaining(0).Int64() != 9000 || st.remaining(1).Int64() != 900 || st.effective().Int64() != 22000 {
		t.Fatal("incorrect remaining balance")
	}
	bad := taxCreditRequest("bad", o)
	bad.Lines = []correctionLineRecord{line(1, "10")}
	run(bad, false)
	bad.Lines = []correctionLineRecord{line(0, "1"), line(1, "1")}
	run(bad, false)
	r := mixedCreditDoc("replacement", 9000, 900)
	re := taxCreditRequest("replace", o)
	re.Kind, re.Lines, re.Replacement, re.Reversal = correctionKindReissue, nil, &r, st.creditReversal()
	larger := mixedCreditDoc("larger", 9000, 901)
	re.Replacement = &larger
	run(re, false)
	re.Replacement = &r
	run(re, true)
	run(taxCreditRequest("compete", r), false)
	approve("replace")
	run(taxCreditRequest("old", o), false)
	dup := taxCreditRequest("dup", r)
	dup.Evidence = "case-first"
	run(dup, false)
	run(taxCreditRequest("second", r), true)
	approve("second")
	last := taxCreditRequest("last", r)
	last.Lines = []correctionLineRecord{line(0, "80"), line(1, "8"), line(2, "110"), line(3, "11")}
	run(last, true)
	approve("last")
	sp = b.reopen().space(SampleWorkspace)
	if sp.docs[o.Draft].replacedIn != "replace" || sp.docs[r.Draft].root != o.Draft || sp.docs[r.Draft].effective().Sign() != 0 || sp.entries["replace"].credit.Total != "220" || sp.entries["first"].request.Evidence != "case-first" {
		t.Fatal("lost credit history")
	}
	run(taxCreditRequest("extra", r), false)
}

func TestCorrectionTaxRace(t *testing.T) {
	f, fake := correctionHandlerWorld(t)
	d := fake.add(mixedCreditDoc("race", 10000, 1000))
	result := make(chan error, 2)
	admin := f.as(AdminLogin)
	for _, id := range []string{"one", "two"} {
		go func() {
			fields := correctionCreditFields(d.Draft, d.DraftDigest, `[{"line":0,"amount":"90"},{"line":1,"amount":"9"}]`)
			fields["evidence"] = id
			result <- inputAuthorityAs(f, admin, func() error {
				_, err := (correctionHandler{s: f.s, kind: recordCorrectionRequest}).Apply(correctionContext(SampleAdmin, id, fields))
				return err
			})
		}()
	}
	a, b := <-result, <-result
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
}

func TestCorrectionTaxERPProof(t *testing.T) {
	f, fake := correctionHandlerWorld(t)
	o := mixedCreditDoc("erp", 10000, 1000)
	o.TaxBasis.External, o.TaxBasis.Acceptance = "sale", "accepted"
	fake.add(o)
	host := f.s.corrections
	request := func(id string) (*correctionEntry, error) {
		fields := correctionCreditFields(o.Draft, o.DraftDigest, `[{"line":0,"amount":"10"},{"line":1,"amount":"1"}]`)
		fields["evidence"] = id
		rec := correctionRecord{V: 1, Workspace: SampleWorkspace, Op: recordCorrectionRequest, Actor: "requester", ID: id}
		e, _, err := (correctionHandler{s: f.s}).request(correctionContext(rec.Actor, id, fields), &rec)
		return e, err
	}
	if _, err := request("missing"); err == nil {
		t.Fatal("no lookup")
	}
	lookup := func(ws, external, evidence, digest string) (creditProof, error) {
		if ws != SampleWorkspace || external != "sale" || evidence == "" || !validPlanHash(digest) {
			t.Fatal("unbound proof")
		}
		return creditProof{"erp-credit", digest}, nil
	}
	host.lookupCredit = lookup
	e, err := request("first")
	f.must(err)
	rec := correctionRecord{Workspace: SampleWorkspace, Op: recordCorrectionApprove, Actor: "approver", ID: "first"}
	approve := func() error {
		_, _, err := (correctionHandler{s: f.s}).approve(correctionContext(rec.Actor, rec.ID, map[string]string{"digest": e.digest}), &rec)
		return err
	}
	host.lookupCredit = nil
	if approve() == nil {
		t.Fatal("missing approval proof")
	}
	host.lookupCredit = lookup
	f.must(approve())
	if _, err := request("again"); err == nil {
		t.Fatal("reused ERP proof")
	}
}

func TestCorrectionTaxCaseBoundary(t *testing.T) {
	for _, legacyFirst := range []bool{true, false} {
		b := newCorrectionTestBed(t)
		old := correctionTestDoc("legacy", "legacy", 10000, 1000)
		tagged := mixedCreditDoc("mixed", 10000, 1000)
		first, second := old, tagged
		if !legacyFirst {
			first, second = second, first
		}
		r := taxCreditRequest("one", first)
		if _, err := b.run(r); err != nil {
			t.Fatal(err)
		}
		next := taxCreditRequest("two", second)
		next.Evidence = r.Evidence
		if _, err := b.run(next); err == nil {
			t.Fatal("reused case")
		}
		if _, err := b.run(correctionRecord{Op: recordCorrectionWithdraw, Actor: r.Actor, ID: r.ID}); err != nil {
			t.Fatal(err)
		}
		b.reopen()
		if _, err := b.run(next); err != nil {
			t.Fatal(err)
		}
	}
	d := mixedCreditDoc("missing", 10000, 1000)
	d.TaxBasis.Components[0].Facts.Jurisdiction = ""
	if validCreditBasis(d) {
		t.Fatal("missing jurisdiction")
	}
}

func TestCorrectionTaxCumulativeHalfUp(t *testing.T) {
	b := newCorrectionTestBed(t)
	d := mixedCreditDoc("small", 3, 1)
	for i, lines := range [][]correctionLineRecord{{line(0, "0.01")}, {line(1, "0.01")}, {line(0, "0.02")}} {
		id := []string{"one", "two", "three"}[i]
		r := taxCreditRequest(id, d)
		r.Lines = lines
		if _, err := b.run(r); err != nil {
			t.Fatal(id, err)
		}
		if _, err := b.approve(id); err != nil {
			t.Fatal(id, err)
		}
	}
}
