package rating

import (
	"slices"
	"sort"
)

type place struct {
	level Level
	key   string
}

func Compose(contract Policy, template Policy) (Policy, error) {
	if contract.Currency != template.Currency || contract.Quantum != template.Quantum || contract.Mode != template.Mode ||
		contract.CostBasis != template.CostBasis || contract.Path != template.Path || len(template.Aliases) > 0 || len(template.Sellable) > 0 {
		return Policy{}, ErrInvalid
	}
	made := contract
	made.Eligible = slices.Clone(contract.Eligible)
	made.Aliases, made.Sellable = slices.Clone(contract.Aliases), slices.Clone(contract.Sellable)
	made.Rules = make([]Rule, 0, len(contract.Rules)+len(template.Rules))
	ids := map[string]bool{}
	defined := map[place]bool{}
	for _, spec := range contract.Rules {
		if spec.Source != "" || ids[spec.ID] {
			return Policy{}, ErrInvalid
		}
		ids[spec.ID] = true
		defined[place{spec.Level, spec.Key}] = true
		made.Rules = append(made.Rules, copied(spec, FromContract))
	}
	for _, spec := range template.Rules {
		if spec.Source != "" || ids[spec.ID] || (spec.Level != Group && spec.Level != Default) || len(spec.Includes) > 0 {
			return Policy{}, ErrInvalid
		}
		ids[spec.ID] = true
		if !defined[place{spec.Level, spec.Key}] {
			made.Rules = append(made.Rules, copied(spec, FromTemplate))
		}
	}
	sort.Slice(made.Rules, func(a, b int) bool { return made.Rules[a].ID < made.Rules[b].ID })
	return made, nil
}

func copied(spec Rule, source string) Rule {
	spec.Source = source
	spec.Tiers = slices.Clone(spec.Tiers)
	spec.Discounts = slices.Clone(spec.Discounts)
	spec.BasisClasses = slices.Clone(spec.BasisClasses)
	spec.Includes = slices.Clone(spec.Includes)
	if spec.Formula != nil {
		ref := *spec.Formula
		spec.Formula = &ref
	}
	return spec
}
