package contracts

import (
	"errors"
	"math/big"
	"testing"
)

func TestTermsAndLapsedSegments(t *testing.T) {
	fixed := "a start 2026-06-01 1 term=2026-07-01"
	cases := []struct {
		name       string
		events     []string
		start, end string
		want       string
	}{
		{"a term end strictly inside the period cuts it", []string{fixed}, "2026-06-15", "2026-07-15", "[2026-06-15,2026-07-01) active 1; [2026-07-01,2026-07-15) lapsed 1"},
		{"a term end on the first day of the period", []string{fixed}, "2026-07-01", "2026-08-01", "[2026-07-01,2026-08-01) lapsed 1"},
		{"a term end on the day after the period", []string{fixed}, "2026-06-01", "2026-07-01", "[2026-06-01,2026-07-01) active 1"},
		{"lapsed outranks suspended", []string{fixed, "b suspend 2026-06-20"}, "2026-06-01", "2026-08-01",
			"[2026-06-01,2026-06-20) active 1; [2026-06-20,2026-07-01) suspended 1; [2026-07-01,2026-08-01) lapsed 1"},
		{"ended outranks lapsed", []string{fixed, "e end 2026-07-10"}, "2026-06-01", "2026-08-01",
			"[2026-06-01,2026-07-01) active 1; [2026-07-01,2026-07-10) lapsed 1; [2026-07-10,2026-08-01) ended 0"},
		{"an end on the term end", []string{fixed, "e end 2026-07-01"}, "2026-06-01", "2026-08-01", "[2026-06-01,2026-07-01) active 1; [2026-07-01,2026-08-01) ended 0"},
		{"a change with a new term lifts the lapse", []string{fixed, "c change 2026-07-10 2 term=2026-09-01"}, "2026-06-01", "2026-10-01",
			"[2026-06-01,2026-07-01) active 1; [2026-07-01,2026-07-10) lapsed 1; [2026-07-10,2026-09-01) active 2; [2026-09-01,2026-10-01) lapsed 2"},
		{"a renewal with a term lifts the lapse", []string{fixed, "r renew 2026-07-10 term=2026-08-01"}, "2026-06-01", "2026-09-01",
			"[2026-06-01,2026-07-01) active 1; [2026-07-01,2026-07-10) lapsed 1; [2026-07-10,2026-08-01) active 1; [2026-08-01,2026-09-01) lapsed 1"},
		{"a lifted lapse keeps the suspension", []string{fixed, "b suspend 2026-06-20", "c change 2026-07-10 2 term=2026-08-01"}, "2026-06-01", "2026-08-01",
			"[2026-06-01,2026-06-20) active 1; [2026-06-20,2026-07-01) suspended 1; [2026-07-01,2026-07-10) lapsed 1; [2026-07-10,2026-08-01) suspended 2"},
		{"a renewal that shortens the term", []string{"a start 2026-06-01 1 term=2027-01-01", "r renew 2026-06-10 term=2026-06-20"}, "2026-06-01", "2026-07-01",
			"[2026-06-01,2026-06-20) active 1; [2026-06-20,2026-07-01) lapsed 1"},
		{"a renewal before the term end extends it", []string{fixed, "r renew 2026-06-10 term=2026-08-01"}, "2026-06-01", "2026-09-01",
			"[2026-06-01,2026-08-01) active 1; [2026-08-01,2026-09-01) lapsed 1"},
		{"a change without a term keeps the term in force", []string{fixed, "c change 2026-06-10 2"}, "2026-06-01", "2026-08-01",
			"[2026-06-01,2026-06-10) active 1; [2026-06-10,2026-07-01) active 2; [2026-07-01,2026-08-01) lapsed 2"},
		{"a renewal without a term keeps the term in force", []string{fixed, "r renew 2026-06-10"}, "2026-06-01", "2026-08-01",
			"[2026-06-01,2026-07-01) active 1; [2026-07-01,2026-08-01) lapsed 1"},
		{"a term set by a change on an open-ended contract", []string{"a start 2026-06-01 1", "c change 2026-06-10 2 term=2026-07-01"}, "2026-06-01", "2026-08-01",
			"[2026-06-01,2026-06-10) active 1; [2026-06-10,2026-07-01) active 2; [2026-07-01,2026-08-01) lapsed 2"},
		{"an open-ended contract never lapses", []string{"a start 2026-06-01 1"}, "2030-01-01", "2030-02-01", "[2030-01-01,2030-02-01) active 1"},
		{"before a fixed start", []string{fixed}, "2026-05-01", "2026-06-01", "[2026-05-01,2026-06-01) not_started 0"},
	}
	for _, c := range cases {
		got, err := Segments(evs(t, c.events...), span(t, c.start, c.end))
		if err != nil || shape(got) != c.want {
			t.Errorf("%s:\n got %s (%v)\nwant %s", c.name, shape(got), err, c.want)
		}
	}
	events := ordered(evs(t, fixed, "b suspend 2026-06-20", "c change 2026-07-10 2 term=2026-08-01"))
	for name, c := range map[string]struct {
		on   string
		want Position
	}{"the last covered day": {"2026-06-30", Position{Suspended, 1}}, "the term end": {"2026-07-01", Position{Lapsed, 1}},
		"the day before the change": {"2026-07-09", Position{Lapsed, 1}}, "the change": {"2026-07-10", Position{Suspended, 2}}, "the new term end": {"2026-08-01", Position{Lapsed, 2}},
		"long after": {"2030-01-01", Position{Lapsed, 2}}} {
		if got := positionOn(events, day(t, c.on)); got != c.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestTermsThatBreakTheLifecycle(t *testing.T) {
	fixed := "a start 2026-06-01 1 term=2026-07-01"
	for name, events := range map[string][]string{
		"a suspension while lapsed":                       {fixed, "b suspend 2026-07-05"},
		"a resumption while lapsed":                       {fixed, "b suspend 2026-06-20", "c resume 2026-07-05"},
		"a renewal without a term while lapsed":           {fixed, "r renew 2026-07-05"},
		"a change without a term while lapsed":            {fixed, "c change 2026-07-05 2"},
		"a change on the term end without a term":         {fixed, "c change 2026-07-01 2"},
		"a term on a suspension":                          {"a start 2026-06-01 1", "b suspend 2026-06-10 term=2026-07-01"},
		"a term on an end":                                {"a start 2026-06-01 1", "e end 2026-06-10 term=2026-07-01"},
		"a term end on the start day":                     {"a start 2026-06-01 1 term=2026-06-01"},
		"a term end before the event":                     {"a start 2026-06-01 1", "r renew 2026-06-10 term=2026-06-05"},
		"a shortened term that strands a later event":     {"a start 2026-06-01 1 term=2027-01-01", "r renew 2026-06-10 term=2026-06-20", "b suspend 2026-06-25"},
		"a lifting change that repeats the revision":      {fixed, "c change 2026-07-05 1 term=2026-08-01"},
		"a second term-setting change on a lapsed resume": {fixed, "b suspend 2026-06-20", "c resume 2026-07-01"},
	} {
		if _, err := Segments(evs(t, events...), span(t, "2026-06-01", "2026-09-01")); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestLapsedInTheRegistry(t *testing.T) {
	b := open(t, testLimits)
	b.want("a fixed term", b.amend("", nil, "a start 2026-06-01 1 term=2026-07-01", "b suspend 2026-06-20"), nil)
	b.want("a suspension while lapsed", b.amend("", nil, "s suspend 2026-07-05"), ErrRejected)
	b.want("a resumption while lapsed", b.amend("", nil, "s resume 2026-07-05"), ErrRejected)
	b.want("a renewal that keeps the lapse", b.amend("", nil, "s renew 2026-07-05"), ErrRejected)
	b.want("a term on a suspension", b.amend("", nil, "s suspend 2026-06-25 term=2026-08-01"), ErrInvalid)
	if b.state() != NoSettlement {
		t.Errorf("a lapsed contract has the settlement %s", b.state())
	}
	if position, _, err := b.r.CurrentPosition("w1", "c1", day(t, "2026-07-05")); err != nil || position != (Position{Lapsed, 1}) {
		t.Errorf("the current position while lapsed %+v %v", position, err)
	}
	b.want("an extension through a change", b.amend("", nil, "c change 2026-07-10 2 term=2026-09-01"), nil)
	if position, _ := b.r.StateOn("w1", "c1", b.sequence(), day(t, "2026-07-10")); position != (Position{Suspended, 2}) {
		t.Errorf("the lifted state %+v", position)
	}
	b.want("an end while lapsed", b.amend("", nil, "e end 2026-09-10"), nil)
	if b.state() != PendingFinal {
		t.Errorf("an end from lapsed leaves the settlement %s", b.state())
	}
	if position, _ := b.r.StateOn("w1", "c1", b.sequence(), day(t, "2026-09-05")); position != (Position{Lapsed, 2}) {
		t.Errorf("before the end %+v", position)
	}
	for _, on := range []string{"2026-05-31", "2026-06-25", "2026-07-05", "2026-07-15", "2026-09-05", "2026-09-10"} {
		want, _ := b.r.StateOn("w1", "c1", b.sequence(), day(t, on))
		if got, _, _ := b.r.CurrentPosition("w1", "c1", day(t, on)); got != want {
			t.Errorf("%s: current %+v; at the knowledge point %+v", on, got, want)
		}
	}
}

func TestLapsedDaysAreNeverBilled(t *testing.T) {
	events := []string{"a start 2026-06-01 1 term=2026-07-01", "b suspend 2026-06-20"}
	period := "2026-06-01"
	for _, rule := range []SuspendedRule{BillSuspended, SkipSuspended} {
		basis := basisFor(t, period, "2026-08-01")
		basis.Suspended = rule
		result := prorated(t, basis, prices(t, "1", "6100"), events...)
		days := 0
		for _, line := range result.Lines {
			days += line.Days
			if !line.Interval.End().Before(day(t, "2026-07-02")) {
				t.Errorf("%s billed a line %s on lapsed days", rule, line.Interval)
			}
		}
		want := map[SuspendedRule]int{BillSuspended: 30, SkipSuspended: 19}[rule]
		if days != want || rat(t, result.Total).Cmp(big.NewRat(int64(want*100), 1)) != 0 {
			t.Errorf("%s billed %d days for %s; want %d", rule, days, result.Total, want)
		}
	}
}
