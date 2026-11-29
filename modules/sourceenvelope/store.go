package sourceenvelope

import (
	"slices"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type entry struct {
	envelope   Envelope
	revision   uint64
	digest     [32]byte
	connection string
	at         time.Time
}

type meter struct {
	unit, kind string
}

type key struct {
	scope, id string
}

type corrections struct {
	next map[key]string
	prev map[key]string
}

type source struct {
	envelopes   map[key]*entry
	meters      map[key]meter
	corrections corrections
}

type space struct {
	sources map[string]*source
}

type Store struct {
	mu      sync.Mutex
	profile decimal.Profile
	now     func() time.Time
	limits  Limits
	spaces  map[string]*space
}

func NewStore(config Config, limits Limits) (*Store, error) {
	if !config.Profile.Valid() || config.Now == nil {
		return nil, ErrInvalid
	}
	if limits.Workspaces < 1 || limits.Workspaces > maxWorkspaces || limits.Sources < 1 || limits.Sources > maxSources || limits.Envelopes < 1 || limits.Envelopes > maxEnvelopes || limits.Corrections < 1 || limits.Corrections > maxCorrections {
		return nil, ErrLimit
	}
	return &Store{profile: config.Profile, now: config.Now, limits: limits, spaces: map[string]*space{}}, nil
}

func validConnection(c Connection) error {
	if !validID(c.ID) || !validID(c.Workspace) || !validSource(c.Source) || len(c.Scopes) < 1 || len(c.Scopes) > maxScopes {
		return FieldError{Field: "connection"}
	}
	for _, scope := range c.Scopes {
		if !validID(scope) {
			return FieldError{Field: "connection"}
		}
	}
	return nil
}

func (s *Store) Submit(c Connection, e Envelope) (Reception, error) {
	if err := validConnection(c); err != nil {
		return Reception{}, err
	}
	n, revision, err := normalize(s.profile, e)
	if err != nil {
		return Reception{}, err
	}
	switch {
	case n.Workspace != c.Workspace:
		return Reception{}, Refusal{Reason: ReasonTenantMismatch}
	case n.SourceID != c.Source:
		return Reception{}, Refusal{Reason: ReasonSourceMismatch}
	case !slices.Contains(c.Scopes, n.Scope):
		return Reception{}, Refusal{Reason: ReasonScopeMismatch}
	}
	sum := digest(n)
	s.mu.Lock()
	defer s.mu.Unlock()
	sp := s.spaces[n.Workspace]
	var src *source
	if sp != nil {
		src = sp.sources[n.SourceID]
	}
	if src != nil {
		if known := src.envelopes[key{n.Scope, n.SourceEventID}]; known != nil {
			if known.digest != sum {
				return Reception{}, ErrConflict
			}
			return Reception{Decision: DecisionDuplicate, View: src.view(known)}, nil
		}
	}
	if err := s.admit(sp, src, n, revision); err != nil {
		return Reception{}, err
	}
	if sp == nil {
		sp = &space{sources: map[string]*source{}}
		s.spaces[n.Workspace] = sp
	}
	if src == nil {
		src = &source{envelopes: map[key]*entry{}, meters: map[key]meter{}, corrections: corrections{next: map[key]string{}, prev: map[key]string{}}}
		sp.sources[n.SourceID] = src
	}
	stored := &entry{envelope: n, revision: revision, digest: sum, connection: c.ID, at: s.now().UTC()}
	src.envelopes[key{n.Scope, n.SourceEventID}] = stored
	if _, ok := src.meters[key{n.Scope, n.MeterID}]; !ok {
		src.meters[key{n.Scope, n.MeterID}] = meter{unit: n.Unit, kind: n.MeasurementKind}
	}
	if n.SupersedesID != "" {
		src.corrections.next[key{n.Scope, n.SupersedesID}] = n.SourceEventID
		src.corrections.prev[key{n.Scope, n.SourceEventID}] = n.SupersedesID
	}
	return Reception{Decision: DecisionStored, View: src.view(stored)}, nil
}

func (s *Store) admit(sp *space, src *source, n Envelope, revision uint64) error {
	if n.SupersedesID != "" {
		if err := s.correction(src, n, revision); err != nil {
			return err
		}
	}
	if src != nil {
		if m, ok := src.meters[key{n.Scope, n.MeterID}]; ok {
			if m.unit != n.Unit {
				return Blocked{Rules: []string{RuleUnitConversion}}
			}
			if m.kind != n.MeasurementKind {
				return Refusal{Reason: ReasonMeasurementMismatch}
			}
		}
	}
	switch {
	case sp == nil && len(s.spaces) >= s.limits.Workspaces:
		return ErrLimit
	case sp != nil && src == nil && len(sp.sources) >= s.limits.Sources:
		return ErrLimit
	case src != nil && len(src.envelopes) >= s.limits.Envelopes:
		return ErrLimit
	}
	return nil
}

func (s *Store) correction(src *source, n Envelope, revision uint64) error {
	if n.SupersedesID == n.SourceEventID {
		return Refusal{Reason: ReasonSelfCorrection}
	}
	var prior *entry
	if src != nil {
		prior = src.envelopes[key{n.Scope, n.SupersedesID}]
	}
	if prior == nil {
		return Refusal{Reason: ReasonUnknownPredecessor}
	}
	if _, taken := src.corrections.next[key{n.Scope, n.SupersedesID}]; taken {
		return Refusal{Reason: ReasonAlreadySuperseded}
	}
	p := prior.envelope
	if p.Class != n.Class || p.ResourceID != n.ResourceID || p.MeterID != n.MeterID {
		return Refusal{Reason: ReasonIdentityChanged}
	}
	if revision <= prior.revision {
		return Refusal{Reason: ReasonRevisionNotNewer}
	}
	if len(src.corrections.prev) >= s.limits.Corrections {
		return ErrLimit
	}
	return nil
}

func (src *source) view(e *entry) View {
	next := src.corrections.next[key{e.envelope.Scope, e.envelope.SourceEventID}]
	return View{Envelope: e.envelope, Revision: e.revision, Digest: e.digest, Connection: e.connection, ReceivedAt: e.at, SupersededBy: next, Current: next == "", Application: ApplicationBlocked, Blocked: slices.Clone(applicationRules)}
}

func (s *Store) visible(c Connection, scope, id string) (*source, *entry, error) {
	if err := validConnection(c); err != nil {
		return nil, nil, err
	}
	if !validID(scope) {
		return nil, nil, FieldError{Field: "scope"}
	}
	if !validID(id) {
		return nil, nil, FieldError{Field: "source_event_id"}
	}
	sp := s.spaces[c.Workspace]
	if sp == nil {
		return nil, nil, ErrNotFound
	}
	src := sp.sources[c.Source]
	if src == nil {
		return nil, nil, ErrNotFound
	}
	if !slices.Contains(c.Scopes, scope) {
		return nil, nil, ErrNotFound
	}
	e := src.envelopes[key{scope, id}]
	if e == nil {
		return nil, nil, ErrNotFound
	}
	return src, e, nil
}

func (s *Store) Get(c Connection, scope, id string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, e, err := s.visible(c, scope, id)
	if err != nil {
		return View{}, err
	}
	return src.view(e), nil
}

func (s *Store) Revisions(c Connection, scope, id string) ([]View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, _, err := s.visible(c, scope, id)
	if err != nil {
		return nil, err
	}
	root := id
	for prior, ok := src.corrections.prev[key{scope, root}]; ok; prior, ok = src.corrections.prev[key{scope, root}] {
		root = prior
	}
	var out []View
	for at, ok := root, true; ok; at, ok = src.corrections.next[key{scope, at}] {
		out = append(out, src.view(src.envelopes[key{scope, at}]))
	}
	return out, nil
}

func (s *Store) Apply(c Connection, scope, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, _, err := s.visible(c, scope, id); err != nil {
		return err
	}
	return Blocked{Rules: slices.Clone(applicationRules)}
}
