package claims

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

type refReversal struct {
	id        string
	quantity  *big.Rat
	amount    *big.Rat
	effective bool
	author    string
}

type refApp struct {
	a         Application
	quantity  *big.Rat
	amount    *big.Rat
	state     string
	expiry    time.Time
	reversals []*refReversal
	confirmed bool
}

type refSource struct {
	quantity, amount *big.Rat
	currency         string
	apps             []*refApp
}

type model struct {
	now     time.Time
	apps    map[string]*refApp
	order   []*refApp
	sources map[string]*refSource
	revs    map[string]*refReversal
	revApp  map[string]*refApp
}

func ratOf(text string) *big.Rat {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return value
}

func (m *model) reversed(app *refApp) (*big.Rat, *big.Rat) {
	q, a := new(big.Rat), new(big.Rat)
	for _, rev := range app.reversals {
		if rev.effective {
			q.Add(q, rev.quantity)
			a.Add(a, rev.amount)
		}
	}
	return q, a
}

func (m *model) stateOf(app *refApp) string {
	if app.state == StateReserved && !m.now.Before(app.expiry) {
		return StateExpired
	}
	if app.state == StateConfirmed && m.effectiveCount(app) > 0 {
		q, a := m.reversed(app)
		if q.Cmp(app.quantity) == 0 && a.Cmp(app.amount) == 0 {
			return StateReversed
		}
	}
	return app.state
}

func (m *model) effectiveCount(app *refApp) int {
	count := 0
	for _, rev := range app.reversals {
		if rev.effective {
			count++
		}
	}
	return count
}

func (m *model) active(app *refApp) bool {
	s := m.stateOf(app)
	return s == StateReserved || s == StateConfirmed
}

func eligibilityOf(a Application) string {
	if a.Start < "2026-01-01" || a.End > "2027-01-01" {
		return ReasonNoEligibility
	}
	switch a.Scope.Component {
	case "fee", "usage", "ext", "unk":
	default:
		return ReasonNotEligible
	}
	declared := map[string][]string{"fee": {"fee-1", "fee-2"}, "usage": {"main", "alt"}, "ext": {"e"}, "unk": {"u"}}
	found := false
	for _, instance := range declared[a.Scope.Component] {
		found = found || instance == a.Scope.Instance
	}
	switch {
	case !found:
		return ReasonUnknownInstance
	case a.Scope.Component == "ext":
		return ReasonRoutedExternally
	case a.Scope.Component == "unk":
		return ReasonRouteUnknown
	}
	return ""
}

func (m *model) capacityOpen(src *refSource, skip *refApp) bool {
	for _, other := range src.apps {
		if other != skip && (other.confirmed || m.active(other)) {
			return false
		}
	}
	return true
}

func (m *model) reason(a Application, skip *refApp) string {
	if reason := eligibilityOf(a); reason != "" {
		return reason
	}
	scope := []*refApp{}
	for _, other := range m.order {
		if other.a.Scope == a.Scope && other != skip && m.active(other) {
			scope = append(scope, other)
		}
	}
	for _, other := range scope {
		if other.a.Mode != a.Mode {
			return ReasonModeMismatch
		}
	}
	for _, other := range scope {
		if other.a.Currency != a.Currency {
			return ReasonCurrencyMismatch
		}
	}
	if a.Mode == ModeInterval {
		for _, other := range scope {
			if other.a.Start < a.End && a.Start < other.a.End {
				return ReasonAlreadyClaimed
			}
		}
		return ""
	}
	q, am := ratOf(a.Quantity), ratOf(a.Amount)
	src := m.sources[a.Source]
	if src == nil || m.capacityOpen(src, skip) {
		if ratOf(a.CapQuantity).Cmp(q) < 0 || ratOf(a.CapAmount).Cmp(am) < 0 {
			return ReasonCapacityExceeded
		}
		return ""
	}
	if src.quantity.Cmp(ratOf(a.CapQuantity)) != 0 || src.amount.Cmp(ratOf(a.CapAmount)) != 0 || src.currency != a.Currency {
		return ReasonCapacityMismatch
	}
	for _, other := range src.apps {
		if other != skip && m.active(other) && other.a.Scope != a.Scope {
			return ReasonSourceInOtherScope
		}
	}
	for _, other := range src.apps {
		if other != skip && m.active(other) {
			rq, ra := m.reversed(other)
			q.Add(q, new(big.Rat).Sub(other.quantity, rq))
			am.Add(am, new(big.Rat).Sub(other.amount, ra))
		}
	}
	if src.quantity.Cmp(q) < 0 || src.amount.Cmp(am) < 0 {
		return ReasonCapacityExceeded
	}
	return ""
}

func randomApplication(rng *rand.Rand, index int, ids []string) Application {
	months := []string{"2025-12-01", "2026-01-01", "2026-02-01", "2026-03-01", "2026-04-01", "2026-05-01", "2026-12-01", "2027-01-01", "2027-02-01"}
	first := rng.Intn(len(months) - 1)
	last := first + 1 + rng.Intn(2)
	if last >= len(months) {
		last = len(months) - 1
	}
	components := []string{"fee", "fee", "usage", "usage", "ext", "unk", "none"}
	component := components[rng.Intn(len(components))]
	instances := map[string][]string{"fee": {"fee-1", "fee-2", "fee-3"}, "usage": {"main", "alt"}, "ext": {"e"}, "unk": {"u"}, "none": {"n"}}
	options := instances[component]
	a := Application{ID: fmt.Sprintf("a%d", index), Scope: Scope{"c1", component, options[rng.Intn(len(options))]}, Start: months[first], End: months[last],
		Quantity: fmt.Sprint(rng.Intn(9)), Amount: fmt.Sprint(rng.Intn(9)), Currency: []string{"USD", "USD", "USD", "EUR"}[rng.Intn(4)],
		Calculation: "calc", Lifetime: 1 + rng.Intn(120)}
	if rng.Intn(2) == 0 {
		a.Mode = ModeInterval
	} else {
		a.Mode = ModeSource
		a.Source = []string{"s1", "s2", "s3"}[rng.Intn(3)]
		a.CapQuantity, a.CapAmount = []string{"10", "10", "6"}[rng.Intn(3)], []string{"10", "10", "7"}[rng.Intn(3)]
	}
	if len(ids) > 0 && rng.Intn(5) == 0 {
		a.Replaces = ids[rng.Intn(len(ids))]
	}
	return a
}

func TestRandomSequencesAgainstAReference(t *testing.T) {
	rng := rand.New(rand.NewSource(214))
	reached := map[string]int{}
	for round := 0; round < 400; round++ {
		clock := &testClock{now: start}
		limits := Limits{Contracts: 4, Revisions: 3, Components: 6, Applications: 1000, Sources: 1000, Reversals: 1000, Batch: 10}
		r, _ := NewRegistry(testProfile(t), limits, clock.read)
		rev := Revision{From: "2026-01-01", To: "2027-01-01", Path: PathResale, Components: []Component{
			comp("fee", KindMSPService, true, RoutePlatform, "fee-1", "fee-2"), comp("usage", KindCSPUsage, true, RoutePlatform, "main", "alt"),
			comp("ext", KindOther, true, RouteExternal, "e"), comp("unk", KindOther, true, RouteUnknown, "u"), comp("off", KindOther, false, RoutePlatform, "o")}}
		eligible(t, r, "c1", 1, rev)
		m := &model{now: start, apps: map[string]*refApp{}, sources: map[string]*refSource{}, revs: map[string]*refReversal{}, revApp: map[string]*refApp{}}
		ids := []string{}
		for step := 0; step < 120; step++ {
			switch op := rng.Intn(10); {
			case op < 5:
				a := randomApplication(rng, len(ids), ids)
				d, err := r.Reserve("ws", a, "runner")
				var skip *refApp
				wantErr := "ok"
				if a.Replaces != "" {
					skip = m.apps[a.Replaces]
					if skip.a.Scope != a.Scope || m.stateOf(skip) != StateReserved {
						wantErr = "rejected"
					}
				}
				if kind(err) != wantErr {
					t.Fatalf("round %d step %d: %v want %s", round, step, err, wantErr)
				}
				if err != nil {
					reached["error"]++
					continue
				}
				want := m.reason(a, skip)
				if d.Reason != want {
					t.Fatalf("round %d step %d %+v: %q want %q", round, step, a, d.Reason, want)
				}
				reached[want]++
				if want != "" {
					continue
				}
				app := &refApp{a: d.Application.Application, quantity: ratOf(a.Quantity), amount: ratOf(a.Amount), state: StateReserved,
					expiry: m.now.Add(time.Duration(a.Lifetime) * time.Second)}
				m.apps[a.ID], m.order = app, append(m.order, app)
				ids = append(ids, a.ID)
				if a.Mode == ModeSource {
					src := m.sources[a.Source]
					if src == nil {
						src = &refSource{}
						m.sources[a.Source] = src
					}
					if m.capacityOpen(src, skip) {
						src.quantity, src.amount, src.currency = ratOf(a.CapQuantity), ratOf(a.CapAmount), a.Currency
					}
					src.apps = append(src.apps, app)
				}
				if skip != nil {
					skip.state = StateReplaced
				}
			case op < 7 && len(ids) > 0:
				batch := []string{}
				for _, index := range rng.Perm(len(ids))[:1+rng.Intn(min(3, len(ids)))] {
					batch = append(batch, ids[index])
				}
				_, _, err := r.Confirm("ws", batch, "runner")
				want := "ok"
				for _, id := range batch {
					switch m.stateOf(m.apps[id]) {
					case StateReserved, StateConfirmed, StateReversed:
					default:
						want = "rejected"
					}
				}
				if kind(err) != want {
					t.Fatalf("round %d step %d confirm %v: %v want %s", round, step, batch, err, want)
				}
				if err == nil {
					reached["confirm"]++
					for _, id := range batch {
						if m.apps[id].state == StateReserved {
							m.apps[id].state, m.apps[id].confirmed = StateConfirmed, true
						}
					}
				}
			case op < 8 && len(ids) > 0:
				id := ids[rng.Intn(len(ids))]
				_, err := r.Release("ws", id, "runner")
				state := m.stateOf(m.apps[id])
				want := "rejected"
				if state == StateReserved || state == StateReleased {
					want = "ok"
				}
				if kind(err) != want {
					t.Fatalf("round %d step %d release %s: %v want %s", round, step, id, err, want)
				}
				if err == nil {
					m.apps[id].state = StateReleased
				}
			case op < 9 && len(ids) > 0:
				app := m.apps[ids[rng.Intn(len(ids))]]
				q, a := app.a.Quantity, app.a.Amount
				if app.a.Mode == ModeSource && rng.Intn(2) == 0 {
					q, a = fmt.Sprint(rng.Intn(4)), fmt.Sprint(rng.Intn(4))
				}
				id := fmt.Sprintf("r%d", len(m.revs))
				_, err := r.Reverse("ws", Reversal{ID: id, Application: app.a.ID, Quantity: q, Amount: a}, "clerk")
				fits := func() bool {
					if app.a.Mode == ModeInterval {
						return ratOf(q).Cmp(app.quantity) == 0 && ratOf(a).Cmp(app.amount) == 0
					}
					rq, ra := m.reversed(app)
					rq.Add(rq, ratOf(q))
					ra.Add(ra, ratOf(a))
					return rq.Cmp(app.quantity) <= 0 && ra.Cmp(app.amount) <= 0
				}
				want := "rejected"
				if m.stateOf(app) == StateConfirmed && fits() {
					want = "ok"
				}
				if kind(err) != want {
					t.Fatalf("round %d step %d reverse: %v want %s", round, step, err, want)
				}
				if err != nil {
					continue
				}
				rev := &refReversal{id: id, quantity: ratOf(q), amount: ratOf(a), author: "clerk"}
				m.revs[id], m.revApp[id] = rev, app
				app.reversals = append(app.reversals, rev)
				if rng.Intn(3) > 0 {
					_, err := r.ApproveReversal("ws", id, "lead")
					want := "rejected"
					if m.stateOf(app) == StateConfirmed && fits() {
						want = "ok"
					}
					if kind(err) != want {
						t.Fatalf("round %d step %d approve: %v want %s", round, step, err, want)
					}
					if err == nil {
						rev.effective = true
						reached["reversal"]++
					}
				}
			default:
				d := time.Duration(rng.Intn(90)) * time.Second
				clock.advance(d)
				m.now = m.now.Add(d)
			}
			for _, id := range ids {
				v, _ := r.Application("ws", id)
				if v.State != m.stateOf(m.apps[id]) {
					t.Fatalf("round %d step %d %s: %s want %s", round, step, id, v.State, m.stateOf(m.apps[id]))
				}
			}
			for i, x := range m.order {
				for _, y := range m.order[i+1:] {
					if x.a.Scope == y.a.Scope && x.a.Mode == ModeInterval && y.a.Mode == ModeInterval && m.active(x) && m.active(y) && x.a.Start < y.a.End && y.a.Start < x.a.End {
						t.Fatalf("overlap %s %s", x.a.ID, y.a.ID)
					}
				}
			}
			for name, src := range m.sources {
				used := new(big.Rat)
				for _, app := range src.apps {
					if m.active(app) {
						rq, _ := m.reversed(app)
						used.Add(used, new(big.Rat).Sub(app.quantity, rq))
					}
				}
				if src.quantity != nil && used.Cmp(src.quantity) > 0 {
					t.Fatalf("source %s over capacity", name)
				}
			}
			for _, app := range m.order {
				if !app.confirmed {
					continue
				}
				v, _ := r.Application("ws", app.a.ID)
				effective, q, a := 0, new(big.Rat), new(big.Rat)
				list, _ := r.Reversals("ws", app.a.ID)
				for _, rev := range list {
					if rev.State == ReversalEffective {
						effective++
						q.Add(q, ratOf(rev.Reversal.Quantity))
						a.Add(a, ratOf(rev.Reversal.Amount))
					}
				}
				inactive := v.State != StateConfirmed
				if inactive != (effective > 0 && q.Cmp(ratOf(app.a.Quantity)) == 0 && a.Cmp(ratOf(app.a.Amount)) == 0) {
					t.Fatalf("round %d step %d: %s is %s with %d effective reversals", round, step, app.a.ID, v.State, effective)
				}
			}
		}
	}
	for _, key := range []string{"", ReasonNoEligibility, ReasonNotEligible, ReasonUnknownInstance, ReasonRoutedExternally, ReasonRouteUnknown, ReasonModeMismatch,
		ReasonCurrencyMismatch, ReasonAlreadyClaimed, ReasonCapacityMismatch, ReasonSourceInOtherScope, ReasonCapacityExceeded, "error", "confirm", "reversal"} {
		if reached[key] < 5 {
			t.Errorf("%q reached %d times", key, reached[key])
		}
	}
}

type batchWorld struct {
	r     *Registry
	clock *testClock
	tape  *tape
}

func batchLimits() Limits {
	return Limits{Contracts: 4, Revisions: 3, Components: 4, Applications: 400, Sources: 40, Reversals: 3, Batch: 4}
}

func newBatchWorld(t *testing.T) batchWorld {
	r, clock, recorder := journaled(t, batchLimits())
	eligible(t, r, "c1", 1, withRule())
	return batchWorld{r: r, clock: clock, tape: recorder}
}

func batchApp(rng *rand.Rand, n int, made []Application) Application {
	if len(made) > 0 && rng.Intn(10) == 0 {
		old := made[rng.Intn(len(made))]
		if rng.Intn(2) == 0 {
			old.Amount = fmt.Sprint(rng.Intn(5) + 200)
		}
		return old
	}
	month := rng.Intn(6) + 1
	from := time.Date(2026, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	to := from.AddDate(0, rng.Intn(2)+1, 0)
	a := Application{ID: fmt.Sprintf("a%d", n), Start: from.Format(time.DateOnly), End: to.Format(time.DateOnly), Mode: ModeInterval, Quantity: "1",
		Amount: fmt.Sprint(rng.Intn(50)), Currency: "USD", Calculation: "calc-1"}
	switch rng.Intn(5) {
	case 0, 1:
		a.Scope = Scope{Contract: "c1", Component: "fee", Instance: []string{"fee-1", "fee-2", "fee-1.rule"}[rng.Intn(3)]}
		a.Credit = rng.Intn(4) == 0
	case 2:
		a.Scope = Scope{Contract: "c1", Component: "usage", Instance: "main"}
		a.Mode, a.Source = ModeSource, fmt.Sprintf("s%d", rng.Intn(4))
		a.CapQuantity, a.CapAmount = []string{"100", "90"}[rng.Intn(2)], "50"
		a.Quantity, a.Amount = fmt.Sprint(rng.Intn(61)), fmt.Sprintf("%d.5", rng.Intn(30))
	case 3:
		a.Scope = Scope{Contract: "c1", Component: "usage", Instance: []string{"main", "main.rule"}[rng.Intn(2)]}
	default:
		a.Scope = Scope{Contract: "c1", Component: []string{"open", "fee"}[rng.Intn(2)], Instance: []string{"o", "fee-9"}[rng.Intn(2)]}
	}
	if rng.Intn(2) == 0 {
		a.Pinned = true
	} else {
		a.Lifetime = rng.Intn(7200) + 1
	}
	if len(made) > 0 && rng.Intn(8) == 0 {
		a.Replaces = made[rng.Intn(len(made))].ID
	}
	return a
}

func snapshot(r *Registry) string {
	s := r.workspaces["ws"]
	if s == nil {
		return "none"
	}
	ids := []string{}
	for id := range s.applications {
		ids = append(ids, id)
	}
	sortStrings(ids)
	out := fmt.Sprintf("scopes=%d sources=%d;", len(s.scopes), len(s.sources))
	for _, id := range ids {
		app := s.applications[id]
		out += fmt.Sprintf("%s|%s|%s|%s;", id, r.stateOf(app, r.now), app.digest, app.replacedBy)
	}
	srcs := []string{}
	for id := range s.sources {
		srcs = append(srcs, id)
	}
	sortStrings(srcs)
	for _, id := range srcs {
		src := s.sources[id]
		out += fmt.Sprintf("%s|%s|%s|%s|%d;", id, src.quantity, src.amount, src.currency, len(src.apps))
	}
	for scope, apps := range s.scopes {
		if len(apps) == 0 {
			out += fmt.Sprintf("empty %v;", scope)
		}
	}
	return out
}

func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

func batchInvariants(t *testing.T, r *Registry, step string) {
	t.Helper()
	s := r.workspaces["ws"]
	if s == nil {
		return
	}
	for scope, apps := range s.scopes {
		live := []*application{}
		for _, app := range apps {
			if r.active(app, r.now) {
				live = append(live, app)
			}
		}
		for i, x := range live {
			for _, y := range live[i+1:] {
				if x.a.Mode != y.a.Mode || x.a.Currency != y.a.Currency {
					t.Fatalf("%s: one mode and currency per scope %v", step, scope)
				}
				if x.a.Mode == ModeInterval && x.a.Start < y.a.End && y.a.Start < x.a.End {
					t.Fatalf("%s: overlap in %v: %s %s", step, scope, x.a.ID, y.a.ID)
				}
			}
		}
	}
	for id, src := range s.sources {
		q, a := new(big.Rat), new(big.Rat)
		var scope *Scope
		for _, app := range src.apps {
			if !r.active(app, r.now) {
				continue
			}
			if scope != nil && *scope != app.a.Scope {
				t.Fatalf("%s: source %s under two scopes", step, id)
			}
			copied := app.a.Scope
			scope = &copied
			q.Add(q, ratOf(app.a.Quantity))
			a.Add(a, ratOf(app.a.Amount))
			if app.a.CapQuantity != src.quantity || app.a.CapAmount != src.amount {
				t.Fatalf("%s: capacity of %s", step, id)
			}
		}
		if scope != nil && (q.Cmp(ratOf(src.quantity)) > 0 || a.Cmp(ratOf(src.amount)) > 0) {
			t.Fatalf("%s: source %s over capacity %s %s", step, id, q.RatString(), a.RatString())
		}
	}
}

func TestBatchProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(20261205))
	replayRng := rand.New(rand.NewSource(20261207))
	reached := map[string]int{}
	for round := 0; round < 150; round++ {
		a, b := newBatchWorld(t), newBatchWorld(t)
		made := []Application{}
		n := 0
		for step := 0; step < 60; step++ {
			label := fmt.Sprintf("round %d step %d", round, step)
			switch choice := rng.Intn(10); {
			case choice < 6:
				size := rng.Intn(4) + 1
				if rng.Intn(30) == 0 {
					size = 5
				}
				batch := make([]Application, size)
				for i := range batch {
					n++
					batch[i] = batchApp(rng, n, made)
				}
				shuffled := append([]Application(nil), batch...)
				rng.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
				before := snapshot(a.r)
				views, refusal, err := a.r.ReserveBatch("ws", batch, "runner-1")
				beforeB := snapshot(b.r)
				checked, errC := b.r.Check("ws", shuffled, "runner-1", false)
				if snapshot(b.r) != beforeB {
					t.Fatalf("%s: Check stored something", label)
				}
				_, refusalB, errB := b.r.ReserveBatch("ws", shuffled, "runner-1")
				if kind(err) != kind(errB) || kind(err) != kind(errC) || refusal.Application != refusalB.Application || refusal.Reason != refusalB.Reason ||
					checked.Application != refusal.Application || checked.Reason != refusal.Reason {
					t.Fatalf("%s: order or Check changed the outcome: %v %+v / %v %+v / %v %+v", label, err, refusal, errB, refusalB, errC, checked)
				}
				if refusal.Application != "" && batch[refusal.Index].ID != refusal.Application {
					t.Fatalf("%s: index %+v", label, refusal)
				}
				switch {
				case err != nil:
					reached["error:"+kind(err)]++
					if snapshot(a.r) != before {
						t.Fatalf("%s: an error changed the registry", label)
					}
				case refusal.Reason != "":
					reached["refused:"+refusal.Reason]++
					if snapshot(a.r) != before {
						t.Fatalf("%s: a refusal changed the registry", label)
					}
				default:
					reached["accepted"]++
					for i, view := range views {
						if view.Application.ID != batch[i].ID || a.r.workspaces["ws"].applications[batch[i].ID] == nil {
							t.Fatalf("%s: every member stored", label)
						}
					}
					made = append(made, batch...)
				}
			case choice < 7 && len(made) > 0:
				id := made[rng.Intn(len(made))].ID
				_, errA := a.r.Release("ws", id, "runner-1")
				_, errB := b.r.Release("ws", id, "runner-1")
				if kind(errA) != kind(errB) {
					t.Fatalf("%s: release", label)
				}
			case choice < 9 && len(made) > 0:
				ids := []string{made[rng.Intn(len(made))].ID}
				if other := made[rng.Intn(len(made))].ID; other != ids[0] && rng.Intn(2) == 0 {
					ids = append(ids, other)
				}
				_, refA, errA := a.r.ConfirmPinned("ws", ids, "runner-1")
				_, refB, errB := b.r.ConfirmPinned("ws", ids, "runner-1")
				if kind(errA) != kind(errB) || refA != refB {
					t.Fatalf("%s: confirm", label)
				}
				reached["confirm:"+kind(errA)]++
			default:
				d := time.Duration(rng.Intn(10800)) * time.Second
				a.clock.advance(d)
				b.clock.advance(d)
				a.r.Application("ws", "probe")
				b.r.Application("ws", "probe")
			}
			batchInvariants(t, a.r, label)
			if snapshot(a.r) != snapshot(b.r) {
				t.Fatalf("%s: the two registries differ", label)
			}
		}
		replayCheck(t, replayRng, fmt.Sprintf("round %d", round), a.r, a.tape.ops, batchLimits(), a.clock.read(), reached)
		replayCheck(t, replayRng, fmt.Sprintf("round %d", round), b.r, b.tape.ops, batchLimits(), b.clock.read(), reached)
	}
	for _, key := range []string{"accepted", "refused:already_claimed", "refused:capacity_exceeded", "refused:mode_mismatch", "refused:route_unknown",
		"refused:unknown_instance", "refused:capacity_mismatch", "error:conflict", "error:rejected", "error:invalid", "error:limit", "confirm:ok", "confirm:rejected",
		"replay", "corrupt:duplicate", "corrupt:earlier", "corrupt:workspace", "corrupt:kind"} {
		if reached[key] < 5 {
			t.Fatalf("%s reached %d times: %v", key, reached[key], reached)
		}
	}
}
