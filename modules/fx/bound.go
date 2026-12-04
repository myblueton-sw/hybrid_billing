package fx

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

var ErrDeviates = errors.New("a manual or file value deviates from its reference beyond the bound")

const (
	ReferenceFeed    = "feed_same_key"
	ReferenceEarlier = "approved_earlier_date"
	ReferenceNone    = "none"
)

type Deviation struct {
	Source string
}

func (d *Deviation) Error() string { return ErrDeviates.Error() + ": " + d.Source }

func (d *Deviation) Unwrap() error { return ErrDeviates }

type Compared struct {
	Source   string `json:"source"`
	Key      *Key   `json:"key,omitempty"`
	Revision int    `json:"revision,omitempty"`
	Unit     int    `json:"unit,omitempty"`
	Value    string `json:"value,omitempty"`
	BPS      int    `json:"bps"`
	Lookback int    `json:"lookback_days"`
}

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

func (r *Registry) reference(s *space, key Key, lookback int) (*revision, string) {
	if s == nil {
		return nil, ReferenceNone
	}
	if found := latest(s.keys[key], true); found != nil {
		return found, ReferenceFeed
	}
	date, _ := parseDate(key.Date)
	for back := 1; back <= lookback; back++ {
		earlier := key
		earlier.Date = dateText(date.AddDate(0, 0, -back))
		if found := latest(s.keys[earlier], false); found != nil {
			return found, ReferenceEarlier
		}
	}
	return nil, ReferenceNone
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

func (r *Registry) compare(s *space, in ObservationInput, bound Bound) (*Compared, error) {
	ref, source := r.reference(s, in.Key, bound.Lookback)
	made := &Compared{Source: source, BPS: bound.BPS, Lookback: bound.Lookback}
	if ref == nil {
		return made, nil
	}
	key := ref.input.Key
	made.Key, made.Revision, made.Unit, made.Value = &key, ref.input.Revision, ref.input.Unit, ref.input.Value
	if r.apart(in, ref, bound.BPS) {
		return nil, &Deviation{Source: source}
	}
	return made, nil
}

func (r *Registry) replayed(s *space, in ObservationInput, c *Compared) bool {
	if in.Origin == OriginFeed {
		return false
	}
	ref, source := r.reference(s, in.Key, c.Lookback)
	if source != c.Source || ref == nil {
		return source == c.Source
	}
	return *c.Key == ref.input.Key && c.Revision == ref.input.Revision && c.Unit == ref.input.Unit && c.Value == ref.input.Value && !r.apart(in, ref, c.BPS)
}

func (c *Compared) valid() bool {
	if c == nil {
		return true
	}
	if !(Bound{BPS: c.BPS, Lookback: c.Lookback}).valid() {
		return false
	}
	if c.Source == ReferenceNone {
		return c.Key == nil && c.Revision == 0 && c.Unit == 0 && c.Value == ""
	}
	return (c.Source == ReferenceFeed || c.Source == ReferenceEarlier) && c.Key != nil && validKey(*c.Key) && c.Revision >= 1 && c.Unit >= 1 && c.Value != ""
}

func copyCompared(c *Compared) *Compared {
	if c == nil {
		return nil
	}
	made := *c
	if c.Key != nil {
		key := *c.Key
		made.Key = &key
	}
	return &made
}

func (r *Registry) RecordBoundedObservation(workspace string, in ObservationInput, bound Bound) (RevisionView, error) {
	if !bound.valid() || in.Origin == OriginFeed {
		return RevisionView{}, ErrInvalid
	}
	return r.recordObservation(workspace, in, &bound, nil)
}

func (r *Registry) ApproveBoundedObservation(workspace string, key Key, number int, approver, reference string, bound Bound) (RevisionView, error) {
	if !bound.valid() {
		return RevisionView{}, ErrInvalid
	}
	return r.approveObservation(workspace, key, number, approver, reference, &bound, nil)
}
