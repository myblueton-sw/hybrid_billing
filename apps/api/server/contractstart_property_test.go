package server

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func runningDays(t testing.TB, events []contracts.Event, period contracts.Interval) int {
	t.Helper()
	segments, err := contracts.Segments(events, period)
	if err != nil {
		t.Fatal(err)
	}
	days := 0
	for _, s := range segments {
		if s.State == contracts.Active || s.State == contracts.Suspended {
			days += s.Interval.Days()
		}
	}
	return days
}

func TestASinglePersonRenewNeverRaisesBillableDaysProperty(t *testing.T) {
	today := contractDay(2026, 11, 16)
	span, _ := contracts.Between(today, mustAdd(today, 4000))
	accepted, refused := 0, 0
	for seed := int64(1); seed <= 400; seed++ {
		rng := rand.New(rand.NewSource(seed))
		start := mustAdd(today, rng.Intn(60))
		events := []contracts.Event{{ID: "s", Kind: contracts.Start, From: start, Revision: 1}}
		if rng.Intn(4) > 0 {
			events[0].TermEnd = mustAdd(start, 1+rng.Intn(800))
		}
		if rng.Intn(2) == 0 {
			events = append(events, contracts.Event{ID: "p", Kind: contracts.Suspend, From: mustAdd(start, 1+rng.Intn(30))})
		}
		from := mustAdd(start, 31+rng.Intn(900))
		var raw string
		switch rng.Intn(5) {
		case 0:
		case 1:
			raw = mustAdd(today, horizonDays+rng.Intn(3)-1).String()
		default:
			raw = mustAdd(from, rng.Intn(400)-100).String()
		}
		end, err := renewTerm(events, from, raw, today)
		current, fixed := contracts.TermOn(events, from)
		wantAccepted := raw == "" || fixed && from.Before(end) && !current.Before(end) && !mustAdd(today, horizonDays).Before(end)
		if err != nil {
			refused++
			if raw == "" {
				t.Fatalf("seed %d: a renew without an end was refused", seed)
			}
			continue
		}
		if !wantAccepted {
			t.Fatalf("seed %d: renew to %s from %s accepted with the term %s", seed, end, from, current)
		}
		accepted++
		after := append(append([]contracts.Event{}, events...), contracts.Event{ID: "r", Kind: contracts.Renew, From: from, TermEnd: end})
		if !validAfter(after) || stateAt(events, from) == contracts.Lapsed {
			continue
		}
		if before, now := runningDays(t, events, span), runningDays(t, after, span); now > before {
			t.Fatalf("seed %d: a renew to %s from %s raised running days %d to %d", seed, end, from, before, now)
		}
	}
	if accepted < 100 || refused < 100 {
		t.Fatalf("vacuous: %d accepted, %d refused", accepted, refused)
	}
}

func TestStartAndVoidKeepTwoPersonAndVoidInvariantsProperty(t *testing.T) {
	for seed := int64(1); seed <= 6; seed++ {
		rng := rand.New(rand.NewSource(seed))
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(c *Config) { c.Data = dir })
		admins := []actor{f.as(AdminLogin), f.as(Admin2Login)}
		users := []string{SampleAdmin, SampleAdmin2}
		ids := []string{"p-1", "p-2", "p-3"}
		voided := map[string]bool{}
		far, _ := contracts.Between(contractDay(2026, 11, 1), contractDay(2028, 1, 1))
		for step := 0; step < 30; step++ {
			id := ids[rng.Intn(len(ids))]
			who := rng.Intn(2)
			a := admins[who]
			switch rng.Intn(7) {
			case 0:
				if d, isText := f.proposeTerms(a, contractsTarget, id, nil).body["fields"].(map[string]any); isText {
					f.decideTerms(admins[1-who], "approve", contractsTarget, id, fmt.Sprint(d["digest"]))
				}
			case 1, 2:
				change := map[string]string{"from": mustAdd(contractDay(2026, 11, 16), rng.Intn(40)).String(), "continuation": untilEnded, "term_end": ""}
				f.proposeStart(a, id, change)
			case 3:
				if p := f.s.contracts.pending(SampleWorkspace, id, proposalStart); p != nil {
					f.decideStart(admins[rng.Intn(2)], "approve", id, p.digest)
				}
			case 4:
				if p := f.s.contracts.pending(SampleWorkspace, id, proposalStart); p != nil {
					f.decideStart(a, "withdraw", id, p.digest)
				}
			case 5:
				if f.s.contracts.get(SampleWorkspace, id) != nil && f.run(a, "contract.void", id, map[string]string{}).status == 200 {
					voided[id] = true
				}
			case 6:
				if f.s.contracts.get(SampleWorkspace, id) != nil {
					f.run(a, "contract."+[]string{"suspend", "resume", "renew", "end"}[rng.Intn(4)], id, map[string]string{"from": mustAdd(contractDay(2026, 11, 16), 1+rng.Intn(60)).String()})
				}
			}
			for _, id := range ids {
				m := f.s.contracts.get(SampleWorkspace, id)
				if m == nil {
					continue
				}
				records, _ := f.s.lifecycles.Records(SampleWorkspace, id)
				approver := f.s.contracts.written(SampleWorkspace, id, records[0].Write).actor
				proposer := ""
				for _, p := range f.s.contracts.proposals[planKey(SampleWorkspace, id)] {
					if p.kind == proposalStart && p.state == proposalApproved {
						proposer = p.proposer
						if p.decider != approver {
							t.Fatalf("seed %d step %d: %s approved by %s, first write by %s", seed, step, id, p.decider, approver)
						}
					}
				}
				if proposer == "" || proposer == approver || (approver != users[0] && approver != users[1]) {
					t.Fatalf("seed %d step %d: %s started by %q, proposed by %q", seed, step, id, approver, proposer)
				}
				events, _ := f.s.lifecycles.Lifecycle(SampleWorkspace, id, uint64(len(records)))
				if voided[id] && (len(events) != 0 || runningDays(t, events, far) != 0) {
					t.Fatalf("seed %d step %d: voided %s holds %v", seed, step, id, events)
				}
			}
		}
		want := startState(f, admins[0], ids)
		f.must(f.s.Close())
		g := setupWith(t, func(c *Config) { c.Data = dir })
		if got := startState(g, g.as(AdminLogin), ids); got != want {
			t.Fatalf("seed %d: after restart\n%s\nwant\n%s", seed, got, want)
		}
		g.must(g.s.Close())
	}
}

func TestStartRecordsFitTheirCapacityClasses(t *testing.T) {
	for batch := 1; batch <= 64; batch++ {
		if contractStartMaximum+contractLineOverhead > contractModuleRecord(batch) || contractStartMaximum > contractTermsMaximum ||
			contractVoidMaximum+contractLineOverhead > contractModuleRecord(batch) {
			t.Fatalf("batch %d: a start or void record exceeds the class it is counted in", batch)
		}
	}
}

func startState(f world, a actor, ids []string) string {
	f.t.Helper()
	parts := f.contractReads(a)
	for _, id := range ids {
		for _, p := range f.s.contracts.proposals[planKey(SampleWorkspace, id)] {
			parts = append(parts, strings.Join([]string{p.contract, p.kind, p.digest, p.proposer, p.state, p.decider, p.reason}, "/"))
		}
		parts = append(parts, withoutRevision(f.contract(a, id, "?from=2026-11-01&until=2027-11-01")), withoutRevision(f.contractProposals(a, id)))
	}
	return strings.Join(parts, "\n")
}
