package fx

import "time"

var farLocal = time.Date(lastYear+1, 1, 1, 0, 0, 0, 0, time.UTC)

type footprint struct {
	keys       map[Key]bool
	calendars  map[string]bool
	places     map[place]bool
	currencies map[string]bool
}

type index struct {
	keys       map[Key]map[string]bool
	calendars  map[string]map[string]bool
	places     map[place]map[string]bool
	currencies map[string]map[string]bool
}

func newFootprint() *footprint {
	return &footprint{keys: map[Key]bool{}, calendars: map[string]bool{}, places: map[place]bool{}, currencies: map[string]bool{}}
}

func newIndex() index {
	return index{keys: map[Key]map[string]bool{}, calendars: map[string]map[string]bool{}, places: map[place]map[string]bool{}, currencies: map[string]map[string]bool{}}
}

func link[K comparable](links map[K]map[string]bool, at K, id string) {
	if links[at] == nil {
		links[at] = map[string]bool{}
	}
	links[at][id] = true
}

func unlink[K comparable](links map[K]map[string]bool, at K, id string) {
	delete(links[at], id)
	if len(links[at]) == 0 {
		delete(links, at)
	}
}

func needPlaces(n Need) []place {
	if n.Source == n.Target {
		return nil
	}
	return []place{
		{LevelCustomer, n.Customer, n.Purpose, n.Source, n.Target},
		{LevelContract, n.Contract, n.Purpose, n.Source, n.Target},
		{LevelMSP, "", n.Purpose, n.Source, n.Target},
	}
}

func localOf(now time.Time, n Need) time.Time {
	offset := now.Add(time.Duration(n.Offset) * time.Minute)
	return time.Date(offset.Year(), offset.Month(), offset.Day(), 0, 0, 0, 0, time.UTC)
}

func (r *Registry) footprintOf(s *space, needs []Need, now time.Time) *footprint {
	fp := newFootprint()
	for _, n := range needs {
		if n.Source == n.Target {
			continue
		}
		for _, at := range needPlaces(n) {
			fp.places[at] = true
		}
		fp.currencies[n.Target] = true
		(&resolver{r: r, s: s, local: localOf(now, n), fp: fp}).resolve(n)
		(&resolver{r: r, s: s, local: farLocal, fp: fp}).resolve(n)
	}
	return fp
}

func (s *space) attach(id string, fp *footprint) {
	for key := range fp.keys {
		link(s.index.keys, key, id)
	}
	for calendar := range fp.calendars {
		link(s.index.calendars, calendar, id)
	}
	for at := range fp.places {
		link(s.index.places, at, id)
	}
	for currency := range fp.currencies {
		link(s.index.currencies, currency, id)
	}
	s.snapshots[id].links = fp
}

func (s *space) detach(id string) {
	fp := s.snapshots[id].links
	if fp == nil {
		return
	}
	for key := range fp.keys {
		unlink(s.index.keys, key, id)
	}
	for calendar := range fp.calendars {
		unlink(s.index.calendars, calendar, id)
	}
	for at := range fp.places {
		unlink(s.index.places, at, id)
	}
	for currency := range fp.currencies {
		unlink(s.index.currencies, currency, id)
	}
	s.snapshots[id].links = nil
}

func (s *space) markAll(ids map[string]bool, admit func(*stored) bool) {
	for id := range ids {
		st := s.snapshots[id]
		if state := st.snapshot.State; state != SnapshotReleased && state != SnapshotRecheckPending {
			continue
		}
		if admit != nil && !admit(st) {
			continue
		}
		st.snapshot.State = SnapshotRecheckPending
		st.snapshot.Mark++
	}
}

func (s *space) markKey(key Key) { s.markAll(s.index.keys[key], nil) }

func (s *space) markCalendar(id string) { s.markAll(s.index.calendars[id], nil) }

func (s *space) markPlace(at place, effective time.Time) {
	s.markAll(s.index.places[at], func(st *stored) bool {
		for _, n := range st.needs {
			date, _ := parseDate(n.Date)
			if date.Before(effective) {
				continue
			}
			for _, scope := range needPlaces(n) {
				if scope == at {
					return true
				}
			}
		}
		return false
	})
}
