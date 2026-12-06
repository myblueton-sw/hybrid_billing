package normalize

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var focusKey = MappingKey{Provider: "sample-provider-a", SourceVersion: "focus-1.2-export", Target: "focus-1.2-subset"}

func exactProfile(t testing.TB) decimal.Profile {
	t.Helper()
	made, err := decimal.NewProfile(decimal.ProfileSpec{ID: "focus-exact", Revision: "1", InputIntegerDigits: 20, InputScale: 18, ResultIntegerDigits: 26, ResultScale: 18, IntermediateDigits: 90})
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func contractDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func focusHarness(t *testing.T) (*harness, Target) {
	t.Helper()
	h := newHarness(t, func(l *Limits) { l.Fields, l.Cells, l.Text = 40, 40, 128 })
	if err := h.r.AddProfile(exactProfile(t)); err != nil {
		t.Fatal(err)
	}
	aim, entries, err := ContractMapping(focus.Contract12(), focus.Digest12)
	if err != nil {
		t.Fatal(err)
	}
	aim.Profile = "focus-exact"
	if err := h.r.DeclareTarget(aim); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.DeclareMapping(focusKey, 0, entries); err != nil {
		t.Fatal(err)
	}
	h.adopt("ws1", focusKey, 1)
	return h, aim
}

func fixtureRows(t *testing.T) []Row {
	t.Helper()
	data, err := os.ReadFile("../../tests/fixtures/focus/synthetic-1.2.csv")
	if err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var rows []Row
	for index, record := range records[1:] {
		made := map[string]Cell{}
		for column, name := range records[0] {
			made[name] = Cell{Text: record[column]}
		}
		rows = append(rows, Row{Key: ev("r" + strconv.Itoa(index+1)), Cells: made})
	}
	return rows
}

func (h *harness) focusRun(id string, rows ...Row) RunView {
	h.t.Helper()
	s := RunSpec{WorkspaceID: "ws1", ID: id, Mapping: focusKey, Revision: 1, Input: Input{Scope: "synthetic-account-a", Period: "2026-10", Manifest: uint64(len(rows))},
		Chunks: 1, Rows: len(rows), Window: window, Expected: map[string]map[string]string{"billed_cost": {"USD": sumOf(h.t, rows)}}}
	h.open(s)
	h.check(id, 1, rows...)
	return h.close(id)
}

func sumOf(t testing.TB, rows []Row) string {
	total := &number{coefficient: new(big.Int)}
	for _, row := range rows {
		parsed, code := parseNumber(exactProfile(t), row.Cells["BilledCost"].Text)
		if code != "" {
			return "0"
		}
		total.add(parsed)
	}
	return total.text()
}

func edit(row Row, pairs ...string) Row {
	made := map[string]Cell{}
	for name, cell := range row.Cells {
		made[name] = cell
	}
	for index := 0; index+1 < len(pairs); index += 2 {
		made[pairs[index]] = Cell{Text: pairs[index+1]}
	}
	return Row{Key: row.Key, Cells: made}
}

func TestTheFixtureNormalizesAsAnUnverifiedSubsetWithExactDecimals(t *testing.T) {
	h, aim := focusHarness(t)
	if aim.ID != "focus-1.2-subset" || len(aim.Fields) != 30 || aim.Subset.State != UnverifiedSubset || aim.Subset.SpecCommit != focus.SpecCommit12 || aim.Subset.Digest != focus.Digest12 {
		t.Fatalf("%+v", aim.Subset)
	}
	view := h.focusRun("focus-1", fixtureRows(t)...)
	if verdicts(view) != "subset_conformant[] ready[]" || counts(view) != "2=2+0+0" {
		t.Fatalf("%s %s %s", verdicts(view), counts(view), h.findings("focus-1"))
	}
	if view.Format.Subset != "focus-1.2-cost_and_usage-unverified_subset" || view.Format.SubsetDigest != focus.Digest12 || view.ProfileID != "focus-exact" {
		t.Fatalf("%+v %s", view.Format, view.ProfileID)
	}
	if view.Sums["billed_cost"]["USD"] != "0.2" || view.Sums["list_cost"]["USD"] != "0.2" {
		t.Fatalf("%v", view.Sums)
	}
	rows := h.rows("focus-1")
	if rows[0].Cells["billed_cost"].Text != "0.300001" || rows[0].Cells["charge_class"].State != Null || rows[0].Cells["host_provider_name"].State != Unmapped {
		t.Fatalf("%+v", rows[0].Cells)
	}
	if standing, err := h.r.Standing("ws1", "focus-1"); err != nil || standing != Counted {
		t.Fatalf("a subset-conformant run counts: %v %v", standing, err)
	}
}

func TestTwelveAndEighteenFractionalDigitsAreKeptExactly(t *testing.T) {
	h, _ := focusHarness(t)
	row := edit(fixtureRows(t)[0], "BilledCost", "123456789012.123456789012345678", "EffectiveCost", "0.000000000001")
	view := h.focusRun("exact", row)
	if verdicts(view) != "subset_conformant[] ready[]" || view.Sums["billed_cost"]["USD"] != "123456789012.123456789012345678" || view.Sums["effective_cost"]["USD"] != "0.000000000001" {
		t.Fatalf("%s %v %s", verdicts(view), view.Sums, h.findings("exact"))
	}
	over := edit(fixtureRows(t)[0], "BilledCost", "0.1234567890123456789")
	if view := h.focusRun("over", over); !strings.Contains(h.findings("over"), "billed_cost:outside_profile") || view.Normal != 0 {
		t.Fatalf("19 fractional digits: %s", h.findings("over"))
	}
}

func TestEachSubsetCheckGivesItsOwnErrorRow(t *testing.T) {
	base := fixtureRows(t)[0]
	cases := []struct {
		name string
		row  Row
		want string
	}{
		{"always required", edit(base, "BillingAccountId", ""), "billing_account_id:required_value"},
		{"required when usage", edit(base, "ConsumedQuantity", "", "ConsumedUnit", ""), "consumed_quantity:required_value"},
		{"required unit when quantity", edit(base, "PricingUnit", ""), "pricing_unit:required_value"},
		{"sku when not a correction", edit(base, "SkuPriceId", ""), "sku_price_id:required_value"},
		{"inapplicable for tax", edit(base, "ChargeCategory", "Tax", "ConsumedQuantity", "2"), "consumed_quantity:inapplicable_value"},
		{"inapplicable unit", edit(base, "ConsumedQuantity", "", "ConsumedUnit", "Hours", "ChargeCategory", "Purchase"), "consumed_unit:inapplicable_value"},
		{"enum", edit(base, "ServiceCategory", "not-a-category"), "service_category:enum_value"},
		{"nonnegative", edit(base, "ListUnitPrice", "-0.1", "ListCost", "-0.3"), "list_unit_price:negative_value"},
		{"list product", edit(base, "ListCost", "0.30000000000001"), "list_cost:product_differs"},
		{"contracted product", edit(base, "ContractedCost", "0.31"), "contracted_cost:product_differs"},
		{"product without its result", edit(base, "ListCost", ""), "list_cost:product_differs"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, _ := focusHarness(t)
			view := h.focusRun("bad", c.row)
			if found := h.findings("bad"); view.Errors != 1 || view.Format.Result != Nonconformant || !strings.Contains(found, c.want) {
				t.Fatalf("%s: %s", verdicts(view), found)
			}
			if standing, _ := h.r.Standing("ws1", "bad"); standing == Counted {
				t.Fatal("a run with an error row counted")
			}
		})
	}
}

func TestACorrectionSkipsTheProductChecksAndTheSkuRule(t *testing.T) {
	h, _ := focusHarness(t)
	row := edit(fixtureRows(t)[0], "ChargeClass", "Correction", "ListCost", "0.7", "SkuPriceId", "")
	if view := h.focusRun("correction", row); view.Errors != 0 {
		t.Fatalf("%s", h.findings("correction"))
	}
}

func TestContractRefusals(t *testing.T) {
	data := focus.Contract12()
	if _, err := TargetFromContract(data, strings.Repeat("0", 64)); err != ErrDigestMismatch {
		t.Fatalf("a digest mismatch: %v", err)
	}
	if _, err := TargetFromContract(data, "short"); err != ErrDigestMismatch {
		t.Fatalf("a malformed digest: %v", err)
	}
	for name, change := range map[string][2]string{
		"an unknown predicate": {`"always": true`, `"matches": true`},
		"an unknown check":     {`"product": [`, `"ratio": [`},
		"an unknown field key": {`"header": true,`, `"header": true, "verified": true,`},
		"an unknown type":      {`"type": "json"`, `"type": "binary"`},
	} {
		changed := []byte(strings.Replace(string(data), change[0], change[1], 1))
		if bytes.Equal(changed, data) {
			t.Fatalf("%s: the contract was not changed", name)
		}
		if _, err := TargetFromContract(changed, contractDigest(changed)); err != ErrUnknownCheck {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, change := range map[string][2]string{
		"a guessed source":    {"FOCUS_Spec/tree/7296e", "FOCUS_Spec/tree/main7296e"},
		"another profile":     {`"synthetic-local-v1"`, `"verified-v1"`},
		"a missing field":     {`"billing_account_id"`, `"sub_account_id"`},
		"a check on text":     {"\"list_unit_price\",\n        \"pricing_quantity\"", "\"charge_category\",\n        \"pricing_quantity\""},
		"a predicate on none": {`"is_null": "consumed_quantity"`, `"is_null": "nothing"`},
	} {
		changed := []byte(strings.Replace(string(data), change[0], change[1], 1))
		if bytes.Equal(changed, data) {
			t.Fatalf("%s: the contract was not changed", name)
		}
		if _, err := TargetFromContract(changed, contractDigest(changed)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestATargetClaimingVerifiedOrAnUnknownCheckIsRefused(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Fields = 40 })
	aim, err := TargetFromContract(focus.Contract12(), focus.Digest12)
	if err != nil {
		t.Fatal(err)
	}
	claimed := aim
	claimed.Subset = copySubset(aim.Subset)
	claimed.Subset.State = "verified"
	wantErr(t, h.r.DeclareTarget(claimed), ErrVerifiedClaim, "a verified claim")
	unknown := aim
	unknown.Subset = copySubset(aim.Subset)
	unknown.Subset.Rules[0].Required = &Predicate{Op: "regex", Field: "billing_account_id"}
	wantErr(t, h.r.DeclareTarget(unknown), ErrUnknownCheck, "an unknown check")
	profiled := aim
	profiled.Profile = "focus-exact"
	wantErr(t, h.r.DeclareTarget(profiled), ErrInvalid, "an unregistered profile")
	if err := h.r.DeclareTarget(aim); err != nil {
		t.Fatal(err)
	}
	changed := aim
	changed.Subset = copySubset(aim.Subset)
	changed.Subset.Products = changed.Subset.Products[:1]
	wantErr(t, h.r.DeclareTarget(changed), ErrConflict, "the same id with other checks")
}

func TestASyntheticTargetKeepsItsProfileAndVerdict(t *testing.T) {
	h := newHarness(t, nil)
	if err := h.r.AddProfile(exactProfile(t)); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.AddProfile(testProfile(t)), ErrInvalid, "the base profile again")
	view := h.one(testEntries(), nil, good("a", "1.5", "USD"))
	if view.ProfileID != "synthetic" || view.Format.Subset != "" || view.Format.SubsetDigest != "" {
		t.Fatalf("%+v %s", view.Format, view.ProfileID)
	}
	over := h.one(testEntries(), nil, good("b", "1.00001", "USD"))
	if !strings.Contains(h.findings(over.Spec.ID), "outside_profile") {
		t.Fatalf("the base profile still bounds a synthetic target: %s", h.findings(over.Spec.ID))
	}
}
