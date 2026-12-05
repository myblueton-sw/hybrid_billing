package commitment

import (
	"sort"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func attributionForm(a Attribution, customers int) (Attribution, error) {
	if len(a.Mappings) > customers {
		return Attribution{}, ErrLimit
	}
	seen := map[string]bool{}
	for _, m := range a.Mappings {
		if !validID(m.Account) || !validID(m.Customer) || seen[m.Account] {
			return Attribution{}, ErrInvalid
		}
		seen[m.Account] = true
	}
	if !validID(a.ID) || !validID(a.Version) {
		return Attribution{}, ErrInvalid
	}
	sorted := append([]Mapping{}, a.Mappings...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Account < sorted[j].Account })
	a.Mappings = sorted
	return a, nil
}

func allocationPolicyValid(policy AllocationPolicy) bool {
	return validID(policy.ID) && validID(policy.Version) && bearings[policy.Bearing] && (policy.Bearing == BearCustomer) == (policy.Customer != "") &&
		(policy.Customer == "" || validID(policy.Customer)) && (policy.CreditCustomer == "" || validID(policy.CreditCustomer))
}

func salePolicyForm(s SalePolicy) (SalePolicy, bool) {
	if !validID(s.Customer) || !validID(s.ID) || !validID(s.Version) || !exact.ValidMode(s.Mode) {
		return SalePolicy{}, false
	}
	switch s.Method {
	case MethodCostPlus:
		_, shown, ok := rate(s.Fee, false)
		if !ok || s.Share != "" {
			return SalePolicy{}, false
		}
		s.Fee = shown
	case MethodSavingsShare:
		_, shown, ok := rate(s.Share, true)
		if !ok || s.Fee != "" || s.FeeOnUnused {
			return SalePolicy{}, false
		}
		s.Share = shown
	default:
		return SalePolicy{}, false
	}
	return s, true
}

const (
	InputAttribution = "attribution"
	InputAllocation  = "allocation_policy"
	InputSale        = "sale_policy"

	InputPending    = "pending"
	InputApproved   = "approved"
	InputWithdrawn  = "withdrawn"
	InputSuperseded = "superseded"

	ReasonRightMissing        = "right_missing"
	ReasonInputOverlap        = "input_overlap"
	ReasonAttributionMismatch = "attribution_mismatch"
	ReasonEvidenceStale       = "evidence_stale"

	inputLabel       = "commitment_input_v1"
	maxReasonBytes   = 512
	maxInputMonths   = 120
	maxInputVersions = 1000
)

var inputKinds = []string{InputAttribution, InputAllocation, InputSale}

type Input struct {
	Kind        string
	Provider    string
	Payer       string
	Number      int
	From        string
	To          string
	Attribution Attribution
	Allocation  AllocationPolicy
	Sales       []SalePolicy
	Author      string
	Supersedes  int
}

type InputView struct {
	Input
	Status     string
	Approver   string
	Digest     string
	ProposedAt time.Time
	ApprovedAt time.Time
	RejectedBy string
	Rejection  string
}

type InputPin struct {
	Kind   string
	Number int
	Digest string
}

type ApprovedInputs struct {
	Provider string
	Payer    string
	Month    string
	Inputs   []InputView
	Missing  []string
}

type inputKey struct {
	provider string
	payer    string
	kind     string
}

type inputRecord struct {
	in         Input
	status     string
	approver   string
	digest     string
	proposedAt time.Time
	approvedAt time.Time
	rejectedBy string
	rejection  string
}

func copyInput(in Input) Input {
	in.Attribution.Mappings = append([]Mapping{}, in.Attribution.Mappings...)
	in.Sales = append([]SalePolicy{}, in.Sales...)
	return in
}

func (record *inputRecord) view() InputView {
	return InputView{Input: copyInput(record.in), Status: record.status, Approver: record.approver, Digest: record.digest, ProposedAt: record.proposedAt, ApprovedAt: record.approvedAt,
		RejectedBy: record.rejectedBy, Rejection: record.rejection}
}

func monthSpan(from, to string) int {
	a, _ := time.Parse("2006-01", from)
	b, _ := time.Parse("2006-01", to)
	return (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month()) + 1
}

func monthsOf(from, to string) []string {
	out := []string{}
	at, _ := time.Parse("2006-01", from)
	for month := from; month <= to; month = at.Format("2006-01") {
		out = append(out, month)
		at = at.AddDate(0, 1, 0)
	}
	return out
}

func (r *Registry) inputForm(in *Input) error {
	if !validID(in.Provider) || !validID(in.Payer) || in.Number < 1 || in.Number > maxInputVersions || !validMonth(in.From) || !validMonth(in.To) ||
		in.To < in.From || !validID(in.Author) || in.Supersedes < 0 || in.Supersedes >= in.Number {
		return ErrInvalid
	}
	if monthSpan(in.From, in.To) > maxInputMonths {
		return ErrLimit
	}
	emptyAttribution := in.Attribution.ID == "" && in.Attribution.Version == "" && len(in.Attribution.Mappings) == 0
	emptyAllocation := in.Allocation == AllocationPolicy{}
	switch in.Kind {
	case InputAttribution:
		if !emptyAllocation || len(in.Sales) > 0 {
			return ErrInvalid
		}
		formed, err := attributionForm(in.Attribution, r.limits.Customers)
		if err != nil {
			return err
		}
		in.Attribution = formed
	case InputAllocation:
		if !emptyAttribution || len(in.Sales) > 0 || !allocationPolicyValid(in.Allocation) {
			return ErrInvalid
		}
	case InputSale:
		if !emptyAttribution || !emptyAllocation || len(in.Sales) == 0 {
			return ErrInvalid
		}
		if len(in.Sales) > r.limits.Customers {
			return ErrLimit
		}
		sales := []SalePolicy{}
		seen := map[string]bool{}
		for _, s := range in.Sales {
			formed, ok := salePolicyForm(s)
			if !ok || seen[formed.Customer] {
				return ErrInvalid
			}
			seen[formed.Customer] = true
			sales = append(sales, formed)
		}
		sort.Slice(sales, func(a, b int) bool { return sales[a].Customer < sales[b].Customer })
		in.Sales = sales
	default:
		return ErrInvalid
	}
	return nil
}

func inputDigest(workspace string, in Input) string {
	p := newPrinter(inputLabel)
	p.fields(workspace, in.Kind, in.Provider, in.Payer)
	p.number(in.Number)
	p.fields(in.From, in.To, in.Author)
	switch in.Kind {
	case InputAttribution:
		p.field(attributionDigest(in.Attribution))
	case InputAllocation:
		p.field(policyDigest(in.Allocation))
	default:
		p.number(len(in.Sales))
		for _, s := range in.Sales {
			p.field(salePolicyDigest(s))
		}
	}
	if in.Supersedes != 0 {
		p.number(in.Supersedes)
	}
	return p.hex()
}

func (r *Registry) ProposeInput(workspace string, in Input, ports Ports) (InputView, error) {
	in = copyInput(in)
	if !validID(workspace) {
		return InputView{}, ErrInvalid
	}
	if err := r.inputForm(&in); err != nil {
		return InputView{}, err
	}
	if err := r.writable(); err != nil {
		return InputView{}, err
	}
	t, ports := taped(ports)
	if err := r.holds(ports, workspace, in.Author, RightAuthor); err != nil {
		return InputView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return InputView{}, err
	}
	defer s.mu.Unlock()
	if !s.knownPayer(in.Provider, in.Payer) {
		return InputView{}, ErrNotFound
	}
	key := inputKey{provider: in.Provider, payer: in.Payer, kind: in.Kind}
	log := s.inputs[key]
	digest := inputDigest(workspace, in)
	if in.Number <= len(log) {
		if log[in.Number-1].digest != digest {
			return InputView{}, ErrConflict
		}
		return log[in.Number-1].view(), nil
	}
	if in.Number != len(log)+1 {
		return InputView{}, ErrRejected
	}
	if len(log) > 0 && log[len(log)-1].status == InputPending {
		return InputView{}, ErrConflict
	}
	if in.Supersedes != 0 && !supersedable(log[in.Supersedes-1], in) {
		return InputView{}, ErrRejected
	}
	op := Op{Kind: OpInput, At: now, Workspace: workspace, Actor: in.Author, Input: inputRecordOf(in), Result: &ResultRecord{Digest: digest}}
	if err := r.note(op, append(inputLines(in), t.lines...)...); err != nil {
		return InputView{}, err
	}
	record := &inputRecord{in: in, status: InputPending, digest: digest, proposedAt: now}
	s.inputs[key] = append(log, record)
	return record.view(), nil
}

func supersedable(target *inputRecord, in Input) bool {
	return target.status == InputApproved && target.in.From == in.From && target.in.To == in.To
}

func (s *space) inputRecord(kind, provider, payer string, number int) *inputRecord {
	log := s.inputs[inputKey{provider: provider, payer: payer, kind: kind}]
	if number < 1 || number > len(log) {
		return nil
	}
	return log[number-1]
}

func (r *Registry) ApproveInput(workspace, kind, provider, payer string, number int, digest, approver string, ports Ports) (InputView, error) {
	if !validID(workspace) || !validID(provider) || !validID(payer) || number < 1 || number > maxInputVersions || digest == "" || !validID(approver) {
		return InputView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return InputView{}, err
	}
	t, ports := taped(ports)
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return InputView{}, err
	}
	record := s.inputRecord(kind, provider, payer, number)
	var in Input
	switch {
	case record == nil:
		err = ErrNotFound
	case record.status == InputApproved && record.approver == approver:
		view := record.view()
		s.mu.Unlock()
		return view, nil
	case record.status == InputApproved:
		err = ErrConflict
	case record.status != InputPending:
		err = ErrRejected
	case record.in.Author == approver:
		err = ErrRejected
	case record.digest != digest:
		err = Refusal{Reason: ReasonEvidenceStale}
	default:
		in = copyInput(record.in)
	}
	s.mu.Unlock()
	if err != nil {
		return InputView{}, err
	}
	if err := r.holds(ports, workspace, approver, RightApprove); err != nil {
		return InputView{}, err
	}
	if in.Kind == InputAttribution {
		mismatched, err := r.accountsMismatched(ports, workspace, in.Attribution.Mappings, monthsOf(in.From, in.To))
		if err != nil {
			return InputView{}, err
		}
		if len(mismatched) > 0 {
			return InputView{}, Refusal{Reason: ReasonAttributionMismatch}
		}
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return InputView{}, err
	}
	defer s.mu.Unlock()
	if record.status != InputPending {
		return InputView{}, Refusal{Reason: ReasonEvidenceStale}
	}
	log := s.inputs[inputKey{provider: provider, payer: payer, kind: kind}]
	var target *inputRecord
	if in.Supersedes != 0 {
		target = log[in.Supersedes-1]
		if !supersedable(target, in) {
			return InputView{}, ErrRejected
		}
	}
	for _, other := range log {
		if other != target && other.status == InputApproved && other.in.From <= in.To && in.From <= other.in.To {
			return InputView{}, Refusal{Reason: ReasonInputOverlap}
		}
	}
	op := Op{Kind: OpInputApproval, At: now, Workspace: workspace, Actor: approver, InputKind: kind, Provider: provider, Payer: payer, Number: number, Digest: digest}
	if err := r.note(op, t.lines...); err != nil {
		return InputView{}, err
	}
	if target != nil {
		target.status = InputSuperseded
	}
	record.status, record.approver, record.approvedAt = InputApproved, approver, now
	s.restale(now, StaleInput, func(snap *snapshot) bool {
		return snap.key.Provider == provider && snap.key.Payer == payer && in.From <= snap.key.Month && snap.key.Month <= in.To
	})
	return record.view(), nil
}

func (r *Registry) accountsMismatched(ports Ports, workspace string, mappings []Mapping, months []string) ([]string, error) {
	if ports.Accounts == nil {
		return nil, ErrUnavailable
	}
	mismatched := []string{}
	for _, m := range mappings {
		matched := true
		for _, month := range months {
			for _, day := range []string{month + "-01", lastDay(month)} {
				customer, ok, err := ports.Accounts.Customer(workspace, m.Account, day)
				if err != nil {
					return nil, ErrUnavailable
				}
				matched = matched && ok && customer == m.Customer
			}
		}
		if !matched {
			mismatched = append(mismatched, m.Account)
		}
	}
	return mismatched, nil
}

func validReason(text string) bool {
	if text == "" || len(text) > maxReasonBytes || !utf8.ValidString(text) {
		return false
	}
	for _, c := range text {
		if unicode.IsControl(c) {
			return false
		}
	}
	return true
}

func (r *Registry) RejectInput(workspace, kind, provider, payer string, number int, reason, approver string, ports Ports) (InputView, error) {
	if !validID(workspace) || !validID(provider) || !validID(payer) || number < 1 || number > maxInputVersions || !validReason(reason) || !validID(approver) {
		return InputView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return InputView{}, err
	}
	t, ports := taped(ports)
	if err := r.holds(ports, workspace, approver, RightApprove); err != nil {
		return InputView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return InputView{}, err
	}
	defer s.mu.Unlock()
	record := s.inputRecord(kind, provider, payer, number)
	if record == nil {
		return InputView{}, ErrNotFound
	}
	if record.status == InputWithdrawn && record.rejectedBy == approver && record.rejection == reason {
		return record.view(), nil
	}
	if record.status != InputPending || record.in.Author == approver {
		return InputView{}, ErrRejected
	}
	op := Op{Kind: OpInputRejection, At: now, Workspace: workspace, Actor: approver, InputKind: kind, Provider: provider, Payer: payer, Number: number, Reason: reason}
	if err := r.note(op, t.lines...); err != nil {
		return InputView{}, err
	}
	record.status, record.rejectedBy, record.rejection = InputWithdrawn, approver, reason
	return record.view(), nil
}

func (r *Registry) WithdrawInput(workspace, kind, provider, payer string, number int, author string) (InputView, error) {
	if !validID(workspace) || !validID(provider) || !validID(payer) || number < 1 || number > maxInputVersions || !validID(author) {
		return InputView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return InputView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return InputView{}, err
	}
	defer s.mu.Unlock()
	record := s.inputRecord(kind, provider, payer, number)
	if record == nil {
		return InputView{}, ErrNotFound
	}
	if record.in.Author != author || (record.status != InputPending && record.status != InputWithdrawn) {
		return InputView{}, ErrRejected
	}
	if record.status == InputWithdrawn {
		return record.view(), nil
	}
	op := Op{Kind: OpInputWithdrawal, At: now, Workspace: workspace, Actor: author, InputKind: kind, Provider: provider, Payer: payer, Number: number}
	if err := r.note(op); err != nil {
		return InputView{}, err
	}
	record.status = InputWithdrawn
	return record.view(), nil
}

func (r *Registry) InputVersions(workspace, kind, provider, payer string) ([]InputView, error) {
	if !validID(workspace) || !validID(provider) || !validID(payer) {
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
	out := []InputView{}
	for _, record := range s.inputs[inputKey{provider: provider, payer: payer, kind: kind}] {
		out = append(out, record.view())
	}
	return out, nil
}

func (s *space) inForceInputs(provider, payer, month string) ApprovedInputs {
	out := ApprovedInputs{Provider: provider, Payer: payer, Month: month, Inputs: []InputView{}, Missing: []string{}}
	for _, kind := range inputKinds {
		var found *inputRecord
		for _, record := range s.inputs[inputKey{provider: provider, payer: payer, kind: kind}] {
			if record.status == InputApproved && record.in.From <= month && month <= record.in.To {
				found = record
			}
		}
		if found == nil {
			out.Missing = append(out.Missing, kind)
			continue
		}
		out.Inputs = append(out.Inputs, found.view())
	}
	return out
}

func (r *Registry) Inputs(workspace, provider, payer, month string) (ApprovedInputs, error) {
	if !validID(workspace) || !validID(provider) || !validID(payer) || !validMonth(month) {
		return ApprovedInputs{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return ApprovedInputs{}, err
	}
	defer s.mu.Unlock()
	if !s.knownPayer(provider, payer) {
		return ApprovedInputs{}, ErrNotFound
	}
	return s.inForceInputs(provider, payer, month), nil
}

func (r *Registry) CheckInputs(workspace, provider, payer, month string, pins []InputPin) error {
	current, err := r.Inputs(workspace, provider, payer, month)
	if err != nil {
		return err
	}
	if len(pins) != len(current.Inputs) {
		return Refusal{Reason: ReasonEvidenceStale}
	}
	for _, view := range current.Inputs {
		matched := false
		for _, pin := range pins {
			matched = matched || (pin.Kind == view.Kind && pin.Number == view.Number && pin.Digest == view.Digest)
		}
		if !matched {
			return Refusal{Reason: ReasonEvidenceStale}
		}
	}
	return nil
}
