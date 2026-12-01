package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

func nz(kind string) string { return normalizeCommand + kind }

const normalizeCSV = "billed,currency,start,end,class,service\n10,USD,2026-08-01T00:00:00Z,2026-09-01T00:00:00Z,compute,vm\n5,USD,2026-08-01T00:00:00Z,2026-09-01T00:00:00Z,compute,vm\n"

func (w intakeWorld) published(t *testing.T) {
	t.Helper()
	values := w.params("2026-08", 1, "USD=15")
	w.expect(t, "an upload", w.send(w.a, "/api/v1/intake/uploads", values, normalizeCSV), http.StatusOK, "")
	subject := map[string]string{"provider": w.provider, "scope": "sample-acct-01", "period": "2026-08", "expected": "0"}
	w.expect(t, "a publication", w.run(w.b, ik(intakePublishKind), intakeTarget, subject), http.StatusOK, "")
}

func (w intakeWorld) runFields(id string) map[string]string {
	return map[string]string{"run": id, "provider": w.provider, "source_version": syntheticSources, "scope": "sample-acct-01", "period": "2026-08", "manifest": "1",
		"cost_field": "billed", "currency_field": "currency", "expected": "USD=15"}
}

func TestNormalizationRunsThroughCommandsAndReads(t *testing.T) {
	w := intakeSetup(t)
	w.published(t)
	w.expect(t, "a member running", w.runWith(w.m, w.s.Revision(), nz(normalizationRunKind), normalizeTarget, w.runFields("aug-1")), http.StatusForbidden, string(commands.PermissionDenied))
	stale := w.runFields("aug-0")
	stale["manifest"] = "2"
	w.expect(t, "a manifest that does not exist", w.run(w.a, nz(normalizationRunKind), normalizeTarget, stale), http.StatusUnprocessableEntity, "")
	first := w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("aug-1"))
	w.expect(t, "a run", first, http.StatusOK, "")
	if fieldOf(first, "state") != string(normalize.Closed) || fieldOf(first, "format") != normalize.Conformant || fieldOf(first, "billing") != normalize.Ready ||
		fieldOf(first, "standing") != string(normalize.Counted) {
		t.Fatalf("%s", first.raw)
	}
	second := w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("aug-2"))
	if fieldOf(second, "standing") != string(normalize.Candidate) {
		t.Fatalf("an identical second run: %s", second.raw)
	}
	run := w.get(w.a, "/api/v1/normalization/runs/aug-1")
	if run.status != http.StatusOK || run.body["standing"] != "counted" || run.body["state"] != "closed" {
		t.Errorf("run: %s", run.raw)
	}
	w.expect(t, "a member reading", w.get(w.m, "/api/v1/normalization/runs/aug-1"), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "a run of no workspace here", w.get(w.a, "/api/v1/normalization/runs/elsewhere-run"), http.StatusNotFound, "")
	rows := w.get(w.a, "/api/v1/normalization/runs/aug-1/rows?limit=1")
	if listed, _ := rows.body["rows"].([]any); rows.status != http.StatusOK || len(listed) != 1 {
		t.Errorf("rows: %s", rows.raw)
	}
	w.expect(t, "a page over the bound", w.get(w.a, "/api/v1/normalization/runs/aug-1/rows?limit=101"), http.StatusUnprocessableEntity, "")
	query := "?provider=" + url.QueryEscape(w.provider) + "&scope=sample-acct-01&period=2026-08"
	effective := w.get(w.a, "/api/v1/normalization/effective"+query)
	if effective.status != http.StatusOK || effective.body["run"] != "aug-1" || effective.body["usable"] != true || effective.body["counted_conflict"] != false {
		t.Errorf("effective: %s", effective.raw)
	}
	w.expect(t, "a third run", w.run(w.b, nz(normalizationRunKind), normalizeTarget, w.runFields("aug-3")), http.StatusOK, "")
	w.expect(t, "replace propose by another", w.run(w.a, nz(replaceProposeKind), normalizeRunTarget+"aug-3", nil), http.StatusOK, "")
	w.expect(t, "the opener approving", w.run(w.b, nz(replaceApproveKind), normalizeRunTarget+"aug-3", nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.expect(t, "withdraw", w.run(w.a, nz(replaceWithdrawKind), normalizeRunTarget+"aug-3", nil), http.StatusOK, "")
	if view, _ := w.s.chargeProducer.normal.Run(SampleWorkspace, "aug-3"); view.Spec.Opener != SampleAdmin2 {
		t.Fatalf("the opener is recorded: %+v", view.Spec)
	}
	w.expect(t, "replace propose", w.run(w.a, nz(replaceProposeKind), normalizeRunTarget+"aug-2", nil), http.StatusOK, "")
	w.expect(t, "self-approval", w.run(w.a, nz(replaceApproveKind), normalizeRunTarget+"aug-2", nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	if pending := w.get(w.a, "/api/v1/normalization/effective"+query); !strings.Contains(pending.raw, `"replacement":{"proposer":"sample-admin","run":"aug-2"}`) {
		t.Errorf("a pending replacement: %s", pending.raw)
	}
	w.expect(t, "replace approve", w.run(w.b, nz(replaceApproveKind), normalizeRunTarget+"aug-2", nil), http.StatusOK, "")
	if after := w.get(w.a, "/api/v1/normalization/effective"+query); after.body["run"] != "aug-2" {
		t.Errorf("after a replacement: %s", after.raw)
	}
	w.expect(t, "discard", w.run(w.a, nz(normalizationDiscardKind), normalizeRunTarget+"aug-1", map[string]string{"reason": "wrong_input"}), http.StatusOK, "")
	w.expect(t, "an unknown run", w.run(w.a, nz(normalizationDiscardKind), normalizeRunTarget+"nothing", map[string]string{"reason": "wrong_input"}), http.StatusForbidden, string(commands.PermissionDenied))
}

func TestMappingCommandsNeedTheirRightsAndTwoPeople(t *testing.T) {
	w := intakeSetup(t)
	declare := map[string]string{"provider": w.provider, "source_version": syntheticCloud, "expected": "0"}
	w.expect(t, "a member declaring", w.runWith(w.m, w.s.Revision(), nz(mappingDeclareKind), normalizeTarget, declare), http.StatusForbidden, string(commands.PermissionDenied))
	real := map[string]string{"provider": "aws", "source_version": syntheticCloud, "expected": "0"}
	w.expect(t, "a real provider", w.run(w.a, nz(mappingDeclareKind), normalizeTarget, real), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	declared := w.run(w.a, nz(mappingDeclareKind), normalizeTarget, declare)
	if declared.status != http.StatusOK || fieldOf(declared, "revision") != "1" {
		t.Fatalf("%s", declared.raw)
	}
	adoption := map[string]string{"provider": w.provider, "source_version": syntheticCloud, "revision": "1"}
	w.expect(t, "propose", w.run(w.a, nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	w.expect(t, "self-approval", w.run(w.a, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f := w.world
	f.must(f.s.admin.RevokeGrant("normalize-adopt_mappings-"+SampleAdmin, 1))
	w.expect(t, "a proposer who lost the right", w.run(w.b, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusConflict, string(commands.ApprovalStale))
	query := "?provider=" + url.QueryEscape(w.provider) + "&source_version=" + syntheticCloud
	if read := w.get(w.b, "/api/v1/normalization/adoptions"+query); read.status != http.StatusOK || read.body["adopted"] != nil || read.body["pending"] == nil {
		t.Errorf("adoption read: %s", read.raw)
	}
}

func TestSourceRoleCommandsAndGuidance(t *testing.T) {
	w := intakeSetup(t)
	grant := func(a actor, role, holder, kind string) reply {
		return w.runWith(a, w.s.Revision(), nz(sourceRoleGrantKind), sourceRolesTarget, map[string]string{"connection": "conn-x", "provider": sourcesim.Provider, "role": role, "holder": holder, "holder_kind": kind})
	}
	w.expect(t, "a member granting", grant(w.m, "setup", "alice", "human"), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "an assistant holder", grant(w.a, "setup", "alice", "assistant"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "setup", grant(w.a, "setup", "alice", "human"), http.StatusOK, "")
	w.expect(t, "a second role for one holder", grant(w.a, "export_writer", "alice", "human"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "writer", grant(w.a, "export_writer", "export-service", "service"), http.StatusOK, "")
	read := w.get(w.a, "/api/v1/normalization/source-roles?connection=conn-x&provider="+sourcesim.Provider)
	if read.status != http.StatusOK || !strings.Contains(read.raw, `"storage_cost":{`) || !strings.Contains(read.raw, `"query_cost":{`) || !strings.Contains(read.raw, `"expected_period":{`) ||
		!strings.Contains(read.raw, `"holder":"alice"`) || !strings.Contains(read.raw, guidanceSynthetic) {
		t.Errorf("roles: %s", read.raw)
	}
	w.expect(t, "withdraw setup", w.run(w.a, nz(sourceRoleWithdrawKind), sourceRolesTarget, map[string]string{"connection": "conn-x", "role": "setup"}), http.StatusOK, "")
	w.s.roles.failed.Store(true)
	w.expect(t, "a stopped role registry read", w.get(w.a, "/api/v1/normalization/source-roles?connection=conn-x&provider=aws"), http.StatusServiceUnavailable, "")
	w.expect(t, "a stopped role registry grant", grant(w.a, "collector_reader", "collector:conn-x", "service"), http.StatusServiceUnavailable, "")
}

func TestSynchronousRunsAreCapped(t *testing.T) {
	w := intakeSetup(t)
	w.published(t)
	w.s.cfg.Access.NormalizeSyncRows = 1
	w.expect(t, "more rows than the cap", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("over-rows")), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if _, err := w.s.chargeProducer.normal.Run(SampleWorkspace, "over-rows"); err == nil {
		t.Fatal("a run over the row cap was opened")
	}
	w.s.cfg.Access.NormalizeSyncRows = 2
	w.expect(t, "rows at the cap", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("at-rows")), http.StatusOK, "")
	w.s.cfg.Access.NormalizeSyncMiB = 0
	w.expect(t, "originals over the byte cap", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("over-bytes")), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	if _, err := w.s.chargeProducer.normal.Run(SampleWorkspace, "over-bytes"); err == nil {
		t.Fatal("a run over the byte cap was opened")
	}
	w.s.cfg.Access.NormalizeSyncMiB = 1
	w.expect(t, "originals within the byte cap", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("within-bytes")), http.StatusOK, "")
}
