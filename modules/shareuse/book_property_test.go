package shareuse

import (
	"math/rand"
	"slices"
	"testing"
)

type modelKey struct {
	pool   string
	period int
	target string
}

type modelTake struct {
	pool    string
	version int
	targets []string
}

type model struct {
	takes     map[Consumer]modelTake
	keys      map[modelKey]Consumer
	proposals map[Consumer]string
}

func periodOf(version int) int { return version / 3 }

func (m *model) keysOf(take modelTake) []modelKey {
	out := []modelKey{}
	for _, target := range take.targets {
		out = append(out, modelKey{take.pool, periodOf(take.version), target})
	}
	return out
}

func (m *model) drop(consumer Consumer) {
	for _, key := range m.keysOf(m.takes[consumer]) {
		delete(m.keys, key)
	}
	delete(m.takes, consumer)
	delete(m.proposals, consumer)
}

func made(consumer Consumer, take modelTake, sequence uint64) []*Use {
	out := []*Use{}
	start := may.AddDate(0, periodOf(take.version), 0)
	for _, target := range take.targets {
		out = append(out, &Use{Pool: take.pool, Version: take.version, Start: start, End: start.AddDate(0, 1, 0), Target: target, Consumer: consumer, Sequence: sequence, Actor: "operator-1"})
	}
	return out
}

func (m *model) agrees(t *testing.T, b Book[Key]) {
	t.Helper()
	if err := b.Audit(valid); err != nil {
		t.Fatal(err)
	}
	if len(b.Keys) != len(m.keys) || len(b.Consumers) != len(m.takes) || len(b.Proposals) != len(m.proposals) {
		t.Fatalf("book %d/%d/%d, model %d/%d/%d", len(b.Keys), len(b.Consumers), len(b.Proposals), len(m.keys), len(m.takes), len(m.proposals))
	}
	for consumer, take := range m.takes {
		got, proposer, found := b.Of(consumer)
		if !found || proposer != m.proposals[consumer] || len(got) != len(take.targets) {
			t.Fatalf("%v: %v %q", consumer, got, proposer)
		}
		for index, use := range got {
			if use.Pool != take.pool || use.Version != take.version || use.Target != take.targets[index] {
				t.Fatalf("%v: %+v", consumer, use)
			}
			if holder, found := b.At(KeyOf(&use)); !found || holder.Consumer != consumer || m.keys[modelKey{take.pool, periodOf(take.version), use.Target}] != consumer {
				t.Fatalf("%v: the key of %s", consumer, use.Target)
			}
		}
	}
}

func TestBookAgainstAModel(t *testing.T) {
	rnd := rand.New(rand.NewSource(20312))
	consumers := []Consumer{{ChargeBasis, "c1"}, {ChargeBasis, "c2"}, {CostOfSale, "s1"}, {CostOfSale, "s2"}, {PoolBalance, "b1"}, {PoolBalance, "b2"}}
	actors := []string{"a", "b", "c"}
	reach := map[string]int{}
	for history := 0; history < 300; history++ {
		b := New(KeyOf)
		m := &model{takes: map[Consumer]modelTake{}, keys: map[modelKey]Consumer{}, proposals: map[Consumer]string{}}
		for step := 0; step < 40; step++ {
			op := rnd.Intn(6)
			consumer := consumers[rnd.Intn(len(consumers))]
			if op > 1 && rnd.Intn(4) > 0 {
				for _, held := range consumers {
					if _, found := m.takes[held]; found {
						consumer = held
						break
					}
				}
			}
			actor := actors[rnd.Intn(len(actors))]
			noted := rnd.Intn(6) > 0
			facts := Stranded{ConsumerMissing: rnd.Intn(6) > 0, ClaimsClear: rnd.Intn(6) > 0}
			held, holds := m.takes[consumer]
			proposer, proposed := m.proposals[consumer]
			switch op {
			case 0, 1:
				take := modelTake{pool: []string{"p1", "p2"}[rnd.Intn(2)], version: 1 + rnd.Intn(4)}
				for _, target := range []string{"t1", "t2", "t3", "t4"} {
					if rnd.Intn(3) == 0 {
						take.targets = append(take.targets, target)
					}
				}
				if len(take.targets) == 0 {
					take.targets = []string{"t2"}
				}
				if holds && rnd.Intn(2) == 0 {
					take = held
				}
				sequence, repeated, err := b.Repeat(consumer, take.pool, take.version, take.targets)
				if repeated != holds {
					t.Fatalf("repeat %v for a consumer that holds %v", repeated, holds)
				}
				if holds {
					same := held.pool == take.pool && held.version == take.version && slices.Equal(held.targets, take.targets)
					if same != (err == nil) || same && sequence != uint64(held.version) {
						t.Fatalf("repeat of %v: %v %d", held, err, sequence)
					}
					reach[map[bool]string{true: "repeat", false: "repeat/conflict"}[same]]++
					break
				}
				busy := false
				for _, key := range m.keysOf(take) {
					_, used := m.keys[key]
					busy = busy || used
				}
				uses := made(consumer, take, uint64(take.version))
				err = b.JudgeUse(uses)
				if busy != (err == ErrShareInUse) || !busy && err != nil {
					t.Fatalf("use %v over %v: %v", take, m.keys, err)
				}
				if busy {
					reach["use/share_in_use"]++
					break
				}
				if !noted {
					reach["use/not_noted"]++
					break
				}
				b.ApplyUse(uses)
				m.takes[consumer] = take
				for _, key := range m.keysOf(take) {
					m.keys[key] = consumer
				}
				reach["use"]++
			case 2:
				out, found := b.JudgeRelease(consumer, actor)
				if found != holds || out.Uses != nil || out.Reason != ConsumerEvent {
					t.Fatalf("release judged %v for %v", found, holds)
				}
				if !found || !noted {
					break
				}
				release := b.ApplyRelease(consumer, actor)
				if release.Proposer != proposer || release.Actor != actor || release.Approver != "" || len(release.Uses) != len(held.targets) {
					t.Fatalf("release %+v", release)
				}
				m.drop(consumer)
				reach["release"]++
			case 3:
				write, err := b.JudgePropose(consumer, facts, actor)
				var expected error
				switch {
				case !holds:
					expected = ErrNotFound
				case !facts.ConsumerMissing || !facts.ClaimsClear:
					expected = ErrNotStranded
				case proposed && proposer != actor:
					expected = ErrConflict
				}
				if err != expected || write != (expected == nil && !proposed) {
					t.Fatalf("propose: %v %v, want %v", write, err, expected)
				}
				if err == nil && proposed {
					reach["propose/repeat"]++
				}
				if write && noted {
					b.ApplyPropose(consumer, actor)
					m.proposals[consumer] = actor
					reach["propose"]++
				}
			case 4:
				write, err := b.JudgeCancel(consumer, actor)
				var expected error
				switch {
				case !holds:
					expected = ErrNotFound
				case proposed && proposer != actor:
					expected = ErrRejected
				}
				if err != expected || write != (expected == nil && proposed) {
					t.Fatalf("cancel: %v %v, want %v", write, err, expected)
				}
				if write && noted {
					b.ApplyCancel(consumer)
					delete(m.proposals, consumer)
					reach["cancel"]++
				}
			case 5:
				err := b.JudgeApprove(consumer, facts, actor)
				var expected error
				switch {
				case !holds:
					expected = ErrNotFound
				case !facts.ConsumerMissing || !facts.ClaimsClear:
					expected = ErrNotStranded
				case !proposed:
					expected = ErrRejected
				case proposer == actor:
					expected = ErrSelfApproval
				}
				if err != expected {
					t.Fatalf("approve: %v, want %v", err, expected)
				}
				if err != nil {
					reach["approve/"+err.Error()]++
					break
				}
				if !noted {
					break
				}
				release := b.ApplyApprove(consumer, actor)
				if release.Proposer != proposer || release.Approver != actor || release.Proposer == release.Approver || release.Reason != ConsumerMissing || len(release.Uses) != len(held.targets) {
					t.Fatalf("approval %+v", release)
				}
				m.drop(consumer)
				reach["approve"]++
			}
			m.agrees(t, b)
		}
	}
	floors := map[string]int{"use": 1500, "use/share_in_use": 400, "use/not_noted": 100, "repeat": 100, "repeat/conflict": 100, "release": 200, "propose": 200, "propose/repeat": 30, "cancel": 30,
		"approve": 100, "approve/" + ErrSelfApproval.Error(): 30, "approve/" + ErrRejected.Error(): 30, "approve/" + ErrNotStranded.Error(): 30, "approve/" + ErrNotFound.Error(): 30}
	for name, floor := range floors {
		if reach[name] < floor {
			t.Errorf("%s reached %d times, below %d", name, reach[name], floor)
		}
	}
	t.Log(reach)
}
