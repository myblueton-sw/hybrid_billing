package cloudsetup

import "sort"

func resolve(r *Rules) {
	names := map[string]string{}
	claim := func(id, kind string) {
		if prior, dup := names[id]; dup {
			fail("ID %q is both a %s and a %s", id, prior, kind)
		}
		names[id] = kind
	}
	for _, f := range r.Facts {
		claim(f.ID, "fact")
	}
	for _, id := range sortedKeys(r.Outcomes) {
		claim(id, "outcome")
	}
	for _, id := range sortedKeys(r.Guides) {
		claim(id, "guide")
	}
	for _, cloud := range sortedKeys(r.Clouds) {
		for _, q := range r.Clouds[cloud].Questions {
			claim(q.ID, "question")
		}
	}
	for _, cloud := range sortedKeys(r.Clouds) {
		resolveCloud(r, cloud, r.Clouds[cloud])
	}
	for _, id := range sortedKeys(r.Outcomes) {
		o := r.Outcomes[id]
		if o.Recipe != nil {
			for _, g := range o.Recipe.Guides {
				if _, ok := r.Guides[g]; !ok {
					fail("%s: unknown guide %q", id, g)
				}
			}
		}
		if o.Conflict != nil && !conflictOwned(r, id, o.Conflict) {
			fail("%s: no confirm question of fact %q names this conflict", id, o.Conflict.Fact)
		}
	}
}

func conflictOwned(r *Rules, id string, c *Conflict) bool {
	for _, cloud := range r.Clouds {
		if q, ok := cloud.Question(c.Question); ok && q.Mode == "confirm" && q.Conflict == id && q.Fact == c.Fact {
			return true
		}
	}
	return false
}

func resolveCloud(r *Rules, name string, c *Cloud) {
	if _, ok := c.Question(c.Start); !ok {
		fail("%s: unknown start %q", name, c.Start)
	}
	for _, q := range c.Questions {
		if q.Mode == "confirm" {
			f, ok := r.facts[q.Fact]
			if !ok {
				fail("%s: unknown fact %q", q.ID, q.Fact)
			}
			if len(f.Values) != len(q.Options) {
				fail("%s: options must equal the values of %s", q.ID, f.ID)
			}
			for _, o := range q.Options {
				if !contains(f.Values, o.ID) {
					fail("%s: option %q is not a value of %s", q.ID, o.ID, f.ID)
				}
			}
			out, ok := r.Outcomes[q.Conflict]
			if !ok || out.Conflict == nil || out.Conflict.Question != q.ID || out.Conflict.Fact != q.Fact {
				fail("%s: conflict %q is not its conflict outcome", q.ID, q.Conflict)
			}
		}
		for _, o := range q.Options {
			where := q.ID + "/" + o.ID
			if o.Next != nil {
				if o.Next.Question != "" {
					if _, ok := c.Question(o.Next.Question); !ok {
						fail("%s: unknown question %q", where, o.Next.Question)
					}
				} else if out, ok := r.Outcomes[o.Next.Outcome]; !ok {
					fail("%s: unknown outcome %q", where, o.Next.Outcome)
				} else if out.Conflict != nil {
					fail("%s: a conflict outcome is reached only through its confirm question", where)
				}
			}
			if o.Fallback != "" {
				if _, ok := r.Guides[o.Fallback]; !ok {
					fail("%s: unknown fallback guide %q", where, o.Fallback)
				}
			}
			if o.When != nil {
				resolveCondition(r, c, *o.When, where)
			}
		}
	}
	state := map[string]int{}
	var visit func(id string)
	visit = func(id string) {
		switch state[id] {
		case 1:
			fail("%s: the questions form a cycle at %q", name, id)
		case 2:
			return
		}
		state[id] = 1
		q, _ := c.Question(id)
		for _, o := range q.Options {
			if o.Next != nil && o.Next.Question != "" {
				visit(o.Next.Question)
			}
		}
		state[id] = 2
	}
	for _, q := range c.Questions {
		visit(q.ID)
	}
}

func resolveCondition(r *Rules, c *Cloud, cond Condition, where string) {
	switch {
	case cond.Answer != "":
		q, ok := c.Question(cond.Answer)
		if !ok {
			fail("%s: condition on unknown question %q", where, cond.Answer)
		}
		var ids []string
		for _, o := range q.Options {
			ids = append(ids, o.ID)
		}
		for _, v := range cond.In {
			if !contains(ids, v) {
				fail("%s: %q is not an option of %s", where, v, q.ID)
			}
		}
	case cond.Fact != "":
		f, ok := r.facts[cond.Fact]
		if !ok {
			fail("%s: condition on unknown fact %q", where, cond.Fact)
		}
		for _, v := range cond.In {
			if !contains(f.Values, v) {
				fail("%s: %q is not a value of %s", where, v, f.ID)
			}
		}
	case cond.Not != nil:
		resolveCondition(r, c, *cond.Not, where)
	default:
		for _, inner := range append(append([]Condition(nil), cond.All...), cond.Any...) {
			resolveCondition(r, c, inner, where)
		}
	}
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
