package costpool

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

var (
	ErrShareInUse  = fmt.Errorf("%w: share_in_use", ErrRejected)
	ErrNotStranded = fmt.Errorf("%w: invalid_stage", ErrRejected)
)

type UseKind string

const (
	ChargeBasis     UseKind = "charge_basis"
	CostOfSale      UseKind = "cost_of_sale"
	PoolBalance     UseKind = "pool_balance"
	ConsumerMissing         = "consumer_missing"
)

type Consumer struct {
	Kind UseKind `json:"kind"`
	ID   string  `json:"id"`
}

type Use struct {
	Pool     string
	Version  int
	Start    time.Time
	End      time.Time
	Target   string
	Consumer Consumer
	Sequence uint64
	Actor    string
	Taken    time.Time
}

type Stranded struct {
	ConsumerMissing bool `json:"consumer_missing"`
	ClaimsClear     bool `json:"claims_clear"`
}

type Release struct {
	Consumer Consumer
	Actor    string
	Proposer string
	Approver string
	Reason   string
	Uses     []Use
}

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

func (c Consumer) valid() bool {
	return (c.Kind == ChargeBasis || c.Kind == CostOfSale || c.Kind == PoolBalance) && validID(c.ID)
}

func (r *Registry) inUse(workspaceID, name string, held *version) bool {
	ledger := r.uses[workspaceID]
	if ledger == nil {
		return false
	}
	for _, share := range held.shares {
		if use := ledger.keys[shareKey{name, held.spec.PeriodStart.Unix(), held.spec.PeriodEnd.Unix(), share.Target}]; use != nil && use.Version == held.spec.Version {
			return true
		}
	}
	return false
}

func (r *Registry) UseShares(workspaceID, name string, number int, targets []string, consumer Consumer, actor string) (Counted, error) {
	defer r.leave()
	whole := consumer.Kind == PoolBalance
	if !r.enter() || !validID(workspaceID) || !validID(name) || number < 1 || !consumer.valid() || !validID(actor) || whole != (len(targets) == 0) {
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
		ledger = &book{keys: map[shareKey]*Use{}, consumers: map[Consumer][]*Use{}, proposals: map[Consumer]string{}}
	}
	if taken := ledger.consumers[consumer]; taken != nil {
		same := len(taken) == len(targets) && taken[0].Pool == name && taken[0].Version == number
		for index, use := range taken {
			same = same && use.Target == targets[index]
		}
		if !same {
			return Counted{}, ErrConflict
		}
		return Counted{Version: number, Sequence: taken[0].Sequence}, nil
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
		use := &Use{Pool: name, Version: number, Start: held.spec.PeriodStart, End: held.spec.PeriodEnd, Target: target, Consumer: consumer, Sequence: held.home.sequence, Actor: actor, Taken: r.now}
		if ledger.keys[keyOf(use)] != nil {
			return Counted{}, ErrShareInUse
		}
		made = append(made, use)
	}
	if err := r.note(Op{Kind: OpUse, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Targets: stated, Consumer: &consumer}); err != nil {
		return Counted{}, err
	}
	r.uses[workspaceID] = ledger
	for _, use := range made {
		ledger.keys[keyOf(use)] = use
	}
	ledger.consumers[consumer] = made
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

func (r *Registry) drop(ledger *book, consumer Consumer) []Use {
	out := make([]Use, 0, len(ledger.consumers[consumer]))
	for _, use := range ledger.consumers[consumer] {
		delete(ledger.keys, keyOf(use))
		out = append(out, *use)
	}
	delete(ledger.consumers, consumer)
	delete(ledger.proposals, consumer)
	return out
}

func (r *Registry) ReleaseShares(workspaceID string, consumer Consumer, actor string) (Release, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !consumer.valid() || !validID(actor) {
		return Release{}, ErrInvalid
	}
	out := Release{Consumer: consumer, Actor: actor, Reason: ConsumerEvent}
	ledger := r.uses[workspaceID]
	if ledger == nil || ledger.consumers[consumer] == nil {
		return out, nil
	}
	if err := r.note(Op{Kind: OpRelease, Workspace: workspaceID, Actor: actor, Consumer: &consumer}); err != nil {
		return Release{}, err
	}
	out.Proposer = ledger.proposals[consumer]
	out.Uses = r.drop(ledger, consumer)
	return out, nil
}

func (r *Registry) stranded(workspaceID string, consumer Consumer, facts Stranded, actor string) (*book, error) {
	if !validID(workspaceID) || !consumer.valid() || !validID(actor) {
		return nil, ErrInvalid
	}
	ledger := r.uses[workspaceID]
	if ledger == nil || ledger.consumers[consumer] == nil {
		return nil, ErrNotFound
	}
	if !facts.ConsumerMissing || !facts.ClaimsClear {
		return nil, ErrNotStranded
	}
	return ledger, nil
}

func (r *Registry) ProposeRelease(workspaceID string, consumer Consumer, facts Stranded, actor string) error {
	defer r.leave()
	if !r.enter() {
		return ErrInvalid
	}
	ledger, err := r.stranded(workspaceID, consumer, facts, actor)
	if err != nil {
		return err
	}
	if proposer, found := ledger.proposals[consumer]; found {
		if proposer != actor {
			return ErrConflict
		}
		return nil
	}
	if err := r.note(Op{Kind: OpReleaseProposal, Workspace: workspaceID, Actor: actor, Consumer: &consumer, Stranded: &facts}); err != nil {
		return err
	}
	ledger.proposals[consumer] = actor
	return nil
}

func (r *Registry) CancelRelease(workspaceID string, consumer Consumer, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !consumer.valid() || !validID(actor) {
		return ErrInvalid
	}
	ledger := r.uses[workspaceID]
	if ledger == nil || ledger.consumers[consumer] == nil {
		return ErrNotFound
	}
	proposer, found := ledger.proposals[consumer]
	if !found {
		return nil
	}
	if proposer != actor {
		return ErrRejected
	}
	if err := r.note(Op{Kind: OpReleaseCancel, Workspace: workspaceID, Actor: actor, Consumer: &consumer}); err != nil {
		return err
	}
	delete(ledger.proposals, consumer)
	return nil
}

func (r *Registry) ApproveRelease(workspaceID string, consumer Consumer, facts Stranded, actor string) (Release, error) {
	defer r.leave()
	if !r.enter() {
		return Release{}, ErrInvalid
	}
	ledger, err := r.stranded(workspaceID, consumer, facts, actor)
	if err != nil {
		return Release{}, err
	}
	proposer, found := ledger.proposals[consumer]
	if !found {
		return Release{}, ErrRejected
	}
	if proposer == actor {
		return Release{}, ErrSelfApproval
	}
	if err := r.note(Op{Kind: OpReleaseApproval, Workspace: workspaceID, Actor: actor, Consumer: &consumer, Stranded: &facts}); err != nil {
		return Release{}, err
	}
	return Release{Consumer: consumer, Actor: actor, Proposer: proposer, Approver: actor, Reason: ConsumerMissing, Uses: r.drop(ledger, consumer)}, nil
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
		if use := ledger.keys[shareKey{name, held.spec.PeriodStart.Unix(), held.spec.PeriodEnd.Unix(), share.Target}]; use != nil && use.Version == number {
			out = append(out, *use)
		}
	}
	return out, nil
}

func (r *Registry) UseOf(workspaceID string, consumer Consumer) ([]Use, string, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !consumer.valid() {
		return nil, "", ErrInvalid
	}
	ledger := r.uses[workspaceID]
	if ledger == nil || ledger.consumers[consumer] == nil {
		return nil, "", ErrNotFound
	}
	out := make([]Use, 0, len(ledger.consumers[consumer]))
	for _, use := range ledger.consumers[consumer] {
		out = append(out, *use)
	}
	return out, ledger.proposals[consumer], nil
}

func (r *Registry) auditUses() error {
	for workspaceID, ledger := range r.uses {
		count := 0
		for consumer, taken := range ledger.consumers {
			if len(taken) == 0 {
				return fmt.Errorf("%s: consumer %v without uses", workspaceID, consumer)
			}
			for index, use := range taken {
				count++
				if use.Pool != taken[0].Pool || use.Version != taken[0].Version || index > 0 && use.Target <= taken[index-1].Target {
					return fmt.Errorf("%s: consumer %v spans versions or repeats a target", workspaceID, consumer)
				}
				held := r.find(workspaceID, use.Pool, use.Version)
				if ledger.keys[keyOf(use)] != use || use.Consumer != consumer || held == nil || !held.current() || !use.Start.Equal(held.spec.PeriodStart) || !use.End.Equal(held.spec.PeriodEnd) {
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
		if count != len(ledger.keys) {
			return fmt.Errorf("%s: %d keys for %d uses", workspaceID, len(ledger.keys), count)
		}
		for consumer, proposer := range ledger.proposals {
			if ledger.consumers[consumer] == nil || !validID(proposer) {
				return fmt.Errorf("%s: a release proposal without uses", workspaceID)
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
