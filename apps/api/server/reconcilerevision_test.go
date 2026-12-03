package server

import (
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func serverRevisionOf(t *testing.T, got reply) string {
	t.Helper()
	revision, _ := got.body["server_revision"].(string)
	if got.status != http.StatusOK || revision == "" {
		t.Fatalf("no server revision: %s", got.raw)
	}
	return revision
}

func TestAReconcileCommandSentWithTheReadsServerRevisionSucceedsAndAStaleOneIsRefused(t *testing.T) {
	w := rcSetup(t, func(c *Config) { c.ReconcileSample = true })
	const path = "/api/v1/reconciliation/runs/sample-recon-gap"
	read := serverRevisionOf(t, w.get(w.a, path))
	reopened := w.runWith(w.a, read, rc(reconcileCompleteKind), reconRun("sample-recon-gap"), map[string]string{})
	w.expect(t, "a reopen sent with the read's server revision", reopened, http.StatusOK, "")
	if reopened.body["business_state"] != string(reconcile.Open) {
		t.Fatalf("reopen: %s", reopened.raw)
	}
	after := w.get(w.a, path)
	fresh := serverRevisionOf(t, after)
	if fresh == read || reopened.body["result_revision"] != fresh {
		t.Fatalf("the read after the command carries the result revision: read %s, result %v, now %s", read, reopened.body["result_revision"], fresh)
	}
	stale := w.runWith(w.a, read, rc(reconcileCloseKind), reconRun("sample-recon-gap"), map[string]string{})
	w.expect(t, "a close sent with the stale server revision", stale, http.StatusConflict, string(commands.RevisionConflict))
	if unchanged := w.get(w.a, path); unchanged.body["state"] != string(reconcile.Open) || unchanged.body["server_revision"] != fresh {
		t.Fatalf("a refused close changed nothing: %s", unchanged.raw)
	}
	closed := w.runWith(w.a, fresh, rc(reconcileCloseKind), reconRun("sample-recon-gap"), map[string]string{})
	if closed.status != http.StatusOK || closed.body["business_state"] != string(reconcile.Closed) {
		t.Fatalf("a close sent with the fresh server revision: %s", closed.raw)
	}
	list := serverRevisionOf(t, w.get(w.a, "/api/v1/reconciliation/runs"))
	if list != closed.body["result_revision"] {
		t.Fatalf("the list read carries the same server revision: %s against %v", list, closed.body["result_revision"])
	}
	w.expect(t, "an open sent with an older list revision", w.runWith(w.a, read, rc(reconcileOpenKind), reconcileTarget, w.openFields("run-late", "inv-late", 1)),
		http.StatusConflict, string(commands.RevisionConflict))
}

func TestTheReconcileRightsReadAnswers503WhenAnAuthorityDecisionIsUnavailable(t *testing.T) {
	w := rcSetup(t, nil)
	calls := 0
	w.s.accessHook = func(identity.Verifier) {
		calls++
		if calls == 2 {
			w.must(w.s.admin.SetAvailable(false))
		}
	}
	got := w.get(w.a, "/api/v1/reconciliation/runs")
	w.s.accessHook = nil
	w.must(w.s.admin.SetAvailable(true))
	w.expect(t, "the rights decision is unavailable after the read was admitted", got, http.StatusServiceUnavailable, string(commands.AuthorityUnavailable))
	if calls != 2 {
		t.Fatalf("the read reached the rights decision through %d access checks; want 2", calls)
	}
	for _, field := range []string{"runs", "rights", "total", "server_revision"} {
		if _, found := got.body[field]; found {
			t.Errorf("an unavailable rights decision leaks %s: %s", field, got.raw)
		}
	}
	again := w.get(w.a, "/api/v1/reconciliation/runs")
	if again.status != http.StatusOK || again.body["rights"] == nil {
		t.Fatalf("the read recovers once the authority answers: %s", again.raw)
	}
}
