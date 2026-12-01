package server

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

func conn(kind string) string { return connectorCommand + kind }

type connectorWorld struct {
	world
	a, b, m actor
}

func connectorSetup(t *testing.T) connectorWorld {
	t.Helper()
	f := memberWorld(t)
	f.s.collector.sleep = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	return connectorWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), m: f.as(MemberLogin)}
}

func (c connectorWorld) expect(t *testing.T, name string, got reply, status int, code string) {
	t.Helper()
	if got.status != status || code != "" && got.body["code"] != code {
		t.Errorf("%s: %d %s; want %d %s", name, got.status, got.raw, status, code)
	}
}

func (c connectorWorld) declare(t *testing.T, state string) reply {
	t.Helper()
	now := c.s.clock()
	return c.run(c.a, conn(declareKind), connectorsTarget, map[string]string{"provider": sourcesim.Provider, "version": sourcesim.Version, "operation": "fetch_costs",
		"kind": "provider_original", "contract": "direct", "region": "synthetic", "source": sourcesim.Version, "state": state, "evidence_level": "simulated",
		"evidence_reference": sourcesim.Fixture(), "evidence_verifier": connectors.SimulatorVerifier, "product_version": sourcesim.Version,
		"checked_at": now.Add(-time.Hour).Format(time.RFC3339), "valid_until": now.Add(30 * 24 * time.Hour).Format(time.RFC3339)})
}

func (c connectorWorld) bindingFields() map[string]string {
	return map[string]string{"connection": "conn-sim", "provider": sourcesim.Provider, "mode": "synthetic", "profile": connectors.SyntheticProfile, "contract": "direct",
		"region": "synthetic", "source": sourcesim.Version, "source_account": sourcesim.Account, "account_role": "payer", "credential": connectors.StageCollector,
		"scopes": sourcesim.Parent, "members": "synthetic-member-b@2026-10-01T00:00:00Z/2026-11-01T00:00:00Z", "from": "2026-09-01T00:00:00Z", "to": "2026-11-01T00:00:00Z"}
}

func (c connectorWorld) bound(t *testing.T) {
	t.Helper()
	c.expect(t, "declare", c.declare(t, "simulated"), http.StatusOK, "")
	proposed := c.run(c.a, conn(bindProposeKind), connectorsTarget, c.bindingFields())
	c.expect(t, "propose a binding", proposed, http.StatusOK, "")
	target := fieldOf(proposed, "target")
	c.expect(t, "self-approval of a binding", c.run(c.a, conn(bindApproveKind), target, nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	c.expect(t, "approve a binding", c.run(c.b, conn(bindApproveKind), target, nil), http.StatusOK, "")
	c.expect(t, "approve a binding again", c.run(c.b, conn(bindApproveKind), target, nil), http.StatusConflict, string(commands.ApprovalStale))
}

func fieldOf(got reply, name string) string {
	fields, _ := got.body["fields"].(map[string]any)
	value, _ := fields[name].(string)
	return value
}

func (c connectorWorld) collect(t *testing.T, month string) string {
	t.Helper()
	start, _ := time.Parse("2006-01", month)
	got := c.run(c.a, conn(runKind), connectorsTarget, map[string]string{"connection": "conn-sim", "scope": sourcesim.Parent, "operation": "fetch_costs",
		"kind": "provider_original", "period_start": start.Format(time.RFC3339), "period_end": start.AddDate(0, 1, 0).Format(time.RFC3339)})
	if got.status != http.StatusAccepted || got.body["job_id"] == nil {
		t.Fatalf("collection_run: %d %s", got.status, got.raw)
	}
	c.s.drainCollect()
	return got.body["job_id"].(string)
}

func (c connectorWorld) read(a actor, path string) reply {
	return c.do("GET", path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func TestConnectorDefinitionsCarryTheirRights(t *testing.T) {
	f := setup(t, SeedSample).ready()
	want := map[string]gate.Action{}
	for _, kind := range []string{declareKind, bindProposeKind, bindApproveKind, bindRetireKind, trustProposeKind, trustApproveKind, trustRevokeKind, keyAddKind, keyApproveKind, keyRetireKind} {
		want[kind] = gate.AdministerConnectors
	}
	for _, kind := range []string{runKind, resumeKind, abandonKind, adoptProposeKind, retireProposeKind, correctProposeKind, holdKind} {
		want[kind] = gate.OperateCollections
	}
	for _, kind := range []string{adoptApproveKind, retireApproveKind, correctApproveKind, releaseKind} {
		want[kind] = gate.ApproveCollectionCount
	}
	definitions := f.s.connectorDefinitions()
	if len(definitions) != 21 || len(want) != 21 {
		t.Fatalf("definitions %d", len(definitions))
	}
	for _, d := range definitions {
		kind := strings.TrimPrefix(d.ID, connectorCommand)
		if d.Permission.Action != want[kind] || d.Permission.Kind != gate.InstallationKind || !d.Mutating || !d.Rationale || !f.s.mutating[d.ID] {
			t.Errorf("%s: %+v", d.ID, d.Permission)
		}
	}
	if k := f.s.jobKindTable[collectKind]; k.startedBy != collectStarter || k.action != gate.OperateCollections || k.limits.Repeatable || k.limits.Cancellable {
		t.Errorf("the collection job kind: %+v", k)
	}
}

func TestConnectorCommandsEndToEnd(t *testing.T) {
	c := connectorSetup(t)
	n := keys.Add(1)
	body, _ := json.Marshal(map[string]any{"request_id": fmt.Sprintf("req-%d", n), "target_id": connectorsTarget, "idempotency_key": fmt.Sprintf("key-%d", n),
		"expected_revision": c.revision(c.a), "rationale": "sample reason", "body": map[string]string{"provider": "x", "version": "v1", "operation": "fetch_costs",
			"kind": "provider_original", "contract": "direct", "region": "r", "source": "s", "state": "unsupported", "reason": "none"}})
	c.expect(t, "a member without the right", c.call(conn(declareKind), string(body), c.m.cookie, c.m.csrf), http.StatusForbidden, string(commands.PermissionDenied))
	c.expect(t, "a verified declaration", c.declare(t, "verified"), http.StatusNotImplemented, string(commands.UnsupportedCapability))
	if answer, _ := c.s.connectors.Permit(sourcesim.Provider, sourcesim.Version, connectors.FetchCosts, connectors.ProviderOriginal, sourcesim.Condition()); answer.Answer != connectors.Unknown {
		t.Errorf("a refused verified declaration left a capability: %+v", answer)
	}
	c.bound(t)
	if answer, _ := c.s.connectors.Permit(sourcesim.Provider, sourcesim.Version, connectors.FetchCosts, connectors.ProviderOriginal, sourcesim.Condition()); answer.Answer != connectors.AnswerSimulated {
		t.Errorf("the declared capability answers %+v", answer)
	}
	id := c.collect(t, "2026-09")
	job, err := c.s.jobs.Job(SampleWorkspace, id)
	if err != nil || job.Type != collectKind || string(job.State) != "succeeded" {
		t.Errorf("the collection job: %+v %v", job, err)
	}
	got := c.read(c.a, "/api/v1/collections/"+id)
	if got.status != http.StatusOK || got.body["state"] != string(connectors.Completed) || got.body["countable"] != false || got.body["mode"] != "synthetic" || fmt.Sprint(got.body["completion"]) != "1" {
		t.Errorf("the collection read: %d %s", got.status, got.raw)
	}
	q := url.Values{"connection": {"conn-sim"}, "scope": {sourcesim.Parent}, "operation": {"fetch_costs"}, "kind": {"provider_original"},
		"period_start": {"2026-09-01T00:00:00Z"}, "period_end": {"2026-10-01T00:00:00Z"}}
	subject := c.read(c.a, "/api/v1/collection-subjects?"+q.Encode())
	effective, _ := subject.body["effective"].(map[string]any)
	if subject.status != http.StatusOK || subject.body["countable"] != false || effective["id"] != id {
		t.Errorf("the subject read: %d %s", subject.status, subject.raw)
	}
	c.expect(t, "a read without the right", c.read(c.m, "/api/v1/collections/"+id), http.StatusForbidden, string(commands.PermissionDenied))
	c.expect(t, "a collection that does not exist", c.read(c.a, "/api/v1/collections/none"), http.StatusNotFound, string(commands.UnsupportedCommand))
	q.Set("period_start", "yesterday")
	c.expect(t, "a subject query that is not a time", c.read(c.a, "/api/v1/collection-subjects?"+q.Encode()), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	second := c.collect(t, "2026-09")
	adopt := c.run(c.a, conn(adoptProposeKind), collectionTarget+second, nil)
	c.expect(t, "propose an adoption", adopt, http.StatusOK, "")
	stale := c.run(c.a, conn(adoptProposeKind), collectionTarget+second, nil)
	c.expect(t, "self-approval of an adoption", c.run(c.a, conn(adoptApproveKind), fieldOf(adopt, "target"), nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	c.expect(t, "approve an adoption", c.run(c.b, conn(adoptApproveKind), fieldOf(adopt, "target"), nil), http.StatusOK, "")
	c.expect(t, "an adoption proposed before another change", c.run(c.b, conn(adoptApproveKind), fieldOf(stale, "target"), nil), http.StatusConflict, string(commands.ApprovalStale))
	retire := c.run(c.a, conn(retireProposeKind), collectionTarget+id, map[string]string{"reason": "conflict"})
	c.expect(t, "approve a retirement", c.run(c.b, conn(retireApproveKind), fieldOf(retire, "target"), nil), http.StatusOK, "")
	if view, _ := c.s.connectors.Collection(SampleWorkspace, id); view.State != connectors.Retired {
		t.Errorf("the retired collection: %s", view.State)
	}
	correct := c.run(c.a, conn(correctProposeKind), collectionTarget+second, map[string]string{"from": "1", "to": "1"})
	c.expect(t, "a correction that does not lower", correct, http.StatusUnprocessableEntity, string(commands.InvalidStage))
	c.expect(t, "approve a correction that is not open", c.run(c.b, conn(correctApproveKind), collectionTarget+second, map[string]string{"proposal": "1"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	c.expect(t, "retire the binding", c.run(c.a, conn(bindRetireKind), bindingTarget+"conn-sim", nil), http.StatusOK, "")
	c.expect(t, "a run on a retired binding", c.run(c.a, conn(runKind), connectorsTarget, map[string]string{"connection": "conn-sim", "scope": sourcesim.Parent,
		"operation": "fetch_costs", "kind": "provider_original", "period_start": "2026-10-01T00:00:00Z", "period_end": "2026-11-01T00:00:00Z"}), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestConnectorCommandsStayInTheirWorkspace(t *testing.T) {
	c := connectorSetup(t)
	c.bound(t)
	theirs := syntheticBinding("conn-theirs")
	if _, err := c.s.connectors.Bind(otherSpace, theirs); err != nil {
		t.Fatal(err)
	}
	if err := c.s.roles.grant(otherSpace, "conn-theirs", sourcesim.Provider, onboarding.CollectorReader, "collector:conn-theirs"); err != nil {
		t.Fatal(err)
	}
	collector := c.s.collector
	if _, err := collector.run(context.Background(), collectRequest{ID: "their-run", Workspace: otherSpace, Connection: "conn-theirs", Scope: sourcesim.Parent,
		Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal, PeriodStart: september, PeriodEnd: october, Actor: collectActor{ID: "x", Kind: "human"}}); err != nil {
		t.Fatal(err)
	}
	c.expect(t, "another workspace's collection read", c.read(c.a, "/api/v1/collections/their-run"), http.StatusNotFound, string(commands.UnsupportedCommand))
	for name, call := range map[string][2]string{
		"abandon":        {conn(abandonKind), collectionTarget + "their-run"},
		"adopt":          {conn(adoptProposeKind), collectionTarget + "their-run"},
		"retire binding": {conn(bindRetireKind), bindingTarget + "conn-theirs"},
	} {
		got := c.run(c.a, call[0], call[1], nil)
		if got.status == http.StatusOK || got.status == http.StatusAccepted {
			t.Errorf("%s of another workspace: %d %s", name, got.status, got.raw)
		}
	}
	foreign := &connectorProposal{workspace: otherSpace, kind: bindApproveKind, subject: "conn-x", proposer: "someone", binding: syntheticBinding("conn-x")}
	c.s.connectorBook.add(foreign)
	c.expect(t, "approve another workspace's proposal", c.run(c.b, conn(bindApproveKind), connectorProposalTarget+foreign.id, nil), http.StatusForbidden, string(commands.PermissionDenied))
	if foreign.state != connectorPending {
		t.Errorf("another workspace's proposal changed: %s", foreign.state)
	}
	q := url.Values{"connection": {"conn-theirs"}, "scope": {sourcesim.Parent}, "operation": {"fetch_costs"}, "kind": {"provider_original"},
		"period_start": {"2026-09-01T00:00:00Z"}, "period_end": {"2026-10-01T00:00:00Z"}}
	c.expect(t, "another workspace's subject", c.read(c.a, "/api/v1/collection-subjects?"+q.Encode()), http.StatusNotFound, string(commands.UnsupportedCommand))
	if view, _ := c.s.connectors.Collection(otherSpace, "their-run"); view.State != connectors.Completed || view.Completion != 1 {
		t.Errorf("their collection changed or counts across workspaces: %+v", view)
	}
	ours := c.collect(t, "2026-09")
	if got := c.read(c.a, "/api/v1/collections/"+ours); fmt.Sprint(got.body["completion"]) != "1" {
		t.Errorf("completion is not per workspace: %s", got.raw)
	}
}

func TestSourceTrustCommands(t *testing.T) {
	c := connectorSetup(t)
	print := strings.Repeat("ab", 32)
	proposed := c.run(c.a, conn(trustProposeKind), connectorsTarget, map[string]string{"connection": "trust-1", "fingerprint": print})
	c.expect(t, "propose a source connection", proposed, http.StatusOK, "")
	c.expect(t, "a fingerprint that is not hex", c.run(c.a, conn(trustProposeKind), connectorsTarget, map[string]string{"connection": "trust-2", "fingerprint": "zz"}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	target := sourceConnTarget + "trust-1"
	c.expect(t, "self-approval of a source connection", c.run(c.a, conn(trustApproveKind), target, map[string]string{"proposal": "1"}), http.StatusForbidden, string(commands.SelfApprovalDenied))
	c.expect(t, "another proposal number", c.run(c.b, conn(trustApproveKind), target, map[string]string{"proposal": "2"}), http.StatusConflict, string(commands.ApprovalStale))
	c.expect(t, "approve a source connection", c.run(c.b, conn(trustApproveKind), target, map[string]string{"proposal": "1"}), http.StatusOK, "")
	raw, _ := hex.DecodeString(print)
	if admitted, err := c.s.sourceTrust.Admit(trust.Presented{Fingerprint: trust.Fingerprint(raw), Workspace: SampleWorkspace, Endpoint: endpointPush}); err != nil || admitted.Connection != "trust-1" {
		t.Errorf("the approved connection: %+v %v", admitted, err)
	}
	seed := make([]byte, ed25519.SeedSize)
	public := base64.StdEncoding.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
	now := c.s.clock()
	added := c.run(c.a, conn(keyAddKind), target, map[string]string{"version": "v1", "public_key": public, "not_before": now.Format(time.RFC3339), "not_after": now.Add(24 * time.Hour).Format(time.RFC3339)})
	c.expect(t, "add a key", added, http.StatusOK, "")
	key := fieldOf(added, "target")
	c.expect(t, "self-approval of a key", c.run(c.a, conn(keyApproveKind), key, nil), http.StatusForbidden, string(commands.SelfApprovalDenied))
	c.expect(t, "approve a key", c.run(c.b, conn(keyApproveKind), key, nil), http.StatusOK, "")
	c.expect(t, "retire a key", c.run(c.a, conn(keyRetireKind), key, nil), http.StatusOK, "")
	c.expect(t, "a key that is not 32 bytes", c.run(c.a, conn(keyAddKind), target, map[string]string{"version": "v2", "public_key": "AAAA", "not_before": now.Format(time.RFC3339), "not_after": now.Add(time.Hour).Format(time.RFC3339)}), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	c.expect(t, "revoke the source connection", c.run(c.a, conn(trustRevokeKind), target, nil), http.StatusOK, "")
	if c.s.sourceTrust.Active(SampleWorkspace) {
		t.Errorf("the revoked connection is still active")
	}
	c.expect(t, "a source connection that is not in this workspace", c.run(c.a, conn(trustRevokeKind), sourceConnTarget+"none", nil), http.StatusForbidden, string(commands.PermissionDenied))
}

func TestNoProductionPathReachesVerified(t *testing.T) {
	c := connectorSetup(t)
	c.expect(t, "a verified declaration", c.declare(t, "verified"), http.StatusNotImplemented, string(commands.UnsupportedCapability))
	for _, d := range c.s.connectorDefinitions() {
		for _, field := range d.Fields {
			if field.Name == "allow_verified" {
				t.Errorf("%s takes allow_verified", d.ID)
			}
		}
	}
	direct := connectors.Capability{Provider: "aws", Version: "v1", Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal,
		Condition: connectors.Condition{Contract: "direct", Region: "us-east", Source: "cur2"}, State: connectors.Verified,
		Evidence: connectors.Evidence{Level: connectors.LevelProduction, Reference: "d", Verifier: "o", ProductVersion: "v1", CheckedAt: c.s.clock().Add(-time.Hour), ValidUntil: c.s.clock().Add(time.Hour)}}
	if _, err := c.s.connectors.Declare(direct); err == nil {
		t.Errorf("the server's registry accepted a verified capability")
	}
}

func TestPendingConnectorProposalsAreCounted(t *testing.T) {
	c := connectorSetup(t)
	c.expect(t, "declare", c.declare(t, "simulated"), http.StatusOK, "")
	c.expect(t, "propose a binding", c.run(c.a, conn(bindProposeKind), connectorsTarget, c.bindingFields()), http.StatusOK, "")
	c.expect(t, "propose a source connection", c.run(c.b, conn(trustProposeKind), connectorsTarget, map[string]string{"connection": "trust-1", "fingerprint": strings.Repeat("cd", 32)}), http.StatusOK, "")
	counted := map[string]int{}
	for _, store := range proposalStores {
		if store.name == "connector_proposals" {
			store.each(c.s, func(proposer string) { counted[proposer]++ })
		}
	}
	if counted[SampleAdmin] != 1 || counted[SampleAdmin2] != 1 {
		t.Errorf("pending connector proposals %v", counted)
	}
}

func TestApprovalsRecheckTheProposerAndThePointer(t *testing.T) {
	c := connectorSetup(t)
	c.expect(t, "declare", c.declare(t, "simulated"), http.StatusOK, "")
	proposed := c.run(c.a, conn(bindProposeKind), connectorsTarget, c.bindingFields())
	c.expect(t, "propose a binding", proposed, http.StatusOK, "")
	for _, g := range c.s.admin.Grants() {
		if g.SubjectID == SampleAdmin && !g.Closed && g.Terms.Action == gate.AdministerConnectors {
			if err := c.s.admin.RevokeGrant(g.ID, g.Version); err != nil {
				t.Fatal(err)
			}
		}
	}
	c.expect(t, "a proposal whose proposer lost the right", c.run(c.b, conn(bindApproveKind), fieldOf(proposed, "target"), nil), http.StatusConflict, string(commands.ApprovalStale))
	p, _ := c.s.connectorProposalOf(SampleWorkspace, fieldOf(proposed, "target"))
	if p == nil || p.state != connectorStale {
		t.Errorf("the proposal was not closed: %+v", p)
	}
	if _, err := c.s.connectors.BindingOf(SampleWorkspace, "conn-sim"); err == nil {
		t.Errorf("a binding was created from a stale proposal")
	}

	d := connectorSetup(t)
	d.bound(t)
	first := d.collect(t, "2026-09")
	second := d.collect(t, "2026-09")
	retire := d.run(d.a, conn(retireProposeKind), collectionTarget+first, map[string]string{"reason": "conflict"})
	adopt := d.run(d.a, conn(adoptProposeKind), collectionTarget+second, nil)
	d.expect(t, "approve the adoption", d.run(d.b, conn(adoptApproveKind), fieldOf(adopt, "target"), nil), http.StatusOK, "")
	d.expect(t, "a retirement proposed before the pointer moved", d.run(d.b, conn(retireApproveKind), fieldOf(retire, "target"), nil), http.StatusConflict, string(commands.ApprovalStale))
	if view, _ := d.s.connectors.Collection(SampleWorkspace, first); view.State != connectors.Completed {
		t.Errorf("a stale retirement changed the collection: %s", view.State)
	}
	again := d.run(d.a, conn(retireProposeKind), collectionTarget+first, map[string]string{"reason": "conflict"})
	d.expect(t, "a retirement proposed after the pointer moved", d.run(d.b, conn(retireApproveKind), fieldOf(again, "target"), nil), http.StatusOK, "")
}

func TestTheReadsReportTheRealPredicateWhichStaysFalseWithoutVerification(t *testing.T) {
	c := connectorSetup(t)
	c.bound(t)
	first := c.collect(t, "2026-09")
	second := c.collect(t, "2026-10")
	for _, id := range []string{first, second} {
		if got := c.read(c.a, "/api/v1/collections/"+id); got.status != http.StatusOK || got.body["countable"] != false {
			t.Errorf("%s: %s", id, got.raw)
		}
	}
	q := url.Values{"connection": {"conn-sim"}, "scope": {sourcesim.Parent}, "operation": {"fetch_costs"}, "kind": {"provider_original"},
		"period_start": {"2026-09-01T00:00:00Z"}, "period_end": {"2026-10-01T00:00:00Z"}}
	subject := c.read(c.a, "/api/v1/collection-subjects?"+q.Encode())
	if subject.status != http.StatusOK || subject.body["countable"] != false || subject.body["covered"] != false {
		t.Errorf("the subject: %s", subject.raw)
	}
	for _, setting := range []string{"connector_count_stale", "connector_count_withdrawn"} {
		found := false
		for _, s := range ConnectorSettingList() {
			found = found || s.Name == setting && s.Default == 0 && s.Min == 0 && s.Max == 1
		}
		if !found {
			t.Errorf("%s is not a 0-1 setting defaulting to 0", setting)
		}
	}
}
