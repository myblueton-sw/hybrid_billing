package fx

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

const secretText = "provider-secret-text 10.1.2.3 token=abc"

type stubProvider struct {
	mu       sync.Mutex
	response FetchResponse
	err      error
	panics   bool
	calls    int
}

func (p *stubProvider) Fetch(ctx context.Context, request FetchRequest) (FetchResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	if p.panics {
		panic(secretText)
	}
	return p.response, p.err
}

func request(base, quote, date string) FetchRequest {
	return FetchRequest{Source: "bank", Series: "deal", Base: base, Quote: quote, Date: date}
}

func answer(base, quote, date string, unit int, value string) FetchResponse {
	return FetchResponse{Source: "bank", Series: "deal", Base: base, Quote: quote, Date: date, Published: true, Unit: unit, Value: value}
}

func recordAttempt(t testing.TB, r *Registry, k Key, number int, outcome, failure string, unit int, value string) FetchAttemptView {
	t.Helper()
	view, err := r.RecordFetchOutcome("ws", FetchOutcome{Key: k, Attempt: number, Outcome: outcome, Failure: failure, Unit: unit, Value: value, Provider: "fxsim", Actor: "fx-fetch"})
	if err != nil {
		t.Fatalf("attempt %v %d: %v", k, number, err)
	}
	return view
}

func TestFailureKindReturnsOnlyAFixedKind(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{context.DeadlineExceeded, FailureTimeout},
		{fmt.Errorf("%s: %w", secretText, context.DeadlineExceeded), FailureTimeout},
		{ErrUnavailable, FailureUnavailable},
		{fmt.Errorf("%s: %w", secretText, ErrUnavailable), FailureUnavailable},
		{fmt.Errorf("%s: %w", secretText, ErrRefused), FailureRefused},
		{context.Canceled, FailureMalformed},
		{errors.New(secretText), FailureMalformed},
		{fmt.Errorf("%w %w", ErrRefused, ErrUnavailable), FailureUnavailable},
	}
	for _, c := range cases {
		if got := FailureKind(c.err); got != c.want {
			t.Errorf("%v: %q", c.err, got)
		}
	}
}

func TestFetchJudgesEveryAnswer(t *testing.T) {
	asked := request("USD", "KRW", "2026-11-10")
	good := answer("USD", "KRW", "2026-11-10", 1, "1350.5")
	change := func(edit func(*FetchResponse)) FetchResponse {
		made := good
		edit(&made)
		return made
	}
	cases := []struct {
		name     string
		request  FetchRequest
		response FetchResponse
		err      error
		want     string
	}{
		{"a published value", asked, good, nil, "fetched  1 1350.5"},
		{"a value per hundred", request("JPY", "KRW", "2026-11-10"), answer("JPY", "KRW", "2026-11-10", 100, "905.25"), nil, "fetched  100 905.25"},
		{"not published", asked, FetchResponse{Source: "bank", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-11-10"}, nil, "not_published  0 "},
		{"a timeout", asked, good, fmt.Errorf("%s: %w", secretText, context.DeadlineExceeded), "failed timeout 0 "},
		{"unavailable", asked, good, ErrUnavailable, "failed unavailable 0 "},
		{"refused", asked, good, ErrRefused, "failed refused 0 "},
		{"another error", asked, good, errors.New(secretText), "failed malformed 0 "},
		{"a request source that is not an identifier", FetchRequest{Source: "bank feed", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-11-10"}, good, nil, "failed malformed 0 "},
		{"a request series that is too long", FetchRequest{Source: "bank", Series: strings.Repeat("s", 129), Base: "USD", Quote: "KRW", Date: "2026-11-10"}, good, nil, "failed malformed 0 "},
		{"a request for one currency", request("USD", "USD", "2026-11-10"), good, nil, "failed malformed 0 "},
		{"a request date that is not a date", request("USD", "KRW", "2026-02-30"), good, nil, "failed malformed 0 "},
		{"an answer source that is not an identifier", asked, change(func(a *FetchResponse) { a.Source = secretText }), nil, "failed malformed 0 "},
		{"an answer series that is empty", asked, change(func(a *FetchResponse) { a.Series = "" }), nil, "failed malformed 0 "},
		{"an answer series at 129 bytes", asked, change(func(a *FetchResponse) { a.Series = strings.Repeat("s", 129) }), nil, "failed malformed 0 "},
		{"an answer currency that is not a code", asked, change(func(a *FetchResponse) { a.Quote = "krw" }), nil, "failed malformed 0 "},
		{"an answer date that is not a date", asked, change(func(a *FetchResponse) { a.Date = "10.11.2026" }), nil, "failed malformed 0 "},
		{"an unpublished answer with a value", asked, change(func(a *FetchResponse) { a.Published = false }), nil, "failed malformed 0 "},
		{"an unpublished answer with a unit", asked, FetchResponse{Source: "bank", Series: "deal", Base: "USD", Quote: "KRW", Date: "2026-11-10", Unit: 1}, nil, "failed malformed 0 "},
		{"another source", asked, change(func(a *FetchResponse) { a.Source = "other" }), nil, "failed invalid_value 0 "},
		{"another series", asked, change(func(a *FetchResponse) { a.Series = "other" }), nil, "failed invalid_value 0 "},
		{"the pair reversed", asked, change(func(a *FetchResponse) { a.Base, a.Quote = "KRW", "USD" }), nil, "failed invalid_value 0 "},
		{"another pair", asked, change(func(a *FetchResponse) { a.Base = "EUR" }), nil, "failed invalid_value 0 "},
		{"another date", asked, change(func(a *FetchResponse) { a.Date = "2026-11-09" }), nil, "failed invalid_value 0 "},
		{"zero", asked, change(func(a *FetchResponse) { a.Value = "0" }), nil, "failed invalid_value 0 "},
		{"negative", asked, change(func(a *FetchResponse) { a.Value = "-1350" }), nil, "failed invalid_value 0 "},
		{"empty", asked, change(func(a *FetchResponse) { a.Value = "" }), nil, "failed invalid_value 0 "},
		{"not canonical", asked, change(func(a *FetchResponse) { a.Value = "1350.50" }), nil, "failed invalid_value 0 "},
		{"text", asked, change(func(a *FetchResponse) { a.Value = secretText }), nil, "failed invalid_value 0 "},
		{"an exponent", asked, change(func(a *FetchResponse) { a.Value = "1.35e3" }), nil, "failed invalid_value 0 "},
		{"beyond the profile", asked, change(func(a *FetchResponse) { a.Value = "0.000000001" }), nil, "failed invalid_value 0 "},
		{"65 bytes", asked, change(func(a *FetchResponse) { a.Value = "1." + strings.Repeat("0", 62) + "1" }), nil, "failed invalid_value 0 "},
		{"unit 0", asked, change(func(a *FetchResponse) { a.Unit = 0 }), nil, "failed invalid_value 0 "},
		{"unit 2", asked, change(func(a *FetchResponse) { a.Unit = 2 }), nil, "failed invalid_value 0 "},
		{"unit 100000", asked, change(func(a *FetchResponse) { a.Unit = 100000 }), nil, "failed invalid_value 0 "},
		{"tie: malformed before another pair", asked, change(func(a *FetchResponse) { a.Base, a.Source = "EUR", "a b" }), nil, "failed malformed 0 "},
		{"tie: another pair before an unpublished answer", asked, FetchResponse{Source: "bank", Series: "deal", Base: "KRW", Quote: "USD", Date: "2026-11-10"}, nil, "failed invalid_value 0 "},
		{"tie: an error before the answer", asked, change(func(a *FetchResponse) { a.Value = "0" }), ErrRefused, "failed refused 0 "},
	}
	r, _ := open(t)
	for _, c := range cases {
		provider := &stubProvider{response: c.response, err: c.err}
		out := r.Fetch(context.Background(), provider, c.request)
		if got := fmt.Sprintf("%s %s %d %s", out.Outcome, out.Failure, out.Unit, out.Value); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
		if out.Key != requestKey(c.request) || out.Attempt != 0 || out.Provider != "" || out.Actor != "" {
			t.Errorf("%s: %+v", c.name, out)
		}
		if strings.Contains(fmt.Sprintf("%+v", out), "secret") {
			t.Errorf("%s: the provider's text reached the outcome", c.name)
		}
		malformedRequest := !validKey(requestKey(c.request))
		if malformedRequest != (provider.calls == 0) {
			t.Errorf("%s: %d calls", c.name, provider.calls)
		}
	}
	for _, failing := range []struct {
		name     string
		ctx      context.Context
		provider Provider
	}{{"no context", nil, &stubProvider{response: good}}, {"no provider", context.Background(), nil}, {"a panic", context.Background(), &stubProvider{panics: true}}} {
		out := r.Fetch(failing.ctx, failing.provider, asked)
		if out.Outcome != OutcomeFailed || out.Failure != FailureMalformed || strings.Contains(fmt.Sprintf("%+v", out), "secret") {
			t.Errorf("%s: %+v", failing.name, out)
		}
	}
}

func TestRecordFetchOutcomeRefusals(t *testing.T) {
	k := key("USD", "KRW", "2026-11-10")
	good := FetchOutcome{Key: k, Attempt: 1, Outcome: OutcomeFailed, Failure: FailureTimeout, Provider: "fxsim", Actor: "fx-fetch"}
	edit := func(change func(*FetchOutcome)) FetchOutcome {
		made := good
		change(&made)
		return made
	}
	invalid := map[string]FetchOutcome{
		"a key":                      edit(func(o *FetchOutcome) { o.Key.Base = "usd" }),
		"one currency":               edit(func(o *FetchOutcome) { o.Key.Quote = "USD" }),
		"attempt 0":                  edit(func(o *FetchOutcome) { o.Attempt = 0 }),
		"attempt 21":                 edit(func(o *FetchOutcome) { o.Attempt = 21 }),
		"an outcome":                 edit(func(o *FetchOutcome) { o.Outcome = "lost" }),
		"a failure kind":             edit(func(o *FetchOutcome) { o.Failure = secretText }),
		"a failure without a kind":   edit(func(o *FetchOutcome) { o.Failure = "" }),
		"a failure with a value":     edit(func(o *FetchOutcome) { o.Value = "1" }),
		"a failure with a unit":      edit(func(o *FetchOutcome) { o.Unit = 1 }),
		"not published with a kind":  edit(func(o *FetchOutcome) { o.Outcome = OutcomeNotPublished }),
		"not published with a value": edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Value = OutcomeNotPublished, "", "1" }),
		"not published with a unit":  edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Unit = OutcomeNotPublished, "", 1 }),
		"fetched with a kind":        edit(func(o *FetchOutcome) { o.Outcome, o.Unit, o.Value = OutcomeFetched, 1, "1" }),
		"fetched zero":               edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Unit, o.Value = OutcomeFetched, "", 1, "0" }),
		"fetched negative":           edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Unit, o.Value = OutcomeFetched, "", 1, "-1" }),
		"fetched without a unit":     edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Value = OutcomeFetched, "", "1" }),
		"fetched with unit 3":        edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Unit, o.Value = OutcomeFetched, "", 3, "1" }),
		"fetched text":               edit(func(o *FetchOutcome) { o.Outcome, o.Failure, o.Unit, o.Value = OutcomeFetched, "", 1, "x" }),
		"fetched beyond 64 bytes": edit(func(o *FetchOutcome) {
			o.Outcome, o.Failure, o.Unit, o.Value = OutcomeFetched, "", 1, "1."+strings.Repeat("0", 63)
		}),
		"a provider":                   edit(func(o *FetchOutcome) { o.Provider = "" }),
		"an actor":                     edit(func(o *FetchOutcome) { o.Actor = "a b" }),
		"an actor at 129 bytes":        edit(func(o *FetchOutcome) { o.Actor = strings.Repeat("a", 129) }),
		"tie: form before the lookup":  edit(func(o *FetchOutcome) { o.Attempt, o.Actor = 3, "" }),
		"tie: form before the outcome": edit(func(o *FetchOutcome) { o.Attempt, o.Outcome = 2, "" }),
	}
	r, _ := open(t)
	for name, in := range invalid {
		if _, err := r.RecordFetchOutcome("ws", in); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordFetchOutcome("w s", good); kind(err) != "invalid" {
		t.Errorf("a workspace: %v", err)
	}
	if _, err := r.RecordFetchOutcome("ws", edit(func(o *FetchOutcome) { o.Attempt = 2 })); kind(err) != "not_found" {
		t.Errorf("a second attempt first: %v", err)
	}
	first, err := r.RecordFetchOutcome("ws", good)
	if err != nil || first.Attempt != 1 || first.Revision != 0 || !first.RecordedAt.Equal(setup) || first.Failure != FailureTimeout {
		t.Fatalf("first: %v %+v", err, first)
	}
	if again, err := r.RecordFetchOutcome("ws", good); err != nil || again != first {
		t.Fatalf("an identical repeat: %v %+v", err, again)
	}
	for name, in := range map[string]FetchOutcome{
		"another kind":     edit(func(o *FetchOutcome) { o.Failure = FailureRefused }),
		"another outcome":  edit(func(o *FetchOutcome) { o.Outcome, o.Failure = OutcomeNotPublished, "" }),
		"another provider": edit(func(o *FetchOutcome) { o.Provider = "other" }),
		"another actor":    edit(func(o *FetchOutcome) { o.Actor = "other" }),
	} {
		if _, err := r.RecordFetchOutcome("ws", in); kind(err) != "conflict" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.RecordFetchOutcome("ws", edit(func(o *FetchOutcome) { o.Attempt = 3 })); kind(err) != "rejected" {
		t.Errorf("a gap: %v", err)
	}
	if _, err := r.RecordFetchOutcome("ws", edit(func(o *FetchOutcome) { o.Attempt, o.Failure = 1, FailureRefused })); kind(err) != "conflict" {
		t.Errorf("tie: a conflict before a gap: %v", err)
	}
	for number := 2; number <= 5; number++ {
		recordAttempt(t, r, k, number, OutcomeFailed, FailureUnavailable, 0, "")
	}
	if _, err := r.RecordFetchOutcome("ws", edit(func(o *FetchOutcome) { o.Attempt = 6 })); kind(err) != "limit" {
		t.Errorf("beyond the attempts: %v", err)
	}
	if _, err := r.RecordFetchOutcome("ws", edit(func(o *FetchOutcome) { o.Attempt = 7 })); kind(err) != "rejected" {
		t.Errorf("tie: a gap before the limit: %v", err)
	}
	if _, err := r.Observation("ws", k); kind(err) != "not_found" {
		t.Errorf("a failure became an observation: %v", err)
	}
	views, err := r.Attempts("ws", k)
	if err != nil || len(views) != 5 || views[0] != first || views[4].Failure != FailureUnavailable || views[4].Attempt != 5 {
		t.Fatalf("attempts: %v %+v", err, views)
	}
	views[0].Failure = "changed"
	if again, _ := r.Attempts("ws", k); again[0].Failure != FailureTimeout {
		t.Fatal("a read shares memory")
	}
	for _, workspace := range []string{"other", "ws"} {
		k2 := k
		if workspace == "ws" {
			k2.Date = "2026-11-11"
		}
		if _, err := r.Attempts(workspace, k2); kind(err) != "not_found" {
			t.Errorf("%s: %v", workspace, err)
		}
	}
	if _, err := r.Attempts("ws", Key{}); kind(err) != "invalid" {
		t.Errorf("an invalid key: %v", err)
	}
	if _, err := r.Attempts("", k); kind(err) != "invalid" {
		t.Errorf("an invalid workspace: %v", err)
	}
	if _, err := r.RecordFetchOutcome("other", edit(func(o *FetchOutcome) { o.Attempt = 2 })); kind(err) != "not_found" {
		t.Errorf("another workspace's attempts: %v", err)
	}
}

func TestFetchKeysAndRevisionsAreBounded(t *testing.T) {
	limits := testLimits()
	limits.Keys, limits.Revisions, limits.Attempts = 2, 2, 20
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return setup })
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := key("USD", "KRW", "2026-11-10"), key("EUR", "KRW", "2026-11-10"), key("JPY", "KRW", "2026-11-10")
	recordAttempt(t, r, a, 1, OutcomeFailed, FailureRefused, 0, "")
	recordAttempt(t, r, b, 1, OutcomeNotPublished, "", 0, "")
	if _, err := r.RecordFetchOutcome("ws", FetchOutcome{Key: c, Attempt: 1, Outcome: OutcomeFailed, Failure: FailureRefused, Provider: "fxsim", Actor: "fx-fetch"}); kind(err) != "limit" {
		t.Errorf("a third key of attempts: %v", err)
	}
	recordAttempt(t, r, a, 2, OutcomeFetched, "", 1, "1350")
	recordAttempt(t, r, a, 3, OutcomeFetched, "", 1, "1360")
	if _, err := r.RecordFetchOutcome("ws", FetchOutcome{Key: a, Attempt: 4, Outcome: OutcomeFetched, Unit: 1, Value: "1370", Provider: "fxsim", Actor: "fx-fetch"}); kind(err) != "limit" {
		t.Errorf("a third revision: %v", err)
	}
	if views, _ := r.Attempts("ws", a); len(views) != 3 {
		t.Errorf("a refused attempt was kept: %+v", views)
	}
	if again := recordAttempt(t, r, a, 4, OutcomeFetched, "", 1, "1360"); again.Revision != 0 {
		t.Errorf("an equal value wrote a revision: %+v", again)
	}
	other, _ := NewRegistry(testProfile(t), limits, func() time.Time { return setup })
	feed(t, other, a, 1, 1, "1350")
	feed(t, other, b, 1, 1, "1450")
	if _, err := other.RecordFetchOutcome("ws", FetchOutcome{Key: c, Attempt: 1, Outcome: OutcomeFetched, Unit: 100, Value: "905", Provider: "fxsim", Actor: "fx-fetch"}); kind(err) != "limit" {
		t.Errorf("a third key of observations: %v", err)
	}
	if _, err := other.Attempts("ws", c); kind(err) != "not_found" {
		t.Errorf("a refused value left an attempt: %v", err)
	}
	recordAttempt(t, other, c, 1, OutcomeNotPublished, "", 0, "")
}

func TestARefetchFollowsTheRevisionRule(t *testing.T) {
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(3, ConstructionDirect))
	k := key("USD", "KRW", "2026-11-10")
	n := need("n", "USD", "KRW", "2026-11-10")
	first := recordAttempt(t, r, k, 1, OutcomeFetched, "", 1, "1350")
	revisions, _ := r.Observation("ws", k)
	if first.Revision != 1 || len(revisions) != 1 || revisions[0].State != ObservationRecorded || revisions[0].Origin != OriginFeed || revisions[0].Recorder != "fx-fetch" || revisions[0].Evidence != "" {
		t.Fatalf("a first value: %+v %+v", first, revisions)
	}
	if got := outcome(firstEntry(t, r, "s1", n)); got != `rate 1350 used "" after 0 cal r1` {
		t.Fatalf("the first value: %s", got)
	}
	if same := recordAttempt(t, r, k, 2, OutcomeFetched, "", 1, "1350"); same.Revision != 0 {
		t.Fatalf("an equal value wrote: %+v", same)
	}
	recordAttempt(t, r, k, 3, OutcomeFailed, FailureTimeout, 0, "")
	if got := outcome(firstEntry(t, r, "s2", n)); got != `rate 1350 used "" after 0 cal r1` {
		t.Fatalf("a failed refetch hid a value: %s", got)
	}
	changed := recordAttempt(t, r, k, 4, OutcomeFetched, "", 1, "1360")
	revisions, _ = r.Observation("ws", k)
	if changed.Revision != 2 || len(revisions) != 2 || revisions[1].State != ObservationAwaiting || revisions[1].Value != "1360" {
		t.Fatalf("a changed value: %+v %+v", changed, revisions)
	}
	if got := outcome(firstEntry(t, r, "s3", n)); got != `held awaiting_approval used "" cal r1` {
		t.Fatalf("a changed value before approval: %s", got)
	}
	if again := recordAttempt(t, r, k, 5, OutcomeFetched, "", 1, "1360"); again.Revision != 0 {
		t.Fatalf("a repeated changed value wrote: %+v", again)
	}
	if _, err := r.RecordObservationApproval("ws", k, 2, "fx-fetch", "ok"); kind(err) != "rejected" {
		t.Fatalf("the fetching actor approved: %v", err)
	}
	if _, err := r.RecordObservationApproval("ws", k, 2, "boss", "ok"); err != nil {
		t.Fatal(err)
	}
	if got := outcome(firstEntry(t, r, "s4", n)); got != `rate 1360 used "" after 0 cal r1` {
		t.Fatalf("an approved changed value: %s", got)
	}
	r2, _ := open(t)
	manual(t, r2, k, 1, 1, "1350")
	if same := recordAttempt(t, r2, k, 1, OutcomeFetched, "", 1, "1350"); same.Revision != 0 {
		t.Fatalf("a value equal to a manual one wrote: %+v", same)
	}
	if unit := recordAttempt(t, r2, k, 2, OutcomeFetched, "", 10, "13500"); unit.Revision != 2 {
		t.Fatalf("another unit is another value: %+v", unit)
	}
	if views, _ := r2.Observation("ws", k); views[1].State != ObservationAwaiting || views[1].Unit != 10 {
		t.Fatalf("another unit: %+v", views)
	}
}

func TestFetchOutcomesHoldAndNeverFallBack(t *testing.T) {
	usd := func(date string) Key { return key("USD", "KRW", date) }
	failed := func(r *Registry, k Key) { recordAttempt(t, r, k, 1, OutcomeFailed, FailureUnavailable, 0, "") }
	unpublished := func(r *Registry, k Key) { recordAttempt(t, r, k, 1, OutcomeNotPublished, "", 0, "") }
	business := businessVersion(3, ConstructionDirect)
	hold := dated(1, "2026-01-01", ConstructionDirect)
	recorded := dated(1, "2026-01-01", ConstructionDirect)
	recorded.Rule, recorded.MaxDays = RulePreviousRecorded, 3
	cross := businessVersion(3, ConstructionCross)
	cases := []struct {
		name    string
		version VersionInput
		target  string
		facts   func(*Registry)
		date    string
		want    string
	}{
		{"a business day with only a failure", business, "KRW", func(r *Registry) { failed(r, usd("2026-11-10")) }, "2026-11-10", `held rate_fetch_failed used "" cal r1`},
		{"a failure does not fall back to an earlier business day", business, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-06"), 1, 1, "1340")
			failed(r, usd("2026-11-10"))
		}, "2026-11-10", `held rate_fetch_failed used "" cal r1`},
		{"a failure on the previous business day does not search further", business, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-05"), 1, 1, "1340")
			failed(r, usd("2026-11-06"))
		}, "2026-11-07", `held rate_fetch_failed used "2026-11-06" cal r1`},
		{"not published on a business day", business, "KRW", func(r *Registry) { unpublished(r, usd("2026-11-10")) }, "2026-11-10", `held rate_not_published used "" cal r1`},
		{"no attempt", business, "KRW", func(r *Registry) { feed(t, r, usd("2026-11-06"), 1, 1, "1340") }, "2026-11-10", `held no_rate_recorded used "" cal r1`},
		{"a failure and then a value", business, "KRW", func(r *Registry) {
			failed(r, usd("2026-11-10"))
			recordAttempt(t, r, usd("2026-11-10"), 2, OutcomeFetched, "", 1, "1350")
		}, "2026-11-10", `rate 1350 used "" after 0 cal r1`},
		{"a value and then a failure", business, "KRW", func(r *Registry) {
			recordAttempt(t, r, usd("2026-11-10"), 1, OutcomeFetched, "", 1, "1350")
			recordAttempt(t, r, usd("2026-11-10"), 2, OutcomeFailed, FailureTimeout, 0, "")
		}, "2026-11-10", `rate 1350 used "" after 0 cal r1`},
		{"not published and then a failure", business, "KRW", func(r *Registry) {
			unpublished(r, usd("2026-11-10"))
			recordAttempt(t, r, usd("2026-11-10"), 2, OutcomeFailed, FailureMalformed, 0, "")
		}, "2026-11-10", `held rate_fetch_failed used "" cal r1`},
		{"a failure and then not published", business, "KRW", func(r *Registry) {
			failed(r, usd("2026-11-10"))
			recordAttempt(t, r, usd("2026-11-10"), 2, OutcomeNotPublished, "", 0, "")
		}, "2026-11-10", `held rate_not_published used "" cal r1`},
		{"a voided value and then a failure", business, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-10"), 1, 1, "1350")
			voidApproved(t, r, usd("2026-11-10"), 1)
			failed(r, usd("2026-11-10"))
		}, "2026-11-10", `held rate_fetch_failed used "" cal r1`},
		{"tie: a pending revision before a failure", business, "KRW", func(r *Registry) {
			manual(t, r, usd("2026-11-10"), 1, 1, "1350")
			failed(r, usd("2026-11-10"))
		}, "2026-11-10", `held awaiting_approval used "" cal r1`},
		{"a failure on a holiday is not consulted", business, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-06"), 1, 1, "1340")
			failed(r, usd("2026-11-09"))
		}, "2026-11-09", `rate 1340 used "2026-11-06" after 3 cal r1`},
		{"tie: the local date before a failure", business, "KRW", func(r *Registry) { failed(r, usd("2026-11-13")) }, "2026-11-13", `held date_not_reached used "" cal r1`},
		{"a cross with one leg failed and one not published", cross, "KRW", func(r *Registry) {
			unpublished(r, key("EUR", "USD", "2026-11-10"))
			failed(r, key("KRW", "USD", "2026-11-10"))
		}, "2026-11-10", `held rate_fetch_failed used "" cal r1`},
		{"a cross with one leg not published and one without an attempt", cross, "KRW", func(r *Registry) { unpublished(r, key("KRW", "USD", "2026-11-10")) }, "2026-11-10", `held rate_not_published used "" cal r1`},
		{"a cross with one leg failed and one valued", cross, "KRW", func(r *Registry) {
			feed(t, r, key("EUR", "USD", "2026-11-10"), 1, 1, "1.08")
			failed(r, key("KRW", "USD", "2026-11-10"))
		}, "2026-11-10", `held rate_fetch_failed used "" cal r1`},
		{"the hold rule with a failure", hold, "KRW", func(r *Registry) { failed(r, usd("2026-11-10")) }, "2026-11-10", `held rate_fetch_failed used "" cal r0`},
		{"the hold rule not published", hold, "KRW", func(r *Registry) { unpublished(r, usd("2026-11-10")) }, "2026-11-10", `held rate_not_published used "" cal r0`},
		{"the hold rule without an attempt", hold, "KRW", func(r *Registry) {}, "2026-11-10", `held no_rate_recorded used "" cal r0`},
		{"previous recorded does not fall back over a failure", recorded, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-09"), 1, 1, "1340")
			failed(r, usd("2026-11-10"))
		}, "2026-11-10", `held rate_fetch_failed used "" cal r0`},
		{"previous recorded stops at an earlier failure", recorded, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-08"), 1, 1, "1340")
			failed(r, usd("2026-11-09"))
		}, "2026-11-10", `held rate_fetch_failed used "" cal r0`},
		{"previous recorded passes a day not published", recorded, "KRW", func(r *Registry) {
			feed(t, r, usd("2026-11-09"), 1, 1, "1340")
			unpublished(r, usd("2026-11-10"))
		}, "2026-11-10", `rate 1340 used "2026-11-09" after 1 cal r0`},
		{"previous recorded with only days not published", recorded, "KRW", func(r *Registry) { unpublished(r, usd("2026-11-10")) }, "2026-11-10", `held no_rate_recorded used "" cal r0`},
	}
	for _, c := range cases {
		r, _ := open(t)
		recordCalendar(t, r, "kr", calendarInput(1), "boss")
		source := "USD"
		if c.version.Construction == ConstructionCross {
			source = "EUR"
		}
		policyVersion(t, r, "p", attrs(LevelContract, "con-1", source, c.target), c.version)
		c.facts(r)
		e := firstEntry(t, r, "run", need("n", source, c.target, c.date))
		if got := outcome(e); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
		if e.Kind == EntryHeld && len(e.Observations) != 0 {
			t.Errorf("%s: a held entry lists observations", c.name)
		}
	}
}

func TestFetchOutcomesInMonthlyAverages(t *testing.T) {
	october := func(r *Registry, skip string) {
		for day := 1; day <= 31; day++ {
			date := fmt.Sprintf("2026-10-%02d", day)
			if date != skip {
				feed(t, r, key("USD", "KRW", date), 1, 1, "1300")
			}
		}
	}
	business := businessAverageVersion(MonthSame)
	recordedDays := pricing(VersionInput{Version: 1, Effective: "2024-01-01", Author: "author", Method: MethodMonthlyAverage, RateSource: "bank", Series: "deal",
		Construction: ConstructionDirect, Month: MonthSame, Averaging: Averaging, LeastDays: 1})
	cases := []struct {
		name    string
		version VersionInput
		facts   func(*Registry)
		want    string
	}{
		{"every business day valued", business, func(r *Registry) { october(r, "") }, "rate 1300"},
		{"a business day failed", business, func(r *Registry) {
			october(r, "2026-10-14")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-14"), 1, OutcomeFailed, FailureTimeout, 0, "")
		}, "held rate_fetch_failed"},
		{"a business day not published", business, func(r *Registry) {
			october(r, "2026-10-14")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-14"), 1, OutcomeNotPublished, "", 0, "")
		}, "held rate_not_published"},
		{"a business day without an attempt", business, func(r *Registry) { october(r, "2026-10-14") }, "held not_enough_days"},
		{"a weekend day failed", business, func(r *Registry) {
			october(r, "2026-10-17")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-17"), 1, OutcomeFailed, FailureTimeout, 0, "")
		}, "rate 1300"},
		{"tie: a failure before a day not published", business, func(r *Registry) {
			october(r, "2026-10-14")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-14"), 1, OutcomeNotPublished, "", 0, "")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-30"), 1, OutcomeFailed, FailureTimeout, 0, "")
			voidApproved(t, r, key("USD", "KRW", "2026-10-30"), 1)
		}, "held rate_fetch_failed"},
		{"tie: a later pending revision before an earlier failure", business, func(r *Registry) {
			october(r, "2026-10-14")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-14"), 1, OutcomeFailed, FailureTimeout, 0, "")
			manual(t, r, key("USD", "KRW", "2026-10-30"), 2, 1, "1310")
		}, "held awaiting_approval"},
		{"recorded days with a failed day", recordedDays, func(r *Registry) {
			october(r, "2026-10-14")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-14"), 1, OutcomeFailed, FailureTimeout, 0, "")
		}, "held rate_fetch_failed"},
		{"recorded days with a day not published", recordedDays, func(r *Registry) {
			october(r, "2026-10-14")
			recordAttempt(t, r, key("USD", "KRW", "2026-10-14"), 1, OutcomeNotPublished, "", 0, "")
		}, "rate 1300"},
	}
	for _, c := range cases {
		r, _ := open(t)
		recordCalendar(t, r, "kr", calendarInput(1), "boss")
		policyVersion(t, r, "avg", attrs(LevelContract, "con-1", "USD", "KRW"), c.version)
		c.facts(r)
		e := firstEntry(t, r, "run", need("n", "USD", "KRW", "2026-10-20"))
		got := "held " + e.Reason
		if e.Kind == EntryRate {
			got = "rate " + e.SalesRate
		}
		if got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}

func TestFetchingBesideAPreparation(t *testing.T) {
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	policyVersion(t, r, "usd", attrs(LevelContract, "con-1", "USD", "KRW"), businessVersion(3, ConstructionDirect))
	k := key("USD", "KRW", "2026-11-10")
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		recordAttempt(t, r, k, 1, OutcomeFailed, FailureTimeout, 0, "")
		recordAttempt(t, r, k, 2, OutcomeFetched, "", 1, "1350")
	}()
	reasons := make([]string, 20)
	go func() {
		defer wait.Done()
		for index := range reasons {
			snap, err := ready(r).Prepare("ws", fmt.Sprintf("s%d", index), "preparer", []Need{need("n", "USD", "KRW", "2026-11-10")})
			if err != nil {
				t.Error(err)
				return
			}
			reasons[index] = snap.Entries[0].Kind + " " + snap.Entries[0].Reason
		}
	}()
	wait.Wait()
	for _, got := range reasons {
		if got != "held no_rate_recorded" && got != "held rate_fetch_failed" && got != "rate contract" {
			t.Fatalf("a preparation saw a partial write: %s", got)
		}
	}
}
