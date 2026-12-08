package intake

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type Link struct {
	Found     bool
	Matches   bool
	Effective bool
	Countable bool
	Stale     bool
}

type Linker interface {
	Link(at Subject, collection string) (Link, error)
}

type LinkState struct {
	Collection string
	Effective  bool
	Countable  bool
	Stale      bool
	At         time.Time
}

const linkAttempts = 4

func (r *Registry) UseLinker(linker Linker) error {
	if r == nil || !r.built || linker == nil {
		return ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.linker != nil {
		return ErrConflict
	}
	r.linker = linker
	return nil
}

func (r *Registry) currentLinker() Linker {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.linker
}

func (r *Registry) admitLink(s Spec, now time.Time) (*LinkState, error) {
	if r.replaying {
		return r.replayLink, nil
	}
	if s.Collection == "" {
		if s.Uploader.Kind == Connection && s.StatedRows == 0 {
			return nil, ErrInvalid
		}
		return nil, nil
	}
	linker := r.currentLinker()
	if linker == nil {
		return nil, ErrRejected
	}
	found, err := linker.Link(s.Subject, s.Collection)
	switch {
	case err != nil:
		return nil, ErrRejected
	case !found.Found:
		return nil, ErrNotFound
	case !found.Matches:
		return nil, ErrRejected
	}
	return &LinkState{Collection: s.Collection, Effective: found.Effective, Countable: found.Countable, Stale: found.Stale, At: now}, nil
}

type linked struct {
	document   string
	collection string
}

func (sub *subject) linkedLive() []linked {
	seen := map[linked]bool{}
	var out []linked
	for _, doc := range sub.documents {
		for _, a := range doc.artifacts {
			if !a.live() || a.spec.Collection == "" {
				continue
			}
			item := linked{document: doc.id, collection: a.spec.Collection}
			if !seen[item] {
				seen[item] = true
				out = append(out, item)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].collection != out[j].collection {
			return out[i].collection < out[j].collection
		}
		return out[i].document < out[j].document
	})
	return out
}

func (r *Registry) linkBlockers(at Subject, items []linked) []Blocker {
	if r.replaying {
		return nil
	}
	linker := r.currentLinker()
	answers := map[string]Link{}
	var out []Blocker
	for _, item := range items {
		answer, known := answers[item.collection]
		if !known && linker != nil {
			if found, err := linker.Link(at, item.collection); err == nil {
				answer = found
			}
			answers[item.collection] = answer
		}
		switch {
		case !answer.Found || !answer.Matches || !answer.Effective:
			out = append(out, Blocker{What: NotEffective, Document: item.document, Collection: item.collection})
		case !answer.Countable:
			out = append(out, Blocker{What: NotCountable, Document: item.document, Collection: item.collection})
		}
	}
	return out
}

func (r *Registry) checked(at Subject) (*workspace, *subject, picture, error) {
	for attempt := 0; attempt < linkAttempts; attempt++ {
		ws, sub := r.subjectOf(at)
		if sub == nil {
			return nil, nil, picture{}, ErrNotFound
		}
		items, epoch := sub.linkedLive(), sub.epoch
		pic := sub.current(r.subjectProfile(sub), r.limits.policy())
		if len(items) == 0 {
			return ws, sub, pic, nil
		}
		ws.mu.Unlock()
		found := r.linkBlockers(at, items)
		ws, sub = r.subjectOf(at)
		if sub == nil {
			return nil, nil, picture{}, ErrNotFound
		}
		if sub.epoch != epoch {
			ws.mu.Unlock()
			continue
		}
		pic = sub.current(r.subjectProfile(sub), r.limits.policy())
		pic.blockers = append(append([]Blocker(nil), pic.blockers...), found...)
		sortBlockers(pic.blockers)
		return ws, sub, pic, nil
	}
	return nil, nil, picture{}, ErrConflict
}

func (r *Registry) subjectProfile(sub *subject) decimal.Profile {
	profile, _ := r.profileOf(sub.profile)
	return profile
}
