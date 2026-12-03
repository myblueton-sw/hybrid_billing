package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
	"github.com/myblueton-sw/hybrid_billing/modules/vcentersim"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

var (
	vmFirstDay = time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	vmSecond   = vmFirstDay.Add(collectDay)
)

func vcenterBinding(connection string, from time.Time) connectors.Binding {
	return connectors.Binding{Connection: connection, Provider: vcentersim.Provider, Mode: connectors.ModeSynthetic, Profile: connectors.VCenterSyntheticProfile,
		Condition: vcentersim.Condition(), SourceAccount: vcentersim.Account, AccountRole: "vcenter", Credential: connectors.StageCollector,
		Scopes: []string{"inventory", "events", "samples"}, From: from}
}

func (w *collectWorld) vcenter(from time.Time, keepDays int) *collectWorld {
	w.t.Helper()
	for _, stated := range vcentersim.Capabilities(w.clock(), 90*collectDay) {
		if _, err := w.s.connectors.Declare(stated); err != nil {
			w.t.Fatal(err)
		}
	}
	if _, err := w.s.connectors.Bind("w1", vcenterBinding("conn-vc", from)); err != nil {
		w.t.Fatal(err)
	}
	if err := w.s.roles.grant("w1", "conn-vc", vcentersim.Provider, onboarding.CollectorReader, "collector:conn-vc"); err != nil {
		w.t.Fatal(err)
	}
	if keepDays > 0 {
		w.keepSamples(keepDays)
	}
	return w
}

func (w *collectWorld) keepSamples(days int) {
	w.t.Helper()
	registry := w.s.vmHistory.registry
	active, err := registry.ActiveProfile()
	if err != nil {
		w.t.Fatal(err)
	}
	changed := active.Profile
	changed.Retention = []vmhistory.Retention{{Interval: 20, Seconds: 3600}, {Interval: 300, Seconds: int64(days) * 86400}}
	view, err := registry.ProposeProfile(active.Version, changed, "alice")
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := registry.ApproveProfile(view.Version, "bob", func(string) bool { return true }); err != nil {
		w.t.Fatal(err)
	}
}

func (w *collectWorld) vm() vmResult {
	w.t.Helper()
	got, err := w.s.vmCollector.run(context.Background(), vmRequest{ID: "vm-run", Workspace: "w1", Connection: "conn-vc"})
	if err != nil {
		w.t.Fatalf("a vm collection run: %v", err)
	}
	return got
}

func (w *collectWorld) at(at time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now = at
}

func streamOf(got vmResult, stream vmhistory.Stream) vmStreamResult {
	for _, held := range got.Streams {
		if held.Stream == stream {
			return held
		}
	}
	return vmStreamResult{}
}

func dayID(stream vmhistory.Stream, day time.Time) string {
	return dayCollectionID("conn-vc", stream, day, 1)
}

func (w *collectWorld) checkpoint(stream vmhistory.Stream) vmhistory.Checkpoint {
	w.t.Helper()
	held, err := w.s.vmHistory.registry.CheckpointOf("w1", connectors.EnvelopeSource(vcentersim.Provider, vcentersim.Account), stream)
	if err != nil {
		w.t.Fatalf("the %s checkpoint: %v", stream, err)
	}
	return held
}

func (w *collectWorld) energy(from, to time.Time) vmhistory.Result {
	w.t.Helper()
	got, err := w.s.vmHistory.registry.Usage("w1", connectors.EnvelopeSource(vcentersim.Provider, vcentersim.Account), "host-a", from, to)
	if err != nil {
		w.t.Fatal(err)
	}
	return got
}

func TestAVMDayIsCollectedAsWindowPagesWithCheckpoints(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	got := w.vm()
	if len(got.Streams) != 3 {
		t.Fatalf("%+v", got)
	}
	for stream, want := range map[vmhistory.Stream]int{vmhistory.StreamInventory: 1, vmhistory.StreamEvents: 25, vmhistory.StreamSamples: 25} {
		held := streamOf(got, stream)
		if held.Windows != want || held.Days != 1 || held.Stopped != vmNotReady || held.Expired != 0 {
			t.Errorf("%s: %+v", stream, held)
		}
	}
	if inventory := streamOf(got, vmhistory.StreamInventory); inventory.Facts != 14 {
		t.Errorf("inventory facts %+v", inventory)
	}
	if samples := streamOf(got, vmhistory.StreamSamples); samples.Facts == 0 || samples.Skipped[vmhistory.SkipNotCollected] == 0 || samples.Skipped[vmhistory.SkipAssetUnknown] != 0 {
		t.Errorf("samples %+v", samples)
	}
	for stream, pages := range map[vmhistory.Stream]int{vmhistory.StreamInventory: 1, vmhistory.StreamEvents: 24, vmhistory.StreamSamples: 24} {
		view := w.view(dayID(stream, vmSecond))
		if view.State != connectors.Completed || view.Pages != pages || view.Spec.Cursor != vmSecond.Format(time.RFC3339) || view.Spec.Shape != connectors.Pages {
			t.Errorf("%s day: %+v", stream, view)
		}
	}
	next := w.view(dayID(vmhistory.StreamSamples, vmSecond.Add(collectDay)))
	if next.State != connectors.Collecting || next.Pages != 1 || next.Waiting != vmSecond.Add(collectDay+time.Hour).Format(time.RFC3339) {
		t.Errorf("the next day: %+v", next)
	}
	if held := w.checkpoint(vmhistory.StreamSamples); !held.To.Equal(vmSecond.Add(collectDay+time.Hour)) || held.Collection != next.Spec.ID || held.Expired {
		t.Errorf("the samples checkpoint %+v", held)
	}
	port := vmCollections{registry: w.s.connectors}
	if done, open := port.Standing("w1", dayID(vmhistory.StreamSamples, vmSecond)), port.Standing("w1", next.Spec.ID); done != vmhistory.NotCountable || open != vmhistory.Running {
		t.Errorf("standings %s %s", done, open)
	}
	if other := port.Standing("w2", next.Spec.ID); other != vmhistory.Unavailable {
		t.Errorf("another workspace reads the collection: %s", other)
	}
	artifact := vmPlan{stream: vmhistory.StreamSamples, from: vmSecond.Add(3 * time.Hour), collection: dayID(vmhistory.StreamSamples, vmSecond)}.artifactID()
	view, err := w.s.chargeProducer.intake.Artifact("w1", artifact)
	if err != nil || !view.Unavailable || view.Spec.Subject.Purpose != intake.PurposeVMHistory || view.Spec.Subject.Period != "2026-11-12" || view.Spec.Collection != dayID(vmhistory.StreamSamples, vmSecond) {
		t.Errorf("the window artifact %+v %v", view, err)
	}
	if w.s.chargeProducer.keeper != nil && w.s.chargeProducer.keeper.holdsSource("w1", artifact, view.Spec.Bytes, view.Spec.Size) {
		t.Error("the server keeper holds window bytes")
	}
	day := w.energy(vmSecond.Add(time.Hour), vmSecond.Add(20*time.Hour))
	if !slices.Contains(day.Energy.Reasons, string(vmhistory.NotCountable)) || !slices.Contains(day.Energy.Reasons, string(vmhistory.Running)) {
		t.Errorf("a completed synthetic day while its counter is restated by the open next day %+v", day.Energy)
	}
	again := w.vm()
	if streamOf(again, vmhistory.StreamSamples).Windows != 0 || streamOf(again, vmhistory.StreamSamples).Stopped != vmNotReady {
		t.Errorf("a repeated run before the next window ends: %+v", again)
	}
}

func TestARestartMidDayInterruptsAndResumesTheSameCollection(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	first := w.vm()
	if samples := streamOf(first, vmhistory.StreamSamples); samples.Windows != 34 || samples.Days != 1 || samples.Stopped != vmNotReady {
		t.Fatalf("the first run %+v", samples)
	}
	id := dayID(vmhistory.StreamSamples, vmSecond)
	if view := w.view(id); view.State != connectors.Collecting || view.Pages != 10 {
		t.Fatalf("mid-day %+v", view)
	}
	w.close()
	for restart, hour := range []int{11, 15} {
		w = mustStart(t, dir, vmSecond.Add(time.Duration(hour)*time.Hour+20*time.Minute), nil)
		view := w.view(id)
		if view.State != connectors.Interrupted || view.LossReason != connectors.ProcessRestarted || view.Interruption != uint64(restart+1) {
			t.Fatalf("restart %d: %+v", restart+1, view)
		}
		if events := w.view(dayID(vmhistory.StreamEvents, vmSecond)); events.State != connectors.Interrupted || events.LossReason != connectors.ProcessRestarted {
			t.Errorf("restart %d events: %+v", restart+1, events)
		}
		if inventory := w.view(dayID(vmhistory.StreamInventory, vmFirstDay)); inventory.State != connectors.Completed {
			t.Errorf("a completed day changed at restart: %+v", inventory)
		}
		w.vm()
		if view := w.view(id); view.State != connectors.Collecting || view.Pages != hour {
			t.Fatalf("after restart %d: %+v", restart+1, view)
		}
		w.close()
	}
	w = mustStart(t, dir, vmSecond.Add(collectDay+20*time.Minute), nil)
	if samples := streamOf(w.vm(), vmhistory.StreamSamples); samples.Days != 1 {
		t.Errorf("the closing run %+v", samples)
	}
	view := w.view(id)
	if view.State != connectors.Completed || view.Pages != 24 || view.Interruption != 3 {
		t.Errorf("the resumed day %+v", view)
	}
	if _, err := w.s.connectors.Collection("w1", dayCollectionID("conn-vc", vmhistory.StreamSamples, vmSecond, 2)); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("a second collection of the day: %v", err)
	}
	w.close()
	restarts := 0
	for _, op := range connectorOps(t, dir) {
		if op.Loss != connectors.ProcessRestarted {
			continue
		}
		restarts++
		op.At = time.Time{}
		pinned, _ := json.Marshal(op)
		if op.ID == id && op.Interruption == 1 && string(pinned) != `{"kind":"access_lost","at":"0001-01-01T00:00:00Z","workspace":"w1","id":"`+id+`","interruption":1,"loss":"process_restarted"}` {
			t.Errorf("the restart record encoding moved: %s", pinned)
		}
	}
	if restarts != 6 {
		t.Errorf("restart records %d", restarts)
	}
}

func connectorOps(t *testing.T, dir string) []connectors.Op {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, connectorJournalDir), Name: connectorJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	read, err := readJournal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return read.ops
}

func TestACostCollectionRunningAtStartIsStillAbandoned(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, collectStart, nil).ready()
	spec := connectors.Spec{ID: "costs", WorkspaceID: "w1", Connection: "conn-sim", Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal, ScopeID: sourcesim.Parent,
		PeriodStart: september, PeriodEnd: october, Version: sourcesim.Version, Revision: 1, Shape: connectors.Files}
	if err := w.s.connectors.Start(spec); err != nil {
		t.Fatal(err)
	}
	w.close()
	again := mustStart(t, dir, w.clock(), nil)
	defer again.close()
	if view := again.view("costs"); view.State != connectors.Abandoned || view.AbandonReason != connectors.Restarted || view.Interruption != 0 {
		t.Errorf("a running cost collection after a restart: %+v", view)
	}
}

func TestAnInterruptedVMCollectionIsLeftAtStart(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	w.vm()
	id := dayID(vmhistory.StreamSamples, vmSecond)
	if err := w.s.connectors.AccessLost("w1", id, 1, connectors.PermissionWithdrawn); err != nil {
		t.Fatal(err)
	}
	w.close()
	again, err := startedWorld(t, dir, w.clock(), nil)
	if err != nil {
		t.Fatalf("a start with an interrupted vm collection: %v", err)
	}
	defer again.close()
	if view := again.view(id); view.State != connectors.Interrupted || view.Interruption != 1 || view.LossReason != connectors.PermissionWithdrawn {
		t.Errorf("the interrupted collection %+v", view)
	}
	if events := again.view(dayID(vmhistory.StreamEvents, vmSecond)); events.State != connectors.Interrupted || events.LossReason != connectors.ProcessRestarted {
		t.Errorf("the collecting events day %+v", events)
	}
}

func TestACrashBetweenFactsAndCheckpointResumesAndFactsCountOnlyAfterComplete(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	crash := vmSecond.Add(4 * time.Hour)
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, from time.Time) bool {
		return step == "facts" && stream == vmhistory.StreamSamples && from.Equal(crash)
	}
	if samples := streamOf(w.vm(), vmhistory.StreamSamples); samples.Stopped != vmHalted {
		t.Fatalf("the crash %+v", samples)
	}
	id := dayID(vmhistory.StreamSamples, vmSecond)
	if held := w.checkpoint(vmhistory.StreamSamples); !held.To.Equal(crash) || w.view(id).Pages != 4 {
		t.Fatalf("the checkpoint before the crash %+v %+v", held, w.view(id))
	}
	mid := w.energy(vmSecond, crash.Add(time.Hour))
	if !slices.Contains(mid.Energy.Reasons, string(vmhistory.Running)) {
		t.Errorf("facts of a running day %+v", mid.Energy)
	}
	w.close()
	w = mustStart(t, dir, vmSecond.Add(collectDay-time.Hour), nil)
	last := vmSecond.Add(23 * time.Hour)
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, from time.Time) bool {
		return step == "checkpoint" && stream == vmhistory.StreamSamples && from.Equal(last)
	}
	samples := streamOf(w.vm(), vmhistory.StreamSamples)
	if samples.Stopped != vmNotReady || samples.Days != 0 {
		t.Fatalf("the run after the crash %+v", samples)
	}
	view := w.view(id)
	if view.State != connectors.Collecting || view.Pages != 22 || view.Interruption != 1 {
		t.Fatalf("the resumed collection %+v", view)
	}
	w.close()
	w = mustStart(t, dir, vmSecond.Add(collectDay+20*time.Minute), nil)
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, from time.Time) bool {
		return step == "checkpoint" && stream == vmhistory.StreamSamples && from.Equal(last)
	}
	if samples := streamOf(w.vm(), vmhistory.StreamSamples); samples.Stopped != vmHalted || samples.Days != 0 {
		t.Fatalf("the crash before complete %+v", samples)
	}
	if held, view := w.checkpoint(vmhistory.StreamSamples), w.view(id); !held.To.Equal(vmSecond.Add(collectDay)) || view.State != connectors.Collecting || !view.Ended {
		t.Fatalf("between the last checkpoint and complete %+v %+v", held, view)
	}
	before := w.energy(vmSecond, vmSecond.Add(collectDay))
	if !slices.Contains(before.Energy.Reasons, string(vmhistory.Running)) {
		t.Errorf("facts before complete %+v", before.Energy)
	}
	heldBefore, err := w.s.vmHistory.registry.Held("w1")
	if err != nil {
		t.Fatal(err)
	}
	w.close()
	w = mustStart(t, dir, vmSecond.Add(collectDay+30*time.Minute), nil)
	defer w.close()
	if view := w.view(id); view.State != connectors.Interrupted || view.Interruption != 3 {
		t.Fatalf("after the second crash %+v", view)
	}
	if samples := streamOf(w.vm(), vmhistory.StreamSamples); samples.Days != 1 {
		t.Errorf("the closing run %+v", samples)
	}
	if view := w.view(id); view.State != connectors.Completed || view.Pages != 24 {
		t.Errorf("the completed day %+v", view)
	}
	after := w.energy(vmSecond, vmSecond.Add(collectDay))
	if slices.Contains(after.Energy.Reasons, string(vmhistory.Running)) || !slices.Contains(after.Energy.Reasons, string(vmhistory.NotCountable)) {
		t.Errorf("facts after complete %+v", after.Energy)
	}
	if heldAfter, err := w.s.vmHistory.registry.Held("w1"); err != nil || heldAfter.Readings != heldBefore.Readings || heldAfter.Readings == 0 {
		t.Errorf("completing the day changed the readings: %+v against %+v %v", heldAfter, heldBefore, err)
	}
}

func TestADayStartedAtAMidDayCheckpointCompletes(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+20*time.Minute), nil).vcenter(vmSecond, 7)
	defer w.close()
	registry := w.s.vmHistory.registry
	source := connectors.EnvelopeSource(vcentersim.Provider, vcentersim.Account)
	if err := registry.Admit("w1"); err != nil {
		t.Fatal(err)
	}
	seeded := vmhistory.Checkpoint{Stream: vmhistory.StreamSamples, From: vmSecond.Add(5 * time.Hour), To: vmSecond.Add(6 * time.Hour), Collection: "earlier"}
	if _, err := registry.PutCheckpoint("w1", source, seeded); err != nil {
		t.Fatal(err)
	}
	samples := streamOf(w.vm(), vmhistory.StreamSamples)
	if samples.Windows != 18 || samples.Days != 1 {
		t.Fatalf("%+v", samples)
	}
	view := w.view(dayID(vmhistory.StreamSamples, vmSecond))
	if view.State != connectors.Completed || view.Pages != 18 || view.Spec.Cursor != vmSecond.Add(6*time.Hour).Format(time.RFC3339) || view.Spec.PeriodStart != vmSecond {
		t.Errorf("the mid-day collection %+v", view)
	}
}

func TestEqualWindowsNeverShareAChecksum(t *testing.T) {
	first := vmPlan{stream: vmhistory.StreamEvents, from: vmSecond, to: vmSecond.Add(time.Hour), day: vmSecond}
	second := vmPlan{stream: vmhistory.StreamEvents, from: vmSecond.Add(time.Hour), to: vmSecond.Add(2 * time.Hour), day: vmSecond}
	if a, b := expiredWindow("vc", first), expiredWindow("vc", second); string(a.raw) == string(b.raw) || a.rows != 0 || !a.expired {
		t.Errorf("expired markers %s %s", a.raw, b.raw)
	}
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	w.vm()
	digests := map[string]string{}
	quiet := 0
	collection := dayID(vmhistory.StreamEvents, vmSecond)
	for hour := range 24 {
		plan := vmPlan{stream: vmhistory.StreamEvents, from: vmSecond.Add(time.Duration(hour) * time.Hour), collection: collection}
		view, err := w.s.chargeProducer.intake.Artifact("w1", plan.artifactID())
		if err != nil {
			t.Fatal(err)
		}
		if held, twice := digests[view.Spec.Bytes]; twice {
			t.Errorf("windows %s and %s share a checksum", held, plan.artifactID())
		}
		digests[view.Spec.Bytes] = plan.artifactID()
		if view.Spec.Size < 300 {
			quiet++
		}
	}
	if quiet < 2 {
		t.Errorf("the day has %d windows without events", quiet)
	}
}

func TestExpiredWindowsArriveAsZeroRowPagesAndTheDayCompletes(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+12*time.Hour), nil).vcenter(vmSecond, 0)
	defer w.close()
	samples := streamOf(w.vm(), vmhistory.StreamSamples)
	if samples.Expired < 12 || samples.Days != 1 {
		t.Fatalf("%+v", samples)
	}
	if view := w.view(dayID(vmhistory.StreamSamples, vmSecond)); view.State != connectors.Completed || view.Pages != 24 {
		t.Errorf("%+v", view)
	}
	expired, err := w.s.vmHistory.registry.ExpiredWindows("w1", connectors.EnvelopeSource(vcentersim.Provider, vcentersim.Account), vmhistory.StreamSamples)
	if err != nil || len(expired) != samples.Expired || !expired[0].From.Equal(vmSecond) {
		t.Fatalf("expired windows %+v %v", expired, err)
	}
	for index, held := range expired {
		if !held.From.Equal(vmSecond.Add(time.Duration(index)*time.Hour)) || held.From.Add(collectDay).After(w.clock()) {
			t.Errorf("expired window %d %+v at %s", index, held, w.clock())
		}
	}
	if over := w.energy(vmSecond, vmSecond.Add(time.Hour)); over.Energy.Result != vmhistory.Incomplete || !slices.Contains(over.Energy.Reasons, vmhistory.SourceRetentionExceeded) ||
		!slices.Contains(over.Configuration.Reasons, vmhistory.SourceRetentionExceeded) {
		t.Errorf("a result over an expired window %+v", over)
	}
	marker := vmPlan{stream: vmhistory.StreamSamples, from: vmSecond, collection: dayID(vmhistory.StreamSamples, vmSecond)}.artifactID()
	if _, err := w.s.chargeProducer.intake.Artifact("w1", marker); err == nil {
		t.Error("an expired window registered an artifact")
	}
}

func TestVMCollectionRunsAsAJobAndRefusesPastItsJournalShare(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	w.declare()
	w.bind("w1", "conn-sim")
	queue := func() string {
		w.s.domain.Lock()
		defer w.s.domain.Unlock()
		id, err := w.s.queueVMCollection("w1", "conn-vc")
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	job := func(id string) (string, string) {
		w.s.domain.RLock()
		defer w.s.domain.RUnlock()
		view, err := w.s.jobs.Job("w1", id)
		if err != nil {
			t.Fatal(err)
		}
		return view.Type, string(view.State)
	}
	first := queue()
	w.s.drainVMCollect()
	if kind, state := job(first); kind != vmCollectKind || state != "succeeded" {
		t.Errorf("the vm job %s %s", kind, state)
	}
	if w.view(dayID(vmhistory.StreamSamples, vmSecond)).State != connectors.Completed {
		t.Error("the queued run did not collect")
	}
	w.at(vmSecond.Add(collectDay + 5*time.Hour))
	intakeUsed, connectorUsed := w.s.vmShares.used()
	if intakeUsed == 0 || connectorUsed == 0 {
		t.Errorf("the shares measured nothing: %d %d", intakeUsed, connectorUsed)
	}
	w.s.vmShares.add(w.s.cfg.Access.vmIntakeShare().ShareBytes-intakeUsed, 0)
	pages := w.view(dayID(vmhistory.StreamSamples, vmSecond.Add(collectDay))).Pages
	second := queue()
	w.s.drainVMCollect()
	w.s.domain.RLock()
	view, _ := w.s.jobs.Job("w1", second)
	w.s.domain.RUnlock()
	if string(view.State) == "succeeded" || !strings.Contains(fmtJob(view), vmCapacity) {
		t.Errorf("a vm job past its intake share: %+v", view)
	}
	if after := w.view(dayID(vmhistory.StreamSamples, vmSecond.Add(collectDay))).Pages; after != pages {
		t.Errorf("pages were written past the share: %d against %d", after, pages)
	}
	if got, err := w.run(request("costs", connectors.FetchCosts, september)); err != nil || got.State != connectors.Completed {
		t.Errorf("a cost collection beside an exhausted vm share: %+v %v", got, err)
	}
}

func fmtJob(view any) string {
	data, _ := json.Marshal(view)
	return string(data)
}

func TestVMWindowLinksMatchOnlyCollectingDaySubjectsOfTheirWorkspace(t *testing.T) {
	about := connectors.Subject{WorkspaceID: "w1", Provider: vcentersim.Provider, Mode: connectors.ModeSynthetic, SourceAccount: vcentersim.Account, ScopeID: "samples",
		Operation: connectors.FetchVMHistory, Kind: connectors.SourceHistory, PeriodStart: vmSecond, PeriodEnd: vmSecond.Add(collectDay)}
	at := intake.Subject{WorkspaceID: "w1", Provider: vcentersim.Provider, Scope: "samples", Period: "2026-11-12", Purpose: intake.PurposeVMHistory}
	view := connectors.CollectionView{Subject: about, State: connectors.Collecting}
	if !linkMatches(view, at) {
		t.Fatal("a collecting day subject does not match its window")
	}
	for name, change := range map[string]func(*connectors.CollectionView, *intake.Subject){
		"another workspace": func(v *connectors.CollectionView, _ *intake.Subject) { v.Subject.WorkspaceID = "w2" },
		"another stream":    func(_ *connectors.CollectionView, s *intake.Subject) { s.Scope = "events" },
		"another day":       func(_ *connectors.CollectionView, s *intake.Subject) { s.Period = "2026-11-13" },
		"a month period":    func(_ *connectors.CollectionView, s *intake.Subject) { s.Period = "2026-11" },
		"a cost kind":       func(v *connectors.CollectionView, _ *intake.Subject) { v.Subject.Kind = connectors.ProviderOriginal },
		"abandoned":         func(v *connectors.CollectionView, _ *intake.Subject) { v.State = connectors.Abandoned },
		"another provider":  func(_ *connectors.CollectionView, s *intake.Subject) { s.Provider = sourcesim.Provider },
		"the cost purpose":  func(_ *connectors.CollectionView, s *intake.Subject) { s.Purpose = intake.PurposeCost },
	} {
		changedView, changedAt := view, at
		change(&changedView, &changedAt)
		if linkMatches(changedView, changedAt) {
			t.Errorf("%s matches", name)
		}
	}
	cost := connectors.CollectionView{State: connectors.Completed, Subject: connectors.Subject{WorkspaceID: "w1", Provider: "aws", Kind: connectors.ProviderOriginal, ScopeID: "payer-1",
		PeriodStart: november, PeriodEnd: november.AddDate(0, 1, 0)}}
	if !linkMatches(cost, intake.Subject{WorkspaceID: "w1", Provider: "aws", Scope: "payer-1", Period: "2026-11"}) {
		t.Error("the cost link changed")
	}
}

func TestTheSharedJournalCheckRefusesAtStart(t *testing.T) {
	for name, change := range map[string]func(*AccessSettings){
		"connector_collections":      func(a *AccessSettings) { a.ConnectorCollections = a.VMSources*vmCollectionsPerSourceYear - 1 },
		"vm_intake_journal_share":    func(a *AccessSettings) { a.IntakeJournalMiB = 64 },
		"vm_connector_journal_share": func(a *AccessSettings) { a.ConnectorJournalMiB = 64 },
	} {
		access := DefaultAccessSettings()
		change(&access)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestAShareJustAboveUseRefusesBeforeANewDayStarts(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	before := w.s.connectorJournal.Size()
	intakeUsed, _ := w.s.vmShares.used()
	w.s.vmShares.add(w.s.cfg.Access.vmIntakeShare().ShareBytes-intakeUsed-vmIntakeWindowBytes+1, 0)
	got := w.vm()
	for _, stream := range []vmhistory.Stream{vmhistory.StreamInventory, vmhistory.StreamEvents, vmhistory.StreamSamples} {
		if _, err := w.s.connectors.Collection("w1", dayID(stream, vmSecond)); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("%s day started past the share: %v", stream, err)
		}
	}
	if !got.stopped(vmCapacity) || w.s.connectorJournal.Size() != before {
		t.Errorf("a run past the share %+v, connector journal %d against %d", got, w.s.connectorJournal.Size(), before)
	}
}

func TestEveryVMPathJournalWriteIsCountedInTheShares(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	intakeBefore, connectorBefore := w.s.intakeJournal.Size(), w.s.connectorJournal.Size()
	intakeUsed, connectorUsed := w.s.vmShares.used()
	w.vm()
	intakeAfter, connectorAfter := w.s.vmShares.used()
	if grown := w.s.intakeJournal.Size() - intakeBefore; intakeAfter-intakeUsed < grown {
		t.Errorf("intake share counted %d of %d bytes", intakeAfter-intakeUsed, grown)
	}
	if grown := w.s.connectorJournal.Size() - connectorBefore; connectorAfter-connectorUsed < grown {
		t.Errorf("connector share counted %d of %d bytes", connectorAfter-connectorUsed, grown)
	}
}

func TestASampleWindowConflictingWithAHeldCounterIsRefused(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, _ time.Time) bool {
		return step == "checkpoint" && stream == vmhistory.StreamInventory
	}
	if inventory := streamOf(w.vm(), vmhistory.StreamInventory); inventory.Stopped != vmHalted || inventory.Facts == 0 {
		t.Fatalf("the inventory %+v", inventory)
	}
	w.s.vmCollector.halt = nil
	source := connectors.EnvelopeSource(vcentersim.Provider, vcentersim.Account)
	held := vmhistory.Counter{ID: "host-a:power.energy.summation:psu-1", Asset: "host-a", Unit: "kJ", MaxGap: 900, Quantity: vmhistory.QuantityEnergy, Kind: vmhistory.KindInterval,
		Role: vmhistory.RolePrimary, Interval: 300}
	if _, err := w.s.vmHistory.registry.ApplyWindow("w1", source, vmhistory.Window{ID: "seed", Collection: "seed", Artifact: "seed", Facts: []vmhistory.Fact{{Record: 1, Counter: &held}}}); err != nil {
		t.Fatal(err)
	}
	samples := streamOf(w.vm(), vmhistory.StreamSamples)
	if samples.Stopped != vmWindowRefused || samples.Windows != 0 || samples.Facts != 0 {
		t.Errorf("the conflicting samples %+v", samples)
	}
	if _, err := w.s.vmHistory.registry.CheckpointOf("w1", source, vmhistory.StreamSamples); !errors.Is(err, vmhistory.ErrNotFound) {
		t.Errorf("a samples checkpoint after the refusal: %v", err)
	}
	if view := w.view(dayID(vmhistory.StreamSamples, vmSecond)); view.Pages != 0 {
		t.Errorf("a page after the refusal %+v", view)
	}
	readings, err := w.s.vmHistory.registry.Readings("w1", source, held.ID, time.Time{}, 10)
	if err != nil || len(readings.Items) != 0 {
		t.Errorf("readings under the held counter %+v %v", readings, err)
	}
}
