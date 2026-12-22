package focus

import (
	"encoding/json"
	"math/big"
	"regexp"
	"slices"
	"strings"
)

var custom15 = regexp.MustCompile("^x_[A-Z][a-zA-Z0-9]*$")

type object15 = map[string]any

func keys15(o object15, custom bool, keys ...string) bool {
	if o == nil {
		return false
	}
	for k := range o {
		if !slices.Contains(keys, k) && !(custom && custom15.MatchString(k)) {
			return false
		}
	}
	return true
}

func string15(v any) bool { _, ok := v.(string); return ok }
func number15(v any) bool { _, ok := v.(json.Number); return ok }
func ratio15(v any) bool {
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	x, ok := new(big.Rat).SetString(n.String())
	return ok && x.Sign() >= 0 && x.Cmp(big.NewRat(1, 1)) <= 0
}

func list15(v any, check func(object15) bool) bool {
	items, ok := v.([]any)
	if !ok || len(items) == 0 {
		return false
	}
	for _, x := range items {
		o, ok := x.(object15)
		if !ok || !check(o) {
			return false
		}
	}
	return true
}

func nested15(name, raw string) bool {
	switch name {
	case "AllocatedMethodDetails", "CommitmentProgramEligibilityDetails", "ContractApplied", "RequesterDetails", "ContractCommitmentApplicability", "SkuPriceEligibility":
	default:
		return true
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return false
	}
	o, _ := v.(object15)
	switch name {
	case "RequesterDetails":
		return list15(v, requester15)
	case "AllocatedMethodDetails":
		return keys15(o, true, "Elements") && list15(o["Elements"], func(e object15) bool {
			q, u := e["UsageQuantity"], e["UsageUnit"]
			return keys15(e, true, "AllocatedRatio", "UsageUnit", "UsageQuantity") && ratio15(e["AllocatedRatio"]) && (u == nil || string15(u)) && (q == nil || number15(q) && string15(u))
		})
	case "CommitmentProgramEligibilityDetails":
		return keys15(o, true, "CommitmentPrograms") && list15(o["CommitmentPrograms"], func(e object15) bool { return keys15(e, true, "ProgramType") && string15(e["ProgramType"]) })
	case "ContractApplied":
		return keys15(o, true, "Elements") && list15(o["Elements"], applied15)
	default:
		return scope15(o, name == "ContractCommitmentApplicability")
	}
}

func requester15(e object15) bool {
	k, ok := e["key"].(string)
	o, _ := e["value"].(object15)
	if !ok || !keys15(e, false, "key", "value") || k != "Principal" && k != "Credential" && !custom15.MatchString(k) || len(o) == 0 {
		return false
	}
	for name, v := range o {
		switch name {
		case "Type", "Name", "Email":
			if !string15(v) {
				return false
			}
		default:
			if !custom15.MatchString(name) || v == nil {
				return false
			}
		}
	}
	return true
}

func applied15(e object15) bool {
	const cost = "ContractCommitmentAppliedCost"
	const quantity = "ContractCommitmentAppliedQuantity"
	const unit = "ContractCommitmentAppliedUnit"
	if !keys15(e, true, "ContractId", "ContractCommitmentId", cost, quantity, unit) || !string15(e["ContractId"]) || !string15(e["ContractCommitmentId"]) {
		return false
	}
	c, q, u := e[cost], e[quantity], e[unit]
	return number15(c) && q == nil && u == nil || c == nil && number15(q) && string15(u)
}

func applicability15(o object15, allowed bool) bool {
	v, exists := o["Applicability"]
	if !exists {
		return true
	}
	a, _ := v.(object15)
	if !allowed || !keys15(a, false, "Cost", "Usage") {
		return false
	}
	for _, n := range a {
		if !ratio15(n) {
			return false
		}
	}
	return true
}

func scope15(o object15, contract bool) bool {
	if !keys15(o, true, "IsGlobalScope", "IsComplexScope", "Applicability", "InclusionOperator", "Inclusions", "ExclusionOperator", "Exclusions") || !applicability15(o, contract) {
		return false
	}
	special := false
	for _, k := range []string{"IsGlobalScope", "IsComplexScope"} {
		if v, exists := o[k]; exists {
			b, ok := v.(bool)
			if !ok || special && b {
				return false
			}
			special = special || b
		}
	}
	for _, prefix := range []string{"Inclusion", "Exclusion"} {
		op, hasOp := o[prefix+"Operator"]
		items, hasItems := o[prefix+"s"]
		if prefix == "Inclusion" && special {
			a, ok := items.([]any)
			if hasOp || hasItems && (!ok || len(a) != 0) {
				return false
			}
			continue
		}
		if hasOp && op != "And" && op != "Or" {
			return false
		}
		if !hasItems && prefix == "Exclusion" {
			continue
		}
		if !hasOp || !list15(items, func(e object15) bool { return rule15(e, contract) }) {
			return false
		}
	}
	return true
}

func rule15(e object15, contract bool) bool {
	if !keys15(e, false, "Dimension", "Operator", "Values", "Applicability") || !string15(e["Dimension"]) || !applicability15(e, contract) {
		return false
	}
	op, _ := e["Operator"].(string)
	values, _ := e["Values"].([]any)
	if len(values) == 0 {
		return false
	}
	switch op {
	case "Exists", "DoesNotExist":
		return len(values) == 1 && values[0] == "*"
	case "In", "NotIn", "StartsWith", "NotStartsWith", "Contains", "NotContains", "EndsWith":
	default:
		return false
	}
	for _, v := range values {
		if !string15(v) || v == "*" && (len(values) != 1 || op != "In" && op != "Contains") {
			return false
		}
	}
	return true
}
