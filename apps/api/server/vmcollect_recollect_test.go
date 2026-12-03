package server

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"github.com/myblueton-sw/hybrid_billing/modules/vcentersim"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

var vmSource = connectors.EnvelopeSource(vcentersim.Provider, vcentersim.Account)

func (w *collectWorld) vmAs(workspace, connection string) (vmResult, error) {
	w.t.Helper()
	return w.s.vmCollector.run(context.Background(), vmRequest{ID: "vm-run", Workspace: workspace, Connection: connection})
}

func (w *collectWorld) bindVCenter(workspace, connection string, from time.Time) {
	w.t.Helper()
	if _, err := w.s.connectors.Bind(workspace, vcenterBinding(connection, from)); err != nil {
		w.t.Fatal(err)
	}
	if err := w.s.roles.grant(workspace, connection, vcentersim.Provider, onboarding.CollectorReader, "collector:"+connection); err != nil {
		w.t.Fatal(err)
	}
}

func (w *collectWorld) viewIn(workspace, id string) connectors.CollectionView {
	w.t.Helper()
	view, err := w.s.connectors.Collection(workspace, id)
	if err != nil {
		w.t.Fatalf("collection %s/%s: %v", workspace, id, err)
	}
	return view
}

func (w *collectWorld) primaryEnergy() string {
	w.t.Helper()
	page, err := w.s.vmHistory.registry.Counters("w1", vmSource, "host-a", "", 32)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, item := range page.Items {
		if item.Counter.Quantity == vmhistory.QuantityEnergy && item.Counter.Role == vmhistory.RolePrimary {
			return item.Counter.ID
		}
	}
	w.t.Fatalf("no primary energy counter for host-a: %+v", page)
	return ""
}

func (w *collectWorld) readingOrigins(counter string, at time.Time) []string {
	w.t.Helper()
	page, err := w.s.vmHistory.registry.Readings("w1", vmSource, counter, at.Add(-time.Second), 1)
	if err != nil || len(page.Items) != 1 || !page.Items[0].At.Equal(at) {
		w.t.Fatalf("the reading at %s: %+v %v", at, page, err)
	}
	var out []string
	for _, origin := range page.Items[0].Origins {
		out = append(out, origin.Collection)
	}
	return out
}

func vmRunning(w *collectWorld, workspace string) map[connectors.Subject][]string {
	held := map[connectors.Subject][]string{}
	for _, view := range w.s.vmRunning(workspace) {
		held[view.Subject] = append(held[view.Subject], view.Spec.ID)
	}
	return held
}

func atMostOneRunningPerSubject(t *testing.T, w *collectWorld, workspace string) {
	t.Helper()
	for subject, ids := range vmRunning(w, workspace) {
		if len(ids) > 1 {
			t.Errorf("subject %+v has %d running collections: %v", subject, len(ids), ids)
		}
	}
}

func TestAnAbandonedDayIsReCollectedWithItsOrigins(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	defer w.close()
	w.vm()
	first := dayID(vmhistory.StreamSamples, vmSecond)
	if view := w.view(first); view.State != connectors.Collecting || view.Pages != 10 {
		t.Fatalf("before the abandonment %+v", view)
	}
	if err := w.s.connectors.Abandon("w1", first, connectors.ByOperator); err != nil {
		t.Fatal(err)
	}
	w.at(vmSecond.Add(collectDay + 5*time.Hour + 20*time.Minute))
	w.keepSamples(1)
	got := w.vm()
	samples := streamOf(got, vmhistory.StreamSamples)
	again := dayCollectionID("conn-vc", vmhistory.StreamSamples, vmSecond, 2)
	view := w.view(again)
	if view.State != connectors.Completed || view.Pages != 24 || view.Spec.Cursor != vmSecond.Format(time.RFC3339) || samples.Expired != 6 || samples.Days != 1 {
		t.Fatalf("the re-collection %+v %+v", view, samples)
	}
	if old := w.view(first); old.State != connectors.Abandoned || old.AbandonReason != connectors.ByOperator || old.Pages != 10 {
		t.Errorf("the abandoned collection %+v", old)
	}
	if held := w.checkpoint(vmhistory.StreamSamples); !held.To.Equal(vmSecond.Add(collectDay+5*time.Hour)) || held.Rebased {
		t.Errorf("the checkpoint after the re-collection %+v", held)
	}
	counter := w.primaryEnergy()
	for at, want := range map[time.Time][]string{
		vmSecond.Add(time.Hour):      {first},
		vmSecond.Add(8 * time.Hour):  {first, again},
		vmSecond.Add(12 * time.Hour): {again},
	} {
		if got := w.readingOrigins(counter, at); !slices.Equal(got, want) {
			t.Errorf("the reading at %s has origins %v, want %v", at, got, want)
		}
	}
	port := vmCollections{registry: w.s.connectors}
	if abandoned, redone := port.Standing("w1", first), port.Standing("w1", again); abandoned != vmhistory.Superseded || redone != vmhistory.NotCountable {
		t.Errorf("standings %s %s", abandoned, redone)
	}
	if lost := w.energy(vmSecond, vmSecond.Add(5*time.Hour)); !slices.Contains(lost.Energy.Reasons, string(vmhistory.Superseded)) {
		t.Errorf("facts the re-collection did not redeliver %+v", lost.Energy)
	}
	if kept := w.energy(vmSecond.Add(7*time.Hour), vmSecond.Add(10*time.Hour)); slices.Contains(kept.Energy.Reasons, string(vmhistory.Superseded)) {
		t.Errorf("redelivered facts %+v", kept.Energy)
	}
	atMostOneRunningPerSubject(t, w, "w1")
}

func TestARefusedResumeStandsResumeNotPermittedUntilTheDayIsAbandoned(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	defer w.close()
	crash := vmSecond.Add(3 * time.Hour)
	withdrawn := vcentersim.Capabilities(w.clock(), 90*collectDay)[0]
	withdrawn.State, withdrawn.Reason, withdrawn.Evidence = connectors.Unsupported, "withdrawn", connectors.Evidence{}
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, from time.Time) bool {
		if step == "checkpoint" && stream == vmhistory.StreamInventory {
			return false
		}
		if step == "checkpoint" && stream == vmhistory.StreamEvents && from.Equal(crash) {
			if _, err := w.s.connectors.Declare(withdrawn); err != nil {
				t.Fatal(err)
			}
		}
		return false
	}
	got := w.vm()
	events := streamOf(got, vmhistory.StreamEvents)
	id := dayID(vmhistory.StreamEvents, vmSecond)
	view := w.view(id)
	if events.Stopped != vmResumeDenied || view.State != connectors.Interrupted || view.LossReason != connectors.PermissionWithdrawn || view.Pages != 4 {
		t.Fatalf("the withdrawal mid-run %+v %+v", events, view)
	}
	w.s.vmCollector.halt = nil
	reader, err := vcentersim.New(vcentersim.FaultPlan{}, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	w.s.vmCollector.reader = reader
	if _, err := w.vmAs("w1", "conn-vc"); collectFailure(err) != vmResumeDenied {
		t.Fatalf("a run while the capability stays withdrawn: %v", err)
	}
	if reader.Calls() != 0 {
		t.Errorf("a refused resume fetched %d times", reader.Calls())
	}
	for _, stated := range vcentersim.Capabilities(w.clock(), 90*collectDay) {
		if _, err := w.s.connectors.Declare(stated); err != nil {
			t.Fatal(err)
		}
	}
	renewed := w.vm()
	if events := streamOf(renewed, vmhistory.StreamEvents); events.Stopped != vmResumeDenied || events.Windows != 0 {
		t.Fatalf("a collection pinned to the withdrawn capability revision %+v", events)
	}
	if view := w.view(id); view.State != connectors.Interrupted || view.Pages != 4 {
		t.Fatalf("the pinned collection %+v", view)
	}
	queued := func() string {
		w.s.domain.Lock()
		defer w.s.domain.Unlock()
		job, err := w.s.queueVMCollection("w1", "conn-vc")
		if err != nil {
			t.Fatal(err)
		}
		return job
	}
	job := queued()
	w.s.drainVMCollect()
	w.s.domain.RLock()
	failed, _ := w.s.jobs.Job("w1", job)
	w.s.domain.RUnlock()
	if string(failed.State) == "succeeded" || !strings.Contains(fmtJob(failed), vmResumeDenied) {
		t.Errorf("the job of a refused resume %+v", failed)
	}
	if err := w.s.connectors.Abandon("w1", id, connectors.ByOperator); err != nil {
		t.Fatal(err)
	}
	after := streamOf(w.vm(), vmhistory.StreamEvents)
	redo := w.view(dayCollectionID("conn-vc", vmhistory.StreamEvents, vmSecond, 2))
	if after.Stopped != vmNotReady || redo.State != connectors.Collecting || redo.Pages != 10 || redo.Spec.Cursor != vmSecond.Format(time.RFC3339) {
		t.Errorf("events re-collected under the renewed capability %+v %+v", after, redo)
	}
	if samples := w.view(dayID(vmhistory.StreamSamples, vmSecond)); samples.State != connectors.Collecting || samples.Pages != 10 {
		t.Errorf("samples started under the renewed capability %+v", samples)
	}
	atMostOneRunningPerSubject(t, w, "w1")
}

func TestLostReadAccessInterruptsAndTheNextRunResumesTheSameDay(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmSecond, 7)
	defer w.close()
	lost, err := vcentersim.New(vcentersim.FaultPlan{LoseAccessAt: 6}, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	w.s.vmCollector.reader = lost
	got := w.vm()
	events := streamOf(got, vmhistory.StreamEvents)
	id := dayID(vmhistory.StreamEvents, vmSecond)
	view := w.view(id)
	if events.Stopped != vmAccessLost || view.State != connectors.Interrupted || view.LossReason != connectors.PermissionWithdrawn || view.Interruption != 1 {
		t.Fatalf("lost access %+v %+v", events, view)
	}
	pages := view.Pages
	reader, err := vcentersim.New(vcentersim.FaultPlan{}, w.clock)
	if err != nil {
		t.Fatal(err)
	}
	w.s.vmCollector.reader = reader
	w.vm()
	resumed := w.view(id)
	if resumed.State != connectors.Collecting || resumed.Pages != 10 || resumed.Interruption != 1 || pages >= 10 {
		t.Errorf("the resumed day %+v, %d pages before", resumed, pages)
	}
	if _, err := w.s.connectors.Collection("w1", dayCollectionID("conn-vc", vmhistory.StreamEvents, vmSecond, 2)); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("a second collection after a resumable loss: %v", err)
	}
}

func TestACrashBetweenThePageAndTheCheckpointRepeatsTheWindow(t *testing.T) {
	dir := t.TempDir() + "/d"
	w := mustStart(t, dir, vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	crash := vmSecond.Add(4 * time.Hour)
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, from time.Time) bool {
		return step == "page" && stream == vmhistory.StreamSamples && from.Equal(crash)
	}
	if samples := streamOf(w.vm(), vmhistory.StreamSamples); samples.Stopped != vmHalted {
		t.Fatalf("the crash %+v", samples)
	}
	id := dayID(vmhistory.StreamSamples, vmSecond)
	if held, view := w.checkpoint(vmhistory.StreamSamples), w.view(id); !held.To.Equal(crash) || view.Pages != 5 || view.Waiting != crash.Add(time.Hour).Format(time.RFC3339) {
		t.Fatalf("between the page and the checkpoint %+v %+v", held, view)
	}
	held, err := w.s.vmHistory.registry.Held("w1")
	if err != nil {
		t.Fatal(err)
	}
	w.close()
	w = mustStart(t, dir, vmSecond.Add(collectDay+20*time.Minute), nil)
	defer w.close()
	samples := streamOf(w.vm(), vmhistory.StreamSamples)
	view := w.view(id)
	if samples.Days != 1 || view.State != connectors.Completed || view.Pages != 24 || view.Interruption != 1 || view.Contradiction != "" {
		t.Fatalf("the repeated window %+v %+v", samples, view)
	}
	if again, err := w.s.vmHistory.registry.Held("w1"); err != nil || again.Readings <= held.Readings {
		t.Errorf("readings %+v against %+v %v", again, held, err)
	}
	artifact := vmPlan{stream: vmhistory.StreamSamples, from: crash, collection: id}.artifactID()
	if got, err := w.s.chargeProducer.intake.Artifact("w1", artifact); err != nil || !got.Unavailable {
		t.Errorf("the repeated window artifact %+v %v", got, err)
	}
}

func TestARebindStartsAtTheNewBindingAndSettlesTheOldDay(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	defer w.close()
	w.vm()
	old := dayID(vmhistory.StreamSamples, vmSecond)
	if _, err := w.s.connectors.Bind("w1", vcenterBinding("conn-vc2", vmSecond)); collectFailure(err) != connectors.ReasonSourceBoundElsewhere {
		t.Fatalf("a second binding of the source: %v", err)
	}
	if _, err := w.s.connectors.RetireBinding("w1", "conn-vc"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.vm2("conn-vc"); collectFailure(err) != collectUnbound {
		t.Fatalf("a run of the retired binding: %v", err)
	}
	if view := w.view(old); view.State != connectors.Abandoned || view.AbandonReason != connectors.BindingRetired {
		t.Fatalf("the retired binding's day %+v", view)
	}
	rebound := vmSecond.Add(30 * time.Hour)
	w.bindVCenter("w1", "conn-vc2", rebound)
	w.at(vmSecond.Add(50*time.Hour + 20*time.Minute))
	got, err := w.vm2("conn-vc2")
	if err != nil {
		t.Fatal(err)
	}
	third := vmSecond.Add(2 * collectDay)
	for _, stream := range []vmhistory.Stream{vmhistory.StreamEvents, vmhistory.StreamSamples} {
		held := w.checkpoint(stream)
		if !held.To.Equal(third.Add(2*time.Hour)) || held.Collection != dayCollectionID("conn-vc2", stream, third, 1) || streamOf(got, stream).Windows != 2 {
			t.Errorf("%s after the rebind %+v %+v", stream, held, streamOf(got, stream))
		}
		if _, err := w.s.connectors.Collection("w1", dayCollectionID("conn-vc2", stream, vmSecond, 1)); !errors.Is(err, connectors.ErrNotFound) {
			t.Errorf("%s: a day before the new binding was started: %v", stream, err)
		}
	}
	atMostOneRunningPerSubject(t, w, "w1")
}

func (w *collectWorld) vm2(connection string) (vmResult, error) {
	return w.vmAs("w1", connection)
}

func TestARetiredBindingRunningBesideItsReplacementIsAbandonedFirst(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	defer w.close()
	w.vm()
	old := dayID(vmhistory.StreamSamples, vmSecond)
	if _, err := w.s.connectors.RetireBinding("w1", "conn-vc"); err != nil {
		t.Fatal(err)
	}
	w.bindVCenter("w1", "conn-vc2", vmFirstDay)
	w.at(vmSecond.Add(12*time.Hour + 20*time.Minute))
	if _, err := w.vm2("conn-vc2"); err != nil {
		t.Fatal(err)
	}
	if view := w.view(old); view.State != connectors.Abandoned || view.AbandonReason != connectors.BindingRetired {
		t.Errorf("the retired binding's running day %+v", view)
	}
	redo := w.view(dayCollectionID("conn-vc2", vmhistory.StreamSamples, vmSecond, 1))
	if redo.State != connectors.Collecting || redo.Pages != 12 || redo.Spec.Cursor != vmSecond.Format(time.RFC3339) {
		t.Errorf("the replacement re-collects the day from its start %+v", redo)
	}
	if held := w.checkpoint(vmhistory.StreamSamples); held.Collection != redo.Spec.ID || !held.To.Equal(vmSecond.Add(12*time.Hour)) {
		t.Errorf("the checkpoint %+v", held)
	}
	atMostOneRunningPerSubject(t, w, "w1")
}

func TestASecondWorkspaceKeepsItsOwnCollectionsAndCheckpoints(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmFirstDay, 7)
	defer w.close()
	w.bindVCenter("w2", "conn-vc", vmFirstDay)
	w.vm()
	id := dayID(vmhistory.StreamSamples, vmSecond)
	if _, err := w.s.connectors.Collection("w2", id); !errors.Is(err, connectors.ErrNotFound) {
		t.Fatalf("a run of w1 started a w2 collection: %v", err)
	}
	if _, err := w.s.vmHistory.registry.CheckpointOf("w2", vmSource, vmhistory.StreamSamples); !errors.Is(err, vmhistory.ErrNotFound) {
		t.Fatalf("a w2 checkpoint before its run: %v", err)
	}
	if err := w.s.connectors.Abandon("w1", id, connectors.ByOperator); err != nil {
		t.Fatal(err)
	}
	w.at(vmSecond.Add(6*time.Hour + 20*time.Minute))
	if got, err := w.vmAs("w2", "conn-vc"); err != nil || streamOf(got, vmhistory.StreamSamples).Windows != 30 {
		t.Fatalf("the w2 run %+v %v", got, err)
	}
	other := w.viewIn("w2", id)
	if other.State != connectors.Collecting || other.Pages != 6 || other.Subject.WorkspaceID != "w2" {
		t.Errorf("the w2 day beside an abandoned w1 day %+v", other)
	}
	held, err := w.s.vmHistory.registry.CheckpointOf("w2", vmSource, vmhistory.StreamSamples)
	if err != nil || !held.To.Equal(vmSecond.Add(6*time.Hour)) || held.Rebased {
		t.Errorf("the w2 checkpoint %+v %v", held, err)
	}
	if mine := w.checkpoint(vmhistory.StreamSamples); !mine.To.Equal(vmSecond.Add(10 * time.Hour)) {
		t.Errorf("the w1 checkpoint moved %+v", mine)
	}
	port := vmCollections{registry: w.s.connectors}
	if mine, theirs := port.Standing("w1", id), port.Standing("w2", id); mine != vmhistory.Unavailable || theirs != vmhistory.Running {
		t.Errorf("standings of one id in two workspaces %s %s", mine, theirs)
	}
	if _, err := w.s.connectors.Collection("w2", dayCollectionID("conn-vc", vmhistory.StreamSamples, vmSecond, 2)); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("w2 re-collected after a w1 abandonment: %v", err)
	}
}

func TestARefusedWindowLeavesItsArtifactUnavailable(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(collectDay+2*time.Hour), nil).vcenter(vmSecond, 7)
	defer w.close()
	w.s.vmCollector.halt = func(step string, stream vmhistory.Stream, _ time.Time) bool {
		return step == "checkpoint" && stream == vmhistory.StreamInventory
	}
	w.vm()
	w.s.vmCollector.halt = nil
	held := vmhistory.Counter{ID: "host-a:power.energy.summation:psu-1", Asset: "host-a", Unit: "kJ", MaxGap: 900, Quantity: vmhistory.QuantityEnergy, Kind: vmhistory.KindInterval,
		Role: vmhistory.RolePrimary, Interval: 300}
	if _, err := w.s.vmHistory.registry.ApplyWindow("w1", vmSource, vmhistory.Window{ID: "seed", Collection: "seed", Artifact: "seed", Facts: []vmhistory.Fact{{Record: 1, Counter: &held}}}); err != nil {
		t.Fatal(err)
	}
	if samples := streamOf(w.vm(), vmhistory.StreamSamples); samples.Stopped != vmWindowRefused {
		t.Fatalf("%+v", samples)
	}
	artifact := vmPlan{stream: vmhistory.StreamSamples, from: vmSecond, collection: dayID(vmhistory.StreamSamples, vmSecond)}.artifactID()
	view, err := w.s.chargeProducer.intake.Artifact("w1", artifact)
	if err != nil || !view.Unavailable {
		t.Errorf("the refused window's artifact %+v %v", view, err)
	}
}

func TestVMDayCollectionsAreKeptFromEviction(t *testing.T) {
	w := mustStart(t, t.TempDir()+"/d", vmSecond.Add(10*time.Hour+20*time.Minute), nil).vcenter(vmSecond, 7)
	defer w.close()
	if !w.s.collectionReferenced("w1", dayID(vmhistory.StreamSamples, vmSecond)) || w.s.collectionReferenced("w1", "costs") {
		t.Error("the eviction keep for vm days")
	}
}
