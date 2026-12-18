package demoload

import (
	"os"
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
	if err != nil || len(data.Files) != 3 || data.Rows() != 134 {
		t.Fatal(err)
	}
	expected := map[string]string{northCustomer: "30965.7974227895", "demo-fintech": "70846.08820320556", "demo-retail": "3.108526"}
	amounts := map[string][]string{}
	total, missing := 0, 0
	for _, r := range rows {
		total += r.Rows
		if r.Currency == "" {
			missing += r.Rows
		}
		if r.Provider == "Oracle" || r.Currency != "USD" || r.Charge == "Tax" {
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
		sum, err := exactSum(amounts[customer])
		if err != nil || sum != expected[customer] || file.Total != sum || file.Label() != "2027-01" {
			t.Fatal(customer, sum, err)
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
