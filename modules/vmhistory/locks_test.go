package vmhistory

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestZeroWorkspacesAndPlacementsTakeTheProvisionalDefaults(t *testing.T) {
	h := newHarness(t, nil)
	if h.r.limits.Workspaces != DefaultWorkspaces || h.r.limits.Placements != DefaultPlacements || DefaultWorkspaces != 2 || DefaultPlacements != 2000 {
		t.Fatalf("%+v", h.r.limits)
	}
	for name, change := range map[string]func(*Limits){
		"negative workspaces": func(l *Limits) { l.Workspaces = -1 },
		"negative placements": func(l *Limits) { l.Placements = -1 },
	} {
		limits := testLimits()
		change(&limits)
		_, err := NewRegistry(limits, func() time.Time { return start })
		wantErr(t, err, ErrInvalid, name)
	}
	stated := newHarness(t, func(l *Limits) { l.Workspaces, l.Placements = 7, 9 })
	if stated.r.limits.Workspaces != 7 || stated.r.limits.Placements != 9 {
		t.Fatalf("%+v", stated.r.limits)
	}
}

func TestConcurrentFirstWritesAdmitExactlyTheWorkspaceCap(t *testing.T) {
	for _, limit := range []int{1, 2, 5} {
		h := newHarness(t, func(l *Limits) { l.Workspaces = limit })
		var admitted, refused atomic.Int64
		var group sync.WaitGroup
		for index := 0; index < 40; index++ {
			group.Add(1)
			go func(index int) {
				defer group.Done()
				switch err := h.r.PutAsset(fmt.Sprintf("ws-%02d", index), "vc-1", machine("a")); err {
				case nil:
					admitted.Add(1)
				case ErrLimit:
					refused.Add(1)
				default:
					t.Errorf("workspace %d: %v", index, err)
				}
			}(index)
		}
		group.Wait()
		if admitted.Load() != int64(limit) || refused.Load() != int64(40-limit) || h.r.Admitted() != limit {
			t.Fatalf("cap %d admitted %d refused %d held %d", limit, admitted.Load(), refused.Load(), h.r.Admitted())
		}
	}
}

func TestTheWorkspaceCapCountsOnlyWorkspacesThatHoldASource(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Workspaces = 1 })
	future := machine("a")
	future.Created = start.Add(time.Hour)
	wantErr(t, h.r.PutAsset("ws9", "vc-1", future), ErrRejected, "a future asset in a new workspace")
	wantErr(t, second(h.r.Assets("ws9", "vc-1", "", 1)), ErrNotFound, "a read of an unknown workspace")
	wantErr(t, second(h.r.Held("ws9")), nil, "held of an unknown workspace")
	if h.r.Admitted() != 0 || h.r.dump() != "" {
		t.Fatalf("refusals admitted a workspace: %d %q", h.r.Admitted(), h.r.dump())
	}
	h.asset(machine("a"))
	before := h.r.dump()
	wantErr(t, h.r.PutAsset("ws2", "vc-1", machine("a")), ErrLimit, "a second workspace")
	wantErr(t, h.r.PutAsset("ws2", "vc-1", future), ErrRejected, "a future asset is refused before the cap")
	h.unchanged(before, "refused workspaces")
	if err := h.r.PutAsset("ws1", "vc-2", machine("a")); err != nil {
		t.Fatalf("a second source in an admitted workspace: %v", err)
	}
}

func TestWorkspacesWriteInParallelWithoutSharingState(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Workspaces, l.Readings, l.Batch = 4, 400, 10 })
	var group sync.WaitGroup
	for _, ws := range []string{"ws1", "ws2", "ws3", "ws4"} {
		group.Add(1)
		go func(ws string) {
			defer group.Done()
			if err := h.r.PutAsset(ws, "vc-1", machine("a")); err != nil {
				t.Errorf("%s asset: %v", ws, err)
				return
			}
			if _, err := h.r.PutCounter(ws, "vc-1", hb200(Counter{Origins: delivery(), ID: "c", Asset: "a", Unit: "kWh", MaxGap: 3600})); err != nil {
				t.Errorf("%s counter: %v", ws, err)
				return
			}
			for hour := 0; hour < 100; hour++ {
				if _, err := h.r.PutReadings(ws, "vc-1", "c", []Reading{rd(hour, fmt.Sprint(hour), 1)}); err != nil {
					t.Errorf("%s reading %d: %v", ws, hour, err)
					return
				}
				if _, err := h.r.Usage(ws, "vc-1", "a", at(0), at(hour+1)); err != nil {
					t.Errorf("%s usage: %v", ws, err)
					return
				}
			}
		}(ws)
	}
	group.Wait()
	for _, ws := range []string{"ws1", "ws2", "ws3", "ws4"} {
		held, err := h.r.Held(ws)
		if err != nil || held != (Held{Sources: 1, Assets: 1, Counters: 1, Readings: 100}) {
			t.Errorf("%s holds %+v %v", ws, held, err)
		}
	}
	var unbuilt Registry
	var missing *Registry
	for _, r := range []*Registry{&unbuilt, missing} {
		wantErr(t, second(r.Held("ws1")), ErrInvalid, "held")
		if r.Admitted() != 0 {
			t.Fatal("an unbuilt registry admitted workspaces")
		}
	}
	wantErr(t, second(h.r.Held("a b")), ErrInvalid, "a malformed workspace")
}
