package fx

import (
	"context"
	"errors"
	"time"
)

var (
	ErrUnavailable = errors.New("the rate provider is unavailable")
	ErrRefused     = errors.New("the rate provider refused the request")
)

const (
	OutcomeFetched      = "fetched"
	OutcomeNotPublished = "not_published"
	OutcomeFailed       = "failed"

	FailureTimeout      = "timeout"
	FailureUnavailable  = "unavailable"
	FailureRefused      = "refused"
	FailureMalformed    = "malformed"
	FailureInvalidValue = "invalid_value"

	ReasonRateFetchFailed  = "rate_fetch_failed"
	ReasonRateNotPublished = "rate_not_published"

	maxAttempts = 20
)

var failures = map[string]bool{FailureTimeout: true, FailureUnavailable: true, FailureRefused: true, FailureMalformed: true, FailureInvalidValue: true}

type Provider interface {
	Fetch(ctx context.Context, request FetchRequest) (FetchResponse, error)
}

type FetchRequest struct {
	Source string
	Series string
	Base   string
	Quote  string
	Date   string
}

type FetchResponse struct {
	Source    string
	Series    string
	Base      string
	Quote     string
	Date      string
	Published bool
	Unit      int
	Value     string
}

type FetchOutcome struct {
	Key      Key    `json:"key"`
	Attempt  int    `json:"attempt,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
	Failure  string `json:"failure,omitempty"`
	Unit     int    `json:"unit,omitempty"`
	Value    string `json:"value,omitempty"`
	Provider string `json:"provider,omitempty"`
	Actor    string `json:"actor,omitempty"`
}

type FetchAttemptView struct {
	FetchOutcome
	Revision   int       `json:"revision"`
	RecordedAt time.Time `json:"recorded_at"`
}

type attempt struct {
	outcome    FetchOutcome
	revision   int
	recordedAt time.Time
}

func FailureKind(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return FailureTimeout
	case errors.Is(err, ErrUnavailable):
		return FailureUnavailable
	case errors.Is(err, ErrRefused):
		return FailureRefused
	}
	return FailureMalformed
}

func requestKey(request FetchRequest) Key {
	return Key{Source: request.Source, Series: request.Series, Base: request.Base, Quote: request.Quote, Date: request.Date}
}

func call(ctx context.Context, provider Provider, request FetchRequest) (response FetchResponse, err error) {
	defer func() {
		if recover() != nil {
			response, err = FetchResponse{}, errors.New("the rate provider stopped")
		}
	}()
	return provider.Fetch(ctx, request)
}

func (r *Registry) Fetch(ctx context.Context, provider Provider, request FetchRequest) FetchOutcome {
	key := requestKey(request)
	failed := FetchOutcome{Key: key, Outcome: OutcomeFailed}
	if ctx == nil || provider == nil || !validKey(key) {
		failed.Failure = FailureMalformed
		return failed
	}
	response, err := call(ctx, provider, request)
	if err != nil {
		failed.Failure = FailureKind(err)
		return failed
	}
	answered := Key{Source: response.Source, Series: response.Series, Base: response.Base, Quote: response.Quote, Date: response.Date}
	if _, dated := parseDate(answered.Date); !validID(answered.Source) || !validID(answered.Series) || !validCurrency(answered.Base) || !validCurrency(answered.Quote) || !dated {
		failed.Failure = FailureMalformed
		return failed
	}
	if answered != key {
		failed.Failure = FailureInvalidValue
		return failed
	}
	if !response.Published {
		if response.Unit != 0 || response.Value != "" {
			failed.Failure = FailureMalformed
			return failed
		}
		return FetchOutcome{Key: key, Outcome: OutcomeNotPublished}
	}
	if len(response.Value) > maxNumberBytes || !units[response.Unit] {
		failed.Failure = FailureInvalidValue
		return failed
	}
	canonical, positive := r.positive(response.Value)
	if !positive || canonical != response.Value {
		failed.Failure = FailureInvalidValue
		return failed
	}
	return FetchOutcome{Key: key, Outcome: OutcomeFetched, Unit: response.Unit, Value: canonical}
}

func (r *Registry) formOutcome(workspace string, in *FetchOutcome) bool {
	if !validID(workspace) || !validKey(in.Key) || in.Attempt < 1 || in.Attempt > maxAttempts || !validID(in.Provider) || !validID(in.Actor) {
		return false
	}
	switch in.Outcome {
	case OutcomeFetched:
		canonical, positive := r.positive(in.Value)
		if in.Failure != "" || !units[in.Unit] || !positive {
			return false
		}
		in.Value = canonical
		return true
	case OutcomeNotPublished:
		return in.Failure == "" && in.Unit == 0 && in.Value == ""
	case OutcomeFailed:
		return failures[in.Failure] && in.Unit == 0 && in.Value == ""
	}
	return false
}

func viewAttempt(a *attempt) FetchAttemptView {
	return FetchAttemptView{FetchOutcome: a.outcome, Revision: a.revision, RecordedAt: a.recordedAt}
}

func (r *Registry) RecordFetchOutcome(workspace string, in FetchOutcome) (FetchAttemptView, error) {
	if !r.formOutcome(workspace, &in) {
		return FetchAttemptView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	var revisions []*revision
	var made []*attempt
	if s != nil {
		made, revisions = s.fetches[in.Key], s.keys[in.Key]
	}
	if len(made) == 0 && in.Attempt != 1 {
		return FetchAttemptView{}, ErrNotFound
	}
	if in.Attempt <= len(made) {
		if made[in.Attempt-1].outcome != in {
			return FetchAttemptView{}, ErrConflict
		}
		return viewAttempt(made[in.Attempt-1]), nil
	}
	if in.Attempt > len(made)+1 {
		return FetchAttemptView{}, ErrRejected
	}
	if r.crowded(s) || len(made) >= r.limits.Attempts || (len(made) == 0 && s != nil && len(s.fetches) >= r.limits.Keys) {
		return FetchAttemptView{}, ErrLimit
	}
	var rev *revision
	if in.Outcome == OutcomeFetched {
		top := len(revisions) - 1
		switch {
		case top < 0:
			if s != nil && len(s.keys) >= r.limits.Keys {
				return FetchAttemptView{}, ErrLimit
			}
			rev = &revision{state: ObservationRecorded}
		case revisions[top].input.Unit != in.Unit || revisions[top].input.Value != in.Value:
			if len(revisions) >= r.limits.Revisions {
				return FetchAttemptView{}, ErrLimit
			}
			rev = &revision{state: ObservationAwaiting}
		}
	}
	var marks []Mark
	if rev != nil || len(revisions) == 0 || (revisions[len(revisions)-1].state != ObservationRecorded && revisions[len(revisions)-1].state != ObservationApproved) {
		marks = r.keyMarks(workspace, in.Key)
	}
	recorded := in
	if err := r.note(Op{Kind: OpFetchOutcome, At: now, Workspace: workspace, Fetch: &recorded, Marks: marks}); err != nil {
		return FetchAttemptView{}, err
	}
	s = r.space(workspace)
	a := &attempt{outcome: in, recordedAt: now}
	if rev != nil {
		rev.input = ObservationInput{Key: in.Key, Revision: len(revisions) + 1, Unit: in.Unit, Value: in.Value, Origin: OriginFeed, Recorder: in.Actor}
		rev.recordedAt = now
		s.keys[in.Key] = append(revisions, rev)
		a.revision = rev.input.Revision
	}
	s.fetches[in.Key] = append(made, a)
	r.apply(marks)
	return viewAttempt(a), nil
}

func (r *Registry) Attempts(workspace string, key Key) ([]FetchAttemptView, error) {
	if !validID(workspace) || !validKey(key) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || len(s.fetches[key]) == 0 {
		return nil, ErrNotFound
	}
	out := make([]FetchAttemptView, 0, len(s.fetches[key]))
	for _, a := range s.fetches[key] {
		out = append(out, viewAttempt(a))
	}
	return out, nil
}

func (z *resolver) lastOutcome(key Key) string {
	if z.fp != nil {
		z.fp.keys[key] = true
	}
	if z.s == nil || len(z.s.fetches[key]) == 0 {
		return ""
	}
	attempts := z.s.fetches[key]
	return attempts[len(attempts)-1].outcome.Outcome
}

func (z *resolver) unfetched(keys []Key, published bool) string {
	unpublished := false
	for _, key := range keys {
		if state, _ := z.at(key); state == giveValue {
			continue
		}
		switch z.lastOutcome(key) {
		case OutcomeFailed:
			return ReasonRateFetchFailed
		case OutcomeNotPublished:
			unpublished = true
		}
	}
	if unpublished && published {
		return ReasonRateNotPublished
	}
	return ""
}
