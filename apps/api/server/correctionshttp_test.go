package server

import (
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
)

const correctionTestIdle = 2 * time.Hour

func correctionRun(f world, a actor, kind, target string, fields map[string]string) reply {
	f.t.Helper()
	if fields == nil {
		fields = map[string]string{}
	}
	return f.runWith(a, f.s.Revision(), correctionCommand+kind, target, fields)
}

func correctionCreditFields(original, digest, lines string) map[string]string {
	return map[string]string{"original": original, "original_digest": digest, "kind": correctionKindCredit, "reason": "price_error", "evidence": "case-1", "lines": lines}
}

func closedIssuedWorld(t *testing.T) issuedWorld {
	t.Helper()
	w := submittedIssueWorld(t)
	w.j.grant(t, w.f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.j.grant(t, w.f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin2)
	w.approveDraft(t)
	w.f.advance(correctionTestIdle)
	return w
}

func TestCorrectionCreditOnAClosedRunsIssueEvidence(t *testing.T) {
	w := closedIssuedWorld(t)
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	p := f.s.financialIssuance.drafts[w.draft]
	scale := p.Draft.Scale
	unit := correctionFormat(big.NewInt(1), scale)
	lines := `[{"line":0,"amount":"` + unit + `"}]`
	fields := correctionCreditFields(w.draft, p.Digest, lines)
	wantReasons(t, "an open run", correctionRun(f, admin, recordCorrectionRequest, "c-0", fields), reasonRunNotClosed)
	w.completeApprove(t, admin)
	w.waive(t, admin, second, "sample-contract-03")
	proposal := closingRun(f, admin, billRunOpPropose, w.cycle, nil)
	f.ok(t, "propose close", proposal, closingClosePending, "")
	f.ok(t, "approve close", closingRun(f, second, billRunOpApprove, w.cycle, map[string]string{"digest": field(proposal, "digest")}), closingCloseClosed, "")
	wantReasons(t, "a document that is not the issue evidence", correctionRun(f, admin, recordCorrectionRequest, "c-0", fields), reasonDocumentNotEvidence)
	f.ok(t, "issue after close", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, p.Digest)), closing.ItemDone, "")
	f.code(t, "without a closing right", correctionRun(f, f.as(Admin3Login), recordCorrectionRequest, "c-0", fields), 403, string(commands.PermissionDenied))
	f.code(t, "a stale original digest", correctionRun(f, admin, recordCorrectionRequest, "c-0", correctionCreditFields(w.draft, strings.Repeat("0", 64), lines)), 409, string(commands.EvidenceStale))
	f.code(t, "an unknown original", correctionRun(f, admin, recordCorrectionRequest, "c-0", correctionCreditFields("issue-draft-none", p.Digest, lines)), 403, string(commands.PermissionDenied))
	wantReasons(t, "an unknown line", correctionRun(f, admin, recordCorrectionRequest, "c-0", correctionCreditFields(w.draft, p.Digest, `[{"line":99,"amount":"`+unit+`"}]`)), reasonLineUnknown)
	f.code(t, "an unknown correction", correctionRun(f, second, recordCorrectionApprove, "c-none", map[string]string{"digest": "d"}), 403, string(commands.PermissionDenied))
	withdrawn := correctionRun(f, admin, recordCorrectionRequest, "c-0", fields)
	f.ok(t, "request", withdrawn, correctionStateRequested, "")
	f.ok(t, "a repeated request", correctionRun(f, admin, recordCorrectionRequest, "c-0", fields), correctionStateRequested, "")
	f.code(t, "a changed repeat", correctionRun(f, admin, recordCorrectionRequest, "c-0", correctionCreditFields(w.draft, p.Digest, `[{"line":0,"amount":"`+unit+`"},{"line":0,"amount":"`+unit+`"}]`)), 422, string(commands.InvalidStage))
	wantReasons(t, "a second open correction", correctionRun(f, admin, recordCorrectionRequest, "c-1", fields), reasonCorrectionPending)
	wantReasons(t, "another member withdraws", correctionRun(f, second, recordCorrectionWithdraw, "c-0", nil), reasonNotRequester)
	f.ok(t, "withdraw", correctionRun(f, admin, recordCorrectionWithdraw, "c-0", nil), correctionStateWithdrawn, "")
	requested := correctionRun(f, admin, recordCorrectionRequest, "c-1", fields)
	f.ok(t, "request again", requested, correctionStateRequested, "")
	if field(requested, "difference") != "-"+unit || field(requested, "original") != w.draft {
		t.Fatalf("request outcome %s", requested.raw)
	}
	approve := map[string]string{"digest": field(requested, "digest")}
	f.code(t, "the requester approves", correctionRun(f, admin, recordCorrectionApprove, "c-1", approve), 403, string(commands.SelfApprovalDenied))
	f.code(t, "a stale correction digest", correctionRun(f, second, recordCorrectionApprove, "c-1", map[string]string{"digest": strings.Repeat("1", 64)}), 409, string(commands.EvidenceStale))
	applied := correctionRun(f, second, recordCorrectionApprove, "c-1", approve)
	f.ok(t, "approve", applied, correctionStateApplied, "")
	if field(applied, "credit_note") != correctionCreditPrefix+"c-1" || field(applied, "credit_total") != unit {
		t.Fatalf("approve outcome %s", applied.raw)
	}
	f.ok(t, "a repeated approval", correctionRun(f, second, recordCorrectionApprove, "c-1", approve), correctionStateApplied, "")
	wantReasons(t, "a second credit", correctionRun(f, admin, recordCorrectionRequest, "c-2", fields), reasonCreditUsed)
	list := pricingGet(f, admin, "/corrections?period="+w.period)
	rows, _ := list.body["corrections"].([]any)
	chains, _ := list.body["chains"].([]any)
	totals, _ := list.body["totals"].([]any)
	if list.status != 200 || len(rows) != 2 || len(chains) != 1 || len(totals) != 1 || list.body["partial"] != false {
		t.Fatalf("corrections list %s", list.raw)
	}
	total := totals[0].(map[string]any)
	if total["invoiced"] != p.Draft.Total || total["credited"] != unit {
		t.Fatalf("totals %v", total)
	}
	detail := pricingGet(f, admin, "/corrections/c-1")
	if detail.status != 200 || detail.body["correction"].(map[string]any)["credit_note"].(map[string]any)["id"] != correctionCreditPrefix+"c-1" {
		t.Fatalf("correction detail %s", detail.raw)
	}
	f.code(t, "a missing correction", pricingGet(f, admin, "/corrections/c-none"), 404, string(commands.UnsupportedCommand))
	f.code(t, "a missing original", pricingGet(f, admin, "/corrections?original=none"), 404, string(commands.UnsupportedCommand))
	f.code(t, "both filters", pricingGet(f, admin, "/corrections?period="+w.period+"&original="+w.draft), 422, string(commands.InvalidRequest))
	f.code(t, "no filter", pricingGet(f, admin, "/corrections"), 422, string(commands.InvalidRequest))
	f.code(t, "a detail query", pricingGet(f, admin, "/corrections/c-1?x=1"), 422, string(commands.InvalidRequest))
	byOriginal := pricingGet(f, admin, "/corrections?original="+w.draft)
	if got, _ := byOriginal.body["corrections"].([]any); byOriginal.status != 200 || len(got) != 2 {
		t.Fatalf("corrections by original %s", byOriginal.raw)
	}
	g := f.restart(nil)
	if e := g.s.corrections.entry(SampleWorkspace, "c-1"); e == nil || e.state != correctionStateApplied || e.credit == nil || e.credit.Total != unit {
		t.Fatalf("restored correction %+v", e)
	}
	if e := g.s.corrections.entry(SampleWorkspace, "c-0"); e == nil || e.state != correctionStateWithdrawn {
		t.Fatalf("restored withdrawn correction %+v", e)
	}
	g.s.enterHold("test")
	g.code(t, "a trust hold refuses a request", correctionRun(g, g.as(AdminLogin), recordCorrectionRequest, "c-3", fields), 503, string(commands.DependencyUnavailable))
}
