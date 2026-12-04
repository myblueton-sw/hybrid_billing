package fx

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

var ErrDeviates = errors.New("a manual or file value deviates from its reference beyond the bound")

type Bound struct {
	BPS      int
	Lookback int
}

func (b Bound) valid() bool {
	return b.BPS >= 1 && b.BPS <= maxBPS && b.Lookback >= 0 && b.Lookback <= maxDays
}

func (r *Registry) crowded(s *space) bool {
	return s == nil && len(r.workspaces) >= r.limits.Workspaces
}

func usable(rev *revision) bool {
	return rev.state == ObservationRecorded || rev.state == ObservationApproved
}

func (r *Registry) reference(s *space, key Key, lookback int) *revision {
	if s == nil {
		return nil
	}
	if found := latest(s.keys[key], true); found != nil {
		return found
	}
	date, _ := parseDate(key.Date)
	for back := 1; back <= lookback; back++ {
		earlier := key
		earlier.Date = dateText(date.AddDate(0, 0, -back))
		if found := latest(s.keys[earlier], false); found != nil {
			return found
		}
	}
	return nil
}

func latest(revisions []*revision, fed bool) *revision {
	for index := len(revisions) - 1; index >= 0; index-- {
		if usable(revisions[index]) && (!fed || revisions[index].input.Origin == OriginFeed) {
			return revisions[index]
		}
	}
	return nil
}

func (r *Registry) apart(in ObservationInput, ref *revision, bps int) bool {
	_, value, _ := r.number(in.Value)
	given, _ := value.Over(exact.Whole(int64(in.Unit)))
	want := normalised(ref, r)
	difference := given.Minus(want)
	if difference.Sign() < 0 {
		difference = want.Minus(given)
	}
	return want.Times(exact.Whole(int64(bps))).Less(difference.Times(exact.Whole(maxBPS)))
}

func (r *Registry) deviates(s *space, in ObservationInput, bound Bound) bool {
	ref := r.reference(s, in.Key, bound.Lookback)
	return ref != nil && r.apart(in, ref, bound.BPS)
}

func (r *Registry) RecordBoundedObservation(workspace string, in ObservationInput, bound Bound) (RevisionView, error) {
	if !bound.valid() || in.Origin == OriginFeed {
		return RevisionView{}, ErrInvalid
	}
	return r.recordObservation(workspace, in, &bound)
}

func (r *Registry) ApproveBoundedObservation(workspace string, key Key, number int, approver, reference string, bound Bound) (RevisionView, error) {
	if !bound.valid() {
		return RevisionView{}, ErrInvalid
	}
	return r.approveObservation(workspace, key, number, approver, reference, &bound)
}
