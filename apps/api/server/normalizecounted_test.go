package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func TestTheSampleRunIsCountedAndKeptThroughALostOriginal(t *testing.T) {
	f := setup(t, SeedSample).ready()
	p := f.s.chargeProducer
	run, err := p.normal.Run(SampleWorkspace, "sample-normalized-charge")
	if err != nil {
		t.Fatal(err)
	}
	key := normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target}
	view, err := p.normal.Effective(SampleWorkspace, key)
	if err != nil || view.Run != "sample-normalized-charge" || !view.Usable || view.Standing != normalize.Counted {
		t.Fatalf("%+v %v", view, err)
	}
	artifact, err := p.intake.Artifact(SampleWorkspace, "sample-charge-source")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.intake.MarkUnavailable(SampleWorkspace, "sample-charge-source"); err != nil {
		t.Fatal(err)
	}
	if view, err := p.normal.Effective(SampleWorkspace, key); err != nil || view.Run != "sample-normalized-charge" || view.Usable || view.Standing != normalize.StandingUnavailable {
		t.Fatalf("a lost original keeps the pointer: %+v %v", view, err)
	}
	if err := p.intake.Reattach(SampleWorkspace, "sample-charge-source", artifact.Spec.Bytes); err != nil {
		t.Fatal(err)
	}
	if view, err := p.normal.Effective(SampleWorkspace, key); err != nil || view.Run != "sample-normalized-charge" || !view.Usable {
		t.Fatalf("after re-attach: %+v %v", view, err)
	}
}
