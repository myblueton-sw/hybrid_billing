package server

import (
	"math/big"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/corrections"
)

type stubbedCorrectionLive struct {
	serverCorrectionLive
	extra map[string]correctionDoc
}

func (l stubbedCorrectionLive) document(workspace, actor, id string) (correctionDoc, bool, error) {
	if d, ok := l.extra[id]; ok && workspace == SampleWorkspace {
		return d, true, nil
	}
	return l.serverCorrectionLive.document(workspace, actor, id)
}

func (l stubbedCorrectionLive) current(workspace string, d correctionDoc) (bool, error) {
	if _, ok := l.extra[d.Draft]; ok {
		return true, nil
	}
	return l.serverCorrectionLive.current(workspace, d)
}

func (l stubbedCorrectionLive) evidence(workspace string, d correctionDoc) (bool, error) {
	if _, ok := l.extra[d.Draft]; ok {
		return false, nil
	}
	return l.serverCorrectionLive.evidence(workspace, d)
}

func closeAndIssue(t *testing.T, w issuedWorld) {
	t.Helper()
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	w.completeApprove(t, admin)
	w.waive(t, admin, second, "sample-contract-03")
	proposal := closingRun(f, admin, billRunOpPropose, w.cycle, nil)
	f.ok(t, "propose close", proposal, closingClosePending, "")
	f.ok(t, "approve close", closingRun(f, second, billRunOpApprove, w.cycle, map[string]string{"digest": field(proposal, "digest")}), closingCloseClosed, "")
	f.ok(t, "issue after close", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, f.s.financialIssuance.drafts[w.draft].Digest)), closing.ItemDone, "")
}

func TestCorrectionReissueOverHTTPWithTrustHold(t *testing.T) {
	w := closedIssuedWorld(t)
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	closeAndIssue(t, w)
	p := f.s.financialIssuance.drafts[w.draft]
	probe := correctionRun(f, admin, recordCorrectionRequest, "r-probe", correctionCreditFields(w.draft, p.Digest, `[{"line":0,"amount":"`+correctionFormat(big.NewInt(1), p.Draft.Scale)+`"}]`))
	f.ok(t, "probe request", probe, correctionStateRequested, "")
	original := *f.s.corrections.entry(SampleWorkspace, "r-probe").request.Original
	f.ok(t, "probe withdraw", correctionRun(f, admin, recordCorrectionWithdraw, "r-probe", nil), correctionStateWithdrawn, "")
	r := original
	r.Draft, r.DraftDigest, r.Candidate, r.CandidateDigest, r.Submitter, r.Approver = "replacement-1", strings.Repeat("e", 64), "replacement-candidate", strings.Repeat("f", 64), "replacement-submitter", "replacement-approver"
	f.s.corrections.live = stubbedCorrectionLive{serverCorrectionLive: serverCorrectionLive{s: f.s}, extra: map[string]correctionDoc{r.Draft: r}}
	fields := map[string]string{"original": w.draft, "original_digest": original.DraftDigest, "kind": correctionKindReissue, "reason": corrections.ReasonLateSource, "evidence": "case-2",
		"replacement": r.Draft, "replacement_digest": r.DraftDigest}
	f.code(t, "a reissue with lines", correctionRun(f, admin, recordCorrectionRequest, "r-0", func() map[string]string {
		bad := map[string]string{"lines": `[{"line":0,"amount":"1"}]`}
		for k, v := range fields {
			bad[k] = v
		}
		return bad
	}()), 422, string(commands.InvalidRequest))
	f.code(t, "a stale replacement digest", correctionRun(f, admin, recordCorrectionRequest, "r-0", func() map[string]string {
		bad := map[string]string{}
		for k, v := range fields {
			bad[k] = v
		}
		bad["replacement_digest"] = strings.Repeat("0", 64)
		return bad
	}()), 409, string(commands.EvidenceStale))
	requested := correctionRun(f, admin, recordCorrectionRequest, "r-1", fields)
	f.ok(t, "reissue request", requested, correctionStateRequested, "")
	if field(requested, "replacement") != r.Draft || field(requested, "target") != "0" {
		t.Fatalf("reissue outcome %s", requested.raw)
	}
	applied := correctionRun(f, second, recordCorrectionApprove, "r-1", map[string]string{"digest": field(requested, "digest")})
	f.ok(t, "reissue approve", applied, correctionStateApplied, "")
	if field(applied, "credit_total") != original.Total {
		t.Fatalf("the reissue did not credit the whole original: %s", applied.raw)
	}
	wantReasons(t, "a credit on the replaced original", correctionRun(f, admin, recordCorrectionRequest, "r-2", correctionCreditFields(w.draft, original.DraftDigest, `[{"line":0,"amount":"`+correctionFormat(big.NewInt(1), original.Scale)+`"}]`)), reasonOriginalReplaced)
	list := pricingGet(f, admin, "/corrections?original="+r.Draft)
	chains, _ := list.body["chains"].([]any)
	if list.status != 200 || len(chains) != 1 || chains[0].(map[string]any)["head"] != r.Draft || chains[0].(map[string]any)["root"] != w.draft {
		t.Fatalf("the chain does not end at the replacement: %s", list.raw)
	}
	headCredit := correctionCreditFields(r.Draft, r.DraftDigest, `[{"line":0,"amount":"`+correctionFormat(big.NewInt(1), r.Scale)+`"}]`)
	pending := correctionRun(f, admin, recordCorrectionRequest, "r-3", headCredit)
	f.ok(t, "a credit on the chain head", pending, correctionStateRequested, "")
	f.s.enterHold("test")
	f.code(t, "a trust hold refuses approval", correctionRun(f, second, recordCorrectionApprove, "r-3", map[string]string{"digest": field(pending, "digest")}), 503, string(commands.DependencyUnavailable))
	f.ok(t, "a trust hold allows withdraw", correctionRun(f, admin, recordCorrectionWithdraw, "r-3", nil), correctionStateWithdrawn, "")
	g := f.restart(nil)
	if st := g.s.corrections.spaces[SampleWorkspace].docs[w.draft]; st == nil || st.replacedBy != r.Draft || st.effective().Sign() != 0 {
		t.Fatalf("the restored original %+v", st)
	}
}

func TestCorrectionReadsNeverShowAnotherWorkspace(t *testing.T) {
	w := closedIssuedWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	closeAndIssue(t, w)
	theirs := correctionTestDoc(w.draft, "cand-o", 10000)
	theirs.Period = w.period
	rec := correctionRecord{V: correctionRecordVersion, Op: recordCorrectionRequest, Workspace: "other-ws", Actor: "other-user", At: f.s.clock().UTC().Format(correctionTimeFormat), ID: "other-c",
		Kind: correctionKindCredit, Reason: corrections.ReasonOther, Evidence: "e", Original: &theirs, Lines: []correctionLineRecord{line(0, "1")}}
	if _, err := f.s.corrections.apply(rec, false); err != nil {
		t.Fatal(err)
	}
	if missing, other := pricingGet(f, admin, "/corrections/never-c"), pricingGet(f, admin, "/corrections/other-c"); other.status != 404 || withoutRequest(other) != withoutRequest(missing) {
		t.Fatalf("another workspace's correction %s vs %s", other.raw, missing.raw)
	}
	if missing, other := pricingGet(f, admin, "/corrections?original=never-draft"), pricingGet(f, admin, "/corrections?original="+w.draft); other.status != 404 || withoutRequest(other) != withoutRequest(missing) {
		t.Fatalf("another workspace's original %s vs %s", other.raw, missing.raw)
	}
	list := pricingGet(f, admin, "/corrections?period="+w.period)
	rows, _ := list.body["corrections"].([]any)
	chains, _ := list.body["chains"].([]any)
	if list.status != 200 || len(rows) != 0 || len(chains) != 0 || strings.Contains(list.raw, "other-c") {
		t.Fatalf("the period read shows another workspace: %s", list.raw)
	}
	f.code(t, "approving another workspace's correction", correctionRun(f, w.f.as(Admin2Login), recordCorrectionApprove, "other-c", map[string]string{"digest": "d"}), 403, string(commands.PermissionDenied))
}

func correctionHandlerWorld(t *testing.T) (world, *fakeCorrectionLive) {
	t.Helper()
	f := setup(t, SeedSample).ready()
	fake := newFakeCorrectionLive()
	f.s.corrections.live = fake
	return f, fake
}

func correctionContext(user, target string, fields map[string]string) commands.Context {
	return commands.Context{Workspace: SampleWorkspace, User: user, Target: target, Rationale: "r", Fields: fields}
}

func reissueFields(o, r correctionDoc) map[string]string {
	return map[string]string{"original": o.Draft, "original_digest": o.DraftDigest, "kind": correctionKindReissue, "reason": corrections.ReasonLateSource, "evidence": "e",
		"replacement": r.Draft, "replacement_digest": r.DraftDigest}
}

func TestCorrectionHandlerChecksTheReplacementAtRequestAndApproval(t *testing.T) {
	f, fake := correctionHandlerWorld(t)
	o := fake.add(correctionTestDoc("orig", "cand-1", 10000))
	r := correctionTestDoc("repl", "cand-2", 12000)
	r.Submitter, r.Approver = "repl-submitter", "repl-approver"
	fake.add(r)
	request := correctionHandler{s: f.s, kind: recordCorrectionRequest}
	approve := correctionHandler{s: f.s, kind: recordCorrectionApprove}
	try := func(h correctionHandler, user, target string, fields map[string]string) (*correctionEntry, error) {
		rec := correctionRecord{V: correctionRecordVersion, Op: h.kind, Workspace: SampleWorkspace, Actor: user, Rationale: "r", ID: target}
		ctx := correctionContext(user, target, fields)
		if h.kind == recordCorrectionRequest {
			e, _, err := h.request(ctx, &rec)
			return e, err
		}
		e, _, err := h.approve(ctx, &rec)
		return e, err
	}
	fake.issued[r.Draft] = false
	_, err := try(request, "requester-1", "h1", reissueFields(o, r))
	wantCorrectionReason(t, "an unissued replacement", err, commands.PrerequisiteFailed, reasonReplacementIssued)
	fake.issued[r.Draft] = true
	fake.stale[r.Draft] = true
	_, err = try(request, "requester-1", "h1", reissueFields(o, r))
	wantCorrectionReason(t, "a replacement that is not current", err, commands.PrerequisiteFailed, reasonReplacementCurrent)
	fake.stale[r.Draft] = false
	fake.inUse[r.Draft] = true
	_, err = try(request, "requester-1", "h1", reissueFields(o, r))
	wantCorrectionReason(t, "a replacement that is issue evidence", err, commands.PrerequisiteFailed, reasonReplacementInUse)
	fake.inUse[r.Draft] = false
	e, err := try(request, "requester-1", "h1", reissueFields(o, r))
	if err != nil || e.state != correctionStateRequested {
		t.Fatalf("reissue request %+v %v", e, err)
	}
	digest := map[string]string{"digest": e.digest}
	for _, who := range []string{r.Submitter, r.Approver, o.Approver, "requester-1"} {
		_, err = try(approve, who, "h1", digest)
		wantCorrectionReason(t, "approval by "+who, err, commands.SelfApprovalDenied, "")
	}
	fake.stale[r.Draft] = true
	_, err = try(approve, "approver-1", "h1", digest)
	wantCorrectionReason(t, "a replacement no longer current at approval", err, commands.PrerequisiteFailed, reasonReplacementCurrent)
	fake.stale[r.Draft] = false
	fake.inUse[r.Draft] = true
	_, err = try(approve, "approver-1", "h1", digest)
	wantCorrectionReason(t, "a replacement used as evidence at approval", err, commands.PrerequisiteFailed, reasonReplacementInUse)
	fake.inUse[r.Draft] = false
	changed := r
	changed.Total, changed.Lines = "121", []correctionDocLine{{Amount: "121"}}
	fake.docs[r.Draft] = changed
	_, err = try(approve, "approver-1", "h1", digest)
	wantCorrectionReason(t, "a replacement that changed after the request", err, commands.EvidenceStale, "")
	fake.docs[r.Draft] = r
	moved := o
	moved.Approver = "someone-else"
	fake.docs[o.Draft] = moved
	_, err = try(approve, "approver-1", "h1", digest)
	wantCorrectionReason(t, "an original that changed after the request", err, commands.EvidenceStale, "")
	fake.docs[o.Draft] = o
	fake.roots[o.Draft] = reasonRunNotClosed
	_, err = try(approve, "approver-1", "h1", digest)
	wantCorrectionReason(t, "an original that stopped being issue evidence", err, commands.PrerequisiteFailed, reasonDocumentNotEvidence)
	fake.roots[o.Draft] = ""
	if e, err = try(approve, "approver-1", "h1", digest); err != nil || e.state != correctionStateApplied || e.credit == nil || e.credit.Total != "100" {
		t.Fatalf("reissue approve %+v %v", e, err)
	}
}

func TestCorrectionTotalsRescaleMixedScalesInOneCurrency(t *testing.T) {
	b := newCorrectionTestBed(t)
	coarse := correctionTestDoc("coarse", "cand-1", 10000)
	fine := correctionTestDoc("fine", "cand-2")
	fine.Scale, fine.Lines, fine.Total = 4, []correctionDocLine{{Amount: "1.2345"}}, "1.2345"
	if _, err := b.credit("m1", coarse, line(0, "0.5")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.approve("m1"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.credit("m2", fine, line(0, "0.0005")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.approve("m2"); err != nil {
		t.Fatal(err)
	}
	sp := b.h.spaces[SampleWorkspace]
	want := correctionTotalRead{Currency: "USD", Invoiced: "101.2345", Reissued: "0", Credited: "0.5005", Net: "100.734"}
	for _, order := range [][]string{{"coarse", "fine"}, {"fine", "coarse"}} {
		chains := []correctionChainRead{b.h.chain(sp, order[0]), b.h.chain(sp, order[1])}
		if got := correctionTotals(sp, chains); len(got) != 1 || got[0] != want {
			t.Fatalf("totals in order %v: %+v, want %+v", order, got, want)
		}
	}
}
