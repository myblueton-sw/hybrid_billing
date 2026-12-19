package server

import (
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

type bindingRole string

const (
	roleClass     bindingRole = "class"
	roleSKU       bindingRole = "sku"
	roleService   bindingRole = "service"
	roleGroup     bindingRole = "group"
	roleUsage     bindingRole = "usage"
	roleOutcome   bindingRole = "outcome"
	roleQuantity  bindingRole = "quantity"
	roleCostBasis bindingRole = "cost_basis"
	roleCurrency  bindingRole = "currency"
)

const focusTarget = "focus-1.2-subset"

var usageQuantities = map[string][]string{focusTarget15: {"consumed_quantity", "pricing_quantity"}, focusTarget: {"consumed_quantity", "pricing_quantity"}}

var bindingRoles = []bindingRole{roleClass, roleSKU, roleService, roleGroup, roleUsage, roleOutcome, roleQuantity, roleCostBasis, roleCurrency}

func fillsRole(target normalize.Target, role bindingRole, name string) bool {
	at := slices.IndexFunc(target.Fields, func(f normalize.Field) bool { return f.Name == name })
	if name == "" || at < 0 {
		return false
	}
	field := target.Fields[at]
	switch role {
	case roleClass, roleSKU, roleService, roleGroup, roleUsage, roleOutcome:
		return field.Kind == normalize.Text
	case roleQuantity:
		allowed, declared := usageQuantities[target.ID]
		return field.Kind == normalize.Quantity && (!declared || slices.Contains(allowed, name))
	case roleCostBasis:
		return field.Kind == normalize.Cost && !slices.ContainsFunc(target.Fields, func(other normalize.Field) bool {
			return other.Name != name && other.Kind == normalize.Cost && other.Cost == field.Cost
		})
	case roleCurrency:
		return field.Kind == normalize.Currency && name == target.CostCurrency
	}
	return false
}

func bindingCostField(target normalize.Target, basis string) string {
	for _, field := range target.Fields {
		if string(field.Cost) == basis && fillsRole(target, roleCostBasis, field.Name) {
			return field.Name
		}
	}
	return ""
}

func rolesOf(target normalize.Target, name string) []string {
	roles := []string{}
	for _, role := range bindingRoles {
		if fillsRole(target, role, name) {
			roles = append(roles, string(role))
		}
	}
	return roles
}
