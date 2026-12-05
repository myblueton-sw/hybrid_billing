package pricingpolicy

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func month(index int) time.Time { return day("2026-12-01").AddDate(0, index, 0) }

func TestRandomVersionHistoriesKeepOneVersionPerPeriod(t *testing.T) {
	reached := map[string]int{}
	for seed := int64(1); seed <= 300; seed++ {
		rnd := rand.New(rand.NewSource(seed))
		f := newV2(t)
		f.now = day("2026-11-20")
		ids := []string{}
		for step := 0; step < 40; step++ {
			records, _ := f.r.Records("ws")
			switch rnd.Intn(5) {
			case 0, 1:
				id := fmt.Sprintf("p%d", step)
				f.spec.From = month(rnd.Intn(18))
				if rnd.Intn(10) == 0 {
					f.spec.From = f.spec.From.AddDate(0, 0, 3)
				}
				f.spec.To = f.spec.From.AddDate(0, 1+rnd.Intn(24), 0)
				f.spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.PassThrough}}
				if rnd.Intn(4) == 0 {
					split := f.spec.From.AddDate(0, 1, 0).Format(time.DateOnly)
					f.spec.Policy.Rules = []rating.Rule{{ID: "a", Level: rating.Default, Type: rating.PassThrough, To: split}, {ID: "b", Level: rating.Default, Type: rating.Markup, Rate: "0.1", From: split}}
				}
				var d Draft
				if len(records) == 0 || rnd.Intn(4) == 0 {
					d = f.draft(fmt.Sprintf("family-%d", rnd.Intn(4)), nil)
					d.Spec.Scope.Contract = fmt.Sprintf("contract-%d", rnd.Intn(2))
				} else {
					prior := records[rnd.Intn(len(records))]
					d = f.draft(prior.Proposal.Family, &prior)
					d.Spec.Scope = prior.Proposal.Spec.Scope
					if rnd.Intn(5) > 0 {
						from := prior.Proposal.Spec.From.AddDate(0, 1, 0)
						for !from.After(f.now) {
							from = from.AddDate(0, 1, 0)
						}
						d.Spec.From = from.AddDate(0, rnd.Intn(3), 0)
						d.Spec.To = d.Spec.From.AddDate(0, 1+rnd.Intn(24), 0)
						if rnd.Intn(3) > 0 && d.Spec.To.Before(prior.Proposal.Spec.To) {
							d.Spec.To = prior.Proposal.Spec.To.AddDate(0, rnd.Intn(3), 0)
						}
						if rnd.Intn(4) != 0 {
							d.Spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.PassThrough}}
						} else {
							split := d.Spec.From.AddDate(0, 1, 0).Format(time.DateOnly)
							d.Spec.Policy.Rules = []rating.Rule{{ID: "a", Level: rating.Default, Type: rating.PassThrough, To: split}, {ID: "b", Level: rating.Default, Type: rating.Markup, Rate: "0.1", From: split}}
						}
					}
				}
				stamp(&d)
				_, err := f.r.ProposeDraft(id, "maker", "Synthetic", d)
				reached["propose/"+kindOf(err)]++
				if err == nil {
					ids = append(ids, id)
				}
			case 2:
				if len(records) > 0 {
					pick := records[rnd.Intn(len(records))]
					var prior Record
					var before []bool
					if pick.Proposal.Supersedes != nil {
						prior, _ = f.r.Record("ws", pick.Proposal.Supersedes.ID)
						before = coverage(f, prior, pick)
					}
					_, err := f.r.Approve("ws", pick.Proposal.ID, pick.Digest, "checker", "Independent review")
					reached["approve/"+kindOf(err)]++
					if err == nil && pick.State == Pending && pick.Proposal.Supersedes != nil {
						reached["superseded"]++
						after := coverage(f, prior, pick)
						for m := range after {
							added := !month(m).Before(pick.Proposal.Spec.From) && month(m).Before(pick.Proposal.Spec.To)
							if after[m] != (before[m] || added) || before[m] && !after[m] {
								t.Fatalf("supersession of %s by %s changed coverage of %s", prior.Proposal.ID, pick.Proposal.ID, month(m).Format(time.DateOnly))
							}
						}
					}
				}
			case 3:
				if len(records) > 0 && rnd.Intn(4) == 0 {
					pick := records[rnd.Intn(len(records))]
					_, err := f.r.Revoke("ws", pick.Proposal.ID, pick.Digest, "revoker", "Stop")
					reached["revoke/"+kindOf(err)]++
				}
			default:
				f.now = f.now.Add(time.Duration(rnd.Intn(15*24)) * time.Hour)
			}
			check(t, f, rnd, reached)
		}
	}
	for key, least := range map[string]int{"propose/ok": 1000, "propose/" + kindOf(ErrRejected): 300, "approve/ok": 1000, "approve/" + kindOf(ErrRejected): 200,
		"approve/" + kindOf(ErrConflict): 50, "superseded": 200, "resolve/superseded": 300, "resolve/approved": 300, "resolve/refused": 1000, "revoke/ok": 50} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d (%v)", key, reached[key], least, reached)
		}
	}
}

func coverage(f *v2, records ...Record) []bool {
	out := make([]bool, 48)
	for m := range out {
		for _, record := range records {
			if _, err := f.r.Resolve(record.Proposal.Spec.Scope, record.Proposal.ID, record.Digest, "consumer", month(m), month(m+1)); err == nil {
				out[m] = true
			}
		}
	}
	return out
}

func kindOf(err error) string {
	for _, kind := range []error{ErrInvalid, ErrNotFound, ErrConflict, ErrRejected, ErrLimit} {
		if errors.Is(err, kind) {
			return kind.Error()
		}
	}
	if err != nil {
		return "other"
	}
	return "ok"
}

func check(t *testing.T, f *v2, rnd *rand.Rand, reached map[string]int) {
	t.Helper()
	records, err := f.r.Records("ws")
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]Record{}
	for _, record := range records {
		byID[record.Proposal.ID] = record
	}
	for _, a := range records {
		if !inForce(a) {
			continue
		}
		if a.Proposal.Supersedes != nil && !a.Proposal.Spec.From.After(a.Approval.At.Truncate(24*time.Hour)) {
			t.Fatalf("%s took effect on or before the day it was approved", a.Proposal.ID)
		}
		if a.State == Superseded {
			by, ok := byID[a.SupersededBy.ID]
			if !ok || by.Proposal.Supersedes.ID != a.Proposal.ID || !by.Proposal.Spec.From.Equal(a.Until) || by.State == Pending || !a.Until.After(a.Proposal.Spec.From) || !a.Until.Before(a.Proposal.Spec.To) {
				t.Fatalf("%s superseded by %+v", a.Proposal.ID, by)
			}
		} else if !a.Until.IsZero() || a.SupersededBy != nil {
			t.Fatalf("%s has a shortened window while %s", a.Proposal.ID, a.State)
		}
		for _, b := range records {
			if a.Proposal.ID < b.Proposal.ID && inForce(b) && a.Proposal.Spec.Scope.Contract == b.Proposal.Spec.Scope.Contract && a.Proposal.Spec.From.Before(end(b)) && b.Proposal.Spec.From.Before(end(a)) {
				t.Fatalf("%s and %s are in force for one period", a.Proposal.ID, b.Proposal.ID)
			}
		}
	}
	for probe := 0; probe < 4; probe++ {
		start := month(rnd.Intn(30))
		stop := start.AddDate(0, 1+rnd.Intn(2), 0)
		for _, record := range records {
			want := inForce(record) && !start.Before(record.Proposal.Spec.From) && !stop.After(end(record))
			_, err := f.r.Resolve(record.Proposal.Spec.Scope, record.Proposal.ID, record.Digest, "consumer", start, stop)
			if (err == nil) != want {
				t.Fatalf("%s %s for [%s, %s): %v, want %v", record.Proposal.ID, record.State, start.Format(time.DateOnly), stop.Format(time.DateOnly), err, want)
			}
			switch {
			case err == nil:
				reached["resolve/"+record.State]++
			default:
				reached["resolve/refused"]++
			}
		}
	}
}
