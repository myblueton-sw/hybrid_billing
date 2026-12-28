package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func (f world) demoLoadCall(method string, a actor) reply {
	f.t.Helper()
	return f.do(method, demoLoadPath, "", func(r *http.Request) {
		r.Header.Set(clientHeader, ConsoleClient)
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func (f world) demoLoadSettled() demoLoadView {
	f.t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		if v := f.s.demoLoad.view(); v.State != demoLoadRunning {
			return v
		}
		f.s.drainFocusConns()
		f.mu.Lock()
		*f.now = f.now.Add(time.Second)
		f.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
	}
	f.t.Fatal("the demo load did not finish")
	return demoLoadView{}
}

func TestDemoLoadIsAbsentWithoutDemoSignIn(t *testing.T) {
	for _, c := range []struct {
		seed string
		demo bool
	}{{SeedSample, false}, {SeedNone, false}} {
		f := setupDemo(t, c.seed, c.demo).ready()
		var a actor
		if c.seed == SeedSample {
			a = f.as(AdminLogin)
		}
		for _, method := range []string{"GET", "POST"} {
			f.code(t, c.seed+" "+method, f.demoLoadCall(method, a), http.StatusNotFound, string(commands.UnsupportedCommand))
		}
		if v := f.s.demoLoad.view(); v.State != demoLoadIdle {
			t.Fatalf("%s started a load: %+v", c.seed, v)
		}
	}
}

func TestDemoLoadNeedsASignedInAdministratorWithCSRF(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	f.code(t, "no session", f.demoLoadCall("POST", actor{}), http.StatusUnauthorized, string(commands.Unauthenticated))
	admin := f.as(AdminLogin)
	f.code(t, "wrong csrf", f.demoLoadCall("POST", actor{admin.cookie, "wrong"}), http.StatusForbidden, CodeCSRF)
	f.code(t, "no console header", f.do("POST", demoLoadPath, "", func(r *http.Request) {
		r.AddCookie(admin.cookie)
		r.Header.Set(csrfHeader, admin.csrf)
	}), http.StatusForbidden, CodeOrigin)
	f.setPassword(MemberLogin, pw)
	f.code(t, "a member", f.demoLoadCall("POST", f.as(MemberLogin)), http.StatusForbidden, string(commands.PermissionDenied))
	if v := f.s.demoLoad.view(); v.State != demoLoadIdle || len(v.Steps) != 0 {
		t.Fatalf("a refused call started a load: %+v", v)
	}
	if got := f.demoLoadCall("GET", admin); got.status != 200 || got.body["state"] != demoLoadIdle || got.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("idle read %d %s", got.status, got.raw)
	}
}

func TestDemoLoadRunsOnceThroughThePublicCommands(t *testing.T) {
	var logs bytes.Buffer
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	f.s.log = f.s.cfg.Log
	f = f.demoReady()
	admin := f.as(AdminLogin)
	started := f.demoLoadCall("POST", admin)
	if started.status != http.StatusAccepted || started.body["state"] != demoLoadRunning {
		t.Fatalf("start %d %s", started.status, started.raw)
	}
	v := f.demoLoadSettled()
	text, _ := json.Marshal(v)
	if v.State != demoLoadDone {
		t.Fatalf("the load ended %s", text)
	}
	for _, want := range []string{`"text":"cloud setup: setup-1 \"Demo billed export\" by admin3, outcome aws.billed"`, `"status":"skip","text":"attribution activation`,
		`focus-2026-12-charge requested by admin3, pending`, `"status":"done","text":"demo data: hb-demo-multicloud-1 loaded for 2026-09 to 2026-12: 4 providers, 4 customers, 9 accounts, 3169 rows; charges for 2026-12"`} {
		if !strings.Contains(string(text), want) {
			t.Errorf("the steps lack %s: %s", want, text)
		}
	}
	read := f.demoLoadCall("GET", f.as(Admin3Login))
	if read.status != 200 || read.body["state"] != demoLoadDone {
		t.Fatalf("read %d %s", read.status, read.raw)
	}
	again := f.demoLoadCall("POST", admin)
	if again.status != http.StatusAccepted || again.body["state"] != demoLoadDone || again.raw != read.raw {
		t.Fatalf("a second start %d %s", again.status, again.raw)
	}
	setups := f.setupRead(admin, "")
	if !strings.Contains(setups.raw, `"total":2`) || strings.Count(logs.String(), `"msg":"demo_load_started"`) != 1 {
		t.Fatalf("setups %s", setups.raw)
	}
	if _, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "focus-2026-12-candidate"); err != nil {
		t.Fatalf("the candidate: %v", err)
	}
	f.demoDatasetLoaded(t)
	f.demoBillRunInReview(t, admin)
	dataSet, err := demoload.BuildDataset(f.s.clock())
	if err != nil {
		t.Fatal(err)
	}
	period := dataSet.Chargeable().Format("2006-01")
	explanation := explainGet(f, admin, period, "demo-contract-fintech", "")
	if explanation.status != 200 || !strings.Contains(explanation.raw, `"product_name":"`) || !strings.Contains(explanation.raw, `"provider_name":"Microsoft Azure"`) || !strings.Contains(explanation.raw, `"services":[`) {
		t.Fatalf("missing FOCUS service in explanation, status %d", explanation.status)
	}
	_, refs, _, err := f.s.billRunTargetCandidates(SampleWorkspace, "demo-contract-fintech", period)
	if err != nil || len(refs) == 0 {
		t.Fatal("missing candidates")
	}
	in := refs[0].view.Envelope.Input
	remaining := 4096
	if len(f.s.chargeProducer.productNames("other", in, &remaining, nil)) != 0 {
		t.Fatal("foreign workspace")
	}
	in.Normalized.Rows = append([]normalizedRowOrigin(nil), in.Normalized.Rows...)
	in.Normalized.Rows[0].Digest = ""
	if f.s.chargeProducer.productNames(SampleWorkspace, in, &remaining, nil)[in.Normalized.Rows[0].Line] != "" {
		t.Fatal("stale product")
	}
	f.s.demoLoad.mu.Lock()
	f.s.demoLoad.state, f.s.demoLoad.steps, f.s.demoLoad.retry = demoLoadIdle, nil, false
	f.s.demoLoad.mu.Unlock()
	if got := f.demoLoadCall("POST", admin); got.status != http.StatusAccepted {
		t.Fatalf("a load on a restarted job %d %s", got.status, got.raw)
	}
	restarted := f.demoLoadSettled()
	if text, _ := json.Marshal(restarted); restarted.State != demoLoadDone || !strings.Contains(string(text), `"status":"stop","text":"already loaded:`) {
		t.Fatalf("a load over a finished store %s", text)
	}
	all := read.raw + logs.String()
	for _, d := range f.demoAccounts().body["accounts"].([]any) {
		if password := d.(map[string]any)["password"].(string); strings.Contains(all, password) {
			t.Fatal("a demo password reached the job output or the log")
		}
	}
	for _, secret := range []string{admin.csrf, admin.cookie.Value, "csrf_token", "hb_"} {
		if strings.Contains(all, secret) {
			t.Fatalf("the job output or the log holds %q", secret)
		}
	}
}

func TestARetryAfterAFailedDemoLoadDoesNotReportReady(t *testing.T) {
	var logs bytes.Buffer
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.Log = slog.New(slog.NewJSONHandler(&logs, nil))
	f.s.log = f.s.cfg.Log
	f = f.demoReady()
	admin := f.as(AdminLogin)
	f.mustOK(t, "a customer in the way", f.run(admin, "organization.party_create", orgTarget, customerParty("demo-customer", "Existing Customer")))
	if got := f.demoLoadCall("POST", admin); got.status != http.StatusAccepted {
		t.Fatalf("start %d %s", got.status, got.raw)
	}
	first := f.demoLoadSettled()
	if text, _ := json.Marshal(first); first.State != demoLoadFailed || !strings.Contains(string(text), `"status":"fail","text":"customer:`) {
		t.Fatalf("the first run %s", text)
	}
	if got := f.demoLoadCall("POST", admin); got.status != http.StatusAccepted || got.body["state"] != demoLoadRunning {
		t.Fatalf("a retry %d %s", got.status, got.raw)
	}
	second := f.demoLoadSettled()
	text, _ := json.Marshal(second)
	if second.State != demoLoadFailed || !strings.Contains(string(text), `"status":"stop","text":"partly loaded:`) || !strings.Contains(string(text), `"status":"fail","text":"`+demoLoadPartly+`"`) {
		t.Fatalf("the retry %s", text)
	}
	if !strings.Contains(logs.String(), `"msg":"demo_load_started","user":"`+SampleAdmin+`"`) {
		t.Fatalf("the start log %s", logs.String())
	}
}

func TestADemoLoadIsRefusedOnceTheServerIsClosing(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	admin := f.as(AdminLogin)
	f.s.demoLoad.close()
	f.code(t, "a start while closing", f.demoLoadCall("POST", admin), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	if v := f.s.demoLoad.view(); v.State != demoLoadIdle {
		t.Fatalf("%+v", v)
	}
}

func (f world) demoDatasetLoaded(t *testing.T) {
	t.Helper()
	data, err := demoload.BuildDataset(f.s.clock())
	if err != nil {
		t.Fatal(err)
	}
	overview, err := f.s.focusOverview(SampleWorkspace, &url.URL{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(overview)
	body, _ := decodeOverview(raw)
	if problems := validOverviewBody(body, url.Values{}); len(problems) > 0 {
		t.Fatalf("the console parser would refuse the overview: %v", problems)
	}
	options := jsonObject(body["options"])
	periods := []string{}
	for _, m := range data.Months {
		periods = append(periods, m.Format("2006-01"))
	}
	names := map[string]string{}
	for _, item := range jsonList(body["provider_names"]) {
		names[jsonObject(item)["provider"].(string)] = jsonObject(item)["name"].(string)
	}
	if fmt.Sprint(options["providers"]) != "[sample-provider-01 sample-provider-02 sample-provider-03 sample-provider-04]" || fmt.Sprint(options["periods"]) != fmt.Sprint(periods) ||
		fmt.Sprint(options["currencies"]) != "[USD]" || names["sample-provider-01"] != "AWS" || names["sample-provider-02"] != "Microsoft Azure" ||
		names["sample-provider-03"] != "Google Cloud" || names["sample-provider-04"] != "VMware vSphere (on-premises)" {
		t.Fatalf("options %v, names %v", options, names)
	}
	total := new(big.Int)
	for _, file := range data.Files {
		n, err := focusCoefficient(file.Total)
		if err != nil {
			t.Fatal(err)
		}
		total.Add(total, n)
		run := "demo-" + file.Label() + "-" + file.Account.Key
		if file.Account.Connected && file.Offset == 1 {
			run = "focus-" + file.Label()
		}
		if standing, err := f.s.chargeProducer.normal.Standing(SampleWorkspace, run); err != nil || standing != normalize.Counted {
			t.Fatalf("%s: %v %v", run, standing, err)
		}
	}
	billed := jsonObject(jsonObject(jsonList(body["amounts"])[0])["billed_cost"])
	if fmt.Sprint(body["authorized_rows"]) != fmt.Sprint(data.Rows()) || fmt.Sprint(body["delivery_count"]) != "36" || fmt.Sprint(body["account_count"]) != "9" ||
		billed["coefficient"] != total.String() {
		t.Fatalf("rows %v, deliveries %v, accounts %v, billed %v want %s", body["authorized_rows"], body["delivery_count"], body["account_count"], billed["coefficient"], total)
	}
	other, err := f.s.chargeProducer.focusRows("other-workspace")
	if err != nil || len(other.facts) != 0 || len(other.runs) != 0 {
		t.Fatalf("another workspace reads %d rows: %v", len(other.facts), err)
	}
	rows, err := f.s.approvalRows(SampleWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	pending := []string{}
	for _, row := range rows {
		if row.Kind == "billing_result" && row.Status == "pending" {
			pending = append(pending, row.ID)
		}
	}
	sort.Strings(pending)
	if want := "[demo-2026-12-fintech-azure-charge demo-2026-12-media-vsphere-charge demo-2026-12-retail-gcp-charge focus-2026-12-charge]"; fmt.Sprint(pending) != want {
		t.Fatalf("pending %v, want %s", pending, want)
	}
	for _, c := range demoload.DemoCustomers() {
		if c.Existing {
			continue
		}
		if f.s.contracts.get(SampleWorkspace, c.Contract) == nil {
			t.Errorf("contract %s was not started", c.Contract)
		}
	}
}

func TestTheConsoleReadsAsManyDemoLoadStepsAsTheServerKeeps(t *testing.T) {
	source, err := os.ReadFile("../../console/src/service/demo-load.ts")
	if err != nil {
		t.Fatal(err)
	}
	found := regexp.MustCompile(`export const demoLoadMaxSteps = (\d+);`).FindSubmatch(source)
	if found == nil || string(found[1]) != strconv.Itoa(demoLoadSteps) {
		t.Fatalf("the console step limit %q differs from the server's %d", found, demoLoadSteps)
	}
}

func (f world) demoBillRunInReview(t *testing.T, a actor) {
	t.Helper()
	data, err := demoload.BuildDataset(f.s.clock())
	if err != nil {
		t.Fatal(err)
	}
	period := data.Chargeable().Format("2006-01")
	list := billRunGet(f, a, "")
	runs, _ := list.body["runs"].([]any)
	if list.status != 200 || len(runs) != 1 {
		t.Fatalf("bill runs %d %s", list.status, list.raw)
	}
	run, _ := runs[0].(map[string]any)
	if run["period"] != period || run["cycle"] != "bill-run-"+period || run["status"] != billRunInReview || fmt.Sprint(run["customers"], run["approvals_pending"]) != "4 4" {
		t.Fatalf("the demo bill run %v", run)
	}
	detail := billRunGet(f, a, "/"+period)
	rows, _ := detail.body["rows"].([]any)
	if detail.status != 200 || len(rows) != 4 {
		t.Fatalf("the demo bill run detail %d %s", detail.status, detail.raw)
	}
	for _, item := range rows {
		if row, _ := item.(map[string]any); row["status"] != billRunInReview {
			t.Fatalf("a demo row %v", row)
		}
	}
}

func TestReplayCustomerERP(t *testing.T) {
	path := os.Getenv("HB_FOCUS_REPLAY_TEST")
	if path == "" {
		t.Skip("pinned replay summary required")
	}
	f := setupDemo(t, SeedSample, true)
	replay, err := demoload.ReadReplay(path)
	f.must(err)
	f.s.cfg.replay = replay
	f = f.demoReady()
	defer f.s.Close()
	ledger := f.s.documentERP.ledger
	next := demoload.FirstMonthAfter(*f.now)
	period := demoload.FirstMonthAfter(next).Format("2006-01")
	f.must(f.s.demoLoad.setupERP(next))
	for id, want := range map[string]string{"sample-le-north": "synthetic-customer", "demo-fintech": "synthetic-fintech", "demo-media": "synthetic-media", "demo-retail": "synthetic-retail"} {
		m, err := ledger.MappingOf(SampleWorkspace, syntheticDocumentConnection, "customer", id)
		f.must(err)
		v, err := ledger.SurveyOf(SampleWorkspace, syntheticDocumentConnection, id, period)
		f.must(err)
		if m.Mapping.External != want || v.Survey.Outcome != erpledger.SurveyComplete || v.Survey.Customer != id || v.Survey.Period != period {
			t.Fatal(id, m, v)
		}
		if _, err := ledger.SurveyOf("different-workspace", syntheticDocumentConnection, id, period); err == nil {
			t.Fatal("cross-workspace survey")
		}
	}
}
