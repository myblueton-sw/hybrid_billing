package sharedpool

import (
	"fmt"
	"math/rand"
	"slices"
	"sort"
	"testing"
)

type mTake struct {
	pool     string
	version  int
	run      *mRun
	targets  []string
	sequence uint64
}

type mUses struct {
	keys      map[string]Consumer
	takes     map[Consumer]*mTake
	proposals map[Consumer]string
}

var consumers = []Consumer{{Kind: ChargeBasis, ID: "c1"}, {Kind: ChargeBasis, ID: "c2"}, {Kind: CostOfSale, ID: "s1"}, {Kind: PoolBalance, ID: "b1"}}

func useKey(spec Spec, target string) string {
	return fmt.Sprintf("%s|%d|%d|%s", spec.Pool, spec.PeriodStart.Unix(), spec.PeriodEnd.Unix(), target)
}

func (w *world) use(m *mUses, pool string, ref RunRef, targets []string, whole []string, consumer Consumer, stale bool) (Taken, error) {
	home, held := w.find(pool, ref.Version, ref.Run)
	if held == nil {
		return Taken{}, ErrNotFound
	}
	if consumer.Kind == PoolBalance {
		targets = whole
	}
	if take := m.takes[consumer]; take != nil {
		if take.pool != pool || take.version != ref.Version || !slices.Equal(take.targets, targets) || take.run != held {
			return Taken{}, ErrConflict
		}
		return Taken{Version: ref.Version, Run: ref.Run, Sequence: take.sequence}, nil
	}
	if held.state != Published || held.spec.Purpose != Chargeback {
		return Taken{}, ErrRejected
	}
	if stale {
		return Taken{}, ErrEvidenceStale
	}
	bearers := map[string]Bearer{}
	for _, weight := range held.all() {
		bearers[weight.Target] = weight.Bearer
	}
	for _, target := range targets {
		bearer, found := bearers[target]
		if !slices.Contains(whole, target) || consumer.Kind != PoolBalance && (!found || bearer != Organization) {
			return Taken{}, ErrRejected
		}
	}
	for _, target := range targets {
		if _, used := m.keys[useKey(home.spec, target)]; used {
			return Taken{}, ErrShareInUse
		}
	}
	for _, target := range targets {
		m.keys[useKey(home.spec, target)] = consumer
	}
	m.takes[consumer] = &mTake{pool: pool, version: ref.Version, run: held, targets: targets, sequence: w.sequence[pool]}
	held.active += len(targets)
	return Taken{Version: ref.Version, Run: ref.Run, Sequence: w.sequence[pool]}, nil
}

func (w *world) drop(m *mUses, consumer Consumer) int {
	take := m.takes[consumer]
	if take == nil {
		return 0
	}
	spec := w.pools[take.pool][take.version].spec
	for _, target := range take.targets {
		delete(m.keys, useKey(spec, target))
	}
	take.run.active -= len(take.targets)
	delete(m.takes, consumer)
	delete(m.proposals, consumer)
	return len(take.targets)
}

func (g *generator) wholeOf(at address) []string {
	g.r.mu.Lock()
	defer g.r.mu.Unlock()
	return g.r.workspaces["ws1"][at.pool].versions[at.version].runs[at.run].whole()
}

func (g *generator) useStep() {
	rnd, m := g.rnd, g.uses
	consumer := consumers[rnd.Intn(len(consumers))]
	switch choice := rnd.Intn(10); {
	case choice < 6:
		var at address
		var held *mRun
		for _, other := range g.order {
			if _, made := g.w.find(other.pool, other.version, other.run); made.spec.Purpose == Chargeback && (made.state == Published || rnd.Intn(4) == 0) {
				at, held = other, made
				if rnd.Intn(2) == 0 {
					break
				}
			}
		}
		if held == nil {
			return
		}
		ref := RunRef{Version: at.version, Run: at.run}
		if take := m.takes[consumer]; take != nil && rnd.Intn(2) == 0 {
			ref = RunRef{Version: take.version, Run: take.run.spec.ID}
			at = address{take.pool, take.version, take.run.spec.ID}
		}
		whole := g.wholeOf(at)
		var targets []string
		if consumer.Kind != PoolBalance {
			for _, weight := range held.all() {
				if rnd.Intn(3) == 0 {
					targets = append(targets, weight.Target)
				}
			}
			if rnd.Intn(8) == 0 {
				targets = append(targets, g.pick(residualID, "zz"))
			}
			if len(targets) == 0 {
				targets = []string{g.pick("t0", "t1")}
			}
			sort.Strings(targets)
			targets = slices.Compact(targets)
			if take := m.takes[consumer]; take != nil && rnd.Intn(2) == 0 {
				targets = slices.Clone(take.targets)
			}
		}
		stale := rnd.Intn(8) == 0
		taken, err := g.r.UseShares("ws1", at.pool, ref, targets, consumer, stale, "operator-1")
		want, wantErr := g.w.use(m, at.pool, ref, targets, whole, consumer, stale)
		g.same("use", at, err, wantErr)
		if taken != want {
			g.t.Fatalf("seed %d %v: took %+v, the model %+v", g.seed, at, taken, want)
		}
	case choice < 8:
		release, err := g.r.ReleaseShares("ws1", consumer, "server")
		count := g.w.drop(m, consumer)
		g.same("release", consumer, err, nil)
		if len(release.Uses) != count || release.Reason != ConsumerEvent {
			g.t.Fatalf("seed %d: released %+v, the model %d", g.seed, release, count)
		}
	default:
		for _, other := range consumers {
			if _, held := m.takes[other]; held && rnd.Intn(4) > 0 {
				consumer = other
				break
			}
		}
		facts := Stranded{ConsumerMissing: rnd.Intn(6) > 0, ClaimsClear: rnd.Intn(6) > 0}
		actor := g.pick("a", "b")
		if proposer, proposed := m.proposals[consumer]; proposed && rnd.Intn(4) > 0 {
			actor = map[string]string{"a": "b", "b": "a"}[proposer]
		}
		_, held := m.takes[consumer]
		proposer, proposed := m.proposals[consumer]
		stranded := facts.ConsumerMissing && facts.ClaimsClear
		if rnd.Intn(2) == 0 {
			var want error
			switch {
			case !held:
				want = ErrNotFound
			case !stranded:
				want = ErrNotStranded
			case proposed && proposer != actor:
				want = ErrConflict
			}
			g.same("propose-release", consumer, g.r.ProposeRelease("ws1", consumer, facts, actor), want)
			if want == nil {
				m.proposals[consumer] = actor
			}
			return
		}
		var want error
		switch {
		case !held:
			want = ErrNotFound
		case !stranded:
			want = ErrNotStranded
		case !proposed:
			want = ErrRejected
		case proposer == actor:
			want = ErrSelfApproval
		}
		release, err := g.r.ApproveRelease("ws1", consumer, facts, actor)
		g.same("approve-release", consumer, err, want)
		if want == nil {
			if count := g.w.drop(m, consumer); len(release.Uses) != count || release.Proposer != proposer || release.Approver != actor || proposer == actor || release.Reason != ConsumerMissing {
				g.t.Fatalf("seed %d: approved %+v, the model %d by %s", g.seed, release, count, proposer)
			}
		}
	}
}

func (g *generator) auditUses() {
	g.r.mu.Lock()
	err := g.r.auditUses()
	g.r.mu.Unlock()
	if err != nil {
		g.t.Fatalf("seed %d: %v", g.seed, err)
	}
	for _, at := range g.order {
		_, held := g.w.find(at.pool, at.version, at.run)
		uses, err := g.r.Uses("ws1", at.pool, at.version, at.run)
		if err != nil || len(uses) != held.active {
			g.t.Fatalf("seed %d %v: %d uses %v, the model %d", g.seed, at, len(uses), err, held.active)
		}
		if held.active > 0 {
			g.once("in-use", at)
			home, _ := g.w.find(at.pool, at.version, at.run)
			billed, err := g.r.Chargeback("ws1", at.pool, home.spec.PeriodStart, home.spec.PeriodEnd)
			if err != nil || billed.Version != at.version || billed.Run != at.run || held.state != Published {
				g.t.Fatalf("seed %d %v: a used run is not the chargeback of its period: %+v %v", g.seed, at, billed, err)
			}
		}
	}
	for consumer, take := range g.uses.takes {
		got, proposer, err := g.r.UseOf("ws1", consumer)
		if err != nil || len(got) != len(take.targets) || proposer != g.uses.proposals[consumer] {
			g.t.Fatalf("seed %d %v: %v %q %v", g.seed, consumer, got, proposer, err)
		}
	}
}

type sRun struct {
	ref    RunRef
	period int
	state  State
	active int
}

type sModel struct {
	runs      []*sRun
	charged   map[int]*sRun
	keys      map[string]Consumer
	takes     map[Consumer][]string
	held      map[Consumer]*sRun
	proposals map[Consumer]string
}

func (m *sModel) drop(consumer Consumer) int {
	targets := m.takes[consumer]
	for _, target := range targets {
		delete(m.keys, fmt.Sprint(m.held[consumer].period, target))
	}
	if held := m.held[consumer]; held != nil {
		held.active -= len(targets)
	}
	delete(m.takes, consumer)
	delete(m.held, consumer)
	delete(m.proposals, consumer)
	return len(targets)
}

func TestUsesHoldTheirRunAgainstWithdrawAndSupersede(t *testing.T) {
	reached := map[string]int{}
	whole := []string{residualID, "a", "b", "m"}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		h := newHarness(t, func(l *Limits) { l.Runs = 12 })
		h.pool(capped(1, 10, "100", ""))
		h.pool(capped(2, 10, "200", ""))
		h.pool(capped(3, 11, "300", ""))
		m := &sModel{charged: map[int]*sRun{}, keys: map[string]Consumer{}, takes: map[Consumer][]string{}, held: map[Consumer]*sRun{}, proposals: map[Consumer]string{}}
		pick := func(state State) *sRun {
			var out []*sRun
			for _, held := range m.runs {
				if held.state == state {
					out = append(out, held)
				}
			}
			if len(out) == 0 {
				return nil
			}
			return out[rnd.Intn(len(out))]
		}
		for step := 0; step < 40; step++ {
			consumer := consumers[rnd.Intn(len(consumers))]
			switch choice := rnd.Intn(12); {
			case choice < 2:
				version := 1 + rnd.Intn(3)
				id := fmt.Sprintf("r%d", len(m.runs))
				if len(m.runs) >= 24 {
					break
				}
				h.sealedRun(version, id, Chargeback, w("a", Organization, "2"), w("b", Organization, "1"), w("m", MSP, "1"))
				h.approved(version, id)
				m.runs = append(m.runs, &sRun{ref: RunRef{Version: version, Run: id}, period: map[int]int{1: 10, 2: 10, 3: 11}[version], state: Sealed})
			case choice < 4:
				held := pick(Sealed)
				if held == nil {
					break
				}
				view := h.view(held.ref.Version, held.ref.Run)
				approval := Approval{Approver: "reviewer", Digest: view.Review.Digest}
				current := m.charged[held.period]
				if current != nil && rnd.Intn(5) > 0 {
					approval.Supersedes = current.ref
				}
				var want error
				switch {
				case current != nil && approval.Supersedes == (RunRef{}):
					want = ErrChargebackOverlap
				case current != nil && current.active > 0:
					want = ErrShareInUse
				}
				_, err := h.r.Publish("ws1", "shared-1", held.ref.Version, held.ref.Run, approval)
				if err != want {
					t.Fatalf("seed %d: publish %v: %v, want %v", seed, held.ref, err, want)
				}
				reached["publish/"+kindOf(err)]++
				if want == nil {
					if current != nil {
						current.state = Withdrawn
						reached["superseded"]++
					}
					held.state, m.charged[held.period] = Published, held
				}
			case choice < 5:
				held := pick(Published)
				if held == nil {
					break
				}
				var want error
				if held.active > 0 {
					want = ErrShareInUse
				}
				err := h.r.Withdraw("ws1", "shared-1", held.ref.Version, held.ref.Run, ByOperator, "operator-1")
				if err != want {
					t.Fatalf("seed %d: withdraw %v: %v, want %v", seed, held.ref, err, want)
				}
				reached["withdraw/"+kindOf(err)]++
				if want == nil {
					held.state = Withdrawn
					delete(m.charged, held.period)
				}
			case choice < 9:
				held := pick(Published)
				if held == nil || rnd.Intn(6) == 0 {
					held = pick(State([]string{"sealed", "withdrawn"}[rnd.Intn(2)]))
				}
				if previous := m.held[consumer]; previous != nil && rnd.Intn(3) == 0 {
					held = previous
				}
				if held == nil {
					break
				}
				var targets []string
				if consumer.Kind != PoolBalance {
					for _, target := range []string{"a", "b", "m"} {
						if rnd.Intn(2) == 0 {
							targets = append(targets, target)
						}
					}
					if len(targets) == 0 {
						targets = []string{"a"}
					}
					if previous := m.takes[consumer]; previous != nil && rnd.Intn(2) == 0 {
						targets = previous
					}
				}
				stale := rnd.Intn(8) == 0
				_, err := h.r.UseShares("ws1", "shared-1", held.ref, targets, consumer, stale, "operator-1")
				stated := targets
				if consumer.Kind == PoolBalance {
					stated = whole
				}
				var want error
				switch {
				case m.takes[consumer] != nil:
					if !slices.Equal(m.takes[consumer], stated) || m.held[consumer] != held {
						want = ErrConflict
					}
				case held.state != Published:
					want = ErrRejected
				case stale:
					want = ErrEvidenceStale
				case consumer.Kind != PoolBalance && slices.Contains(stated, "m"):
					want = ErrRejected
				default:
					for _, target := range stated {
						if _, used := m.keys[fmt.Sprint(held.period, target)]; used {
							want = ErrShareInUse
						}
					}
				}
				if err != want {
					t.Fatalf("seed %d: use %v of %v by %v: %v, want %v", seed, stated, held.ref, consumer, err, want)
				}
				reached["use/"+kindOf(err)]++
				if want == nil && m.takes[consumer] == nil {
					for _, target := range stated {
						m.keys[fmt.Sprint(held.period, target)] = consumer
					}
					m.takes[consumer], m.held[consumer] = stated, held
					held.active += len(stated)
				}
			case choice < 10:
				release, err := h.r.ReleaseShares("ws1", consumer, "server")
				if count := m.drop(consumer); err != nil || len(release.Uses) != count {
					t.Fatalf("seed %d: release %+v %v, the model %d", seed, release, err, count)
				}
				reached["release"]++
			default:
				if m.takes[consumer] == nil {
					break
				}
				proposer, proposed := m.proposals[consumer]
				if !proposed {
					proposer = []string{"a", "b"}[rnd.Intn(2)]
					if err := h.r.ProposeRelease("ws1", consumer, gone, proposer); err != nil {
						t.Fatal(err)
					}
					m.proposals[consumer] = proposer
					break
				}
				actor := []string{"a", "b"}[rnd.Intn(2)]
				release, err := h.r.ApproveRelease("ws1", consumer, gone, actor)
				if actor == proposer {
					if err != ErrSelfApproval {
						t.Fatal(err)
					}
					reached["approve-release/self_approval"]++
					break
				}
				if count := m.drop(consumer); err != nil || len(release.Uses) != count || release.Proposer != proposer || release.Approver != actor {
					t.Fatalf("seed %d: approve %+v %v", seed, release, err)
				}
				reached["approve-release/ok"]++
			}
			h.audited()
			for _, held := range m.runs {
				if got := h.active(held.ref.Version, held.ref.Run); got != held.active {
					t.Fatalf("seed %d: %v holds %d, the model %d", seed, held.ref, got, held.active)
				}
				if held.active > 0 {
					reached["in-use"]++
				}
			}
			for period, held := range m.charged {
				if run, _ := h.billed(period); run != held.ref.Run {
					t.Fatalf("seed %d: chargeback of %d is %s, the model %v", seed, period, run, held.ref)
				}
			}
		}
	}
	for key, floor := range map[string]int{"superseded": 150, "publish/" + kindOf(ErrShareInUse): 150, "publish/" + kindOf(ErrChargebackOverlap): 50, "withdraw/ok": 50, "withdraw/" + kindOf(ErrShareInUse): 150,
		"use/ok": 500, "use/" + kindOf(ErrShareInUse): 100, "use/" + kindOf(ErrEvidenceStale): 30, "use/" + kindOf(ErrRejected): 100, "use/" + kindOf(ErrConflict): 50, "in-use": 1000, "release": 300, "approve-release/ok": 30, "approve-release/self_approval": 30} {
		if reached[key] < floor {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], floor)
		}
	}
	t.Log(reached)
}
