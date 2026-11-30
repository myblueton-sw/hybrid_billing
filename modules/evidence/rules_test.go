package evidence

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func newConfigured(t testing.TB, config Config) *harness {
	t.Helper()
	clock := &testClock{at: start}
	book := newBook()
	r, err := NewConfiguredRegistry(testLimits(), clock.read, book, config)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, r: r, clock: clock, book: book}
}

func targeted(id, target string, items []Item) BundleSpec {
	spec := bundleSpec(id, items)
	spec.Target = target
	return spec
}

func wantRefusal(t testing.TB, err error, code string, what string) {
	t.Helper()
	var refusal Refusal
	if !errors.As(err, &refusal) || refusal.Code != code || !errors.Is(err, ErrRejected) {
		t.Fatalf("%s: got %v, want refusal %s", what, err, code)
	}
}

func (h *harness) current(target string) string {
	h.t.Helper()
	id, err := h.r.Current("ws1", target)
	if err != nil {
		h.t.Fatalf("current %s: %v", target, err)
	}
	return id
}

func pair() Approval { return Approval{Proposer: "op-1", Approver: "op-2"} }

func TestConfigIsCheckedAtConstruction(t *testing.T) {
	clock := &testClock{at: start}
	for name, config := range map[string]Config{
		"no roles":       {OpenGaps: BindGaps, HoldCopy: CopyOnHold},
		"unknown role":   {Required: []Kind{"other"}, OpenGaps: BindGaps, HoldCopy: CopyOnHold},
		"role twice":     {Required: []Kind{Result, Result}, OpenGaps: BindGaps, HoldCopy: CopyOnHold},
		"gap rule":       {Required: []Kind{Result}, OpenGaps: "maybe", HoldCopy: CopyOnHold},
		"copy rule":      {Required: []Kind{Result}, OpenGaps: RefuseGaps, HoldCopy: "never"},
		"empty gap rule": {Required: []Kind{Result}, HoldCopy: CopyOnHold},
	} {
		if _, err := NewConfiguredRegistry(testLimits(), clock.read, newBook(), config); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	defaults := DefaultConfig()
	if defaults.OpenGaps != BindGaps || defaults.HoldCopy != CopyOnHold || !reflect.DeepEqual(defaults.Required, required) || defaults.Held != nil {
		t.Fatalf("%+v", defaults)
	}
	defaults.Required[0] = Document
	if required[0] != SourceOriginal {
		t.Fatal("the default list is shared")
	}
}

func TestRequiredRolesComeFromTheConfigAndAreSealedInTheBundle(t *testing.T) {
	config := DefaultConfig()
	config.Required = []Kind{SourceOriginal, Result}
	h := newConfigured(t, config)
	h.confirm(bundleSpec("b1", h.set("b1", "src", "res")))
	view, err := h.r.Bundle("ws1", "b1")
	if err != nil || !reflect.DeepEqual(view.Rules, Rules{Required: []Kind{SourceOriginal, Result}, OpenGaps: BindGaps}) || !view.Current {
		t.Fatalf("%+v %v", view, err)
	}
	h.refused(bundleSpec("b2", h.set("b2", "src")), "role_missing:result")
	config.Required[0] = Document
	h.confirm(bundleSpec("b3", h.set("b3", "src", "res")))
	defaults := newHarness(t, nil)
	defaults.refused(bundleSpec("b1", defaults.set("b1", "src", "res")), "role_missing:input_manifest role_missing:mapping role_missing:attribution role_missing:policy role_missing:engine")
}

func TestTwoChargesForOneCustomerAndPeriodHaveTwoCurrentBundles(t *testing.T) {
	h := newHarness(t, nil)
	h.confirm(targeted("b1", "contract-1.account-1", h.set("b1")))
	h.confirm(targeted("b2", "contract-2.account-1", h.set("b2")))
	h.confirm(targeted("b3", "contract-1.account-2", h.set("b3")))
	for target, want := range map[string]string{"contract-1.account-1": "b1", "contract-2.account-1": "b2", "contract-1.account-2": "b3"} {
		if got := h.current(target); got != want {
			t.Fatalf("%s: %s", target, got)
		}
	}
	h.refused(targeted("b4", "contract-1.account-1", h.set("b4")), "current_exists::b1")
	again := targeted("b4", "contract-1.account-1", h.set("b4"))
	again.Supersedes, again.Correction = "b1", Recalculated
	h.confirm(again)
	if got := h.current("contract-1.account-1"); got != "b4" {
		t.Fatal(got)
	}
	old, _ := h.r.Bundle("ws1", "b1")
	if old.Current || old.State != Confirmed || old.Superseded != (Correction{Old: "b1", New: "b4", Reason: Recalculated, At: start}) || !old.Retained.Equal(start.Add(365*day)) {
		t.Fatalf("%+v", old)
	}
	if out := h.inspect("b1"); !out.Protected {
		t.Fatal("a superseded bundle stays protected by its own retention")
	}
	wantErr(t, h.r.Purge("ws1", "b1", PurgedBy), ErrRejected, "purge a superseded bundle under retention")
	if _, err := h.r.Current("ws1", "contract-9"); err != ErrNotFound {
		t.Fatal(err)
	}
	if _, err := h.r.Current("ws1", ""); err != ErrInvalid {
		t.Fatal(err)
	}
	if _, err := h.r.Current("ws9", "contract-1.account-1"); err != ErrNotFound {
		t.Fatal(err)
	}
}

func TestSupersedesIsCheckedInConfirm(t *testing.T) {
	h := newHarness(t, nil)
	h.confirm(targeted("b1", "t1", h.set("b1")))
	h.confirm(targeted("b2", "t2", h.set("b2")))
	second := targeted("b3", "t1", h.set("b3"))
	second.Supersedes, second.Correction = "b1", WrongItems
	h.confirm(second)
	h.r.Extend("ws1", "b2", start.Add(366*day))
	h.clock.advance(400 * day)
	if err := h.r.Purge("ws1", "b2", PurgeRetentionEnded); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Current("ws1", "t2"); err != ErrNotFound {
		t.Fatalf("a purged bundle is not current: %v", err)
	}
	retain := h.clock.at.Add(365 * day)
	for name, c := range map[string]struct {
		target, supersedes string
		want               string
	}{
		"unknown":       {"t1", "b9", "supersede_unknown::b9"},
		"other target":  {"t1", "b2", "supersede_other_target::b2"},
		"purged":        {"t2", "b2", "supersede_purged::b2"},
		"not current":   {"t1", "b1", "supersede_not_current::b1"},
		"no supersedes": {"t1", "", "current_exists::b3"},
	} {
		spec := targeted("b4", c.target, h.set("b4"))
		spec.RetainUntil = retain
		if c.supersedes != "" {
			spec.Supersedes, spec.Correction = c.supersedes, Recalculated
		}
		before := h.r.dump()
		out, err := h.r.Confirm(spec)
		if err != ErrRejected || codes(out.Reasons) != c.want {
			t.Fatalf("%s: %s %v", name, codes(out.Reasons), err)
		}
		h.unchanged(before, name)
	}
	fresh := targeted("b5", "t2", h.set("b5"))
	fresh.RetainUntil = retain
	h.confirm(fresh)
	for name, change := range map[string]func(*BundleSpec){
		"no target":             func(s *BundleSpec) { s.Target = "" },
		"bad target":            func(s *BundleSpec) { s.Target = "a b" },
		"supersedes without":    func(s *BundleSpec) { s.Supersedes = "b3" },
		"correction without":    func(s *BundleSpec) { s.Correction = Recalculated },
		"unknown correction":    func(s *BundleSpec) { s.Supersedes, s.Correction = "b3", "other" },
		"supersedes itself":     func(s *BundleSpec) { s.Supersedes, s.Correction = "b6", Recalculated },
		"bad supersedes":        func(s *BundleSpec) { s.Supersedes, s.Correction = "a b", Recalculated },
		"another workspace tag": func(s *BundleSpec) { s.WorkspaceID = "" },
	} {
		spec := targeted("b6", "t1", h.set("b6"))
		spec.RetainUntil = retain
		change(&spec)
		if _, err := h.r.Confirm(spec); err != ErrInvalid {
			t.Fatalf("%s: %v", name, err)
		}
	}
	repeat := second
	if out, err := h.r.Confirm(repeat); err != nil || out.State != Confirmed {
		t.Fatalf("a repeat is answered as before: %+v %v", out, err)
	}
	repeat.Correction = WrongSubject
	wantErr(t, second2(h.r.Confirm(repeat)), ErrConflict, "a repeat with another correction")
}

func second2(_ Confirmation, err error) error { return err }

func (h *harness) correct(id, target, supersedes string, reason CorrectionReason) BundleSpec {
	h.t.Helper()
	spec := targeted(id, target, h.set(id))
	spec.Supersedes, spec.Correction, spec.RetainUntil = supersedes, reason, h.clock.at.Add(365*day)
	return spec
}

func TestCorrectionsGoThroughConfirmAndKeepTheirHistory(t *testing.T) {
	h := newHarness(t, nil)
	h.confirm(targeted("b1", "t1", h.set("b1")))
	h.confirm(h.correct("b2", "t1", "b1", Recalculated))
	h.clock.advance(day)
	back := h.correct("b5", "t1", "b1", ConfirmedInError)
	before := h.r.dump()
	if out, err := h.r.Confirm(back); err != ErrRejected || codes(out.Reasons) != "supersede_not_current::b1" {
		t.Fatalf("superseding back to an older bundle: %s %v", codes(out.Reasons), err)
	}
	h.unchanged(before, "a refused correction")
	h.confirm(h.correct("b4", "t1", "b2", WrongItems))
	for _, older := range []string{"b1", "b2"} {
		spec := h.correct("b6", "t1", older, ConfirmedInError)
		if out, err := h.r.Confirm(spec); err != ErrRejected || codes(out.Reasons) != "supersede_not_current::"+older {
			t.Fatalf("back to %s: %s %v", older, codes(out.Reasons), err)
		}
	}
	if got := h.current("t1"); got != "b4" {
		t.Fatal(got)
	}
	for id, want := range map[string]Correction{
		"b1": {Old: "b1", New: "b2", Reason: Recalculated, At: start},
		"b2": {Old: "b2", New: "b4", Reason: WrongItems, At: start.Add(day)},
		"b4": {},
	} {
		if view, _ := h.r.Bundle("ws1", id); view.Superseded != want || view.Current != (id == "b4") {
			t.Fatalf("the correction history of %s: %+v", id, view.Superseded)
		}
	}
}

func (h *harness) mistaken() {
	h.t.Helper()
	h.confirm(targeted("b1", "t1", h.set("b1")))
	next := targeted("b2", "t1", h.set("b2"))
	next.Supersedes, next.Correction = "b1", ConfirmedInError
	h.confirm(next)
}

func TestShorteningNeedsTwoPeopleAPreviewAndNoHold(t *testing.T) {
	h := newHarness(t, nil)
	h.mistaken()
	h.confirm(targeted("b3", "t1x", h.set("b3")))
	wantRefusal(t, second3(h.r.ShortenPreview("ws1", "b2")), NotCorrectable, "the current bundle")
	wantRefusal(t, second3(h.r.ShortenPreview("ws1", "b3")), NotCorrectable, "a bundle never corrected")
	preview, err := h.r.ShortenPreview("ws1", "b1")
	if err != nil || preview.Bundle != "b1" || !preview.Until.Equal(start) || !preview.Retained.Equal(start.Add(365*day)) || preview.Items != 7 || preview.Digest == "" {
		t.Fatalf("%+v %v", preview, err)
	}
	wantErr(t, second4(h.r.Shorten("ws1", "b1", Approval{Proposer: "op-1"}, preview)), ErrInvalid, "without an approver")
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", Approval{Proposer: "op-1", Approver: "op-1"}, preview)), SelfApproval, "self-approval")
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), ShortenImpact{})), ImpactChanged, "no preview")
	stale := preview
	stale.Digest = digestOf("other")
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), stale)), ImpactChanged, "another preview")
	other := preview
	other.Bundle = "b3"
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), other)), ImpactChanged, "a preview of another bundle")
	wantRefusal(t, second4(h.r.Shorten("ws1", "b3", pair(), preview)), NotCorrectable, "a bundle never corrected")
	wantErr(t, second4(h.r.Shorten("ws2", "b1", pair(), preview)), ErrNotFound, "another workspace")
	if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-9", WorkspaceID: "ws1", ID: "h1", Reason: "case", Bundles: []string{"b1"}}); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), preview)), UnderHold, "under a list hold")
	h.r.ReleaseHold("ws1", "h1", MatterClosed)
	if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-9", WorkspaceID: "ws1", ID: "h2", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}}); err != nil {
		t.Fatal(err)
	}
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), preview)), UnderHold, "under a scope hold")
	h.r.ReleaseHold("ws1", "h2", MatterClosed)
	if view, _ := h.r.Bundle("ws1", "b1"); !view.Retained.Equal(start.Add(365*day)) || view.Shortened != (Shortening{}) {
		t.Fatalf("refusals changed the bundle: %+v", view)
	}
	h.clock.advance(2 * time.Hour)
	wantRefusal(t, second4(h.r.Shorten("ws1", "b1", pair(), preview)), ImpactChanged, "a preview older than an hour")
	preview, _ = h.r.ShortenPreview("ws1", "b1")
	until, err := h.r.Shorten("ws1", "b1", pair(), preview)
	if err != nil || !until.Equal(h.clock.at) {
		t.Fatalf("%v %v", until, err)
	}
	view, _ := h.r.Bundle("ws1", "b1")
	if !view.Retained.Equal(h.clock.at) || view.Shortened != (Shortening{By: pair(), At: h.clock.at, Before: start.Add(365 * day)}) {
		t.Fatalf("%+v", view)
	}
	if out, err := h.r.Confirm(h.correct("b9", "t1", "b1", Recalculated)); err != ErrRejected || codes(out.Reasons) != "supersede_not_current::b1" {
		t.Fatalf("a shortened bundle never becomes current: %s %v", codes(out.Reasons), err)
	}
	if got := h.current("t1"); got != "b2" {
		t.Fatal(got)
	}
	if view, _ := h.r.Bundle("ws1", "b1"); view.Current || view.Superseded != (Correction{Old: "b1", New: "b2", Reason: ConfirmedInError, At: start}) {
		t.Fatalf("%+v", view)
	}
	if again, err := h.r.Shorten("ws1", "b1", pair(), preview); err != nil || !again.Equal(until) {
		t.Fatalf("a repeat: %v %v", again, err)
	}
	wantErr(t, second4(h.r.Shorten("ws1", "b1", Approval{Proposer: "op-5", Approver: "op-6"}, preview)), ErrConflict, "a repeat by other people")
	h.clock.advance(time.Second)
	if err := h.r.Purge("ws1", "b1", PurgedBy); err != nil {
		t.Fatalf("a shortened bundle may be purged: %v", err)
	}
	if got := h.current("t1"); got != "b2" {
		t.Fatal(got)
	}
}

func second3(_ ShortenImpact, err error) error { return err }

func second4(_ time.Time, err error) error { return err }

func TestScopeHoldsProtectEveryBundleOfTheScope(t *testing.T) {
	h := newHarness(t, nil)
	h.confirm(targeted("b1", "t1", h.set("b1")))
	other := targeted("b2", "t2", h.set("b2"))
	other.Period, other.RetainUntil = "2026-11", start.Add(day)
	h.confirm(other)
	for name, spec := range map[string]HoldSpec{
		"both":        {Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Bundles: []string{"b1"}, Scope: Scope{Customer: "cust-1", Period: "2026-10"}},
		"no period":   {Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1"}},
		"no customer": {Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Period: "2026-10"}},
		"bad period":  {Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "a b"}},
		"no placer":   {WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}},
	} {
		wantErr(t, second5(h.r.PlaceHold(spec)), ErrInvalid, name)
	}
	scope := HoldSpec{Placer: "op-1", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}}
	out, err := h.r.PlaceHold(scope)
	if err != nil || out.State != Active {
		t.Fatalf("%+v %v", out, err)
	}
	if again, err := h.r.PlaceHold(scope); err != nil || again.State != Active {
		t.Fatalf("%+v %v", again, err)
	}
	moved := scope
	moved.Scope.Period = "2026-11"
	wantErr(t, second5(h.r.PlaceHold(moved)), ErrConflict, "the same hold with another scope")
	later := targeted("b3", "t3", h.set("b3"))
	later.RetainUntil = start.Add(day)
	h.confirm(later)
	h.clock.advance(30 * day)
	for _, id := range []string{"b1", "b3"} {
		inspection := h.inspect(id)
		if !inspection.Protected || !reflect.DeepEqual(inspection.Holds, []string{"h1"}) || inspection.External != ExternalNone {
			t.Fatalf("%s: %+v", id, inspection)
		}
		wantErr(t, h.r.Purge("ws1", id, PurgedBy), ErrRejected, "purge under a scope hold "+id)
	}
	if view, _ := h.r.Bundle("ws1", "b3"); view.Holds != 1 {
		t.Fatalf("%+v", view)
	}
	if err := h.r.Purge("ws1", "b2", PurgedBy); err != nil {
		t.Fatalf("another period is not held: %v", err)
	}
	if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-2", WorkspaceID: "ws1", ID: "h2", Reason: "case", Bundles: []string{"b3"}}); err != nil {
		t.Fatal(err)
	}
	if got := h.inspect("b3").Holds; !reflect.DeepEqual(got, []string{"h1", "h2"}) {
		t.Fatal(got)
	}
	if err := h.r.ReleaseHold("ws1", "h1", MatterClosed); err != nil {
		t.Fatal(err)
	}
	if got := h.inspect("b3").Holds; !reflect.DeepEqual(got, []string{"h2"}) {
		t.Fatal(got)
	}
	if out, err := h.r.PlaceHold(scope); err != nil || out.State != Released {
		t.Fatalf("a repeat after release: %+v %v", out, err)
	}
	h.r.ReleaseHold("ws1", "h2", MatterClosed)
	if err := h.r.Purge("ws1", "b3", PurgedBy); err != nil {
		t.Fatalf("released: %v", err)
	}
	if _, err := h.r.PlaceHold(HoldSpec{Placer: "op-1", WorkspaceID: "ws5", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}}); err != nil {
		t.Fatalf("a scope hold may precede its bundles: %v", err)
	}
}

func second5(_ Holding, err error) error { return err }

func TestHoldCopyListsRemoteOnlyItems(t *testing.T) {
	retain := start.Add(365 * day)
	for _, rule := range []CopyRule{CopyOnHold, ReportOnHold} {
		config := DefaultConfig()
		config.HoldCopy = rule
		h := newConfigured(t, config)
		items := h.set("b1", "man", "map", "att", "pol", "eng", "res")
		h.register(art("far", SourceOriginal, remote("far", retain)))
		h.register(art("both", Document, remote("both", retain)))
		if _, err := h.r.AddCustody("ws1", "both", product("both")); err != nil {
			t.Fatal(err)
		}
		items = append(items, Item{SourceOriginal, "far"}, Item{Document, "both"})
		h.confirm(targeted("b1", "t1", items))
		later := []Item{{SourceOriginal, "far"}}
		later = append(later, h.set("b2", "man", "map", "att", "pol", "eng", "res")...)
		laterSpec := targeted("b2", "t2", later)
		h.confirm(laterSpec)
		out, err := h.r.PlaceHold(HoldSpec{Placer: "op-7", WorkspaceID: "ws1", ID: "h1", Reason: "case", Scope: Scope{Customer: "cust-1", Period: "2026-10"}})
		if err != nil || out.State != Active || !reflect.DeepEqual(out.RemoteOnly, Listed{Total: 1, Items: []string{"far"}}) {
			t.Fatalf("%s: %+v %v", rule, out, err)
		}
		want := []string{"far"}
		if rule == ReportOnHold {
			want = nil
		}
		if !reflect.DeepEqual(out.CopyNeeded, want) {
			t.Fatalf("%s: %v", rule, out.CopyNeeded)
		}
		if got := brief(h.inspect("b1")); got != "held[]/0 risk[far]/1 operational protected=true" {
			t.Fatalf("%s: %s", rule, got)
		}
	}
}

func TestACopyFailureRecordsAGapOwnedByThePlacer(t *testing.T) {
	retain := start.Add(365 * day)
	config := DefaultConfig()
	config.OpenGaps = RefuseGaps
	h := newConfigured(t, config)
	h.register(art("far", SourceOriginal, remote("far", retain)))
	items := append(h.set("b1", "man", "map", "att", "pol", "eng", "res"), Item{SourceOriginal, "far"})
	h.confirm(targeted("b1", "t1", items))
	h.confirm(targeted("b2", "t2", h.set("b2")))
	held, err := h.r.PlaceHold(HoldSpec{Placer: "op-7", WorkspaceID: "ws1", ID: "h1", Reason: "case", Bundles: []string{"b1", "b2"}})
	if err != nil || !reflect.DeepEqual(held.CopyNeeded, []string{"far"}) {
		t.Fatalf("%+v %v", held, err)
	}
	h.register(art("loose", Document, product("loose")))
	before := h.r.dump()
	wantRefusal(t, second6(h.r.RecordCopyFailure("ws1", "h1", "loose")), NothingCovered, "an artifact outside the held bundles")
	h.unchanged(before, "nothing covered")
	wantErr(t, second6(h.r.RecordCopyFailure("ws1", "h9", "far")), ErrNotFound, "an unknown hold")
	wantErr(t, second6(h.r.RecordCopyFailure("ws2", "h1", "far")), ErrNotFound, "another workspace")
	wantErr(t, second6(h.r.RecordCopyFailure("ws1", "h1", "nowhere")), ErrNotFound, "an unknown artifact")
	wantErr(t, second6(h.r.RecordCopyFailure("ws1", "h1", "")), ErrInvalid, "no artifact")
	gaps, err := h.r.RecordCopyFailure("ws1", "h1", "far")
	if err != nil || gaps.Total != 1 {
		t.Fatalf("%+v %v", gaps, err)
	}
	id := copyGapID("h1", "far", "cust-1", "2026-10")
	stored := h.r.workspaces["ws1"].gaps[id]
	if stored == nil || stored.spec != (GapSpec{WorkspaceID: "ws1", ID: id, Customer: "cust-1", Period: "2026-10", Role: SourceOriginal, Reason: CopyFailed, Owner: "op-7", Path: "h1"}) || stored.state != GapOpen {
		t.Fatalf("%+v", stored)
	}
	if again, err := h.r.RecordCopyFailure("ws1", "h1", "far"); err != nil || !reflect.DeepEqual(again, gaps) {
		t.Fatalf("a repeat: %+v %v", again, err)
	}
	next := targeted("b3", "t3", h.set("b3"))
	if out, err := h.r.Confirm(next); err != ErrRejected || codes(out.Reasons) != "open_gap" || !reflect.DeepEqual(out.Gaps, Listed{Total: 1, Items: []string{id}}) {
		t.Fatalf("under refuse an open copy gap refuses: %+v %v", out, err)
	}
	h.r.ReleaseHold("ws1", "h1", MatterClosed)
	wantErr(t, second6(h.r.RecordCopyFailure("ws1", "h1", "far")), ErrRejected, "a released hold")
}

func second6(_ Listed, err error) error { return err }

func TestACopyFailureRespectsTheGapLimit(t *testing.T) {
	retain := start.Add(365 * day)
	h := newHarness(t, func(l *Limits) { l.Gaps = 1 })
	h.register(art("far", SourceOriginal, remote("far", retain)))
	items := append(h.set("b1", "man", "map", "att", "pol", "eng", "res"), Item{SourceOriginal, "far"})
	h.confirm(targeted("b1", "t1", items))
	if _, err := h.r.RecordGap(GapSpec{WorkspaceID: "ws1", ID: "g1", Customer: "c9", Period: "p9", Role: Result, Reason: CaptureFailed, Owner: "op-1", Path: "case"}); err != nil {
		t.Fatal(err)
	}
	h.r.PlaceHold(HoldSpec{Placer: "op-7", WorkspaceID: "ws1", ID: "h1", Reason: "case", Bundles: []string{"b1"}})
	before := h.r.dump()
	wantErr(t, second6(h.r.RecordCopyFailure("ws1", "h1", "far")), ErrLimit, "the gap limit")
	h.unchanged(before, "a copy failure over the gap limit")
}

func TestOpenGapsBindByDefaultAndRefuseWhenSet(t *testing.T) {
	gap := GapSpec{WorkspaceID: "ws1", ID: "g1", Customer: "cust-1", Period: "2026-10", Role: SourceOriginal, Reason: EmergencyRevocation, Owner: "op-1", Path: "case"}
	bind := newHarness(t, nil)
	bind.r.RecordGap(gap)
	out := bind.confirm(targeted("b1", "t1", bind.set("b1")))
	if !reflect.DeepEqual(out.Gaps, Listed{Total: 1, Items: []string{"g1"}}) {
		t.Fatalf("%+v", out)
	}
	if view, _ := bind.r.Bundle("ws1", "b1"); !reflect.DeepEqual(view.Gaps, []string{"g1"}) || view.Rules.OpenGaps != BindGaps {
		t.Fatalf("%+v", view)
	}
	config := DefaultConfig()
	config.OpenGaps = RefuseGaps
	refuse := newConfigured(t, config)
	refuse.r.RecordGap(gap)
	spec := targeted("b1", "t1", refuse.set("b1"))
	for round := 0; round < 3; round++ {
		before := refuse.r.dump()
		out, err := refuse.r.Confirm(spec)
		if err != ErrRejected || codes(out.Reasons) != "open_gap" || out.Gaps.Total != 1 {
			t.Fatalf("round %d: %+v %v", round, out, err)
		}
		refuse.unchanged(before, "a refused confirmation")
		refuse.clock.advance(100 * day)
		spec.RetainUntil = refuse.clock.at.Add(365 * day)
	}
	wantErr(t, refuse.r.CloseGap("ws1", "g1", "nowhere"), ErrNotFound, "an emergency gap with no later source cannot close")
	other := spec
	other.ID, other.Target, other.Period = "b2", "t2", "2026-11"
	refuse.confirm(other)
	refuse.register(art("later-src", SourceOriginal, product("later-src")))
	if err := refuse.r.CloseGap("ws1", "g1", "later-src"); err != nil {
		t.Fatal(err)
	}
	refuse.confirm(spec)
	if view, _ := refuse.r.Bundle("ws1", "b1"); len(view.Gaps) != 0 || view.Rules.OpenGaps != RefuseGaps {
		t.Fatalf("%+v", view)
	}
}
