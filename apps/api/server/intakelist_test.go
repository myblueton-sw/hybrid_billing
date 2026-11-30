package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func TestIntakeListsAreWorkspaceScoped(t *testing.T) {
	w := intakeSetup(t)
	values := w.params("2026-07", 1, "USD=15")
	uploaded := w.send(w.a, "/api/v1/intake/uploads", values, intakeCSV)
	w.expect(t, "an upload", uploaded, http.StatusOK, "")
	id := fieldOf(uploaded, "artifact")
	other := intake.Spec{ID: "foreign-list", Subject: intake.Subject{WorkspaceID: "other-workspace", Provider: w.provider, Scope: "sample-acct-01", Period: "2026-07"}, Document: "d",
		Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("a", 64), Role: intake.Original, Holds: intake.Empty, Size: 1, Expanded: 1, Location: "x", Scan: intake.Passed,
		Syntax: intake.Passed, Bodies: intake.Passed, Sender: "s", Recipient: "r", OriginalNumber: "n", StatedTotals: map[string]string{"USD": "0"},
		Uploader: intake.Actor{ID: "someone", Kind: intake.Human}}
	if _, _, err := w.s.chargeProducer.intake.Register(other); err != nil {
		t.Fatal(err)
	}

	all := w.get(w.a, "/api/v1/intake/artifacts")
	if all.status != http.StatusOK || !strings.Contains(all.raw, id) || !strings.Contains(all.raw, sampleExtractID) || strings.Contains(all.raw, "foreign-list") ||
		all.body["revision"] != w.s.Revision() {
		t.Fatalf("all artifacts: %s", all.raw)
	}
	if strings.Contains(all.raw, `"sums"`) || strings.Contains(all.raw, "12.50") || strings.Contains(all.raw, "19.75") {
		t.Errorf("the list shows values: %s", all.raw)
	}
	query := "?provider=" + url.QueryEscape(w.provider) + "&scope=sample-acct-01&period=2026-07"
	one := w.get(w.a, "/api/v1/intake/artifacts"+query)
	rows, _ := one.body["artifacts"].([]any)
	if one.status != http.StatusOK || len(rows) != 1 || !strings.Contains(one.raw, id) {
		t.Errorf("one subject: %s", one.raw)
	}
	paged := w.get(w.a, "/api/v1/intake/artifacts?limit=1")
	page, _ := paged.body["page"].(map[string]any)
	allPage, _ := all.body["page"].(map[string]any)
	if paged.status != http.StatusOK || fmt.Sprint(page["next"]) != "1" || page["total"] != allPage["total"] || fmt.Sprint(allPage["total"]) == "1" {
		t.Errorf("paging: %s", paged.raw)
	}
	w.expect(t, "a partial subject", w.get(w.a, "/api/v1/intake/artifacts?provider=x"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a limit over the page", w.get(w.a, "/api/v1/intake/artifacts?limit=101"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "an unknown parameter", w.get(w.a, "/api/v1/intake/artifacts?x=1"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a member", w.get(w.m, "/api/v1/intake/artifacts"), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "no CSRF token", w.do(http.MethodGet, "/api/v1/intake/artifacts", "", func(r *http.Request) { r.AddCookie(w.a.cookie) }), http.StatusForbidden, CodeCSRF)

	w.expect(t, "a proposal", w.run(w.a, ik(intakeRetireProposeKind), intakeArtifactTarget+id, map[string]string{"reason": "wrong_source"}), http.StatusOK, "")
	w.s.intakeBook.add(&intakeProposal{workspace: "other-workspace", kind: intakeRetireApproveKind, artifact: "foreign-list", proposer: "someone"})
	proposals := w.get(w.b, "/api/v1/intake/proposals")
	listed, _ := proposals.body["proposals"].([]any)
	if proposals.status != http.StatusOK || len(listed) != 1 || !strings.Contains(proposals.raw, id) || !strings.Contains(proposals.raw, intakeProposalTarget) || strings.Contains(proposals.raw, "foreign-list") {
		t.Errorf("proposals: %s", proposals.raw)
	}
	w.expect(t, "a member reading proposals", w.get(w.m, "/api/v1/intake/proposals"), http.StatusForbidden, string(commands.PermissionDenied))

	refusals := w.get(w.a, "/api/v1/intake/refusals")
	if refusals.body["scanning"] != true || !strings.Contains(refusals.raw, fmt.Sprintf(`"max_bytes":%d`, w.s.chargeProducer.files.Limit())) {
		t.Errorf("refusals: %s", refusals.raw)
	}
	status := w.get(w.a, "/api/v1/intake/subjects"+query)
	if status.body["revision"] != w.s.Revision() {
		t.Errorf("status revision: %s", status.raw)
	}
}

func TestSampleExtractionIsBlindUntilVerified(t *testing.T) {
	w := intakeSetup(t)
	path := "/api/v1/intake/artifacts/" + sampleExtractID
	sheet := w.get(w.a, path+"/verification-sheet")
	if sheet.status != http.StatusOK || !strings.Contains(sheet.raw, "page1:line4") || strings.Contains(sheet.raw, "12.50") || strings.Contains(sheet.raw, "USD") {
		t.Fatalf("sheet: %s", sheet.raw)
	}
	original := w.get(w.a, "/api/v1/intake/artifacts/"+sampleScanID+"/original")
	if original.status != http.StatusOK || original.raw != string(sampleScanBody()) {
		t.Errorf("original: %d %s", original.status, original.raw)
	}
	verify := w.run(w.a, ik(intakeVerifyKind), intakeArtifactTarget+sampleExtractID, map[string]string{"evidence": "comparison-1", "entries": "scan-line-1=12.5:USD;scan-line-2=7.25:USD"})
	w.expect(t, "a verification", verify, http.StatusOK, "")
	read := w.get(w.a, path)
	if read.status != http.StatusOK || !strings.Contains(read.raw, `"verifier":"`+SampleAdmin+`"`) || !strings.Contains(read.raw, `"evidence":"comparison-1"`) {
		t.Errorf("verification read: %s", read.raw)
	}
	if safe := w.get(w.a, path+"/safe-view"); safe.status != http.StatusOK || !strings.Contains(safe.raw, "page1:line3") {
		t.Errorf("safe view: %s", safe.raw)
	}
}
