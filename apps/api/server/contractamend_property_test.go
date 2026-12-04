package server

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func TestChangeAndPolicyDatesKeepTheHorizonProperty(t *testing.T) {
	today := contractDay(2026, 11, 16)
	horizon := mustAdd(today, horizonDays)
	m := &contractMeta{workspace: SampleWorkspace, id: "c"}
	accepted, refused := 0, 0
	for seed := int64(1); seed <= 400; seed++ {
		rng := rand.New(rand.NewSource(seed))
		near := func(day contracts.Day) contracts.Day { return mustAdd(day, rng.Intn(5)-2) }
		from := []contracts.Day{near(today), near(horizon), mustAdd(today, rng.Intn(horizonDays)), mustAdd(today, rng.Intn(horizonDays))}[rng.Intn(4)]
		end := []contracts.Day{near(from), near(horizon), {}, mustAdd(from, 1+rng.Intn(30))}[rng.Intn(4)]
		fields := map[string]string{"from": from.String(), "term_end": end.String()}
		if rng.Intn(2) == 0 {
			fields["revision"] = fmt.Sprint(rng.Intn(3))
		}
		record, bad := statedChange(m, fields, today)
		withRevision := fields["revision"] != "" && fields["revision"] != "0"
		want := !from.Before(today) && !horizon.Before(from) && fields["revision"] != "0" && (withRevision || end.Valid()) &&
			(!end.Valid() || from.Before(end) && !horizon.Before(end))
		if (bad == "") != want {
			t.Fatalf("seed %d: %v gave %q", seed, fields, bad)
		}
		if bad != "" {
			refused++
			continue
		}
		accepted++
		if record.From != from || record.TermEnd != end || record.event("e").Kind == contracts.Renew == withRevision {
			t.Fatalf("seed %d: record %+v", seed, record)
		}
		version, vbad := statedVersion(map[string]string{"from": from.String(), "day_basis": "actual_days", "suspended": "skip_suspended", "remainder": "no_refund",
			"grace_days": "0", "billing_cycle": "monthly"}, today)
		if wantPolicy := today.Before(from) && !horizon.Before(from) && from.PeriodStart(contracts.Monthly); (vbad == "") != wantPolicy || vbad == "" && version.From != from {
			t.Fatalf("seed %d: policy from %s gave %q", seed, from, vbad)
		}
	}
	if accepted < 100 || refused < 100 {
		t.Fatalf("vacuous: %d accepted, %d refused", accepted, refused)
	}
}

func TestChangeAndPolicyProposalsKeepTheirInvariantsProperty(t *testing.T) {
	ids := []string{"sample-contract-01", "sample-contract-02", "sample-contract-05"}
	approvedChanges, approvedPolicies := 0, 0
	for seed := int64(1); seed <= 6; seed++ {
		rng := rand.New(rand.NewSource(seed))
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(c *Config) { c.Data = dir })
		admins := []actor{f.as(AdminLogin), f.as(Admin2Login)}
		users := []string{SampleAdmin, SampleAdmin2}
		capturedUntil := map[string]contracts.Day{}
		moved := time.Duration(0)
		for step := 0; step < 60; step++ {
			id := ids[rng.Intn(len(ids))]
			who := rng.Intn(2)
			a := admins[who]
			today := contractToday(f.s.clock())
			day := func(spread int) string { return mustAdd(today, rng.Intn(spread)).String() }
			switch rng.Intn(10) {
			case 0:
				f.proposeContractChange(a, id, map[string]string{"from": day(120), "revision": fmt.Sprint(rng.Intn(3)), "term_end": []string{"", day(400)}[rng.Intn(2)]})
			case 1:
				f.proposeContractChange(a, id, map[string]string{"from": day(120), "revision": "", "term_end": day(400)})
			case 2:
				month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).AddDate(0, rng.Intn(9), 0)
				f.proposeContractPolicy(a, id, map[string]string{"from": month.Format(time.DateOnly), "billing_cycle": []string{"monthly", "quarterly"}[rng.Intn(2)]})
			case 3, 4, 9:
				kind := []string{proposalChange, proposalPolicy}[rng.Intn(2)]
				p := f.s.contracts.pending(SampleWorkspace, id, kind)
				if p == nil {
					continue
				}
				events := f.s.heldEvents(SampleWorkspace, id)
				approver := admins[rng.Intn(2)]
				if rng.Intn(4) > 0 {
					approver = admins[1]
					if p.proposer == users[1] {
						approver = admins[0]
					}
				}
				got := f.decideAmend(approver, kind+"_approve", id, p.digest)
				if got.status != 200 {
					continue
				}
				if p.proposer == p.decider || p.decider != users[0] && p.decider != users[1] {
					t.Fatalf("seed %d step %d: %s proposed by %s approved by %s", seed, step, kind, p.proposer, p.decider)
				}
				if kind == proposalPolicy {
					approvedPolicies++
					if !today.Before(p.policy.Policy.From) || p.policy.Policy.From.Before(capturedUntil[id]) {
						t.Fatalf("seed %d step %d: a policy from %s approved on %s after capture %s", seed, step, p.policy.Policy.From, today, capturedUntil[id])
					}
					continue
				}
				approvedChanges++
				if !p.change.TermEnd.Valid() && stateAt(events, p.change.From) == contracts.Lapsed {
					t.Fatalf("seed %d step %d: a lapsed day lifted without a term end", seed, step)
				}
			case 5:
				kind := []string{proposalChange, proposalPolicy}[rng.Intn(2)]
				if p := f.s.contracts.pending(SampleWorkspace, id, kind); p != nil {
					f.decideAmend(a, kind+"_withdraw", id, p.digest)
				}
			case 6:
				f.run(a, "contract."+[]string{"suspend", "resume", "suspend", "resume", "end"}[rng.Intn(5)], id, map[string]string{"from": day(200)})
			case 7:
				to := contractDay(2026, 12, 1)
				to = mustAdd(to, rng.Intn(60))
				f.captured(id, fmt.Sprintf("cap-%d-%d", seed, step), to.String())
				if capturedUntil[id].Before(to) {
					capturedUntil[id] = to
				}
			case 8:
				if moved > 15*24*time.Hour {
					continue
				}
				step := time.Duration(1+rng.Intn(5)) * 24 * time.Hour
				moved += step
				f.advance(step)
				admins = []actor{f.as(AdminLogin), f.as(Admin2Login)}
			}
			for _, id := range ids {
				events := f.s.heldEvents(SampleWorkspace, id)
				read := f.contractProposals(admins[0], id)
				if read.status != 200 {
					t.Fatalf("seed %d step %d: proposals read %s", seed, step, read.raw)
				}
				for _, row := range proposalsOf(read) {
					if row["kind"] != proposalChange {
						continue
					}
					from, _ := parseContractDay(row["change"].(map[string]any)["from"].(string))
					if got := fmt.Sprint(row["terms"].(map[string]any)["previous_revision"]); got != fmt.Sprint(revisionAt(events, from)) {
						t.Fatalf("seed %d step %d: %s eligibility against revision %s, in force %d", seed, step, id, got, revisionAt(events, from))
					}
				}
				policies, _ := f.s.lifecycles.Policies(SampleWorkspace, id, uint64(len(f.lifecycleRecords(id))))
				for index := 1; index < len(policies); index++ {
					if !policies[index].From.PeriodStart(policies[index].Cycle) || !policies[index].From.PeriodStart(policies[index-1].Cycle) {
						t.Fatalf("seed %d step %d: %s policy versions %+v", seed, step, id, policies)
					}
				}
			}
		}
		want := amendState(f, admins[0], ids)
		f.must(f.s.Close())
		g := setupWith(t, func(c *Config) { c.Data = dir })
		g.advance(moved)
		if got := amendState(g, g.as(AdminLogin), ids); got != want {
			t.Fatalf("seed %d: after restart\n%s\nwant\n%s", seed, got, want)
		}
		g.must(g.s.Close())
	}
	if approvedChanges < 5 || approvedPolicies < 3 {
		t.Fatalf("vacuous: %d changes and %d policies approved", approvedChanges, approvedPolicies)
	}
	t.Logf("%d changes and %d policies approved", approvedChanges, approvedPolicies)
}

func TestChangeAndPolicyRecordsFitTheirCapacityClasses(t *testing.T) {
	id := func(c string) string { return strings.Repeat(c, 128) }
	reason := strings.Repeat(`"`, maxRationale)
	far := contractDay(9999, 12, 31)
	at := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	digest := strings.Repeat("d", 64)
	change := contractChangeRecord{Contract: id("c"), Workspace: id("w"), Sequence: ^uint64(0), From: far, Revision: ^uint64(0), TermEnd: far}
	version := contractPolicyRecord{Contract: id("c"), Workspace: id("w"), Sequence: ^uint64(0), Policy: contracts.Policy{From: far, Days: contracts.ActualDays,
		Suspended: contracts.SkipSuspended, Remainder: contracts.CreditOnApproval, GraceDays: 366, Cycle: contracts.Quarterly}}
	decision := func(kind string) *proposalRecord {
		return &proposalRecord{Kind: kind, Decision: proposalApproved, Workspace: id("w"), Contract: id("c"), Digest: digest}
	}
	op := func(record contracts.Record) *contracts.Op {
		record.Sequence, record.At, record.Write, record.State = ^uint64(0), at, id("x"), contracts.PendingFinal
		return &contracts.Op{Workspace: id("w"), Contract: id("c"), Record: record}
	}
	policy := version.Policy
	entries := map[string]contractEntry{
		"change proposal": {Actor: id("a"), Reason: reason, Proposal: &proposalRecord{Kind: proposalChange, Decision: proposalProposed, Workspace: id("w"), Contract: id("c"),
			Digest: digest, Change: &change}},
		"policy proposal": {Actor: id("a"), Reason: reason, Proposal: &proposalRecord{Kind: proposalPolicy, Decision: proposalProposed, Workspace: id("w"), Contract: id("c"),
			Digest: digest, Policy: &version}},
		"change approval": {Actor: id("a"), Reason: reason, Proposal: decision(proposalChange),
			Op: op(contracts.Record{Kind: contracts.WriteBatch, Events: []contracts.Event{change.event(id("e"))}})},
		"policy approval": {Actor: id("a"), Reason: reason, Proposal: decision(proposalPolicy), Op: op(contracts.Record{Kind: contracts.WritePolicy, Policy: &policy, Today: far})},
	}
	for batch := 1; batch <= 64; batch++ {
		log := &contractJournal{batch: batch}
		for name, entry := range entries {
			encoded, err := encodeContractEntry(entry)
			if err != nil {
				t.Fatal(err)
			}
			if maximum := log.maximum(entry); maximum != contractStartMaximum || len(encoded) > maximum {
				t.Fatalf("batch %d %s: %d bytes, maximum %d", batch, name, len(encoded), maximum)
			}
			if batch == 8 {
				t.Logf("%s: %d bytes of %d", name, len(encoded), contractStartMaximum)
			}
		}
		if contractStartMaximum+contractLineOverhead > contractModuleRecord(batch) {
			t.Fatalf("batch %d: an approval exceeds the module record class", batch)
		}
	}
}
