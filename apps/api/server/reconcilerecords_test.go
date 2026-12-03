package server

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func (w rcWorld) documentPath(document string) string {
	return "/api/v1/reconciliation/documents?" + url.Values{"issuer": {w.scope.Provider}, "account": {w.scope.Account}, "document": {document}}.Encode()
}

func (w rcWorld) refusals(t *testing.T, run string) (string, string) {
	t.Helper()
	read := w.get(w.a, "/api/v1/reconciliation/runs/"+run)
	refusals, ok := read.body["refusals"].(map[string]any)
	if read.status != http.StatusOK || !ok {
		t.Fatalf("%s: %s", run, read.raw)
	}
	return fmt.Sprint(refusals["void"]), fmt.Sprint(refusals["correction"])
}

func (w rcWorld) locked(t *testing.T, do func(r *reconcile.Registry) error) {
	t.Helper()
	w.s.domain.Lock()
	err := do(w.s.reconciliation)
	w.s.domain.Unlock()
	w.must(err)
}

func TestTheRunSubreadsShowPartsLinesAndCloses(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1, documentRecord("tax", "1.5", intake.EntryLine))
	w.expect(t, "open", w.run(w.a, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-1", "inv-1", 1)), http.StatusOK, "")
	w.expect(t, "a line", w.run(w.b, rc(reconcileLineAddKind), reconRun("run-1"), lineFields("l1", "tax", "1.5")), http.StatusOK, "")
	for _, path := range []string{"parts", "lines"} {
		w.expect(t, path+" of an open run", w.get(w.a, "/api/v1/reconciliation/runs/run-1/"+path), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	}
	if closes := w.get(w.a, "/api/v1/reconciliation/runs/run-1/closes"); closes.status != http.StatusOK || fmt.Sprint(closes.body["closes"]) != "[]" {
		t.Fatalf("closes of an open run: %s", closes.raw)
	}
	w.expect(t, "close", w.run(w.a, rc(reconcileCloseKind), reconRun("run-1"), nil), http.StatusOK, "")
	view, err := w.s.reconciliation.Run(SampleWorkspace, "run-1")
	w.must(err)
	parts := w.get(w.a, "/api/v1/reconciliation/runs/run-1/parts?limit=100")
	rows, _ := parts.body["parts"].([]any)
	if parts.status != http.StatusOK || len(rows) != view.Posted || fmt.Sprint(parts.body["total"]) != fmt.Sprint(view.Posted) || rows[0].(map[string]any)["currency"] != "USD" {
		t.Fatalf("parts: %s", parts.raw)
	}
	lines := w.get(w.a, "/api/v1/reconciliation/runs/run-1/lines")
	listed, _ := lines.body["lines"].([]any)
	if lines.status != http.StatusOK || len(listed) != 1 || listed[0].(map[string]any)["line"] != "l1" || listed[0].(map[string]any)["check_as_recorded"] != nil {
		t.Fatalf("lines before the check: %s", lines.raw)
	}
	w.expect(t, "check", w.run(w.b, rc(reconcileLineCheck), reconRun("run-1"), map[string]string{"line": "l1"}), http.StatusOK, "")
	lines = w.get(w.a, "/api/v1/reconciliation/runs/run-1/lines?after=0&limit=1")
	listed, _ = lines.body["lines"].([]any)
	check, _ := listed[0].(map[string]any)["check_as_recorded"].(map[string]any)
	if check["amount"] != "1.5" || check["item"] != "tax" {
		t.Fatalf("lines after the check: %s", lines.raw)
	}
	if beyond := w.get(w.a, "/api/v1/reconciliation/runs/run-1/lines?after=5"); beyond.status != http.StatusOK || fmt.Sprint(beyond.body["lines"]) != "[]" {
		t.Fatalf("a page beyond the end: %s", beyond.raw)
	}
	closes := w.get(w.a, "/api/v1/reconciliation/runs/run-1/closes")
	recorded, _ := closes.body["closes"].([]any)
	if closes.status != http.StatusOK || len(recorded) != 1 || recorded[0].(map[string]any)["verdict_as_recorded"] != reconcile.Explained {
		t.Fatalf("closes: %s", closes.raw)
	}
	for _, path := range []string{"parts", "lines"} {
		base := "/api/v1/reconciliation/runs/run-1/" + path
		w.expect(t, path+" at limit 0", w.get(w.a, base+"?limit=0"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
		w.expect(t, path+" at limit 101", w.get(w.a, base+"?limit=101"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
		w.expect(t, path+" at limit 100", w.get(w.a, base+"?limit=100"), http.StatusOK, "")
		w.expect(t, path+" with a negative after", w.get(w.a, base+"?after=-1"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
		w.expect(t, path+" with an unknown name", w.get(w.a, base+"?workspace=workspace-b"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	w.expect(t, "closes with a page", w.get(w.a, "/api/v1/reconciliation/runs/run-1/closes?limit=1"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	for _, path := range []string{"parts", "lines", "closes"} {
		w.expect(t, "a member reading "+path, w.get(w.m, "/api/v1/reconciliation/runs/run-1/"+path), http.StatusForbidden, string(commands.PermissionDenied))
		missing := w.do(http.MethodGet, "/api/v1/reconciliation/runs/run-1/"+path, "", func(r *http.Request) { r.AddCookie(w.a.cookie) })
		if missing.status != http.StatusForbidden {
			t.Errorf("%s without the CSRF header: %s", path, missing.raw)
		}
	}
}

func TestAnotherWorkspacesRecordsReadAsMissing(t *testing.T) {
	w := rcSetup(t, nil)
	other := &documentFixture{t: t, f: w.world, subject: w.docs.subject}
	other.subject.WorkspaceID = "workspace-b"
	other.add("b-doc", "inv-b", 1, w.scope.Provider, "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("usage", "10", intake.EntryLine))
	spec := documentRun("b-run", w.scope.Provider, "inv-b", 1)
	spec.WorkspaceID, spec.Account = "workspace-b", w.scope.Account
	w.locked(t, func(r *reconcile.Registry) error {
		_, err := r.OpenDocument(spec, w.scope.Period)
		return err
	})
	for _, path := range []string{"", "/parts", "/lines", "/closes"} {
		theirs, missing := w.get(w.a, "/api/v1/reconciliation/runs/b-run"+path), w.get(w.a, "/api/v1/reconciliation/runs/never-run"+path)
		if theirs.status != http.StatusNotFound || withoutRequest(theirs) != withoutRequest(missing) {
			t.Errorf("%s: %s vs %s", path, theirs.raw, missing.raw)
		}
	}
	theirs, missing := w.get(w.a, w.documentPath("inv-b")), w.get(w.a, w.documentPath("inv-none"))
	if theirs.status != http.StatusNotFound || withoutRequest(theirs) != withoutRequest(missing) {
		t.Errorf("documents: %s vs %s", theirs.raw, missing.raw)
	}
}

func TestAnEvictedRunsSubreadsAnswerItsTombstone(t *testing.T) {
	w := rcSetup(t, nil)
	w.publish("doc-1", "inv-1", 1)
	w.closedRun(t, "run-1", "inv-1", 1)
	r := w.s.reconciliation
	w.must(r.Void(SampleWorkspace, "run-1", reconcile.VoidedBy))
	if _, err := r.Evict(w.s.clock().AddDate(20, 0, 0), 24*60*60*1e9, func(reconcile.Held) bool { return false }); err != nil {
		t.Fatal(err)
	}
	whole := w.get(w.a, "/api/v1/reconciliation/runs/run-1")
	if whole.body["server_revision"] == nil {
		t.Fatalf("the tombstone read has no server revision: %s", whole.raw)
	}
	delete(whole.body, "server_revision")
	for _, path := range []string{"/parts", "/lines", "/closes"} {
		read := w.get(w.a, "/api/v1/reconciliation/runs/run-1"+path)
		stone, _ := read.body["tombstone"].(map[string]any)
		if read.status != http.StatusOK || read.body["evicted"] != true || stone["state"] != string(reconcile.Voided) || withoutRequest(read) != withoutRequest(whole) {
			t.Errorf("%s: %s", path, read.raw)
		}
	}
	document := w.get(w.a, w.documentPath("inv-1"))
	if document.status != http.StatusOK || fmt.Sprint(document.body["current_runs"]) != "[]" {
		t.Fatalf("the document of an evicted voided run: %s", document.raw)
	}
}

type fixedPools struct{ total string }

func (p fixedPools) Allocation(workspaceID string, ref reconcile.PoolRef) (reconcile.PoolAllocation, error) {
	return reconcile.PoolAllocation{Ref: ref, Currency: "USD", Amount: p.total, Final: true, Shares: []reconcile.PoolShare{{Target: "team-a", Bearer: "customer", Amount: p.total}}}, nil
}

func TestTheReadsExplainEveryVoidAndCorrectionRefusal(t *testing.T) {
	w := approvalWorld(t)
	if void, correction := w.refusals(t, "run-2"); void != "[]" || correction != "[]" {
		t.Fatalf("a plain run: %s %s", void, correction)
	}
	if void, correction := w.refusals(t, "run-1"); void != "[]" || correction != "["+reconcile.RefusedSuperseded+"]" {
		t.Fatalf("a superseded run: %s %s", void, correction)
	}
	w.locked(t, func(r *reconcile.Registry) error {
		_, err := r.LinkBilling(SampleWorkspace, "run-2", reconcile.BillingRecord{Customer: "cust-1", Period: w.scope.Period, Artifact: "rc-2"})
		return err
	})
	read := w.get(w.a, "/api/v1/reconciliation/runs/run-2")
	link, _ := read.body["billing_link"].(map[string]any)
	if link["artifact"] != "rc-2" || link["sealed_as_recorded"] != false {
		t.Fatalf("the billing link: %s", read.raw)
	}
	stages := []struct {
		name, void, correction string
		change                 func(r *reconcile.Registry) error
	}{
		{"linked", "[billing_linked]", "[billing_linked]", nil},
		{"sealed", "[sealed_bundle billing_linked]", "[sealed_bundle billing_linked]", func(r *reconcile.Registry) error { return r.MarkSealed(SampleWorkspace, "run-2", "bundle-1") }},
	}
	for _, stage := range stages {
		if stage.change != nil {
			w.locked(t, stage.change)
		}
		void, correction := w.refusals(t, "run-2")
		if void != stage.void || correction != stage.correction {
			t.Fatalf("%s: %s %s", stage.name, void, correction)
		}
		w.expect(t, stage.name+" void", w.run(w.a, rc(reconcileVoidPropose), reconRun("run-2"), operatorVoid), http.StatusUnprocessableEntity, string(commands.InvalidStage))
		w.expect(t, stage.name+" correction", w.run(w.a, rc(reconcileCorrectPropose), reconcileTarget, w.correctionFields("inv-1", 2, 1)), http.StatusUnprocessableEntity,
			string(commands.InvalidStage))
	}
	document := w.get(w.a, w.documentPath("inv-1"))
	blockers, _ := document.body["correction_blockers"].(map[string]any)
	if document.status != http.StatusOK || fmt.Sprint(document.body["current_revision"]) != "2" || fmt.Sprint(blockers["total"]) != "2" ||
		fmt.Sprint(blockers["runs"]) != "[map[evicted:false reasons:[superseded] revision:1 run:run-1] map[evicted:false reasons:[sealed_bundle billing_linked] revision:2 run:run-2]]" {
		t.Fatalf("the document read: %s", document.raw)
	}
	if read := w.get(w.a, "/api/v1/reconciliation/runs/run-2"); read.body["billing_link"].(map[string]any)["sealed_as_recorded"] != true {
		t.Fatalf("the recorded seal: %s", read.raw)
	}
}

func TestTheReadsExplainACitedRun(t *testing.T) {
	w := rcSetup(t, nil)
	if w.s.preserve == nil {
		t.Fatal("no preservation registry")
	}
	cited := readyReconciliation(t, w.world, "rec-cited", "inv-cited", 2)
	w.must(cited.link(t, w.world, SampleWorkspace, cited.customer, cited.period))
	links, err := w.s.reconciliation.BillingLinks(SampleWorkspace, cited.customer, cited.period)
	if err != nil || len(links) != 1 {
		t.Fatal(links, err)
	}
	keepBundle(t, w.s.preserve, SampleWorkspace, "crashed", "ft-crashed", w.s.clock().AddDate(1, 0, 0), func(spec *evidence.BundleSpec) {
		spec.Customer, spec.Period = cited.customer, cited.period
		spec.Items = append(spec.Items, evidence.Item{Role: evidence.Reconciliation, Artifact: links[0].Artifact})
	})
	if void, correction := w.refusals(t, "rec-cited"); void != "[cited_by_sealed_bundle billing_linked]" || correction != "[cited_by_sealed_bundle billing_linked]" {
		t.Fatalf("a cited run: %s %s", void, correction)
	}
	if read := w.get(w.a, "/api/v1/reconciliation/runs/rec-cited"); read.body["billing_link"].(map[string]any)["sealed_as_recorded"] != false {
		t.Fatalf("the cited run has no recorded seal: %s", read.raw)
	}
	w.expect(t, "a cited void", w.run(w.a, rc(reconcileVoidPropose), reconRun("rec-cited"), operatorVoid), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	fields := w.correctionFields("inv-cited", 2, 1)
	w.expect(t, "a cited correction", w.run(w.a, rc(reconcileCorrectPropose), reconcileTarget, fields), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestTheReadsExplainAPoolBalancedRun(t *testing.T) {
	w := rcSetup(t, nil)
	balanced := readyReconciliation(t, w.world, "rec-pool", "inv-pool", 2)
	view, err := w.s.reconciliation.Run(SampleWorkspace, balanced.id)
	w.must(err)
	w.must(w.s.reconciliation.UsePools(fixedPools{total: view.Spec.Total}))
	w.locked(t, func(r *reconcile.Registry) error {
		_, err := r.BalancePool(SampleWorkspace, balanced.id, reconcile.PoolRef{Kind: reconcile.CostPool, Pool: "dc-seoul", Version: 1})
		return err
	})
	read := w.get(w.a, "/api/v1/reconciliation/runs/rec-pool")
	pool, _ := read.body["pool_balance"].(map[string]any)
	if pool["pool"] != "dc-seoul" || read.body["billing_link"] != nil {
		t.Fatalf("the pool balance: %s", read.raw)
	}
	if void, correction := w.refusals(t, "rec-pool"); void != "[pool_balanced]" || correction != "[]" {
		t.Fatalf("a balanced run: %s %s", void, correction)
	}
	w.expect(t, "a balanced void", w.run(w.a, rc(reconcileVoidPropose), reconRun("rec-pool"), operatorVoid), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	fields := w.correctionFields("inv-pool", 2, 1)
	w.expect(t, "a balanced correction", w.run(w.a, rc(reconcileCorrectPropose), reconcileTarget, fields), http.StatusOK, "")
	w.expect(t, "withdraw", w.run(w.a, rc(reconcileCorrectWithdraw), reconcileTarget, fields), http.StatusOK, "")
}

func TestTheDocumentReadShowsThePendingCorrectionAndItsClosing(t *testing.T) {
	w := approvalWorld(t)
	w.expect(t, "propose", w.run(w.a, rc(reconcileCorrectPropose), reconcileTarget, w.correctionFields("inv-1", 2, 1)), http.StatusOK, "")
	document := w.get(w.a, w.documentPath("inv-1"))
	pending, _ := document.body["pending_correction"].(map[string]any)
	if pending["proposer"] != SampleAdmin || pending["state"] != string(reconcile.CorrectionProposed) || fmt.Sprint(document.body["corrections"]) != "[]" {
		t.Fatalf("a pending correction: %s", document.raw)
	}
	runs, _ := document.body["current_runs"].([]any)
	superseded, _ := document.body["superseded"].(map[string]any)
	if len(runs) != 1 || runs[0].(map[string]any)["run"] != "run-2" || fmt.Sprint(superseded["runs"]) != "[run-1]" {
		t.Fatalf("the current and superseded runs: %s", document.raw)
	}
	w.revoke(t, SampleAdmin, gate.ApproveReconciliation)
	w.expect(t, "close", w.run(w.b, rc(reconcileCorrectApprove), reconcileTarget, w.correctionFields("inv-1", 2, 1)), http.StatusOK, "")
	document = w.get(w.b, w.documentPath("inv-1"))
	history, _ := document.body["corrections"].([]any)
	if document.body["pending_correction"] != nil || len(history) != 1 || history[0].(map[string]any)["state"] != string(reconcile.CorrectionClosed) ||
		history[0].(map[string]any)["closing"] != reconcile.RequesterLostRight || history[0].(map[string]any)["closer"] != SampleAdmin2 {
		t.Fatalf("a closed correction: %s", document.raw)
	}
	w.expect(t, "a missing name", w.get(w.a, "/api/v1/reconciliation/documents?issuer=x&account=y"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "an unknown name", w.get(w.a, w.documentPath("inv-1")+"&workspace=workspace-b"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a malformed name", w.get(w.a, "/api/v1/reconciliation/documents?issuer=x&account=y&document=a%20b"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
}

func TestTheProfileIsReadOnlyInTheInstallationWorkspace(t *testing.T) {
	w := rcSetup(t, nil)
	read := w.get(w.a, "/api/v1/reconciliation/profile")
	active, _ := read.body["active"].(map[string]any)
	if read.status != http.StatusOK || fmt.Sprint(active["version"]) != "1" || active["state"] != string(reconcile.ProfileActive) || read.body["pending"] != nil {
		t.Fatalf("%s", read.raw)
	}
	w.expect(t, "propose", w.run(w.a, rc(reconcileProfilePropose), reconcileTarget, map[string]string{"base": "1", "bases": "provider_document"}), http.StatusOK, "")
	read = w.get(w.b, "/api/v1/reconciliation/profile")
	pending, _ := read.body["pending"].(map[string]any)
	if fmt.Sprint(pending["version"]) != "2" || pending["proposer"] != SampleAdmin || fmt.Sprint(pending["bases"]) != "[provider_document]" {
		t.Fatalf("the pending profile: %s", read.raw)
	}
	w.expect(t, "an unknown name", w.get(w.a, "/api/v1/reconciliation/profile?version=2"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a member", w.get(w.m, "/api/v1/reconciliation/profile"), http.StatusForbidden, string(commands.PermissionDenied))
	w.s.domain.Lock()
	boot := w.s.bootWorkspace
	w.s.bootWorkspace = "workspace-b"
	w.s.domain.Unlock()
	outside := w.get(w.a, "/api/v1/reconciliation/profile")
	w.s.domain.Lock()
	w.s.bootWorkspace = boot
	w.s.domain.Unlock()
	if outside.status != http.StatusForbidden || outside.body["code"] != string(commands.PermissionDenied) || outside.body["active"] != nil {
		t.Fatalf("a session outside the installation workspace: %s", outside.raw)
	}
}
