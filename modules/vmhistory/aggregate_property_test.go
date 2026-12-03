package vmhistory

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

const propertyDays = 4

type dayCase struct {
	base     time.Time
	zone     string
	rule     string
	readings []Reading
	losses   [][2]time.Time
	expired  []int
}

func dayCaseOf(rnd *rand.Rand) dayCase {
	return dayCaseIn(rnd, october, "")
}

func dayCaseIn(rnd *rand.Rand, base time.Time, zone string) dayCase {
	c := dayCase{base: base, zone: zone, rule: []string{RuleNone, RuleProRata}[rnd.Intn(2)]}
	if zone != "" {
		c.rule = RuleProRata
	}
	value, generation := int64(rnd.Intn(100)), 1
	snap := zone == "" && (c.rule == RuleNone || rnd.Intn(2) == 0)
	moment := base
	if !snap {
		moment = moment.Add(-time.Duration(rnd.Intn(4)) * 900 * time.Second)
	}
	for moment.Before(base.Add(propertyDays*day + time.Hour)) {
		switch roll := rnd.Intn(1000); {
		case roll < 2:
			generation, value = generation+1, int64(rnd.Intn(5))
		case roll < 3:
		default:
			value += 1 + int64(rnd.Intn(50))
		}
		c.readings = append(c.readings, Reading{At: moment, Value: fmt.Sprint(value), Generation: generation, Revision: 1})
		step := 1 + rnd.Intn(4)
		if rnd.Intn(400) == 0 {
			step = 5 + rnd.Intn(4)
		}
		next := moment.Add(time.Duration(step) * 900 * time.Second)
		if edge := moment.Truncate(day).Add(day); snap && next.After(edge) {
			next = edge
		}
		moment = next
	}
	for range rnd.Intn(3) {
		from := base.Add(time.Duration(rnd.Intn(propertyDays*96)) * 900 * time.Second)
		c.losses = append(c.losses, [2]time.Time{from, from.Add(time.Duration(1+rnd.Intn(40)) * 900 * time.Second)})
	}
	if rnd.Intn(4) == 0 {
		c.expired = []int{rnd.Intn(propertyDays)}
	}
	return c
}

func propertySettings() Settings {
	settings := journalSettings()
	settings.Limits.Readings, settings.Limits.Batch, settings.Limits.Spans = 2000, 1000, 100
	return settings
}

func (c dayCase) build(t *testing.T) (*harness, *memoryJournal) {
	h, journal := journaled(t, propertySettings(), Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	if c.zone != "" {
		clock := &testClock{at: c.base.Add(-30 * day)}
		r, again, err := restart(t, clock, nil, propertySettings(), Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
		if err != nil {
			t.Fatal(err)
		}
		h, journal = &harness{t: t, r: r, clock: clock}, again
		if err := h.r.Admit("ws1"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.r.ProposeZone("ws1", ZoneChange{Zone: c.zone, From: c.base}, "alice"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
			t.Fatal(err)
		}
		clock.at = start
	}
	if c.rule != RuleNone {
		changed := DefaultProfile()
		changed.BoundaryRule = c.rule
		if _, err := h.r.ProposeProfile(1, changed, "alice"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.r.ApproveProfile(2, "bob", everyone); err != nil {
			t.Fatal(err)
		}
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	h.read("wh", c.readings...)
	for index, loss := range c.losses {
		id := fmt.Sprintf("l%d", index)
		if _, err := h.r.Propose("ws1", "vc-1", lossProposal(id, id, "host", GroupEnergy, loss[0], loss[1]), "alice"); err == nil {
			if _, err := h.r.ApproveProposal("ws1", "vc-1", id, "bob", everyone); err != nil {
				t.Fatal(err)
			}
		}
	}
	h.through(october.Add(propertyDays*day), c.expired...)
	return h, journal
}

func amount(text string) *big.Int {
	out, ok := new(big.Int).SetString(text, 10)
	if !ok {
		return new(big.Int)
	}
	return out
}

func lastDay() string { return dayText(propertyDays - 1) }

func TestApprovedDaysSumToTheRawPeriodWhereBothAreBillable(t *testing.T) {
	summed, whole, crossing := 0, 0, 0
	for seed := int64(1); seed <= 120; seed++ {
		c := dayCaseOf(rand.New(rand.NewSource(seed)))
		h, _ := c.build(t)
		period := h.usage("host", october, october.Add(propertyDays*day)).Energy
		views := h.days("host", dayText(0), lastDay())
		total, covered, every := dayJoules(views)
		var unbilled int64
		for _, view := range views {
			unbilled += view.Result.Energy.Unbilled
			energy := view.Result.Energy
			if energy.Covered+energy.Unbilled > view.Result.Window || energy.Covered+energy.Uncovered != view.Result.Window {
				t.Fatalf("seed %d: covered and unbilled seconds overlap: %+v", seed, energy)
			}
			if energy.Result == Settled && (len(energy.Settlements) == 0 || energy.Unbilled == 0 && energy.Settled == 0) {
				t.Fatalf("seed %d: a settled day without its settlement: %+v", seed, energy)
			}
		}
		if c.rule == RuleProRata && billable(period.Result) && !every {
			t.Fatalf("seed %d: the period is %s but a day is not billable: %s", seed, period.Result, pieceText(views))
		}
		if billable(period.Result) {
			whole++
			if c.readings[0].At.Before(october) {
				crossing++
			}
		}
		if !billable(period.Result) || !every {
			continue
		}
		summed++
		if total.Cmp(amount(period.Joules)) != 0 || covered != period.Covered || unbilled != period.Unbilled {
			t.Fatalf("seed %d %s: days %s/%d/%d against the period %s/%d/%d", seed, c.rule, total, covered, unbilled, period.Joules, period.Covered, period.Unbilled)
		}
		for n := range propertyDays {
			h.aggregate(fmt.Sprintf("a%d", n), "host", dayText(n))
		}
		frozen, _, _ := dayJoules(h.days("host", dayText(0), lastDay()))
		if frozen.Cmp(total) != 0 {
			t.Fatalf("seed %d: approved days %s against raw days %s", seed, frozen, total)
		}
	}
	t.Logf("%d billable periods, %d with every day billable, %d crossing pro rata periods", whole, summed, crossing)
	if summed < 25 || whole < 30 || crossing < 5 {
		t.Fatalf("only %d of %d billable periods had billable days", summed, whole)
	}
}

func TestAnApprovedDayIsFrozenAndRecomputesIdenticallyAndReplays(t *testing.T) {
	pending, revised := 0, 0
	for seed := int64(1); seed <= 60; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		c := dayCaseOf(rnd)
		h, journal := c.build(t)
		first := h.days("host", dayText(0), lastDay())
		if again := h.days("host", dayText(0), lastDay()); fmt.Sprint(again) != fmt.Sprint(first) {
			t.Fatalf("seed %d: a second read differs", seed)
		}
		for n := range propertyDays {
			h.aggregate(fmt.Sprintf("a%d", n), "host", dayText(n))
		}
		approved := h.days("host", dayText(0), lastDay())
		for n, view := range approved {
			if printOf(view.Result) != printOf(first[n].Result) || view.Standing != "" || view.Aggregate != fmt.Sprintf("a%d", n) {
				t.Fatalf("seed %d day %d: the approved day is not the day it froze: %+v", seed, n, view)
			}
			_, err := h.r.ProposeAggregate("ws1", "vc-1", fmt.Sprintf("b%d", n), "host", dayText(n), "alice")
			if !errors.Is(err, ErrOverlap) {
				t.Fatalf("seed %d day %d: an unchanged day is proposed again: %v", seed, n, err)
			}
		}
		for range 1 + rnd.Intn(4) {
			moment := october.Add(time.Duration(rnd.Intn(propertyDays*96))*900*time.Second + 450*time.Second)
			if rnd.Intn(3) == 0 {
				held := c.readings[rnd.Intn(len(c.readings))]
				_, _ = h.r.VoidReading("ws1", "vc-1", "wh", held.At, 1, WithdrawnAtSource)
				continue
			}
			_, _ = h.r.PutReadings("ws1", "vc-1", "wh", []Reading{{At: moment, Value: fmt.Sprint(rnd.Intn(5000)), Generation: 1 + rnd.Intn(2), Revision: 1, Origins: delivery()}})
		}
		late := h.days("host", dayText(0), lastDay())
		for n, view := range late {
			frozen := view.Result
			if view.Frozen != nil {
				frozen = *view.Frozen
				if view.Result.Energy.Result != Incomplete || view.Result.Energy.Joules != "" || len(view.Result.Configuration.Entries) != 0 {
					t.Fatalf("seed %d day %d: a day that is not current presents a usable result: %+v", seed, n, view.Result)
				}
			}
			if printOf(frozen) != printOf(approved[n].Result) || (view.Frozen != nil) != (view.Standing != "") {
				t.Fatalf("seed %d day %d: a late fact changed an approved day", seed, n)
			}
			raw := h.usage("host", view.From, view.To)
			if changed := printOf(raw) != printOf(frozen); changed != (view.Standing == SupersededPending) {
				t.Fatalf("seed %d day %d: standing %q while the raw day changed=%v", seed, n, view.Standing, changed)
			}
			if view.Standing != SupersededPending {
				continue
			}
			pending++
			id := fmt.Sprintf("r%d", n)
			proposed, err := h.r.ProposeAggregate("ws1", "vc-1", id, "host", dayText(n), "alice")
			if err != nil && (errors.Is(err, ErrRunning) || errors.Is(err, ErrUnavailable)) {
				continue
			}
			if err != nil || proposed.Proposal.Aggregate.Revision != 2 || printOf(*proposed.Proposal.Aggregate.Result) != printOf(raw) {
				t.Fatalf("seed %d day %d: %+v %v", seed, n, proposed, err)
			}
			if _, err := h.r.ApproveProposal("ws1", "vc-1", id, "bob", everyone); err != nil {
				t.Fatal(err)
			}
			revised++
		}
		replayed, _ := h.replayed(journal, propertySettings(), Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
		live := h.days("host", dayText(0), lastDay())
		again, err := replayed.Days("ws1", "vc-1", "host", dayText(0), lastDay())
		if err != nil || fmt.Sprint(again) != fmt.Sprint(live) {
			t.Fatalf("seed %d: the replayed days differ: %v", seed, err)
		}
	}
	t.Logf("%d superseded_pending days, %d revised", pending, revised)
	if pending < 30 || revised < 20 {
		t.Fatalf("pending %d revised %d", pending, revised)
	}
}

func TestDaysOfADaylightSavingZoneSumToTheRawPeriod(t *testing.T) {
	location, err := time.LoadLocation("Australia/Sydney")
	if err != nil {
		t.Fatal(err)
	}
	base := dayStart(2026, 10, 1, location)
	summed := 0
	for seed := int64(1); seed <= 60; seed++ {
		c := dayCaseIn(rand.New(rand.NewSource(seed)), base, "Australia/Sydney")
		h, journal := c.build(t)
		views := h.days("host", "2026-10-01", "2026-10-04")
		if len(views) != 4 || !views[0].From.Equal(base) || views[3].To.Sub(views[3].From) != 23*time.Hour || views[3].Zone != "Australia/Sydney" {
			t.Fatalf("seed %d: %s", seed, pieceText(views))
		}
		period := h.usage("host", views[0].From, views[3].To).Energy
		total, covered, every := dayJoules(views)
		if billable(period.Result) && !every {
			t.Fatalf("seed %d: the period is %s but a day is not billable", seed, period.Result)
		}
		if !every {
			continue
		}
		summed++
		var unbilled int64
		for _, view := range views {
			unbilled += view.Result.Energy.Unbilled
		}
		if total.Cmp(amount(period.Joules)) != 0 || covered != period.Covered || unbilled != period.Unbilled {
			t.Fatalf("seed %d: days %s/%d/%d against the period %s/%d/%d", seed, total, covered, unbilled, period.Joules, period.Covered, period.Unbilled)
		}
		for n := range propertyDays {
			h.aggregate(fmt.Sprintf("a%d", n), "host", fmt.Sprintf("2026-10-0%d", n+1))
		}
		replayed, _ := h.replayed(journal, propertySettings(), Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
		again, err := replayed.Days("ws1", "vc-1", "host", "2026-10-01", "2026-10-04")
		if err != nil || fmt.Sprint(again) != fmt.Sprint(h.days("host", "2026-10-01", "2026-10-04")) {
			t.Fatalf("seed %d: the replayed days differ: %v", seed, err)
		}
	}
	t.Logf("%d of 60 Sydney periods had every day billable", summed)
	if summed < 15 {
		t.Fatalf("only %d", summed)
	}
}
