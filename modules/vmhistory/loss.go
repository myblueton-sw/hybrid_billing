package vmhistory

import (
	"slices"
	"sort"
	"time"
)

type AcceptLoss struct {
	ID        string    `json:",omitempty"`
	Asset     string    `json:",omitempty"`
	Group     string    `json:",omitempty"`
	From      time.Time `json:",omitempty"`
	To        time.Time `json:",omitempty"`
	Reference string    `json:",omitempty"`
	Origins   []Origin  `json:",omitempty"`
}

type LossView struct {
	Loss  AcceptLoss
	State State
}

type loss struct {
	spec   AcceptLoss
	owner  *asset
	state  State
	reason VoidReason
}

func (spec AcceptLoss) canonical(limits Limits) (AcceptLoss, bool) {
	if !validID(spec.ID) || !validID(spec.Asset) || !validID(spec.Reference) || !slices.Contains([]string{GroupEnergy, GroupCPUUsed, GroupMemoryUsed}, spec.Group) ||
		!instant(spec.From) || !instant(spec.To) || !spec.To.After(spec.From) || spec.To.Round(0).Sub(spec.From.Round(0)) > limits.MaxPeriod || len(spec.Origins) > 0 {
		return AcceptLoss{}, false
	}
	made := spec
	made.From, made.To = spec.From.UTC().Round(0), spec.To.UTC().Round(0)
	return made, true
}

func (spec AcceptLoss) copied() AcceptLoss {
	made := spec
	made.Origins = copyOrigins(spec.Origins)
	return made
}

func (r *Registry) checkLoss(home *source, made AcceptLoss) (*asset, error) {
	owner := home.assets[made.Asset]
	switch {
	case owner == nil:
		return nil, ErrNotFound
	case home.losses[made.ID] != nil:
		return nil, ErrConflict
	case !owner.holds(made.From, made.To):
		return nil, ErrRejected
	}
	for _, other := range owner.losses {
		if other.state == Live && other.spec.Group == made.Group && other.spec.From.Before(made.To) && made.From.Before(other.spec.To) {
			return nil, ErrRejected
		}
	}
	if len(owner.losses) >= r.limits.Spans {
		return nil, ErrLimit
	}
	return owner, nil
}

func (r *Registry) storeLoss(home *source, made AcceptLoss, origin Origin) error {
	owner, err := r.checkLoss(home, made)
	if err != nil {
		return err
	}
	made.Origins = []Origin{origin}
	held := &loss{spec: made, owner: owner, state: Live}
	owner.losses = append(owner.losses, held)
	home.losses[made.ID] = held
	home.touch(owner)
	return nil
}

func (home *source) voidLoss(held *loss, reason VoidReason) {
	held.state, held.reason = Voided, reason
	home.touch(held.owner)
}

func (owner *asset) accepted(group string, from, to time.Time) []stretch {
	var out []stretch
	for _, held := range owner.losses {
		if held.state != Live || held.spec.Group != group || !held.spec.From.Before(to) || !from.Before(held.spec.To) {
			continue
		}
		out = append(out, stretch{from: later(held.spec.From, from), to: earlier(held.spec.To, to)})
	}
	return out
}

func (r *Registry) Losses(workspaceID, name, id string) ([]LossView, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return nil, ErrNotFound
	}
	out := make([]LossView, 0, len(home.assets[id].losses))
	for _, held := range home.assets[id].losses {
		out = append(out, LossView{Loss: held.spec.copied(), State: held.state})
	}
	sort.Slice(out, func(a, b int) bool {
		if !out[a].Loss.From.Equal(out[b].Loss.From) {
			return out[a].Loss.From.Before(out[b].Loss.From)
		}
		return out[a].Loss.ID < out[b].Loss.ID
	})
	return out, nil
}

func (r *Registry) attemptLoss(home *source, p Proposal, made staged, dry bool) ([]reach, error) {
	if p.Kind == ProposeAcceptLoss {
		owner, err := r.checkLoss(home, made.loss)
		switch {
		case err != nil:
			return nil, err
		case dry:
			return []reach{{asset: owner, from: made.loss.From, to: made.loss.To}}, nil
		}
		return nil, r.storeLoss(home, made.loss, Origin{Proposal: p.ID})
	}
	held := home.losses[p.Target]
	switch {
	case held == nil:
		return nil, ErrNotFound
	case held.state == Voided:
		return nil, ErrRejected
	case dry:
		return []reach{{asset: held.owner, from: held.spec.From, to: held.spec.To}}, nil
	}
	home.voidLoss(held, p.Reason)
	return nil, nil
}
