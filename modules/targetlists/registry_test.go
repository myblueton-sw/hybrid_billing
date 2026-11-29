package targetlists

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

type clock struct{ at time.Time }

func (c *clock) now() time.Time { return c.at }

func setup(t *testing.T, limits Limits) (*Registry, *clock) {
	t.Helper()
	c := &clock{at: time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)}
	r, err := New(limits, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return r, c
}

func defaults() Limits {
	return Limits{MaxTargets: 100, MaxChange: 10, OpenPer: 2, Capacity: 150, Lifetime: 30 * time.Minute}
}

func ids(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("u-%03d", n-1-i)
	}
	return out
}

func fixOf(owner string, targets []string) Fix {
	return Fix{Area: "identity.users", Workspace: "w1", Owner: owner, Filter: []Term{{"role", "viewer"}, {"status", "active"}}, Basis: "b1", Revision: "r1",
		Targets: targets, FixedAt: time.Date(2026, 11, 29, 8, 59, 0, 0, time.UTC), Bound: 1000}
}

func walk(t *testing.T, r *Registry, owner, id, after string, limit int) []Target {
	t.Helper()
	out, err := r.Page("identity.users", "w1", owner, id, after, limit)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestFixStoresSortedTargetsAndAStableDigest(t *testing.T) {
	r, _ := setup(t, defaults())
	v, err := r.Fix(fixOf("o1", ids(5)))
	if err != nil || v.ID != "tl-1" || v.Matched != 5 || v.Excluded != 0 || v.State != Open || len(v.Digest) != 64 || !v.ExpiresAt.Equal(time.Date(2026, 11, 29, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("%+v %v", v, err)
	}
	got := walk(t, r, "o1", v.ID, "", 10)
	if len(got) != 5 || got[0].ID != "u-000" || got[4].ID != "u-004" {
		t.Fatalf("targets in ID order: %v", got)
	}
	if again, _ := r.View("identity.users", "w1", "o1", v.ID); again.Digest != v.Digest {
		t.Fatalf("a read leaves the digest alone")
	}
	other, _ := r.Fix(fixOf("o2", ids(5)))
	if other.Digest == v.Digest {
		t.Fatalf("the digest covers the list ID and owner")
	}
}

func TestFixRefusesBadInput(t *testing.T) {
	r, _ := setup(t, defaults())
	cases := map[string]func(*Fix){
		"no area":         func(f *Fix) { f.Area = "" },
		"bad workspace":   func(f *Fix) { f.Workspace = "w 1" },
		"unsorted filter": func(f *Fix) { f.Filter = []Term{{"status", "a"}, {"role", "b"}} },
		"empty term":      func(f *Fix) { f.Filter = []Term{{"role", ""}} },
		"no basis":        func(f *Fix) { f.Basis = "" },
		"no revision":     func(f *Fix) { f.Revision = "" },
		"no time":         func(f *Fix) { f.FixedAt = time.Time{} },
		"duplicate":       func(f *Fix) { f.Targets = []string{"u-1", "u-1"} },
		"bad target":      func(f *Fix) { f.Targets = []string{"u 1"} },
		"negative bound":  func(f *Fix) { f.Bound = -1 },
		"no bound":        func(f *Fix) { f.Bound = 0 },
	}
	for name, change := range cases {
		f := fixOf("o1", ids(3))
		change(&f)
		if _, err := r.Fix(f); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.Fix(fixOf("o1", nil)); !errors.Is(err, ErrEmpty) {
		t.Errorf("no targets: %v", err)
	}
	if _, err := r.Fix(fixOf("o1", ids(101))); !errors.Is(err, ErrTooMany) {
		t.Errorf("over the limit: %v", err)
	}
	bounded := fixOf("o1", ids(11))
	bounded.Bound = 10
	if _, err := r.Fix(bounded); !errors.Is(err, ErrTooMany) {
		t.Errorf("over the area's own bound: %v", err)
	}
	wide := fixOf("o1", ids(101))
	wide.Bound = 500
	if _, err := r.Fix(wide); !errors.Is(err, ErrTooMany) {
		t.Errorf("an area bound above the installation limit does not raise it: %v", err)
	}
	if _, err := r.Page("identity.users", "w1", "o1", "tl-1", "", 0); !errors.Is(err, ErrInvalid) {
		t.Errorf("a page needs a size: %v", err)
	}
	if r.Reserved() != 0 {
		t.Errorf("a refused fix reserves nothing: %d", r.Reserved())
	}
}

func TestEveryOtherCallerFindsNothing(t *testing.T) {
	r, _ := setup(t, defaults())
	v, _ := r.Fix(fixOf("o1", ids(3)))
	for name, try := range map[string]func() error{
		"other owner":     func() error { _, err := r.View("identity.users", "w1", "o2", v.ID); return err },
		"other workspace": func() error { _, err := r.View("identity.users", "w2", "o1", v.ID); return err },
		"other area":      func() error { _, err := r.View("access.lists", "w1", "o1", v.ID); return err },
		"never made":      func() error { _, err := r.View("identity.users", "w1", "o1", "tl-9"); return err },
		"malformed":       func() error { _, err := r.View("identity.users", "w1", "o1", "tl-01"); return err },
		"page as other":   func() error { _, err := r.Page("identity.users", "w1", "o2", v.ID, "", 5); return err },
		"exclude as other": func() error {
			_, err := r.Exclude("identity.users", "w1", "o2", v.ID, v.Digest, []string{"u-000"})
			return err
		},
		"use as other":     func() error { _, err := r.Use("identity.users", "w1", "o2", v.ID, v.Digest); return err },
		"discard as other": func() error { _, err := r.Discard("identity.users", "w1", "o2", v.ID); return err },
	} {
		if err := try(); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if same, err := r.View("identity.users", "w1", "o1", v.ID); err != nil || same.Excluded != 0 || same.State != Open {
		t.Errorf("the owner's list is untouched: %+v %v", same, err)
	}
}

func TestExcludeAndIncludeChangeTheDigestAndCheckIt(t *testing.T) {
	r, _ := setup(t, defaults())
	v, _ := r.Fix(fixOf("o1", ids(5)))
	ex, err := r.Exclude("identity.users", "w1", "o1", v.ID, v.Digest, []string{"u-001", "u-003"})
	if err != nil || ex.Excluded != 2 || ex.Digest == v.Digest || ex.Matched != 5 {
		t.Fatalf("%+v %v", ex, err)
	}
	if _, err := r.Exclude("identity.users", "w1", "o1", v.ID, v.Digest, []string{"u-002"}); !errors.Is(err, ErrChanged) {
		t.Fatalf("an old digest is refused: %v", err)
	}
	if _, err := r.Exclude("identity.users", "w1", "o1", v.ID, ex.Digest, []string{"u-999"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an ID outside the list is refused, so the list never widens: %v", err)
	}
	if _, err := r.Exclude("identity.users", "w1", "o1", v.ID, ex.Digest, ids(11)); !errors.Is(err, ErrInvalid) {
		t.Fatalf("more IDs than one change allows: %v", err)
	}
	got := walk(t, r, "o1", v.ID, "", 10)
	if got[1].Reason != ReasonUser || got[3].Reason != ReasonUser || got[0].Reason != "" {
		t.Fatalf("excluded rows carry their reason: %v", got)
	}
	_, effective, err := r.Effective("identity.users", "w1", "o1", v.ID, ex.Digest)
	if err != nil || fmt.Sprint(effective) != "[u-000 u-002 u-004]" {
		t.Fatalf("effective targets: %v %v", effective, err)
	}
	in, err := r.Include("identity.users", "w1", "o1", v.ID, ex.Digest, []string{"u-001", "u-003"})
	if err != nil || in.Excluded != 0 || in.Digest != v.Digest {
		t.Fatalf("including everything back restores the fixed digest: %+v %v", in, err)
	}
}

func TestWalkPagesByKeysetFromAnyMark(t *testing.T) {
	r, _ := setup(t, defaults())
	v, _ := r.Fix(fixOf("o1", ids(7)))
	seen, after := []string{}, ""
	for {
		page := walk(t, r, "o1", v.ID, after, 3)
		if len(page) == 0 {
			break
		}
		for _, x := range page {
			seen = append(seen, x.ID)
		}
		after = page[len(page)-1].ID
	}
	if fmt.Sprint(seen) != "[u-000 u-001 u-002 u-003 u-004 u-005 u-006]" {
		t.Fatalf("every target once, in order: %v", seen)
	}
	if page := walk(t, r, "o1", v.ID, "u-0025", 2); page[0].ID != "u-003" {
		t.Fatalf("a mark that is not itself a target resumes after it: %v", page)
	}
}

func TestUseAndDiscardCloseTheListAndReleaseItsTargets(t *testing.T) {
	r, _ := setup(t, defaults())
	a, _ := r.Fix(fixOf("o1", ids(40)))
	b, _ := r.Fix(fixOf("o1", ids(30)))
	if r.Reserved() != 70 {
		t.Fatalf("reserved %d", r.Reserved())
	}
	if _, err := r.Fix(fixOf("o1", ids(1))); !errors.Is(err, ErrOpen) {
		t.Fatalf("open lists per owner: %v", err)
	}
	if _, err := r.Use("identity.users", "w1", "o1", a.ID, "stale"); !errors.Is(err, ErrChanged) {
		t.Fatalf("use checks the digest: %v", err)
	}
	if _, err := r.Use("identity.users", "w1", "o1", a.ID, ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("use needs a digest: %v", err)
	}
	used, err := r.Use("identity.users", "w1", "o1", a.ID, a.Digest)
	if err != nil || used.State != Used || r.Reserved() != 30 {
		t.Fatalf("%+v %v reserved %d", used, err, r.Reserved())
	}
	if _, err := r.Use("identity.users", "w1", "o1", a.ID, a.Digest); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a used list is not found again: %v", err)
	}
	if d, err := r.Discard("identity.users", "w1", "o1", b.ID); err != nil || d.State != Discarded || r.Reserved() != 0 {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := r.Exclude("identity.users", "w1", "o1", b.ID, b.Digest, []string{"u-000"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a discarded list cannot change: %v", err)
	}
}

func TestCapacityIsSharedAcrossOwnersAndFreedOnExpiry(t *testing.T) {
	r, c := setup(t, defaults())
	if _, err := r.Fix(fixOf("o1", ids(100))); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Fix(fixOf("o2", ids(51))); !errors.Is(err, ErrCapacity) {
		t.Fatalf("installation capacity: %v", err)
	}
	if _, err := r.Fix(fixOf("o2", ids(50))); err != nil {
		t.Fatalf("exactly at capacity: %v", err)
	}
	c.at = c.at.Add(30 * time.Minute)
	if r.Reserved() != 0 {
		t.Fatalf("expired lists release their targets: %d", r.Reserved())
	}
	if _, err := r.View("identity.users", "w1", "o1", "tl-1"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an expired list reads as not found: %v", err)
	}
}

func TestNewRefusesLimitsThatCannotHoldOneList(t *testing.T) {
	for _, l := range []Limits{{}, {MaxTargets: 10, MaxChange: 1, OpenPer: 1, Capacity: 9, Lifetime: time.Minute}, {MaxTargets: 1, MaxChange: 1, OpenPer: 1, Capacity: 1}} {
		if _, err := New(l, time.Now); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", l, err)
		}
	}
	if _, err := New(defaults(), nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("no clock")
	}
}

func TestTheDigestCoversEveryFixedFieldWithoutAmbiguity(t *testing.T) {
	base := View{ID: "tl-1", Area: "a", Workspace: "w", Owner: "o", Basis: "b", Revision: "r", Filter: []Term{{"k", "v"}}}
	targets := []string{"t-1", "t-2"}
	digest := digestOf(base, targets, map[string]string{})
	changes := map[string]func(*View){
		"id": func(v *View) { v.ID = "tl-2" }, "area": func(v *View) { v.Area = "x" }, "workspace": func(v *View) { v.Workspace = "x" },
		"owner": func(v *View) { v.Owner = "x" }, "basis": func(v *View) { v.Basis = "x" }, "revision": func(v *View) { v.Revision = "x" },
		"filter value": func(v *View) { v.Filter = []Term{{"k", "w"}} }, "filter key": func(v *View) { v.Filter = []Term{{"j", "v"}} },
	}
	for name, change := range changes {
		v := base
		change(&v)
		if digestOf(v, targets, map[string]string{}) == digest {
			t.Errorf("%s is not covered", name)
		}
	}
	if digestOf(base, []string{"t-1"}, map[string]string{}) == digest || digestOf(base, targets, map[string]string{"t-1": ReasonUser}) == digest {
		t.Errorf("targets and exclusions are covered")
	}
	split := func(owner, basis string) string {
		v := base
		v.Owner, v.Basis = owner, basis
		return digestOf(v, targets, map[string]string{})
	}
	if split("ab", "c") == split("a", "bc") {
		t.Errorf("a field boundary moved without changing the digest")
	}
	if digestOf(base, []string{"t-1t-2"}, map[string]string{}) == digestOf(base, []string{"t-1", "t-2"}, map[string]string{}) {
		t.Errorf("target boundaries are ambiguous")
	}
}

func TestConcurrentCallersKeepTheReservationExact(t *testing.T) {
	r, _ := setup(t, Limits{MaxTargets: 10, MaxChange: 5, OpenPer: 50, Capacity: 1000, Lifetime: time.Hour})
	done := make(chan string, 40)
	for g := 0; g < 40; g++ {
		go func(g int) {
			owner := fmt.Sprint("o", g%8)
			v, err := r.Fix(fixOf(owner, ids(5)))
			if err != nil {
				done <- err.Error()
				return
			}
			if _, err := r.Page("identity.users", "w1", owner, v.ID, "", 3); err != nil {
				done <- err.Error()
				return
			}
			if g%2 == 0 {
				_, err = r.Discard("identity.users", "w1", owner, v.ID)
			}
			if err != nil {
				done <- err.Error()
				return
			}
			done <- ""
		}(g)
	}
	for g := 0; g < 40; g++ {
		if msg := <-done; msg != "" {
			t.Fatal(msg)
		}
	}
	if got := r.Reserved(); got != 100 {
		t.Fatalf("twenty open lists of five hold 100 targets, reserved %d", got)
	}
}

func TestOpenListsAreTheOwnersOwnInFixedOrder(t *testing.T) {
	r, c := setup(t, Limits{MaxTargets: 100, MaxChange: 10, OpenPer: 3, Capacity: 1000, Lifetime: 30 * time.Minute})
	a, _ := r.Fix(fixOf("o1", ids(2)))
	c.at = c.at.Add(time.Minute)
	b, _ := r.Fix(fixOf("o1", ids(3)))
	other, _ := r.Fix(fixOf("o2", ids(2)))
	got := r.Open("identity.users", "w1", "o1")
	if len(got) != 2 || got[0].ID != a.ID || got[1].ID != b.ID {
		t.Fatalf("the owner's open lists, oldest first: %+v", got)
	}
	if theirs := r.Open("identity.users", "w1", "o2"); len(theirs) != 1 || theirs[0].ID != other.ID {
		t.Errorf("another owner sees only their own list: %+v", theirs)
	}
	for name, list := range map[string][]View{"owner with none": r.Open("identity.users", "w1", "o3"), "other workspace": r.Open("identity.users", "w2", "o1"),
		"other area": r.Open("access.lists", "w1", "o1")} {
		if len(list) != 0 {
			t.Errorf("%s: %+v", name, list)
		}
	}
	if _, err := r.Discard("identity.users", "w1", "o1", a.ID); err != nil {
		t.Fatal(err)
	}
	if got := r.Open("identity.users", "w1", "o1"); len(got) != 1 || got[0].ID != b.ID {
		t.Errorf("a discarded list is no longer open: %+v", got)
	}
	c.at = c.at.Add(time.Hour)
	if got := r.Open("identity.users", "w1", "o1"); len(got) != 0 {
		t.Errorf("an expired list is no longer open: %+v", got)
	}
}

func TestOpenListsFixedAtOnceAreOrderedByNumber(t *testing.T) {
	r, _ := setup(t, Limits{MaxTargets: 10, MaxChange: 5, OpenPer: 20, Capacity: 1000, Lifetime: time.Hour})
	for i := 0; i < 11; i++ {
		if _, err := r.Fix(fixOf("o1", ids(1))); err != nil {
			t.Fatal(err)
		}
	}
	got := r.Open("identity.users", "w1", "o1")
	if got[8].ID != "tl-9" || got[9].ID != "tl-10" {
		t.Errorf("tl-9 comes before tl-10: %s %s", got[8].ID, got[9].ID)
	}
}
