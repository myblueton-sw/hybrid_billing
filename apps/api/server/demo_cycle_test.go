package server

import (
	"os"
	"slices"
	"testing"
	"time"
)

func collectSampleCycle(t *testing.T, dir string) *demoCycle {
	t.Helper()
	c := openCycle(dir)
	now := time.Now()
	change := func(action string, provider string) error {
		return c.change(cycleCommand{Action: action, Provider: provider, Revision: c.book.Revision}, "operator", now)
	}
	if change("connect", "aws") != nil || change("pause", "") != nil || c.tick(now) != nil || c.book.pending() != 1 || change("resume", "") != nil || change("connect", "all") != nil {
		t.Fatal("access")
	}
	for i := 0; i < 7; i++ {
		if err := c.tick(now); err != nil {
			t.Fatal(i, err)
		}
	}
	if c.book.pending() != 0 {
		t.Fatal("incomplete")
	}
	return c
}
func TestDemoBillingCycle(t *testing.T) {
	dir := t.TempDir()
	c := openCycle(dir)
	action := func(a, period, p, target string) error {
		return c.change(cycleCommand{a, period, p, target, c.book.Revision}, "operator", time.Now())
	}
	if action("settle", "2026-01", "", "") == nil || action("issue", "2026-01", "", "") == nil {
		t.Fatal("incomplete")
	}
	c = collectSampleCycle(t, dir)
	if c.change(cycleCommand{Action: "settle", Period: "2026-01", Revision: 1}, "operator", time.Now()) != errSimulationConflict {
		t.Fatal("stale")
	}
	for i, period := range cyclePeriods {
		r, err := c.book.summary(period)
		if err != nil || !r.ready() || r.Cost != []int{1416898, 1452933}[i] || r.Rows != []int{1303, 1177}[i] || r.Estimate != []int{26503, 26877}[i] || r.Usage <= 0 {
			t.Fatal(period, r.cycleAmounts, r.Rows, err)
		}
		if action("map", period, "coreweave", "checkout") == nil || action("map", period, "aws", "unmapped") != nil || action("settle", period, "", "") == nil {
			t.Fatal("unallocated")
		}
		for _, mode := range []string{"checkout", "insights", "shared", "auto"} {
			if err := action("map", period, "aws", mode); err != nil {
				t.Fatal(err)
			}
			s, err := c.book.summary(period)
			if err != nil || !s.ready() || s.Cost != r.Cost || mode == "auto" && cycleDigest(s) != cycleDigest(r) {
				t.Fatal(mode)
			}
		}
		if err := action("settle", period, "", ""); err != nil {
			t.Fatal(err)
		}
		if action("map", period, "aws", "shared") == nil {
			t.Fatal("not locked")
		}
		if err := action("issue", period, "", ""); err != nil {
			t.Fatal(err)
		}
		if action("issue", period, "", "") == nil {
			t.Fatal("duplicate")
		}
		digest := cycleDigest(c.book)
		c = openCycle(dir)
		if c.failure != nil || cycleDigest(c.book) != digest {
			t.Fatal("restart", c.failure)
		}
		doc := c.book.Closed[period].Invoice
		if doc.Number != []string{"DEMO-000001", "DEMO-000002"}[i] || len(doc.Draft.Lines) != 19 || doc.Draft.Total != []string{"14168.98", "14529.33"}[i] || doc.Approver == doc.Submitter {
			t.Fatal(doc.Number)
		}
	}
	p, _ := sourceProfile("aws")
	r := c.book.Sources["aws"].Receipts["2026-01"]
	r.Data.Rows = slices.Clone(r.Data.Rows)
	r.Data.Rows[31] = r.Data.Rows[0]
	if _, err := allocateReceipt(p, "2026-01", r, "auto"); err == nil {
		t.Fatal("duplicate usage")
	}
	r = c.book.Sources["aws"].Receipts["2026-01"]
	r.Data.Rows = append(slices.Clone(r.Data.Rows), r.Data.Rows[62])
	if _, err := allocateReceipt(p, "2026-01", r, "auto"); err == nil {
		t.Fatal("duplicate credit")
	}
	c.book.Closed["2026-02"].Invoice.Digest = "invalid"
	if c.book.valid() {
		t.Fatal("corrupt snapshot")
	}
	if splitCycle(-1) != -1 || splitCycle(-450) != -270 {
		t.Fatal("signed residual")
	}
	if os.WriteFile(c.file, []byte("{}"), 0600) != nil || openCycle(dir).failure == nil {
		t.Fatal("corrupt file")
	}
}
