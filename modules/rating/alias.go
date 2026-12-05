package rating

var outcomes = map[string]bool{"succeeded": true, "failed": true, "cancelled": true, "stream_incomplete": true}

func validDay(text string) bool {
	if len(text) != 10 || text[4] != '-' || text[7] != '-' {
		return false
	}
	number := func(from, to int) int {
		value := 0
		for index := from; index < to; index++ {
			if text[index] < '0' || text[index] > '9' {
				return -1
			}
			value = value*10 + int(text[index]-'0')
		}
		return value
	}
	year, month, day := number(0, 4), number(5, 7), number(8, 10)
	if year < 1 || month < 1 || month > 12 || day < 1 {
		return false
	}
	days := []int{31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}[month-1]
	if month == 2 && year%4 == 0 && (year%100 != 0 || year%400 == 0) {
		days = 29
	}
	return day <= days
}

func (p Period) valid() bool {
	return validDay(p.From) && validDay(p.To) && p.From < p.To
}

func (a Alias) covers(period Period) bool {
	return (a.From == "" || a.From <= period.From) && (a.To == "" || period.To <= a.To)
}

func (a Alias) overlaps(b Alias) bool {
	return (a.To == "" || b.From == "" || b.From < a.To) && (b.To == "" || a.From == "" || a.From < b.To)
}

func (c *Compiled) readAliases(policy Policy) error {
	c.aliases = map[string][]Alias{}
	for _, each := range policy.Aliases {
		if !validID(each.Alias) || !validID(each.Key) || each.Alias == each.Key || (each.From != "" && !validDay(each.From)) || (each.To != "" && !validDay(each.To)) ||
			(each.From != "" && each.To != "" && each.From >= each.To) {
			return ErrInvalid
		}
		for _, other := range c.aliases[each.Alias] {
			if other.overlaps(each) {
				return ErrInvalid
			}
		}
		c.aliases[each.Alias] = append(c.aliases[each.Alias], each)
	}
	for _, each := range policy.Aliases {
		if c.aliases[each.Key] != nil || c.bySKU[each.Alias] != nil || c.included[Inclusion{Level: SKU, Key: each.Alias}] != nil {
			return ErrInvalid
		}
	}
	c.sellable = map[string]bool{}
	for _, outcome := range policy.Sellable {
		if !outcomes[outcome] || c.sellable[outcome] {
			return ErrInvalid
		}
		c.sellable[outcome] = true
	}
	return nil
}

func (c *Compiled) alias(period Period, entries []*entry) ([]*entry, map[string]bool) {
	gone := map[string]bool{}
	usages := map[string]bool{}
	for _, made := range entries {
		found := c.aliases[made.line.SKU]
		if found == nil {
			continue
		}
		gone[made.line.ID] = true
		for _, each := range found {
			if each.covers(period) {
				made.line.SKU, gone[made.line.ID] = each.Key, false
			}
		}
		if gone[made.line.ID] && made.line.Usage != "" {
			usages[made.line.Usage] = true
		}
	}
	kept := make([]*entry, 0, len(entries))
	for _, made := range entries {
		if gone[made.line.ID] || (made.line.Usage != "" && usages[made.line.Usage]) {
			gone[made.line.ID] = true
			continue
		}
		kept = append(kept, made)
	}
	return kept, gone
}
