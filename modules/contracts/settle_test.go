package contracts

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

func TestGraceUntilIsTheEndPlusTheGraceOfThePolicyInForceOnTheEnd(t *testing.T) {
	first := policyWith(func(p *Policy) { p.GraceDays = 60 })
	later := policyWith(func(p *Policy) { p.From, p.GraceDays = day(t, "2026-12-01"), 0 })
	cases := []struct {
		versions []Policy
		end      string
		want     string
		held     bool
	}{
		{nil, "2026-11-01", "", false},
		{[]Policy{first}, "2026-11-01", "2026-12-31", true},
		{[]Policy{first, later}, "2026-11-30", "2027-01-29", true},
		{[]Policy{first, later}, "2026-12-01", "2026-12-01", true},
	}
	for _, c := range cases {
		until, held := GraceUntil(c.versions, day(t, c.end))
		if held != c.held || held && until != day(t, c.want) {
			t.Errorf("%s: %s %v", c.end, until, held)
		}
	}
}

func TestSettleCheckAnswersAsSettleWithoutWriting(t *testing.T) {
	b := open(t, testLimits)
	b.want("unknown contract", b.r.SettleCheck("w1", "c1", 0, day(t, "2026-12-01")), ErrNotFound)
	graced := policyWith(func(p *Policy) { p.GraceDays = 10 })
	_, err := b.r.Amend("w1", "c1", 0, b.next(), nil, evs(t, "s1 start 2026-06-01 1", "e1 end 2026-07-01"), "", &graced)
	b.want("start and end", err, nil)
	asOf := day(t, "2026-07-11")
	b.want("moved", b.r.SettleCheck("w1", "c1", 0, asOf), ErrConflict)
	b.want("invalid day", b.r.SettleCheck("w1", "c1", 1, Day{}), ErrInvalid)
	b.want("no evidence", b.r.SettleCheck("w1", "c1", 1, asOf), ErrRejected)
	b.want("secured short of the end", b.secured("2026-06-30"), nil)
	b.want("evidence short of the end", b.r.SettleCheck("w1", "c1", 2, asOf), ErrRejected)
	b.want("secured", b.secured("2026-07-01"), nil)
	b.want("the last day of the grace", b.r.SettleCheck("w1", "c1", 3, day(t, "2026-07-10")), ErrRejected)
	b.want("on the grace day", b.r.SettleCheck("w1", "c1", 3, asOf), nil)
	if b.sequence() != 3 {
		t.Fatalf("a check wrote: %d", b.sequence())
	}
	b.want("settle", b.settle("2026-07-11"), nil)
	b.want("settled", b.r.SettleCheck("w1", "c1", 4, asOf), ErrState)
	var none *Registry
	b.want("nil registry", none.SettleCheck("w1", "c1", 0, asOf), ErrInvalid)
}

func TestSettleCheckAgreesWithSettleOnRandomHistories(t *testing.T) {
	random := rand.New(rand.NewSource(7707))
	reached := map[string]int{}
	for round := 0; round < 200; round++ {
		b := open(t, Limits{Workspaces: 3, Contracts: 2, Writes: 6, Reserve: 2, Batch: 4})
		serial := 0
		for step := 0; step < 60; step++ {
			_, made := randomWrite(t, random, b.r, &serial)
			_, _ = made.apply(b.r)
			workspace, id := []string{"w1", "w2", "w3"}[random.Intn(3)], []string{"c1", "c2"}[random.Intn(2)]
			current, err := b.r.Sequence(workspace, id)
			if err != nil {
				continue
			}
			asOf := toDay(t, calendar(2026, 6, 1).AddDate(0, 0, random.Intn(260)))
			records, _ := b.r.Records(workspace, id)
			checked := b.r.SettleCheck(workspace, id, current, asOf)
			if after, _ := b.r.Records(workspace, id); !reflect.DeepEqual(records, after) {
				t.Fatalf("round %d step %d: a check changed the log", round, step)
			}
			if stale := b.r.SettleCheck(workspace, id, current+1, asOf); !errors.Is(stale, ErrConflict) {
				t.Fatalf("round %d step %d: an expected sequence ahead answered %v", round, step, stale)
			}
			serial++
			_, settled := b.r.Settle(workspace, id, current, fmt.Sprintf("probe-%d", serial), asOf)
			if !sameSentinel(checked, settled) {
				t.Fatalf("round %d step %d: check %v, settle %v", round, step, checked, settled)
			}
			reached[sentinelName(checked)]++
		}
	}
	t.Logf("outcomes %v", reached)
	for _, name := range []string{"settles", "state", "rejected", "limit"} {
		if reached[name] < 20 {
			t.Errorf("%s reached %d times: %v", name, reached[name], reached)
		}
	}
}

func sentinelName(err error) string {
	for name, sentinel := range map[string]error{"state": ErrState, "rejected": ErrRejected, "limit": ErrLimit, "conflict": ErrConflict, "invalid": ErrInvalid} {
		if errors.Is(err, sentinel) {
			return name
		}
	}
	if err == nil {
		return "settles"
	}
	return err.Error()
}

func sameSentinel(a, b error) bool {
	return sentinelName(a) == sentinelName(b)
}
