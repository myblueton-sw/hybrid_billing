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
