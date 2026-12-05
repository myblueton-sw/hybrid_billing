package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func TestPricingPolicyJSONRefusesAmbiguityAndMissingTerms(t *testing.T) {
	valid := policySpecText(t, policyHTTPSpec())
	for name, raw := range map[string]string{
		"duplicate":             strings.Replace(valid, `"Mode":"synthetic"`, `"Mode":"synthetic","Mode":"synthetic"`, 1),
		"case":                  strings.Replace(valid, `"Mode":"synthetic"`, `"mode":"synthetic"`, 1),
		"case-alias":            strings.Replace(valid, `"Mode":"synthetic"`, `"Mode":"synthetic","mode":"synthetic"`, 1),
		"unknown":               strings.Replace(valid, `"Mode":"synthetic"`, `"Mode":"synthetic","extra":1`, 1),
		"nested-duplicate":      strings.Replace(valid, `"Lines":1000`, `"Lines":1000,"Lines":1000`, 1),
		"nested-case":           strings.Replace(valid, `"Lines":1000`, `"lines":1000`, 1),
		"fractional-integer":    strings.Replace(valid, `"Lines":1000`, `"Lines":1000.0`, 1),
		"exponent-integer":      strings.Replace(valid, `"Lines":1000`, `"Lines":1e3`, 1),
		"string-integer":        strings.Replace(valid, `"Lines":1000`, `"Lines":"1000"`, 1),
		"overflow-integer":      strings.Replace(valid, `"Lines":1000`, `"Lines":99999999999999999999999`, 1),
		"null":                  strings.Replace(valid, `"Discounts":[]`, `"Discounts":null`, 1),
		"missing-mode":          strings.Replace(valid, `"Mode":"synthetic",`, "", 1),
		"missing-interval":      strings.Replace(valid, `"From":"2026-10-01T00:00:00Z",`, "", 1),
		"missing-customer":      strings.Replace(valid, `"Customer":"sample-le-north",`, "", 1),
		"missing-profile-bound": strings.Replace(valid, `"InputScale":4,`, "", 1),
		"foreign-workspace":     strings.Replace(valid, `"Workspace":"`+SampleWorkspace+`"`, `"Workspace":"other"`, 1),
		"trailing":              valid + `{}`,
		"null-root":             "null",
		"over-limit":            strings.Repeat(" ", pricingPolicyFieldBytes) + valid,
		"invalid-utf8":          strings.Replace(valid, "synthetic", "synthetic"+string([]byte{0xff}), 1),
		"high-surrogate":        strings.Replace(valid, "synthetic", `synthetic\ud800`, 1),
		"low-surrogate":         strings.Replace(valid, "synthetic", `synthetic\udfff`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			if raw == valid {
				t.Fatal("fixture did not change input")
			}
			if _, err := parsePricingSpec(raw, SampleWorkspace, nil); err == nil {
				t.Fatal("invalid spec accepted")
			}
		})
	}
	if _, err := parsePricingSpec(valid, SampleWorkspace, nil); err != nil {
		t.Fatal(err)
	}
}

func TestPricingPolicyJSONOptionalFieldsAndInspectExpansion(t *testing.T) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(policySpecText(t, policyHTTPSpec())), &payload); err != nil {
		t.Fatal(err)
	}
	policy := payload["Policy"].(map[string]any)
	policy["Rules"] = []map[string]any{{"ID": "pass", "Level": "default", "Type": "pass_through"}}
	body, _ := json.Marshal(payload)
	parsed, err := parsePricingSpec(string(body), SampleWorkspace, nil)
	if err != nil {
		t.Fatal("valid optional zero fields refused", err)
	}
	if len(parsed.Policy.Rules) != 1 || parsed.Policy.Rules[0].Rate != "" || parsed.Policy.Rules[0].Price.Per != 0 {
		t.Fatal("optional pricing defaults invented")
	}
	rules := []map[string]any{}
	for i := 0; i < 19; i++ {
		rules = append(rules, map[string]any{"ID": fmt.Sprintf("r%d", i), "Level": "sku", "Key": fmt.Sprintf("sku%d", i), "Type": "pass_through"})
	}
	rules = append(rules, map[string]any{"ID": "pass", "Level": "default", "Type": "pass_through"})
	policy["Rules"] = rules
	body, _ = json.Marshal(payload)
	if len(body) >= pricingPolicyFieldBytes {
		t.Fatal("input expansion fixture already too large")
	}
	var expanded pricingpolicy.Spec
	if err := json.Unmarshal(body, &expanded); err != nil {
		t.Fatal(err)
	}
	if err := pricingpolicy.ValidateSpec(expanded); err != nil {
		t.Fatal("expansion fixture has invalid pricing", err)
	}
	if _, err := pricingSpecJSON(expanded); err == nil {
		t.Fatal("fixture does not expand past output bound")
	}
	if _, err := parsePricingSpec(string(body), SampleWorkspace, nil); err == nil {
		t.Fatal("uninspectable expanded spec admitted")
	}
}

func TestPricingPolicyUnicodeEscapes(t *testing.T) {
	for _, raw := range []string{`"\ud800"`, `"\udfff"`, `"\ud800\u0041"`, `"\ud800\ud800"`, `"\u12"`, `"\uxxxx"`} {
		if pricingJSONUnicode(raw) {
			t.Fatal("lossy Unicode accepted", raw)
		}
	}
	for _, raw := range []string{`"\ud83d\ude00"`, `"\\ud800"`, `"\u0041"`, `"한글"`, `"العربية"`} {
		if !pricingJSONUnicode(raw) {
			t.Fatal("valid Unicode refused", raw)
		}
	}
}

func TestPricingPolicyRefusesASubmittedSourceAndTakesTheContractLevel(t *testing.T) {
	for _, source := range []string{rating.FromContract, rating.FromTemplate} {
		labelled := policyHTTPSpec()
		labelled.Policy.Rules[0].Source = source
		if _, err := parsePricingSpec(policySpecText(t, labelled), SampleWorkspace, nil); !errors.Is(err, pricingpolicy.ErrInvalid) {
			t.Fatalf("a submitted source %q: %v", source, err)
		}
	}
	f, maker, _, spec, _ := policyHTTPWorld(t)
	labelled := policyHTTPSpec()
	labelled.Policy.Rules[0].Source = rating.FromTemplate
	sourced := policySpecText(t, labelled)
	f.code(t, "prepare with a source", policyRead(f, maker, "prepare", "sourced-policy", map[string]string{"spec": sourced}), 422, string(commands.InvalidRequest))
	prepared := policyRead(f, maker, "prepare", "sourced-policy", map[string]string{"spec": spec})
	if prepared.status != 200 {
		t.Fatal(prepared.raw)
	}
	f.code(t, "propose with a source", f.runWith(maker, prepared.body["result_revision"].(string), "pricing_policy.propose", "sourced-policy", policyProposalFields(prepared, sourced)), 422, string(commands.InvalidRequest))
	if _, err := f.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "sourced-policy"); !errors.Is(err, pricingpolicy.ErrNotFound) {
		t.Fatal("a sourced proposal stored", err)
	}
	contract := policyHTTPSpec()
	contract.Policy.Rules = append(contract.Policy.Rules, rating.Rule{ID: "whole", Level: rating.Contract, Type: rating.Markup, Rate: "0.1"})
	text := policySpecText(t, contract)
	prepared = policyRead(f, maker, "prepare", "contract-policy", map[string]string{"spec": text})
	if prepared.status != 200 {
		t.Fatal(prepared.raw)
	}
	f.ok(t, "a contract-level rule proposed", f.runWith(maker, prepared.body["result_revision"].(string), "pricing_policy.propose", "contract-policy", policyProposalFields(prepared, text)), pricingpolicy.Pending, "")
}

func TestPricingPolicyRefusesABasisFeeUntilCapture(t *testing.T) {
	fee := policyHTTPSpec()
	fee.Policy.Path, fee.Policy.Eligible = rating.Direct, nil
	fee.Policy.Rules = []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.CSPUsage}}}
	classes := policyHTTPSpec()
	classes.Policy.Rules[0].BasisClasses = []rating.Class{rating.CSPUsage}
	for name, spec := range map[string]pricingpolicy.Spec{"a basis fee": fee, "basis classes": classes} {
		if _, err := parsePricingSpec(policySpecText(t, spec), SampleWorkspace, nil); !errors.Is(err, pricingpolicy.ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	f, maker, _, spec, _ := policyHTTPWorld(t)
	text := policySpecText(t, fee)
	f.code(t, "prepare with a basis fee", policyRead(f, maker, "prepare", "fee-policy", map[string]string{"spec": text}), 422, string(commands.InvalidRequest))
	prepared := policyRead(f, maker, "prepare", "fee-policy", map[string]string{"spec": spec})
	if prepared.status != 200 {
		t.Fatal(prepared.raw)
	}
	f.code(t, "propose with a basis fee", f.runWith(maker, prepared.body["result_revision"].(string), "pricing_policy.propose", "fee-policy", policyProposalFields(prepared, text)), 422, string(commands.InvalidRequest))
	if _, err := f.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "fee-policy"); !errors.Is(err, pricingpolicy.ErrNotFound) {
		t.Fatal("a basis fee proposal stored", err)
	}
}

func TestPricingPolicyRefusesInclusionsUntilCapture(t *testing.T) {
	included := policyHTTPSpec()
	included.Policy.Rules = append(included.Policy.Rules, rating.Rule{ID: "rack", Level: rating.Contract, Type: rating.Flat, Amount: "500", Includes: []rating.Inclusion{{Level: rating.Service, Key: "power"}}})
	if _, err := parsePricingSpec(policySpecText(t, included), SampleWorkspace, nil); !errors.Is(err, pricingpolicy.ErrInvalid) {
		t.Fatalf("inclusions: %v", err)
	}
	f, maker, _, spec, _ := policyHTTPWorld(t)
	text := policySpecText(t, included)
	f.code(t, "prepare with inclusions", policyRead(f, maker, "prepare", "rack-policy", map[string]string{"spec": text}), 422, string(commands.InvalidRequest))
	prepared := policyRead(f, maker, "prepare", "rack-policy", map[string]string{"spec": spec})
	if prepared.status != 200 {
		t.Fatal(prepared.raw)
	}
	f.code(t, "propose with inclusions", f.runWith(maker, prepared.body["result_revision"].(string), "pricing_policy.propose", "rack-policy", policyProposalFields(prepared, text)), 422, string(commands.InvalidRequest))
	if _, err := f.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "rack-policy"); !errors.Is(err, pricingpolicy.ErrNotFound) {
		t.Fatal("a proposal with inclusions stored", err)
	}
}

func TestPricingPolicyRefusesAliasesAndOutcomesUntilCapture(t *testing.T) {
	aliases := policyHTTPSpec()
	aliases.Policy.Aliases = []rating.Alias{{Alias: "gpt-latest", Key: "gpt-4o"}}
	sellable := policyHTTPSpec()
	sellable.Policy.Sellable = []string{"succeeded"}
	for name, spec := range map[string]pricingpolicy.Spec{"aliases": aliases, "sellable outcomes": sellable} {
		if _, err := parsePricingSpec(policySpecText(t, spec), SampleWorkspace, nil); !errors.Is(err, pricingpolicy.ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	f, maker, _, spec, _ := policyHTTPWorld(t)
	prepared := policyRead(f, maker, "prepare", "alias-policy", map[string]string{"spec": spec})
	if prepared.status != 200 {
		t.Fatal(prepared.raw)
	}
	for name, value := range map[string]pricingpolicy.Spec{"aliases": aliases, "sellable outcomes": sellable} {
		text := policySpecText(t, value)
		f.code(t, "prepare with "+name, policyRead(f, maker, "prepare", "alias-policy", map[string]string{"spec": text}), 422, string(commands.InvalidRequest))
		f.code(t, "propose with "+name, f.runWith(maker, prepared.body["result_revision"].(string), "pricing_policy.propose", "alias-policy", policyProposalFields(prepared, text)), 422, string(commands.InvalidRequest))
	}
	if _, err := f.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "alias-policy"); !errors.Is(err, pricingpolicy.ErrNotFound) {
		t.Fatal("a proposal with aliases or outcomes stored", err)
	}
}

func TestPricingPolicyRefusesPriceWindowsUntilCapture(t *testing.T) {
	from, to := policyHTTPSpec(), policyHTTPSpec()
	from.Policy.Rules[0].From = "2026-10-01"
	to.Policy.Rules[0].To = "2026-11-01"
	f, maker, _, spec, _ := policyHTTPWorld(t)
	prepared := policyRead(f, maker, "prepare", "window-policy", map[string]string{"spec": spec})
	if prepared.status != 200 {
		t.Fatal(prepared.raw)
	}
	for name, value := range map[string]pricingpolicy.Spec{"a window start": from, "a window end": to} {
		text := policySpecText(t, value)
		if _, err := parsePricingSpec(text, SampleWorkspace, nil); !errors.Is(err, pricingpolicy.ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
		f.code(t, "prepare with "+name, policyRead(f, maker, "prepare", "window-policy", map[string]string{"spec": text}), 422, string(commands.InvalidRequest))
		f.code(t, "propose with "+name, f.runWith(maker, prepared.body["result_revision"].(string), "pricing_policy.propose", "window-policy", policyProposalFields(prepared, text)), 422, string(commands.InvalidRequest))
	}
	if _, err := f.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "window-policy"); !errors.Is(err, pricingpolicy.ErrNotFound) {
		t.Fatal("a proposal with windows stored", err)
	}
}

func TestPricingPolicyRefusesPoolShares(t *testing.T) {
	fee := policyHTTPSpec()
	fee.Policy.Path, fee.Policy.Eligible = rating.Direct, nil
	fee.Policy.Rules = []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.PoolShare}}}
	classes := policyHTTPSpec()
	classes.Policy.Rules[0].BasisClasses = []rating.Class{rating.PoolShare}
	eligible := policyHTTPSpec()
	eligible.Policy.Eligible = append(eligible.Policy.Eligible, rating.PoolShare)
	for name, spec := range map[string]pricingpolicy.Spec{"a basis fee on pool shares": fee, "pool share basis classes": classes, "pool shares eligible": eligible} {
		if _, err := parsePricingSpec(policySpecText(t, spec), SampleWorkspace, nil); !errors.Is(err, pricingpolicy.ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
