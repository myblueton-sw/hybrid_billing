package rating

func includes(spec Rule) bool {
	if len(spec.Includes) > 0 && spec.Type != Flat {
		return false
	}
	for _, each := range spec.Includes {
		if (each.Level != SKU && each.Level != Service) || !validID(each.Key) {
			return false
		}
	}
	return true
}

func (c *Compiled) include() error {
	c.included = map[Inclusion]*rule{}
	for _, held := range c.rules {
		for _, each := range held.spec.Includes {
			if c.included[each] != nil {
				return ErrInclusionOverlap
			}
			c.included[each] = held
		}
	}
	for _, held := range c.rules {
		if found := c.included[Inclusion{Level: held.spec.Level, Key: held.spec.Key}]; found != nil && found != held {
			return ErrInclusionOverlap
		}
	}
	return nil
}

func (c *Compiled) inclusion(line Line) *rule {
	if found := c.included[Inclusion{Level: SKU, Key: line.SKU}]; line.SKU != "" && found != nil {
		return found
	}
	if found := c.included[Inclusion{Level: Service, Key: line.Service}]; line.Service != "" && found != nil {
		return found
	}
	return nil
}
