package server

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
)

func TestDemoSealRestart(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.PersistDemo = true
	f = f.demoReady()
	if f.demoLoadCall("POST", f.as(AdminLogin)).status != 202 || f.demoLoadSettled().State != demoLoadDone {
		t.Fatal("demo load")
	}
	ids := slices.Sorted(maps.Keys(f.s.financialCharges))
	if len(ids) == 0 {
		t.Fatal("no charges")
	}
	id := ids[0]
	b := f.s.financialCharges[id]
	f.ok(t, "approve", f.run(f.as(AdminLogin), "financial_charge.approve", id, map[string]string{"digest": b.Digest}), approvals.StateApproved, "")
	before := f.s.captureDemoSeals()
	if len(before) != 1 {
		t.Fatal("missing seal at approval")
	}
	check := func(s *Server) {
		c, body, err := s.chargeProducer.candidates.financialRecord(SampleWorkspace, b.Candidate)
		if err != nil {
			t.Fatal(err)
		}
		label, err := s.preserve.sealedResult(SampleWorkspace, id, body)
		if err != nil || label != c.Envelope.Schema {
			t.Fatal("missing seal", err)
		}
		if _, err := s.preserve.sealedResult(SampleWorkspace, id, append(body, 0)); err == nil {
			t.Fatal("changed result accepted")
		}
	}
	check(f.s)
	f.must(f.s.Close())
	g := setupDemo(t, SeedSample, true)
	g.s.cfg.PersistDemo = true
	g.s.cfg.Data = f.s.cfg.Data
	*g.now = f.now.Add(time.Minute)
	g = g.demoReady()
	defer g.s.Close()
	check(g.s)
	after := g.s.captureDemoSeals()
	if !before[id].Spec.RetainUntil.Equal(after[id].Spec.RetainUntil) || !maps.EqualFunc(before[id].Anchors, after[id].Anchors, time.Time.Equal) {
		t.Fatal("retention changed")
	}
}
