package server

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const closingPeriod = "2026-10"

func closingRun(f world, a actor, kind, target string, fields map[string]string) reply {
	f.t.Helper()
	if fields == nil {
		fields = map[string]string{}
	}
	return f.runWith(a, f.s.Revision(), closingCommandID(kind), target, fields)
}

func calendarFields() map[string]string {
	return map[string]string{"zone": "UTC", "weekend": "0,6", "holidays": "2026-12-25", "close_minute": "1080", "covers_from": "2026-01-01", "covers_to": "2028-12-31"}
}

func cycleFields(period, calendar string) map[string]string {
	fields := map[string]string{"period": period, "calendar": calendar, "calendar_revision": "1"}
	for index, st := range closingCycleStages {
		fields[st+"_days"], fields[st+"_business"] = fmt.Sprint(index+3), "true"
	}
	return fields
}

func closingCalendar(t *testing.T, f world) {
	t.Helper()
	f.ok(t, "propose calendar", closingRun(f, f.as(AdminLogin), closingOpCalendarPropose, "cal-1", calendarFields()), closing.StateProposed, "")
	f.ok(t, "approve calendar", closingRun(f, f.as(Admin2Login), closingOpCalendarApprove, "cal-1", map[string]string{"revision": "1"}), closing.StateActive, "")
}

func closingCycle(t *testing.T, f world, period string, contracts ...string) string {
	t.Helper()
	id := closingCyclePrefix + period
	f.ok(t, "open cycle", closingRun(f, f.as(AdminLogin), closingOpCycleOpen, id, cycleFields(period, "cal-1")), "open", "")
	if len(contracts) > 0 {
		f.ok(t, "add targets", closingRun(f, f.as(AdminLogin), closingOpTargetsAdd, id, map[string]string{"contracts": strings.Join(contracts, ","), "reason": "monthly"}), "open", "")
	}
	return id
}

func item(contract, stage string) map[string]string {
	return map[string]string{"contract": contract, "stage": stage}
}

func closingWaive(t *testing.T, f world, id, contract string) {
	t.Helper()
	fields := item(contract, closing.StageApprove)
	fields["reason"], fields["evidence"] = "no_usage", "ticket-1"
	f.ok(t, "waiver request", closingRun(f, f.as(AdminLogin), closingOpWaiverRequest, id, fields), closing.ItemOpen, "")
	f.ok(t, "waiver approve", closingRun(f, f.as(Admin2Login), closingOpWaiverApprove, id, item(contract, closing.StageApprove)), closing.ItemWaived, "")
}

func closingJournalText(t *testing.T, f world) string {
	t.Helper()
	var all strings.Builder
	entries, err := os.ReadDir(filepath.Join(f.s.cfg.Data, closingJournalDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(f.s.cfg.Data, closingJournalDir, e.Name()))
		if err == nil {
			all.Write(data)
		}
	}
	return all.String()
}

func TestClosingCatalogueRightsReasonsAndHoldRows(t *testing.T) {
	f := setup(t, SeedSample).ready()
	count := 0
	for _, entry := range f.s.commands.Catalogue() {
		if !strings.HasPrefix(entry.ID, closingCommand) && !strings.HasPrefix(entry.ID, billRunCommand) {
			continue
		}
		count++
		kind := strings.TrimPrefix(strings.TrimPrefix(entry.ID, closingCommand), billRunCommand)
		action, refusals, hold, reasons := gate.OperateClosing, "[]", holdRule{holdRefuse, reasonChange}, closingReasons
		switch kind {
		case billRunOpIssue, strings.TrimPrefix(scheduleIssueCommand, billRunCommand), strings.TrimPrefix(autoCommand, billRunCommand):
			refusals, reasons = "[evidence_stale]", billRunIssueReasons
		case closingOpPolicy:
			action = gate.AdministerInstallation
		case closingOpCalendarApprove, closingOpWaiverApprove:
			action, refusals = gate.ApproveClosing, "[self_approval_denied]"
		case billRunOpApprove:
			action, refusals = gate.ApproveClosing, "[self_approval_denied evidence_stale]"
		case closingOpWaiverWithdraw, billRunOpWithdraw:
			hold = holdRule{holdAllow, reasonPending}
		}
		switch kind {
		case billRunOpPropose, billRunOpApprove:
			reasons = append(slices.Clone(reasons), "adjustment_pending", "adjustment_superseded", "adjustment_missing")
		case closingOpWaiverApprove:
			reasons = append(slices.Clone(reasons), "adjustment_superseded")
		}
		if entry.Permission.Action != action || entry.Permission.Kind != gate.InstallationKind || !entry.Mutating || !entry.Rationale || entry.Approval || entry.Author ||
			fmt.Sprint(entry.Refusals) != refusals || !slices.Equal(entry.Reasons, reasons) || !f.s.stepUp(entry.ID) {
			t.Errorf("%s: %+v", entry.ID, entry)
		}
		if holdTable[entry.ID] != hold {
			t.Errorf("%s hold %+v", entry.ID, holdTable[entry.ID])
		}
	}
	if count != 17 {
		t.Fatalf("closing commands %d", count)
	}
	now := f.s.clock()
	for _, right := range gate.ClosingRights() {
		if !gate.InstallationAction(right) || !f.s.holdsRight(SampleAdmin, right, now) || !f.s.holdsRight(SampleAdmin2, right, now) || f.s.holdsRight(SampleAdmin3, right, now) ||
			f.s.holdsRight(SampleMember, right, now) {
			t.Errorf("%s holders", right)
		}
	}
	doc, err := f.s.Document()
	if err != nil || !strings.Contains(string(doc), "the proposer may approve alone only while closing.approval_policy_set is off") {
		t.Fatal("separation note missing", err)
	}
}

func TestClosingCalendarPolicyDefaultsToSecondPersonAndIsAudited(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	f.ok(t, "propose", closingRun(f, a1, closingOpCalendarPropose, "cal-1", calendarFields()), closing.StateProposed, "")
	f.code(t, "self approval with the default policy", closingRun(f, a1, closingOpCalendarApprove, "cal-1", map[string]string{"revision": "1"}), 403, string(commands.SelfApprovalDenied))
	if got := closingRun(f, f.as(MemberLogin), closingOpPolicy, closingPolicyTarget, map[string]string{"calendar_approval": "off"}); got.status == 200 || f.s.closing.policy(SampleWorkspace).Value != closingPolicyOn {
		t.Fatal("a member changed the policy", got.raw)
	}
	f.code(t, "policy target", closingRun(f, a1, closingOpPolicy, "other", map[string]string{"calendar_approval": "off"}), 403, string(commands.PermissionDenied))
	f.ok(t, "policy off", closingRun(f, a1, closingOpPolicy, closingPolicyTarget, map[string]string{"calendar_approval": "off"}), "off", "")
	if p := f.s.closing.policy(SampleWorkspace); p.Value != closingPolicyOff || p.Actor != SampleAdmin {
		t.Fatalf("%+v", p)
	}
	got := closingRun(f, a1, closingOpCalendarApprove, "cal-1", map[string]string{"revision": "1"})
	f.ok(t, "self approval with the policy off", got, closing.StateActive, "")
	if field(got, "approval") != closing.ApprovalPolicyOff || field(got, "approver") != SampleAdmin {
		t.Fatal(got.raw)
	}
	f.ok(t, "repeat", closingRun(f, a1, closingOpCalendarApprove, "cal-1", map[string]string{"revision": "1"}), closing.StateActive, "")
	if text := closingJournalText(t, f); !strings.Contains(text, `\"approval\":\"policy_off\"`) && !strings.Contains(text, `"approval":"policy_off"`) {
		t.Fatal("policy_off not journaled", text)
	}
	f.ok(t, "propose two", closingRun(f, a1, closingOpCalendarPropose, "cal-2", calendarFields()), closing.StateProposed, "")
	f.ok(t, "policy on", closingRun(f, a1, closingOpPolicy, closingPolicyTarget, map[string]string{"calendar_approval": "on"}), "on", "")
	f.code(t, "policy read at approval", closingRun(f, a1, closingOpCalendarApprove, "cal-2", map[string]string{"revision": "1"}), 403, string(commands.SelfApprovalDenied))
	got = closingRun(f, a2, closingOpCalendarApprove, "cal-2", map[string]string{"revision": "1"})
	if field(got, "approval") != closing.ApprovalSecondPerson {
		t.Fatal(got.raw)
	}
	f.code(t, "unknown revision", closingRun(f, a2, closingOpCalendarApprove, "cal-2", map[string]string{"revision": "2"}), 422, string(commands.PrerequisiteFailed))
	f.code(t, "unknown calendar", closingRun(f, a2, closingOpCalendarApprove, "cal-9", map[string]string{"revision": "1"}), 403, string(commands.PermissionDenied))
	f.code(t, "bad weekend", closingRun(f, a1, closingOpCalendarPropose, "cal-3", map[string]string{"zone": "UTC", "weekend": "7", "close_minute": "60", "covers_from": "2026-01-01", "covers_to": "2026-12-31"}),
		422, string(commands.InvalidRequest))
	zone := calendarFields()
	zone["zone"] = "Nowhere/None"
	wantReasons(t, "zone", closingRun(f, a1, closingOpCalendarPropose, "cal-3", zone), closing.RefusalZoneUnavailable)
	g := f.restart(nil)
	if p := g.s.closing.policy(SampleWorkspace); p.Value != closingPolicyOn || p.Actor != SampleAdmin {
		t.Fatalf("restored policy %+v", p)
	}
	g.s.enterHold("test")
	g.code(t, "hold refuses the policy", closingRun(g, g.as(AdminLogin), closingOpPolicy, closingPolicyTarget, map[string]string{"calendar_approval": "off"}), 503, string(commands.DependencyUnavailable))
}

func TestClosingCycleTargetsItemsAndWaivers(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	closingCalendar(t, f)
	f.code(t, "cycle id must follow the period", closingRun(f, a1, closingOpCycleOpen, "bill-run-2026-09", cycleFields(closingPeriod, "cal-1")), 422, string(commands.InvalidRequest))
	f.code(t, "no closing right", closingRun(f, f.as(Admin3Login), closingOpCycleOpen, "bill-run-2026-10", cycleFields(closingPeriod, "cal-1")), 403, string(commands.PermissionDenied))
	pending := cycleFields(closingPeriod, "cal-1")
	pending["calendar_revision"] = "2"
	wantReasons(t, "unknown calendar revision", closingRun(f, a1, closingOpCycleOpen, "bill-run-2026-10", pending), "not_found")
	id := closingCycle(t, f, closingPeriod)
	f.ok(t, "open repeat", closingRun(f, a1, closingOpCycleOpen, id, cycleFields(closingPeriod, "cal-1")), "open", "")
	f.code(t, "open by another opener", closingRun(f, a2, closingOpCycleOpen, id, cycleFields(closingPeriod, "cal-1")), 422, string(commands.InvalidStage))
	wantReasons(t, "unknown contract", closingRun(f, a1, closingOpTargetsAdd, id, map[string]string{"contracts": "sample-contract-01,nope", "reason": "monthly"}), reasonUnknownContract)
	f.ok(t, "targets", closingRun(f, a1, closingOpTargetsAdd, id, map[string]string{"contracts": "sample-contract-01,sample-contract-03", "reason": "monthly"}), "open", "")
	wantReasons(t, "target present", closingRun(f, a2, closingOpTargetsAdd, id, map[string]string{"contracts": "sample-contract-01", "reason": "again"}), closing.RefusalTargetPresent)
	wantReasons(t, "issue is a later step", closingRun(f, a1, closingOpItemComplete, id, map[string]string{"contract": "sample-contract-01", "stage": "issue", "approval": "fc-1"}), reasonStageUnavailable)
	f.code(t, "approve stage needs an approval", closingRun(f, a1, closingOpItemComplete, id, item("sample-contract-01", closing.StageApprove)), 422, string(commands.InvalidRequest))
	complete := item("sample-contract-01", closing.StageApprove)
	complete["approval"] = "fc-1"
	wantReasons(t, "no current candidate", closingRun(f, a1, closingOpItemComplete, id, complete), reasonApprovalNotReady)
	wantReasons(t, "not a target", closingRun(f, a1, closingOpItemRelease, id, item("sample-contract-02", closing.StageApprove)), "not_found")
	hold := item("sample-contract-01", closing.StageApprove)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	wantReasons(t, "hold twice", closingRun(f, a1, closingOpItemHold, id, hold), closing.RefusalState)
	f.ok(t, "release", closingRun(f, a2, closingOpItemRelease, id, item("sample-contract-01", closing.StageApprove)), closing.ItemOpen, "")
	request := item("sample-contract-01", closing.StageApprove)
	request["reason"], request["evidence"] = "no_usage", "ticket-1"
	f.ok(t, "waiver request", closingRun(f, a1, closingOpWaiverRequest, id, request), closing.ItemOpen, "")
	f.code(t, "self waiver approval", closingRun(f, a1, closingOpWaiverApprove, id, item("sample-contract-01", closing.StageApprove)), 403, string(commands.SelfApprovalDenied))
	wantReasons(t, "withdraw by another", closingRun(f, a2, closingOpWaiverWithdraw, id, item("sample-contract-01", closing.StageApprove)), closing.RefusalNotRequester)
	wantReasons(t, "hold while a waiver is pending", closingRun(f, a2, closingOpItemHold, id, hold), closing.RefusalWaiverPending)
	f.ok(t, "withdraw", closingRun(f, a1, closingOpWaiverWithdraw, id, item("sample-contract-01", closing.StageApprove)), closing.ItemOpen, "")
	wantReasons(t, "approve nothing", closingRun(f, a2, closingOpWaiverApprove, id, item("sample-contract-01", closing.StageApprove)), closing.RefusalNotPending)
	closingWaive(t, f, id, "sample-contract-01")
	f.code(t, "waiver only on approve", closingRun(f, a1, closingOpWaiverApprove, id, item("sample-contract-01", closing.StageIssue)), 422, string(commands.InvalidRequest))
	f.s.domain.Lock()
	tally, err := closingTally(f.s)
	f.s.domain.Unlock()
	if err != nil || len(tally) != 0 {
		t.Fatal(tally, err)
	}
	f.ok(t, "waiver request two", closingRun(f, a1, closingOpWaiverRequest, id, map[string]string{"contract": "sample-contract-03", "stage": "approve", "reason": "r", "evidence": "e"}), closing.ItemOpen, "")
	f.s.domain.Lock()
	tally, _ = closingTally(f.s)
	f.s.domain.Unlock()
	if tally[SampleAdmin] != 1 {
		t.Fatal(tally)
	}
}

func TestClosingForeignAndMissingTargetsAnswerTheSame(t *testing.T) {
	f := setup(t, SeedSample).ready()
	closingCalendar(t, f)
	c := f.s.closing
	f.s.domain.Lock()
	c.at = f.s.clock()
	other := "other-workspace"
	cal := closing.Calendar{ID: "cal-x", Zone: "UTC", Close: 60, Covers: closing.Range{From: "2026-01-01", To: "2027-12-31"}}
	_, err := c.registry.ProposeCalendar(other, cal, closing.Actor{ID: "x", Kind: closing.KindHuman})
	if err == nil {
		_, err = c.registry.ApproveCalendar(other, "cal-x", 1, closing.Actor{ID: "y", Kind: closing.KindHuman})
	}
	if err == nil {
		_, err = c.registry.OpenCycle(other, closing.Cycle{ID: "bill-run-2026-10", Period: closingPeriod, Calendar: "cal-x", Revision: 1,
			Stages: []closing.StageSpec{{Stage: closing.StageApprove, Rule: closing.Rule{Days: 3}, Basis: closing.BasisInternal}}}, closing.Actor{ID: "x", Kind: closing.KindHuman})
	}
	f.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	a := f.as(AdminLogin)
	for _, kind := range []string{closingOpTargetsAdd, closingOpItemHold, billRunOpPropose} {
		fields := map[string]string{"reason": "r", "contract": "sample-contract-01", "stage": "approve"}
		if kind == closingOpTargetsAdd {
			fields = map[string]string{"contracts": "sample-contract-01", "reason": "r"}
		}
		if kind == billRunOpPropose {
			fields = nil
		}
		foreign := closingRun(f, a, kind, "bill-run-2026-10", fields)
		missing := closingRun(f, a, kind, "bill-run-2026-11", fields)
		if foreign.status != 403 || foreign.body["code"] != string(commands.PermissionDenied) || foreign.status != missing.status || fmt.Sprint(foreign.body["code"], foreign.body["fields"], foreign.body["next_action"]) != fmt.Sprint(missing.body["code"], missing.body["fields"], missing.body["next_action"]) {
			t.Fatalf("%s: %s vs %s", kind, foreign.raw, missing.raw)
		}
	}
}

func TestClosingNonHumanCallersAndRefusalMapping(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.domain.Lock()
	_, err := (closingHandler{s: f.s, kind: closingOpPolicy}).Apply(commands.Context{Workspace: SampleWorkspace, User: SampleAdmin, Target: closingPolicyTarget,
		Fields: map[string]string{"calendar_approval": "off"}, Rationale: "r"})
	f.s.domain.Unlock()
	if f.s.answer.Kind() == identity.Human || fmt.Sprint(err) != string(commands.PermissionDenied) || f.s.closing.policy(SampleWorkspace).Value != closingPolicyOn {
		t.Fatal("a caller without a human answer", err)
	}
	for reason, want := range map[string]string{closing.RefusalAINotAllowed: "permission_denied", closing.RefusalNotHuman: "permission_denied", closing.RefusalSelfApproval: "self_approval_denied",
		closing.RefusalBasisMismatch: "internal_error", closing.RefusalNotLater: "internal_error", closing.RefusalStageOrder: "prerequisite_failed"} {
		if got := fmt.Sprint(closingRefusal(closing.Refusal{Reason: reason})); got != want {
			t.Errorf("%s: %s", reason, got)
		}
	}
	for err, want := range map[error]string{closing.ErrInvalid: "invalid_request", closing.ErrNotFound: "prerequisite_failed", closing.ErrConflict: "invalid_stage", closing.ErrLimit: "prerequisite_failed"} {
		if got := fmt.Sprint(closingRefusal(err)); got != want {
			t.Errorf("%v: %s", err, got)
		}
	}
}

func TestClosingRecordTimeNeverStepsBackWithTheClock(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	closingCalendar(t, f)
	id := closingCycle(t, f, closingPeriod, "sample-contract-01")
	f.advance(5 * time.Minute)
	wantReasons(t, "a refused release reaches the registry", closingRun(f, a1, closingOpItemRelease, id, item("sample-contract-01", closing.StageIssue)), closing.RefusalState)
	f.advance(-2 * time.Minute)
	hold := item("sample-contract-01", closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold after the clock stepped back", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	f.s.domain.Lock()
	held, err := f.s.closing.registry.Item(SampleWorkspace, id, "sample-contract-01", closing.StageIssue, start)
	before := dumpClosing(t, f.s.closing, SampleWorkspace)
	f.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	at := held.History[len(held.History)-1].At
	if !at.Equal(start.Add(5*time.Minute)) || !strings.Contains(closingJournalText(t, f), `"at":"`+at.Format(closingTimeFormat)+`"`) {
		t.Fatalf("the hold at %s is not its journaled record time", at)
	}
	g := f.restart(nil)
	g.s.domain.Lock()
	after := dumpClosing(t, g.s.closing, SampleWorkspace)
	g.s.domain.Unlock()
	if before != after {
		t.Fatalf("restored times drift\n%s\n%s", before, after)
	}
}
