package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const freshContract = "new-contract"

func startFields(contract string, change map[string]string) map[string]string {
	fields := map[string]string{"contract": contract, "name": "New managed cloud", "profile": "sample-profile-north", "from": "2026-12-01", "continuation": "fixed_term",
		"term_end": "2027-06-01"}
	for name, value := range change {
		if value == "" {
			delete(fields, name)
			continue
		}
		fields[name] = value
	}
	return fields
}

func (f world) proposeStart(a actor, contract string, change map[string]string) reply {
	f.t.Helper()
	return f.run(a, "contract.start_propose", contractsTarget, startFields(contract, change))
}

func (f world) decideStart(a actor, command, contract, digest string) reply {
	f.t.Helper()
	return f.run(a, "contract.start_"+command, contractsTarget, map[string]string{"contract": contract, "digest": digest})
}

func (f world) freshTerms(root, second actor, contract string) {
	f.t.Helper()
	digest := ok(f.t, "terms of "+contract, f.proposeTerms(root, contractsTarget, contract, nil))["digest"].(string)
	ok(f.t, "approve the terms of "+contract, f.decideTerms(second, "approve", contractsTarget, contract, digest))
}

func (f world) contractProposals(a actor, id string) reply {
	f.t.Helper()
	return f.contractsRead(a, "/"+id+"/proposals")
}

func TestAContractIsStartedOnlyThroughAnotherEntitledAdministrator(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	f.freshTerms(root, second, freshContract)
	proposed := ok(t, "propose", f.proposeStart(root, freshContract, map[string]string{"grace_days": "30", "billing_cycle": "quarterly"}))
	if proposed["state"] != proposalProposed || proposed["revision"] != "1" || proposed["from"] != "2026-12-01" || proposed["term_end"] != "2027-06-01" ||
		proposed["eligibility_gained"] != "3" || proposed["eligibility_lost"] != "0" || proposed["proposer"] != SampleAdmin {
		t.Fatalf("proposal %v", proposed)
	}
	digest := proposed["digest"].(string)
	page := f.contractProposals(root, freshContract)
	rows := proposalsOf(page)
	if page.status != http.StatusOK || page.body["lifecycle"] != false || len(rows) != 1 || rows[0]["kind"] != proposalStart || rows[0]["viewer_may_approve"] != false {
		t.Fatalf("proposer's view %s", page.raw)
	}
	start := rows[0]["start"].(map[string]any)
	policy := start["policy"].(map[string]any)
	if start["name"] != "New managed cloud" || start["continuation"] != fixedTerm || start["term_end"] != "2027-06-01" || policy["grace_days"] != 30.0 ||
		policy["billing_cycle"] != "quarterly" || policy["suspended"] != "skip_suspended" || policy["from"] != nil {
		t.Errorf("start row %v", start)
	}
	want := "cloud-usage:true:eligible_pending_approval:gained managed-service:true:eligible_pending_approval:gained backup:true:eligible_pending_approval:gained"
	if got := componentChanges(rows[0]); got != want {
		t.Errorf("eligibility of the bound revision\n%s\nwant\n%s", got, want)
	}
	if rows := proposalsOf(f.contractProposals(second, freshContract)); rows[0]["viewer_may_approve"] != true {
		t.Errorf("approver's view %v", rows)
	}
	f.code(t, "the proposer approves", f.decideStart(root, "approve", freshContract, digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", f.decideStart(second, "approve", freshContract, strings.Repeat("0", 64)), http.StatusConflict, string(commands.ApprovalStale))
	f.code(t, "an administrator without the right", f.decideStart(third, "approve", freshContract, digest), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "a withdrawal by another member", f.decideStart(second, "withdraw", freshContract, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "a second start proposal", f.proposeStart(root, freshContract, nil), http.StatusConflict, string(commands.RevisionConflict))
	if f.s.contracts.get(SampleWorkspace, freshContract) != nil {
		t.Fatal("a refused approval started the contract")
	}
	approved := ok(t, "approve", f.decideStart(second, "approve", freshContract, digest))
	if approved["state"] != proposalApproved || approved["sequence"] != "1" || approved["proposer"] != SampleAdmin {
		t.Fatalf("approval %v", approved)
	}
	detail := f.contract(root, freshContract, "?from=2027-06-01")
	row := detail.body["contract"].(map[string]any)
	if detail.status != http.StatusOK || row["start"] != "2026-12-01" || row["state"] != "not_started" || row["name"] != "New managed cloud" ||
		len(proposalsOf(detail)) != 0 || bindingOfDetail(detail) != "bound " {
		t.Fatalf("after approval %s", detail.raw)
	}
	if segments := detail.body["segments"].([]any); segments[0].(map[string]any)["state"] != "lapsed" {
		t.Errorf("a fixed term without an extension is not lapsed after its end: %v", segments)
	}
	policies, err := f.s.lifecycles.Policies(SampleWorkspace, freshContract, 1)
	if err != nil || len(policies) != 1 || policies[0].GraceDays != 30 || policies[0].Cycle != "quarterly" || f.s.contracts.get(SampleWorkspace, freshContract).cycle != "quarterly" {
		t.Errorf("first policy %+v %v", policies, err)
	}
	f.code(t, "approve again", f.decideStart(second, "approve", freshContract, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "start a held contract", f.proposeStart(root, freshContract, nil), http.StatusConflict, string(commands.RevisionConflict))
	f.code(t, "start a seeded contract", f.proposeStart(root, "sample-contract-05", nil), http.StatusConflict, string(commands.RevisionConflict))
	if got := len(f.contractsRead(root, "").body["contracts"].([]any)); got != 6 {
		t.Errorf("list %d", got)
	}
}

func TestStartProposalRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	f.addProfile(organizations.BillingProfile{ID: "profile-south", IssuerID: "sample-le-seller", BuyerID: "sample-le-south", PayerID: "sample-le-south",
		Path: organizations.ExternalInvoice})
	cases := []struct {
		name   string
		id     string
		change map[string]string
		field  string
		status int
		code   string
	}{
		{"the reserved identifier", contractsTarget, nil, "contract", 0, ""},
		{"an empty name", freshContract, map[string]string{"name": ""}, "", 0, ""},
		{"a name over 120 bytes", freshContract, map[string]string{"name": strings.Repeat("n", 121)}, "name", 0, ""},
		{"a name with a control character", freshContract, map[string]string{"name": "a\tb"}, "name", 0, ""},
		{"a start before today", freshContract, map[string]string{"from": "2026-11-15"}, "from", 0, ""},
		{"a start beyond the horizon", freshContract, map[string]string{"from": "2036-11-24", "continuation": untilEnded, "term_end": ""}, "from", 0, ""},
		{"a malformed start", freshContract, map[string]string{"from": "2026-12-1"}, "from", 0, ""},
		{"a term end until ended", freshContract, map[string]string{"continuation": untilEnded}, "term_end", 0, ""},
		{"a fixed term without an end", freshContract, map[string]string{"term_end": ""}, "term_end", 0, ""},
		{"a term end on the start", freshContract, map[string]string{"term_end": "2026-12-01"}, "term_end", 0, ""},
		{"a term end beyond the horizon", freshContract, map[string]string{"term_end": "2036-11-24"}, "term_end", 0, ""},
		{"a grace over 366 days", freshContract, map[string]string{"grace_days": "367"}, "grace_days", 0, ""},
		{"a negative grace", freshContract, map[string]string{"grace_days": "-1"}, "grace_days", 0, ""},
		{"an unknown cycle", freshContract, map[string]string{"billing_cycle": "yearly"}, "", 0, ""},
		{"a contract without terms", "never-contract", nil, "", http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed)},
		{"an unknown profile", freshContract, map[string]string{"profile": "nothing"}, "", http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed)},
		{"a profile of another buyer", freshContract, map[string]string{"profile": "profile-south"}, "", http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed)},
		{"a held contract", "sample-contract-01", nil, "", http.StatusConflict, string(commands.RevisionConflict)},
	}
	for _, c := range cases {
		status, code := c.status, c.code
		if status == 0 {
			status, code = http.StatusUnprocessableEntity, string(commands.InvalidRequest)
		}
		got := f.proposeStart(root, c.id, c.change)
		f.code(t, c.name, got, status, code)
		if c.field != "" && fmt.Sprint(got.body["fields"]) != "["+c.field+"]" {
			t.Errorf("%s names %v", c.name, got.body["fields"])
		}
	}
	f.code(t, "a contract target", f.run(root, "contract.start_propose", "sample-contract-01", startFields(freshContract, nil)), http.StatusForbidden,
		string(commands.PermissionDenied))
	if len(f.s.contracts.pendingProposals(SampleWorkspace)) != 0 {
		t.Fatal("a refused start proposal was stored")
	}
	ok(t, "the horizon day", f.proposeStart(root, freshContract, map[string]string{"from": "2036-11-22", "term_end": "2036-11-23"}))
}

func TestStartApprovalRechecksTheInputsLive(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(f world, root, second actor)
		status int
		code   string
	}{
		{"the profile suspended", func(f world, _, _ actor) { f.setProfileState("sample-profile-north", organizations.Suspended) }, http.StatusUnprocessableEntity,
			string(commands.PrerequisiteFailed)},
		{"a later revision approved", func(f world, root, second actor) { f.freshTerms(root, second, freshContract) }, http.StatusConflict, string(commands.ApprovalStale)},
		{"the start day passed", func(f world, _, _ actor) { f.advance(16 * 24 * time.Hour) }, http.StatusUnprocessableEntity, string(commands.InvalidStage)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t, SeedSample).ready()
			root, second := f.as(AdminLogin), f.as(Admin2Login)
			f.freshTerms(root, second, freshContract)
			digest := ok(t, "propose", f.proposeStart(root, freshContract, nil))["digest"].(string)
			c.change(f, root, second)
			second = f.as(Admin2Login)
			f.code(t, c.name, f.decideStart(second, "approve", freshContract, digest), c.status, c.code)
			if f.s.contractHeld(SampleWorkspace, freshContract) || f.s.contracts.pending(SampleWorkspace, freshContract, proposalStart) == nil {
				t.Fatal("a refused approval started the contract or closed the proposal")
			}
		})
	}
}

func TestStartWithdrawalAndLostRight(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	digest := ok(t, "propose", f.proposeStart(root, freshContract, nil))["digest"].(string)
	f.code(t, "withdraw with another digest", f.decideStart(root, "withdraw", freshContract, "x"), http.StatusConflict, string(commands.RevisionConflict))
	ok(t, "withdraw", f.decideStart(root, "withdraw", freshContract, digest))
	digest = ok(t, "propose again", f.proposeStart(root, freshContract, map[string]string{"continuation": untilEnded, "term_end": ""}))["digest"].(string)
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.OperateContractLifecycle)+"-"+SampleAdmin, 1))
	closed := ok(t, "the approval closes", f.decideStart(second, "approve", freshContract, digest))
	if closed["state"] != proposalClosed || closed["reason"] != requesterLostRight || f.s.contractHeld(SampleWorkspace, freshContract) {
		t.Fatalf("closing %v", closed)
	}
	f.must(f.s.Close())
	g := setupWith(t, func(c *Config) { c.Data = dir })
	list := g.s.contracts.proposals[planKey(SampleWorkspace, freshContract)]
	states := []string{}
	for _, p := range list {
		states = append(states, p.kind+":"+p.state)
	}
	if strings.Join(states, " ") != "terms:approved start:withdrawn start:closed" {
		t.Errorf("after restart %v", states)
	}
	g.must(g.s.Close())
}

func TestStartCommandsRefuseAnAPIClientAndANonHuman(t *testing.T) {
	f := setup(t, SeedSample).ready()
	for _, kind := range []string{startPropose, startApprove, startWithdraw} {
		h := startCommand{s: f.s, kind: kind}
		fields := startFields(freshContract, nil)
		for name, ctx := range map[string]commands.Context{
			"an API client":          {Workspace: SampleWorkspace, User: SampleAdmin, Client: "api-client-1", Target: contractsTarget, Fields: fields},
			"a non-human answer":     {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Target: contractsTarget, Fields: fields},
			"a rationale too long":   {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Rationale: strings.Repeat("r", maxRationale+1)},
			"a control in rationale": {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Rationale: "a\u0007b"},
		} {
			f.s.domain.Lock()
			_, err := h.Apply(ctx)
			f.s.domain.Unlock()
			failure, isFailure := err.(*commands.Failure)
			want := commands.PermissionDenied
			if strings.Contains(name, "rationale") {
				want = commands.InvalidRequest
			}
			if !isFailure || failure.Code != want {
				t.Errorf("%s %s: %v", kind, name, err)
			}
		}
	}
	if len(f.s.contracts.proposals) != 0 {
		t.Error("a refused call stored a proposal")
	}
}

func TestStartProposalLimits(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractProposals = 3
	f := setupWith(t, func(c *Config) { c.Access = access })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	f.code(t, "approved terms leave no room for a start and its decision", f.proposeStart(root, freshContract, nil), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	f.s.cfg.Access.ContractProposals = 4
	digest := ok(t, "propose", f.proposeStart(root, freshContract, nil))["digest"].(string)
	ok(t, "a decision always has room", f.decideStart(second, "approve", freshContract, digest))
}

func TestAContractWithOnlyTermsCountsAgainstTheContractLimit(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractContracts = 6
	f := setupWith(t, func(c *Config) { c.Access = access })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.freshTerms(root, second, freshContract)
	f.code(t, "another contract's terms over the limit", f.proposeTerms(root, contractsTarget, "other-contract", nil), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	digest := ok(t, "the start of a contract with terms needs no new slot", f.proposeStart(root, freshContract, nil))["digest"].(string)
	ok(t, "approve", f.decideStart(second, "approve", freshContract, digest))
	if n := f.s.contracts.contractIDs(SampleWorkspace); n != 6 {
		t.Errorf("contracts %d", n)
	}
}
