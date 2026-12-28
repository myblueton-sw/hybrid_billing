package demoload

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDemoFocusProfiles(t *testing.T) {
	expected := map[string]int{"1.0": 43, "1.1": 50, "1.2": 57, "1.3": 65, "1.4": 65}
	for version, n := range expected {
		if len(standardFields[version]) != n {
			t.Fatal(version)
		}
	}
	counts := []int{40, 29, 57, 49, 43, 37, 44, 45, 34, 60, 105, 38, 48, 47, 54, 65, 61, 49, 56, 42, 65}
	if len(FocusProfiles()) != len(counts) {
		t.Fatal("profile count")
	}
	seen := map[string]bool{}
	for i, p := range FocusProfiles() {
		cols := p.Columns()
		if seen[p.ID] || len(cols) != counts[i] || !strings.HasPrefix(p.Guide, "https://") {
			t.Fatal(p.ID, len(cols))
		}
		seen[p.ID] = true
		if p.ID == "ovh" || p.ID == "grafana" {
			referenced := 0
			for _, f := range cols {
				if f.Evidence == "reference" {
					referenced++
				}
			}
			if p.ID == "ovh" && referenced != 8 || p.ID == "grafana" && referenced != 2 {
				t.Fatal(p.ID, referenced)
			}
		}
		names := headers(cols)
		if slices.Contains(names, "BilledCost") == (p.ID == "coreweave") {
			t.Fatal(p.ID)
		}
		for j, f := range cols {
			if slices.Index(names, f.Name) != j {
				t.Fatal(p.ID, f.Name)
			}
		}
		for _, day := range []int{1, 7, 31} {
			d, err := p.Delivery(day)
			if err != nil {
				t.Fatal(p.ID, err)
			}
			rows, err := p.Verify(d)
			if err != nil || len(rows) != 2 && !p.Cumulative || p.Cumulative && len(rows) != day*2 {
				t.Fatal(p.ID, day, err)
			}
			for _, r := range rows {
				for j, f := range cols {
					v := r[j]
					if v == "" {
						if !f.Nullable && !slices.Contains(strings.Fields(p.empty), f.Name) {
							t.Fatal(p.ID, f.Name, "unexpected null")
						}
						continue
					}
					switch f.Type {
					case "Decimal":
						if _, err := strconv.ParseInt(strings.Replace(v, ".", "", 1), 10, 64); err != nil {
							t.Fatal(p.ID, f.Name)
						}
					case "JSON":
						if !json.Valid([]byte(v)) {
							t.Fatal(p.ID, f.Name)
						}
					case "Date/Time":
						if _, err := time.Parse(time.RFC3339, v); err != nil {
							t.Fatal(p.ID, f.Name)
						}
					case "String", "Boolean":
					default:
						t.Fatal(f)
					}
				}
			}
			if _, err = p.Verify(DemoDelivery{day, d.Parts[:1]}); err == nil {
				t.Fatal("incomplete")
			}
			d.Parts[1] = d.Parts[0]
			if _, err = p.Verify(d); err == nil {
				t.Fatal("repeated partition")
			}
		}
	}
}
