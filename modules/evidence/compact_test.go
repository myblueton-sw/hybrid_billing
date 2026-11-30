package evidence

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
	"time"
)

func (h *harness) settle(id string) {
	h.t.Helper()
	out, err := h.r.DeleteArtifact("ws1", id, DeletedBy)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, made := range out.Tokens {
		if err := h.r.ConsumeDeletion("ws1", id, made); err != nil {
			h.t.Fatal(err)
		}
	}
}

func TestDeletionTokens(t *testing.T) {
	h := newHarness(t, nil)
	h.register(art("a1", Policy, product("a1")))
	if _, err := h.r.AddCustody("ws1", "a1", product("a1-b")); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.AddCustody("ws1", "a1", remote("a1", start.Add(day))); err != nil {
		t.Fatal(err)
	}
	h.r.ReportLoss("ws1", "a1", Product, "store:a1-b", Corrupted)
	early := DeletionToken{Location: "store:a1", Token: "guess"}
	wantErr(t, h.r.ConsumeDeletion("ws1", "a1", early), ErrRejected, "a token before deletion")
	out, err := h.r.DeleteArtifact("ws1", "a1", DeletedBy)
	if err != nil || len(out.Tokens) != 2 || out.Tokens[0].Location != "store:a1" || out.Tokens[1].Location != "store:a1-b" || out.Tokens[0].Token == out.Tokens[1].Token {
		t.Fatalf("one token per product instance, the lost one included: %+v %v", out, err)
	}
	again, _ := h.r.DeleteArtifact("ws1", "a1", DeletedBy)
	if !reflect.DeepEqual(again.Tokens, out.Tokens) {
		t.Fatal("a repeated deletion returns the unused tokens")
	}
	for name, bad := range map[string]DeletionToken{
		"a guessed token":  {Location: "store:a1", Token: "guess"},
		"another location": {Location: "store:a1-b", Token: out.Tokens[0].Token},
		"a remote":         {Location: "bucket:a1", Token: out.Tokens[0].Token},
	} {
		wantErr(t, h.r.ConsumeDeletion("ws1", "a1", bad), ErrRejected, name)
	}
	wantErr(t, h.r.ConsumeDeletion("ws1", "a1", DeletionToken{Location: "store:a1"}), ErrInvalid, "an empty token")
	wantErr(t, h.r.ConsumeDeletion("ws1", "zz", out.Tokens[0]), ErrNotFound, "an unknown artifact")
	if err := h.r.ConsumeDeletion("ws1", "a1", out.Tokens[0]); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.ConsumeDeletion("ws1", "a1", out.Tokens[0]), ErrConflict, "a token used twice")
	if again, _ := h.r.DeleteArtifact("ws1", "a1", DeletedBy); !reflect.DeepEqual(again.Tokens, out.Tokens[1:]) {
		t.Fatalf("%+v", again.Tokens)
	}
	h.register(art("r1", Policy, remote("r1", time.Time{})))
	if out, _ := h.r.DeleteArtifact("ws1", "r1", DeletedBy); len(out.Tokens) != 0 {
		t.Fatal("a remote instance got a token")
	}
}

func TestCompactionTurnsEndedRecordsIntoTombstones(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("b1")
	h.confirm(bundleSpec2("b1", start.Add(day), items))
	h.register(art("gone", Policy, product("gone")))
	h.register(art("unsettled", Policy, product("unsettled")))
	h.settle("gone")
	h.r.DeleteArtifact("ws1", "unsettled", DeletedBy)
	if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Bundles: []string{"b1"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ReleaseHold("ws1", "h1", MatterClosed); err != nil {
		t.Fatal(err)
	}
	gap := GapSpec{WorkspaceID: "ws1", ID: "g1", Customer: "cust-1", Period: "2026-10", Role: Policy, Reason: CaptureFailed, Owner: "o", Path: "p"}
	h.r.RecordGap(gap)
	bound := gap
	bound.ID, bound.Customer = "g2", "cust-2"
	h.r.RecordGap(bound)
	h.register(art("late", Policy, product("late")))
	wantErr(t, h.r.CloseGap("ws1", "g1", "late"), nil, "close g1")
	h.clock.advance(2 * day)
	if err := h.r.Purge("ws1", "b1", PurgeRetentionEnded); err != nil {
		t.Fatal(err)
	}
	keep := h.set("b2")
	spec := bundleSpec("b2", keep)
	spec.Customer = "cust-2"
	h.confirm(spec)
	wantErr(t, h.r.CloseGap("ws1", "g2", "late"), nil, "close g2")

	h.clock.advance(29 * day)
	if out, err := h.r.Compact(); err != nil || out != (Compaction{Artifacts: 1, Holds: 1, Gaps: 1}) {
		t.Fatalf("only records ended for the record days compact: %+v %v", out, err)
	}
	h.clock.advance(2 * day)
	if out, err := h.r.Compact(); err != nil || out != (Compaction{Bundles: 1}) {
		t.Fatalf("%+v %v", out, err)
	}
	if out, err := h.r.Compact(); err != nil || out != (Compaction{}) {
		t.Fatalf("a second pass compacts nothing: %+v %v", out, err)
	}
	for name, err := range map[string]error{
		"register again":   second(h.r.Register(art("gone", Policy, product("gone")))),
		"register another": second(h.r.Register(art("gone", Mapping, remote("x", time.Time{})))),
		"custody":          second(h.r.AddCustody("ws1", "gone", remote("x", time.Time{}))),
		"loss":             second(h.r.ReportLoss("ws1", "gone", Product, "store:gone", Corrupted)),
		"delete again":     second(h.r.DeleteArtifact("ws1", "gone", DeletedBy)),
		"token":            h.r.ConsumeDeletion("ws1", "gone", DeletionToken{Location: "store:gone", Token: "T"}),
		"confirm again":    second(h.r.Confirm(bundleSpec2("b1", start.Add(day), items))),
		"extend":           second(h.r.Extend("ws1", "b1", start.Add(900*day))),
		"purge again":      h.r.Purge("ws1", "b1", PurgeRetentionEnded),
		"hold again":       second(h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Bundles: []string{"b2"}})),
		"release again":    h.r.ReleaseHold("ws1", "h1", MatterClosed),
		"gap again":        second(h.r.RecordGap(gap)),
		"close again":      h.r.CloseGap("ws1", "g1", "late"),
	} {
		wantErr(t, err, ErrConflict, name)
	}
	for name, err := range map[string]error{"artifact": second(h.r.Artifact("ws1", "gone")), "bundle": second(h.r.Bundle("ws1", "b1")), "inspect": second(h.r.Inspect("ws1", "b1"))} {
		wantErr(t, err, ErrNotFound, name)
	}
	if out, err := h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws1", ID: "h2", Reason: "case", Bundles: []string{"b2", "b1"}}); err != ErrRejected || !reflect.DeepEqual(out.Positions, []int{1}) {
		t.Fatalf("a hold on a tombstoned bundle: %+v %v", out, err)
	}
	reused := append(h.set("b3")[:6], Item{Result, "gone"})
	refused, err := h.r.Confirm(bundleSpec("b3", reused))
	if err != ErrRejected || codes(refused.Reasons) != "deleted_artifact:result:gone" {
		t.Fatalf("%+v %v", refused, err)
	}
	if view, err := h.r.Artifact("ws1", "unsettled"); err != nil || view.State != Deleted {
		t.Fatal("an artifact with an unused deletion token was compacted")
	}
	if out := h.inspect("b2"); len(out.Bound) != 1 || out.Bound[0].ID != "g2" {
		t.Fatalf("a gap bound by a live bundle was compacted: %+v", out)
	}
	if err := h.r.CloseGap("ws1", "g2", "late"); err != nil {
		t.Fatal(err)
	}
	other := art("other", Policy, product("gone"))
	_, err = h.r.Register(other)
	wantErr(t, err, ErrConflict, "the location of a compacted artifact stays taken")
	elsewhere := art("gone", Policy, remote("gone", time.Time{}))
	elsewhere.WorkspaceID = "ws2"
	h.register(elsewhere)
	h.r.mu.RLock()
	count := h.r.tombstones
	h.r.mu.RUnlock()
	if count != 4 {
		t.Fatal(count)
	}
	ws := h.r.find("ws1")
	for id, held := range ws.bundles {
		for _, item := range held.entries {
			if held.state != Purged && item.artifact.state == Deleted {
				t.Fatalf("bundle %s names a deleted artifact", id)
			}
		}
	}
}

func TestCompactionFreesCapacity(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Artifacts = 2 })
	h.register(art("a1", Policy, product("a1")))
	h.register(art("a2", Policy, product("a2")))
	h.settle("a1")
	_, err := h.r.Register(art("a3", Policy, product("a3")))
	wantErr(t, err, ErrLimit, "full")
	h.clock.advance(30 * day)
	if out, err := h.r.Compact(); err != nil || out.Artifacts != 1 {
		t.Fatal(out, err)
	}
	h.register(art("a3", Policy, product("a3")))
}

func TestAFullTombstoneSetCompactsNothing(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Tombstones = 2 })
	for _, id := range []string{"a1", "a2", "a3"} {
		h.register(art(id, Policy, product(id)))
	}
	other := art("o1", Policy, product("o1"))
	other.WorkspaceID = "ws2"
	h.register(other)
	h.settle("a1")
	h.settle("a2")
	out, _ := h.r.DeleteArtifact("ws2", "o1", DeletedBy)
	h.r.ConsumeDeletion("ws2", "o1", out.Tokens[0])
	h.clock.advance(30 * day)
	before := h.r.dump()
	if out, err := h.r.Compact(); err != ErrLimit || out != (Compaction{}) {
		t.Fatal(out, err)
	}
	h.unchanged(before, "a refused compaction")
	fresh := newHarness(t, func(l *Limits) { l.Tombstones = 2 })
	for _, id := range []string{"a1", "a2", "a3"} {
		fresh.register(art(id, Policy, product(id)))
	}
	fresh.settle("a1")
	fresh.settle("a2")
	fresh.clock.advance(30 * day)
	if out, err := fresh.r.Compact(); err != nil || out.Artifacts != 2 {
		t.Fatal(out, err)
	}
	fresh.settle("a3")
	fresh.clock.advance(30 * day)
	before = fresh.r.dump()
	if _, err := fresh.r.Compact(); err != ErrLimit {
		t.Fatal(err)
	}
	fresh.unchanged(before, "a full tombstone set")
}

func TestRandomHistoriesNeverAcceptATombstonedIdentifier(t *testing.T) {
	random := rand.New(rand.NewSource(19101))
	for history := 0; history < 60; history++ {
		h := newHarness(t, func(l *Limits) {
			l.Workspaces = 2
			l.Artifacts = 12
			l.Bundles = 4
			l.Holds = 3
			l.Gaps = 4
			l.Tombstones = 40
			l.RecordDays = 5
		})
		buried := map[string]bool{}
		for step := 0; step < 150; step++ {
			ws := fmt.Sprintf("ws%d", random.Intn(2))
			a := fmt.Sprintf("a%d", random.Intn(10))
			b := fmt.Sprintf("b%d", random.Intn(4))
			switch roll := random.Intn(9); roll {
			case 0, 1:
				spec := art(a, Policy, product(ws+a))
				spec.WorkspaceID = ws
				_, err := h.r.Register(spec)
				if err == nil && buried[ws+"|"+join(artifactRecord, a)] {
					t.Fatalf("history %d step %d: tombstoned %s registered", history, step, a)
				}
			case 2:
				if out, err := h.r.DeleteArtifact(ws, a, DeletedBy); err == nil {
					for _, made := range out.Tokens {
						if random.Intn(4) > 0 {
							h.r.ConsumeDeletion(ws, a, made)
						}
					}
				}
			case 3:
				var items []Item
				for _, name := range []string{"src", "man", "map", "att", "pol", "eng", "res"} {
					id := fmt.Sprintf("%s-%s", b, name)
					spec := art(id, roles[name], product(ws+id))
					spec.WorkspaceID = ws
					h.r.Register(spec)
					items = append(items, Item{roles[name], id})
				}
				spec := bundleSpec2(b, h.clock.at.Add(day), items)
				spec.WorkspaceID = ws
				_, err := h.r.Confirm(spec)
				if err == nil && buried[ws+"|"+join(bundleRecord, b)] {
					t.Fatalf("history %d step %d: tombstoned bundle %s confirmed", history, step, b)
				}
			case 4:
				h.r.Purge(ws, b, PurgedBy)
			case 5:
				id := fmt.Sprintf("h%d", random.Intn(3))
				if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: ws, ID: id, Reason: "case", Bundles: []string{b}}); err == nil && buried[ws+"|"+join(holdRecord, id)] {
					t.Fatalf("history %d step %d: tombstoned hold %s placed", history, step, id)
				}
				h.r.ReleaseHold(ws, fmt.Sprintf("h%d", random.Intn(3)), MatterClosed)
			case 6:
				h.clock.advance(time.Duration(random.Intn(4)) * day)
			default:
				before := h.r.dump()
				out, err := h.r.Compact()
				if err == ErrLimit && out == (Compaction{}) {
					h.unchanged(before, "a refused compaction")
				}
				for _, name := range []string{"ws0", "ws1"} {
					ws := h.r.find(name)
					if ws == nil {
						continue
					}
					ws.mu.Lock()
					for key := range ws.tombs {
						buried[name+"|"+key] = true
					}
					for id, held := range ws.bundles {
						for _, item := range held.entries {
							if item.artifact.state == Deleted {
								ws.mu.Unlock()
								t.Fatalf("history %d step %d: bundle %s names a deleted artifact", history, step, id)
							}
						}
					}
					ws.mu.Unlock()
				}
				h.r.mu.RLock()
				count := h.r.tombstones
				h.r.mu.RUnlock()
				if count > 40 || count != len(buried) {
					t.Fatalf("history %d step %d: tombstones %d, seen %d", history, step, count, len(buried))
				}
			}
		}
	}
}
