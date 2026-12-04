package server

import (
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func TestAStatementReadKeepsEveryMicrojouleAndNamesNoWithheldHost(t *testing.T) {
	const seeds = 200
	withheldTotal, unfiltered := 0, 0
	for seed := range seeds {
		random := rand.New(rand.NewSource(int64(seed)))
		digits := make([]byte, 1+random.Intn(25))
		for index := range digits {
			digits[index] = byte('0' + random.Intn(10))
		}
		total, _ := new(big.Int).SetString(string(digits), 10)
		view := vmhistory.StatementView{ID: "st", Source: "vc-1", Statement: vmhistory.Statement{Organization: "org-1", Microjoules: total.String()}}
		hosts := map[string]bool{}
		for n := range random.Intn(6) {
			host := fmt.Sprintf("cited-%d", n)
			view.Statement.Citations = append(view.Statement.Citations, vmhistory.Citation{Host: host, Record: "att", Microjoules: "1"})
		}
		for n := range random.Intn(12) {
			host := fmt.Sprintf("other-%d", random.Intn(5))
			switch random.Intn(3) {
			case 0:
				host = fmt.Sprintf("cited-%d", n)
			case 1:
				host = fmt.Sprintf("shared-%d", n)
				hosts[host] = true
			}
			view.Statement.Excluded = append(view.Statement.Excluded, vmhistory.Exclusion{Host: host, Reasons: []string{"host_incomplete"}})
		}
		cited := map[string]bool{}
		for _, c := range view.Statement.Citations {
			cited[c.Host] = true
		}
		known := map[string]bool{}
		for host := range hosts {
			known[host] = true
		}
		for host := range cited {
			known[host] = true
		}
		body := vmStatementBody(view, known)
		line := body["line"].(map[string]any)
		whole, fraction, _ := strings.Cut(line["quantity"].(string), ".")
		quantity := whole + fraction + strings.Repeat("0", vmQuantumDigits-len(fraction))
		steps, _ := new(big.Int).SetString(quantity, 10)
		remainder, _ := new(big.Int).SetString(line["remainder_microjoules"].(string), 10)
		back := new(big.Int).Add(new(big.Int).Mul(steps, big.NewInt(vmMicrojoulesPerStep)), remainder)
		if back.Cmp(total) != 0 || remainder.Cmp(big.NewInt(vmMicrojoulesPerStep)) >= 0 || remainder.Sign() < 0 {
			t.Fatalf("seed %d: %s kWh and %s µJ do not give %s", seed, line["quantity"], remainder, total)
		}
		shown, _ := body["statement"].(map[string]any)["excluded"].([]any)
		withheld := body["exclusions_withheld"].(int)
		if digest, held := body["digest"]; held != (withheld == 0) || held && digest != vmDigest(view.Statement) {
			t.Fatalf("seed %d: digest %v with %d withheld", seed, digest, withheld)
		}
		if len(shown)+withheld != len(view.Statement.Excluded) {
			t.Fatalf("seed %d: %d shown and %d withheld of %d", seed, len(shown), withheld, len(view.Statement.Excluded))
		}
		for _, row := range shown {
			host := row.(map[string]any)["host"].(string)
			if !cited[host] && !known[host] {
				t.Fatalf("seed %d: %s is shown", seed, host)
			}
		}
		for _, excluded := range view.Statement.Excluded {
			if !cited[excluded.Host] && !known[excluded.Host] && strings.Contains(fmt.Sprint(body), excluded.Host) {
				t.Fatalf("seed %d: the withheld host %s is named", seed, excluded.Host)
			}
		}
		withheldTotal += withheld
		if withheld == 0 {
			unfiltered++
		}
	}
	if withheldTotal < 200 || unfiltered < 20 {
		t.Fatalf("coverage: %d withheld exclusions", withheldTotal)
	}
}
