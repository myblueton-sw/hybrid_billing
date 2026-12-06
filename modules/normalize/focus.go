package normalize

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
)

const contractProfile = "synthetic-local-v1"

var (
	contractVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)
	contractSource  = regexp.MustCompile(`^https://github\.com/FinOps-Open-Cost-and-Usage-Spec/FOCUS_Spec/tree/([0-9a-f]{40})/specification/[a-z_/]+$`)
	contractColumn  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
)

var contractCosts = map[string]CostKind{"billed_cost": Billed, "effective_cost": Effective, "list_cost": List, "contracted_cost": Contracted}

var contractUnits = map[Kind]string{Cost: "billing-currency-amount", Quantity: "focus-quantity", Currency: "iso-4217", Time: "rfc3339-instant", Text: "label"}

type contractFile struct {
	Version  string          `json:"version"`
	Revision int             `json:"revision"`
	Profile  string          `json:"profile"`
	Sources  []string        `json:"sources"`
	Fields   []contractField `json:"fields"`
	Checks   []contractCheck `json:"checks"`
}

type contractField struct {
	Source      *string         `json:"source"`
	Name        string          `json:"name"`
	Type        string          `json:"type"`
	Header      *bool           `json:"header"`
	Enum        []string        `json:"enum"`
	NonnullWhen json.RawMessage `json:"nonnull_when"`
	NullWhen    json.RawMessage `json:"null_when"`
	Aggregate   string          `json:"aggregate"`
	Nonnegative *bool           `json:"nonnegative"`
}

type contractCheck struct {
	Product []string        `json:"product"`
	When    json.RawMessage `json:"when"`
}

func TargetFromContract(data []byte, digest string) (Target, error) {
	made, _, err := ContractMapping(data, digest)
	return made, err
}

func ContractMapping(data []byte, digest string) (Target, []Entry, error) {
	sum := sha256.Sum256(data)
	if !validHex(digest, 64) || hex.EncodeToString(sum[:]) != digest {
		return Target{}, nil, ErrDigestMismatch
	}
	var file contractFile
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		if strings.HasPrefix(err.Error(), "json: unknown field") {
			return Target{}, nil, ErrUnknownCheck
		}
		return Target{}, nil, ErrInvalid
	}
	if decoder.More() {
		return Target{}, nil, ErrInvalid
	}
	if !contractVersion.MatchString(file.Version) || file.Revision < 1 || file.Profile != contractProfile || len(file.Sources) != 1 || len(file.Fields) == 0 {
		return Target{}, nil, ErrInvalid
	}
	commit := contractSource.FindStringSubmatch(file.Sources[0])
	if commit == nil {
		return Target{}, nil, ErrInvalid
	}
	stated := Target{ID: "focus-" + file.Version + "-subset", CostCurrency: "billing_currency", PeriodStart: "charge_period_start", PeriodEnd: "charge_period_end",
		BillingStart: "billing_period_start", BillingEnd: "billing_period_end"}
	subset := &Subset{Version: file.Version, Dataset: CostAndUsage, SpecCommit: commit[1], Digest: digest, State: UnverifiedSubset}
	var entries []Entry
	for _, field := range file.Fields {
		kind, cost, err := contractKind(field)
		if err != nil {
			return Target{}, nil, err
		}
		stated.Fields = append(stated.Fields, Field{Name: field.Name, Kind: kind, Cost: cost, Billing: field.Name == "billed_cost" || field.Name == "billing_currency"})
		entries = append(entries, contractEntry(file.Version, field, kind, cost))
	}
	names := map[string]int{}
	for position, field := range stated.Fields {
		if _, twice := names[field.Name]; twice {
			return Target{}, nil, ErrInvalid
		}
		names[field.Name] = position
	}
	for _, field := range file.Fields {
		rule := Rule{Field: field.Name, Enum: field.Enum, NonNegative: field.Nonnegative != nil && *field.Nonnegative}
		var err error
		if rule.Required, err = contractPredicate(field.NonnullWhen, 0); err != nil {
			return Target{}, nil, err
		}
		if rule.Inapplicable, err = contractPredicate(field.NullWhen, 0); err != nil {
			return Target{}, nil, err
		}
		subset.Rules = append(subset.Rules, rule)
	}
	for _, check := range file.Checks {
		if len(check.Product) != 3 {
			return Target{}, nil, ErrUnknownCheck
		}
		when, err := contractPredicate(check.When, 0)
		if err != nil {
			return Target{}, nil, err
		}
		subset.Products = append(subset.Products, Product{Left: check.Product[0], Right: check.Product[1], Result: check.Product[2], When: when})
	}
	stated.Subset = subset
	if _, _, err := compileSubset(stated, names); err != nil {
		return Target{}, nil, err
	}
	return stated, entries, nil
}

func contractKind(field contractField) (Kind, CostKind, error) {
	if !validID(field.Name) || field.Header == nil || field.Source == nil && *field.Header || field.Source != nil && !contractColumn.MatchString(*field.Source) {
		return "", "", ErrInvalid
	}
	switch field.Type {
	case "decimal":
		if field.Aggregate != "sum" && field.Aggregate != "none" {
			return "", "", ErrInvalid
		}
		if cost, known := contractCosts[field.Name]; known {
			if field.Aggregate != "sum" {
				return "", "", ErrInvalid
			}
			return Cost, cost, nil
		}
		return Quantity, "", nil
	case "timestamp":
		return Time, "", nil
	case "string":
		if field.Name == "billing_currency" {
			return Currency, "", nil
		}
		return Text, "", nil
	case "json":
		return Text, "", nil
	}
	return "", "", ErrUnknownCheck
}

func contractEntry(version string, field contractField, kind Kind, cost CostKind) Entry {
	if field.Source == nil {
		return Entry{Field: field.Name, Missing: NotApplicable}
	}
	return Entry{Field: field.Name, Source: *field.Source, SourceKind: kind, SourceCost: cost, Transform: Copy, Meaning: "focus-" + version + "-" + field.Name,
		Unit: contractUnits[kind], Sign: PositiveCharge, SourceRef: "focus-" + version + ":" + *field.Source}
}

func contractPredicate(raw json.RawMessage, depth int) (*Predicate, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if depth > maxPredicateDepth {
		return nil, ErrInvalid
	}
	var shape map[string]json.RawMessage
	if err := json.Unmarshal(raw, &shape); err != nil || len(shape) != 1 {
		return nil, ErrInvalid
	}
	for op, body := range shape {
		switch op {
		case OpAlways:
			var always bool
			if err := strict(body, &always); err != nil {
				return nil, err
			}
			if always {
				return &Predicate{Op: OpAlways}, nil
			}
			return &Predicate{Op: OpNever}, nil
		case OpAll, OpAny, OpNot:
			var items []json.RawMessage
			if op == OpNot {
				items = []json.RawMessage{body}
			} else if err := strict(body, &items); err != nil {
				return nil, err
			}
			made := &Predicate{Op: op}
			for _, item := range items {
				inner, err := contractPredicate(item, depth+1)
				if err != nil {
					return nil, err
				}
				if inner == nil {
					return nil, ErrInvalid
				}
				made.Items = append(made.Items, *inner)
			}
			return made, nil
		case OpIsNull:
			var field string
			if err := strict(body, &field); err != nil {
				return nil, err
			}
			return &Predicate{Op: OpIsNull, Field: field}, nil
		case OpEq, OpIn:
			var pair []json.RawMessage
			var field string
			if err := strict(body, &pair); err != nil || len(pair) != 2 {
				return nil, ErrInvalid
			}
			if err := strict(pair[0], &field); err != nil {
				return nil, err
			}
			if op == OpEq {
				var value string
				if err := strict(pair[1], &value); err != nil {
					return nil, err
				}
				return &Predicate{Op: OpEq, Field: field, Values: []string{value}}, nil
			}
			var values []string
			if err := strict(pair[1], &values); err != nil {
				return nil, err
			}
			return &Predicate{Op: OpIn, Field: field, Values: values}, nil
		}
		return nil, ErrUnknownCheck
	}
	return nil, ErrInvalid
}

func strict(raw json.RawMessage, into any) error {
	if err := json.Unmarshal(raw, into); err != nil {
		return ErrInvalid
	}
	return nil
}
