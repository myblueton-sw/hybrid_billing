package fx

import (
	"reflect"
	"testing"
	"time"
)

func usdWorld(t testing.TB) *Registry {
	t.Helper()
	r, _ := open(t)
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
	return r
}

func TestSnapshotStatesAndRefusals(t *testing.T) {
	r := usdWorld(t)
	n := need("n", "USD", "KRW", "2026-11-10")
	snap, err := ready(r).Prepare("ws", "s", "preparer", []Need{n})
	if err != nil || snap.State != SnapshotPrepared || snap.Preparer != "preparer" {
		t.Fatalf("prepared: %v %+v", err, snap)
	}
	if _, err := r.Prepare("ws", "s", "other", []Need{n}); kind(err) != "conflict" {
		t.Errorf("another preparer: %v", err)
	}
	if _, err := r.Prepare("ws", "x", "", []Need{n}); kind(err) != "invalid" {
		t.Errorf("no preparer: %v", err)
	}
	if _, err := r.Convert("ws", "s", []Line{line("a", "n", "1", "USD", StateSource)}); kind(err) != "rejected" {
		t.Errorf("a prepared snapshot converted: %v", err)
	}
	for name, c := range map[string][5]string{
		"workspace": {"", "s", "rel", "ok", "invalid"}, "id": {"ws", "", "rel", "ok", "invalid"}, "releaser": {"ws", "s", "", "ok", "invalid"},
		"reference": {"ws", "s", "rel", "", "invalid"}, "missing": {"ws", "none", "rel", "ok", "not_found"}, "another workspace": {"other", "s", "rel", "ok", "not_found"},
		"the preparer": {"ws", "s", "preparer", "ok", "rejected"},
	} {
		if _, err := r.ReleaseSnapshot(c[0], c[1], c[2], c[3]); kind(err) != c[4] {
			t.Errorf("release %s: %v", name, err)
		}
	}
	released, err := r.ReleaseSnapshot("ws", "s", "rel", "ok")
	if err != nil || released.State != SnapshotReleased || released.Release.Releaser != "rel" || released.ContentDigest != snap.ContentDigest {
		t.Fatalf("released: %v %+v", err, released)
	}
	if _, err := r.ReleaseSnapshot("ws", "s", "rel", "ok"); err != nil {
		t.Errorf("identical repeat: %v", err)
	}
	if _, err := r.ReleaseSnapshot("ws", "s", "rel", "ok-2"); kind(err) != "conflict" {
		t.Errorf("another release: %v", err)
	}
	if _, err := r.Convert("ws", "s", []Line{line("a", "n", "1", "USD", StateSource)}); err != nil {
		t.Errorf("a released snapshot: %v", err)
	}
	for _, call := range []func() error{
		func() error { _, err := r.Recheck("ws", "s"); return err },
		func() error { _, err := r.ClearRecheck("ws", "s", 1); return err },
		func() error { _, err := r.MarkStale("ws", "s", 1, []string{"n"}); return err },
	} {
		if err := call(); kind(err) != "rejected" {
			t.Errorf("a recheck step on a released snapshot: %v", err)
		}
	}
	manual(t, r, key("USD", "KRW", "2026-11-10"), 2, 1, "1360")
	if got := state(t, r, "s"); got != SnapshotRecheckPending {
		t.Fatalf("a correction recorded: %s", got)
	}
	if _, err := r.Convert("ws", "s", []Line{line("a", "n", "1", "USD", StateSource)}); kind(err) != "rejected" {
		t.Errorf("a snapshot awaiting its recheck converted: %v", err)
	}
	check, err := r.Recheck("ws", "s")
	if err != nil || check.Mark != 1 || !reflect.DeepEqual(check.Changed, []string{"n"}) || check.ContentDigest == snap.ContentDigest {
		t.Fatalf("recheck: %v %+v", err, check)
	}
	if _, err := r.ClearRecheck("ws", "s", 1); kind(err) != "rejected" {
		t.Errorf("a clear of a changed snapshot: %v", err)
	}
	for name, c := range map[string]struct {
		changed []string
		want    string
	}{"none": {nil, "invalid"}, "twice": {[]string{"n", "n"}, "invalid"}, "unknown": {[]string{"m"}, "not_found"}} {
		if _, err := r.MarkStale("ws", "s", 1, c.changed); kind(err) != c.want {
			t.Errorf("stale %s: %v", name, err)
		}
	}
	stale, err := r.MarkStale("ws", "s", check.Mark, check.Changed)
	if err != nil || stale.State != SnapshotStale || !reflect.DeepEqual(stale.Changed, []string{"n"}) {
		t.Fatalf("stale: %v %+v", err, stale)
	}
	if _, err := r.MarkStale("ws", "s", 1, []string{"n"}); err != nil {
		t.Errorf("identical repeat: %v", err)
	}
	if _, err := r.ReleaseSnapshot("ws", "s", "rel", "ok"); kind(err) != "rejected" {
		t.Errorf("release of a stale snapshot: %v", err)
	}
	if _, err := r.Convert("ws", "s", []Line{line("a", "n", "1", "USD", StateSource)}); kind(err) != "rejected" {
		t.Errorf("a stale snapshot converted: %v", err)
	}
	r.RecordObservationApproval("ws", key("USD", "KRW", "2026-11-10"), 2, "boss", "ok")
	if got := state(t, r, "s"); got != SnapshotStale {
		t.Errorf("a stale snapshot marked again: %s", got)
	}
	gone, err := r.WithdrawSnapshot("ws", "s", "boss", "replaced")
	if err != nil || gone.State != SnapshotWithdrawn || gone.Withdrawal.Reason != "replaced" {
		t.Fatalf("withdrawn: %v %+v", err, gone)
	}
	if _, err := r.WithdrawSnapshot("ws", "s", "boss", "replaced"); err != nil {
		t.Errorf("identical withdrawal: %v", err)
	}
	if _, err := r.WithdrawSnapshot("ws", "s", "boss", "stopped"); kind(err) != "conflict" {
		t.Errorf("a second withdrawal: %v", err)
	}
	if _, err := r.WithdrawSnapshot("ws", "s", "boss", "typo"); kind(err) != "invalid" {
		t.Errorf("a reason: %v", err)
	}
	if listed, _ := r.Snapshots("ws", "", 3); len(listed) != 1 || listed[0].State != SnapshotWithdrawn {
		t.Errorf("listed: %+v", listed)
	}
}

func TestARecheckThatFindsNothingClearsAndAMarkDuringItSurvives(t *testing.T) {
	r := usdWorld(t)
	prepare(t, r, "s", need("n", "USD", "KRW", "2026-11-10"))
	manual(t, r, key("USD", "KRW", "2026-11-09"), 1, 1, "1349")
	if got := state(t, r, "s"); got != SnapshotReleased {
		t.Fatalf("a key the snapshot never consulted: %s", got)
	}
	recordVersion(t, r, "cust", attrs(LevelCustomer, "cust-1", "USD", "KRW"), VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodEnded})
	first, err := r.Recheck("ws", "s")
	if err != nil || first.Mark != 1 || len(first.Changed) != 1 {
		t.Fatalf("a customer version awaiting approval: %v %+v", err, first)
	}
	approveVersion(t, r, "cust", 1)
	second, err := r.Recheck("ws", "s")
	if err != nil || second.Mark != 2 || len(second.Changed) != 0 {
		t.Fatalf("an ended customer version approved: %v %+v", err, second)
	}
	if _, err := r.ClearRecheck("ws", "s", 1); kind(err) != "conflict" {
		t.Errorf("a clear after a newer mark: %v", err)
	}
	cleared, err := r.ClearRecheck("ws", "s", 2)
	if err != nil || cleared.State != SnapshotReleased || cleared.Mark != 2 {
		t.Fatalf("cleared: %v %+v", err, cleared)
	}
	if _, err := r.ClearRecheck("ws", "s", 2); err != nil {
		t.Errorf("identical clear: %v", err)
	}
	if pending, _ := r.RecheckPending("ws"); len(pending) != 0 {
		t.Errorf("pending: %+v", pending)
	}
	if _, err := r.Convert("ws", "s", []Line{line("a", "n", "1", "USD", StateSource)}); err != nil {
		t.Errorf("a cleared snapshot: %v", err)
	}
}

func TestAReleaseRechecksItsInputs(t *testing.T) {
	r := usdWorld(t)
	if _, err := ready(r).Prepare("ws", "s", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")}); err != nil {
		t.Fatal(err)
	}
	r.VoidObservation("ws", key("USD", "KRW", "2026-11-10"), 1, "clerk", "doc", "mistake")
	if _, err := r.ReleaseSnapshot("ws", "s", "rel", "ok"); kind(err) != "rejected" {
		t.Fatalf("a release after a void: %v", err)
	}
	if got := state(t, r, "s"); got != SnapshotPrepared {
		t.Fatalf("a refused release: %s", got)
	}
}

func TestEachTriggerMarksExactlyItsLinkedSnapshots(t *testing.T) {
	type world struct {
		r     *Registry
		clock *testClock
	}
	build := func(t *testing.T) world {
		r, clock := open(t)
		recordCalendar(t, r, "kr", calendarInput(1), "boss")
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
		business := dated(1, "2026-01-01", ConstructionDirect)
		business.Rule, business.MaxDays, business.Calendar = RulePreviousBusinessDay, 3, "kr"
		policyVersion(t, r, "jpy", attrs(LevelContract, "con-1", "JPY", "KRW"), business)
		average := pricing(VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodMonthlyAverage, RateSource: "bank", Series: "deal", Construction: ConstructionDirect, Month: MonthPrevious, Averaging: AveragingBusinessDays, Calendar: "kr"})
		policyVersion(t, r, "eur", attrs(LevelContract, "con-1", "EUR", "KRW"), average)
		feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
		feed(t, r, key("JPY", "KRW", "2026-11-06"), 1, 100, "905")
		for day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC); day.Month() == time.October; day = day.AddDate(0, 0, 1) {
			if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
				feed(t, r, key("EUR", "KRW", dateText(day)), 1, 1, "1450")
			}
		}
		prepare(t, r, "usd", need("n", "USD", "KRW", "2026-11-10"))
		prepare(t, r, "jpy", need("n", "JPY", "KRW", "2026-11-09"))
		prepare(t, r, "eur", need("n", "EUR", "KRW", "2026-11-10"))
		prepare(t, r, "held", need("n", "USD", "KRW", "2026-11-12"))
		prepare(t, r, "future", need("n", "USD", "KRW", "2026-11-20"))
		prepare(t, r, "con2", Need{ID: "n", Purpose: "billing", Source: "USD", Target: "KRW", Customer: "cust-2", Contract: "con-2", Date: "2026-11-10"})
		ready(r).Prepare("ws", "unreleased", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")})
		prepare(t, r, "gone", need("n", "USD", "KRW", "2026-11-10"))
		r.WithdrawSnapshot("ws", "gone", "boss", "stopped")
		return world{r, clock}
	}
	all := []string{"usd", "jpy", "eur", "held", "future", "con2", "unreleased", "gone"}
	for name, c := range map[string]struct {
		trigger func(t *testing.T, w world)
		marked  []string
	}{
		"a corrected value": {func(t *testing.T, w world) { manual(t, w.r, key("USD", "KRW", "2026-11-10"), 2, 1, "1360") }, []string{"usd"}},
		"a void": {func(t *testing.T, w world) {
			w.r.VoidObservation("ws", key("USD", "KRW", "2026-11-10"), 1, "clerk", "doc", "mistake")
		}, []string{"usd"}},
		"a first value a held entry asked for": {func(t *testing.T, w world) { feed(t, w.r, key("USD", "KRW", "2026-11-12"), 1, 1, "1351") }, []string{"held"}},
		"a value on the date of a future need": {func(t *testing.T, w world) { feed(t, w.r, key("USD", "KRW", "2026-11-20"), 1, 1, "1351") }, []string{"future"}},
		"a failed fetch a held entry asked for": {func(t *testing.T, w world) {
			w.r.RecordFetchOutcome("ws", FetchOutcome{Key: key("USD", "KRW", "2026-11-12"), Attempt: 1, Outcome: OutcomeFailed, Failure: FailureTimeout, Provider: "fxsim", Actor: "fx-fetch"})
		}, []string{"held"}},
		"an equal refetch of a used value": {func(t *testing.T, w world) {
			w.r.RecordFetchOutcome("ws", FetchOutcome{Key: key("USD", "KRW", "2026-11-10"), Attempt: 1, Outcome: OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
		}, nil},
		"a changed refetch of a used value": {func(t *testing.T, w world) {
			w.r.RecordFetchOutcome("ws", FetchOutcome{Key: key("USD", "KRW", "2026-11-10"), Attempt: 1, Outcome: OutcomeFetched, Unit: 1, Value: "1352", Provider: "fxsim", Actor: "fx-fetch"})
		}, []string{"usd"}},
		"a value on the held business day":     {func(t *testing.T, w world) { feed(t, w.r, key("JPY", "KRW", "2026-11-09"), 1, 100, "906") }, nil},
		"a value on the previous business day": {func(t *testing.T, w world) { manual(t, w.r, key("JPY", "KRW", "2026-11-06"), 2, 100, "907") }, []string{"jpy"}},
		"a business day of the average":        {func(t *testing.T, w world) { manual(t, w.r, key("EUR", "KRW", "2026-10-15"), 2, 1, "1451") }, []string{"eur"}},
		"a weekend day of the average":         {func(t *testing.T, w world) { feed(t, w.r, key("EUR", "KRW", "2026-10-17"), 1, 1, "1451") }, nil},
		"a calendar revision":                  {func(t *testing.T, w world) { recordCalendar(t, w.r, "kr", calendarInput(2)) }, []string{"jpy", "eur"}},
		"a higher-precedence policy": {func(t *testing.T, w world) {
			policyVersion(t, w.r, "cust", attrs(LevelCustomer, "cust-1", "USD", "KRW"), dated(1, "2026-11-13", ConstructionDirect))
		}, []string{"future"}},
		"an msp default": {func(t *testing.T, w world) {
			policyVersion(t, w.r, "msp", attrs(LevelMSP, "", "USD", "KRW"), dated(1, "2026-11-01", ConstructionDirect))
		}, []string{"usd", "held", "future", "con2"}},
		"a policy withdrawal": {func(t *testing.T, w world) { w.r.WithdrawPolicyVersion("ws", "usd", 1, "boss", "mistake") }, []string{"usd", "held", "future"}},
		"a quanta change": {func(t *testing.T, w world) {
			w.r.SetQuanta(map[string]string{"KRW": "0.01", "JPY": "1", "USD": "1", "EUR": "1"})
		}, []string{"usd", "jpy", "eur", "held", "future", "con2"}},
		"another workspace": {func(t *testing.T, w world) {
			w.r.RecordObservation("other", ObservationInput{Key: key("USD", "KRW", "2026-11-10"), Revision: 1, Unit: 1, Value: "1", Origin: OriginManual, Evidence: "doc", Recorder: "clerk"})
		}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			w := build(t)
			before := map[string]string{}
			for _, id := range all {
				before[id] = state(t, w.r, id)
			}
			c.trigger(t, w)
			want := map[string]bool{}
			for _, id := range c.marked {
				want[id] = true
			}
			for _, id := range all {
				got := state(t, w.r, id)
				if want[id] && got != SnapshotRecheckPending || !want[id] && got != before[id] {
					t.Errorf("%s: %s, before %s", id, got, before[id])
				}
			}
		})
	}
}

func TestTheFeedPathOfRecordObservationAwaitsApproval(t *testing.T) {
	r, _ := open(t)
	k := key("USD", "KRW", "2026-11-10")
	feed(t, r, k, 1, 1, "1350")
	view, err := r.RecordObservation("ws", ObservationInput{Key: k, Revision: 2, Unit: 1, Value: "1360", Origin: OriginFeed, Recorder: "loader"})
	if err != nil || view.State != ObservationAwaiting {
		t.Fatalf("a feed revision above 1: %v %+v", err, view)
	}
	if _, err := r.RecordObservationApproval("ws", k, 2, "loader", "ok"); kind(err) != "rejected" {
		t.Errorf("approved by its recorder: %v", err)
	}
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	if got := reason(t, r, "s", need("n", "USD", "KRW", "2026-11-10")); got != "held:awaiting_approval" {
		t.Errorf("an unapproved feed revision: %s", got)
	}
}

func TestRecheckFindsEachKindOfChange(t *testing.T) {
	for name, c := range map[string]struct {
		date   string
		change func(t *testing.T, r *Registry, clock *testClock)
	}{
		"a corrected observation": {"2026-11-06", func(t *testing.T, r *Registry, clock *testClock) {
			manual(t, r, key("USD", "KRW", "2026-11-06"), 2, 1, "1351")
			r.RecordObservationApproval("ws", key("USD", "KRW", "2026-11-06"), 2, "boss", "ok")
		}},
		"an approved void": {"2026-11-06", func(t *testing.T, r *Registry, clock *testClock) {
			r.VoidObservation("ws", key("USD", "KRW", "2026-11-06"), 1, "clerk", "doc", "mistake")
			r.RecordVoidApproval("ws", key("USD", "KRW", "2026-11-06"), 1, "boss", "ok")
		}},
		"a calendar revision": {"2026-11-09", func(t *testing.T, r *Registry, clock *testClock) {
			in := calendarInput(2)
			in.Holidays = nil
			recordCalendar(t, r, "kr", in, "boss")
		}},
		"a policy version": {"2026-11-12", func(t *testing.T, r *Registry, clock *testClock) {
			fixed := pricing(VersionInput{Version: 1, Effective: "2026-11-10", Author: "author", Method: MethodFixed, Construction: ConstructionDirect, Unit: 1, Value: "1300", Evidence: "doc"})
			policyVersion(t, r, "cust", attrs(LevelCustomer, "cust-1", "USD", "KRW"), fixed)
		}},
		"a held entry that now resolves": {"2026-11-16", func(t *testing.T, r *Registry, clock *testClock) {
			clock.set(time.Date(2026, 11, 17, 3, 0, 0, 0, time.UTC))
			feed(t, r, key("USD", "KRW", "2026-11-16"), 1, 1, "1352")
		}},
	} {
		r, clock := open(t)
		recordCalendar(t, r, "kr", calendarInput(1), "boss")
		v := dated(1, "2026-01-01", ConstructionDirect)
		v.Rule, v.MaxDays, v.Calendar = RulePreviousBusinessDay, 3, "kr"
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), v)
		feed(t, r, key("USD", "KRW", "2026-11-06"), 1, 1, "1350")
		feed(t, r, key("USD", "KRW", "2026-11-09"), 1, 1, "1349")
		prepare(t, r, "s", need("n", "USD", "KRW", c.date))
		c.change(t, r, clock)
		check, err := r.Recheck("ws", "s")
		if err != nil || len(check.Changed) != 1 {
			t.Errorf("%s: %v %+v", name, err, check)
			continue
		}
		if stale, err := r.MarkStale("ws", "s", check.Mark, check.Changed); err != nil || stale.State != SnapshotStale {
			t.Errorf("%s stale: %v", name, err)
		}
	}
}

func TestApprovalsOfWhatAReleasedSnapshotWaitedForMarkIt(t *testing.T) {
	k := key("USD", "KRW", "2026-11-10")
	for name, c := range map[string]struct {
		pending func(r *Registry)
		approve func(r *Registry)
	}{
		"a corrected value": {func(r *Registry) { manual(t, r, k, 2, 1, "1360") }, func(r *Registry) { r.RecordObservationApproval("ws", k, 2, "boss", "ok") }},
		"a void":            {func(r *Registry) { r.VoidObservation("ws", k, 1, "clerk", "doc", "mistake") }, func(r *Registry) { r.RecordVoidApproval("ws", k, 1, "boss", "ok") }},
		"a first fetched value": {func(r *Registry) {
			r.RecordFetchOutcome("ws", FetchOutcome{Key: key("USD", "KRW", "2026-11-12"), Attempt: 1, Outcome: OutcomeFailed, Failure: FailureTimeout, Provider: "fxsim", Actor: "fx-fetch"})
		}, func(r *Registry) {
			r.RecordFetchOutcome("ws", FetchOutcome{Key: key("USD", "KRW", "2026-11-12"), Attempt: 2, Outcome: OutcomeFetched, Unit: 1, Value: "1351", Provider: "fxsim", Actor: "fx-fetch"})
		}},
	} {
		r := usdWorld(t)
		c.pending(r)
		prepare(t, r, "s", need("n", "USD", "KRW", "2026-11-10"), need("m", "USD", "KRW", "2026-11-12"))
		c.approve(r)
		if got := state(t, r, "s"); got != SnapshotRecheckPending {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestARemovedCurrencyMarksItsSnapshots(t *testing.T) {
	r := usdWorld(t)
	prepare(t, r, "s", need("n", "USD", "KRW", "2026-11-10"))
	if err := r.SetQuanta(map[string]string{"USD": "1", "JPY": "1", "EUR": "1", "GBP": "1", "CHF": "1"}); err != nil {
		t.Fatal(err)
	}
	if got := state(t, r, "s"); got != SnapshotRecheckPending {
		t.Fatalf("a removed target: %s", got)
	}
	if got := reason(t, r, "t", need("n", "USD", "KRW", "2026-11-10")); got != "held:quantum_mismatch" {
		t.Fatalf("a target outside the table: %s", got)
	}
}

func TestAPolicyDateIsJudgedOnTheNeedsOfItsScope(t *testing.T) {
	r := usdWorld(t)
	prepare(t, r, "s", need("n", "USD", "KRW", "2026-11-10"), need("m", "JPY", "KRW", "2026-11-20"))
	policyVersion(t, r, "msp", attrs(LevelMSP, "", "USD", "KRW"), dated(1, "2026-11-15", ConstructionDirect))
	if got := state(t, r, "s"); got != SnapshotReleased {
		t.Fatalf("a USD version after the USD need, beside a later JPY need: %s", got)
	}
}

func TestStatsCountTheIndex(t *testing.T) {
	r := usdWorld(t)
	if got := r.Stats("ws"); got.Snapshots != 0 || got.Links != 0 || got.Keys != 1 || got.Policies != 1 || got.Failed {
		t.Fatalf("before: %+v", got)
	}
	prepare(t, r, "s", need("n", "USD", "KRW", "2026-11-10"))
	if got := r.Stats("ws"); got.Released != 1 || got.Links == 0 {
		t.Fatalf("released: %+v", got)
	}
	feed(t, r, key("USD", "KRW", "2026-11-10"), 2, 1, "1360")
	if got := r.Stats("ws"); got.Released != 0 || got.Pending != 1 {
		t.Fatalf("pending: %+v", got)
	}
	if _, err := r.WithdrawSnapshot("ws", "s", "boss", "mistake"); err != nil {
		t.Fatal(err)
	}
	if got := r.Stats("ws"); got.Links != 0 || got.Snapshots != 1 || r.Stats("other") != (Stats{}) || r.Offset() != 0 {
		t.Fatalf("withdrawn: %+v", got)
	}
}
