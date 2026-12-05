package commitment

type sourceKey struct {
	provider string
	payer    string
	source   string
	role     string
}

type usageKey struct {
	provider string
	month    string
	usage    string
}

func lineKey(c Commitment, source string) sourceKey {
	return sourceKey{provider: c.Provider, payer: c.PayerAccount, source: source}
}

func adjustmentKey(c Commitment, a Adjustment) sourceKey {
	return sourceKey{provider: c.Provider, source: a.Source, role: a.role()}
}

func (p *period) heldRevisions() []*revision {
	out := []*revision{p.highest()}
	if sealed := p.lastSealed(); sealed != nil && sealed != p.highest() {
		out = append(out, sealed)
	}
	return out
}

func revisionKeys(c Commitment, rev *revision) []sourceKey {
	out := []sourceKey{}
	for _, line := range rev.facts.Lines {
		out = append(out, lineKey(c, line.Source))
	}
	for _, a := range rev.facts.Adjustments {
		out = append(out, adjustmentKey(c, a))
	}
	return out
}

func (p *period) held(c Commitment) []sourceKey {
	seen := map[sourceKey]bool{}
	out := []sourceKey{}
	for _, rev := range p.heldRevisions() {
		for _, key := range revisionKeys(c, rev) {
			if !seen[key] {
				seen[key] = true
				out = append(out, key)
			}
		}
	}
	return out
}

func (p *period) heldUsages(c Commitment, month string) []usageKey {
	seen := map[usageKey]bool{}
	out := []usageKey{}
	for _, rev := range p.heldRevisions() {
		for _, line := range rev.facts.Lines {
			key := usageKey{provider: c.Provider, month: month, usage: line.Usage}
			if line.Usage != "" && !seen[key] {
				seen[key] = true
				out = append(out, key)
			}
		}
	}
	return out
}

func (s *space) reindex(st *stored, month string, p *period) {
	for _, key := range p.indexed {
		delete(s.sources[key], p)
		if len(s.sources[key]) == 0 {
			delete(s.sources, key)
		}
	}
	for _, key := range p.usages {
		delete(s.usages[key], p)
		if len(s.usages[key]) == 0 {
			delete(s.usages, key)
		}
	}
	p.indexed, p.usages = p.held(st.c), p.heldUsages(st.c, month)
	for _, key := range p.indexed {
		if s.sources[key] == nil {
			s.sources[key] = map[*period]struct{}{}
		}
		s.sources[key][p] = struct{}{}
	}
	for _, key := range p.usages {
		if s.usages[key] == nil {
			s.usages[key] = map[*period]struct{}{}
		}
		s.usages[key][p] = struct{}{}
	}
}

func (s *space) duplicate(st *stored, p *period, rev *revision) bool {
	for _, key := range revisionKeys(st.c, rev) {
		for holder := range s.sources[key] {
			if holder != p {
				return true
			}
		}
	}
	return false
}
