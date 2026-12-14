package server

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

func exportServiceAnswer(t *testing.T, f world, root actor) gate.Answer {
	t.Helper()
	svc := f.newService(root, "export-robot")
	id, ref, _ := f.issued(root, svc, "30")
	raw := secretBytes(t, f.collect(root, ref).body["secret"].(string))
	answer, err := f.s.identity.Boundary().AccessByCredential(id, verifierOf(raw))
	if err != nil || answer.Kind() != identity.Service {
		t.Fatalf("service answer %+v %v", answer, err)
	}
	return gate.Answer(answer)
}

func exportDirect(f world, answer gate.Answer, command, target string, fields ...commands.Value) commands.Result {
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	f.s.answer = answer
	defer func() { f.s.answer = gate.Answer{} }()
	n := keys.Add(1)
	return f.s.commands.Execute(commands.Call{Answer: answer, Client: ConsoleClient, Request: "req-export-direct", Command: command, Target: target,
		Key: fmt.Sprintf("export-direct-%d", n), Expected: f.s.Revision(), Rationale: "direct", Fields: fields})
}

func exportReplaceIssue(t *testing.T, w issuedWorld, reference string) {
	t.Helper()
	closingDirect(t, w.f, func(c *closingHost) error {
		rec := closingRecord{V: closingRecordVersion, Op: closingOpItemReplace, Reason: reasonIssueEvidenceStale, Workspace: SampleWorkspace, Actor: SampleAdmin, At: c.at.Format(closingTimeFormat),
			CycleID: w.cycle, Contract: w.contract, Stage: closing.StageIssue, Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: reference}}
		if _, err := c.apply(&rec, false); err != nil {
			return err
		}
		return c.append(recordClosingCommand, rec)
	})
}

func TestExportContentRefusesEveryIntegrityBreak(t *testing.T) {
	w, _, _ := exportIssuedWorld(t, true)
	f := w.f
	a := f.s.financialIssuance
	origin, err := draftOriginSource(a.drafts[w.draft])
	f.must(err)
	p, err := a.retainedDraft(SampleWorkspace, w.draft)
	f.must(err)
	_, result, err := f.s.documentERP.resultRecord(SampleWorkspace, origin.Basis.Result, origin.Basis.ResultDigest)
	f.must(err)
	if _, err := exportContent(p, origin, result); err != nil {
		t.Fatalf("the issued document does not pass: %v", err)
	}
	type input struct {
		p      financialDraftObservation
		source financialIssuanceSourceView
		result financialERPResultBasis
	}
	fresh := func() input {
		in := input{p: p, source: origin, result: result}
		in.p.Draft.Draft.Lines = slices.Clone(p.Draft.Draft.Lines)
		in.source.Basis.Rows = slices.Clone(origin.Basis.Rows)
		in.result.Preparation.Submission.Lines = slices.Clone(result.Preparation.Submission.Lines)
		return in
	}
	line := func(in *input) int {
		return slices.IndexFunc(in.result.Preparation.Submission.Lines, func(l erpledger.Line) bool { return l.ID == in.source.Basis.Rows[0].Line })
	}
	cases := map[string]struct {
		change func(in *input)
		code   commands.Code
	}{
		"result rows differ from the source rows": {func(in *input) { in.source.Basis.Rows[0].Net = "10.26" }, commands.EvidenceStale},
		"a missing submission line": {func(in *input) {
			in.result.Preparation.Submission.Lines = slices.Delete(in.result.Preparation.Submission.Lines, line(in), line(in)+1)
		}, commands.EvidenceStale},
		"a duplicate submission line": {func(in *input) {
			in.result.Preparation.Submission.Lines = append(in.result.Preparation.Submission.Lines, in.result.Preparation.Submission.Lines[line(in)])
		}, commands.EvidenceStale},
		"an empty tax code":               {func(in *input) { in.result.Preparation.Submission.Lines[line(in)].TaxCode = "" }, commands.EvidenceStale},
		"a row sum that is not the total": {func(in *input) { in.p.Draft.Draft.Total = "17" }, commands.EvidenceStale},
		"a draft line unlike the rebuilt": {func(in *input) {
			in.p.Draft.Draft.Lines[0] = issuance.Line{Text: "Row other / net", Amount: in.p.Draft.Draft.Lines[0].Amount}
		}, commands.EvidenceStale},
		"another currency":                   {func(in *input) { in.p.Draft.Draft.Currency = "EUR" }, commands.EvidenceStale},
		"another scale":                      {func(in *input) { in.p.Draft.Draft.Scale = 3 }, commands.EvidenceStale},
		"a review digest that is not 64-hex": {func(in *input) { in.p.Review.Digest = "review" }, commands.EvidenceStale},
		"a source text with a control char":  {func(in *input) { in.result.Preparation.Submission.Lines[line(in)].Source = "src\x01" }, commands.UnsupportedCapability},
	}
	for name, c := range cases {
		in := fresh()
		c.change(&in)
		_, err := exportContent(in.p, in.source, in.result)
		if err == nil {
			t.Fatalf("%s passes", name)
		}
		documentFailure(t, err, c.code)
	}
	if _, err := exportContent(p, origin, result); err != nil {
		t.Fatalf("a case changed the stored evidence: %v", err)
	}
}

func TestExportGenerateRefusesBeforeIssueForeignAndNonHuman(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	generate := map[string]string{"document_digest": digest}
	wantReasons(t, "a submitted draft", exportRun(f, admin, exportCommandGenerate, w.draft, generate), reasonDocumentNotIssued)
	w.approveDraft(t)
	digest = f.s.financialIssuance.drafts[w.draft].Digest
	generate["document_digest"] = digest
	w.coverCharges(t)
	wantReasons(t, "the approve item is still open", exportRun(f, admin, exportCommandGenerate, w.draft, generate), reasonDocumentMismatch)
	foreign := f.s.financialIssuance.drafts[w.draft]
	foreign.Workspace = "other-workspace"
	f.s.financialIssuance.drafts["issue-draft-foreign"] = foreign
	other := exportRun(f, admin, exportCommandGenerate, "issue-draft-foreign", generate)
	missing := exportRun(f, admin, exportCommandGenerate, "issue-draft-none", generate)
	if other.status != 403 || other.body["code"] != string(commands.PermissionDenied) || other.status != missing.status ||
		fmt.Sprint(other.body["code"], other.body["fields"], other.body["next_action"]) != fmt.Sprint(missing.body["code"], missing.body["fields"], missing.body["next_action"]) {
		t.Fatalf("foreign and missing drafts differ: %s vs %s", other.raw, missing.raw)
	}
	delete(f.s.financialIssuance.drafts, "issue-draft-foreign")
	f.s.cfg.Seed = SeedNone
	f.code(t, "a non-sample seed", exportRun(f, admin, exportCommandGenerate, w.draft, generate), 501, string(commands.UnsupportedCapability))
	f.s.cfg.Seed = SeedSample
	service := exportServiceAnswer(t, f, admin)
	got := exportDirect(f, service, exportCommandGenerate, w.draft, commands.Value{Name: "document_digest", Value: digest})
	if got.Err == nil || got.Err.Code != commands.PermissionDenied {
		t.Fatalf("a service generates: %+v", got)
	}
	confirm := exportDirect(f, service, exportCommandConfirm, "xp-none", commands.Value{Name: "data_digest", Value: strings.Repeat("0", 64)})
	if confirm.Err == nil || confirm.Err.Code != commands.PermissionDenied {
		t.Fatalf("a service confirms: %+v", confirm)
	}
	f.s.domain.Lock()
	code := f.s.exportsAdmitted(identity.Answer(service))
	f.s.domain.Unlock()
	if code != commands.PermissionDenied {
		t.Fatalf("a service is admitted to the reads and downloads: %q", code)
	}
}

func TestExportOfAReplacedDocument(t *testing.T) {
	w, digest, admin := exportIssuedWorld(t, true)
	f := w.f
	second := f.as(Admin2Login)
	got := exportRun(f, admin, exportCommandGenerate, w.draft, map[string]string{"document_digest": digest})
	f.ok(t, "generate", got, exportsStateAwaiting, "")
	id, confirm := field(got, "export"), map[string]string{"data_digest": field(got, "data_digest")}
	exportReplaceIssue(t, w, "issue-draft-replacement")
	wantReasons(t, "a replaced document", exportRun(f, second, exportCommandConfirm, id, confirm), reasonDocumentNotCurrent)
	listed := exportList(f, second, "period="+w.period)
	rows, _ := listed.body["exports"].([]any)
	if listed.body["ready_state"] != exportsReadyDenied || len(rows) != 1 || rows[0].(map[string]any)["document_state"] != exportsDocNotCurrent || rows[0].(map[string]any)["orphaned"] != true {
		t.Fatalf("a replaced document's file: %s", listed.raw)
	}
	f.ok(t, "issue the document again", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), closing.ItemDone, "")
	f.ok(t, "confirm while issued", exportRun(f, second, exportCommandConfirm, id, confirm), exportsStateConfirmed, "")
	exportReplaceIssue(t, w, "issue-draft-replacement-2")
	down := pricingGet(f, admin, "/exports/"+id+"/files/"+id+".xlsx")
	if down.status != 200 || down.header.Get("X-Content-SHA256") != field(got, "xlsx_digest") {
		t.Fatalf("a confirmed file of a replaced document does not download: %d", down.status)
	}
	detail := pricingGet(f, admin, "/exports/"+id)
	if body, _ := detail.body["export"].(map[string]any); body["document_state"] != exportsDocNotCurrent || body["orphaned"] != false || body["state"] != exportsStateConfirmed {
		t.Fatalf("a confirmed file of a replaced document: %s", detail.raw)
	}
}

func TestExportsListPagesAndFilters(t *testing.T) {
	f := setup(t, SeedSample).ready()
	host := f.s.exportFiles
	f.s.domain.Lock()
	host.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ids := []string{}
	for i := 0; i < 55; i++ {
		document := "doc-" + strconv.Itoa(i)
		customer := []string{"cust-a", "cust-b"}[i%2]
		id := exportIdentity(document, strings.Repeat("a", 64), strings.Repeat("b", 64))
		request := exportRequestRecord{ID: id, Kind: "settlement", TimeZone: exportsZone, Connection: "conn", Submission: document, Approval: strings.Repeat("b", 64), Customer: customer,
			Period: "2026-11", Currency: "USD", Scale: 2, Lines: []exportLineRecord{{Row: "row-0", Source: "src", Product: "prod", TaxCode: "VAT", Quantity: "1", Net: "1.25", Tax: "0.25"}}}
		art, err := host.registry.Generate(SampleWorkspace, exportRequestOf(request), exportActor(SampleAdmin))
		if err != nil {
			f.s.domain.Unlock()
			t.Fatal(err)
		}
		host.remember(SampleWorkspace, exportRecord{Export: id, Document: document, DocumentTotal: "1.50", Request: &request}, art)
		ids = append(ids, id)
	}
	f.s.domain.Unlock()
	admin := f.as(AdminLogin)
	first := exportList(f, admin, "period=2026-11")
	rows, _ := first.body["exports"].([]any)
	if first.status != 200 || len(rows) != exportsPage || rows[0].(map[string]any)["export"] != ids[54] || first.body["next"] != ids[5] ||
		rows[0].(map[string]any)["document_state"] != exportsDocUnavailable || rows[0].(map[string]any)["total"] != "1.50" {
		t.Fatalf("first page: %d %v %v", len(rows), first.body["next"], first.status)
	}
	second := exportList(f, admin, "period=2026-11&after="+ids[5])
	rest, _ := second.body["exports"].([]any)
	if len(rest) != 5 || rest[4].(map[string]any)["export"] != ids[0] || second.body["next"] != nil {
		t.Fatalf("second page: %s", second.raw)
	}
	only := exportList(f, admin, "period=2026-11&customer=cust-a")
	if picked, _ := only.body["exports"].([]any); len(picked) != 28 || picked[0].(map[string]any)["customer"] != "cust-a" {
		t.Fatalf("customer filter: %d", len(picked))
	}
	f.code(t, "an after that names nothing", exportList(f, admin, "period=2026-11&after=xp-none"), 422, string(commands.InvalidRequest))
	if none := exportList(f, admin, "period=2026-10"); len(none.body["exports"].([]any)) != 0 {
		t.Fatalf("another month: %s", none.raw)
	}
}
