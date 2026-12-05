package sharedpool

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var errorKinds = []error{ErrSelfApproval, ErrPrerequisiteFailed, ErrRunUnreviewed, ErrReviewStale, ErrChargebackOverlap, ErrShareInUse, ErrEvidenceStale, ErrNotStranded, ErrStepsDoNotAddUp, ErrInvalid, ErrNotFound, ErrConflict, ErrRejected, ErrLimit, ErrSelfCheck}

func kindOf(err error) string {
	if err == nil {
		return "ok"
	}
	for _, kind := range errorKinds {
		if errors.Is(err, kind) {
			if _, reason, found := strings.Cut(kind.Error(), ": "); found {
				return reason
			}
			return kind.Error()[:12]
		}
	}
	return "other"
}

func ratOf(text string) *big.Rat {
	value, read := new(big.Rat).SetString(text)
	if !read {
		panic(text)
	}
	return value
}

type mRun struct {
	spec      RunSpec
	state     State
	judged    bool
	published bool
	chunks    map[int][]Weight
	hold      string
	starter   string
	writers   map[string]bool
	pending   *Alternative
	order     []Alternative
	review    *Review
	approval  Approval
	reason    WithdrawReason
	plan      [][]Weight
	active    int
}

type mVersion struct {
	spec     Spec
	opener   string
	approver string
	runs     map[string]*mRun
}

type world struct {
	limits   Limits
	pools    map[string]map[int]*mVersion
	sequence map[string]uint64
}

func specKey(s Spec) string {
	return fmt.Sprintf("%s|%d|%d|%s|%s|%s|%s|%s", s.Currency, s.PeriodStart.Unix(), s.PeriodEnd.Unix(), s.Amount, s.Quantum, s.Capacity, s.Denominator, s.ResidualBearer)
}

func chunkKey(weights []Weight) string {
	sorted := append([]Weight(nil), weights...)
	sort.Slice(sorted, func(a, b int) bool { return sorted[a].Target < sorted[b].Target })
	return fmt.Sprint(sorted)
}

var formed = map[string]bool{"": true, "0": true, "1": true, "2": true, "3.5": true, "60": true, "40": true, "0.0": true, "100": true, "7": true, "1000000": true, "12.5": true, "-1": false, "x": false}

func (w *world) open(spec Spec, actor string) error {
	amount, read := new(big.Rat).SetString(spec.Amount)
	quanta := map[string]bool{"1": true, "0.1": true, "0.01": true}
	if spec.Version < 1 || !spec.PeriodStart.Before(spec.PeriodEnd) || !read || !quanta[spec.Quantum] || !new(big.Rat).Quo(amount, ratOf(spec.Quantum)).IsInt() || !spec.ResidualBearer.residual() ||
		(spec.Denominator != ByCapacity && spec.Denominator != ByAmount && spec.Denominator != ByWeights) || (spec.Denominator == ByCapacity) != (spec.Capacity != "") {
		return ErrInvalid
	}
	if spec.Capacity != "" && ratOf(spec.Capacity).Sign() <= 0 {
		return ErrInvalid
	}
	versions := w.pools[spec.Pool]
	if held := versions[spec.Version]; held != nil {
		if specKey(held.spec) != specKey(spec) || held.opener != actor {
			return ErrConflict
		}
		return nil
	}
	if versions == nil && len(w.pools) >= w.limits.Pools || len(versions) >= w.limits.Versions {
		return ErrLimit
	}
	if versions == nil {
		versions = map[int]*mVersion{}
		w.pools[spec.Pool] = versions
	}
	versions[spec.Version] = &mVersion{spec: spec, opener: actor, runs: map[string]*mRun{}}
	w.sequence[spec.Pool]++
	return nil
}

func (w *world) find(pool string, version int, id string) (*mVersion, *mRun) {
	held := w.pools[pool][version]
	if held == nil {
		return nil, nil
	}
	return held, held.runs[id]
}

func (w *world) approve(pool string, version int, actor string) error {
	home := w.pools[pool][version]
	switch {
	case home == nil:
		return ErrNotFound
	case home.approver != "" && home.approver != actor:
		return ErrConflict
	case home.approver != "":
		return nil
	case actor == home.opener:
		return ErrSelfApproval
	}
	home.approver = actor
	w.sequence[pool]++
	return nil
}

func (w *world) start(pool string, version int, spec RunSpec, actor string) (State, error) {
	if (spec.Purpose != Showback && spec.Purpose != Simulation && spec.Purpose != Chargeback) || spec.Chunks < 1 {
		return "", ErrInvalid
	}
	home, held := w.find(pool, version, spec.ID)
	if home == nil {
		return "", ErrNotFound
	}
	if spec.Chunks > w.limits.Chunks {
		return "", ErrLimit
	}
	if held != nil {
		if !held.spec.same(spec) || held.starter != actor {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if spec.Purpose != Simulation && home.approver == "" {
		return "", ErrPrerequisiteFailed
	}
	if len(home.runs) >= w.limits.Runs {
		return "", ErrLimit
	}
	home.runs[spec.ID] = &mRun{spec: spec, state: Staging, chunks: map[int][]Weight{}, starter: actor, writers: map[string]bool{}}
	w.sequence[pool]++
	return Staging, nil
}

func (w *world) stage(pool string, version int, id string, position int, weights []Weight, actor string) (State, error) {
	if position < 1 || len(weights) == 0 {
		return "", ErrInvalid
	}
	if len(weights) > w.limits.ChunkWeights {
		return "", ErrLimit
	}
	seen := map[string]bool{}
	for _, weight := range weights {
		if seen[weight.Target] || weight.Target[0] == ':' || !weight.Bearer.known() || !formed[weight.Weight] {
			return "", ErrInvalid
		}
		seen[weight.Target] = true
	}
	_, held := w.find(pool, version, id)
	if held == nil {
		return "", ErrNotFound
	}
	if earlier, staged := held.chunks[position]; staged {
		if chunkKey(earlier) != chunkKey(weights) {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.state != Staging || position > held.spec.Chunks {
		return "", ErrRejected
	}
	count := 0
	for _, other := range held.chunks {
		count += len(other)
		for _, weight := range other {
			if seen[weight.Target] {
				return "", ErrRejected
			}
		}
	}
	if count+len(weights) > w.limits.Targets {
		return "", ErrLimit
	}
	held.chunks[position] = append([]Weight(nil), weights...)
	held.writers[actor] = true
	w.sequence[pool]++
	return held.state, nil
}

func (held *mRun) all() []Weight {
	var out []Weight
	for _, part := range held.chunks {
		out = append(out, part...)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Target < out[b].Target })
	return out
}

func (w *world) seal(pool string, version int, id string) (State, error) {
	home, held := w.find(pool, version, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.judged {
		return held.state, nil
	}
	if held.state != Staging || len(held.chunks) != held.spec.Chunks {
		return "", ErrRejected
	}
	sum := new(big.Rat)
	unknown := false
	for _, weight := range held.all() {
		if weight.Weight == "" {
			unknown = true
			continue
		}
		sum.Add(sum, ratOf(weight.Weight))
	}
	held.judged, held.state = true, Sealed
	denominator := denominatorOf(home.spec, sum)
	switch {
	case unknown:
		held.state, held.hold = Held, WeightNotKnown
	case denominator.Sign() == 0:
		held.state, held.hold = Held, ZeroDenominator
	case home.spec.Denominator == ByCapacity && sum.Cmp(denominator) > 0:
		held.state, held.hold = Held, OverCapacity
	case home.spec.Denominator == ByAmount && sum.Cmp(denominator) != 0:
		held.state, held.hold = Held, AttributionMismatch
	}
	w.sequence[pool]++
	return held.state, nil
}

func denominatorOf(spec Spec, sum *big.Rat) *big.Rat {
	switch spec.Denominator {
	case ByCapacity:
		return ratOf(spec.Capacity)
	case ByAmount:
		return ratOf(spec.Amount)
	}
	return new(big.Rat).Set(sum)
}

func floorShare(amount, weight, denominator, quantum *big.Rat) *big.Rat {
	units := new(big.Rat).Quo(new(big.Rat).Mul(amount, weight), new(big.Rat).Mul(denominator, quantum))
	whole := new(big.Int).Quo(units.Num(), units.Denom())
	return new(big.Rat).Mul(new(big.Rat).SetInt(whole), quantum)
}

func (w *world) propose(pool string, version int, id string, settlement Settlement, actor string) (State, error) {
	if settlement.Reference == "" || !settlement.Bearer.residual() {
		return "", ErrInvalid
	}
	home, held := w.find(pool, version, id)
	if held == nil {
		return "", ErrNotFound
	}
	proposed := Alternative{Settlement: settlement, Proposer: actor}
	if held.pending != nil {
		if *held.pending != proposed {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.state != Held || held.hold != ZeroDenominator || settlement.Step != "" || settlement.Deviation != (settlement.Bearer != home.spec.ResidualBearer) {
		return "", ErrRejected
	}
	held.pending = &proposed
	w.sequence[pool]++
	return held.state, nil
}

func (w *world) settle(pool string, version int, id string, actor string) (State, error) {
	_, held := w.find(pool, version, id)
	switch {
	case held == nil:
		return "", ErrNotFound
	case held.pending == nil && len(held.order) > 0 && held.order[len(held.order)-1].Approver == actor:
		return held.state, nil
	case held.pending == nil:
		return "", ErrRejected
	case held.pending.Proposer == actor:
		return "", ErrSelfApproval
	}
	approved := *held.pending
	approved.Approver = actor
	held.state, held.pending, held.order = Sealed, nil, append(held.order, approved)
	w.sequence[pool]++
	return Sealed, nil
}

func (held *mRun) involves(home *mVersion, actor string) bool {
	if actor == home.opener || actor == held.starter || held.writers[actor] {
		return true
	}
	for _, settled := range held.order {
		if settled.Proposer == actor {
			return true
		}
	}
	return false
}

func (w *world) review(pool string, version int, id string, actor, digest string) error {
	home, held := w.find(pool, version, id)
	switch {
	case held == nil:
		return ErrNotFound
	case held.state != Sealed || held.spec.Purpose != Chargeback:
		return ErrRejected
	case held.involves(home, actor):
		return ErrSelfApproval
	}
	made := Review{Run: id, Digest: digest, Reviewer: actor}
	if held.review == nil || *held.review != made {
		held.review = &made
		w.sequence[pool]++
	}
	return nil
}

func (w *world) charged(pool string) []*mRun {
	var out []*mRun
	for _, home := range w.pools[pool] {
		for _, held := range home.runs {
			if held.state == Published && held.spec.Purpose == Chargeback {
				out = append(out, held)
			}
		}
	}
	return out
}

func (w *world) versionOf(pool string, target *mRun) *mVersion {
	for _, home := range w.pools[pool] {
		for _, held := range home.runs {
			if held == target {
				return home
			}
		}
	}
	return nil
}

func (w *world) publish(pool string, version int, id string, approval Approval, digest string) (State, error) {
	named := approval.Supersedes != RunRef{}
	if approval.Approver == "" {
		return "", ErrInvalid
	}
	home, held := w.find(pool, version, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.published {
		if held.approval != approval {
			return "", ErrConflict
		}
		return held.state, nil
	}
	charged := held.spec.Purpose == Chargeback
	if held.state != Sealed || !charged && (approval.Digest != "" || named) {
		return "", ErrRejected
	}
	if held.spec.Purpose != Simulation && home.approver == "" {
		return "", ErrPrerequisiteFailed
	}
	var replaced *mRun
	if charged {
		switch {
		case held.involves(home, approval.Approver):
			return "", ErrSelfApproval
		case held.review == nil:
			return "", ErrRunUnreviewed
		case held.review.Digest != approval.Digest || held.review.Digest != digest:
			return "", ErrReviewStale
		}
		for _, other := range w.charged(pool) {
			against := w.versionOf(pool, other).spec
			if !home.spec.PeriodStart.Before(against.PeriodEnd) || !against.PeriodStart.Before(home.spec.PeriodEnd) {
				continue
			}
			if !named || against.Version != approval.Supersedes.Version || other.spec.ID != approval.Supersedes.Run || !against.PeriodStart.Equal(home.spec.PeriodStart) || !against.PeriodEnd.Equal(home.spec.PeriodEnd) {
				return "", ErrChargebackOverlap
			}
			replaced = other
		}
		if named && replaced == nil {
			return "", ErrRejected
		}
		if replaced != nil && replaced.active > 0 {
			return "", ErrShareInUse
		}
	}
	if replaced != nil {
		replaced.state, replaced.reason = Withdrawn, Superseded
		w.sequence[pool]++
	}
	held.state, held.published, held.approval = Published, true, approval
	w.sequence[pool]++
	return Published, nil
}

func (w *world) withdraw(pool string, version int, id string, reason WithdrawReason) error {
	if reason != EnteredInError && reason != ByOperator {
		return ErrInvalid
	}
	_, held := w.find(pool, version, id)
	switch {
	case held == nil:
		return ErrNotFound
	case held.state == Withdrawn && held.reason != reason:
		return ErrConflict
	case held.state == Withdrawn:
		return nil
	case held.active > 0:
		return ErrShareInUse
	}
	held.state, held.reason = Withdrawn, reason
	w.sequence[pool]++
	return nil
}

type span struct{ from, to time.Time }

func spans() []span {
	october, november := month(10)
	_, december := month(11)
	return []span{{october, november}, {november, december}, {october.Add(15 * day), november.Add(15 * day)}, {october.Add(-30 * day), october}}
}

type generator struct {
	t       *testing.T
	rnd     *rand.Rand
	r       *Registry
	w       *world
	seed    int64
	reached map[string]int
	counted map[string]bool
	order   []address
	uses    *mUses
}

type address struct {
	pool    string
	version int
	run     string
}

func (g *generator) pick(options ...string) string { return options[g.rnd.Intn(len(options))] }

func (g *generator) once(key string, where any) {
	if mark := fmt.Sprint(key, "|", g.seed, "|", where); !g.counted[mark] {
		g.counted[mark] = true
		g.reached[key]++
	}
}

func (g *generator) same(what string, where any, got, want error) {
	g.t.Helper()
	if got != want {
		g.t.Fatalf("seed %d %s %v: the registry said %v, the model %v", g.seed, what, where, got, want)
	}
	if want == nil {
		g.reached[what+"/ok"]++
		return
	}
	g.once(what+"/"+kindOf(want), where)
}

func (g *generator) checkShares(at address) {
	t := g.t
	home, held := g.w.find(at.pool, at.version, at.run)
	var shares []Share
	for after := ""; ; {
		page, err := g.r.Shares("ws1", at.pool, at.version, at.run, after, 3)
		if err != nil || page.Purpose != held.spec.Purpose || page.State != held.state || page.Sequence != g.w.sequence[at.pool] {
			t.Fatalf("seed %d %v: %+v %v", g.seed, at, page, err)
		}
		shares = append(shares, page.Items...)
		if !page.More {
			break
		}
		after = page.Items[len(page.Items)-1].Target
	}
	staged := held.all()
	amount, quantum := ratOf(home.spec.Amount), ratOf(home.spec.Quantum)
	sum := new(big.Rat)
	for _, weight := range staged {
		sum.Add(sum, ratOf(weight.Weight))
	}
	denominator := denominatorOf(home.spec, sum)
	residualWeight := new(big.Rat).Sub(denominator, sum)
	settled := len(held.order) > 0
	if len(shares) != len(staged)+1 {
		t.Fatalf("seed %d %v: %d shares for %d targets and the residual", g.seed, at, len(shares), len(staged))
	}
	classes := map[Bearer]*big.Rat{}
	total, others := new(big.Rat), new(big.Rat)
	residual := ""
	index := 0
	type pair struct{ weight, amount *big.Rat }
	var pairs []pair
	for position, share := range shares {
		if position > 0 && shares[position-1].Target >= share.Target {
			t.Fatalf("seed %d %v: shares out of order", g.seed, at)
		}
		value := ratOf(share.Amount)
		if classes[share.Bearer] == nil {
			classes[share.Bearer] = new(big.Rat)
		}
		classes[share.Bearer].Add(classes[share.Bearer], value)
		total.Add(total, value)
		weight := new(big.Rat)
		if share.Residual {
			residual = share.Amount
			bearer := home.spec.ResidualBearer
			weight.Set(residualWeight)
			if settled {
				bearer = held.order[len(held.order)-1].Bearer
				weight.SetInt64(0)
			}
			if share.Target != residualID || share.Bearer != bearer || ratOf(share.Weight).Cmp(weight) != 0 {
				t.Fatalf("seed %d %v: residual %+v", g.seed, at, share)
			}
		} else {
			others.Add(others, value)
			if index >= len(staged) || share.Target != staged[index].Target || share.Bearer != staged[index].Bearer || share.Weight != staged[index].Weight {
				t.Fatalf("seed %d %v: share %+v against what was staged", g.seed, at, share)
			}
			weight = ratOf(staged[index].Weight)
			index++
		}
		if !new(big.Rat).Quo(value, quantum).IsInt() || value.Sign() < 0 {
			t.Fatalf("seed %d %v: a share of %s at quantum %s", g.seed, at, share.Amount, home.spec.Quantum)
		}
		if settled {
			if (share.Residual && value.Cmp(amount) != 0) || (!share.Residual && value.Sign() != 0) {
				t.Fatalf("seed %d %v: a settled share %+v", g.seed, at, share)
			}
			continue
		}
		exact := new(big.Rat).Mul(amount, new(big.Rat).Quo(weight, denominator))
		if share.Residual {
			bound := new(big.Rat).Mul(big.NewRat(int64(len(staged)), 1), quantum)
			over := new(big.Rat).Sub(value, exact)
			if over.Sign() < 0 || over.Cmp(bound) >= 0 {
				t.Fatalf("seed %d %v: I5: residual %s, exact %s, n %d", g.seed, at, share.Amount, exact.FloatString(6), len(staged))
			}
			if over.Cmp(quantum) >= 0 {
				g.reached["leftover"]++
			}
		} else {
			if value.Cmp(floorShare(amount, weight, denominator, quantum)) != 0 || value.Cmp(exact) > 0 || (weight.Sign() == 0 && value.Sign() != 0) {
				t.Fatalf("seed %d %v: P3: share %s is not the floor of %s", g.seed, at, share.Amount, exact.FloatString(6))
			}
			for _, other := range pairs {
				if order := other.weight.Cmp(weight); order > 0 && other.amount.Cmp(value) < 0 || order < 0 && other.amount.Cmp(value) > 0 {
					t.Fatalf("seed %d %v: a larger weight has a smaller share", g.seed, at)
				}
			}
			pairs = append(pairs, pair{weight, value})
		}
	}
	whole := new(big.Rat).Set(others)
	whole.Add(whole, ratOf(residual))
	if total.Cmp(amount) != 0 || whole.Cmp(amount) != 0 || residual == "" {
		t.Fatalf("seed %d %v: the shares add up to %s of %s", g.seed, at, total.FloatString(4), home.spec.Amount)
	}
	view, err := g.r.Run("ws1", at.pool, at.version, at.run)
	if err != nil || len(view.ByBearer) != len(classes) || view.Residual != residual {
		t.Fatalf("seed %d %v: %+v %v", g.seed, at, view, err)
	}
	for class, want := range classes {
		if ratOf(view.ByBearer[class]).Cmp(want) != 0 {
			t.Fatalf("seed %d %v: the sum of %s is %s, the shares read add up to %s", g.seed, at, class, view.ByBearer[class], want.FloatString(4))
		}
	}
	wantReason := map[bool]string{true: BelowCapacity, false: Rounding}[residualWeight.Sign() > 0]
	if settled {
		wantReason = RecordedAlternative
	}
	if view.ResidualReason != wantReason {
		t.Fatalf("seed %d %v: residual reason %q", g.seed, at, view.ResidualReason)
	}
	g.once("residual/"+wantReason, at)
	if sum.Sign() == 0 || settled {
		if others.Sign() != 0 || ratOf(residual).Cmp(amount) != 0 {
			t.Fatalf("seed %d %v: P9: organisations of no weight received %s", g.seed, at, others.FloatString(4))
		}
		g.once("p9", at)
	}
	if settled {
		return
	}
	other, err := NewRegistry(Limits{Pools: 1, Versions: 1, Runs: 1, Chunks: len(staged), ChunkWeights: len(staged), Targets: len(staged), Page: 3, MaxPeriod: 40 * day, Intermediate: 40}, profileOf(t, 12, 4, 40), func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	if err := other.OpenPool(home.spec, "opener"); err != nil {
		t.Fatal(err)
	}
	shuffled := append([]Weight(nil), staged...)
	g.rnd.Shuffle(len(shuffled), func(a, b int) { shuffled[a], shuffled[b] = shuffled[b], shuffled[a] })
	cuts := 1 + g.rnd.Intn(len(shuffled))
	if _, err := other.StartRun("ws1", at.pool, at.version, RunSpec{ID: "again", Purpose: Simulation, Chunks: cuts}, "starter"); err != nil {
		t.Fatal(err)
	}
	for position := cuts; position >= 1; position-- {
		first, last := (position-1)*len(shuffled)/cuts, position*len(shuffled)/cuts
		if _, err := other.StageChunk("ws1", at.pool, at.version, "again", position, shuffled[first:last], "starter"); err != nil {
			t.Fatal(err)
		}
	}
	if state, err := other.Seal("ws1", at.pool, at.version, "again", "starter"); err != nil || state != Sealed {
		t.Fatal(state, err)
	}
	if _, err := other.Publish("ws1", at.pool, at.version, "again", shown); err != nil {
		t.Fatal(err)
	}
	var again []Share
	for after := ""; ; {
		page, err := other.Shares("ws1", at.pool, at.version, "again", after, 3)
		if err != nil {
			t.Fatal(err)
		}
		again = append(again, page.Items...)
		if !page.More {
			break
		}
		after = page.Items[len(page.Items)-1].Target
	}
	if shareText(again) != shareText(shares) {
		t.Fatalf("seed %d %v: the same targets in another order and cut:\n%s\n%s", g.seed, at, shareText(shares), shareText(again))
	}
	g.reached["shuffled"]++
}

func (g *generator) step() {
	rnd := g.rnd
	if len(g.w.charged("p0"))+len(g.w.charged("p1")) > 0 && rnd.Intn(3) == 0 {
		g.useStep()
		return
	}
	choice := rnd.Intn(100)
	if choice < 12 || len(g.w.pools) == 0 {
		period := spans()[rnd.Intn(len(spans()))]
		spec := Spec{WorkspaceID: "ws1", Pool: g.pick("p0", "p0", "p1"), Version: 1 + rnd.Intn(5), Currency: "KRW", PeriodStart: period.from, PeriodEnd: period.to, Amount: g.pick("100", "7", "0", "1000000", "100"), Quantum: g.pick("1", "1", "0.1", "0.01"),
			Capacity: g.pick("", "", "200", "100", "100", "10"), Denominator: Denominator(g.pick("weights", "weights", "amount")), ResidualBearer: Bearer(g.pick("msp", "unattributed"))}
		if spec.Capacity != "" {
			spec.Denominator = ByCapacity
		}
		switch rnd.Intn(24) {
		case 0:
			spec.Amount = "12.5"
		case 1:
			spec.ResidualBearer = Organization
		case 2:
			spec.PeriodEnd = spec.PeriodStart
		case 3:
			spec.Denominator = Denominator(g.pick("", "capacity", "amount", "sum"))
		case 4:
			spec.ResidualBearer = ""
		}
		if rnd.Intn(3) == 0 && len(g.w.pools) > 0 {
			actor := g.pick("approver", "approver", "opener", "approver-2")
			g.same("approve", fmt.Sprint(spec.Pool, spec.Version), g.r.ApproveVersion("ws1", spec.Pool, spec.Version, actor), g.w.approve(spec.Pool, spec.Version, actor))
			return
		}
		actor := "opener"
		if rnd.Intn(10) == 0 {
			actor = "opener-2"
		}
		opened := g.w.open(spec, actor)
		g.same("pool", fmt.Sprint(spec.Pool, spec.Version), g.r.OpenPool(spec, actor), opened)
		if opened == nil && rnd.Intn(5) > 0 {
			g.same("approve", fmt.Sprint(spec.Pool, spec.Version), g.r.ApproveVersion("ws1", spec.Pool, spec.Version, "approver"), g.w.approve(spec.Pool, spec.Version, "approver"))
		}
		return
	}
	if choice < 26 {
		at := address{g.pick("p0", "p0", "p1"), 1 + rnd.Intn(5), g.pick("r0", "r1", "r2", "r3", "r4")}
		spec := RunSpec{ID: at.run, Purpose: Purpose(g.pick("showback", "simulation", "chargeback", "chargeback")), Chunks: 1 + rnd.Intn(3)}
		if rnd.Intn(20) == 0 {
			spec.Chunks = 5
		}
		if rnd.Intn(25) == 0 {
			spec.Purpose = ""
		}
		_, before := g.w.find(at.pool, at.version, at.run)
		actor := g.pick("starter", "starter", "starter", "starter-2")
		state, err := g.r.StartRun("ws1", at.pool, at.version, spec, actor)
		want, wantErr := g.w.start(at.pool, at.version, spec, actor)
		g.same("run", at, err, wantErr)
		if state != want {
			g.t.Fatal(state, want)
		}
		if _, held := g.w.find(at.pool, at.version, at.run); held != nil && before == nil {
			g.order = append(g.order, at)
			targets := []string{"t0", "t1", "t2", "t3", "1x", "_y"}
			rnd.Shuffle(len(targets), func(a, b int) { targets[a], targets[b] = targets[b], targets[a] })
			count := spec.Chunks + rnd.Intn(len(targets)-spec.Chunks+1)
			kind := rnd.Intn(12)
			home := g.w.pools[at.pool][at.version]
			held.plan = make([][]Weight, spec.Chunks)
			for index := 0; index < count; index++ {
				weight := g.pick("1", "2", "3.5", "60", "40", "0", "1", "2")
				if kind < 2 || kind == 11 {
					weight = g.pick("0", "0.0")
				}
				if kind == 2 && index == 0 {
					weight = ""
				}
				if kind >= 3 && kind < 6 && home.spec.Denominator == ByAmount {
					weight = "0"
					if index == 0 {
						weight = home.spec.Amount
					}
				}
				position := index % spec.Chunks
				held.plan[position] = append(held.plan[position], w(targets[index], Bearer(g.pick("organization", "organization", "msp", "unattributed")), weight))
			}
		}
		return
	}
	if len(g.order) == 0 {
		return
	}
	at := g.order[rnd.Intn(len(g.order))]
	_, held := g.w.find(at.pool, at.version, at.run)
	if choice >= 76 && choice < 85 {
		for _, other := range g.order {
			if _, made := g.w.find(other.pool, other.version, other.run); made.hold == ZeroDenominator && (made.state == Held || rnd.Intn(3) == 0) && (made.pending != nil || rnd.Intn(2) == 0) {
				at, held = other, made
				break
			}
		}
	}
	if choice >= 85 && choice < 94 && rnd.Intn(2) == 0 {
		var sealed []address
		for _, other := range g.order {
			if _, made := g.w.find(other.pool, other.version, other.run); made.spec.Purpose == Chargeback && made.state == Sealed {
				sealed = append(sealed, other)
			}
		}
		if len(sealed) > 0 {
			at = sealed[rnd.Intn(len(sealed))]
			_, held = g.w.find(at.pool, at.version, at.run)
		}
	}
	switch {
	case choice < 62:
		position := 1 + rnd.Intn(held.spec.Chunks)
		for candidate := 1; candidate <= held.spec.Chunks; candidate++ {
			if _, staged := held.chunks[candidate]; !staged && rnd.Intn(3) > 0 {
				position = candidate
				break
			}
		}
		weights := append([]Weight(nil), held.plan[position-1]...)
		switch rnd.Intn(25) {
		case 0:
			weights[0].Weight = g.pick("-1", "x")
		case 1:
			weights = append(weights, weights[0])
		case 2:
			weights[0].Weight = "40"
		case 3:
			position = held.spec.Chunks + 1
		case 4:
			weights = append(weights, held.plan[position%held.spec.Chunks][0])
		case 5:
			weights = nil
		case 6:
			weights[0].Target = ":x"
		case 7:
			for len(weights) < 5 {
				weights = append(weights, w(fmt.Sprintf("extra%d", len(weights)), MSP, "1"))
			}
		}
		if rnd.Intn(4) == 0 {
			rnd.Shuffle(len(weights), func(a, b int) { weights[a], weights[b] = weights[b], weights[a] })
		}
		actor := g.pick("starter", "starter", "starter", "stager", "reviewer")
		state, err := g.r.StageChunk("ws1", at.pool, at.version, at.run, position, weights, actor)
		want, wantErr := g.w.stage(at.pool, at.version, at.run, position, weights, actor)

		g.same("chunk", at, err, wantErr)
		if state != want {
			g.t.Fatal(state, want)
		}
	case choice < 76:
		state, err := g.r.Seal("ws1", at.pool, at.version, at.run, "starter")
		want, wantErr := g.w.seal(at.pool, at.version, at.run)
		g.same("seal", at, err, wantErr)
		if state != want {
			g.t.Fatalf("seed %d %v: sealed as %s, the model %s", g.seed, at, state, want)
		}
	case choice < 85 && rnd.Intn(2) == 0:
		home, _ := g.w.find(at.pool, at.version, at.run)
		settlement := Settlement{Reference: g.pick("d1", "d1", "d1", "d1", "d2", ""), Bearer: Bearer(g.pick("msp", "unattributed", "msp", "unattributed", "msp", "organization"))}
		settlement.Deviation = (settlement.Bearer != home.spec.ResidualBearer) != (rnd.Intn(8) == 0)
		actor := g.pick("proposer", "proposer", "checker")
		state, err := g.r.ProposeSettle("ws1", at.pool, at.version, at.run, settlement, actor)
		want, wantErr := g.w.propose(at.pool, at.version, at.run, settlement, actor)
		g.same("propose", at, err, wantErr)
		if state != want {
			g.t.Fatal(state, want)
		}
		if wantErr == nil && rnd.Intn(2) == 0 {
			state, err := g.r.ApproveSettle("ws1", at.pool, at.version, at.run, "checker")
			want, wantErr := g.w.settle(at.pool, at.version, at.run, "checker")
			g.same("settle", at, err, wantErr)
			if state != want {
				g.t.Fatal(state, want)
			}
		}
	case choice < 85:
		actor := g.pick("checker", "checker", "proposer")
		state, err := g.r.ApproveSettle("ws1", at.pool, at.version, at.run, actor)
		want, wantErr := g.w.settle(at.pool, at.version, at.run, actor)
		g.same("settle", at, err, wantErr)
		if state != want {
			g.t.Fatal(state, want)
		}
	case choice < 94 && held.spec.Purpose == Chargeback && held.state == Sealed && rnd.Intn(4) < map[bool]int{true: 3, false: 1}[held.review == nil]:
		actor := g.pick("reviewer", "reviewer", "reviewer-2", "starter", "opener", "stager", "proposer")
		digest, err := g.r.Review("ws1", at.pool, at.version, at.run, actor)
		wantErr := g.w.review(at.pool, at.version, at.run, actor, g.digestOf(at))
		g.same("review", at, err, wantErr)
		if wantErr == ErrSelfApproval && held.writers[actor] && actor != held.starter {
			g.once("p12/stager-reviews", at)
		}
		if err == nil && digest != g.digestOf(at) {
			g.t.Fatal(digest)
		}
	case choice < 94:
		approval := g.approval(at, held)
		was := held.published
		state, err := g.r.Publish("ws1", at.pool, at.version, at.run, approval)
		want, wantErr := g.w.publish(at.pool, at.version, at.run, approval, g.digestOf(at))
		g.same("publish", at, err, wantErr)
		if wantErr == ErrSelfApproval && held.writers[approval.Approver] && approval.Approver != held.starter {
			g.once("p12/stager-publishes", at)
		}
		if state != want {
			g.t.Fatal(state, want)
		}
		if wantErr == nil && !was {
			g.checkShares(at)
			g.once("published/"+string(held.spec.Purpose), at)
			if approval.Supersedes != (RunRef{}) {
				g.reached["superseded"]++
			}
		}
	default:
		reason := WithdrawReason(g.pick("entered_in_error", "operator", "operator", "", "superseded"))
		if rnd.Intn(3) > 0 && held.state != Withdrawn && held.state != Published && held.state != Held {
			return
		}
		if held.state == Published && held.spec.Purpose == Chargeback && rnd.Intn(4) > 0 {
			return
		}
		g.same("withdraw", at, g.r.Withdraw("ws1", at.pool, at.version, at.run, reason, "operator-1"), g.w.withdraw(at.pool, at.version, at.run, reason))
		if rnd.Intn(3) == 0 {
			other := map[WithdrawReason]WithdrawReason{EnteredInError: ByOperator, ByOperator: EnteredInError, "": ByOperator}[reason]
			g.same("withdraw", at, g.r.Withdraw("ws1", at.pool, at.version, at.run, other, "operator-1"), g.w.withdraw(at.pool, at.version, at.run, other))
		}
	}
}

func (g *generator) digestOf(at address) string {
	g.r.mu.Lock()
	defer g.r.mu.Unlock()
	return g.r.workspaces["ws1"][at.pool].versions[at.version].runs[at.run].digest
}

func (g *generator) approval(at address, held *mRun) Approval {
	rnd := g.rnd
	if held.spec.Purpose != Chargeback {
		approval := Approval{Approver: g.pick("publisher", "publisher", "publisher", "publisher", "publisher", "publisher", "")}
		if rnd.Intn(8) == 0 {
			approval.Digest = g.digestOf(at)
		}
		return approval
	}
	approval := Approval{Approver: g.pick("reviewer", "reviewer", "reviewer", "reviewer", "reviewer", "publisher", "starter", "opener", "stager", "proposer", "")}
	switch rnd.Intn(10) {
	case 0:
		approval.Digest = "stale"
	case 1:
	default:
		approval.Digest = g.digestOf(at)
	}
	if rnd.Intn(4) == 0 {
		charged := g.w.charged(at.pool)
		if len(charged) > 0 && rnd.Intn(5) > 0 {
			other := charged[rnd.Intn(len(charged))]
			approval.Supersedes = RunRef{Version: g.w.versionOf(at.pool, other).spec.Version, Run: other.spec.ID}
		} else if rnd.Intn(4) == 0 {
			approval.Supersedes = RunRef{Version: 1 + rnd.Intn(5), Run: g.pick("r0", "r1")}
		}
	}
	return approval
}

func (g *generator) audit() {
	t := g.t
	for _, at := range g.order {
		home, held := g.w.find(at.pool, at.version, at.run)
		view, err := g.r.Run("ws1", at.pool, at.version, at.run)
		unknown := 0
		for _, weight := range held.all() {
			if weight.Weight == "" {
				unknown++
			}
		}
		if err != nil || view.State != held.state || view.Purpose != held.spec.Purpose || view.Staged != len(held.chunks) || view.Declared != held.spec.Chunks || view.Targets != len(held.all()) || view.NotKnown != unknown || view.Hold != held.hold ||
			view.WasPublished != held.published || view.Approval != held.approval || view.WithdrawReason != held.reason || (view.Pending == nil) != (held.pending == nil) || len(view.Settled) != len(held.order) || view.Starter != held.starter || (view.Review == Review{}) != (held.review == nil) || view.Amount != home.spec.Amount {
			t.Fatalf("seed %d %v: %+v %v against %+v", g.seed, at, view, err, held)
		}
		g.once("state/"+string(view.State), at)
		if view.Hold != "" {
			g.once("hold/"+view.Hold, at)
		}
		_, err = g.r.Shares("ws1", at.pool, at.version, at.run, "", 1)
		if (err == nil) != held.published || (err != nil && err != ErrRejected) || (!held.published && (view.ByBearer != nil || view.Residual != "" || view.ResidualReason != "")) {
			t.Fatalf("seed %d %v: shares readable %v, published %v: %+v", g.seed, at, err == nil, held.published, view)
		}
		if held.state == Sealed {
			g.r.mu.Lock()
			stored := g.r.workspaces["ws1"][at.pool].versions[at.version].runs[at.run].shares
			sum := new(big.Rat)
			for _, share := range stored {
				sum.Add(sum, ratOf(share.Amount))
			}
			g.r.mu.Unlock()
			if sum.Cmp(ratOf(home.spec.Amount)) != 0 || len(stored) < len(held.all()) {
				t.Fatalf("seed %d %v: the stored shares of a sealed run add up to %s", g.seed, at, sum.FloatString(4))
			}
		}
	}
	for _, pool := range []string{"p0", "p1"} {
		charged := g.w.charged(pool)
		for index, a := range charged {
			for _, b := range charged[:index] {
				x, y := g.w.versionOf(pool, a).spec, g.w.versionOf(pool, b).spec
				if x.PeriodStart.Before(y.PeriodEnd) && y.PeriodStart.Before(x.PeriodEnd) {
					t.Fatalf("seed %d: two published chargeback runs of %s overlap", g.seed, pool)
				}
			}
		}
		for _, period := range spans() {
			billed, err := g.r.Chargeback("ws1", pool, period.from, period.to)
			want := PublishedChargeback{Sequence: g.w.sequence[pool]}
			for _, held := range charged {
				if spec := g.w.versionOf(pool, held).spec; spec.PeriodStart.Equal(period.from) && spec.PeriodEnd.Equal(period.to) {
					want.Version, want.Run = spec.Version, held.spec.ID
				}
			}
			if billed != want || (err == nil) != (want.Run != "") || (err != nil && err != ErrNotFound) {
				t.Fatalf("seed %d %s: chargeback %+v %v, the model %+v", g.seed, pool, billed, err, want)
			}
			if want.Run != "" {
				g.once("billed", fmt.Sprint(pool, want.Version, want.Run))
			}
		}
	}
}

func TestRandomHistoriesAgainstAModelAndInvariants(t *testing.T) {
	reached := map[string]int{}
	limits := Limits{Pools: 2, Versions: 4, Runs: 4, Chunks: 4, ChunkWeights: 4, Targets: 7, Page: 3, MaxPeriod: 40 * day, Intermediate: 40}
	for seed := int64(1); seed <= 300; seed++ {
		r, err := NewRegistry(limits, profileOf(t, 12, 4, 40), func() time.Time { return start })
		if err != nil {
			t.Fatal(err)
		}
		g := &generator{t: t, rnd: rand.New(rand.NewSource(seed)), r: r, w: &world{limits: limits, pools: map[string]map[int]*mVersion{}, sequence: map[string]uint64{}}, seed: seed, reached: reached, counted: map[string]bool{},
			uses: &mUses{keys: map[string]Consumer{}, takes: map[Consumer]*mTake{}, proposals: map[Consumer]string{}}}
		for step := 0; step < 300; step++ {
			g.step()
			g.auditUses()
			if step%20 == 19 {
				g.audit()
			}
		}
		g.audit()
	}
	least := map[string]int{"shuffled": 180, "billed": 60, "published/chargeback": 60, "published/showback": 40, "published/simulation": 50, "residual/" + BelowCapacity: 60, "residual/" + Rounding: 40, "residual/" + RecordedAlternative: 3, "settle/ok": 12, "leftover": 30, "p9": 30,
		"approve/ok": 100, "review/ok": 100, "superseded": 1, "p12/stager-reviews": 25, "p12/stager-publishes": 25,
		"state/staging": 200, "state/held": 60, "state/sealed": 100, "state/published": 150, "state/withdrawn": 100, "hold/" + WeightNotKnown: 20, "hold/" + ZeroDenominator: 20, "hold/" + OverCapacity: 20, "hold/" + AttributionMismatch: 20}
	for _, key := range []string{"pool/ok", "run/ok", "chunk/ok", "seal/ok", "publish/ok", "withdraw/ok"} {
		least[key] = 100
	}
	for _, key := range []string{"pool/" + kindOf(ErrInvalid), "pool/" + kindOf(ErrConflict), "pool/" + kindOf(ErrLimit), "run/" + kindOf(ErrInvalid), "run/" + kindOf(ErrNotFound), "run/" + kindOf(ErrConflict), "run/" + kindOf(ErrLimit),
		"chunk/" + kindOf(ErrInvalid), "chunk/" + kindOf(ErrConflict), "chunk/" + kindOf(ErrRejected), "chunk/" + kindOf(ErrLimit), "seal/" + kindOf(ErrRejected), "propose/" + kindOf(ErrInvalid), "propose/" + kindOf(ErrRejected), "settle/" + kindOf(ErrRejected),
		"approve/" + kindOf(ErrSelfApproval), "approve/" + kindOf(ErrConflict), "review/" + kindOf(ErrSelfApproval), "run/" + kindOf(ErrPrerequisiteFailed), "publish/" + kindOf(ErrSelfApproval), "publish/" + kindOf(ErrReviewStale), "publish/" + kindOf(ErrRunUnreviewed),
		"publish/" + kindOf(ErrConflict), "publish/" + kindOf(ErrRejected), "withdraw/" + kindOf(ErrInvalid), "withdraw/" + kindOf(ErrConflict)} {
		least[key] = 15
	}
	for key, floor := range map[string]int{"propose/ok": 10, "propose/" + kindOf(ErrConflict): 2, "settle/" + kindOf(ErrSelfApproval): 4, "publish/" + kindOf(ErrChargebackOverlap): 3,
		"use/ok": 300, "use/" + kindOf(ErrShareInUse): 40, "use/" + kindOf(ErrEvidenceStale): 20, "use/" + kindOf(ErrConflict): 40, "in-use": 60, "release/ok": 300, "propose-release/ok": 60, "approve-release/ok": 25,
		"approve-release/" + kindOf(ErrSelfApproval): 3, "approve-release/" + kindOf(ErrNotStranded): 10, "withdraw/" + kindOf(ErrShareInUse): 3, "publish/" + kindOf(ErrShareInUse): 1} {
		least[key] = floor
	}
	keys := make([]string, 0, len(least))
	for key := range least {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if reached[key] < least[key] {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], least[key])
		}
	}
	if t.Failed() {
		t.Logf("%v", reached)
	}
}

func TestConcurrentUse(t *testing.T) {
	from, to := month(10)
	weights := [][]Weight{{w("a", Organization, "60"), w("b", Organization, "25")}, {w("c", Organization, "10"), w("d", MSP, "3")}, {w("e", Unattributed, "1"), w("f", Organization, "0")}, {w("g", Organization, "7")}}
	reference := newHarness(t, nil)
	reference.pool(capped(1, 10, "1000000", "200"))
	reference.run(1, "ordered", Simulation, 4)
	for position, part := range weights {
		reference.stage(1, "ordered", position+1, part...)
	}
	reference.seal(1, "ordered")
	reference.publish(1, "ordered")
	want := reference.shares(1, "ordered")
	for round := 0; round < 40; round++ {
		r, err := NewRegistry(testLimits(), profileOf(t, 12, 4, 40), func() time.Time { return start })
		if err != nil {
			t.Fatal(err)
		}
		h := &harness{t: t, r: r}
		h.pool(capped(1, 10, "1000000", "200"))
		h.pool(capped(2, 10, "500", ""))
		h.run(1, "run", Chargeback, 4)
		h.run(2, "rival", Chargeback, 1)
		h.stage(2, "rival", 1, w("a", Organization, "1"))
		h.seal(2, "rival")
		begin := make(chan struct{})
		var group sync.WaitGroup
		work := func(task func()) {
			group.Add(1)
			go func() {
				defer group.Done()
				<-begin
				task()
			}()
		}
		for twice := 0; twice < 2; twice++ {
			for position := 4; position >= 1; position-- {
				work(func() {
					if _, err := r.StageChunk("ws1", "shared-1", 1, "run", position, weights[position-1], "starter"); err != nil {
						t.Errorf("chunk %d: %v", position, err)
					}
				})
			}
		}
		for sealer := 0; sealer < 3; sealer++ {
			work(func() {
				state, err := r.Seal("ws1", "shared-1", 1, "run", "starter")
				if err == nil && state != Sealed {
					t.Errorf("sealed as %s", state)
				}
				if err != nil && err != ErrRejected {
					t.Errorf("seal: %v", err)
				}
			})
		}
		for reader := 0; reader < 3; reader++ {
			work(func() {
				for spin := 0; spin < 50; spin++ {
					view, err := r.Run("ws1", "shared-1", 1, "run")
					if err != nil || view.ByBearer != nil || view.Residual != "" || (view.State != Staging && view.State != Sealed) {
						t.Errorf("a run before publication: %+v %v", view, err)
						return
					}
					if _, err := r.Shares("ws1", "shared-1", 1, "run", "", 4); err != ErrRejected {
						t.Errorf("shares before publication: %v", err)
						return
					}
				}
			})
		}
		close(begin)
		group.Wait()
		if state := h.seal(1, "run"); state != Sealed {
			t.Fatalf("round %d: %s", round, state)
		}
		begin = make(chan struct{})
		published := make([]error, 2)
		runApproval, rivalApproval := h.approved(1, "run"), h.approved(2, "rival")
		work(func() { _, published[0] = r.Publish("ws1", "shared-1", 1, "run", runApproval) })
		work(func() { _, published[1] = r.Publish("ws1", "shared-1", 2, "rival", rivalApproval) })
		close(begin)
		group.Wait()
		if (published[0] == nil) == (published[1] == nil) || (published[0] != nil && published[0] != ErrChargebackOverlap) || (published[1] != nil && published[1] != ErrChargebackOverlap) {
			t.Fatalf("round %d: two chargeback runs of one period: %v %v", round, published[0], published[1])
		}
		const winner, version = "run", 1
		if published[1] == nil {
			if err := r.Withdraw("ws1", "shared-1", 2, "rival", ByOperator, "operator-1"); err != nil {
				t.Fatal(err)
			}
			h.publish(1, "run")
		}
		if got := h.shares(1, "run"); got != want {
			t.Fatalf("round %d: chunks staged by several goroutines in any order:\n got %s\nwant %s", round, got, want)
		}
		begin = make(chan struct{})
		for reader := 0; reader < 4; reader++ {
			work(func() {
				gone := false
				var last uint64
				for spin := 0; spin < 200; spin++ {
					billed, found := r.Chargeback("ws1", "shared-1", from, to)
					page, err := r.Shares("ws1", "shared-1", version, winner, "", 4)
					if err != nil || (found != nil && found != ErrNotFound) || billed.Sequence < last || len(page.Items) != 4 {
						t.Errorf("reads: %+v %v %v", billed, found, err)
						return
					}
					last = billed.Sequence
					if found != nil {
						gone = true
					} else if gone || billed.Run != winner {
						t.Errorf("%+v is billed after the withdrawal was seen: %v", billed, gone)
						return
					}
					if gone && page.Sequence >= billed.Sequence && page.State != Withdrawn {
						t.Errorf("a page of %s after the withdrawal", page.State)
						return
					}
				}
			})
		}
		work(func() {
			for spin := 0; spin < round*10; spin++ {
				if _, err := r.Run("ws1", "shared-1", version, winner); err != nil {
					t.Errorf("run: %v", err)
				}
			}
			if err := r.Withdraw("ws1", "shared-1", version, winner, EnteredInError, "operator-1"); err != nil {
				t.Errorf("withdraw: %v", err)
			}
		})
		close(begin)
		group.Wait()
		if _, err := r.Chargeback("ws1", "shared-1", from, to); err != ErrNotFound {
			t.Fatalf("round %d: %v", round, err)
		}
	}
}
