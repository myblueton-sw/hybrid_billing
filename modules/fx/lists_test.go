package fx

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func comparedText(c *Compared) string {
	if c == nil {
		return "nil"
	}
	data, _ := json.Marshal(c)
	return string(data)
}

func TestTheObservationKeepsTheReferenceItWasComparedWith(t *testing.T) {
	clock := &testClock{now: setup}
	r, recorded := recording(t, testLimits(), clock.read)
	if err := r.SetQuanta(map[string]string{"KRW": "1", "USD": "1", "EUR": "1"}); err != nil {
		t.Fatal(err)
	}
	bound := Bound{BPS: 200, Lookback: 3}
	day := key("USD", "KRW", "2026-11-10")
	feed(t, r, day, 1, 1, "1350")
	if err := boundedValue(r, day, 2, 1, "1360", bound); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveBoundedObservation("ws", day, 2, "checker", "ok", Bound{BPS: 100, Lookback: 0}); err != nil {
		t.Fatal(err)
	}
	earlier := key("EUR", "KRW", "2026-11-09")
	manual(t, r, earlier, 1, 1, "1500")
	if _, err := r.RecordObservationApproval("ws", earlier, 1, "checker", "ok"); err != nil {
		t.Fatal(err)
	}
	later := key("EUR", "KRW", "2026-11-12")
	if err := boundedValue(r, later, 1, 1, "1510", bound); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		k        Key
		revision int
		source   string
	}{{day, 3, ReferenceFeed}, {later, 2, ReferenceEarlier}} {
		var found *Deviation
		if err := boundedValue(r, c.k, c.revision, 1, "2000", bound); !errors.As(err, &found) || found.Source != c.source || !errors.Is(err, ErrDeviates) {
			t.Errorf("the finding on %s: %v", c.k.Cursor(), err)
		}
	}
	alone := key("EUR", "KRW", "2026-11-20")
	if err := boundedValue(r, alone, 1, 1, "1700", bound); err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		day.Cursor() + "#1":     {"nil", "nil"},
		day.Cursor() + "#2":     {`{"source":"feed_same_key","key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"revision":1,"unit":1,"value":"1350","bps":200,"lookback_days":3}`, `{"source":"feed_same_key","key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"revision":1,"unit":1,"value":"1350","bps":100,"lookback_days":0}`},
		earlier.Cursor() + "#1": {"nil", "nil"},
		later.Cursor() + "#1":   {`{"source":"approved_earlier_date","key":{"source":"bank","series":"deal","base":"EUR","quote":"KRW","date":"2026-11-09"},"revision":1,"unit":1,"value":"1500","bps":200,"lookback_days":3}`, "nil"},
		alone.Cursor() + "#1":   {`{"source":"none","bps":200,"lookback_days":3}`, "nil"},
	}
	check := func(name string, reg *Registry) {
		for _, k := range []Key{day, earlier, later, alone} {
			revisions, err := reg.Observation("ws", k)
			if err != nil {
				t.Fatal(err)
			}
			for _, rev := range revisions {
				got := [2]string{comparedText(rev.RecordedAgainst), comparedText(rev.ApprovedAgainst)}
				if expected := want[fmt.Sprintf("%s#%d", k.Cursor(), rev.Revision)]; got != expected {
					t.Errorf("%s %s#%d: %v, want %v", name, k.Cursor(), rev.Revision, got, expected)
				}
			}
		}
	}
	check("live", r)
	lines := recorded.lines(t)
	again, err := restored(t, testLimits(), lines)
	if err != nil || !sameState(r, again) {
		t.Fatalf("replay: %v", err)
	}
	check("replayed", again)
	revisions, _ := r.Observation("ws", day)
	revisions[1].RecordedAgainst.Key.Date, revisions[1].RecordedAgainst.Value = "2000-01-01", "1"
	check("after a caller changed a view", r)

	for name, change := range map[string][2]string{
		"an unknown source":               {`"source":"feed_same_key"`, `"source":"guess"`},
		"a bound out of range":            {`"bps":200`, `"bps":0`},
		"a look-back out of range":        {`"lookback_days":3`, `"lookback_days":32`},
		"a reference without a key":       {`"source":"approved_earlier_date","key":{"source":"bank","series":"deal","base":"EUR","quote":"KRW","date":"2026-11-09"},`, `"source":"approved_earlier_date",`},
		"a reference without a value":     {`"unit":1,"value":"1500",`, `"unit":1,"value":"",`},
		"a reference without a unit":      {`"revision":1,"unit":1,"value":"1500"`, `"revision":1,"value":"1500"`},
		"a reference without a revision":  {`"revision":1,"unit":1,"value":"1500"`, `"unit":1,"value":"1500"`},
		"a reference with an invalid key": {`"date":"2026-11-09"},"revision"`, `"date":"2026-11-31"},"revision"`},
		"no reference with a value":       {`"source":"none","bps"`, `"source":"none","value":"1","bps"`},
		"no reference with a key":         {`"source":"none","bps"`, `"source":"none","key":{"source":"bank","series":"deal","base":"EUR","quote":"KRW","date":"2026-11-09"},"bps"`},
		"no reference with a revision":    {`"source":"none","bps"`, `"source":"none","revision":1,"bps"`},
		"no reference with a unit":        {`"source":"none","bps"`, `"source":"none","unit":1,"bps"`},
		"a false value":                   {`"value":"1350","bps":200`, `"value":"1349","bps":200`},
		"a false value at approval":       {`"value":"1350","bps":100`, `"value":"1351","bps":100`},
		"a false unit":                    {`"revision":1,"unit":1,"value":"1500"`, `"revision":1,"unit":10,"value":"1500"`},
		"a missing revision":              {`"date":"2026-11-09"},"revision":1`, `"date":"2026-11-09"},"revision":2`},
		"a key with nothing recorded":     {`"date":"2026-11-09"},"revision":1`, `"date":"2026-11-08"},"revision":1`},
		"a feed named as earlier":         {`"source":"feed_same_key"`, `"source":"approved_earlier_date"`},
		"an earlier value named as feed":  {`"source":"approved_earlier_date"`, `"source":"feed_same_key"`},
		"a reference where none was":      {`"source":"none","bps":200`, `"source":"feed_same_key","key":{"source":"bank","series":"deal","base":"USD","quote":"KRW","date":"2026-11-10"},"revision":1,"unit":1,"value":"1350","bps":200`},
		"a look-back that finds one":      {`"source":"none","bps":200,"lookback_days":3`, `"source":"none","bps":200,"lookback_days":31`},
		"a look-back that finds none":     {`"value":"1500","bps":200,"lookback_days":3`, `"value":"1500","bps":200,"lookback_days":0`},
		"a bound the value exceeds":       {`"value":"1350","bps":200`, `"value":"1350","bps":1`},
	} {
		changed := append([]string{}, lines...)
		hit := false
		for index := range changed {
			before, after, found := strings.Cut(changed[index], `"compared":`)
			if found && strings.Contains(after, change[0]) {
				changed[index] = before + `"compared":` + strings.Replace(after, change[0], change[1], 1)
				hit = true
				break
			}
		}
		if !hit {
			t.Fatalf("%s: no comparison holds %s", name, change[0])
		}
		if _, err := restored(t, testLimits(), changed); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: %v", name, err)
		}
	}
	fed := append([]string{}, lines...)
	for index := range fed {
		if strings.Contains(fed[index], `"origin":"feed"`) {
			fed[index] = strings.Replace(fed[index], `"kind":"observation",`, `"kind":"observation","compared":{"source":"none","bps":200,"lookback_days":3},`, 1)
			break
		}
	}
	if _, err := restored(t, testLimits(), fed); !errors.Is(err, ErrJournal) {
		t.Errorf("a feed value with a comparison: %v", err)
	}
	older := []string{}
	for _, line := range lines {
		if before, rest, found := strings.Cut(line, `,"compared":{`); found {
			depth, end := 1, 0
			for end = 0; depth > 0; end++ {
				switch rest[end] {
				case '{':
					depth++
				case '}':
					depth--
				}
			}
			line = before + rest[end:]
		}
		older = append(older, line)
	}
	if strings.Join(older, "") == strings.Join(lines, "") {
		t.Fatal("no comparison was removed")
	}
	if replayed, err := restored(t, testLimits(), older); err != nil {
		t.Fatalf("a journal from before comparisons were recorded: %v", err)
	} else if revisions, _ := replayed.Observation("ws", day); revisions[1].RecordedAgainst != nil || revisions[1].ApprovedAgainst != nil {
		t.Errorf("a comparison appeared: %+v", revisions[1])
	}
}

func TestFXListsPageInKeyOrderWithinTheirWorkspace(t *testing.T) {
	r, _ := open(t)
	for _, date := range []string{"2026-11-12", "2026-11-10", "2026-11-11"} {
		feed(t, r, key("USD", "KRW", date), 1, 1, "1350")
	}
	feed(t, r, key("EUR", "KRW", "2026-11-12"), 1, 1, "1500")
	feed(t, r, key("EUR", "KRW", "2026-11-12"), 2, 1, "1501")
	if _, err := r.RecordObservation("other", ObservationInput{Key: key("GBP", "KRW", "2026-11-10"), Revision: 1, Unit: 1, Value: "1700", Origin: OriginFeed, Recorder: "loader"}); err != nil {
		t.Fatal(err)
	}
	page := func(after string) string {
		listed, err := r.Observations("ws", after, 3)
		if err != nil {
			t.Fatal(err)
		}
		parts := []string{}
		for _, item := range listed {
			if item.Cursor != item.Key.Cursor() {
				t.Errorf("cursor %s of %v", item.Cursor, item.Key)
			}
			parts = append(parts, fmt.Sprintf("%s %s %d %d %s", item.Key.Base, item.Key.Date, item.Revisions, item.Latest.Revision, item.Latest.Value))
		}
		return strings.Join(parts, ",")
	}
	if got := page(""); got != "EUR 2026-11-12 2 2 1501,USD 2026-11-10 1 1 1350,USD 2026-11-11 1 1 1350" {
		t.Errorf("the first page: %s", got)
	}
	if got := page("bank/deal/USD/KRW/2026-11-11"); got != "USD 2026-11-12 1 1 1350" {
		t.Errorf("the next page: %s", got)
	}
	if got := page("bank/deal/USD/KRW/2026-11-12"); got != "" {
		t.Errorf("after the last key: %s", got)
	}
	if got := page("bank/deal/EUR/KRW/2026-11-01"); got != "EUR 2026-11-12 2 2 1501,USD 2026-11-10 1 1 1350,USD 2026-11-11 1 1 1350" {
		t.Errorf("after a key that holds nothing: %s", got)
	}
	for _, after := range []string{"bank/deal/USD/KRW", "bank/deal/USD/KRW/2026-11-12/x", "bank/deal/USD/USD/2026-11-12", "bank/deal/usd/KRW/2026-11-12", "bank//USD/KRW/2026-11-12"} {
		if _, err := r.Observations("ws", after, 3); kind(err) != "invalid" {
			t.Errorf("cursor %q: %v", after, err)
		}
		if _, err := r.Fetches("ws", after, 3); kind(err) != "invalid" {
			t.Errorf("fetch cursor %q: %v", after, err)
		}
	}
	for _, limit := range []int{0, 4} {
		if _, err := r.Observations("ws", "", limit); kind(err) != "invalid" {
			t.Errorf("limit %d: %v", limit, err)
		}
		if _, err := r.Fetches("ws", "", limit); kind(err) != "invalid" {
			t.Errorf("fetch limit %d: %v", limit, err)
		}
		if _, err := r.Policies("ws", "", limit); kind(err) != "invalid" {
			t.Errorf("policy limit %d: %v", limit, err)
		}
	}
	for _, list := range []func(string) (int, error){
		func(ws string) (int, error) { got, err := r.Observations(ws, "", 3); return len(got), err },
		func(ws string) (int, error) { got, err := r.Fetches(ws, "", 3); return len(got), err },
		func(ws string) (int, error) { got, err := r.Policies(ws, "", 3); return len(got), err },
	} {
		if n, err := list("nobody"); n != 0 || err != nil {
			t.Errorf("a workspace with nothing: %d %v", n, err)
		}
		if _, err := list("a/b"); kind(err) != "invalid" {
			t.Errorf("an invalid workspace: %v", err)
		}
	}
	if got, _ := r.Observations("other", "", 3); len(got) != 1 || got[0].Key.Base != "GBP" {
		t.Errorf("the other workspace: %+v", got)
	}

	recordAttempt(t, r, key("USD", "KRW", "2026-11-12"), 1, OutcomeFailed, FailureTimeout, 0, "")
	recordAttempt(t, r, key("USD", "KRW", "2026-11-12"), 2, OutcomeFetched, "", 1, "1350")
	recordAttempt(t, r, key("EUR", "KRW", "2026-11-13"), 1, OutcomeNotPublished, "", 0, "")
	fetched, err := r.Fetches("ws", "", 3)
	if err != nil || len(fetched) != 2 || fetched[0].Key.Base != "EUR" || fetched[0].Attempts != 1 || fetched[0].Latest.Outcome != OutcomeNotPublished ||
		fetched[1].Attempts != 2 || fetched[1].Latest.Attempt != 2 || fetched[1].Latest.Outcome != OutcomeFetched || fetched[1].Cursor != "bank/deal/USD/KRW/2026-11-12" {
		t.Fatalf("fetches: %+v %v", fetched, err)
	}
	if next, _ := r.Fetches("ws", fetched[0].Cursor, 3); len(next) != 1 || next[0].Key.Base != "USD" {
		t.Errorf("the next fetch page: %+v", next)
	}
	if other, _ := r.Fetches("other", "", 3); len(other) != 0 {
		t.Errorf("another workspace's fetches: %+v", other)
	}

	for _, id := range []string{"pc", "pa", "pd", "pb"} {
		policyVersion(t, r, id, attrs(LevelContract, id, "USD", "KRW"), dated(1, "2026-01-01", ConstructionDirect))
	}
	policyVersion(t, r, "pa", attrs(LevelContract, "pa", "USD", "KRW"), dated(2, "2026-02-01", ConstructionDirect))
	policies, err := r.Policies("ws", "", 3)
	if err != nil || len(policies) != 3 || policies[0].ID != "pa" || policies[0].Versions != 2 || policies[0].Latest.Version != 2 || policies[0].Attributes.Key != "pa" ||
		policies[1].ID != "pb" || policies[2].ID != "pc" || policies[2].Versions != 1 {
		t.Fatalf("policies: %+v %v", policies, err)
	}
	if next, _ := r.Policies("ws", "pc", 3); len(next) != 1 || next[0].ID != "pd" {
		t.Errorf("the next policy page: %+v", next)
	}
	if _, err := r.Policies("ws", "a/b", 3); kind(err) != "invalid" {
		t.Errorf("an invalid policy cursor: %v", err)
	}
	if other, _ := r.Policies("other", "", 3); len(other) != 0 {
		t.Errorf("another workspace's policies: %+v", other)
	}
}
