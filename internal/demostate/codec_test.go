package demostate

import (
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
	"math/big"
	"testing"
)

func TestDemoCheckpointRoundtrip(t *testing.T) {
	a, _ := exact.Units(big.NewInt(-1), 0)
	b, _ := exact.Units(big.NewInt(3), 0)
	q, _ := a.Over(b)
	input := []*exact.Fraction{nil, &q, &q}
	w := Writer()
	if err := w.Fields(nil, &input); err != nil {
		t.Fatal(err)
	}
	data, err := w.Finish()
	if err != nil {
		t.Fatal(err)
	}
	var out []*exact.Fraction
	r := Reader(data)
	if err := r.Fields(nil, &out); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Finish(); err != nil || out[0] != nil || out[1] != out[2] || out[1].Text() != "-1/3" {
		t.Fatal("fraction or shared reference changed")
	}
	for i := range data {
		if Reader(data[:i]).Fields(nil, &out) == nil {
			t.Fatalf("accepted truncation %d", i)
		}
	}
}
