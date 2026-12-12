package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func approvedChargeWorld(t *testing.T) (world, string, string) {
	t.Helper()
	f, requester, decider, digest := chargeWorld(t)
	p := chargeRequest(f, requester, "charge-one", digest)
	f.ok(t, "request", p, approvals.StatePending, "")
	f.ok(t, "decision", f.run(decider, "financial_charge.approve", "charge-one", map[string]string{"digest": field(p, "digest")}), approvals.StateApproved, "")
	record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}]
	v, err := decodeCandidate(record)
	if err != nil {
		t.Fatal(err)
	}
	meta := f.s.contracts.get(SampleWorkspace, record.use.contract)
	if meta == nil || meta.profile != record.use.profile {
		t.Fatalf("candidate contract %+v profile %s", meta, record.use.profile)
	}
	return f, record.use.contract, v.Envelope.Input.Normalized.Binding.Period
}

func nextPeriod(period string) string {
	if period == "2026-12" {
		return "2027-01"
	}
	return period[:5] + string([]byte{period[5], period[6] + 1})
}

func TestApproveItemNeedsEveryCurrentCandidateOfTheContractAndPeriodApproved(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	id := closingCycle(t, f, period, contract)
	other := closingCycle(t, f, nextPeriod(period), contract)
	complete := item(contract, closing.StageApprove)
	complete["approval"] = "charge-one"
	wantReasons(t, "an approval for another period", closingRun(f, f.as(AdminLogin), closingOpItemComplete, other, complete), reasonApprovalNotReady)
	wrong := item(contract, closing.StageApprove)
	wrong["approval"] = "charge-two"
	wantReasons(t, "an approval that does not cover the candidate", closingRun(f, f.as(AdminLogin), closingOpItemComplete, id, wrong), reasonApprovalNotReady)
	meta := f.s.contracts.get(SampleWorkspace, contract)
	saved := meta.profile
	meta.profile = "sample-profile-other"
	wantReasons(t, "a candidate under another billing profile", closingRun(f, f.as(AdminLogin), closingOpItemComplete, id, complete), reasonApprovalNotReady)
	meta.profile = saved
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	subject := store.records[[2]string{SampleWorkspace, "subject-candidate"}]
	store.records[[2]string{SampleWorkspace, "second-account-candidate"}] = subject
	store.mu.Unlock()
	wantReasons(t, "a second current candidate without approval", closingRun(f, f.as(AdminLogin), closingOpItemComplete, id, complete), reasonApprovalNotReady)
	retireCandidate(f, "second-account-candidate")
	done := closingRun(f, f.as(AdminLogin), closingOpItemComplete, id, complete)
	f.ok(t, "every current candidate approved", done, closing.ItemDone, "")
	p := closingRun(f, f.as(AdminLogin), billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	f.s.domain.Lock()
	snapshot := f.s.closing.close(SampleWorkspace, id).Customers
	f.s.domain.Unlock()
	if len(snapshot) != 1 || snapshot[0].State != closingCustomerApproved || len(snapshot[0].Candidates) != 1 || snapshot[0].Candidates[0].Candidate != "subject-candidate" ||
		snapshot[0].Candidates[0].Approval != "charge-one" || snapshot[0].Candidates[0].CandidateDigest != subject.digest || snapshot[0].Candidates[0].ApprovalDigest == "" {
		t.Fatalf("%+v", snapshot)
	}
	store.mu.Lock()
	store.records[[2]string{SampleWorkspace, "second-account-candidate"}] = subject
	store.mu.Unlock()
	f.code(t, "a new current candidate after propose", closingRun(f, f.as(Admin2Login), billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), 409, string(commands.EvidenceStale))
	wantReasons(t, "a new proposal with an unapproved candidate", closingRun(f, f.as(Admin2Login), billRunOpPropose, id, nil), reasonNotReady)
	f.ok(t, "withdraw", closingRun(f, f.as(AdminLogin), billRunOpWithdraw, id, nil), "withdrawn", "")
	wantReasons(t, "propose with an unapproved candidate", closingRun(f, f.as(AdminLogin), billRunOpPropose, id, nil), reasonNotReady)
	retireCandidate(f, "second-account-candidate")
	p = closingRun(f, f.as(AdminLogin), billRunOpPropose, id, nil)
	f.ok(t, "propose again", p, closingClosePending, "")
	f.ok(t, "approve", closingRun(f, f.as(Admin2Login), billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
}
