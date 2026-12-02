package reconcile

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

const day = 24 * time.Hour

var later = start.Add(400 * day)

func evictAll(Held) bool { return false }

type asked struct{ runs []string }

func (a *asked) keep(held Held) bool {
	a.runs = append(a.runs, held.WorkspaceID+"/"+held.Run)
	return false
}

func (h *harness) evict(keep func(Held) bool) Evicted {
	h.t.Helper()
	out, err := h.r.Evict(later, 30*day, keep)
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

func (h *harness) kept(ids ...string) {
	h.t.Helper()
	for _, id := range ids {
		if _, err := h.r.Run("ws1", id); err != nil {
			h.t.Fatalf("%s was evicted: %v", id, err)
		}
	}
}

func (h *harness) evicted(ids ...string) {
	h.t.Helper()
	for _, id := range ids {
		wantErr(h.t, second(h.r.Run("ws1", id)), ErrEvicted, id)
	}
}

func inv(id, document string, revision int) RunSpec {
	spec := rev(id, revision, "USD")
	spec.Document = document
	return spec
}

func TestEvictArgumentsAreConservative(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r1", 1, "USD"))
	if err := h.r.Void("ws1", "r1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	before := h.r.dump()
	for name, call := range map[string]func() error{
		"no time":          func() error { return second(h.r.Evict(time.Time{}, day, evictAll)) },
		"zero retention":   func() error { return second(h.r.Evict(later, 0, evictAll)) },
		"negative":         func() error { return second(h.r.Evict(later, -day, evictAll)) },
		"no keep callback": func() error { return second(h.r.Evict(later, day, nil)) },
	} {
		wantErr(t, call(), ErrInvalid, name)
	}
	h.unchanged(before, "refused evictions")
	if out := h.evict(evictAll); out.Runs != 1 {
		t.Fatal(out)
	}
	var nilRegistry *Registry
	wantErr(t, second(nilRegistry.Evict(later, day, evictAll)), ErrInvalid, "no registry")
}

func TestNothingIsEvictedBeforeItIsDue(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r1", 1, "USD"))
	if err := h.r.Void("ws1", "r1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	var a asked
	if out, err := h.r.Evict(start.Add(29*day), 30*day, a.keep); err != nil || out != (Evicted{}) || len(a.runs) != 0 {
		t.Fatal(out, err, a.runs)
	}
	if out, err := h.r.Evict(start.Add(30*day), 30*day, a.keep); err != nil || out.Runs != 1 || len(a.runs) != 1 {
		t.Fatal(out, err, a.runs)
	}
}

func TestAnOpenRunIsNeverEvicted(t *testing.T) {
	h := newHarness(t, nil)
	h.open(inv("open-1", "inv-1", 1))
	h.open(inv("reopened", "inv-2", 1))
	h.post("reopened", bill("p", "9"))
	h.close("reopened")
	if _, err := h.r.Complete("ws1", "reopened"); err != nil {
		t.Fatal(err)
	}
	h.open(inv("open-old", "inv-3", 1))
	h.open(inv("newer", "inv-3", 2))
	var a asked
	if out := h.evict(a.keep); out.Runs != 0 || len(a.runs) != 0 {
		t.Fatal(out, a.runs)
	}
	h.kept("open-1", "reopened", "open-old", "newer")
}

func TestTheCurrentRunOfASubjectIsNeverEvicted(t *testing.T) {
	h := newHarness(t, nil)
	h.open(inv("r1", "inv-1", 1))
	h.settle("r1", "9")
	notReady := priced("price-1")
	notReady.QuantityComplete = false
	h.open(notReady)
	h.open(pooled("cost-1"))
	for _, id := range []string{"r1", "price-1", "cost-1"} {
		if strings.HasPrefix(h.ready(id), Ready) {
			t.Fatal("the run should be current but not ready", id, h.ready(id))
		}
	}
	var a asked
	if out := h.evict(a.keep); out.Runs != 0 || len(a.runs) != 0 {
		t.Fatal(out, a.runs)
	}
	h.open(inv("r2", "inv-1", 2))
	h.settle("r2", "9")
	if out := h.evict(a.keep); out.Runs != 1 || len(a.runs) != 1 || a.runs[0] != "ws1/r1" {
		t.Fatal("only the superseded revision is evicted", out, a.runs)
	}
	h.kept("r2", "price-1", "cost-1")
	h.evicted("r1")
}

func TestAReadyRunIsNeverEvicted(t *testing.T) {
	h := newHarness(t, nil)
	h.open(inv("doc-ready", "inv-1", 1))
	h.settle("doc-ready", "10")
	h.open(priced("price-ready"))
	for _, id := range []string{"doc-ready", "price-ready"} {
		if !strings.HasPrefix(h.ready(id), Ready) {
			t.Fatal(id, h.ready(id))
		}
	}
	var a asked
	if out := h.evict(a.keep); out.Runs != 0 || len(a.runs) != 0 {
		t.Fatal("keep is never asked about a ready run", out, a.runs)
	}
	h.kept("doc-ready", "price-ready")
}

func TestABillingLinkOrASealedBundleKeepsTheRun(t *testing.T) {
	h := newHarness(t, nil)
	h.open(inv("linked", "inv-1", 1))
	h.settle("linked", "10")
	if _, err := h.r.LinkBilling("ws1", "linked", billed("rc-linked")); err != nil {
		t.Fatal(err)
	}
	h.open(inv("sealed", "inv-2", 1))
	h.settle("sealed", "10")
	if _, err := h.r.LinkBilling("ws1", "sealed", billed("rc-sealed")); err != nil {
		t.Fatal(err)
	}
	if err := h.r.MarkSealed("ws1", "sealed", "bundle-1"); err != nil {
		t.Fatal(err)
	}
	h.open(inv("plain", "inv-3", 1))
	h.settle("plain", "10")
	for _, document := range []string{"inv-1", "inv-2", "inv-3"} {
		h.open(inv("next-"+document, document, 2))
	}
	if err := h.r.Void("ws1", "linked", VoidedBy); err != nil {
		t.Fatal(err)
	}
	var a asked
	if out := h.evict(a.keep); out.Runs != 1 || len(a.runs) != 1 || a.runs[0] != "ws1/plain" {
		t.Fatal(out, a.runs)
	}
	h.kept("linked", "sealed")
	if links, _ := h.r.BillingLinks("ws1", "cust-1", "2026-10"); len(links) != 2 {
		t.Fatal("the billing links stay readable", links)
	}
}

func TestACitedArtifactKeepsTheRunAndAnUnreadableEvidenceRegistryEvictsNothing(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.UseDocuments(&fakeDocuments{answer: documentTotal()}); err != nil {
		t.Fatal(err)
	}
	bundles := &citedBundles{cited: map[string]bool{"ws1/artifact-1": true}}
	if err := h.r.UseSealedBundles(bundles); err != nil {
		t.Fatal(err)
	}
	void := func(workspace string, spec RunSpec) {
		t.Helper()
		if err := h.r.Void(workspace, spec.ID, VoidedBy); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.r.OpenDocument(derivedSpec("cited"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	void("ws1", derivedSpec("cited"))
	h.open(inv("plain", "inv-2", 1))
	void("ws1", inv("plain", "inv-2", 1))
	if out := h.evict(evictAll); out.Runs != 1 || bundles.calls != 1 {
		t.Fatal(out, bundles.calls)
	}
	h.kept("cited")
	h.evicted("plain")
	h.open(inv("plain-2", "inv-3", 1))
	void("ws1", inv("plain-2", "inv-3", 1))
	other := inv("plain", "inv-2", 1)
	other.WorkspaceID = "ws2"
	h.open(other)
	void("ws2", other)
	bundles.err = errors.New("evidence unavailable")
	out, err := h.r.Evict(later, 30*day, evictAll)
	wantErr(t, err, ErrInputsUnavailable, "an unreadable evidence registry")
	if out.Runs != 1 {
		t.Fatal("the other workspace is still evicted", out)
	}
	h.kept("cited", "plain-2")
	wantErr(t, second(h.r.Run("ws2", "plain")), ErrEvicted, "the other workspace")
}

func TestARecordedPoolBalanceKeepsTheRun(t *testing.T) {
	h := newHarness(t, nil)
	poolDocument(h, "doc-1", "pool-inv-1", "1000000")
	poolDocument(h, "doc-2", "pool-inv-2", "1000000")
	pools := sharedPools(t)
	publishShared(t, pools, 1, "r", true, weight("org-a", sharedpool.Organization, "60"), weight("org-b", sharedpool.Organization, "40"))
	if err := h.r.UsePools(sharedAdapter{r: pools}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.BalancePool("ws1", "doc-1", PoolRef{Kind: SharedPool, Pool: "shared-1", Version: 1, Run: "r"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"doc-1", "doc-2"} {
		if err := h.r.Void("ws1", id, VoidedBy); err != nil {
			t.Fatal(err)
		}
	}
	if out := h.evict(evictAll); out.Runs != 1 {
		t.Fatal(out)
	}
	h.kept("doc-1")
	h.evicted("doc-2")
	if stored, err := h.r.RunPool("ws1", "doc-1"); err != nil || stored == nil {
		t.Fatal(stored, err)
	}
	poolDocument(h, "doc-3", "pool-inv-3", "1000000")
	wantErr(t, second(h.r.BalancePool("ws1", "doc-3", PoolRef{Kind: SharedPool, Pool: "shared-1", Version: 1, Run: "r"})), ErrPoolBalanced, "the pool side stays balanced")
}

func TestAPendingCorrectionKeepsTheRunsOfItsDocument(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	h.open(rev("r7", 7, "USD"))
	h.settle("r7", "10")
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	var a asked
	if out := h.evict(a.keep); out.Runs != 0 || len(a.runs) != 0 {
		t.Fatal(out, a.runs)
	}
	if err := h.r.WithdrawCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	if out := h.evict(a.keep); out.Runs != 1 {
		t.Fatal(out)
	}
	h.evicted("r1")
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 1), "alice"); err != nil {
		t.Fatal("an evicted run at the target does not block", err)
	}
}

func TestCorrectionsStillSeeAnEvictedRevision(t *testing.T) {
	h := newHarness(t, nil)
	for index, revision := range []int{1, 3, 7} {
		id := []string{"r1", "r3", "r7"}[index]
		h.open(rev(id, revision, "USD"))
		h.settle(id, "10")
	}
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrRejected, "a closed run between")
	if out := h.evict(evictAll); out.Runs != 2 {
		t.Fatal(out)
	}
	h.evicted("r1", "r3")
	wantErr(t, second(h.r.ProposeCorrection("ws1", fix(7, 1), "alice")), ErrRejected, "an evicted closed run between")
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 3), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveCorrection("ws1", fix(7, 3), "bob", allowAll); err != nil {
		t.Fatal(err)
	}
	current, err := h.r.Current("ws1", "aws", "acct-1", "inv-100")
	if err != nil || current.Revision != 3 || len(current.Runs) != 0 || current.Superseded.Total != 2 || strings.Join(current.Superseded.Items, ",") != "r1,r3" {
		t.Fatalf("%+v %v", current, err)
	}
	wantErr(t, second(h.r.Open(rev("again-3", 3, "USD"))), ErrConflict, "the evicted run still holds its subject")
	if holder, err := h.r.Holder("ws1", Subject{Basis: ProviderDocument, Issuer: "aws", Account: "acct-1", Document: "inv-100", Revision: 3, Currency: "USD"}); err != nil || holder != "r3" {
		t.Fatal(holder, err)
	}
}

func TestKeepSeesTheRunIdentity(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.UseDocuments(&fakeDocuments{answer: documentTotal()}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Void("ws1", "d1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	h.open(priced("price-1"))
	if err := h.r.Void("ws1", "price-1", WrongFigures); err != nil {
		t.Fatal(err)
	}
	seen := map[string]Held{}
	keep := func(held Held) bool {
		seen[held.Run] = held
		return held.Run == "price-1"
	}
	if out := h.evict(keep); out.Runs != 1 {
		t.Fatal(out)
	}
	document := seen["d1"]
	if document.WorkspaceID != "ws1" || document.State != Voided || document.Version != 1 || document.Subject != (Subject{Basis: ProviderDocument, Issuer: "aws", Account: "acct-1", Document: "inv-100", Revision: 1, Currency: "USD"}) ||
		document.Document == nil || document.Document.Artifact != "artifact-1" || document.Document.Period != "2026-10" || !document.Changed.Equal(start) {
		t.Fatalf("%+v", document)
	}
	price := seen["price-1"]
	if price.Subject.Basis != IndependentPrice || price.Subject.Customer != "cust-1" || price.Subject.Period != "2026-10" || price.Subject.Charge != "support-plan" || price.Document != nil {
		t.Fatalf("%+v", price)
	}
	h.kept("price-1")
	h.evicted("d1")
}

func TestTombstonesKeepTheFacts(t *testing.T) {
	h, _, _, _ := countedHarness(t, 5)
	if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ComputeInternal("ws1", "d1"); err != nil {
		t.Fatal(err)
	}
	h.close("d1")
	next := derivedSpec("d2")
	next.Revision = 2
	if _, err := h.r.OpenDocument(next, "2026-10"); err != nil {
		t.Fatal(err)
	}
	h.open(rev("w7", 7, "EUR"))
	h.post("w7", Part{ID: "p", Amount: "9", Currency: "EUR", Kind: Billed, Source: "s"})
	h.explain("w7", Line{ID: "l1", Category: Tax, Amount: "0.5", Currency: "EUR", ItemType: DocumentLine, Item: "tax-1", Evidence: "doc:l1"})
	h.close("w7")
	if _, err := h.r.ProposeCorrection("ws1", fix(7, 2), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveCorrection("ws1", fix(7, 2), "bob", allowAll); err != nil {
		t.Fatal(err)
	}
	print := h.r.workspaces["ws1"].runs["d1"].print
	h.clock.advance(time.Hour)
	if out := h.evict(evictAll); out.Runs != 2 || out.Parts != 2 || out.Lines != 1 {
		t.Fatal(out)
	}
	stone, err := h.r.Tombstone("ws1", "d1")
	if err != nil || stone.ID != "d1" || len(stone.Print) != 64 || stone.Print == print || stone.State != Closed || !stone.WasClosed || stone.Verdict != Explained || !stone.Superseded || stone.Corrected ||
		stone.Subject.Revision != 1 || stone.Subject.Currency != "USD" || stone.Subject.Document != "inv-100" || stone.Total != "10" || stone.Internal != "10" || stone.Residual != "0" ||
		!stone.Counted || stone.Rows != 2 || len(stone.Digest) != 64 || stone.Artifact != "artifact-1" || stone.Content != "content-1" || !stone.Reconciled || stone.Sealed ||
		stone.Parts != 1 || stone.Closes != 1 || stone.Version != 1 || !stone.Evicted.Equal(start.Add(time.Hour)) {
		t.Fatalf("%+v %v", stone, err)
	}
	corrected, err := h.r.Tombstone("ws1", "w7")
	if err != nil || corrected.State != Voided || corrected.VoidReason != WrongRevision || !corrected.Corrected || corrected.Verdict != Unexplained || corrected.Residual != "0.5" ||
		corrected.Explained != "0.5" || corrected.Lines != 1 || corrected.Unchecked != 1 || corrected.Counted || corrected.Subject.Currency != "EUR" {
		t.Fatalf("%+v %v", corrected, err)
	}
	if _, done, err := h.r.Corrections("ws1", "aws", "acct-1", "inv-100"); err != nil || len(done) != 1 || done[0].Voided[0] != "w7" {
		t.Fatal("the correction still names the evicted run", done, err)
	}
	wantErr(t, second(h.r.Tombstone("ws1", "d2")), ErrNotFound, "a live run has no tombstone")
	wantErr(t, second(h.r.Tombstone("ws1", "none")), ErrNotFound, "an unknown run")
	wantErr(t, second(h.r.Tombstone("ws1", "")), ErrInvalid, "no id")
}

func TestAnEvictedRunAnswersEvictedAndItsIDIsNeverReused(t *testing.T) {
	h := newHarness(t, nil)
	spec := inv("r1", "inv-1", 1)
	h.open(spec)
	h.post("r1", bill("p", "9"))
	h.explain("r1", explain("l1", Tax, "0.5", "tax-1"))
	h.close("r1")
	if err := h.r.Void("ws1", "r1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	h.evict(evictAll)
	for name, call := range map[string]func() error{
		"run":       func() error { return second(h.r.Run("ws1", "r1")) },
		"readiness": func() error { return second(h.r.Readiness("ws1", "r1")) },
		"profile":   func() error { return second(h.r.RunProfile("ws1", "r1")) },
		"parts":     func() error { return second(h.r.Parts("ws1", "r1", 0, 5)) },
		"lines":     func() error { return second(h.r.Lines("ws1", "r1", 0, 5)) },
		"closes":    func() error { return second(h.r.Closes("ws1", "r1")) },
		"document":  func() error { return second(h.r.RunDocument("ws1", "r1")) },
		"counted":   func() error { return second(h.r.RunCounted("ws1", "r1")) },
		"checks": func() error {
			_, _, err := h.r.LineChecks("ws1", "r1")
			return err
		},
		"pool":     func() error { return second(h.r.RunPool("ws1", "r1")) },
		"post":     func() error { return second(h.r.Post("ws1", "r1", bill("p2", "1"))) },
		"explain":  func() error { return second(h.r.Explain("ws1", "r1", explain("l2", Tax, "1", "tax-2"))) },
		"close":    func() error { _, _, err := h.r.Close("ws1", "r1"); return err },
		"void":     func() error { return h.r.Void("ws1", "r1", VoidedBy) },
		"complete": func() error { return second(h.r.Complete("ws1", "r1")) },
		"link":     func() error { return second(h.r.LinkBilling("ws1", "r1", billed("rc-1"))) },
		"seal":     func() error { return h.r.MarkSealed("ws1", "r1", "bundle-1") },
		"open":     func() error { return second(h.r.Open(spec)) },
		"reopen":   func() error { return second(h.r.Open(inv("r1", "inv-9", 1))) },
	} {
		wantErr(t, call(), ErrEvicted, name)
	}
	wantErr(t, second(h.r.Run("ws1", "never")), ErrNotFound, "an id that never existed")
	h.open(inv("r2", "inv-1", 1))
	h.explain("r2", explain("l1", Tax, "0.5", "tax-1"))
}

func TestEvictionStaysInItsWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	h.open(rev("r1", 1, "USD"))
	if err := h.r.Void("ws1", "r1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	other := rev("r1", 1, "USD")
	other.WorkspaceID = "ws2"
	h.open(other)
	var a asked
	if out := h.evict(a.keep); out.Runs != 1 || len(a.runs) != 1 || a.runs[0] != "ws1/r1" {
		t.Fatal(out, a.runs)
	}
	if _, err := h.r.Run("ws2", "r1"); err != nil {
		t.Fatal("the other workspace keeps its run", err)
	}
	wantErr(t, second(h.r.Tombstone("ws2", "r1")), ErrNotFound, "another workspace's tombstone")
	wantErr(t, second(h.r.Tombstone("ws3", "r1")), ErrNotFound, "an unknown workspace")
	if _, err := h.r.Tombstone("ws1", "r1"); err != nil {
		t.Fatal(err)
	}
	other.ID = "r2"
	other.Revision = 2
	h.open(other)
}

func TestEvictionReleasesCapacity(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Runs, l.TotalRuns = 2, 3 })
	h.open(inv("r1", "inv-1", 1))
	h.post("r1", bill("p1", "9"))
	h.close("r1")
	h.open(inv("r2", "inv-1", 2))
	wantErr(t, second(h.r.Open(inv("r3", "inv-2", 1))), ErrLimit, "runs per workspace")
	other := inv("o1", "inv-1", 1)
	other.WorkspaceID = "ws2"
	h.open(other)
	other.ID, other.Document = "o2", "inv-2"
	wantErr(t, second(h.r.Open(other)), ErrLimit, "runs in the installation")
	out := h.evict(evictAll)
	if out.Runs != 1 || out.Parts != 1 || h.r.runs.Load() != 2 {
		t.Fatal(out, h.r.runs.Load())
	}
	h.open(inv("r3", "inv-2", 1))
	wantErr(t, second(h.r.Open(other)), ErrLimit, "the freed place was taken")
	if err := h.r.Fits(testSettings()); err != nil {
		t.Fatal(err)
	}
}

func TestEvictionReplaysFromTheJournal(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("r1", 1, "USD"))
	h.settle("r1", "10")
	h.open(rev("r2", 2, "USD"))
	h.settle("r2", "10")
	h.open(priced("price-1"))
	if err := h.r.Void("ws1", "price-1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	beforeOps := journal.ops(t)
	beforeDump := h.r.dump()
	if out := h.evict(evictAll); out.Runs != 2 {
		t.Fatal(out)
	}
	ops := journal.ops(t)
	last := ops[len(ops)-1]
	if last.Kind != OpEvict || last.Workspace != "ws1" || strings.Join(last.Gone, ",") != "price-1,r1" || len(ops) != len(beforeOps)+1 {
		t.Fatalf("%+v", last)
	}
	for _, op := range beforeOps {
		encoded, _ := json.Marshal(op)
		if strings.Contains(string(encoded), `"gone"`) {
			t.Fatal("an older record carries the new field", string(encoded))
		}
	}
	old, _, err := restart(t, h.clock, beforeOps, testSettings())
	if err != nil || old.dump() != beforeDump {
		t.Fatal("a journal without evictions replays as before", err)
	}
	restored, _, err := restart(t, h.clock, ops, testSettings())
	if err != nil || restored.dump() != h.r.dump() {
		t.Fatal("eviction replays", err)
	}
	wantErr(t, second(restored.Open(rev("r1", 1, "USD"))), ErrEvicted, "an evicted id after a restart")
	if stone, err := restored.Tombstone("ws1", "r1"); err != nil || !stone.Superseded || stone.Verdict != Explained {
		t.Fatalf("%+v %v", stone, err)
	}
	for name, change := range map[string]func(*Op){
		"the current run":  func(op *Op) { op.Gone = []string{"r2"} },
		"an unknown run":   func(op *Op) { op.Gone = []string{"r9"} },
		"no runs":          func(op *Op) { op.Gone = nil },
		"an unsorted list": func(op *Op) { op.Gone = []string{"r1", "price-1"} },
		"a repeated run":   func(op *Op) { op.Gone = []string{"r1", "r1"} },
		"another space":    func(op *Op) { op.Workspace = "ws2" },
		"a run id":         func(op *Op) { op.ID = "r1" },
	} {
		damaged := append([]Op(nil), ops...)
		copied := damaged[len(damaged)-1]
		copied.Gone = append([]string(nil), copied.Gone...)
		change(&copied)
		damaged[len(damaged)-1] = copied
		if _, _, err := restart(t, h.clock, damaged, testSettings()); !errors.Is(err, ErrJournal) {
			t.Fatalf("%s replays: %v", name, err)
		}
	}
	repeated := append(append([]Op(nil), ops...), last)
	if _, _, err := restart(t, h.clock, repeated, testSettings()); !errors.Is(err, ErrJournal) {
		t.Fatal("a repeated eviction replays", err)
	}
}

func TestAFailedEvictionRecordStopsTheRegistry(t *testing.T) {
	h, journal := journaled(t)
	h.open(rev("r1", 1, "USD"))
	if err := h.r.Void("ws1", "r1", VoidedBy); err != nil {
		t.Fatal(err)
	}
	journal.mu.Lock()
	journal.fail = true
	journal.mu.Unlock()
	wantErr(t, second(h.r.Evict(later, 30*day, evictAll)), ErrJournal, "a failed record")
	if !h.r.Failed() {
		t.Fatal("the registry keeps going")
	}
	wantErr(t, second(h.r.Open(rev("r2", 2, "USD"))), ErrJournal, "a write after the failure")
	wantErr(t, second(h.r.Evict(later, 30*day, evictAll)), ErrJournal, "an eviction after the failure")
}
