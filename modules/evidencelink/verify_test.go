package evidencelink

import (
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

func TestLinkedBundleIsReproducibleUntilAnItemIsLost(t *testing.T) {
	f := newFixture(t)
	out := f.verify("b1", f.items, "run-1")
	if !out.Reproducible || len(out.Reasons) != 0 || out.Proof == "" {
		t.Fatalf("outcome %+v", out)
	}
	spec := f.bundle("b1", f.items)
	spec.Linked = out.Proof
	if _, err := f.registry.Confirm(spec); err != nil {
		t.Fatal(err)
	}
	plain := f.bundle("b2", f.items)
	if _, err := f.registry.Confirm(plain); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"b1": evidence.Reproducible, "b2": evidence.Held} {
		view, err := f.registry.Inspect("ws1", id)
		if err != nil || view.Verdict != want {
			t.Fatalf("%s: %v %v", id, view.Verdict, err)
		}
	}
	held, err := f.registry.Artifact("ws1", "map-p")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.registry.ReportLoss("ws1", "map-p", evidence.Product, held.Instances[0].Custody.Location, evidence.Corrupted); err != nil {
		t.Fatal(err)
	}
	view, err := f.registry.Inspect("ws1", "b1")
	if err != nil || view.Verdict != evidence.Broken || view.BrokenTotal != 1 {
		t.Fatalf("after loss: %+v %v", view, err)
	}
	f.at = f.at.Add(time.Hour)
	again := f.verify("b3", f.items, "run-1")
	f.refused(again, "bytes_unavailable:mapping:map-p", "lost producer encoding")
}
