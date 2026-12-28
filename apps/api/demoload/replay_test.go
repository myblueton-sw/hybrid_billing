package demoload

import (
	"bytes"
	"encoding/csv"
	"os"
	"slices"
	"testing"
	"time"
)

func TestPinnedReplayProjection(t *testing.T) {
	path := os.Getenv("HB_FOCUS_REPLAY_TEST")
	if path == "" {
		t.Skip("local official FOCUS summary required")
	}
	replay, err := ReadReplay(path)
	if err != nil {
		t.Fatal(err)
	}
	data, rows, err := replay.Project(time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC))
	if err != nil || len(data.Files) != 4 || data.Rows() != 142 {
		t.Fatal(err)
	}
	expected := map[string]string{"demo-media": "1030.77422247492", northCustomer: "30965.7974227895", "demo-fintech": "70846.08820320556", "demo-retail": "3.108526"}
	amounts := map[string][]string{}
	total, missing := 0, 0
	for _, r := range rows {
		total += r.Rows
		if r.Currency == "" {
			missing += r.Rows
		}
		if r.Provider == "Oracle" && (r.Charge != "Usage" || r.Month != "2024-09" || r.Service == "KMS" || r.Service == "TELEMETRY") || r.Currency != "USD" || r.Charge == "Tax" {
			if r.Customer != "" || r.Request != "" || r.Contract != "" {
				t.Fatal("held item allocated")
			}
			continue
		}
		if r.Request == "" || r.Contract != customerOf(r.Customer).Contract {
			t.Fatal("unlinked charge")
		}
		amounts[r.Customer] = append(amounts[r.Customer], r.Billed)
	}
	if total != 5488359 || missing != 227 {
		t.Fatal(total, missing)
	}
	for _, file := range data.Files {
		customer := file.Account.Customer
		var discounts []string
		for _, line := range file.ReplayLines {
			if line.Discount != "" {
				discounts = append(discounts, line.Discount)
			}
		}
		percent := map[string]string{northCustomer: "0.03", "demo-retail": "0.04", "demo-fintech": "0.05", "demo-media": "0.1"}[customer]
		if !slices.Equal(discounts, []string{percent}) {
			t.Fatal(customer, discounts)
		}
		sum, err := exactSum(amounts[customer])
		if err != nil || sum != expected[customer] || file.Total != sum || file.Label() != "2027-01" {
			t.Fatal(customer, sum, err)
		}
		if customer == "demo-media" {
			records, err := csv.NewReader(bytes.NewReader(file.Raw)).ReadAll()
			if err != nil || len(records) != 9 || file.Account.Provider != "sample-provider-05" {
				t.Fatal(err, file.Account)
			}
			bundles := map[string]string{"Oracle networking": "5.06981905", "Oracle storage": "11.12724676554"}
			var costs []string
			for _, record := range records[1:] {
				service := record[slices.Index(datasetColumns, "ServiceName")]
				if want, ok := bundles[service]; ok {
					if got := record[slices.Index(datasetColumns, "BilledCost")]; got != want {
						t.Fatal(service, got)
					}
					delete(bundles, service)
				}
				category := record[slices.Index(datasetColumns, "ServiceCategory")]
				if category == "" || category == "Others" || record[slices.Index(datasetColumns, "ProviderName")] != "Oracle" {
					t.Fatal(category)
				}
				costs = append(costs, record[slices.Index(datasetColumns, "EffectiveCost")])
			}
			if value, err := exactSum(costs); err != nil || value != "850" || len(bundles) != 0 {
				t.Fatal(value, err)
			}
		}
		delete(expected, customer)
	}
	if len(expected) != 0 {
		t.Fatal("missing customer")
	}
}
func TestRejectForeignReplay(t *testing.T) {
	path := t.TempDir() + "/other.json"
	if err := os.WriteFile(path, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadReplay(path); err == nil {
		t.Fatal("untrusted summary")
	}
}
