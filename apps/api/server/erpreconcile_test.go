package server

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

type syntheticStatus struct {
	mu      sync.Mutex
	results map[string]ERPStatus
	errs    map[string]error
	calls   map[string]int
}

func newSyntheticStatus() *syntheticStatus {
	return &syntheticStatus{results: map[string]ERPStatus{}, errs: map[string]error{}, calls: map[string]int{}}
}

func (s *syntheticStatus) Status(workspace, connection, key string) (ERPStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls[workspace+"|"+connection+"|"+key]++
	if err := s.errs[key]; err != nil {
		return ERPStatus{}, err
	}
	return s.results[key], nil
}

func (s *syntheticStatus) Mode() string { return "synthetic_test" }

func (s *syntheticStatus) set(key string, revision int, state string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.errs, key)
	s.results[key] = ERPStatus{Revision: revision, State: state, External: "ERP-1"}
}

func (s *syntheticStatus) fail(key string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errs[key] = err
}

type reconcileWorld struct {
	inboxWorld
	source *syntheticStatus
}

func newReconcileWorld(t *testing.T) reconcileWorld {
	t.Helper()
	f := newInboxWorld(t)
	source := newSyntheticStatus()
	f.s.status = source
	return reconcileWorld{inboxWorld: f, source: source}
}

func (f reconcileWorld) connect(workspace, id string, caps ...string) {
	f.t.Helper()
	admin := erpledger.Actor{ID: "erp-admin", Kind: erpledger.KindHuman}
	c := hookConnectionOf(id)
	c.Capabilities = caps
	_, err := f.ledger.Connect(workspace, c, admin)
	f.must(err)
	for _, m := range []erpledger.Mapping{{Connection: id, Kind: "customer", Platform: "acme", External: "C-1"}, {Connection: id, Kind: "product", Platform: "compute", External: "P-1"},
		{Connection: id, Kind: "tax", Platform: "vat", External: "T-1"}} {
		_, err = f.ledger.Map(workspace, m, admin)
		f.must(err)
	}
	_, err = f.ledger.Survey(workspace, erpledger.Survey{Connection: id, Customer: "acme", Period: "2026-10", Outcome: erpledger.SurveyComplete, Evidence: "survey"}, admin)
	f.must(err)
}

func (f reconcileWorld) submit(workspace, connection, key string) {
	f.t.Helper()
	sub := erpledger.Submission{Key: key, Connection: connection, Purpose: erpledger.PurposeInvoice, Customer: "acme", Period: "2026-10", Path: erpledger.PathDirect,
		Lines: []erpledger.Line{{ID: "l1", Source: "src-" + key, Product: "compute", TaxCode: "vat", Quantity: "1", Net: "10", Tax: "0"}}}
	biller := erpledger.Actor{ID: "biller", Kind: erpledger.KindHuman}
	_, err := f.ledger.Prepare(workspace, sub, biller)
	f.must(err)
	_, err = f.ledger.Command(workspace, key, erpledger.CommandSubmit, biller)
	f.must(err)
}

func (f reconcileWorld) schedule() int {
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	return f.s.scheduleReconcile()
}

func (f reconcileWorld) job(workspace, id string) jobs.JobView {
	f.t.Helper()
	v, err := f.s.jobs.Job(workspace, id)
	f.must(err)
	return v
}

func (f reconcileWorld) slots() int {
	f.t.Helper()
	n, _, err := f.ledger.ObservationCount(SampleWorkspace)
	f.must(err)
	return n
}

func TestReconcileGroupsByConnectionWithARoundLimit(t *testing.T) {
	f := newReconcileWorld(t)
	f.s.cfg.Access.ERPReconcileBatch = 2
	statusCaps := []string{erpledger.CommandPrepare, erpledger.CommandMapping, erpledger.CommandSubmit, erpledger.CommandStatus}
	f.connect(SampleWorkspace, "erp-b", statusCaps...)
	f.connect(SampleWorkspace, "erp-blind", erpledger.CommandPrepare, erpledger.CommandMapping, erpledger.CommandSubmit)
	for _, key := range []string{"a1", "a2", "a3"} {
		f.submit(SampleWorkspace, hookConnection, key)
	}
	f.submit(SampleWorkspace, "erp-b", "b1")
	f.submit(SampleWorkspace, "erp-blind", "n1")
	f.submit(otherSpace, otherConnection, "o1")
	if made := f.schedule(); made != 0 {
		t.Fatalf("nothing is due yet, made %d", made)
	}
	f.advance(time.Hour)
	if made := f.schedule(); made != 3 {
		t.Fatalf("made %d, want one job per connection with get_status", made)
	}
	hook := f.job(SampleWorkspace, "erp-status-erp-hook-2")
	if hook.Type != reconcileKind || len(hook.Tasks) != 2 || hook.Tasks[0].Input != "a1" || hook.Tasks[1].Input != "a2" || !hook.Tasks[0].Repeatable {
		t.Errorf("hook job %+v", hook)
	}
	if b := f.job(SampleWorkspace, "erp-status-erp-b-2"); len(b.Tasks) != 1 || b.Tasks[0].Input != "b1" {
		t.Errorf("b job %+v", b)
	}
	if o := f.job(otherSpace, "erp-status-erp-other-2"); len(o.Tasks) != 1 || o.Tasks[0].Input != "o1" {
		t.Errorf("other workspace job %+v", o)
	}
	if _, err := f.s.jobs.Job(SampleWorkspace, "erp-status-erp-blind-2"); !errors.Is(err, jobs.ErrNotFound) {
		t.Errorf("a connection without get_status got a job: %v", err)
	}
	if made := f.schedule(); made != 0 {
		t.Errorf("a round already open made %d", made)
	}
	if v := f.s.reconcileStatus(); v.Open != 3 || v.Source != "synthetic_test" || v.Round != 3 {
		t.Errorf("status %+v", v)
	}
}

func TestReconcileKindLimits(t *testing.T) {
	k, ok := jobKindTable()[reconcileKind]
	want := jobs.KindLimits{PerType: 4, PerWorkspace: 2, Batch: 10, Workers: []string{reconcileWorker}, Repeatable: true, Cancellable: false}
	if !ok || k.limits.PerType != want.PerType || k.limits.PerWorkspace != want.PerWorkspace || k.limits.Batch != want.Batch || !same(k.limits.Workers, want.Workers) ||
		!k.limits.Repeatable || k.limits.Cancellable || !k.scheduled || k.action != gate.ReprocessEvents || k.startedBy != reconcileStarter {
		t.Fatalf("kind %+v", k)
	}
	f := newReconcileWorld(t)
	if _, err := f.s.jobs.Lease(reconcileWorker, []string{reconcileKind}, 11); !errors.Is(err, jobs.ErrLimit) {
		t.Errorf("a batch above 10: %v", err)
	}
	if _, err := f.s.jobs.Lease(cleanupWorker, []string{reconcileKind}, 1); !errors.Is(err, jobs.ErrRejected) {
		t.Errorf("another worker: %v", err)
	}
	if _, err := f.s.jobs.Lease(reconcileWorker, []string{cleanupKind}, 1); !errors.Is(err, jobs.ErrRejected) {
		t.Errorf("the status worker on cleanup: %v", err)
	}
	for _, key := range []string{"k1", "k2", "k3"} {
		f.submit(SampleWorkspace, hookConnection, key)
	}
	f.advance(time.Hour)
	f.schedule()
	leases, err := f.s.jobs.Lease(reconcileWorker, []string{reconcileKind}, 10)
	if err != nil || len(leases) != 2 {
		t.Errorf("per workspace limit 2: %d %v", len(leases), err)
	}
}

func TestReconcileEqualPollMovesNextWithoutASlot(t *testing.T) {
	f := newReconcileWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.accepted(t, "a webhook", status("e1", "1", erpledger.StateDraft), "applied")
	staged, used, observed := f.staged(SampleWorkspace), f.slots(), f.counting.total()
	before := f.submission()
	f.source.set(hookKey, 1, erpledger.StateDraft)
	for round := 1; round <= 3; round++ {
		f.advance(time.Hour)
		f.s.reconcileRound()
		v := f.submission()
		now := f.s.clock()
		if !v.Watch.Last.Equal(now) || !v.Watch.Next.Equal(now.Add(time.Hour)) || v.Watch.Retries != 0 || v.Watch.Revision != 1 || v.State != erpledger.StateDraft {
			t.Fatalf("round %d watch %+v", round, v.Watch)
		}
	}
	if f.staged(SampleWorkspace) != staged || f.slots() != used || f.counting.total() != observed {
		t.Errorf("an equal poll staged, used a slot or observed: %d %d %d", f.staged(SampleWorkspace), f.slots(), f.counting.total())
	}
	after := f.submission()
	if after.Digest != before.Digest || after.Total != before.Total || len(after.Commands) != len(before.Commands) || after.Author != before.Author {
		t.Errorf("reconciliation changed the submission %+v", after)
	}
	if j := f.job(SampleWorkspace, "erp-status-erp-hook-3"); j.State != jobs.Succeeded {
		t.Errorf("job %+v", j)
	}
}

func TestReconcileStagesOnlyOnAChange(t *testing.T) {
	f := newReconcileWorld(t)
	steps := []struct {
		name     string
		revision int
		state    string
		staged   int
		wantRev  int
		diverged bool
	}{
		{"applied", 1, erpledger.StateDraft, 1, 1, false},
		{"equal", 1, erpledger.StateDraft, 1, 1, false},
		{"posted", 2, erpledger.StatePosted, 2, 2, false},
		{"behind", 1, erpledger.StateDraft, 2, 2, false},
		{"equal other state", 2, erpledger.StateRejected, 2, 2, false},
		{"diverged", 3, erpledger.StateRejected, 3, 3, true},
		{"equal after divergence", 3, erpledger.StateRejected, 3, 3, true},
	}
	for _, st := range steps {
		f.advance(25 * time.Hour)
		f.source.set(hookKey, st.revision, st.state)
		f.s.reconcileRound()
		v := f.submission()
		if n := f.staged(SampleWorkspace); n != st.staged || v.Revision != st.wantRev || v.Diverged != st.diverged {
			t.Errorf("%s: staged %d revision %d diverged %v", st.name, n, v.Revision, v.Diverged)
		}
	}
	if v := f.s.reconcileStatus(); v.Conflicts != 1 || v.Behind != 1 {
		t.Errorf("conflicts %+v", v)
	}
	if n := f.counting.total(); n != 3 {
		t.Errorf("observed %d times, want once per new revision", n)
	}
}

func TestReconcileErrorsBackOff(t *testing.T) {
	f := newReconcileWorld(t)
	f.source.fail(hookKey, ErrStatusTimeout)
	f.advance(time.Hour)
	f.s.reconcileRound()
	v := f.submission()
	now := f.s.clock()
	if v.Watch.Retries != 1 || !v.Watch.Next.Equal(now.Add(time.Hour)) || v.State != erpledger.StateUnknown {
		t.Fatalf("one timeout %+v %s", v.Watch, v.State)
	}
	j := f.job(SampleWorkspace, "erp-status-erp-hook-1")
	if j.State != jobs.Failed || j.Counts[jobs.TaskFailed] != 1 || j.Tasks[0].Code != reconcileTimeout {
		t.Errorf("timeout job %+v", j)
	}
	f.source.fail(hookKey, errors.New("dependency_unavailable"))
	for n, wait := range []time.Duration{2 * time.Hour, 4 * time.Hour, 8 * time.Hour, 16 * time.Hour, 24 * time.Hour, 24 * time.Hour} {
		f.advance(f.submission().Watch.Next.Sub(f.s.clock()))
		f.s.reconcileRound()
		v := f.submission()
		if v.Watch.Retries != n+2 || !v.Watch.Next.Equal(f.s.clock().Add(wait)) {
			t.Fatalf("error %d: %+v", n+2, v.Watch)
		}
	}
	f.source.set(hookKey, 1, erpledger.StateDraft)
	f.advance(24 * time.Hour)
	f.s.reconcileRound()
	if v := f.submission(); v.Watch.Retries != 0 || v.State != erpledger.StateDraft {
		t.Errorf("a successful poll resets %+v", v.Watch)
	}
}

func TestReconcileWithoutAStatusSource(t *testing.T) {
	f := newInboxWorld(t)
	f.advance(time.Hour)
	f.s.domain.Lock()
	made := f.s.scheduleReconcile()
	f.s.domain.Unlock()
	if made != 0 || f.s.drainReconcile() != 0 || f.s.reconcileStatus().Source != statusSourceNone {
		t.Errorf("no source: made %d status %+v", made, f.s.reconcileStatus())
	}
	g := setup(t, SeedSample).ready()
	if g.s.status != nil || g.s.reconcileStatus().Source != statusSourceNone {
		t.Error("the server connected a status source")
	}
	conn, err := g.s.erpLedger().ConnectionOf(g.s.Workspace(), syntheticDocumentConnection)
	g.must(err)
	if hasStatus(conn) {
		t.Error("the sample connection has get_status")
	}
}

func TestReconcileRecheckRefusesAMovedConnection(t *testing.T) {
	f := newReconcileWorld(t)
	f.advance(time.Hour)
	f.schedule()
	f.s.domain.Lock()
	leases, err := f.s.jobs.Lease(reconcileWorker, []string{reconcileKind}, 1)
	f.s.domain.Unlock()
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease %v %v", leases, err)
	}
	lease := leases[0]
	lease.Input = "missing-key"
	f.s.reconcileTask(lease)
	if j := f.job(SampleWorkspace, lease.JobID); j.Tasks[0].Code != reconcileMissing {
		t.Errorf("a missing submission %+v", j.Tasks[0])
	}
}

func TestReconcileObservationRetention(t *testing.T) {
	f := newReconcileWorld(t)
	f.source.set(hookKey, 1, erpledger.StateDraft)
	f.advance(time.Hour)
	f.s.reconcileRound()
	if f.slots() != 1 {
		t.Fatalf("slots %d", f.slots())
	}
	f.advance(89 * 24 * time.Hour)
	f.s.sweepObservations()
	if f.slots() != 1 {
		t.Errorf("evicted before 90 days")
	}
	f.advance(24*time.Hour + time.Second)
	f.s.sweepObservations()
	if f.slots() != 0 {
		t.Errorf("kept after 90 days")
	}
}

func TestReconcileSettings(t *testing.T) {
	d := DefaultAccessSettings()
	if d.ERPObservationDays != 90 || d.ERPObservations != 100000 || d.ERPReconcileSeconds != 60 || d.ERPReconcileBatch != 50 || d.jobLimits().Tasks < 50 {
		t.Errorf("defaults %+v", d)
	}
	for name, change := range map[string]func(*AccessSettings){
		"erp_observation_retention_days": func(s *AccessSettings) { s.ERPObservationDays = 3651 },
		"erp_observations":               func(s *AccessSettings) { s.ERPObservations = 99 },
		"erp_reconcile_round_seconds":    func(s *AccessSettings) { s.ERPReconcileSeconds = 9 },
		"erp_reconcile_batch":            func(s *AccessSettings) { s.ERPReconcileBatch = 1001 },
	} {
		set := DefaultAccessSettings()
		change(&set)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: set}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReconcileUnderConcurrentWebhooks(t *testing.T) {
	f := newReconcileWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.source.set(hookKey, 2, erpledger.StatePosted)
	f.advance(time.Hour)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		f.s.reconcileRound()
	}()
	go func() {
		defer wg.Done()
		_, _ = f.receive(SampleWorkspace, hookConnection, status("e2", "2", erpledger.StatePosted))
	}()
	wg.Wait()
	v := f.submission()
	if v.State != erpledger.StatePosted || v.Revision != 2 || v.Diverged {
		t.Errorf("after a poll and a webhook of the same revision %+v", v)
	}
	if n := f.staged(SampleWorkspace); n != 1 {
		t.Errorf("staged %d, want the change once", n)
	}
}

func TestReconcileBehindIsNotAnError(t *testing.T) {
	f := newReconcileWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.accepted(t, "a newer webhook", status("e1", "2", erpledger.StateDraft), "applied")
	f.source.set(hookKey, 1, erpledger.StateDraft)
	for round := 1; round <= 3; round++ {
		f.advance(time.Hour)
		f.s.reconcileRound()
		v, now := f.submission(), f.s.clock()
		if v.Watch.Retries != 0 || !v.Watch.Next.Equal(now.Add(time.Hour)) || !v.Watch.Last.Equal(now) || v.Revision != 2 || v.State != erpledger.StateDraft {
			t.Fatalf("round %d behind %+v", round, v.Watch)
		}
		if j := f.job(SampleWorkspace, "erp-status-erp-hook-"+string(rune('0'+round))); j.State != jobs.Succeeded {
			t.Errorf("round %d job %+v", round, j)
		}
	}
	if v := f.s.reconcileStatus(); v.Behind != 3 || v.Conflicts != 0 {
		t.Errorf("status %+v", v)
	}
}
