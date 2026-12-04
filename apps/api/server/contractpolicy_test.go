package server

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func (f world) proposeContractPolicy(a actor, contract string, change map[string]string) reply {
	f.t.Helper()
	base := map[string]string{"from": "2027-01-01", "day_basis": "actual_days", "suspended": "bill_suspended", "remainder": "no_refund", "grace_days": "30",
		"billing_cycle": "quarterly"}
	return f.run(a, "contract.policy_propose", contract, amendFields(contract, base, change))
}

func (f world) captured(contract, id, to string) {
	f.t.Helper()
	p := f.s.chargeProducer
	value := candidateCaptureBinding{Binding: normalizedBinding{ID: id, Contract: contract, To: to}}
	value.Scope.Workspace = SampleWorkspace
	body, err := json.Marshal(value)
	f.must(err)
	if p.captureBindings == nil {
		p.captureBindings = map[[2]string][]byte{}
	}
	p.captureBindings[[2]string{SampleWorkspace, id}] = body
}

func TestAPolicyVersionIsWrittenOnlyThroughAnotherEntitledAdministrator(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	proposed := ok(t, "propose", f.proposeContractPolicy(root, "sample-contract-01", nil))
	if proposed["state"] != proposalProposed || proposed["from"] != "2027-01-01" || proposed["billing_cycle"] != "quarterly" || proposed["grace_days"] != "30" ||
		proposed["suspended"] != "bill_suspended" || proposed["proposer"] != SampleAdmin {
		t.Fatalf("proposal %v", proposed)
	}
	digest := proposed["digest"].(string)
	read := proposalsOf(f.contractProposals(second, "sample-contract-01"))
	if len(read) != 1 || read[0]["kind"] != proposalPolicy || read[0]["viewer_may_approve"] != true {
		t.Fatalf("proposals %v", read)
	}
	if p := read[0]["policy"].(map[string]any); fmt.Sprint(p["contract_sequence"]) != "1" || p["policy"].(map[string]any)["from"] != "2027-01-01" {
		t.Errorf("policy row %v", p)
	}
	f.code(t, "self approval", f.decideAmend(root, policyApprove, "sample-contract-01", digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", f.decideAmend(second, policyApprove, "sample-contract-01", "x"), http.StatusConflict, string(commands.ApprovalStale))
	approved := ok(t, "approve", f.decideAmend(second, policyApprove, "sample-contract-01", digest))
	if approved["state"] != proposalApproved || approved["sequence"] != "2" {
		t.Fatalf("approval %v", approved)
	}
	policies, err := f.s.lifecycles.Policies(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	if len(policies) != 2 || policies[1].From != contractDay(2027, 1, 1) || policies[1].Cycle != contracts.Quarterly || policies[1].GraceDays != 30 {
		t.Fatalf("policies %+v", policies)
	}
	if row := contractRowOf(t, f.contractsRead(root, "?on=2027-02-15"), "sample-contract-01"); row["cycle"] != "quarterly" {
		t.Errorf("cycle in force in February %v", row)
	}
	if row := contractRowOf(t, f.contractsRead(root, ""), "sample-contract-01"); row["cycle"] != "monthly" {
		t.Errorf("cycle in force today %v", row)
	}
	f.code(t, "monthly from a month inside the quarter", f.proposeContractPolicy(root, "sample-contract-01", map[string]string{"from": "2027-02-01", "billing_cycle": "monthly"}),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	ok(t, "monthly again from a quarter start", f.proposeContractPolicy(root, "sample-contract-01", map[string]string{"from": "2027-04-01", "billing_cycle": "monthly"}))
}

func TestPolicyProposalRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	invalid, stage, missing := string(commands.InvalidRequest), string(commands.InvalidStage), string(commands.PrerequisiteFailed)
	cases := []struct {
		name, contract string
		change         map[string]string
		code, field    string
	}{
		{"not a period start", "sample-contract-01", map[string]string{"from": "2027-01-02"}, invalid, "from"},
		{"not a quarter start", "sample-contract-01", map[string]string{"from": "2026-12-01"}, invalid, "from"},
		{"before today", "sample-contract-01", map[string]string{"from": "2026-11-01", "billing_cycle": "monthly"}, invalid, "from"},
		{"after the horizon", "sample-contract-01", map[string]string{"from": "2037-01-01"}, invalid, "from"},
		{"a grace beyond its range", "sample-contract-01", map[string]string{"grace_days": "367"}, invalid, "grace_days"},
		{"an ended contract", "sample-contract-03", nil, stage, ""},
		{"a settled contract", "sample-contract-04", nil, stage, ""},
	}
	for _, c := range cases {
		got := f.proposeContractPolicy(root, c.contract, c.change)
		f.code(t, c.name, got, http.StatusUnprocessableEntity, c.code)
		if fields, _ := got.body["fields"].([]any); c.field != "" && (len(fields) != 1 || fields[0] != c.field) {
			t.Errorf("%s: fields %v", c.name, got.raw)
		}
	}
	ok(t, "a future end", f.run(root, "contract.end", "sample-contract-02", map[string]string{"from": "2027-02-01"}))
	f.code(t, "on or after the end", f.proposeContractPolicy(root, "sample-contract-02", map[string]string{"from": "2027-04-01"}), http.StatusUnprocessableEntity, stage)
	ok(t, "before the end", f.proposeContractPolicy(root, "sample-contract-02", nil))
	f.captured("sample-contract-01", "cap-1", "2027-01-31")
	f.captured("sample-contract-02", "cap-2", "2027-06-30")
	f.code(t, "a captured period", f.proposeContractPolicy(root, "sample-contract-01", nil), http.StatusUnprocessableEntity, stage)
	f.code(t, "the last captured day", f.proposeContractPolicy(root, "sample-contract-01", map[string]string{"from": "2027-01-31", "billing_cycle": "monthly"}),
		http.StatusUnprocessableEntity, invalid)
	ok(t, "after the captured period", f.proposeContractPolicy(root, "sample-contract-01", map[string]string{"from": "2027-02-01", "billing_cycle": "monthly"}))
	f.s.chargeProducer.captureBindings[[2]string{SampleWorkspace, "cap-bad"}] = []byte("{")
	f.code(t, "an unreadable capture", f.proposeContractPolicy(second, "sample-contract-05", map[string]string{"from": "2027-04-01"}), http.StatusServiceUnavailable,
		string(commands.DependencyUnavailable))
	delete(f.s.chargeProducer.captureBindings, [2]string{SampleWorkspace, "cap-bad"})
	f.setProfileState("sample-profile-north-cb", organizations.Suspended)
	f.code(t, "a broken binding", f.proposeContractPolicy(root, "sample-contract-05", map[string]string{"from": "2027-04-01"}), http.StatusUnprocessableEntity, missing)
	f.setProfileState("sample-profile-north-cb", organizations.Active)
	f.startFresh(root, second, map[string]string{"from": "2026-12-01"})
	ok(t, "void", f.run(root, "contract.void", freshContract, map[string]string{}))
	f.code(t, "a voided contract", f.proposeContractPolicy(root, freshContract, nil), http.StatusUnprocessableEntity, stage)
	f.advance(15 * 24 * time.Hour)
	root = f.as(AdminLogin)
	f.code(t, "today itself", f.proposeContractPolicy(root, "sample-contract-05", map[string]string{"from": "2026-12-01", "billing_cycle": "monthly"}),
		http.StatusUnprocessableEntity, invalid)
}

func TestAPolicyApprovalRechecksTheContractLive(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	digest := ok(t, "propose", f.proposeContractPolicy(root, "sample-contract-01", nil))["digest"].(string)
	f.code(t, "a second policy", f.proposeContractPolicy(second, "sample-contract-01", map[string]string{"from": "2027-04-01"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	f.captured("sample-contract-01", "cap-1", "2027-01-05")
	f.code(t, "a period captured since", f.decideAmend(second, policyApprove, "sample-contract-01", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	delete(f.s.chargeProducer.captureBindings, [2]string{SampleWorkspace, "cap-1"})
	f.setProfileState("sample-profile-north", organizations.Suspended)
	f.code(t, "a binding broken since", f.decideAmend(second, policyApprove, "sample-contract-01", digest), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	f.setProfileState("sample-profile-north", organizations.Active)
	ok(t, "suspend", f.run(second, "contract.suspend", "sample-contract-01", map[string]string{"from": "2027-03-01"}))
	f.code(t, "a moved contract", f.decideAmend(second, policyApprove, "sample-contract-01", digest), http.StatusConflict, string(commands.ApprovalStale))
	ok(t, "withdraw", f.decideAmend(root, policyWithdraw, "sample-contract-01", digest))
	digest = ok(t, "propose for next month", f.proposeContractPolicy(root, "sample-contract-01", map[string]string{"from": "2026-12-01", "billing_cycle": "monthly"}))["digest"].(string)
	f.advance(15 * 24 * time.Hour)
	root, second = f.as(AdminLogin), f.as(Admin2Login)
	f.code(t, "the day has come", f.decideAmend(second, policyApprove, "sample-contract-01", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	ok(t, "withdraw the late one", f.decideAmend(root, policyWithdraw, "sample-contract-01", digest))
	digest = ok(t, "propose again", f.proposeContractPolicy(root, "sample-contract-01", nil))["digest"].(string)
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.OperateContractLifecycle)+"-"+SampleAdmin, 1))
	closed := ok(t, "a proposer without the right", f.decideAmend(second, policyApprove, "sample-contract-01", digest))
	if closed["state"] != proposalClosed || closed["reason"] != requesterLostRight {
		t.Fatalf("closing %v", closed)
	}
	if policies, _ := f.s.lifecycles.Policies(SampleWorkspace, "sample-contract-01", 2); len(policies) != 1 {
		t.Errorf("a refused or closed policy was written %+v", policies)
	}
}

func TestThePolicyGuardTreatsACaptureEndAsExclusiveProperty(t *testing.T) {
	f := setup(t, SeedSample).ready()
	m := f.s.contracts.get(SampleWorkspace, "sample-contract-01")
	v, err := f.s.contractRead(SampleWorkspace, m.id, contractToday(f.s.clock()))
	f.must(err)
	rng := rand.New(rand.NewSource(1797))
	accepted, refused := 0, 0
	for draw := 0; draw < 400; draw++ {
		from := contractDay(2027, 1+rng.Intn(4), 1)
		to := mustAdd(from, rng.Intn(121)-60)
		switch draw {
		case 0:
			to = from
		case 1:
			to = mustAdd(from, 1)
		case 2:
			to = mustAdd(from, -1)
		}
		f.s.chargeProducer.captureBindings = nil
		f.captured(m.id, "cap-guard", to.String())
		policy := *defaultContractPolicy()
		policy.From = from
		got := f.s.policyChecks(m, v, policy)
		if want := !from.Before(to); (got == nil) != want {
			t.Fatalf("draw %d: a policy from %s against a capture ending before %s answered %v", draw, from, to, got)
		}
		if got == nil {
			accepted++
		} else {
			refused++
		}
	}
	if accepted < 100 || refused < 100 {
		t.Fatalf("vacuous: %d accepted, %d refused", accepted, refused)
	}
}
