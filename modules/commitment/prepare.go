package commitment

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type answers struct {
	completeness map[string]CompletenessAnswer
	reconcile    map[string]ReconcileAnswer
	usage        UsageRows
	mismatched   []string
}

type snapshot struct {
	key      SnapshotKey
	number   int
	state    string
	ev       *evidence
	view     SnapshotView
	preparer string
	portKeys map[string]bool
	unknown  map[string]bool
}

func (m *member) included() bool { return m.rev != nil && !m.excluded }

func (ev *evidence) asks() ([]string, []string, []Mapping) {
	keys, currencies := map[string]bool{}, map[string]bool{}
	for _, m := range ev.members {
		if m.excluded {
			continue
		}
		currencies[m.st.c.Currency] = true
		if m.included() && m.rev.facts.Source.CountKey != "" {
			keys[m.rev.facts.Source.CountKey] = true
		}
	}
	var mappings []Mapping
	if record := ev.records[InputAttribution]; record != nil {
		mappings = record.in.Attribution.Mappings
	}
	return sortedKeys(keys), sortedKeys(currencies), mappings
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func (r *Registry) ask(ports Ports, workspace string, ev *evidence) (answers, error) {
	keys, currencies, mappings := ev.asks()
	out := answers{completeness: map[string]CompletenessAnswer{}, reconcile: map[string]ReconcileAnswer{}}
	for _, key := range keys {
		answer, err := r.askCompleteness(ports, workspace, key)
		if err != nil {
			return answers{}, err
		}
		out.completeness[key] = answer
	}
	for _, currency := range currencies {
		answer, err := r.askReconciliation(ports, workspace, ev.key.Provider, ev.key.Payer, ev.key.Month, currency)
		if err != nil {
			return answers{}, err
		}
		out.reconcile[currency] = answer
	}
	usage, err := r.askUsage(ports, workspace, ev.key.Provider, ev.key.Payer, ev.key.Month)
	if err != nil {
		return answers{}, err
	}
	out.usage = usage
	out.mismatched = []string{}
	if len(mappings) > 0 {
		out.mismatched, err = r.accountsMismatched(ports, workspace, mappings, []string{ev.key.Month})
		if err != nil {
			return answers{}, err
		}
	}
	return out, nil
}

type judgement struct {
	holds       []SnapshotHold
	allocations []Allocation
	sales       []Sale
	loss        bool
}

func (j *judgement) hold(reason string, keys []string) {
	if len(keys) == 0 {
		return
	}
	set := map[string]bool{}
	for _, key := range keys {
		set[key] = true
	}
	j.holds = append(j.holds, SnapshotHold{Reason: reason, Keys: sortedKeys(set)})
}

func (r *Registry) judge(s *space, ev *evidence, ans answers) (judgement, error) {
	j := judgement{holds: []SnapshotHold{}}
	month := ev.key.Month
	included := []*member{}
	notSealed, moved, incomplete := []string{}, []string{}, []string{}
	for _, m := range ev.members {
		switch {
		case m.excluded:
		case m.moved:
			moved = append(moved, m.st.c.ID)
		case m.rev == nil:
			notSealed = append(notSealed, m.st.c.ID)
		default:
			included = append(included, m)
			if src := m.rev.facts.Source; src.CountKey != "" {
				answer := ans.completeness[src.CountKey]
				if !answer.Counted || !answer.Usable || answer.Run != src.Run || answer.Manifest != src.Manifest {
					incomplete = append(incomplete, src.CountKey)
				}
			}
		}
	}
	j.hold(HoldCommitmentNotSealed, notSealed)
	j.hold(HoldSourceIncomplete, incomplete)
	j.hold(HoldNoApprovedInput, ev.inputs.Missing)
	j.hold(HoldAttributionMismatch, ans.mismatched)
	notReady, unreconciled := []string{}, []string{}
	for currency, answer := range ans.reconcile {
		if !answer.Ready {
			notReady = append(notReady, currency)
		}
		purchased, lines, any := exact.Whole(0), exact.Whole(0), false
		for _, m := range ev.members {
			if !m.excluded && m.st.c.Currency == currency && m.st.c.First == month {
				purchased, any = purchased.Plus(r.sum(m.st.c.Prepaid)), true
			}
		}
		for _, line := range answer.PurchaseLines {
			if line.Category == PurchaseCategory && line.Currency == currency {
				lines = lines.Plus(r.sum(line.Amount))
			}
		}
		if any && !same(purchased, lines) {
			unreconciled = append(unreconciled, currency)
		}
	}
	j.hold(HoldReconcileNotReady, notReady)
	j.hold(HoldPurchaseUnreconciled, unreconciled)
	r.judgeUsage(s, ev, ans.usage, included, &j)
	unpaired, differs, open := []string{}, []string{}, []string{}
	for _, m := range included {
		if s.unpaired(m.st, m.rev) {
			unpaired = append(unpaired, m.st.c.ID)
		}
		if r.balanceDiffers(m.st, month, m.rev) {
			differs = append(differs, m.st.c.ID)
		}
		if r.amortizationOpen(s, m.st, month) {
			open = append(open, m.st.c.ID)
		}
	}
	j.hold(HoldExchangeUnpaired, unpaired)
	j.hold(HoldBalanceDiffers, differs)
	j.hold(HoldAmortizationOpen, open)
	unattributed := []string{}
	bearer := ""
	if policy := ev.records[InputAllocation]; policy != nil {
		bearer = policy.in.Allocation.CreditCustomer
	}
	for _, m := range included {
		for _, a := range m.rev.facts.Adjustments {
			if a.Kind == AdjustCredit && a.Line == "" && bearer == "" {
				unattributed = append(unattributed, m.st.c.ID)
			}
		}
	}
	j.hold(HoldCreditUnattributed, unattributed)
	if err := r.allocateAll(ev, included, &j); err != nil {
		return judgement{}, err
	}
	j.hold(HoldPayerMoved, moved)
	return j, nil
}

func (r *Registry) amortizationOpen(s *space, st *stored, month string) bool {
	if month != st.endMonth() || st.c.Payment == PaymentNone {
		return false
	}
	balance := r.sum(st.c.Prepaid)
	for _, each := range monthsOf(st.c.First, month) {
		rev := s.settled(st, each)
		if rev == nil {
			return true
		}
		balance = balance.Minus(r.net(rev.facts))
	}
	return balance.Sign() != 0
}

func (r *Registry) judgeUsage(s *space, ev *evidence, usage UsageRows, included []*member, j *judgement) {
	members, waiting := map[string]*member{}, map[string]bool{}
	for _, m := range included {
		members[m.st.c.ID] = m
	}
	for _, m := range ev.members {
		waiting[m.st.c.ID] = !m.excluded && !m.included()
	}
	rows := map[string]UsageRow{}
	for _, row := range usage.Rows {
		rows[row.Key] = row
	}
	unknown, unlinked, without, over, partial := []string{}, []string{}, []string{}, []string{}, []string{}
	covered := map[string]exact.Fraction{}
	for _, m := range included {
		for _, line := range m.rev.facts.Lines {
			if line.Kind != LineUsed {
				continue
			}
			key := benefitKey(line)
			if _, found := rows[key]; !found {
				if !ev.dismissed(HoldBenefitWithoutUsage, key) {
					without = append(without, key)
				}
				continue
			}
			if _, seen := covered[key]; !seen {
				covered[key] = exact.Whole(0)
			}
			covered[key] = covered[key].Plus(r.sum(line.List))
		}
	}
	for _, row := range usage.Rows {
		if row.Commitment == "" {
			continue
		}
		known := s.commitments[row.Commitment]
		switch {
		case known == nil || known.c.Provider != ev.key.Provider:
			if !ev.dismissed(HoldUnknownCommitment, row.Key) {
				unknown = append(unknown, row.Key)
			}
		case waiting[row.Commitment]:
		case !linked(members[row.Commitment], row.Key):
			if !ev.dismissed(HoldUsageUnlinked, row.Key) {
				unlinked = append(unlinked, row.Key)
			}
		}
	}
	for key, total := range covered {
		row := rows[key]
		switch {
		case row.ListCost == "":
			partial = append(partial, key)
		case r.sum(row.ListCost).Less(total):
			over = append(over, key)
		case total.Less(r.sum(row.ListCost)):
			partial = append(partial, key)
		}
	}
	j.hold(HoldUnknownCommitment, unknown)
	j.hold(HoldUsageUnlinked, unlinked)
	j.hold(HoldBenefitWithoutUsage, without)
	j.hold(HoldOverCovered, over)
	j.hold(HoldPartialCoverage, partial)
}

func linked(m *member, key string) bool {
	if m == nil {
		return false
	}
	for _, line := range m.rev.facts.Lines {
		if line.Kind == LineUsed && benefitKey(line) == key {
			return true
		}
	}
	return false
}

func benefitKey(line Line) string {
	if line.Usage == "" {
		return line.Source
	}
	return line.Usage
}

func (r *Registry) periodOf(st *stored, month string, rev *revision) Period {
	return Period{made: true, profile: r.profile, limits: r.limits, commitment: st.c, month: month, revision: rev.number, versions: append([]VersionStamp{}, rev.versions...),
		recovered: st.recoveredIn(rev.versions), allRecover: st.recoversAll(rev.versions), facts: copyFacts(rev.facts), digest: rev.digest}
}

func (r *Registry) allocateAll(ev *evidence, included []*member, j *judgement) error {
	attribution, policy, sales := ev.records[InputAttribution], ev.records[InputAllocation], ev.records[InputSale]
	if attribution == nil || policy == nil || sales == nil {
		return nil
	}
	held := map[string][]string{}
	for _, m := range included {
		a, err := Allocate(r.periodOf(m.st, ev.key.Month, m.rev), attribution.in.Attribution, policy.in.Allocation)
		if err != nil {
			return err
		}
		view := a.View()
		if view.Hold != "" {
			held[view.Hold] = append(held[view.Hold], m.st.c.ID)
			continue
		}
		policies := []SalePolicy{}
		for _, s := range sales.in.Sales {
			if a.customers[s.Customer] != nil {
				policies = append(policies, s)
			}
		}
		sale, err := Sell(a, policies)
		if err != nil {
			return err
		}
		for _, charge := range sale.Charges {
			switch charge.Hold {
			case "":
			case HoldNegativeSavings:
				j.loss = true
			default:
				held[charge.Hold] = append(held[charge.Hold], m.st.c.ID)
			}
		}
		j.loss = j.loss || sale.BelowCost
		j.allocations, j.sales = append(j.allocations, a), append(j.sales, sale)
	}
	for _, reason := range []string{HoldAccountNotAttributed, HoldNoBasis, HoldCreditExceedsUse, HoldNoSalePolicy, HoldRecoveredWithSavingsShare} {
		j.hold(reason, held[reason])
	}
	return nil
}

func (r *Registry) PrepareSnapshot(workspace string, key SnapshotKey, preparer string, ports Ports) (SnapshotView, error) {
	if !validID(workspace) || !validID(key.Provider) || !validID(key.Payer) || !validMonth(key.Month) || !validID(preparer) {
		return SnapshotView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return SnapshotView{}, err
	}
	t, ports := taped(ports)
	if err := r.holds(ports, workspace, preparer, RightOperate); err != nil {
		return SnapshotView{}, err
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return SnapshotView{}, err
	}
	ev := s.evidence(key)
	s.mu.Unlock()
	if len(ev.members) == 0 {
		return SnapshotView{}, ErrNotFound
	}
	ans, err := r.ask(ports, workspace, ev)
	if err != nil {
		return SnapshotView{}, err
	}
	if ev.collides(ans.usage) {
		return SnapshotView{}, ErrUnavailable
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return SnapshotView{}, err
	}
	defer s.mu.Unlock()
	if again := s.evidence(key); again.digest != ev.digest {
		return SnapshotView{}, Refusal{Reason: ReasonEvidenceStale}
	}
	if s.snapshotCount >= r.limits.Snapshots {
		return SnapshotView{}, ErrLimit
	}
	j, err := r.judge(s, ev, ans)
	if err != nil {
		return SnapshotView{}, err
	}
	snap := &snapshot{key: key, number: len(s.snapshots[key]) + 1, state: SnapshotPrepared, ev: ev, preparer: preparer, portKeys: map[string]bool{}, unknown: map[string]bool{}}
	snap.view = r.snapshotView(workspace, snap, ans, j, now)
	for _, row := range ans.usage.Rows {
		if row.Commitment != "" && s.commitments[row.Commitment] == nil {
			snap.unknown[row.Commitment] = true
		}
	}
	op := Op{Kind: OpSnapshotPrepare, At: now, Workspace: workspace, Actor: preparer, Provider: key.Provider, Payer: key.Payer, Month: key.Month, Number: snap.number,
		Result: &ResultRecord{Digest: snap.view.Digest}}
	if err := r.note(op, t.lines...); err != nil {
		return SnapshotView{}, err
	}
	for _, older := range s.snapshots[key] {
		if older.state == SnapshotPrepared {
			older.state, older.view.State = SnapshotReplaced, SnapshotReplaced
		}
	}
	s.snapshots[key] = append(s.snapshots[key], snap)
	s.snapshotCount++
	return snap.copyView(), nil
}

func (r *Registry) snapshotView(workspace string, snap *snapshot, ans answers, j judgement, now time.Time) SnapshotView {
	ev := snap.ev
	v := SnapshotView{SnapshotKey: snap.key, Number: snap.number, State: SnapshotPrepared, Complete: len(j.holds) == 0, Holds: j.holds, Commitments: []SnapshotCommitment{},
		Inputs: append([]InputView{}, ev.inputs.Inputs...), Dismissals: []DismissalView{}, Completeness: []CountAnswer{}, Reconcile: []CurrencyAnswer{}, Usage: ans.usage,
		Allocations: []AllocationView{}, Sales: []Sale{}, EvidenceDigest: ev.digest, Preparer: snap.preparer, PreparedAt: now, allocations: []Allocation{}}
	trace := []TraceStep{}
	for _, m := range ev.members {
		row := SnapshotCommitment{ID: m.st.c.ID, Current: m.current, Versions: append([]VersionStamp{}, m.stamps...), Payers: append([]string{}, m.payers...), VersionChanged: m.versionChanged, Excluded: m.excluded}
		if m.top != nil {
			row.Revision, row.PeriodDigest = m.top.number, m.top.digest
		}
		if m.assigned != nil {
			row.AssignedTo = m.assigned.d.AssignTo
		}
		v.Commitments = append(v.Commitments, row)
		if m.included() {
			stamps := []string{}
			for _, stamp := range m.stamps {
				stamps = append(stamps, stamp.Digest)
			}
			trace = append(trace, TraceStep{Name: "facts", Commitment: row.ID, InputDigests: stamps, OutputDigest: row.PeriodDigest},
				TraceStep{Name: "seal", Commitment: row.ID, InputDigests: []string{row.PeriodDigest}, OutputDigest: row.PeriodDigest})
		}
	}
	for _, record := range ev.dismissals {
		v.Dismissals = append(v.Dismissals, record.view())
	}
	for _, key := range sortedAnswerKeys(ans.completeness) {
		v.Completeness = append(v.Completeness, CountAnswer{CountKey: key, Answer: ans.completeness[key]})
		snap.portKeys[key] = true
	}
	currencies := []string{}
	for currency := range ans.reconcile {
		currencies = append(currencies, currency)
	}
	sort.Strings(currencies)
	for _, currency := range currencies {
		v.Reconcile = append(v.Reconcile, CurrencyAnswer{Currency: currency, Answer: ans.reconcile[currency]})
		for _, run := range ans.reconcile[currency].Runs {
			snap.portKeys[run.ID] = true
		}
	}
	snap.portKeys[ans.usage.CountKey], snap.portKeys[ans.usage.Run] = true, true
	evidenceInputs := []string{}
	for _, step := range trace {
		if step.Name == "seal" {
			evidenceInputs = append(evidenceInputs, step.OutputDigest)
		}
	}
	for _, view := range v.Inputs {
		evidenceInputs = append(evidenceInputs, view.Digest)
	}
	for _, view := range v.Dismissals {
		evidenceInputs = append(evidenceInputs, view.Digest)
	}
	trace = append(trace, TraceStep{Name: "snapshot", InputDigests: evidenceInputs, OutputDigest: ev.digest})
	if v.Complete {
		v.LossToAcknowledge = j.loss
		for index, a := range j.allocations {
			view := a.View()
			v.Allocations = append(v.Allocations, view)
			v.Sales = append(v.Sales, j.sales[index])
			v.allocations = append(v.allocations, a)
			inputs := []string{view.PeriodDigest}
			for _, kind := range []string{InputAttribution, InputAllocation} {
				inputs = append(inputs, ev.records[kind].digest)
			}
			trace = append(trace, TraceStep{Name: "allocation", Commitment: view.Commitment, InputDigests: inputs, OutputDigest: view.Digest},
				TraceStep{Name: "sale", Commitment: view.Commitment, InputDigests: []string{view.Digest, ev.records[InputSale].digest}, OutputDigest: j.sales[index].Digest})
		}
	}
	v.Trace = Trace{Steps: trace}
	v.Digest = snapshotDigest(workspace, v)
	return v
}

func (ev *evidence) collides(usage UsageRows) bool {
	sources := map[string]bool{}
	for _, m := range ev.members {
		if m.top == nil {
			continue
		}
		for _, line := range m.top.facts.Lines {
			if benefitKey(line) != line.Source {
				sources[line.Source] = true
			}
		}
	}
	for _, row := range usage.Rows {
		if sources[row.Key] {
			return true
		}
	}
	return false
}

func sortedAnswerKeys(set map[string]CompletenessAnswer) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

func snapshotDigest(workspace string, v SnapshotView) string {
	p := newPrinter(snapshotLabel)
	p.fields(workspace, v.Provider, v.Payer, v.Month, v.EvidenceDigest)
	p.number(len(v.Commitments))
	for _, c := range v.Commitments {
		p.fields(c.ID, c.PeriodDigest, flag(c.VersionChanged), flag(c.Excluded), c.AssignedTo)
	}
	p.number(len(v.Inputs))
	for _, in := range v.Inputs {
		p.field(in.Digest)
	}
	p.number(len(v.Dismissals))
	for _, d := range v.Dismissals {
		p.fields(d.Finding, d.Key, d.Digest)
	}
	p.number(len(v.Completeness))
	for _, c := range v.Completeness {
		p.fields(c.CountKey, flag(c.Answer.Found), flag(c.Answer.Counted), flag(c.Answer.Usable), c.Answer.Run, c.Answer.Manifest)
	}
	p.number(len(v.Reconcile))
	for _, c := range v.Reconcile {
		p.fields(c.Currency, flag(c.Answer.Ready))
		p.number(len(c.Answer.Runs))
		for _, run := range c.Answer.Runs {
			p.fields(run.ID, run.Verdict)
		}
		p.number(len(c.Answer.PurchaseLines))
		for _, line := range c.Answer.PurchaseLines {
			p.fields(line.Category, line.Amount, line.Currency)
		}
	}
	p.fields(v.Usage.CountKey, v.Usage.Run, v.Usage.Manifest)
	p.number(len(v.Usage.Rows))
	for _, row := range v.Usage.Rows {
		p.fields(row.Key, row.ListCost, row.Commitment)
	}
	p.number(len(v.Holds))
	for _, hold := range v.Holds {
		p.field(hold.Reason)
		p.number(len(hold.Keys))
		p.fields(hold.Keys...)
	}
	p.field(flag(v.LossToAcknowledge))
	p.number(len(v.Allocations))
	for index, a := range v.Allocations {
		p.fields(a.Digest, v.Sales[index].Digest)
	}
	return p.hex()
}
