package fxsim

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const day = "2025-02-12"

func TestEveryFaultReachesItsKindAndHold(t *testing.T) {
	fixed := loaded().rates[[3]string{"USD", "KRW", day}].value
	cases := []struct {
		fault    Fault
		attempts int
		outcomes string
		want     string
	}{
		{Fault{Kind: FaultTimeout}, 1, "failed/timeout", "held rate_fetch_failed"},
		{Fault{Kind: FaultUnavailable}, 1, "failed/unavailable", "held rate_fetch_failed"},
		{Fault{Kind: FaultRefused}, 1, "failed/refused", "held rate_fetch_failed"},
		{Fault{Kind: FaultMalformed}, 1, "failed/malformed", "held rate_fetch_failed"},
		{Fault{Kind: FaultZero}, 1, "failed/invalid_value", "held rate_fetch_failed"},
		{Fault{Kind: FaultNegative}, 1, "failed/invalid_value", "held rate_fetch_failed"},
		{Fault{Kind: FaultWrongUnit}, 1, "failed/invalid_value", "held rate_fetch_failed"},
		{Fault{Kind: FaultWrongPair}, 1, "failed/invalid_value", "held rate_fetch_failed"},
		{Fault{Kind: FaultNotPublished}, 1, "not_published/", "held rate_not_published"},
		{Fault{Kind: FaultChanged, Value: "1462.5"}, 1, "fetched/" + fixed, "rate " + fixed},
		{Fault{Kind: FaultChanged, Value: "1462.5"}, 2, "fetched/" + fixed + " fetched/1462.5", "held awaiting_approval"},
		{Fault{Kind: FaultChanged, Value: "1462.5"}, 3, "fetched/" + fixed + " fetched/1462.5 fetched/1462.5", "held awaiting_approval"},
		{Fault{Kind: FaultTimeout, Calls: 2}, 3, "failed/timeout failed/timeout fetched/" + fixed, "rate " + fixed},
		{Fault{Kind: FaultNotPublished, Calls: 1}, 2, "not_published/ fetched/" + fixed, "rate " + fixed},
		{Fault{Kind: FaultRefused, Calls: 1}, 1, "failed/refused", "held rate_fetch_failed"},
		{Fault{Kind: FaultMalformed, Calls: 3}, 3, "failed/malformed failed/malformed failed/malformed", "held rate_fetch_failed"},
	}
	for _, c := range cases {
		c.fault.Base, c.fault.Quote, c.fault.Date = "USD", "KRW", day
		r := registry(t)
		s := simulator(t, c.fault)
		parts := []string{}
		for attempt := 1; attempt <= c.attempts; attempt++ {
			view := fetchAndRecord(t, r, s, ask("USD", "KRW", day), attempt)
			parts = append(parts, view.Outcome+"/"+view.Failure+view.Value)
			if strings.Contains(fmt.Sprintf("%+v", view), "fxsim call") {
				t.Errorf("%+v: the provider's text reached the record", c.fault)
			}
		}
		name := fmt.Sprintf("%s calls %d after %d", c.fault.Kind, c.fault.Calls, c.attempts)
		if got := strings.Join(parts, " "); got != c.outcomes {
			t.Errorf("%s: outcomes %s", name, got)
		}
		e := entry(t, r, "run", "con-1", "USD", "KRW", day)
		if got := held(e); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
		if c.fault.Kind == FaultChanged && c.attempts == 2 {
			if _, err := r.RecordObservationApproval("ws", fx.Key{Source: Source, Series: Series, Base: "USD", Quote: "KRW", Date: day}, 2, "boss", "ok"); err != nil {
				t.Fatal(err)
			}
			if got := held(entry(t, r, "approved", "con-1", "USD", "KRW", day)); got != "rate 1462.5" {
				t.Errorf("an approved changed value: %s", got)
			}
		}
		if s.Calls() != c.attempts {
			t.Errorf("%s: %d calls", name, s.Calls())
		}
	}
}

func TestAFaultTouchesOnlyItsKey(t *testing.T) {
	r := registry(t)
	s := simulator(t, Fault{Base: "USD", Quote: "KRW", Date: day, Kind: FaultTimeout})
	for _, request := range []fx.FetchRequest{ask("USD", "KRW", "2025-02-11"), ask("JPY", "KRW", day), ask("KRW", "USD", day)} {
		if view := fetchAndRecord(t, r, s, request, 1); view.Outcome != fx.OutcomeFetched {
			t.Errorf("%+v: %+v", request, view)
		}
	}
	if got := held(entry(t, r, "inv", "con-inv", "USD", "KRW", day)); got != "rate "+loaded().rates[[3]string{"KRW", "USD", day}].value {
		t.Errorf("the inverse beside a faulted key: %s", got)
	}
}

func TestFaultsOnADayWithoutARate(t *testing.T) {
	holiday := "2025-01-28"
	for kind, want := range map[string]string{
		FaultTimeout: "failed/timeout", FaultUnavailable: "failed/unavailable", FaultRefused: "failed/refused", FaultMalformed: "failed/malformed",
		FaultWrongPair: "failed/invalid_value", FaultZero: "not_published/", FaultNegative: "not_published/", FaultWrongUnit: "not_published/",
		FaultNotPublished: "not_published/", FaultChanged: "not_published/",
	} {
		f := Fault{Base: "USD", Quote: "KRW", Date: holiday, Kind: kind}
		if kind == FaultChanged {
			f.Value = "1"
		}
		r := registry(t)
		s := simulator(t, f)
		fetchAndRecord(t, r, s, ask("USD", "KRW", "2025-01-27"), 1)
		for attempt := 1; attempt <= 2; attempt++ {
			if view := fetchAndRecord(t, r, s, ask("USD", "KRW", holiday), attempt); view.Outcome+"/"+view.Failure != want {
				t.Errorf("%s: %+v", kind, view)
			}
		}
		if got := held(entry(t, r, "run", "con-1", "USD", "KRW", holiday)); got != "rate "+loaded().rates[[3]string{"USD", "KRW", "2025-01-27"}].value {
			t.Errorf("%s: a holiday's attempts were consulted: %s", kind, got)
		}
	}
}

func TestRequestsOutsideTheFixture(t *testing.T) {
	r := registry(t)
	s := simulator(t)
	cases := map[string]struct {
		request fx.FetchRequest
		want    string
	}{
		"another source":     {fx.FetchRequest{Source: "bank", Series: Series, Base: "USD", Quote: "KRW", Date: day}, "failed/refused"},
		"another series":     {fx.FetchRequest{Source: Source, Series: "open", Base: "USD", Quote: "KRW", Date: day}, "failed/refused"},
		"another pair":       {ask("CHF", "KRW", day), "failed/refused"},
		"a reversed pair":    {ask("KRW", "USD", day), "fetched/"},
		"a weekend":          {ask("USD", "KRW", "2025-02-15"), "not_published/"},
		"a holiday":          {ask("USD", "KRW", "2025-03-03"), "not_published/"},
		"before the fixture": {ask("USD", "KRW", "2024-12-31"), "failed/refused"},
		"after the fixture":  {ask("USD", "KRW", "2025-04-01"), "failed/refused"},
	}
	for name, c := range cases {
		out := r.Fetch(context.Background(), s, c.request)
		if got := out.Outcome + "/" + out.Failure; got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	for name, request := range map[string]fx.FetchRequest{"a bad date": ask("USD", "KRW", "2025-02-30"), "a bad code": ask("usd", "KRW", day)} {
		if _, err := s.Fetch(context.Background(), request); fx.FailureKind(err) != fx.FailureRefused {
			t.Errorf("%s: %v", name, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls := s.Calls()
	if out := r.Fetch(ctx, s, ask("USD", "KRW", day)); out.Outcome != fx.OutcomeFailed || s.Calls() != calls {
		t.Errorf("a cancelled call: %+v", out)
	}
}

func TestTheFaultPlanIsChecked(t *testing.T) {
	good := Fault{Base: "USD", Quote: "KRW", Date: day, Kind: FaultTimeout}
	edit := func(change func(*Fault)) Fault {
		made := good
		change(&made)
		return made
	}
	refused := map[string][]Fault{
		"a kind":                       {edit(func(f *Fault) { f.Kind = "slow" })},
		"a base":                       {edit(func(f *Fault) { f.Base = "us" })},
		"a quote":                      {edit(func(f *Fault) { f.Quote = "krw" })},
		"one currency":                 {edit(func(f *Fault) { f.Quote = "USD" })},
		"a date":                       {edit(func(f *Fault) { f.Date = "2025-02-30" })},
		"negative calls":               {edit(func(f *Fault) { f.Calls = -1 })},
		"too many calls":               {edit(func(f *Fault) { f.Calls = maxCalls + 1 })},
		"a value without a change":     {edit(func(f *Fault) { f.Value = "1" })},
		"a change without a value":     {edit(func(f *Fault) { f.Kind = FaultChanged })},
		"a change with calls":          {edit(func(f *Fault) { f.Kind, f.Value, f.Calls = FaultChanged, "1", 1 })},
		"a change to zero":             {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "0" })},
		"a change to a negative":       {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "-1" })},
		"a change with a trailing 0":   {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "1.50" })},
		"a change with a leading 0":    {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "01.5" })},
		"a change with a bare point":   {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "1." })},
		"a change with no whole":       {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, ".5" })},
		"a change with text":           {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "1e3" })},
		"a change of 65 bytes":         {edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "1."+strings.Repeat("1", 63) })},
		"the same key twice":           {good, edit(func(f *Fault) { f.Kind = FaultRefused })},
		"more faults than the maximum": manyFaults(maxFaults + 1),
	}
	for name, faults := range refused {
		if _, err := New(FaultPlan{Faults: faults}); err != fx.ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	accepted := map[string]Fault{
		"most calls":           edit(func(f *Fault) { f.Calls = maxCalls }),
		"a change to 0.5":      edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "0.5" }),
		"a change to 10":       edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "10" }),
		"a change of 64 bytes": edit(func(f *Fault) { f.Kind, f.Value = FaultChanged, "1."+strings.Repeat("1", 62) }),
		"a pair not served":    edit(func(f *Fault) { f.Base = "CHF" }),
	}
	for name, f := range accepted {
		if _, err := New(FaultPlan{Faults: []Fault{f}}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := New(FaultPlan{Faults: manyFaults(maxFaults)}); err != nil {
		t.Errorf("the maximum number of faults: %v", err)
	}
}

func manyFaults(count int) []Fault {
	plan := []Fault{}
	for index := 0; index < count; index++ {
		plan = append(plan, Fault{Base: []string{"USD", "EUR", "JPY", "CHF"}[index/336], Quote: "KRW", Date: fmt.Sprintf("2025-%02d-%02d", 1+index/28%12, 1+index%28), Kind: FaultTimeout})
	}
	return plan
}

func TestAChangedValueMarksTheReleasedSnapshotsThatUsedIt(t *testing.T) {
	r := registry(t)
	s := simulator(t, Fault{Base: "USD", Quote: "KRW", Date: day, Kind: FaultChanged, Value: "1462.5"})
	fetchAndRecord(t, r, s, ask("USD", "KRW", day), 1)
	fetchAndRecord(t, r, s, ask("JPY", "KRW", day), 1)
	for _, id := range []string{"usd", "jpy"} {
		source := map[string]string{"usd": "USD", "jpy": "JPY"}[id]
		if e := entry(t, r, id, "con-1", source, "KRW", day); e.Kind != fx.EntryRate {
			t.Fatalf("%s: %s", id, held(e))
		}
		if _, err := r.ReleaseSnapshot("ws", id, "releaser", "ok"); err != nil {
			t.Fatal(err)
		}
	}
	fetchAndRecord(t, r, s, ask("USD", "KRW", day), 2)
	usd, _ := r.Snapshot("ws", "usd")
	jpy, _ := r.Snapshot("ws", "jpy")
	if usd.State != fx.SnapshotRecheckPending || jpy.State != fx.SnapshotReleased {
		t.Fatalf("after revision 2: usd %s, jpy %s", usd.State, jpy.State)
	}
	check, err := r.Recheck("ws", "usd")
	if err != nil || len(check.Changed) != 1 {
		t.Fatalf("recheck: %v %+v", err, check)
	}
	if _, err := r.Convert("ws", "usd", []fx.Line{{ID: "a", Need: "n", Amount: "1", Currency: "USD", State: fx.StateSource}}); err == nil {
		t.Fatal("a snapshot awaiting its recheck converted")
	}
}
