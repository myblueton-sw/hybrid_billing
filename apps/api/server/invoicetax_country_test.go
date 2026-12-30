package server

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
)

func TestInvoiceTaxCountryScenarios(t *testing.T) {
	runCountryScenarios(t, nil)
}

func runCountryScenarios(t *testing.T, cases *countryInvoices) {
	f, _, _, _, _ := subjectWorld(t)
	candidate, err := f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "subject-candidate")
	f.must(err)
	raw, err := json.Marshal(candidate.Envelope)
	f.must(err)
	for _, region := range []struct {
		name, jurisdiction, currency, location string
		scale                                  int
		rate                                   int64
	}{
		{"KR", "KR", "KRW", "KR-Seoul", 0, 100000},
		{"US-DE-CA-SF", "US-CA-SF", "USD", "US-CA-SF", 2, 82500},
		{"AE", "AE", "AED", "AE-Dubai", 2, 50000},
		{"SA", "SA", "SAR", "SA-Riyadh", 2, 150000},
	} {
		t.Run(region.name, func(t *testing.T) {
			var env chargeEnvelope
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Fatal(err)
			}
			in := &env.Input
			in.Normalized.Document.Currency = region.currency
			in.Normalized.BillingProfile.Currency = region.currency
			env.Result.Currency = region.currency
			for i := range in.Lines {
				in.Lines[i].Currency = region.currency
				in.Lines[i].Cost = "10"
			}
			for i := range env.Result.Charges {
				env.Result.Charges[i].Amount = "10000"
			}
			env.Result.Total = "20000"
			digest, err := normalizedDigest(env)
			if err != nil {
				t.Fatal(err)
			}
			b := fixtureTaxBundle(chargeCandidate{Envelope: env, Digest: digest})
			b.Profile.Currency, b.Profile.Scale, b.Profile.RatePPM = region.currency, &region.scale, region.rate
			b.Jurisdiction = region.jurisdiction
			for i := range b.Lines {
				l := &b.Lines[i]
				l.Supplier.Currency, l.Supplier.Scale = region.currency, strconv.Itoa(region.scale)
				l.Location, l.Jurisdiction = region.location, region.jurisdiction
			}
			b.Lines[1].TaxPoint = "2026-10-15"
			unit := int64(10000)
			if region.scale == 2 {
				unit *= 100
			}
			for _, treatment := range []invoicetax.Treatment{invoicetax.Taxable, invoicetax.Exempt, invoicetax.ZeroRated, invoicetax.Pending, invoicetax.Unsupported, invoicetax.OutOfScope, invoicetax.ReverseCharge} {
				t.Run(string(treatment), func(t *testing.T) {
					for i := range b.Lines {
						b.Lines[i].Treatment = treatment
					}
					v, err := bindInvoiceTax(SampleWorkspace, digest, env, b)
					if err != nil {
						t.Fatal(err)
					}
					if v.Evidence.Jurisdiction != region.jurisdiction || region.currency == "USD" && v.Evidence.Jurisdiction != "US-CA-SF" {
						t.Fatal("incorrect jurisdiction")
					}
					total := v.Calculation.Total
					switch treatment {
					case invoicetax.Taxable:
						inclTax := (unit*region.rate + (1000000+region.rate)/2) / (1000000 + region.rate)
						exclTax := (unit*region.rate + 500000) / 1000000
						if total == nil || total.Net != 2*unit-inclTax || total.Tax != inclTax+exclTax || total.Gross != 2*unit+exclTax {
							t.Fatal(total)
						}
					case invoicetax.Exempt, invoicetax.ZeroRated:
						if total == nil || total.Net != 2*unit || total.Tax != 0 || total.Gross != total.Net {
							t.Fatal(total)
						}
					default:
						if total != nil {
							t.Fatal("unresolved treatment priced")
						}
					}
					if cases != nil {
						id := region.name + "-" + string(treatment)
						if total == nil {
							cases.Blocked = append(cases.Blocked, id)
						} else {
							doc := portalInvoice{Number: id, Issuer: "Example Cloud " + region.name, Period: "2026-10", Issued: "2026-11-01", Currency: region.currency, Tax: countryAmount(total.Tax, region.scale), Total: countryAmount(total.Gross, region.scale)}
							for _, l := range v.Calculation.Lines {
								doc.Lines = append(doc.Lines, portalLine{Service: "Cloud service " + l.ID, Amount: countryAmount(l.Split.Net, region.scale)})
							}
							cases.Issued = append(cases.Issued, doc)
						}
					}
					for _, l := range v.Calculation.Lines {
						if l.Currency != region.currency || l.Treatment != treatment || (l.Split == nil) != (total == nil) {
							t.Fatal(l.ID)
						}
					}
				})
			}
			for i := range b.Lines {
				b.Lines[i].Treatment = invoicetax.Taxable
			}
			for name, change := range map[string]func(*taxBundle){
				"currency":       func(x *taxBundle) { x.Profile.Currency = "XXX" },
				"location":       func(x *taxBundle) { x.Lines[0].Location = "" },
				"classification": func(x *taxBundle) { x.Lines[0].Category = "" },
				"buyer":          func(x *taxBundle) { x.Scope.Buyer = "" },
				"missing-rate":   func(x *taxBundle) { x.Profile.RatePPM = 0 },
				"scale":          func(x *taxBundle) { s := 1; x.Profile.Scale = &s },
			} {
				t.Run(name, func(t *testing.T) {
					if cases != nil {
						cases.Blocked = append(cases.Blocked, region.name+"-"+name)
					}
					bad := b
					bad.Lines = append([]taxLineEvidence(nil), b.Lines...)
					change(&bad)
					if v, err := bindInvoiceTax(SampleWorkspace, digest, env, bad); err == nil || v.Calculation.Total != nil {
						t.Fatal("invalid evidence priced")
					}
				})
			}
		})
	}
}
