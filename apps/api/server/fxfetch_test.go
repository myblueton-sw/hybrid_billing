package server

import (
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/fxsim"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const fxShift = 637

type fxShifted struct{ sim *fxsim.Simulator }

func fxSimDate(date string, days int) string {
	day, _ := time.Parse(time.DateOnly, date)
	return day.AddDate(0, 0, days).Format(time.DateOnly)
}

func (p fxShifted) Fetch(ctx context.Context, request fx.FetchRequest) (fx.FetchResponse, error) {
	request.Date = fxSimDate(request.Date, -fxShift)
	response, err := p.sim.Fetch(ctx, request)
	if response.Date != "" {
		response.Date = fxSimDate(response.Date, fxShift)
	}
	return response, err
}

func fxFeedWorld(t *testing.T, change func(*Config), faults ...fxsim.Fault) fxWorld {
	t.Helper()
	w := fxSetup(t, func(c *Config) {
		c.Access.FXProvider = FXProviderSynthetic
		if change != nil {
			change(c)
		}
	})
	ok(t, "a calendar", w.run(w.a, fxc(fxCalendarRecord), fxTarget, fxCalendarFields(1)))
	ok(t, "its approval", w.run(w.b, fxc(fxCalendarApprove), fxTarget, map[string]string{"calendar": "kr", "revision": "1"}))
	ok(t, "a plan", w.run(w.a, fxc(fxFeedConfigure), fxTarget, map[string]string{"source": fxsim.Source, "series": fxsim.Series, "calendar": "kr", "pairs": "USD/KRW,JPY/KRW"}))
	w.useFaults(t, faults...)
	return w
}

func (w fxWorld) useFaults(t *testing.T, faults ...fxsim.Fault) {
	t.Helper()
	for index := range faults {
		faults[index].Date = fxSimDate(faults[index].Date, -fxShift)
	}
	sim, err := fxsim.New(fxsim.FaultPlan{Faults: faults})
	if err != nil {
		t.Fatal(err)
	}
	w.s.fx.provider = fxShifted{sim: sim}
}

func (w fxWorld) schedule() int {
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	return w.s.scheduleFXFetch()
}

func (w fxWorld) fetched(t *testing.T, workspace string) string {
	t.Helper()
	list, err := w.s.fx.registry.Fetches(workspace, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	parts := []string{}
	for _, item := range list {
		latest := item.Latest
		text := fmt.Sprintf("%s%s %s %d %s", item.Key.Base, item.Key.Quote, item.Key.Date[5:], item.Attempts, latest.Outcome)
		if latest.Failure != "" {
			text += " " + latest.Failure
		}
		if latest.Value != "" {
			text += " " + latest.Value
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n")
}

func TestTheFXFetchLoopFetchesOnlyDueBusinessDaysOnce(t *testing.T) {
	w := fxFeedWorld(t, nil)
	if made := w.schedule(); made != 1 {
		t.Fatalf("jobs made: %d", made)
	}
	id := w.s.fx.fetch.open[w.s.Workspace()]
	job, err := w.s.jobs.Job(w.s.Workspace(), id)
	if err != nil || len(job.Tasks) != 10 || job.Type != fxFetchKind || !strings.HasPrefix(id, "fx-fetch:"+w.s.Workspace()+":") {
		t.Fatalf("the job %s: %+v %v", id, job, err)
	}
	if made := w.schedule(); made != 0 {
		t.Fatalf("a second job while one is open: %d", made)
	}
	if done := w.s.drainFXFetch(0); done != 10 {
		t.Fatalf("tasks done: %d", done)
	}
	want := []string{
		"JPYKRW 11-10 1 fetched ",
		"JPYKRW 11-11 1 fetched ",
		"JPYKRW 11-12 1 fetched ",
		"JPYKRW 11-13 1 fetched ",
		"JPYKRW 11-16 1 fetched ",
		"USDKRW 11-10 1 fetched ",
		"USDKRW 11-11 1 fetched ",
		"USDKRW 11-12 1 fetched ",
		"USDKRW 11-13 1 fetched ",
		"USDKRW 11-16 1 fetched ",
	}
	got := w.fetched(t, w.s.Workspace())
	for _, line := range want {
		if !strings.Contains(got, line) {
			t.Errorf("missing %q in\n%s", line, got)
		}
	}
	if attempts, _ := w.s.fx.registry.Attempts(w.s.Workspace(), fx.Key{Source: fxsim.Source, Series: fxsim.Series, Base: "USD", Quote: "KRW", Date: "2026-11-16"}); len(attempts) != 1 ||
		attempts[0].Provider != FXProviderSynthetic || attempts[0].Actor != fxFetchWorker || attempts[0].Revision != 1 {
		t.Errorf("the attempt: %+v", attempts)
	}
	if job, _ := w.s.jobs.Job(w.s.Workspace(), id); !job.State.Terminal() {
		t.Errorf("the job is still open: %+v", job)
	}
	if made := w.schedule(); made != 0 {
		t.Errorf("a job for fetched keys: %d", made)
	}
	last := w.entries(t)[len(w.entries(t))-1]
	if last.Actor != fxFetchWorker || last.Reason != fxFetchReason || last.Op.Kind != fx.OpFetchOutcome {
		t.Errorf("the journal entry: %+v", last)
	}

	again := fxWorld{world: w.restart(nil)}
	if plan, err := again.s.fx.registry.Plan(again.s.Workspace()); err != nil || strings.Join(plan.Pairs, ",") != "USD/KRW,JPY/KRW" {
		t.Errorf("the plan after a restart: %+v %v", plan, err)
	}
	if again.s.fx.provider == nil {
		t.Error("no provider after a restart")
	}
	again.advance(24 * time.Hour)
	if made := again.schedule(); made != 1 {
		t.Fatalf("a new day after a restart: %d", made)
	}
	again.useFaults(t)
	if done := again.s.drainFXFetch(0); done != 2 || !strings.Contains(again.fetched(t, again.s.Workspace()), "USDKRW 11-17 1 fetched") {
		t.Errorf("the next day: %d\n%s", done, again.fetched(t, again.s.Workspace()))
	}
}

func TestEachFXSimFaultIsRecordedAsItsOutcome(t *testing.T) {
	w := fxFeedWorld(t, nil,
		fxsim.Fault{Base: "USD", Quote: "KRW", Date: "2026-11-10", Kind: fxsim.FaultTimeout},
		fxsim.Fault{Base: "USD", Quote: "KRW", Date: "2026-11-11", Kind: fxsim.FaultUnavailable},
		fxsim.Fault{Base: "USD", Quote: "KRW", Date: "2026-11-12", Kind: fxsim.FaultRefused},
		fxsim.Fault{Base: "USD", Quote: "KRW", Date: "2026-11-13", Kind: fxsim.FaultMalformed},
		fxsim.Fault{Base: "USD", Quote: "KRW", Date: "2026-11-16", Kind: fxsim.FaultNotPublished},
		fxsim.Fault{Base: "JPY", Quote: "KRW", Date: "2026-11-10", Kind: fxsim.FaultZero},
		fxsim.Fault{Base: "JPY", Quote: "KRW", Date: "2026-11-11", Kind: fxsim.FaultNegative},
		fxsim.Fault{Base: "JPY", Quote: "KRW", Date: "2026-11-12", Kind: fxsim.FaultWrongUnit},
		fxsim.Fault{Base: "JPY", Quote: "KRW", Date: "2026-11-13", Kind: fxsim.FaultWrongPair},
		fxsim.Fault{Base: "JPY", Quote: "KRW", Date: "2026-11-16", Kind: fxsim.FaultChanged, Value: "999"},
	)
	w.schedule()
	if done := w.s.drainFXFetch(0); done != 10 {
		t.Fatalf("tasks done: %d", done)
	}
	want := []string{
		"JPYKRW 11-10 1 failed invalid_value", "JPYKRW 11-11 1 failed invalid_value", "JPYKRW 11-12 1 failed invalid_value", "JPYKRW 11-13 1 failed invalid_value",
		"JPYKRW 11-16 1 fetched", "USDKRW 11-10 1 failed timeout", "USDKRW 11-11 1 failed unavailable", "USDKRW 11-12 1 failed refused", "USDKRW 11-13 1 failed malformed",
	}
	if got := w.fetched(t, w.s.Workspace()); !strings.HasPrefix(got, strings.Join(want[:4], "\n")) || !strings.Contains(got, want[4]) || !strings.HasSuffix(got, strings.Join(want[5:], "\n")) ||
		strings.Contains(got, "USDKRW 11-16") {
		t.Fatalf("outcomes:\n%s", got)
	}
	if made := w.schedule(); made != 1 {
		t.Fatalf("today's unpublished key: %d", made)
	}
	job, _ := w.s.jobs.Job(w.s.Workspace(), w.s.fx.fetch.open[w.s.Workspace()])
	if len(job.Tasks) != 1 {
		t.Fatalf("only today's unpublished key is due inside the backoff: %+v", job.Tasks)
	}
	w.useFaults(t)
	w.s.drainFXFetch(0)
	if got := w.fetched(t, w.s.Workspace()); !strings.Contains(got, "USDKRW 11-16 1 fetched") {
		t.Fatalf("today's key on the next run:\n%s", got)
	}
	w.advance(29 * time.Minute)
	if made := w.schedule(); made != 0 {
		t.Errorf("a failed key inside its backoff: %d", made)
	}
	w.advance(time.Minute)
	if made := w.schedule(); made != 1 {
		t.Fatalf("failed keys after the backoff: %d", made)
	}
	job, _ = w.s.jobs.Job(w.s.Workspace(), w.s.fx.fetch.open[w.s.Workspace()])
	if len(job.Tasks) != 8 {
		t.Errorf("the retried keys: %d", len(job.Tasks))
	}
	w.s.drainFXFetch(0)
	if got := w.fetched(t, w.s.Workspace()); !strings.Contains(got, "USDKRW 11-10 2 fetched") || !strings.Contains(got, "JPYKRW 11-13 2 fetched") {
		t.Errorf("after the retry:\n%s", got)
	}

	past := fxFeedWorld(t, nil, fxsim.Fault{Base: "USD", Quote: "KRW", Date: "2026-11-13", Kind: fxsim.FaultNotPublished})
	past.schedule()
	past.s.drainFXFetch(0)
	if got := past.fetched(t, past.s.Workspace()); !strings.Contains(got, "USDKRW 11-13 1 not_published") {
		t.Errorf("an earlier unpublished day:\n%s", got)
	}
}

func TestALostFXFetchLeaseRecordsNothingAndIsRetried(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXLookbackDays = 0 })
	w.schedule()
	call, leased := w.s.leaseFXFetch()
	if !leased {
		t.Fatal("no lease")
	}
	outcome := call.fetch()
	w.advance(time.Duration(w.s.cfg.Access.JobLeaseSeconds+1) * time.Second)
	w.s.recordFXFetch(call, outcome)
	if attempts, _ := w.s.fx.registry.Attempts(w.s.Workspace(), call.key); len(attempts) != 0 {
		t.Fatalf("a lost lease recorded %+v", attempts)
	}
	w.advance(time.Hour)
	if done := w.s.drainFXFetch(0); done != 2 {
		t.Fatalf("the retry: %d", done)
	}
	if attempts, _ := w.s.fx.registry.Attempts(w.s.Workspace(), call.key); len(attempts) != 1 || attempts[0].Outcome != fx.OutcomeFetched {
		t.Errorf("after the retry: %+v", attempts)
	}

	w.advance(24 * time.Hour)
	w.schedule()
	id := w.s.fx.fetch.open[w.s.Workspace()]
	delete(w.s.fx.fetch.keys, fxTaskKey(w.s.Workspace(), id, "t-1"))
	if done := w.s.drainFXFetch(0); done != 1 {
		t.Fatalf("one known task: %d", done)
	}
	if job, _ := w.s.jobs.Job(w.s.Workspace(), id); job.Tasks[0].Code != fxFetchLost {
		t.Errorf("an unknown task: %+v", job.Tasks[0])
	}

	w.s.fault = func(at string) bool { return at == "fx-append" }
	w.advance(24 * time.Hour)
	w.schedule()
	if done := w.s.drainFXFetch(0); done != 1 || !w.s.fx.registry.Failed() {
		t.Fatalf("a failing append: %d", done)
	}
	if job, _ := w.s.jobs.Job(w.s.Workspace(), w.s.fx.fetch.open[w.s.Workspace()]); job.Tasks[0].Code != fxFetchRefused {
		t.Errorf("a refused record: %+v", job.Tasks[0])
	}
	w.s.fault = nil
	if made := w.schedule(); made != 0 {
		t.Errorf("a failed registry schedules: %d", made)
	}
}

type fxStalled struct{}

func (fxStalled) Fetch(ctx context.Context, _ fx.FetchRequest) (fx.FetchResponse, error) {
	<-ctx.Done()
	return fx.FetchResponse{}, ctx.Err()
}

func TestAnFXFetchStopsAtItsDeadlineAsATimeout(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXLookbackDays, c.Access.FXFetchTimeout = 0, 1 })
	w.s.fx.provider = fxStalled{}
	w.schedule()
	began := time.Now()
	if done := w.s.drainFXFetch(0); done != 2 {
		t.Fatalf("tasks: %d", done)
	}
	if spent := time.Since(began); spent < 2*time.Second || spent > 20*time.Second {
		t.Errorf("two calls took %s", spent)
	}
	if got := w.fetched(t, w.s.Workspace()); got != "JPYKRW 11-16 1 failed timeout\nUSDKRW 11-16 1 failed timeout" {
		t.Errorf("outcomes:\n%s", got)
	}
}

func TestAnotherWorkspacesFXPlanIsNeverFetchedForThisOne(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXWorkspaces, c.Access.FXLookbackDays = 2, 0 })
	w.fxWrite(func(r *fx.Registry, _ string) error {
		_, err := r.RecordCalendarRevision("other-workspace", "kr", fx.CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Evidence: "gazette", Author: "clerk"})
		if err == nil {
			_, err = r.RecordCalendarApproval("other-workspace", "kr", 1, []string{"boss"}, "ok")
		}
		if err == nil {
			_, err = r.SetFeedPlan("other-workspace", fx.FeedPlan{Source: fxsim.Source, Series: fxsim.Series, Calendar: "kr", Pairs: []string{"EUR/USD"}})
		}
		return err
	})
	if made := w.schedule(); made != 2 {
		t.Fatalf("jobs: %d", made)
	}
	if done := w.s.drainFXFetch(0); done != 3 {
		t.Fatalf("tasks: %d", done)
	}
	if got := w.fetched(t, w.s.Workspace()); strings.Contains(got, "EUR") || strings.Count(got, "\n") != 1 {
		t.Errorf("this workspace:\n%s", got)
	}
	if got := w.fetched(t, "other-workspace"); !strings.HasPrefix(got, "EURUSD 11-16 1 fetched") || strings.Contains(got, "KRW") {
		t.Errorf("the other workspace:\n%s", got)
	}
}

func TestFXFeedCommandsAndTheProviderSetting(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXFetchPairs = 2 })
	configure, run := fxc(fxFeedConfigure), fxc(fxFeedRun)
	plan := func(pairs, calendar string) map[string]string {
		return map[string]string{"source": fxsim.Source, "series": fxsim.Series, "calendar": calendar, "pairs": pairs}
	}
	w.code(t, "more pairs than fx_fetch_pairs", w.run(w.a, configure, fxTarget, plan("USD/KRW,JPY/KRW,EUR/USD", "kr")), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "a bad pair", w.run(w.a, configure, fxTarget, plan("USD-KRW", "kr")), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "a missing calendar", w.run(w.a, configure, fxTarget, plan("USD/KRW", "jp")), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	w.code(t, "a member", w.runWith(w.m, w.revision(w.a), configure, fxTarget, plan("USD/KRW", "kr")), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "an approver only", w.run(w.c, configure, fxTarget, plan("USD/KRW", "kr")), http.StatusForbidden, string(commands.PermissionDenied))
	fields := ok(t, "two pairs", w.run(w.a, configure, fxTarget, plan("EUR/USD,USD/KRW", "kr")))
	if fields["pairs"] != "EUR/USD,USD/KRW" || fields["state"] != fxRecorded || fields["calendar"] != "kr" {
		t.Errorf("the plan: %v", fields)
	}
	if w.last(t).Op.Kind != fx.OpFeedPlan || w.last(t).Actor != SampleAdmin {
		t.Errorf("the journal entry: %+v", w.last(t))
	}
	select {
	case <-w.s.fx.fetch.wake:
		t.Fatal("woken before a run")
	default:
	}
	if fields := ok(t, "a run", w.run(w.a, run, fxTarget, nil)); fields["state"] != "woken" {
		t.Errorf("the run: %v", fields)
	}
	ok(t, "a second run", w.run(w.a, run, fxTarget, nil))
	select {
	case <-w.s.fx.fetch.wake:
	default:
		t.Fatal("the run did not wake the loop")
	}

	off := fxFeedWorld(t, func(c *Config) { c.Access.FXProvider = FXProviderOff })
	off.s.fx.provider = nil
	off.code(t, "a run without a provider", off.run(off.a, run, fxTarget, nil), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if made := off.schedule(); made != 0 {
		t.Errorf("fx_provider off scheduled %d", made)
	}
	if off.s.drainFXFetch(0) != 0 {
		t.Error("fx_provider off drained")
	}
	held := fxFeedWorld(t, nil)
	held.schedule()
	held.s.fx.provider = nil
	if done := held.s.drainFXFetch(0); done != 0 || held.fetched(t, held.s.Workspace()) != "" {
		t.Errorf("an open job drained without a provider: %d", done)
	}
	g := off.restart(nil)
	if g.s.fx.provider != nil {
		t.Error("fx_provider off has a provider")
	}

	access := DefaultAccessSettings()
	access.FXProvider = "network"
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "fx_provider") {
		t.Errorf("an unknown provider: %v", err)
	}
	if DefaultAccessSettings().FXProvider != FXProviderOff {
		t.Error("the default provider is not off")
	}
	for _, seed := range []string{SeedNone, SeedSample} {
		access := DefaultAccessSettings()
		access.FXProvider = FXProviderSynthetic
		s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: t.TempDir() + "/d", Seed: seed, Passwords: fastPasswords(), Access: access})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Bind(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8820}); err != nil {
			t.Fatal(err)
		}
		s.manual = true
		err = s.Start()
		if refused := errors.Is(err, ErrConfig) && strings.Contains(err.Error(), "fx_provider"); refused != (seed == SeedNone) {
			t.Errorf("synthetic in a %s installation: %v", seed, err)
		}
		if err == nil && s.fx.provider == nil {
			t.Errorf("a %s installation has no provider", seed)
		}
		s.Close()
	}
	status := w.fxGet(w.a, "status")
	if status.body["provider"] != FXProviderSynthetic {
		t.Errorf("the status: %s", status.raw)
	}
	if got := off.fxGet(off.as(AdminLogin), "status"); got.body["provider"] != FXProviderOff {
		t.Errorf("the status without a provider: %s", got.raw)
	}
	var settings fxJournalSettings
	for _, record := range fxRecords(t, fxPath(w.world)) {
		if string(record["kind"]) == `"`+recordFXSettings+`"` {
			if err := strictDecode(record["body"], &settings); err != nil {
				t.Fatal(err)
			}
		}
	}
	if settings.Provider != FXProviderSynthetic {
		t.Errorf("the journaled settings: %+v", settings)
	}
}

func TestTheFXFetchGoroutineRunsARoundWhenWoken(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXLookbackDays, c.Access.FXFetchInterval = 0, 15 })
	w.s.runFXFetch()
	defer w.s.Close()
	ok(t, "a run", w.run(w.a, fxc(fxFeedRun), fxTarget, nil))
	deadline := time.Now().Add(20 * time.Second)
	for {
		w.s.domain.RLock()
		got := w.fetched(t, w.s.Workspace())
		w.s.domain.RUnlock()
		if strings.Count(got, " fetched") == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the woken round did not fetch:\n%s", got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAStoredFXPlanAboveALoweredPairLimitRefusesStart(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXFetchPairs = 2 })
	same := w.restart(nil)
	if plan, err := same.s.fx.registry.Plan(same.s.Workspace()); err != nil || len(plan.Pairs) != 2 {
		t.Fatalf("a plan at the limit: %+v %v", plan, err)
	}
	if _, err := same.restartWith(func(c *Config) { c.Access.FXFetchPairs = 1 }); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "fx_fetch_pairs") {
		t.Errorf("a plan above a lowered limit: %v", err)
	}
}

func TestTheFXFetchJobKindIsOneTaskAtATimePerWorkspace(t *testing.T) {
	kind := DefaultAccessSettings().jobLimits().Kinds[fxFetchKind]
	entry := jobKindTable()[fxFetchKind]
	if kind.PerType != 1 || kind.PerWorkspace != 1 || kind.Batch != 1 || !kind.Repeatable || kind.Cancellable || len(kind.Workers) != 1 || kind.Workers[0] != fxFetchWorker ||
		entry.action != gate.MaintainFXRates || entry.startedBy != "fx.feed_run" || !entry.scheduled {
		t.Errorf("the fx_fetch kind %+v %+v", kind, entry)
	}
}

const fxModule = "github.com/myblueton-sw/hybrid_billing/"

func fxNoNetworkWalk(t *testing.T) (func(files []string, from string), map[string]bool) {
	t.Helper()
	const module = fxModule
	forbidden := map[string]bool{"net": true, "net/http": true, "os/exec": true, "net/rpc": true, "net/smtp": true, "crypto/tls": true}
	seen := map[string]bool{}
	var walk func(files []string, from string)
	walk = func(files []string, from string) {
		for _, file := range files {
			parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, spec := range parsed.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)
				if forbidden[path] || strings.HasPrefix(path, "net/") {
					t.Errorf("%s (from %s) imports %s", file, from, path)
				}
				if !strings.HasPrefix(path, module) || seen[path] {
					continue
				}
				seen[path] = true
				dir := filepath.Join("..", "..", "..", strings.TrimPrefix(path, module))
				names, _ := filepath.Glob(filepath.Join(dir, "*.go"))
				sources := []string{}
				for _, name := range names {
					if !strings.HasSuffix(name, "_test.go") {
						sources = append(sources, name)
					}
				}
				if len(sources) == 0 {
					t.Fatalf("no sources for %s", path)
				}
				walk(sources, path)
			}
		}
	}
	return walk, seen
}

func TestTheFXFetchPathImportsNoNetwork(t *testing.T) {
	const module = fxModule
	walk, seen := fxNoNetworkWalk(t)
	walk([]string{"fxfetch.go"}, "fxfetch.go")
	list := []string{}
	for path := range seen {
		list = append(list, strings.TrimPrefix(path, module))
	}
	sort.Strings(list)
	if !strings.Contains(strings.Join(list, ","), "modules/fx") || !strings.Contains(strings.Join(list, ","), "modules/jobs") {
		t.Errorf("the walk missed the fx path: %v", list)
	}
	data, err := os.ReadFile("fxjournal.go")
	if err != nil || !strings.Contains(string(data), `"github.com/myblueton-sw/hybrid_billing/modules/fxsim"`) {
		t.Errorf("the provider is not the in-process simulator: %v", err)
	}
	walk([]string{filepath.Join("..", "..", "..", "modules", "fxsim", "sim.go"), filepath.Join("..", "..", "..", "modules", "fxsim", "fixture.go")}, "fxsim")
}

func TestFXFetchDrainPacesBetweenCalls(t *testing.T) {
	w := fxFeedWorld(t, func(c *Config) { c.Access.FXLookbackDays = 0 })
	w.schedule()
	pace := 40 * time.Millisecond
	started := time.Now()
	if done := w.s.drainFXFetch(pace); done != 2 {
		t.Fatalf("drained %d", done)
	}
	if elapsed := time.Since(started); elapsed < 2*pace {
		t.Fatalf("no pacing: %v", elapsed)
	}
}
