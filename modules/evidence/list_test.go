package evidence

import (
	"fmt"
	"strings"
	"testing"
)

func TestListsPageOneWorkspaceInOrderWithTotals(t *testing.T) {
	h := newHarness(t, nil)
	for _, id := range []string{"b3", "b1", "b2"} {
		h.confirm(bundleSpec(id, h.set(id)))
	}
	other := art("far", Document, product("far"))
	other.WorkspaceID = "ws2"
	h.register(other)
	if _, err := h.r.PlaceHold(HoldSpec{WorkspaceID: "ws1", ID: "h2", Reason: "matter", Placer: "p1", Bundles: []string{"b1"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.PlaceHold(HoldSpec{WorkspaceID: "ws1", ID: "h1", Reason: "matter", Placer: "p1", Scope: Scope{Customer: "cust-1", Period: "2026-10"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ReleaseHold("ws1", "h1", PlacedInError); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"g2", "g1"} {
		if _, err := h.r.RecordGap(GapSpec{WorkspaceID: "ws1", ID: id, Customer: "cust-1", Period: "2026-10", Role: Result, Reason: CaptureFailed, Owner: "o", Path: "later"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.r.CloseGap("ws1", "g1", "b1-res"); err != nil {
		t.Fatal(err)
	}
	first, total, err := h.r.BundleIDs("ws1", 0, 2)
	if err != nil || total != 3 || strings.Join(first, ",") != "b1,b2" {
		t.Fatalf("first page %v %d %v", first, total, err)
	}
	rest, total, err := h.r.BundleIDs("ws1", 2, 5)
	if err != nil || total != 3 || strings.Join(rest, ",") != "b3" {
		t.Fatalf("second page %v %d %v", rest, total, err)
	}
	if beyond, total, err := h.r.BundleIDs("ws1", 9, 5); err != nil || total != 3 || len(beyond) != 0 {
		t.Fatalf("beyond the end %v %d %v", beyond, total, err)
	}
	if names, total, err := h.r.ArtifactIDs("ws2", 0, 5); err != nil || total != 1 || strings.Join(names, ",") != "far" {
		t.Fatalf("artifacts of ws2 %v %d %v", names, total, err)
	}
	if names, total, err := h.r.ArtifactIDs("ws1", 0, 5); err != nil || total != 21 || len(names) != 5 || names[0] != "b1-att" {
		t.Fatalf("artifacts of ws1 %v %d %v", names, total, err)
	}
	holds, total, err := h.r.HoldList("ws1", 0, 5)
	if err != nil || total != 2 || fmt.Sprintf("%s:%s:%s %s:%s:%v", holds[0].Spec.ID, holds[0].State, holds[0].Reason, holds[1].Spec.ID, holds[1].State, holds[1].Spec.Bundles) != "h1:released:placed_in_error h2:active:[b1]" {
		t.Fatalf("holds %+v %d %v", holds, total, err)
	}
	holds[1].Spec.Bundles[0] = "changed"
	if again, err := h.r.Hold("ws1", "h2"); err != nil || again.Spec.Bundles[0] != "b1" || again.Spec.Placer != "p1" {
		t.Fatalf("a hold view shares its list %+v %v", again, err)
	}
	gaps, total, err := h.r.GapList("ws1", 0, 5)
	if err != nil || total != 2 || fmt.Sprintf("%s:%s:%s %s:%s", gaps[0].Spec.ID, gaps[0].State, gaps[0].Artifact, gaps[1].Spec.ID, gaps[1].State) != "g1:closed:b1-res g2:open" {
		t.Fatalf("gaps %+v %d %v", gaps, total, err)
	}
	if gap, err := h.r.Gap("ws1", "g2"); err != nil || gap.Spec.Owner != "o" || gap.State != GapOpen {
		t.Fatalf("gap %+v %v", gap, err)
	}
	for name, err := range map[string]error{
		"hold of ws2": func() error { _, err := h.r.Hold("ws2", "h2"); return err }(),
		"gap of ws2":  func() error { _, err := h.r.Gap("ws2", "g1"); return err }(),
		"hold of ws9": func() error { _, err := h.r.Hold("ws9", "h2"); return err }(),
		"gap of ws9":  func() error { _, err := h.r.Gap("ws9", "g1"); return err }(),
	} {
		if err != ErrNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, read := range map[string]func() (int, error){
		"bundles":   func() (int, error) { names, total, err := h.r.BundleIDs("ws2", 0, 5); return len(names) + total, err },
		"holds":     func() (int, error) { rows, total, err := h.r.HoldList("ws2", 0, 5); return len(rows) + total, err },
		"gaps":      func() (int, error) { rows, total, err := h.r.GapList("ws9", 0, 5); return len(rows) + total, err },
		"artifacts": func() (int, error) { names, total, err := h.r.ArtifactIDs("ws9", 0, 5); return len(names) + total, err },
	} {
		if n, err := read(); err != nil || n != 0 {
			t.Errorf("%s of an empty or unknown workspace: %d %v", name, n, err)
		}
	}
}

func TestListsRefuseMalformedPages(t *testing.T) {
	h := newHarness(t, nil)
	for name, err := range map[string]error{
		"negative after":   func() error { _, _, err := h.r.BundleIDs("ws1", -1, 1); return err }(),
		"no limit":         func() error { _, _, err := h.r.HoldList("ws1", 0, 0); return err }(),
		"over the page":    func() error { _, _, err := h.r.GapList("ws1", 0, 6); return err }(),
		"bad workspace":    func() error { _, _, err := h.r.ArtifactIDs("ws 1", 0, 1); return err }(),
		"bad hold":         func() error { _, err := h.r.Hold("ws1", ""); return err }(),
		"bad gap":          func() error { _, err := h.r.Gap("", "g1"); return err }(),
		"an unbuilt store": func() error { _, _, err := (&Registry{}).BundleIDs("ws1", 0, 1); return err }(),
	} {
		if err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestListsSkipCompactedRecords(t *testing.T) {
	h := newHarness(t, nil)
	h.confirm(bundleSpec("b1", h.set("b1")))
	if _, err := h.r.PlaceHold(HoldSpec{WorkspaceID: "ws1", ID: "h1", Reason: "matter", Placer: "p1", Bundles: []string{"b1"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ReleaseHold("ws1", "h1", MatterClosed); err != nil {
		t.Fatal(err)
	}
	h.clock.advance(31 * day)
	if _, err := h.r.Compact(); err != nil {
		t.Fatal(err)
	}
	if rows, total, err := h.r.HoldList("ws1", 0, 5); err != nil || total != 0 || len(rows) != 0 {
		t.Fatalf("a compacted hold is listed %+v %d %v", rows, total, err)
	}
	if _, err := h.r.Hold("ws1", "h1"); err != ErrNotFound {
		t.Fatalf("a compacted hold is read %v", err)
	}
	if names, total, err := h.r.BundleIDs("ws1", 0, 5); err != nil || total != 1 || names[0] != "b1" {
		t.Fatalf("the live bundle %v %d %v", names, total, err)
	}
}
