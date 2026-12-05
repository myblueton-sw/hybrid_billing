package sharedpool

import (
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/allocation"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type staged struct {
	weight Weight
	value  decimal.Decimal
	known  bool
}

type chunk struct {
	weights []staged
	print   string
	source  string
}

type place struct {
	step     StepKind
	position int
}

type entry struct {
	step   StepKind
	target string
}

type run struct {
	spec         RunSpec
	home         *version
	state        State
	judged       bool
	published    bool
	chunks       map[place]*chunk
	targets      map[entry]int
	bearers      map[string]Bearer
	hold         string
	holdStep     StepKind
	digest       string
	views        []StepView
	totals       []Total
	weightSum    string
	denominator  string
	starter      string
	pending      *Alternative
	settled      map[StepKind]Alternative
	order        []Alternative
	review       *Review
	approval     Approval
	reason       WithdrawReason
	withdrawer   string
	supersededBy RunRef
	active       int
	writers      map[string]bool
	shares       []Share
	byBearer     map[Bearer]string
	residual     string
	residualWhy  string
	started      time.Time
	changed      time.Time
}

type version struct {
	spec      Spec
	print     string
	algorithm string
	home      *pool
	amount    decimal.Decimal
	quantum   decimal.Decimal
	capacity  decimal.Decimal
	steps     []basis
	opener    string
	approver  string
	runs      map[string]*run
}

type pool struct {
	versions map[int]*version
	charged  []*run
	sequence uint64
}

type Registry struct {
	mu         sync.Mutex
	built      bool
	limits     Limits
	profile    decimal.Profile
	clock      func() time.Time
	now        time.Time
	zero       decimal.Decimal
	workspaces map[string]map[string]*pool
	uses       map[string]book
	recorder   Recorder
	failed     bool
	replaying  bool
	replayAt   time.Time
	pending    *Op
}

func NewRegistry(limits Limits, profile decimal.Profile, clock func() time.Time) (*Registry, error) {
	if !limits.valid() || !profile.Valid() || clock == nil {
		return nil, ErrInvalid
	}
	zero, err := decimal.Parse(profile, "0")
	if err != nil {
		return nil, ErrInvalid
	}
	return &Registry{built: true, limits: limits, profile: profile, clock: clock, zero: zero, workspaces: map[string]map[string]*pool{}, uses: map[string]book{}}, nil
}

func (r *Registry) enter() bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	if !r.built {
		return false
	}
	read := r.replayAt
	if !r.replaying {
		read = r.clock().UTC().Round(0)
	}
	if read.After(r.now) {
		r.now = read
	}
	return true
}

func (r *Registry) leave() {
	if r != nil {
		r.mu.Unlock()
	}
}

func join(fields ...string) string {
	var out strings.Builder
	for _, field := range fields {
		out.WriteString(strconv.Itoa(len(field)))
		out.WriteByte(':')
		out.WriteString(field)
	}
	return out.String()
}

func (r *Registry) period(from, to time.Time) bool {
	from, to = from.Round(0), to.Round(0)
	return from.Nanosecond() == 0 && to.Nanosecond() == 0 && from.Before(to) && to.Sub(from) <= r.limits.MaxPeriod
}

func (r *Registry) number(text string) (decimal.Decimal, bool) {
	if strings.HasPrefix(text, "-") {
		return decimal.Decimal{}, false
	}
	value, err := decimal.Parse(r.profile, text)
	return value, err == nil
}

func (r *Registry) find(workspaceID, name string, number int) *version {
	if home := r.workspaces[workspaceID][name]; home != nil {
		return home.versions[number]
	}
	return nil
}

func (r *Registry) lookup(workspaceID, name string, number int, id string) *run {
	if held := r.find(workspaceID, name, number); held != nil {
		return held.runs[id]
	}
	return nil
}

func (held *run) touch(r *Registry) {
	held.changed = r.now
	held.home.home.sequence++
}

func (r *Registry) OpenPool(spec Spec, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(actor) || !spec.Inputs.valid() || !validID(spec.WorkspaceID) || !validID(spec.Pool) || spec.Version < 1 || spec.Version > maxVersion || !validCurrency(spec.Currency) || !r.period(spec.PeriodStart, spec.PeriodEnd) {
		return ErrInvalid
	}
	quantum, sized := r.number(spec.Quantum)
	amount, formed := r.number(spec.Amount)
	if _, fraction, _ := strings.Cut(spec.Amount, "."); !validQuantum(spec.Quantum) || !sized || !formed || len(fraction) > maxAmountFraction || amount.Scale() > quantum.Scale() {
		return ErrInvalid
	}
	made := &version{amount: amount, quantum: quantum, algorithm: allocation.ResidualAlgorithm, opener: actor, runs: map[string]*run{}}
	var prints []string
	if len(spec.Steps) == 0 {
		spec.Steps = nil
		if !spec.Denominator.known() || !spec.ResidualBearer.residual() || (spec.Denominator == ByCapacity) != (spec.Capacity != "") {
			return ErrInvalid
		}
		if spec.Denominator == ByCapacity {
			capacity, stated := r.number(spec.Capacity)
			if !stated || capacity.Sign() <= 0 {
				return ErrInvalid
			}
			made.capacity = capacity
		}
	} else {
		steps, err := r.openSteps(spec, quantum, amount)
		if err != nil {
			return err
		}
		spec.Steps = make([]Step, len(steps))
		for index, step := range steps {
			spec.Steps[index] = step.spec
			prints = append(prints, string(step.spec.Kind), step.spec.Amount, "="+step.spec.Capacity, string(step.spec.Denominator), string(step.spec.ResidualBearer), string(step.spec.Key))
			if step.spec.Digest != "" {
				prints = append(prints, "lines="+strconv.Itoa(step.spec.Lines), step.spec.Digest)
			}
		}
		made.steps = steps
	}
	spec.PeriodStart, spec.PeriodEnd = spec.PeriodStart.UTC().Round(0), spec.PeriodEnd.UTC().Round(0)
	made.spec = spec
	made.print = join(append([]string{spec.Currency, spec.PeriodStart.Format(time.RFC3339), spec.PeriodEnd.Format(time.RFC3339), spec.Amount, spec.Quantum, "=" + spec.Capacity, string(spec.Denominator), string(spec.ResidualBearer), spec.Inputs.CountKey, spec.Inputs.Run, spec.Inputs.Manifest, spec.Inputs.Revision, spec.Inputs.Target}, prints...)...)
	if held := r.find(spec.WorkspaceID, spec.Pool, spec.Version); held != nil {
		if held.print != made.print || held.opener != actor {
			return ErrConflict
		}
		return nil
	}
	pools := r.workspaces[spec.WorkspaceID]
	home := pools[spec.Pool]
	if home == nil && len(pools) >= r.limits.Pools || home != nil && len(home.versions) >= r.limits.Versions {
		return ErrLimit
	}
	if err := r.note(Op{Kind: OpOpen, Workspace: spec.WorkspaceID, Actor: actor, Spec: &made.spec}); err != nil {
		return err
	}
	if pools == nil {
		pools = map[string]*pool{}
		r.workspaces[spec.WorkspaceID] = pools
	}
	if home == nil {
		home = &pool{versions: map[int]*version{}}
		pools[spec.Pool] = home
	}
	made.home = home
	home.versions[spec.Version] = made
	home.sequence++
	return nil
}

func (r *Registry) StartRun(workspaceID, name string, number int, spec RunSpec, actor string) (State, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validStatements(spec.Statements) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(spec.ID) || (spec.Purpose != Showback && spec.Purpose != Simulation && spec.Purpose != Chargeback) || !spec.shaped() {
		return "", ErrInvalid
	}
	home := r.find(workspaceID, name, number)
	if home == nil {
		return "", ErrNotFound
	}
	if !spec.within(r.limits.Chunks) || len(spec.Statements) > r.limits.Targets {
		return "", ErrLimit
	}
	spec.Steps = append([]StepChunks(nil), spec.Steps...)
	if len(spec.Steps) == 0 {
		spec.Steps = nil
	}
	spec.Statements = append([]string(nil), spec.Statements...)
	sort.Strings(spec.Statements)
	if len(spec.Statements) == 0 {
		spec.Statements = nil
	}
	if held := home.runs[spec.ID]; held != nil {
		if !held.spec.same(spec) || held.starter != actor {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if !home.fits(spec) {
		return "", ErrRejected
	}
	if !home.serves(spec.Purpose) {
		return "", ErrPrerequisiteFailed
	}
	if len(home.runs) >= r.limits.Runs {
		return "", ErrLimit
	}
	if err := r.note(Op{Kind: OpStart, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, RunSpec: &spec}); err != nil {
		return "", err
	}
	made := &run{spec: spec, home: home, state: Staging, chunks: map[place]*chunk{}, targets: map[entry]int{}, bearers: map[string]Bearer{}, settled: map[StepKind]Alternative{}, writers: map[string]bool{}, starter: actor, started: r.now}
	home.runs[spec.ID] = made
	made.touch(r)
	return Staging, nil
}

func (r *Registry) StageChunk(workspaceID, name string, number int, id string, position int, weights []Weight, actor string) (State, error) {
	return r.StageFrom(workspaceID, name, number, id, "", position, weights, "", actor)
}

func (r *Registry) StageStep(workspaceID, name string, number int, id string, step StepKind, position int, weights []Weight, actor string) (State, error) {
	if step == "" {
		return "", ErrInvalid
	}
	return r.StageFrom(workspaceID, name, number, id, step, position, weights, "", actor)
}

func (r *Registry) StageFrom(workspaceID, name string, number int, id string, step StepKind, position int, weights []Weight, source, actor string) (State, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || step != "" && (step.rank() == 0 || step == Common) || source != "" && !validDigest(source) {
		return "", ErrInvalid
	}
	return r.stage(workspaceID, name, number, id, step, position, weights, source, actor)
}

func (r *Registry) stage(workspaceID, name string, number int, id string, step StepKind, position int, weights []Weight, source, actor string) (State, error) {
	if !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) || position < 1 || len(weights) == 0 {
		return "", ErrInvalid
	}
	if len(weights) > r.limits.ChunkWeights {
		return "", ErrLimit
	}
	made := &chunk{weights: make([]staged, len(weights)), source: source}
	seen := map[string]bool{}
	for index, weight := range weights {
		one := staged{weight: weight}
		if !validID(weight.Target) || weight.Target[0] == ':' || seen[weight.Target] || !weight.Bearer.known() {
			return "", ErrInvalid
		}
		if weight.Weight != "" {
			value, formed := r.number(weight.Weight)
			if !formed {
				return "", ErrInvalid
			}
			one.value, one.known = value, true
		}
		seen[weight.Target] = true
		made.weights[index] = one
	}
	sort.Slice(made.weights, func(a, b int) bool { return made.weights[a].weight.Target < made.weights[b].weight.Target })
	prints := make([]string, 0, 3*len(weights))
	for _, one := range made.weights {
		prints = append(prints, one.weight.Target, string(one.weight.Bearer), "="+one.weight.Weight)
	}
	if source != "" {
		prints = append(prints, "source="+source)
	}
	made.print = join(prints...)
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return "", ErrNotFound
	}
	if held.home.classified() != (source != "") {
		return "", ErrInvalid
	}
	at := place{step, position}
	if earlier := held.chunks[at]; earlier != nil {
		if earlier.print != made.print {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.state != Staging || position > held.spec.declared(step) {
		return "", ErrRejected
	}
	for _, one := range made.weights {
		if bearer, seen := held.bearers[one.weight.Target]; held.targets[entry{step, one.weight.Target}] != 0 || seen && bearer != one.weight.Bearer {
			return "", ErrRejected
		}
	}
	if len(held.targets)+len(weights) > r.limits.Targets {
		return "", ErrLimit
	}
	sorted := make([]Weight, len(made.weights))
	for index, one := range made.weights {
		sorted[index] = one.weight
	}
	if err := r.note(Op{Kind: OpStage, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Run: id, Step: step, Position: position, Weights: sorted, Source: source}); err != nil {
		return "", err
	}
	for _, one := range made.weights {
		held.targets[entry{step, one.weight.Target}] = position
		held.bearers[one.weight.Target] = one.weight.Bearer
	}
	held.chunks[at] = made
	held.writers[actor] = true
	held.touch(r)
	return held.state, nil
}

func validStatements(statements []string) bool {
	seen := map[string]bool{}
	for _, statement := range statements {
		if !validID(statement) || seen[statement] {
			return false
		}
		seen[statement] = true
	}
	return true
}

func (i Inputs) valid() bool {
	for _, field := range []string{i.CountKey, i.Run, i.Manifest, i.Revision, i.Target} {
		if field != "" && !validID(field) {
			return false
		}
	}
	return true
}

func (home *version) classified() bool {
	return home.spec.Inputs.CountKey != "" && len(home.steps) > 0
}

func validDigest(text string) bool {
	if len(text) != 64 {
		return false
	}
	for index := 0; index < len(text); index++ {
		if c := text[index]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (home *version) serves(purpose Purpose) bool {
	return purpose == Simulation || len(home.steps) == 0 && home.approver != ""
}

func (home *version) bases() []basis {
	if len(home.steps) > 0 {
		return home.steps
	}
	return []basis{{spec: Step{Amount: home.spec.Amount, Denominator: home.spec.Denominator, Capacity: home.spec.Capacity, ResidualBearer: home.spec.ResidualBearer}, amount: home.amount, quantum: home.quantum, capacity: home.capacity}}
}
