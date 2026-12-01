package reconcile

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

type fakeCounted struct {
	mu      sync.Mutex
	rows    CountedRows
	err     error
	recheck error
	asked   CountedScope
	limit   int
	calls   int
}

func (f *fakeCounted) Rows(workspaceID string, scope CountedScope, limit int) (CountedRows, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.asked, f.limit = scope, limit
	return CountedRows{Runs: append([]string(nil), f.rows.Runs...), Rows: append([]CountedRow(nil), f.rows.Rows...)}, f.err
}

func (f *fakeCounted) Recheck(workspaceID string, scope CountedScope, runs []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.recheck != nil {
		return f.recheck
	}
	for _, run := range runs {
		found := false
		for _, current := range f.rows.Runs {
			found = found || current == run
		}
		if !found {
			return ErrInputSuperseded
		}
	}
	return nil
}

func (f *fakeCounted) set(change func(*fakeCounted)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

func countedHarness(t *testing.T, limit int) (*harness, *memoryJournal, *fakeDocuments, *fakeCounted) {
	t.Helper()
	h, journal := journaled(t)
	documents := &fakeDocuments{answer: documentTotal()}
	counted := &fakeCounted{rows: CountedRows{Runs: []string{"norm-1"}, Rows: []CountedRow{{Run: "norm-1", Key: "a", Amount: "6.5"}, {Run: "norm-1", Key: "b", Amount: "3.50"}}}}
	if err := h.r.UseDocuments(documents); err != nil {
		t.Fatal(err)
	}
	if err := h.r.UseCounted(counted, limit); err != nil {
		t.Fatal(err)
	}
	return h, journal, documents, counted
}

func TestTheInternalSideComesFromCountedRuns(t *testing.T) {
	h, journal, _, counted := countedHarness(t, 2)
	wantErr(t, h.r.UseCounted(counted, 5), ErrConflict, "a second source")
	h.open(rev("posted", 1, "EUR"))
	wantErr(t, second(h.r.ComputeInternal("ws1", "posted")), ErrRejected, "a caller-posted run")
	wantErr(t, second(h.r.ComputeInternal("ws1", "none")), ErrNotFound, "no run")
	if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	if state, err := h.r.ComputeInternal("ws1", "d1"); err != nil || state != Open {
		t.Fatal(state, err)
	}
	if counted.asked != (CountedScope{Provider: "aws", Account: "acct-1", Period: "2026-10", Currency: "USD"}) || counted.limit != 2 {
		t.Fatalf("%+v %d", counted.asked, counted.limit)
	}
	parts, err := h.r.Parts("ws1", "d1", 0, 5)
	wantErr(t, err, ErrRejected, "pages of an open run")
	link, err := h.r.RunCounted("ws1", "d1")
	if err != nil || link == nil || len(link.Runs) != 1 || link.Runs[0] != "norm-1" || link.Rows != 2 || len(link.Digest) != 64 {
		t.Fatal(link, err)
	}
	if again, err := h.r.ComputeInternal("ws1", "d1"); err != nil || again != Open {
		t.Fatal("an identical repeat", again, err)
	}
	counted.set(func(f *fakeCounted) { f.rows.Rows[1].Amount = "3.4" })
	wantErr(t, second(h.r.ComputeInternal("ws1", "d1")), ErrConflict, "a different sum on the same run")
	if view := h.view("d1"); view.Posted != 1 {
		t.Fatal("a second computation posted a second part", view.Posted)
	}
	counted.set(func(f *fakeCounted) { f.rows.Rows[1].Amount = "3.50" })
	if verdict := h.close("d1"); verdict != Explained {
		t.Fatal(verdict, sums(h.view("d1")))
	}
	if parts, err = h.r.Parts("ws1", "d1", 0, 5); err != nil || len(parts) != 1 || parts[0].Amount != "10" || parts[0].ID != internalPart {
		t.Fatal(parts, err)
	}
	if h.ready("d1") != "ready[] determined" {
		t.Fatal(h.ready("d1"))
	}
	for name, c := range map[string]struct {
		recheck error
		want    string
	}{"unavailable originals": {ErrInputsUnavailable, "not_ready[inputs_unavailable] undetermined"}, "a counted conflict": {ErrCountedConflict, "not_ready[counted_conflict] undetermined"},
		"a replacement": {ErrInputSuperseded, "not_ready[input_superseded] undetermined"}, "no longer counted": {ErrRunNotCounted, "not_ready[input_superseded] undetermined"}} {
		counted.set(func(f *fakeCounted) { f.recheck = c.recheck })
		if got := h.ready("d1"); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	counted.set(func(f *fakeCounted) { f.recheck = nil })
	if h.ready("d1") != "ready[] determined" {
		t.Fatal("a temporary loss did not recover", h.ready("d1"))
	}
	counted.set(func(f *fakeCounted) { f.rows.Runs = []string{"norm-2"} })
	if h.ready("d1") != "not_ready[input_superseded] undetermined" {
		t.Fatal("the recorded run ids were not rechecked", h.ready("d1"))
	}
	calls := counted.calls
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() || counted.calls != calls {
		t.Fatal("the internal side does not replay from the record", err)
	}
	if replayed, err := restarted.RunCounted("ws1", "d1"); err != nil || fmt.Sprint(replayed) != fmt.Sprint(link) {
		t.Fatal(replayed, err)
	}
}

func TestInternalSideRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*fakeCounted)
		want   error
	}{
		"no counted run":     {func(f *fakeCounted) { f.err = ErrRunNotCounted }, ErrRunNotCounted},
		"a counted conflict": {func(f *fakeCounted) { f.err = ErrCountedConflict }, ErrCountedConflict},
		"unavailable inputs": {func(f *fakeCounted) { f.err = ErrInputsUnavailable }, ErrInputsUnavailable},
		"superseded input":   {func(f *fakeCounted) { f.err = ErrInputSuperseded }, ErrInputSuperseded},
		"above the sync cap": {func(f *fakeCounted) {
			f.rows.Rows = append(f.rows.Rows, CountedRow{Run: "norm-1", Key: "c", Amount: "0"})
		}, ErrSyncRows},
		"a cap refusal":           {func(f *fakeCounted) { f.err = ErrSyncRows }, ErrSyncRows},
		"no runs":                 {func(f *fakeCounted) { f.rows.Runs = nil }, ErrRunNotCounted},
		"no rows in the currency": {func(f *fakeCounted) { f.rows.Rows = nil }, ErrCurrencyAbsent},
		"a repeated run":          {func(f *fakeCounted) { f.rows.Runs = []string{"norm-1", "norm-1"} }, ErrRunNotCounted},
		"a row of another run":    {func(f *fakeCounted) { f.rows.Rows[0].Run = "elsewhere" }, ErrRunNotCounted},
		"an unreadable amount":    {func(f *fakeCounted) { f.rows.Rows[0].Amount = "6.12345" }, ErrSumOutside},
		"a sum beyond the range": {func(f *fakeCounted) {
			f.rows.Rows = []CountedRow{{Run: "norm-1", Key: "a", Amount: "999999999999"}, {Run: "norm-1", Key: "b", Amount: "999999999999"}}
		}, ErrSumOutside},
	} {
		h, _, _, counted := countedHarness(t, 2)
		if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
			t.Fatal(err)
		}
		counted.set(c.change)
		if _, err := h.r.ComputeInternal("ws1", "d1"); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if view := h.view("d1"); view.Posted != 0 {
			t.Errorf("%s posted a part", name)
		}
	}
	h, _ := journaled(t)
	wantErr(t, second(h.r.ComputeInternal("ws1", "d1")), ErrNoCounted, "no source")
	wantErr(t, h.r.UseCounted(&fakeCounted{}, 0), ErrInvalid, "a zero cap")
	h, _, _, _ = countedHarness(t, 2)
	if _, err := h.r.OpenDocument(derivedSpec("d1"), "2026-10"); err != nil {
		t.Fatal(err)
	}
	approved(t, h, only(IndependentPrice))
	if _, err := h.r.ComputeInternal("ws1", "d1"); err != nil {
		t.Fatal("the run's own profile version decides the scope", err)
	}
}

func TestConcurrentInternalSidesAndReadiness(t *testing.T) {
	h, journal, _, counted := countedHarness(t, 10)
	for index := 0; index < 8; index++ {
		spec := derivedSpec(fmt.Sprintf("d%d", index))
		spec.Document = fmt.Sprintf("inv-%d", index)
		if _, err := h.r.OpenDocument(spec, "2026-10"); err != nil {
			t.Fatal(err)
		}
	}
	var group sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		group.Add(1)
		go func(worker int) {
			defer group.Done()
			for step := 0; step < 20; step++ {
				id := fmt.Sprintf("d%d", (worker+step)%8)
				if _, err := h.r.ComputeInternal("ws1", id); err != nil && !errors.Is(err, ErrRejected) {
					t.Error(err)
				}
				h.r.Close("ws1", id)
				h.r.Readiness("ws1", id)
				if step == 10 {
					counted.set(func(f *fakeCounted) { f.recheck = nil })
				}
			}
		}(worker)
	}
	group.Wait()
	for index := 0; index < 8; index++ {
		if view := h.view(fmt.Sprintf("d%d", index)); view.Posted != 1 || view.Verdict != Explained {
			t.Fatalf("d%d: %+v", index, view)
		}
	}
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() {
		t.Fatal("concurrent internal sides do not replay", err)
	}
}
