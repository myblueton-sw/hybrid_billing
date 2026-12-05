package commitment

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

const (
	EvidenceIssuedDocument = "issued_document"
	EvidenceExternal       = "external"

	RecoveryPending         = "pending"
	RecoveryApproved        = "approved"
	RecoveryReversalPending = "reversal_pending"
	RecoveryReversed        = "reversed"

	RefusalRecoveryExceedsPurchase = "recovery_exceeds_purchase"
	RefusalCustomerNotRecovered    = "customer_not_recovered"

	maxRecoveries = 1000
)

type Evidence struct {
	Kind      string
	Reference string
}

type RecoveryEntry struct {
	ID       string
	Customer string
	Amount   string
	Currency string
	Evidence Evidence
}

type RecoveryView struct {
	Entry            RecoveryEntry
	Status           string
	Author           string
	Approver         string
	ReversalAuthor   string
	ReversalApprover string
	RecordedAt       time.Time
	ApprovedAt       time.Time
	ReversedAt       time.Time
}

type CustomerLedger struct {
	Customer  string
	Recovered string
}

type RecoveryLedger struct {
	Commitment         string
	Currency           string
	Basis              string
	Recovered          string
	Unrecovered        string
	RecoveredCustomers []string
	Customers          []CustomerLedger
	Entries            []RecoveryView
	totals             map[string]exact.Fraction
}

type CustomerRecovery struct {
	Customer    string
	Share       string
	Recovered   string
	Unrecovered string
}

type Refusal struct{ Reason string }

func (e Refusal) Error() string { return "a recorded state or rule refuses this request: " + e.Reason }

func (e Refusal) Is(target error) bool { return target == ErrRejected }

type recoveryRecord struct {
	entry            RecoveryEntry
	status           string
	author           string
	approver         string
	reversalAuthor   string
	reversalApprover string
	recordedAt       time.Time
	approvedAt       time.Time
	reversedAt       time.Time
}

func (record *recoveryRecord) view() RecoveryView {
	return RecoveryView{Entry: record.entry, Status: record.status, Author: record.author, Approver: record.approver, ReversalAuthor: record.reversalAuthor,
		ReversalApprover: record.reversalApprover, RecordedAt: record.recordedAt, ApprovedAt: record.approvedAt, ReversedAt: record.reversedAt}
}

func (record *recoveryRecord) counted() bool {
	return record.status == RecoveryApproved || record.status == RecoveryReversalPending
}

func (st *stored) recovery(entryID string) *recoveryRecord {
	for _, record := range st.recoveries {
		if record.entry.ID == entryID {
			return record
		}
	}
	return nil
}

func (r *Registry) recoveryBasis(st *stored) exact.Fraction {
	basis := r.sum(st.c.Prepaid)
	for month, q := range st.periods {
		if st.outsideTerm(month) {
			continue
		}
		for _, a := range q.current().facts.Adjustments {
			switch a.Kind {
			case AdjustExchangeIn:
				basis = basis.Plus(r.sum(a.Amount))
			case AdjustRefund, AdjustExchangeOut:
				basis = basis.Minus(r.sum(a.Amount))
			}
		}
	}
	return basis
}

func (r *Registry) recovered(st *stored) exact.Fraction {
	total := exact.Whole(0)
	for _, record := range st.recoveries {
		if record.counted() {
			total = total.Plus(r.sum(record.entry.Amount))
		}
	}
	return total
}

func (r *Registry) entryForm(entry *RecoveryEntry) bool {
	value, amount, ok := r.amount(entry.Amount)
	if !ok || value.Sign() == 0 || !validID(entry.ID) || !validID(entry.Customer) || !validCurrency(entry.Currency) || !validID(entry.Evidence.Reference) ||
		(entry.Evidence.Kind != EvidenceIssuedDocument && entry.Evidence.Kind != EvidenceExternal) {
		return false
	}
	entry.Amount = amount
	return true
}

func (r *Registry) RecordRecovery(workspace, id string, entry RecoveryEntry, author string) (RecoveryView, error) {
	if !validID(workspace) || !validID(id) || !validID(author) || !r.entryForm(&entry) {
		return RecoveryView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return RecoveryView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return RecoveryView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return RecoveryView{}, err
	}
	if existing := st.recovery(entry.ID); existing != nil {
		if existing.entry != entry || existing.author != author {
			return RecoveryView{}, ErrConflict
		}
		return existing.view(), nil
	}
	if entry.Currency != st.c.Currency {
		return RecoveryView{}, ErrRejected
	}
	if len(st.recoveries) >= maxRecoveries {
		return RecoveryView{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpRecovery, At: now, Workspace: workspace, Actor: author, ID: id, Recovery: entryRecord(entry)}); err != nil {
		return RecoveryView{}, err
	}
	record := &recoveryRecord{entry: entry, status: RecoveryPending, author: author, recordedAt: now}
	st.recoveries = append(st.recoveries, record)
	return record.view(), nil
}

func (r *Registry) ApproveRecovery(workspace, id, entryID, approver string) (RecoveryView, error) {
	s, st, record, now, err := r.recoveryEntry(workspace, id, entryID, approver)
	if err != nil {
		return RecoveryView{}, err
	}
	defer s.mu.Unlock()
	if record.status != RecoveryPending {
		if record.approver != approver {
			return RecoveryView{}, ErrConflict
		}
		return record.view(), nil
	}
	if record.author == approver {
		return RecoveryView{}, ErrRejected
	}
	listed := false
	for _, customer := range st.current().v.RecoveredCustomers {
		listed = listed || customer == record.entry.Customer
	}
	if !listed {
		return RecoveryView{}, Refusal{Reason: RefusalCustomerNotRecovered}
	}
	if r.recoveryBasis(st).Less(r.recovered(st).Plus(r.sum(record.entry.Amount))) {
		return RecoveryView{}, Refusal{Reason: RefusalRecoveryExceedsPurchase}
	}
	if err := r.note(Op{Kind: OpRecoveryApproval, At: now, Workspace: workspace, Actor: approver, ID: id, Entry: entryID}); err != nil {
		return RecoveryView{}, err
	}
	record.status, record.approver, record.approvedAt = RecoveryApproved, approver, now
	s.restaleCiting(now, StaleRecovery, st)
	return record.view(), nil
}

func (r *Registry) ReverseRecovery(workspace, id, entryID, author string) (RecoveryView, error) {
	s, st, record, now, err := r.recoveryEntry(workspace, id, entryID, author)
	if err != nil {
		return RecoveryView{}, err
	}
	defer s.mu.Unlock()
	switch record.status {
	case RecoveryApproved:
		if err := r.note(Op{Kind: OpRecoveryReversal, At: now, Workspace: workspace, Actor: author, ID: id, Entry: entryID}); err != nil {
			return RecoveryView{}, err
		}
		record.status, record.reversalAuthor = RecoveryReversalPending, author
		s.restaleCiting(now, StaleRecovery, st)
	case RecoveryReversalPending, RecoveryReversed:
		if record.reversalAuthor != author {
			return RecoveryView{}, ErrConflict
		}
	default:
		return RecoveryView{}, ErrRejected
	}
	return record.view(), nil
}

func (r *Registry) ApproveReversal(workspace, id, entryID, approver string) (RecoveryView, error) {
	s, st, record, now, err := r.recoveryEntry(workspace, id, entryID, approver)
	if err != nil {
		return RecoveryView{}, err
	}
	defer s.mu.Unlock()
	switch record.status {
	case RecoveryReversalPending:
		if record.reversalAuthor == approver {
			return RecoveryView{}, ErrRejected
		}
		if err := r.note(Op{Kind: OpReversalApproval, At: now, Workspace: workspace, Actor: approver, ID: id, Entry: entryID}); err != nil {
			return RecoveryView{}, err
		}
		record.status, record.reversalApprover, record.reversedAt = RecoveryReversed, approver, now
		s.restaleCiting(now, StaleRecovery, st)
	case RecoveryReversed:
		if record.reversalApprover != approver {
			return RecoveryView{}, ErrConflict
		}
	default:
		return RecoveryView{}, ErrRejected
	}
	return record.view(), nil
}

func (r *Registry) recoveryEntry(workspace, id, entryID, actor string) (*space, *stored, *recoveryRecord, time.Time, error) {
	if !validID(workspace) || !validID(id) || !validID(entryID) || !validID(actor) {
		return nil, nil, nil, time.Time{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return nil, nil, nil, time.Time{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return nil, nil, nil, time.Time{}, err
	}
	st, err := s.find(id)
	if err == nil && st.recovery(entryID) == nil {
		err = ErrNotFound
	}
	if err != nil {
		s.mu.Unlock()
		return nil, nil, nil, time.Time{}, err
	}
	return s, st, st.recovery(entryID), now, nil
}

func (r *Registry) Recovery(workspace, id string) (RecoveryLedger, error) {
	if !validID(workspace) || !validID(id) {
		return RecoveryLedger{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return RecoveryLedger{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return RecoveryLedger{}, err
	}
	return r.ledger(st), nil
}

func (r *Registry) ledger(st *stored) RecoveryLedger {
	id := st.c.ID
	basis, recovered := r.recoveryBasis(st), r.recovered(st)
	ledger := RecoveryLedger{Commitment: id, Currency: st.c.Currency, RecoveredCustomers: append([]string{}, st.current().v.RecoveredCustomers...), Customers: []CustomerLedger{}, Entries: []RecoveryView{}}
	ledger.Basis, _ = format(basis)
	ledger.Recovered, _ = format(recovered)
	ledger.Unrecovered, _ = format(basis.Minus(recovered))
	totals := map[string]exact.Fraction{}
	for _, record := range st.recoveries {
		ledger.Entries = append(ledger.Entries, record.view())
		if _, seen := totals[record.entry.Customer]; !seen {
			totals[record.entry.Customer] = exact.Whole(0)
		}
		if record.counted() {
			totals[record.entry.Customer] = totals[record.entry.Customer].Plus(r.sum(record.entry.Amount))
		}
	}
	ledger.totals = totals
	names := []string{}
	for name := range totals {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		text, _ := format(totals[name])
		ledger.Customers = append(ledger.Customers, CustomerLedger{Customer: name, Recovered: text})
	}
	return ledger
}

func (l RecoveryLedger) balances(allocations ...Allocation) ([]CustomerRecovery, error) {
	shares := map[string]exact.Fraction{}
	months := map[string]bool{}
	for _, a := range allocations {
		if !a.made || a.view.Hold != "" || a.view.Commitment != l.Commitment || months[a.view.Month] {
			return nil, ErrInvalid
		}
		months[a.view.Month] = true
		for name, part := range a.customers {
			if a.recovers(name) {
				if _, seen := shares[name]; !seen {
					shares[name] = exact.Whole(0)
				}
				shares[name] = shares[name].Plus(part.recovered())
			}
		}
	}
	out := []CustomerRecovery{}
	for _, name := range l.RecoveredCustomers {
		share, ok := shares[name]
		if !ok {
			share = exact.Whole(0)
		}
		recovered, ok := l.totals[name]
		if !ok {
			recovered = exact.Whole(0)
		}
		row := CustomerRecovery{Customer: name}
		row.Share, _ = format(share)
		row.Recovered, _ = format(recovered)
		row.Unrecovered, _ = format(share.Minus(recovered))
		out = append(out, row)
	}
	return out, nil
}
