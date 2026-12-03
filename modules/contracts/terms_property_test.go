package contracts

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func generateTermed(t testing.TB, random *rand.Rand, origin time.Time, steps int) history {
	made := history{dates: map[string]time.Time{}}
	cursor := origin.AddDate(0, 0, random.Intn(40))
	state, revision, term := NotStarted, uint64(0), time.Time{}
	for index := 0; index < steps; index++ {
		lapsed := (state == Active || state == Suspended) && !term.IsZero() && !cursor.Before(term)
		kind := Kind("")
		switch {
		case state == NotStarted:
			kind = Start
		case state == Ended:
			return made
		case lapsed:
			kind = []Kind{End, Change, Renew}[random.Intn(3)]
		case state == Active:
			kind = []Kind{Suspend, Change, Renew, End, Change, Suspend}[random.Intn(6)]
		case state == Suspended:
			kind = []Kind{Resume, Change, Renew, End, Resume, Resume}[random.Intn(6)]
		}
		event := Event{ID: fmt.Sprintf("e%d", index), Kind: kind, From: toDay(t, cursor)}
		switch kind {
		case Start:
			revision, term = uint64(1+random.Intn(3)), time.Time{}
			event.Revision = revision
		case Change:
			revision = revision%3 + 1
			event.Revision = revision
		}
		if termable := kind == Start || kind == Change || kind == Renew; termable && (lapsed || random.Intn(3) == 0) {
			term = cursor.AddDate(0, 0, 1+random.Intn(90))
			event.TermEnd = toDay(t, term)
		}
		switch kind {
		case Start, Resume:
			state = Active
		case Suspend:
			state = Suspended
		case End:
			state = Ended
		}
		made.events = append(made.events, event)
		made.dates[event.ID] = cursor
		cursor = cursor.AddDate(0, 0, 1+random.Intn(25))
	}
	return made
}

func (h history) termedOn(t testing.TB, date time.Time) modelDay {
	current, term := modelDay{state: NotStarted}, Day{}
	for _, event := range ordered(h.events) {
		if toDay(t, date).Before(event.From) {
			break
		}
		switch event.Kind {
		case Start:
			current, term = modelDay{Active, event.Revision}, event.TermEnd
		case Change:
			current.revision = event.Revision
		case Suspend:
			current.state = Suspended
		case Resume:
			current.state = Active
		case End:
			current = modelDay{Ended, 0}
		}
		if event.Kind != Start && event.TermEnd.Valid() {
			term = event.TermEnd
		}
	}
	if (current.state == Active || current.state == Suspended) && term.Valid() && !toDay(t, date).Before(term) {
		current.state = Lapsed
	}
	return current
}

func billableDays(segments []Segment, rule SuspendedRule) int {
	days := 0
	for _, segment := range segments {
		if segment.State == Active || (segment.State == Suspended && rule == BillSuspended) {
			days += segment.Interval.Days()
		}
	}
	return days
}

func TestTermedHistoriesAgreeWithADayByDayModel(t *testing.T) {
	random := rand.New(rand.NewSource(179))
	p := profile(t)
	reached := map[string]int{}
	origin := calendar(2027, 3, 10)
	for round := 0; round < 1200; round++ {
		lived := generateTermed(t, random, origin, 1+random.Intn(9))
		sorted := ordered(lived.events)
		if !validLifecycle(sorted) {
			t.Fatalf("round %d: a generated history is refused: %+v", round, sorted)
		}
		first := origin.AddDate(0, 0, random.Intn(200)-20)
		length := []int{1, 7, 28, 30, 31, 90, 365}[random.Intn(7)]
		period := Interval{start: toDay(t, first), end: toDay(t, first.AddDate(0, 0, length))}
		segments, err := Segments(lived.events, period)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		covered := 0
		for index, segment := range segments {
			if index > 0 && (segments[index-1].Interval.end != segment.Interval.start || (segments[index-1].State == segment.State && segments[index-1].Revision == segment.Revision)) {
				t.Fatalf("round %d: segments %s", round, shape(segments))
			}
			for offset := 0; offset < segment.Interval.Days(); offset++ {
				date := first.AddDate(0, 0, covered)
				want := lived.termedOn(t, date)
				if segment.State != want.state || segment.Revision != want.revision {
					t.Fatalf("round %d: day %s is %s %d in the segments and %s %d in the model", round, date.Format("2006-01-02"), segment.State, segment.Revision, want.state, want.revision)
				}
				if got := positionOn(sorted, toDay(t, date)); got != (Position{want.state, want.revision}) {
					t.Fatalf("round %d: the position on %s is %+v", round, date.Format("2006-01-02"), got)
				}
				if want.state == Lapsed {
					reached["a lapsed day"]++
				}
				covered++
			}
		}
		if covered != length {
			t.Fatalf("round %d: the segments cover %d of %d days", round, covered, length)
		}
		amounts, model := map[uint64]decimal.Decimal{}, map[uint64]*big.Rat{}
		for revision := uint64(1); revision <= 3; revision++ {
			units := random.Int63n(10000000)
			model[revision] = big.NewRat(units, 100)
			amounts[revision] = dec(t, model[revision].FloatString(2))
		}
		mode := []decimal.Mode{decimal.Floor, decimal.Ceiling, decimal.HalfUp, decimal.HalfEven}[random.Intn(4)]
		totals := map[SuspendedRule]decimal.Decimal{}
		for _, rule := range []SuspendedRule{BillSuspended, SkipSuspended} {
			basis := Basis{WorkspaceID: "w1", ContractID: "c1", ChargeID: "base", Period: period, Point: 1, Days: ActualDays, Suspended: rule, Scale: 2, Mode: mode}
			result, err := Prorate(p, basis, amounts, segments)
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
			exact := new(big.Rat)
			for offset := 0; offset < length; offset++ {
				at := lived.termedOn(t, first.AddDate(0, 0, offset))
				if at.state == Active || (at.state == Suspended && rule == BillSuspended) {
					exact.Add(exact, new(big.Rat).Quo(model[at.revision], big.NewRat(int64(length), 1)))
				}
			}
			if rat(t, result.Total).Cmp(roundRat(exact, 2, mode)) != 0 {
				t.Fatalf("round %d: %s total %s; the model says %s", round, rule, result.Total, roundRat(exact, 2, mode).FloatString(2))
			}
			for _, line := range result.Lines {
				for offset := 0; offset < line.Days; offset++ {
					date, _ := line.Interval.start.Add(offset)
					if state := positionOn(sorted, date).State; state == Lapsed || state == Ended || state == NotStarted {
						t.Fatalf("round %d: %s billed a %s day %s", round, rule, state, date)
					}
				}
			}
			totals[rule] = result.Total
		}
		if rat(t, totals[SkipSuspended]).Cmp(rat(t, totals[BillSuspended])) > 0 {
			t.Fatalf("round %d: skip_suspended bills %s, more than bill_suspended %s", round, totals[SkipSuspended], totals[BillSuspended])
		}
		for _, segment := range segments {
			reached["segment "+string(segment.State)]++
		}
		for index, event := range sorted {
			if index > 0 && event.TermEnd.Valid() && event.Kind != Start {
				previous := sorted[:index]
				if positionOn(previous, event.From).State == Lapsed {
					reached["a lifted lapse"]++
				} else {
					reached["a moved term"]++
				}
			}
		}
	}
	for _, name := range []string{"a lapsed day", "segment lapsed", "segment suspended", "segment ended", "segment active", "a lifted lapse", "a moved term"} {
		if reached[name] < 50 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

func TestExtendingATermNeverLowersBilledDaysAndShorteningNeverRaisesThem(t *testing.T) {
	random := rand.New(rand.NewSource(1790))
	p := profile(t)
	reached := map[string]int{}
	origin := calendar(2027, 3, 10)
	for round := 0; round < 4000; round++ {
		lived := generateTermed(t, random, origin, 1+random.Intn(7))
		sorted := ordered(lived.events)
		taken := map[Day]bool{}
		for _, event := range sorted {
			taken[event.From] = true
		}
		start := lived.dates[sorted[0].ID]
		when := start.AddDate(0, 0, 1+random.Intn(240))
		renewal := toDay(t, when)
		if taken[renewal] {
			continue
		}
		before := positionOn(sorted, renewal)
		if before.State == Ended {
			continue
		}
		term := Day{}
		for _, event := range sorted {
			if renewal.Before(event.From) {
				break
			}
			if event.Kind == Start || event.TermEnd.Valid() {
				term = event.TermEnd
			}
		}
		end := toDay(t, when.AddDate(0, 0, 1+random.Intn(150)))
		extends := term.Valid() && !end.Before(term)
		changed := append(append([]Event(nil), sorted...), Event{ID: "renewal", Kind: Renew, From: renewal, TermEnd: end})
		if !validLifecycle(ordered(changed)) {
			if extends {
				t.Fatalf("round %d: an extension to %s from %s breaks the lifecycle %+v", round, end, renewal, sorted)
			}
			reached["a shortening that strands an event"]++
			continue
		}
		for trial := 0; trial < 5; trial++ {
			first := start.AddDate(0, 0, random.Intn(300)-10)
			period := Interval{start: toDay(t, first), end: toDay(t, first.AddDate(0, 0, []int{1, 28, 31, 90}[random.Intn(4)]))}
			was, _ := Segments(sorted, period)
			now, err := Segments(changed, period)
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
			for _, rule := range []SuspendedRule{BillSuspended, SkipSuspended} {
				old, fresh := billableDays(was, rule), billableDays(now, rule)
				basis := Basis{WorkspaceID: "w1", ContractID: "c1", ChargeID: "base", Period: period, Point: 1, Days: ActualDays, Suspended: rule, Scale: 0, Mode: decimal.HalfUp}
				amounts := prices(t, "1", "3100", "2", "4650", "3", "6200")
				oldTotal, err1 := Prorate(p, basis, amounts, was)
				newTotal, err2 := Prorate(p, basis, amounts, now)
				if err1 != nil || err2 != nil {
					t.Fatalf("round %d: %v %v", round, err1, err2)
				}
				switch {
				case extends && (fresh < old || rat(t, newTotal.Total).Cmp(rat(t, oldTotal.Total)) < 0):
					t.Fatalf("round %d: extending the term from %s to %s lowered %d days to %d", round, term, end, old, fresh)
				case !extends && (fresh > old || rat(t, newTotal.Total).Cmp(rat(t, oldTotal.Total)) > 0):
					t.Fatalf("round %d: shortening the term from %s to %s raised %d days to %d", round, term, end, old, fresh)
				case fresh != old && extends:
					reached["an extension that bills more"]++
				case fresh != old:
					reached["a shortening that bills less"]++
				}
			}
		}
		if extends {
			reached["extensions"]++
			if before.State == Lapsed {
				reached["an extension of a lapsed contract"]++
			}
		} else {
			reached["shortenings"]++
		}
	}
	for _, name := range []string{"extensions", "shortenings", "an extension that bills more", "a shortening that bills less", "an extension of a lapsed contract", "a shortening that strands an event"} {
		if reached[name] < 30 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

func answer(result Result, err error) string {
	if err != nil {
		return err.Error()
	}
	return fmt.Sprintf("%s %s %s", result.Basis.Suspended, lines(result), result.Total)
}

func TestAPolicyVersionNeverChangesAnEarlierAnswer(t *testing.T) {
	random := rand.New(rand.NewSource(17902))
	p := profile(t)
	reached := map[string]int{}
	periods := []Interval{}
	for month := 0; month < 18; month++ {
		start := calendar(2026, 12+month, 1)
		periods = append(periods, Interval{start: toDay(t, start), end: toDay(t, start.AddDate(0, 1, 0))})
	}
	for quarter := 0; quarter < 6; quarter++ {
		start := calendar(2027, 1+3*quarter, 1)
		periods = append(periods, Interval{start: toDay(t, start), end: toDay(t, start.AddDate(0, 3, 0))})
	}
	amounts := prices(t, "1", "3000", "2", "4500")
	for round := 0; round < 150; round++ {
		b := open(t, Limits{Workspaces: 1, Contracts: 1, Writes: 40, Reserve: 3, Batch: 4})
		today := calendar(2026, 12, 3)
		answers := [][]string{}
		record := func(at uint64) []string {
			row := make([]string, len(periods))
			for index, period := range periods {
				row[index] = answer(b.r.ProrateAt(p, "w1", "c1", at, "base", period, amounts, 0, decimal.HalfEven))
			}
			return row
		}
		startDay := toDay(t, today.AddDate(0, 0, random.Intn(60)))
		if _, err := b.r.Amend("w1", "c1", 0, b.next(), nil, []Event{{ID: "a", Kind: Start, From: startDay, Revision: 1}}, "", &testPolicy); err != nil {
			t.Fatal(err)
		}
		answers = append(answers, record(0), record(1))
		serial := 0
		for step := 0; step < 30; step++ {
			today = today.AddDate(0, 0, random.Intn(30))
			current := b.sequence()
			versions, _ := b.r.Policies("w1", "c1", current)
			from := Day{}
			var err error
			if random.Intn(2) == 0 {
				from = toDay(t, calendar(today.Year(), int(today.Month())+random.Intn(7), 1))
				policy := policyWith(func(p *Policy) {
					p.From, p.Cycle = from, []Cycle{Monthly, Quarterly}[random.Intn(2)]
					p.Suspended, p.GraceDays = []SuspendedRule{BillSuspended, SkipSuspended}[random.Intn(2)], random.Intn(90)
				})
				_, err = b.r.SetPolicy("w1", "c1", current, b.next(), policy, toDay(t, today))
				if err == nil {
					old, _ := PolicyOn(versions, from)
					reached["version "+string(old.Cycle)+" to "+string(policy.Cycle)]++
				}
			} else {
				serial++
				event := Event{ID: fmt.Sprintf("e%d", serial), Kind: []Kind{Suspend, Resume, Change, Renew}[random.Intn(4)], From: toDay(t, today.AddDate(0, 0, random.Intn(40)))}
				if event.Kind == Change {
					event.Revision = uint64(1 + random.Intn(2))
				}
				_, err = b.r.Amend("w1", "c1", current, b.next(), nil, []Event{event}, "", nil)
			}
			if err != nil {
				reached["refused"]++
				continue
			}
			row := record(b.sequence())
			if from.Valid() {
				for index, period := range periods {
					if !period.start.Before(from) || row[index] == answers[current][index] {
						continue
					}
					old, _ := PolicyOn(versions, from)
					added, _ := PolicyOn(mustPolicies(t, b), from)
					monthly := period.Days() < 32
					if monthly || row[index] != ErrPolicyChanges.Error() || old.Cycle != Monthly || added.Cycle != Monthly {
						t.Fatalf("round %d: a version from %s changed the answer for %s: %s -> %s", round, from, period, answers[current][index], row[index])
					}
					reached["a quarter that is not a billing period straddled"]++
				}
				reached["versions"]++
			}
			answers = append(answers, row)
		}
		for at, row := range answers {
			if again := record(uint64(at)); fmt.Sprint(again) != fmt.Sprint(row) {
				t.Fatalf("round %d: the answers at %d changed", round, at)
			}
		}
		if answers[0][0] != ErrPolicyMissing.Error() {
			t.Fatalf("round %d: the answer before the first write is %s", round, answers[0][0])
		}
	}
	for _, name := range []string{"versions", "refused", "version monthly to quarterly", "version quarterly to monthly", "version monthly to monthly", "version quarterly to quarterly"} {
		if reached[name] < 30 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

func mustPolicies(t testing.TB, b book) []Policy {
	t.Helper()
	versions, err := b.r.Policies("w1", "c1", b.sequence())
	if err != nil {
		t.Fatal(err)
	}
	return versions
}
