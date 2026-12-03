package server

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

var operatorVoid = map[string]string{"reason": string(reconcile.VoidedBy)}

func (w rcWorld) closedRun(t *testing.T, run, document string, revision int) {
	t.Helper()
	w.expect(t, "open "+run, w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields(run, document, revision)), http.StatusOK, "")
	w.expect(t, "close "+run, w.run(w.a, rc(reconcileCloseKind), reconRun(run), nil), http.StatusOK, "")
}

func (w rcWorld) correctionFields(document string, from, to int) map[string]string {
	return map[string]string{"issuer": w.scope.Provider, "account": w.scope.Account, "document": document, "from": fmt.Sprint(from), "to": fmt.Sprint(to)}
}

func (w rcWorld) revoke(t *testing.T, user string, right gate.Action) {
	t.Helper()
	for _, g := range w.s.admin.Grants() {
		if g.SubjectID == user && !g.Closed && g.Terms.Action == right {
			w.must(w.s.admin.RevokeGrant(g.ID, g.Version))
		}
	}
	if w.s.holdsRight(user, right, w.s.clock()) {
		t.Fatalf("%s still holds %s", user, right)
	}
}

type reconcileFlow struct {
	name     string
	target   string
	propose  string
	approve  string
	withdraw string
	fields   map[string]string
	approval map[string]string
	pending  func(w rcWorld) bool
}

func reconcileFlows(w rcWorld) []reconcileFlow {
	correction := w.correctionFields("inv-1", 2, 1)
	return []reconcileFlow{
		{"void", reconRun("run-2"), reconcileVoidPropose, reconcileVoidApprove, reconcileVoidWithdraw, operatorVoid, operatorVoid, func(w rcWorld) bool {
			pending, err := w.s.reconciliation.PendingVoid(SampleWorkspace, "run-2")
			return err == nil && pending != nil
		}},
		{"correction", reconcileTarget, reconcileCorrectPropose, reconcileCorrectApprove, reconcileCorrectWithdraw, correction, correction, func(w rcWorld) bool {
			open, _, err := w.s.reconciliation.Corrections(SampleWorkspace, w.scope.Provider, w.scope.Account, "inv-1")
			return err == nil && open != nil
		}},
		{"profile", reconcileTarget, reconcileProfilePropose, reconcileProfileApprove, reconcileProfileWithdraw, map[string]string{"base": "1", "bases": "provider_document"},
			map[string]string{"version": "2", "bases": "provider_document"}, func(w rcWorld) bool {
				_, err := w.s.reconciliation.PendingProfile()
				return err == nil
			}},
	}
}

func approvalWorld(t *testing.T) rcWorld {
	t.Helper()
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1)
	w.closedRun(t, "run-1", "inv-1", 1)
	w.publish("doc-2", "inv-1", 2)
	w.closedRun(t, "run-2", "inv-1", 2)
	return w
}

func TestReconcileTwoPersonFlowsRunThroughCommands(t *testing.T) {
	for _, flow := range reconcileFlows(approvalWorld(t)) {
		w := approvalWorld(t)
		proposed := w.run(w.a, rc(flow.propose), flow.target, flow.fields)
		if proposed.status != http.StatusOK || proposed.body["business_state"] != reconcileProposalPending || fieldOf(proposed, "proposer") != SampleAdmin {
			t.Fatalf("%s propose: %s", flow.name, proposed.raw)
		}
		w.expect(t, flow.name+" a withdrawal by another person", w.run(w.b, rc(flow.withdraw), flow.target, flow.approval), http.StatusUnprocessableEntity, string(commands.InvalidStage))
		withdrawn := w.run(w.a, rc(flow.withdraw), flow.target, flow.approval)
		if withdrawn.status != http.StatusOK || withdrawn.body["business_state"] != reconcileProposalWithdraw || flow.pending(w) {
			t.Fatalf("%s withdraw: %s", flow.name, withdrawn.raw)
		}
		w.expect(t, flow.name+" an approval with nothing pending", w.run(w.b, rc(flow.approve), flow.target, flow.approval), http.StatusUnprocessableEntity, string(commands.InvalidStage))
		w.expect(t, flow.name+" propose again", w.run(w.a, rc(flow.propose), flow.target, flow.fields), http.StatusOK, "")
		approved := w.run(w.b, rc(flow.approve), flow.target, flow.approval)
		if approved.status != http.StatusOK || fieldOf(approved, "proposer") != SampleAdmin || flow.pending(w) {
			t.Fatalf("%s approve: %s", flow.name, approved.raw)
		}
		switch flow.name {
		case "void":
			if view, err := w.s.reconciliation.Run(SampleWorkspace, "run-2"); err != nil || view.State != reconcile.Voided || view.VoidReason != reconcile.VoidedBy {
				t.Fatalf("%+v %v", view, err)
			}
		case "correction":
			if fieldOf(approved, "voided") != "run-2" || approved.body["business_state"] != string(reconcile.CorrectionApproved) {
				t.Fatalf("%s", approved.raw)
			}
		case "profile":
			if active, err := w.s.reconciliation.ActiveProfile(); err != nil || active.Version != 2 || fmt.Sprint(active.Profile.Bases) != "[provider_document]" {
				t.Fatalf("%+v %v", active, err)
			}
		}
	}
}

func TestReconcileApprovalsRefuseTheProposer(t *testing.T) {
	w := approvalWorld(t)
	for _, flow := range reconcileFlows(w) {
		w.expect(t, flow.name+" propose", w.run(w.a, rc(flow.propose), flow.target, flow.fields), http.StatusOK, "")
		w.expect(t, flow.name+" self-approval", w.run(w.a, rc(flow.approve), flow.target, flow.approval), http.StatusForbidden, string(commands.SelfApprovalDenied))
		if !flow.pending(w) {
			t.Fatalf("%s: a refused self-approval ended the proposal", flow.name)
		}
	}
	if view, err := w.s.reconciliation.Run(SampleWorkspace, "run-2"); err != nil || view.State != reconcile.Closed {
		t.Fatalf("%+v %v", view, err)
	}
}

func TestALostProposerRightClosesTheProposal(t *testing.T) {
	for _, flow := range reconcileFlows(approvalWorld(t)) {
		w := approvalWorld(t)
		w.expect(t, flow.name+" propose", w.run(w.a, rc(flow.propose), flow.target, flow.fields), http.StatusOK, "")
		w.revoke(t, SampleAdmin, gate.ApproveReconciliation)
		revision := w.s.Revision()
		closed := w.run(w.b, rc(flow.approve), flow.target, flow.approval)
		if closed.status != http.StatusOK || closed.body["business_state"] != reconcileProposalClosed || fieldOf(closed, "reason") != reconcile.RequesterLostRight {
			t.Fatalf("%s: %s", flow.name, closed.raw)
		}
		if w.s.Revision() == revision || flow.pending(w) {
			t.Fatalf("%s: the closing did not move the revision or left the proposal", flow.name)
		}
		if view, err := w.s.reconciliation.Run(SampleWorkspace, "run-2"); err != nil || view.State != reconcile.Closed {
			t.Fatalf("%s: a closing changed the run: %+v %v", flow.name, view, err)
		}
		if active, err := w.s.reconciliation.ActiveProfile(); err != nil || active.Version != 1 {
			t.Fatalf("%s: a closing changed the profile: %+v %v", flow.name, active, err)
		}
		w.expect(t, flow.name+" a second approval", w.run(w.b, rc(flow.approve), flow.target, flow.approval), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	}
}

func TestReconcileApprovalCommandsRefuseAnAPIClientAndANonHuman(t *testing.T) {
	w := rcSetup(t, nil)
	for _, kind := range reconcileApprovalKinds {
		h := reconcileHandler{s: w.s, kind: kind}
		for name, ctx := range map[string]commands.Context{
			"an API client":      {Workspace: SampleWorkspace, User: SampleAdmin2, Client: "api-client-1", Target: reconRun("run-1"), Fields: operatorVoid},
			"a non-human answer": {Workspace: SampleWorkspace, User: SampleAdmin2, Client: ConsoleClient, Target: reconRun("run-1"), Fields: operatorVoid},
		} {
			w.s.domain.Lock()
			_, err := h.Apply(ctx)
			w.s.domain.Unlock()
			if failure, ok := err.(*commands.Failure); !ok || failure.Code != commands.PermissionDenied {
				t.Errorf("%s %s: %v", kind, name, err)
			}
		}
	}
}

func TestTheProfileIsChangedOnlyInTheInstallationWorkspace(t *testing.T) {
	w := rcSetup(t, nil)
	verifier := w.b.verifier(w.world)
	for kind, fields := range map[string]map[string]string{reconcileProfilePropose: {"base": "1", "bases": "provider_document"}, reconcileProfileApprove: {"version": "2", "bases": "provider_document"},
		reconcileProfileWithdraw: {"version": "2", "bases": "provider_document"}} {
		h := reconcileHandler{s: w.s, kind: kind}
		w.s.domain.Lock()
		answer, err := w.s.identity.Boundary().Access(verifier, SampleWorkspace)
		w.must(err)
		w.s.caller, w.s.answer = verifier, answer
		_, err = h.Apply(commands.Context{Workspace: "workspace-b", User: SampleAdmin2, Client: ConsoleClient, Target: reconcileTarget, Fields: fields})
		w.s.caller, w.s.answer = identity.Verifier{}, gate.Answer{}
		w.s.domain.Unlock()
		if failure, ok := err.(*commands.Failure); !ok || failure.Code != commands.PermissionDenied {
			t.Errorf("%s from another workspace: %v", kind, err)
		}
	}
	if _, err := w.s.reconciliation.PendingProfile(); err == nil {
		t.Fatal("a refused proposal was stored")
	}
}

func TestAnotherWorkspacesProposalsAreIndistinguishableFromMissingOnes(t *testing.T) {
	w := approvalWorld(t)
	other := &documentFixture{t: t, f: w.world, subject: w.docs.subject}
	other.subject.WorkspaceID = "workspace-b"
	r := w.s.reconciliation
	for revision := 1; revision <= 2; revision++ {
		other.add(fmt.Sprintf("b-doc-%d", revision), "inv-b", uint64(revision), w.scope.Provider, "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("usage", "10", intake.EntryLine))
		spec := documentRun(fmt.Sprintf("b-run-%d", revision), w.scope.Provider, "inv-b", revision)
		spec.WorkspaceID, spec.Account = "workspace-b", w.scope.Account
		w.s.domain.Lock()
		_, err := r.OpenDocument(spec, w.scope.Period)
		if err == nil && revision == 2 {
			err = r.Void("workspace-b", spec.ID, reconcile.WrongFigures)
		}
		w.s.domain.Unlock()
		w.must(err)
	}
	w.s.domain.Lock()
	_, voidErr := r.ProposeVoid("workspace-b", "b-run-1", reconcile.VoidedBy, SampleAdmin)
	_, correctErr := r.ProposeCorrection("workspace-b", reconcile.Correction{Issuer: w.scope.Provider, Account: w.scope.Account, Document: "inv-b", From: 2, To: 1}, SampleAdmin)
	w.s.domain.Unlock()
	w.must(voidErr)
	w.must(correctErr)
	for _, kind := range []string{reconcileVoidPropose, reconcileVoidApprove, reconcileVoidWithdraw} {
		theirs := w.run(w.b, rc(kind), reconRun("b-run-1"), operatorVoid)
		missing := w.run(w.b, rc(kind), reconRun("never-run"), operatorVoid)
		if theirs.status != http.StatusForbidden || withoutRequest(theirs) != withoutRequest(missing) {
			t.Errorf("%s: %s vs %s", kind, theirs.raw, missing.raw)
		}
	}
	for _, kind := range []string{reconcileCorrectApprove, reconcileCorrectWithdraw} {
		theirs := w.run(w.b, rc(kind), reconcileTarget, w.correctionFields("inv-b", 2, 1))
		missing := w.run(w.b, rc(kind), reconcileTarget, w.correctionFields("inv-none", 2, 1))
		if theirs.status != http.StatusUnprocessableEntity || withoutRequest(theirs) != withoutRequest(missing) {
			t.Errorf("%s: %s vs %s", kind, theirs.raw, missing.raw)
		}
	}
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	if pending, err := r.PendingVoid("workspace-b", "b-run-1"); err != nil || pending == nil || pending.Proposer != SampleAdmin {
		t.Fatalf("another workspace's void changed: %+v %v", pending, err)
	}
	if open, _, err := r.Corrections("workspace-b", w.scope.Provider, w.scope.Account, "inv-b"); err != nil || open == nil {
		t.Fatalf("another workspace's correction changed: %+v %v", open, err)
	}
	if got := r.PendingProposers(SampleWorkspace); len(got) != 0 {
		t.Fatalf("the installation workspace counts another workspace's proposals: %v", got)
	}
}

func TestAVoidIsRefusedForASealedOrLinkedRunThroughCommands(t *testing.T) {
	w := approvalWorld(t)
	r := w.s.reconciliation
	w.s.domain.Lock()
	_, err := r.LinkBilling(SampleWorkspace, "run-2", reconcile.BillingRecord{Customer: "cust-1", Period: w.scope.Period, Artifact: "rc-2"})
	w.s.domain.Unlock()
	w.must(err)
	w.expect(t, "a linked run", w.run(w.a, rc(reconcileVoidPropose), reconRun("run-2"), operatorVoid), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.s.domain.Lock()
	err = r.MarkSealed(SampleWorkspace, "run-2", "bundle-1")
	w.s.domain.Unlock()
	w.must(err)
	sealed := w.run(w.a, rc(reconcileVoidPropose), reconRun("run-2"), operatorVoid)
	if sealed.status != http.StatusUnprocessableEntity || sealed.body["code"] != string(commands.InvalidStage) || strings.Contains(sealed.raw, "sealed") {
		t.Fatalf("a sealed run: %s", sealed.raw)
	}
	correction := w.run(w.a, rc(reconcileCorrectPropose), reconcileTarget, w.correctionFields("inv-1", 2, 1))
	if correction.status != http.StatusUnprocessableEntity || correction.body["code"] != string(commands.InvalidStage) || strings.Contains(correction.raw, "billing_linked") {
		t.Fatalf("a correction over a linked run: %s", correction.raw)
	}
	if pending, err := r.PendingVoid(SampleWorkspace, "run-2"); err != nil || pending != nil {
		t.Fatal(pending, err)
	}
}

func TestAPendingVoidShowsOnlyInItsOwnField(t *testing.T) {
	w := approvalWorld(t)
	before := w.get(w.a, "/api/v1/reconciliation/runs/run-2")
	w.expect(t, "propose", w.run(w.a, rc(reconcileVoidPropose), reconRun("run-2"), operatorVoid), http.StatusOK, "")
	after := w.get(w.a, "/api/v1/reconciliation/runs/run-2")
	pending, _ := after.body["pending_void"].(map[string]any)
	if before.status != http.StatusOK || before.body["pending_void"] != nil || pending["proposer"] != SampleAdmin || pending["reason"] != string(reconcile.VoidedBy) {
		t.Fatalf("the pending void: %s", after.raw)
	}
	for _, read := range []map[string]any{before.body, after.body} {
		delete(read, "pending_void")
		delete(read, "server_revision")
	}
	if withoutRequest(before) != withoutRequest(after) {
		t.Fatalf("a pending void changed another field of the run read:\n%s\n%s", before.raw, after.raw)
	}
	store := proposalStore{}
	for _, candidate := range proposalStores {
		if candidate.name == "reconciliation_proposals" {
			store = candidate
		}
	}
	w.expect(t, "a correction", w.run(w.a, rc(reconcileCorrectPropose), reconcileTarget, w.correctionFields("inv-1", 2, 1)), http.StatusOK, "")
	w.expect(t, "a profile", w.run(w.a, rc(reconcileProfilePropose), reconcileTarget, map[string]string{"base": "1", "bases": "provider_document"}), http.StatusOK, "")
	w.s.domain.Lock()
	counted, other := store.count(w.s, SampleAdmin), store.count(w.s, SampleAdmin2)
	w.s.domain.Unlock()
	if store.name == "" || store.rechecked || counted != 3 || other != 0 {
		t.Fatalf("the bulk impact store counts %d and %d", counted, other)
	}
}

func TestAFailedProposalWriteStopsTheRegistry(t *testing.T) {
	w := approvalWorld(t)
	f := w.world
	f.must(f.s.reconcileJournal.Close())
	w.run(w.a, rc(reconcileVoidPropose), reconRun("run-2"), operatorVoid)
	if !f.s.reconciliation.Failed() {
		t.Fatal("the registry did not stop")
	}
	w.expect(t, "an approval after the stop", w.run(w.b, rc(reconcileVoidApprove), reconRun("run-2"), operatorVoid), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.expect(t, "a profile proposal after the stop", w.run(w.a, rc(reconcileProfilePropose), reconcileTarget, map[string]string{"base": "1", "bases": "provider_document"}),
		http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.reconcileJournal = nil
}

func TestReconcileApprovalFieldsAreValidated(t *testing.T) {
	w := approvalWorld(t)
	for name, c := range map[string]struct {
		kind, target string
		fields       map[string]string
		field        string
	}{
		"a to above the from":       {reconcileCorrectPropose, reconcileTarget, w.correctionFields("inv-1", 1, 2), "to"},
		"an unknown basis":          {reconcileProfilePropose, reconcileTarget, map[string]string{"base": "1", "bases": "provider_document,rounding"}, "bases"},
		"a repeated basis":          {reconcileProfilePropose, reconcileTarget, map[string]string{"base": "1", "bases": "provider_document,provider_document"}, "bases"},
		"a version below 2":         {reconcileProfileApprove, reconcileTarget, map[string]string{"version": "1", "bases": "provider_document"}, "version"},
		"approval bases":            {reconcileProfileApprove, reconcileTarget, map[string]string{"version": "2"}, "bases"},
		"withdrawal bases":          {reconcileProfileWithdraw, reconcileTarget, map[string]string{"version": "2"}, "bases"},
		"a repeated approval basis": {reconcileProfileApprove, reconcileTarget, map[string]string{"version": "2", "bases": "provider_document,provider_document"}, "bases"},
		"another void reason":       {reconcileVoidPropose, reconRun("run-2"), map[string]string{"reason": string(reconcile.WrongFigures)}, "reason"},
	} {
		got := w.run(w.a, rc(c.kind), c.target, c.fields)
		if got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.InvalidRequest) || fmt.Sprint(got.body["fields"]) != "["+c.field+"]" {
			t.Errorf("%s: %s", name, got.raw)
		}
	}
}

func TestAProfileApprovalNamesTheBasesItReviewed(t *testing.T) {
	reviewed := map[string]string{"version": "2", "bases": "provider_document"}
	for _, lost := range []bool{false, true} {
		w := approvalWorld(t)
		w.expect(t, "propose", w.run(w.a, rc(reconcileProfilePropose), reconcileTarget, map[string]string{"base": "1", "bases": "provider_document"}), http.StatusOK, "")
		w.expect(t, "withdraw", w.run(w.a, rc(reconcileProfileWithdraw), reconcileTarget, reviewed), http.StatusOK, "")
		w.expect(t, "propose other bases", w.run(w.a, rc(reconcileProfilePropose), reconcileTarget, map[string]string{"base": "1", "bases": "internal_cost,provider_document"}), http.StatusOK, "")
		if lost {
			w.revoke(t, SampleAdmin, gate.ApproveReconciliation)
		}
		revision := w.s.Revision()
		w.expect(t, fmt.Sprint("an approval of the withdrawn bases ", lost), w.run(w.b, rc(reconcileProfileApprove), reconcileTarget, reviewed), http.StatusConflict, string(commands.ApprovalStale))
		if !lost {
			w.expect(t, "a withdrawal of the withdrawn bases", w.run(w.a, rc(reconcileProfileWithdraw), reconcileTarget, reviewed), http.StatusConflict, string(commands.RevisionConflict))
		}
		pending, err := w.s.reconciliation.PendingProfile()
		if err != nil || pending.Version != 2 || fmt.Sprint(pending.Profile.Bases) != "[provider_document internal_cost]" || w.s.Revision() != revision {
			t.Fatalf("a stale decision changed the proposal: %+v %v", pending, err)
		}
		if active, err := w.s.reconciliation.ActiveProfile(); err != nil || active.Version != 1 {
			t.Fatalf("%+v %v", active, err)
		}
		if lost {
			continue
		}
		approved := w.run(w.b, rc(reconcileProfileApprove), reconcileTarget, map[string]string{"version": "2", "bases": "provider_document,internal_cost"})
		active, err := w.s.reconciliation.ActiveProfile()
		if approved.status != http.StatusOK || err != nil || active.Version != 2 || fmt.Sprint(active.Profile.Bases) != "[provider_document internal_cost]" {
			t.Fatalf("%s %+v %v", approved.raw, active, err)
		}
	}
}
