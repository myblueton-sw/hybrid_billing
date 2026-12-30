package issuance

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"slices"
	"testing"
)

func TestNetDetailAdmission(t *testing.T) {
	f := standard(t)
	rows := []NetRow{{"b", "110"}, {"a", "100"}}
	data, v, err := NetDetail("ws", digestA, "USD", 2, rows)
	if err != nil || v.Total != "210" || v.Rows != 2 || v.Digest != fmt.Sprintf("%x", sha256.Sum256(data)) || v.Digest == digestA || rows[0].ID != "b" {
		t.Fatal(v, err)
	}
	slices.Reverse(rows)
	other, w, err := NetDetail("ws", digestA, "USD", 2, rows)
	if err != nil || w != v || !bytes.Equal(data, other) {
		t.Fatal("order")
	}
	_, foreign, err := NetDetail("elsewhere", digestA, "USD", 2, rows)
	if err != nil || foreign.Digest == v.Digest {
		t.Fatal("workspace")
	}
	d := draftOf("mixed", "inv", Line{Text: "A", Amount: "100"}, Line{Text: "tax", Amount: "10", Tax: true}, Line{Text: "B", Amount: "110"}, Line{Text: "tax", Amount: "11", Tax: true})
	d.Currency = "USD"
	d.Detail = &Detail{Artifact: digestA, Digest: v.Digest, Rows: v.Rows, Total: "220"}
	f.details.facts["ws|"+digestA] = v
	expect(t, "quote", second(f.r.Submit("ws", d, human("clerk"))), ReasonDetailMismatch)
	d.Detail.Total = v.Total
	d.Detail.Digest = foreign.Digest
	expect(t, "foreign", second(f.r.Submit("ws", d, human("clerk"))), ReasonDetailUnverified)
	d.Detail.Digest = v.Digest
	f.issued(t, d)
	c := draftOf("bypass", "crn", Line{Text: "partial", Amount: "1"})
	c.Original, c.Currency = d.ID, d.Currency
	expect(t, "missing allocation", second(f.r.Submit("ws", c, human("clerk"))), ReasonCreditMismatch)
}

func TestNetDetailBounds(t *testing.T) {
	for _, rows := range [][]NetRow{nil, {{"a", "1"}, {"a", "2"}}, {{"a", "0"}}, {{"a", "1.00"}}, {{"a", "0.001"}}} {
		if _, _, err := NetDetail("ws", digestA, "USD", 2, rows); err == nil {
			t.Fatal(rows)
		}
	}
	for scale, value := range []string{"10", "0.1", "0.01"} {
		_, v, err := NetDetail("ws", digestA, "USD", scale, []NetRow{{"a", value}})
		if err != nil || v.Total != value {
			t.Fatal(v, err)
		}
	}
}
