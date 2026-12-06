package server

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

type fxWorld struct {
	world
	a, b, c, m actor
}

func fxc(kind string) string { return fxCommand + kind }

func fxSetup(t *testing.T, change func(*Config)) fxWorld {
	t.Helper()
	f := setup(t, SeedSample).ready()
	if change != nil {
		f = f.restart(change)
	}
	f.setPassword(MemberLogin, pw)
	return fxWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), c: f.as(Admin3Login), m: f.as(MemberLogin)}
}

func fxKeyFields(date string, revision int, more map[string]string) map[string]string {
	out := map[string]string{"source": "bank", "series": "deal", "base": "USD", "quote": "KRW", "date": date, "revision": fmt.Sprint(revision)}
	for name, value := range more {
		out[name] = value
	}
	return out
}

func fxManual(date string, revision int, value string) map[string]string {
	return fxKeyFields(date, revision, map[string]string{"unit": "1", "value": value, "origin": fx.OriginManual, "evidence": "doc-1"})
}

func fxCalendarFields(revision int) map[string]string {
	return map[string]string{"calendar": "kr", "revision": fmt.Sprint(revision), "from": "2026-01-01", "to": "2026-12-31", "weekend": "0,6", "holidays": "2026-11-09,2026-12-25",
		"evidence": "gazette-1"}
}

func fxPolicyFields(version int, more map[string]string) map[string]string {
	out := map[string]string{"policy": "usd", "level": fx.LevelContract, "key": "con-1", "purpose": "billing", "source": "USD", "target": "KRW", "version": fmt.Sprint(version),
		"effective": "2026-11-20", "method": fx.MethodDated, "rate_source": "bank", "series": "deal", "construction": fx.ConstructionDirect, "rule": fx.RuleHold, "spread": "0",
		"fee": "0", "quote_scale": "2", "quote_mode": "half_even", "tolerance": "0.0001", "quantum": "1", "amount_mode": "half_even"}
	for name, value := range more {
		out[name] = value
	}
	return out
}

func (w fxWorld) entries(t *testing.T) []fxEntry {
	t.Helper()
	out := []fxEntry{}
	for _, record := range fxRecords(t, fxPath(w.world)) {
		if string(record["kind"]) != `"`+recordFXCommand+`"` {
			continue
		}
		var entry fxEntry
		if err := strictDecode(record["body"], &entry); err != nil {
			t.Fatal(err)
		}
		out = append(out, entry)
	}
	return out
}

func (w fxWorld) last(t *testing.T) fxEntry {
	t.Helper()
	entries := w.entries(t)
	if len(entries) == 0 {
		t.Fatal("no command record")
	}
	return entries[len(entries)-1]
}

func (w fxWorld) releaseIn(t *testing.T, workspace, id string) {
	t.Helper()
	if err := w.s.fx.recorder.as("tester", "test", func() error {
		w.s.fx.recorder.next.basis = &fxReleaseBasis{Provider: FXProviderOff, OwnerDecisions: FXOwnerDecisionsPending}
		if _, err := w.s.fx.registry.Prepare(workspace, id, "preparer", []fx.Need{fxNeed("n", "2026-11-16")}); err != nil {
			return err
		}
		_, err := w.s.fx.registry.ReleaseSnapshot(workspace, id, "releaser", "ok")
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestFXCommandsCarryTheirRightsHoldRowsAndSeedGrants(t *testing.T) {
	f := setup(t, SeedSample).ready()
	rights := map[string]gate.Action{"observation_record": gate.MaintainFXRates, "observation_approve": gate.ApproveFXRates, "observation_void": gate.MaintainFXRates,
		"void_approve": gate.ApproveFXRates, "calendar_record": gate.MaintainFXRates, "calendar_approve": gate.ApproveFXRates, "policy_record": gate.AuthorFXPolicies,
		"policy_withdraw": gate.AuthorFXPolicies, "quanta_set": gate.AdministerInstallation, "offset_set": gate.AdministerInstallation,
		"feed_configure": gate.MaintainFXRates, "feed_run": gate.MaintainFXRates, "policy_request_approval": gate.AuthorFXPolicies, "policy_approve": gate.ApproveFXChanges,
		"policy_reject": gate.ApproveFXChanges, "policy_activate": gate.ActivateFX, "snapshot_prepare": gate.AuthorFXPolicies, "snapshot_check": gate.AuthorFXPolicies,
		"snapshot_request_approval": gate.AuthorFXPolicies, "snapshot_approve": gate.ApproveFXChanges, "snapshot_reject": gate.ApproveFXChanges,
		"snapshot_release": gate.ActivateFX, "snapshot_withdraw": gate.ActivateFX, "posting_record": gate.ActivateFX}
	count := 0
	for _, entry := range f.s.commands.Catalogue() {
		if !strings.HasPrefix(entry.ID, fxCommand) {
			continue
		}
		count++
		kind := strings.TrimPrefix(entry.ID, fxCommand)
		approval := kind == fxObservationApprove || kind == fxVoidApprove || kind == fxCalendarApprove
		staged := kind == fxPolicyRequestApproval || kind == fxPolicyApprove || kind == fxPolicyReject || kind == fxPolicyActivate || kind == fxSnapshotRequestApproval ||
			kind == fxSnapshotApprove || kind == fxSnapshotReject || kind == fxSnapshotRelease
		declared := fmt.Sprint(entry.Refusals)
		if entry.Permission.Action != rights[kind] || entry.Permission.Kind != gate.InstallationKind || !entry.Mutating || !entry.Rationale || entry.Approval ||
			approval != (declared == "[self_approval_denied]") || staged != (declared == "[self_approval_denied evidence_stale]") || (kind == fxPostingRecord) != (declared == "[evidence_stale]") || !f.s.stepUp(entry.ID) {
			t.Errorf("%s: %+v", entry.ID, entry)
		}
		allowed := kind == fxObservationVoid || kind == fxVoidApprove || kind == fxPolicyWithdraw || kind == fxPolicyReject || kind == fxSnapshotReject || kind == fxSnapshotWithdraw
		if rule := holdTable[entry.ID]; allowed != (rule.rule == holdAllow) || rule.rule == "" {
			t.Errorf("%s hold %+v", entry.ID, rule)
		}
	}
	if count != len(rights) {
		t.Fatalf("fx commands %d", count)
	}
	now := f.s.clock()
	for _, right := range gate.FXRights() {
		if !gate.InstallationAction(right) || !f.s.holdsRight(SampleAdmin, right, now) || !f.s.holdsRight(SampleAdmin2, right, now) || f.s.holdsRight(SampleAdmin3, right, now) ||
			f.s.holdsRight(SampleMember, right, now) {
			t.Errorf("%s holders", right)
		}
		request := gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: "other-ws"}}
		if f.s.admin.ExplainInstallation(SampleAdmin, ConsoleClient, request, now).Allowed {
			t.Errorf("%s reaches another workspace", right)
		}
	}
	handler := fxHandler{s: f.s, kind: fxObservationRecord}
	if _, found := handler.Resolve("other-ws", fxTarget); found != commands.NotFound {
		t.Error("a command outside the boot workspace resolved")
	}
	if _, found := handler.Resolve(f.s.Workspace(), "other"); found != commands.NotFound {
		t.Error("another target resolved")
	}
	if _, found := handler.Resolve(f.s.Workspace(), fxTarget); found != commands.Found {
		t.Error("the boot workspace did not resolve")
	}
}

func TestAnFXObservationNeedsEvidenceAndAnotherPersonToApproveOrVoid(t *testing.T) {
	w := fxSetup(t, nil)
	record := fxc(fxObservationRecord)
	without := fxManual("2026-11-17", 1, "1350")
	delete(without, "evidence")
	w.code(t, "no evidence", w.run(w.a, record, fxTarget, without), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "a feed origin", w.run(w.a, record, fxTarget, fxKeyFields("2026-11-17", 1, map[string]string{"unit": "1", "value": "1350", "origin": fx.OriginFeed, "evidence": "d"})),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "an administrator without the right", w.run(w.c, record, fxTarget, fxManual("2026-11-17", 1, "1350")), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a member", w.runWith(w.m, w.revision(w.a), record, fxTarget, fxManual("2026-11-17", 1, "1350")), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "another target", w.run(w.a, record, "other", fxManual("2026-11-17", 1, "1350")), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a bad currency", w.run(w.a, record, fxTarget, fxKeyFields("2026-11-17", 1, map[string]string{"base": "usd", "unit": "1", "value": "1350", "origin": "manual", "evidence": "d"})),
		http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if _, err := w.s.fx.registry.Observation(w.s.Workspace(), fxKey); !errors.Is(err, fx.ErrNotFound) {
		t.Fatalf("a refused record was written: %v", err)
	}
	recorded := ok(t, "the record", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 1, "1350.00")))
	if recorded["state"] != fx.ObservationAwaiting || recorded["value"] != "1350" || recorded["recorder"] != SampleAdmin {
		t.Fatalf("recorded %v", recorded)
	}
	if entry := w.last(t); entry.Actor != SampleAdmin || entry.Reason != "sample reason" || entry.Op.Kind != fx.OpObservation || entry.Op.Observation.Recorder != SampleAdmin {
		t.Fatalf("journal %+v", entry)
	}
	w.code(t, "a changed repeat", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 1, "1351")), http.StatusConflict, string(commands.RevisionConflict))
	w.code(t, "a revision gap", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 3, "1351")), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	approve := fxc(fxObservationApprove)
	w.code(t, "the recorder approves", w.run(w.a, approve, fxTarget, fxKeyFields("2026-11-17", 1, nil)), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "an approver without the right", w.run(w.c, approve, fxTarget, fxKeyFields("2026-11-17", 1, nil)), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a missing revision", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-17", 2, nil)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "a missing key", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-18", 1, nil)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	approved := ok(t, "the approval", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-17", 1, nil)))
	entry := w.last(t)
	if approved["state"] != fx.ObservationApproved || entry.Actor != SampleAdmin2 || entry.Op.Kind != fx.OpObservationApproval || entry.Op.Actor != SampleAdmin2 ||
		!strings.HasPrefix(entry.Op.Reference, "op-") {
		t.Fatalf("approved %v %+v", approved, entry)
	}
	w.code(t, "a second approval", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-17", 1, nil)), http.StatusConflict, string(commands.RevisionConflict))
	void := fxc(fxObservationVoid)
	w.code(t, "a void without a reason", w.run(w.b, void, fxTarget, fxKeyFields("2026-11-17", 1, map[string]string{"evidence": "doc-2"})), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	voided := ok(t, "the void", w.run(w.b, void, fxTarget, fxKeyFields("2026-11-17", 1, map[string]string{"evidence": "doc-2", "reason": "mistake"})))
	if voided["state"] != fx.ObservationVoidAwaiting {
		t.Fatalf("voided %v", voided)
	}
	voidApprove := fxc(fxVoidApprove)
	w.code(t, "the voider approves", w.run(w.b, voidApprove, fxTarget, fxKeyFields("2026-11-17", 1, nil)), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "a void approval without a void", w.run(w.b, voidApprove, fxTarget, fxKeyFields("2026-11-18", 1, nil)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	done := ok(t, "the void approval", w.run(w.a, voidApprove, fxTarget, fxKeyFields("2026-11-17", 1, nil)))
	if done["state"] != fx.ObservationVoid || w.last(t).Actor != SampleAdmin || w.last(t).Op.Kind != fx.OpVoidApproval {
		t.Fatalf("void approved %v", done)
	}
}

func TestAManualFXRateFarFromItsReferenceIsRefusedAndCannotBeApproved(t *testing.T) {
	w := fxSetup(t, nil)
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: fxKey, Attempt: 1, Outcome: fx.OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
		return err
	})
	record, approve := fxc(fxObservationRecord), fxc(fxObservationApprove)
	w.code(t, "above 200 bps of the feed", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 2, "1377.01")), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if views, _ := w.s.fx.registry.Observation(w.s.Workspace(), fxKey); len(views) != 1 {
		t.Fatalf("a refused value was written: %+v", views)
	}
	ok(t, "within 200 bps", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 2, "1377")))
	ok(t, "an approved earlier value", w.run(w.a, record, fxTarget, fxManual("2026-11-10", 1, "1300")))
	far := fxManual("2026-11-14", 1, "1400")
	ok(t, "no reference within the look-back yet", w.run(w.a, record, fxTarget, far))
	ok(t, "the earlier approval", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-10", 1, nil)))
	w.code(t, "the earlier value is now a reference", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-14", 1, nil)), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	if views, _ := w.s.fx.registry.Observation(w.s.Workspace(), fx.Key{Source: "bank", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-11-14"}); views[0].State != fx.ObservationAwaiting {
		t.Fatalf("a refused approval was written: %+v", views)
	}
	g := fxWorld{world: w.restart(func(c *Config) { c.Access.FXLookbackDays, c.Access.FXDeviationBPS = 3, 10000 })}
	g.a, g.b = g.as(AdminLogin), g.as(Admin2Login)
	ok(t, "within a wider bound", g.run(g.b, approve, fxTarget, fxKeyFields("2026-11-14", 1, nil)))
	ok(t, "beyond a shorter look-back", g.run(g.a, record, fxTarget, fxManual("2026-11-21", 1, "3000")))
}

func TestFXCalendarsAndPoliciesAreRecordedByOneAndApprovedOrWithdrawnByAnother(t *testing.T) {
	w := fxSetup(t, nil)
	record, approve := fxc(fxCalendarRecord), fxc(fxCalendarApprove)
	w.code(t, "a member", w.runWith(w.m, w.revision(w.a), record, fxTarget, fxCalendarFields(1)), http.StatusForbidden, string(commands.PermissionDenied))
	bad := fxCalendarFields(1)
	bad["weekend"] = "0,x"
	w.code(t, "a bad weekend", w.run(w.a, record, fxTarget, bad), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	bad["weekend"] = "0,+6"
	if got := w.run(w.a, record, fxTarget, bad); got.status != http.StatusUnprocessableEntity || fmt.Sprint(got.body["fields"]) != "[weekend]" {
		t.Errorf("a signed weekend day: %d %s", got.status, got.raw)
	}
	bad["weekend"], bad["holidays"] = "6,0", ""
	w.code(t, "an unordered weekend", w.run(w.a, record, fxTarget, bad), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	calendar := ok(t, "the calendar", w.run(w.a, record, fxTarget, fxCalendarFields(1)))
	if calendar["state"] != fx.VersionAwaiting || calendar["author"] != SampleAdmin || w.last(t).Op.Calendar.Author != SampleAdmin {
		t.Fatalf("calendar %v", calendar)
	}
	w.code(t, "the author approves", w.run(w.a, approve, fxTarget, map[string]string{"calendar": "kr", "revision": "1"}), http.StatusForbidden, string(commands.SelfApprovalDenied))
	w.code(t, "a missing calendar", w.run(w.b, approve, fxTarget, map[string]string{"calendar": "jp", "revision": "1"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	approved := ok(t, "the calendar approval", w.run(w.b, approve, fxTarget, map[string]string{"calendar": "kr", "revision": "1"}))
	if entry := w.last(t); approved["state"] != fx.VersionApproved || entry.Op.Kind != fx.OpCalendarApproval || fmt.Sprint(entry.Op.Approvers) != "["+SampleAdmin2+"]" {
		t.Fatalf("approved %v %+v", approved, entry)
	}

	policy, withdraw := fxc(fxPolicyRecord), fxc(fxPolicyWithdraw)
	for name, change := range map[string]map[string]string{
		"previous_recorded": {"rule": fx.RulePreviousRecorded, "max_days": "3"},
		"recorded days":     {"method": fx.MethodMonthlyAverage, "rule": "", "month": fx.MonthSame, "averaging": fx.Averaging},
	} {
		fields := fxPolicyFields(1, change)
		for field, value := range change {
			if value == "" {
				delete(fields, field)
			}
		}
		w.code(t, name, w.run(w.a, policy, fxTarget, fields), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	w.code(t, "an administrator without the right", w.run(w.c, policy, fxTarget, fxPolicyFields(1, nil)), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "an effective date before today", w.run(w.a, policy, fxTarget, fxPolicyFields(1, map[string]string{"effective": "2026-11-01"})), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	w.code(t, "an unknown calendar", w.run(w.a, policy, fxTarget, fxPolicyFields(1, map[string]string{"rule": fx.RulePreviousBusinessDay, "max_days": "3", "calendar": "jp"})),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	recorded := ok(t, "the version", w.run(w.a, policy, fxTarget, fxPolicyFields(1, map[string]string{"rule": fx.RulePreviousBusinessDay, "max_days": "3", "calendar": "kr"})))
	if recorded["state"] != fx.VersionAwaiting || len(fmt.Sprint(recorded["digest"])) != 64 || w.last(t).Op.Version.Author != SampleAdmin || w.last(t).Op.Version.Order != fx.Order {
		t.Fatalf("version %v", recorded)
	}
	ended := fxPolicyFields(2, nil)
	for _, name := range []string{"rate_source", "series", "construction", "rule", "spread", "fee", "quote_scale", "quote_mode", "tolerance", "quantum", "amount_mode"} {
		delete(ended, name)
	}
	ended["method"], ended["effective"] = fx.MethodEnded, "2026-12-01"
	ok(t, "an ended version", w.run(w.a, policy, fxTarget, ended))
	w.code(t, "a withdrawal without a reason", w.run(w.b, withdraw, fxTarget, map[string]string{"policy": "usd", "version": "2"}), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	gone := ok(t, "the withdrawal", w.run(w.b, withdraw, fxTarget, map[string]string{"policy": "usd", "version": "2", "reason": "mistake"}))
	if entry := w.last(t); gone["state"] != "withdrawn" || entry.Actor != SampleAdmin2 || entry.Op.Kind != fx.OpPolicyWithdrawal || entry.Op.Actor != SampleAdmin2 {
		t.Fatalf("withdrawn %v %+v", gone, entry)
	}
	w.code(t, "a missing version", w.run(w.b, withdraw, fxTarget, map[string]string{"policy": "usd", "version": "3", "reason": "mistake"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	for _, entry := range w.entries(t) {
		if entry.Reason != "sample reason" || (entry.Actor != SampleAdmin && entry.Actor != SampleAdmin2) {
			t.Errorf("an entry without its command's actor and reason: %+v", entry)
		}
	}
}

func TestAnUnattributedFXWriteIsRefusedAndWritesNothing(t *testing.T) {
	f := setup(t, SeedSample).ready()
	registry, ws := f.s.fx.registry, f.s.Workspace()
	f.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		return err
	})
	size := f.s.fx.journal.Size()
	bound := f.s.cfg.Access.fxBound()
	writes := map[string]func() error{
		"observation": func() error {
			_, err := registry.RecordBoundedObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 2, Unit: 1, Value: "1351", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"}, bound)
			return err
		},
		"approval": func() error {
			_, err := registry.ApproveBoundedObservation(ws, fxKey, 1, "boss", "ok", bound)
			return err
		},
		"void": func() error { _, err := registry.VoidObservation(ws, fxKey, 1, "clerk", "doc", "mistake"); return err },
		"calendar": func() error {
			_, err := registry.RecordCalendarRevision(ws, "kr", fx.CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Evidence: "g", Author: "clerk"})
			return err
		},
		"policy": func() error {
			_, err := registry.RecordPolicyVersion(ws, "usd", fx.PolicyAttributes{Level: fx.LevelMSP, Purpose: "billing", Source: "USD", Target: "KRW"},
				fx.VersionInput{Version: 1, Effective: "2026-12-01", Author: "author", Method: fx.MethodFixed, Unit: 1, Value: "1350", Evidence: "e", Construction: fx.ConstructionDirect,
					Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1", AmountMode: "half_even", Order: fx.Order})
			return err
		},
		"quanta": func() error { return registry.SetQuanta(map[string]string{"KRW": "1"}) },
		"offset": func() error { return registry.SetOffset(60) },
	}
	for name, write := range writes {
		if err := write(); !errors.Is(err, fx.ErrNotRecorded) {
			t.Errorf("%s: %v", name, err)
		}
	}
	views, _ := registry.Observation(ws, fxKey)
	_, calendar := registry.Calendar(ws, "kr")
	_, policy := registry.Policy(ws, "usd")
	if f.s.fx.journal.Size() != size || len(views) != 1 || views[0].State != fx.ObservationAwaiting || !errors.Is(calendar, fx.ErrNotFound) || !errors.Is(policy, fx.ErrNotFound) ||
		registry.Offset() != 0 || registry.Failed() {
		t.Fatalf("an unattributed write changed state: %d %+v %v %v", f.s.fx.journal.Size()-size, views, calendar, policy)
	}
}

func TestRuntimeFXQuantaAndOffsetNeedInstallationAdministrationAndMarkEveryWorkspace(t *testing.T) {
	w := fxSetup(t, func(c *Config) { c.Access.FXWorkspaces = 2 })
	w.releaseIn(t, w.s.Workspace(), "s")
	w.releaseIn(t, "other-workspace", "elsewhere")
	quanta, offset := fxc(fxQuantaSet), fxc(fxOffsetSet)
	w.code(t, "a member", w.runWith(w.m, w.revision(w.a), quanta, fxTarget, map[string]string{"currency_quanta": "KRW:0.01,USD:0.01"}), http.StatusForbidden,
		string(commands.PermissionDenied))
	w.code(t, "a bad table", w.run(w.a, quanta, fxTarget, map[string]string{"currency_quanta": "KRW:0.5"}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if got := w.run(w.a, offset, fxTarget, map[string]string{"offset_minutes": "841"}); got.status != http.StatusUnprocessableEntity || fmt.Sprint(got.body["fields"]) != "[offset_minutes]" {
		t.Errorf("an offset out of range: %d %s", got.status, got.raw)
	}
	set := ok(t, "the quanta", w.run(w.c, quanta, fxTarget, map[string]string{"currency_quanta": "USD:0.01,KRW:0.01"}))
	entry := w.last(t)
	if set["currency_quanta"] != "KRW:0.01,USD:0.01" || entry.Actor != SampleAdmin3 || entry.Reason != "sample reason" || entry.Op.Kind != fx.OpQuanta || len(entry.Op.Marks) != 2 {
		t.Fatalf("quanta %v %+v", set, entry)
	}
	for workspace, id := range map[string]string{w.s.Workspace(): "s", "other-workspace": "elsewhere"} {
		if snap, _ := w.s.fx.registry.Snapshot(workspace, id); snap.State != fx.SnapshotRecheckPending {
			t.Errorf("%s in %s is %s", id, workspace, snap.State)
		}
	}
	ok(t, "the offset", w.run(w.c, offset, fxTarget, map[string]string{"offset_minutes": "-300"}))
	if entry := w.last(t); entry.Actor != SampleAdmin3 || entry.Op.Kind != fx.OpOffset || *entry.Op.Offset != -300 {
		t.Fatalf("offset %+v", entry)
	}
	g := w.restart(nil)
	if status := g.fxGet(g.as(AdminLogin), "status"); fmt.Sprint(status.body["currency_quanta"]) != "[KRW:0.01 USD:0.01]" || fmt.Sprint(status.body["offset_minutes"]) != "-300" {
		t.Fatalf("an unchanged setting replaced the runtime values: %s", status.raw)
	}
	h := g.restart(func(c *Config) { c.Access.FXCurrencyQuanta, c.Access.FXOffsetMinutes = "KRW:1,USD:0.01", 60 })
	if status := h.fxGet(h.as(AdminLogin), "status"); fmt.Sprint(status.body["currency_quanta"]) != "[KRW:1 USD:0.01]" || fmt.Sprint(status.body["offset_minutes"]) != "60" {
		t.Fatalf("a changed setting was not applied: %s", status.raw)
	}
}

func TestAfterAnFXJournalFailureReadsAndCommandsAnswerUnavailable(t *testing.T) {
	w := fxSetup(t, nil)
	fxHistory(w.world)
	w.a = w.as(AdminLogin)
	w.s.fault = func(at string) bool { return at == "fx-append" }
	w.code(t, "the failing write", w.run(w.a, fxc(fxObservationRecord), fxTarget, fxManual("2026-11-18", 1, "1350")), http.StatusServiceUnavailable,
		string(commands.DependencyUnavailable))
	w.s.fault = nil
	if !w.s.fx.registry.Failed() {
		t.Fatal("the registry did not fail")
	}
	w.code(t, "a write after the failure", w.run(w.a, fxc(fxCalendarRecord), fxTarget, fxCalendarFields(2)), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	for _, path := range []string{"observations", "fetches", "policies", "snapshots", "snapshots/s", "snapshots/missing", "policies/usd", "calendars/kr", "observations/bank/deal/USD/KRW/2026-11-17"} {
		if got := w.fxGet(w.a, path); got.status != http.StatusServiceUnavailable || got.body["code"] != string(commands.DependencyUnavailable) {
			t.Errorf("%s after the failure: %d %s", path, got.status, got.raw)
		}
	}
	if got := w.fxGet(w.a, "status"); got.status != http.StatusOK || got.body["state"] != "failed_outcome_unknown" {
		t.Errorf("status after the failure: %s", got.raw)
	}
}

func TestAnFXSettingsRecordWithoutItsQuantaAndOffsetIsCompletedAtTheNextStart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordObservation(ws, fx.ObservationInput{Key: fxKey, Revision: 1, Unit: 1, Value: "1350", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		return err
	})
	f.s.Close()
	crashed := f.s.cfg.Access
	crashed.FXCurrencyQuanta, crashed.FXOffsetMinutes = "KRW:1,USD:0.01", 120
	j, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Dir(fxPath(f)), Name: fxJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Append(recordFXSettings, crashed.fxJournalSettings()); err != nil {
		t.Fatal(err)
	}
	j.Close()
	g := f.restart(func(c *Config) {
		c.Access.FXCurrencyQuanta, c.Access.FXOffsetMinutes = crashed.FXCurrencyQuanta, crashed.FXOffsetMinutes
	})
	status := g.fxGet(g.as(AdminLogin), "status")
	if fmt.Sprint(status.body["currency_quanta"]) != "[KRW:1 USD:0.01]" || fmt.Sprint(status.body["offset_minutes"]) != "120" {
		t.Fatalf("the configured values are not in force after a start that stopped after the settings record: %s", status.raw)
	}
	kinds := fxKinds(t, fxPath(g))
	h := g.restart(nil)
	if after := fxKinds(t, fxPath(h)); fmt.Sprint(after) != fmt.Sprint(kinds) || kinds["op "+fx.OpQuanta] != 1 || kinds["op "+fx.OpOffset] != 1 {
		t.Fatalf("records %v then %v", kinds, after)
	}
}
