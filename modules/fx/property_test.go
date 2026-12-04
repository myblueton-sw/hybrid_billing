package fx

import (
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"sync"
	"testing"
	"time"
)

type refRev struct {
	value *big.Rat
	unit  int
	state string
}

type refVersion struct {
	in        VersionInput
	effective time.Time
	approved  bool
	withdrawn bool
}

type refCalendar struct {
	revision int
	approved bool
	from, to time.Time
	weekend  map[time.Weekday]bool
	holidays map[string]bool
}

type model struct {
	obs       map[Key][]*refRev
	policies  map[place][]*refVersion
	ids       map[place]string
	local     time.Time
	calendars map[string]*refCalendar
	dateUsed  string
	fetches   map[Key]string
	tries     map[Key]int
	quanta    map[string]string
}

func rat(text string) *big.Rat {
	made, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return made
}

func (m *model) give(k Key) (string, *refRev) {
	list := m.obs[k]
	if len(list) == 0 {
		return "none", nil
	}
	top := list[len(list)-1]
	switch top.state {
	case ObservationRecorded, ObservationApproved:
		return "value", top
	case ObservationVoid:
		return "void", nil
	}
	return "pending", nil
}

func (m *model) on(at place, date time.Time) *refVersion {
	var found *refVersion
	for _, v := range m.policies[at] {
		if !v.effective.After(date) && (found == nil || v.effective.After(found.effective) || (v.effective.Equal(found.effective) && v.in.Version > found.in.Version)) {
			found = v
		}
	}
	return found
}

func (m *model) legs(v VersionInput, n Need, day time.Time) []Key {
	d := dateText(day)
	switch v.Construction {
	case ConstructionDirect:
		return []Key{{v.RateSource, v.Series, n.Source, n.Target, d}}
	case ConstructionInverse:
		return []Key{{v.RateSource, v.Series, n.Target, n.Source, d}}
	}
	return []Key{{v.RateSource, v.Series, n.Source, v.Pivot, d}, {v.RateSource, v.Series, n.Target, v.Pivot, d}}
}

func roundRat(value *big.Rat, scale int, mode string) *big.Rat {
	factor := new(big.Rat).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil))
	scaled := new(big.Rat).Mul(value, factor)
	floor := new(big.Int).Div(scaled.Num(), scaled.Denom())
	part := new(big.Rat).Sub(scaled, new(big.Rat).SetInt(floor))
	result := floor
	if part.Sign() != 0 {
		ceiling := new(big.Int).Add(floor, big.NewInt(1))
		half := part.Cmp(big.NewRat(1, 2))
		positive := scaled.Sign() > 0
		up := false
		switch mode {
		case "ceiling":
			up = true
		case "toward_zero":
			up = !positive
		case "away_from_zero":
			up = positive
		case "half_up":
			up = half > 0 || (half == 0 && positive)
		case "half_even":
			up = half > 0 || (half == 0 && floor.Bit(0) == 1)
		}
		if up {
			result = ceiling
		}
	}
	return new(big.Rat).Quo(new(big.Rat).SetInt(result), factor)
}

func (c *refCalendar) open(day time.Time) bool {
	return !day.Before(c.from) && !day.After(c.to) && !c.weekend[day.Weekday()] && !c.holidays[dateText(day)]
}

func (m *model) valueOf(keys []Key) (*big.Rat, int) {
	found := []*refRev{}
	for _, k := range keys {
		_, rev := m.give(k)
		found = append(found, rev)
	}
	if len(found) == 2 {
		a := new(big.Rat).Quo(found[0].value, big.NewRat(int64(found[0].unit), 1))
		b := new(big.Rat).Quo(found[1].value, big.NewRat(int64(found[1].unit), 1))
		return new(big.Rat).Quo(a, b), 1
	}
	return found[0].value, found[0].unit
}

func (m *model) businessDay(v VersionInput, n Need, date time.Time) (*big.Rat, int, string) {
	c := m.calendars[v.Calendar]
	every := func(day time.Time) bool {
		for _, k := range m.legs(v, n, day) {
			if state, _ := m.give(k); state != "value" {
				return false
			}
		}
		return true
	}
	if date.Equal(m.local) && !(c != nil && c.approved && c.open(date) && every(date)) {
		return nil, 0, ReasonDateNotReached
	}
	switch {
	case c == nil:
		return nil, 0, ReasonCalendarNotCovered
	case !c.approved:
		return nil, 0, ReasonCalendarAwaiting
	case date.Before(c.from) || date.After(c.to):
		return nil, 0, ReasonCalendarNotCovered
	}
	day := date
	if !c.open(date) {
		day = time.Time{}
		for earlier := date.AddDate(0, 0, -1); !earlier.Before(c.from); earlier = earlier.AddDate(0, 0, -1) {
			if c.open(earlier) {
				day = earlier
				break
			}
		}
		if day.IsZero() {
			return nil, 0, ReasonCalendarNotCovered
		}
		if date.Sub(day) > time.Duration(v.MaxDays)*24*time.Hour {
			return nil, 0, ReasonBusinessDayOutOfRange
		}
		m.dateUsed = dateText(day)
	}
	keys := m.legs(v, n, day)
	for _, k := range keys {
		if state, _ := m.give(k); state == "pending" {
			return nil, 0, ReasonAwaitingApproval
		}
	}
	if !every(day) {
		if held := m.lacking(keys, true); held != "" {
			return nil, 0, held
		}
		return nil, 0, ReasonNoRateRecorded
	}
	quoted, unit := m.valueOf(keys)
	return quoted, unit, ""
}

func (m *model) businessMean(v VersionInput, n Need, begin, end time.Time) (*big.Rat, int, string) {
	c := m.calendars[v.Calendar]
	switch {
	case c == nil:
		return nil, 0, ReasonCalendarNotCovered
	case !c.approved:
		return nil, 0, ReasonCalendarAwaiting
	case begin.Before(c.from) || end.AddDate(0, 0, -1).After(c.to):
		return nil, 0, ReasonCalendarNotCovered
	}
	days := []time.Time{}
	for day := begin; day.Before(end); day = day.AddDate(0, 0, 1) {
		if c.open(day) {
			days = append(days, day)
		}
	}
	if len(days) == 0 {
		return nil, 0, ReasonNotEnoughDays
	}
	for _, day := range days {
		for _, k := range m.legs(v, n, day) {
			if state, _ := m.give(k); state == "pending" {
				return nil, 0, ReasonAwaitingApproval
			}
		}
	}
	monthKeys := []Key{}
	for _, day := range days {
		monthKeys = append(monthKeys, m.legs(v, n, day)...)
	}
	if held := m.lacking(monthKeys, true); held != "" {
		return nil, 0, held
	}
	legs := len(m.legs(v, n, begin))
	sums := []*big.Rat{new(big.Rat), new(big.Rat)}
	largest := []int{0, 0}
	for _, day := range days {
		for index, k := range m.legs(v, n, day) {
			state, rev := m.give(k)
			if state != "value" {
				return nil, 0, ReasonNotEnoughDays
			}
			sums[index].Add(sums[index], new(big.Rat).Quo(rev.value, big.NewRat(int64(rev.unit), 1)))
			if rev.unit > largest[index] {
				largest[index] = rev.unit
			}
		}
	}
	count := big.NewRat(int64(len(days)), 1)
	if legs == 2 {
		return new(big.Rat).Quo(new(big.Rat).Quo(sums[0], count), new(big.Rat).Quo(sums[1], count)), 1, ""
	}
	return new(big.Rat).Mul(new(big.Rat).Quo(sums[0], count), big.NewRat(int64(largest[0]), 1)), largest[0], ""
}

func (m *model) resolve(n Need) (string, string, *big.Rat, *big.Rat) {
	m.dateUsed = ""
	if n.Source == n.Target {
		return EntrySameCurrency, "", nil, nil
	}
	date, _ := parseDate(n.Date)
	if date.After(m.local) {
		return EntryHeld, ReasonDateNotReached, nil, nil
	}
	var chosen *refVersion
	pick := func(level, keyed string) *refVersion {
		return m.on(place{level, keyed, n.Purpose, n.Source, n.Target}, date)
	}
	gate := func(v *refVersion) string {
		if v.withdrawn {
			return ReasonWithdrawnInForce
		}
		if !v.approved {
			return ReasonAwaitingApproval
		}
		return ""
	}
	held := ""
	if v := pick(LevelCustomer, n.Customer); v != nil && (gate(v) != "" || v.in.Method != MethodEnded) {
		if held = gate(v); held == "" {
			chosen = v
		}
	} else if v := pick(LevelContract, n.Contract); v == nil {
		held = ReasonContractNotStated
	} else if held = gate(v); held != "" {
	} else if v.in.Method == MethodEnded {
		held = ReasonContractNotStated
	} else if v.in.Method != MethodDefaultAllowed {
		chosen = v
	} else if d := pick(LevelMSP, ""); d == nil {
		held = ReasonNoDefaultPolicy
	} else if held = gate(d); held == "" {
		chosen = d
	}
	if held != "" {
		return EntryHeld, held, nil, nil
	}
	if m.quanta[n.Target] != chosen.in.Quantum {
		return EntryHeld, ReasonQuantumMismatch, nil, nil
	}
	v := chosen.in
	var quoted *big.Rat
	unit := 1
	switch v.Method {
	case MethodFixed:
		quoted, unit = rat(v.Value), v.Unit
	case MethodDated:
		if v.Rule == RulePreviousBusinessDay {
			var held string
			if quoted, unit, held = m.businessDay(v, n, date); held != "" {
				return EntryHeld, held, nil, nil
			}
			break
		}
		window := 0
		if v.Rule == RulePreviousRecorded && date.Before(m.local) {
			window = v.MaxDays
		}
		legs := len(m.legs(v, n, date))
		seen := make([]bool, legs)
		for back := 0; back <= window && quoted == nil; back++ {
			day := date.AddDate(0, 0, -back)
			states := []string{}
			found := []*refRev{}
			for index, k := range m.legs(v, n, day) {
				state, rev := m.give(k)
				states = append(states, state)
				if rev != nil {
					seen[index] = true
					found = append(found, rev)
				}
			}
			if len(found) < legs && !date.Before(m.local) {
				return EntryHeld, ReasonDateNotReached, nil, nil
			}
			for _, state := range states {
				if state == "pending" {
					return EntryHeld, ReasonAwaitingApproval, nil, nil
				}
			}
			if len(found) < legs {
				if held := m.lacking(m.legs(v, n, day), v.Rule == RuleHold); held != "" {
					return EntryHeld, held, nil, nil
				}
			}
			if len(found) == legs {
				if back > 0 {
					m.dateUsed = dateText(day)
				}
				if legs == 2 {
					a := new(big.Rat).Quo(found[0].value, big.NewRat(int64(found[0].unit), 1))
					b := new(big.Rat).Quo(found[1].value, big.NewRat(int64(found[1].unit), 1))
					quoted = new(big.Rat).Quo(a, b)
				} else {
					quoted, unit = found[0].value, found[0].unit
				}
			}
		}
		if quoted == nil {
			all := true
			for _, s := range seen {
				all = all && s
			}
			if all && legs == 2 {
				return EntryHeld, ReasonLegsNotOnOneDate, nil, nil
			}
			return EntryHeld, ReasonNoRateRecorded, nil, nil
		}
	default:
		begin := time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, time.UTC)
		if v.Month == MonthPrevious {
			begin = begin.AddDate(0, -1, 0)
		}
		end := begin.AddDate(0, 1, 0)
		if m.local.Before(end) {
			return EntryHeld, ReasonMonthNotEnded, nil, nil
		}
		if v.Averaging == AveragingBusinessDays {
			var held string
			if quoted, unit, held = m.businessMean(v, n, begin, end); held != "" {
				return EntryHeld, held, nil, nil
			}
			break
		}
		legs := len(m.legs(v, n, begin))
		sums := []*big.Rat{new(big.Rat), new(big.Rat)}
		counts, largest := []int{0, 0}, []int{0, 0}
		monthKeys := []Key{}
		for day := begin; day.Before(end); day = day.AddDate(0, 0, 1) {
			monthKeys = append(monthKeys, m.legs(v, n, day)...)
			for index, k := range m.legs(v, n, day) {
				state, rev := m.give(k)
				if state == "pending" {
					return EntryHeld, ReasonAwaitingApproval, nil, nil
				}
				if rev != nil {
					sums[index].Add(sums[index], new(big.Rat).Quo(rev.value, big.NewRat(int64(rev.unit), 1)))
					counts[index]++
					if rev.unit > largest[index] {
						largest[index] = rev.unit
					}
				}
			}
		}
		if m.lacking(monthKeys, false) == ReasonRateFetchFailed {
			return EntryHeld, ReasonRateFetchFailed, nil, nil
		}
		for index := 0; index < legs; index++ {
			if counts[index] < v.LeastDays {
				return EntryHeld, ReasonNotEnoughDays, nil, nil
			}
		}
		mean := func(index int) *big.Rat { return new(big.Rat).Quo(sums[index], big.NewRat(int64(counts[index]), 1)) }
		if legs == 2 {
			quoted = new(big.Rat).Quo(mean(0), mean(1))
		} else {
			quoted, unit = new(big.Rat).Mul(mean(0), big.NewRat(int64(largest[0]), 1)), largest[0]
		}
	}
	factor := new(big.Rat).Add(big.NewRat(1, 1), rat(v.Spread))
	exactQuote := new(big.Rat).Mul(quoted, factor)
	inverse := v.Construction == ConstructionInverse
	if inverse {
		exactQuote = new(big.Rat).Quo(quoted, factor)
	}
	rounded := roundRat(exactQuote, v.QuoteScale, v.QuoteMode)
	if rounded.Sign() <= 0 {
		return EntryHeld, ReasonRateRoundsToZero, nil, nil
	}
	distance := new(big.Rat).Abs(new(big.Rat).Sub(rounded, exactQuote))
	smaller := rounded
	if exactQuote.Cmp(rounded) < 0 {
		smaller = exactQuote
	}
	if new(big.Rat).Quo(distance, smaller).Cmp(rat(v.Tolerance)) > 0 {
		return EntryHeld, ReasonRatePrecisionLost, nil, nil
	}
	per := big.NewRat(int64(unit), 1)
	if inverse {
		return EntryRate, chosenReason(m, n, chosen), new(big.Rat).Quo(per, rounded), rat(v.Fee)
	}
	return EntryRate, chosenReason(m, n, chosen), new(big.Rat).Quo(rounded, per), rat(v.Fee)
}

func chosenReason(m *model, n Need, chosen *refVersion) string {
	for _, level := range []string{LevelCustomer, LevelContract, LevelMSP} {
		keyed := map[string]string{LevelCustomer: n.Customer, LevelContract: n.Contract, LevelMSP: ""}[level]
		for _, v := range m.policies[place{level, keyed, n.Purpose, n.Source, n.Target}] {
			if v == chosen {
				return map[string]string{LevelCustomer: ReasonCustomerException, LevelContract: ReasonContract, LevelMSP: ReasonMSPDefault}[level]
			}
		}
	}
	return "?"
}

func ratText(value *big.Rat) string {
	if value.IsInt() {
		return value.Num().String()
	}
	return value.Num().String() + "/" + value.Denom().String()
}

var pairs = [][2]string{{"USD", "KRW"}, {"EUR", "KRW"}, {"JPY", "KRW"}, {"KRW", "USD"}}

func TestRandomFactsAgainstAReference(t *testing.T) {
	random := rand.New(rand.NewSource(2082))
	fetching := rand.New(rand.NewSource(2095))
	met := map[string]int{}
	modes := []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}
	values := map[[2]string][]string{{"USD", "KRW"}: {"1350", "1349.5", "1351.25"}, {"EUR", "KRW"}: {"1450", "1461.7"}, {"JPY", "KRW"}: {"905.25", "9.0525"},
		{"EUR", "USD"}: {"1.08", "1.0912"}, {"KRW", "USD"}: {"0.74", "0.7407"}}
	keys := [][2]string{{"USD", "KRW"}, {"EUR", "KRW"}, {"JPY", "KRW"}, {"EUR", "USD"}, {"KRW", "USD"}}
	for round := 0; round < 500; round++ {
		limits := testLimits()
		limits.Keys, limits.Revisions, limits.Policies, limits.Needs, limits.Lines, limits.Snapshots = 1000, 4, 40, 40, 40, 4
		r, err := NewRegistry(testProfile(t), limits, func() time.Time { return setup })
		if err != nil {
			t.Fatal(err)
		}
		clean := random.Intn(3) == 0
		m := &model{obs: map[Key][]*refRev{}, policies: map[place][]*refVersion{}, ids: map[place]string{}, local: time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC), quanta: randomQuanta(t, random, r)}
		for day := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC); day.Before(m.local.AddDate(0, 0, 1)); day = day.AddDate(0, 0, 1) {
			for _, pair := range keys {
				k := Key{"bank", "deal", pair[0], pair[1], dateText(day)}
				for revision := 1; revision <= random.Intn(4) && random.Intn(5) != 0; revision++ {
					unit := 1
					if pair[0] == "JPY" || pair[0] == "KRW" {
						unit = []int{1, 100, 1000}[random.Intn(3)]
					}
					value := values[pair][random.Intn(len(values[pair]))]
					origin := []string{OriginFeed, OriginFeed, OriginFeed, OriginManual}[random.Intn(4)]
					if clean {
						origin = OriginFeed
					}
					evidence := ""
					if origin != OriginFeed {
						evidence = "doc"
					}
					if _, err := r.RecordObservation("ws", ObservationInput{Key: k, Revision: revision, Unit: unit, Value: value, Origin: origin, Evidence: evidence, Recorder: "rec"}); err != nil {
						t.Fatalf("record: %v", err)
					}
					rev := &refRev{value: rat(value), unit: unit, state: ObservationRecorded}
					if origin != OriginFeed || revision > 1 {
						rev.state = ObservationAwaiting
						if clean || random.Intn(3) != 0 {
							r.RecordObservationApproval("ws", k, revision, "boss", "ok")
							rev.state = ObservationApproved
						}
					}
					if !clean && random.Intn(12) == 0 {
						r.VoidObservation("ws", k, revision, "rec", "doc", "mistake")
						rev.state = ObservationVoidAwaiting
						if random.Intn(2) == 0 {
							r.RecordVoidApproval("ws", k, revision, "boss", "ok")
							rev.state = ObservationVoid
						}
					}
					m.obs[k] = append(m.obs[k], rev)
				}
				randomAttempts(t, fetching, r, m, k, values[pair], limits.Revisions, 30)
			}
		}
		for _, pair := range pairs {
			for _, level := range []string{LevelCustomer, LevelContract, LevelMSP} {
				if random.Intn(3) == 0 {
					continue
				}
				keyed := map[string]string{LevelCustomer: "cust-1", LevelContract: "con-1", LevelMSP: ""}[level]
				at := place{level, keyed, "billing", pair[0], pair[1]}
				methods := []string{MethodDated, MethodDated, MethodMonthlyAverage, MethodFixed}
				if level != LevelMSP {
					methods = append(methods, MethodEnded)
				}
				if level == LevelContract {
					methods = append(methods, MethodDefaultAllowed, MethodDefaultAllowed)
				}
				id := fmt.Sprintf("%s-%s-%s", level, pair[0], pair[1])
				for version := 1; version <= 1+random.Intn(2); version++ {
					v := VersionInput{Version: version, Effective: []string{"2026-01-01", "2026-11-05"}[version-1], Author: "author", Method: methods[random.Intn(len(methods))]}
					if v.Method != MethodEnded && v.Method != MethodDefaultAllowed {
						v.Spread, v.Fee = []string{"0", "0.005", "0.01"}[random.Intn(3)], []string{"0", "0.1"}[random.Intn(2)]
						v.QuoteScale, v.QuoteMode = []int{0, 2, 4}[random.Intn(3)], modes[random.Intn(6)]
						v.Tolerance, v.Quantum, v.AmountMode, v.Order = []string{"0.0001", "0.01"}[random.Intn(2)], m.quanta[pair[1]], modes[random.Intn(6)], Order
					}
					construction := []string{ConstructionDirect, ConstructionInverse, ConstructionCross}
					switch v.Method {
					case MethodFixed:
						v.Construction, v.Unit, v.Value, v.Evidence = []string{ConstructionDirect, ConstructionInverse}[random.Intn(2)], 1, "1300", "doc"
					case MethodDated, MethodMonthlyAverage:
						v.RateSource, v.Series = "bank", "deal"
						v.Construction = ConstructionDirect
						if pair == [2]string{"EUR", "KRW"} {
							v.Construction = construction[2*random.Intn(2)]
						}
						if pair == [2]string{"KRW", "USD"} {
							v.Construction = construction[random.Intn(2)]
						}
						if v.Construction == ConstructionCross {
							v.Pivot = "USD"
						}
						if v.Method == MethodDated {
							v.Rule = []string{RuleHold, RulePreviousRecorded}[random.Intn(2)]
							if v.Rule == RulePreviousRecorded {
								v.MaxDays = 1 + random.Intn(4)
							}
						} else {
							v.Month, v.Averaging, v.LeastDays = []string{MonthSame, MonthPrevious}[random.Intn(2)], Averaging, 1+random.Intn(12)
						}
					}
					if _, err := r.RecordPolicyVersion("ws", id, PolicyAttributes{Level: level, Key: keyed, Purpose: "billing", Source: pair[0], Target: pair[1]}, v); err != nil {
						t.Fatalf("policy %+v: %v", v, err)
					}
					effective, _ := parseDate(v.Effective)
					made := &refVersion{in: v, effective: effective}
					if random.Intn(4) != 0 {
						if _, err := r.RecordPolicyApproval("ws", id, version, Approvals{Approvers: []string{"boss"}, Reference: "ok"}); err != nil {
							t.Fatal(err)
						}
						made.approved = true
					}
					if random.Intn(8) == 0 {
						r.WithdrawPolicyVersion("ws", id, version, "boss", "mistake")
						made.withdrawn = true
					}
					made.in = v
					m.policies[at] = append(m.policies[at], made)
				}
			}
		}
		shiftQuanta(t, random, r, m)
		needs := []Need{}
		for index := 0; index < 30; index++ {
			pair := pairs[random.Intn(len(pairs))]
			if random.Intn(15) == 0 {
				pair = [2]string{"KRW", "KRW"}
			}
			day := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -random.Intn(30))
			needs = append(needs, Need{ID: fmt.Sprintf("n%d", index), Purpose: "billing", Source: pair[0], Target: pair[1], Customer: "cust-1", Contract: "con-1", Date: dateText(day)})
		}
		snap, err := ready(r).Prepare("ws", "run", "preparer", needs)
		if err != nil {
			t.Fatalf("round %d prepare: %v", round, err)
		}
		if _, err := r.ReleaseSnapshot("ws", "run", "releaser", "ok"); err != nil {
			t.Fatalf("round %d release: %v", round, err)
		}
		lines := []Line{}
		for index, n := range needs {
			kindOf, reasonOf, sales, fee := m.resolve(n)
			e := snap.Entries[index]
			if e.Kind != kindOf || (kindOf != EntrySameCurrency && e.Reason != reasonOf) {
				t.Fatalf("round %d need %+v: %s %s, the reference %s %s\n%+v", round, n, e.Kind, e.Reason, kindOf, reasonOf, e)
			}
			met[kindOf+" "+reasonOf]++
			for _, o := range e.Observations {
				if o.Revision != len(m.obs[o.Key]) {
					t.Fatalf("round %d need %+v: revision %d of %d used", round, n, o.Revision, len(m.obs[o.Key]))
				}
			}
			if e.DaysElapsed > e.MaxDays || (e.Method == MethodDated && e.Construction == ConstructionCross && kindOf == EntryRate && e.Observations[0].Key.Date != e.Observations[1].Key.Date) {
				t.Fatalf("round %d need %+v: dates %+v", round, n, e)
			}
			if kindOf == EntryRate {
				if e.SalesRate != ratText(sales) {
					t.Fatalf("round %d need %+v: rate %s, the reference %s", round, n, e.SalesRate, ratText(sales))
				}
				met[e.Method+" "+e.Construction]++
				if e.DaysElapsed > 0 {
					met["fallback"]++
				}
				if e.VoidsPassed > 0 {
					met["void passed"]++
				}
				amount := []string{"1", "-12.5", "1234.56", "0.07"}[random.Intn(4)]
				lines = append(lines, line("l"+n.ID, n.ID, amount, n.Source, StateSource))
				exactAmount := new(big.Rat).Mul(rat(amount), sales)
				want := roundRat(exactAmount, quanta[e.Quantum], e.AmountMode)
				wantFee := roundRat(new(big.Rat).Mul(exactAmount, fee), quanta[e.Quantum], e.AmountMode)
				expectations[snapKey(round, "l"+n.ID)] = [2]string{ratText(want), ratText(wantFee)}
			}
		}
		out, err := r.Convert("ws", "run", lines)
		if err != nil {
			t.Fatalf("round %d convert: %v", round, err)
		}
		for _, l := range out.Lines {
			want := expectations[snapKey(round, l.Line)]
			if ratText(rat(l.Amount)) != want[0] || ratText(rat(l.Fee)) != want[1] || l.Kind != ResultConverted || ratText(rat(l.Total)) != ratText(new(big.Rat).Add(rat(l.Amount), rat(l.Fee))) {
				t.Fatalf("round %d line %s: %s fee %s, the reference %v", round, l.Line, l.Amount, l.Fee, want)
			}
			met["converted"]++
		}
		again, _ := r.Snapshot("ws", "run")
		if again.ContentDigest != snap.ContentDigest {
			t.Fatal("a snapshot changed")
		}
	}
	required := []string{
		"rate customer_exception", "rate contract", "rate msp_default",
		"held contract_not_stated", "held no_default_policy", "held withdrawn_in_force", "held date_not_reached", "held month_not_ended",
		"held awaiting_approval", "held no_rate_recorded", "held rate_rounds_to_zero", "held legs_not_on_one_date", "held not_enough_days", "held rate_precision_lost",
		"held rate_fetch_failed", "held rate_not_published", "held quantum_mismatch",
		"same_currency ", "dated direct", "dated inverse", "dated cross", "monthly_average direct", "monthly_average inverse", "monthly_average cross",
		"fixed direct", "fixed inverse", "fallback", "void passed", "converted",
	}
	names := []string{}
	for name := range met {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range required {
		if met[name] < 3 {
			t.Errorf("%s met %d times; met: %v", name, met[name], names)
		}
	}
}

var expectations = map[string][2]string{}

func snapKey(round int, id string) string { return fmt.Sprintf("%d/%s", round, id) }
func TestPreparingBesideARevision(t *testing.T) {
	for round := 0; round < 100; round++ {
		r, _ := open(t)
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
		feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
		gate := make(chan struct{})
		var group sync.WaitGroup
		var snap Snapshot
		group.Add(2)
		go func() {
			defer group.Done()
			<-gate
			snap, _ = ready(r).Prepare("ws", "run", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")})
		}()
		go func() {
			defer group.Done()
			<-gate
			r.RecordObservation("ws", ObservationInput{Key: key("USD", "KRW", "2026-11-10"), Revision: 2, Unit: 1, Value: "1360", Origin: OriginFeed, Recorder: "loader"})
		}()
		close(gate)
		group.Wait()
		e := snap.Entries[0]
		if !(e.SalesRate == "1350" && e.Observations[0].Revision == 1) && !(e.Kind == EntryHeld && e.Reason == ReasonAwaitingApproval) {
			t.Fatalf("a snapshot of half a revision: %+v", e)
		}
	}
}

func TestConversionsBesideOneAnother(t *testing.T) {
	r, _ := open(t)
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	feed(t, r, key("USD", "KRW", "2026-11-10"), 1, 1, "1350")
	prepare(t, r, "run", need("n", "USD", "KRW", "2026-11-10"))
	gate := make(chan struct{})
	var group sync.WaitGroup
	results := make([]string, 8)
	for index := range results {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			<-gate
			for round := 0; round < 50; round++ {
				out, err := r.Convert("ws", "run", []Line{line("a", "n", "900", "USD", StateSource)})
				results[index] = kind(err) + " " + shown(out) + " " + out.Digest
			}
		}(index)
	}
	group.Add(1)
	go func() {
		defer group.Done()
		<-gate
		r.RecordObservation("ws", ObservationInput{Key: key("USD", "KRW", "2026-11-10"), Revision: 2, Unit: 1, Value: "1360", Origin: OriginFeed, Recorder: "loader"})
		ready(r).Prepare("ws", "other", "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")})
	}()
	close(gate)
	group.Wait()
	snap, _ := r.Snapshot("ws", "run")
	if snap.State != SnapshotRecheckPending {
		t.Fatalf("the revision left the snapshot %s", snap.State)
	}
	for index, result := range results {
		if result != "ok a=1215000 KRW fee 0 total 1215000 quoted 1215000 "+snap.Digest && result != "rejected  " {
			t.Fatalf("goroutine %d: %s", index, result)
		}
	}
}

func randomCalendar(random *rand.Rand, revision int) (CalendarInput, *refCalendar) {
	in := CalendarInput{Revision: revision, From: []string{"2026-09-01", "2026-10-01", "2026-10-02", "2026-11-04"}[random.Intn(4)],
		To: []string{"2026-10-30", "2026-11-08", "2026-11-13", "2026-12-31"}[random.Intn(4)], Evidence: "gazette", Author: "clerk"}
	if in.To < in.From {
		in.To = "2026-12-31"
	}
	from, _ := parseDate(in.From)
	to, _ := parseDate(in.To)
	made := &refCalendar{revision: revision, from: from, to: to, weekend: map[time.Weekday]bool{}, holidays: map[string]bool{}}
	in.Weekend = []int{0, 6}
	if random.Intn(5) == 0 {
		in.Weekend = []int{}
		for day := 0; day < 7 && len(in.Weekend) < 6; day++ {
			if random.Intn(3) == 0 {
				in.Weekend = append(in.Weekend, day)
			}
		}
	}
	for _, day := range in.Weekend {
		made.weekend[time.Weekday(day)] = true
	}
	span := daysBetween(from, to)
	picked := map[string]bool{}
	for count := random.Intn(5); count > 0; count-- {
		picked[dateText(from.AddDate(0, 0, random.Intn(span+1)))] = true
	}
	for text := range picked {
		in.Holidays = append(in.Holidays, text)
		made.holidays[text] = true
	}
	sort.Strings(in.Holidays)
	return in, made
}

func TestRandomCalendarsAgainstAReference(t *testing.T) {
	random := rand.New(rand.NewSource(2093))
	fetching := rand.New(rand.NewSource(2096))
	met := map[string]int{}
	modes := []string{"toward_zero", "away_from_zero", "floor", "ceiling", "half_up", "half_even"}
	values := map[[2]string][]string{{"USD", "KRW"}: {"1350", "1349.5", "1351.25"}, {"EUR", "KRW"}: {"1450", "1461.7"}, {"JPY", "KRW"}: {"905.25", "9.0525"},
		{"EUR", "USD"}: {"1.08", "1.0912"}, {"KRW", "USD"}: {"0.74", "0.7407"}}
	keys := [][2]string{{"USD", "KRW"}, {"EUR", "KRW"}, {"JPY", "KRW"}, {"EUR", "USD"}, {"KRW", "USD"}}
	local := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	for round := 0; round < 400; round++ {
		limits := testLimits()
		limits.Keys, limits.Revisions, limits.Policies, limits.Needs, limits.Snapshots, limits.Calendars, limits.Holidays = 1000, 4, 40, 40, 4, 3, 10
		r, err := NewRegistry(testProfile(t), limits, func() time.Time { return setup })
		if err != nil {
			t.Fatal(err)
		}
		m := &model{obs: map[Key][]*refRev{}, policies: map[place][]*refVersion{}, ids: map[place]string{}, local: local, calendars: map[string]*refCalendar{}, quanta: randomQuanta(t, random, r)}
		skip := []int{0, 0, 25, 5}[random.Intn(4)]
		for day := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC); !day.After(local.AddDate(0, 0, 1)); day = day.AddDate(0, 0, 1) {
			for _, pair := range keys {
				k := Key{"bank", "deal", pair[0], pair[1], dateText(day)}
				if skip > 0 && random.Intn(skip) == 0 {
					randomAttempts(t, fetching, r, m, k, values[pair], limits.Revisions, 4)
					continue
				}
				revisions := 1
				if random.Intn(6) == 0 {
					revisions = 2
				}
				for revision := 1; revision <= revisions; revision++ {
					unit := 1
					if pair[0] == "JPY" || pair[0] == "KRW" {
						unit = []int{1, 100, 1000}[random.Intn(3)]
					}
					value := values[pair][random.Intn(len(values[pair]))]
					in := ObservationInput{Key: k, Revision: revision, Unit: unit, Value: value, Origin: OriginFeed, Recorder: "rec"}
					rev := &refRev{value: rat(value), unit: unit, state: ObservationRecorded}
					manual := skip > 0 && random.Intn(10) == 0
					if manual {
						in.Origin, in.Evidence = OriginManual, "doc"
					}
					if manual || revision > 1 {
						rev.state = ObservationAwaiting
					}
					if _, err := r.RecordObservation("ws", in); err != nil {
						t.Fatalf("record: %v", err)
					}
					if rev.state == ObservationAwaiting && (!manual || random.Intn(3) != 0) {
						r.RecordObservationApproval("ws", k, revision, "boss", "ok")
						rev.state = ObservationApproved
					}
					if skip > 0 && random.Intn(40) == 0 {
						r.VoidObservation("ws", k, revision, "rec", "doc", "mistake")
						rev.state = ObservationVoidAwaiting
						if random.Intn(2) == 0 {
							r.RecordVoidApproval("ws", k, revision, "boss", "ok")
							rev.state = ObservationVoid
						}
					}
					m.obs[k] = append(m.obs[k], rev)
				}
				randomAttempts(t, fetching, r, m, k, values[pair], limits.Revisions, 4)
			}
		}
		for _, id := range []string{"c1", "c2"} {
			for revision := 1; revision <= 1+random.Intn(2); revision++ {
				in, made := randomCalendar(random, revision)
				if _, err := r.RecordCalendarRevision("ws", id, in); err != nil {
					t.Fatalf("calendar %+v: %v", in, err)
				}
				if random.Intn(4) != 0 {
					if _, err := r.RecordCalendarApproval("ws", id, revision, []string{"boss"}, "ok"); err != nil {
						t.Fatal(err)
					}
					made.approved = true
				}
				m.calendars[id] = made
			}
		}
		for _, pair := range pairs {
			for _, level := range []string{LevelCustomer, LevelContract, LevelMSP} {
				if random.Intn(4) == 0 {
					continue
				}
				keyed := map[string]string{LevelCustomer: "cust-1", LevelContract: "con-1", LevelMSP: ""}[level]
				at := place{level, keyed, "billing", pair[0], pair[1]}
				methods := []string{RulePreviousBusinessDay, RulePreviousBusinessDay, RulePreviousBusinessDay, AveragingBusinessDays, AveragingBusinessDays, MethodDated, MethodFixed}
				if level == LevelContract {
					methods = append(methods, MethodDefaultAllowed)
				}
				id := fmt.Sprintf("%s-%s-%s", level, pair[0], pair[1])
				for version := 1; version <= 1+random.Intn(2); version++ {
					v := pricing(VersionInput{Version: version, Effective: []string{"2026-01-01", "2026-11-05"}[version-1], Author: "author"})
					v.Spread, v.QuoteScale, v.QuoteMode = []string{"0", "0.005"}[random.Intn(2)], []int{0, 2, 4}[random.Intn(3)], modes[random.Intn(6)]
					v.Tolerance = []string{"0.0001", "0.01"}[random.Intn(2)]
					v.RateSource, v.Series, v.Construction = "bank", "deal", ConstructionDirect
					if pair == [2]string{"EUR", "KRW"} && random.Intn(2) == 0 {
						v.Construction, v.Pivot = ConstructionCross, "USD"
					}
					if pair == [2]string{"KRW", "USD"} && random.Intn(2) == 0 {
						v.Construction = ConstructionInverse
					}
					calendar := []string{"c1", "c2"}[random.Intn(2)]
					switch method := methods[random.Intn(len(methods))]; method {
					case RulePreviousBusinessDay:
						v.Method, v.Rule, v.MaxDays, v.Calendar = MethodDated, RulePreviousBusinessDay, 1+random.Intn(5), calendar
					case AveragingBusinessDays:
						v.Method, v.Month, v.Averaging, v.Calendar = MethodMonthlyAverage, []string{MonthSame, MonthPrevious}[random.Intn(2)], AveragingBusinessDays, calendar
					case MethodDated:
						v.Method, v.Rule = MethodDated, RuleHold
					case MethodFixed:
						v = pricing(VersionInput{Version: version, Effective: v.Effective, Author: "author", Method: MethodFixed, Construction: ConstructionDirect, Unit: 1, Value: "1300", Evidence: "doc"})
					default:
						v = VersionInput{Version: version, Effective: v.Effective, Author: "author", Method: method}
					}
					if v.Method != MethodDefaultAllowed {
						v.Quantum = m.quanta[pair[1]]
					}
					if _, err := r.RecordPolicyVersion("ws", id, PolicyAttributes{Level: level, Key: keyed, Purpose: "billing", Source: pair[0], Target: pair[1]}, v); err != nil {
						t.Fatalf("policy %+v: %v", v, err)
					}
					effective, _ := parseDate(v.Effective)
					made := &refVersion{in: v, effective: effective}
					if _, err := r.RecordPolicyApproval("ws", id, version, Approvals{Approvers: []string{"boss"}, Reference: "ok"}); err != nil {
						t.Fatal(err)
					}
					made.approved = true
					m.policies[at] = append(m.policies[at], made)
				}
			}
		}
		needs := []Need{}
		for index := 0; index < 30; index++ {
			pair := pairs[random.Intn(len(pairs))]
			day := local.AddDate(0, 0, 1-random.Intn(30))
			needs = append(needs, Need{ID: fmt.Sprintf("n%d", index), Purpose: "billing", Source: pair[0], Target: pair[1], Customer: "cust-1", Contract: "con-1", Date: dateText(day)})
		}
		snap, err := ready(r).Prepare("ws", "run", "preparer", needs)
		if err != nil {
			t.Fatalf("round %d prepare: %v", round, err)
		}
		for index, n := range needs {
			kindOf, reasonOf, sales, _ := m.resolve(n)
			e := snap.Entries[index]
			if e.Kind != kindOf || e.Reason != reasonOf || e.DateUsed != m.dateUsed {
				t.Fatalf("round %d need %+v: %s %s %q, the reference %s %s %q\n%+v", round, n, e.Kind, e.Reason, e.DateUsed, kindOf, reasonOf, m.dateUsed, e)
			}
			if kindOf == EntryRate && e.SalesRate != ratText(sales) {
				t.Fatalf("round %d need %+v: rate %s, the reference %s", round, n, e.SalesRate, ratText(sales))
			}
			if e.Calendar == "" {
				continue
			}
			consulted := m.calendars[e.Calendar].revision
			if e.Reason == ReasonMonthNotEnded {
				consulted = 0
			}
			if e.CalendarRevision != consulted {
				t.Fatalf("round %d need %+v: calendar revision %d", round, n, e.CalendarRevision)
			}
			met[e.Kind+" "+e.Reason]++
			if kindOf == EntryRate {
				met[e.Method+" "+e.Construction]++
				if e.DateUsed != "" {
					met["previous business day used"]++
				}
				if n.Date == dateText(local) {
					met["local business day used"]++
				}
			}
		}
	}
	required := []string{
		"held calendar_awaiting_approval", "held calendar_not_covered", "held business_day_out_of_range", "held date_not_reached", "held month_not_ended",
		"held awaiting_approval", "held no_rate_recorded", "held not_enough_days", "rate customer_exception", "rate contract", "rate msp_default",
		"held rate_fetch_failed", "held rate_not_published",
		"dated direct", "dated inverse", "dated cross", "monthly_average direct", "monthly_average inverse", "monthly_average cross",
		"previous business day used", "local business day used",
	}
	names := []string{}
	for name := range met {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range required {
		if met[name] < 3 {
			t.Errorf("%s met %d times; met: %v", name, met[name], names)
		}
	}
	t.Logf("met: %v", met)
}

func randomQuanta(t testing.TB, random *rand.Rand, r *Registry) map[string]string {
	t.Helper()
	table := map[string]string{"KRW": []string{"1", "0.01"}[random.Intn(2)], "USD": []string{"1", "0.01"}[random.Intn(2)], "EUR": "0.01", "JPY": "1"}
	if err := r.SetQuanta(table); err != nil {
		t.Fatal(err)
	}
	return table
}

func shiftQuanta(t testing.TB, random *rand.Rand, r *Registry, m *model) {
	t.Helper()
	if random.Intn(4) != 0 {
		return
	}
	code := []string{"KRW", "USD"}[random.Intn(2)]
	m.quanta[code] = map[string]string{"1": "0.01", "0.01": "1"}[m.quanta[code]]
	if err := r.SetQuanta(m.quanta); err != nil {
		t.Fatal(err)
	}
}
