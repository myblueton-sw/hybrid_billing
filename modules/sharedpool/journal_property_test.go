package sharedpool

import (
	"errors"
	"math/rand"
	"testing"
	"time"
)

func TestJournalReplaysEqualLiveAndRefuseOneCorruption(t *testing.T) {
	limits := Limits{Pools: 2, Versions: 4, Runs: 4, Chunks: 4, ChunkWeights: 4, Targets: 7, Page: 3, MaxPeriod: 40 * day, Intermediate: 40}
	reached := map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		clock := start
		r, err := NewRegistry(limits, profileOf(t, 12, 4, 40), func() time.Time { return clock })
		if err != nil {
			t.Fatal(err)
		}
		recorder := &tape{t: t}
		if err := r.Restore(nil, recorder); err != nil {
			t.Fatal(err)
		}
		g := &generator{t: t, rnd: rand.New(rand.NewSource(seed)), r: r, w: &world{limits: limits, pools: map[string]map[int]*mVersion{}, sequence: map[string]uint64{}}, seed: seed, reached: map[string]int{}, counted: map[string]bool{},
			uses: &mUses{keys: map[string]Consumer{}, takes: map[Consumer]*mTake{}, proposals: map[Consumer]string{}}}
		for step := 0; step < 300; step++ {
			if step%25 == 24 {
				clock = clock.Add(time.Minute)
			}
			g.step()
		}
		ops := recorder.ops
		reached["ops"] += len(ops)
		live := r.dump()
		back, again, err := restored(t, ops, func(l *Limits) { *l = limits })
		if err != nil || back.dump() != live || len(again.ops) != 0 {
			t.Fatalf("seed %d: the replay differs from the live registry: %v", seed, err)
		}
		rnd := rand.New(rand.NewSource(seed))
		cuts := []int{rnd.Intn(len(ops) + 1), rnd.Intn(len(ops) + 1)}
		if seed <= 10 {
			cuts = nil
			for cut := 0; cut <= len(ops); cut++ {
				cuts = append(cuts, cut)
			}
		}
		for _, cut := range cuts {
			resumed(t, seed, limits, ops, cut, live)
			reached["cuts"]++
		}
		broken, kind := corrupt(rnd, ops)
		if _, _, err := restored(t, broken, func(l *Limits) { *l = limits }); !errors.Is(err, ErrConfig) {
			t.Fatalf("seed %d: a %s corruption restored: %v", seed, kind, err)
		}
		reached["refused/"+kind]++
		for _, op := range ops {
			reached["op/"+op.Kind]++
		}
	}
	for key, floor := range map[string]int{"ops": 12000, "cuts": 1000, "refused/duplicate": 40, "refused/digest": 40, "refused/sequence": 8, "refused/time": 40,
		"op/" + OpUse: 200, "op/" + OpRelease: 100, "op/" + OpReleaseProposal: 60, "op/" + OpReleaseApproval: 25, "op/" + OpPublish: 250, "op/" + OpWithdraw: 500, "op/" + OpSettleProposal: 25, "op/" + OpSettleApproval: 20, "op/" + OpReview: 250, "op/" + OpStage: 3000} {
		if reached[key] < floor {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], floor)
		}
	}
	t.Log(reached)
}

func resumed(t *testing.T, seed int64, limits Limits, ops []Op, cut int, live string) {
	t.Helper()
	clock := time.Time{}
	r, err := NewRegistry(limits, profileOf(t, 12, 4, 40), func() time.Time { return clock })
	if err != nil {
		t.Fatal(err)
	}
	recorder := &tape{t: t}
	if err := r.Restore(ops[:cut], recorder); err != nil {
		t.Fatalf("seed %d: the journal cut after %d ops does not restore: %v", seed, cut, err)
	}
	for _, op := range ops[cut:] {
		clock = op.At
		if err := r.dispatch(op); err != nil {
			t.Fatalf("seed %d: after a restart at %d, %s is refused: %v", seed, cut, op.Kind, err)
		}
	}
	if len(recorder.ops) != len(ops)-cut || r.dump() != live {
		t.Fatalf("seed %d: a restart at %d does not resume to the live registry", seed, cut)
	}
	for index, op := range recorder.ops {
		if !sameOp(op, ops[cut+index]) {
			t.Fatalf("seed %d: after a restart at %d, op %d is recorded differently", seed, cut, cut+index)
		}
	}
}

func corrupt(rnd *rand.Rand, ops []Op) ([]Op, string) {
	out := append([]Op(nil), ops...)
	var digests, uses []int
	for index, op := range ops {
		if op.Digest != "" && (op.Kind == OpSeal || op.Kind == OpSettleApproval) {
			digests = append(digests, index)
		}
		if op.Kind == OpUse {
			uses = append(uses, index)
		}
	}
	switch choice := rnd.Intn(4); {
	case choice == 1 && len(digests) > 0:
		index := digests[rnd.Intn(len(digests))]
		out[index].Digest = "0" + out[index].Digest[1:]
		if out[index].Digest == ops[index].Digest {
			out[index].Digest = "1" + out[index].Digest[1:]
		}
		return out, "digest"
	case choice == 2 && len(uses) > 0:
		index := uses[rnd.Intn(len(uses))]
		out[index].Sequence++
		return out, "sequence"
	case choice == 3:
		index := rnd.Intn(len(ops))
		out[index].At = time.Time{}
		return out, "time"
	}
	index := rnd.Intn(len(ops))
	out = append(out[:index+1], ops[index:]...)
	return out, "duplicate"
}
