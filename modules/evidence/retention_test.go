package evidence

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/retention"
)

var (
	system  = retention.Actor{ID: "evidence-service", Kind: retention.KindSystem}
	placer  = retention.Actor{ID: "legal-1", Kind: retention.KindHuman}
	firstP  = retention.Actor{ID: "admin-1", Kind: retention.KindHuman}
	secondP = retention.Actor{ID: "admin-2", Kind: retention.KindHuman}
)

type p04 struct {
	t testing.TB
	r *retention.Registry
}

func newP04(t testing.TB, clock *testClock) *p04 {
	t.Helper()
	r, err := retention.NewRegistry(clock.read)
	if err != nil {
		t.Fatal(err)
	}
	return &p04{t: t, r: r}
}

func (p *p04) register(workspaceID, id string, kind Kind, at time.Time) RetentionRef {
	p.t.Helper()
	ref := RetentionArtifact(workspaceID, id, kind)
	if err := p.r.Register(retention.Artifact{ID: ref.ID, Class: ref.Class, Tenants: []string{ref.Tenant}, Anchor: at, Stores: []string{"evidence-product"}}, system); err != nil {
		p.t.Fatalf("register %s/%s: %v", workspaceID, id, err)
	}
	return ref
}

func (p *p04) standing(ref RetentionRef) (bool, error) {
	view, err := p.r.Standing(ref.ID)
	if err != nil {
		return false, err
	}
	return view.Held, nil
}

func (p *p04) snapshot(ref RetentionRef) (bool, error) {
	var holds []ExternalHold
	for _, view := range p.r.HoldsCovering(ref.Class) {
		holds = append(holds, ExternalHold{ID: view.Hold.ID, Released: view.Released, Artifacts: view.Hold.Artifacts, Tenants: view.Hold.Tenants, Classes: view.Hold.Classes})
	}
	return len(Covering(ref, holds)) > 0, nil
}

func (p *p04) hold(x retention.Hold) {
	p.t.Helper()
	if _, err := p.r.PlaceHold(x, placer); err != nil {
		p.t.Fatalf("p04 hold %s: %v", x.ID, err)
	}
}

func (p *p04) release(id string) {
	p.t.Helper()
	proposal, err := p.r.Propose(retention.Change{Kind: retention.ChangeRelease, Release: retention.Release{Hold: id, Reason: "matter closed"}}, firstP)
	if err != nil {
		p.t.Fatal(err)
	}
	if _, err := p.r.Approve(proposal.Number, secondP, retention.Impact{}); err != nil {
		p.t.Fatal(err)
	}
}

func (h *harness) mirror(p *p04, workspaceID string) {
	h.t.Helper()
	h.r.mu.RLock()
	ws := h.r.workspaces[workspaceID]
	h.r.mu.RUnlock()
	ws.mu.Lock()
	specs := make([]ArtifactSpec, 0, len(ws.artifacts))
	for _, held := range ws.artifacts {
		specs = append(specs, held.spec)
	}
	ws.mu.Unlock()
	for _, spec := range specs {
		p.register(workspaceID, spec.ID, spec.Kind, start)
	}
}

func TestEvidenceArtifactsMapToARetentionTenantAndArtifact(t *testing.T) {
	a := RetentionArtifact("ws1", "art-1", SourceOriginal)
	if a != RetentionArtifact("ws1", "art-1", SourceOriginal) || a.Tenant != "ws1" || a.Class != RetentionSource || !strings.HasPrefix(a.ID, "evidence:") || len(a.ID) > 128 {
		t.Fatalf("%+v", a)
	}
	if other := RetentionArtifact("ws2", "art-1", SourceOriginal); other.ID == a.ID || other.Tenant != "ws2" {
		t.Fatalf("the workspace is part of the mapping: %+v", other)
	}
	if left, right := RetentionArtifact("a:b", "c", Result), RetentionArtifact("a", "b:c", Result); left.ID == right.ID {
		t.Fatal("the mapping is ambiguous")
	}
	for _, kind := range kinds {
		want := RetentionFinal
		if kind == SourceOriginal || kind == SourceExtraction {
			want = RetentionSource
		}
		if got := RetentionArtifact("ws1", "x", kind).Class; got != want {
			t.Fatalf("%s: %s", kind, got)
		}
	}
	if got := RetentionArtifact("ws1", "x", Kind("source_extraction")).Class; got != RetentionSource {
		t.Fatal(got)
	}
	long := strings.Repeat("w", 128)
	clock := &testClock{at: start}
	p := newP04(t, clock)
	p.register(long, strings.Repeat("a", 128), Result, start)
}

func TestExternalHoldCoversAsRetentionDoes(t *testing.T) {
	random := rand.New(rand.NewSource(19104))
	tenants := []string{"ws1", "ws2"}
	classes := []string{RetentionFinal, RetentionSource}
	pick := func(list []string) []string {
		var out []string
		for _, value := range list {
			if random.Intn(2) == 0 {
				out = append(out, value)
			}
		}
		return out
	}
	for round := 0; round < 300; round++ {
		clock := &testClock{at: start}
		p := newP04(t, clock)
		var refs []RetentionRef
		for _, ws := range tenants {
			refs = append(refs, p.register(ws, "a1", SourceOriginal, start), p.register(ws, "a2", Result, start))
		}
		hold := retention.Hold{ID: fmt.Sprintf("p%d", round), Owner: "legal", Reason: "dispute", Tenants: pick(tenants)}
		if len(hold.Tenants) > 0 {
			hold.Classes = pick(classes)
		}
		for _, ref := range refs {
			if random.Intn(4) == 0 {
				hold.Artifacts = append(hold.Artifacts, ref.ID)
			}
		}
		if len(hold.Artifacts)+len(hold.Tenants) == 0 {
			continue
		}
		sortStrings(hold.Artifacts)
		p.hold(hold)
		external := ExternalHold{ID: hold.ID, Artifacts: hold.Artifacts, Tenants: hold.Tenants, Classes: hold.Classes}
		for _, ref := range refs {
			want, err := p.standing(ref)
			if err != nil || external.Covers(ref) != want {
				t.Fatalf("round %d %+v %+v: covers %v, retention %v %v", round, hold, ref, external.Covers(ref), want, err)
			}
			if len(hold.Artifacts) == 0 {
				if got, _ := p.snapshot(ref); got != want {
					t.Fatalf("round %d: the HoldsCovering snapshot filtered by tenant gives %v, retention %v", round, got, want)
				}
			}
		}
		external.Released = true
		for _, ref := range refs {
			if external.Covers(ref) {
				t.Fatal("a released hold covers")
			}
		}
	}
}

func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func TestHoldsCoveringAloneIgnoresTheTenant(t *testing.T) {
	clock := &testClock{at: start}
	p := newP04(t, clock)
	mine := p.register("ws1", "a1", Result, start)
	p.register("ws2", "a1", Result, start)
	p.hold(retention.Hold{ID: "p1", Owner: "legal", Reason: "dispute", Tenants: []string{"ws2"}, Classes: []string{RetentionFinal}})
	if views := p.r.HoldsCovering(mine.Class); len(views) != 1 {
		t.Fatalf("HoldsCovering returns the hold of another tenant: %+v", views)
	}
	if held, _ := p.snapshot(mine); held {
		t.Fatal("a hold of ws2 covers an artifact of ws1")
	}
	if held, _ := p.standing(mine); held {
		t.Fatal("retention itself agrees")
	}
}

func TestAP04HoldBlocksEvidencePurgeShorteningAndDeletion(t *testing.T) {
	for _, mode := range []string{"standing", "snapshot"} {
		t.Run(mode, func(t *testing.T) {
			clock := &testClock{at: start}
			p := newP04(t, clock)
			config := DefaultConfig()
			config.Held = p.standing
			if mode == "snapshot" {
				config.Held = p.snapshot
			}
			r, err := NewConfiguredRegistry(testLimits(), clock.read, newBook(), config)
			if err != nil {
				t.Fatal(err)
			}
			h := &harness{t: t, r: r, clock: clock}
			h.mistaken()
			h.register(art("loose", Document, product("loose")))
			other := art("b1-res", Result, product("ws2-b1-res"))
			other.WorkspaceID = "ws2"
			h.register(other)
			h.mirror(p, "ws1")
			h.mirror(p, "ws2")
			p.hold(retention.Hold{ID: "p-other", Owner: "legal", Reason: "dispute", Tenants: []string{"ws2"}})
			preview, err := h.r.ShortenPreview("ws1", "b1")
			if err != nil {
				t.Fatal(err)
			}
			if got := h.inspect("b1"); got.External != ExternalNone {
				t.Fatalf("a hold of another tenant reaches ws1: %+v", got)
			}
			p.hold(retention.Hold{ID: "p1", Owner: "legal", Reason: "dispute", Tenants: []string{"ws1"}, Classes: []string{RetentionFinal}})
			inspection := h.inspect("b1")
			if !inspection.Protected || inspection.External != ExternalHeld || len(inspection.Holds) != 0 {
				t.Fatalf("%+v", inspection)
			}
			before := h.r.dump()
			wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), preview)), UnderHold, "shortening under a P04 hold")
			deletion, err := h.r.DeleteArtifact("ws1", "loose", DeletedBy)
			wantRefusal(t, err, UnderHold, "deleting under a P04 hold")
			if len(deletion.Tokens) != 0 {
				t.Fatal(deletion)
			}
			h.unchanged(before, "refusals under a P04 hold")
			clock.advance(400 * day)
			wantErr(t, h.r.Purge("ws1", "b1", PurgeRetentionEnded), ErrRejected, "purge under a P04 hold after retention")
			if got := h.inspect("b1"); !got.Protected {
				t.Fatal("protected by the P04 hold alone")
			}
			p.release("p1")
			if err := h.r.Purge("ws1", "b1", PurgeRetentionEnded); err != nil {
				t.Fatalf("after the release: %v", err)
			}
			if _, err := h.r.DeleteArtifact("ws1", "loose", DeletedBy); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAP04HoldOnOneArtifactBlocksItsBundles(t *testing.T) {
	clock := &testClock{at: start}
	p := newP04(t, clock)
	config := DefaultConfig()
	config.Held = p.standing
	r, _ := NewConfiguredRegistry(testLimits(), clock.read, newBook(), config)
	h := &harness{t: t, r: r, clock: clock}
	h.mistaken()
	h.mirror(p, "ws1")
	p.hold(retention.Hold{ID: "p1", Owner: "legal", Reason: "dispute", Artifacts: []string{RetentionArtifact("ws1", "b1-pol", Policy).ID}})
	preview, _ := h.r.ShortenPreview("ws1", "b1")
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), preview)), UnderHold, "a P04 hold on one item")
	if got := h.inspect("b2"); got.External != ExternalNone {
		t.Fatalf("b2 names none of the held artifacts: %+v", got)
	}
}

func TestAnUnknownP04AnswerFailsClosed(t *testing.T) {
	clock := &testClock{at: start}
	config := DefaultConfig()
	config.Held = func(RetentionRef) (bool, error) { return false, errors.New("retention unavailable") }
	r, _ := NewConfiguredRegistry(testLimits(), clock.read, newBook(), config)
	h := &harness{t: t, r: r, clock: clock}
	h.mistaken()
	h.register(art("loose", Document, product("loose")))
	preview, _ := h.r.ShortenPreview("ws1", "b1")
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), preview)), HoldUnknown, "shorten")
	wantRefusal(t, second7(h.r.DeleteArtifact("ws1", "loose", DeletedBy)), HoldUnknown, "delete")
	clock.advance(400 * day)
	wantErr(t, h.r.Purge("ws1", "b1", PurgedBy), ErrRejected, "purge")
	if got := h.inspect("b1"); got.External != ExternalUnknown || !got.Protected {
		t.Fatalf("%+v", got)
	}
}

func second7(_ Deletion, err error) error { return err }

func TestTheP04HookRunsWithoutTheWorkspaceLock(t *testing.T) {
	clock := &testClock{at: start}
	var r *Registry
	calls := 0
	config := DefaultConfig()
	config.Held = func(ref RetentionRef) (bool, error) {
		calls++
		_, err := r.Exposed(ref.Tenant)
		return false, err
	}
	r, _ = NewConfiguredRegistry(testLimits(), clock.read, newBook(), config)
	h := &harness{t: t, r: r, clock: clock}
	h.mistaken()
	done := make(chan struct{})
	go func() {
		defer close(done)
		preview, _ := r.ShortenPreview("ws1", "b1")
		r.Shorten("ws1", "b1", pair(), preview)
		r.Inspect("ws1", "b2")
		r.Purge("ws1", "b2", PurgedBy)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the hook was called under the workspace lock")
	}
	if calls == 0 {
		t.Fatal("the hook was not called")
	}
}

func TestWorkspacesDoNotShareCurrentScopeOrCorrections(t *testing.T) {
	h := newHarness(t, nil)
	h.confirm(targeted("b1", "t1", h.set("b1")))
	mirror := func(id string) ArtifactSpec {
		spec := art(id, roles[strings.SplitN(id, "-", 2)[1]], product("ws2-"+id))
		spec.WorkspaceID = "ws2"
		return spec
	}
	var items []Item
	for _, name := range []string{"src", "man", "map", "att", "pol", "eng", "res"} {
		spec := mirror("c1-" + name)
		h.register(spec)
		items = append(items, Item{spec.Kind, spec.ID})
	}
	theirs := targeted("c1", "t1", items)
	theirs.WorkspaceID = "ws2"
	theirs.RetainUntil = start.Add(day)
	h.confirm(theirs)
	if got, err := h.r.Current("ws2", "t1"); err != nil || got != "c1" {
		t.Fatalf("%s %v", got, err)
	}
	if got := h.current("t1"); got != "b1" {
		t.Fatal(got)
	}
	cross := targeted("b2", "t1", h.set("b2"))
	cross.Supersedes, cross.Correction = "c1", Recalculated
	if out, err := h.r.Confirm(cross); err != ErrRejected || codes(out.Reasons) != "supersede_unknown::c1" {
		t.Fatalf("%s %v", codes(out.Reasons), err)
	}
	wantErr(t, second3(h.r.ShortenPreview("ws1", "c1")), ErrNotFound, "a preview in another workspace")
	if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}}); err != nil {
		t.Fatal(err)
	}
	if got := h.inspect("b1").Holds; !reflect.DeepEqual(got, []string{"h1"}) {
		t.Fatal(got)
	}
	theirView, err := h.r.Inspect("ws2", "c1")
	if err != nil || len(theirView.Holds) != 0 {
		t.Fatalf("a scope hold of ws1 reaches ws2: %+v %v", theirView, err)
	}
	h.clock.advance(2 * day)
	if err := h.r.Purge("ws2", "c1", PurgedBy); err != nil {
		t.Fatalf("ws2 is not held by ws1: %v", err)
	}
	wantErr(t, second6(h.r.RecordCopyFailure("ws2", "h1", "c1-src")), ErrNotFound, "a hold of another workspace")
}

func TestConcurrentScopeHoldsCorrectionsAndPurges(t *testing.T) {
	for round := 0; round < 20; round++ {
		h := newHarness(t, func(l *Limits) { l.Bundles = 200; l.Artifacts = 2000 })
		short := targeted("b0", "t0", h.set("b0"))
		short.RetainUntil = start.Add(day)
		h.confirm(short)
		for index := 1; index <= 4; index++ {
			spec := targeted(fmt.Sprintf("b%d", index), "t1", h.set(fmt.Sprintf("b%d", index)))
			if index > 1 {
				spec.Supersedes, spec.Correction = fmt.Sprintf("b%d", index-1), Recalculated
			}
			h.confirm(spec)
		}
		h.clock.advance(2 * day)
		var wg sync.WaitGroup
		var holdErr, purgeErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, holdErr = h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}})
		}()
		go func() {
			defer wg.Done()
			purgeErr = h.r.Purge("ws1", "b0", PurgedBy)
		}()
		wg.Wait()
		view, _ := h.r.Bundle("ws1", "b0")
		if holdErr != nil || (purgeErr == nil) != (view.State == Purged) || purgeErr != nil && purgeErr != ErrRejected {
			t.Fatalf("round %d: %v %v %+v", round, holdErr, purgeErr, view)
		}
		ids := []string{"b1", "b2", "b3", "b4"}
		prepared := map[int][]BundleSpec{}
		for worker := 0; worker < 4; worker++ {
			for step := 0; step < 20; step++ {
				id := fmt.Sprintf("w%d-%d", worker, step)
				ids = append(ids, id)
				prepared[worker] = append(prepared[worker], targeted(id, "t1", h.set(id)))
			}
		}
		var group sync.WaitGroup
		for worker := 0; worker < 4; worker++ {
			group.Add(1)
			go func(specs []BundleSpec) {
				defer group.Done()
				for _, spec := range specs {
					current, err := h.r.Current("ws1", "t1")
					if err != nil {
						continue
					}
					spec.Supersedes, spec.Correction = current, WrongItems
					h.r.Confirm(spec)
				}
			}(prepared[worker])
		}
		group.Wait()
		currents, superseded := 0, map[string]string{}
		for _, id := range ids {
			view, err := h.r.Bundle("ws1", id)
			if err != nil {
				continue
			}
			if view.Current {
				currents++
			}
			if next := view.Superseded.New; next != "" {
				if other, taken := superseded[next]; taken {
					t.Fatalf("round %d: %s and %s are both superseded by %s", round, other, id, next)
				}
				superseded[next] = id
			}
		}
		if current, _ := h.r.Current("ws1", "t1"); currents != 1 || superseded[current] == "" {
			t.Fatalf("round %d: %d current bundles for one target, current %s", round, currents, current)
		}
	}
}
