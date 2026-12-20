package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"reflect"
	"strings"
	"testing"
)

func TestAdjustmentDocumentBinding(t *testing.T) {
	w := explicitDocumentWorld(t)
	f, b := w.f, w.basis
	s := f.s
	retireCandidate(f, "subject-candidate")
	c, err := s.chargeProducer.candidates.financialCandidate(SampleWorkspace, b.Candidate)
	f.must(err)
	binding := c.Envelope.Input.Normalized.Binding
	closingCalendar(t, f)
	cycle := closingCycle(t, f, binding.Period, binding.Contract)
	maker, other := f.as(AdminLogin), f.as(Admin2Login)
	call := func(a actor, op string, m map[string]string) reply {
		return f.runWith(a, s.Revision(), "adjustment."+op, "draft", m)
	}
	got := call(maker, "open", map[string]string{"candidate": b.Candidate, "candidate_digest": b.CandidateDigest})
	f.ok(t, "open", got, "open", "")
	e := s.adjustments.entry(SampleWorkspace, "draft")
	if !s.pendingAdjustment(SampleWorkspace, binding.Contract, binding.Period) {
		t.Fatal("pending draft ignored")
	}
	for _, item := range [][2]string{{"fee-1", "4"}, {"once-1", "-1"}, {"discount-1", "-2"}} {
		got = call(maker, "add", map[string]string{"revision": field(got, "revision"), "entry": item[0], "line": e.view.Lines[0].Line.ID, "amount": item[1], "kind": "fixed", "reason": "contract_term", "evidence": "case"})
		f.ok(t, "add", got, "open", "")
	}
	rev := field(got, "revision")
	got = call(maker, "submit", map[string]string{"revision": rev, "digest": field(got, "digest")})
	f.ok(t, "submit", got, "submitted", "")
	subject := field(got, "subject")
	got = call(other, "release", map[string]string{"revision": rev, "subject": subject})
	f.ok(t, "release", got, "released", "")
	if s.adjustmentDocumentCurrent(b, c) {
		t.Fatal("old document still current")
	}
	invoice := portalInvoice{Currency: "USD", Total: "15"}
	if !applyStatementAdjustment(&invoice, e.proof(), e) || invoice.Total != "16" || len(invoice.Lines) != 3 || applyStatementAdjustment(&invoice, e.proof(), e) {
		t.Fatal(invoice)
	}
	if s.pendingAdjustment(SampleWorkspace, binding.Contract, binding.Period) {
		t.Fatal("released draft blocking")
	}
	b.ExpectedNet = "16"
	f.must(inputAuthorityAs(f, other, func() error {
		built, err := w.a.buildDocumentPacketLocked(SampleWorkspace, "updated", s.answer.User(), packetJSON(t, packetFromBasis(b)))
		if err == nil && !reflect.DeepEqual(built.Adjustment, e.proof()) {
			t.Fatal("missing proof")
		}
		if err == nil {
			raw, err := publicDocumentBytes(built)
			if err != nil || !strings.Contains(string(raw), `"Lines":[[`) || len(raw) > 4096 {
				t.Fatal("compact proof", err, len(raw))
			}
			built.Adjustment.Lines[0].Line = "other"
			if _, err := publicDocumentBytes(built); err == nil {
				t.Fatal("foreign line accepted")
			}
		}
		return err
	}))
	view, err := s.closing.registry.CycleOf(SampleWorkspace, cycle)
	f.must(err)
	row, _, _, err := s.billRunRow(SampleWorkspace, view, binding.Contract, s.clock())
	f.must(err)
	if len(row.Charge) != 1 || len(row.Adjusted) != 1 || !sameAmount(row.Charge[0].Amount, "15") || !sameAmount(row.Adjusted[0].Amount, "16") {
		t.Fatal(row)
	}
	retireCandidate(f, b.Candidate)
	_, err = s.adjustmentBinding(SampleWorkspace, binding.Contract, binding.Period)
	adjustmentReason(t, err, "adjustment_superseded")
	req := map[string]string{"subject": subject, "request": "retire-one"}
	got = call(maker, "retire_request", req)
	f.ok(t, "request", got, "retirement_pending", "")
	req["request_digest"] = field(got, "request_digest")
	replacement := map[string]string{"subject": subject, "request": "retire-two"}
	next := call(other, "retire_request", replacement)
	f.ok(t, "replace request", next, "retirement_pending", "")
	if r := call(other, "retire_approve", req); !strings.Contains(r.raw, string(commands.EvidenceStale)) {
		t.Fatal(r.raw)
	}
	replacement["request_digest"] = field(next, "request_digest")
	if r := call(other, "retire_approve", replacement); !strings.Contains(r.raw, string(commands.SelfApprovalDenied)) {
		t.Fatal(r.raw)
	}
	f.ok(t, "retire", call(maker, "retire_approve", replacement), "retired", "")
	if e.active() {
		t.Fatal("retired adjustment active")
	}
}

func TestAdjustmentPreparedERP(t *testing.T) {
	w := explicitDocumentWorld(t)
	w.f.s.documentERP = w.a
	c, err := w.f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, w.basis.Candidate)
	w.f.must(err)
	if w.f.s.adjustmentPrepared(SampleWorkspace, c) {
		t.Fatal("premature ERP block")
	}
	_, err = w.prepare("document-preparation")
	w.f.must(err)
	if !w.f.s.adjustmentPrepared(SampleWorkspace, c) {
		t.Fatal("live ERP owner ignored")
	}
}
