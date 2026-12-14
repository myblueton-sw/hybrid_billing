package server

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/exports"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

func exportRun(f world, a actor, command, target string, fields map[string]string) reply {
	f.t.Helper()
	return f.runWith(a, f.s.Revision(), command, target, fields)
}

func exportIssuedWorld(t *testing.T, issue bool, inspectors ...string) (issuedWorld, string, actor) {
	t.Helper()
	w := submittedIssueWorld(t)
	f := w.f
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	for _, inspector := range inspectors {
		w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, inspector)
	}
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login} {
		for f.s.evictOldest(login, identity.Verifier{}) {
		}
	}
	admin := f.as(AdminLogin)
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	w.approveDraft(t)
	w.completeApprove(t, admin)
	if issue {
		f.ok(t, "issue item", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), closing.ItemDone, "")
	}
	return w, digest, admin
}

func exportsJournalText(t *testing.T, f world) string {
	t.Helper()
	var all strings.Builder
	entries, err := os.ReadDir(filepath.Join(f.s.cfg.Data, exportsJournalDir))
	f.must(err)
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(f.s.cfg.Data, exportsJournalDir, e.Name()))
		f.must(err)
		all.Write(data)
	}
	return all.String()
}

func exportList(f world, a actor, query string) reply {
	f.t.Helper()
	return pricingGet(f, a, "/exports?"+query)
}

func TestExportGenerateConfirmAndDownload(t *testing.T) {
	w, digest, admin := exportIssuedWorld(t, false, SampleAdmin2)
	f := w.f
	second := f.as(Admin2Login)
	generate := map[string]string{"document_digest": digest}
	wantReasons(t, "the issue item is still open", exportRun(f, admin, exportCommandGenerate, w.draft, generate), reasonIssueNotRecorded)
	f.ok(t, "issue item", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), closing.ItemDone, "")
	f.code(t, "without a closing right", exportRun(f, f.as(Admin3Login), exportCommandGenerate, w.draft, generate), 403, string(commands.PermissionDenied))
	f.code(t, "an unknown document", exportRun(f, admin, exportCommandGenerate, "issue-draft-none", generate), 403, string(commands.PermissionDenied))
	f.code(t, "a stale digest", exportRun(f, admin, exportCommandGenerate, w.draft, map[string]string{"document_digest": strings.Repeat("0", 64)}), 409, string(commands.EvidenceStale))
	listed := exportList(f, admin, "period="+w.period)
	ready, _ := listed.body["ready"].([]any)
	if listed.status != 200 || listed.body["ready_state"] != exportsReadyOK || len(ready) != 1 || ready[0].(map[string]any)["document"] != w.draft || ready[0].(map[string]any)["total"] != "16.00" {
		t.Fatalf("the issued document is not ready: %s", listed.raw)
	}
	got := exportRun(f, admin, exportCommandGenerate, w.draft, generate)
	f.ok(t, "generate", got, exportsStateAwaiting, "")
	id := field(got, "export")
	if !strings.HasPrefix(id, exportsIDPrefix) || len(id) != 43 || field(got, "outcome") != "generated" || field(got, "net") != "15.00" || field(got, "tax") != "1.00" ||
		field(got, "total") != "16.00" || field(got, "currency") != "USD" || field(got, "rows") != "2" || !validPlanHash(field(got, "data_digest")) || !validPlanHash(field(got, "xlsx_digest")) ||
		!validPlanHash(field(got, "detail_digest")) || !validPlanHash(field(got, "machine_digest")) {
		t.Fatalf("generate fields: %s", got.raw)
	}
	data := field(got, "data_digest")
	again := exportRun(f, admin, exportCommandGenerate, w.draft, generate)
	if field(again, "export") != id || field(again, "outcome") != "existing" || field(again, "data_digest") != data {
		t.Fatalf("a second generate is not the same export: %s", again.raw)
	}
	before := exportsJournalText(t, f)
	other := exportRun(f, second, exportCommandGenerate, w.draft, generate)
	if field(other, "export") != id || field(other, "outcome") != "existing" || field(other, "data_digest") != data || exportsJournalText(t, f) != before {
		t.Fatalf("another operator's generate is not the same export: %s", other.raw)
	}
	name := id + ".xlsx"
	notConfirmed := pricingGet(f, admin, "/exports/"+id+"/files/"+name)
	if notConfirmed.status != 422 || notConfirmed.body["code"] != string(commands.PrerequisiteFailed) || len(bodyReasons(notConfirmed)) != 1 || bodyReasons(notConfirmed)[0] != exportsNotConfirmed {
		t.Fatalf("an unconfirmed download: %s", notConfirmed.raw)
	}
	confirm := map[string]string{"data_digest": data}
	f.code(t, "the generator confirming", exportRun(f, admin, exportCommandConfirm, id, confirm), 403, string(commands.SelfApprovalDenied))
	f.code(t, "a stale data digest", exportRun(f, second, exportCommandConfirm, id, map[string]string{"data_digest": strings.Repeat("0", 64)}), 409, string(commands.EvidenceStale))
	f.code(t, "an unknown export", exportRun(f, second, exportCommandConfirm, "xp-none", confirm), 403, string(commands.PermissionDenied))
	confirmed := exportRun(f, second, exportCommandConfirm, id, confirm)
	f.ok(t, "confirm", confirmed, exportsStateConfirmed, "")
	if field(confirmed, "confirmed_by") != SampleAdmin2 || field(confirmed, "export") != id || field(confirmed, "data_digest") != data {
		t.Fatalf("confirm fields: %s", confirmed.raw)
	}
	f.ok(t, "the same confirmer again", exportRun(f, second, exportCommandConfirm, id, confirm), exportsStateConfirmed, "")
	wantReasons(t, "another user after confirmation", exportRun(f, admin, exportCommandConfirm, id, confirm), reasonExportConfirmed)
	for _, file := range []string{id + ".xlsx", id + ".detail.csv", id + ".machine.csv"} {
		down := pricingGet(f, admin, "/exports/"+id+"/files/"+file)
		sum := sha256.Sum256([]byte(down.raw))
		if down.status != 200 || down.header.Get("X-Content-SHA256") != hex.EncodeToString(sum[:]) || field(got, exportFileRole(id, file)+"_digest") != hex.EncodeToString(sum[:]) ||
			!strings.Contains(down.header.Get("Content-Disposition"), file) || down.header.Get("Cache-Control") != "no-store" {
			t.Fatalf("download %s: %d %v", file, down.status, down.header)
		}
		if strings.HasSuffix(file, ".csv") && down.header.Get("Content-Type") != exportsCSVMedia {
			t.Fatalf("csv media %s", down.header.Get("Content-Type"))
		}
	}
	f.code(t, "an unknown file", pricingGet(f, admin, "/exports/"+id+"/files/"+id+".pdf"), 404, string(commands.UnsupportedCommand))
	f.code(t, "an unknown export read", pricingGet(f, admin, "/exports/xp-none"), 404, string(commands.UnsupportedCommand))
	f.code(t, "a member without a closing right", pricingGet(f, f.as(MemberLogin), "/exports/"+id), 403, string(commands.PermissionDenied))
	f.code(t, "no session", f.readAs(actor{}, "/api/v1/exports?period="+w.period), 401, string(commands.Unauthenticated))
	f.code(t, "a bad csrf header", pricingGet(f, actor{admin.cookie, "wrong"}, "/exports?period="+w.period), 403, CodeCSRF)
	byConfirmer := exportList(f, second, "period="+w.period)
	if rows, _ := byConfirmer.body["exports"].([]any); byConfirmer.status != 200 || byConfirmer.body["ready_state"] != exportsReadyOK || len(rows) != 1 || rows[0].(map[string]any)["document_state"] != exportsDocIssued {
		t.Fatalf("the confirmer's list: %s", byConfirmer.raw)
	}
	if !reflect.ValueOf(f.s.caller).IsZero() || !reflect.ValueOf(f.s.answer).IsZero() {
		t.Fatal("the list read leaves the caller set")
	}
	f.code(t, "an unknown query key", exportList(f, admin, "period="+w.period+"&sort=up"), 422, string(commands.InvalidRequest))
	f.code(t, "a missing period", pricingGet(f, admin, "/exports"), 422, string(commands.InvalidRequest))
	detail := pricingGet(f, admin, "/exports/"+id)
	body, _ := detail.body["export"].(map[string]any)
	lines, _ := body["lines"].([]any)
	taxes, _ := body["tax_totals"].([]any)
	if detail.status != 200 || len(lines) != 2 || lines[0].(map[string]any)["row"] != "row-0" || lines[0].(map[string]any)["net"] != "10.25" || lines[1].(map[string]any)["tax"] != "0.75" ||
		len(taxes) == 0 || body["document_state"] != exportsDocIssued || body["orphaned"] != false || body["profile"] != "hb-export" || body["generator"] != exportsGenerator ||
		body["format"].(map[string]any)["profile"] != "hb-export" {
		t.Fatalf("detail: %s", detail.raw)
	}
	listed = exportList(f, admin, "period="+w.period)
	rows, _ := listed.body["exports"].([]any)
	ready, _ = listed.body["ready"].([]any)
	if listed.status != 200 || len(rows) != 1 || rows[0].(map[string]any)["state"] != exportsStateConfirmed || rows[0].(map[string]any)["confirmed_by"] != SampleAdmin2 || len(ready) != 0 {
		t.Fatalf("list after confirmation: %s", listed.raw)
	}
	if other := exportList(f, admin, "period=2001-01"); len(other.body["exports"].([]any)) != 0 {
		t.Fatalf("another period lists the export: %s", other.raw)
	}
	text := exportsJournalText(t, f)
	if strings.Count(text, `"op":"generate"`) != 1 || strings.Count(text, `"op":"confirm"`) != 1 {
		t.Fatalf("the journal does not hold one generate and one confirm: %s", text)
	}
	f.s.fault = func(at string) bool { return at == exportsDownloadFault }
	f.code(t, "a file that no longer matches its digest", pricingGet(f, admin, "/exports/"+id+"/files/"+name), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	f.s.enterHold("test")
	f.code(t, "a download during a trust hold", pricingGet(f, admin, "/exports/"+id+"/files/"+name), 503, string(commands.DependencyUnavailable))
	f.s.hold = nil
	g := f.restart(nil)
	after := pricingGet(g, g.as(AdminLogin), "/exports/"+id)
	restored, _ := after.body["export"].(map[string]any)
	if after.status != 200 || restored["state"] != exportsStateConfirmed || restored["data_digest"] != data || restored["confirmed_by"] != SampleAdmin2 {
		t.Fatalf("the export does not restore: %s", after.raw)
	}
	down := pricingGet(g, g.as(AdminLogin), "/exports/"+id+"/files/"+name)
	if sum := sha256.Sum256([]byte(down.raw)); down.status != 200 || hex.EncodeToString(sum[:]) != field(got, "xlsx_digest") {
		t.Fatalf("the restored file differs: %d", down.status)
	}

}

func TestExportConfirmRefusesAMissingDocumentAndAFailedJournal(t *testing.T) {
	w, digest, admin := exportIssuedWorld(t, true)
	f := w.f
	second := f.as(Admin2Login)
	size := f.s.exportFiles.journal.Size()
	f.s.exportFiles.max = size + 1024
	wantReasons(t, "a full journal", exportRun(f, admin, exportCommandGenerate, w.draft, map[string]string{"document_digest": digest}), reasonExportLimit)
	if f.s.exportFiles.journal.Size() != size || !f.s.exportsUsable() {
		t.Fatal("a refused generate wrote or failed the journal")
	}
	f.s.exportFiles.max = exportsJournalBytes
	got := exportRun(f, admin, exportCommandGenerate, w.draft, map[string]string{"document_digest": digest})
	f.ok(t, "generate", got, exportsStateAwaiting, "")
	id, confirm := field(got, "export"), map[string]string{"data_digest": field(got, "data_digest")}
	draft := f.s.financialIssuance.drafts[w.draft]
	delete(f.s.financialIssuance.drafts, w.draft)
	wantReasons(t, "the document is gone", exportRun(f, second, exportCommandConfirm, id, confirm), reasonDocumentUnavailable)
	listed := exportList(f, admin, "period="+w.period)
	rows, _ := listed.body["exports"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["document_state"] != exportsDocUnavailable || rows[0].(map[string]any)["orphaned"] != true {
		t.Fatalf("an orphaned export: %s", listed.raw)
	}
	f.s.financialIssuance.drafts[w.draft] = draft
	f.s.fault = func(at string) bool { return at == "exports-append" }
	f.code(t, "the append fails", exportRun(f, second, exportCommandConfirm, id, confirm), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	f.code(t, "the failed journal refuses", exportRun(f, second, exportCommandConfirm, id, confirm), 503, string(commands.DependencyUnavailable))
	f.code(t, "the failed journal refuses reads", pricingGet(f, admin, "/exports/"+id), 503, string(commands.DependencyUnavailable))
	g := f.restart(nil)
	after := pricingGet(g, g.as(AdminLogin), "/exports/"+id)
	if restored, _ := after.body["export"].(map[string]any); after.status != 200 || restored["state"] != exportsStateConfirmed {
		t.Fatalf("the synced confirmation does not restore: %s", after.raw)
	}
}

func TestExportsReplayRefusesInconsistentRecords(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	lines := []exportLineRecord{{Row: "row-0", Source: "src", Product: "prod", TaxCode: "VAT", Quantity: "1", Net: "10.25", Tax: "0.25"}}
	id := exportIdentity("doc", strings.Repeat("a", 64), strings.Repeat("b", 64))
	request := exportRequestRecord{ID: id, Kind: "settlement", TimeZone: exportsZone, Connection: "conn", Submission: "doc", Approval: strings.Repeat("b", 64), Customer: "cust",
		Period: "2026-11", Currency: "USD", Scale: 2, Lines: lines}
	probe, err := newExportsHost(nil, exportsJournalBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	probe.at = base
	art, err := probe.registry.Generate(SampleWorkspace, exportRequestOf(request), exportActor("u1"))
	if err != nil {
		t.Fatal(err)
	}
	profile, _ := exportsDecimalProfile()
	generate := exportRecord{V: 1, Op: exportsOpGenerate, Workspace: SampleWorkspace, Actor: "u1", At: base.Format(exportsTimeFormat), Export: id, Document: "doc",
		DocumentDigest: strings.Repeat("a", 64), ReviewDigest: strings.Repeat("b", 64), DocumentTotal: "10.50", Request: &request, Generator: exportsGenerator, Schema: exportsSchema, Profile: profile.ID(), ProfileRevision: profile.Revision(), Data: art.Data, Inputs: art.Inputs, Files: exportFilesOf(art.Files)}
	confirm := exportRecord{V: 1, Op: exportsOpConfirm, Workspace: SampleWorkspace, Actor: "u2", At: base.Add(time.Second).Format(exportsTimeFormat), Export: id, Data: art.Data}
	entries := func(recs ...exportRecord) []appendjournal.Entry {
		out := []appendjournal.Entry{}
		for n, rec := range recs {
			data, err := encodeExportRecord(rec)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, appendjournal.Entry{Seq: uint64(n + 1), Kind: exportsRecordKind, Body: data})
		}
		return out
	}
	restore := func(recs ...exportRecord) error {
		host, err := newExportsHost(nil, exportsJournalBytes, nil)
		if err != nil {
			t.Fatal(err)
		}
		return restoreExports(host, entries(recs...), SampleWorkspace)
	}
	if err := restore(generate, confirm); err != nil {
		t.Fatalf("a consistent journal: %v", err)
	}
	other, early, foreign, digest, version, schema, self, total, review := generate, confirm, generate, generate, generate, generate, confirm, generate, generate
	total.DocumentTotal = "10.51"
	review.ReviewDigest = strings.Repeat("c", 64)
	other.Op = "delete"
	early.At = base.Add(-time.Second).Format(exportsTimeFormat)
	foreign.Workspace = "elsewhere"
	digest.Data = strings.Repeat("0", 64)
	version.V = 2
	schema.Schema = "settlement-2"
	self.Actor = "u1"
	for name, recs := range map[string][]exportRecord{"an unknown op": {other}, "confirm before generate": {confirm}, "a duplicate generate": {generate, generate},
		"a second confirm": {generate, confirm, confirm}, "a decreasing time": {generate, early}, "a foreign workspace": {foreign}, "a data mismatch": {digest},
		"an unknown version": {version}, "another schema": {schema}, "a self confirmation": {generate, self},
		"a total that is not the line sum": {total}, "an export identity from another review": {review}} {
		if err := restore(recs...); err == nil {
			t.Errorf("%s replays", name)
		}
	}
}

func TestExportIdentityAndCapacity(t *testing.T) {
	a := exportIdentity("doc", strings.Repeat("a", 64), strings.Repeat("b", 64))
	if a == exportIdentity("doc", strings.Repeat("a", 64), strings.Repeat("c", 64)) || a == exportIdentity("doc2", strings.Repeat("a", 64), strings.Repeat("b", 64)) ||
		a != exportIdentity("doc", strings.Repeat("a", 64), strings.Repeat("b", 64)) || len(a) != 43 {
		t.Fatalf("export identity %s", a)
	}
	if exportFixed("16", 2) != "16.00" || exportFixed("-0.5", 2) != "-0.50" || exportFixed("7", 0) != "7" {
		t.Fatal("fixed amounts")
	}
	if exportText("a\tb") || exportText("") || exportText(strings.Repeat("x", exportsTextBytes+1)) || !exportText("Compute – east") {
		t.Fatal("text rules")
	}
	rec := exportRecord{V: 1, Op: exportsOpGenerate, Workspace: SampleWorkspace, Export: a, At: exportsAtBound, Files: exportPlaceholderFiles(a)}
	data, err := encodeExportRecord(rec)
	if err != nil || strings.Contains(string(data), "\n") || !strings.Contains(string(data), "9223372036854775807") {
		t.Fatalf("placeholder line %s %v", data, err)
	}
}

func exportActor(id string) exports.Actor { return exports.Actor{ID: id, Kind: exports.KindHuman} }
