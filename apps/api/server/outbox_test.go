package server

import (
	"errors"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

var (
	outboxAnn         = events.Actor{ID: "ann", Kind: events.KindHuman}
	outboxBob         = events.Actor{ID: "bob", Kind: events.KindHuman}
	outboxReaderActor = events.Actor{ID: "outbox-test", Kind: events.KindSystem}
)

type stagingProbe struct {
	s       *Server
	applied *int
	kind    string
}

func (p *stagingProbe) Resolve(string, string) (commands.Target, commands.Resolution) {
	return commands.Target{Revision: p.s.Revision()}, commands.Found
}

func (p *stagingProbe) Apply(c commands.Context) (commands.Outcome, error) {
	e := events.Event{ID: "probe-" + c.Key, Source: sampleSource, Type: p.kind, SchemaVersion: schemaVersion, Subject: "probe", Data: map[string]string{"invoice_id": "inv-" + c.Key}}
	err := p.s.withEvents(c.Workspace, []events.Event{e}, func() error {
		*p.applied++
		return nil
	})
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: p.s.Next(), BusinessState: "done", Fields: map[string]string{"value": "x"}}, nil
}

func outboxMutation(key, expected string) string {
	return `{"request_id":"req-` + key + `","target_id":"t1","idempotency_key":"` + key + `","expected_revision":"` + expected + `","body":{"note":"hi"}}`
}

func TestOutboxRefusesTheCommandBeforeItIsApplied(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.cfg.Access.OutboxStagedMax = 2
	applied, inactive := 0, 0
	f.register("stage_probe", &stagingProbe{s: f.s, applied: &applied, kind: typeInvoice}, true)
	f.register("stage_inactive", &stagingProbe{s: f.s, applied: &inactive, kind: "erp.unknown"}, true)
	f.grant(SampleAdmin)
	cookie, csrf := f.login()
	for n, want := range []string{"r2", "r3"} {
		if got := f.call("stage_probe", outboxMutation("k"+strconv.Itoa(n), want), cookie, csrf); got.status != 200 {
			t.Fatalf("stage %d: %d %s", n, got.status, got.raw)
		}
	}
	f.code(t, "a full stage", f.call("stage_probe", outboxMutation("k9", "r4"), cookie, csrf), 503, string(commands.DependencyUnavailable))
	f.code(t, "an inactive type", f.call("stage_inactive", outboxMutation("k8", "r4"), cookie, csrf), 422, string(commands.PrerequisiteFailed))
	if applied != 2 || inactive != 0 || f.s.Revision() != "r4" {
		t.Fatalf("applied %d inactive %d revision %s", applied, inactive, f.s.Revision())
	}
	if st := f.s.outboxStatus(f.s.bootWorkspace); st.Staged != 2 {
		t.Fatalf("staged %+v", st)
	}
	f.s.relayRound()
	if st := f.s.outboxStatus(f.s.bootWorkspace); st.Staged != 0 || st.Published != 2 || st.Attention {
		t.Fatalf("after the relay %+v", st)
	}
	if got := f.call("stage_probe", outboxMutation("k7", "r4"), cookie, csrf); got.status != 200 || applied != 3 {
		t.Fatalf("a freed slot: %d %s", got.status, got.raw)
	}
}

func mustPanic(t *testing.T, name string, call func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Errorf("%s did not panic", name)
		}
	}()
	call()
}

func TestOutboxStagingRequiresTheWriteLock(t *testing.T) {
	f := setup(t, SeedSample).ready()
	e := events.Event{ID: "e1", Source: sampleSource, Type: typeInvoice, SchemaVersion: schemaVersion, Data: map[string]string{"invoice_id": "i1"}}
	mustPanic(t, "staging without a lock", func() { f.s.stageEvent(f.s.bootWorkspace, e) })
	mustPanic(t, "checking room without a lock", func() { _ = f.s.stageRoom(f.s.bootWorkspace, []events.Event{e}) })
	mustPanic(t, "relaying without a lock", f.s.relayOutbox)
	mustPanic(t, "staging under a read lock", func() {
		f.s.domain.RLock()
		defer f.s.domain.RUnlock()
		f.s.stageEvent(f.s.bootWorkspace, e)
	})
	f.s.domain.Lock()
	f.s.stageEvent(f.s.bootWorkspace, e)
	f.s.domain.Unlock()
	if st := f.s.outboxStatus(f.s.bootWorkspace); st.Staged != 1 {
		t.Fatalf("staged under the write lock %+v", st)
	}
}

type laneWorld struct {
	world
}

func newLaneWorld(t *testing.T, capacity, ring int) laneWorld {
	t.Helper()
	f := setup(t, SeedSample).ready()
	var err error
	f.s.events, err = events.NewRegistry(events.Limits{Workspaces: 4, Types: 4, Events: capacity, Retention: time.Hour, Page: 1000, Sources: 1, Seen: 1,
		InboxRetention: time.Hour, Revisions: 1, Reservation: time.Minute}, f.s.clock)
	if err != nil {
		t.Fatal(err)
	}
	f.s.jobs, err = jobs.NewRegistry(jobs.Limits{Jobs: 1000, Tasks: 10, Attempts: 10, Changes: ring, UnknownDisplay: jobs.UnknownAlways,
		Kinds: map[string]jobs.KindLimits{cleanupKind: {PerType: 10, PerWorkspace: 10, Batch: 10, Workers: []string{cleanupWorker}, Repeatable: true}}}, f.s.clock)
	if err != nil {
		t.Fatal(err)
	}
	return laneWorld{f}
}

func (f laneWorld) activate(workspace, name string, fields ...string) {
	f.t.Helper()
	if _, err := f.s.events.ProposeType(workspace, events.Type{Name: name, SchemaVersion: schemaVersion, Fields: fields}, outboxAnn); err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.s.events.ApproveType(workspace, name, schemaVersion, outboxBob); err != nil {
		f.t.Fatal(err)
	}
}

func (f laneWorld) job(workspace, id string) {
	f.t.Helper()
	if _, err := f.s.jobs.Create(workspace, id, cleanupKind, f.s.cfg.Access.jobPolicy(), []jobs.TaskSpec{{ID: "t1", Input: "x"}}); err != nil {
		f.t.Fatal(err)
	}
}

func (f laneWorld) fill(workspace string, n int) {
	f.t.Helper()
	f.activate(workspace, "fill.event", "fill_id")
	for index := 0; index < n; index++ {
		e := events.Event{ID: "fill-" + strconv.Itoa(index), Source: "urn:fill", Type: "fill.event", SchemaVersion: schemaVersion, Data: map[string]string{"fill_id": "f"}}
		if _, err := f.s.events.Publish(workspace, e, outboxReaderActor); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f laneWorld) ids(workspace, kind string) []string {
	f.t.Helper()
	floor, _, err := f.s.events.Bounds(workspace, outboxReaderActor)
	if err != nil {
		f.t.Fatal(err)
	}
	page, err := f.s.events.Read(workspace, floor, 1000, outboxReaderActor)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, e := range page.Events {
		if kind == "" || e.Event.Type == kind {
			out = append(out, e.Event.ID)
		}
	}
	return out
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func TestJobLaneSkipsAnInactiveWorkspace(t *testing.T) {
	f := newLaneWorld(t, 100, 1000)
	f.activate("wb", typeJobState, "job_id", "state", "reason")
	f.activate("wa", "other.event", "other_id")
	f.job("wa", "ja1")
	f.job("wb", "jb1")
	f.job("wa", "ja2")
	f.job("wb", "jb2")
	f.s.relayRound()
	if got := f.ids("wb", ""); !same(got, []string{"jb1:1", "jb2:1"}) {
		t.Errorf("workspace B %v", got)
	}
	if got := f.ids("wa", ""); len(got) != 0 {
		t.Errorf("workspace A %v", got)
	}
	lane := f.s.jobLane()
	if lane.Cursor != 4 || lane.Skipped != 2 || lane.Attention || f.s.outbox.spaces["wa"] != nil {
		t.Errorf("lane %+v", lane)
	}
	if a, b := f.s.outboxStatus("wa"), f.s.outboxStatus("wb"); a.Skipped != 2 || b.Skipped != 0 {
		t.Errorf("skipped per workspace %+v %+v", a, b)
	}
	page, _ := f.s.events.Read("wb", 0, 10, outboxReaderActor)
	if e := page.Events[0].Event; e.Source != jobEventSource || e.Subject != "jb1" || e.ObjectRevision != "1" || e.Data["job_id"] != "jb1" || e.Data["state"] != string(jobs.Queued) {
		t.Errorf("the job event %+v", e)
	}
}

func TestJobLaneFullWorkspaceDrainsInOrder(t *testing.T) {
	f := newLaneWorld(t, 10, 1000)
	for _, ws := range []string{"wa", "wb"} {
		f.activate(ws, typeJobState, "job_id", "state", "reason")
	}
	f.fill("wa", 10)
	f.job("wa", "ja1")
	f.job("wb", "jb1")
	f.job("wa", "ja2")
	leases, err := f.s.jobs.Lease(cleanupWorker, []string{cleanupKind}, 10)
	if err != nil || len(leases) != 3 {
		t.Fatalf("leases %v %v", leases, err)
	}
	for _, lease := range leases {
		if lease.WorkspaceID == "wa" {
			if _, err := f.s.jobs.Complete(lease.Ref(), "done"); err != nil {
				t.Fatal(err)
			}
		}
	}
	f.s.relayRound()
	if got := f.ids("wb", typeJobState); !same(got, []string{"jb1:1", "jb1:2"}) {
		t.Errorf("workspace B while A is full %v", got)
	}
	a := f.s.outboxStatus("wa")
	if a.LaneRetry != 6 || !a.Attention || len(a.LaneGaps) != 0 || f.s.outboxStatus("wb").Attention {
		t.Fatalf("workspace A full %+v, B %+v", a, f.s.outboxStatus("wb"))
	}
	f.job("wa", "ja3")
	f.s.relayRound()
	if a := f.s.outboxStatus("wa"); a.LaneRetry != 7 {
		t.Fatalf("a new change behind the retry set %+v", a)
	}
	want := []string{}
	changes, _, _ := f.s.jobs.Changes(0, 100)
	for _, c := range changes {
		if c.Workspace == "wa" {
			want = append(want, c.Job+":"+strconv.FormatUint(c.Revision, 10))
		}
	}
	if len(want) != 7 {
		t.Fatalf("changes in A %v", want)
	}
	f.advance(2 * time.Hour)
	f.s.relayRound()
	if got := f.ids("wa", typeJobState); !same(got, want) {
		t.Errorf("workspace A drained %v want %v", got, want)
	}
	if a := f.s.outboxStatus("wa"); a.LaneRetry != 0 || a.LaneSent != 7 || a.Attention {
		t.Errorf("workspace A after draining %+v", a)
	}
}

func TestJobLaneRetryOverflowGapsOnlyThatWorkspace(t *testing.T) {
	f := newLaneWorld(t, 3, 1000)
	f.s.cfg.Access.JobLaneRetryMax = 2
	for _, ws := range []string{"wa", "wb"} {
		f.activate(ws, typeJobState, "job_id", "state", "reason")
	}
	f.fill("wa", 3)
	f.job("wa", "ja1")
	f.job("wa", "ja2")
	f.job("wa", "ja3")
	f.job("wa", "ja4")
	f.job("wb", "jb1")
	f.job("wa", "ja5")
	f.s.relayRound()
	a, b := f.s.outboxStatus("wa"), f.s.outboxStatus("wb")
	if a.LaneRetry != 2 || len(a.LaneGaps) != 1 || a.LaneGaps[0] != (laneGap{From: 3, To: 6}) || !a.Attention {
		t.Errorf("workspace A %+v", a)
	}
	if len(b.LaneGaps) != 0 || b.Attention || b.LaneSent != 1 || f.s.jobLane().Attention {
		t.Errorf("workspace B %+v lane %+v", b, f.s.jobLane())
	}
	f.advance(2 * time.Hour)
	f.s.relayRound()
	f.job("wa", "ja6")
	f.s.relayRound()
	f.job("wa", "ja7")
	f.s.relayRound()
	if got := f.ids("wa", typeJobState); !same(got, []string{"ja1:1", "ja2:1", "ja6:1"}) {
		t.Errorf("after the gap %v", got)
	}
	if a := f.s.outboxStatus("wa"); a.LaneRetry != 1 || len(a.LaneGaps) != 1 {
		t.Errorf("workspace A after the gap %+v", a)
	}
}

func TestJobLaneExpiredCursorRecordsAGap(t *testing.T) {
	f := newLaneWorld(t, 100, 2)
	f.activate("wb", typeJobState, "job_id", "state", "reason")
	for _, id := range []string{"j1", "j2", "j3", "j4"} {
		f.job("wb", id)
	}
	f.s.relayRound()
	lane := f.s.jobLane()
	if lane.Cursor != 4 || len(lane.Gaps) != 1 || lane.Gaps[0] != (laneGap{From: 1, To: 2}) || !lane.Attention {
		t.Errorf("lane %+v", lane)
	}
	if got := f.ids("wb", ""); !same(got, []string{"j3:1", "j4:1"}) {
		t.Errorf("published after the gap %v", got)
	}
}

func stageOne(s *Server, workspace string, e events.Event) error {
	s.domain.Lock()
	defer s.domain.Unlock()
	return s.withEvents(workspace, []events.Event{e}, func() error { return nil })
}

func subjectEvent(id, subject, revision string) events.Event {
	return events.Event{ID: id, Source: sampleSource, Type: typeInvoice, SchemaVersion: schemaVersion, Subject: subject, ObjectRevision: revision,
		Data: map[string]string{"invoice_id": id}}
}

func TestOutboxRefusedEntryIsDroppedAndFreesItsSubject(t *testing.T) {
	f := newLaneWorld(t, 100, 1000)
	f.activate("wa", typeInvoice, "invoice_id")
	clash := subjectEvent("a1", "inv-a", "1")
	clash.Data["invoice_id"] = "other"
	if _, err := f.s.events.Publish("wa", clash, outboxReaderActor); err != nil {
		t.Fatal(err)
	}
	for _, e := range []events.Event{subjectEvent("a1", "inv-a", "1"), subjectEvent("a2", "inv-a", "2"), subjectEvent("b1", "inv-b", "1"), subjectEvent("c1", "inv-c", "1")} {
		if err := stageOne(f.s, "wa", e); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	f.s.fault = func(step string) bool {
		if step != "outbox-publish" {
			return false
		}
		calls++
		return calls == 2
	}
	f.s.relayRound()
	st := f.s.outboxStatus("wa")
	if st.Dropped != 1 || st.Staged != 0 || st.Retrying != 1 || st.Published != 2 || !st.Attention {
		t.Fatalf("after one round %+v", st)
	}
	if got := f.ids("wa", ""); !same(got, []string{"a1", "b1", "c1"}) {
		t.Errorf("published %v", got)
	}
	f.advance(time.Second)
	f.s.relayRound()
	if got := f.ids("wa", ""); !same(got, []string{"a1", "b1", "c1", "a2"}) {
		t.Errorf("the subject after the dropped entry %v", got)
	}
	f.s.domain.Lock()
	sp := f.s.outbox.spaces["wa"]
	dropped, left := sp.dropped, len(sp.entries)
	f.s.domain.Unlock()
	if left != 0 || len(dropped) != 1 || dropped[0].reason != reasonConflict || dropped[0].event.ID != "a1" || dropped[0].state != entryDropped {
		t.Errorf("the dropped entry %+v, %d left", dropped, left)
	}
}

func TestOutboxHeldEntriesDoNotExhaustTheStage(t *testing.T) {
	f := newLaneWorld(t, 100, 1000)
	f.s.cfg.Access.OutboxStagedMax = 3
	f.activate("wa", typeInvoice, "invoice_id")
	for _, id := range []string{"a1", "a2"} {
		clash := subjectEvent(id, "inv-a", "1")
		clash.Data["invoice_id"] = "other"
		if _, err := f.s.events.Publish("wa", clash, outboxReaderActor); err != nil {
			t.Fatal(err)
		}
	}
	refused := subjectEvent("a3", "inv-a", "3")
	refused.Data["undeclared"] = "x"
	for round := 0; round < 4; round++ {
		staged := []events.Event{subjectEvent("a1", "inv-a", "1"), subjectEvent("a2", "inv-a", "2"), refused}
		if round > 0 {
			n := strconv.Itoa(round)
			staged = []events.Event{subjectEvent("n"+n+"a", "inv-a", n+"0"), subjectEvent("n"+n+"b", "inv-a", n+"1"), subjectEvent("n"+n+"c", "inv-a", n+"2")}
		}
		for _, e := range staged {
			if err := stageOne(f.s, "wa", e); err != nil {
				t.Fatalf("round %d %s: %v", round, e.ID, err)
			}
		}
		f.s.relayRound()
	}
	st := f.s.outboxStatus("wa")
	if st.Dropped != 3 || st.Staged != 0 || st.Retrying != 0 || st.Published != 9 || !st.Attention {
		t.Errorf("status %+v", st)
	}
}

func TestOutboxCapacityRetriesWithBackoff(t *testing.T) {
	f := newLaneWorld(t, 3, 1000)
	f.activate("wa", typeInvoice, "invoice_id")
	f.activate("wb", typeInvoice, "invoice_id")
	f.fill("wa", 3)
	for _, e := range []events.Event{subjectEvent("a1", "inv-a", "1"), subjectEvent("a2", "inv-b", "1")} {
		if err := stageOne(f.s, "wa", e); err != nil {
			t.Fatal(err)
		}
	}
	if err := stageOne(f.s, "wb", subjectEvent("b1", "inv-a", "1")); err != nil {
		t.Fatal(err)
	}
	f.s.relayRound()
	if st := f.s.outboxStatus("wa"); st.Retrying != 2 || !st.Attention {
		t.Errorf("workspace A full %+v", st)
	}
	if got := f.ids("wb", ""); !same(got, []string{"b1"}) {
		t.Errorf("workspace B while A is full %v", got)
	}
	f.s.domain.Lock()
	e := f.s.outbox.spaces["wa"].entries[0]
	f.s.domain.Unlock()
	if e.reason != reasonCapacity || e.attempts != 1 {
		t.Errorf("the capacity entry %+v", e)
	}
	for n, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 10 * time.Second, 10 * time.Second} {
		if got := f.s.relayBackoff(n + 1); got != want {
			t.Errorf("backoff %d: %v", n+1, got)
		}
	}
	f.advance(2 * time.Hour)
	f.s.relayRound()
	if got := f.ids("wa", typeInvoice); !same(got, []string{"a1", "a2"}) {
		t.Errorf("after space frees %v", got)
	}
}

func TestOutboxRevokedTypeIsDroppedWithAttention(t *testing.T) {
	f := newLaneWorld(t, 100, 1000)
	f.s.cfg.Access.OutboxStagedMax = 1
	f.activate("wa", typeInvoice, "invoice_id")
	f.activate("wa", typePayment, "payment_id")
	if err := stageOne(f.s, "wa", subjectEvent("a1", "inv-a", "1")); err != nil {
		t.Fatal(err)
	}
	payment := events.Event{ID: "p1", Source: sampleSource, Type: typePayment, SchemaVersion: schemaVersion, Data: map[string]string{"payment_id": "p1"}}
	var failure *commands.Failure
	if err := stageOne(f.s, "wa", payment); !errors.As(err, &failure) || failure.Code != commands.DependencyUnavailable {
		t.Fatalf("a full stage %v", err)
	}
	if _, err := f.s.events.RevokeType("wa", typeInvoice, schemaVersion, outboxAnn); err != nil {
		t.Fatal(err)
	}
	if err := stageOne(f.s, "wa", subjectEvent("a2", "inv-a", "2")); !errors.As(err, &failure) || failure.Code != commands.PrerequisiteFailed {
		t.Errorf("staging a revoked type %v", err)
	}
	f.s.relayRound()
	st := f.s.outboxStatus("wa")
	if st.Dropped != 1 || st.Staged != 0 || !st.Attention {
		t.Fatalf("dropped %+v", st)
	}
	f.s.domain.Lock()
	gone := f.s.outbox.spaces["wa"].dropped[0]
	f.s.domain.Unlock()
	if gone.state != entryDropped || gone.reason != reasonRevoked || gone.event.ID != "a1" {
		t.Errorf("the dropped record %+v", gone)
	}
	if err := stageOne(f.s, "wa", payment); err != nil {
		t.Errorf("the freed slot %v", err)
	}
}

func TestOutboxChangeAndEventUnderRandomFaults(t *testing.T) {
	for seed := int64(1); seed <= 20; seed++ {
		f := newLaneWorld(t, 1000, 1000)
		f.s.cfg.Access.OutboxStagedMax = 10
		f.activate("wa", typeInvoice, "invoice_id")
		random := rand.New(rand.NewSource(seed))
		f.s.fault = func(step string) bool { return step == "outbox-publish" && random.Intn(3) == 0 }
		applied := map[string]bool{}
		for step := 0; step < 200; step++ {
			id := "e" + strconv.Itoa(step)
			switch random.Intn(4) {
			case 0:
				f.s.relayRound()
			case 1:
				f.advance(time.Duration(random.Intn(5)) * time.Second)
			default:
				fail := random.Intn(5) == 0
				f.s.domain.Lock()
				err := f.s.withEvents("wa", []events.Event{subjectEvent(id, "inv-"+strconv.Itoa(random.Intn(3)), strconv.Itoa(step))}, func() error {
					if fail {
						return errors.New("the change failed")
					}
					applied[id] = true
					return nil
				})
				f.s.domain.Unlock()
				if err == nil != applied[id] {
					t.Fatalf("seed %d step %d: error %v applied %t", seed, step, err, applied[id])
				}
			}
		}
		f.s.fault = nil
		for round := 0; round < 20; round++ {
			f.advance(time.Minute)
			f.s.relayRound()
		}
		page, err := f.s.events.Read("wa", 0, 1000, outboxReaderActor)
		if err != nil || len(page.Events) != len(applied) {
			t.Fatalf("seed %d: published %d applied %d %v", seed, len(page.Events), len(applied), err)
		}
		last := map[string]int{}
		for _, e := range page.Events {
			revision, _ := strconv.Atoi(e.Event.ObjectRevision)
			if !applied[e.Event.ID] || revision <= last[e.Event.Subject] && last[e.Event.Subject] != 0 {
				t.Fatalf("seed %d: %s out of order or without its change", seed, e.Event.ID)
			}
			last[e.Event.Subject] = revision
		}
	}
}

func TestOutboxConcurrentCommandsAndRelay(t *testing.T) {
	f := newLaneWorld(t, 10000, 100000)
	f.activate("wa", typeInvoice, "invoice_id")
	f.activate("wa", typeJobState, "job_id", "state", "reason")
	var wg sync.WaitGroup
	var mu sync.Mutex
	applied := 0
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 50; n++ {
				id := "g" + strconv.Itoa(g) + "-" + strconv.Itoa(n)
				f.s.domain.Lock()
				err := f.s.withEvents("wa", []events.Event{subjectEvent(id, "inv-"+strconv.Itoa(g), strconv.Itoa(n+1))}, func() error {
					mu.Lock()
					applied++
					mu.Unlock()
					return nil
				})
				f.s.domain.Unlock()
				if err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Add(2)
	go func() {
		defer wg.Done()
		for n := 0; n < 30; n++ {
			if _, err := f.s.jobs.Create("wa", "job-"+strconv.Itoa(n), cleanupKind, f.s.cfg.Access.jobPolicy(), []jobs.TaskSpec{{ID: "t1", Input: "x"}}); err != nil {
				t.Error(err)
			}
		}
	}()
	go func() {
		defer wg.Done()
		for n := 0; n < 50; n++ {
			f.s.relayRound()
		}
	}()
	wg.Wait()
	for round := 0; round < 5; round++ {
		f.s.relayRound()
	}
	if got := len(f.ids("wa", typeInvoice)); got != applied || applied != 200 {
		t.Errorf("published %d applied %d", got, applied)
	}
	if got := len(f.ids("wa", typeJobState)); got != 30 {
		t.Errorf("job events %d", got)
	}
}

func TestEventSettings(t *testing.T) {
	d := DefaultAccessSettings()
	if d.EventWorkspaces != 16 || d.EventCapacity != 10000 || d.OutboxStagedMax != 1000 || d.JobLaneRetryMax != 1000 {
		t.Errorf("defaults %+v", d)
	}
	if l := d.eventLimits(); l.Workspaces != 16 || l.Events != 10000 || l != EventLimits() {
		t.Errorf("event limits %+v", l)
	}
	for name, change := range map[string]func(*AccessSettings){
		"event_workspaces":   func(s *AccessSettings) { s.EventWorkspaces = 1001 },
		"event_capacity":     func(s *AccessSettings) { s.EventCapacity = 99 },
		"outbox_staged_max":  func(s *AccessSettings) { s.OutboxStagedMax = 9 },
		"job_lane_retry_max": func(s *AccessSettings) { s.JobLaneRetryMax = 100001 },
	} {
		set := DefaultAccessSettings()
		change(&set)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: set}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f := setup(t, SeedSample).ready()
	if !f.s.events.Active(f.s.bootWorkspace, typeJobState, schemaVersion) || !f.s.integ.approvedType(typeJobState) {
		t.Error("the seed does not activate job.state_changed")
	}
}

func TestJobLaneKeepsOrderAndSeparatesGapsUnderFaults(t *testing.T) {
	f := newLaneWorld(t, 100, 1000)
	f.s.cfg.Access.JobLaneRetryMax = 2
	f.activate("wa", typeJobState, "job_id", "state", "reason")
	script := []bool{}
	f.s.fault = func(step string) bool {
		if step != "outbox-publish" || len(script) == 0 {
			return false
		}
		next := script[0]
		script = script[1:]
		return next
	}
	f.job("wa", "ja1")
	f.job("wa", "ja2")
	f.job("wa", "ja3")
	script = []bool{true}
	f.s.relayRound()
	if a := f.s.outboxStatus("wa"); a.LaneRetry != 2 || len(a.LaneGaps) != 1 || a.LaneGaps[0] != (laneGap{From: 3, To: 3}) {
		t.Fatalf("after the first round %+v", a)
	}
	f.job("wa", "ja4")
	f.job("wa", "ja5")
	script = []bool{false, true}
	f.s.relayRound()
	a := f.s.outboxStatus("wa")
	if a.LaneRetry != 2 || len(a.LaneGaps) != 2 || a.LaneGaps[1] != (laneGap{From: 5, To: 5}) {
		t.Fatalf("a second, separate gap %+v", a)
	}
	f.job("wa", "ja6")
	script = []bool{true}
	f.s.relayRound()
	if got := f.ids("wa", ""); !same(got, []string{"ja1:1"}) {
		t.Errorf("a new change passed the retry set %v", got)
	}
	f.s.relayRound()
	if got := f.ids("wa", ""); !same(got, []string{"ja1:1", "ja2:1", "ja4:1"}) {
		t.Errorf("drained in order %v", got)
	}
	if a := f.s.outboxStatus("wa"); a.LaneRetry != 0 || len(a.LaneGaps) != 2 {
		t.Errorf("after draining %+v", a)
	}
}
