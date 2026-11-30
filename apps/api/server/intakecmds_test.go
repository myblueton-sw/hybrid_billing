package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func ik(kind string) string { return intakeCommand + kind }

type intakeWorld struct {
	world
	a, b, m  actor
	provider string
	target   string
}

func intakeSetup(t *testing.T) intakeWorld {
	t.Helper()
	f := setupWith(t, func(*Config) {})
	f.setPassword(MemberLogin, pw)
	f.setPassword(AdminLogin, pw)
	contract, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	return intakeWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), m: f.as(MemberLogin), provider: contract.ProviderRef, target: f.s.chargeProducer.target.ID}
}

func (w intakeWorld) params(period string, revision int, totals string) url.Values {
	return url.Values{"provider": {w.provider}, "scope": {"sample-acct-01"}, "period": {period}, "document": {"invoice-" + period}, "revision": {fmt.Sprint(revision)},
		"sender": {"Provider"}, "recipient": {"Customer"}, "original_number": {"INV-" + period}, "stated_totals": {totals}, "source_version": {"synthetic-source-v1"},
		"mapping_target": {w.target}, "mapping_revision": {"1"}, "cost_field": {"billed"}, "currency_field": {"currency"}}
}

func (w intakeWorld) send(a actor, path string, values url.Values, body string) reply {
	w.t.Helper()
	n := keys.Add(1)
	values = url.Values(cloneValues(values))
	values.Set("request_id", fmt.Sprintf("req-%d", n))
	values.Set("idempotency_key", fmt.Sprintf("key-%d", n))
	values.Set("expected_revision", w.s.Revision())
	values.Set("rationale", "sample reason")
	return w.do(http.MethodPost, path+"?"+values.Encode(), body, func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func cloneValues(in url.Values) map[string][]string {
	out := map[string][]string{}
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}

func (w intakeWorld) get(a actor, path string) reply {
	w.t.Helper()
	return w.do(http.MethodGet, path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func (w intakeWorld) expect(t *testing.T, name string, got reply, status int, code string) {
	t.Helper()
	if got.status != status || code != "" && got.body["code"] != code {
		t.Errorf("%s: %d %s; want %d %s", name, got.status, got.raw, status, code)
	}
}

const intakeCSV = "billed,currency,service\n10,USD,vm\n5,USD,vm\n"

func TestIntakeUploadPublishReadsAndDownload(t *testing.T) {
	w := intakeSetup(t)
	values := w.params("2026-08", 1, "USD=15")
	w.expect(t, "a member without the right", w.send(w.m, "/api/v1/intake/uploads", values, intakeCSV), http.StatusForbidden, string(commands.PermissionDenied))
	noCSRF := w.do(http.MethodPost, "/api/v1/intake/uploads?"+values.Encode(), intakeCSV, func(r *http.Request) { r.AddCookie(w.a.cookie) })
	w.expect(t, "no CSRF token", noCSRF, http.StatusForbidden, CodeCSRF)
	extra := url.Values(cloneValues(values))
	extra.Set("colour", "red")
	w.expect(t, "an unknown parameter", w.send(w.a, "/api/v1/intake/uploads", extra, intakeCSV), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	refused := w.send(w.a, "/api/v1/intake/uploads", values, "billed,currency,note\n1,USD,x\n")
	w.expect(t, "an unexpected column", refused, http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if refusals := w.get(w.a, "/api/v1/intake/refusals"); !strings.Contains(refusals.raw, "unexpected_field") || strings.Contains(refusals.raw, "note") {
		t.Errorf("the refusal metadata: %s", refusals.raw)
	}
	big := w.do(http.MethodPost, "/api/v1/intake/uploads?"+values.Encode(), strings.Repeat("x", int(w.s.chargeProducer.files.Limit())+1), func(r *http.Request) {
		r.AddCookie(w.a.cookie)
		r.Header.Set(csrfHeader, w.a.csrf)
	})
	w.expect(t, "an upload over the cap", big, http.StatusRequestEntityTooLarge, CodeBodyTooLarge)
	uploaded := w.send(w.a, "/api/v1/intake/uploads", values, intakeCSV)
	w.expect(t, "an upload", uploaded, http.StatusOK, "")
	id := fieldOf(uploaded, "artifact")
	if fieldOf(uploaded, "state") != string(intake.Sealed) || fieldOf(uploaded, "rows") != "2" || id == "" {
		t.Fatalf("%s", uploaded.raw)
	}
	again := w.send(w.a, "/api/v1/intake/uploads", values, intakeCSV)
	if fieldOf(again, "artifact") != id || fieldOf(again, "state") != string(intake.Sealed) {
		t.Errorf("a repeated upload: %s", again.raw)
	}
	view, err := w.s.chargeProducer.intake.Artifact(SampleWorkspace, id)
	if err != nil || view.Spec.Uploader != (intake.Actor{ID: SampleAdmin, Kind: intake.Human}) || view.Spec.Kind != intake.LocatorKeys || view.Spec.Sums["USD"] != "15" {
		t.Fatalf("%+v %v", view.Spec, err)
	}

	subject := map[string]string{"provider": w.provider, "scope": "sample-acct-01", "period": "2026-08", "expected": "0"}
	w.expect(t, "the uploader publishing", w.run(w.a, ik(intakePublishKind), intakeTarget, subject), http.StatusForbidden, string(commands.SelfApprovalDenied))
	published := w.run(w.b, ik(intakePublishKind), intakeTarget, subject)
	w.expect(t, "a publication", published, http.StatusOK, "")
	if fieldOf(published, "manifest") != "1" || fieldOf(published, "state") != "published" {
		t.Errorf("%s", published.raw)
	}
	unchanged := w.run(w.b, ik(intakePublishKind), intakeTarget, subject)
	if fieldOf(unchanged, "state") != "unchanged" {
		t.Errorf("an unchanged subject: %s", unchanged.raw)
	}
	second := w.params("2026-08", 1, "EUR=2")
	second.Set("document", "invoice-b")
	w.expect(t, "a second document", w.send(w.a, "/api/v1/intake/uploads", second, "billed,currency\n2,EUR\n"), http.StatusOK, "")
	w.expect(t, "a stale manifest number", w.run(w.b, ik(intakePublishKind), intakeTarget, subject), http.StatusConflict, string(commands.ApprovalStale))

	query := "?provider=" + url.QueryEscape(w.provider) + "&scope=sample-acct-01&period=2026-08"
	status := w.get(w.a, "/api/v1/intake/subjects"+query)
	if status.status != http.StatusOK || fmt.Sprint(status.body["latest_manifest"]) != "1" || status.body["would_refuse"] != intake.RefuseNone {
		t.Errorf("status: %s", status.raw)
	}
	w.expect(t, "a member reading", w.get(w.m, "/api/v1/intake/subjects"+query), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "an unknown subject", w.get(w.a, "/api/v1/intake/subjects?provider=x&scope=y&period=z"), http.StatusNotFound, "")
	w.expect(t, "an unknown read parameter", w.get(w.a, "/api/v1/intake/subjects"+query+"&x=1"), http.StatusUnprocessableEntity, "")
	artifact := w.get(w.a, "/api/v1/intake/artifacts/"+id)
	if artifact.status != http.StatusOK || artifact.body["uploader"] != SampleAdmin || artifact.body["state"] != "sealed" {
		t.Errorf("artifact: %s", artifact.raw)
	}
	manifest := w.get(w.a, "/api/v1/intake/manifests/1"+query+"&limit=1")
	records, _ := manifest.body["records"].([]any)
	if manifest.status != http.StatusOK || len(records) != 1 || !strings.Contains(manifest.raw, `"locator":"csv:r2"`) {
		t.Errorf("manifest: %s", manifest.raw)
	}
	other := intake.Spec{ID: "foreign", Subject: intake.Subject{WorkspaceID: "other-workspace", Provider: "p", Scope: "s", Period: "2026-08"}, Document: "d", Kind: intake.EventKeys,
		Revision: 1, Bytes: strings.Repeat("a", 64), Role: intake.Original, Holds: intake.Empty, Size: 1, Expanded: 1, Location: "x", Scan: intake.Passed, Syntax: intake.Passed,
		Bodies: intake.Passed, Sender: "s", Recipient: "r", OriginalNumber: "n", StatedTotals: map[string]string{"USD": "0"}, Uploader: intake.Actor{ID: "someone", Kind: intake.Human}}
	if _, _, err := w.s.chargeProducer.intake.Register(other); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v1/intake/artifacts/foreign", "/api/v1/intake/artifacts/foreign/safe-view", "/api/v1/intake/artifacts/foreign/original"} {
		w.expect(t, "another workspace "+path, w.get(w.a, path), http.StatusNotFound, "")
	}
	w.expect(t, "abandoning another workspace's artifact", w.run(w.a, ik(intakeAbandonKind), intakeArtifactTarget+"foreign", nil), http.StatusForbidden, "")
	download := w.get(w.a, "/api/v1/intake/artifacts/"+id+"/original")
	h := download.header
	if download.status != http.StatusOK || download.raw != intakeCSV || h.Get("Content-Type") != "application/octet-stream" || h.Get("Content-Disposition") != "attachment" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Content-Security-Policy") != "sandbox; default-src 'none'" || h.Get("Cache-Control") != "no-store" {
		t.Errorf("download: %d %v %s", download.status, h, download.raw)
	}
	w.expect(t, "a member downloading", w.get(w.m, "/api/v1/intake/artifacts/"+id+"/original"), http.StatusForbidden, "")
}

func TestSafeViewEscapesFormulasAndBidi(t *testing.T) {
	for in, want := range map[string]string{"=1+1": "'=1+1", "+1": "'+1", "-5": "'-5", "@x": "'@x", "\tx": "'\tx", "\rx": "'\rx", "plain": "plain",
		"a\u202Eb": `a\u202Eb`, "\u2066x\u200F": `\u2066x\u200F`, "\u061C": `\u061C`, "": ""} {
		if got := safeCell(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
	w := intakeSetup(t)
	values := w.params("2026-07", 1, "USD=-5")
	uploaded := w.send(w.a, "/api/v1/intake/uploads", values, "billed,currency,service\n-5,USD,\"=cmd\u202E\"\n")
	if uploaded.status != http.StatusOK {
		t.Fatalf("an upload: %s %+v", uploaded.raw, w.s.chargeProducer.files.Refusals(SampleWorkspace))
	}
	view := w.get(w.a, "/api/v1/intake/artifacts/"+fieldOf(uploaded, "artifact")+"/safe-view")
	if view.status != http.StatusOK || !strings.Contains(view.raw, `"amount":"'-5"`) {
		t.Errorf("%s", view.raw)
	}
}

func TestTwoPersonRetireAndRevisionWithdrawal(t *testing.T) {
	w := intakeSetup(t)
	uploaded := w.send(w.a, "/api/v1/intake/uploads", w.params("2026-06", 1, "USD=15"), intakeCSV)
	id := fieldOf(uploaded, "artifact")
	proposed := w.run(w.a, ik(intakeRetireProposeKind), intakeArtifactTarget+id, map[string]string{"reason": string(intake.WrongSource)})
	w.expect(t, "a retire proposal", proposed, http.StatusOK, "")
	target := fieldOf(proposed, "target")
	w.expect(t, "self-approval of a retirement", w.run(w.a, ik(intakeRetireApproveKind), target, nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.expect(t, "a member approving", w.runWith(w.m, w.s.Revision(), ik(intakeRetireApproveKind), target, map[string]string{}), http.StatusForbidden, "")
	w.expect(t, "an approval", w.run(w.b, ik(intakeRetireApproveKind), target, nil), http.StatusOK, "")
	w.expect(t, "an approval again", w.run(w.b, ik(intakeRetireApproveKind), target, nil), http.StatusConflict, string(commands.ApprovalStale))
	if view, _ := w.s.chargeProducer.intake.Artifact(SampleWorkspace, id); view.State != intake.Retired {
		t.Errorf("%s", view.State)
	}

	typo := w.params("2026-05", 999, "USD=99")
	staged := w.send(w.a, "/api/v1/intake/uploads", typo, intakeCSV)
	if fieldOf(staged, "state") != string(intake.Staging) || !strings.Contains(fieldOf(staged, "gaps"), "sum") {
		t.Fatalf("a mistyped revision with wrong totals: %s", staged.raw)
	}
	w.expect(t, "abandon", w.run(w.a, ik(intakeAbandonKind), intakeArtifactTarget+fieldOf(staged, "artifact"), nil), http.StatusOK, "")
	w.expect(t, "a first revision", w.send(w.a, "/api/v1/intake/uploads", w.params("2026-05", 1, "USD=15"), intakeCSV), http.StatusOK, "")
	at := intake.Subject{WorkspaceID: SampleWorkspace, Provider: w.provider, Scope: "sample-acct-01", Period: "2026-05"}
	if view, _ := w.s.chargeProducer.intake.Status(at); view.WouldRefuse != intake.RefuseBlocked || view.Blockers[0].What != intake.DocumentBehind {
		t.Fatalf("the mistyped revision does not block: %+v", view)
	}
	fields := map[string]string{"document": "invoice-2026-05", "revision": "999"}
	w.expect(t, "a withdrawal above the highest", w.run(w.a, ik(intakeWithdrawProposeKind), intakeTarget, map[string]string{"document": "invoice-2026-05", "revision": "1000"}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	withdraw := w.run(w.a, ik(intakeWithdrawProposeKind), intakeTarget, fields)
	w.expect(t, "a withdrawal proposal", withdraw, http.StatusOK, "")
	w.expect(t, "self-approval of a withdrawal", w.run(w.a, ik(intakeWithdrawApproveKind), fieldOf(withdraw, "target"), nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	approved := w.run(w.b, ik(intakeWithdrawApproveKind), fieldOf(withdraw, "target"), nil)
	if approved.status != http.StatusOK || fieldOf(approved, "highest") != "1" {
		t.Fatalf("%s", approved.raw)
	}
	if view, _ := w.s.chargeProducer.intake.Status(at); view.WouldRefuse != intake.RefuseNone {
		t.Errorf("the withdrawn revision still blocks: %+v", view)
	}
	w.expect(t, "a re-upload at the withdrawn revision", w.send(w.a, "/api/v1/intake/uploads", w.params("2026-05", 999, "USD=15"), "billed,currency,service\n15,USD,vm\n"), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	stale := w.run(w.a, ik(intakeRetireProposeKind), intakeArtifactTarget+fieldOf(w.send(w.a, "/api/v1/intake/uploads", w.params("2026-04", 1, "USD=15"), intakeCSV), "artifact"),
		map[string]string{"reason": string(intake.Reissued)})
	w.removeIntakeRight(t, SampleAdmin)
	w.expect(t, "an approval after the proposer lost the right", w.run(w.b, ik(intakeRetireApproveKind), fieldOf(stale, "target"), nil), http.StatusConflict,
		string(commands.ApprovalStale))
}

func (w intakeWorld) removeIntakeRight(t *testing.T, user string) {
	t.Helper()
	if err := w.s.admin.RevokeGrant("intake-retire_sources-"+user, 1); err != nil {
		t.Fatal(err)
	}
}

func TestReattachThroughTheUploadRoute(t *testing.T) {
	w := intakeSetup(t)
	uploaded := w.send(w.a, "/api/v1/intake/uploads", w.params("2026-03", 1, "USD=15"), intakeCSV)
	id := fieldOf(uploaded, "artifact")
	f := w.s.chargeProducer
	if err := f.intake.MarkUnavailable(SampleWorkspace, id); err != nil {
		t.Fatal(err)
	}
	mapping := url.Values{"provider": {w.provider}, "source_version": {"synthetic-source-v1"}, "mapping_target": {w.target}, "mapping_revision": {"1"},
		"cost_field": {"billed"}, "currency_field": {"currency"}}
	path := "/api/v1/intake/artifacts/" + id + "/reattach"
	w.expect(t, "other bytes", w.send(w.a, path, mapping, "billed,currency,service\n11,USD,vm\n5,USD,vm\n"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "a member", w.send(w.m, path, mapping, intakeCSV), http.StatusForbidden, "")
	w.expect(t, "another workspace", w.send(w.a, "/api/v1/intake/artifacts/foreign/reattach", mapping, intakeCSV), http.StatusForbidden, "")
	if view, _ := f.intake.Artifact(SampleWorkspace, id); !view.Unavailable {
		t.Fatal("a refused re-attach cleared the mark")
	}
	w.expect(t, "a re-attach", w.send(w.a, path, mapping, intakeCSV), http.StatusOK, "")
	if view, _ := f.intake.Artifact(SampleWorkspace, id); view.Unavailable {
		t.Error("the mark stayed")
	}
}

func TestBlindExtractionVerification(t *testing.T) {
	w := intakeSetup(t)
	inputs := w.s.chargeProducer.intake
	at := intake.Subject{WorkspaceID: SampleWorkspace, Provider: w.provider, Scope: "sample-acct-01", Period: "2026-02"}
	scan := intake.Spec{ID: "scan-1", Subject: at, Document: "scanned", Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("b", 64), Role: intake.Original,
		Holds: intake.AwaitingExtraction, Size: 10, Expanded: 10, Location: "x", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Sender: "s", Recipient: "r",
		OriginalNumber: "n", StatedTotals: map[string]string{"USD": "12.5"}, Uploader: intake.Actor{ID: SampleAdmin3, Kind: intake.Human}}
	records := []intake.Record{{Key: "line-1", Digest: strings.Repeat("c", 32), Amount: "12.5", Currency: "USD", Locator: "page1:line3"}}
	ocr := intake.Spec{ID: "ocr-1", Subject: at, Document: "scanned", Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("b", 64), Role: intake.Derived, Original: "scan-1",
		Method: "synthetic-fixture:v1", Chunks: 1, Rows: 1, Sums: map[string]string{"USD": "12.5"}, Totals: intake.CallerComputed, Size: 10, Expanded: 10, Location: "x",
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Extractor: intake.Actor{ID: "extractor-synthetic", Kind: intake.System}}
	for _, spec := range []intake.Spec{scan, ocr} {
		if _, _, err := inputs.Register(spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := inputs.Stage(SampleWorkspace, "ocr-1", 1, records); err != nil {
		t.Fatal(err)
	}
	sheet := w.get(w.a, "/api/v1/intake/artifacts/ocr-1/verification-sheet")
	if sheet.status != http.StatusOK || !strings.Contains(sheet.raw, "page1:line3") || strings.Contains(sheet.raw, "12.5") || strings.Contains(sheet.raw, "USD") {
		t.Fatalf("the sheet shows the extracted values: %s", sheet.raw)
	}
	artifact := w.get(w.a, "/api/v1/intake/artifacts/ocr-1")
	if strings.Contains(artifact.raw, "12.5") {
		t.Errorf("the artifact read shows the extracted values: %s", artifact.raw)
	}
	w.expect(t, "a safe view before verification", w.get(w.a, "/api/v1/intake/artifacts/ocr-1/safe-view"), http.StatusUnprocessableEntity, "")
	verify := func(a actor, entries string) reply {
		return w.run(a, ik(intakeVerifyKind), intakeArtifactTarget+"ocr-1", map[string]string{"evidence": "comparison-1", "entries": entries})
	}
	w.expect(t, "a misread amount", verify(w.a, "line-1=125:USD"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "a misread currency", verify(w.a, "line-1=12.5:EUR"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "a missing entry", verify(w.a, ""), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "an extra entry", verify(w.a, "line-1=12.5:USD;line-9=1:USD"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.expect(t, "malformed entries", verify(w.a, "line-1"), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.expect(t, "a member", w.runWith(w.m, w.s.Revision(), ik(intakeVerifyKind), intakeArtifactTarget+"ocr-1", map[string]string{"evidence": "c", "entries": "line-1=12.5:USD"}),
		http.StatusForbidden, "")
	w.expect(t, "a verification", verify(w.a, "line-1=12.50:USD"), http.StatusOK, "")
	if artifact := w.get(w.a, "/api/v1/intake/artifacts/ocr-1"); !strings.Contains(artifact.raw, "12.5") {
		t.Errorf("the verified artifact hides its sums: %s", artifact.raw)
	}

	scan.ID, scan.Document, scan.Uploader = "scan-2", "scanned-2", intake.Actor{ID: SampleAdmin2, Kind: intake.Human}
	ocr.ID, ocr.Document, ocr.Original = "ocr-2", "scanned-2", "scan-2"
	for _, spec := range []intake.Spec{scan, ocr} {
		if _, _, err := inputs.Register(spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := inputs.Stage(SampleWorkspace, "ocr-2", 1, records); err != nil {
		t.Fatal(err)
	}
	w.expect(t, "the uploader verifying", w.run(w.b, ik(intakeVerifyKind), intakeArtifactTarget+"ocr-2", map[string]string{"evidence": "c", "entries": "line-1=12.5:USD"}),
		http.StatusForbidden, string(commands.SelfApprovalDenied))
}

func TestPushedOriginalsTakeTheirApproversFromTheServer(t *testing.T) {
	c := connectorSetup(t)
	if _, err := c.s.connectionApprovers(SampleWorkspace, "trust-1"); err == nil {
		t.Error("an unknown connection has approvers")
	}
	print := strings.Repeat("ab", 32)
	proposed := c.run(c.a, conn(trustProposeKind), connectorsTarget, map[string]string{"connection": "trust-1", "fingerprint": print})
	c.expect(t, "a source connection", proposed, http.StatusOK, "")
	c.expect(t, "its approval", c.run(c.b, conn(trustApproveKind), fieldOf(proposed, "target"), map[string]string{"proposal": fieldOf(proposed, "proposal")}), http.StatusOK, "")
	people, err := c.s.connectionApprovers(SampleWorkspace, "trust-1")
	if err != nil || strings.Join(people, ",") != SampleAdmin+","+SampleAdmin2 {
		t.Fatalf("%v %v", people, err)
	}
	c.bound(t)
	if got := c.s.bindingPeople[[2]string{SampleWorkspace, "conn-sim"}]; got != [2]string{SampleAdmin, SampleAdmin2} {
		t.Errorf("the approved binding recorded %v", got)
	}
}

func TestAnUploadTokenServesOnlyItsOwnSession(t *testing.T) {
	book := newUploadBook()
	token := book.put(&pendingUpload{user: SampleAdmin, workspace: SampleWorkspace})
	if book.take(token, SampleAdmin2, SampleWorkspace) != nil || book.take(token, SampleAdmin, "other-workspace") != nil {
		t.Error("another session took the upload")
	}
	if book.take(token, SampleAdmin, SampleWorkspace) == nil || book.take(token, SampleAdmin, SampleWorkspace) != nil {
		t.Error("the upload was not taken exactly once")
	}
	book.drop(token)
}

func TestUploadsStepUpBeforeTheFileIsRead(t *testing.T) {
	w := intakeSetup(t)
	old := w.signedIn(AdminLogin, pw)
	w.advance(stepUpDefault + time.Nanosecond)
	refused(t, "an upload past the step-up window", w.send(old, "/api/v1/intake/uploads", w.params("2026-01", 1, "USD=1"), "billed,currency,note\n1,USD,x\n"))
	if got := w.s.chargeProducer.files.Refusals(SampleWorkspace); len(got) != 0 {
		t.Errorf("the file was read before the step-up: %+v", got)
	}
}

func TestFailedVerificationsAreCounted(t *testing.T) {
	w := intakeSetup(t)
	inputs := w.s.chargeProducer.intake
	at := intake.Subject{WorkspaceID: SampleWorkspace, Provider: w.provider, Scope: "sample-acct-01", Period: "2026-01"}
	scan := intake.Spec{ID: "scan-x", Subject: at, Document: "scanned", Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("b", 64), Role: intake.Original,
		Holds: intake.AwaitingExtraction, Size: 10, Expanded: 10, Location: "x", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Sender: "s", Recipient: "r",
		OriginalNumber: "n", StatedTotals: map[string]string{"USD": "12.5"}, Uploader: intake.Actor{ID: SampleAdmin3, Kind: intake.Human}}
	ocr := intake.Spec{ID: "ocr-x", Subject: at, Document: "scanned", Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("b", 64), Role: intake.Derived, Original: "scan-x",
		Method: "synthetic-fixture:v1", Chunks: 1, Rows: 1, Sums: map[string]string{"USD": "12.5"}, Totals: intake.CallerComputed, Size: 10, Expanded: 10, Location: "x",
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Extractor: intake.Actor{ID: "extractor-synthetic", Kind: intake.System}}
	for _, spec := range []intake.Spec{scan, ocr} {
		if _, _, err := inputs.Register(spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := inputs.Stage(SampleWorkspace, "ocr-x", 1, []intake.Record{{Key: "line-1", Digest: strings.Repeat("c", 32), Amount: "12.5", Currency: "USD", Locator: "p1:l3"}}); err != nil {
		t.Fatal(err)
	}
	verify := func(entries string) reply {
		return w.run(w.a, ik(intakeVerifyKind), intakeArtifactTarget+"ocr-x", map[string]string{"evidence": "c", "entries": entries})
	}
	for attempt := 0; attempt < intakeVerifyAttempts; attempt++ {
		w.expect(t, "a guess", verify(fmt.Sprintf("line-1=%d:USD", attempt)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	}
	w.expect(t, "the right values after too many guesses", verify("line-1=12.5:USD"), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}
