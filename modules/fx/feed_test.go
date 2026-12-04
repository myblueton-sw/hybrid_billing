package fx

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func feedSetup(t *testing.T) (*Registry, *tape, *testClock) {
	t.Helper()
	clock := &testClock{now: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)}
	r, recorded := recording(t, testLimits(), clock.read)
	if err := r.SetQuanta(map[string]string{"KRW": "1", "USD": "1", "JPY": "1", "EUR": "1"}); err != nil {
		t.Fatal(err)
	}
	for _, ws := range []string{"ws", "other"} {
		if _, err := r.RecordCalendarRevision(ws, "kr", CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Holidays: []string{"2026-11-16"},
			Evidence: "gazette", Author: "clerk"}); err != nil {
			t.Fatal(err)
		}
	}
	return r, recorded, clock
}

func dueText(t *testing.T, r *Registry, ws string, lookback int, backoff time.Duration) string {
	t.Helper()
	keys, err := r.Due(ws, lookback, backoff)
	if err != nil {
		t.Fatal(err)
	}
	parts := []string{}
	for _, k := range keys {
		parts = append(parts, k.Base+k.Quote+" "+k.Date)
	}
	return strings.Join(parts, ",")
}

func TestAFeedPlanIsValidatedJournaledAndReplayed(t *testing.T) {
	r, recorded, _ := feedSetup(t)
	good := FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"USD/KRW", "JPY/KRW"}}
	many := []string{}
	for _, a := range "ABCDEFGHIJ" {
		for _, b := range "ABCDEFGHIJK" {
			many = append(many, fmt.Sprintf("X%c%c/KRW", a, b))
		}
	}
	for name, c := range map[string]struct {
		ws   string
		plan FeedPlan
		want string
	}{
		"no pairs":          {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr"}, "invalid"},
		"too many pairs":    {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: many[:MaxFeedPairs+1]}, "invalid"},
		"a repeated pair":   {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"USD/KRW", "USD/KRW"}}, "invalid"},
		"a pair to itself":  {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"KRW/KRW"}}, "invalid"},
		"no slash":          {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"USDKRW"}}, "invalid"},
		"a lower-case code": {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"usd/KRW"}}, "invalid"},
		"no source":         {"ws", FeedPlan{Series: "close", Calendar: "kr", Pairs: []string{"USD/KRW"}}, "invalid"},
		"no series":         {"ws", FeedPlan{Source: "fxsim", Calendar: "kr", Pairs: []string{"USD/KRW"}}, "invalid"},
		"no calendar":       {"ws", FeedPlan{Source: "fxsim", Series: "close", Pairs: []string{"USD/KRW"}}, "invalid"},
		"a bad workspace":   {"a/b", good, "invalid"},
		"a missing one":     {"ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "jp", Pairs: []string{"USD/KRW"}}, "not_found"},
		"an empty space":    {"nobody", good, "not_found"},
		"the most pairs":    {"other", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: many[:MaxFeedPairs]}, "ok"},
	} {
		if _, err := r.SetFeedPlan(c.ws, c.plan); kind(err) != c.want {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.Plan("ws"); kind(err) != "not_found" {
		t.Fatalf("no plan yet: %v", err)
	}
	before := len(recorded.lines(t))
	set, err := r.SetFeedPlan("ws", good)
	if err != nil || len(recorded.lines(t)) != before+1 {
		t.Fatalf("the plan: %v", err)
	}
	set.Pairs[0] = "EUR/KRW"
	good.Pairs[1] = "EUR/KRW"
	if got, _ := r.Plan("ws"); strings.Join(got.Pairs, ",") != "USD/KRW,JPY/KRW" {
		t.Fatalf("the stored plan shares a caller's list: %+v", got)
	}
	good.Pairs[1] = "JPY/KRW"
	if _, err := r.SetFeedPlan("ws", good); err != nil || len(recorded.lines(t)) != before+1 {
		t.Fatalf("an identical plan wrote again: %v", err)
	}
	for _, c := range []struct {
		name    string
		changed FeedPlan
	}{
		{"source", FeedPlan{Source: "bank", Series: "close", Calendar: "kr", Pairs: good.Pairs}},
		{"series", FeedPlan{Source: "bank", Series: "deal", Calendar: "kr", Pairs: good.Pairs}},
		{"pairs", FeedPlan{Source: "bank", Series: "deal", Calendar: "kr", Pairs: []string{"JPY/KRW", "USD/KRW"}}},
		{"calendar", FeedPlan{Source: "bank", Series: "deal", Calendar: "kr2", Pairs: []string{"JPY/KRW", "USD/KRW"}}},
	} {
		name, changed := c.name, c.changed
		if name == "calendar" {
			if _, err := r.RecordCalendarRevision("ws", "kr2", CalendarInput{Revision: 1, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Evidence: "gazette", Author: "clerk"}); err != nil {
				t.Fatal(err)
			}
		}
		count := len(recorded.lines(t))
		if _, err := r.SetFeedPlan("ws", changed); err != nil || len(recorded.lines(t)) == count {
			t.Errorf("a changed %s: %v", name, err)
		}
	}
	if got := r.Planned(); strings.Join(got, ",") != "other,ws" {
		t.Errorf("planned workspaces: %v", got)
	}
	again, err := restored(t, testLimits(), recorded.lines(t))
	if err != nil || !sameState(r, again) {
		t.Fatalf("replay: %v", err)
	}
	if got, _ := again.Plan("ws"); got.Calendar != "kr2" || got.Source != "bank" || got.Series != "deal" || strings.Join(got.Pairs, ",") != "JPY/KRW,USD/KRW" {
		t.Errorf("the replayed plan: %+v", got)
	}
	lines := recorded.lines(t)
	for index, line := range lines {
		if strings.Contains(line, `"kind":"feed_plan"`) {
			changed := append([]string{}, lines...)
			changed[index] = strings.Replace(line, `,"plan":{`, `,"other":{`, 1)
			if _, err := restored(t, testLimits(), changed); kind(err) == "ok" {
				t.Error("a plan record without its plan replayed")
			}
			break
		}
	}
}

func TestFeedDueKeysFollowTheCalendarAttemptsAndBackoff(t *testing.T) {
	r, _, clock := feedSetup(t)
	if _, err := r.Due("ws", 7, time.Hour); kind(err) != "not_found" {
		t.Fatalf("no plan: %v", err)
	}
	if _, err := r.SetFeedPlan("ws", FeedPlan{Source: "fxsim", Series: "close", Calendar: "kr", Pairs: []string{"USD/KRW", "JPY/KRW"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SetFeedPlan("other", FeedPlan{Source: "other", Series: "close", Calendar: "kr", Pairs: []string{"EUR/KRW"}}); err != nil {
		t.Fatal(err)
	}
	if got := dueText(t, r, "ws", 7, time.Hour); got != "" {
		t.Fatalf("an unapproved calendar: %s", got)
	}
	for _, ws := range []string{"ws", "other"} {
		if _, err := r.RecordCalendarApproval(ws, "kr", 1, []string{"boss"}, "ok"); err != nil {
			t.Fatal(err)
		}
	}
	all := "USDKRW 2026-11-12,JPYKRW 2026-11-12,USDKRW 2026-11-13,JPYKRW 2026-11-13,USDKRW 2026-11-17,JPYKRW 2026-11-17,USDKRW 2026-11-18,JPYKRW 2026-11-18"
	if got := dueText(t, r, "ws", 6, time.Hour); got != all {
		t.Fatalf("due: %s", got)
	}
	if got := dueText(t, r, "other", 0, time.Hour); got != "EURKRW 2026-11-18" {
		t.Errorf("the other workspace: %s", got)
	}
	if err := r.SetOffset(840); err != nil {
		t.Fatal(err)
	}
	if got, today := dueText(t, r, "ws", 0, time.Hour), r.Today(); got != "USDKRW 2026-11-19,JPYKRW 2026-11-19" || today != "2026-11-19" {
		t.Errorf("an offset past midnight: %s %s", got, today)
	}
	if err := r.SetOffset(0); err != nil {
		t.Fatal(err)
	}
	usd := Key{Source: "fxsim", Series: "close", Base: "USD", Quote: "KRW", Date: "2026-11-18"}
	jpy := Key{Source: "fxsim", Series: "close", Base: "JPY", Quote: "KRW", Date: "2026-11-18"}
	attempt := func(k Key, n int, outcome, failure string, unit int, value string) {
		t.Helper()
		if _, err := r.RecordFetchOutcome("ws", FetchOutcome{Key: k, Attempt: n, Outcome: outcome, Failure: failure, Unit: unit, Value: value, Provider: "fxsim", Actor: "fx-fetch"}); err != nil {
			t.Fatal(err)
		}
	}
	attempt(usd, 1, OutcomeFetched, "", 1, "1350")
	attempt(jpy, 1, OutcomeFailed, FailureTimeout, 0, "")
	if got := dueText(t, r, "ws", 0, time.Hour); got != "" {
		t.Errorf("a fetched key and one within its backoff: %s", got)
	}
	clock.set(clock.read().Add(59 * time.Minute))
	if got := dueText(t, r, "ws", 0, time.Hour); got != "" {
		t.Errorf("a minute before the backoff ends: %s", got)
	}
	clock.set(clock.read().Add(time.Minute))
	if got := dueText(t, r, "ws", 0, time.Hour); got != "JPYKRW 2026-11-18" {
		t.Errorf("after the backoff: %s", got)
	}
	attempt(jpy, 2, OutcomeNotPublished, "", 0, "")
	for n := 3; n <= testLimits().Attempts; n++ {
		clock.set(clock.read().Add(time.Hour))
		if got := dueText(t, r, "ws", 0, time.Hour); got != "JPYKRW 2026-11-18" {
			t.Errorf("attempt %d: %s", n, got)
		}
		attempt(jpy, n, OutcomeFailed, FailureUnavailable, 0, "")
	}
	clock.set(clock.read().Add(time.Hour))
	if got := dueText(t, r, "ws", 0, time.Hour); got != "" {
		t.Errorf("no attempts left: %s", got)
	}
	attempt(Key{Source: "fxsim", Series: "close", Base: "USD", Quote: "KRW", Date: "2026-11-17"}, 1, OutcomeFailed, FailureTimeout, 0, "")
	attempt(Key{Source: "fxsim", Series: "close", Base: "USD", Quote: "KRW", Date: "2026-11-17"}, 2, OutcomeFetched, "", 1, "1351")
	if got := dueText(t, r, "ws", 1, 0); got != "JPYKRW 2026-11-17" {
		t.Errorf("a key fetched after a failure: %s", got)
	}
	for _, c := range []struct {
		lookback int
		backoff  time.Duration
	}{{-1, 0}, {32, 0}, {0, -time.Second}} {
		if _, err := r.Due("ws", c.lookback, c.backoff); kind(err) != "invalid" {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if _, err := r.Due("a/b", 0, 0); kind(err) != "invalid" {
		t.Errorf("a bad workspace: %v", err)
	}
	if got := dueText(t, r, "ws", 31, 0); !strings.HasPrefix(got, "USDKRW 2026-10-19,JPYKRW 2026-10-19,USDKRW 2026-10-20") {
		t.Errorf("the longest look-back: %s", got)
	}
	if _, err := r.RecordCalendarRevision("ws", "kr", CalendarInput{Revision: 2, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Evidence: "gazette", Author: "clerk"}); err != nil {
		t.Fatal(err)
	}
	if got := dueText(t, r, "ws", 6, 0); got != "" {
		t.Errorf("an unapproved top revision: %s", got)
	}
}
