package energyuse

import (
	"errors"
	"math/rand"
	"strconv"
	"testing"
)

func TestOnlyActiveUsesCountAgainstTheLimit(t *testing.T) {
	const limit = 3
	settings := Settings{Limits: Limits{Workspaces: 1, Uses: limit}, JournalBytes: 1 << 24}
	full, freed := 0, 0
	for seed := range propertySeeds {
		random := rand.New(rand.NewSource(int64(seed)))
		f := newFixture(t, settings)
		var model []modelUse
		active := func() int {
			count := 0
			for _, held := range model {
				if held.active {
					count++
				}
			}
			return count
		}
		for range 40 {
			if random.Intn(3) == 0 && len(model) > 0 {
				index := random.Intn(len(model))
				if _, err := f.l.Release("ws1", model[index].id, "carol"); err != nil {
					t.Fatalf("seed %d: release: %v", seed, err)
				}
				if model[index].active && active() == limit {
					freed++
				}
				model[index].active = false
				continue
			}
			use := dayUse("vc-1", "host-"+strconv.Itoa(random.Intn(4)), random.Intn(4), 1, "1", "att-"+strconv.Itoa(random.Intn(8)))
			want := modelOutcome(model, use, None, None)
			repeat := false
			for _, held := range model {
				repeat = repeat || held.active && held.use == use
			}
			if want == nil && !repeat && active() >= limit {
				want = ErrLimit
				full++
			}
			view, err := f.l.Take("ws1", use, "system")
			switch {
			case want != nil && !errors.Is(err, want):
				t.Fatalf("seed %d: %+v: got %v, want %v", seed, use, err, want)
			case want == nil && err != nil:
				t.Fatalf("seed %d: %+v refused: %v", seed, use, err)
			case want == nil && !repeat:
				model = append(model, modelUse{id: view.ID, use: use, active: true})
			}
			if active() > limit {
				t.Fatalf("seed %d: %d active uses above the limit", seed, active())
			}
		}
		if _, _, err := restart(t, &testClock{at: base}, f.journal.ops(t), settings, f.ports); err != nil {
			t.Fatalf("seed %d: replay under the same limit: %v", seed, err)
		}
	}
	if full < 200 || freed < 100 {
		t.Fatalf("coverage: %d refused at the limit, %d releases from a full ledger", full, freed)
	}
	t.Logf("%d seeds: %d refused at the limit, %d releases from a full ledger", propertySeeds, full, freed)
}
