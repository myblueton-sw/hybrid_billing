package customeraccess

type authorityStamp struct {
	grants     uint64
	generation uint64
	source     uint64
	companies  map[string]uint64
	tenants    map[string]uint64
}

func (s *Store) authorize(admitted Admitted, request Selection, action Action) (authorityStamp, error) {
	stamp := authorityStamp{}
	if !s.available || s.source == nil {
		return stamp, ErrUnavailable
	}
	if !admitted.seal.Valid() || admitted.seal.Key() != s.source.Key() || admitted.recheck == nil {
		return stamp, ErrDenied
	}
	now := s.clock()
	if admitted.installation != s.installation || admitted.workspace != s.workspace || !validID(admitted.subject) || !now.Before(admitted.validUntil) {
		return stamp, ErrDenied
	}
	generation := s.source.Generation()
	if generation == 0 {
		return stamp, ErrUnavailable
	}
	kind, active, epoch, found := s.source.Subject(admitted.subject)
	if !found || !active || kind != kindHuman || epoch != admitted.epoch {
		return stamp, ErrDenied
	}
	joined, member := s.source.Member(s.workspace, admitted.subject)
	if !member || joined == 0 {
		return stamp, ErrDenied
	}
	if s.source.Generation() != generation {
		return stamp, ErrDenied
	}
	held := s.grants[admitted.subject]
	if held.version == 0 || held.value.joined != joined {
		return stamp, ErrDenied
	}
	stamp.grants = held.version
	stamp.generation = s.generation
	stamp.source = generation
	stamp.companies = make(map[string]uint64, len(request.Scopes))
	stamp.tenants = make(map[string]uint64, len(request.Scopes))
	for _, scope := range request.Scopes {
		company := s.companies[scope.CompanyID]
		tenant := s.tenants[scope.TenantID]
		if company.version == 0 || !company.value.Active || tenant.version == 0 || !tenant.value.Active || tenant.value.CompanyID != scope.CompanyID {
			return authorityStamp{}, ErrDenied
		}
		allowed := make(map[string]struct{})
		for _, grant := range held.value.grants {
			if grant.Scope == scope && grant.Action == action && now.Before(grant.ExpiresAt) {
				for _, field := range grant.Fields {
					allowed[field] = struct{}{}
				}
			}
		}
		for _, field := range request.Fields {
			if _, ok := allowed[field]; !ok {
				return authorityStamp{}, ErrDenied
			}
		}
		stamp.companies[scope.CompanyID] = company.version
		stamp.tenants[scope.TenantID] = tenant.version
	}
	return stamp, nil
}

func (a authorityStamp) equals(b authorityStamp) bool {
	if a.grants != b.grants || a.generation != b.generation || a.source != b.source || len(a.companies) != len(b.companies) || len(a.tenants) != len(b.tenants) {
		return false
	}
	for id, version := range a.companies {
		if b.companies[id] != version {
			return false
		}
	}
	for id, version := range a.tenants {
		if b.tenants[id] != version {
			return false
		}
	}
	return true
}
