package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func (n nonSample) governorGrants(user string) []string {
	out := []string{}
	for _, g := range n.s.admin.Grants() {
		if g.SubjectID == user && !g.Closed {
			out = append(out, string(g.Terms.Action))
		}
	}
	return out
}

func (n nonSample) coGovernorRecords() []decisionledger.Decision {
	out := []decisionledger.Decision{}
	for _, rec := range n.s.ledger.Decisions() {
		d := rec.Decision
		if d.Increase == decisionledger.IncreaseCoGovernor || d.Decision == decisionledger.IncreaseConfirmed || d.Decision == decisionledger.IncreaseAborted {
			out = append(out, d)
		}
	}
	return out
}

func TestGovernorBootstrapAddsExactlyOneGovernor(t *testing.T) {
	n := nonSampleWorld(t)
	n.governor(t)
	if got := n.governorGrants(n.gUser); len(got) != 1 || got[0] != string(gate.AdministerInstallation) {
		t.Fatalf("the second governor holds %v", got)
	}
	if holders := n.s.governorHolders(); len(holders) != 2 || !n.s.governors.closed || n.s.governors.pending != nil {
		t.Fatalf("holders %v window %+v", holders, n.s.governors)
	}
	records := n.coGovernorRecords()
	if len(records) != 2 || records[0].Decision != decisionledger.IncreaseIntent || records[0].Target != n.gUser || records[0].RequestedBy != EmptyAdmin ||
		records[1].Decision != decisionledger.IncreaseConfirmed {
		t.Fatalf("ledger %+v", records)
	}
	proposed := n.cmd(n.g, "path_authority.propose_console", "by-second", map[string]string{"capability": "publish-inputs", "not_before": n.pathTimes(0)["not_before"], "not_after": n.pathTimes(1)["not_after"]})
	if proposed.status != http.StatusOK {
		t.Fatalf("the second governor cannot govern: %s", proposed.raw)
	}
	n.code(t, "a nomination after the window closed", n.nominate(n.a, n.bUser), 422, string(commands.InvalidStage))
	n.must(n.s.admin.RevokeGrant("installation-"+n.gUser, 1))
	n.code(t, "a nomination after the second governor left", n.nominate(n.a, n.bUser), 422, string(commands.InvalidStage))
}

func TestGovernorNominationRefusals(t *testing.T) {
	n := nonSampleWorld(t)
	memberUser, token := n.created(n.a, "member@example.invalid", "member")
	if got := n.redeem(token, pw); got.status != 204 {
		t.Fatalf("redeem %+v", got)
	}
	n.code(t, "a non-governor nominating", n.nominate(n.b, n.gUser), 403, string(commands.PermissionDenied))
	n.code(t, "the governor nominating itself", n.nominate(n.a, EmptyAdmin), 422, string(commands.PrerequisiteFailed))
	n.code(t, "a member-role nominee", n.nominate(n.a, memberUser), 422, string(commands.PrerequisiteFailed))
	n.code(t, "an unknown nominee", n.nominate(n.a, "nobody"), 422, string(commands.PrerequisiteFailed))
	if got := n.cmd(n.a, "identity.suspend_user", n.bUser, nil); got.status != http.StatusOK {
		t.Fatalf("suspend %s", got.raw)
	}
	n.code(t, "a suspended nominee", n.nominate(n.a, n.bUser), 422, string(commands.PrerequisiteFailed))
	cUser, _ := noneSecondAdmin(n.world, n.a, "third@example.invalid")
	n.must(n.s.grantInstallation(n.gUser, n.s.clock()))
	n.code(t, "an existing governor as nominee", n.nominate(n.a, n.gUser), 422, string(commands.PrerequisiteFailed))
	n.code(t, "two governors already", n.nominate(n.a, cUser), 422, string(commands.PrerequisiteFailed))
	if n.s.governors.pending != nil {
		t.Fatal("a refused nomination is pending")
	}
}

func TestGovernorAcceptanceRefusals(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	id, digest := field(nominated, "nomination"), field(nominated, "digest")
	n.code(t, "a second pending nomination", n.nominate(n.a, n.bUser), 422, string(commands.InvalidStage))
	n.code(t, "the nominator accepting", n.respond(n.a, id, digest, "accept"), 403, string(commands.PermissionDenied))
	n.code(t, "a third person accepting", n.respond(n.b, id, digest, "accept"), 403, string(commands.PermissionDenied))
	n.code(t, "an unknown nomination", n.respond(n.g, "governor-nomination-9", digest, "accept"), 422, string(commands.InvalidStage))
	n.code(t, "the third person withdrawing", n.cmd(n.b, governorWithdraw, id, nil), 403, string(commands.PermissionDenied))
	n.must(n.s.grantInstallation(n.bUser, n.s.clock()))
	n.code(t, "another governor withdrawing", n.cmd(n.b, governorWithdraw, id, nil), 403, string(commands.PermissionDenied))
	n.must(n.s.admin.RevokeGrant("installation-"+n.bUser, 1))
	n.code(t, "a wrong digest", n.respond(n.g, id, strings.Repeat("0", 64), "accept"), 409, string(commands.ApprovalStale))
	if n.s.governors.pending != nil || len(n.governorGrants(n.gUser)) != 0 {
		t.Fatal("a stale acceptance granted or kept the nomination")
	}
	again := n.nominate(n.a, n.gUser)
	n.s.governors.pending.expires = n.s.clock()
	n.code(t, "an expired nomination", n.respond(n.g, field(again, "nomination"), field(again, "digest"), "accept"), 422, string(commands.InvalidStage))
	third := n.nominate(n.a, n.gUser)
	if got := n.cmd(n.a, "identity.change_role", n.gUser, map[string]string{"role": "member"}); got.status != http.StatusOK {
		t.Fatalf("demote %s", got.raw)
	}
	n.code(t, "a nominee who changed role", n.respond(n.g, field(third, "nomination"), field(third, "digest"), "accept"), 409, string(commands.ApprovalStale))
	if len(n.governorGrants(n.gUser)) != 0 || len(n.s.governorHolders()) != 1 || n.s.governors.closed {
		t.Fatal("a refused acceptance changed the governors")
	}
}

func TestGovernorAcceptanceAfterTheNominatorIsSuspended(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	n.must(n.s.grantInstallation(n.bUser, n.s.clock()))
	if got := n.cmd(n.b, "identity.suspend_user", EmptyAdmin, nil); got.status != http.StatusOK {
		t.Fatalf("suspend %s", got.raw)
	}
	n.must(n.s.admin.RevokeGrant("installation-"+n.bUser, 1))
	n.code(t, "the nominator suspended", n.respond(n.g, field(nominated, "nomination"), field(nominated, "digest"), "accept"), 409, string(commands.ApprovalStale))
	if len(n.governorGrants(n.gUser)) != 0 || n.s.governors.closed || n.s.governors.pending != nil || len(n.coGovernorRecords()) != 0 {
		t.Fatalf("a suspended nominator's nomination was accepted %+v", n.s.governors)
	}
}

func TestGovernorNominationDeclineAndWithdraw(t *testing.T) {
	n := nonSampleWorld(t)
	first := n.nominate(n.a, n.gUser)
	if got := n.respond(n.g, field(first, "nomination"), "", "decline"); got.status != http.StatusOK || got.body["state"] != "declined" {
		t.Fatalf("decline %s", got.raw)
	}
	second := n.nominate(n.a, n.gUser)
	if got := n.cmd(n.a, governorWithdraw, field(second, "nomination"), nil); got.status != http.StatusOK {
		t.Fatalf("withdraw %s", got.raw)
	}
	n.code(t, "accepting a withdrawn nomination", n.respond(n.g, field(second, "nomination"), field(second, "digest"), "accept"), 422, string(commands.InvalidStage))
	n.governor(t)
}

func TestGovernorBootstrapUnderHoldAndLedgerBlock(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	n.s.enterHold("synthetic-test")
	n.code(t, "a nomination during a hold", n.nominate(n.a, n.bUser), 503, string(commands.DependencyUnavailable))
	n.code(t, "an acceptance after a hold began", n.respond(n.g, field(nominated, "nomination"), field(nominated, "digest"), "accept"), 503, string(commands.DependencyUnavailable))
	if n.s.governors.pending == nil || len(n.governorGrants(n.gUser)) != 0 {
		t.Fatal("a held acceptance changed state")
	}
	n.s.hold = nil
	n.stoppedLedger()
	n.code(t, "an acceptance with a stopped ledger", n.respond(n.g, field(nominated, "nomination"), field(nominated, "digest"), "accept"), 503, string(commands.DependencyUnavailable))
	if len(n.governorGrants(n.gUser)) != 0 || n.s.governors.closed {
		t.Fatal("a blocked acceptance granted")
	}
}

func TestGovernorAcceptanceFaults(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	n.s.fault = func(at string) bool { return at == "grant" }
	n.code(t, "a failed grant", n.respond(n.g, field(nominated, "nomination"), field(nominated, "digest"), "accept"), 503, string(commands.DependencyUnavailable))
	records := n.coGovernorRecords()
	if len(records) != 2 || records[1].Decision != decisionledger.IncreaseAborted || len(n.governorGrants(n.gUser)) != 0 || n.s.governors.closed || n.s.governors.pending == nil {
		t.Fatalf("after a failed grant %+v %+v", records, n.s.governors)
	}
	var logs bytes.Buffer
	n.s.log = slog.New(slog.NewJSONHandler(&logs, nil))
	n.s.fault = func(at string) bool { return at == "governor-confirm" }
	n.code(t, "an unconfirmed acceptance", n.respond(n.g, field(nominated, "nomination"), field(nominated, "digest"), "accept"), 503, string(commands.DependencyUnavailable))
	if len(n.governorGrants(n.gUser)) != 1 || !n.s.governors.closed || !strings.Contains(logs.String(), "governor_not_durable") {
		t.Fatalf("after an unconfirmed acceptance %v %+v %s", n.governorGrants(n.gUser), n.s.governors, logs.String())
	}
}

func TestGovernorBootstrapIsSerialized(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	id, digest := field(nominated, "nomination"), field(nominated, "digest")
	var wg sync.WaitGroup
	replies := make([]reply, 4)
	for i := range replies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				replies[i] = n.respond(n.g, id, digest, "accept")
				return
			}
			replies[i] = n.nominate(n.a, n.bUser)
		}()
	}
	wg.Wait()
	accepted := 0
	for _, r := range replies {
		if r.status == http.StatusOK && r.body["state"] == "accepted" {
			accepted++
		}
		if r.status == http.StatusOK && field(r, "nomination") != "" {
			t.Errorf("a concurrent second nomination %s", r.raw)
		}
	}
	if accepted != 1 || len(n.s.governorHolders()) != 2 || !n.s.governors.closed {
		t.Fatalf("accepted %d holders %v", accepted, n.s.governorHolders())
	}
}

func TestGovernorBootstrapIsRefusedUnderTheSampleSeed(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(MemberLogin, pw)
	n := nonSample{world: f, a: f.as(AdminLogin), g: f.as(MemberLogin)}
	n.code(t, "a sample nomination", n.nominate(n.a, SampleMember), 501, string(commands.UnsupportedCapability))
	n.code(t, "a sample withdrawal", n.cmd(n.a, governorWithdraw, "governor-nomination-1", nil), 501, string(commands.UnsupportedCapability))
	n.code(t, "a sample acceptance", n.respond(n.g, "governor-nomination-1", strings.Repeat("0", 64), "accept"), 501, string(commands.UnsupportedCapability))
}

func TestAnEarlierEpochsCoGovernorDoesNotCloseTheWindow(t *testing.T) {
	n := nonSampleWorld(t)
	n.governor(t)
	g := n.restart(nil)
	defer g.s.Close()
	a := g.firstAdmin("again@example.invalid")
	second, _ := noneSecondAdmin(g, a, "second-again@example.invalid")
	k := nonSample{world: g, a: a}
	if got := k.nominate(a, second); got.status != http.StatusOK {
		t.Fatalf("a nomination in a new epoch %s", got.raw)
	}
	found := 0
	for _, rec := range g.s.ledger.Decisions() {
		if rec.Decision.Increase == decisionledger.IncreaseCoGovernor {
			found++
		}
	}
	if found != 1 {
		t.Fatalf("the earlier record %d", found)
	}
}

func TestACoGovernorRecordIsIdentityNeutralOnReplay(t *testing.T) {
	plain := nonSampleWorld(t)
	without := plain.restart(nil)
	defer without.s.Close()
	n := nonSampleWorld(t)
	n.governor(t)
	with := n.restart(nil)
	defer with.s.Close()
	sequences := map[string]bool{}
	for _, rec := range with.s.ledger.Decisions() {
		d := rec.Decision
		if d.Increase == decisionledger.IncreaseCoGovernor || d.Decision == decisionledger.IncreaseConfirmed {
			sequences[strconv.FormatUint(rec.Sequence, 10)] = true
		}
	}
	if len(sequences) != 2 {
		t.Fatalf("co-governor records %v", sequences)
	}
	for seq := range sequences {
		if note, ok := with.s.replayNotes[seq]; ok {
			t.Errorf("a co-governor record %s noted %s", seq, note)
		}
	}
	if len(with.s.replayNotes) != len(without.s.replayNotes) || len(with.s.awaiting) != len(without.s.awaiting) || len(with.s.stranded) != len(without.s.stranded) ||
		len(with.s.operatorMembers()) != len(without.s.operatorMembers()) || with.s.held() != without.s.held() {
		t.Fatalf("replay differs: notes %v/%v awaiting %d/%d", with.s.replayNotes, without.s.replayNotes, len(with.s.awaiting), len(without.s.awaiting))
	}
}

func TestGovernorAcceptanceNeedsAFreshSignIn(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	n.advance(stepUpDefault + time.Second)
	n.code(t, "a stale sign-in", n.respond(n.g, field(nominated, "nomination"), field(nominated, "digest"), "accept"), 403, CodeReauthentication)
	if len(n.governorGrants(n.gUser)) != 0 || n.s.governors.closed {
		t.Fatal("a stale sign-in accepted")
	}
}
