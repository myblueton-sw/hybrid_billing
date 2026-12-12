package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const closingReadOther = "other-workspace"

func closingDirect(t *testing.T, f world, call func(c *closingHost) error) {
	t.Helper()
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	f.s.closing.at = f.s.clock()
	if err := call(f.s.closing); err != nil {
		t.Fatal(err)
	}
}

func closingOtherCycle(t *testing.T, f world, id, digest string) {
	t.Helper()
	closingDirect(t, f, func(c *closingHost) error {
		x, y := closing.Actor{ID: "x", Kind: closing.KindHuman}, closing.Actor{ID: "y", Kind: closing.KindHuman}
		cal := closing.Calendar{ID: "cal-x", Zone: "UTC", Close: 60, Covers: closing.Range{From: "2026-01-01", To: "2027-12-31"}}
		if _, err := c.registry.ProposeCalendar(closingReadOther, cal, x); err != nil {
			return err
		}
		if _, err := c.registry.ApproveCalendar(closingReadOther, "cal-x", 1, y); err != nil {
			return err
		}
		if _, err := c.registry.OpenCycle(closingReadOther, closing.Cycle{ID: id, Period: strings.TrimPrefix(id, closingCyclePrefix), Calendar: "cal-x", Revision: 1,
			Stages: []closing.StageSpec{{Stage: closing.StageApprove, Rule: closing.Rule{Days: 3}, Basis: closing.BasisInternal}}}, x); err != nil {
			return err
		}
		c.policies[closingReadOther] = closingPolicy{Value: closingPolicyOff, Actor: "other-admin", At: start}
		c.closes[[2]string{closingReadOther, id}] = &billRunClose{Cycle: id, Period: strings.TrimPrefix(id, closingCyclePrefix), State: closingClosePending, Proposer: "x", Proposed: start, Digest: digest}
		return nil
	})
}

func closingGet(f world, a actor, path string) reply {
	return pricingGet(f, a, "/closing"+path)
}

func readObject(t *testing.T, v any) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("not an object: %v", v)
	}
	return m
}

func TestClosingReadsAreSessionBoundAndShowProgressPolicyAndClose(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	fresh := closingGet(f, a1, "/cycles")
	if fresh.status != 200 || readObject(t, fresh.body["policy"])["calendar_approval"] != closingPolicyOn || readObject(t, fresh.body["policy"])["changed_by"] != nil {
		t.Fatalf("default policy %s", fresh.raw)
	}
	f.ok(t, "policy off", closingRun(f, a1, closingOpPolicy, closingPolicyTarget, map[string]string{"calendar_approval": "off"}), "off", "")
	closingWaive(t, f, id, "sample-contract-01")
	hold := item("sample-contract-03", closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	f.ok(t, "release", closingRun(f, a1, closingOpItemRelease, id, item("sample-contract-03", closing.StageIssue)), closing.ItemOpen, "")
	closingWaive(t, f, id, "sample-contract-03")
	p := closingRun(f, a1, billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	digest := field(p, "digest")
	closingOtherCycle(t, f, "bill-run-2026-11", "other-workspace-digest")

	list := closingGet(f, a1, "/cycles")
	if list.status != 200 || list.body["read_only"] != true || list.body["next"] != nil || strings.Contains(list.raw, "other-workspace-digest") || strings.Contains(list.raw, "other-admin") {
		t.Fatalf("list %s", list.raw)
	}
	policy := readObject(t, list.body["policy"])
	if policy["calendar_approval"] != closingPolicyOff || policy["changed_by"] != SampleAdmin || policy["changed_at"] != start.Format(closingTimeFormat) {
		t.Fatalf("policy %v", policy)
	}
	rows := list.body["cycles"].([]any)
	if len(rows) != 1 {
		t.Fatalf("rows %s", list.raw)
	}
	row := readObject(t, rows[0])
	closeRow := readObject(t, row["close"])
	if row["id"] != id || row["period"] != closingPeriod || row["calendar"] != "cal-1" || whole(row["calendar_revision"]) != 1 || row["opener"] != SampleAdmin || whole(row["targets"]) != 2 ||
		closeRow["state"] != closingClosePending || closeRow["proposer"] != SampleAdmin || closeRow["digest"] != digest || whole(closeRow["customers"]) != 2 || closeRow["approver"] != nil {
		t.Fatalf("row %v", row)
	}
	f.ok(t, "approve", closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": digest}), closingCloseClosed, "")

	for _, reader := range []actor{a1, a2, f.as(Admin3Login)} {
		detail := closingGet(f, reader, "/cycles/"+id)
		if detail.status != 200 {
			t.Fatalf("detail %s", detail.raw)
		}
		cycle := readObject(t, detail.body["cycle"])
		closed := readObject(t, cycle["close"])
		if closed["state"] != closingCloseClosed || closed["approver"] != SampleAdmin2 || closed["approved_at"] == nil || closed["digest"] != digest {
			t.Fatalf("close %v", closed)
		}
		stages := cycle["stages"].([]any)
		if len(stages) != len(closingCycleStages) {
			t.Fatalf("stages %v", stages)
		}
		approve := readObject(t, readObject(t, stages[0])["progress"])
		if readObject(t, stages[0])["stage"] != closing.StageApprove || whole(approve["targets"]) != 2 || whole(approve["waived"]) != 2 || whole(approve["denominator"]) != 0 || approve["current_due"] == nil {
			t.Fatalf("approve progress %v", approve)
		}
		issue := readObject(t, readObject(t, stages[1])["progress"])
		if whole(issue["open"]) != 2 || whole(issue["held"]) != 0 || whole(issue["denominator"]) != 2 {
			t.Fatalf("issue progress %v", issue)
		}
		items := cycle["items"].([]any)
		if len(items) != 2*len(closingCycleStages) {
			t.Fatalf("items %d", len(items))
		}
		first := readObject(t, items[0])
		last := readObject(t, first["last_event"])
		if first["contract"] != "sample-contract-01" || first["stage"] != closing.StageApprove || first["state"] != closing.ItemWaived || first["waiver"] != nil ||
			last["kind"] != closing.EventWaiverApproved || last["actor"] != SampleAdmin2 {
			t.Fatalf("item %v", first)
		}
		released := readObject(t, items[len(closingCycleStages)+1])
		if released["contract"] != "sample-contract-03" || released["stage"] != closing.StageIssue || readObject(t, released["last_event"])["kind"] != closing.EventReleased || whole(released["events"]) != 3 {
			t.Fatalf("released item %v", released)
		}
	}
	foreign := closingGet(f, a1, "/cycles/bill-run-2026-11")
	missing := closingGet(f, a1, "/cycles/bill-run-2026-12")
	malformed := closingGet(f, a1, "/cycles/bad%20id")
	for _, got := range []reply{foreign, missing, malformed} {
		if got.status != 404 || got.body["code"] != string(commands.UnsupportedCommand) || fmt.Sprint(got.body["fields"], got.body["next_action"]) != fmt.Sprint(missing.body["fields"], missing.body["next_action"]) ||
			strings.Contains(got.raw, "other-workspace-digest") {
			t.Fatalf("not found answers differ: %s", got.raw)
		}
	}
}

func TestClosingReadsRefuseUnauthenticatedUnentitledAndBadQueries(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1 := f.as(AdminLogin)
	for _, path := range []string{"/cycles", "/cycles/" + id} {
		f.code(t, "unauthenticated "+path, f.do("GET", "/api/v1/closing"+path, "", nil), 401, string(commands.Unauthenticated))
		if got := closingGet(f, f.as(MemberLogin), path); got.status != 401 && got.status != 403 || got.body["code"] != string(commands.Unauthenticated) && got.body["code"] != string(commands.PermissionDenied) {
			t.Fatalf("member %s", got.raw)
		}
		f.code(t, "csrf "+path, f.do("GET", "/api/v1/closing"+path, "", func(r *http.Request) { r.AddCookie(a1.cookie) }), 403, CodeCSRF)
		for _, query := range []string{"?x=1", "?after=nope", "?after=", "?after=a&after=b"} {
			f.code(t, "query "+path+query, closingGet(f, a1, path+query), 422, string(commands.InvalidRequest))
		}
	}
	f.must(f.s.admin.RevokeGrant("installation-"+SampleAdmin3, 1))
	for _, path := range []string{"/cycles", "/cycles/" + id} {
		f.code(t, "no closing or administrator right "+path, closingGet(f, f.as(Admin3Login), path), 403, string(commands.PermissionDenied))
	}
	f.s.closing.failed = true
	f.code(t, "failed journal", closingGet(f, a1, "/cycles"), 503, string(commands.DependencyUnavailable))
	f.s.closing.failed = false
	held := f.s.closing
	f.s.closing = nil
	f.code(t, "no host", closingGet(f, a1, "/cycles/"+id), 503, string(commands.DependencyUnavailable))
	f.s.closing = held
	if got := closingGet(f, a1, "/cycles/"+id); got.status != 200 {
		t.Fatal(got.raw)
	}
}

func TestClosingReadsArePaged(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	targets := []string{}
	for index := range closingReadPage + 20 {
		targets = append(targets, fmt.Sprintf("c-%03d", index))
	}
	closingDirect(t, f, func(c *closingHost) error {
		opener := closing.Actor{ID: SampleAdmin, Kind: closing.KindHuman}
		cal := closing.Calendar{ID: "cal-1", Zone: "UTC", Close: 60, Covers: closing.Range{From: "2000-01-01", To: "2030-12-31"}}
		if _, err := c.registry.ProposeCalendar(SampleWorkspace, cal, opener); err != nil {
			return err
		}
		if _, err := c.registry.ApproveCalendar(SampleWorkspace, "cal-1", 1, closing.Actor{ID: SampleAdmin2, Kind: closing.KindHuman}); err != nil {
			return err
		}
		for index := range closingReadPage + 5 {
			period := fmt.Sprintf("%04d-%02d", 2000+index/12, index%12+1)
			if _, err := c.registry.OpenCycle(SampleWorkspace, closing.Cycle{ID: closingCyclePrefix + period, Period: period, Calendar: "cal-1", Revision: 1,
				Stages: []closing.StageSpec{{Stage: closing.StageApprove, Rule: closing.Rule{Days: 3}, Basis: closing.BasisInternal}}}, opener); err != nil {
				return err
			}
		}
		_, err := c.registry.AddTargets(SampleWorkspace, "bill-run-2000-01", closing.Addition{Targets: targets, Reason: "monthly"}, opener)
		return err
	})
	first := closingGet(f, a1, "/cycles")
	rows := first.body["cycles"].([]any)
	if first.status != 200 || len(rows) != closingReadPage || first.body["next"] != readObject(t, rows[closingReadPage-1])["id"] {
		t.Fatalf("first page %d %v", first.status, first.body["next"])
	}
	second := closingGet(f, a1, "/cycles?after="+fmt.Sprint(first.body["next"]))
	if rows := second.body["cycles"].([]any); second.status != 200 || len(rows) != 5 || second.body["next"] != nil {
		t.Fatalf("second page %s", second.raw)
	}
	detail := closingGet(f, a1, "/cycles/bill-run-2000-01")
	items := readObject(t, detail.body["cycle"])["items"].([]any)
	if detail.status != 200 || len(items) != closingReadPage || detail.body["next"] != "c-099" || whole(readObject(t, detail.body["cycle"])["targets"]) != closingReadPage+20 {
		t.Fatalf("detail page %d %v", detail.status, detail.body["next"])
	}
	rest := closingGet(f, a1, "/cycles/bill-run-2000-01?after=c-099")
	items = readObject(t, rest.body["cycle"])["items"].([]any)
	if rest.status != 200 || len(items) != 20 || rest.body["next"] != nil || readObject(t, items[0])["contract"] != "c-100" {
		t.Fatalf("detail rest %s", rest.raw)
	}
}

func TestClosingReadsArePinnedInTheDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	want := map[string]string{"/closing/cycles": "closing.cycles", "/closing/cycles/{id}": "closing.cycles.detail"}
	if len(closingReadPaths()) != len(want) {
		t.Fatal("paths")
	}
	for path, operation := range want {
		entry, ok := listed["x-reads"].(map[string]any)[path].(map[string]any)
		if !ok {
			t.Fatalf("%s is not in x-reads", path)
		}
		get := entry["get"].(map[string]any)
		responses := get["responses"].(map[string]any)
		if get["operationId"] != operation || fmt.Sprint(get["x-admission"]) != fmt.Sprint([]any{string(gate.OperateClosing), string(gate.ApproveClosing), string(gate.AdministerInstallation)}) ||
			get["x-kind"] != gate.InstallationKind || get["x-session"] != true || get["x-csrf"] != true || !strings.Contains(get["x-scope"].(string), "same 404 body") ||
			get["x-detail-bounds"] == "" || get["x-policy"] == "" || get["x-close"] == "" || len(responses) != 6 || responses["404"] == nil {
			t.Errorf("%s: %v", path, get)
		}
	}
}
