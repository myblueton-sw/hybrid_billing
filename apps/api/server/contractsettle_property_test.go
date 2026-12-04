package server

import (
	"fmt"
	"math/rand"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

type settleWorld struct {
	f        world
	rng      *rand.Rand
	admins   []actor
	users    []string
	held     map[string][]string
	purged   []string
	serial   int
	moved    time.Duration
	profiles map[string]bool
}

func (w *settleWorld) view(id string) contractView {
	w.f.t.Helper()
	v, err := w.f.s.contractRead(SampleWorkspace, id, contractToday(w.f.s.clock()))
	w.f.must(err)
	return v
}

func (w *settleWorld) settleAllowedAt(id string, record contractSettleRecord) string {
	m := w.f.s.contracts.get(SampleWorkspace, id)
	v := w.view(id)
	day, ended := contracts.Day{}, false
	if len(v.events) > 0 {
		day, ended = endDay(v.events)
	}
	switch {
	case v.settlement.State != contracts.PendingFinal:
		return "not pending final"
	case openGaps(v.settlement) > 0:
		return "open gap"
	case len(v.events) == 0:
		return ""
	case !w.f.s.bindingOf(m, v.events).bound():
		return "binding broken"
	}
	latest, found := latestSecured(v.settlement)
	if !found || w.f.s.referenceStanding(SampleWorkspace, latest.Evidence.Reference) != referenceHeld {
		return "reference not held"
	}
	if ended {
		if latest.Evidence.CoveredUntil.Before(day) {
			return "evidence short of the end"
		}
		if until, held := contracts.GraceUntil(v.policies, day); !held || record.AsOf.Before(until) {
			return "before the grace day"
		}
	}
	return ""
}

func (w *settleWorld) step(ids []string) (string, bool) {
	f, rng := w.f, w.rng
	id := ids[rng.Intn(len(ids))]
	who := rng.Intn(2)
	a := w.admins[who]
	today := contractToday(f.s.clock())
	switch rng.Intn(13) {
	case 0, 1:
		back := rng.Intn(3)
		if rng.Intn(4) == 0 {
			back = rng.Intn(40)
		}
		if f.proposeSettle(a, id, mustAdd(today, -back).String()).status == http.StatusOK {
			return "proposed", true
		}
	case 2, 3, 4:
		p := f.s.contracts.pending(SampleWorkspace, id, proposalSettle)
		if p == nil {
			return "", false
		}
		approver := w.admins[rng.Intn(2)]
		if rng.Intn(4) > 0 {
			approver = w.admins[1]
			if p.proposer == w.users[1] {
				approver = w.admins[0]
			}
		}
		self := w.users[indexOf(w.admins, approver)] == p.proposer
		before := w.view(id)
		why := w.settleAllowedAt(id, p.settle)
		if before.seq != p.settle.Sequence {
			why = "moved"
		}
		got := f.decideAmend(approver, settleApprove, id, p.digest)
		after := w.view(id)
		settled := got.status == http.StatusOK && got.body["fields"].(map[string]any)["proposal"] == proposalApproved
		switch {
		case settled && (self || p.proposer == p.decider || why != ""):
			f.t.Fatalf("%s settled by %s for %s although %q", id, p.decider, p.proposer, why)
		case settled && (after.settlement.State != contracts.Settled || after.seq != before.seq+1):
			f.t.Fatalf("%s approved without settling: %+v", id, after.settlement)
		case !settled && (after.seq != before.seq || after.settlement.State != before.settlement.State):
			f.t.Fatalf("%s refused (%s) but changed: %d -> %d", id, got.raw, before.seq, after.seq)
		case !settled && why == "" && !self:
			f.t.Fatalf("%s refused although every condition held: %s", id, got.raw)
		}
		if settled {
			return "settled", true
		}
		return "refused", true
	case 5:
		if p := f.s.contracts.pending(SampleWorkspace, id, proposalSettle); p != nil {
			f.decideAmend(a, settleWithdraw, id, p.digest)
		}
	case 6:
		w.serial++
		name := fmt.Sprintf("ref-%d", w.serial)
		v := w.view(id)
		covered := today
		if day, ended := endDay(v.events); len(v.events) > 0 && ended && !today.Before(day) {
			covered = day
			if rng.Intn(4) == 0 {
				covered = mustAdd(day, -1)
			}
		}
		if f.run(a, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held(name), "covered_until": covered.String()}).status == http.StatusOK {
			w.held[id] = append(w.held[id], name)
		}
	case 7:
		if names := w.held[id]; len(names) > 0 && rng.Intn(3) == 0 {
			if _, err := f.s.preserve.registry.DeleteArtifact(SampleWorkspace, names[len(names)-1], evidence.WrongRegistration); err == nil {
				w.purged = append(w.purged, names[len(names)-1])
			}
		}
	case 8:
		f.run(a, "contract.reopen", id, map[string]string{"reason": "late_source"})
	case 9:
		m := f.s.contracts.get(SampleWorkspace, id)
		state := organizations.Active
		if w.profiles[m.profile] {
			w.profiles[m.profile] = false
		} else if rng.Intn(3) == 0 {
			state, w.profiles[m.profile] = organizations.Suspended, true
		}
		f.setProfileState(m.profile, state)
	case 10:
		if w.moved > 22*24*time.Hour {
			return "", false
		}
		step := time.Duration(1+rng.Intn(6)) * 24 * time.Hour
		w.moved += step
		f.advance(step)
		w.admins = []actor{f.as(AdminLogin), f.as(Admin2Login)}
	case 11, 12:
		f.run(a, "contract.end", id, map[string]string{"from": today.String()})
	}
	return "", false
}

func indexOf(admins []actor, a actor) int {
	for index, b := range admins {
		if b.cookie == a.cookie {
			return index
		}
	}
	return -1
}

func TestSettlementIsTwoPersonAndRecheckedAtApprovalProperty(t *testing.T) {
	ids := []string{"sample-contract-02", "sample-contract-03", freshContract}
	outcomes := map[string]int{}
	for seed := int64(1); seed <= 10; seed++ {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(c *Config) { c.Data = dir })
		w := &settleWorld{f: f, rng: rand.New(rand.NewSource(seed)), admins: []actor{f.as(AdminLogin), f.as(Admin2Login)}, users: []string{SampleAdmin, SampleAdmin2},
			held: map[string][]string{}, profiles: map[string]bool{}}
		ok(t, "resolve the seeded gap", f.run(w.admins[0], "contract.evidence", "sample-contract-03", map[string]string{"kind": "secured", "reference": f.held("seed-03"),
			"covered_until": "2026-10-01", "resolves": "cw-03-gap"}))
		w.held["sample-contract-03"] = []string{"seed-03"}
		f.startFresh(w.admins[0], w.admins[1], map[string]string{"from": "2026-11-17", "grace_days": "0"})
		w.moved = 14 * 24 * time.Hour
		f.advance(w.moved)
		w.admins = []actor{f.as(AdminLogin), f.as(Admin2Login)}
		settles := 0
		for step := 0; step < 200; step++ {
			if outcome, decided := w.step(ids); decided {
				outcomes[outcome]++
				if outcome == "settled" {
					settles++
				}
			}
		}
		written := 0
		for _, id := range ids {
			for _, r := range f.lifecycleRecords(id) {
				if r.Kind == contracts.WriteSettle {
					written++
				}
			}
		}
		if written != settles {
			t.Fatalf("seed %d: %d settle records for %d approvals", seed, written, settles)
		}
		for profile := range w.profiles {
			f.setProfileState(profile, organizations.Active)
		}
		want := settleState(f, w.admins[0], ids)
		f.must(f.s.Close())
		g := setupWith(t, func(c *Config) { c.Data = dir })
		g.advance(w.moved)
		for _, id := range ids {
			for _, name := range w.held[id] {
				g.held(name)
			}
		}
		for _, name := range w.purged {
			_, err := g.s.preserve.registry.DeleteArtifact(SampleWorkspace, name, evidence.WrongRegistration)
			g.must(err)
		}
		if got := settleState(g, g.as(AdminLogin), ids); got != want {
			t.Fatalf("seed %d: after restart\n%s\nwant\n%s", seed, got, want)
		}
		g.must(g.s.Close())
	}
	t.Logf("approvals %v", outcomes)
	if outcomes["settled"] < 5 || outcomes["refused"] < 5 {
		t.Fatalf("vacuous: %v", outcomes)
	}
}
