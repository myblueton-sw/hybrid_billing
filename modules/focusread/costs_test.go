package focusread

import (
	"context"
	"strings"
	"testing"
)

func TestScopedCosts(t *testing.T) {
	for _, change := range []string{"", "period", "missing", "digest", "duplicate"} {
		t.Run("verified-"+change, func(t *testing.T) {
			ctx := context.Background()
			ex := buildExport(t, testExec, -1)
			store := &mapStore{objects: ex.objects()}
			req := testRequest(t)
			req.ExpectedExportARN = "arn:aws:bcm-data-exports:us-east-1:" + testAccount + ":export/" + testExport + "-0000"
			req.SubAccountID = testAccount
			for i, f := range ex.files {
				row := testAccount + ",2027-01-01T00:00:00Z,2027-02-01T00:00:00Z,"
				data := row + "Compute,USD,1.01\n" + row + "Storage,EUR,2\n"
				if i == 1 {
					data = row + "Compute,USD,-0.99\n"
					if change == "period" {
						data = strings.Replace(data, "02-01", "02-02", 1)
					}
					if change == "missing" {
						data = strings.Replace(data, "-0.99", "", 1)
					}
				}
				store.objects[f.key] = gz(t, "SubAccountId,BillingPeriodStart,BillingPeriodEnd,ServiceName,BillingCurrency,BilledCost\n"+data)
			}
			r, err := Read(ctx, store, req)
			if err != nil || r.State != Complete {
				t.Fatal(r.State, err)
			}
			if change == "digest" {
				r.Files[1].SHA256 = "invalid"
			}
			if change == "duplicate" {
				r.Files[1] = r.Files[0]
			}
			out, err := Costs(ctx, req, r)
			if change != "" {
				if err == nil || out != nil {
					t.Fatal("invalid snapshot accepted")
				}
				return
			}
			if err != nil || len(out) != 4 || out[0].Currency != "EUR" || !out[1].Total || out[2].Service != "Compute" || out[3].Amount != "0.02" || !out[3].Total {
				t.Fatal(out, err)
			}
		})
	}
}

func TestFocusExponent(t *testing.T) {
	for input, want := range map[string]string{"-1.25E-7": "-0.000000125", "8e+2": "800", "9e-18": "0.000000000000000009", "12.30E-1": "1.23"} {
		v, e := ParseAmount(input)
		if e != nil || v.String() != want {
			t.Fatal(input, v, e)
		}
	}
	for _, input := range []string{"1e999", "1E-19", "NaN", "1.2e", "1e20"} {
		if _, e := ParseAmount(input); e == nil {
			t.Fatal(input)
		}
	}
}
