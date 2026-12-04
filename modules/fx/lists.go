package fx

import (
	"sort"
	"strings"
)

type KeyListed struct {
	Key       Key          `json:"key"`
	Cursor    string       `json:"cursor"`
	Revisions int          `json:"revisions"`
	Latest    RevisionView `json:"latest"`
}

type FetchListed struct {
	Key      Key              `json:"key"`
	Cursor   string           `json:"cursor"`
	Attempts int              `json:"attempts"`
	Latest   FetchAttemptView `json:"latest"`
}

type PolicyListed struct {
	ID         string           `json:"id"`
	Attributes PolicyAttributes `json:"attributes"`
	Versions   int              `json:"versions"`
	Latest     VersionView      `json:"latest"`
}

func (k Key) Cursor() string {
	return strings.Join([]string{k.Source, k.Series, k.Base, k.Quote, k.Date}, "/")
}

func ParseCursor(text string) (Key, bool) {
	parts := strings.Split(text, "/")
	if len(parts) != 5 {
		return Key{}, false
	}
	key := Key{Source: parts[0], Series: parts[1], Base: parts[2], Quote: parts[3], Date: parts[4]}
	return key, validKey(key)
}

func keyLess(a, b Key) bool {
	return a.Cursor() < b.Cursor()
}

func (r *Registry) pageKeys(workspace, after string, limit int, of func(*space) []Key) ([]Key, *space, error) {
	if !validID(workspace) || limit < 1 || limit > r.limits.Page {
		return nil, nil, ErrInvalid
	}
	var from Key
	if after != "" {
		parsed, ok := ParseCursor(after)
		if !ok {
			return nil, nil, ErrInvalid
		}
		from = parsed
	}
	s := r.workspaces[workspace]
	if s == nil {
		return []Key{}, nil, nil
	}
	keys := []Key{}
	for _, key := range of(s) {
		if after == "" || keyLess(from, key) {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keyLess(keys[i], keys[j]) })
	if len(keys) > limit {
		keys = keys[:limit]
	}
	return keys, s, nil
}

func (r *Registry) Observations(workspace, after string, limit int) ([]KeyListed, error) {
	r.enter()
	defer r.leave()
	keys, s, err := r.pageKeys(workspace, after, limit, func(s *space) []Key {
		out := []Key{}
		for key := range s.keys {
			out = append(out, key)
		}
		return out
	})
	if err != nil {
		return nil, err
	}
	out := make([]KeyListed, 0, len(keys))
	for _, key := range keys {
		revisions := s.keys[key]
		out = append(out, KeyListed{Key: key, Cursor: key.Cursor(), Revisions: len(revisions), Latest: viewRevision(revisions[len(revisions)-1])})
	}
	return out, nil
}

func (r *Registry) Fetches(workspace, after string, limit int) ([]FetchListed, error) {
	r.enter()
	defer r.leave()
	keys, s, err := r.pageKeys(workspace, after, limit, func(s *space) []Key {
		out := []Key{}
		for key := range s.fetches {
			out = append(out, key)
		}
		return out
	})
	if err != nil {
		return nil, err
	}
	out := make([]FetchListed, 0, len(keys))
	for _, key := range keys {
		attempts := s.fetches[key]
		out = append(out, FetchListed{Key: key, Cursor: key.Cursor(), Attempts: len(attempts), Latest: viewAttempt(attempts[len(attempts)-1])})
	}
	return out, nil
}

func (r *Registry) Policies(workspace, after string, limit int) ([]PolicyListed, error) {
	if !validID(workspace) || (after != "" && !validID(after)) || limit < 1 || limit > r.limits.Page {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	out := []PolicyListed{}
	if s == nil {
		return out, nil
	}
	ids := []string{}
	for id := range s.policies {
		if id > after {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	for _, id := range ids {
		p := s.policies[id]
		out = append(out, PolicyListed{ID: id, Attributes: p.attrs, Versions: len(p.versions), Latest: viewVersion(p.versions[len(p.versions)-1])})
	}
	return out, nil
}
