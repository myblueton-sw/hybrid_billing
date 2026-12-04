package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const resaleWithBackup = "cloud-usage,provider_charge,sample-le-seller,true;managed-service,seller_service,,true;backup,provider_charge,sample-le-seller,true"

func termsFields(contract string, change map[string]string) map[string]string {
	fields := map[string]string{"contract": contract, "provider_ref": "sample-provider-" + contract[len(contract)-2:], "customer": "sample-le-north",
		"seller": "sample-le-seller", "path": "resale", "components": resaleWithBackup}
	for name, value := range change {
		if value == "" {
			delete(fields, name)
			continue
		}
		fields[name] = value
	}
	return fields
}

func (f world) proposeTerms(a actor, target, contract string, change map[string]string) reply {
	f.t.Helper()
	return f.run(a, "contract.terms_propose", target, termsFields(contract, change))
}

func (f world) decideTerms(a actor, command, target, contract, digest string) reply {
	f.t.Helper()
	return f.run(a, "contract.terms_"+command, target, map[string]string{"contract": contract, "digest": digest})
}

func proposalsOf(detail reply) []map[string]any {
	out := []map[string]any{}
	for _, row := range detail.body["proposals"].([]any) {
		out = append(out, row.(map[string]any))
	}
	return out
}

func componentChanges(row map[string]any) string {
	parts := []string{}
	for _, c := range row["terms"].(map[string]any)["components"].([]any) {
		line := c.(map[string]any)
		parts = append(parts, fmt.Sprintf("%v:%v:%v:%v", line["id"], line["proposed"], line["eligibility"], line["change"]))
	}
	return strings.Join(parts, " ")
}

func (f world) revisions(contract string) uint64 {
	return f.s.revisionCount(SampleWorkspace, contract)
}

func TestATermsProposalIsApprovedOnlyByAnotherEntitledAdministrator(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	id := "sample-contract-01"
	proposed := ok(t, "propose", f.proposeTerms(root, id, id, nil))
	if proposed["state"] != proposalProposed || proposed["revision"] != "3" || proposed["proposer"] != SampleAdmin || proposed["eligibility_gained"] != "2" ||
		proposed["eligibility_lost"] != "0" || proposed["contract"] != id {
		t.Fatalf("proposal %v", proposed)
	}
	digest := proposed["digest"].(string)
	rows := proposalsOf(f.contract(root, id, ""))
	if len(rows) != 1 || rows[0]["digest"] != digest || rows[0]["viewer_may_approve"] != false || rows[0]["proposer_login"] != AdminLogin || rows[0]["kind"] != proposalTerms {
		t.Fatalf("proposer's view %v", rows)
	}
	want := "cloud-usage:true:eligible_pending_approval: managed-service:true:eligible_pending_approval:gained backup:true:eligible_pending_approval:gained " +
		"support-plus:false:absent:"
	if got := componentChanges(rows[0]); got != want {
		t.Errorf("eligibility view\n%s\nwant\n%s", got, want)
	}
	terms := rows[0]["terms"].(map[string]any)
	if terms["previous_revision"] != 2.0 || terms["previous_path"] != "resale" || terms["previous_seller"] != "sample-le-seller" || terms["path"] != "resale" {
		t.Errorf("compared revision %v", terms)
	}
	if rows := proposalsOf(f.contract(second, id, "")); rows[0]["viewer_may_approve"] != true {
		t.Errorf("approver's view %v", rows)
	}
	f.code(t, "the proposer approves", f.decideTerms(root, "approve", id, id, digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", f.decideTerms(second, "approve", id, id, strings.Repeat("0", 64)), http.StatusConflict, string(commands.ApprovalStale))
	f.code(t, "an administrator without the right", f.decideTerms(third, "approve", id, id, digest), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "a withdrawal by another member", f.decideTerms(second, "withdraw", id, id, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if f.revisions(id) != 2 {
		t.Fatal("a refused approval appended a revision")
	}
	approved := ok(t, "approve", f.decideTerms(second, "approve", id, id, digest))
	if approved["state"] != proposalApproved || approved["revision"] != "3" || approved["proposer"] != SampleAdmin || approved["digest"] != digest {
		t.Fatalf("approval %v", approved)
	}
	detail := f.contract(root, id, "")
	if len(proposalsOf(detail)) != 0 || len(detail.body["terms"].([]any)) != 3 || bindingOfDetail(detail) != "bound " {
		t.Fatalf("after approval %s", detail.raw)
	}
	stored, err := f.s.orgs.ContractRevision(SampleWorkspace, id, 3)
	if err != nil || len(stored.Components) != 3 || stored.Components[2].ID != "backup" || !stored.Components[1].SellerBillable {
		t.Errorf("the appended revision %+v %v", stored, err)
	}
	f.code(t, "approve again", f.decideTerms(second, "approve", id, id, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestTermsProposalRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-01"
	tuples := make([]string, 33)
	for n := range tuples {
		tuples[n] = fmt.Sprintf("c%d,seller_service,,false", n)
	}
	cases := []struct {
		name, target, contract string
		change                 map[string]string
		status                 int
		code                   string
	}{
		{"the reserved identifier", contractsTarget, contractsTarget, nil, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"a known contract through the collection", contractsTarget, id, nil, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"a contract field naming another contract", id, "sample-contract-02", nil, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"a tuple with three fields", id, id, map[string]string{"components": "x,seller_service,false"}, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"an unknown component kind", id, id, map[string]string{"components": "x,tax,,false"}, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"a flag that is not a boolean", id, id, map[string]string{"components": "x,seller_service,,yes"}, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"an empty tuple", id, id, map[string]string{"components": "x,seller_service,,false;"}, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"thirty-three tuples", id, id, map[string]string{"components": strings.Join(tuples, ";")}, http.StatusUnprocessableEntity, string(commands.InvalidRequest)},
		{"a direct revision with a seller-billable provider charge", id, id, map[string]string{"path": "direct",
			"components": "cloud-usage,provider_charge,sample-le-north,true"}, http.StatusUnprocessableEntity, string(commands.InvalidStage)},
		{"another customer", id, id, map[string]string{"customer": "sample-le-south"}, http.StatusUnprocessableEntity, string(commands.InvalidStage)},
		{"another provider reference", id, id, map[string]string{"provider_ref": "other-provider"}, http.StatusUnprocessableEntity, string(commands.InvalidStage)},
		{"an unknown seller", id, id, map[string]string{"seller": "nobody"}, http.StatusUnprocessableEntity, string(commands.InvalidStage)},
		{"a seller other than the profile's issuer", id, id, map[string]string{"seller": "sample-le-south",
			"components": "cloud-usage,provider_charge,sample-le-south,true"}, http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed)},
		{"an unknown contract", "sample-contract-99", "sample-contract-99", nil, http.StatusForbidden, string(commands.PermissionDenied)},
	}
	for _, c := range cases {
		f.code(t, c.name, f.proposeTerms(root, c.target, c.contract, c.change), c.status, c.code)
	}
	if f.revisions(id) != 2 || len(f.s.contracts.proposals) != 0 {
		t.Fatal("a refused proposal was stored")
	}
	ok(t, "a direct revision without a seller-billable charge", f.proposeTerms(root, id, id, map[string]string{"path": "direct",
		"components": "cloud-usage,provider_charge,sample-le-north,false;managed-service,seller_service,,false"}))
	f.code(t, "a second pending proposal", f.proposeTerms(root, id, id, nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestTermsProposalLimits(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractRevisions, access.ContractProposals, access.ContractContracts = 3, 4, 6
	f := setupWith(t, func(c *Config) { c.Access = access })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	id := "sample-contract-01"
	digest := ok(t, "revision 3", f.proposeTerms(root, id, id, nil))["digest"].(string)
	ok(t, "withdraw", f.decideTerms(root, "withdraw", id, id, digest))
	digest = ok(t, "revision 3 again", f.proposeTerms(root, id, id, nil))["digest"].(string)
	if f.s.contracts.proposalRecords(SampleWorkspace, id) != 3 {
		t.Fatalf("records %d", f.s.contracts.proposalRecords(SampleWorkspace, id))
	}
	ok(t, "a decision always has room", f.decideTerms(second, "approve", id, id, digest))
	f.code(t, "the proposal records are used up", f.proposeTerms(root, id, id, nil), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "a new contract within the contract limit", f.proposeTerms(root, contractsTarget, "new-contract-1", nil))
	f.code(t, "a second new contract over the contract limit", f.proposeTerms(root, contractsTarget, "new-contract-2", nil), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	f.s.cfg.Access.ContractRevisions = 1
	f.code(t, "revision 2 of a contract at the revision limit", f.proposeTerms(root, "sample-contract-02", "sample-contract-02",
		map[string]string{"components": "cloud-usage,provider_charge,sample-le-seller,true"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}

func TestApprovalRechecksTheInputsLive(t *testing.T) {
	type input struct {
		name   string
		change func(f world)
		status int
		code   string
	}
	suspendParty := func(id string) func(f world) {
		return func(f world) {
			p, version, err := f.s.orgs.Party(SampleWorkspace, id)
			f.must(err)
			p.State = organizations.Suspended
			_, err = f.s.orgs.PutParty(p, version)
			f.must(err)
		}
	}
	for _, c := range []input{
		{"the seller suspended", suspendParty("sample-le-seller"), http.StatusUnprocessableEntity, string(commands.InvalidStage)},
		{"the binding broken", func(f world) { f.useProfile("sample-contract-01", "sample-profile-south") }, http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed)},
		{"the revision limit lowered", func(f world) { f.s.cfg.Access.ContractRevisions = 2 }, http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed)},
		{"the revision number moved", func(f world) {
			next, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
			f.must(err)
			next.Revision = 3
			f.must(f.s.orgs.AppendContractRevision(next))
		}, http.StatusConflict, string(commands.ApprovalStale)},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t, SeedSample).ready()
			root, second := f.as(AdminLogin), f.as(Admin2Login)
			id := "sample-contract-01"
			digest := ok(t, "propose", f.proposeTerms(root, id, id, nil))["digest"].(string)
			count := f.revisions(id)
			c.change(f)
			count = max(count, f.revisions(id))
			f.code(t, c.name, f.decideTerms(second, "approve", id, id, digest), c.status, c.code)
			if f.revisions(id) != count || f.s.contracts.pending(SampleWorkspace, id, proposalTerms) == nil {
				t.Fatal("a refused approval changed the terms or closed the proposal")
			}
		})
	}
}

func TestABrokenChargebackBindingRefusesTheProposal(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-05"
	plain := map[string]string{"seller": "", "path": "direct", "components": "cloud-usage,provider_charge,sample-le-north,false"}
	f.addProfile(organizations.BillingProfile{ID: "profile-south-cb", IssuerID: "sample-le-south", BuyerID: "sample-unit-south-web", Path: organizations.InternalChargeback})
	f.useProfile(id, "profile-south-cb")
	f.code(t, "rule 4", f.proposeTerms(root, id, id, plain), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.useProfile(id, "sample-profile-north-cb")
	ok(t, "bound again", f.proposeTerms(root, id, id, plain))
}

func TestALostProposerRightClosesTheTermsProposal(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	id := "sample-contract-01"
	digest := ok(t, "propose", f.proposeTerms(root, id, id, nil))["digest"].(string)
	f.code(t, "another digest is stale before the right is checked", f.decideTerms(second, "approve", id, id, "x"), http.StatusConflict, string(commands.ApprovalStale))
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.OperateContractLifecycle)+"-"+SampleAdmin, 1))
	closed := ok(t, "the approval closes", f.decideTerms(second, "approve", id, id, digest))
	if closed["state"] != proposalClosed || closed["reason"] != requesterLostRight || f.revisions(id) != 2 {
		t.Fatalf("closing %v", closed)
	}
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	last := contractCommandOf(t, entries[len(entries)-1])
	if last.Actor != SampleAdmin2 || last.Proposal == nil || last.Proposal.Decision != proposalClosed || last.Proposal.Reason != requesterLostRight || len(last.Revisions) != 0 {
		t.Fatalf("closing record %s", entries[len(entries)-1].Body)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	list := g.s.contracts.proposals[planKey(SampleWorkspace, id)]
	if len(list) != 1 || list[0].state != proposalClosed || list[0].decider != SampleAdmin2 || list[0].reason != requesterLostRight {
		t.Errorf("closing after restart %+v", list)
	}
	g.must(g.s.Close())
}

func TestTermsCommandsRefuseAnAPIClientAndANonHuman(t *testing.T) {
	f := setup(t, SeedSample).ready()
	for _, kind := range []string{termsPropose, termsApprove, termsWithdraw} {
		h := termsCommand{s: f.s, kind: kind}
		fields := termsFields("sample-contract-01", nil)
		for name, ctx := range map[string]commands.Context{
			"an API client":        {Workspace: SampleWorkspace, User: SampleAdmin, Client: "api-client-1", Target: "sample-contract-01", Fields: fields},
			"a non-human answer":   {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Target: "sample-contract-01", Fields: fields},
			"a rationale too long": {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Rationale: strings.Repeat("r", maxRationale+1)},
		} {
			f.s.domain.Lock()
			_, err := h.Apply(ctx)
			f.s.domain.Unlock()
			failure, isFailure := err.(*commands.Failure)
			want := commands.PermissionDenied
			if name == "a rationale too long" {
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
