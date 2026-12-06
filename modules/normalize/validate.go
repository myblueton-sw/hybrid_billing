package normalize

import (
	"encoding/json"
	"fmt"
	"math/big"
)

const (
	UnverifiedSubset = "unverified_subset"
	SubsetConformant = "subset_conformant"
	CostAndUsage     = "cost_and_usage"

	EnumValue         = "enum_value"
	NegativeValue     = "negative_value"
	RequiredValue     = "required_value"
	InapplicableValue = "inapplicable_value"
	ProductDiffers    = "product_differs"
)

var (
	ErrDigestMismatch = fmt.Errorf("%w: digest_mismatch", ErrRejected)
	ErrUnknownCheck   = fmt.Errorf("%w: unknown_check", ErrRejected)
	ErrVerifiedClaim  = fmt.Errorf("%w: verified_claim", ErrRejected)
)

const (
	OpAlways = "always"
	OpNever  = "never"
	OpAll    = "all"
	OpAny    = "any"
	OpNot    = "not"
	OpIsNull = "is_null"
	OpEq     = "eq"
	OpIn     = "in"
)

const maxPredicateDepth = 8

type Predicate struct {
	Op     string
	Field  string      `json:",omitempty"`
	Values []string    `json:",omitempty"`
	Items  []Predicate `json:",omitempty"`
}

type Rule struct {
	Field        string
	Enum         []string   `json:",omitempty"`
	NonNegative  bool       `json:",omitempty"`
	Required     *Predicate `json:",omitempty"`
	Inapplicable *Predicate `json:",omitempty"`
}

type Product struct {
	Left   string
	Right  string
	Result string
	When   *Predicate `json:",omitempty"`
}

type Subset struct {
	Version    string
	Dataset    string
	SpecCommit string
	Digest     string
	State      string
	Rules      []Rule
	Products   []Product `json:",omitempty"`
}

func FormatAccepted(result string) bool { return result == Conformant || result == SubsetConformant }

func validHex(text string, size int) bool {
	if len(text) != size {
		return false
	}
	for index := 0; index < len(text); index++ {
		c := text[index]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func checkPredicate(p Predicate, index map[string]int, depth int) error {
	if depth > maxPredicateDepth {
		return ErrInvalid
	}
	known := func(name string) bool { _, found := index[name]; return found }
	switch p.Op {
	case OpAlways, OpNever:
		if p.Field != "" || p.Values != nil || p.Items != nil {
			return ErrInvalid
		}
	case OpAll, OpAny, OpNot:
		if p.Field != "" || p.Values != nil || len(p.Items) == 0 || len(p.Items) > 16 || p.Op == OpNot && len(p.Items) != 1 {
			return ErrInvalid
		}
		for _, item := range p.Items {
			if err := checkPredicate(item, index, depth+1); err != nil {
				return err
			}
		}
	case OpIsNull:
		if !known(p.Field) || p.Values != nil || p.Items != nil {
			return ErrInvalid
		}
	case OpEq, OpIn:
		if !known(p.Field) || p.Items != nil || len(p.Values) == 0 || p.Op == OpEq && len(p.Values) != 1 {
			return ErrInvalid
		}
	default:
		return ErrUnknownCheck
	}
	return nil
}

type compiledRule struct {
	field        int
	enum         map[string]bool
	nonNegative  bool
	required     *Predicate
	inapplicable *Predicate
}

type compiledProduct struct {
	left, right, result int
	when                *Predicate
}

type subsetIndex struct {
	rules    []compiledRule
	products []compiledProduct
}

func compileSubset(stated Target, index map[string]int) (*subsetIndex, string, error) {
	s := stated.Subset
	if s.State != UnverifiedSubset {
		return nil, "", ErrVerifiedClaim
	}
	if !validID(s.Version) || s.Dataset != CostAndUsage || !validHex(s.SpecCommit, 40) || !validHex(s.Digest, 64) || len(s.Rules) == 0 {
		return nil, "", ErrInvalid
	}
	numeric := func(name string) (int, bool) {
		position, found := index[name]
		return position, found && stated.Fields[position].Kind.numeric()
	}
	made := &subsetIndex{}
	ruled := map[string]bool{}
	for _, rule := range s.Rules {
		position, found := index[rule.Field]
		if !found || ruled[rule.Field] {
			return nil, "", ErrInvalid
		}
		ruled[rule.Field] = true
		compiled := compiledRule{field: position, nonNegative: rule.NonNegative, required: rule.Required, inapplicable: rule.Inapplicable}
		if rule.NonNegative && !stated.Fields[position].Kind.numeric() {
			return nil, "", ErrInvalid
		}
		if rule.Enum != nil {
			compiled.enum = map[string]bool{}
			for _, value := range rule.Enum {
				if value == "" || compiled.enum[value] {
					return nil, "", ErrInvalid
				}
				compiled.enum[value] = true
			}
			if len(compiled.enum) == 0 {
				return nil, "", ErrInvalid
			}
		}
		for _, p := range []*Predicate{rule.Required, rule.Inapplicable} {
			if p == nil {
				continue
			}
			if err := checkPredicate(*p, index, 0); err != nil {
				return nil, "", err
			}
		}
		made.rules = append(made.rules, compiled)
	}
	for _, product := range s.Products {
		left, okLeft := numeric(product.Left)
		right, okRight := numeric(product.Right)
		result, okResult := numeric(product.Result)
		if !okLeft || !okRight || !okResult {
			return nil, "", ErrInvalid
		}
		if product.When != nil {
			if err := checkPredicate(*product.When, index, 0); err != nil {
				return nil, "", err
			}
		}
		made.products = append(made.products, compiledProduct{left: left, right: right, result: result, when: product.When})
	}
	encoded, err := json.Marshal(s)
	if err != nil {
		return nil, "", ErrInvalid
	}
	return made, string(encoded), nil
}

func holds(p *Predicate, aim *target, cells []OutCell) bool {
	if p == nil {
		return false
	}
	present := func(name string) (string, bool) {
		cell := cells[aim.index[name]]
		return cell.Text, cell.State == Value
	}
	switch p.Op {
	case OpAlways:
		return true
	case OpAll:
		for index := range p.Items {
			if !holds(&p.Items[index], aim, cells) {
				return false
			}
		}
		return true
	case OpAny:
		for index := range p.Items {
			if holds(&p.Items[index], aim, cells) {
				return true
			}
		}
		return false
	case OpNot:
		return !holds(&p.Items[0], aim, cells)
	case OpIsNull:
		_, found := present(p.Field)
		return !found
	case OpEq, OpIn:
		text, found := present(p.Field)
		if !found {
			return false
		}
		for _, value := range p.Values {
			if text == value {
				return true
			}
		}
	}
	return false
}

func checkSubsetRow(aim *target, made *record, note func(field, rank int, code string)) {
	checks := aim.subset
	for _, rule := range checks.rules {
		cell := made.cells[rule.field]
		present := cell.State == Value
		if present && rule.enum != nil && !rule.enum[cell.Text] {
			note(rule.field, 7, EnumValue)
		}
		if value := made.numbers[rule.field]; rule.nonNegative && value != nil && value.coefficient.Sign() < 0 {
			note(rule.field, 8, NegativeValue)
		}
		if !present && holds(rule.required, aim, made.cells) {
			note(rule.field, 9, RequiredValue)
		}
		if present && holds(rule.inapplicable, aim, made.cells) {
			note(rule.field, 10, InapplicableValue)
		}
	}
	for _, product := range checks.products {
		left, right := made.numbers[product.left], made.numbers[product.right]
		if left == nil || right == nil || product.when != nil && !holds(product.when, aim, made.cells) {
			continue
		}
		result := made.numbers[product.result]
		if result == nil {
			if made.cells[product.result].State != Value {
				note(product.result, 11, ProductDiffers)
			}
			continue
		}
		multiplied := &number{coefficient: new(big.Int).Mul(left.coefficient, right.coefficient), scale: left.scale + right.scale}
		if !multiplied.equals(result) {
			note(product.result, 11, ProductDiffers)
		}
	}
}
