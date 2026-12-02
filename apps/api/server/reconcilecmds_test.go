package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func rc(kind string) string { return reconcileCommand + kind }

func reconRun(id string) string { return reconcileRunTarget + id }

type rcWorld struct {
	world
	a, b, m actor
	scope   reconcile.CountedScope
	sum     string
	docs    *documentFixture
}

func rcSetup(t *testing.T, change func(*Config)) rcWorld {
	t.Helper()
	if change == nil {
		change = func(*Config) {}
	}
	f := setupWith(t, change)
	f.setPassword(MemberLogin, pw)
	f.setPassword(AdminLogin, pw)
	p := f.s.chargeProducer
	f.s.domain.Lock()
	var owned candidateCaptureBinding
	found := false
	for key := range p.captureBindings {
		if key[0] == SampleWorkspace && !found {
			var err error
			owned, err = p.captureBinding(SampleWorkspace, key[1])
			found = err == nil
		}
	}
	f.s.domain.Unlock()
	if !found {
		t.Fatal("no billing binding")
	}
	scope := reconcile.CountedScope{Provider: owned.Binding.Provider, Account: owned.Binding.Scope, Period: owned.Binding.Period, Currency: "USD"}
	rows, err := reconcileCounted{p: p}.Rows(SampleWorkspace, scope, 100000)
	f.must(err)
	var amounts []string
	for _, row := range rows.Rows {
		amounts = append(amounts, row.Amount)
	}
	sum, ok := reconcile.SumAmounts(p.sourceProfile, amounts)
	if !ok {
		t.Fatal("sum")
	}
	docs := &documentFixture{t: t, f: f, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: scope.Provider, Scope: scope.Account, Period: scope.Period, Purpose: intake.PurposeDocument}}
	return rcWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), m: f.as(MemberLogin), scope: scope, sum: sum, docs: docs}
}

func (w rcWorld) publish(id, document string, revision uint64, extra ...intake.Record) {
	w.t.Helper()
	amounts := []string{w.sum}
	for _, record := range extra {
		amounts = append(amounts, record.Amount)
	}
	total, ok := reconcile.SumAmounts(w.s.chargeProducer.sourceProfile, amounts)
	if !ok {
		w.t.Fatal("sum")
	}
	records := append([]intake.Record{documentRecord("total", total, intake.EntryTotal), documentRecord("usage", w.sum, intake.EntryLine)}, extra...)
	w.docs.add(id, document, revision, w.scope.Provider, total, records...)
}

func (w rcWorld) openFields(run, document string, revision int) map[string]string {
	return map[string]string{"run": run, "issuer": w.scope.Provider, "account": w.scope.Account, "document": document, "revision": fmt.Sprint(revision),
		"currency": "USD", "period": w.scope.Period}
}

func lineFields(line, item, amount string) map[string]string {
	return map[string]string{"line": line, "category": "tax", "amount": amount, "currency": "USD", "item_type": "document_line", "item": item, "evidence": "doc:" + item}
}

func (w rcWorld) expect(t *testing.T, name string, got reply, status int, code string) {
	t.Helper()
	if got.status != status || code != "" && got.body["code"] != code {
		t.Errorf("%s: %d %s; want %d %s", name, got.status, got.raw, status, code)
	}
}

func (w rcWorld) get(a actor, path string) reply {
	w.t.Helper()
	return w.do(http.MethodGet, path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func withoutRequest(got reply) string {
	body := map[string]any{}
	for name, value := range got.body {
		if name != "request_id" {
			body[name] = value
		}
	}
	data, _ := json.Marshal(body)
	return fmt.Sprint(got.status) + string(data)
}

func TestReconciliationRunsThroughCommandsAndReads(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1, documentRecord("tax", "1.5", intake.EntryLine))
	w.expect(t, "a member opening", w.runWith(w.m, w.s.Revision(), rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusForbidden, string(commands.PermissionDenied))
	opened := w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1))
	w.expect(t, "open", opened, http.StatusOK, "")
	if opened.body["business_state"] != string(reconcile.Open) || fieldOf(opened, "internal") != internalComputed || fieldOf(opened, "profile") != "1" {
		t.Fatalf("%s", opened.raw)
	}
	repeat := w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1))
	if repeat.status != http.StatusOK || fieldOf(repeat, "internal") != internalComputed {
		t.Fatalf("an identical repeat: %s", repeat.raw)
	}
	w.expect(t, "a line add", w.run(w.b, rc(reconcileLineAddKind), reconRun("run-1"), lineFields("l1", "tax", "1.5")), http.StatusOK, "")
	closed := w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil)
	if closed.status != http.StatusOK || fieldOf(closed, "verdict") != reconcile.Explained {
		t.Fatalf("close: %s", closed.raw)
	}
	read := w.get(w.a, "/api/v1/reconciliation/runs/run-1")
	ready, _ := read.body["readiness"].(map[string]any)
	if read.status != http.StatusOK || ready["verdict"] != reconcile.NotReady || fmt.Sprint(ready["reasons"]) != "[lines_unchecked]" || read.body["line_standing"] != reconcile.LinesUnchecked {
		t.Fatalf("before the check: %s", read.raw)
	}
	checked := w.run(w.b, rc(reconcileLineCheck), reconRun("run-1"), map[string]string{"line": "l1"})
	if checked.status != http.StatusOK || fieldOf(checked, "checked_amount") != "1.5" {
		t.Fatalf("check: %s", checked.raw)
	}
	read = w.get(w.a, "/api/v1/reconciliation/runs/run-1")
	ready, _ = read.body["readiness"].(map[string]any)
	recorded, _ := read.body["recorded"].(map[string]any)
	if ready["verdict"] != reconcile.Ready || ready["cost"] != reconcile.Determined || read.body["line_standing"] != reconcile.LinesCurrent || recorded["reconciled"] != true {
		t.Fatalf("after the check: %s", read.raw)
	}
	list := w.get(w.a, "/api/v1/reconciliation/runs?limit=100")
	runs, _ := list.body["runs"].([]any)
	if list.status != http.StatusOK || len(runs) != 1 || runs[0].(map[string]any)["evicted"] != false || runs[0].(map[string]any)["verdict_as_recorded"] != reconcile.Explained {
		t.Fatalf("list: %s", list.raw)
	}
	w.expect(t, "a page over the bound", w.get(w.a, "/api/v1/reconciliation/runs?limit=101"), http.StatusUnprocessableEntity, "")
	w.expect(t, "a page of zero", w.get(w.a, "/api/v1/reconciliation/runs?limit=0"), http.StatusUnprocessableEntity, "")
	w.expect(t, "an unknown query name", w.get(w.a, "/api/v1/reconciliation/runs?workspace=x"), http.StatusUnprocessableEntity, "")
	w.expect(t, "a member reading", w.get(w.m, "/api/v1/reconciliation/runs/run-1"), http.StatusForbidden, string(commands.PermissionDenied))

	w.publish("doc-1b", "inv-1", 2, documentRecord("tax", "1.5", intake.EntryLine))
	read = w.get(w.a, "/api/v1/reconciliation/runs/run-1")
	ready, _ = read.body["readiness"].(map[string]any)
	recorded, _ = read.body["recorded"].(map[string]any)
	if ready["verdict"] != reconcile.NotReady || !strings.Contains(fmt.Sprint(ready["reasons"]), reconcile.InputSuperseded) || recorded["reconciled"] != true {
		t.Fatalf("the read shows live readiness, not the recorded flag: %s", read.raw)
	}

	w.publish("doc-2", "inv-2", 1, documentRecord("tax", "2", intake.EntryLine))
	w.expect(t, "open run-2", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-2", "inv-2", 1)), http.StatusOK, "")
	unexplained := w.run(w.a, rc(reconcileCloseKind), reconRun("run-2"), nil)
	if fieldOf(unexplained, "verdict") != reconcile.Unexplained {
		t.Fatalf("%s", unexplained.raw)
	}
	completed := w.run(w.a, rc(reconcileCompleteKind), reconRun("run-2"), nil)
	if completed.status != http.StatusOK || completed.body["business_state"] != string(reconcile.Open) {
		t.Fatalf("complete: %s", completed.raw)
	}
	w.expect(t, "an internal item", w.run(w.a, rc(reconcileLineAddKind), reconRun("run-2"), func() map[string]string {
		f := lineFields("l9", "tax", "2")
		f["item_type"] = string(reconcile.InternalItem)
		return f
	}()), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a rounding line", w.run(w.a, rc(reconcileLineAddKind), reconRun("run-2"), func() map[string]string {
		f := lineFields("l9", "tax", "2")
		f["category"] = string(reconcile.Rounding)
		return f
	}()), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a customer field", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, func() map[string]string {
		f := w.openFields("run-3", "inv-2", 1)
		f["customer"] = "customer-1"
		return f
	}()), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a mismatched line", w.run(w.a, rc(reconcileLineAddKind), reconRun("run-2"), lineFields("l2", "tax", "1")), http.StatusOK, "")
	mismatch := w.run(w.a, rc(reconcileLineCheck), reconRun("run-2"), map[string]string{"line": "l2"})
	w.expect(t, "a mismatched check", mismatch, http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "a closed run completed again", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusOK, "")
	w.expect(t, "complete of an explained run", w.run(w.a, rc(reconcileCompleteKind), reconRun("run-1"), nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestReconcileRefusalsExposeOnlyTheBareCode(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1, documentRecord("tax", "1.5", intake.EntryLine))
	w.expect(t, "open", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusOK, "")
	w.expect(t, "line", w.run(w.a, rc(reconcileLineAddKind), reconRun("run-1"), lineFields("l1", "tax", "1")), http.StatusOK, "")
	refused := w.run(w.a, rc(reconcileLineCheck), reconRun("run-1"), map[string]string{"line": "l1"})
	if refused.status != http.StatusUnprocessableEntity || refused.body["code"] != string(commands.InvalidStage) || refused.body["fields"] != nil ||
		strings.Contains(refused.raw, "line_mismatch") || strings.Contains(refused.raw, "mismatch") {
		t.Fatalf("a module detail reached the client: %s", refused.raw)
	}
	bad := w.openFields("run-2", "inv-1", 1)
	bad["revision"] = "0"
	invalid := w.run(w.a, rc(reconcileOpenKind), reconcileTarget, bad)
	if invalid.status != http.StatusUnprocessableEntity || invalid.body["code"] != string(commands.InvalidRequest) || fmt.Sprint(invalid.body["fields"]) != "[revision]" {
		t.Fatalf("invalid_request names its declared field: %s", invalid.raw)
	}
	missing := w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-3", "inv-none", 1))
	if missing.body["code"] != string(commands.InvalidStage) || missing.body["fields"] != nil || strings.Contains(missing.raw, "total_not_eligible") {
		t.Fatalf("%s", missing.raw)
	}
}

func TestEveryReconcileErrorMapsToItsBareCode(t *testing.T) {
	for err, want := range map[error]commands.Code{
		reconcile.ErrJournal: commands.DependencyUnavailable, reconcile.ErrNoDocuments: commands.DependencyUnavailable, reconcile.ErrNoCounted: commands.DependencyUnavailable,
		reconcile.ErrNoEvidence: commands.DependencyUnavailable, reconcile.ErrInvalid: commands.InvalidRequest, reconcile.ErrSyncRows: commands.InvalidStage,
		reconcile.ErrLimit: commands.PrerequisiteFailed, reconcile.ErrConflict: commands.RevisionConflict, reconcile.ErrPoolBalanced: commands.RevisionConflict,
		reconcile.ErrEvicted: commands.InvalidStage, reconcile.ErrScopeUndetermined: commands.InvalidStage, reconcile.ErrRejected: commands.InvalidStage,
		reconcile.ErrNotFound: commands.InvalidStage, reconcile.ErrInputsUnavailable: commands.InvalidStage, reconcile.ErrRevisionNewer: commands.InvalidStage,
		reconcile.ErrOnPremises: commands.InvalidStage, reconcile.ErrTotalNotEligible: commands.InvalidStage, reconcile.ErrNotVerified: commands.InvalidStage,
		reconcile.ErrMetadataDiffers: commands.InvalidStage, reconcile.ErrMixedPurpose: commands.InvalidStage, reconcile.ErrRunNotCounted: commands.InvalidStage,
		reconcile.ErrCountedConflict: commands.InvalidStage, reconcile.ErrSumOutside: commands.InvalidStage, reconcile.ErrCurrencyAbsent: commands.InvalidStage,
		reconcile.ErrLineMismatch: commands.InvalidStage, reconcile.ErrLineMissing: commands.InvalidStage, reconcile.ErrLineUnsupported: commands.InvalidStage,
		reconcile.ErrInputSuperseded: commands.InvalidStage, reconcile.ErrSealedBundle: commands.InvalidStage, reconcile.ErrPoolUnavailable: commands.InvalidStage,
		reconcile.ErrLinkRequired: commands.InvalidStage, fmt.Errorf("other"): commands.DependencyUnavailable,
	} {
		failure, ok := mapReconcile(err).(*commands.Failure)
		if !ok || failure.Code != want || len(failure.Fields) != 0 {
			t.Errorf("%v: %+v", err, failure)
		}
	}
	if mapReconcile(nil) != nil {
		t.Error("nil")
	}
}

func TestReconcileCommandsRefuseAnAPIClientAndANonHuman(t *testing.T) {
	w := rcSetup(t, nil)
	for _, kind := range []string{reconcileOpenKind, reconcileLineAddKind, reconcileLineCheck, reconcileCloseKind, reconcileCompleteKind} {
		h := reconcileHandler{s: w.s, kind: kind}
		for name, ctx := range map[string]commands.Context{
			"an API client":        {Workspace: SampleWorkspace, User: SampleAdmin, Client: "api-client-1", Target: reconRun("run-1")},
			"a non-human answer":   {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Target: reconRun("run-1")},
			"a rationale too long": {Workspace: SampleWorkspace, User: SampleAdmin, Client: ConsoleClient, Rationale: strings.Repeat("r", maxRationale+1)},
		} {
			w.s.domain.Lock()
			_, err := h.Apply(ctx)
			w.s.domain.Unlock()
			failure, ok := err.(*commands.Failure)
			want := commands.PermissionDenied
			if name == "a rationale too long" {
				want = commands.InvalidRequest
			}
			if !ok || failure.Code != want {
				t.Errorf("%s %s: %v", kind, name, err)
			}
		}
	}
}

func TestReconcileRightsAreSeededOnlyToTheTwoSampleAdministrators(t *testing.T) {
	w := rcSetup(t, nil)
	now := w.s.clock()
	for _, right := range gate.ReconcileRights() {
		if !w.s.holdsRight(SampleAdmin, right, now) || !w.s.holdsRight(SampleAdmin2, right, now) || w.s.holdsRight(SampleAdmin3, right, now) || w.s.holdsRight(SampleMember, right, now) {
			t.Errorf("%s holders", right)
		}
	}
	third, ok := w.as3()
	if !ok {
		t.Fatal("no third administrator session")
	}
	w.publish("doc-1", "inv-1", 1)
	w.expect(t, "the third administrator", w.run(third, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "the third administrator reading", w.get(third, "/api/v1/reconciliation/runs"), http.StatusForbidden, string(commands.PermissionDenied))
}

func TestAnotherWorkspacesRunsAreIndistinguishableFromMissingOnes(t *testing.T) {
	w := rcSetup(t, nil)
	other := &documentFixture{t: t, f: w.world, subject: w.docs.subject}
	other.subject.WorkspaceID = "workspace-b"
	other.add("b-doc", "inv-b", 1, w.scope.Provider, "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("usage", "10", intake.EntryLine))
	spec := documentRun("b-run", w.scope.Provider, "inv-b", 1)
	spec.WorkspaceID, spec.Account = "workspace-b", w.scope.Account
	if _, err := w.s.reconciliation.OpenDocument(spec, w.scope.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.reconciliation.Explain("workspace-b", "b-run", reconcile.Line{ID: "l1", Category: reconcile.Tax, Amount: "1", Currency: "USD", ItemType: reconcile.DocumentLine, Item: "usage", Evidence: "doc:1"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		kind   string
		fields map[string]string
	}{{reconcileLineAddKind, lineFields("l2", "usage", "1")}, {reconcileLineCheck, map[string]string{"line": "l1"}}, {reconcileCloseKind, nil}, {reconcileCompleteKind, nil}} {
		theirs := w.run(w.a, rc(c.kind), reconRun("b-run"), c.fields)
		missing := w.run(w.a, rc(c.kind), reconRun("never-run"), c.fields)
		if theirs.status != http.StatusForbidden || withoutRequest(theirs) != withoutRequest(missing) {
			t.Errorf("%s: %s vs %s", c.kind, theirs.raw, missing.raw)
		}
	}
	theirs, missing := w.get(w.a, "/api/v1/reconciliation/runs/b-run"), w.get(w.a, "/api/v1/reconciliation/runs/never-run")
	if theirs.status != http.StatusNotFound || withoutRequest(theirs) != withoutRequest(missing) {
		t.Errorf("read: %s vs %s", theirs.raw, missing.raw)
	}
	list := w.get(w.a, "/api/v1/reconciliation/runs")
	if strings.Contains(list.raw, "b-run") {
		t.Errorf("the list shows another workspace's run: %s", list.raw)
	}
	if view, err := w.s.reconciliation.Run("workspace-b", "b-run"); err != nil || view.Lines != 1 || view.State != reconcile.Open {
		t.Fatalf("another workspace's run changed: %+v %v", view, err)
	}
}

func TestAFailedComputationAfterOpenAnswersOpenAndMovesTheRevision(t *testing.T) {
	w := rcSetup(t, nil)
	other := &documentFixture{t: t, f: w.world, subject: w.docs.subject}
	other.subject.Scope = "acct-uncounted"
	other.add("u-doc", "inv-u", 1, w.scope.Provider, "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("usage", "10", intake.EntryLine))
	fields := w.openFields("run-u", "inv-u", 1)
	fields["account"] = "acct-uncounted"
	before := w.s.Revision()
	got := w.run(w.a, rc(reconcileOpenKind), reconcileTarget, fields)
	if got.status != http.StatusOK || got.body["business_state"] != string(reconcile.Open) || fieldOf(got, "internal") != internalPending ||
		fieldOf(got, "internal_refusal") != "run_not_counted" || got.body["result_revision"] == before {
		t.Fatalf("%s", got.raw)
	}
	if w.s.Revision() == before {
		t.Fatal("the revision did not move")
	}
	if view, err := w.s.reconciliation.Run(SampleWorkspace, "run-u"); err != nil || view.Posted != 0 {
		t.Fatalf("%+v %v", view, err)
	}
	w.expect(t, "a close without the internal side", w.run(w.a, rc(reconcileCloseKind), reconRun("run-u"), nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	again := w.run(w.a, rc(reconcileOpenKind), reconcileTarget, fields)
	if again.status != http.StatusOK || fieldOf(again, "internal") != internalPending {
		t.Fatalf("a repeat retries: %s", again.raw)
	}
}

func TestResolveAnswersUnavailableWhenTheJournalStopped(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1)
	w.expect(t, "open", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusOK, "")
	f := w.world
	f.must(f.s.reconcileJournal.Close())
	w.publish("doc-2", "inv-2", 1)
	w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-2", "inv-2", 1))
	if !f.s.reconciliation.Failed() {
		t.Fatal("the registry did not stop")
	}
	w.expect(t, "a command after the stop", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.expect(t, "a member after the stop", w.runWith(w.m, w.s.Revision(), rc(reconcileCloseKind), reconRun("run-1"), map[string]string{}), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	w.expect(t, "a read after the stop", w.get(w.a, "/api/v1/reconciliation/runs/run-1"), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.reconcileJournal = nil
}

func TestTheManifestCapIsTemporaryAtReadinessAndRefusesAtOpen(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1, documentRecord("tax", "1.5", intake.EntryLine))
	view, err := w.s.chargeProducer.intake.Manifest(w.docs.subject, w.docs.number)
	w.must(err)
	w.s.cfg.Access.ReconcileSyncRows = view.Records - 1
	w.expect(t, "open over the cap", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.s.cfg.Access.ReconcileSyncRows = view.Records
	w.expect(t, "open at the cap", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusOK, "")
	w.expect(t, "line", w.run(w.a, rc(reconcileLineAddKind), reconRun("run-1"), lineFields("l1", "tax", "1.5")), http.StatusOK, "")
	w.expect(t, "close", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusOK, "")
	w.expect(t, "check", w.run(w.a, rc(reconcileLineCheck), reconRun("run-1"), map[string]string{"line": "l1"}), http.StatusOK, "")
	if ready, err := w.s.reconciliation.Readiness(SampleWorkspace, "run-1"); err != nil || ready.Verdict != reconcile.Ready {
		t.Fatalf("%+v %v", ready, err)
	}
	w.s.cfg.Access.ReconcileSyncRows = view.Records - 1
	ready, err := w.s.reconciliation.Readiness(SampleWorkspace, "run-1")
	if err != nil || ready.Verdict != reconcile.NotReady || fmt.Sprint(ready.Reasons) != "[inputs_unavailable]" {
		t.Fatalf("over the cap at readiness: %+v %v", ready, err)
	}
	if standing, err := w.s.reconciliation.LineStanding(SampleWorkspace, "run-1"); err != nil || standing != reconcile.InputsUnavailable {
		t.Fatal(standing, err)
	}
	w.s.cfg.Access.ReconcileSyncRows = view.Records
	if ready, err := w.s.reconciliation.Readiness(SampleWorkspace, "run-1"); err != nil || ready.Verdict != reconcile.Ready {
		t.Fatalf("back under the cap: %+v %v", ready, err)
	}
}

func TestOneReadinessReadScansTheManifestOnce(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1, documentRecord("tax", "1", intake.EntryLine), documentRecord("support", "2", intake.EntryLine), documentRecord("credit", "3", intake.EntryLine))
	w.expect(t, "open", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusOK, "")
	for index, item := range []string{"tax", "support", "credit"} {
		w.expect(t, item, w.run(w.a, rc(reconcileLineAddKind), reconRun("run-1"), lineFields(fmt.Sprintf("l%d", index), item, fmt.Sprint(index+1))), http.StatusOK, "")
	}
	w.expect(t, "close", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusOK, "")
	for index := range 3 {
		w.expect(t, "check", w.run(w.a, rc(reconcileLineCheck), reconRun("run-1"), map[string]string{"line": fmt.Sprintf("l%d", index)}), http.StatusOK, "")
	}
	memo := w.s.reconcileMemo
	memo.mu.Lock()
	memo.held = false
	before := memo.scans
	memo.mu.Unlock()
	if ready, err := w.s.reconciliation.Readiness(SampleWorkspace, "run-1"); err != nil || ready.Verdict != reconcile.Ready {
		t.Fatalf("%+v %v", ready, err)
	}
	memo.mu.Lock()
	scans := memo.scans - before
	memo.mu.Unlock()
	if scans != 1 {
		t.Fatalf("one readiness read scanned the manifest %d times", scans)
	}
}

func TestTheMemoNeverCrossesWorkspaces(t *testing.T) {
	w := rcSetup(t, nil)
	mine := &documentFixture{t: t, f: w.world, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: "aws", Scope: "acct-1", Period: "2026-10", Purpose: intake.PurposeDocument}}
	theirs := &documentFixture{t: t, f: w.world, subject: mine.subject}
	theirs.subject.WorkspaceID = "workspace-b"
	mine.add("a-doc", "inv-1", 1, "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("line", "10", intake.EntryLine))
	theirs.add("b-doc", "inv-1", 1, "aws", "7", documentRecord("total", "7", intake.EntryTotal), documentRecord("line", "7", intake.EntryLine))
	if mine.number != theirs.number {
		t.Fatalf("the manifests differ in number: %d %d", mine.number, theirs.number)
	}
	documents := reconcileDocuments{s: w.s, memo: w.s.reconcileMemo}
	ref := reconcile.DocumentRef{Issuer: "aws", Account: "acct-1", Document: "inv-1", Period: "2026-10", Revision: 1, Currency: "USD"}
	w.s.domain.RLock()
	defer w.s.domain.RUnlock()
	for range 2 {
		a, errA := documents.Line(SampleWorkspace, ref, "line")
		b, errB := documents.Line("workspace-b", ref, "line")
		if errA != nil || errB != nil || a.Amount != "10" || b.Amount != "7" || a.Artifact != "a-doc" || b.Artifact != "b-doc" {
			t.Fatalf("%+v %v %+v %v", a, errA, b, errB)
		}
	}
}

func TestConcurrentOpensAdmitExactlyTheRunLimit(t *testing.T) {
	w := rcSetup(t, func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.ReconcileRuns = 10
	})
	for index := range 12 {
		w.publish(fmt.Sprintf("doc-%d", index), fmt.Sprintf("inv-%d", index), 1)
	}
	var mu sync.Mutex
	outcomes := map[string]int{}
	var group sync.WaitGroup
	for index := range 12 {
		group.Add(1)
		go func() {
			defer group.Done()
			w.s.domain.RLock()
			defer w.s.domain.RUnlock()
			spec := documentRun(fmt.Sprintf("run-%d", index), w.scope.Provider, fmt.Sprintf("inv-%d", index), 1)
			spec.Account = w.scope.Account
			_, err := w.s.reconciliation.OpenDocument(spec, w.scope.Period)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				outcomes["opened"]++
			case errors.Is(err, reconcile.ErrLimit):
				outcomes["limit"]++
			default:
				outcomes[err.Error()]++
			}
		}()
	}
	group.Wait()
	if outcomes["opened"] != 10 || outcomes["limit"] != 2 {
		t.Fatalf("%v", outcomes)
	}
	w.publish("doc-x", "inv-x", 1)
	w.expect(t, "a command over the limit", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-x", "inv-x", 1)), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if ids, err := w.s.reconciliation.RunIDs(SampleWorkspace); err != nil || len(ids) != 10 {
		t.Fatal(len(ids), err)
	}
}

func TestAnEvictedRunReadsAsATombstone(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1)
	w.expect(t, "open", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusOK, "")
	w.expect(t, "close", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusOK, "")
	r := w.s.reconciliation
	w.must(r.Void(SampleWorkspace, "run-1", reconcile.VoidedBy))
	if _, err := r.Evict(w.s.clock().AddDate(20, 0, 0), 24*60*60*1e9, func(reconcile.Held) bool { return false }); err != nil {
		t.Fatal(err)
	}
	read := w.get(w.a, "/api/v1/reconciliation/runs/run-1")
	stone, _ := read.body["tombstone"].(map[string]any)
	if read.status != http.StatusOK || read.body["evicted"] != true || stone["state"] != string(reconcile.Voided) || read.body["readiness"] != nil {
		t.Fatalf("%s", read.raw)
	}
	list := w.get(w.a, "/api/v1/reconciliation/runs")
	runs, _ := list.body["runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["evicted"] != true {
		t.Fatalf("%s", list.raw)
	}
	w.expect(t, "a command on an evicted run", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

type manifestSnapshot struct {
	content string
	records string
}

func snapshotManifest(t *testing.T, r *intake.Registry, at intake.Subject, number uint64) manifestSnapshot {
	t.Helper()
	view, err := r.Manifest(at, number)
	if err != nil {
		t.Fatal(err)
	}
	records, err := r.Records(at, number, 0, view.Records+1)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	return manifestSnapshot{content: view.Content, records: string(data)}
}

func TestAPublishedManifestNumberNeverChanges(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	d := linkedDocuments(t, f)
	d.publishRevision("doc-1", 1)
	number := d.number
	r := f.s.chargeProducer.intake
	want := snapshotManifest(t, r, d.subject, number)
	check := func(step string, r *intake.Registry) {
		t.Helper()
		if got := snapshotManifest(t, r, d.subject, number); got != want {
			t.Fatalf("after %s manifest %d changed:\n%+v\n%+v", step, number, want, got)
		}
	}
	d.publishRevision("doc-2", 2)
	if d.number == number {
		t.Fatal("no newer manifest was published")
	}
	check("publishing a newer manifest", r)
	typo := intake.Spec{ID: "doc-typo", Subject: d.subject, Document: "inv-1", Kind: intake.LocatorKeys, Revision: 999, Bytes: hexOf("doc-typo"), Role: intake.Original,
		Holds: intake.Rows, Chunks: 1, Rows: 1, Sums: map[string]string{"USD": "3"}, Totals: intake.CallerComputed, Size: 100, Expanded: 200, Location: "store:doc-typo",
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Sender: "aws", Recipient: d.subject.Scope, OriginalNumber: "inv-1",
		StatedTotals: map[string]string{"USD": "3"}, Uploader: intake.Actor{ID: "uploader:1", Kind: intake.Human}}
	if _, _, err := r.Register(typo); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Stage(SampleWorkspace, typo.ID, 1, []intake.Record{documentRecord("total", "3", intake.EntryTotal)}); err != nil {
		t.Fatal(err)
	}
	check("staging more", r)
	f.must(r.Abandon(SampleWorkspace, typo.ID, intake.Superseded))
	if _, err := r.WithdrawRevision(SampleWorkspace, "inv-1", 999); err != nil {
		t.Fatal(err)
	}
	check("withdrawing a revision", r)
	f.must(r.MarkUnavailable(SampleWorkspace, "doc-1-doc"))
	check("marking the artifact unavailable", r)
	f.must(r.Reattach(SampleWorkspace, "doc-1-doc", hexOf("doc-1-doc")))
	check("reattaching the artifact", r)
	f.must(f.s.Close())
	for restart := 1; restart <= 2; restart++ {
		g := setupWith(t, func(c *Config) { c.Data = dir })
		check(fmt.Sprintf("restart %d", restart), g.s.chargeProducer.intake)
		f.must(g.s.Close())
	}
}

func TestTheMemoIsBypassedWhenTheManifestContentDiffers(t *testing.T) {
	w := rcSetup(t, nil)
	d := &documentFixture{t: t, f: w.world, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: "aws", Scope: "acct-1", Period: "2026-10", Purpose: intake.PurposeDocument}}
	d.add("a-doc", "inv-1", 1, "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("line", "10", intake.EntryLine))
	view, err := w.s.chargeProducer.intake.Manifest(d.subject, d.number)
	w.must(err)
	memo := w.s.reconcileMemo
	forged := []intake.ManifestRecord{{Key: "line", Document: "inv-1", Artifact: "a-doc", Amount: "99", Currency: "USD", Entry: intake.EntryLine, Digest: "forged"}}
	memo.keep(memoKey{subject: d.subject, number: d.number, content: "other-content", document: "inv-1"}, forged)
	documents := reconcileDocuments{s: w.s, memo: memo}
	ref := reconcile.DocumentRef{Issuer: "aws", Account: "acct-1", Document: "inv-1", Period: "2026-10", Revision: 1, Currency: "USD"}
	w.s.domain.RLock()
	got, err := documents.Line(SampleWorkspace, ref, "line")
	w.s.domain.RUnlock()
	if err != nil || got.Amount != "10" {
		t.Fatalf("a memo entry of other content was used: %+v %v", got, err)
	}
	memo.mu.Lock()
	key := memo.key
	memo.mu.Unlock()
	if key.content != view.Content {
		t.Fatalf("the memo was not replaced: %+v", key)
	}
	memo.keep(memoKey{subject: d.subject, number: d.number, content: view.Content, document: "inv-1"}, forged)
	w.s.domain.RLock()
	hit, err := documents.Line(SampleWorkspace, ref, "line")
	w.s.domain.RUnlock()
	if err != nil || hit.Amount != "99" {
		t.Fatalf("the same content did not hit the memo: %+v %v", hit, err)
	}
}

func TestInternalRefusalsUseAnAllowlist(t *testing.T) {
	for err, want := range map[error]string{
		reconcile.ErrRunNotCounted: "run_not_counted", reconcile.ErrCountedConflict: "counted_conflict", reconcile.ErrInputsUnavailable: "inputs_unavailable",
		reconcile.ErrInputSuperseded: "input_superseded", reconcile.ErrSumOutside: "sum_outside_profile", reconcile.ErrCurrencyAbsent: "internal_currency_absent",
		reconcile.ErrSyncRows: "sync_rows_exceeded", reconcile.ErrLimit: "refused", reconcile.ErrRejected: "refused", errors.New("x: line_mismatch"): "refused",
		fmt.Errorf("%w: unexpected_detail", reconcile.ErrRejected): "refused",
	} {
		if got := reconcileReason(err); got != want {
			t.Errorf("%v: %s", err, got)
		}
	}
}
