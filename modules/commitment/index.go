package commitment

type sourceKey struct {
	provider string
	payer    string
	source   string
}

func keyOf(c Commitment, source string) sourceKey {
	return sourceKey{provider: c.Provider, payer: c.PayerAccount, source: source}
}

func (p *period) held() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, rev := range []*revision{p.highest(), p.lastSealed()} {
		if rev == nil {
			continue
		}
		for _, line := range rev.facts.Lines {
			if !seen[line.Source] {
				seen[line.Source] = true
				out = append(out, line.Source)
			}
		}
	}
	return out
}

func (s *space) reindex(st *stored, p *period) {
	for _, source := range p.indexed {
		key := keyOf(st.c, source)
		delete(s.sources[key], p)
		if len(s.sources[key]) == 0 {
			delete(s.sources, key)
		}
	}
	p.indexed = p.held()
	for _, source := range p.indexed {
		key := keyOf(st.c, source)
		if s.sources[key] == nil {
			s.sources[key] = map[*period]struct{}{}
		}
		s.sources[key][p] = struct{}{}
	}
}

func (s *space) duplicate(st *stored, p *period, rev *revision) bool {
	for _, line := range rev.facts.Lines {
		for holder := range s.sources[keyOf(st.c, line.Source)] {
			if holder != p {
				return true
			}
		}
	}
	return false
}
