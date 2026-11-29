package server

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

func TestBinderMapsOrganizationStatesToNodes(t *testing.T) {
	orgs, _ := organizations.NewRegistry(Installation)
	put := func(_ uint64, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	put(orgs.PutWorkspace(organizations.Workspace{ID: "w1", Profile: organizations.ProfileGroup, State: organizations.Active}, 0))
	put(orgs.PutWorkspace(organizations.Workspace{ID: "w2", Profile: organizations.ProfileGroup, State: organizations.Active}, 0))
	put(orgs.PutParty(organizations.Party{ID: "le-a", WorkspaceID: "w1", Kind: organizations.LegalEntity, State: organizations.Active}, 0))
	put(orgs.PutParty(organizations.Party{ID: "le-b", WorkspaceID: "w1", Kind: organizations.LegalEntity, State: organizations.Active}, 0))
	put(orgs.PutParty(organizations.Party{ID: "unit-a", WorkspaceID: "w1", Kind: organizations.InternalUnit, ParentID: "le-a", State: organizations.Active}, 0))
	put(orgs.PutParty(organizations.Party{ID: "unit-b", WorkspaceID: "w1", Kind: organizations.InternalUnit, ParentID: "le-b", State: organizations.Active}, 0))
	put(orgs.PutParty(organizations.Party{ID: "unit-off", WorkspaceID: "w1", Kind: organizations.InternalUnit, ParentID: "le-a", State: organizations.Active}, 0))
	put(orgs.PutParty(organizations.Party{ID: "unit-off", WorkspaceID: "w1", Kind: organizations.InternalUnit, ParentID: "le-a", State: organizations.Suspended}, 1))
	put(orgs.PutParty(organizations.Party{ID: "le-b", WorkspaceID: "w1", Kind: organizations.LegalEntity, State: organizations.Suspended}, 1))
	put(orgs.PutParty(organizations.Party{ID: "le-z", WorkspaceID: "w2", Kind: organizations.LegalEntity, State: organizations.Active}, 0))
	dir, err := orgBinder{orgs}.Directory("w1")
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]relationships.Node{
		"le-a":     {Class: relationships.NodeLegalEntity, LegalEntity: "le-a", Active: true},
		"le-b":     {Class: relationships.NodeLegalEntity, LegalEntity: "le-b"},
		"unit-a":   {Class: relationships.NodeUnit, LegalEntity: "le-a", Active: true},
		"unit-b":   {Class: relationships.NodeUnit, LegalEntity: "le-b"},
		"unit-off": {Class: relationships.NodeUnit, LegalEntity: "le-a"},
		"le-z":     {},
		"acct-1":   {},
	} {
		if got := dir.Node(id); got != want {
			t.Errorf("%s: %+v; want %+v", id, got, want)
		}
	}
	if _, err := (orgBinder{orgs}).Directory("nowhere"); !errors.Is(err, relationships.ErrNotFound) {
		t.Errorf("unknown workspace %v", err)
	}
	if _, err := (orgBinder{orgs}).Directory("bad id"); err == nil || errors.Is(err, relationships.ErrNotFound) || errors.Is(err, relationships.ErrState) {
		t.Errorf("invalid workspace %v", err)
	}
	put(orgs.PutWorkspace(organizations.Workspace{ID: "w2", Profile: organizations.ProfileGroup, State: organizations.Suspended}, 1))
	if _, err := (orgBinder{orgs}).Directory("w2"); !errors.Is(err, relationships.ErrState) {
		t.Errorf("suspended workspace %v", err)
	}
}

func TestTheSampleSealsThroughTheBoundRegistry(t *testing.T) {
	f := setup(t, SeedSample).ready()
	if active := f.activeRelationships(t); active != 1 {
		t.Fatalf("active %d", active)
	}
	if err := f.s.rels.Draft("other-workspace", "plan-x", 0); !errors.Is(err, relationships.ErrNotFound) {
		t.Errorf("a workspace the organizations registry does not know %v", err)
	}
	for id, want := range map[string]organizations.DocumentKey{
		"sample-profile-north": {WorkspaceID: SampleWorkspace, IssuerLegalEntityID: "sample-le-seller", BuyerLegalEntityID: "sample-le-north", PayerID: "sample-le-north",
			Currency: "USD", Path: organizations.ExternalInvoice},
		"sample-profile-south": {WorkspaceID: SampleWorkspace, IssuerLegalEntityID: "sample-le-seller", BuyerLegalEntityID: "sample-le-south", PayerID: "sample-le-south",
			Currency: "USD", Path: organizations.ExternalInvoice},
		"sample-profile-north-cb": {WorkspaceID: SampleWorkspace, IssuerLegalEntityID: "sample-le-north", BuyerLegalEntityID: "sample-le-north", Currency: "USD",
			Path: organizations.InternalChargeback},
	} {
		if got, err := f.s.orgs.DocumentKey(SampleWorkspace, id); err != nil || got != want {
			t.Errorf("%s: %+v %v", id, got, err)
		}
	}
}

func TestProposeRefusesAUnitUnderAnotherLegalEntity(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	for _, target := range []string{"sample-le-south", "sample-unit-south-web", "sample-le-seller"} {
		f.failed(t, target, f.proposeChange(root, "hierarchy", "sample-unit-north-ops", "set", target, "2026-12-01"), commands.InvalidRequest, "target")
	}
	if got := f.proposeChange(root, "hierarchy", "sample-unit-north-ops", "set", "sample-unit-north-data", "2026-12-01"); got.body["business_state"] != "sealed" {
		t.Errorf("a unit under a unit of its own legal entity %+v", got.body)
	}
	if got := f.proposeChange(root, "hierarchy", "sample-acct-01", "set", "sample-le-south", "2026-12-01"); got.body["business_state"] != "sealed" {
		t.Errorf("an account moved across legal entities %+v", got.body)
	}
}

func TestReadRowsCarryLegalEntityAndAttribution(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	start, stop := sampleDay(2026, 1, 1), sampleDay(2026, 6, 1)
	if err := f.s.rels.Draft(SampleWorkspace, "ended", 1); err != nil {
		t.Fatal(err)
	}
	if err := f.s.rels.AddChunk(SampleWorkspace, "ended", 0, []relationships.Timeline{{Kind: relationships.Hierarchy, Member: "sample-acct-07",
		Entries: []relationships.Entry{{Target: "sample-unit-south-web", Interval: relationships.Between(start, stop)}}}}); err != nil {
		t.Fatal(err)
	}
	preview, err := f.s.rels.Seal(SampleWorkspace, "ended", 1)
	if err == nil {
		_, err = f.s.rels.Activate(SampleWorkspace, "ended", preview.Digest, 1)
	}
	if err != nil {
		t.Fatal(err, preview.Violations)
	}
	f.s.counter++
	row := func(query, member string) string {
		t.Helper()
		got := f.orgRead(root, query)
		if got.status != 200 {
			t.Fatalf("%s: %d %+v", query, got.status, got.body)
		}
		m := members(got)[member]
		if m == nil {
			return "missing"
		}
		return fmt.Sprintf("%v/%v", m["legal_entity"], m["attribution"])
	}
	for _, c := range []struct{ query, member, want string }{
		{"?on=2026-09-30", "sample-acct-02", "sample-le-north/attributed"},
		{"?on=2026-10-01", "sample-acct-02", "sample-le-north/attributed"},
		{"?on=2025-12-31", "sample-acct-02", "/gap"},
		{"?on=2025-12-31", "sample-unit-north-ops", "sample-le-north/gap"},
		{"?on=2026-11-16", "sample-unit-north-ops", "sample-le-north/attributed"},
		{"?on=2026-03-01", "sample-acct-07", "sample-le-south/attributed"},
		{"?on=2026-06-01", "sample-acct-07", "/gap"},
		{"?on=2025-12-31", "sample-acct-07", "/gap"},
		{"?on=2026-11-16&kind=payer", "sample-acct-04", "sample-le-south/attributed"},
		{"?on=2026-11-16&kind=allocation_pool&subject=account", "sample-acct-01", "sample-le-north/none"},
		{"?on=2026-11-16&kind=allocation_pool&subject=account", "sample-acct-03", "sample-le-north/attributed"},
		{"?on=2026-11-16&kind=payer&subject=account", "sample-acct-07", "/none"},
	} {
		if got := row(c.query, c.member); got != c.want {
			t.Errorf("%s %s: %s; want %s", c.query, c.member, got, c.want)
		}
	}
	if got := f.orgRead(root, "?on=2026-11-16"); !strings.Contains(fmt.Sprint(got.body["members"]), "attribution:attributed") {
		t.Errorf("rows %+v", got.body["members"])
	}
}

func TestDepthSettingReachesTheRelationshipLimits(t *testing.T) {
	f := setupWith(t, func(c *Config) {
		c.Org = OrgSettings{HierarchyDepth: 2, Given: map[string]bool{"org_hierarchy_depth": true}}
	})
	if f.s.relLimits.Depth != 2 {
		t.Fatalf("limits %+v", f.s.relLimits)
	}
	f.s.plans.impact = computedImpact
	root := f.as(AdminLogin)
	id := planID(t, f.proposeChange(root, "hierarchy", "sample-unit-north-ops", "set", "sample-unit-north-data", "2026-12-01"))
	if row := f.planRow(root, id); row["state"] != "rejected" || fmt.Sprint(row["violations"]) != "[map[kind:hierarchy member:sample-acct-01 rule:depth]]" {
		t.Errorf("account, unit, unit and legal entity under a depth of 2 %+v", row)
	}
	rows := map[string]settingRow{}
	for _, r := range f.s.orgSettingRows() {
		rows[r.Name] = r
	}
	want := map[string]settingRow{
		"org_hierarchy_depth":       {Name: "org_hierarchy_depth", Value: 2, Unit: "levels", Default: 32, Min: 2, Max: 32, Source: SourceStartFlag},
		"org_account_units_per_day": {Name: "org_account_units_per_day", Value: 1, Unit: "units", Default: 1, Min: 1, Max: 1, Source: SourceFixed},
		"org_missing_history_hold":  {Name: "org_missing_history_hold", Value: 1, Unit: "mode", Default: 1, Min: 1, Max: 1, Source: SourceFixed},
		"org_payer_chain_length":    {Name: "org_payer_chain_length", Value: 1, Unit: "steps", Default: 1, Min: 1, Max: 1, Source: SourceFixed},
	}
	for name, row := range want {
		if rows[name] != row {
			t.Errorf("%s: %+v", name, rows[name])
		}
	}
	if d := setup(t, SeedNone).s; d.relLimits.Depth != relationships.MaxDepth || d.cfg.Org.HierarchyDepth != relationships.MaxDepth {
		t.Errorf("default depth %d %d", d.relLimits.Depth, d.cfg.Org.HierarchyDepth)
	}
	for _, depth := range []int{1, relationships.MaxDepth + 1} {
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedSample, Org: OrgSettings{HierarchyDepth: depth}}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "org_hierarchy_depth") {
			t.Errorf("depth %d: %v", depth, err)
		}
	}
}

func TestActivationReportsBindingBrokenAfterSeal(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.plans.impact = computedImpact
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	id := planID(t, f.proposeChange(root, "hierarchy", "sample-acct-01", "set", "sample-unit-north-data", "2026-12-01"))
	if _, err := f.s.orgs.PutParty(organizations.Party{ID: "sample-acct-01", WorkspaceID: SampleWorkspace, Kind: organizations.LegalEntity, State: organizations.Active}, 0); err != nil {
		t.Fatal(err)
	}
	f.failed(t, "activate", f.run(second, "relationship.activate", id, nil), commands.PrerequisiteFailed)
	row := f.planRow(root, id)
	if row["state"] != "sealed" || fmt.Sprint(row["violations"]) != "[map[kind:hierarchy member:sample-acct-01 rule:binding] map[kind:payer member:sample-acct-01 rule:binding]]" {
		t.Errorf("row %+v", row)
	}
	if row["blocked"] != "violations" || row["can_activate"] != false {
		t.Errorf("a sealed plan with violations still offers activation %+v", row)
	}
	if other := f.planRow(second, id); other["blocked"] != "violations" || other["can_activate"] != false {
		t.Errorf("the other administrator is offered activation %+v", other)
	}
	if active := f.activeRelationships(t); active != 1 {
		t.Errorf("active %d", active)
	}
	later := planID(t, f.proposeChange(root, "payer", "sample-acct-04", "set", "sample-le-north", "2026-12-01"))
	if row := f.planRow(root, later); row["state"] != "rejected" || fmt.Sprint(row["violations"]) != "[map[kind:hierarchy member:sample-acct-01 rule:binding] map[kind:payer member:sample-acct-01 rule:binding]]" {
		t.Errorf("a later unrelated plan %+v", row)
	}
}

func TestSuspendedWorkspaceRefusesPlans(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.plans.impact = computedImpact
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	id := planID(t, f.proposeChange(root, "hierarchy", "sample-acct-01", "set", "sample-unit-north-data", "2026-12-01"))
	if _, err := f.s.orgs.PutWorkspace(organizations.Workspace{ID: SampleWorkspace, Profile: organizations.ProfileMSP, State: organizations.Suspended}, 1); err != nil {
		t.Fatal(err)
	}
	f.failed(t, "activate", f.run(second, "relationship.activate", id, nil), commands.PrerequisiteFailed)
	if row := f.planRow(root, id); row["state"] != "sealed" || fmt.Sprint(row["violations"]) != "[map[kind: member: rule:workspace]]" {
		t.Errorf("row %+v", row)
	}
	f.failed(t, "propose", f.proposeChange(root, "hierarchy", "sample-acct-01", "set", "sample-unit-north-ops", "2026-12-02"), commands.PrerequisiteFailed)
	if got := f.orgRead(root, "?on=2026-11-16"); got.status != 200 {
		t.Errorf("the read of a suspended workspace %d", got.status)
	}
}

func TestPartiesAddedWhileSealing(t *testing.T) {
	f := setup(t, SeedSample).ready()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			if _, err := f.s.orgs.PutParty(organizations.Party{ID: fmt.Sprintf("race-le-%03d", i), WorkspaceID: SampleWorkspace, Kind: organizations.LegalEntity, State: organizations.Active}, 0); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	for i := 0; i < 40; i++ {
		plan := fmt.Sprintf("race-%02d", i)
		timeline := relationships.Timeline{Kind: relationships.Payer, Member: fmt.Sprintf("race-acct-%02d", i),
			Entries: []relationships.Entry{{Target: "sample-le-south", Interval: relationships.From(sampleDay(2026, 12, 1))}}}
		active := f.activeRelationships(t)
		if err := f.s.rels.Draft(SampleWorkspace, plan, active); err != nil {
			t.Fatal(err)
		}
		if err := f.s.rels.AddChunk(SampleWorkspace, plan, 0, []relationships.Timeline{timeline}); err != nil {
			t.Fatal(err)
		}
		preview, err := f.s.rels.Seal(SampleWorkspace, plan, 1)
		if err != nil {
			t.Fatal(err, preview.Violations)
		}
		if _, err := f.s.rels.Activate(SampleWorkspace, plan, preview.Digest, active); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	if got, _, err := f.s.rels.TargetOn(SampleWorkspace, f.activeRelationships(t), relationships.Payer, "race-acct-39", sampleDay(2026, 12, 1)); err != nil || got != "sample-le-south" {
		t.Errorf("last plan %q %v", got, err)
	}
}
