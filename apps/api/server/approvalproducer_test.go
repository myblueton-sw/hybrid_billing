package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func candidateFixture() chargeInput {
	return chargeInput{SourceMode: "synthetic", Workspace: "workspace", ID: "run", Customer: "customer", Entity: "entity", From: "2026-10-01", To: "2026-10-31",
		Sources: []chargeSource{{ID: "source", Revision: "v1", Digest: strings.Repeat("a", 64)}},
		Profile: decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 60},
		Limits:  rating.Limits{Rules: 8, Tiers: 4, Discounts: 3, Lines: 50, Intermediate: 60},
		Policy: rating.Policy{ID: "policy", Version: "1", Currency: "USD", CostBasis: rating.Billed, Quantum: "0.01", Mode: "half_even", Path: rating.Resale,
			Eligible: []rating.Class{rating.CSPUsage}, Rules: []rating.Rule{{ID: "default", Level: rating.Default, Type: rating.PassThrough}}},
		Lines: []rating.Line{{ID: "one", Class: rating.CSPUsage, Cost: "10.25", Currency: "USD"}, {ID: "two", Class: rating.CSPUsage, Cost: "4.75", Currency: "USD"}}}
}

func TestChargeCandidateComputedAndIsolated(t *testing.T) {
	var store chargeCandidates
	in := candidateFixture()
	made, err := store.capture(in)
	if err != nil {
		t.Fatal(err)
	}
	result := made.Envelope.Result
	if result.Total != "15" || result.Currency != "USD" || result.ProfileID != "synthetic" || result.ProfileRevision != "1" || result.Algorithm != rating.Algorithm || len(result.Charges) != 2 {
		t.Fatalf("unexpected literal result: %+v", result)
	}
	if result.Charges[0].Amount != "10.25" || result.Charges[1].Amount != "4.75" {
		t.Fatal("charge values changed")
	}
	repeated, err := store.capture(in)
	if err != nil || !reflect.DeepEqual(made, repeated) {
		t.Fatal("identical replay changed", err)
	}
	in.Lines[0].Cost = "99"
	in.Policy.Rules[0].ID = "mutated"
	made.Envelope.Input.Sources[0].Digest = strings.Repeat("b", 64)
	made.Envelope.Result.Charges[0].Amount = "99"
	made.Envelope.Result.Traces[0].Steps[0].Name = "mutated"
	stored, err := store.read("workspace", "run")
	if err != nil || !reflect.DeepEqual(stored, repeated) {
		t.Fatal("alias mutated stored evidence", err)
	}
	if _, err := store.read("foreign", "run"); !errors.Is(err, errCandidateMissing) {
		t.Fatal("foreign read", err)
	}
	foreign := candidateFixture()
	foreign.Workspace = "foreign"
	other, err := store.capture(foreign)
	if err != nil || other.Digest == repeated.Digest {
		t.Fatal("workspace not digest-bound", err)
	}
}

func TestChargeCandidateBindingAndConflict(t *testing.T) {
	for name, change := range map[string]func(*chargeInput){
		"customer":        func(in *chargeInput) { in.Customer = "another" },
		"entity":          func(in *chargeInput) { in.Entity = "another" },
		"period":          func(in *chargeInput) { in.To = "2026-11-01" },
		"source revision": func(in *chargeInput) { in.Sources[0].Revision = "v2" },
		"source digest":   func(in *chargeInput) { in.Sources[0].Digest = strings.Repeat("b", 64) },
		"policy revision": func(in *chargeInput) { in.Policy.Version = "2" },
		"profile":         func(in *chargeInput) { in.Profile.Revision = "2" },
		"line":            func(in *chargeInput) { in.Lines[0].Cost = "10.26" },
		"order":           func(in *chargeInput) { in.Lines[0], in.Lines[1] = in.Lines[1], in.Lines[0] },
	} {
		t.Run(name, func(t *testing.T) {
			var first, second chargeCandidates
			before, err := first.capture(candidateFixture())
			if err != nil {
				t.Fatal(err)
			}
			changed := candidateFixture()
			change(&changed)
			if _, err := first.capture(changed); !errors.Is(err, errCandidateConflict) {
				t.Fatal("changed immutable identity accepted", err)
			}
			after, err := second.capture(changed)
			if err != nil || before.Digest == after.Digest {
				t.Fatal("changed input not bound", err)
			}
		})
	}
}

func TestChargeCandidateInvalidInputs(t *testing.T) {
	for name, change := range map[string]func(*chargeInput){
		"workspace":        func(in *chargeInput) { in.Workspace = "" },
		"date":             func(in *chargeInput) { in.From = "2026-02-30" },
		"reversed":         func(in *chargeInput) { in.To = "2026-09-30" },
		"source":           func(in *chargeInput) { in.Sources = nil },
		"duplicate source": func(in *chargeInput) { in.Sources = append(in.Sources, in.Sources[0]) },
		"digest":           func(in *chargeInput) { in.Sources[0].Digest = strings.Repeat("A", 64) },
		"utf8":             func(in *chargeInput) { in.Lines[0].SKU = string([]byte{255}) },
		"huge profile":     func(in *chargeInput) { in.Profile.InputScale = 1000000000 },
		"huge limit":       func(in *chargeInput) { in.Limits.Intermediate = 1000000000 },
		"lines":            func(in *chargeInput) { in.Lines = make([]rating.Line, 1001) },
		"oversize":         func(in *chargeInput) { in.Lines[0].SKU = strings.Repeat("x", candidateBytes) },
		"computation":      func(in *chargeInput) { in.Policy.Rules[0].Type = "invalid" },
	} {
		t.Run(name, func(t *testing.T) {
			var store chargeCandidates
			in := candidateFixture()
			change(&in)
			if _, err := store.capture(in); err == nil {
				t.Fatal("invalid input accepted")
			}
			if len(store.records) != 0 {
				t.Fatal("failed capture published a record")
			}
			if _, err := store.capture(candidateFixture()); err != nil {
				t.Fatal("failure reserved identity", err)
			}
		})
	}
}

func TestChargeCandidateCapacityAndConcurrency(t *testing.T) {
	var store chargeCandidates
	in := candidateFixture()
	made, err := store.capture(in)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < 1000; i++ {
		store.records[[2]string{"reserved", string(rune(i))}] = chargeRecord{}
	}
	if replay, err := store.capture(in); err != nil || replay.Digest != made.Digest {
		t.Fatal("capacity blocked replay", err)
	}
	in.ID = "next"
	if _, err := store.capture(in); !errors.Is(err, errCandidateLimit) {
		t.Fatal("capacity bypassed", err)
	}
	var concurrent chargeCandidates
	var group sync.WaitGroup
	results := make(chan error, 20)
	for i := 0; i < 20; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			in := candidateFixture()
			in.Customer = "a"
			if i%2 == 1 {
				in.Customer = "b"
			}
			_, err := concurrent.capture(in)
			results <- err
		}(i)
	}
	group.Wait()
	close(results)
	succeeded, conflicts := 0, 0
	for err := range results {
		if err == nil {
			succeeded++
		} else if errors.Is(err, errCandidateConflict) {
			conflicts++
		} else {
			t.Fatal(err)
		}
	}
	if succeeded != 10 || conflicts != 10 || len(concurrent.records) != 1 {
		t.Fatalf("non-atomic capture: %d %d", succeeded, conflicts)
	}
}

func TestChargeCandidatePreservesExclusion(t *testing.T) {
	var store chargeCandidates
	in := candidateFixture()
	in.Lines[0].Class = rating.Other
	made, err := store.capture(in)
	if err != nil {
		t.Fatal(err)
	}
	result := made.Envelope.Result
	if result.Total != "4.75" || len(result.Excluded) != 1 || result.Excluded[0].Line != "one" || result.Excluded[0].Reason != rating.ClassNotEligible {
		t.Fatalf("excluded source concealed: %+v", result)
	}
}

func TestChargeCandidatePreservesHeldRule(t *testing.T) {
	var store chargeCandidates
	in := candidateFixture()
	in.Lines[0].Cost = ""
	made, err := store.capture(in)
	if err != nil {
		t.Fatal(err)
	}
	result := made.Envelope.Result
	if result.Total != "0" || result.NoRuleHeld || len(result.Excluded) != 2 || len(result.Traces) != 1 || result.Excluded[0].Reason != rating.CostNotKnown || result.Excluded[1].Reason != rating.RuleHeld {
		t.Fatalf("held calculation concealed: %+v", result)
	}
}

func TestChargeCandidateDigestContract(t *testing.T) {
	var store chargeCandidates
	made, err := store.capture(candidateFixture())
	if err != nil {
		t.Fatal(err)
	}
	if made.Envelope.Schema != "hb_charge_candidate_v5" {
		t.Fatal("digest schema changed")
	}
	encoded, err := json.Marshal(made.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	expected := sha256.Sum256(encoded)
	if made.Digest != hex.EncodeToString(expected[:]) {
		t.Fatal("digest excludes or changes complete envelope")
	}
	made.Envelope.Result.Total = "16"
	changed, err := json.Marshal(made.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	other := sha256.Sum256(changed)
	if made.Digest == hex.EncodeToString(other[:]) {
		t.Fatal("computed result is not digest bound")
	}
}

func TestChargeCandidateOutputBound(t *testing.T) {
	var store chargeCandidates
	in := candidateFixture()
	in.Limits.Lines = 1000
	in.Sources = nil
	in.Lines = nil
	for i := 0; i < 1000; i++ {
		id := fmt.Sprintf("%s%04d", strings.Repeat("x", 120), i)
		in.Sources = append(in.Sources, chargeSource{ID: id, Revision: strings.Repeat("v", 128), Digest: strings.Repeat("a", 64)})
		in.Lines = append(in.Lines, rating.Line{ID: id, Class: rating.CSPUsage, SKU: strings.Repeat("s", 128), Service: strings.Repeat("s", 128), Group: strings.Repeat("g", 128), Cost: "10.25", Currency: "USD"})
	}
	encoded, err := json.Marshal(in)
	if err != nil || len(encoded) > candidateBytes || !candidateForm(in) {
		t.Fatal("fixture must fit input bound", len(encoded), err)
	}
	if _, err := store.capture(in); !errors.Is(err, errCandidateLimit) {
		t.Fatal("oversized output not rejected", err)
	}
	if len(store.records) != 0 {
		t.Fatal("oversized output was published")
	}
	if _, err := store.capture(candidateFixture()); err != nil {
		t.Fatal("oversized output reserved identity", err)
	}
}

func TestChargeCandidateRefusesABasisFeeBeforeV10(t *testing.T) {
	var store chargeCandidates
	in := candidateFixture()
	in.Policy.Path, in.Policy.Eligible = rating.Direct, nil
	in.Policy.Rules = []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.CSPUsage}}}
	result, err := rateCandidateInput(in, nil)
	if err != nil || len(result.Basis) != 2 || len(result.Excluded) != 0 || !result.NoRuleHeld || result.Total != "1.5" {
		t.Fatalf("the fixture does not rate a fee: %+v %v", result, err)
	}
	if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("a basis fee captured before v10: %v", err)
	}
	if _, err := store.read("workspace", "run"); !errors.Is(err, errCandidateMissing) {
		t.Fatal("a refused candidate stored", err)
	}
	in.Policy.Rules = []rating.Rule{{ID: "default", Level: rating.Default, Type: rating.PassThrough}}
	made, err := store.capture(in)
	if err != nil || len(made.Envelope.Result.Basis) != 0 || len(made.Envelope.Result.Excluded) != 2 {
		t.Fatalf("a direct candidate without a fee: %+v %v", made.Envelope.Result, err)
	}
}

func TestChargeCandidateRefusesABasisFeeInEverySchemaBeforeV10(t *testing.T) {
	f, maker, _, fields := captureHTTPWorld(t, true)
	f.ok(t, "capture", policyMutate(f, maker, "capture", "governed-fee", fields), "captured", "")
	for _, schema := range []string{"hb_charge_candidate_v6", "hb_charge_candidate_v7"} {
		value, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "governed-fee")
		if err != nil {
			t.Fatal(err)
		}
		in := value.Envelope.Input
		if schema == "hb_charge_candidate_v6" {
			in.Normalized.CaptureAuthor = ""
		}
		in.ID = "fee-" + schema[len(schema)-2:]
		in.Policy.Path, in.Policy.Eligible = rating.Direct, nil
		in.Policy.Rules = []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.CSPUsage}}}
		for index := range in.Lines {
			in.Lines[index].Class = rating.CSPUsage
		}
		result, err := rateCandidateInput(in, nil)
		if err != nil || len(result.Basis) == 0 || len(result.Excluded) != 0 || !result.NoRuleHeld || candidateSchema(in) != schema || !validCandidateInput(in) {
			t.Fatalf("%s: the fixture does not reach the backstop: %+v %v", schema, result, err)
		}
		store := &chargeCandidates{}
		if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) || len(store.records) != 0 {
			t.Fatalf("%s: a basis fee captured: %v", schema, err)
		}
	}
}

func TestChargeCandidateRefusesInclusionsBeforeV10(t *testing.T) {
	rack := rating.Rule{ID: "rack", Level: rating.Group, Key: "rack", Type: rating.Flat, Amount: "5", Includes: []rating.Inclusion{{Level: rating.Service, Key: "power"}}}
	var store chargeCandidates
	in := candidateFixture()
	in.Policy.Rules = append(in.Policy.Rules, rack)
	in.Lines[0].Service = "power"
	result, err := rateCandidateInput(in, nil)
	if err != nil || len(result.Covered) != 1 || result.Covered[0].Rule != "rack" {
		t.Fatalf("the fixture does not include a line: %+v %v", result, err)
	}
	if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("inclusions captured before v10: %v", err)
	}
	in.Lines[0].Service = ""
	if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("an unused inclusion captured before v10: %v", err)
	}
	if _, err := store.read("workspace", "run"); !errors.Is(err, errCandidateMissing) {
		t.Fatal("a refused candidate stored", err)
	}
	f, maker, _, fields := captureHTTPWorld(t, true)
	f.ok(t, "capture", policyMutate(f, maker, "capture", "governed-rack", fields), "captured", "")
	value, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "governed-rack")
	if err != nil {
		t.Fatal(err)
	}
	governed := value.Envelope.Input
	governed.ID = "rack-v7"
	rack.Includes[0] = rating.Inclusion{Level: rating.Service, Key: "unused-service"}
	governed.Policy.Rules = append(governed.Policy.Rules, rack)
	if result, err := rateCandidateInput(governed, nil); err != nil || !result.NoRuleHeld || len(result.Excluded) != 0 || candidateSchema(governed) != "hb_charge_candidate_v7" || !validCandidateInput(governed) {
		t.Fatalf("the governed fixture does not reach the backstop: %+v %v", result, err)
	}
	other := &chargeCandidates{}
	if _, err := other.capture(governed); !errors.Is(err, errCandidateInvalid) || len(other.records) != 0 {
		t.Fatalf("a v7 candidate with inclusions captured: %v", err)
	}
}

func TestChargeCandidateRefusesAliasesAndOutcomesBeforeV10(t *testing.T) {
	for name, apply := range map[string]func(*chargeInput){
		"aliases":                    func(in *chargeInput) { in.Policy.Aliases = []rating.Alias{{Alias: "gpt-latest", Key: "gpt-4o"}} },
		"sellable outcomes":          func(in *chargeInput) { in.Policy.Sellable = []string{"succeeded"} },
		"an outcome on a line":       func(in *chargeInput) { in.Lines[0].Outcome = "succeeded" },
		"outcomes sold and not sold": func(in *chargeInput) { in.Policy.Sellable, in.Lines[0].Outcome = []string{"succeeded"}, "failed" },
	} {
		var store chargeCandidates
		in := candidateFixture()
		apply(&in)
		if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) {
			t.Fatalf("%s captured before v10: %v", name, err)
		}
		if _, err := store.read("workspace", "run"); !errors.Is(err, errCandidateMissing) {
			t.Fatalf("%s: a refused candidate stored: %v", name, err)
		}
	}
	f, maker, _, fields := captureHTTPWorld(t, true)
	f.ok(t, "capture", policyMutate(f, maker, "capture", "governed-sold", fields), "captured", "")
	value, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "governed-sold")
	if err != nil {
		t.Fatal(err)
	}
	governed := value.Envelope.Input
	governed.ID = "sold-v7"
	governed.Policy.Sellable = []string{"succeeded"}
	for index := range governed.Lines {
		governed.Lines[index].Outcome = "succeeded"
	}
	if result, err := rateCandidateInput(governed, nil); err != nil || !result.NoRuleHeld || len(result.Excluded) != 0 || len(result.NotSold) != 0 || candidateSchema(governed) != "hb_charge_candidate_v7" || !validCandidateInput(governed) {
		t.Fatalf("the governed fixture does not reach the backstop: %+v %v", result, err)
	}
	other := &chargeCandidates{}
	if _, err := other.capture(governed); !errors.Is(err, errCandidateInvalid) || len(other.records) != 0 {
		t.Fatalf("a v7 candidate with outcomes captured: %v", err)
	}
}

func TestChargeCandidateRefusesPriceWindowsBeforeV10(t *testing.T) {
	for name, apply := range map[string]func(*rating.Rule){"a window start": func(r *rating.Rule) { r.From = "2026-10-01" }, "a window end": func(r *rating.Rule) { r.To = "2026-11-01" }} {
		var store chargeCandidates
		in := candidateFixture()
		apply(&in.Policy.Rules[0])
		if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) {
			t.Fatalf("%s captured before v10: %v", name, err)
		}
		if _, err := store.read("workspace", "run"); !errors.Is(err, errCandidateMissing) {
			t.Fatalf("%s: a refused candidate stored: %v", name, err)
		}
	}
	f, maker, _, fields := captureHTTPWorld(t, true)
	f.ok(t, "capture", policyMutate(f, maker, "capture", "governed-window", fields), "captured", "")
	value, err := f.s.chargeProducer.candidates.read(SampleWorkspace, "governed-window")
	if err != nil {
		t.Fatal(err)
	}
	governed := value.Envelope.Input
	governed.ID = "window-v7"
	for index := range governed.Policy.Rules {
		governed.Policy.Rules[index].To = "2099-01-01"
	}
	if candidateSchema(governed) != "hb_charge_candidate_v7" || !validCandidateInput(governed) {
		t.Fatal("the governed fixture does not reach the backstop")
	}
	other := &chargeCandidates{}
	if _, err := other.capture(governed); !errors.Is(err, errCandidateInvalid) || len(other.records) != 0 {
		t.Fatalf("a v7 candidate with windows captured: %v", err)
	}
}

func TestChargeCandidateRefusesPoolShares(t *testing.T) {
	var store chargeCandidates
	fee := candidateFixture()
	fee.Policy.Path, fee.Policy.Eligible = rating.Direct, nil
	fee.Policy.Rules = []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.PoolShare}}}
	for index := range fee.Lines {
		fee.Lines[index].Class = rating.PoolShare
	}
	result, err := rateCandidateInput(fee, nil)
	if err != nil || len(result.Basis) != 2 || len(result.Excluded) != 0 || result.Total != "1.5" {
		t.Fatalf("the fixture does not rate a fee on shares: %+v %v", result, err)
	}
	line := candidateFixture()
	line.Lines[1].Class = rating.PoolShare
	if result, err := rateCandidateInput(line, nil); err != nil || len(result.Excluded) != 1 || result.Excluded[0].Reason != rating.ClassNotEligible {
		t.Fatalf("a share under a resale policy: %+v %v", result, err)
	}
	eligible := candidateFixture()
	eligible.Policy.Eligible = append(eligible.Policy.Eligible, rating.PoolShare)
	if !poolShares(eligible) || !poolShares(fee) || !poolShares(line) || poolShares(candidateFixture()) {
		t.Fatal("the guard")
	}
	for name, in := range map[string]chargeInput{"a fee on pool shares": fee, "a pool share line": line, "pool shares eligible": eligible} {
		if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) {
			t.Fatalf("%s captured: %v", name, err)
		}
	}
	if len(store.records) != 0 {
		t.Fatal("a refused candidate stored")
	}
}
