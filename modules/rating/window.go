package rating

func validWindow(from, to string) bool {
	return (from == "" || validDay(from)) && (to == "" || validDay(to)) && (from == "" || to == "" || from < to)
}

func covering(from, to string, period Period) bool {
	return (from == "" || from <= period.From) && (to == "" || period.To <= to)
}

func overlapping(fromA, toA, fromB, toB string) bool {
	return (toA == "" || fromB == "" || fromB < toA) && (toB == "" || fromA == "" || fromA < toB)
}

func (r *rule) windowed() bool {
	return r.spec.From != "" || r.spec.To != ""
}

func (c *Compiled) place(spec Rule, entry *rule, seen map[place][]*rule) error {
	at := place{spec.Level, spec.Key}
	for _, other := range seen[at] {
		if overlapping(other.spec.From, other.spec.To, spec.From, spec.To) {
			return ErrInvalid
		}
	}
	seen[at] = append(seen[at], entry)
	if spec.Level != Contract || len(spec.Includes) == 0 {
		c.placed[at] = append(c.placed[at], entry)
	}
	c.windows = c.windows || entry.windowed()
	return nil
}

func (c *Compiled) at(level Level, key string, period Period) (*rule, *rule) {
	found := c.placed[place{level, key}]
	for _, each := range found {
		if covering(each.spec.From, each.spec.To, period) {
			return each, nil
		}
	}
	if len(found) > 0 {
		return nil, found[0]
	}
	return nil, nil
}

func (c *Compiled) match(line Line, period Period) (*rule, *rule) {
	if found := c.inclusion(line); found != nil {
		return found, nil
	}
	for _, level := range []Level{SKU, Service, Contract, Group, Default} {
		key := map[Level]string{SKU: line.SKU, Service: line.Service, Group: line.Group}[level]
		if key == "" && level != Contract && level != Default {
			continue
		}
		if held, late := c.at(level, key, period); held != nil || late != nil {
			return held, late
		}
	}
	return nil, nil
}
