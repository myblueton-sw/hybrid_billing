package marketplace

import (
	"sort"
	"time"
)

type Original struct {
	Month    string
	Revision int
	Source   string
}

type Event struct {
	ID          string
	Transaction string
	Kind        string
	Month       string
	Source      string
	Amount      string
	Currency    string
	Original    Original
	Due         string
	Evidence    string
}

type EventState struct {
	Event     Event
	Digest    string
	WrittenAt time.Time
}

type storedEvent struct {
	e         Event
	baseline  string
	after     int
	digest    string
	writtenAt time.Time
}

var eventKinds = map[string]bool{EventRefund: true, EventRenewal: true, EventEnd: true, EventExcess: true, EventInstalment: true}

func (r *Registry) eventForm(e Event) (Event, bool) {
	if !validID(e.ID) || !validID(e.Transaction) || !eventKinds[e.Kind] || !validMonth(e.Month) || !validID(e.Source) || !validDigest(e.Evidence) {
		return Event{}, false
	}
	if e.Kind == EventRefund || e.Kind == EventInstalment {
		amount, ok := r.amount(e.Amount)
		if !ok || r.sum(amount).Sign() == 0 || !validCurrency(e.Currency) {
			return Event{}, false
		}
		e.Amount = amount
	} else if e.Amount != "" || e.Currency != "" {
		return Event{}, false
	}
	dated := e.Kind == EventRenewal || e.Kind == EventInstalment
	if dated != validMonth(e.Due) || !dated && e.Due != "" {
		return Event{}, false
	}
	if e.Kind != EventRefund {
		return e, e.Original == Original{}
	}
	o := e.Original
	return e, validMonth(o.Month) && o.Month <= e.Month && o.Revision >= 1 && o.Revision <= 1000 && validID(o.Source) && o.Source != e.Source
}

func lineOf(f Facts, source string) (Line, bool) {
	for _, line := range f.Lines {
		if line.Source == source {
			return line, true
		}
	}
	return Line{}, false
}

func viewEvent(e *storedEvent) EventState {
	return EventState{Event: e.e, Digest: e.digest, WrittenAt: e.writtenAt}
}

func (r *Registry) refundFits(st *stored, e Event) error {
	s := st.statements[e.Original.Month]
	if s == nil || e.Original.Revision > len(s.revisions) {
		return ErrNotFound
	}
	rev := s.revisions[e.Original.Revision-1]
	original, found := lineOf(rev.facts, e.Original.Source)
	if !found {
		return ErrNotFound
	}
	if sealedTop(st, e.Original.Month) != rev || original.Credit {
		return ErrRejected
	}
	total := r.sum(e.Amount)
	for _, other := range st.events {
		if other.e.Kind != EventRefund {
			continue
		}
		if other.e.Source == e.Source {
			return ErrRejected
		}
		if other.e.Original.Month == e.Original.Month && other.e.Original.Source == e.Original.Source {
			total = total.Plus(r.sum(other.e.Amount))
		}
	}
	if r.sum(original.Charged).Less(total) {
		return ErrRejected
	}
	return nil
}

func (r *Registry) RecordEvent(workspace string, e Event) (EventState, error) {
	canonical, formed := r.eventForm(e)
	if !validID(workspace) || !formed {
		return EventState{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.find(workspace, canonical.Transaction)
	if err != nil {
		return EventState{}, err
	}
	if existing := st.events[canonical.ID]; existing != nil {
		if existing.e != canonical {
			return EventState{}, ErrConflict
		}
		return viewEvent(existing), nil
	}
	if canonical.Currency != "" && canonical.Currency != st.t.Term.Currency {
		return EventState{}, ErrInvalid
	}
	latest := st.inForce("9999-12")
	if st.voided() || canonical.Month < st.t.Term.Start || canonical.Month > latest.v.TermEnd || canonical.Due > latest.v.TermEnd ||
		canonical.Kind == EventInstalment && canonical.Due < st.t.Term.Start {
		return EventState{}, ErrRejected
	}
	if canonical.Kind == EventRefund {
		if err := r.refundFits(st, canonical); err != nil {
			return EventState{}, err
		}
	}
	if len(st.events) >= r.limits.Lines {
		return EventState{}, ErrLimit
	}
	if st.events == nil {
		st.events = map[string]*storedEvent{}
	}
	item := &storedEvent{e: canonical, baseline: latest.v.TermEnd, after: latest.v.Number, digest: eventDigest(workspace, canonical), writtenAt: now}
	st.events[canonical.ID] = item
	return viewEvent(item), nil
}

func (st *stored) sortedEvents() []*storedEvent {
	out := make([]*storedEvent, 0, len(st.events))
	for _, e := range st.events {
		out = append(out, e)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].e.ID < out[b].e.ID })
	return out
}

func (r *Registry) Events(workspace, id string) ([]EventState, error) {
	if !validID(workspace) || !validID(id) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return nil, err
	}
	out := []EventState{}
	for _, e := range st.sortedEvents() {
		out = append(out, viewEvent(e))
	}
	return out, nil
}

func (r *Registry) EventHolds(workspace, id, month string) ([]string, error) {
	if !validID(workspace) || !validID(id) || !validMonth(month) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	st, err := r.find(workspace, id)
	if err != nil {
		return nil, err
	}
	for _, e := range st.sortedEvents() {
		if e.e.Original.Month == month && r.resolution(st, e) == "" {
			return []string{HoldRefundUnapplied}, nil
		}
	}
	return []string{}, nil
}
