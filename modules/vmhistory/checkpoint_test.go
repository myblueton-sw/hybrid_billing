package vmhistory

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

func mark(stream Stream, fromHour, toHour int) Checkpoint {
	return Checkpoint{Stream: stream, From: at(fromHour), To: at(toHour), Collection: "col-1"}
}

func TestACheckpointAdvancesOnlyFromItsEnd(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	if _, err := h.r.PutCheckpoint("ws1", "vc-1", mark(StreamSamples, 0, 1)); err != ErrNotFound {
		t.Fatalf("a checkpoint before the workspace is admitted: %v", err)
	}
	for range 2 {
		if err := h.r.Admit("ws1"); err != nil {
			t.Fatal(err)
		}
	}
	if h.r.Admitted() != 1 {
		t.Fatalf("admitted %d", h.r.Admitted())
	}
	if _, err := h.r.CheckpointOf("ws1", "vc-1", StreamSamples); err != ErrNotFound {
		t.Fatalf("no checkpoint yet: %v", err)
	}
	for name, given := range map[string]Checkpoint{
		"an unknown stream":   alter(mark(StreamSamples, 0, 1), func(c *Checkpoint) { c.Stream = "metrics" }),
		"an empty window":     mark(StreamSamples, 1, 1),
		"a reversed window":   mark(StreamSamples, 2, 1),
		"longer than a day":   mark(StreamSamples, 0, 25),
		"no collection":       alter(mark(StreamSamples, 0, 1), func(c *Checkpoint) { c.Collection = "" }),
		"a fractional second": alter(mark(StreamSamples, 0, 1), func(c *Checkpoint) { c.To = c.To.Add(time.Millisecond) }),
	} {
		if _, err := h.r.PutCheckpoint("ws1", "vc-1", given); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	first := mark(StreamSamples, 0, 1)
	if changed, err := h.r.PutCheckpoint("ws1", "vc-1", first); err != nil || !changed {
		t.Fatalf("the first checkpoint: %v %v", changed, err)
	}
	written := journal.count()
	if changed, err := h.r.PutCheckpoint("ws1", "vc-1", first); err != nil || changed || journal.count() != written {
		t.Errorf("a repeated checkpoint: %v %v", changed, err)
	}
	for name, given := range map[string]Checkpoint{
		"a gap":         mark(StreamSamples, 2, 3),
		"going back":    mark(StreamSamples, 0, 2),
		"an overlap":    alter(mark(StreamSamples, 0, 2), func(c *Checkpoint) { c.From = at(0).Add(30 * time.Minute) }),
		"another start": mark(StreamSamples, 0, 1),
	} {
		if name == "another start" {
			given.Collection = "col-2"
		}
		if _, err := h.r.PutCheckpoint("ws1", "vc-1", given); err != ErrRejected {
			t.Errorf("%s: %v", name, err)
		}
	}
	expired := alter(mark(StreamSamples, 1, 2), func(c *Checkpoint) { c.Expired = true })
	if changed, err := h.r.PutCheckpoint("ws1", "vc-1", expired); err != nil || !changed {
		t.Fatalf("an expired window: %v %v", changed, err)
	}
	if held, err := h.r.CheckpointOf("ws1", "vc-1", StreamSamples); err != nil || held != expired {
		t.Errorf("the checkpoint %+v %v", held, err)
	}
	if listed, err := h.r.ExpiredWindows("ws1", "vc-1", StreamSamples); err != nil || !slices.Equal(listed, []Checkpoint{expired}) {
		t.Errorf("expired windows %+v %v", listed, err)
	}
	if _, err := h.r.CheckpointOf("ws1", "vc-1", StreamEvents); err != ErrNotFound {
		t.Errorf("another stream shares the checkpoint: %v", err)
	}
	if _, err := h.r.CheckpointOf("ws2", "vc-1", StreamSamples); err != ErrNotFound {
		t.Errorf("another workspace sees the checkpoint: %v", err)
	}
	if listed, err := h.r.ExpiredWindows("ws2", "vc-1", StreamSamples); err != nil || len(listed) != 0 {
		t.Errorf("another workspace sees expired windows: %v %v", listed, err)
	}
	r, again, err := restart(t, h.clock, journal.ops(t), journalSettings(), Ports{})
	if err != nil || r.state() != h.r.state() || again.count() != 0 {
		t.Fatalf("the replay: %v", err)
	}
	ops := journal.ops(t)
	if _, _, err := restart(t, h.clock, append(ops, ops[len(ops)-1]), journalSettings(), Ports{}); err == nil {
		t.Error("a repeated checkpoint record replays")
	}
}

func TestACheckpointIsRefusedBeforeItsJournalBudgetIsPassed(t *testing.T) {
	settings := journalSettings()
	h, journal := journaled(t, settings, Ports{Collections: collections{}})
	if err := h.r.Admit("ws1"); err != nil {
		t.Fatal(err)
	}
	h.r.mu.Lock()
	h.r.settings.WorkspaceBytes = h.r.spent["ws1"] + 10
	h.r.mu.Unlock()
	written := journal.count()
	if _, err := h.r.PutCheckpoint("ws1", "vc-1", mark(StreamEvents, 0, 1)); err != ErrCapacity || journal.count() != written {
		t.Fatalf("a checkpoint past the budget: %v", err)
	}
	if _, err := h.r.CheckpointOf("ws1", "vc-1", StreamEvents); err != ErrNotFound {
		t.Errorf("a refused checkpoint is held: %v", err)
	}
	journal.fail = true
	h.r.mu.Lock()
	h.r.settings.WorkspaceBytes = 1 << 29
	h.r.mu.Unlock()
	if _, err := h.r.PutCheckpoint("ws1", "vc-1", mark(StreamEvents, 0, 1)); err != ErrJournal || !h.r.Failed() {
		t.Fatalf("a failed append: %v", err)
	}
	if err := h.r.Admit("ws2"); err != ErrJournal {
		t.Errorf("an admission after a failed append: %v", err)
	}
}

func TestInventoryItemsBecomeAssetFacts(t *testing.T) {
	created := october.Add(-day)
	items := []SourceAsset{
		{ID: "host-a", Kind: Host, InstanceUUID: "4c4c4544-0041-3010-8000-0000000000a1", Created: created},
		{ID: "vm-1", Kind: VM, InstanceUUID: "not-a-uuid", Created: created.Add(time.Hour)},
		{ID: "bad id", Kind: VM, Created: created},
		{ID: "vm-2", Kind: "switch", Created: created},
	}
	got := InventoryFacts(items, []int{2, 3, 4, 5})
	if len(got.Facts) != 2 || got.Skipped[SkipNotFormed] != 2 {
		t.Fatalf("%+v", got)
	}
	if a := got.Facts[0]; a.Record != 2 || a.Asset.ID != "host-a" || a.Asset.InstanceUUID == "" || a.Asset.Revision != 1 || len(a.Asset.Origins) != 0 {
		t.Errorf("%+v", a.Asset)
	}
	if a := got.Facts[1]; a.Record != 3 || a.Asset.InstanceUUID != "" || !a.Asset.Created.Equal(created.Add(time.Hour)) {
		t.Errorf("%+v", a.Asset)
	}
	if short := InventoryFacts(items, []int{2}); len(short.Facts) != 1 {
		t.Errorf("records shorter than items: %+v", short)
	}
}

func TestSampleItemsFollowTheProfileLabels(t *testing.T) {
	h, _ := journaled(t, journalSettings(), Ports{Collections: collections{}})
	window := Window{ID: "inv", Collection: "col-1", Artifact: "art-1", Facts: []Fact{{Record: 1, Asset: &Asset{ID: "host-a", Kind: Host, Created: october.Add(-day), Revision: 1}},
		{Record: 2, Asset: &Asset{ID: "vm-1", Kind: VM, Created: october.Add(-day), Revision: 1}}}}
	if _, err := h.r.ApplyWindow("ws1", "vc-1", window); err != nil {
		t.Fatal(err)
	}
	energy := func(hour int, instance, value string) SourceSample {
		return SourceSample{Asset: "host-a", Counter: "power.energy.summation", Unit: "J", Instance: instance, Interval: 300, At: at(hour), Value: value}
	}
	items := []SourceSample{
		energy(1, "psu-1", "105075"),
		energy(2, "psu-1", "105100"),
		energy(2, "psu-1", "1"),
		energy(3, "psu-2", "99"),
		{Asset: "host-a", Counter: "power.power.average", Unit: "W", Interval: 300, At: at(1), Value: "350.25"},
		{Asset: "vm-1", Counter: "cpu.usagemhz.average", Unit: "MHz", Interval: 300, At: at(1), Value: "2400.5"},
		{Asset: "host-a", Counter: "power.energy.summation", Unit: "kWh", Interval: 300, At: at(1), Value: "1"},
		{Asset: "host-a", Counter: "power.energy.summation", Unit: "J", Interval: 20, At: at(1), Value: "1"},
		{Asset: "host-a", Counter: "sys.uptime", Unit: "s", Interval: 300, At: at(1), Value: "1"},
		{Asset: "vm-9", Counter: "cpu.usagemhz.average", Unit: "MHz", Interval: 300, At: at(1), Value: "1"},
		{Asset: "host-z", Counter: "power.energy.summation", Unit: "J", Interval: 300, At: at(1), Value: "1"},
		energy(1, "psu-1", "1"),
	}
	items[len(items)-1].At = at(1).Add(time.Minute)
	records := make([]int, len(items))
	for index := range records {
		records[index] = index + 10
	}
	got, err := h.r.SampleFacts("ws1", "vc-1", items, records)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{SkipNotFormed: 2, SkipNotCollected: 3, SkipUnitDiffers: 1, SkipIntervalDiffers: 1, SkipUnlabelled: 1, SkipAssetUnknown: 1}
	for reason, count := range want {
		if got.Skipped[reason] != count {
			t.Errorf("%s %d: %v", reason, got.Skipped[reason], got.Skipped)
		}
	}
	if !slices.Equal(got.Unknown, []string{"host-z"}) || len(got.Facts) != 4 {
		t.Fatalf("%+v", got)
	}
	meter := got.Facts[0].Counter
	if meter == nil || meter.ID != "host-a:power.energy.summation:psu-1" || meter.Quantity != QuantityEnergy || meter.Kind != KindInterval || meter.Role != RolePrimary ||
		meter.Interval != 300 || meter.MaxGap != 900 || meter.Unit != "J" || got.Facts[0].Record != 10 {
		t.Errorf("%+v", got.Facts[0])
	}
	if series := got.Facts[1].Series; series == nil || len(series.Samples) != 2 || series.Samples[1].Record != 11 || series.Samples[1].Value != "105100" {
		t.Errorf("%+v", got.Facts[1])
	}
	if got.Facts[2].Counter.ID != "host-a:power.energy.summation:psu-2" {
		t.Errorf("a replaced meter keeps its counter: %+v", got.Facts[2])
	}
	applied := Window{ID: "s1", Collection: "col-1", Artifact: "art-2", Facts: got.Facts}
	if changed, err := h.r.ApplyWindow("ws1", "vc-1", applied); err != nil || changed != 5 {
		t.Fatalf("the translated window: %d %v", changed, err)
	}
	repeated, err := h.r.SampleFacts("ws1", "vc-1", items, records)
	if err != nil || len(repeated.Facts) != 4 || repeated.Facts[0].Counter == nil || repeated.Facts[2].Counter == nil {
		t.Errorf("a held counter is not stated again: %+v %v", repeated, err)
	}
	if _, err := h.r.SampleFacts("ws1", "vc-1", items, records[:1]); err != ErrInvalid {
		t.Errorf("records shorter than items: %v", err)
	}
	if out, err := h.r.SampleFacts("ws2", "vc-1", items[:1], records[:1]); err != nil || out.Skipped[SkipAssetUnknown] != 1 || len(out.Unknown) != 1 {
		t.Errorf("another workspace knows the asset: %+v %v", out, err)
	}
}

func TestAProfileUnitChangeForAHeldCounterRefusesTheWindow(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	inventory := Window{ID: "inv", Collection: "col-1", Artifact: "art-1", Facts: []Fact{{Record: 1, Asset: &Asset{ID: "host-a", Kind: Host, Created: october.Add(-day), Revision: 1}}}}
	if _, err := h.r.ApplyWindow("ws1", "vc-1", inventory); err != nil {
		t.Fatal(err)
	}
	sample := func(hour int, unit, value string) []SourceSample {
		return []SourceSample{{Asset: "host-a", Counter: "power.energy.summation", Unit: unit, Instance: "psu-1", Interval: 300, At: at(hour), Value: value}}
	}
	first, err := h.r.SampleFacts("ws1", "vc-1", sample(1, "J", "105075"), []int{2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApplyWindow("ws1", "vc-1", Window{ID: "s1", Collection: "col-1", Artifact: "art-2", Facts: first.Facts}); err != nil {
		t.Fatal(err)
	}
	active, err := h.r.ActiveProfile()
	if err != nil {
		t.Fatal(err)
	}
	changed := active.Profile
	changed.Labels = append([]Label(nil), changed.Labels...)
	for index := range changed.Labels {
		if changed.Labels[index].Name == "power.energy.summation" {
			changed.Labels[index].Unit = "kJ"
		}
	}
	view, err := h.r.ProposeProfile(active.Version, changed, "alice")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveProfile(view.Version, "bob", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	later, err := h.r.SampleFacts("ws1", "vc-1", sample(2, "kJ", "106"), []int{2})
	if err != nil || len(later.Facts) != 2 || later.Facts[0].Counter == nil || later.Facts[0].Counter.Unit != "kJ" {
		t.Fatalf("the restated counter %+v %v", later, err)
	}
	written := journal.count()
	if _, err := h.r.ApplyWindow("ws1", "vc-1", Window{ID: "s2", Collection: "col-2", Artifact: "art-3", Facts: later.Facts}); err != ErrConflict || journal.count() != written {
		t.Errorf("new-unit samples under the held counter: %v", err)
	}
	readings, err := h.r.Readings("ws1", "vc-1", "host-a:power.energy.summation:psu-1", time.Time{}, 10)
	if err != nil || len(readings.Items) != 1 {
		t.Errorf("readings after the refused window %+v %v", readings, err)
	}
}

func TestARebasedCheckpointStartsAnotherCollectionElsewhere(t *testing.T) {
	h, journal := journaled(t, journalSettings(), Ports{Collections: collections{}})
	if err := h.r.Admit("ws1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.PutCheckpoint("ws1", "vc-1", mark(StreamSamples, 0, 5)); err != nil {
		t.Fatal(err)
	}
	rebased := func(fromHour, toHour int, collection string) Checkpoint {
		return alter(mark(StreamSamples, fromHour, toHour), func(c *Checkpoint) { c.Collection, c.Rebased = collection, true })
	}
	for name, given := range map[string]Checkpoint{
		"a rebase by the same collection": rebased(0, 1, "col-1"),
		"a jump without the rebase":       alter(mark(StreamSamples, 24, 25), func(c *Checkpoint) { c.Collection = "col-2" }),
		"a rebase that is not formed":     rebased(3, 2, "col-2"),
	} {
		if _, err := h.r.PutCheckpoint("ws1", "vc-1", given); err != ErrRejected && err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	back := rebased(0, 1, "col-2")
	if changed, err := h.r.PutCheckpoint("ws1", "vc-1", back); err != nil || !changed {
		t.Fatalf("a re-collection from the day start: %v %v", changed, err)
	}
	if _, err := h.r.PutCheckpoint("ws1", "vc-1", alter(mark(StreamSamples, 1, 2), func(c *Checkpoint) { c.Collection = "col-2" })); err != nil {
		t.Fatalf("the re-collection advances: %v", err)
	}
	ahead := rebased(48, 49, "col-3")
	if changed, err := h.r.PutCheckpoint("ws1", "vc-1", ahead); err != nil || !changed {
		t.Fatalf("a rebind past the checkpoint: %v %v", changed, err)
	}
	if held, err := h.r.CheckpointOf("ws1", "vc-1", StreamSamples); err != nil || held != ahead {
		t.Errorf("the checkpoint %+v %v", held, err)
	}
	r, _, err := restart(t, h.clock, journal.ops(t), journalSettings(), Ports{})
	if err != nil || r.state() != h.r.state() {
		t.Fatalf("the replay: %v", err)
	}
	plain, _ := json.Marshal(mark(StreamSamples, 0, 1))
	moved, _ := json.Marshal(back)
	if strings.Contains(string(plain), "rebased") || !strings.Contains(string(moved), `"rebased":true`) {
		t.Errorf("the rebase encoding %s %s", plain, moved)
	}
}
