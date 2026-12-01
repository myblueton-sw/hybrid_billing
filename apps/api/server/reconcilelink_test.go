package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

type reconciledRun struct {
	id       string
	customer string
	period   string
	document *documentFixture
	spec     reconcile.RunSpec
}

func readyReconciliation(t *testing.T, f world, id, document string, revision int) reconciledRun {
	t.Helper()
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
	if err != nil {
		t.Fatal(err)
	}
	var amounts []string
	for _, row := range rows.Rows {
		amounts = append(amounts, row.Amount)
	}
	total, ok := reconcile.SumAmounts(p.sourceProfile, amounts)
	if !ok {
		t.Fatal("sum")
	}
	d := &documentFixture{t: t, f: f, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: scope.Provider, Scope: scope.Account, Period: scope.Period, Purpose: intake.PurposeDocument}}
	d.add(id+"-doc", document, uint64(revision), scope.Provider, total, documentRecord("total", total, intake.EntryTotal), documentRecord("line", total, intake.EntryLine))
	spec := reconcile.RunSpec{WorkspaceID: SampleWorkspace, ID: id, Basis: reconcile.ProviderDocument, Issuer: scope.Provider, Account: scope.Account, Document: document, Revision: revision,
		Currency: "USD", Input: "manifest:1", Parts: 1, Rounding: "0"}
	r := f.s.reconciliation
	if _, err := r.OpenDocument(spec, scope.Period); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ComputeInternal(SampleWorkspace, id); err != nil {
		t.Fatal(err)
	}
	if _, verdict, err := r.Close(SampleWorkspace, id); err != nil || verdict != reconcile.Explained {
		t.Fatal(verdict, err)
	}
	if ready, err := r.Readiness(SampleWorkspace, id); err != nil || ready.Verdict != reconcile.Ready {
		t.Fatalf("%+v %v", ready, err)
	}
	return reconciledRun{id: id, customer: owned.Scope.Customer, period: owned.Binding.Period, document: d, spec: spec}
}

func (run reconciledRun) link(t *testing.T, f world, workspace, customer, period string) error {
	t.Helper()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	_, err := f.s.linkReconciliationLocked(workspace, run.id, customer, period)
	return err
}

func TestAReadyRunIsLinkedSealedAndProtectedFromCorrection(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	run := readyReconciliation(t, f, "rec-2", "inv-r", 2)
	if err := run.link(t, f, SampleWorkspace, "another-customer", run.period); !errors.Is(err, errBillingMismatch) {
		t.Fatalf("another customer: %v", err)
	}
	if err := run.link(t, f, SampleWorkspace, run.customer, "2099-01"); !errors.Is(err, errBillingMismatch) {
		t.Fatalf("another period: %v", err)
	}
	if err := run.link(t, f, otherSpace, run.customer, run.period); !errors.Is(err, reconcile.ErrNotFound) {
		t.Fatalf("another workspace: %v", err)
	}
	if err := run.link(t, f, SampleWorkspace, run.customer, run.period); err != nil {
		t.Fatal(err)
	}
	if links, err := f.s.reconciliation.BillingLinks(otherSpace, run.customer, run.period); err != nil || len(links) != 0 {
		t.Fatal("another workspace sees the link", links, err)
	}
	f.ok(t, "approve", approveCharge(t, f, requester, decider, "charge-one", digest, nil), approvals.StateApproved, "")
	id := bundleID(SampleWorkspace, "charge-one")
	reconciled := ""
	for _, item := range bundleItems(t, f.s.preserve, id) {
		if item.Role == evidence.Reconciliation {
			reconciled = item.Artifact
		}
	}
	links, err := f.s.reconciliation.BillingLinks(SampleWorkspace, run.customer, run.period)
	if err != nil || len(links) != 1 || links[0].Artifact != reconciled || len(links[0].Bundles) != 1 || links[0].Bundles[0] != id {
		t.Fatalf("the bundle does not name the reconciliation: %q %+v %v", reconciled, links, err)
	}
	if seen, err := f.s.preserve.registry.Inspect(SampleWorkspace, id); err != nil || seen.Verdict != evidence.Reproducible {
		t.Fatalf("the reconciliation item breaks reproduction: %+v %v", seen, err)
	}
	if _, err := f.s.reconciliation.ProposeCorrection(SampleWorkspace, reconcile.Correction{Issuer: run.spec.Issuer, Account: run.spec.Account, Document: run.spec.Document, From: 2, To: 1}, "alice"); !errors.Is(err, reconcile.ErrSealedBundle) {
		t.Fatalf("a correction touching a sealed run: %v", err)
	}
}

func TestCaptureIsRefusedWhenALinkedRunIsNoLongerReady(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	run := readyReconciliation(t, f, "rec-1", "inv-r", 1)
	if err := run.link(t, f, SampleWorkspace, run.customer, run.period); err != nil {
		t.Fatal(err)
	}
	run.document.add("rec-1-doc-b", "inv-r", 2, run.spec.Issuer, "1", documentRecord("total", "1", intake.EntryTotal), documentRecord("line", "1", intake.EntryLine))
	if ready, _ := f.s.reconciliation.Readiness(SampleWorkspace, run.id); ready.Verdict == reconcile.Ready {
		t.Fatal("a newer document revision left the run ready")
	}
	f.code(t, "a linked run that is no longer ready", approveCharge(t, f, requester, decider, "charge-one", digest, nil), 409, string(commands.EvidenceStale))
	if v, _ := f.s.approvals.RequestOf(SampleWorkspace, "charge-one"); v.State != approvals.StatePending {
		t.Fatalf("a refused seal recorded a decision: %s", v.State)
	}
	if _, err := f.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-one")); err != evidence.ErrNotFound {
		t.Fatalf("a refused seal wrote a bundle: %v", err)
	}
	if links, _ := f.s.reconciliation.BillingLinks(SampleWorkspace, run.customer, run.period); len(links) != 1 || len(links[0].Bundles) != 0 {
		t.Fatal("a refused seal marked the run", links)
	}
}

func TestAnUnmarkedSealedBundleStillRefusesTheCorrection(t *testing.T) {
	f := setup(t, SeedSample).ready()
	run := readyReconciliation(t, f, "rec-2", "inv-r", 2)
	if err := run.link(t, f, SampleWorkspace, run.customer, run.period); err != nil {
		t.Fatal(err)
	}
	links, err := f.s.reconciliation.BillingLinks(SampleWorkspace, run.customer, run.period)
	if err != nil || len(links) != 1 {
		t.Fatal(links, err)
	}
	fix := reconcile.Correction{Issuer: run.spec.Issuer, Account: run.spec.Account, Document: run.spec.Document, From: 2, To: 1}
	if _, err := f.s.reconciliation.ProposeCorrection(SampleWorkspace, fix, "alice"); err != nil {
		t.Fatal(err)
	}
	keepBundle(t, f.s.preserve, SampleWorkspace, "crashed", "ft-crashed", f.s.clock().AddDate(1, 0, 0), func(spec *evidence.BundleSpec) {
		spec.Customer, spec.Period = run.customer, run.period
		spec.Items = append(spec.Items, evidence.Item{Role: evidence.Reconciliation, Artifact: links[0].Artifact})
	})
	if again, _ := f.s.reconciliation.BillingLinks(SampleWorkspace, run.customer, run.period); len(again[0].Bundles) != 0 {
		t.Fatal("the crash case must have no mark")
	}
	if _, err := f.s.reconciliation.ApproveCorrection(SampleWorkspace, fix, "bob", func(string) bool { return true }); !errors.Is(err, reconcile.ErrSealedBundle) {
		t.Fatalf("a bundle sealed without its mark: %v", err)
	}
	if err := f.s.reconciliation.WithdrawCorrection(SampleWorkspace, fix, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.reconciliation.ProposeCorrection(SampleWorkspace, fix, "alice"); !errors.Is(err, reconcile.ErrSealedBundle) {
		t.Fatalf("a new proposal: %v", err)
	}
}

func TestEveryBillingLinkFollowsALiveReadinessCheck(t *testing.T) {
	f := setup(t, SeedSample).ready()
	run := readyReconciliation(t, f, "rec-1", "inv-r", 1)
	run.document.add("rec-1-doc-b", "inv-r", 2, run.spec.Issuer, "1", documentRecord("total", "1", intake.EntryTotal), documentRecord("line", "1", intake.EntryLine))
	if err := run.link(t, f, SampleWorkspace, run.customer, run.period); !errors.Is(err, errNotReconciled) {
		t.Fatalf("a run that is no longer ready: %v", err)
	}
	if links, _ := f.s.reconciliation.BillingLinks(SampleWorkspace, run.customer, run.period); len(links) != 0 {
		t.Fatal("a refused link was written", links)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	callers := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		count := strings.Count(text, ".LinkBilling(")
		callers += count
		if count == 0 {
			continue
		}
		at := strings.Index(text, ".LinkBilling(")
		readiness := strings.LastIndex(text[:at], "s.reconciliationBodyLocked(")
		if name != "reconcilelink.go" || count != 1 || readiness < 0 || strings.LastIndex(text[:at], "\nfunc ") > readiness {
			t.Fatalf("%s calls LinkBilling without a live readiness check before it in the same function", name)
		}
	}
	if callers != 1 {
		t.Fatalf("%d LinkBilling callers", callers)
	}
}
