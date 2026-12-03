package server

import (
	"context"
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

var (
	collectStart = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	september    = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	october      = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	november     = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	collectDay   = 24 * time.Hour
)

type collectWorld struct {
	t      *testing.T
	s      *Server
	mu     sync.Mutex
	now    time.Time
	sleeps []time.Duration
}

func (w *collectWorld) clock() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func (w *collectWorld) pass(d time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = w.now.Add(d)
	w.sleeps = append(w.sleeps, d)
}

func (w *collectWorld) slept() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	total := time.Duration(0)
	for _, d := range w.sleeps {
		total += d
	}
	return total
}

func newCollectWorld(t *testing.T, change func(*AccessSettings)) *collectWorld {
	t.Helper()
	w := &collectWorld{t: t, now: collectStart}
	access := DefaultAccessSettings()
	if change != nil {
		change(&access)
	}
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Clock: w.clock, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	w.s = s
	s.collector.sleep = func(ctx context.Context, d time.Duration) error {
		w.pass(d)
		return ctx.Err()
	}
	return w
}

func (w *collectWorld) declare() {
	w.t.Helper()
	for _, stated := range sourcesim.Capabilities(w.clock(), 90*collectDay) {
		if _, err := w.s.connectors.Declare(stated); err != nil {
			w.t.Fatal(err)
		}
	}
}

func syntheticBinding(connection string) connectors.Binding {
	return connectors.Binding{Connection: connection, Provider: sourcesim.Provider, Mode: connectors.ModeSynthetic, Profile: connectors.SyntheticProfile,
		Condition: sourcesim.Condition(), SourceAccount: sourcesim.Account, AccountRole: "payer", Credential: connectors.StageCollector, Scopes: []string{sourcesim.Parent},
		Members: []connectors.Member{{Scope: "synthetic-member-a", From: september, To: november}, {Scope: "synthetic-member-b", From: october, To: november}},
		From:    september, To: november}
}

func (w *collectWorld) bind(workspace, connection string) {
	w.t.Helper()
	if _, err := w.s.connectors.Bind(workspace, syntheticBinding(connection)); err != nil {
		w.t.Fatal(err)
	}
	if !w.s.roles.reading(workspace, connection) {
		if err := w.s.roles.grant(workspace, connection, sourcesim.Provider, onboarding.CollectorReader, "collector:"+connection); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *collectWorld) ready() *collectWorld {
	w.declare()
	w.bind("w1", "conn-sim")
	return w
}

func request(id string, operation connectors.Operation, month time.Time) collectRequest {
	return collectRequest{ID: id, Workspace: "w1", Connection: "conn-sim", Scope: sourcesim.Parent, Operation: operation, Kind: connectors.ProviderOriginal,
		PeriodStart: month, PeriodEnd: month.AddDate(0, 1, 0), Actor: collectActor{ID: collectorWorker, Kind: "system"}}
}

func (w *collectWorld) run(req collectRequest) (collectResult, error) {
	w.t.Helper()
	return w.s.collector.run(context.Background(), req)
}

func (w *collectWorld) view(id string) connectors.CollectionView {
	w.t.Helper()
	view, err := w.s.connectors.Collection("w1", id)
	if err != nil {
		w.t.Fatalf("collection %s: %v", id, err)
	}
	return view
}

type watchedAdapter struct {
	connectors.Adapter
	mu      sync.Mutex
	fetches int
	active  int
	peak    int
	delay   time.Duration
	before  func(n int) error
	after   func(n int, batch *connectors.Batch)
}

func (a *watchedAdapter) enter() int {
	a.mu.Lock()
	a.fetches++
	a.active++
	a.peak = max(a.peak, a.active)
	n := a.fetches
	a.mu.Unlock()
	if a.delay > 0 {
		time.Sleep(a.delay)
	}
	return n
}

func (a *watchedAdapter) leave() {
	a.mu.Lock()
	a.active--
	a.mu.Unlock()
}

func (a *watchedAdapter) FetchCosts(ctx context.Context, fetch connectors.Fetch) (connectors.Batch, error) {
	n := a.enter()
	defer a.leave()
	if a.before != nil {
		if err := a.before(n); err != nil {
			return connectors.Batch{}, err
		}
	}
	batch, err := a.Adapter.FetchCosts(ctx, fetch)
	if a.after != nil && err == nil {
		a.after(n, &batch)
	}
	return batch, err
}

func (a *watchedAdapter) FetchInvoices(ctx context.Context, fetch connectors.Fetch) (connectors.Batch, error) {
	n := a.enter()
	defer a.leave()
	if a.before != nil {
		if err := a.before(n); err != nil {
			return connectors.Batch{}, err
		}
	}
	batch, err := a.Adapter.FetchInvoices(ctx, fetch)
	if a.after != nil && err == nil {
		a.after(n, &batch)
	}
	return batch, err
}

func (w *collectWorld) adapter(plan sourcesim.FaultPlan) *watchedAdapter {
	w.t.Helper()
	simulator, err := sourcesim.New(plan)
	if err != nil {
		w.t.Fatal(err)
	}
	made := &watchedAdapter{Adapter: simulator}
	w.s.collector.adapters[sourcesim.Provider] = adapterEntry{adapter: made, version: sourcesim.Version}
	return made
}

func TestTheServerBuildsConnectorsSafely(t *testing.T) {
	w := newCollectWorld(t, nil)
	s := w.s
	real := connectors.Capability{Provider: "aws", Version: "v1", Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal,
		Condition: connectors.Condition{Contract: "direct", Region: "us-east", Source: "cur2"}, State: connectors.Verified,
		Evidence: connectors.Evidence{Level: connectors.LevelProduction, Reference: "diag-1", Verifier: "operator-1", ProductVersion: "v1", CheckedAt: collectStart.Add(-time.Hour), ValidUntil: collectStart.Add(collectDay)}}
	var refusal connectors.Refusal
	if _, err := s.connectors.Declare(real); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonVerificationDisabled {
		t.Errorf("a verified declaration on the server's registry: %v", err)
	}
	for _, stated := range sourcesim.Capabilities(collectStart, 90*collectDay) {
		if _, err := s.connectors.Declare(stated); err != nil {
			t.Errorf("the simulator's digest is not the registered one: %v", err)
		}
	}
	profiles, _ := s.connectors.Profiles()
	if len(profiles) != 10 {
		t.Errorf("the server passed extra profiles: %d", len(profiles))
	}
	for _, profile := range profiles {
		decided := profile.Revision != connectors.RevisionUndecided
		if decided != (profile.ID == connectors.SyntheticProfile || profile.ID == connectors.VCenterSyntheticProfile) || (profile.Mode == connectors.ModeProvider && !profile.AsOfPlanning) {
			t.Errorf("a profile the server should not have: %+v", profile)
		}
	}
	if len(s.collector.adapters) != 1 {
		t.Errorf("adapters %v", s.collector.adapters)
	}
	simulator, ok := s.collector.adapters[sourcesim.Provider].adapter.(*sourcesim.Simulator)
	if !ok || !simulator.Plan().Empty() {
		t.Errorf("the server's simulator has a fault plan: %v", ok)
	}
	if limits := s.collector.limits; limits != (collectorLimits{perMinute: 60, concurrency: 2, budget: 10000, maxWait: 900 * time.Second}) {
		t.Errorf("collector limits %+v", limits)
	}
	files, _ := filepath.Glob("*.go")
	main, _ := filepath.Glob("../cmd/hb-api/*.go")
	pattern := regexp.MustCompile(`AllowVerified\s*:\s*(\w+)`)
	for _, name := range append(files, main...) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range pattern.FindAllStringSubmatch(string(data), -1) {
			if found[1] != "false" {
				t.Errorf("%s sets AllowVerified to %s", name, found[1])
			}
		}
		if strings.Contains(string(data), "AllowVerified =") || strings.Contains(string(data), "sourcesim.New(") && name != "connectorsettings.go" {
			t.Errorf("%s changes AllowVerified or builds a simulator", name)
		}
	}
}

func TestConnectorSettings(t *testing.T) {
	for _, setting := range ConnectorSettingList() {
		for _, value := range []int{setting.Min - 1, setting.Max + 1} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), setting.Name) {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
	}
	access := DefaultAccessSettings()
	access.ConnectorSubjectKey = "scope"
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "connector_subject_key") {
		t.Errorf("an unknown subject key: %v", err)
	}
	w := newCollectWorld(t, func(a *AccessSettings) {
		a.ConnectorSubjectKey, a.ConnectorCallBudget, a.ConnectorConcurrency, a.ConnectorCallsPerMinute = ConnectorKeyConnection, 10, 64, 6000
		a.ConnectorEvidenceDays, a.ConnectorValidateAttempts = 1, 20
	})
	w.bind("w1", "conn-sim")
	about, err := w.s.connectors.SubjectOf(connectors.Spec{ID: "x", WorkspaceID: "w1", Connection: "conn-sim", Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal,
		ScopeID: sourcesim.Parent, PeriodStart: september, PeriodEnd: october, Version: sourcesim.Version, Revision: 1, Shape: connectors.Files})
	if err != nil || about.Connection != "conn-sim" {
		t.Errorf("the connection key: %+v %v", about, err)
	}
	if limits := w.s.collector.limits; limits != (collectorLimits{perMinute: 6000, concurrency: 64, budget: 10, maxWait: 900 * time.Second}) {
		t.Errorf("limits at their bounds %+v", limits)
	}
	if _, err := w.s.connectors.Declare(sourcesim.Capabilities(collectStart, 2*collectDay)[0]); !errors.Is(err, connectors.ErrRejected) {
		t.Errorf("evidence longer than one day of validity: %v", err)
	}
}

func TestACleanCollection(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	stored := 0
	for _, month := range []time.Time{september, october} {
		for _, operation := range []connectors.Operation{connectors.FetchCosts, connectors.FetchInvoices} {
			id := string(operation) + "-" + month.Format("2006-01")
			got, err := w.run(request(id, operation, month))
			if err != nil || got.State != connectors.Completed || len(got.Gaps) != 0 || got.Unstored != 0 {
				t.Fatalf("%s: %+v %v", id, got, err)
			}
			stored += got.Stored
		}
	}
	if stored != 17 {
		t.Errorf("envelopes stored %d", stored)
	}
	view := w.view("fetch_costs-2026-10")
	if view.Mode != connectors.ModeSynthetic || view.Totals.Units != 3 {
		t.Errorf("the October costs %+v", view)
	}
	effective, err := w.s.connectors.Effective(view.Subject)
	if err != nil || effective.Countable {
		t.Errorf("a synthetic collection counts: %+v %v", effective, err)
	}
	if calls := w.s.collector.spent(lineageOf(view.Subject)); calls != 4 {
		t.Errorf("calls in the October lineage %d", calls)
	}
	if w.slept() < 12*time.Second {
		t.Errorf("the calls were not spaced by the per-minute limit: %s", w.slept())
	}
	source := connectors.EnvelopeSource(sourcesim.Provider, sourcesim.Account)
	mine := sourceenvelope.Connection{ID: "conn-sim", Workspace: "w1", Source: source, Scopes: []string{sourcesim.Parent}}
	if got, err := w.s.envelopes.Get(mine, sourcesim.Parent, "row-2026-10-001"); err != nil || got.Envelope.Workspace != "w1" || got.Connection != "conn-sim" {
		t.Errorf("an envelope of the binding's tenant: %+v %v", got, err)
	}
	theirs := mine
	theirs.Workspace = "w2"
	if _, err := w.s.envelopes.Get(theirs, sourcesim.Parent, "row-2026-10-001"); !errors.Is(err, sourceenvelope.ErrNotFound) {
		t.Errorf("an envelope read from another workspace: %v", err)
	}
	again, err := w.run(request("again", connectors.FetchCosts, october))
	if err != nil || again.State != connectors.Completed || again.Duplicates != 7 || again.Stored != 0 {
		t.Errorf("a second collection of the same source: %+v %v", again, err)
	}
}

func TestCollectionRefusals(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	w.bind("w2", "conn-other")
	for name, c := range map[string]struct {
		change func(*collectRequest)
		reason string
	}{
		"an unbound connection":          {func(r *collectRequest) { r.Connection = "conn-9" }, collectUnbound},
		"another workspace":              {func(r *collectRequest) { r.Workspace = "w2" }, collectUnbound},
		"a connection of another tenant": {func(r *collectRequest) { r.Connection = "conn-other" }, collectUnbound},
		"an assistant":                   {func(r *collectRequest) { r.Actor.Kind = actorAssistant }, collectAssistant},
		"no actor":                       {func(r *collectRequest) { r.Actor = collectActor{} }, collectInvalid},
		"a kind with no capability":      {func(r *collectRequest) { r.Kind = connectors.ProForma }, collectNotPermit},
		"a period that is not a month":   {func(r *collectRequest) { r.PeriodEnd = r.PeriodStart }, collectInvalid},
	} {
		req := request("refused", connectors.FetchCosts, september)
		c.change(&req)
		var refusal collectRefusal
		if _, err := w.run(req); !errors.As(err, &refusal) || refusal.Reason != c.reason {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := w.s.connectors.Collection("w1", "refused"); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("a refused request left a collection: %v", err)
	}
	if _, err := w.s.connectors.RetireBinding("w1", "conn-sim"); err != nil {
		t.Fatal(err)
	}
	var refusal collectRefusal
	if _, err := w.run(request("retired", connectors.FetchCosts, september)); !errors.As(err, &refusal) || refusal.Reason != collectUnbound || !errors.Is(err, connectors.ErrRejected) {
		t.Errorf("a retired binding: %v", err)
	}
	expired := newCollectWorld(t, nil).ready()
	expired.pass(90 * collectDay)
	if _, err := expired.run(request("late", connectors.FetchCosts, september)); !errors.As(err, &refusal) || refusal.Reason != collectNotPermit {
		t.Errorf("an expired capability: %v", err)
	}
	undeclared := newCollectWorld(t, nil)
	undeclared.bind("w1", "conn-sim")
	if _, err := undeclared.run(request("none", connectors.FetchCosts, september)); !errors.As(err, &refusal) || refusal.Reason != collectNotPermit {
		t.Errorf("no capability: %v", err)
	}
	outside := newCollectWorld(t, nil).ready()
	req := request("member", connectors.FetchCosts, september)
	req.Scope = "synthetic-member-b"
	var fit connectors.Refusal
	if _, err := outside.run(req); !errors.As(err, &fit) || fit.Reason != connectors.ReasonOutsideRelationship {
		t.Errorf("a member outside its membership: %v", err)
	}
}

func TestTheCallBudgetOfALineage(t *testing.T) {
	w := newCollectWorld(t, func(a *AccessSettings) { a.ConnectorCallBudget = 10 }).ready()
	for _, id := range []string{"c1", "c2", "c3"} {
		if got, err := w.run(request(id, connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed || got.Calls != 3 {
			t.Fatalf("%s: %+v %v", id, got, err)
		}
	}
	got, err := w.run(request("c4", connectors.FetchCosts, september))
	if err != nil || got.State != connectors.Abandoned || w.view("c4").AbandonReason != connectors.LimitReached || got.Calls != 1 {
		t.Errorf("the run that spends the budget: %+v %v", got, err)
	}
	var refusal collectRefusal
	if _, err := w.run(request("c5", connectors.FetchCosts, september)); !errors.As(err, &refusal) || refusal.Reason != collectBudgetSpent {
		t.Errorf("a run after the budget is spent: %v", err)
	}
	if _, err := w.s.connectors.Collection("w1", "c5"); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("a refused run left a collection: %v", err)
	}
	about := w.view("c1").Subject
	if spent := w.s.collector.spent(lineageOf(about)); spent != 10 {
		t.Errorf("calls spent %d", spent)
	}
	if got, err := w.run(request("other", connectors.FetchCosts, october)); err != nil || got.State != connectors.Completed {
		t.Errorf("another lineage has its own budget: %+v %v", got, err)
	}
}

func TestThrottlesAndSourceFaults(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	throttled := w.adapter(sourcesim.FaultPlan{})
	throttled.before = func(n int) error {
		if n == 1 {
			return connectors.Throttle{Wait: 2 * time.Hour}
		}
		return nil
	}
	got, err := w.run(request("throttled", connectors.FetchCosts, september))
	view := w.view("throttled")
	if err != nil || got.State != connectors.Completed || view.Throttles != 1 || view.LastWait != 900*time.Second || got.Calls != 4 {
		t.Errorf("a throttle: %+v %v %+v", got, err, view)
	}
	for _, c := range []struct {
		name  string
		plan  sourcesim.FaultPlan
		op    connectors.Operation
		state connectors.State
	}{
		{"a withdrawn permission", sourcesim.FaultPlan{WithdrawAt: 2}, connectors.FetchCosts, connectors.Interrupted},
		{"a changed source", sourcesim.FaultPlan{ChangeAt: 2}, connectors.FetchCosts, connectors.Superseded},
		{"a missing part", sourcesim.FaultPlan{MissingPart: "cost-2"}, connectors.FetchCosts, connectors.Collecting},
		{"a corrupt part", sourcesim.FaultPlan{CorruptPart: "cost-1"}, connectors.FetchCosts, connectors.Collecting},
		{"a loop", sourcesim.FaultPlan{LoopPage: "page-2"}, connectors.FetchInvoices, connectors.Inconsistent},
		{"a repeated page", sourcesim.FaultPlan{RepeatedPage: "page-2"}, connectors.FetchInvoices, connectors.Inconsistent},
	} {
		x := newCollectWorld(t, nil).ready()
		x.adapter(c.plan)
		month := september
		if c.op == connectors.FetchInvoices {
			month = october
		}
		got, err := x.run(request("fault", c.op, month))
		if err != nil || got.State != c.state {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
	x := newCollectWorld(t, nil).ready()
	x.adapter(sourcesim.FaultPlan{WithdrawAt: 2})
	x.run(request("lost", connectors.FetchCosts, september))
	if view := x.view("lost"); view.LossReason != connectors.PermissionWithdrawn || view.Interruption != 1 {
		t.Errorf("the loss: %+v", view)
	}
}

func TestTheRunnerRechecksBeforeEachReport(t *testing.T) {
	for _, c := range []struct {
		name   string
		at     int
		change func(w *collectWorld)
		reason connectors.AbandonReason
	}{
		{"a binding retired before the first report", 1, func(w *collectWorld) { w.s.connectors.RetireBinding("w1", "conn-sim") }, connectors.BindingRetired},
		{"a binding retired before the last report", 2, func(w *collectWorld) { w.s.connectors.RetireBinding("w1", "conn-sim") }, connectors.BindingRetired},
		{"a capability renewed mid-run", 1, func(w *collectWorld) {
			for _, stated := range sourcesim.Capabilities(w.clock(), 30*collectDay) {
				w.s.connectors.Declare(stated)
			}
		}, connectors.CapabilityChanged},
		{"a capability that expired mid-run", 2, func(w *collectWorld) { w.pass(91 * collectDay) }, connectors.CapabilityChanged},
	} {
		w := newCollectWorld(t, nil).ready()
		watched := w.adapter(sourcesim.FaultPlan{})
		watched.before = func(n int) error {
			if n == c.at {
				c.change(w)
			}
			return nil
		}
		got, err := w.run(request("watched", connectors.FetchCosts, october))
		view := w.view("watched")
		if err != nil || got.State != connectors.Abandoned || view.AbandonReason != c.reason || watched.fetches != c.at {
			t.Errorf("%s: %+v %v %s after %d fetches", c.name, got, err, view.AbandonReason, watched.fetches)
		}
		if got.Stored != c.at-1 && c.at == 1 {
			t.Errorf("%s: envelopes were stored after the check failed: %d", c.name, got.Stored)
		}
	}
	w := newCollectWorld(t, nil).ready()
	paged := w.adapter(sourcesim.FaultPlan{})
	paged.before = func(n int) error {
		if n == 1 {
			w.s.connectors.RetireBinding("w1", "conn-sim")
		}
		return nil
	}
	got, _ := w.run(request("pages", connectors.FetchInvoices, october))
	if got.State != connectors.Abandoned || w.view("pages").AbandonReason != connectors.BindingRetired || got.Stored != 0 {
		t.Errorf("a page run with the binding retired: %+v", got)
	}
}

func TestTheConcurrencyLimit(t *testing.T) {
	w := newCollectWorld(t, func(a *AccessSettings) { a.ConnectorConcurrency, a.ConnectorCallsPerMinute = 2, 6000 }).ready()
	slow := w.adapter(sourcesim.FaultPlan{})
	slow.delay = 3 * time.Millisecond
	var group sync.WaitGroup
	results := make([]collectResult, 6)
	for index := range results {
		group.Add(1)
		go func() {
			defer group.Done()
			month := []time.Time{september, october}[index%2]
			results[index], _ = w.s.collector.run(context.Background(), request("parallel-"+string(rune('a'+index)), connectors.FetchCosts, month))
		}()
	}
	group.Wait()
	for index, got := range results {
		if got.State != connectors.Completed {
			t.Errorf("run %d: %+v", index, got)
		}
	}
	gate := w.s.collector.gate("w1", sourcesim.Provider)
	if slow.peak > 2 || gate.highest() > 2 || gate.highest() < 1 {
		t.Errorf("concurrent calls: adapter %d gate %d", slow.peak, gate.highest())
	}
}

func TestEnvelopesThatCannotBeStored(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	simulator, _ := sourcesim.New(sourcesim.FaultPlan{})
	at := connectors.Target{Workspace: "w1", Connection: "conn-sim", Provider: sourcesim.Provider, SourceAccount: sourcesim.Account, ScopeID: sourcesim.Parent,
		Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal, PeriodStart: september, PeriodEnd: october}
	batch, err := simulator.FetchCosts(context.Background(), connectors.Fetch{Target: at, Part: "cost-1"})
	if err != nil {
		t.Fatal(err)
	}
	sink := sourceenvelope.Connection{ID: "conn-sim", Workspace: "w1", Source: connectors.EnvelopeSource(sourcesim.Provider, sourcesim.Account), Scopes: []string{sourcesim.Parent}}
	changed := batch.Lines[0].Envelope
	changed.Amount = "99.99"
	restated := batch.Lines[1].Envelope
	restated.SourceRevision = "7"
	for _, given := range []sourceenvelope.Envelope{changed, restated} {
		if _, err := w.s.envelopes.Submit(sink, given); err != nil {
			t.Fatal(err)
		}
	}
	got, err := w.run(request("conflict", connectors.FetchCosts, september))
	if err != nil || got.State != connectors.Collecting || got.Unstored != 1 || got.Restated != 1 || len(got.Gaps) != 1 || got.Gaps[0].What != gapUnstored {
		t.Errorf("an envelope that conflicts: %+v %v", got, err)
	}
	if view := w.view("conflict"); view.State != connectors.Collecting {
		t.Errorf("a collection with an unstored envelope completed: %s", view.State)
	}
	clean := newCollectWorld(t, nil).ready()
	if _, err := clean.s.envelopes.Submit(sink, restated); err != nil {
		t.Fatal(err)
	}
	if got, err := clean.run(request("restated", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed || got.Restated != 1 || got.Unstored != 0 {
		t.Errorf("an envelope stored earlier under another stated revision: %+v %v", got, err)
	}
}

func TestBatchesThatDoNotMatchTheirPart(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	corrupt := w.adapter(sourcesim.FaultPlan{})
	corrupt.after = func(n int, batch *connectors.Batch) {
		if n == 1 {
			batch.Part.Checksum = strings.Repeat("e", 64)
		}
	}
	got, err := w.run(request("corrupt", connectors.FetchCosts, september))
	if err != nil || got.State != connectors.Collecting || got.Stored != 2 || got.Unstored != 0 || len(got.Gaps) != 1 || got.Gaps[0] != (connectors.Gap{What: connectors.GapMismatched, Part: "cost-1"}) {
		t.Errorf("a corrupt part with rows: %+v %v", got, err)
	}
	sink := sourceenvelope.Connection{ID: "conn-sim", Workspace: "w1", Source: connectors.EnvelopeSource(sourcesim.Provider, sourcesim.Account), Scopes: []string{sourcesim.Parent}}
	if _, err := w.s.envelopes.Get(sink, sourcesim.Parent, "row-2026-09-001"); !errors.Is(err, sourceenvelope.ErrNotFound) {
		t.Errorf("a row of the corrupt part was stored: %v", err)
	}
	w.adapter(sourcesim.FaultPlan{})
	fixed, err := w.run(request("fixed", connectors.FetchCosts, september))
	if err != nil || fixed.State != connectors.Completed || fixed.Stored != 3 || fixed.Duplicates != 2 || fixed.Unstored != 0 || fixed.Restated != 0 {
		t.Errorf("the correct part after the corrupt one: %+v %v", fixed, err)
	}
	for _, c := range []struct {
		name  string
		op    connectors.Operation
		month time.Time
		cut   func(batch *connectors.Batch)
		gap   connectors.Gap
	}{
		{"a part with a row fewer than stated", connectors.FetchCosts, september, func(b *connectors.Batch) { b.Lines = b.Lines[1:] }, connectors.Gap{What: connectors.GapMissing, Part: "cost-1"}},
		{"a part with a row more than stated", connectors.FetchCosts, september, func(b *connectors.Batch) { b.Lines = append(b.Lines, b.Lines[0]) }, connectors.Gap{What: connectors.GapMissing, Part: "cost-1"}},
		{"a page with a row fewer than stated", connectors.FetchInvoices, october, func(b *connectors.Batch) { b.Lines = b.Lines[1:] }, connectors.Gap{What: connectors.GapChain}},
	} {
		x := newCollectWorld(t, nil).ready()
		short := x.adapter(sourcesim.FaultPlan{})
		short.after = func(n int, batch *connectors.Batch) {
			if n == 1 {
				c.cut(batch)
			}
		}
		got, err := x.run(request("short", c.op, c.month))
		missing, _ := x.s.connectors.Complete("w1", "short")
		if err != nil || got.State != connectors.Collecting || got.Refused != 1 || got.Unstored != 0 || len(missing) == 0 || missing[0] != c.gap {
			t.Errorf("%s: %+v %v %+v", c.name, got, err, missing)
		}
		if c.op == connectors.FetchCosts && got.Stored != 2 || c.op == connectors.FetchInvoices && got.Stored != 0 {
			t.Errorf("%s: rows of the refused batch were stored: %d", c.name, got.Stored)
		}
	}
}
