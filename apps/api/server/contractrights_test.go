package server

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

var contractCommandRights = map[string]gate.Action{
	"contract.suspend": gate.OperateContractLifecycle, "contract.resume": gate.OperateContractLifecycle, "contract.renew": gate.OperateContractLifecycle,
	"contract.end": gate.OperateContractLifecycle, "contract.withdraw": gate.OperateContractLifecycle, "contract.settle": gate.OperateContractLifecycle,
	"contract.reopen": gate.OperateContractLifecycle, "contract.evidence": gate.RecordContractEvidence,
	"contract.terms_propose": gate.OperateContractLifecycle, "contract.terms_withdraw": gate.OperateContractLifecycle, "contract.terms_approve": gate.ApproveContractChanges,
	"contract.start_propose": gate.OperateContractLifecycle, "contract.start_withdraw": gate.OperateContractLifecycle, "contract.start_approve": gate.ApproveContractChanges,
	"contract.void":           gate.OperateContractLifecycle,
	"contract.change_propose": gate.OperateContractLifecycle, "contract.change_withdraw": gate.OperateContractLifecycle, "contract.change_approve": gate.ApproveContractChanges,
	"contract.policy_propose": gate.OperateContractLifecycle, "contract.policy_withdraw": gate.OperateContractLifecycle, "contract.policy_approve": gate.ApproveContractChanges,
	"contract.settle_withdraw": gate.OperateContractLifecycle, "contract.settle_approve": gate.ApproveContractChanges,
}

func contractShapeFields() map[string]map[string]string {
	from := map[string]string{"from": "2026-12-01"}
	return map[string]map[string]string{
		"contract.suspend": from, "contract.resume": from, "contract.renew": from, "contract.end": from,
		"contract.withdraw":      {"event": "ev-x"},
		"contract.evidence":      {"kind": "missing", "reason": "not_attempted", "follow_up": "f"},
		"contract.settle":        {"as_of": "2026-11-16"},
		"contract.reopen":        {"reason": string(contracts.LateSource)},
		"contract.terms_propose": {"contract": "c", "provider_ref": "p", "customer": "cu", "path": "resale", "components": "x,seller_service,,false"},
		"contract.terms_approve": {"contract": "c", "digest": "d"}, "contract.terms_withdraw": {"contract": "c", "digest": "d"},
		"contract.start_propose": {"contract": "c", "name": "n", "profile": "p", "from": "2026-12-01", "continuation": "until_ended"},
		"contract.start_approve": {"contract": "c", "digest": "d"}, "contract.start_withdraw": {"contract": "c", "digest": "d"},
		"contract.void":           {},
		"contract.change_propose": {"contract": "c", "from": "2026-12-01", "revision": "1"},
		"contract.change_approve": {"contract": "c", "digest": "d"}, "contract.change_withdraw": {"contract": "c", "digest": "d"},
		"contract.policy_propose": {"contract": "c", "from": "2027-01-01", "day_basis": "actual_days", "suspended": "skip_suspended", "remainder": "credit_on_approval",
			"grace_days": "60", "billing_cycle": "monthly"},
		"contract.policy_approve": {"contract": "c", "digest": "d"}, "contract.policy_withdraw": {"contract": "c", "digest": "d"},
		"contract.settle_approve": {"contract": "c", "digest": "d"}, "contract.settle_withdraw": {"contract": "c", "digest": "d"},
	}
}

func TestContractCommandsUseTheirOwnRights(t *testing.T) {
	f := setup(t, SeedSample).ready()
	found := map[string]gate.Action{}
	for _, entry := range f.s.commands.Catalogue() {
		if strings.HasPrefix(entry.ID, contractCommand) {
			found[entry.ID] = entry.Permission.Action
			if entry.Permission.Kind != gate.InstallationKind || !entry.Mutating || !entry.Rationale {
				t.Errorf("%s: %+v", entry.ID, entry)
			}
		}
	}
	if len(found) != len(contractCommandRights) {
		t.Fatalf("contract commands %v", found)
	}
	for id, want := range contractCommandRights {
		if found[id] != want {
			t.Errorf("%s needs %s, want %s", id, found[id], want)
		}
	}
	for _, right := range gate.ContractRights() {
		if !gate.InstallationAction(right) {
			t.Errorf("%s is not an installation action", right)
		}
	}
}

func TestContractRightsAreSeededOnlyToTheTwoSampleAdministrators(t *testing.T) {
	f := setup(t, SeedSample).ready()
	now := f.s.clock()
	for _, right := range gate.ContractRights() {
		if !f.s.holdsRight(SampleAdmin, right, now) || !f.s.holdsRight(SampleAdmin2, right, now) || f.s.holdsRight(SampleAdmin3, right, now) || f.s.holdsRight(SampleMember, right, now) {
			t.Errorf("%s holders", right)
		}
		request := gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: "other-ws"}}
		if f.s.admin.ExplainInstallation(SampleAdmin, ConsoleClient, request, now).Allowed {
			t.Errorf("%s reaches another workspace", right)
		}
	}
}

func TestAnAdministratorWithoutContractRightsIsRefusedEveryContractCommand(t *testing.T) {
	f := setup(t, SeedSample).ready()
	third := f.as(Admin3Login)
	ids := []string{}
	for id := range contractShapeFields() {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	before, _ := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-03")
	for _, id := range ids {
		f.code(t, id, f.run(third, id, "sample-contract-03", contractShapeFields()[id]), http.StatusForbidden, string(commands.PermissionDenied))
	}
	if after, _ := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-03"); after != before {
		t.Errorf("a refused command wrote: %d -> %d", before, after)
	}
	detail := f.contract(third, "sample-contract-01", "")
	if detail.status != http.StatusOK || fmt.Sprint(detail.body["viewer_rights"]) != "map[approve_contract_changes:false operate_contract_lifecycle:false record_contract_evidence:false]" {
		t.Errorf("third administrator detail %s", detail.raw)
	}
}

func TestEachContractRightAdmitsOnlyItsCommands(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	if got := fmt.Sprint(f.contract(root, "sample-contract-01", "").body["viewer_rights"]); got != "map[approve_contract_changes:true operate_contract_lifecycle:true record_contract_evidence:true]" {
		t.Fatalf("seeded administrator rights %s", got)
	}
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.OperateContractLifecycle)+"-"+SampleAdmin, 1))
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.RecordContractEvidence)+"-"+SampleAdmin2, 1))
	if got := fmt.Sprint(f.contract(root, "sample-contract-01", "").body["viewer_rights"]); got != "map[approve_contract_changes:true operate_contract_lifecycle:false record_contract_evidence:true]" {
		t.Errorf("after revoking operate %s", got)
	}
	fields := contractShapeFields()
	f.code(t, "suspend without operate", f.run(root, "contract.suspend", "sample-contract-01", fields["contract.suspend"]), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "evidence without evidence", f.run(second, "contract.evidence", "sample-contract-01", fields["contract.evidence"]), http.StatusForbidden, string(commands.PermissionDenied))
	ok(t, "evidence with evidence only", f.run(root, "contract.evidence", "sample-contract-01", fields["contract.evidence"]))
	ok(t, "suspend with operate only", f.run(second, "contract.suspend", "sample-contract-01", fields["contract.suspend"]))
}

func TestAnotherWorkspacesContractIsIndistinguishableFromAMissingOne(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractWorkspaces, access.ContractJournalMiB, access.ContractJournalReserveMiB = 2, 1024, 48
	f := setupWith(t, func(c *Config) { c.Access = access })
	root := f.as(AdminLogin)
	start := contracts.Event{ID: "ev-o", Kind: contracts.Start, From: contractDay(2026, 1, 1), Revision: 1}
	if err := testContractWrite(f.s, func() error {
		return errOf(f.s.lifecycles.Amend("other-ws", "other-contract", 0, "cw-o", nil, []contracts.Event{start}, "", defaultContractPolicy()))
	}); err != nil {
		t.Fatal(err)
	}
	f.s.contracts.byKey[planKey("other-ws", "other-contract")] = &contractMeta{workspace: "other-ws", id: "other-contract", name: "x"}
	for id, fields := range contractShapeFields() {
		theirs := f.run(root, id, "other-contract", fields)
		missing := f.run(root, id, "never-contract", fields)
		if theirs.status != http.StatusForbidden || withoutRequest(theirs) != withoutRequest(missing) {
			t.Errorf("%s: %s vs %s", id, theirs.raw, missing.raw)
		}
	}
	theirs, missing := f.contract(root, "other-contract", ""), f.contract(root, "never-contract", "")
	if theirs.status != http.StatusNotFound || withoutRequest(theirs) != withoutRequest(missing) {
		t.Errorf("read: %s vs %s", theirs.raw, missing.raw)
	}
	if seq, _ := f.s.lifecycles.Sequence("other-ws", "other-contract"); seq != 1 {
		t.Errorf("another workspace's contract moved to %d", seq)
	}
}

func TestASessionInASecondContractWorkspaceIsRefusedByTheGate(t *testing.T) {
	access := DefaultAccessSettings()
	access.ContractWorkspaces, access.ContractJournalMiB, access.ContractJournalReserveMiB = 2, 1024, 48
	f := setupWith(t, func(c *Config) { c.Access = access })
	if f.s.lifecycleLimits.Workspaces != 2 {
		t.Fatalf("contract_workspaces does not reach the registry: %+v", f.s.lifecycleLimits)
	}
	start := []contracts.Event{{ID: "ev-o", Kind: contracts.Start, From: contractDay(2026, 1, 1), Revision: 1}}
	if err := testContractWrite(f.s, func() error {
		return errOf(f.s.lifecycles.Amend("other-ws", "other-contract", 0, "cw-o", nil, start, "", defaultContractPolicy()))
	}); err != nil {
		t.Fatalf("the second workspace within the bound: %v", err)
	}
	if err := testContractWrite(f.s, func() error {
		return errOf(f.s.lifecycles.Amend("third-ws", "third-contract", 0, "cw-t", nil, start, "", defaultContractPolicy()))
	}); !errors.Is(err, contracts.ErrLimit) {
		t.Errorf("a third workspace beyond the bound: %v", err)
	}
	b := f.s.identity.Boundary()
	verifier := verifierOf(random(tokenBytes))
	f.must(b.OpenSession(LoginTriple(AdminLogin), verifier, time.Minute, time.Minute))
	if _, err := b.Access(verifier, "other-ws"); err == nil {
		t.Error("a session was admitted to the second workspace")
	}
	answer, err := b.Access(verifier, f.s.Workspace())
	f.must(err)
	now := f.s.clock()
	for _, right := range gate.ContractRights() {
		request := gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: "other-ws"}}
		if got := f.s.gate.Decide(answer, ConsoleClient, request); got.Allowed || got.Reason != gate.ReasonWorkspace {
			t.Errorf("%s in the second workspace: %+v", right, got)
		}
		scope := gate.Scope{WorkspaceID: "other-ws", Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		grant := gate.Grant{ID: "contract-other-" + string(right), SubjectID: SampleAdmin, Terms: terms, Validity: gate.Validity{NotBefore: now, NotAfter: now.Add(time.Hour)}}
		if err := f.s.admin.AddGrant(grant); !errors.Is(err, gate.ErrInvalid) {
			t.Errorf("%s granted in the second workspace: %v", right, err)
		}
	}
}

func contractPolicyWithGrace(days int) *contracts.Policy {
	policy := defaultContractPolicy()
	policy.GraceDays = days
	return policy
}

func (f world) contractsWithoutGrace() {
	f.t.Helper()
	registry, err := restoredRegistry(f.s.lifecycleLimits, f.s.clock)
	f.must(err)
	f.s.lifecycles = registry
	ws := f.s.Workspace()
	for _, c := range sampleContracts() {
		_, err := registry.Amend(ws, c.id, 0, "cw-"+c.id[len(c.id)-2:]+"-seed", nil, c.events, "", contractPolicyWithGrace(0))
		f.must(err)
		if c.after != nil {
			f.must(c.after(f.s, ws, c.id))
		}
	}
}
