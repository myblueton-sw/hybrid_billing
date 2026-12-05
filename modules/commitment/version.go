package commitment

import (
	"sort"
	"time"
)

const (
	ScopePayerShared = "payer_shared"
	ScopeAccounts    = "accounts"

	TermActive    = "active"
	TermCancelled = "cancelled"
	TermExchanged = "exchanged"

	VersionPending   = "pending"
	VersionEffective = "effective"
	VersionWithdrawn = "withdrawn"

	ReasonOutsideTerm       = "outside_term"
	ReasonScopeMismatch     = "scope_mismatch"
	ReasonPayerMovedInMonth = "payer_moved_in_month"

	CurrentVersionChanged = "version_changed"
	CurrentOutsideTerm    = "outside_term"

	versionLabel   = "commitment_version_v1"
	versionLabelV2 = "commitment_version_v2"
	maxVersions    = 1000
)

var (
	scopes = map[string]bool{ScopePayerShared: true, ScopeAccounts: true}
	terms  = map[string]bool{TermActive: true, TermCancelled: true, TermExchanged: true}
)

type Version struct {
	Number   int
	From     string
	Payer    string
	Scope    string
	Accounts []string
	End      string
	State    string
	Exchange string
	Author   string

	RecoveredCustomers []string
}

type VersionView struct {
	Version
	Status     string
	Approver   string
	Digest     string
	ProposedAt time.Time
	ApprovedAt time.Time
}

type VersionStamp struct {
	Number int
	Digest string
}

type VersionsView struct {
	Versions      []VersionView
	ExchangedFrom []string
}

type versionRecord struct {
	v          Version
	status     string
	approver   string
	digest     string
	proposedAt time.Time
	approvedAt time.Time
}

func (v versionRecord) view() VersionView {
	out := v.v
	out.Accounts = append([]string{}, v.v.Accounts...)
	out.RecoveredCustomers = append([]string{}, v.v.RecoveredCustomers...)
	return VersionView{Version: out, Status: v.status, Approver: v.approver, Digest: v.digest, ProposedAt: v.proposedAt, ApprovedAt: v.approvedAt}
}

func validDay(text string) bool {
	parsed, err := time.Parse("2006-01-02", text)
	return err == nil && parsed.Format("2006-01-02") == text && validMonth(text[:7])
}

func lastDay(month string) string {
	first, _ := time.Parse("2006-01", month)
	return first.AddDate(0, 1, -1).Format("2006-01-02")
}

func versionDigest(workspace, id string, v Version) string {
	label := versionLabel
	if len(v.RecoveredCustomers) > 0 {
		label = versionLabelV2
	}
	p := newPrinter(label)
	p.fields(workspace, id)
	p.number(v.Number)
	p.fields(v.From, v.Payer, v.Scope)
	p.number(len(v.Accounts))
	p.fields(v.Accounts...)
	p.fields(v.End, v.State, v.Exchange, v.Author)
	if len(v.RecoveredCustomers) > 0 {
		p.number(len(v.RecoveredCustomers))
		p.fields(v.RecoveredCustomers...)
	}
	return p.hex()
}

func firstVersion(workspace string, c Commitment) *versionRecord {
	v := Version{Number: 1, From: c.First + "-01", Payer: c.PayerAccount, Scope: ScopePayerShared, Accounts: []string{}, End: lastDay(c.Last), State: TermActive, RecoveredCustomers: []string{}}
	return &versionRecord{v: v, status: VersionEffective, digest: versionDigest(workspace, c.ID, v)}
}

func (r *Registry) versionForm(id string, v *Version) bool {
	if v.Number < 2 || v.Number > maxVersions || !validDay(v.From) || !validDay(v.End) || v.End < v.From || !validID(v.Payer) ||
		!scopes[v.Scope] || !terms[v.State] || !validID(v.Author) || len(v.Accounts) > r.limits.Lines ||
		len(v.RecoveredCustomers) > r.limits.Customers {
		return false
	}
	if (v.Scope == ScopeAccounts) != (len(v.Accounts) > 0) {
		return false
	}
	if (v.State == TermExchanged) != (v.Exchange != "") || (v.Exchange != "" && (!validID(v.Exchange) || v.Exchange == id)) {
		return false
	}
	accounts := append([]string{}, v.Accounts...)
	sort.Strings(accounts)
	for index, account := range accounts {
		if !validID(account) || (index > 0 && accounts[index-1] == account) {
			return false
		}
	}
	v.Accounts = accounts
	recovered := append([]string{}, v.RecoveredCustomers...)
	sort.Strings(recovered)
	for index, customer := range recovered {
		if !validID(customer) || (index > 0 && recovered[index-1] == customer) {
			return false
		}
	}
	v.RecoveredCustomers = recovered
	return true
}

func sameVersion(a, b Version) bool {
	if a.Number != b.Number || a.From != b.From || a.Payer != b.Payer || a.Scope != b.Scope || a.End != b.End || a.State != b.State ||
		a.Exchange != b.Exchange || a.Author != b.Author {
		return false
	}
	return sameList(a.Accounts, b.Accounts) && sameList(a.RecoveredCustomers, b.RecoveredCustomers)
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func (st *stored) current() *versionRecord { return st.versions[len(st.versions)-1] }

func (st *stored) recoveredIn(stamps []VersionStamp) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, stamp := range stamps {
		for _, customer := range st.versions[stamp.Number-1].v.RecoveredCustomers {
			if !seen[customer] {
				seen[customer] = true
				out = append(out, customer)
			}
		}
	}
	sort.Strings(out)
	return out
}

func (st *stored) recoversAll(stamps []VersionStamp) bool {
	if st.c.Recovery != RecoveryRecovered {
		return false
	}
	for _, stamp := range stamps {
		if len(st.versions[stamp.Number-1].v.RecoveredCustomers) == 0 {
			return true
		}
	}
	return false
}

func (st *stored) endMonth() string { return st.current().v.End[:7] }

func (s *space) knownPayer(provider, payer string) bool {
	for _, other := range s.commitments {
		if other.c.Provider != provider {
			continue
		}
		for _, record := range other.versions {
			if record.v.Payer == payer {
				return true
			}
		}
	}
	return false
}

func (r *Registry) ProposeVersion(workspace, id string, v Version) (VersionView, error) {
	if !validID(workspace) || !validID(id) || !r.versionForm(id, &v) {
		return VersionView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return VersionView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return VersionView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return VersionView{}, err
	}
	if v.Number <= len(st.versions) {
		if !sameVersion(st.versions[v.Number-1].v, v) {
			return VersionView{}, ErrConflict
		}
		return st.versions[v.Number-1].view(), nil
	}
	if st.pending != nil {
		if !sameVersion(st.pending.v, v) {
			return VersionView{}, ErrConflict
		}
		return st.pending.view(), nil
	}
	last := st.current().v
	if v.Number != len(st.versions)+1 || last.State != TermActive || v.From <= last.From ||
		(v.State == TermActive && v.End != last.End) || v.End > last.End {
		return VersionView{}, ErrRejected
	}
	if v.Payer != last.Payer && !s.knownPayer(st.c.Provider, v.Payer) {
		return VersionView{}, ErrNotFound
	}
	if v.State == TermExchanged {
		counterpart, err := s.find(v.Exchange)
		if err != nil {
			return VersionView{}, err
		}
		if counterpart.c.Provider != st.c.Provider || counterpart.c.Currency != st.c.Currency || counterpart.current().v.State != TermActive {
			return VersionView{}, ErrRejected
		}
	}
	if len(st.versions)+st.withdrawn >= maxVersions {
		return VersionView{}, ErrLimit
	}
	digest := versionDigest(workspace, id, v)
	op := Op{Kind: OpVersion, At: now, Workspace: workspace, Actor: v.Author, ID: id, Version: versionOp(v), Result: &ResultRecord{Digest: digest}}
	if err := r.note(op, versionLines(v)...); err != nil {
		return VersionView{}, err
	}
	st.pending = &versionRecord{v: v, status: VersionPending, digest: digest, proposedAt: now}
	return st.pending.view(), nil
}

func (r *Registry) ApproveVersion(workspace, id string, number int, approver string) (VersionView, error) {
	if !validID(workspace) || !validID(id) || number < 2 || number > maxVersions || !validID(approver) {
		return VersionView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return VersionView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return VersionView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return VersionView{}, err
	}
	if number <= len(st.versions) {
		if st.versions[number-1].approver != approver {
			return VersionView{}, ErrConflict
		}
		return st.versions[number-1].view(), nil
	}
	if st.pending == nil || st.pending.v.Number != number {
		return VersionView{}, ErrNotFound
	}
	if st.pending.v.Author == approver {
		return VersionView{}, ErrRejected
	}
	if st.pending.v.State == TermExchanged && s.commitments[st.pending.v.Exchange].current().v.State != TermActive {
		return VersionView{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpVersionApproval, At: now, Workspace: workspace, Actor: approver, ID: id, Number: number}); err != nil {
		return VersionView{}, err
	}
	record := st.pending
	record.status, record.approver, record.approvedAt = VersionEffective, approver, now
	st.versions, st.pending = append(st.versions, record), nil
	s.indexPayers(st)
	defer s.restale(now, StaleVersion, func(snap *snapshot) bool { return snap.key.Provider == st.c.Provider })
	if record.v.State == TermExchanged {
		counterpart := s.commitments[record.v.Exchange]
		counterpart.exchangedFrom = append(counterpart.exchangedFrom, id)
		sort.Strings(counterpart.exchangedFrom)
	}
	return record.view(), nil
}

func (r *Registry) WithdrawVersion(workspace, id string, number int, author string) (VersionView, error) {
	if !validID(workspace) || !validID(id) || number < 2 || number > maxVersions || !validID(author) {
		return VersionView{}, ErrInvalid
	}
	if err := r.writable(); err != nil {
		return VersionView{}, err
	}
	s, now, err := r.enter(workspace, false)
	if err != nil {
		return VersionView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return VersionView{}, err
	}
	if st.pending == nil || st.pending.v.Number != number {
		return VersionView{}, ErrNotFound
	}
	if st.pending.v.Author != author {
		return VersionView{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpVersionWithdrawal, At: now, Workspace: workspace, Actor: author, ID: id, Number: number}); err != nil {
		return VersionView{}, err
	}
	record := st.pending
	record.status = VersionWithdrawn
	st.pending = nil
	st.withdrawn++
	return record.view(), nil
}

func (r *Registry) Versions(workspace, id string) (VersionsView, error) {
	if !validID(workspace) || !validID(id) {
		return VersionsView{}, ErrInvalid
	}
	s, _, err := r.enter(workspace, false)
	if err != nil {
		return VersionsView{}, err
	}
	defer s.mu.Unlock()
	st, err := s.find(id)
	if err != nil {
		return VersionsView{}, err
	}
	out := VersionsView{Versions: []VersionView{}, ExchangedFrom: append([]string{}, st.exchangedFrom...)}
	for _, record := range st.versions {
		out.Versions = append(out.Versions, record.view())
	}
	if st.pending != nil {
		out.Versions = append(out.Versions, st.pending.view())
	}
	return out, nil
}

func (st *stored) inForce(month string) []*versionRecord {
	first, last := month+"-01", lastDay(month)
	out := []*versionRecord{}
	for index, record := range st.versions {
		if record.v.From > last || record.v.End < first {
			continue
		}
		if index+1 < len(st.versions) && st.versions[index+1].v.From <= first {
			continue
		}
		out = append(out, record)
	}
	return out
}

func (st *stored) stamps(month string) []VersionStamp {
	out := []VersionStamp{}
	for _, record := range st.inForce(month) {
		out = append(out, VersionStamp{Number: record.v.Number, Digest: record.digest})
	}
	return out
}

func sameStamps(a, b []VersionStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func (st *stored) outsideTerm(month string) bool { return month < st.c.First || month > st.endMonth() }

func onlyFirst(stamps []VersionStamp) bool { return len(stamps) == 1 && stamps[0].Number == 1 }

func (st *stored) termReasons(month string, lines []Line) []string {
	if st.outsideTerm(month) {
		return []string{ReasonOutsideTerm}
	}
	groups := map[string][]Version{}
	for _, record := range st.inForce(month) {
		groups[record.v.Payer] = append(groups[record.v.Payer], record.v)
	}
	reasons := []string{}
	for _, line := range lines {
		if line.Kind != LineUsed {
			continue
		}
		outside := false
		for _, group := range groups {
			if !covers(group, line.Account) {
				outside = true
			}
		}
		if outside {
			reasons = append(reasons, ReasonScopeMismatch)
			break
		}
	}
	if len(groups) > 1 {
		reasons = append(reasons, ReasonPayerMovedInMonth)
	}
	return reasons
}

func covers(group []Version, account string) bool {
	for _, v := range group {
		if v.Scope == ScopePayerShared {
			return true
		}
		index := sort.SearchStrings(v.Accounts, account)
		if index < len(v.Accounts) && v.Accounts[index] == account {
			return true
		}
	}
	return false
}
