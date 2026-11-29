package erpledger

import (
	"sort"
	"strconv"
	"time"
)

func errorBackoff(interval time.Duration, retries int) time.Duration {
	wait := interval
	for n := 1; n < retries && wait < maxBackoff; n++ {
		wait *= 2
	}
	return min(wait, maxBackoff)
}

func orphanRef(o Observation) string {
	return o.Connection + "|" + o.Key + "|" + o.External + "|" + strconv.Itoa(o.Revision)
}

func (r *Registry) Polled(workspace, key string, revision int, state string, actor Actor) (SubmissionView, error) {
	now := r.enter()
	defer r.leave()
	if !validID(workspace) || !validID(key) || revision < 1 || !observed[state] || !actor.valid() {
		return SubmissionView{}, ErrInvalid
	}
	_, sub, err := r.find(workspace, key)
	if err != nil {
		return SubmissionView{}, err
	}
	if actor.Kind == KindAssistant {
		return SubmissionView{}, refuse(ReasonAINotAllowed)
	}
	if !sub.watched(now) {
		return SubmissionView{}, refuse(ReasonWrongState)
	}
	w := sub.view.Watch
	switch {
	case revision > sub.view.Revision:
		return SubmissionView{}, refuse(ReasonNewerRevision)
	case revision < sub.view.Revision:
		w.Last, w.Next = now, now.Add(sub.conn.view.Connection.Interval)
		return sub.copy(), nil
	case state != sub.view.LastState:
		return SubmissionView{}, ErrConflict
	}
	w.Last, w.Next, w.Retries, w.Revision = now, now.Add(sub.conn.view.Connection.Interval), 0, revision
	return sub.copy(), nil
}

func (r *Registry) EvictObservations(before time.Time) (int, error) {
	r.enter()
	defer r.leave()
	if before.IsZero() {
		return 0, ErrInvalid
	}
	removed := 0
	for _, s := range r.workspaces {
		for id, v := range s.observations {
			if v.At.Before(before) {
				delete(s.observations, id)
				removed++
			}
		}
		kept := s.orphans[:0]
		for _, v := range s.orphans {
			if v.At.Before(before) {
				delete(s.orphanSeen, orphanRef(v.Observation))
				continue
			}
			kept = append(kept, v)
		}
		clear(s.orphans[len(kept):])
		s.orphans = kept
	}
	return removed, nil
}

func (r *Registry) ObservationCount(workspace string) (int, int, error) {
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil {
		return 0, 0, ErrNotFound
	}
	return len(s.observations), len(s.orphans), nil
}

func (r *Registry) Workspaces() []string {
	r.enter()
	defer r.leave()
	out := make([]string, 0, len(r.workspaces))
	for name := range r.workspaces {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
