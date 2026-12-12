package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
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

func TestCurrentCandidatesAndTheLiveRuleAgreeOnMixedCases(t *testing.T) {
	f, maker, checker, fields := captureHTTPWorld(t, true)
	f.ok(t, "captured", policyMutate(f, maker, "capture", "base", fields), "captured", "")
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	base := store.records[[2]string{SampleWorkspace, "base"}]
	store.mu.Unlock()
	v, err := decodeCandidate(base)
	if err != nil || !base.use.priced {
		t.Fatal("a priced base candidate", err)
	}
	period, contract, profile := v.Envelope.Input.Normalized.Binding.Period, base.use.contract, base.use.profile
	shifted := v.Envelope
	shifted.Input.Normalized.Binding.Period = "2025-01"
	otherEnvelope, err := json.Marshal(shifted)
	if err != nil {
		t.Fatal(err)
	}
	variants := map[string]func(*chargeRecord){
		"unpriced":       func(r *chargeRecord) { r.use.priced, r.use.policy = false, "" },
		"unknown-policy": func(r *chargeRecord) { r.use.policy = "no-such-policy" },
		"retired":        func(r *chargeRecord) { r.use.snapshot = "retired-snapshot" },
		"kept-snapshot":  func(r *chargeRecord) { r.use.snapshot = "kept-snapshot" },
		"other-profile":  func(r *chargeRecord) { r.use.profile = "sample-profile-other" },
		"other-contract": func(r *chargeRecord) { r.use.contract = "sample-contract-other" },
		"other-period": func(r *chargeRecord) {
			r.envelope, r.use.from, r.use.to = otherEnvelope, "2025-01-01", "2025-01-31"
		},
	}
	store.mu.Lock()
	store.retired = func(_, snapshot string) bool { return snapshot == "retired-snapshot" }
	for name, change := range variants {
		record := base
		change(&record)
		store.records[[2]string{SampleWorkspace, name}] = record
	}
	store.mu.Unlock()
	agree := func(phase string, want ...string) {
		t.Helper()
		refs, err := f.s.currentCandidates(SampleWorkspace, contract, profile, period)
		if err != nil {
			t.Fatal(phase, err)
		}
		current := map[string]bool{}
		got := []string{}
		for _, ref := range refs {
			current[ref.id] = true
			got = append(got, ref.id)
		}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("%s: current %v, want %v", phase, got, want)
		}
		store.mu.Lock()
		ids := []string{}
		for key := range store.records {
			if key[0] == SampleWorkspace {
				ids = append(ids, key[1])
			}
		}
		store.mu.Unlock()
		for _, id := range ids {
			others := []string{}
			for _, other := range ids {
				if other != id {
					others = append(others, other)
				}
			}
			live, err := store.live(SampleWorkspace, contract, profile, base.use.from, base.use.to, others, nil, f.s.chargeProducer.pricingPolicies)
			if err != nil || live != current[id] {
				t.Errorf("%s: %s is live %v by the live rule and current %v, %v", phase, id, live, current[id], err)
			}
		}
	}
	agree("approved policy", "base", "kept-snapshot", "unknown-policy", "unpriced")
	f.ok(t, "policy revoked", policyMutate(f, checker, "revoke", fields["policy"], map[string]string{"digest": fields["policy_digest"]}), pricingpolicy.Revoked, "")
	agree("revoked policy", "unknown-policy", "unpriced")
}

func TestCandidateLiveRefusesEndedPoliciesAndPassesLookupFailures(t *testing.T) {
	until := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	use := candidateUse{priced: true, policy: "p", to: "2026-10-31"}
	lookup := func(record pricingpolicy.Record, err error) func(string, string) (pricingpolicy.Record, error) {
		return func(string, string) (pricingpolicy.Record, error) { return record, err }
	}
	failure := errors.New("unavailable")
	ended := use
	ended.to = "2026-11-01"
	for name, c := range map[string]struct {
		use    candidateUse
		policy func(string, string) (pricingpolicy.Record, error)
		live   bool
		err    error
	}{
		"before the end":     {use, lookup(pricingpolicy.Record{State: pricingpolicy.Superseded, Until: until}, nil), true, nil},
		"at the end":         {ended, lookup(pricingpolicy.Record{State: pricingpolicy.Superseded, Until: until}, nil), false, nil},
		"revoked":            {use, lookup(pricingpolicy.Record{State: pricingpolicy.Revoked}, nil), false, nil},
		"approved, open end": {ended, lookup(pricingpolicy.Record{State: pricingpolicy.Approved}, nil), true, nil},
		"not found":          {use, lookup(pricingpolicy.Record{}, pricingpolicy.ErrNotFound), true, nil},
		"lookup failure":     {use, lookup(pricingpolicy.Record{}, failure), false, failure},
	} {
		live, err := candidateLive(SampleWorkspace, c.use, nil, c.policy)
		if live != c.live || !errors.Is(err, c.err) || (c.err == nil) != (err == nil) {
			t.Errorf("%s: %v %v", name, live, err)
		}
	}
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
