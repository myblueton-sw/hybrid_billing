package commitment

import (
	"sort"
	"time"
)

const (
	SnapshotPrepared  = "prepared"
	SnapshotReleased  = "released"
	SnapshotStale     = "stale"
	SnapshotWithdrawn = "withdrawn"
	SnapshotReplaced  = "replaced"

	StaleCommitment   = "commitment"
	StaleRevision     = "revision"
	StaleSeal         = "seal"
	StaleVersion      = "version"
	StaleInput        = "input"
	StaleDismissal    = "dismissal"
	StaleRecovery     = "recovery"
	StaleNewerRelease = "newer_release"

	ReasonSelfApproval    = "self_approval_denied"
	ReasonAcknowledgeLoss = "acknowledge_loss"

	CurrentNotRecorded = "not_recorded"

	snapshotLabel    = "commitment_snapshot_v1"
	citationLabel    = "commitment_citation_v1"
	defaultSnapshots = 10000
)

type SnapshotKey struct {
	Provider string
	Payer    string
	Month    string
}

type SnapshotHold struct {
	Reason string
	Keys   []string
}

type SnapshotCommitment struct {
	ID             string
	Current        string
	Revision       int
	PeriodDigest   string
	Versions       []VersionStamp
	Payers         []string
	VersionChanged bool
	AssignedTo     string
	Excluded       bool
}

type CountAnswer struct {
	CountKey string
	Answer   CompletenessAnswer
}

type CurrencyAnswer struct {
	Currency string
	Answer   ReconcileAnswer
}

type TraceStep struct {
	Name         string
	Commitment   string
	InputDigests []string
	OutputDigest string
}

type Trace struct {
	Steps []TraceStep
}

type SnapshotView struct {
	SnapshotKey
	Number            int
	State             string
	Complete          bool
	Holds             []SnapshotHold
	Commitments       []SnapshotCommitment
	Inputs            []InputView
	Dismissals        []DismissalView
	Completeness      []CountAnswer
	Reconcile         []CurrencyAnswer
	Usage             UsageRows
	Allocations       []AllocationView
	Sales             []Sale
	LossToAcknowledge bool
	EvidenceDigest    string
	Digest            string
	Trace             Trace
	Preparer          string
	PreparedAt        time.Time
	Releaser          string
	ReleasedAt        time.Time
	AcknowledgedLoss  bool
	StaleCause        string
	StaleAt           time.Time
	allocations       []Allocation
}

func (v SnapshotView) StoredAllocations() []Allocation {
	return append([]Allocation{}, v.allocations...)
}

type member struct {
	st             *stored
	top            *revision
	current        string
	rev            *revision
	stamps         []VersionStamp
	payers         []string
	versionChanged bool
	moved          bool
	excluded       bool
	assigned       *dismissalRecord
	history        []string
	recoveries     []*recoveryRecord
}

type evidence struct {
	key        SnapshotKey
	members    []*member
	inputs     ApprovedInputs
	records    map[string]*inputRecord
	dismissals []*dismissalRecord
	people     map[string]bool
	digest     string
}

func (s *space) currentOf(st *stored, month string) (string, *revision) {
	p := st.periods[month]
	if p == nil {
		if st.outsideTerm(month) {
			return CurrentOutsideTerm, nil
		}
		return CurrentNotRecorded, nil
	}
	top := p.highest()
	switch {
	case st.outsideTerm(month):
		return CurrentOutsideTerm, top
	case !sameStamps(top.versions, st.stamps(month)):
		return CurrentVersionChanged, top
	case top.state == StateSealed:
		return CurrentSealed, top
	case top.state == StateHeld:
		return CurrentCorrectionHeld, top
	}
	return CurrentNotJudged, top
}

func movedOnly(rev *revision) bool {
	moved := false
	for _, reason := range rev.reasons {
		switch reason {
		case ReasonPayerMovedInMonth:
			moved = true
		case ReasonScopeMismatch:
		default:
			return false
		}
	}
	return moved
}

func (st *stored) scopeFits(month, payer string, lines []Line) bool {
	group := []Version{}
	for _, record := range st.inForce(month) {
		if record.v.Payer == payer {
			group = append(group, record.v)
		}
	}
	for _, line := range lines {
		if line.Kind == LineUsed && !covers(group, line.Account) {
			return false
		}
	}
	return true
}

func (s *space) assignment(st *stored, month string) *dismissalRecord {
	record := s.approvedDismissal(st.c.Provider, "", month, HoldPayerMoved, st.c.ID)
	payers := st.payersIn(month)
	if record == nil || len(payers) < 2 || !contains(payers, record.d.AssignTo) {
		return nil
	}
	return record
}

func (s *space) settled(st *stored, month string) *revision {
	current, top := s.currentOf(st, month)
	if current == CurrentSealed {
		return top
	}
	if current != CurrentCorrectionHeld || !movedOnly(top) {
		return nil
	}
	if a := s.assignment(st, month); a != nil && st.scopeFits(month, a.d.AssignTo, top.facts.Lines) {
		return top
	}
	return nil
}

func (s *space) memberOf(st *stored, key SnapshotKey) *member {
	m := &member{st: st, stamps: st.stamps(key.Month), payers: st.payersIn(key.Month), recoveries: []*recoveryRecord{}, history: []string{}}
	m.current, m.top = s.currentOf(st, key.Month)
	inForce := 0
	for _, record := range st.inForce(key.Month) {
		if record.v.Payer == key.Payer {
			inForce++
		}
	}
	m.versionChanged = inForce > 1
	m.assigned = s.assignment(st, key.Month)
	switch {
	case m.assigned != nil && m.assigned.d.AssignTo != key.Payer:
		m.excluded = true
	case m.current == CurrentSealed:
		m.rev = m.top
	case m.current == CurrentCorrectionHeld && movedOnly(m.top) && m.assigned == nil:
		m.moved = true
	case m.current == CurrentCorrectionHeld && movedOnly(m.top) && st.scopeFits(key.Month, key.Payer, m.top.facts.Lines):
		m.rev = m.top
	}
	months := []string{}
	for month := range st.periods {
		if month <= key.Month && !st.outsideTerm(month) {
			months = append(months, month)
		}
	}
	sort.Strings(months)
	for _, month := range months {
		rev := st.periods[month].current()
		m.history = append(m.history, month, rev.digest, rev.state)
	}
	for _, record := range st.recoveries {
		if record.counted() {
			m.recoveries = append(m.recoveries, record)
		}
	}
	return m
}

func (s *space) payerMonth(provider, payer, month string) []string {
	ids := []string{}
	for id := range s.payers[payerKey{provider: provider, payer: payer}] {
		for _, record := range s.commitments[id].inForce(month) {
			if record.v.Payer == payer {
				ids = append(ids, id)
				break
			}
		}
	}
	sort.Strings(ids)
	return ids
}

func (s *space) indexPayers(st *stored) {
	for _, record := range st.versions {
		key := payerKey{provider: st.c.Provider, payer: record.v.Payer}
		if s.payers[key] == nil {
			s.payers[key] = map[string]struct{}{}
		}
		s.payers[key][st.c.ID] = struct{}{}
	}
}

type payerKey struct {
	provider string
	payer    string
}

func (s *space) evidence(key SnapshotKey) *evidence {
	ev := &evidence{key: key, members: []*member{}, records: map[string]*inputRecord{}, dismissals: []*dismissalRecord{}, people: map[string]bool{}}
	for _, id := range s.payerMonth(key.Provider, key.Payer, key.Month) {
		ev.members = append(ev.members, s.memberOf(s.commitments[id], key))
	}
	ev.inputs = s.inForceInputs(key.Provider, key.Payer, key.Month)
	for _, view := range ev.inputs.Inputs {
		ev.records[view.Kind] = s.inputRecord(view.Kind, key.Provider, key.Payer, view.Number)
	}
	ev.dismissals = append(ev.dismissals, s.dismissed[key]...)
	sort.Slice(ev.dismissals, func(a, b int) bool { return ev.dismissals[a].digest < ev.dismissals[b].digest })
	p := newPrinter(citationLabel)
	p.fields(key.Provider, key.Payer, key.Month)
	p.number(len(ev.members))
	for _, m := range ev.members {
		p.fields(m.st.c.ID, m.current)
		if m.top != nil {
			p.field(m.top.digest)
		} else {
			p.field("")
		}
		p.number(len(m.stamps))
		for _, stamp := range m.stamps {
			p.number(stamp.Number)
			p.field(stamp.Digest)
			record := m.st.versions[stamp.Number-1]
			ev.cite(record.v.Author, record.approver)
		}
		p.fields(flag(m.moved), flag(m.excluded))
		if m.assigned != nil {
			p.field(m.assigned.digest)
			ev.cite(m.assigned.d.Author, m.assigned.approver)
		} else {
			p.field("")
		}
		p.number(len(m.history))
		p.fields(m.history...)
		p.number(len(m.recoveries))
		for _, record := range m.recoveries {
			p.fields(record.entry.ID, record.status)
			ev.cite(record.author, record.approver, record.reversalAuthor, record.reversalApprover)
		}
	}
	p.number(len(ev.inputs.Inputs))
	for _, view := range ev.inputs.Inputs {
		p.field(view.Digest)
		ev.cite(view.Author, view.Approver)
	}
	p.number(len(ev.inputs.Missing))
	p.fields(ev.inputs.Missing...)
	p.number(len(ev.dismissals))
	for _, record := range ev.dismissals {
		p.field(record.digest)
		ev.cite(record.d.Author, record.approver)
	}
	ev.digest = p.hex()
	return ev
}

func (ev *evidence) cite(people ...string) {
	for _, person := range people {
		if person != "" {
			ev.people[person] = true
		}
	}
}

func flag(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

func (ev *evidence) dismissed(finding, key string) bool {
	for _, record := range ev.dismissals {
		if record.d.Finding == finding && record.d.Key == key {
			return true
		}
	}
	return false
}
