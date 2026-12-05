package claims

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func pinned(a Application) Application {
	a.Pinned, a.Lifetime = true, 0
	return a
}

func withRule() Revision {
	return Revision{From: "2026-01-01", To: "2027-01-01", Path: PathResale, Components: []Component{
		comp("usage", KindCSPUsage, true, RoutePlatform, "main", "main.rule"),
		comp("fee", KindMSPService, true, RoutePlatform, "fee-1", "fee-1.rule", "fee-2"),
		comp("open", KindMSPService, true, RouteUnknown, "o"),
	}}
}

func ruleLevel(id, component, instance, amount string, credit bool) Application {
	return Application{ID: id, Scope: Scope{Contract: "c1", Component: component, Instance: instance}, Start: "2026-03-01", End: "2026-04-01", Mode: ModeInterval,
		Quantity: "1", Amount: amount, Currency: "USD", Calculation: "calc-1", Credit: credit, Pinned: true}
}

func batchOf(t testing.TB, r *Registry, apps ...Application) []ApplicationView {
	t.Helper()
	views, refusal, err := r.ReserveBatch("ws", apps, "runner-1")
	if err != nil || refusal != (BatchRefusal{}) {
		t.Fatalf("batch: %v %+v", err, refusal)
	}
	return views
}

func TestPinnedReservationsNeverExpire(t *testing.T) {
	r, clock := openWith(t)
	eligible(t, r, "c1", 1, resale())
	a := pinned(monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100"))
	d := reserve(t, r, a)
	if d.Reason != "" || d.Application.State != StateReserved || !d.Application.Expiry.IsZero() {
		t.Fatalf("pinned: %+v", d)
	}
	clock.advance(400 * 24 * time.Hour)
	if v, _ := r.Application("ws", "a"); v.State != StateReserved {
		t.Fatalf("a pinned reservation stays active: %s", v.State)
	}
	if reason := refused(t, r, monthly("b", "c1", "fee-1", "2026-03-10", "2026-03-20", "1")); reason != ReasonAlreadyClaimed {
		t.Fatalf("a pinned reservation claims its month: %s", reason)
	}
	withLifetime := a
	withLifetime.ID, withLifetime.Lifetime = "c", 60
	noLifetime := monthly("d", "c1", "fee-2", "2026-03-01", "2026-04-01", "1")
	noLifetime.Lifetime = 0
	negative := pinned(noLifetime)
	negative.Lifetime = -1
	credited := usage("e", "c1", "line-1", "1", "1")
	credited.Credit = true
	for _, bad := range []Application{withLifetime, noLifetime, negative, credited} {
		if _, err := r.Reserve("ws", bad, "runner-1"); kind(err) != "invalid" {
			t.Fatalf("%s: %v", bad.ID, err)
		}
	}
	if v, err := r.Release("ws", "a", "runner-1"); err != nil || v.State != StateReleased {
		t.Fatalf("a pinned reservation is released only by Release: %v %+v", err, v)
	}
	reserved(t, r, monthly("b", "c1", "fee-1", "2026-03-10", "2026-03-20", "1"))
}

func TestConfirmPinned(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	batchOf(t, r, pinned(monthly("a", "c1", "fee-1", "2026-02-15", "2026-03-15", "100")), pinned(usage("u", "c1", "line-1", "10", "5")),
		monthly("plain", "c1", "fee-2", "2026-02-01", "2026-03-01", "1"))
	later := resale()
	later.From = "2026-03-01"
	eligible(t, r, "c1", 2, later)
	if _, refusal, err := r.Confirm("ws", []string{"a"}, "runner-1"); kind(err) != "rejected" || refusal.Reason != ReasonNoEligibility {
		t.Fatalf("Confirm keeps N6: %v %+v", err, refusal)
	}
	if _, refusal, err := r.ConfirmPinned("ws", []string{"u", "plain"}, "runner-1"); kind(err) != "rejected" || refusal != (Refusal{Application: "plain"}) {
		t.Fatalf("an unpinned member: %v %+v", err, refusal)
	}
	if v, _ := r.Application("ws", "u"); v.State != StateReserved {
		t.Fatal("all or none")
	}
	views, _, err := r.ConfirmPinned("ws", []string{"a", "u"}, "runner-2")
	if err != nil || views[0].State != StateConfirmed || views[1].State != StateConfirmed || views[0].ConfirmedBy != "runner-2" {
		t.Fatalf("no re-judgement of eligibility: %v %+v", err, views)
	}
	if views, _, err := r.ConfirmPinned("ws", []string{"u"}, "runner-3"); err != nil || views[0].ConfirmedBy != "runner-2" {
		t.Fatalf("a repeat: %v %+v", err, views)
	}
	batchOf(t, r, pinned(usage("v", "c1", "line-2", "10", "5")))
	r.Release("ws", "v", "runner-1")
	if _, refusal, err := r.ConfirmPinned("ws", []string{"v"}, "runner-1"); kind(err) != "rejected" || refusal != (Refusal{Application: "v"}) {
		t.Fatalf("a released member: %v %+v", err, refusal)
	}
	checks := []struct {
		ids  []string
		want string
	}{
		{[]string{"a", "u", "v", "plain", "x"}, "limit"},
		{[]string{"a", "a"}, "invalid"},
		{[]string{"bad id"}, "invalid"},
		{nil, "invalid"},
		{[]string{"missing"}, "not_found"},
	}
	for _, c := range checks {
		if _, _, err := r.ConfirmPinned("ws", c.ids, "runner-1"); kind(err) != c.want {
			t.Fatalf("%v: %v", c.ids, err)
		}
	}
	if _, _, err := r.ConfirmPinned("other", []string{"a"}, "runner-1"); kind(err) != "not_found" {
		t.Fatal("tenant boundary")
	}
	if _, _, err := r.ConfirmPinned("ws", []string{"a"}, ""); kind(err) != "invalid" {
		t.Fatal("actor")
	}
}

func TestABatchIsAllOrNone(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	first := monthly("m-a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")
	second := monthly("m-b", "c1", "fee-2", "2026-03-01", "2026-04-01", "100")
	third := monthly("m-c", "c1", "fee-1", "2026-03-15", "2026-04-15", "100")
	_, refusal, err := r.ReserveBatch("ws", []Application{first, second, third}, "runner-1")
	if err != nil || refusal != (BatchRefusal{Index: 2, Application: "m-c", Reason: ReasonAlreadyClaimed}) {
		t.Fatalf("the third overlaps the first: %v %+v", err, refusal)
	}
	for _, id := range []string{"m-a", "m-b", "m-c"} {
		if _, err := r.Application("ws", id); kind(err) != "not_found" {
			t.Fatalf("%s stored", id)
		}
	}
	if _, err := r.Coverage("ws", first.Scope); kind(err) != "not_found" {
		t.Fatal("no scope left behind")
	}
	r2, _ := openWith(t)
	if refusal, err := r2.Check("ws", []Application{first}, "runner-1", false); err != nil || refusal.Reason != ReasonNoEligibility {
		t.Fatalf("check: %v %+v", err, refusal)
	}
	if len(r2.workspaces) != 0 {
		t.Fatal("no workspace created by a refused batch")
	}
	views := batchOf(t, r, third, first.Scope.withID(first, "m-x", "2026-01-01", "2026-02-01"), second)
	if len(views) != 3 || views[0].Application.ID != "m-c" || views[1].Application.ID != "m-x" || views[2].Application.ID != "m-b" {
		t.Fatalf("views in the caller's order: %+v", views)
	}
	repeat := batchOf(t, r, second, third)
	if repeat[0].Digest != views[2].Digest || repeat[1].State != StateReserved {
		t.Fatalf("a repeat returns the stored applications: %+v", repeat)
	}
}

func (s Scope) withID(a Application, id, from, to string) Application {
	a.ID, a.Scope, a.Start, a.End = id, s, from, to
	return a
}

func TestLaterMembersSeeEarlierOnes(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	_, refusal, err := r.ReserveBatch("ws", []Application{usage("u-b", "c1", "line-1", "50", "25"), usage("u-a", "c1", "line-1", "60", "30")}, "runner-1")
	if err != nil || refusal != (BatchRefusal{Index: 0, Application: "u-b", Reason: ReasonCapacityExceeded}) {
		t.Fatalf("judged in canonical order: %v %+v", err, refusal)
	}
	mismatch := usage("u-c", "c1", "line-1", "1", "1")
	mismatch.CapQuantity = "90"
	_, refusal, _ = r.ReserveBatch("ws", []Application{usage("u-d", "c1", "line-1", "1", "1"), mismatch}, "runner-1")
	if refusal.Reason != ReasonCapacityMismatch || refusal.Application != "u-d" || refusal.Index != 0 {
		t.Fatalf("capacity set by an earlier member: %+v", refusal)
	}
	if _, err := r.Source("ws", "line-1"); kind(err) != "not_found" {
		t.Fatal("no source left behind")
	}
	batchOf(t, r, usage("u-1", "c1", "line-1", "40", "20"), usage("u-2", "c1", "line-1", "60", "30"))
	src, _ := r.Source("ws", "line-1")
	if src.UsedQuantity != "100" || src.UsedAmount != "50" {
		t.Fatalf("source: %+v", src)
	}
}

func TestBatchErrorsRollBack(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	reserved(t, r, monthly("held", "c1", "fee-2", "2026-01-01", "2026-02-01", "1"))
	good := monthly("g", "c1", "fee-1", "2026-03-01", "2026-04-01", "1")
	lost := monthly("z", "c1", "fee-1", "2026-05-01", "2026-06-01", "1")
	lost.Replaces = "missing"
	if _, refusal, err := r.ReserveBatch("ws", []Application{lost, good}, "runner-1"); kind(err) != "not_found" || refusal.Index != 0 || refusal.Application != "z" {
		t.Fatalf("lookup: %v %+v", err, refusal)
	}
	conflict := monthly("held", "c1", "fee-2", "2026-01-01", "2026-02-01", "2")
	if _, refusal, err := r.ReserveBatch("ws", []Application{good, conflict}, "runner-1"); kind(err) != "conflict" || refusal.Application != "held" {
		t.Fatalf("conflict: %v %+v", err, refusal)
	}
	if _, err := r.Application("ws", "g"); kind(err) != "not_found" {
		t.Fatal("an error rolls back earlier members")
	}
	if v, _ := r.Application("ws", "held"); v.State != StateReserved {
		t.Fatal("the stored application is untouched")
	}
	replacing := monthly("h2", "c1", "fee-2", "2026-01-01", "2026-02-01", "3")
	replacing.Replaces = "held"
	if _, refusal, err := r.ReserveBatch("ws", []Application{replacing, supportFee("o", "2026-01-01", "2026-02-01", "1")}, "runner-1"); err != nil || refusal.Reason != ReasonNotEligible {
		t.Fatalf("refusal after a replacement: %v %+v", err, refusal)
	}
	if v, _ := r.Application("ws", "held"); v.State != StateReserved || v.ReplacedBy != "" {
		t.Fatalf("the replacement is undone: %+v", v)
	}
	five := []Application{good, lost, conflict, replacing, monthly("q", "c1", "fee-1", "2026-07-01", "2026-08-01", "1")}
	twice := []Application{good, good}
	bad := good
	bad.Currency = "usd"
	for name, c := range map[string][]Application{"limit": five, "invalid": twice, "form": {bad}, "empty": nil} {
		want := "invalid"
		if name == "limit" {
			want = "limit"
		}
		if _, _, err := r.ReserveBatch("ws", c, "runner-1"); kind(err) != want {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := r.Check("ws", c, "runner-1", false); kind(err) != want {
			t.Fatalf("check %s: %v", name, err)
		}
	}
	if _, _, err := r.ReserveBatch("ws", []Application{good}, "bad actor"); kind(err) != "invalid" {
		t.Fatal("actor")
	}
	if _, _, err := r.ReserveBatch("bad ws", []Application{good}, "runner-1"); kind(err) != "invalid" {
		t.Fatal("workspace")
	}
	full, _ := openWith(t)
	eligible(t, full, "c1", 1, resale())
	for index := 0; index < 11; index++ {
		month := time.Date(2026, time.Month(index+1), 1, 0, 0, 0, 0, time.UTC)
		reserved(t, full, monthly("f"+month.Format("01"), "c1", "fee-1", month.Format(time.DateOnly), month.AddDate(0, 1, 0).Format(time.DateOnly), "1"))
	}
	if _, refusal, err := full.ReserveBatch("ws", []Application{monthly("y1", "c1", "fee-2", "2026-01-01", "2026-02-01", "1"),
		monthly("y2", "c1", "fee-2", "2026-02-01", "2026-03-01", "1")}, "runner-1"); kind(err) != "limit" || refusal.Application != "y2" {
		t.Fatalf("room counts earlier members: %v %+v", err, refusal)
	}
	if _, err := full.Application("ws", "y1"); kind(err) != "not_found" {
		t.Fatal("room rolls back")
	}
}

func TestReplacingAPinnedReservation(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	batchOf(t, r, pinned(monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")))
	other := pinned(monthly("b", "c1", "fee-2", "2026-03-01", "2026-04-01", "100"))
	other.Replaces = "a"
	if _, _, err := r.ReserveBatch("ws", []Application{other}, "runner-1"); kind(err) != "rejected" {
		t.Fatalf("across scopes: %v", err)
	}
	same := pinned(monthly("c", "c1", "fee-1", "2026-03-01", "2026-04-01", "120"))
	same.Replaces = "a"
	views := batchOf(t, r, same)
	if v, _ := r.Application("ws", "a"); v.State != StateReplaced || v.ReplacedBy != "c" || views[0].State != StateReserved {
		t.Fatalf("replaced: %+v", v)
	}
}

func TestRuleLevelScopeBesideTheUsageScope(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, withRule())
	usageLine := pinned(usage("u", "c1", "line-1", "10", "5"))
	flat := ruleLevel("flat", "usage", "main.rule", "30", false)
	discount := ruleLevel("disc", "fee", "fee-1.rule", "5", true)
	fee := ruleLevel("fee", "fee", "fee-1", "0", false)
	views := batchOf(t, r, usageLine, flat, discount, fee)
	if !views[2].Application.Credit || views[3].Application.Amount != "0" {
		t.Fatalf("credit and zero sums are stored: %+v", views)
	}
	clash := ruleLevel("clash", "usage", "main", "1", false)
	if refusal, err := r.Check("ws", []Application{clash}, "runner-1", false); err != nil || refusal.Reason != ReasonModeMismatch {
		t.Fatalf("one mode per scope: %v %+v", err, refusal)
	}
	again := ruleLevel("flat-2", "usage", "main.rule", "30", false)
	if refusal, _ := r.Check("ws", []Application{again}, "runner-2", false); refusal.Reason != ReasonAlreadyClaimed {
		t.Fatalf("a second candidate cannot add a rule-level charge: %+v", refusal)
	}
	held := ruleLevel("h", "open", "o", "1", false)
	if refusal, err := r.Check("ws", []Application{held}, "runner-1", false); err != nil || refusal.Reason != ReasonRouteUnknown {
		t.Fatalf("unknown route: %v %+v", err, refusal)
	}
}

func TestPinnedAndCreditDigests(t *testing.T) {
	a := monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")
	base := []string{applicationLabel, "ws", "a", "c1", "fee", "fee-1", "2026-03-01", "2026-04-01", ModeInterval, "", "", "", "1", "100", "USD", "calc-1", "", "", ""}
	if applicationDigest("ws", a) != printed(base...) {
		t.Fatal("an application without the new members prints as before")
	}
	p := pinned(a)
	if applicationDigest("ws", p) != printed(append(append([]string{}, base...), "", "pinned")...) {
		t.Fatal("pinned")
	}
	c := a
	c.Credit = true
	if applicationDigest("ws", c) != printed(append(append([]string{}, base...), "credit", "")...) {
		t.Fatal("credit")
	}
	c.Pinned, c.Lifetime = true, 0
	if applicationDigest("ws", c) != printed(append(append([]string{}, base...), "credit", "pinned")...) {
		t.Fatal("both")
	}
	if applicationDigest("ws", p) == applicationDigest("ws", a) {
		t.Fatal("pinned changes the digest")
	}
}

func TestApplicationIdentifiers(t *testing.T) {
	id := ApplicationID("ws", "cand-1", "d1", "row-1")
	if id != "ca-"+printed(identityLabel, "ws", "cand-1", "d1", "row-1")[:40] || !validID(id) || len(id) != 43 {
		t.Fatalf("id: %s", id)
	}
	if id != ApplicationID("ws", "cand-1", "d1", "row-1") {
		t.Fatal("deterministic")
	}
	for _, other := range []string{ApplicationID("ws2", "cand-1", "d1", "row-1"), ApplicationID("ws", "cand-2", "d1", "row-1"),
		ApplicationID("ws", "cand-1", "d2", "row-1"), ApplicationID("ws", "cand-1", "d1", "row-2"), ApplicationID("ws", "cand-1d", "1", "row-1")} {
		if other == id {
			t.Fatal("every member is printed")
		}
	}
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	a := pinned(monthly(id, "c1", "fee-1", "2026-03-01", "2026-04-01", "100"))
	first := batchOf(t, r, a)
	again := batchOf(t, r, a)
	if first[0].Digest != again[0].Digest || again[0].ReservedBy != "runner-1" {
		t.Fatal("a re-sent batch under the same identifiers is an identical repeat")
	}
}

func supportFee(id, from, to, amount string) Application {
	a := monthly(id, "c1", "fee-1", from, to, amount)
	a.Scope = Scope{Contract: "c1", Component: "support", Instance: "s"}
	return a
}

func TestConcurrentBatches(t *testing.T) {
	for round := 0; round < 20; round++ {
		r, _ := openWith(t)
		eligible(t, r, "c1", 1, resale())
		var wg sync.WaitGroup
		accepted := make(chan string, 8)
		for worker := 0; worker < 8; worker++ {
			wg.Add(1)
			go func(worker int) {
				defer wg.Done()
				id := fmt.Sprintf("w%d", worker)
				_, refusal, err := r.ReserveBatch("ws", []Application{monthly(id+"-m", "c1", "fee-1", "2026-03-01", "2026-04-01", "100"),
					usage(id+"-u", "c1", "line-1", "40", "20")}, "runner-1")
				if err == nil && refusal.Reason == "" {
					accepted <- id
				}
			}(worker)
		}
		wg.Wait()
		close(accepted)
		winners := []string{}
		for id := range accepted {
			winners = append(winners, id)
		}
		src, _ := r.Source("ws", "line-1")
		if len(winners) != 1 || src.UsedQuantity != "40" || len(src.Remaining) != 1 || src.Remaining[0].Application != winners[0]+"-u" {
			t.Fatalf("exactly one whole batch: %v %+v", winners, src)
		}
	}
}

func TestCanonicalOrderAcrossScopes(t *testing.T) {
	cases := []struct {
		first, second Scope
	}{
		{Scope{Contract: "c1", Component: "usage", Instance: "main"}, Scope{Contract: "c2", Component: "usage", Instance: "main"}},
		{Scope{Contract: "c1", Component: "fee", Instance: "fee-1"}, Scope{Contract: "c1", Component: "usage", Instance: "main"}},
		{Scope{Contract: "c1", Component: "usage", Instance: "main"}, Scope{Contract: "c1", Component: "usage", Instance: "main.rule"}},
	}
	for _, c := range cases {
		for _, flip := range []bool{false, true} {
			r, _ := openWith(t)
			eligible(t, r, "c1", 1, withRule())
			eligible(t, r, "c2", 1, withRule())
			early, late := usage("z-early", "c1", "line-1", "1", "1"), usage("a-late", "c1", "line-1", "1", "1")
			early.Scope, late.Scope = c.first, c.second
			batch := []Application{early, late}
			if flip {
				batch = []Application{late, early}
			}
			if refusal, err := r.Check("ws", batch, "runner-1", false); err != nil || refusal.Application != "a-late" || refusal.Reason != ReasonSourceInOtherScope {
				t.Fatalf("%+v flip %v: %v %+v", c, flip, err, refusal)
			}
		}
	}
}

func TestBoundsOfTheNewForms(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	negative := monthly("n", "c1", "fee-1", "2026-03-01", "2026-04-01", "1")
	negative.Lifetime = -1
	if _, err := r.Reserve("ws", negative, "runner-1"); kind(err) != "invalid" {
		t.Fatalf("an unpinned negative lifetime: %v", err)
	}
	day := monthly("d", "c1", "fee-1", "2026-03-01", "2026-04-01", "1")
	day.Lifetime = maxLifetime
	reserved(t, r, day)
	credit := ruleLevel("cr", "fee", "fee-2", "5", true)
	credit.Scope.Contract = "c1"
	if d := reserve(t, r, credit); d.Reason != "" || !d.Application.Application.Credit {
		t.Fatalf("a credit in interval mode: %+v", d)
	}
	billedPinned := pinned(monthly("p", "c1", "fee-1", "2026-05-01", "2026-06-01", "100"))
	batchOf(t, r, billedPinned)
	if _, _, err := r.ConfirmPinned("ws", []string{"p"}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	reverse(t, r, "rv", "p", "1", "100")
	if views, _, err := r.ConfirmPinned("ws", []string{"p"}, "runner-1"); err != nil || views[0].State != StateReversed {
		t.Fatalf("a reversed pinned application is a repeat: %v %+v", err, views)
	}
}

func TestPinnedReplacementAndRepeats(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, resale())
	batchOf(t, r, pinned(monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100")))
	loose := monthly("b", "c1", "fee-1", "2026-03-01", "2026-04-01", "120")
	loose.Replaces = "a"
	if _, _, err := r.ReserveBatch("ws", []Application{loose}, "runner-1"); kind(err) != "rejected" {
		t.Fatalf("an unpinned replacement of a pinned reservation: %v", err)
	}
	if v, _ := r.Application("ws", "a"); v.State != StateReserved {
		t.Fatal("unchanged")
	}
	held := pinned(loose)
	views := batchOf(t, r, held)
	if v, _ := r.Application("ws", "a"); v.State != StateReplaced || views[0].State != StateReserved {
		t.Fatalf("a pinned replacement: %+v", v)
	}
	if _, _, err := r.ReserveBatch("ws", []Application{pinned(monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "100"))}, "runner-1"); kind(err) != "rejected" {
		t.Fatalf("a repeat of a replaced pinned reservation: %v", err)
	}
	unpinned := monthly("u", "c1", "fee-2", "2026-03-01", "2026-04-01", "1")
	reserved(t, r, unpinned)
	r.Release("ws", "u", "runner-1")
	if d, err := r.Reserve("ws", unpinned, "runner-1"); err != nil || d.Application.State != StateReleased {
		t.Fatalf("an unpinned repeat returns the stored state: %v %+v", err, d)
	}
	again := pinned(monthly("p", "c1", "fee-2", "2026-05-01", "2026-06-01", "1"))
	batchOf(t, r, again)
	r.Release("ws", "p", "runner-1")
	if _, refusal, err := r.ReserveBatch("ws", []Application{again}, "runner-1"); kind(err) != "rejected" || refusal.Application != "p" {
		t.Fatalf("a repeat of a released pinned reservation: %v %+v", err, refusal)
	}
	if v, _ := r.Application("ws", "p"); v.State != StateReleased {
		t.Fatalf("state unchanged: %s", v.State)
	}
	if refusal, err := r.Check("ws", []Application{again}, "runner-1", false); kind(err) != "rejected" || refusal.Application != "p" {
		t.Fatalf("check: %v %+v", err, refusal)
	}
}
