package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

var pathIntakeRights = []gate.Action{gate.ImportSources, gate.VerifyExtractions, gate.PublishInputs}

var pathNormalizeRights = []gate.Action{gate.DeclareMappings, gate.AdoptMappings, gate.RunNormalization}

var pathReconcileRights = []gate.Action{gate.RunReconciliation}

func pathGrants(f world) map[string]gate.GrantView {
	out := map[string]gate.GrantView{}
	for _, g := range f.s.admin.Grants() {
		if strings.HasPrefix(g.ID, "intake-") || strings.HasPrefix(g.ID, "normalize-") || strings.HasPrefix(g.ID, "reconcile-") {
			out[g.ID] = g
		}
	}
	return out
}

func noneSecondAdmin(f world, a actor, login string) (string, actor) {
	f.t.Helper()
	user, tok := f.created(a, login, "administrator")
	if got := f.redeem(tok, pw); got.status != 204 {
		f.t.Fatalf("redeem %+v", got)
	}
	cookie, csrf, err := f.s.openFor(LoginTriple(login), EmptyWorkspace, false)
	if err != nil {
		f.t.Fatal(err)
	}
	return user, actor{cookie, csrf}
}

func noneIntakeWorld(t *testing.T) (intakeWorld, string) {
	t.Helper()
	f := setup(t, SeedNone).ready()
	a := f.firstAdmin("first@example.invalid")
	user, b := noneSecondAdmin(f, a, "second@example.invalid")
	return intakeWorld{world: f, a: a, b: b, m: b, provider: "sample-provider-09", target: f.s.chargeProducer.target.ID}, user
}

func TestSeedNoneActivationGrantsTheFOCUSPathRightsToTheFirstAdministrator(t *testing.T) {
	w, _ := noneIntakeWorld(t)
	f := w.world
	grants := pathGrants(f)
	if len(grants) != 2*(len(pathIntakeRights)+len(pathNormalizeRights)+len(pathReconcileRights)) {
		t.Errorf("path grants %d", len(grants))
	}
	check := func(id string, client, subject string, right gate.Action) {
		g, ok := grants[id]
		switch {
		case !ok:
			t.Errorf("missing %s", id)
		case g.ClientID != client || g.SubjectID != subject || g.Terms.Action != right || g.Terms.Kind != gate.InstallationKind || !g.Active || g.Closed:
			t.Errorf("%s %+v", id, g)
		case g.Terms.Scope.WorkspaceID != EmptyWorkspace || !fullScope(g.Terms) || len(g.Terms.Fields) != 0:
			t.Errorf("%s scope %+v", id, g.Terms)
		case !g.Validity.NotAfter.Equal(g.Validity.NotBefore.Add(installationGrants)):
			t.Errorf("%s validity %+v", id, g.Validity)
		}
	}
	for prefix, rights := range map[string][]gate.Action{"intake-": pathIntakeRights, "normalize-": pathNormalizeRights, "reconcile-": pathReconcileRights} {
		for _, right := range rights {
			check(prefix+string(right)+"-console", ConsoleClient, "", right)
			check(prefix+string(right)+"-"+EmptyAdmin, "", EmptyAdmin, right)
		}
	}
	for _, g := range f.s.admin.Grants() {
		if g.Terms.Action == gate.RetireSources || g.Terms.Action == gate.ReplaceNormalizedRuns || g.Terms.Action == gate.AdministerSourceRoles || g.Terms.Action == gate.ConfirmInput || strings.HasPrefix(g.ID, "reconcile-") && g.Terms.Action != gate.RunReconciliation {
			t.Errorf("a right outside the path %s", g.ID)
		}
	}
	declare := map[string]string{"provider": w.provider, "source_version": syntheticCloud, "expected": "0"}
	w.expect(t, "an ungranted administrator declaring", w.runWith(w.b, f.s.Revision(), nz(mappingDeclareKind), normalizeTarget, declare), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "an ungranted administrator uploading", w.send(w.b, "/api/v1/intake/uploads", w.params("2026-08", 1, "USD=15"), intakeCSV), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "the first administrator declaring", w.runWith(w.a, f.s.Revision(), nz(mappingDeclareKind), normalizeTarget, declare), http.StatusOK, "")
	adoption := map[string]string{"provider": w.provider, "source_version": syntheticCloud, "revision": "1"}
	w.expect(t, "the first administrator proposing adoption", w.runWith(w.a, f.s.Revision(), nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	w.expect(t, "the proposer approving", w.runWith(w.a, f.s.Revision(), nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.expect(t, "an ungranted administrator approving", w.runWith(w.b, f.s.Revision(), nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusForbidden, string(commands.PermissionDenied))
}

func TestSeedNonePathRightsAreNotRequestable(t *testing.T) {
	w, second := noneIntakeWorld(t)
	f := w.world
	before := len(f.s.admin.Grants())
	for _, right := range append(append(append([]gate.Action{}, pathIntakeRights...), pathNormalizeRights...), pathReconcileRights...) {
		ask := map[string]string{"action": string(right), "kind": gate.InstallationKind, "fields": ""}
		f.code(t, "the first administrator asking for the second "+string(right), f.requestGrant(w.a, second, ask), 422, string(commands.InvalidRequest))
		f.code(t, "the first administrator asking for itself "+string(right), f.requestGrant(w.a, EmptyAdmin, ask), 422, string(commands.InvalidRequest))
		body := map[string]string{"subject": second, "action": string(right), "kind": gate.InstallationKind, "customer": "all", "days": "10"}
		w.expect(t, "the second administrator asking for itself "+string(right), w.runWith(w.b, f.s.Revision(), "access.request_grant", grantsTarget, body), http.StatusForbidden, string(commands.PermissionDenied))
	}
	if len(f.s.admin.Grants()) != before {
		t.Error("a refused request changed grants")
	}
	for _, g := range f.s.admin.Grants() {
		if g.SubjectID == second {
			t.Errorf("the second administrator holds %s", g.ID)
		}
	}
}

func TestSeedNonePathGrantFaultsAreLoggedAndIndependent(t *testing.T) {
	for _, c := range []struct {
		fault, line, lost string
		kept              int
	}{
		{"intake-grant", "intake grants failed at activation", "intake-", 2 * (len(pathNormalizeRights) + len(pathReconcileRights))},
		{"normalize-grant", "normalize grants failed at activation", "normalize-", 2 * (len(pathIntakeRights) + len(pathReconcileRights))},
		{"reconcile-grant", "reconcile grants failed at activation", "reconcile-", 2 * (len(pathIntakeRights) + len(pathNormalizeRights))},
	} {
		t.Run(c.fault, func(t *testing.T) {
			var logs bytes.Buffer
			f := setupWith(t, func(cfg *Config) { cfg.Seed = SeedNone; cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil)) })
			f.s.fault = func(at string) bool { return at == c.fault }
			if got := f.auth("redeem", activationBody(f.links()[""], "first@example.invalid"), f.pre()); got.status != 204 {
				t.Fatal(got.raw)
			}
			if !strings.Contains(logs.String(), c.line) {
				t.Error("a failed grant is not logged")
			}
			kept := 0
			for id := range pathGrants(f) {
				if strings.HasPrefix(id, c.lost) {
					t.Errorf("granted %s", id)
				}
				if !strings.HasPrefix(id, c.lost) {
					kept++
				}
			}
			if kept != c.kept {
				t.Errorf("kept %d", kept)
			}
		})
	}
}

func TestSampleSeedIntakeAndNormalizeGrantsAreUnchanged(t *testing.T) {
	f := setup(t, SeedSample).ready()
	grants := pathGrants(f)
	reconcile := 0
	for id := range grants {
		if strings.HasPrefix(id, "reconcile-") {
			reconcile++
		}
	}
	if len(grants)-reconcile != 3*(len(gate.IntakeRights())+len(gate.NormalizeRights())) || reconcile != 3*len(gate.ReconcileRights()) {
		t.Errorf("sample path grants %d reconcile %d", len(grants), reconcile)
	}
	for prefix, rights := range map[string][]gate.Action{"intake-": gate.IntakeRights(), "normalize-": gate.NormalizeRights()} {
		for _, right := range rights {
			for _, holder := range []string{"console", SampleAdmin, SampleAdmin2} {
				g, ok := grants[prefix+string(right)+"-"+holder]
				if !ok || g.Terms.Action != right || g.Terms.Scope.WorkspaceID != SampleWorkspace {
					t.Errorf("sample grant %s%s-%s %+v", prefix, right, holder, g)
				}
			}
		}
	}
	if _, ok := grants["intake-"+string(gate.ImportSources)+"-"+EmptyAdmin]; ok {
		t.Error("an activation grant under the sample seed")
	}
}
