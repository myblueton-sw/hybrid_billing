package intake

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var vmDay = Subject{WorkspaceID: "ws1", Provider: "synthetic-vcenter", Scope: "samples", Period: "2026-11-12", Purpose: PurposeVMHistory}

func windowSpec(id string) Spec {
	return Spec{ID: id, Subject: vmDay, Document: "window:" + id, Kind: LocatorKeys, Revision: 1, Bytes: digestOf("window", id), Role: Original, Holds: Empty,
		Size: 400, Expanded: 400, Location: "collector:" + id, Collection: "vc-day", Scan: NotRun, Syntax: Passed, Bodies: NotRun,
		Uploader: Actor{ID: "system:collector", Kind: System}}
}

func windowed(t *testing.T, windows int) *harness {
	t.Helper()
	return newHarness(t, func(l *Limits) { l.VMHistoryArtifacts, l.Artifacts, l.TotalArtifacts = windows, 2, 2 })
}

func TestTheVMHistoryPurposeIsItsOwnSubject(t *testing.T) {
	if PurposeVMHistory != "vm_history" || !vmDay.valid() {
		t.Fatalf("the purpose %q", PurposeVMHistory)
	}
	for _, purpose := range []string{"vm", "VM_HISTORY", "vm_history ", "documents"} {
		other := vmDay
		other.Purpose = purpose
		if other.valid() {
			t.Errorf("purpose %q is valid", purpose)
		}
	}
	for _, entry := range []string{"", EntryTotal, EntryLine} {
		if vmDay.admits(entry) {
			t.Errorf("a window subject admits the entry %q", entry)
		}
	}
	if !october.admits("") || october.admits(EntryLine) || !documents.admits(EntryLine) {
		t.Error("the cost and document entries changed")
	}
}

func TestAWindowArtifactIsRowlessAndFromTheCollector(t *testing.T) {
	h := windowed(t, 4)
	state, reasons, err := h.r.Register(windowSpec("w-00"))
	if err != nil || state != Rejected || !slices.Equal(reasons, []string{ScanNotRun, BodiesNotRun}) {
		t.Fatalf("a window as the collector registers it: %s %v %v", state, reasons, err)
	}
	view := h.view("w-00")
	if view.Spec.Subject != vmDay || view.Link == nil || view.Link.Collection != "vc-day" || view.Rows != 0 || view.Spec.Holds != Empty {
		t.Errorf("the window artifact: %+v", view)
	}
	for name, change := range map[string]func(*Spec){
		"rows":               func(s *Spec) { s.Holds = Rows },
		"awaiting":           func(s *Spec) { s.Holds = AwaitingExtraction },
		"chunks":             func(s *Spec) { s.Chunks = 1 },
		"rows counted":       func(s *Spec) { s.Rows = 1 },
		"sums":               func(s *Spec) { s.Sums = map[string]string{"USD": "0"} },
		"totals":             func(s *Spec) { s.Totals = CallerComputed },
		"event keys":         func(s *Spec) { s.Kind = EventKeys },
		"derived":            func(s *Spec) { s.Role, s.Holds, s.Original, s.Method = Derived, "", "w-00", "parse:v1" },
		"a human uploader":   func(s *Spec) { s.Uploader = Actor{ID: "ann", Kind: Human} },
		"a connection":       func(s *Spec) { s.Uploader = Actor{ID: "conn-vc", Kind: Connection} },
		"no collection":      func(s *Spec) { s.Collection = "" },
		"an extractor":       func(s *Spec) { s.Extractor = Actor{ID: "x", Kind: System} },
		"a sender":           func(s *Spec) { s.Sender = "vCenter" },
		"a recipient":        func(s *Spec) { s.Recipient = "MSP" },
		"an original number": func(s *Spec) { s.OriginalNumber = "1" },
		"stated totals":      func(s *Spec) { s.StatedTotals = map[string]string{"USD": "0"} },
		"no size":            func(s *Spec) { s.Size = 0 },
	} {
		given := windowSpec("w-bad")
		change(&given)
		if _, _, err := h.r.Register(given); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	h.links.set("gone", Link{})
	missing := windowSpec("w-gone")
	missing.Collection = "gone"
	if _, _, err := h.r.Register(missing); !errors.Is(err, ErrNotFound) {
		t.Errorf("a window of a collection connectors does not know: %v", err)
	}
	if _, err := h.r.Publish(vmDay, 0); !errors.Is(err, ErrRejected) {
		t.Errorf("a window subject published a manifest: %v", err)
	}
	if err := h.r.MarkUnavailable("ws1", "w-00"); err != nil || !h.view("w-00").Unavailable {
		t.Errorf("the window bytes are not marked unavailable: %v", err)
	}
	again, _, err := h.r.Register(windowSpec("w-00"))
	if err != nil || again != Rejected {
		t.Errorf("a repeated window: %s %v", again, err)
	}
	cost := windowSpec("w-00")
	cost.Subject.Purpose = PurposeCost
	cost.Sender, cost.Recipient, cost.OriginalNumber, cost.StatedTotals = "a", "b", "c", map[string]string{"USD": "0"}
	cost.Uploader = Actor{ID: "ann", Kind: Human}
	cost.Collection = ""
	if _, _, err := h.r.Register(cost); !errors.Is(err, ErrConflict) {
		t.Errorf("the same id under the cost purpose: %v", err)
	}
	if !h.r.References("ws1", "vc-day") {
		t.Error("the window artifact does not reference its collection")
	}
}

func TestWindowArtifactsHaveTheirOwnCap(t *testing.T) {
	h := windowed(t, 3)
	for _, id := range []string{"w-0", "w-1", "w-2"} {
		h.register(windowSpec(id))
	}
	if _, _, err := h.r.Register(windowSpec("w-3")); !errors.Is(err, ErrLimit) {
		t.Errorf("a fourth window under a cap of three: %v", err)
	}
	h.register(base("c-0", "d0", 1))
	h.register(base("c-1", "d1", 1))
	if _, _, err := h.r.Register(base("c-2", "d2", 1)); !errors.Is(err, ErrLimit) {
		t.Errorf("a third cost artifact under a cap of two: %v", err)
	}
	other := windowSpec("w-other")
	other.Subject.WorkspaceID = "ws2"
	h.register(other)
	if err := h.r.Fits(h.r.limits); err != nil {
		t.Errorf("the stored state does not fit its own limits: %v", err)
	}
	lowered := h.r.limits
	lowered.VMHistoryArtifacts = 2
	if err := h.r.Fits(lowered); !errors.Is(err, ErrLimit) {
		t.Errorf("three windows fit a cap of two: %v", err)
	}
	unset := newHarness(t, nil)
	if _, _, err := unset.r.Register(windowSpec("w-0")); !errors.Is(err, ErrLimit) {
		t.Errorf("a window without a configured cap: %v", err)
	}
	if err := unset.r.Fits(Limits{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("empty limits: %v", err)
	}
	negative := testLimits()
	negative.VMHistoryArtifacts = -1
	if negative.valid() {
		t.Error("a negative window cap is valid")
	}
}

func TestWindowArtifactsAreNotEvictedAndReplay(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, func(l *Limits) { l.VMHistoryArtifacts = 5 }, journal)
	h.register(windowSpec("w-0"))
	h.register(windowSpec("w-1"))
	if err := h.r.MarkUnavailable("ws1", "w-1"); err != nil {
		t.Fatal(err)
	}
	h.clock.at = h.clock.at.Add(400 * 24 * time.Hour)
	if out := h.evict(time.Hour, 30*24*time.Hour, func(Held) bool { return false }); out.Artifacts != 0 {
		t.Errorf("a window artifact was evicted before vmhistory can keep it: %+v", out)
	}
	encoded, err := json.Marshal(journal.ops)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"VMHistoryArtifacts":5`) || !strings.Contains(string(encoded), `"Purpose":"vm_history"`) {
		t.Errorf("the journal does not carry the window cap and purpose: %s", encoded)
	}
	again := restarted(t, func(l *Limits) { l.VMHistoryArtifacts = 5 }, journal, h.clock.at)
	for _, id := range []string{"w-0", "w-1"} {
		if got, want := again.view(id), h.view(id); got.State != want.State || got.Spec.Subject != vmDay || got.Digest != want.Digest {
			t.Errorf("%s replayed as %+v", id, got)
		}
	}
	if _, _, err := again.r.Register(windowSpec("w-2")); err != nil {
		t.Errorf("a window after the replay: %v", err)
	}
	small := &memoryJournal{ops: append([]Op(nil), journal.ops...)}
	clock := &testClock{at: h.clock.at}
	r, err := NewRegistry(func() Limits { l := testLimits(); l.VMHistoryArtifacts = 1; return l }(), testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.UseLinker(&fakeLinker{answers: map[string]Link{}}); err != nil {
		t.Fatal(err)
	}
	if err := r.Restore(small.ops, small); !errors.Is(err, ErrJournal) {
		t.Errorf("a lowered window cap below what is stored: %v", err)
	}
}
