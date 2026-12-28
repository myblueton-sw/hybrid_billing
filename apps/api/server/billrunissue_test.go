package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
)

type issuedWorld struct {
	f        world
	j        *journeySetup
	reviewer string
	final    string
	draft    string
	contract string
	period   string
	cycle    string
}

func issueRun(f world, a actor, cycle string, fields map[string]string) reply {
	f.t.Helper()
	return f.runWith(a, f.s.Revision(), billRunCommand+billRunOpIssue, cycle, fields)
}

func issueFields(contract, document, digest string) map[string]string {
	return map[string]string{"contract": contract, "document": document, "document_digest": digest}
}

func submittedIssueWorld(t *testing.T) issuedWorld {
	t.Helper()
	var j *journeySetup
	f, _, _, final := issuanceSourceWorld(t, func(f world) { j = completeJourneySetup(t, f, "") })
	w := issuedWorld{f: f, j: j, reviewer: provisionJourneyDrafts(t, f, j), final: final, draft: "issue-draft"}
	f.ok(t, "submit", draftRun(f, f.as(MemberLogin), "issuance_draft.submit", w.draft, journeySubmission(j.configuration, "issuance-final", final)), "submitted", "")
	source, err := draftOriginSource(f.s.financialIssuance.drafts[w.draft])
	f.must(err)
	w.contract, w.period = source.Basis.Contract.ContractID, source.Basis.Period
	closingCalendar(t, f)
	w.cycle = closingCycle(t, f, w.period, w.contract, "sample-contract-03")
	return w
}

func (w issuedWorld) approveDraft(t *testing.T) {
	t.Helper()
	f := w.f
	p := f.s.financialIssuance.drafts[w.draft]
	member, reviewer := f.as(MemberLogin), f.as(w.reviewer)
	review := map[string]string{"draft": w.draft, "draft_digest": p.Digest, "binding": w.j.binding, "binding_digest": w.j.bindingDigest}
	f.code(t, "the submitter approving its own draft", draftRun(f, member, "issuance_draft.prepare_approval", w.draft+"-own", review), 403, string(commands.PermissionDenied))
	prepared := draftRun(f, reviewer, "issuance_draft.prepare_approval", w.draft+"-review", review)
	f.ok(t, "prepare", prepared, "prepared", "")
	f.ok(t, "approve", draftRun(f, reviewer, "issuance_draft.approve", w.draft+"-review", map[string]string{"digest": field(prepared, "review_digest")}), "approved", "")
}

func (w issuedWorld) coverCharges(t *testing.T) string {
	t.Helper()
	store := &w.f.s.chargeProducer.candidates
	store.mu.Lock()
	delete(store.records, [2]string{SampleWorkspace, "subject-candidate"})
	store.mu.Unlock()
	covered, ok, err := w.f.s.coverage(SampleWorkspace, w.contract, w.period)
	if err != nil || !ok || len(covered) != 1 {
		t.Fatalf("coverage %v %v %v", covered, ok, err)
	}
	return covered[0].Approval
}

func (w issuedWorld) completeApprove(t *testing.T, admin actor) {
	t.Helper()
	complete := item(w.contract, closing.StageApprove)
	complete["approval"] = w.coverCharges(t)
	w.f.ok(t, "approve item", closingRun(w.f, admin, closingOpItemComplete, w.cycle, complete), closing.ItemDone, "")
}

func issueItem(t *testing.T, f world, cycle, contract string) closing.ItemView {
	t.Helper()
	v, err := f.s.closing.registry.Item(SampleWorkspace, cycle, contract, closing.StageIssue, f.s.clock())
	f.must(err)
	return v
}

func TestBillRunIssueCompletesTheClosingItemWithTheApprovedDocument(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	fields := issueFields(w.contract, w.draft, digest)
	f.code(t, "without draft inspection", issueRun(f, admin, w.cycle, fields), 403, string(commands.PermissionDenied))
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	listed := documentRead(f, admin, "issuance_draft.list", SampleWorkspace, map[string]string{})
	inspected := documentRead(f, admin, "issuance_draft.inspect", w.draft, map[string]string{})
	if listed.status != 200 || field(listed, "count") != "1" || inspected.status != 200 || field(inspected, "draft") != w.draft || field(inspected, "period") != w.period || field(inspected, "line_00") == "" {
		t.Fatalf("the administrator does not read the draft: %s %s", listed.raw, inspected.raw)
	}
	var row map[string]string
	f.must(json.Unmarshal([]byte(field(listed, "row_00")), &row))
	if row["contract"] != w.contract || row["candidate"] != "document-candidate" || row["customer_id"] == "" || field(inspected, "contract") != "" || field(inspected, "candidate") != "" {
		t.Fatalf("the list row does not trace to the charge, or inspection changed: %v %s", row, inspected.raw)
	}
	f.code(t, "without a closing right", issueRun(f, f.as(Admin3Login), w.cycle, fields), 403, string(commands.PermissionDenied))
	wantReasons(t, "a submitted draft is not issued", issueRun(f, admin, w.cycle, fields), reasonDocumentNotIssued)
	w.approveDraft(t)
	f.code(t, "a stale document digest", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, strings.Repeat("0", 64))), 409, string(commands.EvidenceStale))
	f.code(t, "an unknown document", issueRun(f, admin, w.cycle, issueFields(w.contract, "issue-draft-none", digest)), 403, string(commands.PermissionDenied))
	w.coverCharges(t)
	wantReasons(t, "the approve item is still open", issueRun(f, admin, w.cycle, fields), reasonDocumentMismatch)
	w.completeApprove(t, admin)
	wantReasons(t, "another customer", issueRun(f, admin, w.cycle, issueFields("sample-contract-03", w.draft, digest)), reasonDocumentMismatch)
	if v := issueItem(t, f, w.cycle, "sample-contract-03"); v.State != closing.ItemOpen {
		t.Fatalf("another customer's item moved: %+v", v)
	}
	before := f.s.closingCycleSeq(SampleWorkspace, w.cycle)
	got := issueRun(f, admin, w.cycle, fields)
	f.ok(t, "issue item", got, closing.ItemDone, "")
	if field(got, "stage") != closing.StageIssue || field(got, "contract") != w.contract || field(got, "document") != w.draft {
		t.Fatal(got.raw)
	}
	v := issueItem(t, f, w.cycle, w.contract)
	last := v.History[len(v.History)-1]
	if v.State != closing.ItemDone || last.Kind != closing.EventCompleted || last.Actor != SampleAdmin || last.Evidence != (closing.Evidence{Kind: closing.EvidenceInternal, Reference: w.draft}) {
		t.Fatalf("issue item %+v", v)
	}
	after := f.s.closingCycleSeq(SampleWorkspace, w.cycle)
	if after != before+1 {
		t.Fatalf("sequence %d to %d", before, after)
	}
	f.ok(t, "replay", issueRun(f, admin, w.cycle, fields), closing.ItemDone, "")
	f.code(t, "the second operator without draft inspection", issueRun(f, f.as(Admin2Login), w.cycle, fields), 403, string(commands.PermissionDenied))
	if n := len(issueItem(t, f, w.cycle, w.contract).History); f.s.closingCycleSeq(SampleWorkspace, w.cycle) != after || n != len(v.History) {
		t.Fatalf("a replay completed the item again: %d events", n)
	}
	text := closingJournalText(t, f)
	if strings.Count(text, `"stage":"issue","evidence"`) != 1 || !strings.Contains(text, `"reference":"`+w.draft+`"`) {
		t.Fatal("the issue completion is not journaled once", text)
	}
	if rows := billRunRows(t, billRunGet(f, admin, "/"+w.period)); rows[w.contract]["status"] != billRunInvoiced {
		t.Fatalf("the bill run row is %v", rows[w.contract]["status"])
	}
	g := f.restart(nil)
	if v := issueItem(t, g, w.cycle, w.contract); v.State != closing.ItemDone || v.History[len(v.History)-1].Evidence.Reference != w.draft {
		t.Fatalf("restored issue item %+v", v)
	}
}

func TestBillRunIssueRefusesAnotherPeriodAndAnotherWorkspace(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.completeApprove(t, admin)
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	other := "2026-12"
	if w.period == other {
		other = "2026-09"
	}
	next := closingCyclePrefix + other
	f.ok(t, "open another period", closingRun(f, admin, closingOpCycleOpen, next, cycleFields(other, "cal-1")), "open", "")
	f.ok(t, "target another period", closingRun(f, admin, closingOpTargetsAdd, next, map[string]string{"contracts": w.contract, "reason": "monthly"}), "open", "")
	wantReasons(t, "another period", issueRun(f, admin, next, issueFields(w.contract, w.draft, digest)), reasonDocumentMismatch)
	if v := issueItem(t, f, next, w.contract); v.State != closing.ItemOpen || len(v.History) != 1 {
		t.Fatalf("another period's item moved: %+v", v)
	}
	closingOtherCycle(t, f, "bill-run-2026-08", "other-workspace-digest")
	f.code(t, "a cycle of another workspace", issueRun(f, admin, "bill-run-2026-08", issueFields(w.contract, w.draft, digest)), 403, string(commands.PermissionDenied))
	if v := issueItem(t, f, w.cycle, w.contract); v.State != closing.ItemOpen {
		t.Fatalf("the item moved: %+v", v)
	}
	f.s.enterHold("test")
	f.code(t, "a trust hold refuses", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), 503, string(commands.DependencyUnavailable))
}

func TestBillRunIssueAfterCloseUsesTheClosedCandidates(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.completeApprove(t, admin)
	waiver := item("sample-contract-03", closing.StageApprove)
	waiver["reason"], waiver["evidence"] = "no_usage", "ticket-1"
	f.ok(t, "waiver request", closingRun(f, admin, closingOpWaiverRequest, w.cycle, waiver), closing.ItemOpen, "")
	f.ok(t, "waiver approve", closingRun(f, second, closingOpWaiverApprove, w.cycle, item("sample-contract-03", closing.StageApprove)), closing.ItemWaived, "")
	p := closingRun(f, admin, billRunOpPropose, w.cycle, nil)
	f.ok(t, "propose close", p, closingClosePending, "")
	f.ok(t, "approve close", closingRun(f, second, billRunOpApprove, w.cycle, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	f.ok(t, "issue after close", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), closing.ItemDone, "")
	if v := issueItem(t, f, w.cycle, w.contract); v.State != closing.ItemDone || v.History[len(v.History)-1].Evidence.Reference != w.draft {
		t.Fatalf("issue item after close %+v", v)
	}
}

func (w issuedWorld) waive(t *testing.T, admin, second actor, contract string) {
	t.Helper()
	waiver := item(contract, closing.StageApprove)
	waiver["reason"], waiver["evidence"] = "no_usage", "ticket-1"
	w.f.ok(t, "waiver request "+contract, closingRun(w.f, admin, closingOpWaiverRequest, w.cycle, waiver), closing.ItemOpen, "")
	w.f.ok(t, "waiver approve "+contract, closingRun(w.f, second, closingOpWaiverApprove, w.cycle, item(contract, closing.StageApprove)), closing.ItemWaived, "")
}

func TestBillRunIssueRefusesTheWaivedCustomersOwnDocument(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.coverCharges(t)
	w.waive(t, admin, second, w.contract)
	fields := issueFields(w.contract, w.draft, f.s.financialIssuance.drafts[w.draft].Digest)
	wantReasons(t, "a waived customer before close", issueRun(f, admin, w.cycle, fields), reasonDocumentMismatch)
	w.waive(t, admin, second, "sample-contract-03")
	p := closingRun(f, admin, billRunOpPropose, w.cycle, nil)
	f.ok(t, "propose close", p, closingClosePending, "")
	f.ok(t, "approve close", closingRun(f, second, billRunOpApprove, w.cycle, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	wantReasons(t, "a waived customer after close", issueRun(f, admin, w.cycle, fields), reasonDocumentMismatch)
	if v := issueItem(t, f, w.cycle, w.contract); v.State != closing.ItemOpen || len(v.History) != 1 {
		t.Fatalf("the waived customer's issue item moved: %+v", v)
	}
}

func TestBillRunCloseRefusesIssueEvidenceOutsideTheSnapshot(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.completeApprove(t, admin)
	w.waive(t, admin, second, "sample-contract-03")
	operator := closing.Actor{ID: SampleAdmin, Kind: closing.KindHuman}
	closingDirect(t, f, func(c *closingHost) error {
		rec := closingRecord{V: closingRecordVersion, Op: closingOpItemComplete, Workspace: SampleWorkspace, Actor: operator.ID, At: c.at.Format(closingTimeFormat),
			CycleID: w.cycle, Contract: w.contract, Stage: closing.StageIssue, Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: "issue-draft-retired"}}
		if _, err := c.apply(&rec, false); err != nil {
			return err
		}
		return c.append(recordClosingCommand, rec)
	})
	wantReasons(t, "issue evidence outside the snapshot", closingRun(f, admin, billRunOpPropose, w.cycle, nil), reasonIssueEvidenceStale)
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	before := issueItem(t, f, w.cycle, w.contract)
	f.code(t, "a stale digest cannot replace stale evidence", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, strings.Repeat("0", 64))), 409, string(commands.EvidenceStale))
	f.code(t, "an unknown document cannot replace stale evidence", issueRun(f, admin, w.cycle, issueFields(w.contract, "issue-draft-none", digest)), 403, string(commands.PermissionDenied))
	wantReasons(t, "another customer's item is not replaced", issueRun(f, admin, w.cycle, issueFields("sample-contract-03", w.draft, digest)), reasonDocumentMismatch)
	if after := issueItem(t, f, w.cycle, w.contract); len(after.History) != len(before.History) || after.History[len(after.History)-1].Evidence.Reference != "issue-draft-retired" {
		t.Fatalf("a refused replacement changed the item: %+v", after)
	}
	replaced := issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest))
	f.ok(t, "replace stale evidence", replaced, closing.ItemDone, "")
	if approve, err := f.s.closing.registry.Item(SampleWorkspace, w.cycle, w.contract, closing.StageApprove, time.Time{}); err != nil || approve.State != closing.ItemDone {
		t.Fatalf("the replacement touched the approve item: %+v %v", approve, err)
	}
	v := issueItem(t, f, w.cycle, w.contract)
	if evidence, done := lastCompletion(v); !done || evidence.Reference != w.draft || v.History[len(v.History)-2].Kind != closing.EventReopened || v.History[len(v.History)-2].Reason != reasonIssueEvidenceStale {
		t.Fatalf("the item does not carry the new evidence: %+v", v)
	}
	seq := f.s.closingCycleSeq(SampleWorkspace, w.cycle)
	f.ok(t, "replay of the replacement", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), closing.ItemDone, "")
	if f.s.closingCycleSeq(SampleWorkspace, w.cycle) != seq {
		t.Fatal("a replay replaced the evidence again")
	}
	if text := closingJournalText(t, f); strings.Count(text, `"op":"item_replace"`) != 1 {
		t.Fatal("the replacement is not journaled once", text)
	}
	f.ok(t, "propose with current issue evidence", closingRun(f, admin, billRunOpPropose, w.cycle, nil), closingClosePending, "")
	g := f.restart(nil)
	if evidence, done := lastCompletion(issueItem(t, g, w.cycle, w.contract)); !done || evidence.Reference != w.draft {
		t.Fatal("the replacement does not survive a restart")
	}
}

func TestBillRunIssueKeepsCurrentEvidence(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.completeApprove(t, admin)
	f.code(t, "a second draft for the same charge", draftRun(f, f.as(MemberLogin), "issuance_draft.submit", "issue-draft-2", journeySubmission(w.j.configuration, "issuance-final", w.final)), 422, string(commands.PrerequisiteFailed))
	f.ok(t, "issue item", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, f.s.financialIssuance.drafts[w.draft].Digest)), closing.ItemDone, "")
	before := issueItem(t, f, w.cycle, w.contract)
	stale, err := f.s.issueEvidenceStale(SampleWorkspace, w.cycle, w.period, w.contract, "issue-draft-other")
	if err != nil || stale {
		t.Fatalf("current evidence is reported stale: %v %v", stale, err)
	}
	rec := closingRecord{V: closingRecordVersion, Op: closingOpItemComplete, Workspace: SampleWorkspace, Actor: SampleAdmin, At: f.s.closing.at.Format(closingTimeFormat),
		CycleID: w.cycle, Contract: w.contract, Stage: closing.StageIssue, Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: "issue-draft-other"}}
	_, err = f.s.closing.apply(&rec, false)
	documentFailure(t, closingRefusal(err), commands.InvalidStage)
	if after := issueItem(t, f, w.cycle, w.contract); len(after.History) != len(before.History) || f.s.closing.failed {
		t.Fatalf("current evidence was replaced: %+v", after)
	}
}

func journalComplete(t *testing.T, f world, cycle, contract, stage, reference string) {
	t.Helper()
	closingDirect(t, f, func(c *closingHost) error {
		rec := closingRecord{V: closingRecordVersion, Op: closingOpItemComplete, Workspace: SampleWorkspace, Actor: SampleAdmin, At: c.at.Format(closingTimeFormat),
			CycleID: cycle, Contract: contract, Stage: stage, Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: reference}}
		if _, err := c.apply(&rec, false); err != nil {
			return err
		}
		return c.append(recordClosingCommand, rec)
	})
}

func TestBillRunIssueReplacementRefusesFullHistoryAndDoneLaterStages(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.completeApprove(t, admin)
	journalComplete(t, f, w.cycle, w.contract, closing.StageIssue, "issue-draft-retired")
	fields := issueFields(w.contract, w.draft, f.s.financialIssuance.drafts[w.draft].Digest)
	unchanged := func(label string, before closing.ItemView) {
		t.Helper()
		after := issueItem(t, f, w.cycle, w.contract)
		if evidence, done := lastCompletion(after); !done || evidence.Reference != "issue-draft-retired" || len(after.History) != len(before.History) || f.s.closing.failed {
			t.Fatalf("%s changed the item or the host: %+v failed=%v", label, after, f.s.closing.failed)
		}
	}
	before := issueItem(t, f, w.cycle, w.contract)
	limit := closingLimits.History
	closingLimits.History = 1
	got := issueRun(f, admin, w.cycle, fields)
	closingLimits.History = limit
	wantReasons(t, "no room for the replacement", got, "limit")
	unchanged("a full history", before)
	journalComplete(t, f, w.cycle, w.contract, closing.StageDeliver, "delivery-1")
	before = issueItem(t, f, w.cycle, w.contract)
	f.code(t, "a done delivery blocks the replacement", issueRun(f, admin, w.cycle, fields), 422, string(commands.InvalidStage))
	unchanged("a done delivery", before)
	if v, err := f.s.closing.registry.Item(SampleWorkspace, w.cycle, w.contract, closing.StageDeliver, time.Time{}); err != nil || v.State != closing.ItemDone {
		t.Fatalf("the delivery item moved: %+v %v", v, err)
	}
	f.ok(t, "a healthy host still answers", closingRun(f, admin, closingOpItemHold, w.cycle, map[string]string{"contract": "sample-contract-03", "stage": closing.StageIssue, "reason": "dispute"}), closing.ItemHeld, "")
}

func coveredDraftFixture(t *testing.T, f world, id, candidate string) string {
	t.Helper()
	record := f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, candidate}]
	profile := financialIssuanceProfile{Spec: financialIssuanceProfileSpec{ID: id + "-profile"}, Source: financialIssuanceSourceView{Basis: financialIssuanceSource{Workspace: SampleWorkspace, Candidate: candidate, CandidateDigest: record.digest}}}
	digest, err := financialEvidenceDigest("issuance_source", profile.Source.Basis)
	f.must(err)
	profile.Source.Digest = digest
	digest, err = financialEvidenceDigest("issuance_profile", profile)
	f.must(err)
	profile.Digest, profile.State = digest, "confirmed"
	p := financialDraftRecord{Workspace: SampleWorkspace, Spec: financialDraftSpec{ID: id, Profile: profile.Spec.ID, ProfileDigest: digest}, Profile: profile}
	f.s.financialIssuance.drafts[id] = p
	if !f.s.documentCovered(SampleWorkspace, id, []billRunCandidate{{Candidate: candidate, CandidateDigest: record.digest}}) {
		t.Fatal("the draft fixture is not a covered document")
	}
	return id
}

func TestBillRunIssueRefusesReplacementOnAClosedRun(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin, second := w.f, w.f.as(AdminLogin), w.f.as(Admin2Login)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.completeApprove(t, admin)
	w.waive(t, admin, second, "sample-contract-03")
	p := closingRun(f, admin, billRunOpPropose, w.cycle, nil)
	f.ok(t, "propose close", p, closingClosePending, "")
	f.ok(t, "approve close", closingRun(f, second, billRunOpApprove, w.cycle, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	journalComplete(t, f, w.cycle, w.contract, closing.StageIssue, "issue-draft-lost-at-restart")
	before := issueItem(t, f, w.cycle, w.contract)
	wantReasons(t, "a replacement on a closed run", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, f.s.financialIssuance.drafts[w.draft].Digest)), reasonRunClosed)
	after := issueItem(t, f, w.cycle, w.contract)
	if evidence, done := lastCompletion(after); !done || evidence.Reference != "issue-draft-lost-at-restart" || len(after.History) != len(before.History) || f.s.closing.failed {
		t.Fatalf("a closed run's issue item changed: %+v", after)
	}
	rec := closingRecord{V: closingRecordVersion, Op: closingOpItemReplace, Workspace: SampleWorkspace, Actor: SampleAdmin, At: f.s.closing.at.Format(closingTimeFormat), Reason: reasonIssueEvidenceStale,
		CycleID: w.cycle, Contract: w.contract, Stage: closing.StageIssue, Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: w.draft}}
	_, err := f.s.closing.apply(&rec, false)
	documentFailure(t, closingRefusal(err), commands.PrerequisiteFailed)
	if len(issueItem(t, f, w.cycle, w.contract).History) != len(before.History) || f.s.closing.failed {
		t.Fatal("the journal path replaced a closed run's issue item")
	}
}

func TestIssuedBillRunMatchesPortalAmounts(t *testing.T) {
	w := submittedIssueWorld(t)
	f, admin := w.f, w.f.as(AdminLogin)
	w.j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	w.approveDraft(t)
	w.coverCharges(t)
	w.completeApprove(t, admin)
	digest := f.s.financialIssuance.drafts[w.draft].Digest
	f.ok(t, "issue", issueRun(f, admin, w.cycle, issueFields(w.contract, w.draft, digest)), closing.ItemDone, "")
	item := issueItem(t, f, w.cycle, w.contract)
	id := item.History[len(item.History)-1].Evidence.Reference
	p, err := f.s.financialIssuance.retainedDraft(SampleWorkspace, id)
	if err != nil || !p.HasReview || p.Review.State != billRunIssuedReview || p.Draft.Digest != digest {
		t.Fatal("wrong issued document")
	}
	source, err := draftOriginSource(p.Draft)
	if err != nil {
		t.Fatal(err)
	}
	basis := source.Basis
	recipient := replayRecipient{customer: basis.Customer, contract: w.contract}
	matches := func() bool {
		return replayIssuedAmounts(p.Draft, id, recipient, basis.Net, basis.Tax, p.Draft.Draft.Currency)
	}
	if !matches() {
		t.Fatal("issued amounts rejected by portal")
	}
	recipient.customer = "another-customer"
	if matches() {
		t.Fatal("issued amounts exposed to another customer")
	}
}
