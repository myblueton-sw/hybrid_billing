package evidence

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func issued(h *harness, spec ArtifactSpec) ArtifactSpec {
	h.book.issue(spec.WorkspaceID, spec.ID, spec.Digest, spec.Custody.Location, spec.Custody.Receipt)
	return spec
}

func TestRegisterAcceptsOnlyReceiptsTheStoreIssued(t *testing.T) {
	h := newHarness(t, nil)
	h.book.strict = true
	spec := art("a1", Policy, product("a1"))
	before := h.r.dump()
	_, err := h.r.Register(spec)
	wantErr(t, err, ErrRejected, "a receipt the store never issued")
	h.unchanged(before, "a forged receipt")
	if h.r.find("ws1") != nil {
		t.Fatal("a refused registration created a workspace")
	}
	for name, change := range map[string]func(*ArtifactSpec){
		"another workspace": func(s *ArtifactSpec) { s.WorkspaceID = "ws2" },
		"another artifact":  func(s *ArtifactSpec) { s.ID = "a2" },
		"another digest":    func(s *ArtifactSpec) { s.Digest = digestOf("other") },
		"another location":  func(s *ArtifactSpec) { s.Custody.Location = "store:elsewhere" },
	} {
		other := spec
		change(&other)
		issued(h, other)
		_, err = h.r.Register(spec)
		wantErr(t, err, ErrRejected, "a receipt issued for "+name)
		h.unchanged(before, "a receipt issued for "+name)
	}
	asked := h.book.count()
	h.register(issued(h, spec))
	if h.book.count() != asked+1 {
		t.Fatal("the store was not asked once")
	}
	asked = h.book.count()
	h.book.issued = map[string]bool{}
	h.register(spec)
	conflicting := spec
	conflicting.Version = "v2"
	_, err = h.r.Register(conflicting)
	wantErr(t, err, ErrConflict, "a conflicting repeat")
	if h.book.count() != asked {
		t.Fatal("a repeat or a conflict asked the store")
	}
	h.register(art("a3", Policy, remote("a3", time.Time{})))
	if h.book.count() != asked {
		t.Fatal("a remote custody asked the store")
	}
}

func TestAddCustodyAcceptsOnlyReceiptsTheStoreIssued(t *testing.T) {
	h := newHarness(t, nil)
	h.book.strict = true
	spec := art("a1", Policy, remote("a1", time.Time{}))
	h.register(spec)
	copy := product("a1")
	for _, other := range [][4]string{{"ws2", "a1", spec.Digest, copy.Location}, {"ws1", "a2", spec.Digest, copy.Location}, {"ws1", "a1", digestOf("x"), copy.Location}, {"ws1", "a1", spec.Digest, "store:x"}} {
		h.book.issue(other[0], other[1], other[2], other[3], copy.Receipt)
	}
	before := h.r.dump()
	_, err := h.r.AddCustody("ws1", "a1", copy)
	wantErr(t, err, ErrRejected, "a forged copy")
	h.unchanged(before, "a forged copy")
	asked := h.book.count()
	_, err = h.r.AddCustody("ws1", "zz", copy)
	wantErr(t, err, ErrNotFound, "an unknown artifact")
	_, err = h.r.AddCustody("ws9", "a1", copy)
	wantErr(t, err, ErrNotFound, "an unknown workspace")
	if h.book.count() != asked {
		t.Fatal("the store was asked about an artifact that does not exist")
	}
	h.book.issue("ws1", "a1", spec.Digest, copy.Location, copy.Receipt)
	if _, err := h.r.AddCustody("ws1", "a1", copy); err != nil {
		t.Fatal(err)
	}
	asked = h.book.count()
	if _, err := h.r.AddCustody("ws1", "a1", copy); err != nil || h.book.count() != asked {
		t.Fatalf("a repeated copy: %v", err)
	}
	mirror := remote("mirror", start.Add(day))
	if _, err := h.r.AddCustody("ws1", "a1", mirror); err != ErrRejected || h.book.count() != asked+1 {
		t.Fatalf("an unattested remote copy: %v", err)
	}
	h.book.attest("ws1", "a1", spec.Digest, spec.Size, mirror)
	asked = h.book.count()
	if _, err := h.r.AddCustody("ws1", "a1", mirror); err != nil || h.book.count() != asked+1 {
		t.Fatalf("a verified remote copy is confirmed once: %v", err)
	}
}

func TestAnotherWorkspaceCannotProbeATakenLocation(t *testing.T) {
	h := newHarness(t, nil)
	h.book.strict = true
	mine := issued(h, art("a1", Engine, product("shared")))
	h.register(mine)
	theirs := mine
	theirs.WorkspaceID = "ws2"
	_, err := h.r.Register(theirs)
	wantErr(t, err, ErrRejected, "another workspace presenting a receipt of ws1")
	h.register(issued(h, art("a2", Engine, remote("a2", time.Time{}))))
	_, err = h.r.AddCustody("ws1", "a2", mine.Custody)
	wantErr(t, err, ErrRejected, "another artifact presenting the receipt of a1")
	h.register(issued(h, art("a3", Engine, product("a3"))))
	stolen := issued(h, ArtifactSpec{WorkspaceID: "ws1", ID: "a2", Kind: Engine, Version: "v1", Digest: digestOf("bytes", "a2"), Size: 10, Custody: Custody{Kind: Product, Location: "store:a3", Receipt: "receipt:a2"}})
	_, err = h.r.AddCustody("ws1", "a2", stolen.Custody)
	wantErr(t, err, ErrConflict, "a store receipt for a location already held")
}

func TestWorkspaceLimit(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Workspaces = 2 })
	h.book.strict = true
	forged := art("a1", Policy, product("a1"))
	forged.WorkspaceID = "ws2"
	h.register(art("a1", Policy, remote("a1", time.Time{})))
	_, err := h.r.Register(forged)
	wantErr(t, err, ErrRejected, "forged in a new workspace")
	for _, read := range []error{second(h.r.Artifact("ws3", "a1")), second(h.r.Inspect("ws3", "b")), second(h.r.Bundle("ws3", "b")), h.r.Purge("ws3", "b", PurgedBy), h.r.ReleaseHold("ws3", "h", MatterClosed)} {
		wantErr(t, read, ErrNotFound, "a write or read on an absent workspace")
	}
	if listed, err := h.r.Exposed("ws3"); err != nil || listed.Total != 0 {
		t.Fatal(listed, err)
	}
	if tx, err := h.r.Begin("ws3"); err != nil {
		t.Fatal(err)
	} else {
		tx.Abort()
	}
	second := art("a1", Policy, remote("a1", time.Time{}))
	second.WorkspaceID = "ws2"
	h.register(second)
	before := h.r.dump()
	third := second
	third.WorkspaceID = "ws3"
	_, err = h.r.Register(third)
	wantErr(t, err, ErrLimit, "a third workspace")
	_, err = h.r.RecordGap(GapSpec{WorkspaceID: "ws3", ID: "g", Customer: "c", Period: "p", Role: Policy, Reason: CaptureFailed, Owner: "o", Path: "p"})
	wantErr(t, err, ErrLimit, "a gap in a third workspace")
	h.unchanged(before, "the workspace limit")
	if len(h.r.spaces()) != 2 {
		t.Fatal("reads or refusals created a workspace")
	}
	other := second
	other.ID = "a2"
	h.register(other)
}

func TestWorkspacesAreIsolated(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("b1")
	h.confirm(bundleSpec("b1", items))
	theirs := art("b1-pol", Policy, product("ws2-pol"))
	theirs.WorkspaceID = "ws2"
	h.register(theirs)
	view, _ := h.r.Artifact("ws2", "b1-pol")
	if view.Bundles != 0 || view.Spec.Custody.Location != "store:ws2-pol" {
		t.Fatalf("%+v", view)
	}
	for name, err := range map[string]error{
		"inspect":  second(h.r.Inspect("ws2", "b1")),
		"bundle":   second(h.r.Bundle("ws2", "b1")),
		"items":    second(h.r.Items("ws2", "b1", 0, 1)),
		"download": second(h.r.Download("ws2", "b1", Policy, "b1-pol")),
		"extend":   second(h.r.Extend("ws2", "b1", start.Add(900*day))),
		"purge":    h.r.Purge("ws2", "b1", PurgedBy),
		"hold":     second(h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws2", ID: "h1", Reason: "case", Bundles: []string{"b1"}})),
		"loss":     second(h.r.ReportLoss("ws2", "b1-src", Product, "store:b1-src", Corrupted)),
		"custody":  second(h.r.AddCustody("ws2", "b1-src", remote("x", time.Time{}))),
	} {
		wantErr(t, err, ErrNotFound, name)
	}
	if _, err := h.r.DeleteArtifact("ws2", "b1-pol", DeletedBy); err != nil {
		t.Fatalf("the artifact of ws2 is deleted although ws1 binds its namesake: %v", err)
	}
	if view, _ := h.r.Artifact("ws1", "b1-pol"); view.State != Registered || view.Bundles != 1 {
		t.Fatalf("%+v", view)
	}
	gap := GapSpec{WorkspaceID: "ws2", ID: "g1", Customer: "cust-1", Period: "2026-10", Role: SourceOriginal, Reason: CaptureFailed, Owner: "o", Path: "p"}
	if _, err := h.r.RecordGap(gap); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.CloseGap("ws2", "g1", "b1-src"), ErrNotFound, "closing with an artifact of ws1")
	if listed, _ := h.r.Gaps("ws1", "cust-1", "2026-10"); listed.Total != 0 {
		t.Fatal("a gap of ws2 shows in ws1")
	}
	if out := h.inspect("b1"); out.Open.Total != 0 {
		t.Fatal("a gap of ws2 is open on a bundle of ws1")
	}
	tokens, _ := h.r.DeleteArtifact("ws2", "b1-pol", DeletedBy)
	wantErr(t, h.r.ConsumeDeletion("ws1", "b1-pol", tokens.Tokens[0]), ErrRejected, "a token of ws2 used in ws1")
}

func TestOtherWorkspacesDoNotWaitOnAHeldWorkspace(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("b1")
	tx, err := h.r.Begin("ws1")
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Abort()
	if _, err := tx.Check(bundleSpec("b1", items)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		var items []Item
		for _, name := range []string{"src", "man", "map", "att", "pol", "eng", "res"} {
			spec := art("o-"+name, roles[name], product("o-"+name))
			spec.WorkspaceID = "ws2"
			if _, err := h.r.Register(spec); err != nil {
				done <- err
				return
			}
			items = append(items, Item{roles[name], spec.ID})
		}
		spec := bundleSpec("b1", items)
		spec.WorkspaceID = "ws2"
		steps := []error{
			second(h.r.Confirm(spec)), second(h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws2", ID: "h1", Reason: "case", Bundles: []string{"b1"}})),
			second(h.r.ReportLoss("ws2", "o-pol", Product, "store:o-pol", Corrupted)), second(h.r.Inspect("ws2", "b1")), second(h.r.Exposed("ws2")),
			second(h.r.Download("ws2", "b1", Result, "o-res")), h.r.Restrict(Engine, "v9", "cve"), h.r.ReleaseHold("ws2", "h1", MatterClosed),
			second(h.r.RecordGap(GapSpec{WorkspaceID: "ws2", ID: "g1", Customer: "c", Period: "p", Role: Policy, Reason: CaptureFailed, Owner: "o", Path: "p"})),
		}
		for index, err := range steps {
			if err != nil {
				done <- fmt.Errorf("step %d: %w", index, err)
				return
			}
		}
		done <- nil
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("work in ws2 waited for the transaction of ws1")
	}
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestAReportWaitsForATransaction(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("b1")
	tx, err := h.r.Begin("ws1")
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Abort()
	if _, err := tx.Check(bundleSpec("b1", items)); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		listed Listed
		err    error
	}
	reported, deleted := make(chan answer, 1), make(chan answer, 1)
	go func() {
		out, err := h.r.ReportLoss("ws1", "b1-pol", Product, "store:b1-pol", Corrupted)
		reported <- answer{out, err}
	}()
	go func() {
		out, err := h.r.DeleteArtifact("ws1", "b1-res", DeletedBy)
		deleted <- answer{out.Blocking, err}
	}()
	select {
	case <-reported:
		t.Fatal("a loss landed while a transaction held the workspace")
	case <-deleted:
		t.Fatal("a deletion landed while a transaction held the workspace")
	case <-time.After(100 * time.Millisecond):
	}
	if out, err := tx.Commit(); err != nil || out.State != Confirmed {
		t.Fatal(out, err)
	}
	if got := <-reported; got.err != nil || got.listed.Total != 1 || got.listed.Items[0] != "b1" {
		t.Fatalf("%+v", got)
	}
	if got := <-deleted; got.err != ErrRejected || got.listed.Total != 1 {
		t.Fatalf("a deletion after the commit must see the bundle: %+v", got)
	}
	if got := brief(h.inspect("b1")); got != "broken[b1-pol:lost:corrupted]/1 risk[]/0 operational protected=true" {
		t.Fatal(got)
	}
}

func TestTransactionSteps(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Bundles = 1 })
	items := h.set("b1")
	before := h.r.dump()
	tx, _ := h.r.Begin("ws1")
	_, err := tx.Commit()
	wantErr(t, err, ErrRejected, "a commit without a check")
	elsewhere := bundleSpec("b1", items)
	elsewhere.WorkspaceID = "ws2"
	_, err = tx.Check(elsewhere)
	wantErr(t, err, ErrInvalid, "a check for another workspace")
	if out, err := tx.Check(bundleSpec("b1", items)); err != nil || out.State != Confirmed {
		t.Fatal(out, err)
	}
	tx.Abort()
	tx.Abort()
	h.unchanged(before, "an aborted transaction")
	_, err = tx.Commit()
	wantErr(t, err, ErrRejected, "a commit after an abort")
	_, err = tx.Check(bundleSpec("b1", items))
	wantErr(t, err, ErrRejected, "a check after an abort")

	tx, _ = h.r.Begin("ws1")
	if _, err := tx.Check(bundleSpec("b1", items)); err != nil {
		t.Fatal(err)
	}
	h.clock.advance(day)
	if _, err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if view, _ := h.r.Bundle("ws1", "b1"); !view.Confirmed.Equal(start) {
		t.Fatalf("the commit did not use the time the transaction read: %v", view.Confirmed)
	}
	_, err = tx.Check(bundleSpec("b1", items))
	wantErr(t, err, ErrRejected, "a check after a commit")

	more := h.set("b2")
	before = h.r.dump()
	tx, _ = h.r.Begin("ws1")
	defer tx.Abort()
	_, err = tx.Check(bundleSpec("b2", more))
	wantErr(t, err, ErrLimit, "the bundle limit is reported by the check")
	refused, err := tx.Check(bundleSpec("b2", more[:6]))
	if err != ErrRejected || codes(refused.Reasons) != "role_missing:result" {
		t.Fatalf("reasons come before the limit: %+v %v", refused, err)
	}
	if out, err := tx.Check(bundleSpec("b1", items)); err != nil || out.State != Confirmed {
		t.Fatalf("a repeat is checked: %+v %v", out, err)
	}
	if out, err := tx.Commit(); err != nil || out.State != Confirmed {
		t.Fatalf("a repeat commits: %+v %v", out, err)
	}
	h.unchanged(before, "a repeat")
	if _, err := tx.Commit(); err != ErrRejected {
		t.Fatal(err)
	}

	tx, _ = h.r.Begin("ws1")
	if _, err := tx.Check(bundleSpec("b2", more)); err != ErrLimit {
		t.Fatal(err)
	}
	_, err = tx.Commit()
	wantErr(t, err, ErrRejected, "a commit after a refused check")
	tx.Abort()
	wantErr(t, second((*Tx)(nil).Commit()), ErrRejected, "a nil transaction")
	(*Tx)(nil).Abort()
}

func TestTransactionIsReleasedWhenTheCallerPanics(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("b1")
	func() {
		defer func() { _ = recover() }()
		tx, _ := h.r.Begin("ws1")
		defer tx.Abort()
		tx.Check(bundleSpec("b1", items))
		panic("decision failed")
	}()
	if _, err := h.r.Inspect("ws1", "b1"); err != ErrNotFound {
		t.Fatal(err)
	}
}

func TestConcurrentWorkspacesUnderTheRaceDetector(t *testing.T) {
	h := newHarness(t, func(l *Limits) {
		l.Workspaces = 4
		l.Artifacts = 2000
		l.Bundles = 200
		l.Tombstones = 100000
		l.Holds = 200
		l.Gaps = 200
	})
	var wait sync.WaitGroup
	failures := make(chan string, 64)
	for worker := 0; worker < 4; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			ws := fmt.Sprintf("ws%d", worker)
			for round := 0; round < 20; round++ {
				prefix := fmt.Sprintf("r%d", round)
				var items []Item
				for _, name := range []string{"src", "man", "map", "att", "pol", "eng", "res"} {
					spec := art(prefix+"-"+name, roles[name], product(ws+"-"+prefix+"-"+name))
					spec.WorkspaceID = ws
					if _, err := h.r.Register(spec); err != nil {
						failures <- fmt.Sprintf("%s register %v", ws, err)
						return
					}
					items = append(items, Item{roles[name], spec.ID})
				}
				spec := bundleSpec(prefix, items)
				spec.WorkspaceID, spec.RetainUntil = ws, start.Add(time.Hour)
				tx, err := h.r.Begin(ws)
				if err != nil {
					failures <- err.Error()
					return
				}
				if _, err := tx.Check(spec); err != nil {
					tx.Abort()
					failures <- fmt.Sprintf("%s check %v", ws, err)
					return
				}
				if _, err := tx.Commit(); err != nil {
					failures <- fmt.Sprintf("%s commit %v", ws, err)
					return
				}
				if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: ws, ID: "h" + prefix, Reason: "case", Bundles: []string{prefix}}); err != nil {
					failures <- fmt.Sprintf("%s hold %v", ws, err)
					return
				}
				h.r.Inspect(ws, prefix)
				h.r.Exposed(ws)
				h.r.Restrict(Module, fmt.Sprintf("m%d", round%5), "cve")
				if err := h.r.ReleaseHold(ws, "h"+prefix, MatterClosed); err != nil {
					failures <- fmt.Sprintf("%s release %v", ws, err)
					return
				}
				h.r.Compact()
			}
		}(worker)
	}
	wait.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	for worker := 0; worker < 4; worker++ {
		ws := fmt.Sprintf("ws%d", worker)
		for round := 0; round < 20; round++ {
			if view, err := h.r.Bundle(ws, fmt.Sprintf("r%d", round)); err != nil || view.State != Confirmed {
				t.Fatalf("%s r%d: %+v %v", ws, round, view, err)
			}
		}
	}
}
