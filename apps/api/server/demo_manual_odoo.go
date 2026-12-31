package server

import "slices"

type manualCohort struct {
	Count int
	Cents int64
	Proof string
}

func (r monthlyRule) manual() bool {
	return slices.Contains(portfolioPeriods, r.First) && r == (monthlyRule{Contract: "*", Mode: "manual", First: r.First, Last: r.First})
}

func (f frozenMonth) cohort(month string, original bool) manualCohort {
	if !f.Split || f.Locked == nil || f.Final == nil {
		return manualCohort{}
	}
	var c manualCohort
	var ids []string
	for _, b := range f.Bills {
		for _, line := range b.Lines {
			if _, auto := f.Automatic[line.Contract]; auto {
				continue
			}
			d, ok := f.Documents[line.Account]
			_, changed := f.Changes[line.Account]
			if !ok || changed && !original || line.Charge <= 0 || d.Draft.Currency != "USD" || d.Draft.Customer != b.Customer || d.Draft.Contract != line.Contract || d.Number == "" || d.Digest == "" {
				return manualCohort{}
			}
			ids = append(ids, line.Account, d.Number, d.Digest)
			c.Count++
			c.Cents += line.Charge
		}
	}
	if c.Count > 0 {
		c.Proof = cycleDigest([]any{SampleWorkspace, "Mirae", month, f.Digest, ids})
	}
	return c
}

func (f frozenMonth) validHandoff(month string) bool {
	a := f.Handoff
	return a == nil || a.manual() && a.First == month && a.valid() && a.Cohort != nil && *a.Cohort == f.cohort(month, true)
}

func (l *sampleLedger) currentManual(j recurringJob) bool {
	if l == nil || l.failure != nil || l.state.Tenant != SampleWorkspace+"/Mirae" {
		return false
	}
	f := l.state.Months[j.Month]
	_, changed := f.Changes[j.Account]
	d := f.Documents[j.Account]
	return f.Handoff != nil && f.Handoff.Binding == j.Binding && !changed && d.Number == j.Number && d.Digest == j.ManualDigest
}
