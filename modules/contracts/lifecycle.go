package contracts

import "sort"

func ordered(events []Event) []Event {
	sorted := append([]Event(nil), events...)
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].From.Before(sorted[b].From) })
	return sorted
}

func step(position Position, event Event) (Position, bool) {
	running := position.State == Active || position.State == Suspended
	switch event.Kind {
	case Start:
		return Position{State: Active, Revision: event.Revision}, position.State == NotStarted
	case Change:
		return Position{State: position.State, Revision: event.Revision}, running && event.Revision != position.Revision
	case Renew:
		return position, running
	case Suspend:
		return Position{State: Suspended, Revision: position.Revision}, position.State == Active
	case Resume:
		return Position{State: Active, Revision: position.Revision}, position.State == Suspended
	case End:
		return Position{State: Ended}, running
	}
	return position, false
}

type walker struct {
	position Position
	term     Day
}

func (w walker) lapsedOn(day Day) bool {
	running := w.position.State == Active || w.position.State == Suspended
	return running && w.term.Valid() && !day.Before(w.term)
}

func (w walker) on(day Day) Position {
	if w.lapsedOn(day) {
		return Position{State: Lapsed, Revision: w.position.Revision}
	}
	return w.position
}

func (w walker) apply(event Event) (walker, bool) {
	lifts := (event.Kind == Change || event.Kind == Renew) && event.TermEnd.Valid()
	if w.lapsedOn(event.From) && event.Kind != End && !lifts {
		return w, false
	}
	next, allowed := step(w.position, event)
	term := w.term
	if event.Kind == Start || lifts {
		term = event.TermEnd
	}
	return walker{position: next, term: term}, allowed
}

func validLifecycle(sorted []Event) bool {
	w := walker{position: Position{State: NotStarted}}
	for index, event := range sorted {
		if !event.valid() || (index > 0 && !sorted[index-1].From.Before(event.From)) {
			return false
		}
		next, allowed := w.apply(event)
		if !allowed {
			return false
		}
		w = next
	}
	return true
}

func timeline(sorted []Event) []positionPoint {
	points := make([]positionPoint, 0, len(sorted))
	w := walker{position: Position{State: NotStarted}}
	for index, event := range sorted {
		w, _ = w.apply(event)
		points = append(points, positionPoint{from: event.From, position: w.on(event.From)})
		if w.lapsedOn(w.term) && event.From.Before(w.term) && (index+1 == len(sorted) || w.term.Before(sorted[index+1].From)) {
			points = append(points, positionPoint{from: w.term, position: w.on(w.term)})
		}
	}
	return points
}

func ended(sorted []Event) (Day, bool) {
	if len(sorted) == 0 || sorted[len(sorted)-1].Kind != End {
		return Day{}, false
	}
	return sorted[len(sorted)-1].From, true
}

func positionOn(sorted []Event, day Day) Position {
	position := Position{State: NotStarted}
	for _, point := range timeline(sorted) {
		if day.Before(point.from) {
			break
		}
		position = point.position
	}
	return position
}

func Segments(events []Event, period Interval) ([]Segment, error) {
	sorted := ordered(events)
	if !period.Valid() || !validLifecycle(sorted) {
		return nil, ErrInvalid
	}
	position := Position{State: NotStarted}
	cursor := period.start
	segments := []Segment{}
	for _, point := range timeline(sorted) {
		if !point.from.Before(period.end) {
			break
		}
		if period.start.Before(point.from) && point.position != position {
			segments = append(segments, Segment{Interval: Interval{start: cursor, end: point.from}, State: position.State, Revision: position.Revision})
			cursor = point.from
		}
		position = point.position
	}
	return append(segments, Segment{Interval: Interval{start: cursor, end: period.end}, State: position.State, Revision: position.Revision}), nil
}

func TermOn(events []Event, day Day) (Day, bool) {
	w := walker{position: Position{State: NotStarted}}
	for _, event := range ordered(events) {
		if day.Before(event.From) {
			break
		}
		w, _ = w.apply(event)
	}
	return w.term, w.term.Valid()
}
