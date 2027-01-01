package server

import (
	"github.com/myblueton-sw/hybrid_billing/apps/api/internal/erpconnect"
	"testing"
	"time"
)

func TestRecurringMSP(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	input := scheduledTestRows()
	load := func() *sampleLedger {
		sim := openSimulation(dir)
		sim.inputs = func() ([]scheduledInput, error) { return input, nil }
		sim.pollLedger(0, now)
		l := sim.ledgers[0]
		if l.failure != nil {
			t.Fatal(l.failure)
		}
		return l
	}
	l := load()
	binding := cycleDigest("local")
	for _, m := range portfolioPeriods[:2] {
		for _, action := range []string{"settle", "close"} {
			if e := l.change(ledgerCommand{Version: l.version(), Month: m, Action: action}, now); e != nil {
				t.Fatal(e)
			}
		}
	}
	policy := func(r monthlyRule) {
		v := l.scheduleVersion(binding)
		if e := l.updateSchedules(SampleAdmin, "propose", v, binding, r); e != nil {
			t.Fatal(e)
		}
		if l.updateSchedules(SampleAdmin, "approve", l.scheduleVersion(binding), binding, r) == nil || l.updateSchedules(SampleAdmin2, "approve", v, binding, r) == nil || l.updateSchedules(SampleAdmin2, "approve", l.scheduleVersion(binding), "other", r) == nil {
			t.Fatal("unbound approval")
		}
		if e := l.updateSchedules(SampleAdmin2, "approve", l.scheduleVersion(binding), binding, r); e != nil {
			t.Fatal(e)
		}
	}
	policy(monthlyRule{Contract: "C0001-01", Mode: "exclude"})
	policy(monthlyRule{"*", "monthly", portfolioPeriods[0], portfolioPeriods[3], 31, 12, 15})
	allow := func(string, string, string) bool { return true }
	decisions := 0
	beforeIssue := l.scheduleVersion(binding)
	if l.issueDue(0, now, binding, func(string, string, string) bool { decisions++; return decisions < 2 }) != errPortfolioDenied || len(l.state.Months[portfolioPeriods[0]].Documents) > 0 {
		t.Fatal("partial authorization")
	}
	for i, m := range portfolioPeriods {
		if e := l.issueDue(i, now, binding, allow); e != nil {
			t.Fatal(e)
		}
		f := l.state.Months[m]
		if i > 1 {
			if len(f.Documents) != 0 || f.Locked != nil {
				t.Fatal("touched open month")
			}
			continue
		}
		if f.Split || f.Final != nil || len(f.Automatic) != 1999 || len(f.Documents) >= 6000 || len(f.Documents) < 5990 {
			t.Fatal("partial", len(f.Documents), len(f.Automatic))
		}
		for _, j := range f.recurringJobs(m) {
			if j.Contract == "C0001-01" || j.Key != recurringKey(m, j.Account) || j.Number == "" || j.Charge <= 0 {
				t.Fatal("unexpected document")
			}
		}
	}
	l = load()
	if beforeIssue != l.scheduleVersion(binding) {
		t.Fatal("issue invalidated settings")
	}
	v := l.version()
	if l.issueDue(0, now, binding, allow) != nil || l.version() != v {
		t.Fatal("reissued")
	}
	policy(monthlyRule{Contract: "C0001-01", Mode: "inherit"})
	if l.issueDue(0, now, binding, allow) != nil || !l.state.Months[portfolioPeriods[0]].Split {
		t.Fatal("inherit")
	}
	m := portfolioPeriods[1]
	before := l.state.Months[m].Documents
	if e := l.change(ledgerCommand{Action: "split", Month: m, Version: l.version()}, now); e != nil {
		t.Fatal(e)
	}
	l = load()
	f := l.state.Months[m]
	if !f.Split || len(f.Documents) != 6000 {
		t.Fatal("incomplete")
	}
	c := f.cohort(m, false)
	if c.Count != len(f.Documents)-len(before) || c.Count == 0 {
		t.Fatal("auto invoices counted in manual transfer")
	}
	for k, v := range before {
		if f.Documents[k].Digest != v.Digest {
			t.Fatal("changed prior")
		}
	}
}

func TestRecurringMissingAttempt(t *testing.T) {
	for _, name := range []string{"draft-", "posted-"} {
		host := &recurringHost{dir: t.TempDir(), customers: map[string]erpconnect.Scope{"C0001": {}}}
		job := recurringJob{Month: "2025-11", Customer: "C0001", Account: "C0001-test", Charge: 50}
		job.Key = recurringKey(job.Month, job.Account)
		if exclusiveInvoiceFile(host.dir, name+job.Key+".json", []byte("{}")) != nil {
			t.Fatal("receipt")
		}
		if host.exchange(job, func() bool { return true }).State != "reconcile" || filePresent(host.dir, "attempt-"+job.Key+".json") {
			t.Fatal("orphan receipt accepted")
		}
	}
}

func TestRecurringStatusFairness(t *testing.T) {
	h := recurringHost{queue: map[string]int{}, next: map[string]time.Time{}, results: map[string]erpconnect.Result{}}
	for i := 0; i < 300; i++ {
		key := cycleDigest(i)
		h.jobs = append(h.jobs, recurringJob{Customer: key, Key: key})
		if i >= 200 {
			h.queue[key] = awaitingReceipt
		}
	}
	denied := h.jobs[250].Key
	complete := h.jobs[210].Key
	h.results[complete] = erpconnect.Result{State: "posted"}
	allow := func(c, _, _ string) bool { return c != denied }
	now := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for pass := 0; pass < 2; pass++ {
		due := h.takeDue(now, allow)
		if pass == 0 && len(due) != 80 {
			t.Fatal(len(due))
		}
		for _, j := range due {
			if seen[j.Key] || j.Key == denied || j.Key == complete {
				t.Fatal("unsafe selection")
			}
			seen[j.Key] = true
		}
	}
	if len(seen) != 98+32 {
		t.Fatal(len(seen))
	}
}

func TestRecurringManualHandoff(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	rows := scheduledTestRows()
	load := func() *sampleLedger {
		sim := openSimulation(dir)
		sim.inputs = func() ([]scheduledInput, error) { return rows, nil }
		sim.pollLedger(0, now)
		l := sim.ledgers[0]
		if l.failure != nil {
			t.Fatal(l.failure)
		}
		return l
	}
	l := load()
	binding := cycleDigest("odoo-local")
	m := portfolioPeriods[0]
	r := monthlyRule{Mode: "manual", Contract: "*", First: m, Last: m}
	change := func(user, action string) error {
		return l.updateSchedules(user, action, l.scheduleVersion(binding), binding, r)
	}
	if change(SampleAdmin, "propose") == nil {
		t.Fatal("open month accepted")
	}
	for _, action := range []string{"settle", "close", "split"} {
		if err := l.change(ledgerCommand{Version: l.version(), Month: m, Action: action}, now); err != nil {
			t.Fatal(err)
		}
	}
	f := l.state.Months[m]
	original := cycleDigest(f.Documents)
	if len(f.recurringJobs(m)) != 0 || change(SampleAdmin2, "propose") == nil {
		t.Fatal("implicit dispatch")
	}
	if err := change(SampleAdmin, "propose"); err != nil {
		t.Fatal(err)
	}
	l = load()
	p := l.state.Schedules.Pending
	if p.Cohort.Count != 6000 || p.Cohort.Cents <= 0 || change(SampleAdmin, "approve") == nil {
		t.Fatal("incorrect cohort or self approval")
	}
	if l.updateSchedules(SampleAdmin2, "approve", l.scheduleVersion("other"), "other", r) == nil {
		t.Fatal("binding changed")
	}
	p.Cohort.Cents++
	if change(SampleAdmin2, "approve") == nil {
		t.Fatal("approved changed total")
	}
	p.Cohort.Cents--
	if err := change(SampleAdmin2, "approve"); err != nil {
		t.Fatal(err)
	}
	l = load()
	f = l.state.Months[m]
	jobs := f.recurringJobs(m)
	if len(jobs) != 6000 || cycleDigest(f.Documents) != original || len(l.state.Schedules.Rules) != 0 || change(SampleAdmin, "propose") == nil {
		t.Fatal("manual batch was altered or replayed")
	}
	var total int64
	for _, j := range jobs {
		d := f.Documents[j.Account]
		if !l.currentManual(j) || j.Key != recurringKey(m, j.Account) || j.ManualDigest != d.Digest || j.Number != d.Number || !j.Issued.Equal(d.IssuedAt) {
			t.Fatal("wrong document")
		}
		total += j.Charge
	}
	if total != f.Handoff.Cohort.Cents {
		t.Fatal("wrong amount")
	}
	j := jobs[0]
	if err := l.correct(ledgerCommand{Month: m, Account: j.Account, Number: j.Number, Digest: j.ManualDigest, Version: l.version(), Customer: j.Customer, Action: "correct", Topic: "rate", Delta: 1}, SampleAdmin, now); err != nil {
		t.Fatal(err)
	}
	l = load()
	if l.currentManual(j) || len(l.state.Months[m].recurringJobs(m)) != 5999 {
		t.Fatal("stale correction dispatched")
	}
}
