package server

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func TestTheReconcileSampleSeedOpensOneRunPerState(t *testing.T) {
	w := rcSetup(t, func(c *Config) { c.ReconcileSample = true })
	list := w.get(w.a, "/api/v1/reconciliation/runs")
	runs, _ := list.body["runs"].([]any)
	if list.status != http.StatusOK || len(runs) != 5 || fmt.Sprint(list.body["total"]) != "5" {
		t.Fatalf("%s", list.raw)
	}
	want := map[string]struct {
		state, verdict, cost, reasons string
	}{
		"sample-recon-ready":      {string(reconcile.Closed), reconcile.Ready, reconcile.Determined, "[]"},
		"sample-recon-gap":        {string(reconcile.Closed), reconcile.NotReady, reconcile.Undetermined, "[unexplained_residual]"},
		"sample-recon-superseded": {string(reconcile.Closed), reconcile.NotReady, reconcile.Undetermined, "[superseded input_superseded line_evidence_superseded]"},
		"sample-recon-open":       {string(reconcile.Open), reconcile.NotReady, reconcile.Undetermined, "[not_closed]"},
		"sample-recon-temporary":  {string(reconcile.Closed), reconcile.NotReady, reconcile.Undetermined, "[inputs_unavailable]"},
	}
	for id, expected := range want {
		read := w.get(w.a, "/api/v1/reconciliation/runs/"+id)
		ready, _ := read.body["readiness"].(map[string]any)
		if read.status != http.StatusOK || read.body["state"] != expected.state || ready["verdict"] != expected.verdict || ready["cost"] != expected.cost ||
			fmt.Sprint(ready["reasons"]) != expected.reasons {
			t.Errorf("%s: %s", id, read.raw)
		}
	}
	temporary := w.get(w.a, "/api/v1/reconciliation/runs/sample-recon-temporary")
	if temporary.body["superseded"] != false || temporary.body["line_standing"] != reconcile.InputsUnavailable {
		t.Errorf("the temporary run is not superseded and its lines are unavailable: %s", temporary.raw)
	}
	recorded, _ := temporary.body["recorded"].(map[string]any)
	if recorded["reconciled"] != true {
		t.Errorf("the temporary run was reconciled as recorded: %s", temporary.raw)
	}
}

func TestTheReconcileSampleSeedIsOffUnlessAsked(t *testing.T) {
	w := rcSetup(t, nil)
	list := w.get(w.a, "/api/v1/reconciliation/runs")
	if list.status != http.StatusOK || fmt.Sprint(list.body["total"]) != "0" {
		t.Fatalf("%s", list.raw)
	}
}

func TestTheReconcileReadsCarryTheServerRevisionAndTheCallersRights(t *testing.T) {
	w := rcSetup(t, func(c *Config) { c.ReconcileSample = true })
	for _, path := range []string{"/api/v1/reconciliation/runs", "/api/v1/reconciliation/runs/sample-recon-ready", "/api/v1/reconciliation/profile",
		"/api/v1/reconciliation/documents?issuer=" + w.scope.Provider + "&account=sample-acct-01&document=SYN-RECON-READY"} {
		read := w.get(w.a, path)
		if read.status != http.StatusOK || read.body["server_revision"] != w.s.Revision() {
			t.Errorf("%s: %s; want server_revision %s", path, read.raw, w.s.Revision())
		}
	}
	read := w.get(w.a, "/api/v1/reconciliation/runs/sample-recon-ready")
	if fmt.Sprint(read.body["revision"]) != "1" {
		t.Errorf("the document revision keeps its name: %s", read.raw)
	}
	for _, who := range []actor{w.a, w.b} {
		list := w.get(who, "/api/v1/reconciliation/runs")
		if fmt.Sprint(list.body["rights"]) != "map[approve:true explain:true run:true]" {
			t.Errorf("rights: %s", list.raw)
		}
	}
	w.expect(t, "the third administrator holds no reconcile right", w.get(w.as(Admin3Login), "/api/v1/reconciliation/runs"), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "a member", w.get(w.m, "/api/v1/reconciliation/runs"), http.StatusForbidden, string(commands.PermissionDenied))
}

func TestTheRightsFollowTheGrantsHeld(t *testing.T) {
	w := rcSetup(t, nil)
	w.s.domain.Lock()
	err := w.s.admin.RevokeGrant("reconcile-"+string(gate.ApproveReconciliation)+"-"+SampleAdmin2, 1)
	w.s.domain.Unlock()
	w.must(err)
	list := w.get(w.b, "/api/v1/reconciliation/runs")
	if fmt.Sprint(list.body["rights"]) != "map[approve:false explain:true run:true]" {
		t.Fatalf("%s", list.raw)
	}
}

func TestTheReconcileSampleSeedSurvivesARestart(t *testing.T) {
	w := rcSetup(t, func(c *Config) { c.ReconcileSample = true })
	g := w.restart(nil)
	ids, err := g.s.reconciliation.RunIDs(SampleWorkspace)
	if err != nil || len(ids) != 5 {
		t.Fatalf("%v %v", ids, err)
	}
}
