package claims

import (
	"errors"
	"math/rand"
	"testing"
	"time"
)

func replayCheck(t *testing.T, rng *rand.Rand, label string, live *Registry, ops []Op, limits Limits, at time.Time, reached map[string]int) {
	t.Helper()
	again, err := restored(t, limits, ops)
	if err != nil {
		t.Fatalf("%s: an accepted history does not restore: %v", label, err)
	}
	if dump(again, at) != dump(live, at) {
		t.Fatalf("%s: the restored registry differs from the live one", label)
	}
	reached["replay"]++
	if len(ops) == 0 {
		return
	}
	if _, err := restored(t, limits, ops[:rng.Intn(len(ops)+1)]); err != nil {
		t.Fatalf("%s: a prefix of an accepted history does not restore: %v", label, err)
	}
	refused := func(name string, broken []Op) {
		t.Helper()
		again, err := restored(t, limits, broken)
		if !errors.Is(err, ErrConfig) || !again.Failed() {
			t.Fatalf("%s: a journal with %s restores: %v", label, name, err)
		}
		reached["corrupt:"+name]++
	}
	index := rng.Intn(len(ops))
	if ops[index].Kind != OpHold {
		broken := append(append([]Op{}, ops[:index+1]...), ops[index:]...)
		refused("duplicate", broken)
	}
	for later := index + 1; later < len(ops); later++ {
		if ops[later].At.After(ops[index].At) {
			broken := append([]Op{}, ops...)
			broken[index], broken[later] = broken[later], broken[index]
			refused("earlier", broken)
			break
		}
	}
	if ops[index].Kind != OpEligibility && ops[index].Kind != OpEligibilityApproval {
		broken := append([]Op{}, ops...)
		broken[index].Workspace = "elsewhere"
		refused("workspace", broken)
	}
	broken := append([]Op{}, ops...)
	broken[index].Kind = "unknown"
	refused("kind", broken)
}
