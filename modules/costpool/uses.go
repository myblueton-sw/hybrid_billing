package costpool

import (
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/shareuse"
)

var (
	ErrShareInUse  = shareuse.ErrShareInUse
	ErrNotStranded = shareuse.ErrNotStranded
)

type (
	UseKind  = shareuse.Kind
	Consumer = shareuse.Consumer
	Use      = shareuse.Use
	Stranded = shareuse.Stranded
	Release  = shareuse.Release
)

const (
	ChargeBasis     = shareuse.ChargeBasis
	CostOfSale      = shareuse.CostOfSale
	PoolBalance     = shareuse.PoolBalance
	ConsumerMissing = shareuse.ConsumerMissing
)

type shareKey struct {
	pool       string
	start, end int64
	target     string
}

type book struct {
	keys      map[shareKey]*Use
	consumers map[Consumer][]*Use
	proposals map[Consumer]string
}

func keyOf(use *Use) shareKey {
	return shareKey{use.Pool, use.Start.Unix(), use.End.Unix(), use.Target}
}

func newBook() *book {
	return &book{keys: map[shareKey]*Use{}, consumers: map[Consumer][]*Use{}, proposals: map[Consumer]string{}}
}

func (ledger *book) shares() shareuse.Book[shareKey] {
	return shareuse.Book[shareKey]{Keys: ledger.keys, Consumers: ledger.consumers, Proposals: ledger.proposals, Key: keyOf}
}

var refusals = map[error]error{shareuse.ErrInvalid: ErrSelfCheck, shareuse.ErrNotFound: ErrNotFound, shareuse.ErrConflict: ErrConflict, shareuse.ErrSelfApproval: ErrSelfApproval}

func refused(err error) error {
	if mapped, found := refusals[err]; found {
		return mapped
	}
	return err
}

func validConsumer(c Consumer) bool {
	return c.Kind.Known() && validID(c.ID)
}

func (r *Registry) inUse(workspaceID, name string, held *version) bool {
	ledger := r.uses[workspaceID]
	if ledger == nil {
		return false
	}
	for _, share := range held.shares {
		if use, found := ledger.shares().At(shareKey{name, held.spec.PeriodStart.Unix(), held.spec.PeriodEnd.Unix(), share.Target}); found && use.Version == held.spec.Version {
			return true
		}
	}
	return false
}

func (r *Registry) UseShares(workspaceID, name string, number int, targets []string, consumer Consumer, actor string) (Counted, error) {
	defer r.leave()
	whole := consumer.Kind == PoolBalance
	if !r.enter() || !validID(workspaceID) || !validID(name) || number < 1 || !validConsumer(consumer) || !validID(actor) || whole != (len(targets) == 0) {
		return Counted{}, ErrInvalid
	}
	if len(targets) > r.limits.Targets {
		return Counted{}, ErrLimit
	}
	targets = slices.Clone(targets)
	sort.Strings(targets)
	for index, target := range targets {
		if !validID(target) || index > 0 && targets[index-1] == target {
			return Counted{}, ErrInvalid
		}
	}
	stated := slices.Clone(targets)
	held := r.find(workspaceID, name, number)
	if held == nil {
		return Counted{}, ErrNotFound
	}
	bearers := map[string]Bearer{}
	for _, share := range held.shares {
		bearers[share.Target] = share.Bearer
	}
	if whole {
		for _, share := range held.shares {
			targets = append(targets, share.Target)
		}
		sort.Strings(targets)
	}
	ledger := r.uses[workspaceID]
	if ledger == nil {
		ledger = newBook()
	}
	if sequence, repeated, err := ledger.shares().Repeat(consumer, name, number, targets); repeated {
		if err != nil {
			return Counted{}, refused(err)
		}
		return Counted{Version: number, Sequence: sequence}, nil
	}
	if !held.current() || held.home.counting(held.spec.PeriodStart, held.spec.PeriodEnd) != number || len(targets) == 0 {
		return Counted{}, ErrRejected
	}
	for _, target := range targets {
		bearer, found := bearers[target]
		if !found || !whole && bearer != Organization {
			return Counted{}, ErrRejected
		}
	}
	made := make([]*Use, 0, len(targets))
	for _, target := range targets {
		made = append(made, &Use{Pool: name, Version: number, Start: held.spec.PeriodStart, End: held.spec.PeriodEnd, Target: target, Consumer: consumer, Sequence: held.home.sequence, Actor: actor, Taken: r.now})
	}
	if err := ledger.shares().JudgeUse(made); err != nil {
		return Counted{}, refused(err)
	}
	if err := r.note(Op{Kind: OpUse, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Targets: stated, Consumer: &consumer}); err != nil {
		return Counted{}, err
	}
	r.uses[workspaceID] = ledger
	ledger.shares().ApplyUse(made)
	return Counted{Version: number, Sequence: held.home.sequence}, nil
}

func (home *pool) counting(from, to time.Time) int {
	for number, held := range home.versions {
		if held.current() && held.spec.PeriodStart.Equal(from) && held.spec.PeriodEnd.Equal(to) {
			return number
		}
	}
	return 0
}

func (r *Registry) ReleaseShares(workspaceID string, consumer Consumer, actor string) (Release, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validConsumer(consumer) || !validID(actor) {
		return Release{}, ErrInvalid
	}
	ledger := r.uses[workspaceID]
	if ledger == nil {
		ledger = newBook()
	}
	out, held := ledger.shares().JudgeRelease(consumer, actor)
	if !held {
		return out, nil
	}
	if err := r.note(Op{Kind: OpRelease, Workspace: workspaceID, Actor: actor, Consumer: &consumer}); err != nil {
		return Release{}, err
	}
	return ledger.shares().ApplyRelease(consumer, actor), nil
}

func (r *Registry) ledger(workspaceID string, consumer Consumer, actor string) (*book, error) {
	if !validID(workspaceID) || !validConsumer(consumer) || !validID(actor) {
		return nil, ErrInvalid
	}
	if ledger := r.uses[workspaceID]; ledger != nil {
		return ledger, nil
	}
	return newBook(), nil
}

func (r *Registry) ProposeRelease(workspaceID string, consumer Consumer, facts Stranded, actor string) error {
	defer r.leave()
	if !r.enter() {
		return ErrInvalid
	}
	ledger, err := r.ledger(workspaceID, consumer, actor)
	if err != nil {
		return err
	}
	write, err := ledger.shares().JudgePropose(consumer, facts, actor)
	if err != nil || !write {
		return refused(err)
	}
	if err := r.note(Op{Kind: OpReleaseProposal, Workspace: workspaceID, Actor: actor, Consumer: &consumer, Stranded: &facts}); err != nil {
		return err
	}
	ledger.shares().ApplyPropose(consumer, actor)
	return nil
}

func (r *Registry) CancelRelease(workspaceID string, consumer Consumer, actor string) error {
	defer r.leave()
	if !r.enter() {
		return ErrInvalid
	}
	ledger, err := r.ledger(workspaceID, consumer, actor)
	if err != nil {
		return err
	}
	write, err := ledger.shares().JudgeCancel(consumer, actor)
	if err != nil || !write {
		return refused(err)
	}
	if err := r.note(Op{Kind: OpReleaseCancel, Workspace: workspaceID, Actor: actor, Consumer: &consumer}); err != nil {
		return err
	}
	ledger.shares().ApplyCancel(consumer)
	return nil
}

func (r *Registry) ApproveRelease(workspaceID string, consumer Consumer, facts Stranded, actor string) (Release, error) {
	defer r.leave()
	if !r.enter() {
		return Release{}, ErrInvalid
	}
	ledger, err := r.ledger(workspaceID, consumer, actor)
	if err != nil {
		return Release{}, err
	}
	if err := ledger.shares().JudgeApprove(consumer, facts, actor); err != nil {
		return Release{}, refused(err)
	}
	if err := r.note(Op{Kind: OpReleaseApproval, Workspace: workspaceID, Actor: actor, Consumer: &consumer, Stranded: &facts}); err != nil {
		return Release{}, err
	}
	return ledger.shares().ApplyApprove(consumer, actor), nil
}

func (r *Registry) Uses(workspaceID, name string, number int) ([]Use, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(name) || number < 1 {
		return nil, ErrInvalid
	}
	held := r.find(workspaceID, name, number)
	if held == nil {
		return nil, ErrNotFound
	}
	out := []Use{}
	ledger := r.uses[workspaceID]
	if ledger == nil {
		return out, nil
	}
	for _, share := range held.shares {
		if use, found := ledger.shares().At(shareKey{name, held.spec.PeriodStart.Unix(), held.spec.PeriodEnd.Unix(), share.Target}); found && use.Version == number {
			out = append(out, use)
		}
	}
	return out, nil
}

func (r *Registry) UseOf(workspaceID string, consumer Consumer) ([]Use, string, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validConsumer(consumer) {
		return nil, "", ErrInvalid
	}
	ledger := r.uses[workspaceID]
	if ledger == nil {
		return nil, "", ErrNotFound
	}
	out, proposer, found := ledger.shares().Of(consumer)
	if !found {
		return nil, "", ErrNotFound
	}
	return out, proposer, nil
}

func (r *Registry) auditUses() error {
	for workspaceID, ledger := range r.uses {
		if err := ledger.shares().Audit(validID); err != nil {
			return fmt.Errorf("%s: %w", workspaceID, err)
		}
		for consumer, taken := range ledger.consumers {
			for _, use := range taken {
				held := r.find(workspaceID, use.Pool, use.Version)
				if held == nil || !held.current() || !use.Start.Equal(held.spec.PeriodStart) || !use.End.Equal(held.spec.PeriodEnd) {
					return fmt.Errorf("%s: use %v of %v is not held by a current version", workspaceID, keyOf(use), consumer)
				}
				if use.Sequence > held.home.sequence {
					return fmt.Errorf("%s: use %v of %v records a later sequence", workspaceID, keyOf(use), consumer)
				}
				if bearer := held.bearer(use.Target); bearer == "" || consumer.Kind != PoolBalance && bearer != Organization {
					return fmt.Errorf("%s: use %v of %v takes a share it may not", workspaceID, keyOf(use), consumer)
				}
			}
		}
	}
	return nil
}

func (held *version) bearer(target string) Bearer {
	for _, share := range held.shares {
		if share.Target == target {
			return share.Bearer
		}
	}
	return ""
}
