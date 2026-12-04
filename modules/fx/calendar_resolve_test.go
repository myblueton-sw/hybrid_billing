package fx

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func businessVersion(maxDays int, construction string) VersionInput {
	v := dated(1, "2026-01-01", construction)
	v.Rule, v.MaxDays, v.Calendar = RulePreviousBusinessDay, maxDays, "kr"
	return v
}

func businessAverageVersion(month string) VersionInput {
	return pricing(VersionInput{Version: 1, Effective: "2024-01-01", Author: "author", Method: MethodMonthlyAverage, RateSource: "bank", Series: "deal",
		Construction: ConstructionDirect, Month: month, Averaging: AveragingBusinessDays, Calendar: "kr"})
}

func firstEntry(t testing.TB, r *Registry, id string, n Need) Entry {
	t.Helper()
	return prepare(t, r, id, n).Entries[0]
}

func outcome(e Entry) string {
	if e.Kind == EntryRate {
		return fmt.Sprintf("rate %s used %q after %d cal r%d", e.SalesRate, e.DateUsed, e.DaysElapsed, e.CalendarRevision)
	}
	return fmt.Sprintf("held %s used %q cal r%d", e.Reason, e.DateUsed, e.CalendarRevision)
}

func voidApproved(t testing.TB, r *Registry, k Key, revision int) {
	t.Helper()
	if _, err := r.VoidObservation("ws", k, revision, "clerk", "doc", "mistake"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordVoidApproval("ws", k, revision, "boss", "ok"); err != nil {
		t.Fatal(err)
	}
}

func TestPreviousBusinessDay(t *testing.T) {
	usd := func(date string) Key { return key("USD", "KRW", date) }
	cases := []struct {
		name     string
		maxDays  int
		calendar func(*CalendarInput)
		approved bool
		facts    func(*Registry)
		date     string
		want     string
	}{
		{"a business day with a value", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-10"), 1, 1, "1350") }, "2026-11-10", `rate 1350 used "" after 0 cal r1`},
		{"a Saturday falls back to Friday", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-07", `rate 1350 used "2026-11-06" after 1 cal r1`},
		{"a Sunday falls back to Friday", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-08", `rate 1350 used "2026-11-06" after 2 cal r1`},
		{"a Monday holiday at three days", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-09", `rate 1350 used "2026-11-06" after 3 cal r1`},
		{"a Monday holiday at two days", 2, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-09", `held business_day_out_of_range used "" cal r1`},
		{"a value on a holiday is not used", 3, nil, true, func(r *Registry) {
			feed(t, r, usd("2026-11-06"), 1, 1, "1350")
			feed(t, r, usd("2026-11-09"), 1, 1, "9999")
		}, "2026-11-09", `rate 1350 used "2026-11-06" after 3 cal r1`},
		{"a value on a Saturday is not used", 3, nil, true, func(r *Registry) {
			feed(t, r, usd("2026-11-06"), 1, 1, "1350")
			feed(t, r, usd("2026-11-07"), 1, 1, "9999")
		}, "2026-11-07", `rate 1350 used "2026-11-06" after 1 cal r1`},
		{"the previous business day without a value is not searched further", 31, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-05"), 1, 1, "1350") }, "2026-11-07", `held no_rate_recorded used "2026-11-06" cal r1`},
		{"a business day without a value", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-09"), 1, 1, "1350") }, "2026-11-10", `held no_rate_recorded used "" cal r1`},
		{"the previous business day awaiting approval", 3, nil, true, func(r *Registry) { manual(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-07", `held awaiting_approval used "2026-11-06" cal r1`},
		{"the previous business day voided", 3, nil, true, func(r *Registry) {
			feed(t, r, usd("2026-11-05"), 1, 1, "1350")
			feed(t, r, usd("2026-11-06"), 1, 1, "1350")
			voidApproved(t, r, usd("2026-11-06"), 1)
		}, "2026-11-07", `held no_rate_recorded used "2026-11-06" cal r1`},
		{"the local business day with a value", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-13"), 1, 1, "1350") }, "2026-11-13", `rate 1350 used "" after 0 cal r1`},
		{"the local business day without a value", 3, nil, true, func(r *Registry) { feed(t, r, usd("2026-11-12"), 1, 1, "1350") }, "2026-11-13", `held date_not_reached used "" cal r1`},
		{"the local business day awaiting approval", 3, nil, true, func(r *Registry) { manual(t, r, usd("2026-11-13"), 1, 1, "1350") }, "2026-11-13", `held date_not_reached used "" cal r1`},
		{"the local day not a business day", 3, func(c *CalendarInput) { c.Holidays = []string{"2026-11-13"} }, true, func(r *Registry) {
			feed(t, r, usd("2026-11-12"), 1, 1, "1350")
			feed(t, r, usd("2026-11-13"), 1, 1, "1360")
		}, "2026-11-13", `held date_not_reached used "" cal r1`},
		{"a future value is never used early", 3, nil, true, func(r *Registry) {
			feed(t, r, usd("2026-11-13"), 1, 1, "1350")
			feed(t, r, usd("2026-11-14"), 1, 1, "1360")
		}, "2026-11-14", `held date_not_reached used "" cal r0`},
		{"a calendar awaiting approval", 3, nil, false, func(r *Registry) { feed(t, r, usd("2026-11-10"), 1, 1, "1350") }, "2026-11-10", `held calendar_awaiting_approval used "" cal r1`},
		{"the day after the coverage", 3, func(c *CalendarInput) { c.To, c.Holidays = "2026-11-09", nil }, true, func(r *Registry) { feed(t, r, usd("2026-11-10"), 1, 1, "1350") }, "2026-11-10", `held calendar_not_covered used "" cal r1`},
		{"the day before the coverage", 3, func(c *CalendarInput) { c.From, c.Holidays = "2026-11-11", nil }, true, func(r *Registry) { feed(t, r, usd("2026-11-10"), 1, 1, "1350") }, "2026-11-10", `held calendar_not_covered used "" cal r1`},
		{"the first covered day", 3, func(c *CalendarInput) { c.From, c.Holidays = "2026-11-10", nil }, true, func(r *Registry) { feed(t, r, usd("2026-11-10"), 1, 1, "1350") }, "2026-11-10", `rate 1350 used "" after 0 cal r1`},
		{"the last covered day", 3, func(c *CalendarInput) { c.To, c.Holidays = "2026-11-10", nil }, true, func(r *Registry) { feed(t, r, usd("2026-11-10"), 1, 1, "1350") }, "2026-11-10", `rate 1350 used "" after 0 cal r1`},
		{"the previous business day outside the coverage", 31, func(c *CalendarInput) { c.From = "2026-11-08" }, true, func(r *Registry) { feed(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-09", `held calendar_not_covered used "" cal r1`},
		{"a covered day without any business day before it", 31, func(c *CalendarInput) { c.From, c.Weekend, c.Holidays = "2026-11-01", []int{0, 1, 2, 3, 4, 5}, nil }, true, func(r *Registry) {
			feed(t, r, usd("2026-11-06"), 1, 1, "1350")
		}, "2026-11-06", `held calendar_not_covered used "" cal r1`},
		{"a business day far beyond the window", 1, func(c *CalendarInput) { c.Weekend, c.Holidays = []int{0, 1, 2, 3, 4, 5}, nil }, true, func(r *Registry) {
			feed(t, r, usd("2026-11-07"), 1, 1, "1350")
		}, "2026-11-12", `held business_day_out_of_range used "" cal r1`},
		{"the window reaching the business day exactly", 5, func(c *CalendarInput) { c.Weekend, c.Holidays = []int{0, 1, 2, 3, 4, 5}, nil }, true, func(r *Registry) {
			feed(t, r, usd("2026-11-07"), 1, 1, "1350")
		}, "2026-11-12", `rate 1350 used "2026-11-07" after 5 cal r1`},
		{"tie: the local date before an awaiting calendar", 3, nil, false, func(r *Registry) { feed(t, r, usd("2026-11-13"), 1, 1, "1350") }, "2026-11-13", `held date_not_reached used "" cal r1`},
		{"tie: an awaiting calendar before the coverage", 3, func(c *CalendarInput) { c.To, c.Holidays = "2026-11-05", nil }, false, func(r *Registry) {}, "2026-11-10", `held calendar_awaiting_approval used "" cal r1`},
		{"tie: the coverage before the window", 1, func(c *CalendarInput) { c.To, c.Holidays = "2026-11-05", nil }, true, func(r *Registry) {}, "2026-11-09", `held calendar_not_covered used "" cal r1`},
		{"tie: the window before the observation states", 2, nil, true, func(r *Registry) { manual(t, r, usd("2026-11-06"), 1, 1, "1350") }, "2026-11-09", `held business_day_out_of_range used "" cal r1`},
	}
	for _, c := range cases {
		r, _ := open(t)
		in := calendarInput(1)
		if c.calendar != nil {
			c.calendar(&in)
		}
		if c.approved {
			recordCalendar(t, r, "kr", in, "boss")
		} else {
			recordCalendar(t, r, "kr", in)
		}
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(c.maxDays, ConstructionDirect))
		c.facts(r)
		e := firstEntry(t, r, "run", need("n", "USD", "KRW", c.date))
		if got := outcome(e); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
		if voided := c.name == "the previous business day voided"; voided && e.VoidsPassed != 1 || !voided && e.VoidsPassed != 0 {
			t.Errorf("%s: voids passed %d", c.name, e.VoidsPassed)
		}
		if e.Rule != "" && e.Calendar != "kr" || e.Rule == "" && (e.Reason != ReasonDateNotReached || e.Calendar != "") {
			t.Errorf("%s: the entry does not name its calendar: %+v", c.name, e)
		}
	}
}

func TestPreviousBusinessDayDetails(t *testing.T) {
	r, clock := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(3, ConstructionDirect))
	feed(t, r, key("USD", "KRW", "2026-11-05"), 1, 1, "1340")
	feed(t, r, key("USD", "KRW", "2026-11-06"), 1, 1, "1350")
	voidApproved(t, r, key("USD", "KRW", "2026-11-06"), 1)
	feed(t, r, key("USD", "KRW", "2026-11-06"), 2, 1, "1351")
	e := firstEntry(t, r, "run", need("n", "USD", "KRW", "2026-11-08"))
	if outcome(e) != `rate 1351 used "2026-11-06" after 2 cal r1` || len(e.Observations) != 1 || e.Observations[0].Revision != 2 || e.VoidsPassed != 0 {
		t.Fatalf("a later revision after a void decides: %s %+v", outcome(e), e)
	}
	feed(t, r, key("USD", "KRW", "2026-11-14"), 1, 1, "1360")
	clock.set(time.Date(2026, 11, 14, 3, 0, 0, 0, time.UTC))
	if got := outcome(firstEntry(t, r, "sat", need("n", "USD", "KRW", "2026-11-14"))); got != `held date_not_reached used "" cal r1` {
		t.Fatalf("a Saturday on its own date: %s", got)
	}
	feed(t, r, key("USD", "KRW", "2026-11-13"), 1, 1, "1355")
	if got := outcome(firstEntry(t, r, "sat2", need("n", "USD", "KRW", "2026-11-14"))); got != `held date_not_reached used "" cal r1` {
		t.Fatalf("a Saturday on its own date with Friday's value: %s", got)
	}
	clock.set(time.Date(2026, 11, 15, 3, 0, 0, 0, time.UTC))
	if got := outcome(firstEntry(t, r, "sun", need("n", "USD", "KRW", "2026-11-14"))); got != `rate 1355 used "2026-11-13" after 1 cal r1` {
		t.Fatalf("the Saturday the next day: %s", got)
	}
	n := need("n", "USD", "KRW", "2026-11-15")
	n.Offset = -240
	if got := outcome(firstEntry(t, r, "offset", n)); got != `held date_not_reached used "" cal r0` {
		t.Fatalf("an offset moving the local date back: %s", got)
	}
	recordCalendar(t, r, "kr", calendarInput(2))
	if got := outcome(firstEntry(t, r, "hidden", need("n", "USD", "KRW", "2026-11-14"))); got != `held calendar_awaiting_approval used "" cal r2` {
		t.Fatalf("a newer revision awaiting approval hides an approved one: %s", got)
	}
	weekday := calendarInput(3)
	weekday.Weekend = nil
	recordCalendar(t, r, "kr", weekday, "boss")
	if got := outcome(firstEntry(t, r, "third", need("n", "USD", "KRW", "2026-11-14"))); got != `rate 1360 used "" after 0 cal r3` {
		t.Fatalf("the highest approved revision decides: %s", got)
	}
}

func TestACrossOnThePreviousBusinessDay(t *testing.T) {
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	policyVersion(t, r, "eur", attrs(LevelContract, "con-1", "EUR", "KRW"), businessVersion(3, ConstructionCross))
	feed(t, r, key("EUR", "USD", "2026-11-06"), 1, 1, "1.1")
	feed(t, r, key("KRW", "USD", "2026-11-06"), 1, 1000, "0.75")
	feed(t, r, key("EUR", "USD", "2026-11-07"), 1, 1, "9")
	e := firstEntry(t, r, "run", need("n", "EUR", "KRW", "2026-11-07"))
	if outcome(e) != `rate 146667/100 used "2026-11-06" after 1 cal r1` || len(e.Observations) != 2 || e.Observations[0].Key.Date != "2026-11-06" || e.Observations[1].Key.Date != "2026-11-06" || e.SalesQuote != "1466.67" {
		t.Fatalf("a cross on the previous business day: %s %+v", outcome(e), e)
	}
	feed(t, r, key("EUR", "USD", "2026-11-12"), 1, 1, "1.1")
	feed(t, r, key("KRW", "USD", "2026-11-11"), 1, 1000, "0.75")
	if got := outcome(firstEntry(t, r, "split", need("n", "EUR", "KRW", "2026-11-12"))); got != `held no_rate_recorded used "" cal r1` {
		t.Fatalf("legs on two dates are not searched: %s", got)
	}
	feed(t, r, key("KRW", "USD", "2026-11-10"), 1, 1000, "0.75")
	manual(t, r, key("KRW", "USD", "2026-11-12"), 1, 1000, "0.75")
	if got := outcome(firstEntry(t, r, "tie", need("n", "EUR", "KRW", "2026-11-10"))); got != `held no_rate_recorded used "" cal r1` {
		t.Fatalf("the source leg missing: %s", got)
	}
	manual(t, r, key("EUR", "USD", "2026-11-05"), 1, 1, "1.1")
	manual(t, r, key("KRW", "USD", "2026-11-04"), 1, 1000, "0.75")
	for _, date := range []string{"2026-11-05", "2026-11-04"} {
		if got := outcome(firstEntry(t, r, "tie-"+date, need("n", "EUR", "KRW", date))); got != `held awaiting_approval used "" cal r1` {
			t.Fatalf("tie: an observation awaiting approval before a missing leg on %s: %s", date, got)
		}
	}
}

func TestPricingAfterABusinessDay(t *testing.T) {
	for _, c := range []struct {
		value, mode, want string
		scale             int
	}{{"0.4", "floor", "held rate_rounds_to_zero", 0}, {"10.4", "floor", "held rate_precision_lost", 0}, {"10.4", "floor", "rate 52/5", 1}} {
		r, _ := open(t)
		recordCalendar(t, r, "kr", calendarInput(1), "boss")
		v := businessVersion(3, ConstructionDirect)
		v.QuoteScale, v.QuoteMode = c.scale, c.mode
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), v)
		feed(t, r, key("USD", "KRW", "2026-11-06"), 1, 1, c.value)
		got := outcome(firstEntry(t, r, "run", need("n", "USD", "KRW", "2026-11-07")))
		if got[:len(c.want)] != c.want {
			t.Errorf("%s at scale %d: %s", c.value, c.scale, got)
		}
	}
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(3, ConstructionDirect))
	if _, err := r.WithdrawPolicyVersion("ws", "usd", 1, "boss", "mistake"); err != nil {
		t.Fatal(err)
	}
	recordCalendar(t, r, "kr", calendarInput(2))
	if got := outcome(firstEntry(t, r, "run", need("n", "USD", "KRW", "2026-11-10"))); got != `held withdrawn_in_force used "" cal r0` {
		t.Fatalf("tie: the selection before an awaiting calendar: %s", got)
	}
}

type monthFacts struct {
	from, to string
	value    func(day time.Time) string
}

func feedDays(t testing.TB, r *Registry, base, quote string, f monthFacts) {
	t.Helper()
	day, _ := parseDate(f.from)
	last, _ := parseDate(f.to)
	for ; !day.After(last); day = day.AddDate(0, 0, 1) {
		if value := f.value(day); value != "" {
			feed(t, r, key(base, quote, dateText(day)), 1, 1, value)
		}
	}
}

func weekdayValue(weekday, weekend string) func(time.Time) string {
	return func(day time.Time) string {
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			return weekend
		}
		return weekday
	}
}

func TestBusinessDayAverages(t *testing.T) {
	october := calendarInput(1)
	october.Holidays = []string{"2026-10-09", "2026-11-09"}
	cases := []struct {
		name     string
		calendar func(*CalendarInput)
		approved bool
		month    string
		facts    func(*Registry)
		want     string
		count    int
	}{
		{"every business day valued, weekends and holidays ignored", nil, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-31", func(day time.Time) string {
				switch {
				case dateText(day) == "2026-10-01":
					return "1321"
				case dateText(day) == "2026-10-09":
					return "9999"
				}
				return weekdayValue("1300", "9999")(day)
			}})
		}, `rate 1301 used "" after 0 cal r1`, 21},
		{"one business day missing", nil, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-31", func(day time.Time) string {
				if dateText(day) == "2026-10-30" {
					return ""
				}
				return "1300"
			}})
		}, `held not_enough_days used "" cal r1`, 0},
		{"one business day voided", nil, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-31", weekdayValue("1300", "")})
			voidApproved(t, r, key("USD", "KRW", "2026-10-15"), 1)
		}, `held not_enough_days used "" cal r1`, 0},
		{"a month partly covered at its start", func(c *CalendarInput) { c.From = "2026-10-02" }, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-31", weekdayValue("1300", "")})
		}, `held calendar_not_covered used "" cal r1`, 0},
		{"a month partly covered at its end", func(c *CalendarInput) { c.To, c.Holidays = "2026-10-30", []string{"2026-10-09"} }, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-31", weekdayValue("1300", "")})
		}, `held calendar_not_covered used "" cal r1`, 0},
		{"a month without a business day", func(c *CalendarInput) {
			c.Weekend, c.Holidays = []int{0, 1, 2, 3, 4, 5}, []string{"2026-10-03", "2026-10-10", "2026-10-17", "2026-10-24", "2026-10-31"}
		}, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-31", func(time.Time) string { return "1300" }})
		}, `held not_enough_days used "" cal r1`, 0},
		{"a pending revision on the last business day", nil, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-01", "2026-10-29", weekdayValue("1300", "")})
			manual(t, r, key("USD", "KRW", "2026-10-30"), 1, 1, "1300")
		}, `held awaiting_approval used "" cal r1`, 0},
		{"tie: a pending revision after a missing business day", nil, true, MonthPrevious, func(r *Registry) {
			feedDays(t, r, "USD", "KRW", monthFacts{"2026-10-02", "2026-10-29", weekdayValue("1300", "")})
			manual(t, r, key("USD", "KRW", "2026-10-30"), 1, 1, "1300")
		}, `held awaiting_approval used "" cal r1`, 0},
		{"tie: the month not ended before an awaiting calendar", nil, false, MonthSame, func(r *Registry) {}, `held month_not_ended used "" cal r0`, 0},
		{"tie: an awaiting calendar before the coverage", func(c *CalendarInput) { c.From = "2026-10-02" }, false, MonthPrevious, func(r *Registry) {}, `held calendar_awaiting_approval used "" cal r1`, 0},
		{"tie: the coverage before missing days", func(c *CalendarInput) { c.From = "2026-10-02" }, true, MonthPrevious, func(r *Registry) {}, `held calendar_not_covered used "" cal r1`, 0},
	}
	for _, c := range cases {
		r, _ := open(t)
		in := october
		if c.calendar != nil {
			c.calendar(&in)
		}
		if c.approved {
			recordCalendar(t, r, "kr", in, "boss")
		} else {
			recordCalendar(t, r, "kr", in)
		}
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessAverageVersion(c.month))
		c.facts(r)
		e := firstEntry(t, r, "run", need("n", "USD", "KRW", "2026-11-10"))
		if got := outcome(e); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
		if e.Kind == EntryRate {
			if len(e.Observations) != c.count {
				t.Errorf("%s: %d observations", c.name, len(e.Observations))
			}
			for _, o := range e.Observations {
				day, _ := parseDate(o.Key.Date)
				if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday || o.Key.Date == "2026-10-09" || o.Value != "1300" && o.Value != "1321" {
					t.Errorf("%s: a day that is not a business day listed: %+v", c.name, o)
				}
			}
		}
	}
}

func TestBusinessDayAveragesOverMonthsOfEveryLength(t *testing.T) {
	clock := &testClock{now: setup}
	r, err := NewRegistry(testProfile(t), Limits{Keys: 1000, Revisions: 3, Policies: 4, Versions: 4, Needs: 8, Snapshots: 8, Lines: 8, Digits: 60, Page: 3, Calendars: 1, Holidays: 10, Attempts: 5, Workspaces: 4}, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	long := calendarInput(1)
	long.From, long.Holidays = "2024-01-01", nil
	recordCalendar(t, r, "kr", long, "boss")
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessAverageVersion(MonthSame))
	for _, c := range []struct {
		from, to, date string
		count          int
	}{{"2026-02-01", "2026-02-28", "2026-02-15", 20}, {"2024-02-01", "2024-02-29", "2024-02-15", 21}, {"2026-09-01", "2026-09-30", "2026-09-15", 22}, {"2026-10-01", "2026-10-31", "2026-10-15", 22}} {
		first := true
		feedDays(t, r, "USD", "KRW", monthFacts{c.from, c.to, func(day time.Time) string {
			if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
				return "1"
			}
			if first {
				first = false
				return fmt.Sprint(1300 + c.count)
			}
			return "1300"
		}})
		e := firstEntry(t, r, "run-"+c.date, need("n", "USD", "KRW", c.date))
		if outcome(e) != `rate 1301 used "" after 0 cal r1` || len(e.Observations) != c.count || e.Observations[0].Key.Date[:7] != c.from[:7] || e.Observations[c.count-1].Key.Date[:7] != c.from[:7] {
			t.Errorf("%s: %s with %d observations", c.from, outcome(e), len(e.Observations))
		}
	}
}

func TestBusinessDayAverageOfACross(t *testing.T) {
	r, _ := open(t)
	in := calendarInput(1)
	in.Holidays = []string{"2026-10-09"}
	recordCalendar(t, r, "kr", in, "boss")
	v := businessAverageVersion(MonthPrevious)
	v.Construction, v.Pivot = ConstructionCross, "USD"
	policyVersion(t, r, "eur", attrs(LevelContract, "con-1", "EUR", "KRW"), v)
	feedDays(t, r, "EUR", "USD", monthFacts{"2026-10-01", "2026-10-31", weekdayValue("1.1", "")})
	feedDays(t, r, "KRW", "USD", monthFacts{"2026-10-01", "2026-10-31", func(day time.Time) string {
		if dateText(day) == "2026-10-09" {
			return ""
		}
		return weekdayValue("0.0008", "")(day)
	}})
	e := firstEntry(t, r, "run", need("n", "EUR", "KRW", "2026-11-10"))
	if outcome(e) != `rate 1375 used "" after 0 cal r1` || len(e.Observations) != 42 {
		t.Fatalf("a cross over business days: %s with %d observations", outcome(e), len(e.Observations))
	}
}

func TestContentDigestOfAnHB208SnapshotIsPinned(t *testing.T) {
	entries := []Entry{
		{Need: Need{ID: "n1", Purpose: "billing", Source: "USD", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: "2026-11-10", Offset: 540},
			Kind: EntryRate, Reason: ReasonContract, Level: LevelContract, Policy: "usd", Version: 2, Method: MethodDated, Construction: ConstructionDirect,
			Rule: RulePreviousRecorded, MaxDays: 3,
			Observations: []Used{{Key: Key{"bank", "deal", "USD", "KRW", "2026-11-09"}, Revision: 2, Unit: 1, Value: "1350.5", Origin: OriginManual, Evidence: "doc-1", Reference: "ok-1"}},
			DateUsed:     "2026-11-09", DaysElapsed: 1, VoidsPassed: 1, PerSource: "2701/2", QuotedRate: "2701/2", Unit: 1, Spread: "0.01", ExactQuote: "272801/200",
			SalesQuote: "1364.01", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Difference: "1/272802", SalesRate: "136401/100", Fee: "0.1",
			Quantum: "1", AmountMode: "half_up", Order: Order},
		{Need: Need{ID: "n2", Purpose: "billing", Source: "EUR", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: "2026-10-31"},
			Kind: EntryHeld, Reason: ReasonNotEnoughDays, Level: LevelMSP, Policy: "msp-eur", Version: 1, AllowingPolicy: "con-eur", AllowingVersion: 3,
			Method: MethodMonthlyAverage, Construction: ConstructionCross, Pivot: "USD", Month: MonthPrevious, Averaging: Averaging, LeastDays: 20, Observations: []Used{},
			Spread: "0", QuoteScale: 4, QuoteMode: "floor", Tolerance: "0.01", Fee: "0", Quantum: "0.01", AmountMode: "floor", Order: Order},
		{Need: Need{ID: "n3", Purpose: "accounting", Source: "JPY", Target: "KRW", Customer: "cust-2", Contract: "con-2", Date: "2026-11-01", Offset: -60},
			Kind: EntryRate, Reason: ReasonCustomerException, Level: LevelCustomer, Policy: "fix", Version: 1, Method: MethodFixed, Construction: ConstructionInverse,
			Observations: []Used{}, FixedUnit: 100, FixedValue: "0.1105", FixedEvidence: "doc-2", FixedReference: "ok-2", QuotedRate: "221/2000", Unit: 100,
			PerSource: "2000/221", Spread: "0", ExactQuote: "221/2000", SalesQuote: "0.1105", QuoteScale: 4, QuoteMode: "half_up", Tolerance: "0.0001", Difference: "0",
			SalesRate: "2000/221", Fee: "0", Quantum: "1", AmountMode: "half_even", Order: Order},
		{Need: Need{ID: "n4", Purpose: "billing", Source: "KRW", Target: "KRW", Customer: "cust-1", Contract: "con-1", Date: "2026-11-10"}, Kind: EntrySameCurrency, Observations: []Used{}},
	}
	if got := contentDigest("ws", entries); got != "e23fa38cfd149119199d4977a897b63efe373d505d9413e8996571bb2d228c38" {
		t.Fatalf("the v1 content digest of an HB-208 snapshot changed: %s", got)
	}
	entries[1].CalendarRevision = 7
	if got := contentDigest("ws", entries); got != "e23fa38cfd149119199d4977a897b63efe373d505d9413e8996571bb2d228c38" {
		t.Fatalf("a calendar revision without a calendar entered a v1 print: %s", got)
	}
}

func TestContentDigestV2IsAPrintOfTheCalendar(t *testing.T) {
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	recordCalendar(t, r, "kr", calendarInput(2), "boss")
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(3, ConstructionDirect))
	feed(t, r, key("USD", "KRW", "2026-11-06"), 1, 1, "1350")
	snap := prepare(t, r, "run", need("n", "USD", "KRW", "2026-11-07"), need("s", "KRW", "KRW", "2026-11-07"))
	fields := []string{"fx_snapshot_content_v2", "ws", "2",
		"n", "billing", "USD", "KRW", "cust-1", "con-1", "2026-11-07", "0",
		"rate", "contract", "contract", "usd", "1", "", "0",
		"dated", "direct", "", "", "", "0", "previous_business_day", "3", "kr", "2",
		"1", "bank", "deal", "USD", "KRW", "2026-11-06", "1", "1", "1350", "feed", "", "",
		"0", "", "", "", "2026-11-06", "1", "0", "1350", "1", "1350", "0", "1350", "1350", "2",
		"half_even", "0.0001", "0", "1350", "0", "1", "half_even", Order,
		"s", "billing", "KRW", "KRW", "cust-1", "con-1", "2026-11-07", "0",
		"same_currency", "", "", "", "0", "", "0", "", "", "", "", "", "0", "", "0", "", "0", "0", "0", "", "", "", "", "0", "0", "", "0", "", "", "", "", "0"}
	fields = append(fields, make([]string, 8)...)
	if want := printed(fields...); snap.ContentDigest != want {
		t.Fatalf("v2 content digest: %s, built %s", snap.ContentDigest, want)
	}
	if snap.Digest != printed("fx_snapshot_v1", "run", snap.ContentDigest) {
		t.Fatal("snapshot digest")
	}
}

func TestContentDigestsOfCalendarsWithTheSameDays(t *testing.T) {
	build := func(id string, revisions int) Snapshot {
		r, _ := open(t)
		for revision := 1; revision <= revisions; revision++ {
			recordCalendar(t, r, id, calendarInput(revision), "boss")
		}
		v := businessVersion(3, ConstructionDirect)
		v.Calendar = id
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), v)
		feed(t, r, key("USD", "KRW", "2026-11-06"), 1, 1, "1350")
		return prepare(t, r, "run", need("n", "USD", "KRW", "2026-11-09"))
	}
	kr, other, second := build("kr", 1), build("kr2", 1), build("kr", 2)
	for name, snap := range map[string]Snapshot{"another identifier": other, "another revision": second} {
		if outcome(snap.Entries[0])[:len(`rate 1350 used "2026-11-06" after 3`)] != `rate 1350 used "2026-11-06" after 3` {
			t.Fatalf("%s: %s", name, outcome(snap.Entries[0]))
		}
		if snap.ContentDigest == kr.ContentDigest || snap.Digest == kr.Digest {
			t.Errorf("%s with the same days shares a digest", name)
		}
	}
	if other.ContentDigest == second.ContentDigest {
		t.Fatal("an identifier and a revision share a digest")
	}
	if again := build("kr", 1); again.ContentDigest != kr.ContentDigest {
		t.Fatal("the same facts give another digest")
	}
}

func TestACalendarApprovedWhileASnapshotIsPrepared(t *testing.T) {
	seen := map[string]int{}
	for round := 0; round < 200; round++ {
		r, _ := open(t)
		weekday := calendarInput(1)
		weekday.Holidays = nil
		recordCalendar(t, r, "kr", weekday, "boss")
		policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(3, ConstructionDirect))
		feed(t, r, key("USD", "KRW", "2026-11-06"), 1, 1, "1350")
		feed(t, r, key("USD", "KRW", "2026-11-09"), 1, 1, "1360")
		gate := make(chan struct{})
		var group sync.WaitGroup
		var snap Snapshot
		group.Add(2)
		go func() {
			defer group.Done()
			<-gate
			snap, _ = ready(r).Prepare("ws", "run", "preparer", []Need{need("n", "USD", "KRW", "2026-11-09")})
		}()
		go func() {
			defer group.Done()
			<-gate
			r.RecordCalendarRevision("ws", "kr", calendarInput(2))
			r.RecordCalendarApproval("ws", "kr", 2, []string{"boss"}, "ok")
		}()
		close(gate)
		group.Wait()
		got := outcome(snap.Entries[0])
		switch got {
		case `rate 1360 used "" after 0 cal r1`, `held calendar_awaiting_approval used "" cal r2`, `rate 1350 used "2026-11-06" after 3 cal r2`:
			seen[got]++
		default:
			t.Fatalf("an entry of half a calendar revision: %s", got)
		}
	}
	t.Logf("outcomes: %v", seen)
}
