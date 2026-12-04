package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func (f world) settleBoth(proposer, approver actor, id, asOf string) reply {
	f.t.Helper()
	proposed := f.run(proposer, "contract.settle", id, map[string]string{"as_of": asOf})
	if proposed.status != http.StatusOK {
		return proposed
	}
	return f.decideAmend(approver, settleApprove, id, proposed.body["fields"].(map[string]any)["digest"].(string))
}

func (f world) proposeSettle(a actor, id, asOf string) reply {
	f.t.Helper()
	return f.run(a, "contract.settle", id, map[string]string{"as_of": asOf})
}

func (f world) settlementOf(id string) contracts.SettlementState {
	f.t.Helper()
	seq, err := f.s.lifecycles.Sequence(SampleWorkspace, id)
	f.must(err)
	view, err := f.s.lifecycles.Settlement(SampleWorkspace, id, seq)
	f.must(err)
	return view.State
}

func (f world) settleableContract03() (actor, actor) {
	f.t.Helper()
	root := f.as(AdminLogin)
	ok(f.t, "held", f.run(root, "contract.evidence", "sample-contract-03", map[string]string{"kind": "secured", "reference": f.held("final-03"), "covered_until": "2026-10-01",
		"resolves": "cw-03-gap"}))
	f.advance(14 * 24 * time.Hour)
	return f.as(AdminLogin), f.as(Admin2Login)
}

func TestSettlementTakesTwoEntitledAdministrators(t *testing.T) {
	f := setup(t, SeedSample).ready()
	id := "sample-contract-03"
	root, second := f.settleableContract03()
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["allowed"] != true || a["grace_until"] != "2026-11-30" {
		t.Fatalf("settle hint %+v", a)
	}
	proposed := f.proposeSettle(root, id, "2026-11-30")
	fields := ok(t, "propose", proposed)
	if proposed.body["business_state"] != string(contracts.PendingFinal) || fields["proposal"] != proposalProposed || fields["proposer"] != SampleAdmin ||
		fields["as_of"] != "2026-11-30" || fields["contract_sequence"] != "3" || fields["contract"] != id || fields["state"] != nil {
		t.Fatalf("proposal %s", proposed.raw)
	}
	digest := fields["digest"].(string)
	if f.settlementOf(id) != contracts.PendingFinal || len(f.lifecycleRecords(id)) != 3 {
		t.Fatalf("a proposal settled or wrote the lifecycle")
	}
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["allowed"] != false || a["blocked"] != settlePending {
		t.Errorf("settle hint with a pending proposal %+v", a)
	}
	mine, theirs := proposalsOf(f.contract(root, id, "")), proposalsOf(f.contract(second, id, ""))
	if len(mine) != 1 || mine[0]["kind"] != proposalSettle || mine[0]["viewer_may_approve"] != false || mine[0]["viewer_may_withdraw"] != true ||
		theirs[0]["viewer_may_approve"] != true || theirs[0]["viewer_may_withdraw"] != false {
		t.Fatalf("proposal rows %v / %v", mine, theirs)
	}
	if row := mine[0]["settle"].(map[string]any); row["as_of"] != "2026-11-30" || fmt.Sprint(row["contract_sequence"]) != "3" {
		t.Errorf("settle row %v", row)
	}
	f.code(t, "a second proposal", f.proposeSettle(second, id, "2026-11-30"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "self approval", f.decideAmend(root, settleApprove, id, digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", f.decideAmend(second, settleApprove, id, "x"), http.StatusConflict, string(commands.ApprovalStale))
	f.code(t, "another contract named", f.run(second, "contract.settle_approve", id, map[string]string{"contract": "sample-contract-02", "digest": digest}),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.code(t, "withdrawn by another", f.decideAmend(second, settleWithdraw, id, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "withdrawn with another digest", f.decideAmend(root, settleWithdraw, id, "x"), http.StatusConflict, string(commands.RevisionConflict))
	approved := f.decideAmend(second, settleApprove, id, digest)
	out := ok(t, "approve", approved)
	if approved.body["business_state"] != string(contracts.Settled) || out["proposal"] != proposalApproved || out["sequence"] != "4" || out["proposer"] != SampleAdmin {
		t.Fatalf("approval %s", approved.raw)
	}
	if f.settlementOf(id) != contracts.Settled || len(proposalsOf(f.contract(root, id, ""))) != 0 {
		t.Fatalf("not settled or still pending")
	}
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["blocked"] != "not_pending_final" {
		t.Errorf("settle hint after settlement %+v", a)
	}
	f.code(t, "approved twice", f.decideAmend(root, settleApprove, id, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestASettlementProposalIsRefusedBeforeTheGraceDay(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-03"
	f.code(t, "an open gap", f.proposeSettle(root, id, "2026-11-16"), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "held", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03"), "covered_until": "2026-10-01", "resolves": "cw-03-gap"}))
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["blocked"] != "grace_period" || a["grace_until"] != "2026-11-30" {
		t.Fatalf("settle hint %+v", a)
	}
	f.code(t, "today, within the grace", f.proposeSettle(root, id, "2026-11-16"), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "the grace day, in the future", f.proposeSettle(root, id, "2026-11-30"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.advance(13 * 24 * time.Hour)
	root = f.as(AdminLogin)
	f.code(t, "the last day of the grace", f.proposeSettle(root, id, "2026-11-29"), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "a malformed day", f.proposeSettle(root, id, "2026-11-31"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.code(t, "a contract not pending final", f.proposeSettle(root, "sample-contract-01", "2026-11-29"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "a settled contract", f.proposeSettle(root, "sample-contract-04", "2026-11-29"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if len(f.s.contracts.proposals[planKey(SampleWorkspace, id)]) != 0 {
		t.Errorf("a refused proposal was recorded")
	}
}

func TestASettlementApprovalRechecksTheContractLive(t *testing.T) {
	f := setup(t, SeedSample).ready()
	id := "sample-contract-03"
	root, second := f.settleableContract03()
	digest := ok(t, "propose", f.proposeSettle(root, id, "2026-11-30"))["digest"].(string)
	ok(t, "a lifecycle write in between", f.run(second, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03b"), "covered_until": "2026-10-01"}))
	f.code(t, "a moved contract", f.decideAmend(second, settleApprove, id, digest), http.StatusConflict, string(commands.ApprovalStale))
	ok(t, "withdraw the stale one", f.decideAmend(root, settleWithdraw, id, digest))
	digest = ok(t, "propose again", f.proposeSettle(root, id, "2026-11-30"))["digest"].(string)
	if _, err := f.s.preserve.registry.DeleteArtifact(SampleWorkspace, "final-03b", evidence.WrongRegistration); err != nil {
		t.Fatal(err)
	}
	f.code(t, "a reference purged in between", f.decideAmend(second, settleApprove, id, digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "withdraw", f.decideAmend(root, settleWithdraw, id, digest))
	ok(t, "a held reference again", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03c"), "covered_until": "2026-10-01"}))
	digest = ok(t, "propose a third time", f.proposeSettle(root, id, "2026-11-30"))["digest"].(string)
	f.setProfileState("sample-profile-south", organizations.Suspended)
	f.code(t, "a binding broken in between", f.decideAmend(second, settleApprove, id, digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.setProfileState("sample-profile-south", organizations.Active)
	saved := f.s.preserve
	f.s.preserve = nil
	f.code(t, "no evidence registry", f.decideAmend(second, settleApprove, id, digest), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.preserve = saved
	f.must(f.s.admin.RevokeGrant("contract-"+string(gate.OperateContractLifecycle)+"-"+SampleAdmin, 1))
	closed := f.decideAmend(second, settleApprove, id, digest)
	if out := ok(t, "a proposer without the right", closed); out["proposal"] != proposalClosed || out["reason"] != requesterLostRight ||
		closed.body["business_state"] != string(contracts.PendingFinal) {
		t.Fatalf("closing %s", closed.raw)
	}
	if f.settlementOf(id) != contracts.PendingFinal {
		t.Fatalf("a refused or closed settlement settled")
	}
}

func TestSettlementProposalsOfAVoidedContractNeedNoEvidenceBindingOrGrace(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.startFresh(root, second, map[string]string{"from": "2026-12-01", "grace_days": "366"})
	ok(t, "void", f.run(root, "contract.void", freshContract, map[string]string{}))
	f.setProfileState(f.s.contracts.get(SampleWorkspace, freshContract).profile, organizations.Suspended)
	f.s.preserve = nil
	approved := f.settleBoth(root, second, freshContract, "2026-11-16")
	if approved.status != http.StatusOK || approved.body["business_state"] != string(contracts.Settled) {
		t.Fatalf("voided settlement %s", approved.raw)
	}
}

func TestSettlementRefusalsComeInTheExecutorsOrder(t *testing.T) {
	f := setup(t, SeedSample).ready()
	id := "sample-contract-03"
	root, second := f.settleableContract03()
	f.code(t, "an unknown contract", f.proposeSettle(root, "sample-contract-99", "2026-11-30"), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "a bad as_of before a pending proposal", f.proposeSettle(root, id, "x"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.s.cfg.Access.ContractProposals = 1
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["blocked"] != proposalLimited {
		t.Errorf("settle hint at the proposal limit %+v", a)
	}
	f.code(t, "no room for a proposal and its decision", f.proposeSettle(root, id, "2026-11-30"), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.s.cfg.Access.ContractProposals = 20
	f.s.fault = func(step string) bool { return step == "contract-read" }
	f.code(t, "an unreadable contract", f.proposeSettle(root, id, "2026-11-30"), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.fault = nil
	digest := ok(t, "propose", f.proposeSettle(root, id, "2026-11-30"))["digest"].(string)
	f.s.fault = func(step string) bool { return step == "contract-settle" }
	f.code(t, "a module failure at approval", f.decideAmend(second, settleApprove, id, digest), http.StatusInternalServerError, string(commands.InternalError))
	f.s.fault = nil
	if f.settlementOf(id) != contracts.PendingFinal {
		t.Fatalf("a failed approval settled")
	}
	ok(t, "approve", f.decideAmend(second, settleApprove, id, digest))
}

func TestSettlementCommandsRefuseAnAPIClientAndANonHuman(t *testing.T) {
	f := setup(t, SeedSample).ready()
	for _, kind := range []string{settlePropose, settleApprove, settleWithdraw} {
		h := settleCommand{s: f.s, kind: kind}
		fields := map[string]string{"as_of": "2026-11-16", "contract": "sample-contract-03", "digest": "d"}
		for name, ctx := range map[string]commands.Context{
			"an API client":          {Workspace: SampleWorkspace, User: SampleAdmin, Client: "api-client-1", Target: "sample-contract-03", Fields: fields},
			"a non-human answer":     {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Target: "sample-contract-03", Fields: fields},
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

func TestASettlementRacingAnotherWriteIsStale(t *testing.T) {
	for err, want := range map[error]commands.Code{contracts.ErrConflict: commands.ApprovalStale, contracts.ErrRejected: commands.PrerequisiteFailed,
		contracts.ErrState: commands.InvalidStage, contracts.ErrLimit: commands.PrerequisiteFailed} {
		if failure, ok := mapSettle(err).(*commands.Failure); !ok || failure.Code != want {
			t.Errorf("%v: %v", err, mapSettle(err))
		}
	}
}
