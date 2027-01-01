package server

import (
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestInvoiceCalendar(t *testing.T) {
	for _, c := range []struct{ currency, period, instant string }{{"KRW", "2028-01", "2028-02-29T00:30:00Z"}, {"USD", "2026-12", "2027-01-31T09:30:00Z"}, {"AED", "2027-01", "2027-02-28T05:30:00Z"}, {"SAR", "2026-03", "2026-04-30T06:30:00Z"}} {
		r, _ := selfRegion(c.currency)
		p := monthlyPlan{Currency: c.currency, Zone: r.Zone, Day: 31, Hour: 9, Minute: 30}
		at, err := p.due(c.period)
		if err != nil || at.UTC().Format(time.RFC3339) != c.instant {
			t.Fatal(c, at, err)
		}
		p.Zone = "other"
		if _, err := p.due(c.period); err == nil {
			t.Fatal("wrong zone")
		}
	}
}

func TestInvoiceClaimAcrossWorkers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	if checkData(dir) != nil {
		t.Fatal("directory")
	}
	var done atomic.Int32
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() {
			s := Server{cfg: Config{InvoicePlanDir: dir}}
			if s.claimInvoicePeriod("ws", "abc", "2026-07", "inv", "digest", "job") == nil {
				done.Add(1)
			}
		})
	}
	group.Wait()
	if done.Load() != 1 {
		t.Fatal(done.Load())
	}
	restart := Server{cfg: Config{InvoicePlanDir: dir}}
	if restart.claimInvoicePeriod("ws", "abc", "2026-07", "other", "digest", "") == nil || restart.claimInvoicePeriod("ws", "abc", "2026-08", "inv", "digest", "job") != nil {
		t.Fatal("restart scope")
	}
}

func TestInvoiceCalendarPacific(t *testing.T) {
	m := mandate{Managed: true, Policy: autoPolicy{First: "2026-10", Last: "2026-10"}, Plan: monthlyPlan{Currency: "USD", Zone: pacificZone, Day: 31, Hour: 23, Minute: 45}}
	at, e := m.Plan.due(m.Policy.First)
	if e != nil || !m.validSchedule() || at.UTC().Format(time.RFC3339) != "2026-12-01T07:45:00Z" || at.Format(time.DateOnly) != "2026-11-30" {
		t.Fatal(at, e)
	}
	if (&Server{}).attemptAutomatic(m, at) != "authority" {
		t.Fatal("lost local billing month")
	}
	m.Managed = false
	if m.validSchedule() {
		t.Fatal("legacy override")
	}
	m.Managed = true
	m.Plan.Currency = "AED"
	if m.validSchedule() {
		t.Fatal("cross-region override")
	}
	m.Plan.Currency = "USD"
	m.Policy.First, m.Policy.Last = "2026-01", "2026-12"
	for _, v := range [][2]int{{8, 2}, {1, 1}} {
		m.Plan.Day, m.Plan.Hour = v[0], v[1]
		if m.validSchedule() {
			t.Fatal("DST transition", v)
		}
	}
	m.Plan.Hour = 9
	if !m.validSchedule() {
		t.Fatal("regular hour")
	}
}
