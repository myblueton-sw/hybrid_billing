package commitment

import (
	"sort"
	"time"
)

const (
	HoldCommitmentNotSealed  = "commitment_not_sealed"
	HoldSourceIncomplete     = "source_incomplete"
	HoldNoApprovedInput      = "no_approved_input"
	HoldAttributionMismatch  = "attribution_mismatch"
	HoldReconcileNotReady    = "reconcile_not_ready"
	HoldPurchaseUnreconciled = "purchase_unreconciled"
	HoldUnknownCommitment    = "unknown_commitment"
	HoldUsageUnlinked        = "usage_unlinked"
	HoldBenefitWithoutUsage  = "benefit_without_usage"
	HoldOverCovered          = "over_covered"
	HoldPartialCoverage      = "partial_coverage"
	HoldExchangeUnpaired     = "exchange_unpaired"
	HoldBalanceDiffers       = "prepaid_balance_differs"
	HoldAmortizationOpen     = "amortization_incomplete"
	HoldCreditUnattributed   = "credit_unattributed"
	HoldPayerMoved           = "payer_moved_in_month"

	CodeKnownGap        = "provider_attribution_known_gap"
	CodeOutsidePlatform = "usage_outside_platform"
	CodeAssignToPayer   = "assign_to_payer"

	DismissalPending  = "pending"
	DismissalApproved = "approved"

	dismissalLabel = "commitment_dismissal_v1"
	maxDismissals  = 1000000
)

var usageFindings = map[string]bool{HoldUnknownCommitment: true, HoldUsageUnlinked: true, HoldBenefitWithoutUsage: true}

type Dismissal struct {
	Provider string
	Payer    string
	Month    string
	Finding  string
	Key      string
	Code     string
	AssignTo string
	Author   string
}

type DismissalView struct {
	Dismissal
	Status      string
	Approver    string
	Digest      string
	DismissedAt time.Time
	ApprovedAt  time.Time
}

type dismissalKey struct {
	provider string
	payer    string
	month    string
	finding  string
	key      string
}

type dismissalRecord struct {
	d          Dismissal
	status     string
	approver   string
	digest     string
	at         time.Time
	approvedAt time.Time
}

func (record *dismissalRecord) view() DismissalView {
	return DismissalView{Dismissal: record.d, Status: record.status, Approver: record.approver, Digest: record.digest, DismissedAt: record.at, ApprovedAt: record.approvedAt}
}

func keyOf(d Dismissal) dismissalKey {
	payer := d.Payer
	if d.Finding == HoldPayerMoved {
		payer = ""
	}
	return dismissalKey{provider: d.Provider, payer: payer, month: d.Month, finding: d.Finding, key: d.Key}
}

func dismissalForm(d Dismissal) bool {
	if !validID(d.Provider) || !validID(d.Payer) || !validMonth(d.Month) || !validID(d.Key) || !validID(d.Author) {
		return false
	}
	if d.Finding == HoldPayerMoved {
		return d.Code == CodeAssignToPayer && validID(d.AssignTo)
	}
	return usageFindings[d.Finding] && (d.Code == CodeKnownGap || d.Code == CodeOutsidePlatform) && d.AssignTo == ""
}

func dismissalDigest(workspace string, d Dismissal) string {
	p := newPrinter(dismissalLabel)
	p.fields(workspace, d.Provider, d.Payer, d.Month, d.Finding, d.Key, d.Code, d.AssignTo, d.Author)
	return p.hex()
}

func (st *stored) payersIn(month string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, record := range st.inForce(month) {
		if !seen[record.v.Payer] {
			seen[record.v.Payer] = true
			out = append(out, record.v.Payer)
		}
	}
	sort.Strings(out)
	return out
}

func (s *space) assignable(d Dismissal) bool {
	st := s.commitments[d.Key]
	if st == nil || st.c.Provider != d.Provider || st.outsideTerm(d.Month) {
		return false
	}
	payers := st.payersIn(d.Month)
	filed, assigned := false, false
	for _, payer := range payers {
		filed = filed || payer == d.Payer
		assigned = assigned || payer == d.AssignTo
	}
	return len(payers) > 1 && filed && assigned
}

func (r *Registry) DismissFinding(workspace string, d Dismissal, ports Ports) (DismissalView, error) {
	if !validID(workspace) || !dismissalForm(d) {
		return DismissalView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return DismissalView{}, err
	}
	t, ports := taped(ports)
	if err := r.holds(ports, workspace, d.Author, RightAuthor); err != nil {
		return DismissalView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return DismissalView{}, err
	}
	defer s.mu.Unlock()
	if !s.knownPayer(d.Provider, d.Payer) {
		return DismissalView{}, ErrNotFound
	}
	digest := dismissalDigest(workspace, d)
	key := keyOf(d)
	if existing := s.dismissals[key]; existing != nil {
		if existing.digest != digest {
			return DismissalView{}, ErrConflict
		}
		return existing.view(), nil
	}
	if d.Finding == HoldPayerMoved && !s.assignable(d) {
		return DismissalView{}, ErrRejected
	}
	if len(s.dismissals) >= maxDismissals {
		return DismissalView{}, ErrLimit
	}
	op := Op{Kind: OpDismissal, At: now, Workspace: workspace, Actor: d.Author, Dismissal: dismissalRecordOf(d), Result: &ResultRecord{Digest: digest}}
	if err := r.note(op, t.lines...); err != nil {
		return DismissalView{}, err
	}
	record := &dismissalRecord{d: d, status: DismissalPending, digest: digest, at: now}
	s.dismissals[key] = record
	return record.view(), nil
}

func (r *Registry) ApproveDismissal(workspace string, d Dismissal, digest, approver string, ports Ports) (DismissalView, error) {
	if !validID(workspace) || !dismissalForm(d) || digest == "" || !validID(approver) {
		return DismissalView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return DismissalView{}, err
	}
	t, ports := taped(ports)
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return DismissalView{}, err
	}
	record := s.dismissals[keyOf(d)]
	switch {
	case record == nil:
		err = ErrNotFound
	case record.status == DismissalApproved && record.approver == approver:
		view := record.view()
		s.mu.Unlock()
		return view, nil
	case record.status == DismissalApproved:
		err = ErrConflict
	case record.d.Author == approver:
		err = ErrRejected
	case record.digest != digest:
		err = Refusal{Reason: ReasonEvidenceStale}
	}
	s.mu.Unlock()
	if err != nil {
		return DismissalView{}, err
	}
	if err := r.holds(ports, workspace, approver, RightApprove); err != nil {
		return DismissalView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return DismissalView{}, err
	}
	defer s.mu.Unlock()
	if record.status != DismissalPending {
		return DismissalView{}, Refusal{Reason: ReasonEvidenceStale}
	}
	op := Op{Kind: OpDismissalApproval, At: now, Workspace: workspace, Actor: approver, Dismissal: dismissalRecordOf(d), Digest: digest}
	if err := r.note(op, t.lines...); err != nil {
		return DismissalView{}, err
	}
	record.status, record.approver, record.approvedAt = DismissalApproved, approver, now
	if record.d.Finding != HoldPayerMoved {
		key := SnapshotKey{Provider: record.d.Provider, Payer: record.d.Payer, Month: record.d.Month}
		s.dismissed[key] = append(s.dismissed[key], record)
	}
	s.restale(now, StaleDismissal, func(snap *snapshot) bool {
		return snap.key.Provider == record.d.Provider && snap.key.Month == record.d.Month
	})
	return record.view(), nil
}

func (s *space) approvedDismissal(provider, payer, month, finding, key string) *dismissalRecord {
	if finding == HoldPayerMoved {
		payer = ""
	}
	record := s.dismissals[dismissalKey{provider: provider, payer: payer, month: month, finding: finding, key: key}]
	if record == nil || record.status != DismissalApproved {
		return nil
	}
	return record
}

func (r *Registry) Dismissals(workspace, provider, payer, month string) ([]DismissalView, error) {
	if !validID(workspace) || !validID(provider) || !validID(payer) || !validMonth(month) {
		return nil, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return nil, err
	}
	defer s.mu.Unlock()
	if !s.knownPayer(provider, payer) {
		return nil, ErrNotFound
	}
	out := []DismissalView{}
	for key, record := range s.dismissals {
		if key.provider != provider || key.month != month {
			continue
		}
		if key.payer == payer || (key.payer == "" && s.commitments[key.key] != nil && contains(s.commitments[key.key].payersIn(month), payer)) {
			out = append(out, record.view())
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Finding != out[b].Finding {
			return out[a].Finding < out[b].Finding
		}
		return out[a].Key < out[b].Key
	})
	return out, nil
}

func contains(list []string, item string) bool {
	for _, each := range list {
		if each == item {
			return true
		}
	}
	return false
}
