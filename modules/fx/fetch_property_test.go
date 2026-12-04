package fx

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"
)

func (m *model) lacking(keys []Key, judgePublished bool) string {
	seen := map[string]bool{}
	for _, k := range keys {
		if state, _ := m.give(k); state != "value" {
			seen[m.fetches[k]] = true
		}
	}
	switch {
	case seen[OutcomeFailed]:
		return ReasonRateFetchFailed
	case seen[OutcomeNotPublished] && judgePublished:
		return ReasonRateNotPublished
	}
	return ""
}

func randomAttempts(t testing.TB, random *rand.Rand, r *Registry, m *model, k Key, values []string, revisions, every int) {
	t.Helper()
	if random.Intn(every) != 0 {
		return
	}
	if m.fetches == nil {
		m.fetches, m.tries = map[Key]string{}, map[Key]int{}
	}
	kinds := []string{FailureTimeout, FailureUnavailable, FailureRefused, FailureMalformed, FailureInvalidValue}
	for count := 1 + random.Intn(3); count > 0; count-- {
		in := FetchOutcome{Key: k, Attempt: m.tries[k] + 1, Provider: "fxsim", Actor: "fx-fetch"}
		list := m.obs[k]
		switch pick := random.Intn(10); {
		case pick < 4:
			in.Outcome, in.Failure = OutcomeFailed, kinds[random.Intn(len(kinds))]
		case pick < 7:
			in.Outcome = OutcomeNotPublished
		default:
			in.Outcome, in.Unit, in.Value = OutcomeFetched, 1, values[random.Intn(len(values))]
			if len(list) > 0 && random.Intn(2) == 0 {
				top := list[len(list)-1]
				in.Unit, in.Value = top.unit, ratDecimal(top.value)
			}
		}
		changed := in.Outcome == OutcomeFetched && (len(list) == 0 || list[len(list)-1].unit != in.Unit || list[len(list)-1].value.Cmp(rat(in.Value)) != 0)
		if changed && len(list) >= revisions {
			continue
		}
		view, err := r.RecordFetchOutcome("ws", in)
		if err != nil {
			t.Fatalf("attempt %+v: %v", in, err)
		}
		m.tries[k]++
		m.fetches[k] = in.Outcome
		if !changed {
			if view.Revision != 0 {
				t.Fatalf("attempt %+v wrote revision %d", in, view.Revision)
			}
			continue
		}
		rev := &refRev{value: rat(in.Value), unit: in.Unit, state: ObservationRecorded}
		if len(list) > 0 {
			rev.state = ObservationAwaiting
			if random.Intn(2) == 0 {
				if _, err := r.RecordObservationApproval("ws", k, len(list)+1, "boss", "ok"); err != nil {
					t.Fatal(err)
				}
				rev.state = ObservationApproved
			}
		}
		m.obs[k] = append(list, rev)
		if view.Revision != len(m.obs[k]) {
			t.Fatalf("attempt %+v wrote revision %d, the reference %d", in, view.Revision, len(m.obs[k]))
		}
	}
}

func ratDecimal(value *big.Rat) string {
	text := value.FloatString(8)
	text = strings.TrimRight(text, "0")
	return strings.TrimSuffix(text, ".")
}

type mutation struct {
	class string
	apply func(*FetchResponse)
}

type failingWith struct{ err error }

func (p failingWith) Fetch(context.Context, FetchRequest) (FetchResponse, error) {
	return FetchResponse{Source: secretText}, p.err
}

func randomCanonical(random *rand.Rand) string {
	whole := strconv.Itoa(random.Intn(100000))
	if random.Intn(2) == 0 {
		return strconv.Itoa(1 + random.Intn(100000))
	}
	scale := 1 + random.Intn(8)
	fraction := []byte(strconv.Itoa(1000000000 + random.Intn(1000000000))[1 : 1+scale])
	fraction[len(fraction)-1] = byte('1' + random.Intn(9))
	return whole + "." + string(fraction)
}

func TestRandomAnswersAgainstTheirInjectedFaults(t *testing.T) {
	random := rand.New(rand.NewSource(2097))
	r, _ := open(t)
	currencies := []string{"USD", "KRW", "JPY", "EUR"}
	errorsByClass := map[string]error{
		FailureTimeout:     fmt.Errorf("%s: %w", secretText, context.DeadlineExceeded),
		FailureUnavailable: fmt.Errorf("%s: %w", secretText, ErrUnavailable),
		FailureRefused:     fmt.Errorf("%s: %w", secretText, ErrRefused),
		"other":            errors.New(secretText),
	}
	malformed := []func(*FetchResponse){
		func(a *FetchResponse) { a.Source = "a b" },
		func(a *FetchResponse) { a.Series = "" },
		func(a *FetchResponse) { a.Series = strings.Repeat("x", 129) },
		func(a *FetchResponse) { a.Base = "us" },
		func(a *FetchResponse) { a.Quote = "Krw" },
		func(a *FetchResponse) { a.Date = "2026-13-01" },
	}
	mismatched := []func(*FetchResponse){
		func(a *FetchResponse) { a.Source = "other" },
		func(a *FetchResponse) { a.Series = "other" },
		func(a *FetchResponse) { a.Base, a.Quote = a.Quote, a.Base },
		func(a *FetchResponse) { a.Date = "2026-11-11" },
		func(a *FetchResponse) { a.Quote = "CHF" },
	}
	badValues := []func(*FetchResponse){
		func(a *FetchResponse) { a.Value = "0" },
		func(a *FetchResponse) { a.Value = "-" + a.Value },
		func(a *FetchResponse) { a.Value += ".0" },
		func(a *FetchResponse) { a.Value = "0" + a.Value },
		func(a *FetchResponse) { a.Value = strings.Repeat("1", 65) },
		func(a *FetchResponse) { a.Value = "" },
		func(a *FetchResponse) { a.Unit = []int{0, -1, 3, 1000000}[random.Intn(4)] },
	}
	met := map[string]int{}
	for round := 0; round < 5000; round++ {
		base := currencies[random.Intn(4)]
		quote := currencies[(1+random.Intn(3)+indexOf(currencies, base))%4]
		asked := request(base, quote, "2026-11-10")
		response := answer(base, quote, "2026-11-10", []int{1, 10, 100, 1000, 10000}[random.Intn(5)], randomCanonical(random))
		classes := map[string]bool{}
		errorClass := ""
		if random.Intn(6) == 0 {
			errorClass = []string{FailureTimeout, FailureUnavailable, FailureRefused, "other"}[random.Intn(4)]
		}
		for _, group := range []struct {
			class string
			list  []func(*FetchResponse)
		}{{"mismatch", mismatched}, {FailureMalformed, malformed}, {"value", badValues}} {
			if random.Intn(5) == 0 {
				group.list[random.Intn(len(group.list))](&response)
				classes[group.class] = true
			}
		}
		unpublished := random.Intn(5) == 0
		if unpublished {
			response.Published = false
			if random.Intn(2) == 0 {
				response.Unit, response.Value = 0, ""
			} else {
				classes["unpublished with content"] = true
			}
		}
		want := OutcomeFetched + " "
		switch {
		case errorClass == "other":
			want = OutcomeFailed + " " + FailureMalformed
		case errorClass != "":
			want = OutcomeFailed + " " + errorClass
		case classes[FailureMalformed]:
			want = OutcomeFailed + " " + FailureMalformed
		case classes["mismatch"]:
			want = OutcomeFailed + " " + FailureInvalidValue
		case unpublished && (response.Unit != 0 || response.Value != ""):
			want = OutcomeFailed + " " + FailureMalformed
		case unpublished:
			want = OutcomeNotPublished + " "
		case classes["value"]:
			want = OutcomeFailed + " " + FailureInvalidValue
		}
		var provider Provider = &stubProvider{response: response}
		if errorClass != "" {
			provider = failingWith{err: errorsByClass[errorClass]}
		}
		out := r.Fetch(context.Background(), provider, asked)
		if got := out.Outcome + " " + out.Failure; got != want {
			t.Fatalf("round %d: %+v %v gave %s, the injected faults %s", round, response, classes, got, want)
		}
		if strings.Contains(fmt.Sprintf("%+v", out), "secret") || out.Key != requestKey(asked) {
			t.Fatalf("round %d: %+v", round, out)
		}
		if out.Outcome == OutcomeFetched {
			if out.Value != response.Value || out.Unit != response.Unit || rat(out.Value).Sign() <= 0 {
				t.Fatalf("round %d: %+v from %+v", round, out, response)
			}
		} else if out.Value != "" || out.Unit != 0 {
			t.Fatalf("round %d: a value without a fetch %+v", round, out)
		}
		met[want]++
	}
	for _, name := range []string{"fetched ", "not_published ", "failed timeout", "failed unavailable", "failed refused", "failed malformed", "failed invalid_value"} {
		if met[name] < 50 {
			t.Errorf("%s met %d times: %v", name, met[name], met)
		}
	}
}

func indexOf(list []string, value string) int {
	for index, item := range list {
		if item == value {
			return index
		}
	}
	return -1
}

func TestRandomRefetchesAgainstTheRevisionRule(t *testing.T) {
	random := rand.New(rand.NewSource(2098))
	met := map[string]int{}
	for round := 0; round < 400; round++ {
		limits := testLimits()
		limits.Revisions, limits.Attempts = 1+random.Intn(8), 1+random.Intn(20)
		r, _ := NewRegistry(testProfile(t), limits, func() time.Time { return start })
		k := key("USD", "KRW", "2026-11-10")
		type revisionRef struct {
			unit  int
			value string
			state string
		}
		var revisions []revisionRef
		var attempts []FetchOutcome
		if random.Intn(4) == 0 {
			manual(t, r, k, 1, 1, "1350")
			revisions = append(revisions, revisionRef{1, "1350", ObservationAwaiting})
		}
		for step := 0; step < 30; step++ {
			in := FetchOutcome{Key: k, Attempt: len(attempts) + 1, Provider: "fxsim", Actor: "fx-fetch"}
			switch random.Intn(4) {
			case 0:
				in.Outcome, in.Failure = OutcomeFailed, FailureTimeout
			case 1:
				in.Outcome = OutcomeNotPublished
			default:
				in.Outcome, in.Unit, in.Value = OutcomeFetched, []int{1, 10}[random.Intn(2)], []string{"1350", "1360", "13500"}[random.Intn(3)]
			}
			want := "ok"
			switch shift := random.Intn(8); {
			case shift == 0 && len(attempts) > 0:
				in = attempts[random.Intn(len(attempts))]
				want = "repeat"
			case shift == 1 && len(attempts) > 0:
				in.Attempt = 1 + random.Intn(len(attempts))
				if attempts[in.Attempt-1] == in {
					want = "repeat"
				} else {
					want = "conflict"
				}
			case shift == 2:
				in.Attempt = len(attempts) + 2 + random.Intn(3)
				want = "rejected"
				if len(attempts) == 0 {
					want = "not_found"
				}
			}
			if in.Attempt > maxAttempts {
				want = "invalid"
			}
			changed := in.Outcome == OutcomeFetched && (len(revisions) == 0 || revisions[len(revisions)-1].unit != in.Unit || revisions[len(revisions)-1].value != in.Value)
			if want == "ok" && (len(attempts) >= limits.Attempts || changed && len(revisions) >= limits.Revisions) {
				want = "limit"
			}
			view, err := r.RecordFetchOutcome("ws", in)
			got := kind(err)
			if got == "ok" && want == "repeat" {
				got = "repeat"
			}
			if got != want {
				t.Fatalf("round %d step %d: %+v gave %s, the reference %s", round, step, in, got, want)
			}
			met[want]++
			if want == "ok" {
				attempts = append(attempts, in)
				revision := 0
				if changed {
					state := ObservationAwaiting
					if len(revisions) == 0 {
						state = ObservationRecorded
					}
					revisions = append(revisions, revisionRef{in.Unit, in.Value, state})
					revision = len(revisions)
					met["revision "+state]++
				} else if in.Outcome == OutcomeFetched {
					met["equal value"]++
				}
				if view.Revision != revision {
					t.Fatalf("round %d step %d: revision %d, the reference %d", round, step, view.Revision, revision)
				}
			}
			if random.Intn(5) == 0 && len(revisions) > 0 && revisions[len(revisions)-1].state == ObservationAwaiting {
				if _, err := r.RecordObservationApproval("ws", k, len(revisions), "boss", "ok"); err != nil {
					t.Fatal(err)
				}
				revisions[len(revisions)-1].state = ObservationApproved
			}
		}
		views, _ := r.Observation("ws", k)
		if len(views) != len(revisions) {
			t.Fatalf("round %d: %d revisions, the reference %d", round, len(views), len(revisions))
		}
		for index, view := range views {
			if view.Unit != revisions[index].unit || view.Value != revisions[index].value || view.State != revisions[index].state {
				t.Fatalf("round %d revision %d: %+v, the reference %+v", round, index+1, view, revisions[index])
			}
		}
		recorded, _ := r.Attempts("ws", k)
		if len(recorded) != len(attempts) {
			t.Fatalf("round %d: %d attempts, the reference %d", round, len(recorded), len(attempts))
		}
		for index, view := range recorded {
			if view.FetchOutcome != attempts[index] {
				t.Fatalf("round %d attempt %d: %+v", round, index+1, view)
			}
		}
	}
	for _, name := range []string{"ok", "repeat", "conflict", "rejected", "not_found", "limit", "revision recorded", "revision awaiting_approval", "equal value"} {
		if met[name] < 30 {
			t.Errorf("%s met %d times: %v", name, met[name], met)
		}
	}
}
