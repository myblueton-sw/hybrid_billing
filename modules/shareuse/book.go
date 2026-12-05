package shareuse

import "fmt"

type Book[K comparable] struct {
	Keys      map[K]*Use
	Consumers map[Consumer][]*Use
	Proposals map[Consumer]string
	Key       func(*Use) K
}

func New[K comparable](key func(*Use) K) Book[K] {
	return Book[K]{Keys: map[K]*Use{}, Consumers: map[Consumer][]*Use{}, Proposals: map[Consumer]string{}, Key: key}
}

func (b Book[K]) Repeat(consumer Consumer, pool string, version int, targets []string) (uint64, bool, error) {
	taken := b.Consumers[consumer]
	if taken == nil {
		return 0, false, nil
	}
	same := len(taken) == len(targets) && taken[0].Pool == pool && taken[0].Version == version
	for index, use := range taken {
		same = same && use.Target == targets[index]
	}
	if !same {
		return 0, true, ErrConflict
	}
	return taken[0].Sequence, true, nil
}

func (b Book[K]) JudgeUse(made []*Use) error {
	if len(made) == 0 {
		return ErrInvalid
	}
	first := made[0]
	for index, use := range made {
		if use.Consumer != first.Consumer || use.Pool != first.Pool || use.Version != first.Version || !use.Start.Equal(first.Start) || !use.End.Equal(first.End) || index > 0 && use.Target <= made[index-1].Target {
			return ErrInvalid
		}
	}
	if b.Consumers[first.Consumer] != nil {
		return ErrConflict
	}
	for _, use := range made {
		if b.Keys[b.Key(use)] != nil {
			return ErrShareInUse
		}
	}
	return nil
}

func (b Book[K]) ApplyUse(made []*Use) {
	for _, use := range made {
		b.Keys[b.Key(use)] = use
	}
	b.Consumers[made[0].Consumer] = made
}

func (b Book[K]) drop(consumer Consumer) []Use {
	out := make([]Use, 0, len(b.Consumers[consumer]))
	for _, use := range b.Consumers[consumer] {
		delete(b.Keys, b.Key(use))
		out = append(out, *use)
	}
	delete(b.Consumers, consumer)
	delete(b.Proposals, consumer)
	return out
}

func (b Book[K]) JudgeRelease(consumer Consumer, actor string) (Release, bool) {
	return Release{Consumer: consumer, Actor: actor, Reason: ConsumerEvent}, b.Consumers[consumer] != nil
}

func (b Book[K]) ApplyRelease(consumer Consumer, actor string) Release {
	out, _ := b.JudgeRelease(consumer, actor)
	out.Proposer = b.Proposals[consumer]
	out.Uses = b.drop(consumer)
	return out
}

func (b Book[K]) stranded(consumer Consumer, facts Stranded) error {
	if b.Consumers[consumer] == nil {
		return ErrNotFound
	}
	if !facts.ConsumerMissing || !facts.ClaimsClear {
		return ErrNotStranded
	}
	return nil
}

func (b Book[K]) JudgePropose(consumer Consumer, facts Stranded, actor string) (bool, error) {
	if err := b.stranded(consumer, facts); err != nil {
		return false, err
	}
	if proposer, found := b.Proposals[consumer]; found {
		if proposer != actor {
			return false, ErrConflict
		}
		return false, nil
	}
	return true, nil
}

func (b Book[K]) ApplyPropose(consumer Consumer, actor string) {
	b.Proposals[consumer] = actor
}

func (b Book[K]) JudgeCancel(consumer Consumer, actor string) (bool, error) {
	if b.Consumers[consumer] == nil {
		return false, ErrNotFound
	}
	proposer, found := b.Proposals[consumer]
	if !found {
		return false, nil
	}
	if proposer != actor {
		return false, ErrRejected
	}
	return true, nil
}

func (b Book[K]) ApplyCancel(consumer Consumer) {
	delete(b.Proposals, consumer)
}

func (b Book[K]) JudgeApprove(consumer Consumer, facts Stranded, actor string) error {
	if err := b.stranded(consumer, facts); err != nil {
		return err
	}
	proposer, found := b.Proposals[consumer]
	if !found {
		return ErrRejected
	}
	if proposer == actor {
		return ErrSelfApproval
	}
	return nil
}

func (b Book[K]) ApplyApprove(consumer Consumer, actor string) Release {
	proposer := b.Proposals[consumer]
	return Release{Consumer: consumer, Actor: actor, Proposer: proposer, Approver: actor, Reason: ConsumerMissing, Uses: b.drop(consumer)}
}

func (b Book[K]) At(key K) (Use, bool) {
	if use := b.Keys[key]; use != nil {
		return *use, true
	}
	return Use{}, false
}

func (b Book[K]) Of(consumer Consumer) ([]Use, string, bool) {
	taken := b.Consumers[consumer]
	if taken == nil {
		return nil, "", false
	}
	out := make([]Use, 0, len(taken))
	for _, use := range taken {
		out = append(out, *use)
	}
	return out, b.Proposals[consumer], true
}

func (b Book[K]) Audit(valid func(string) bool) error {
	count := 0
	for consumer, taken := range b.Consumers {
		if len(taken) == 0 {
			return fmt.Errorf("consumer %v without uses", consumer)
		}
		for index, use := range taken {
			count++
			if use.Pool != taken[0].Pool || use.Version != taken[0].Version || index > 0 && use.Target <= taken[index-1].Target {
				return fmt.Errorf("consumer %v spans versions or repeats a target", consumer)
			}
			if b.Keys[b.Key(use)] != use || use.Consumer != consumer {
				return fmt.Errorf("use %v of %v is not keyed under its consumer", b.Key(use), consumer)
			}
		}
	}
	if count != len(b.Keys) {
		return fmt.Errorf("%d keys for %d uses", len(b.Keys), count)
	}
	for consumer, proposer := range b.Proposals {
		if b.Consumers[consumer] == nil || !valid(proposer) {
			return fmt.Errorf("a release proposal of %v without uses or a proposer", consumer)
		}
	}
	return nil
}
