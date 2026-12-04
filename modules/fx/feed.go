package fx

import (
	"slices"
	"sort"
	"strings"
	"time"
)

const MaxFeedPairs = 100

type FeedPlan struct {
	Source   string   `json:"source"`
	Series   string   `json:"series"`
	Calendar string   `json:"calendar"`
	Pairs    []string `json:"pairs"`
}

func copyPlan(p FeedPlan) FeedPlan {
	p.Pairs = slices.Clone(p.Pairs)
	return p
}

func formPlan(workspace string, plan FeedPlan) bool {
	if !validID(workspace) || !validID(plan.Source) || !validID(plan.Series) || !validID(plan.Calendar) || len(plan.Pairs) < 1 || len(plan.Pairs) > MaxFeedPairs {
		return false
	}
	seen := map[string]bool{}
	for _, pair := range plan.Pairs {
		base, quote, found := strings.Cut(pair, "/")
		if !found || !validCurrency(base) || !validCurrency(quote) || base == quote || seen[pair] {
			return false
		}
		seen[pair] = true
	}
	return true
}

func (r *Registry) SetFeedPlan(workspace string, plan FeedPlan) (FeedPlan, error) {
	if !formPlan(workspace, plan) {
		return FeedPlan{}, ErrInvalid
	}
	plan = copyPlan(plan)
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.calendars[plan.Calendar] == nil {
		return FeedPlan{}, ErrNotFound
	}
	if s.plan != nil && s.plan.Source == plan.Source && s.plan.Series == plan.Series && s.plan.Calendar == plan.Calendar && slices.Equal(s.plan.Pairs, plan.Pairs) {
		return copyPlan(*s.plan), nil
	}
	recorded := copyPlan(plan)
	if err := r.note(Op{Kind: OpFeedPlan, At: now, Workspace: workspace, Plan: &recorded}); err != nil {
		return FeedPlan{}, err
	}
	s.plan = &plan
	return copyPlan(plan), nil
}

func (r *Registry) Plan(workspace string) (FeedPlan, error) {
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.plan == nil {
		return FeedPlan{}, ErrNotFound
	}
	return copyPlan(*s.plan), nil
}

func (r *Registry) Planned() []string {
	r.enter()
	defer r.leave()
	out := []string{}
	for workspace, s := range r.workspaces {
		if s.plan != nil {
			out = append(out, workspace)
		}
	}
	sort.Strings(out)
	return out
}

func (r *Registry) Today() string {
	now := r.enter()
	defer r.leave()
	return dateText(r.recordingDate(now))
}

func (r *Registry) Due(workspace string, lookback int, backoff time.Duration) ([]Key, error) {
	if !validID(workspace) || lookback < 0 || lookback > maxDays || backoff < 0 {
		return nil, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.plan == nil {
		return nil, ErrNotFound
	}
	out := []Key{}
	revisions := s.calendars[s.plan.Calendar].revisions
	top := revisions[len(revisions)-1]
	if top.state != VersionApproved {
		return out, nil
	}
	today := r.recordingDate(now)
	for back := lookback; back >= 0; back-- {
		day := today.AddDate(0, 0, -back)
		if !top.business(day) {
			continue
		}
		for _, pair := range s.plan.Pairs {
			base, quote, _ := strings.Cut(pair, "/")
			key := Key{Source: s.plan.Source, Series: s.plan.Series, Base: base, Quote: quote, Date: dateText(day)}
			if r.owed(s.fetches[key], now, backoff) {
				out = append(out, key)
			}
		}
	}
	return out, nil
}

func (r *Registry) owed(attempts []*attempt, now time.Time, backoff time.Duration) bool {
	if len(attempts) >= r.limits.Attempts {
		return false
	}
	for _, a := range attempts {
		if a.outcome.Outcome == OutcomeFetched {
			return false
		}
	}
	return len(attempts) == 0 || !now.Before(attempts[len(attempts)-1].recordedAt.Add(backoff))
}
