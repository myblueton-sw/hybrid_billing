package energyuse

import (
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"testing"
)

const propertySeeds = 200

type modelUse struct {
	id     string
	use    Use
	active bool
}

func modelOutcome(model []modelUse, use Use, hawkeye, pool Coverage) error {
	for _, held := range model {
		if held.active && held.use.Source == use.Source && held.use.Consumer == use.Consumer {
			if held.use == use {
				return nil
			}
			return ErrClaimed
		}
	}
	for _, answer := range []Coverage{hawkeye, pool} {
		if answer == Covered {
			return ErrClaimed
		}
		if answer != None {
			return ErrCoverage
		}
	}
	for _, held := range model {
		if held.active && held.use.Source == use.Source && held.use.Host == use.Host && overlaps(use.From, use.To, held.use.From, held.use.To) {
			return ErrClaimed
		}
	}
	return nil
}

func checkInvariants(t *testing.T, seed int, l *Ledger) {
	t.Helper()
	uses, _ := l.Uses("ws1")
	consumers := map[string]bool{}
	for a, first := range uses {
		if first.State != Active {
			continue
		}
		key := first.Use.Source + "/" + first.Use.Consumer.ID
		if consumers[key] {
			t.Fatalf("seed %d: the record %s has two active uses", seed, key)
		}
		consumers[key] = true
		for _, second := range uses[a+1:] {
			if second.State == Active && first.Use.Source == second.Use.Source && first.Use.Host == second.Use.Host && overlaps(first.Use.From, first.Use.To, second.Use.From, second.Use.To) {
				t.Fatalf("seed %d: %s and %s share a host second", seed, first.ID, second.ID)
			}
		}
	}
}

func TestSingleUseProperties(t *testing.T) {
	answers := []Coverage{None, None, None, Unavailable, Covered}
	accepted, refused, released := 0, 0, 0
	for seed := range propertySeeds {
		random := rand.New(rand.NewSource(int64(seed)))
		f := newFixture(t, Settings{Limits: Limits{Workspaces: 2, Uses: 1000}, JournalBytes: 1 << 24})
		var model []modelUse
		for range 60 {
			if random.Intn(5) == 0 && len(model) > 0 {
				index := random.Intn(len(model))
				view, err := f.l.Release("ws1", model[index].id, "carol")
				if err != nil || view.State != Released {
					t.Fatalf("seed %d: release %s: %+v %v", seed, model[index].id, view, err)
				}
				model[index].active = false
				released++
				checkInvariants(t, seed, f.l)
				continue
			}
			first := random.Intn(6)
			use := dayUse("vc-"+strconv.Itoa(1+random.Intn(2)), "host-"+strconv.Itoa(random.Intn(2)), first, 1+random.Intn(2), strconv.Itoa(random.Intn(3)), "att-"+strconv.Itoa(random.Intn(6)))
			f.ports.hawkeye, f.ports.pool = answers[random.Intn(len(answers))], answers[random.Intn(len(answers))]
			want := modelOutcome(model, use, f.ports.hawkeye, f.ports.pool)
			view, err := f.l.Take("ws1", use, "system")
			switch {
			case want != nil && !errors.Is(err, want):
				t.Fatalf("seed %d: %+v: got %v, want %v", seed, use, err, want)
			case want != nil:
				refused++
			case err != nil:
				t.Fatalf("seed %d: %+v refused: %v", seed, use, err)
			default:
				known := false
				for _, held := range model {
					known = known || held.id == view.ID
				}
				if !known {
					if view.ID != fmt.Sprintf("use-%d", len(model)+1) {
						t.Fatalf("seed %d: %s", seed, view.ID)
					}
					model = append(model, modelUse{id: view.ID, use: use, active: true})
				}
				accepted++
			}
			checkInvariants(t, seed, f.l)
		}
		again, _, err := restart(t, &testClock{at: base}, f.journal.ops(t), Settings{Limits: Limits{Workspaces: 2, Uses: 1000}, JournalBytes: 1 << 24}, f.ports)
		if err != nil || again.state() != f.l.state() {
			t.Fatalf("seed %d: replay: %v", seed, err)
		}
	}
	if accepted < 1000 || refused < 1000 || released < 500 {
		t.Fatalf("coverage: %d accepted, %d refused, %d released", accepted, refused, released)
	}
	t.Logf("%d seeds: %d accepted, %d refused, %d released", propertySeeds, accepted, refused, released)
}
