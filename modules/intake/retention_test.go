package intake

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"
)

const day = 24 * time.Hour

func none(Held) bool { return false }

func (h *harness) evict(unsealed, retention time.Duration, keep func(Held) bool) Evicted {
	h.t.Helper()
	out, err := h.r.Evict(h.clock.at, unsealed, retention, keep)
	if err != nil {
		h.t.Fatalf("evict: %v", err)
	}
	return out
}

func (h *harness) fresh(at Subject) {
	h.t.Helper()
	sub := h.r.workspaces[at.WorkspaceID].subjects[at]
	if cached, made := sub.current(h.r.profile, h.r.limits.policy()), sub.picture(h.r.profile, h.r.limits.policy()); !reflect.DeepEqual(cached, made) {
		h.t.Fatalf("the cached picture differs from a fresh one")
	}
}

func TestUnsealedArtifactsAreEvictedAfterTheirPeriod(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD"), rec("k2", "2", "USD")}
	stale := original(t, "stale", "d1", 1, chunk, chunk)
	h.register(stale)
	h.stage(stale, chunk)
	h.register(base("empty", "d2", 1))
	if err := h.r.Abandon(october.WorkspaceID, "empty", Superseded); err != nil {
		t.Fatal(err)
	}
	other := october
	other.WorkspaceID = "ws2"
	kept := base("kept", "d1", 1)
	kept.Subject = other
	h.register(kept)
	if h.status(october).Staging != 1 {
		t.Fatalf("staging before eviction")
	}
	h.clock.advance(30*day - time.Second)
	if out := h.evict(30*day, 3650*day, none); out != (Evicted{}) {
		t.Fatalf("evicted before the period: %+v", out)
	}
	h.r.Register(func() Spec { s := base("late", "d3", 1); s.Subject = other; return s }())
	h.clock.advance(time.Second)
	if out := h.evict(30*day, 3650*day, none); out != (Evicted{Artifacts: 3}) {
		t.Fatalf("evicted %+v", out)
	}
	if view := h.status(october); view.Staging != 0 {
		t.Errorf("the cached picture kept an evicted artifact: %+v", view)
	}
	h.fresh(october)
	if h.r.records.Load() != 0 || h.r.workspaces["ws1"].records != 0 || h.r.artifacts.Load() != 1 {
		t.Errorf("records %d, artifacts %d", h.r.records.Load(), h.r.artifacts.Load())
	}
	if _, err := h.r.Artifact("ws2", "late"); err != nil {
		t.Errorf("a recent artifact of the second workspace: %v", err)
	}
	if _, err := h.r.Artifact("ws2", "kept"); !errors.Is(err, ErrEvicted) {
		t.Errorf("an old artifact of the second workspace: %v", err)
	}
	stone, err := h.r.Tombstone("ws1", "stale")
	if err != nil || stone.ID != "stale" || stone.Bytes != stale.Bytes || stone.State != Staging || !stone.Evicted.Equal(h.clock.at) {
		t.Errorf("tombstone %+v %v", stone, err)
	}
	if _, err := h.r.Tombstone("ws1", "never"); err != ErrNotFound {
		t.Errorf("a missing tombstone: %v", err)
	}
	if _, err := h.r.Tombstone("ws9", "stale"); err != ErrNotFound {
		t.Errorf("a tombstone in an unknown workspace: %v", err)
	}
	if _, _, err := h.r.Register(stale); err != ErrEvicted || !errors.Is(err, ErrRejected) {
		t.Errorf("re-registering a tombstoned id: %v", err)
	}
	if _, err := h.r.Stage("ws1", "stale", 2, chunk); err != ErrEvicted {
		t.Errorf("staging a tombstoned id: %v", err)
	}
	for name, call := range map[string]func() error{
		"staged":  func() error { _, err := h.r.Staged("ws1", "stale"); return err },
		"verify":  func() error { return h.r.Verify("ws1", "stale", claimOf(h.r, "ws1", "stale", digestOf("x"), "v", "e")) },
		"seal":    func() error { _, _, err := h.r.Seal("ws1", "stale"); return err },
		"abandon": func() error { return h.r.Abandon("ws1", "stale", Superseded) },
		"retire":  func() error { return h.r.Retire("ws1", "stale", Reissued) },
	} {
		if err := call(); err != ErrEvicted {
			t.Errorf("%s of a tombstoned id: %v", name, err)
		}
	}
	if len(h.r.workspaces["ws1"].documents["d1"].artifacts) != 0 {
		t.Errorf("the document kept an evicted artifact")
	}
}

func TestRetiredArtifactsAndSupersededManifestsFollowRetention(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Manifests = 2 })
	h.sealRows("a", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.publish(october, 0)
	if err := h.r.Retire("ws1", "a", Reissued); err != nil {
		t.Fatal(err)
	}
	h.sealRows("b", "d1", 2, []Record{rec("k1", "2", "USD")})
	h.publish(october, 1)
	h.clock.advance(3650 * day)
	held := func(item Held) bool { return item.Manifest == 1 }
	if out := h.evict(30*day, 3650*day, held); out != (Evicted{}) {
		t.Fatalf("a kept manifest and the artifact it names: %+v", out)
	}
	if out := h.evict(30*day, 3651*day, none); out != (Evicted{}) {
		t.Fatalf("evicted inside the retention period: %+v", out)
	}
	seen := []Held{}
	out := h.evict(30*day, 3650*day, func(item Held) bool { seen = append(seen, item); return false })
	if out != (Evicted{Artifacts: 1, Manifests: 1}) {
		t.Fatalf("evicted %+v", out)
	}
	want := []Held{{WorkspaceID: "ws1", Subject: october, Manifest: 1}, {WorkspaceID: "ws1", Subject: october, Artifact: "a", Bytes: digestOf("bytes", "a")}}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("asked %+v", seen)
	}
	view, err := h.r.Manifest(october, 1)
	if err != ErrEvicted || !view.Evicted || view.Number != 1 || view.Content == "" || view.Records != 1 {
		t.Errorf("an evicted manifest: %+v %v", view, err)
	}
	if _, err := h.r.Records(october, 1, 0, 1); err != ErrEvicted {
		t.Errorf("records of an evicted manifest: %v", err)
	}
	if latest, err := h.r.Manifest(october, 2); err != nil || latest.Evicted {
		t.Errorf("the latest manifest: %+v %v", latest, err)
	}
	if _, err := h.r.Artifact("ws1", "b"); err != nil {
		t.Errorf("a sealed artifact: %v", err)
	}
	h.sealRows("c", "d2", 1, []Record{rec("k2", "1", "USD")})
	if got := h.status(october).WouldRefuse; got != RefuseNone {
		t.Errorf("eviction did not free a manifest slot: %s", got)
	}
	h.publish(october, 2)
	if out := h.evict(30*day, 3650*day, none); out != (Evicted{}) {
		t.Errorf("a recent superseded manifest: %+v", out)
	}
	h.fresh(october)
}

func TestEvictionKeepsWhatIsNamedAndOriginalsOfKeptExtractions(t *testing.T) {
	h := newHarness(t, nil)
	h.register(scan("scan", "d1", 1))
	h.clock.advance(20 * day)
	chunk := []Record{rec("k1", "1", "USD")}
	h.register(derived(t, "ocr", "d1", 1, "scan", chunk))
	linked := base("linked", "d2", 1)
	linked.Collection = "col-1"
	h.register(linked)
	h.clock.advance(10 * day)
	byCollection := func(item Held) bool { return item.Collection == "col-1" }
	if out := h.evict(30*day, 3650*day, byCollection); out != (Evicted{}) {
		t.Fatalf("evicted %+v", out)
	}
	h.clock.advance(20 * day)
	if out := h.evict(30*day, 3650*day, byCollection); out != (Evicted{Artifacts: 2}) {
		t.Fatalf("evicted %+v", out)
	}
	if !h.r.References("ws1", "col-1") {
		t.Errorf("the named artifact was evicted")
	}
	h.fresh(october)
}

func TestEvictionRefusesMalformedCalls(t *testing.T) {
	h := newHarness(t, nil)
	for name, call := range map[string]func() error{
		"zero time": func() error { _, err := h.r.Evict(time.Time{}, day, day, none); return err },
		"unsealed":  func() error { _, err := h.r.Evict(start, 0, day, none); return err },
		"retention": func() error { _, err := h.r.Evict(start, day, 0, none); return err },
		"keep":      func() error { _, err := h.r.Evict(start, day, day, nil); return err },
		"unbuilt":   func() error { _, err := (&Registry{}).Evict(start, day, day, none); return err },
		"tombstone": func() error { _, err := h.r.Tombstone("ws1", ""); return err },
	} {
		if err := call(); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestADerivedRegistrationLeavesNoEmptyWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	s := derived(t, "ocr", "d1", 1, "scan", []Record{rec("k1", "1", "USD")})
	if _, _, err := h.r.Register(s); err != ErrNotFound {
		t.Fatalf("a derived artifact without a workspace: %v", err)
	}
	if len(h.r.workspaces) != 0 || h.r.artifacts.Load() != 0 {
		t.Errorf("workspaces %d, artifacts %d", len(h.r.workspaces), h.r.artifacts.Load())
	}
}

func TestFitsRefusesACapacityBelowWhatIsStored(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Manifests = 5 })
	h.sealRows("a", "d1", 1, []Record{rec("k1", "1", "USD"), rec("k2", "1", "USD")})
	h.publish(october, 0)
	h.sealRows("b", "d2", 1, []Record{rec("k3", "1", "USD")})
	h.publish(october, 1)
	exact := testLimits()
	exact.Artifacts, exact.Records, exact.Manifests, exact.TotalArtifacts, exact.TotalRecords = 2, 3, 2, 2, 3
	if err := h.r.Fits(exact); err != nil {
		t.Fatalf("limits equal to what is stored: %v", err)
	}
	for name, change := range map[string]func(*Limits){
		"artifacts":       func(l *Limits) { l.Artifacts = 1 },
		"records":         func(l *Limits) { l.Records = 2 },
		"manifests":       func(l *Limits) { l.Manifests = 1 },
		"total artifacts": func(l *Limits) { l.TotalArtifacts = 1 },
		"total records":   func(l *Limits) { l.TotalRecords = 2 },
	} {
		below := exact
		change(&below)
		if err := h.r.Fits(below); err != ErrLimit {
			t.Errorf("%s below what is stored: %v", name, err)
		}
	}
	invalid := exact
	invalid.Page = 0
	if err := h.r.Fits(invalid); err != ErrInvalid {
		t.Errorf("invalid limits: %v", err)
	}
}

func TestEvictionRunsBesideWritersInOtherWorkspaces(t *testing.T) {
	h := newHarness(t, nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for index := 0; index < 200; index++ {
			if _, err := h.r.Evict(start.Add(40*day), 30*day, 3650*day, none); err != nil {
				t.Errorf("evict: %v", err)
				return
			}
		}
	}()
	for index := 0; index < 200; index++ {
		s := base(fmt.Sprintf("a%d", index), "d1", 1)
		s.Subject.WorkspaceID = fmt.Sprintf("ws-%d", index%4)
		if _, _, err := h.r.Register(s); err != nil && !errors.Is(err, ErrEvicted) {
			t.Fatalf("register: %v", err)
		}
	}
	<-done
	h.evict(30*day, 3650*day, none)
	if _, err := h.r.Evict(start.Add(40*day), 30*day, 3650*day, none); err != nil || h.r.artifacts.Load() != 0 {
		t.Errorf("artifacts left %d: %v", h.r.artifacts.Load(), err)
	}
}

func TestStagingKeepsAnUploadFromExpiring(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD")}
	other := []Record{rec("k2", "1", "USD")}
	s := original(t, "slow", "d1", 1, chunk, other)
	h.register(s)
	h.clock.advance(29 * day)
	if _, err := h.r.Stage("ws1", "slow", 1, chunk); err != nil {
		t.Fatal(err)
	}
	if view := h.view("slow"); !view.Changed.Equal(h.clock.at) {
		t.Errorf("changed %v", view.Changed)
	}
	h.clock.advance(2 * day)
	if out := h.evict(30*day, 3650*day, none); out != (Evicted{}) {
		t.Fatalf("an upload still receiving chunks expired: %+v", out)
	}
	before := h.view("slow").Changed
	h.clock.advance(day)
	if _, err := h.r.Stage("ws1", "slow", 1, chunk); err != nil || !h.view("slow").Changed.Equal(before) {
		t.Errorf("a repeated chunk moved the change time: %v", err)
	}
}
