package costpool

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrRefTaken      = fmt.Errorf("%w: asset_ref_taken", ErrConflict)
	ErrAssetIdentity = fmt.Errorf("%w: asset_identity", ErrRejected)
	ErrEntryInUse    = fmt.Errorf("%w: entry_in_use", ErrRejected)
	ErrOtherPool     = fmt.Errorf("%w: asset_in_other_pool", ErrRejected)
	ErrSelfApproval  = fmt.Errorf("%w: self_approval", ErrRejected)
)

type Entry struct {
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Amount string    `json:"amount"`
}

type Record struct {
	ID       string    `json:"id"`
	External string    `json:"external"`
	Pool     string    `json:"pool"`
	Kind     AssetKind `json:"kind"`
	Method   Kind      `json:"method"`
	Currency string    `json:"currency"`
	Cap      string    `json:"cap"`
	Evidence string    `json:"evidence"`
	Entries  []Entry   `json:"entries"`
}

type RevisionState string

const (
	Pending  RevisionState = "pending"
	Approved RevisionState = "approved"
	Replaced RevisionState = "replaced"
	Retired  RevisionState = "retired"
)

type RevisionView struct {
	Number     int
	Record     Record
	State      RevisionState
	Author     string
	Approver   string
	Registered time.Time
	Changed    time.Time
}

type RegisteredView struct {
	ID        string
	External  string
	Pool      string
	Method    Kind
	Currency  string
	Approved  int
	Pending   int
	Revisions int
	Used      int
}

type entry struct {
	spec   Entry
	amount decimal.Decimal
	print  string
}

type revision struct {
	number     int
	record     Record
	print      string
	author     string
	approver   string
	state      RevisionState
	entries    map[int64]*entry
	registered time.Time
	changed    time.Time
}

type holding struct {
	identity  Record
	revisions []*revision
	approved  *revision
	pending   *revision
	used      map[int64]bool
}

type ledger struct {
	assets map[string]*holding
	refs   map[string]string
}

func entryKey(asset string, from time.Time) string {
	return join(asset, from.UTC().Format(time.RFC3339))
}

func (r *Registry) fraction(text string) (decimal.Decimal, bool) {
	value, parsed := r.number(text)
	_, digits, _ := strings.Cut(text, ".")
	return value, parsed && len(digits) <= maxAmountFraction
}

func (r *Registry) schedule(record Record) (*revision, error) {
	if !validID(record.ID) || !validID(record.External) || !validID(record.Pool) || !record.Kind.known() || (record.Method != Depreciation && record.Method != Lease) || !validCurrency(record.Currency) || !validID(record.Evidence) {
		return nil, ErrInvalid
	}
	limit, formed := r.fraction(record.Cap)
	if !formed || len(record.Entries) == 0 {
		return nil, ErrInvalid
	}
	made := &revision{record: record, entries: map[int64]*entry{}}
	made.record.Entries = append([]Entry(nil), record.Entries...)
	for index := range made.record.Entries {
		stated := &made.record.Entries[index]
		if !r.period(stated.From, stated.To) {
			return nil, ErrInvalid
		}
		stated.From, stated.To = stated.From.UTC().Round(0), stated.To.UTC().Round(0)
	}
	sort.Slice(made.record.Entries, func(a, b int) bool { return made.record.Entries[a].From.Before(made.record.Entries[b].From) })
	prints := []string{record.External, record.Pool, string(record.Kind), string(record.Method), record.Currency, record.Cap, record.Evidence}
	for index, stated := range made.record.Entries {
		amount, formed := r.fraction(stated.Amount)
		if !formed || index > 0 && stated.From.Before(made.record.Entries[index-1].To) {
			return nil, ErrInvalid
		}
		made.entries[stated.From.Unix()] = &entry{spec: stated, amount: amount, print: join(stated.From.Format(time.RFC3339), stated.To.Format(time.RFC3339), stated.Amount)}
		prints = append(prints, made.entries[stated.From.Unix()].print)
	}
	if len(made.record.Entries) > r.limits.Entries {
		return nil, ErrLimit
	}
	sum := r.zero
	for _, stated := range made.record.Entries {
		if !r.add(&sum, made.entries[stated.From.Unix()].amount) {
			return nil, ErrLimit
		}
	}
	if order, err := decimal.Cmp(r.profile, sum, limit); err != nil || order > 0 {
		return nil, ErrInvalid
	}
	made.print = join(prints...)
	return made, nil
}

func (held *holding) keeps(made *revision) bool {
	for from := range held.used {
		stated, kept := made.entries[from]
		if !kept || stated.print != held.approved.entries[from].print {
			return false
		}
	}
	return true
}

func (held *holding) frozen(made *revision) bool {
	return len(held.used) > 0 && held.approved != nil && (made.record.Kind != held.approved.record.Kind || made.record.Cap != held.approved.record.Cap)
}

func (r *Registry) RegisterAsset(workspaceID string, record Record, author string) (int, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(author) {
		return 0, ErrInvalid
	}
	made, err := r.schedule(record)
	if err != nil {
		return 0, err
	}
	book := r.register[workspaceID]
	var held *holding
	if book != nil {
		held = book.assets[record.ID]
	}
	if held != nil {
		for _, latest := range []*revision{held.pending, held.approved} {
			if latest != nil && latest.print == made.print {
				return latest.number, nil
			}
		}
		identity := held.identity
		if identity.External != record.External || identity.Pool != record.Pool || identity.Method != record.Method || identity.Currency != record.Currency {
			return 0, ErrAssetIdentity
		}
		if held.frozen(made) {
			return 0, ErrAssetIdentity
		}
		if !held.keeps(made) {
			return 0, ErrEntryInUse
		}
		if len(held.revisions) >= r.limits.Revisions {
			return 0, ErrLimit
		}
	} else {
		if book != nil && book.refs[record.External] != "" {
			return 0, ErrRefTaken
		}
		if book != nil && len(book.assets) >= r.limits.Registered {
			return 0, ErrLimit
		}
	}
	stated := made.record
	stated.Entries = append([]Entry(nil), made.record.Entries...)
	if err := r.note(Op{Kind: OpRegister, Workspace: workspaceID, Actor: author, Record: &stated}); err != nil {
		return 0, err
	}
	if held == nil {
		if book == nil {
			book = &ledger{assets: map[string]*holding{}, refs: map[string]string{}}
			r.register[workspaceID] = book
		}
		held = &holding{identity: Record{ID: record.ID, External: record.External, Pool: record.Pool, Method: record.Method, Currency: record.Currency}, used: map[int64]bool{}}
		book.assets[record.ID] = held
		book.refs[record.External] = record.ID
	}
	if held.pending != nil {
		held.pending.state, held.pending.changed = Replaced, r.now
	}
	made.number, made.author, made.state, made.registered, made.changed = len(held.revisions)+1, author, Pending, r.now, r.now
	held.revisions = append(held.revisions, made)
	held.pending = made
	return made.number, nil
}

func (r *Registry) holding(workspaceID, id string) *holding {
	if book := r.register[workspaceID]; book != nil {
		return book.assets[id]
	}
	return nil
}

func (r *Registry) ApproveAsset(workspaceID, id string, number int, approver string) (RevisionState, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(id) || number < 1 || !validID(approver) {
		return "", ErrInvalid
	}
	held := r.holding(workspaceID, id)
	if held == nil || number > len(held.revisions) {
		return "", ErrNotFound
	}
	made := held.revisions[number-1]
	if made.approver != "" {
		if made.approver != approver {
			return "", ErrConflict
		}
		return made.state, nil
	}
	if made.state != Pending {
		return "", ErrRejected
	}
	if approver == made.author {
		return "", ErrSelfApproval
	}
	if held.frozen(made) {
		return "", ErrAssetIdentity
	}
	if held.approved != nil && !held.keeps(made) {
		return "", ErrEntryInUse
	}
	if err := r.note(Op{Kind: OpAssetApproval, Workspace: workspaceID, Actor: approver, Asset: id, Number: number}); err != nil {
		return "", err
	}
	if held.approved != nil {
		held.approved.state, held.approved.changed = Retired, r.now
	}
	made.state, made.approver, made.changed = Approved, approver, r.now
	held.approved, held.pending = made, nil
	return made.state, nil
}

func (r *Registry) Registered(workspaceID, id string) (RegisteredView, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(id) {
		return RegisteredView{}, ErrInvalid
	}
	held := r.holding(workspaceID, id)
	if held == nil {
		return RegisteredView{}, ErrNotFound
	}
	out := RegisteredView{ID: id, External: held.identity.External, Pool: held.identity.Pool, Method: held.identity.Method, Currency: held.identity.Currency, Revisions: len(held.revisions), Used: len(held.used)}
	if held.approved != nil {
		out.Approved = held.approved.number
	}
	if held.pending != nil {
		out.Pending = held.pending.number
	}
	return out, nil
}

func (r *Registry) Revision(workspaceID, id string, number int) (RevisionView, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(id) || number < 1 {
		return RevisionView{}, ErrInvalid
	}
	held := r.holding(workspaceID, id)
	if held == nil || number > len(held.revisions) {
		return RevisionView{}, ErrNotFound
	}
	made := held.revisions[number-1]
	shown := made.record
	shown.Entries = append([]Entry(nil), made.record.Entries...)
	return RevisionView{Number: made.number, Record: shown, State: made.state, Author: made.author, Approver: made.approver, Registered: made.registered, Changed: made.changed}, nil
}

func (r *Registry) cited(held *version) bool {
	for _, owned := range held.assets {
		if owned.holder.approved == nil || owned.holder.approved.number != owned.revision {
			return false
		}
	}
	for _, made := range held.components {
		if made.cited == nil {
			continue
		}
		owner := held.assets[made.spec.Asset].holder
		stated := owner.approved.entries[made.spec.Entry.Unix()]
		if stated == nil || stated.print != made.cited.print {
			return false
		}
		for number, other := range held.home.versions {
			if number == held.spec.Supersedes || !other.current() {
				continue
			}
			for _, backing := range other.components {
				if backing.cited != nil && backing.spec.Asset == made.spec.Asset && backing.spec.Entry.Equal(made.spec.Entry) {
					return false
				}
			}
		}
	}
	return true
}

func (held *version) mark() {
	for _, made := range held.components {
		if made.cited != nil {
			held.assets[made.spec.Asset].holder.used[made.spec.Entry.Unix()] = true
		}
	}
}

func (r *Registry) audit() error {
	if err := r.auditUses(); err != nil {
		return err
	}
	for workspaceID, book := range r.register {
		for external, id := range book.refs {
			if held := book.assets[id]; held == nil || held.identity.External != external {
				return fmt.Errorf("%s: reference %s", workspaceID, external)
			}
		}
		if len(book.refs) != len(book.assets) {
			return fmt.Errorf("%s: %d references for %d assets", workspaceID, len(book.refs), len(book.assets))
		}
		for id, held := range book.assets {
			for _, made := range held.revisions {
				if checked, err := r.schedule(made.record); err != nil || checked.print != made.print {
					return fmt.Errorf("%s/%s: revision %d exceeds its cap or changed", workspaceID, id, made.number)
				}
				if made.record.ID != id || made.record.External != held.identity.External || made.record.Pool != held.identity.Pool || made.record.Method != held.identity.Method || made.record.Currency != held.identity.Currency {
					return fmt.Errorf("%s/%s: revision %d leaves the identity", workspaceID, id, made.number)
				}
			}
			for from := range held.used {
				if held.approved == nil || held.approved.entries[from] == nil {
					return fmt.Errorf("%s/%s: a used entry is not approved", workspaceID, id)
				}
			}
		}
	}
	for workspaceID, pools := range r.workspaces {
		backed := map[string]int{}
		borne := map[string]decimal.Decimal{}
		for name, home := range pools {
			for number, held := range home.versions {
				for other, peer := range home.versions {
					if other != number && held.current() && peer.current() && held.overlaps(peer) {
						return fmt.Errorf("%s/%s: current versions %d and %d overlap", workspaceID, name, number, other)
					}
				}
				if held.recorded && (held.approval.Approver == held.opener || held.writers[held.approval.Approver]) {
					return fmt.Errorf("%s/%s/%d: the approver opened or wrote the version", workspaceID, name, number)
				}
				if len(held.writers) > r.limits.Components+r.limits.Assets+2 {
					return fmt.Errorf("%s/%s/%d: too many writers", workspaceID, name, number)
				}
				for _, owned := range held.assets {
					if owned.holder.identity.Pool != name || owned.holder != r.holding(workspaceID, owned.spec.ID) {
						return fmt.Errorf("%s/%s/%d: asset %s of another pool", workspaceID, name, number, owned.spec.ID)
					}
				}
				for _, made := range held.components {
					if made.cited == nil {
						continue
					}
					if !made.cited.spec.From.Equal(held.spec.PeriodStart) || !made.cited.spec.To.Equal(held.spec.PeriodEnd) {
						return fmt.Errorf("%s/%s/%d: entry period differs from the version", workspaceID, name, number)
					}
					if held.current() {
						key := entryKey(made.spec.Asset, made.spec.Entry)
						if backed[key]++; backed[key] > 1 {
							return fmt.Errorf("%s: entry %s backs two current versions", workspaceID, key)
						}
						owner := held.assets[made.spec.Asset].holder
						if !owner.used[made.spec.Entry.Unix()] || owner.approved.entries[made.spec.Entry.Unix()].print != made.cited.print {
							return fmt.Errorf("%s: entry %s backs a version without being approved and used", workspaceID, key)
						}
						sum, ok := borne[made.spec.Asset]
						if !ok {
							sum = r.zero
						}
						if !r.add(&sum, made.amount) {
							return fmt.Errorf("%s: asset %s sum out of bounds", workspaceID, made.spec.Asset)
						}
						borne[made.spec.Asset] = sum
					}
				}
			}
		}
		if err := r.auditCovers(workspaceID, pools); err != nil {
			return err
		}
		for id, sum := range borne {
			limit, _ := r.fraction(r.holding(workspaceID, id).approved.record.Cap)
			if order, err := decimal.Cmp(r.profile, sum, limit); err != nil || order > 0 {
				return fmt.Errorf("%s: asset %s bears more than its cap", workspaceID, id)
			}
		}
	}
	return nil
}
