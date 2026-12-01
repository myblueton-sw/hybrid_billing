package server

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

func activeRoles(t *testing.T, s *Server, workspace, connection string) map[onboarding.Role]string {
	t.Helper()
	view, err := s.roles.registry.Readiness(workspace, connection)
	if err != nil {
		t.Fatal(err)
	}
	out := map[onboarding.Role]string{}
	for _, role := range view.Roles {
		if role.Active {
			out[role.Role] = role.Holder
		}
	}
	return out
}

func TestSourceRolesAreSeparatedPerConnection(t *testing.T) {
	f := setup(t, SeedSample).ready()
	s := f.s
	grant := func(actor, kind, workspace string, role onboarding.Role, holder, holderKind string) error {
		return s.grantSourceRole(actor, kind, workspace, "conn-other", sourcesim.Provider, role, holder, holderKind)
	}
	for name, err := range map[string]error{
		"a member":            grant(SampleMember, "human", SampleWorkspace, onboarding.Setup, "alice", "human"),
		"an assistant actor":  grant(SampleAdmin, actorAssistant, SampleWorkspace, onboarding.Setup, "alice", "human"),
		"another workspace":   grant(SampleAdmin, "human", "elsewhere", onboarding.Setup, "alice", "human"),
		"an assistant holder": grant(SampleAdmin, "human", SampleWorkspace, onboarding.Setup, "assistant-1", actorAssistant),
	} {
		if err == nil {
			t.Fatalf("%s was allowed", name)
		}
	}
	if err := grant(SampleAdmin, "human", SampleWorkspace, onboarding.Setup, "alice", "human"); err != nil {
		t.Fatal(err)
	}
	for _, role := range []onboarding.Role{onboarding.ExportWriter, onboarding.CollectorReader} {
		if err := grant(SampleAdmin, "human", SampleWorkspace, role, "alice", "human"); !errors.Is(err, onboarding.ErrRejected) {
			t.Fatalf("the setup holder took %s: %v", role, err)
		}
	}
	if err := grant(SampleAdmin, "human", SampleWorkspace, onboarding.ExportWriter, "export-service", "service"); err != nil {
		t.Fatal(err)
	}
	if err := grant(SampleAdmin, "human", SampleWorkspace, onboarding.CollectorReader, "collector:conn-other", "service"); err != nil {
		t.Fatal(err)
	}
	if err := s.withdrawSourceRole(SampleMember, "human", SampleWorkspace, "conn-other", onboarding.Setup); err == nil {
		t.Fatal("a member withdrew a role")
	}
	if err := s.withdrawSourceRole(SampleAdmin, "human", SampleWorkspace, "conn-other", onboarding.Setup); err != nil {
		t.Fatal(err)
	}
	roles := activeRoles(t, s, SampleWorkspace, "conn-other")
	if roles[onboarding.Setup] != "" || roles[onboarding.ExportWriter] != "export-service" || roles[onboarding.CollectorReader] != "collector:conn-other" {
		t.Fatalf("withdrawing setup leaves the writer and the reader: %+v", roles)
	}
	view, err := s.roles.registry.Readiness(SampleWorkspace, "conn-other")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range view.Roles {
		if role.Role == onboarding.Setup && !role.Expiry.Equal(role.At.Add(7*24*time.Hour)) {
			t.Fatalf("the setup period is the setting: %+v", role)
		}
	}
	if !s.roles.reading(SampleWorkspace, sampleConnection) || s.roles.reading("elsewhere", sampleConnection) {
		t.Fatal("the sample seed grants a reader in its workspace only")
	}
}

func TestTheCollectorNeedsALiveReaderGrant(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	if _, err := w.run(request("first", connectors.FetchCosts, september)); err != nil {
		t.Fatal(err)
	}
	if err := w.s.roles.withdraw("w1", "conn-sim", onboarding.CollectorReader); err != nil {
		t.Fatal(err)
	}
	var refusal collectRefusal
	if _, err := w.run(request("withdrawn", connectors.FetchCosts, october)); !errors.As(err, &refusal) || refusal.Reason != collectReaderMissing {
		t.Fatalf("a collection without a reader: %v", err)
	}
	if err := w.s.roles.grant("w1", "conn-sim", sourcesim.Provider, onboarding.CollectorReader, "collector:conn-sim"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.run(request("granted-again", connectors.FetchCosts, october)); err != nil {
		t.Fatal(err)
	}
	w.pass(366 * 24 * time.Hour)
	if _, err := w.run(request("expired", connectors.FetchCosts, october)); !errors.As(err, &refusal) || refusal.Reason != collectReaderMissing {
		t.Fatalf("a collection after the reader period: %v", err)
	}
	if err := w.s.roles.grant("w1", "conn-sim", sourcesim.Provider, onboarding.CollectorReader, "collector:conn-sim"); err != nil {
		t.Fatal("renewing a reader past its period", err)
	}
	if !w.s.roles.reading("w1", "conn-sim") {
		t.Fatal("the renewed reader does not count")
	}
	w.bind("w2", "conn-sim")
	if !w.s.roles.reading("w2", "conn-sim") || w.s.roles.reading("w3", "conn-sim") {
		t.Fatal("reader grants are kept per workspace")
	}
}

func TestSourceRoleGrantsSurviveARestart(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	if err := f.s.grantSourceRole(SampleAdmin, "human", SampleWorkspace, "conn-other", sourcesim.Provider, onboarding.Setup, "alice", "human"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.grantSourceRole(SampleAdmin, "human", SampleWorkspace, "conn-other", sourcesim.Provider, onboarding.ExportWriter, "export-service", "service"); err != nil {
		t.Fatal(err)
	}
	if err := f.s.withdrawSourceRole(SampleAdmin, "human", SampleWorkspace, "conn-other", onboarding.Setup); err != nil {
		t.Fatal(err)
	}
	before := activeRoles(t, f.s, SampleWorkspace, "conn-other")
	f.must(f.s.Close())
	for restart := 1; restart <= 2; restart++ {
		g := setupWith(t, func(c *Config) { c.Data = dir })
		if after := activeRoles(t, g.s, SampleWorkspace, "conn-other"); len(after) != 1 || after[onboarding.ExportWriter] != before[onboarding.ExportWriter] {
			t.Fatalf("restart %d: %+v, want %+v", restart, after, before)
		}
		if !g.s.roles.reading(SampleWorkspace, sampleConnection) {
			t.Fatal("the sample reader is lost after a restart")
		}
		f.must(g.s.Close())
	}
	matches, _ := filepath.Glob(filepath.Join(dir, roleJournalDir, roleJournalName) + "*")
	for _, path := range matches {
		data, err := os.ReadFile(path)
		f.must(err)
		if len(data) > 40 {
			data[len(data)/2] ^= 0x20
		}
		f.must(os.WriteFile(path, data, 0o600))
	}
	s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedSample, Passwords: fastPasswords(), Identity: IdentityLimits()})
	f.must(err)
	defer s.Close()
	if err := s.Start(); !errors.Is(err, ErrConfig) {
		t.Errorf("a damaged role journal: %v", err)
	}
}

func TestStorageQueryAndPeriodGuidanceAreSeparate(t *testing.T) {
	synthetic := guidanceFor(sourcesim.Provider)
	for _, value := range []guidanceValue{synthetic.StorageCost, synthetic.QueryCost, synthetic.ExpectedPeriod} {
		if value.State != guidanceSynthetic || value.Value == "" || value.Label == "" {
			t.Fatalf("%+v", synthetic)
		}
	}
	if synthetic.StorageCost == synthetic.QueryCost || synthetic.QueryCost == synthetic.ExpectedPeriod {
		t.Fatal("the three are separate values", synthetic)
	}
	real := guidanceFor("aws")
	for _, value := range []guidanceValue{real.StorageCost, real.QueryCost, real.ExpectedPeriod} {
		if value != (guidanceValue{State: guidanceUnknown}) {
			t.Fatalf("a real provider shows unknown until recorded: %+v", real)
		}
	}
	if len(SourceRoleSettingList()) != 2 {
		t.Fatal(SourceRoleSettingList())
	}
}

func TestAFailedRoleJournalWriteStopsSourceRoles(t *testing.T) {
	for _, failing := range []string{"grant", "withdraw"} {
		w := newCollectWorld(t, nil).ready()
		if _, err := w.run(request("first", connectors.FetchCosts, september)); err != nil {
			t.Fatal(err)
		}
		w.s.roles.record = func(op roleOp) error {
			if op.Kind == failing {
				return errors.New("disk full")
			}
			return nil
		}
		var err error
		if failing == "grant" {
			err = w.s.roles.grant("w1", "conn-other", sourcesim.Provider, onboarding.CollectorReader, "collector:conn-other")
		} else {
			err = w.s.roles.withdraw("w1", "conn-sim", onboarding.CollectorReader)
		}
		if !errors.Is(err, errRolesStopped) {
			t.Fatalf("%s: %v", failing, err)
		}
		w.s.roles.record = nil
		if w.s.roles.reading("w1", "conn-sim") || w.s.roles.reading("w1", "conn-other") {
			t.Fatalf("%s: a stopped role registry still answers reading", failing)
		}
		var refusal collectRefusal
		if _, err := w.run(request("after", connectors.FetchCosts, october)); !errors.As(err, &refusal) || refusal.Reason != collectReaderMissing {
			t.Fatalf("%s: the collector after a failed write: %v", failing, err)
		}
		for name, err := range map[string]error{
			"grant":    w.s.roles.grant("w1", "conn-new", sourcesim.Provider, onboarding.CollectorReader, "collector:conn-new"),
			"withdraw": w.s.roles.withdraw("w1", "conn-sim", onboarding.CollectorReader),
		} {
			if !errors.Is(err, errRolesStopped) {
				t.Fatalf("%s then %s: %v", failing, name, err)
			}
		}
	}
}
