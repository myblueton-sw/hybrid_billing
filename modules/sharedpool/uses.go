package sharedpool

import (
	"fmt"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/shareuse"
)

var (
	ErrEvidenceStale = fmt.Errorf("%w: evidence_stale", ErrRejected)
	ErrNotStranded   = fmt.Errorf("%w: invalid_stage", ErrRejected)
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
	ConsumerEvent   = shareuse.ConsumerEvent
	ConsumerMissing = shareuse.ConsumerMissing
)

type Taken struct {
	Version  int
	Run      string
	Sequence uint64
}

type book = shareuse.Book[shareuse.Key]

var refusals = map[error]error{shareuse.ErrInvalid: ErrSelfCheck, shareuse.ErrNotFound: ErrNotFound, shareuse.ErrConflict: ErrConflict, shareuse.ErrRejected: ErrRejected,
	shareuse.ErrShareInUse: ErrShareInUse, shareuse.ErrNotStranded: ErrNotStranded, shareuse.ErrSelfApproval: ErrSelfApproval}

func refused(err error) error {
	if err == nil {
		return nil
	}
	if mapped, found := refusals[err]; found {
		return mapped
	}
	return ErrSelfCheck
}

func validConsumer(c Consumer) bool {
	return c.Kind.Known() && validID(c.ID)
}

func (r *Registry) ledger(workspaceID string) book {
	if ledger, found := r.uses[workspaceID]; found {
		return ledger
	}
	return shareuse.New(shareuse.KeyOf)
}

func (home *pool) holder(number int) *run {
	for _, held := range home.charged {
		if held.home.spec.Version == number {
			return held
		}
	}
	return nil
}

func (home *pool) chargeback(held *run) *run {
	from, to := held.home.spec.PeriodStart, held.home.spec.PeriodEnd
	for _, other := range home.charged {
		if other.home.spec.PeriodStart.Equal(from) && other.home.spec.PeriodEnd.Equal(to) {
			return other
		}
	}
	return nil
}

func (r *Registry) recount(workspaceID, name string, number int) {
	held := r.workspaces[workspaceID][name].holder(number)
	if held == nil {
		return
	}
	held.active = 0
	for _, use := range r.uses[workspaceID].Keys {
		if use.Pool == name && use.Version == number {
			held.active++
		}
	}
}

func (held *run) bearer(target string) (Bearer, bool) {
	for _, share := range held.shares {
		if share.Target == target {
			return share.Bearer, true
		}
	}
	return "", false
}

func (held *run) whole() []string {
	seen := map[string]bool{}
	var out []string
	for _, share := range held.shares {
		if !seen[share.Target] {
			seen[share.Target] = true
			out = append(out, share.Target)
		}
	}
	sort.Strings(out)
	return out
}

func (r *Registry) UseShares(workspaceID, name string, ref RunRef, targets []string, consumer Consumer, stale bool, actor string) (Taken, error) {
	defer r.leave()
	whole := consumer.Kind == PoolBalance
	if !r.enter() || !validID(workspaceID) || !validID(name) || ref.Version < 1 || !validID(ref.Run) || !validConsumer(consumer) || !validID(actor) || whole != (len(targets) == 0) {
		return Taken{}, ErrInvalid
	}
	if len(targets) > r.limits.Targets {
		return Taken{}, ErrLimit
	}
	targets = append([]string(nil), targets...)
	sort.Strings(targets)
	for index, target := range targets {
		if !validID(target) || index > 0 && targets[index-1] == target {
			return Taken{}, ErrInvalid
		}
	}
	held := r.lookup(workspaceID, name, ref.Version, ref.Run)
	if held == nil {
		return Taken{}, ErrNotFound
	}
	if whole {
		targets = held.whole()
	}
	home := held.home.home
	ledger := r.ledger(workspaceID)
	if sequence, repeated, err := ledger.Repeat(consumer, name, ref.Version, targets); repeated {
		if err != nil {
			return Taken{}, refused(err)
		}
		if home.holder(ref.Version) != held {
			return Taken{}, ErrConflict
		}
		return Taken{Version: ref.Version, Run: ref.Run, Sequence: sequence}, nil
	}
	if home.chargeback(held) != held {
		return Taken{}, ErrRejected
	}
	if stale {
		return Taken{}, ErrEvidenceStale
	}
	made := make([]*Use, 0, len(targets))
	for _, target := range targets {
		bearer, found := held.bearer(target)
		if !found || !whole && bearer != Organization {
			return Taken{}, ErrRejected
		}
		made = append(made, &Use{Pool: name, Version: ref.Version, Start: held.home.spec.PeriodStart, End: held.home.spec.PeriodEnd, Target: target, Consumer: consumer, Sequence: home.sequence, Actor: actor, Taken: r.now})
	}
	if err := ledger.JudgeUse(made); err != nil {
		return Taken{}, refused(err)
	}
	if err := r.note(Op{Kind: OpUse, Workspace: workspaceID, Actor: actor, Pool: name, Number: ref.Version, Run: ref.Run, Consumer: &consumer, Targets: targets, PeriodStart: held.home.spec.PeriodStart, PeriodEnd: held.home.spec.PeriodEnd, Sequence: home.sequence}); err != nil {
		return Taken{}, err
	}
	r.uses[workspaceID] = ledger
	ledger.ApplyUse(made)
	r.recount(workspaceID, name, ref.Version)
	return Taken{Version: ref.Version, Run: ref.Run, Sequence: home.sequence}, nil
}

func (r *Registry) released(workspaceID string, out Release) Release {
	if len(out.Uses) > 0 {
		r.recount(workspaceID, out.Uses[0].Pool, out.Uses[0].Version)
	}
	return out
}

func (r *Registry) ReleaseShares(workspaceID string, consumer Consumer, actor string) (Release, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validConsumer(consumer) || !validID(actor) {
		return Release{}, ErrInvalid
	}
	ledger := r.ledger(workspaceID)
	out, held := ledger.JudgeRelease(consumer, actor)
	if !held {
		return out, nil
	}
	if err := r.note(Op{Kind: OpRelease, Workspace: workspaceID, Actor: actor, Consumer: &consumer}); err != nil {
		return Release{}, err
	}
	return r.released(workspaceID, ledger.ApplyRelease(consumer, actor)), nil
}

func (r *Registry) ProposeRelease(workspaceID string, consumer Consumer, facts Stranded, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validConsumer(consumer) || !validID(actor) {
		return ErrInvalid
	}
	ledger := r.ledger(workspaceID)
	write, err := ledger.JudgePropose(consumer, facts, actor)
	if err != nil || !write {
		return refused(err)
	}
	if err := r.note(Op{Kind: OpReleaseProposal, Workspace: workspaceID, Actor: actor, Consumer: &consumer, Stranded: &facts}); err != nil {
		return err
	}
	ledger.ApplyPropose(consumer, actor)
	return nil
}

func (r *Registry) CancelRelease(workspaceID string, consumer Consumer, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validConsumer(consumer) || !validID(actor) {
		return ErrInvalid
	}
	ledger := r.ledger(workspaceID)
	write, err := ledger.JudgeCancel(consumer, actor)
	if err != nil || !write {
		return refused(err)
	}
	if err := r.note(Op{Kind: OpReleaseCancel, Workspace: workspaceID, Actor: actor, Consumer: &consumer}); err != nil {
		return err
	}
	ledger.ApplyCancel(consumer)
	return nil
}

func (r *Registry) ApproveRelease(workspaceID string, consumer Consumer, facts Stranded, actor string) (Release, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validConsumer(consumer) || !validID(actor) {
		return Release{}, ErrInvalid
	}
	ledger := r.ledger(workspaceID)
	if err := ledger.JudgeApprove(consumer, facts, actor); err != nil {
		return Release{}, refused(err)
	}
	if err := r.note(Op{Kind: OpReleaseApproval, Workspace: workspaceID, Actor: actor, Consumer: &consumer, Stranded: &facts}); err != nil {
		return Release{}, err
	}
	return r.released(workspaceID, ledger.ApplyApprove(consumer, actor)), nil
}

func (r *Registry) Uses(workspaceID, name string, number int, id string) ([]Use, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(name) || number < 1 || !validID(id) {
		return nil, ErrInvalid
	}
	held := r.lookup(workspaceID, name, number, id)
	if held == nil {
		return nil, ErrNotFound
	}
	out := []Use{}
	if held.home.home.holder(number) != held {
		return out, nil
	}
	ledger := r.ledger(workspaceID)
	for _, target := range held.whole() {
		if use, found := ledger.At(shareuse.Key{Pool: name, Start: held.home.spec.PeriodStart.Unix(), End: held.home.spec.PeriodEnd.Unix(), Target: target}); found {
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
	out, proposer, found := r.ledger(workspaceID).Of(consumer)
	if !found {
		return nil, "", ErrNotFound
	}
	return out, proposer, nil
}

func (r *Registry) auditUses() error {
	for workspaceID, ledger := range r.uses {
		if err := ledger.Audit(validID); err != nil {
			return fmt.Errorf("%s: %w", workspaceID, err)
		}
		for consumer, taken := range ledger.Consumers {
			for _, use := range taken {
				home := r.workspaces[workspaceID][use.Pool]
				if home == nil {
					return fmt.Errorf("%s: use %v of %v has no pool", workspaceID, use.Target, consumer)
				}
				held := home.holder(use.Version)
				if held == nil || held.state != Published || !use.Start.Equal(held.home.spec.PeriodStart) || !use.End.Equal(held.home.spec.PeriodEnd) || use.Sequence > home.sequence {
					return fmt.Errorf("%s: use %v of %v is not held by a published chargeback", workspaceID, use.Target, consumer)
				}
				if bearer, found := held.bearer(use.Target); !found || consumer.Kind != PoolBalance && bearer != Organization {
					return fmt.Errorf("%s: use %v of %v takes a share it may not", workspaceID, use.Target, consumer)
				}
			}
		}
	}
	for workspaceID, pools := range r.workspaces {
		for name, home := range pools {
			for number, made := range home.versions {
				for _, held := range made.runs {
					count := 0
					if home.holder(number) == held {
						for _, use := range r.uses[workspaceID].Keys {
							if use.Pool == name && use.Version == number {
								count++
							}
						}
					}
					if held.active != count {
						return fmt.Errorf("%s: run %s holds %d uses, the book %d", workspaceID, held.spec.ID, held.active, count)
					}
				}
			}
		}
	}
	return nil
}
