package server

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
)

func TestInvoiceTaxResultRevisionOrder(t *testing.T) {
	for seed := int64(0); seed < 128; seed++ {
		rng := rand.New(rand.NewSource(seed))
		p := financialERPResultPacket{Mode: "synthetic", Profile: "synthetic_result_one_to_one_v1", Evidence: "fixture", Preparation: "sale", PreparationDigest: strings.Repeat("a", 64), Connection: "erp", External: "inv", Currency: "USD", Customer: "customer", Period: "2026-10", Rows: []financialERPResultRow{{ID: "r", Line: "line", Product: "p", Unit: "u", Net: "10", Tax: "1", Quantity: "1"}}}
		init := saleState{Ready: p.PreparationDigest, Reservation: saleReservation{Submission: erpledger.Submission{Connection: p.Connection}}}
		f := taxFreeze{workspace: SampleWorkspace, sales: map[string]saleState{"sale": init}}
		latest := 0
		held := false
		order := rng.Perm(1 + rng.Intn(8))
		for i, n := range order {
			p.Revision = n + 1
			raw := taxResultRaw(t, p)
			event := saleEvent{Action: "receipt", Workspace: SampleWorkspace, Key: "sale", Receipt: &saleReceipt{Raw: raw, Gross: "11"}}
			next, ok := f.saleTransition(event)
			if !ok {
				t.Fatalf("seed %d lost receipt", seed)
			}
			f.sales = next
			if p.Revision < latest {
				held = true
			}
			if !held {
				latest = p.Revision
			}
			s := next["sale"]
			if s.Held != held || s.Revision != latest || len(s.History) != i+1 || s.History[i].Raw != raw {
				t.Fatalf("seed %d order %v", seed, order)
			}
			if _, accepted := f.saleTransition(event); accepted {
				t.Fatalf("seed %d duplicate journal event", seed)
			}
		}
	}
}
