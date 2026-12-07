package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pathauthority"
)

func (n nonSample) allowed(a actor, right gate.Action) bool {
	n.t.Helper()
	verifier := a.verifier(n.world)
	n.s.domain.Lock()
	defer n.s.domain.Unlock()
	answer, err := n.s.identity.Boundary().Access(verifier, n.s.bootWorkspace)
	if err != nil {
		return false
	}
	return n.s.gate.Decide(answer, ConsoleClient, gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: n.s.bootWorkspace}}).Allowed
}

func (n nonSample) pathInspect(a actor, id string) reply {
	n.t.Helper()
	body, _ := json.Marshal(map[string]any{"request_id": "path-inspect", "target_id": id, "body": map[string]string{}})
	return n.call("path_authority.inspect", string(body), a.cookie, a.csrf)
}

func (n nonSample) open(t *testing.T) {
	t.Helper()
	n.governor(t)
}

func TestPathAuthorityGrantsEachCapability(t *testing.T) {
	n := nonSampleWorld(t)
	n.open(t)
	for _, capability := range pathauthority.Capabilities() {
		right := pathCapabilityRights[capability]
		if n.allowed(n.b, right) {
			t.Fatalf("%s allowed before the grant", capability)
		}
		ceiling := n.ceiling(t, "path_authority", capability)
		human := n.human(t, "path_authority", capability, ceiling, n.bUser)
		if g, ok := n.s.grantView(human); !ok || g.SubjectID != n.bUser || g.Terms.Action != right || !strings.HasPrefix(human, pathauthority.GrantPrefix) {
			t.Fatalf("%s grant %+v", capability, g)
		}
		if !n.allowed(n.b, right) {
			t.Fatalf("%s refused after the grant", capability)
		}
		release := "path_authority." + pathReleaseKind(capability)
		if got := n.cmd(n.b, release, human, nil); got.status != http.StatusAccepted && got.status != http.StatusOK {
			t.Fatalf("%s self-release %s", capability, got.raw)
		}
		if n.allowed(n.b, right) {
			t.Fatalf("%s allowed after the release", capability)
		}
		n.code(t, capability+" release twice", n.cmd(n.b, release, human, nil), 403, string(commands.PermissionDenied))
		if got := n.pathInspect(n.a, "human-"+capability+"-"+n.bUser); field(got, "grant_status") != inputauthority.RevokedGrant {
			t.Fatalf("%s inspect after release %s", capability, got.raw)
		}
	}
}

func TestPathAuthorityRefusals(t *testing.T) {
	n := nonSampleWorld(t)
	n.open(t)
	fields := n.pathTimes(30)
	fields["capability"] = "confirm"
	n.code(t, "an unknown capability", n.cmd(n.a, "path_authority.propose_console", "bad-cap", fields), 422, string(commands.InvalidRequest))
	for _, excluded := range []string{"administer-installation", "confirm-input", "approve-access", "run_reconciliation"} {
		fields["capability"] = excluded
		n.code(t, "an excluded capability "+excluded, n.cmd(n.a, "path_authority.propose_console", "bad-"+strings.ReplaceAll(excluded, "_", "-"), fields), 422, string(commands.InvalidRequest))
	}
	long := n.pathTimes(31)
	long["capability"] = pathauthority.PublishInputs
	n.code(t, "a validity over 30 days", n.cmd(n.a, "path_authority.propose_console", "long", long), 422, string(commands.InvalidRequest))
	n.code(t, "a non-governor proposing", n.cmd(n.b, "path_authority.propose_console", "by-b", n.withCap(pathauthority.PublishInputs, 1)), 403, string(commands.PermissionDenied))
	proposed := n.cmd(n.a, "path_authority.propose_console", "self", n.withCap(pathauthority.PublishInputs, 1))
	digest := map[string]string{"digest": field(proposed, "digest")}
	n.code(t, "the proposer approving", n.cmd(n.a, "path_authority.approve", "self", digest), 403, string(commands.PermissionDenied))
	n.code(t, "a non-governor approving", n.cmd(n.b, "path_authority.approve", "self", digest), 403, string(commands.PermissionDenied))
	ceiling := n.ceiling(t, "path_authority", pathauthority.PublishInputs)
	toG := n.withCap(pathauthority.PublishInputs, 1)
	toG["recipient"], toG["ceiling"] = n.gUser, ceiling
	byG := n.cmd(n.g, "path_authority.propose_human", "recipient-proposes", toG)
	n.code(t, "the recipient proposing", byG, 403, string(commands.PermissionDenied))
	fromA := n.cmd(n.a, "path_authority.propose_human", "to-g", toG)
	n.code(t, "the recipient approving", n.cmd(n.g, "path_authority.approve", "to-g", map[string]string{"digest": field(fromA, "digest")}), 403, string(commands.PermissionDenied))
	outside := n.pathTimes(31)
	outside["capability"], outside["recipient"], outside["ceiling"] = pathauthority.PublishInputs, n.bUser, ceiling
	n.code(t, "a human grant outside the ceiling", n.cmd(n.a, "path_authority.propose_human", "outside", outside), 422, string(commands.InvalidRequest))
	n.code(t, "a missing target", n.pathInspect(n.a, "missing"), 403, string(commands.PermissionDenied))
	n.code(t, "a revoke of a missing grant", n.cmd(n.a, "path_authority.revoke", "path-grant-"+strings.Repeat("0", 64), nil), 403, string(commands.PermissionDenied))
	other := n.s.pathAuthority.bindings[ceiling]
	other.Workspace = "other-ws"
	n.s.pathAuthority.bindings["path-grant-"+strings.Repeat("1", 64)] = other
	n.code(t, "another workspace's grant", n.cmd(n.a, "path_authority.revoke", "path-grant-"+strings.Repeat("1", 64), nil), 403, string(commands.PermissionDenied))
}

func (n nonSample) withCap(capability string, days int) map[string]string {
	fields := n.pathTimes(days)
	fields["capability"] = capability
	return fields
}

func TestPathSelfRevokeIsBounded(t *testing.T) {
	n := nonSampleWorld(t)
	n.open(t)
	cUser, c := noneSecondAdmin(n.world, n.a, "third@example.invalid")
	ceiling := n.ceiling(t, "path_authority", pathauthority.PublishInputs)
	forB := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, n.bUser)
	forC := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, cUser)
	release := "path_authority." + pathReleaseKind(pathauthority.PublishInputs)
	n.code(t, "the recipient releasing the ceiling", n.cmd(n.b, release, ceiling, nil), 403, string(commands.PermissionDenied))
	n.code(t, "the recipient releasing another person's grant", n.cmd(n.b, release, forC, nil), 403, string(commands.PermissionDenied))
	n.code(t, "the recipient revoking as a governor", n.cmd(n.b, "path_authority.revoke", forB, nil), 403, string(commands.PermissionDenied))
	adopt := n.human(t, "path_authority", pathauthority.AdoptMappings, n.ceiling(t, "path_authority", pathauthority.AdoptMappings), n.bUser)
	n.code(t, "releasing a grant through another capability", n.cmd(n.b, release, adopt, nil), 403, string(commands.PermissionDenied))
	if got := n.cmd(n.b, release, forB, nil); got.status != http.StatusAccepted && got.status != http.StatusOK {
		t.Fatalf("self-release %s", got.raw)
	}
	for _, id := range []string{ceiling, forC, adopt} {
		if g, _ := n.s.grantView(id); g.Closed {
			t.Fatalf("%s ended by a self-release", id)
		}
	}
	if !n.allowed(c, gate.PublishInputs) {
		t.Fatal("C lost its right")
	}
}

func TestPathCeilingRevocationCascadesOnlyUnderIt(t *testing.T) {
	n := nonSampleWorld(t)
	n.open(t)
	cUser, c := noneSecondAdmin(n.world, n.a, "third@example.invalid")
	ceiling := n.ceiling(t, "path_authority", pathauthority.PublishInputs)
	forB := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, n.bUser)
	forC := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, cUser)
	second := n.twoPerson(t, "path_authority", n.g, n.a, "ceiling-second", pathauthority.PublishInputs, n.pathTimes(30))
	fields := n.pathTimes(30)
	fields["recipient"], fields["ceiling"] = cUser, second
	underSecond := n.twoPerson(t, "path_authority", n.g, n.a, "human-under-second", pathauthority.PublishInputs, fields)
	otherCap := n.human(t, "path_authority", pathauthority.AdoptMappings, n.ceiling(t, "path_authority", pathauthority.AdoptMappings), n.bUser)
	console := n.s.pathAuthority.bindings[second]
	console.CeilingID = ceiling
	n.s.pathAuthority.bindings[second] = console
	crossed := n.s.pathAuthority.bindings[otherCap]
	crossed.CeilingID = ceiling
	n.s.pathAuthority.bindings[otherCap] = crossed
	activation := pathGrants(n.world)
	if len(activation) == 0 {
		t.Fatal("no activation grants")
	}
	revoked := n.cmd(n.a, "path_authority.revoke", ceiling, nil)
	if revoked.status != http.StatusAccepted && revoked.status != http.StatusOK {
		t.Fatalf("revoke %s", revoked.raw)
	}
	for _, id := range []string{ceiling, forB, forC} {
		if g, _ := n.s.grantView(id); !g.Closed {
			t.Fatalf("%s survived the cascade", id)
		}
	}
	for _, id := range []string{second, underSecond, otherCap} {
		if g, _ := n.s.grantView(id); g.Closed {
			t.Fatalf("%s ended outside the cascade", id)
		}
	}
	for id := range activation {
		if g, _ := n.s.grantView(id); g.Closed {
			t.Fatalf("activation grant %s ended", id)
		}
	}
	if n.allowed(n.b, gate.PublishInputs) || !n.allowed(c, gate.PublishInputs) || !n.allowed(n.a, gate.PublishInputs) {
		t.Fatal("rights after the cascade")
	}
	want := []string{forB, forC}
	slices.Sort(want)
	var line *decisionledger.Decision
	for _, rec := range n.s.ledger.Decisions() {
		if rec.Decision.Decision == decisionledger.RevokeGrant && rec.Decision.Target == ceiling {
			d := rec.Decision
			line = &d
		}
	}
	if line == nil || !slices.Equal(line.EndedGrants, want) {
		t.Fatalf("the ledgered revocation %+v want %v", line, want)
	}
	for _, id := range []string{"human-" + pathauthority.PublishInputs + "-" + n.bUser, "human-" + pathauthority.PublishInputs + "-" + cUser} {
		if got := n.pathInspect(n.a, id); field(got, "grant_status") != inputauthority.RevokedGrant {
			t.Fatalf("inspect %s", got.raw)
		}
	}
	n.code(t, "a second revoke of the ceiling", n.cmd(n.a, "path_authority.revoke", ceiling, nil), 422, string(commands.InvalidStage))
	if g, _ := n.s.grantView(ceiling); !protectedGrant(g) {
		t.Fatal("a path grant is not protected from replay")
	}
}

func TestPathCascadeFaultKeepsTheCeilingForARetry(t *testing.T) {
	n := nonSampleWorld(t)
	n.open(t)
	cUser, _ := noneSecondAdmin(n.world, n.a, "third@example.invalid")
	ceiling := n.ceiling(t, "path_authority", pathauthority.PublishInputs)
	forB := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, n.bUser)
	forC := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, cUser)
	before := len(n.s.ledger.Decisions())
	var logs bytes.Buffer
	n.s.log = slog.New(slog.NewJSONHandler(&logs, nil))
	calls := 0
	n.s.fault = func(at string) bool {
		if at != "path-cascade" {
			return false
		}
		calls++
		return calls == 2
	}
	failed := n.cmd(n.a, "path_authority.revoke", ceiling, nil)
	if failed.status == http.StatusOK || failed.status == http.StatusAccepted {
		t.Fatalf("a faulted cascade succeeded %s", failed.raw)
	}
	n.s.fault = nil
	if g, _ := n.s.grantView(ceiling); g.Closed {
		t.Fatal("the ceiling ended before its human grants")
	}
	for _, rec := range n.s.ledger.Decisions()[before:] {
		if rec.Decision.Decision == decisionledger.RevokeGrant {
			t.Fatalf("a failed cascade was recorded %+v", rec.Decision)
		}
	}
	closed, remaining := "", ""
	for _, id := range []string{forB, forC} {
		if g, _ := n.s.grantView(id); g.Closed {
			closed = id
		} else {
			remaining = id
		}
	}
	if closed == "" || remaining == "" {
		t.Fatalf("grants after the second fault point closed %q remaining %q", closed, remaining)
	}
	failure := logLines(t, logs.String(), "path_ceiling_cascade_failed")
	if len(failure) != 1 || !strings.Contains(logs.String(), closed) || !strings.Contains(logs.String(), remaining) {
		t.Fatalf("failure log %s", logs.String())
	}
	retried := n.cmd(n.a, "path_authority.revoke", ceiling, nil)
	if retried.status != http.StatusOK && retried.status != http.StatusAccepted {
		t.Fatalf("retry %s", retried.raw)
	}
	for _, id := range []string{ceiling, forB, forC} {
		if g, _ := n.s.grantView(id); !g.Closed {
			t.Fatalf("%s is open after the retry", id)
		}
	}
	revokes := 0
	for _, rec := range n.s.ledger.Decisions()[before:] {
		if d := rec.Decision; d.Decision == decisionledger.RevokeGrant {
			revokes++
			if len(d.EndedGrants) != 1 || d.EndedGrants[0] != remaining {
				t.Fatalf("retry record %+v", d)
			}
		}
	}
	if revokes != 1 {
		t.Fatalf("revoke records %d", revokes)
	}
}

func TestPathAuthorityUnderATrustHold(t *testing.T) {
	n := nonSampleWorld(t)
	n.open(t)
	ceiling := n.ceiling(t, "path_authority", pathauthority.PublishInputs)
	human := n.human(t, "path_authority", pathauthority.PublishInputs, ceiling, n.bUser)
	pending := n.cmd(n.a, "path_authority.propose_console", "pending", n.withCap(pathauthority.AdoptMappings, 1))
	n.s.enterHold("synthetic-test")
	for _, verb := range []string{"propose_console", "propose_human"} {
		fields := n.withCap(pathauthority.AdoptMappings, 1)
		if verb == "propose_human" {
			fields["recipient"], fields["ceiling"] = n.bUser, ceiling
		}
		n.code(t, verb+" during a hold", n.cmd(n.a, "path_authority."+verb, "held-"+verb, fields), 503, string(commands.DependencyUnavailable))
	}
	n.code(t, "approve during a hold", n.cmd(n.g, "path_authority.approve", "pending", map[string]string{"digest": field(pending, "digest")}), 503, string(commands.DependencyUnavailable))
	if got := n.pathInspect(n.a, "pending"); got.status != http.StatusOK {
		t.Fatalf("inspect during a hold %s", got.raw)
	}
	if got := n.cmd(n.a, "path_authority.withdraw", "pending", map[string]string{"digest": field(pending, "digest")}); got.status != http.StatusOK {
		t.Fatalf("withdraw during a hold %s", got.raw)
	}
	if got := n.cmd(n.b, "path_authority."+pathReleaseKind(pathauthority.PublishInputs), human, nil); got.status != http.StatusAccepted && got.status != http.StatusOK {
		t.Fatalf("release during a hold %s", got.raw)
	}
	if got := n.cmd(n.a, "path_authority.revoke", ceiling, nil); got.status != http.StatusAccepted && got.status != http.StatusOK {
		t.Fatalf("revoke during a hold %s", got.raw)
	}
}

func TestGovernorWithdrawIsAllowedUnderATrustHold(t *testing.T) {
	n := nonSampleWorld(t)
	nominated := n.nominate(n.a, n.gUser)
	n.s.enterHold("synthetic-test")
	if got := n.cmd(n.a, governorWithdraw, field(nominated, "nomination"), nil); got.status != http.StatusOK {
		t.Fatalf("withdraw during a hold %s", got.raw)
	}
}
