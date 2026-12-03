package vcentersim

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

type step struct {
	stream vmhistory.Stream
	window vmhistory.ReadWindow
}

func script() []step {
	var steps []step
	for hour := 0; hour < 3; hour++ {
		for _, stream := range Streams() {
			window := span(at("2026-11-08T02:00:00Z").Add(time.Duration(hour)*time.Hour), 1)
			window.Limit = 7
			steps = append(steps, step{stream, window}, step{stream, window})
		}
	}
	return steps
}

func play(s *Simulator, steps []step) []string {
	ctx := context.Background()
	var out []string
	for _, given := range steps {
		var result any
		var err error
		switch given.stream {
		case vmhistory.StreamInventory:
			result, err = s.Inventory(ctx, given.window)
		case vmhistory.StreamEvents:
			result, err = s.Events(ctx, given.window)
		default:
			result, err = s.Samples(ctx, given.window)
		}
		out = append(out, fmt.Sprintf("%s %+v %v", given.stream, result, err))
	}
	return out
}

func outcomes(lines []string) string {
	var kinds []string
	for _, line := range lines {
		switch {
		case strings.Contains(line, "the source asks the reader to wait"):
			kinds = append(kinds, "throttled")
		case strings.Contains(line, "no longer grants read access"):
			kinds = append(kinds, "lost")
		case strings.Contains(line, "window_expired"):
			kinds = append(kinds, "expired")
		default:
			kinds = append(kinds, "read")
		}
	}
	return strings.Join(kinds, ",")
}

func TestEveryFaultIsReproducibleFromItsPlan(t *testing.T) {
	plans := map[string]struct {
		plan FaultPlan
		want string
	}{
		"none":         {FaultPlan{}, strings.Repeat("read,", 17) + "read"},
		"429":          {FaultPlan{Throttles: 1, ThrottleWait: 30 * time.Second}, strings.Repeat("throttled,read,", 8) + "throttled,read"},
		"lost access":  {FaultPlan{LoseAccessAt: 7}, strings.Repeat("read,", 6) + strings.Repeat("lost,", 11) + "lost"},
		"expired":      {FaultPlan{ExpiredBefore: at("2026-11-08T04:00:00Z")}, strings.Repeat("expired,", 12) + "read,read,read,read,read,read"},
		"out of order": {FaultPlan{OutOfOrder: true}, strings.Repeat("read,", 17) + "read"},
		"all": {FaultPlan{Throttles: 2, ThrottleWait: time.Minute, LoseAccessAt: 17, ExpiredBefore: at("2026-11-08T03:00:00Z"), OutOfOrder: true},
			"throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,throttled,lost,lost"},
	}
	for name, c := range plans {
		first, second := play(simulator(t, c.plan), script()), play(simulator(t, c.plan), script())
		if !reflect.DeepEqual(first, second) {
			t.Errorf("%s is not reproducible", name)
		}
		if got := outcomes(first); got != c.want {
			t.Errorf("%s gives %s; want %s", name, got, c.want)
		}
	}
	throttled, err := simulator(t, FaultPlan{Throttles: 1, ThrottleWait: 30 * time.Second}).Samples(context.Background(), span(october, 1))
	var wait vmhistory.ReadThrottle
	if !errors.As(err, &wait) || wait.Wait != 30*time.Second || !errors.Is(err, vmhistory.ErrReadThrottled) || throttled.Samples != nil {
		t.Errorf("a throttle %v %+v", err, throttled)
	}
	lost := simulator(t, FaultPlan{LoseAccessAt: 1})
	if _, err := lost.Events(context.Background(), span(october, 1)); !errors.Is(err, vmhistory.ErrReadAccessLost) || errors.Is(err, vmhistory.ErrRejected) {
		t.Errorf("lost access %v", err)
	}
}

func TestOutOfOrderEventsAreTheSameEventsReversed(t *testing.T) {
	window := span(at("2026-11-08T03:00:00Z"), 1)
	ordered, reversed := allEvents(t, simulator(t, FaultPlan{}), window), allEvents(t, simulator(t, FaultPlan{OutOfOrder: true}), window)
	if len(ordered) != 2 || len(reversed) != 2 || ordered[0] != reversed[1] || ordered[1] != reversed[0] || reversed[0].Key < reversed[1].Key {
		t.Errorf("ordered %+v reversed %+v", ordered, reversed)
	}
}

func TestAnExpiredWindowIsRefusedWholeAndALaterOneIsRead(t *testing.T) {
	s := simulator(t, FaultPlan{ExpiredBefore: at("2026-10-01T02:00:00Z")})
	ctx := context.Background()
	for _, window := range []vmhistory.ReadWindow{span(october, 1), span(october.Add(time.Hour), 1), span(october, 2)} {
		if page, err := s.Samples(ctx, window); !errors.Is(err, vmhistory.ErrWindowExpired) || page.Samples != nil || page.Raw != nil {
			t.Errorf("window to %s: %v", window.To, err)
		}
	}
	if got := allSamples(t, s, span(october.Add(time.Hour), 2)); len(got) != 48*27/2 {
		t.Errorf("a window ending after the expiry: %d", len(got))
	}
}

func TestOnlyValidPlansAreAccepted(t *testing.T) {
	for name, plan := range map[string]FaultPlan{
		"throttles without a wait": {Throttles: 1},
		"a wait without throttles": {ThrottleWait: time.Second},
		"negative throttles":       {Throttles: -1, ThrottleWait: time.Second},
		"too many throttles":       {Throttles: 1001, ThrottleWait: time.Second},
		"a wait over a day":        {Throttles: 1, ThrottleWait: 25 * time.Hour},
		"negative lost access":     {LoseAccessAt: -1},
		"an unaligned expiry":      {ExpiredBefore: october.Add(time.Second)},
	} {
		if _, err := New(plan, afterward); !errors.Is(err, vmhistory.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	plan := FaultPlan{Throttles: 1000, ThrottleWait: 24 * time.Hour, LoseAccessAt: 1, ExpiredBefore: october, OutOfOrder: true}
	s := simulator(t, plan)
	if s.Plan() != plan || plan.Empty() || !(FaultPlan{}).Empty() || s.Calls() != 0 {
		t.Errorf("plan %+v", s.Plan())
	}
}
