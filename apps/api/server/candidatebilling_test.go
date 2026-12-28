package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func billingFixture() chargeInput {
	in := candidateFixture()
	in.Normalized.Run = "run"
	in.Normalized.Binding = normalizedBinding{ID: "mapping", Scope: "acct-a", Contract: "contract", BillingProfile: "profile"}
	in.Normalized.Pricing = &pricingpolicy.Record{Proposal: pricingpolicy.Proposal{ID: "policy", Kind: pricingpolicy.KindPolicy}}
	in.Period = &rating.Period{From: "2026-10-01", To: "2026-11-01"}
	in.Binding = &chargeBindingUse{Binding: pricingpolicy.Ref{ID: "mapping", Number: 1, Digest: strings.Repeat("b", 64)}, Run: "run", Account: "acct-a", From: "2026-10-01", To: "2026-11-01"}
	return in
}

func billingReasons(err error) string {
	var refused *billingRefusal
	if !errors.As(err, &refused) {
		return fmt.Sprint(err)
	}
	return string(refused.code) + fmt.Sprint(refused.reasons)
}

func TestABillingCandidateRatesInItsPeriodUnderV10(t *testing.T) {
	fee := billingFixture()
	fee.Policy = rating.Policy{ID: "fee", Version: "1", Currency: "KRW", CostBasis: rating.Billed, Quantum: "1", Mode: "half_even", Path: rating.Direct,
		Rules: []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.CSPUsage}}}}
	fee.Lines = []rating.Line{{ID: "one", Class: rating.CSPUsage, Cost: "600000", Currency: "KRW"}, {ID: "two", Class: rating.CSPUsage, Cost: "400000", Currency: "KRW"}}
	var store chargeCandidates
	made, err := store.capture(fee)
	result := made.Envelope.Result
	if err != nil || made.Envelope.Schema != chargeBillingSchema || result.Total != "100000" || len(result.Basis) != 2 || len(result.Excluded) != 0 {
		t.Fatalf("a fee on CSP usage of a direct contract: %+v %v", result, err)
	}
	netted := billingFixture()
	netted.Normalized.Binding.Usage = "service"
	netted.Lines = []rating.Line{{ID: "a", Class: rating.CSPUsage, Cost: "100", Currency: "USD", Usage: "vm-1"}, {ID: "b", Class: rating.CSPUsage, Cost: "-100", Currency: "USD", Usage: "vm-1"},
		{ID: "c", Class: rating.CSPUsage, Cost: "50", Currency: "USD", Usage: "vm-2"}}
	if made, err := store.capture(netted); err == nil {
		t.Fatalf("an identity conflict was not refused: %+v", made)
	}
	netted.ID = "netted"
	made, err = store.capture(netted)
	if err != nil || made.Envelope.Result.Total != "50" || len(made.Envelope.Result.Netted) != 1 || made.Envelope.Input.Period.To != "2026-11-01" {
		t.Fatalf("a reversal under a usage field: %+v %v", made.Envelope.Result, err)
	}
	credit := billingFixture()
	credit.ID = "credit"
	credit.Lines[1].Cost = "-4.75"
	if _, err := store.capture(credit); billingReasons(err) != "prerequisite_failed[credit_without_usage]" {
		t.Fatalf("a credit without a usage field: %v", err)
	}
	credit.Normalized.Binding.Usage = "service"
	credit.Lines[0].Usage, credit.Lines[1].Usage = "vm-1", "vm-2"
	if made, err := store.capture(credit); err != nil || made.Envelope.Result.Total != "5.5" {
		t.Fatalf("a credit with a usage field: %+v %v", made.Envelope.Result, err)
	}
}

func TestABillingCandidateRefusesWhatItCannotBill(t *testing.T) {
	flat := rating.Rule{ID: "rack", Level: rating.Service, Key: "rack", Type: rating.Flat, Amount: "5"}
	for name, c := range map[string]struct {
		change func(*chargeInput)
		want   string
	}{
		"a flat rule with no line": {func(in *chargeInput) { in.Policy.Rules = append(in.Policy.Rules, flat) }, "prerequisite_failed[flat_without_lines]"},
		"a windowed flat rule with no line": {func(in *chargeInput) {
			windowed := flat
			windowed.From, windowed.To = "2026-10-01", "2026-11-01"
			in.Policy.Rules = append(in.Policy.Rules, windowed)
		}, "prerequisite_failed[flat_without_lines]"},
		"a flat rule outside the period": {func(in *chargeInput) {
			late := flat
			late.From = "2026-11-01"
			in.Policy.Rules = append(in.Policy.Rules, late)
		}, "<nil>"},
		"a flat rule with a line": {func(in *chargeInput) {
			in.Policy.Rules = append(in.Policy.Rules, flat)
			in.Lines[0].Service = "rack"
		}, "<nil>"},
		"a straddled price window": {func(in *chargeInput) { in.Policy.Rules[0].From = "2026-10-15" }, "prerequisite_failed[price_not_effective]"},
		"an expired alias": {func(in *chargeInput) {
			in.Policy.Aliases = []rating.Alias{{Alias: "vm-old", Key: "vm-new", To: "2026-10-01"}}
			in.Lines[0].SKU = "vm-old"
		}, "prerequisite_failed[alias_not_effective]"},
		"an alias that changes in the period": {func(in *chargeInput) {
			in.Policy.Aliases = []rating.Alias{{Alias: "vm-old", Key: "vm-new", To: "2026-10-20"}, {Alias: "vm-old", Key: "vm-next", From: "2026-10-20"}}
			in.Lines[0].SKU = "vm-old"
		}, "prerequisite_failed[alias_not_effective]"},
		"an excluded class": {func(in *chargeInput) { in.Lines[0].Class = rating.Other }, "prerequisite_failed[class_not_eligible]"},
	} {
		var store chargeCandidates
		in := billingFixture()
		c.change(&in)
		_, err := store.capture(in)
		if got := billingReasons(err); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
		if c.want != "<nil>" && len(store.records) != 0 {
			t.Errorf("%s: a refused candidate stored", name)
		}
	}
}

func TestABillingCandidateShowsWhatIsNotSold(t *testing.T) {
	in := billingFixture()
	in.Policy.Sellable = []string{"succeeded"}
	in.Normalized.Binding.Outcome, in.Normalized.Binding.Usage = "class", "service"
	in.Lines = []rating.Line{{ID: "a", Class: rating.CSPUsage, Cost: "10.25", Currency: "USD", Outcome: "succeeded", Usage: "u1"}, {ID: "b", Class: rating.CSPUsage, Cost: "4.75", Currency: "USD", Outcome: "failed", Usage: "u2"},
		{ID: "c", Class: rating.CSPUsage, Cost: "1.5", Currency: "USD", Outcome: "failed", Usage: "u2"}}
	var store chargeCandidates
	made, err := store.capture(in)
	if err != nil || made.Envelope.Result.Total != "10.25" || len(made.Envelope.Result.NotSold) != 1 {
		t.Fatalf("not sold: %+v %v", made.Envelope.Result, err)
	}
	fields := map[string]string{}
	if err := notSoldFields(made.Envelope.Input, made.Envelope.Result, fields); err != nil || fields["not_sold_lines"] != "1" || fields["not_sold_cost"] != "USD:6.25" {
		t.Fatalf("the not-sold presentation: %v %v", fields, err)
	}
	fields = map[string]string{}
	if err := notSoldFields(billingFixture(), rating.Result{}, fields); err != nil || fields["not_sold_lines"] != "0" || fields["not_sold_cost"] != "" {
		t.Fatalf("nothing unsold: %v %v", fields, err)
	}
}

func TestV10IsOnlyUsedWithItsMembersAndNeverMistaken(t *testing.T) {
	plain := candidateFixture()
	body, err := json.Marshal(plain)
	var top map[string]any
	if err == nil {
		err = json.Unmarshal(body, &top)
	}
	binding, _ := top["Normalized"].(map[string]any)["Binding"].(map[string]any)
	line, _ := top["Lines"].([]any)[0].(map[string]any)
	for _, present := range []bool{top["Period"] != nil, top["Template"] != nil, top["Binding"] != nil, binding["Usage"] != nil, binding["Outcome"] != nil, line["Usage"] != nil, line["Outcome"] != nil} {
		if err != nil || present || candidateSchema(plain) != "hb_charge_candidate_v5" {
			t.Fatalf("a v5 input carries a v10 member: %s %v", body, err)
		}
	}
	for name, in := range map[string]chargeInput{"period": {Period: &rating.Period{}}, "template": {Template: &pricingpolicy.Ref{}}, "binding": {Binding: &chargeBindingUse{}},
		"binding with FX": {Binding: &chargeBindingUse{}, FX: &fxBinding{}}, "binding with formulas": {Binding: &chargeBindingUse{}, Formulas: []chargeFormula{{}}}} {
		if candidateSchema(in) != chargeBillingSchema {
			t.Errorf("%s is not v10", name)
		}
	}
	for name, change := range map[string]func(*chargeInput){
		"no pricing record":    func(in *chargeInput) { in.Normalized.Pricing = nil },
		"no binding use":       func(in *chargeInput) { in.Binding = nil },
		"no period":            func(in *chargeInput) { in.Period = nil },
		"another period":       func(in *chargeInput) { in.Period.To = "2026-12-01" },
		"a whole other period": func(in *chargeInput) { in.Period.To, in.Binding.To = "2026-12-01", "2026-12-01" },
		"another period start": func(in *chargeInput) { in.Period.From = "2026-10-02" },
		"another run":          func(in *chargeInput) { in.Binding.Run = "other" },
		"another account":      func(in *chargeInput) { in.Binding.Account = "other" },
		"another mapping":      func(in *chargeInput) { in.Binding.Binding.ID = "other" },
		"a link window":        func(in *chargeInput) { in.Binding.To = "2026-12-01" },
		"no mapping digest":    func(in *chargeInput) { in.Binding.Binding.Digest = "" },
		"no mapping version":   func(in *chargeInput) { in.Binding.Binding.Number = 0 },
		"a template reference": func(in *chargeInput) {
			in.Template = &pricingpolicy.Ref{ID: "template", Digest: strings.Repeat("c", 64)}
		},
		"a version 1 policy": func(in *chargeInput) { in.Normalized.Pricing.Proposal.Kind = "" },
		"FX with a correction": func(in *chargeInput) {
			in.Normalized.BillingProfile.Currency = "KRW"
			in.FX = &fxBinding{Snapshot: "snapshot", Digest: strings.Repeat("e", 64), ContentDigest: strings.Repeat("f", 64), Corrects: "request"}
		},
		"FX without a conversion": func(in *chargeInput) {
			in.FX = &fxBinding{Snapshot: "snapshot", Digest: strings.Repeat("e", 64), ContentDigest: strings.Repeat("f", 64)}
		},
		"formulas": func(in *chargeInput) {
			in.Formulas = []chargeFormula{{Set: "pricing", Revision: 1, Digest: strings.Repeat("d", 64), Epoch: 1}}
		},
		"usage without v10": func(in *chargeInput) { in.Binding, in.Period, in.Lines[0].Usage = nil, nil, "u1" },
		"a fee without v10": func(in *chargeInput) {
			in.Binding, in.Period, in.Policy.Rules[0].BasisClasses = nil, nil, []rating.Class{rating.CSPUsage}
		},
		"an outcome without v10": func(in *chargeInput) { in.Binding, in.Period, in.Lines[0].Outcome = nil, nil, "succeeded" },
	} {
		var store chargeCandidates
		in := billingFixture()
		change(&in)
		if _, err := store.capture(in); !errors.Is(err, errCandidateInvalid) || len(store.records) != 0 {
			t.Errorf("%s: %v", name, err)
		}
	}
	converting := billingFixture()
	converting.Normalized.BillingProfile.Currency = "KRW"
	converting.FX = &fxBinding{Snapshot: "snapshot", Digest: strings.Repeat("e", 64), ContentDigest: strings.Repeat("f", 64)}
	if !billingUse(converting) {
		t.Error("a converting v10 input with a billing FX binding is not a billing use")
	}
	var unconverted chargeCandidates
	if _, err := unconverted.capture(converting); fxReason(err) != "prerequisite_failed[fx_unavailable]" || len(unconverted.records) != 0 {
		t.Errorf("a converting v10 input without an FX resolver: %v", err)
	}
	var store chargeCandidates
	in := billingFixture()
	made, err := store.capture(in)
	if err != nil {
		t.Fatal(err)
	}
	record := store.records[[2]string{in.Workspace, in.ID}]
	for _, label := range []string{"hb_charge_candidate_v7", chargeFormulaSchema, chargeFXSchema, chargeBillingSchema} {
		if store.sealable(label, made.Envelope.Input, record.envelope) {
			t.Errorf("a v10 candidate is sealable as %s", label)
		}
	}
	if record.use != (candidateUse{contract: "contract", profile: "profile", from: "2026-10-01", to: "2026-10-31", run: "run", policy: "policy", priced: true}) {
		t.Errorf("the live index: %+v", record.use)
	}
}

func TestTheBillingPeriodIsOneMonthlyPeriod(t *testing.T) {
	day := func(text string) time.Time { return pricingDay(text) }
	cycleFrom := func(change string, then contracts.Cycle) func(time.Time) (contracts.Day, contracts.Cycle, error) {
		return func(at time.Time) (contracts.Day, contracts.Cycle, error) {
			d, err := contracts.NewDay(at.Year(), int(at.Month()), at.Day())
			cycle := contracts.Monthly
			if change != "" && !at.Before(day(change)) {
				cycle = then
			}
			return d, cycle, err
		}
	}
	failing := func(time.Time) (contracts.Day, contracts.Cycle, error) {
		return contracts.Day{}, "", contracts.ErrNotFound
	}
	for name, c := range map[string]struct {
		cycle    func(time.Time) (contracts.Day, contracts.Cycle, error)
		from, to string
		want     string
	}{
		"one month":                 {cycleFrom("", ""), "2026-12-01", "2027-01-01", "<nil>"},
		"February":                  {cycleFrom("", ""), "2027-02-01", "2027-03-01", "<nil>"},
		"two months":                {cycleFrom("", ""), "2026-12-01", "2027-02-01", "prerequisite_failed[billing_period]"},
		"half a month":              {cycleFrom("", ""), "2026-12-01", "2026-12-15", "prerequisite_failed[billing_period]"},
		"off a period start":        {cycleFrom("", ""), "2026-12-02", "2027-01-02", "prerequisite_failed[billing_period]"},
		"an empty period":           {cycleFrom("", ""), "2026-12-01", "2026-12-01", "prerequisite_failed[billing_period]"},
		"a long period":             {cycleFrom("", ""), "2026-01-01", "2027-01-01", "prerequisite_failed[billing_period]"},
		"a quarterly contract":      {cycleFrom("2026-01-01", contracts.Quarterly), "2027-01-01", "2027-04-01", "prerequisite_failed[quarterly_cycle]"},
		"a month of a quarter":      {cycleFrom("2026-01-01", contracts.Quarterly), "2027-01-01", "2027-02-01", "prerequisite_failed[quarterly_cycle]"},
		"a cycle change mid-period": {cycleFrom("2026-12-15", contracts.Quarterly), "2026-12-01", "2027-01-01", "prerequisite_failed[quarterly_cycle]"},
		"a change after the period": {cycleFrom("2027-01-01", contracts.Quarterly), "2026-12-01", "2027-01-01", "<nil>"},
		"an unknown contract":       {failing, "2026-12-01", "2027-01-01", contracts.ErrNotFound.Error()},
	} {
		if got := billingReasons(billingPeriodOf(c.cycle, day(c.from), day(c.to))); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	if got := billingError(&billingRefusal{code: commands.RevisionConflict}); fmt.Sprint(got.(*commands.Failure).Code) != string(commands.RevisionConflict) {
		t.Errorf("a live candidate: %v", got)
	}
}

func TestTheBindingUsageAndOutcomeFieldsFillEveryLine(t *testing.T) {
	prepare := func(alter func([]normalize.Row), change func(*normalizedBinding)) (chargeInput, error) {
		p, b := normalizedFixture(t, false, alter)
		change(&b)
		p.domain.Lock()
		defer p.domain.Unlock()
		return p.prepareEvidenceInputLocked("workspace", "normalized", "candidate", b, nil, nil, "")
	}
	in, err := prepare(nil, func(b *normalizedBinding) { b.Usage, b.Outcome = "note", "service" })
	if err != nil || len(in.Lines) != 2 || in.Lines[0].Usage != "source" || in.Lines[1].Outcome != "vm" || in.Normalized.Binding.Usage != "note" {
		t.Fatalf("usage and outcome: %+v %v", in.Lines, err)
	}
	for name, c := range map[string]struct {
		alter  func([]normalize.Row)
		change func(*normalizedBinding)
	}{
		"a missing outcome cell":         {func(rows []normalize.Row) { delete(rows[1].Cells, "note") }, func(b *normalizedBinding) { b.Outcome = "note" }},
		"an empty outcome":               {func(rows []normalize.Row) { rows[1].Cells["note"] = normalize.Cell{Text: ""} }, func(b *normalizedBinding) { b.Outcome = "note" }},
		"an empty usage":                 {func(rows []normalize.Row) { rows[0].Cells["note"] = normalize.Cell{Text: ""} }, func(b *normalizedBinding) { b.Usage = "note" }},
		"a usage field that is not text": {nil, func(b *normalizedBinding) { b.Usage = "billed" }},
		"an unknown outcome field":       {nil, func(b *normalizedBinding) { b.Outcome = "ghost" }},
		"an inclusion without its field": {nil, func(b *normalizedBinding) {
			b.Policy.Rules = append(b.Policy.Rules, rating.Rule{ID: "rack", Level: rating.Contract, Type: rating.Flat, Amount: "5", Includes: []rating.Inclusion{{Level: rating.SKU, Key: "power"}}})
		}},
		"aliases without a SKU field": {nil, func(b *normalizedBinding) { b.Policy.Aliases = []rating.Alias{{Alias: "vm-old", Key: "vm-new"}} }},
	} {
		if _, err := prepare(c.alter, c.change); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCommitmentPolicyRequiresBoundSource(t *testing.T) {
	in := billingFixture()
	in.Policy.Sellable = []string{"Used"}
	for i := range in.Lines {
		in.Lines[i].Outcome = "Used"
	}
	if _, err := rateCandidateInput(in, nil); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("unverified source: %v", err)
	}
}
