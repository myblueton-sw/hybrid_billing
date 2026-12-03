package vmhistory

import (
	"encoding/json"
	"time"
)

const (
	maxWindowParts = 64
	partBytes      = RecordBound - 4096
	seriesFrame    = 48
)

type Sample struct {
	At         int64  `json:"t"`
	Value      string `json:"v"`
	Generation int    `json:"g"`
	Revision   int    `json:"r"`
	Record     int    `json:"o"`
}

type Series struct {
	Counter string   `json:"counter"`
	Samples []Sample `json:"samples"`
}

type Fact struct {
	Record    int        `json:"record,omitempty"`
	Asset     *Asset     `json:"asset,omitempty"`
	Span      *Span      `json:"span,omitempty"`
	Placement *Placement `json:"placement,omitempty"`
	Counter   *Counter   `json:"counter,omitempty"`
	Series    *Series    `json:"series,omitempty"`
}

type Window struct {
	ID         string `json:"id,omitempty"`
	Collection string `json:"collection,omitempty"`
	Artifact   string `json:"artifact,omitempty"`
	Part       int    `json:"part,omitempty"`
	Parts      int    `json:"parts,omitempty"`
	Count      int    `json:"count,omitempty"`
	Facts      []Fact `json:"facts,omitempty"`
}

func (f Fact) payloads() int {
	count := 0
	for _, present := range []bool{f.Asset != nil, f.Span != nil, f.Placement != nil, f.Counter != nil, f.Series != nil} {
		if present {
			count++
		}
	}
	return count
}

func (f Fact) weight() int {
	if f.Series != nil {
		return len(f.Series.Samples)
	}
	return 1
}

func (f Fact) bare() bool {
	switch {
	case f.Asset != nil:
		return len(f.Asset.Origins) == 0
	case f.Span != nil:
		return len(f.Span.Origins) == 0
	case f.Placement != nil:
		return len(f.Placement.Origins) == 0
	case f.Counter != nil:
		return len(f.Counter.Origins) == 0
	}
	return f.Record == 0 && validID(f.Series.Counter) && len(f.Series.Samples) > 0
}

func weightOf(facts []Fact) int {
	total := 0
	for _, fact := range facts {
		total += fact.weight()
	}
	return total
}

func (w Window) stated(limits Limits) bool {
	if !validID(w.ID) || !validID(w.Collection) || !validID(w.Artifact) || w.Part != 0 || w.Parts != 0 || w.Count != 0 || len(w.Facts) == 0 {
		return false
	}
	counters := map[string]bool{}
	for _, fact := range w.Facts {
		if fact.payloads() != 1 || fact.Record < 0 || fact.Record > maxRecord || !fact.bare() {
			return false
		}
		if fact.Series != nil {
			if counters[fact.Series.Counter] {
				return false
			}
			counters[fact.Series.Counter] = true
		}
	}
	return weightOf(w.Facts) <= limits.Batch*maxWindowParts
}

func (w Window) admission(now time.Time) error {
	found := false
	for _, fact := range w.Facts {
		if fact.Asset == nil {
			continue
		}
		found = true
		if fact.Asset.Created.After(now) || fact.Asset.Deleted.After(now) {
			return ErrRejected
		}
	}
	if !found {
		return ErrNotFound
	}
	return nil
}

func (r *Registry) ApplyWindow(workspaceID, name string, w Window) (int, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !w.stated(r.limits) {
		return 0, ErrInvalid
	}
	if r.stopped() {
		return 0, ErrJournal
	}
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	if sources == nil {
		if err := w.admission(now); err != nil {
			return 0, err
		}
		var err error
		if sources, unlock, err = r.admitAt(workspaceID, now); err != nil {
			return 0, err
		}
	}
	defer unlock()
	u := &undo{}
	changed, err := r.applyFacts(sources, name, w, now, check, u)
	if err != nil {
		u.roll()
		return 0, err
	}
	if len(changed) == 0 {
		return 0, nil
	}
	ops, err := w.records(workspaceID, name, now, changed, r.limits.Batch)
	if err != nil {
		u.roll()
		return 0, err
	}
	if err := r.commit(workspaceID, u, ops...); err != nil {
		return 0, err
	}
	return weightOf(changed), nil
}

func (r *Registry) applyFacts(sources map[string]*source, name string, w Window, now time.Time, check *judge, u *undo) ([]Fact, error) {
	var out []Fact
	for _, fact := range w.Facts {
		kept, err := r.applyFact(sources, name, w, fact, now, check, u)
		if err != nil {
			return nil, err
		}
		if kept != nil {
			out = append(out, *kept)
		}
	}
	return out, nil
}

func (w Window) origin(record int) Origin {
	return Origin{Collection: w.Collection, Artifact: w.Artifact, Record: record}
}

func (r *Registry) applyFact(sources map[string]*source, name string, w Window, fact Fact, now time.Time, check *judge, u *undo) (*Fact, error) {
	origin := w.origin(fact.Record)
	kind := ""
	var err error
	out := Fact{Record: fact.Record}
	switch {
	case fact.Asset != nil:
		stated := *fact.Asset
		stated.Origins = []Origin{origin}
		spec, _, formed := assetForm(stated)
		if !formed {
			return nil, ErrInvalid
		}
		kind, err = r.storeAsset(sources, name, spec, origin, now, check, u)
		spec.Origins = nil
		out.Asset = &spec
	case fact.Span != nil:
		stated := *fact.Span
		stated.Origins = []Origin{origin}
		made, _, formed := r.collectedSpan(stated)
		if !formed {
			return nil, ErrInvalid
		}
		kind, _, err = r.storeCollectedSpan(sources[name], made, origin, now, check, u)
		spec := made.spec
		spec.Origins = nil
		out.Span = &spec
	case fact.Placement != nil:
		stated := *fact.Placement
		stated.Origins = []Origin{origin}
		made, _, formed := collectedPlacement(stated)
		if !formed {
			return nil, ErrInvalid
		}
		kind, _, err = r.storeCollectedPlacement(sources[name], made, origin, now, check, u)
		spec := made.spec
		spec.Origins = nil
		out.Placement = &spec
	case fact.Counter != nil:
		stated := *fact.Counter
		stated.Origins = []Origin{origin}
		spec, _, formed := r.counterForm(stated)
		if !formed {
			return nil, ErrInvalid
		}
		kind, _, err = r.storeCounter(sources[name], spec, origin, check, u)
		spec.Origins = nil
		out.Counter = &spec
	default:
		return r.applySeries(sources[name], w, *fact.Series, now, check, u)
	}
	if err != nil || kind == "" {
		return nil, err
	}
	return &out, nil
}

func (r *Registry) applySeries(home *source, w Window, series Series, now time.Time, check *judge, u *undo) (*Fact, error) {
	specs := make([]Reading, len(series.Samples))
	for index, sample := range series.Samples {
		specs[index] = Reading{At: time.Unix(sample.At, 0).UTC(), Value: sample.Value, Generation: sample.Generation, Revision: sample.Revision, Origins: []Origin{w.origin(sample.Record)}}
		if sample.Record < 0 || sample.Record > maxRecord {
			return nil, ErrInvalid
		}
	}
	if !readingsFormed(specs) {
		return nil, ErrInvalid
	}
	_, changed, err := r.storeReadings(home, series.Counter, specs, now, check, u)
	if err != nil || len(changed) == 0 {
		return nil, err
	}
	kept := Series{Counter: series.Counter, Samples: make([]Sample, len(changed))}
	for index, spec := range changed {
		kept.Samples[index] = Sample{At: spec.At.Unix(), Value: spec.Value, Generation: spec.Generation, Revision: spec.Revision, Record: spec.Origins[0].Record}
	}
	return &Fact{Series: &kept}, nil
}

func encodedLen(value any) int {
	data, _ := json.Marshal(value)
	return len(data)
}

type splitter struct {
	batch   int
	parts   [][]Fact
	current []Fact
	count   int
	bytes   int
}

func (s *splitter) fits(weight, size int) bool {
	return s.count+weight <= s.batch && s.bytes+size <= partBytes
}

func (s *splitter) flush() {
	if len(s.current) > 0 {
		s.parts = append(s.parts, s.current)
		s.current, s.count, s.bytes = nil, 0, 0
	}
}

func (s *splitter) add(fact Fact, weight, size int) {
	s.current = append(s.current, fact)
	s.count += weight
	s.bytes += size
}

func split(facts []Fact, batch int) [][]Fact {
	s := &splitter{batch: batch}
	for _, fact := range facts {
		if fact.Series == nil {
			size := encodedLen(fact) + 1
			if !s.fits(1, size) {
				s.flush()
			}
			s.add(fact, 1, size)
			continue
		}
		frame := len(fact.Series.Counter) + seriesFrame
		var open *Series
		for _, sample := range fact.Series.Samples {
			size := encodedLen(sample) + 1
			if open != nil && !s.fits(1, size) {
				s.flush()
				open = nil
			}
			if open == nil {
				if !s.fits(1, size+frame) {
					s.flush()
				}
				open = &Series{Counter: fact.Series.Counter}
				s.add(Fact{Series: open}, 0, frame)
			}
			open.Samples = append(open.Samples, sample)
			s.count++
			s.bytes += size
		}
	}
	s.flush()
	return s.parts
}

func (w Window) records(workspaceID, name string, at time.Time, facts []Fact, batch int) ([]Op, error) {
	parts := split(facts, batch)
	ops := make([]Op, 0, len(parts)+1)
	for index, part := range parts {
		op := Op{Kind: OpWindow, At: at, Workspace: workspaceID, Source: name, Window: &Window{ID: w.ID, Collection: w.Collection, Artifact: w.Artifact, Part: index + 1, Facts: part}}
		if encodedLen(op) > RecordBound {
			return nil, ErrInvalid
		}
		ops = append(ops, op)
	}
	return append(ops, Op{Kind: OpWindowApplied, At: at, Workspace: workspaceID, Source: name, Window: &Window{ID: w.ID, Parts: len(parts), Count: weightOf(facts)}}), nil
}
