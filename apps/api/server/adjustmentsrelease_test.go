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
	got = call(maker, "add", map[string]string{"revision": field(got, "revision"), "entry": "first", "line": e.view.Lines[0].Line.ID, "amount": "1", "kind": "fixed", "reason": "goodwill", "evidence": "case"})
	f.ok(t, "add", got, "open", "")
	rev := field(got, "revision")
	got = call(maker, "submit", map[string]string{"revision": rev, "digest": field(got, "digest")})
	f.ok(t, "submit", got, "submitted", "")
	subject := field(got, "subject")
	got = call(other, "release", map[string]string{"revision": rev, "subject": subject})
	f.ok(t, "release", got, "released", "")
	if s.adjustmentDocumentCurrent(b, c) {
		t.Fatal("old document still current")
	}
	b.ExpectedNet = "16"
	f.must(inputAuthorityAs(f, other, func() error {
		built, err := w.a.buildDocumentPacketLocked(SampleWorkspace, "updated", s.answer.User(), packetJSON(t, packetFromBasis(b)))
		if err == nil && !reflect.DeepEqual(built.Adjustment, e.proof()) {
			t.Fatal("missing proof")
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
