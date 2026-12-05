package commitment

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type revision struct {
	number    int
	versions  []VersionStamp
	facts     Facts
	state     string
	reasons   []string
	digest    string
	writtenAt time.Time
	judgedAt  time.Time
}

type period struct {
	revisions []*revision
	indexed   []sourceKey
	usages    []usageKey
}

func (p *period) highest() *revision { return p.revisions[len(p.revisions)-1] }

func (p *period) lastSealed() *revision {
	for index := len(p.revisions) - 1; index >= 0; index-- {
		if p.revisions[index].state == StateSealed {
			return p.revisions[index]
		}
	}
	return nil
}

type stored struct {
	c             Commitment
	periods       map[string]*period
	versions      []*versionRecord
	pending       *versionRecord
	withdrawn     int
	exchangedFrom []string
	recoveries    []*recoveryRecord
}

type space struct {
	mu          sync.Mutex
	commitments map[string]*stored
	sources     map[sourceKey]map[*period]struct{}
	usages      map[usageKey]map[*period]struct{}
	inputs      map[inputKey][]*inputRecord
	payers      map[payerKey]map[string]struct{}
	dismissals  map[dismissalKey]*dismissalRecord
	dismissed   map[SnapshotKey][]*dismissalRecord
	snapshots   map[SnapshotKey][]*snapshot
	released    map[SnapshotKey]*snapshot

	snapshotCount int
}

type Registry struct {
	mu         sync.Mutex
	profile    decimal.Profile
	limits     Limits
	clock      func() time.Time
	now        atomic.Pointer[time.Time]
	workspaces map[string]*space
	recorder   Recorder
	failed     atomic.Bool
	restored   bool
	replaying  bool
	replayAt   time.Time
	pending    []Op
	mismatch   bool
}

func NewRegistry(profile decimal.Profile, limits Limits, clock func() time.Time) (*Registry, error) {
	if !profile.Valid() || !limits.valid() || clock == nil {
		return nil, ErrInvalid
	}
	if limits.Snapshots == 0 {
		limits.Snapshots = defaultSnapshots
	}
	if limits.UsageRows == 0 {
		limits.UsageRows = defaultUsageRows
	}
	if limits.Workspaces == 0 {
		limits.Workspaces = defaultWorkspaces
	}
	return &Registry{profile: profile, limits: limits, clock: clock, workspaces: map[string]*space{}}, nil
}

func (r *Registry) tick() time.Time {
	return r.advance(r.clock().UTC().Round(0))
}

func (r *Registry) advance(reading time.Time) time.Time {
	for {
		seen := r.now.Load()
		if seen != nil && !reading.After(*seen) {
			return *seen
		}
		if r.now.CompareAndSwap(seen, &reading) {
			return reading
		}
	}
}

func (r *Registry) enter(workspace string, create bool) (*space, time.Time, error) {
	r.mu.Lock()
	replaying, at := r.replaying, r.replayAt
	s := r.workspaces[workspace]
	if s == nil && !create {
		r.mu.Unlock()
		return nil, time.Time{}, ErrNotFound
	}
	if s == nil && len(r.workspaces) >= r.limits.Workspaces {
		r.mu.Unlock()
		return nil, time.Time{}, ErrLimit
	}
	if s == nil {
		s = &space{commitments: map[string]*stored{}, sources: map[sourceKey]map[*period]struct{}{}, usages: map[usageKey]map[*period]struct{}{}, inputs: map[inputKey][]*inputRecord{},
			payers: map[payerKey]map[string]struct{}{}, dismissals: map[dismissalKey]*dismissalRecord{}, dismissed: map[SnapshotKey][]*dismissalRecord{},
			snapshots: map[SnapshotKey][]*snapshot{}, released: map[SnapshotKey]*snapshot{}}
		r.workspaces[workspace] = s
	}
	r.mu.Unlock()
	s.mu.Lock()
	if replaying {
		r.advance(at)
		return s, at, nil
	}
	return s, r.tick(), nil
}

func (r *Registry) amount(text string) (decimal.Decimal, string, bool) {
	if len(text) > maxNumberBytes {
		return decimal.Decimal{}, "", false
	}
	value, err := decimal.Parse(r.profile, text)
	if err != nil || value.Sign() < 0 {
		return decimal.Decimal{}, "", false
	}
	return value, value.String(), true
}

func (r *Registry) commitmentForm(c *Commitment) bool {
	prepaid, canonical, ok := r.amount(c.Prepaid)
	_, known := quanta[c.Quantum]
	if !validID(c.ID) || !validID(c.Provider) || !validID(c.PayerAccount) || !kinds[c.Kind] || !validCurrency(c.Currency) ||
		!validMonth(c.First) || !validMonth(c.Last) || c.Last < c.First || !payments[c.Payment] || !ok || !known || !recoveries[c.Recovery] {
		return false
	}
	if _, err := decimal.Parse(r.profile, c.Quantum); err != nil {
		return false
	}
	if (c.Payment == PaymentNone) != (prepaid.Sign() == 0) || (c.Payment == PaymentNone && c.Recovery == RecoveryRecovered) {
		return false
	}
	c.Prepaid = canonical
	return true
}

func (r *Registry) RecordCommitment(workspace string, c Commitment) (Commitment, error) {
	if !validID(workspace) || !r.commitmentForm(&c) {
		return Commitment{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return Commitment{}, err
	}
	s, now, err := r.enter(workspace, true)
	if err != nil {
		return Commitment{}, err
	}
	defer s.mu.Unlock()
	if s.commitments[c.ID] != nil {
		if s.commitments[c.ID].c != c {
			return Commitment{}, ErrConflict
		}
		return c, nil
	}
	if len(s.commitments) >= r.limits.Commitments {
		return Commitment{}, ErrLimit
	}
	record := CommitmentRecord(c)
	if err := r.note(Op{Kind: OpCommitment, At: now, Workspace: workspace, Commitment: &record}); err != nil {
		return Commitment{}, err
	}
	s.commitments[c.ID] = &stored{c: c, periods: map[string]*period{}, versions: []*versionRecord{firstVersion(workspace, c)}}
	s.indexPayers(s.commitments[c.ID])
	s.restale(now, StaleCommitment, func(snap *snapshot) bool { return snap.key.Provider == c.Provider })
	s.staleUnknown(now, c.ID)
	return c, nil
}

func zeroText(text string) bool { return text == "0" }

func (r *Registry) RecordPeriod(workspace, id, month string, number int, facts Facts) (RevisionState, error) {
	if len(facts.Lines) > r.limits.Lines || len(facts.Adjustments) > r.limits.Lines {
		return RevisionState{}, ErrLimit
	}
	canonical, formed := r.factsForm(facts)
	if !validID(workspace) || !validID(id) || !validMonth(month) || number < 1 || number > 1000 || !formed {
		return RevisionState{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return RevisionState{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return RevisionState{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return RevisionState{}, err
	}
	p := st.periods[month]
	count := 0
	if p != nil {
		count = len(p.revisions)
	}
	if number <= count {
		existing := p.revisions[number-1]
		if !sameFacts(existing.facts, canonical) {
			return RevisionState{}, ErrConflict
		}
		return viewRevision(existing), nil
	}
	if number > count+1 || month < st.c.First || month > st.endMonth() {
		return RevisionState{}, ErrRejected
	}
	if st.c.Payment == PaymentNone {
		if !zeroText(canonical.Amortized) {
			return RevisionState{}, ErrRejected
		}
		for _, line := range canonical.Lines {
			if !zeroText(line.Amortized) {
				return RevisionState{}, ErrRejected
			}
		}
	}
	for _, a := range canonical.Adjustments {
		if exchange(a.Kind) {
			if err := s.exchangeLinked(st, a); err != nil {
				return RevisionState{}, err
			}
		}
	}
	if count >= r.limits.Revisions {
		return RevisionState{}, ErrLimit
	}
	stamps := st.stamps(month)
	digest := periodDigest(workspace, st.c, month, number, canonical, stamps)
	op := Op{Kind: OpPeriod, At: now, Workspace: workspace, ID: id, Month: month, Number: number, Facts: factsRecord(canonical), Result: &ResultRecord{Digest: digest}}
	if err := r.note(op, factsLines(canonical)...); err != nil {
		return RevisionState{}, err
	}
	if p == nil {
		p = &period{}
		st.periods[month] = p
	}
	for _, earlier := range p.revisions {
		if earlier.state == StateWritten {
			earlier.state = StateSuperseded
		}
	}
	rev := &revision{number: number, versions: stamps, facts: canonical, state: StateWritten, writtenAt: now, reasons: []string{}, digest: digest}
	p.revisions = append(p.revisions, rev)
	s.reindex(st, month, p)
	s.restaleCiting(now, StaleRevision, st)
	return viewRevision(rev), nil
}

func (s *space) find(id string) (*stored, error) {
	if s.commitments[id] == nil {
		return nil, ErrNotFound
	}
	return s.commitments[id], nil
}

func viewRevision(rev *revision) RevisionState {
	return RevisionState{Revision: rev.number, State: rev.state, Reasons: append([]string{}, rev.reasons...), Digest: rev.digest, WrittenAt: rev.writtenAt, JudgedAt: rev.judgedAt}
}

func (r *Registry) sum(texts ...string) exact.Fraction {
	return sumOf(r.profile, texts...)
}

func sumOf(profile decimal.Profile, texts ...string) exact.Fraction {
	total := exact.Whole(0)
	for _, text := range texts {
		value, _ := decimal.Parse(profile, text)
		made, _ := exact.Of(value)
		total = total.Plus(made)
	}
	return total
}

func same(a, b exact.Fraction) bool { return !a.Less(b) && !b.Less(a) }

func (r *Registry) Seal(workspace, id, month string, number int) (RevisionState, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) || number < 1 || number > 1000 {
		return RevisionState{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return RevisionState{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return RevisionState{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return RevisionState{}, err
	}
	p := st.periods[month]
	if p == nil || number > len(p.revisions) {
		return RevisionState{}, ErrNotFound
	}
	rev := p.revisions[number-1]
	if rev != p.highest() {
		return RevisionState{}, ErrRejected
	}
	if rev.state == StateSealed {
		return viewRevision(rev), nil
	}
	if !st.outsideTerm(month) && !sameStamps(rev.versions, st.stamps(month)) {
		return RevisionState{}, ErrConflict
	}
	reasons := []string{}
	for _, line := range rev.facts.Lines {
		if line.Commitment != id {
			reasons = append(reasons, ReasonForeignCommitment)
			break
		}
	}
	if s.duplicate(st, p, rev) {
		reasons = append(reasons, ReasonDuplicateSource)
	}
	recurring, amortized := []string{}, []string{}
	for _, line := range rev.facts.Lines {
		recurring, amortized = append(recurring, line.Recurring), append(amortized, line.Amortized)
	}
	if !same(r.sum(recurring...), r.sum(rev.facts.Recurring)) || !same(r.sum(amortized...), r.sum(rev.facts.Amortized)) {
		reasons = append(reasons, ReasonCostNotPreserved)
	}
	if r.prepaidExceeded(st, month, rev) {
		reasons = append(reasons, ReasonPrepaidExceeded)
	}
	reasons = append(reasons, st.termReasons(month, rev.facts.Lines)...)
	if s.unpaired(st, rev) {
		reasons = append(reasons, ReasonExchangeUnpaired)
	}
	if r.balanceDiffers(st, month, rev) {
		reasons = append(reasons, ReasonPrepaidBalanceDiffers)
	}
	state := StateSealed
	if len(reasons) > 0 {
		state = StateHeld
	}
	result := &ResultRecord{State: state}
	if len(reasons) > 0 {
		result.Reasons = reasons
	}
	if err := r.note(Op{Kind: OpSeal, At: now, Workspace: workspace, ID: id, Month: month, Number: number, Result: result}); err != nil {
		return RevisionState{}, err
	}
	rev.reasons, rev.judgedAt, rev.state = reasons, now, state
	s.reindex(st, month, p)
	s.restaleCiting(now, StaleSeal, st)
	return viewRevision(rev), nil
}

func (r *Registry) Current(workspace, id, month string) (CurrentView, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) {
		return CurrentView{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return CurrentView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return CurrentView{}, err
	}
	state, top := s.currentOf(st, month)
	if top == nil {
		return CurrentView{}, ErrNotFound
	}
	return CurrentView{State: state, Revision: top.number, Digest: top.digest}, nil
}

func (r *Registry) Revisions(workspace, id, month string) ([]RevisionState, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) {
		return nil, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return nil, err
	}
	p := st.periods[month]
	if p == nil {
		return nil, ErrNotFound
	}
	out := make([]RevisionState, 0, len(p.revisions))
	for _, rev := range p.revisions {
		out = append(out, viewRevision(rev))
	}
	return out, nil
}

func (r *Registry) Revision(workspace, id, month string, number int) (Period, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) || number < 1 || number > 1000 {
		return Period{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return Period{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return Period{}, err
	}
	p := st.periods[month]
	if p == nil || number > len(p.revisions) {
		return Period{}, ErrNotFound
	}
	rev := p.revisions[number-1]
	if rev != p.highest() || rev.state != StateSealed {
		return Period{}, ErrRejected
	}
	return r.periodOf(st, month, rev), nil
}

func (r *Registry) Commitment(workspace, id string) (Commitment, error) {
	if !validID(workspace) || !validID(id) {
		return Commitment{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return Commitment{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return Commitment{}, err
	}
	return st.c, nil
}
