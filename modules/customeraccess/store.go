package customeraccess

import (
	"math"
	"sync"
	"time"
)

type record[T any] struct {
	value   T
	version uint64
}

type grantSet struct {
	grants []Grant
	joined uint64
}

type Store struct {
	mu           sync.RWMutex
	installation string
	workspace    string
	fields       map[string]struct{}
	clock        func() time.Time
	source       SubjectSource
	companies    map[string]record[Company]
	tenants      map[string]record[Tenant]
	grants       map[string]record[grantSet]
	available    bool
	generation   uint64
}

func NewStore(installation, workspace string, fields []string, clock func() time.Time, source SubjectSource) (*Store, error) {
	if !validID(installation) || !validID(workspace) || len(fields) == 0 || clock == nil || source == nil || !source.Key().Owns(source) {
		return nil, ErrInvalidPolicy
	}
	catalog := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		if !validID(field) {
			return nil, ErrInvalidPolicy
		}
		if _, exists := catalog[field]; exists {
			return nil, ErrInvalidPolicy
		}
		catalog[field] = struct{}{}
	}
	return &Store{
		installation: installation, workspace: workspace, fields: catalog, clock: clock, source: source,
		companies: make(map[string]record[Company]), tenants: make(map[string]record[Tenant]),
		grants: make(map[string]record[grantSet]), available: true, generation: 1,
	}, nil
}

func nextVersion(current, expected uint64) (uint64, error) {
	if current != expected || current == math.MaxUint64 {
		return 0, ErrConflict
	}
	return current + 1, nil
}

func (s *Store) PutCompany(company Company, expected uint64) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clock == nil || !validID(company.ID) {
		return 0, ErrInvalidPolicy
	}
	version, err := nextVersion(s.companies[company.ID].version, expected)
	if err != nil {
		return 0, err
	}
	s.companies[company.ID] = record[Company]{company, version}
	return version, nil
}

func (s *Store) PutTenant(tenant Tenant, expected uint64) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clock == nil || !validID(tenant.ID) || !validID(tenant.CompanyID) || s.companies[tenant.CompanyID].version == 0 {
		return 0, ErrInvalidPolicy
	}
	version, err := nextVersion(s.tenants[tenant.ID].version, expected)
	if err != nil {
		return 0, err
	}
	s.tenants[tenant.ID] = record[Tenant]{tenant, version}
	return version, nil
}

func (s *Store) PutGrants(subjectID string, grants []Grant, expected uint64) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clock == nil || s.source == nil || !validID(subjectID) {
		return 0, ErrInvalidPolicy
	}
	version, err := nextVersion(s.grants[subjectID].version, expected)
	if err != nil {
		return 0, err
	}
	owned := make([]Grant, len(grants))
	for i, grant := range grants {
		tenant := s.tenants[grant.Scope.TenantID]
		if tenant.version == 0 || tenant.value.CompanyID != grant.Scope.CompanyID || grant.ExpiresAt.IsZero() || len(grant.Fields) == 0 || (grant.Action != UsageRead && grant.Action != UsageExport) {
			return 0, ErrInvalidPolicy
		}
		seen := make(map[string]struct{}, len(grant.Fields))
		for _, field := range grant.Fields {
			if _, ok := s.fields[field]; !ok {
				return 0, ErrInvalidPolicy
			}
			if _, exists := seen[field]; exists {
				return 0, ErrInvalidPolicy
			}
			seen[field] = struct{}{}
		}
		owned[i] = grant
		owned[i].Fields = append([]string(nil), grant.Fields...)
	}
	set := grantSet{grants: owned}
	if len(owned) != 0 {
		generation := s.source.Generation()
		if generation == 0 {
			return 0, ErrUnavailable
		}
		kind, active, _, found := s.source.Subject(subjectID)
		if !found || !active || kind != kindHuman {
			return 0, ErrInvalidPolicy
		}
		joined, member := s.source.Member(s.workspace, subjectID)
		if !member || joined == 0 {
			return 0, ErrInvalidPolicy
		}
		if s.source.Generation() != generation {
			return 0, ErrConflict
		}
		set.joined = joined
	}
	s.grants[subjectID] = record[grantSet]{set, version}
	return version, nil
}

func (s *Store) SetAvailable(available bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clock == nil || s.generation == math.MaxUint64 {
		return ErrInvalidPolicy
	}
	if s.available != available {
		s.available = available
		s.generation++
	}
	return nil
}
