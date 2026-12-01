package normalize

import (
	"encoding/json"
	"strings"
	"testing"
)

var saleKey = MappingKey{Provider: "aws", SourceVersion: "pro-forma-1", Target: "sale_charge_v1"}

func saleEntries() []Entry {
	return []Entry{
		from("sale_amount", "SaleAmount", Cost, Sale),
		from("currency", "Currency", Currency, ""),
		from("seller", "Seller", Text, ""),
		from("buyer", "Buyer", Text, ""),
		from("document_number", "DocumentNumber", Text, ""),
		from("charge_start", "ChargeStart", Time, ""),
		from("charge_end", "ChargeEnd", Time, ""),
	}
}

func saleRow(key, amount string) Row {
	return Row{Key: ev(key), Cells: cells("SaleAmount", amount, "Currency", "USD", "Seller", "seller-1", "Buyer", "buyer-1", "DocumentNumber", "pf-"+key,
		"ChargeStart", "2026-10-01T00:00:00Z", "ChargeEnd", "2026-11-01T00:00:00Z", "BilledCost", "999")}
}

func (h *harness) saleModel() {
	h.t.Helper()
	if err := h.r.DeclareTarget(SaleChargeTarget()); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.r.DeclareMapping(saleKey, 0, saleEntries()); err != nil {
		h.t.Fatal(err)
	}
	h.adopt("ws1", saleKey, 1)
}

func saleSpec(id string, rows int) RunSpec {
	s := spec(id, 1, rows)
	s.Mapping, s.Feed = saleKey, ProFormaFeed
	return s
}

func TestSaleChargeIsItsOwnModel(t *testing.T) {
	for name, change := range map[string]func(*Target){
		"a cost kind in a sale target": func(x *Target) { x.Fields[0].Cost = Billed },
		"a second cost field":          func(x *Target) { x.Fields = append(x.Fields, Field{Name: "billed", Kind: Cost, Cost: Billed}) },
		"no charge period":             func(x *Target) { x.PeriodStart, x.PeriodEnd = "", "" },
		"a billing pair":               func(x *Target) { x.BillingStart, x.BillingEnd = "charge_start", "charge_end" },
		"an unknown model":             func(x *Target) { x.Model = "resale" },
	} {
		h := newHarness(t, nil)
		stated := SaleChargeTarget()
		stated.Fields = append([]Field(nil), stated.Fields...)
		change(&stated)
		wantErr(t, h.r.DeclareTarget(stated), ErrInvalid, name)
	}
	h := newHarness(t, nil)
	costly := testTarget()
	costly.Fields = append(append([]Field(nil), costly.Fields...), Field{Name: "sale", Kind: Cost, Cost: Sale})
	wantErr(t, h.r.DeclareTarget(costly), ErrInvalid, "a sale field in a cost target")
	h.declare(fullEntries())
	h.saleModel()
	crossed := saleEntries()
	crossed[0] = from("sale_amount", "BilledCost", Cost, Billed)
	_, err := h.r.DeclareMapping(saleKey, 1, crossed)
	wantErr(t, err, ErrRejected, "a cost source into the sale amount")
	into := fullEntries()
	into[0] = from("billed", "SaleAmount", Cost, Sale)
	_, err = h.r.DeclareMapping(mapping, 1, into)
	wantErr(t, err, ErrRejected, "a sale source into a cost field")
	before := h.r.dump()
	for name, s := range map[string]RunSpec{
		"a sale run without a sales feed":    func() RunSpec { s := saleSpec("s1", 1); s.Feed = ""; return s }(),
		"a sale run fed by provider costs":   func() RunSpec { s := saleSpec("s1", 1); s.Feed = ProviderFeed; return s }(),
		"a cost run fed by a pro forma":      func() RunSpec { s := spec("c1", 1, 1); s.Feed = ProFormaFeed; return s }(),
		"a cost run fed by distributor data": func() RunSpec { s := spec("c1", 1, 1); s.Feed = DistributorFeed; return s }(),
		"an unknown feed":                    func() RunSpec { s := saleSpec("s1", 1); s.Feed = "invoice"; return s }(),
	} {
		_, err := h.r.Open(s)
		wantErr(t, err, ErrRejected, name)
	}
	_, err = h.r.Open(func() RunSpec { s := saleSpec("s1", 1); s.Feed = "pro forma"; return s }())
	wantErr(t, err, ErrInvalid, "a malformed feed")
	h.unchanged(before, "mixed runs")
}

func TestSaleAndCostRowsNeverMix(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(fullEntries())
	h.saleModel()
	cost := spec("c1", 1, 2)
	cost.Feed = ProviderFeed
	h.open(cost)
	h.check("c1", 1, good("a", "1.25", "USD", "SaleAmount", "500"), good("b", "2", "USD"))
	costView := h.close("c1")
	h.open(saleSpec("s1", 3))
	h.check("s1", 1, saleRow("a", "123456789012.3456"), saleRow("b", "0.0001"), saleRow("c", "1000000000000"))
	saleView := h.close("s1")
	if costView.Model != CostModel || saleView.Model != SaleCharge {
		t.Fatal(costView.Model, saleView.Model)
	}
	if len(costView.Sums) != 3 || costView.Sums["billed"]["USD"] != "3.25" || costView.Sums["sale_amount"] != nil {
		t.Fatalf("cost sums %v", costView.Sums)
	}
	if len(saleView.Sums) != 1 || saleView.Sums["sale_amount"]["USD"] != "123456789012.3457" {
		t.Fatalf("sale sums %v", saleView.Sums)
	}
	if counts(saleView) != "3=2+1+0" || h.findings("s1") != "1.3/c/sale_amount:outside_profile" {
		t.Fatal(counts(saleView), h.findings("s1"))
	}
	if !strings.Contains(strings.Join(saleView.Unused.Items, ","), "BilledCost") || !strings.Contains(strings.Join(costView.Unused.Items, ","), "SaleAmount") {
		t.Fatal("a column of the other kind was used", saleView.Unused, costView.Unused)
	}
	for _, row := range h.rows("s1") {
		for name := range row.Cells {
			if name == "billed" || name == "effective" || name == "list" {
				t.Fatal("a sale row holds a cost field", row)
			}
		}
	}
	if repeat, err := h.r.Open(saleSpec("s1", 3)); err != nil || repeat != Closed {
		t.Fatal(repeat, err)
	}
	other := saleSpec("s1", 3)
	other.Feed = DistributorFeed
	_, err := h.r.Open(other)
	wantErr(t, err, ErrConflict, "the feed is part of the run")
}

func TestTheModelAndFeedEnterTheEncodingOnlyWhenSet(t *testing.T) {
	for _, value := range []any{testTarget(), spec("r1", 1, 1), RunView{}} {
		data, err := json.Marshal(value)
		if err != nil || strings.Contains(string(data), `"Model"`) || strings.Contains(string(data), `"Feed"`) {
			t.Fatalf("%s %v", data, err)
		}
	}
	data, err := json.Marshal(SaleChargeTarget())
	if err != nil || !strings.HasSuffix(string(data), `"Model":"sale_charge"}`) {
		t.Fatalf("%s %v", data, err)
	}
}
