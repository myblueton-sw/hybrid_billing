package server

import (
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
)

func (n nonSample) syntheticScanner(t *testing.T) {
	t.Helper()
	files, err := sourcefile.New(n.s.cfg.Access.sourceFileLimits(), sourcefile.Synthetic{}, n.s.clock)
	if err != nil {
		t.Fatal(err)
	}
	n.s.chargeProducer.files = files
}

func TestSeedNoneOwnerPathThreePeople(t *testing.T) {
	n := nonSampleWorld(t)
	n.syntheticScanner(t)
	w := intakeWorld{world: n.world, a: n.a, b: n.b, m: n.g, provider: "sample-provider-09", target: n.s.chargeProducer.target.ID}
	n.governor(t)
	for _, capability := range []string{"publish-inputs", "adopt-mappings"} {
		n.human(t, "path_authority", capability, n.ceiling(t, "path_authority", capability), n.bUser)
	}
	n.human(t, "input_authority", "confirm", n.ceiling(t, "input_authority", "confirm"), n.bUser)
	declare := map[string]string{"provider": w.provider, "source_version": syntheticCloud, "expected": "0"}
	w.expect(t, "A declares", n.cmd(n.a, nz(mappingDeclareKind), normalizeTarget, declare), http.StatusOK, "")
	adoption := map[string]string{"provider": w.provider, "source_version": syntheticCloud, "revision": "1"}
	w.expect(t, "A proposes adoption", n.cmd(n.a, nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	w.expect(t, "A approves own adoption", n.cmd(n.a, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.expect(t, "G without the right adopts", n.cmd(n.g, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "B adopts", n.cmd(n.b, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusOK, "")
	values := w.params("2026-08", 1, "USD=15")
	values.Set("source_version", syntheticCloud)
	w.expect(t, "B without the right uploads", w.send(n.b, "/api/v1/intake/uploads", values, normalizeCSV), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "A uploads", w.send(n.a, "/api/v1/intake/uploads", values, normalizeCSV), http.StatusOK, "")
	subject := map[string]string{"provider": w.provider, "scope": "sample-acct-01", "period": "2026-08", "expected": "0"}
	w.expect(t, "the uploader publishes", n.cmd(n.a, ik(intakePublishKind), intakeTarget, subject), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.expect(t, "G without the right publishes", n.cmd(n.g, ik(intakePublishKind), intakeTarget, subject), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "B publishes", n.cmd(n.b, ik(intakePublishKind), intakeTarget, subject), http.StatusOK, "")
	run := w.runFields("aug-1")
	run["source_version"] = syntheticCloud
	ran := n.cmd(n.a, nz(normalizationRunKind), normalizeTarget, run)
	if ran.status != http.StatusOK || fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("run %s", ran.raw)
	}
	w.expect(t, "B without the right prepares", n.cmd(n.b, "input.prepare", "owner-review", prepareFields("aug-1", "billed", "15")), http.StatusForbidden, string(commands.PermissionDenied))
	prepared := n.cmd(n.a, "input.prepare", "owner-review", prepareFields("aug-1", "billed", "15"))
	if prepared.status != http.StatusOK || fieldOf(prepared, "recorded_state") != inputreview.Awaiting {
		t.Fatalf("prepare %s", prepared.raw)
	}
	confirm := map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"}
	w.expect(t, "G without the capability confirms", n.cmd(n.g, "input.confirm_publish", "owner-review", confirm), http.StatusForbidden, string(commands.PermissionDenied))
	confirmed := n.cmd(n.b, "input.confirm_publish", "owner-review", confirm)
	if confirmed.status != http.StatusOK || confirmed.body["business_state"] != inputreview.Eligible {
		t.Fatalf("confirm %s", confirmed.raw)
	}
}
