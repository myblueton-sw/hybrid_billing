package connectors

import (
	"fmt"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

var (
	awsProfile = Profile{ID: "aws-test", Provider: "aws", Mode: ModeProvider, Revision: RevisionStated, AccountRoles: []string{"payer"}, Contracts: []string{"direct"},
		Kinds: []Kind{ProviderOriginal, ProForma, DistributorSales}, Alternative: "file-import"}
	ann = trust.Actor{ID: "ann", Kind: trust.KindHuman}
	bob = trust.Actor{ID: "bob", Kind: trust.KindHuman}
)

func trustLimits() trust.Limits {
	return trust.Limits{Workspaces: 8, Connections: 8, Retired: 32, Endpoints: 3, Keys: 2, Destinations: 4, Events: 4, Items: 3, Quarantine: 3, Allowlist: 2,
		Redirects: 2, Body: 64, Skew: time.Minute, KeyLife: 30 * 24 * time.Hour}
}

func trusted(t testing.TB, workspaces ...string) *trust.Registry {
	t.Helper()
	registry, err := trust.NewRegistry(trustLimits(), func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	for index, workspace := range workspaces {
		connection := trust.Connection{ID: "trust-1", Fingerprints: []trust.Fingerprint{{byte(index + 1)}}, Endpoints: []string{"sources.push"}}
		view, err := registry.ProposeConnection(workspace, connection, ann)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := registry.ApproveConnection(workspace, "trust-1", view.Proposal, bob); err != nil {
			t.Fatal(err)
		}
	}
	return registry
}

func configured(t testing.TB, config Config) Config {
	t.Helper()
	if config.Trust == nil {
		config.Trust = trusted(t, "w1", "w2")
	}
	if config.Profiles == nil {
		config.Profiles = []Profile{awsProfile}
	}
	if config.Simulators == nil {
		config.Simulators = map[string]string{"synthetic-cloud": fixtureDigest}
	}
	return config
}

func testScopes() []string {
	scopes := []string{"payer-1", "payer-2", "payer-9", "mixed", "zero", "total", "long", "new-part", "expired", "big", "waiting", "paged", "sums", "bytes", "elsewhere"}
	for index := 0; index <= 40; index++ {
		scopes = append(scopes, fmt.Sprintf("bad-%d", index), fmt.Sprintf("x%d", index), fmt.Sprintf("scope-%d", index))
	}
	return append(scopes, "scope-a", "scope-b")
}

func awsBinding() Binding {
	return Binding{Connection: "conn-1", TrustConnection: "trust-1", Provider: "aws", Mode: ModeProvider, Profile: "aws-test", Condition: usEast, SourceAccount: "acct-1",
		AccountRole: "payer", Credential: StageCollector, Scopes: testScopes(), From: relation}
}

func simBinding() Binding {
	return Binding{Connection: "conn-sim", Provider: "synthetic-cloud", Mode: ModeSynthetic, Profile: SyntheticProfile, Condition: usEast, SourceAccount: "acct-1",
		AccountRole: "payer", Credential: StageCollector, Scopes: testScopes(), From: relation}
}

func (b bench) bindAll() {
	b.t.Helper()
	for _, workspace := range []string{"w1", "w2"} {
		for _, binding := range []Binding{awsBinding(), simBinding()} {
			if _, err := b.r.Bind(workspace, binding); err != nil {
				b.t.Fatalf("bind %s in %s: %v", binding.Connection, workspace, err)
			}
		}
	}
}

func (b bench) about(spec Spec) Subject {
	b.t.Helper()
	about, err := b.r.SubjectOf(spec)
	if err != nil {
		b.t.Fatalf("subject of %s: %v", spec.ID, err)
	}
	return about
}

func awsSubject(spec Spec) Subject {
	return Subject{WorkspaceID: spec.WorkspaceID, Provider: "aws", Mode: ModeProvider, SourceAccount: "acct-1", ScopeID: spec.ScopeID, Operation: spec.Operation, Kind: spec.Kind,
		PeriodStart: spec.PeriodStart, PeriodEnd: spec.PeriodEnd}
}
