package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func (f world) orgList(a actor, path, query string) reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/organizations/"+path+query, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func listedIDs(got reply, rows string) string {
	ids := []string{}
	for _, row := range got.body[rows].([]any) {
		ids = append(ids, row.(map[string]any)["id"].(string))
	}
	return strings.Join(ids, ",")
}

func customerParty(id, name string) map[string]string {
	return map[string]string{"id": id, "kind": "legal_entity", "name": name}
}

func customerProfile(id, issuer, buyer string) map[string]string {
	return map[string]string{"id": id, "name": "Profile " + id, "path": "external_invoice", "issuer": issuer, "buyer": buyer, "payer": buyer, "currency": "KRW"}
}

func attributeFields(member, target, from string) map[string]string {
	return map[string]string{"member": member, "target": target, "from": from}
}

func TestCreatePartiesAndProfilesFromTheConsole(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	got := f.run(root, "organization.party_create", orgTarget, customerParty("cust-a", "Customer A Ltd"))
	if got.status != 200 || got.body["business_state"] != "created" || got.body["fields"].(map[string]any)["id"] != "cust-a" {
		t.Fatalf("create %s", got.raw)
	}
	f.mustOK(t, "unit", f.run(root, "organization.party_create", orgTarget, map[string]string{"id": "cust-a-ops", "kind": "internal_unit", "parent": "cust-a", "name": "Operations"}))
	f.mustOK(t, "profile", f.run(root, "organization.billing_profile_create", orgTarget, customerProfile("bp-cust-a", "sample-le-north", "cust-a")))
	party, _, err := f.s.orgs.Party(SampleWorkspace, "cust-a-ops")
	if err != nil || party.ParentID != "cust-a" || party.Kind != organizations.InternalUnit || party.State != organizations.Active {
		t.Errorf("unit %+v %v", party, err)
	}
	profile, _, err := f.s.orgs.BillingProfile(SampleWorkspace, "bp-cust-a")
	if err != nil || profile.IssuerID != "sample-le-north" || profile.PayerID != "cust-a" || profile.Currency != "KRW" {
		t.Errorf("profile %+v %v", profile, err)
	}
	parties := f.orgList(root, "parties", "?limit=2")
	if parties.status != 200 || listedIDs(parties, "parties") != "cust-a,cust-a-ops" || parties.body["next"] != "cust-a-ops" {
		t.Fatalf("parties %s", parties.raw)
	}
	if row := parties.body["parties"].([]any)[0].(map[string]any); row["name"] != "Customer A Ltd" || row["kind"] != "legal_entity" || row["state"] != "active" {
		t.Errorf("row %+v", row)
	}
	rest := f.orgList(root, "parties", "?after=cust-a-ops&limit=100")
	if rest.status != 200 || strings.HasPrefix(listedIDs(rest, "parties"), "cust-a") || rest.body["next"] != "" {
		t.Errorf("second page %s", rest.raw)
	}
	profiles := f.orgList(root, "billing-profiles", "?after=bp-cust-a")
	if profiles.status != 200 || strings.Contains(listedIDs(profiles, "profiles"), "bp-cust-a") {
		t.Errorf("profiles after %s", profiles.raw)
	}
	first := f.orgList(root, "billing-profiles", "?limit=1")
	if row := first.body["profiles"].([]any)[0].(map[string]any); row["id"] != "bp-cust-a" || row["name"] != "Profile bp-cust-a" || row["payer"] != "cust-a" {
		t.Errorf("profile row %+v", row)
	}
	for _, q := range []string{"?limit=0", "?limit=101", "?limit=01", "?after=bad%20id", "?other=1"} {
		f.code(t, "paging "+q, f.orgList(root, "parties", q), 422, string(commands.InvalidRequest))
	}
	f.code(t, "no session", f.orgList(actor{}, "parties", ""), 401, string(commands.Unauthenticated))
	if name := members(f.orgRead(root, ""))["cust-a"]; name != nil {
		t.Errorf("a party without a relationship is a member %v", name)
	}
	if page := f.orgRead(root, ""); !strings.Contains(page.raw, `"name":"Customer A Ltd"`) {
		t.Errorf("the organization page does not carry the name")
	}
}

func TestOrganizationCommandRefusals(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	f.mustOK(t, "customer", f.run(root, "organization.party_create", orgTarget, customerParty("cust-b", "Customer B")))
	bad := func(name, command string, fields map[string]string, code commands.Code, want ...string) {
		t.Helper()
		f.failed(t, name, f.run(root, command, orgTarget, fields), code, want...)
	}
	const party, profile = "organization.party_create", "organization.billing_profile_create"
	bad("empty name", party, customerParty("p1", ""), commands.InvalidRequest, "name")
	bad("long name", party, customerParty("p1", strings.Repeat("n", orgNameBytes+1)), commands.InvalidRequest, "name")
	bad("control name", party, customerParty("p1", "a\tb"), commands.InvalidRequest, "name")
	bad("bad id", party, customerParty("p 1", "x"), commands.InvalidRequest, "id")
	bad("bad kind", party, map[string]string{"id": "p1", "kind": "customer", "name": "x"}, commands.InvalidRequest, "kind")
	bad("entity with parent", party, map[string]string{"id": "p1", "kind": "legal_entity", "parent": "cust-b", "name": "x"}, commands.InvalidRequest, "parent")
	bad("unit without parent", party, map[string]string{"id": "p1", "kind": "internal_unit", "name": "x"}, commands.InvalidRequest, "parent")
	bad("unit under a unit", party, map[string]string{"id": "p1", "kind": "internal_unit", "parent": "sample-unit-north-ops", "name": "x"}, commands.InvalidRequest, "parent")
	bad("party id reused", party, customerParty("cust-b", "again"), commands.InvalidStage)
	bad("seed party reused", party, customerParty("sample-le-north", "again"), commands.InvalidStage)
	bad("account id reused", party, customerParty("sample-acct-01", "again"), commands.InvalidStage)
	bad("view group id reused", party, customerParty("sample-view-south", "again"), commands.InvalidStage)
	bad("profile id reused", party, customerParty("sample-profile-north", "again"), commands.InvalidStage)
	bad("bad currency", profile, map[string]string{"id": "bp1", "name": "x", "path": "external_invoice", "issuer": "sample-le-north", "buyer": "cust-b", "payer": "cust-b", "currency": "krw"}, commands.InvalidRequest, "currency")
	bad("bad payer", profile, map[string]string{"id": "bp1", "name": "x", "path": "external_invoice", "issuer": "sample-le-north", "buyer": "cust-b", "payer": "a b", "currency": "KRW"}, commands.InvalidRequest, "payer")
	bad("payer is issuer", profile, map[string]string{"id": "bp1", "name": "x", "path": "external_invoice", "issuer": "cust-b", "buyer": "sample-le-north", "payer": "cust-b", "currency": "KRW"}, commands.InvalidRequest, "payer")
	bad("unknown buyer", profile, customerProfile("bp1", "sample-le-north", "nobody"), commands.InvalidRequest, "buyer", "payer")
	bad("intercompany", profile, map[string]string{"id": "bp1", "name": "x", "path": "internal_chargeback", "issuer": "sample-le-north", "buyer": "sample-le-south", "currency": "KRW"}, commands.InvalidRequest, "buyer")
	bad("unknown issuer", profile, customerProfile("bp1", "nobody", "cust-b"), commands.InvalidRequest, "issuer")
	bad("issuer is buyer", profile, map[string]string{"id": "bp1", "name": "x", "path": "external_invoice", "issuer": "cust-b", "buyer": "cust-b", "payer": "sample-le-north", "currency": "KRW"}, commands.InvalidRequest, "buyer")
	bad("unit buyer on an invoice", profile, map[string]string{"id": "bp1", "name": "x", "path": "external_invoice", "issuer": "sample-le-north", "buyer": "sample-unit-north-ops", "payer": "cust-b", "currency": "KRW"}, commands.InvalidRequest, "buyer")
	bad("recipient is issuer", profile, map[string]string{"id": "bp1", "name": "x", "path": "external_invoice", "issuer": "sample-le-north", "buyer": "cust-b", "payer": "cust-b", "recipient": "sample-le-north", "currency": "KRW"}, commands.InvalidRequest, "recipient")
	bad("chargeback with a payer", profile, map[string]string{"id": "bp1", "name": "x", "path": "internal_chargeback", "issuer": "sample-le-north", "buyer": "sample-unit-north-ops", "payer": "cust-b", "currency": "KRW"}, commands.InvalidRequest, "payer")
	bad("chargeback with a recipient", profile, map[string]string{"id": "bp1", "name": "x", "path": "internal_chargeback", "issuer": "sample-le-north", "buyer": "sample-unit-north-ops", "recipient": "cust-b", "currency": "KRW"}, commands.InvalidRequest, "recipient")
	f.mustOK(t, "chargeback inside one entity", f.run(root, profile, orgTarget, map[string]string{"id": "bp-charge", "name": "x", "path": "internal_chargeback", "issuer": "sample-le-north", "buyer": "sample-unit-north-ops", "currency": "KRW"}))
	bad("profile reuses a party id", profile, customerProfile("cust-b", "sample-le-north", "cust-b"), commands.InvalidStage)
	if parties, _ := f.s.orgs.Parties(SampleWorkspace); len(parties) != 7 {
		t.Errorf("a refusal wrote a party: %d", len(parties))
	}
	f.failed(t, "another target", f.run(root, party, "elsewhere", customerParty("p2", "x")), commands.PermissionDenied)
	if _, resolved := (orgCommand{s: f.s, kind: partyCreateKind}).Resolve("other-workspace", orgTarget); resolved != commands.NotFound {
		t.Error("another workspace resolves")
	}
	f.failed(t, "api client", f.runAs(t, "integration", party, customerParty("p3", "x")), commands.PermissionDenied)
	if got := f.runAs(t, ConsoleClient, party, customerParty("p4", "x")); got.status != 200 {
		t.Errorf("the console client with the same answer %s", got.raw)
	}
}

func (f world) runAs(t *testing.T, client, command string, fields map[string]string) reply {
	t.Helper()
	b := f.s.identity.Boundary()
	verifier := verifierOf(random(tokenBytes))
	f.must(b.OpenSession(LoginTriple(AdminLogin), verifier, time.Minute, time.Minute))
	answer, err := b.Access(verifier, f.s.Workspace())
	f.must(err)
	f.s.answer = gate.Answer(answer)
	defer func() { f.s.answer = gate.Answer{} }()
	outcome, err := (orgCommand{s: f.s, kind: strings.TrimPrefix(command, orgCommandPrefix)}).Apply(commands.Context{Workspace: SampleWorkspace, Client: client, User: SampleAdmin, Fields: fields})
	if err == nil {
		return reply{status: 200, body: map[string]any{"code": ""}, raw: fmt.Sprint(outcome)}
	}
	failure, _ := err.(*commands.Failure)
	return reply{status: 403, body: map[string]any{"code": string(failure.Code)}, raw: err.Error()}
}

func TestAnotherWorkspacesPartiesStaySeparate(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	if _, err := f.s.orgs.PutWorkspace(organizations.Workspace{ID: "other-workspace", Profile: organizations.ProfileGroup, State: organizations.Active}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.orgs.PutParty(organizations.Party{ID: "other-le", WorkspaceID: "other-workspace", Kind: organizations.LegalEntity, State: organizations.Active}, 0); err != nil {
		t.Fatal(err)
	}
	f.failed(t, "their entity as buyer", f.run(root, "organization.billing_profile_create", orgTarget, customerProfile("bp-x", "sample-le-north", "other-le")), commands.InvalidRequest, "buyer", "payer")
	f.failed(t, "their entity as parent", f.run(root, "organization.party_create", orgTarget, map[string]string{"id": "u-x", "kind": "internal_unit", "parent": "other-le", "name": "x"}), commands.InvalidRequest, "parent")
	f.failed(t, "their entity as payer", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-new", "other-le", "2026-12-01")), commands.InvalidRequest, "target")
	f.mustOK(t, "same id here", f.run(root, "organization.party_create", orgTarget, customerParty("other-le", "Ours")))
	if listed := f.orgList(root, "parties", ""); strings.Count(listed.raw, `"other-le"`) != 1 || !strings.Contains(listed.raw, `"Ours"`) {
		t.Errorf("listing %s", listed.raw)
	}
	if theirs, _, _ := f.s.orgs.Party("other-workspace", "other-le"); theirs.WorkspaceID != "other-workspace" {
		t.Errorf("their party changed %+v", theirs)
	}
	if f.s.orgLabel("other-workspace", "other-le") != "" {
		t.Error("our name reaches the other workspace")
	}
}

func TestAttributeAnAccountNeedsASecondPerson(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.mustOK(t, "customer", f.run(root, "organization.party_create", orgTarget, customerParty("cust-c", "Customer C")))
	f.failed(t, "known account", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("sample-acct-01", "cust-c", "2026-12-01")), commands.InvalidRequest, "member")
	f.failed(t, "party as account", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("cust-c", "sample-le-north", "2026-12-01")), commands.InvalidRequest, "member")
	f.failed(t, "unit target", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-new", "sample-unit-north-ops", "2026-12-01")), commands.InvalidRequest, "target")
	f.failed(t, "past start", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-new", "cust-c", "2020-01-01")), commands.InvalidRequest, "from")
	f.failed(t, "bad start", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-new", "cust-c", "soon")), commands.InvalidRequest, "from")
	f.failed(t, "unknown via propose", f.proposeChange(root, "payer", "acct-new", "set", "cust-c", "2026-12-01"), commands.InvalidRequest, "member")
	id := planID(t, f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-new", "cust-c", "2026-12-01")))
	row := f.planRow(root, id)
	if change := row["change"].(map[string]any); change["kind"] != "payer" || change["action"] != "set" || change["member"] != "acct-new" || change["target"] != "cust-c" {
		t.Fatalf("plan %+v", row)
	}
	f.s.plans.impact = computedImpact
	f.failed(t, "own activation", f.run(root, "relationship.activate", id, nil), commands.PrerequisiteFailed)
	act := f.run(second, "relationship.activate", id, nil)
	if act.status != 200 || act.body["business_state"] != "activated" {
		t.Fatalf("activate %s", act.raw)
	}
	if got := members(f.orgRead(root, "?kind=payer&on=2026-12-01"))["acct-new"]; got == nil || targetIDs(got) != "cust-c" {
		t.Errorf("payer %v", got)
	}
	found := f.do("GET", "/api/v1/organizations/targets?kind=payer&q=customer%20c", "", func(r *http.Request) {
		r.AddCookie(root.cookie)
		r.Header.Set(csrfHeader, root.csrf)
	})
	if found.status != 200 || !strings.Contains(found.raw, `"id":"cust-c"`) || !strings.Contains(found.raw, `"name":"Customer C"`) {
		t.Errorf("a target found by its console name %s", found.raw)
	}
	f.mustOK(t, "unit", f.run(root, "organization.party_create", orgTarget, map[string]string{"id": "cust-c-ops", "kind": "internal_unit", "parent": "cust-c", "name": "Zephyr Operations"}))
	placed := planID(t, f.proposeChange(root, "hierarchy", "cust-c-ops", "set", "cust-c", "2026-12-01"))
	f.mustOK(t, "place unit", f.run(second, "relationship.activate", placed, nil))
	if got := members(f.orgRead(root, "?on=2026-12-01&q=zephyr")); got["cust-c-ops"] == nil || len(got) != 1 {
		t.Errorf("a member found by its console name %v", got)
	}
	f.failed(t, "second attribution", f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-new", "sample-le-north", "2026-12-02")), commands.InvalidRequest, "member")
	f.mustOK(t, "later change via propose", f.proposeChange(root, "payer", "acct-new", "set", "sample-le-north", "2026-12-02"))
}

func TestOrganizationJournalReplaysAfterRestart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.mustOK(t, "customer", f.run(root, "organization.party_create", orgTarget, customerParty("cust-d", "Customer D")))
	f.mustOK(t, "unit", f.run(root, "organization.party_create", orgTarget, map[string]string{"id": "cust-d-ops", "kind": "internal_unit", "parent": "cust-d", "name": "D Ops"}))
	f.mustOK(t, "profile", f.run(root, "organization.billing_profile_create", orgTarget, customerProfile("bp-cust-d", "sample-le-north", "cust-d")))
	f.s.plans.impact = computedImpact
	id := planID(t, f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-d", "cust-d", "2026-12-01")))
	f.mustOK(t, "activate", f.run(second, "relationship.activate", id, nil))
	moved := planID(t, f.proposeChange(root, "hierarchy", "acct-d", "set", "cust-d-ops", "2026-12-01"))
	f.mustOK(t, "activate hierarchy", f.run(second, "relationship.activate", moved, nil))
	before, _ := f.s.rels.Active(SampleWorkspace)
	g := f.restart(nil)
	after, err := g.s.rels.Active(SampleWorkspace)
	if err != nil || after != before {
		t.Fatalf("active revision %d, want %d: %v", after, before, err)
	}
	root = g.as(AdminLogin)
	if listed := g.orgList(root, "parties", "?limit=2"); listed.body["parties"].([]any)[1].(map[string]any)["name"] != "D Ops" {
		t.Errorf("replayed parties %s", listed.raw)
	}
	if profile, _, err := g.s.orgs.BillingProfile(SampleWorkspace, "bp-cust-d"); err != nil || profile.BuyerID != "cust-d" {
		t.Errorf("replayed profile %+v %v", profile, err)
	}
	if got := members(g.orgRead(root, "?kind=payer&on=2026-12-01"))["acct-d"]; got == nil || targetIDs(got) != "cust-d" {
		t.Errorf("replayed payer %v", got)
	}
	if got := members(g.orgRead(root, "?on=2026-12-01"))["acct-d"]; got == nil || targetIDs(got) != "cust-d-ops" {
		t.Errorf("replayed hierarchy %v", got)
	}
	g.failed(t, "replayed id", g.run(root, "organization.party_create", orgTarget, customerParty("cust-d", "again")), commands.InvalidStage)
}

func TestABrokenOrganizationJournalStopsTheStart(t *testing.T) {
	who := func(e orgEntry) orgEntry {
		e.Workspace, e.Actor, e.Reason = SampleWorkspace, SampleAdmin, "sample reason"
		return e
	}
	line := []orgTimelineRecord{{Kind: "payer", Member: "acct-z", Entries: []orgSpanRecord{{Target: "sample-le-north", From: "20261201"}}}}
	party := &orgPartyRecord{ID: "fine", Kind: "legal_entity", Name: "x"}
	for name, entry := range map[string]orgEntry{
		"orphan unit":     who(orgEntry{Party: &orgPartyRecord{ID: "orphan", Kind: "internal_unit", Parent: "nobody", Name: "x"}}),
		"two changes":     who(orgEntry{Party: party, Profile: &orgProfileRecord{ID: "q"}}),
		"wrong digest":    who(orgEntry{Plan: &orgPlanRecord{Base: 1, Digest: "00", Timelines: line}}),
		"bad day":         who(orgEntry{Plan: &orgPlanRecord{Base: 1, Timelines: []orgTimelineRecord{{Kind: "payer", Member: "acct-z", Entries: []orgSpanRecord{{Target: "sample-le-north", From: "2026-12-01"}}}}}}),
		"seed party":      who(orgEntry{Party: &orgPartyRecord{ID: "sample-le-north", Kind: "legal_entity", Name: "x"}}),
		"empty":           who(orgEntry{}),
		"no actor":        {Workspace: SampleWorkspace, Reason: "r", Party: party},
		"no reason":       {Workspace: SampleWorkspace, Actor: SampleAdmin, Party: party},
		"other workspace": {Workspace: "other-workspace", Actor: SampleAdmin, Reason: "r", Party: party},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t, SeedSample).ready()
			f.s.Close()
			journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(f.s.cfg.Data, orgJournalDir), Name: orgJournalName, MaxBytes: orgJournalBytes})
			f.must(err)
			f.must(journal.Append(recordOp, entry))
			f.must(journal.Close())
			if _, err := f.restartWith(nil); !errors.Is(err, ErrConfig) {
				t.Errorf("the start answered %v", err)
			}
		})
	}
	for name, first := range map[string]func(*appendjournal.Journal) error{
		"unknown format": func(j *appendjournal.Journal) error {
			return j.Append(orgFormatKind, orgFormatRecord{Format: "organizations/2"})
		},
		"no format": func(j *appendjournal.Journal) error { return j.Append(recordOp, who(orgEntry{Party: party})) },
		"bare format": func(j *appendjournal.Journal) error {
			return j.Append(orgFormatKind, map[string]string{"format": orgFormat, "more": "x"})
		},
		"format as an op": func(j *appendjournal.Journal) error { return j.Append(recordOp, orgFormatRecord{Format: orgFormat}) },
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t, SeedSample).ready()
			f.s.Close()
			dir := filepath.Join(f.s.cfg.Data, orgJournalDir)
			f.must(os.RemoveAll(dir))
			journal, _, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: orgJournalName, MaxBytes: orgJournalBytes})
			f.must(err)
			f.must(first(journal))
			f.must(journal.Close())
			if _, err := f.restartWith(nil); !errors.Is(err, ErrConfig) {
				t.Errorf("the start answered %v", err)
			}
		})
	}
	f := setup(t, SeedSample).ready()
	f.s.Close()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(f.s.cfg.Data, orgJournalDir), Name: orgJournalName, MaxBytes: orgJournalBytes})
	f.must(err)
	if len(entries) != 1 || entries[0].Kind != orgFormatKind || string(entries[0].Body) != `{"format":"organizations/1"}` {
		t.Errorf("a new journal starts with %+v", entries)
	}
	f.must(journal.Append(recordOp, who(orgEntry{Party: party})))
	f.must(journal.Close())
	g := f.restart(nil)
	if _, _, err := g.s.orgs.Party(SampleWorkspace, "fine"); err != nil {
		t.Errorf("a valid record did not replay: %v", err)
	}
}

func TestAReplayedPlanMatchesItsDigest(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.s.plans.impact = computedImpact
	id := planID(t, f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-r", "sample-le-north", "2026-12-01")))
	f.mustOK(t, "activate", f.run(second, "relationship.activate", id, nil))
	f.s.Close()
	dir := filepath.Join(f.s.cfg.Data, orgJournalDir)
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: orgJournalName, MaxBytes: orgJournalBytes})
	f.must(err)
	if len(entries) != 2 || !strings.Contains(string(entries[1].Body), `"member":"acct-r"`) || !strings.Contains(string(entries[1].Body), `"actor":"`+SampleAdmin2+`"`) {
		t.Fatalf("journal %+v", entries)
	}
	f.must(journal.Close())
	g := f.restart(nil)
	if got := members(g.orgRead(g.as(AdminLogin), "?kind=payer&on=2026-12-01"))["acct-r"]; got == nil || targetIDs(got) != "sample-le-north" {
		t.Errorf("replayed %v", got)
	}
}

func TestAFailedAppendLeavesNothingLive(t *testing.T) {
	for name, write := range map[string]func(f world, root, second actor) reply{
		"party": func(f world, root, _ actor) reply {
			return f.run(root, "organization.party_create", orgTarget, customerParty("cust-f", "F"))
		},
		"profile": func(f world, root, _ actor) reply {
			return f.run(root, "organization.billing_profile_create", orgTarget, customerProfile("cust-f", "sample-le-north", "sample-le-south"))
		},
		"activation": func(f world, root, second actor) reply {
			id := planID(t, f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("cust-f", "sample-le-north", "2026-12-01")))
			f.s.fault = func(at string) bool { return at == "organizations-journal" }
			return f.run(second, "relationship.activate", id, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t, SeedSample).ready()
			root, second := f.as(AdminLogin), f.as(Admin2Login)
			f.s.plans.impact = computedImpact
			before, _ := f.s.rels.Active(SampleWorkspace)
			if name != "activation" {
				f.s.fault = func(at string) bool { return at == "organizations-journal" }
			}
			f.failed(t, "faulted append", write(f, root, second), commands.DependencyUnavailable)
			f.s.fault = nil
			live := func(g world) {
				t.Helper()
				_, _, partyErr := g.s.orgs.Party(SampleWorkspace, "cust-f")
				_, _, profileErr := g.s.orgs.BillingProfile(SampleWorkspace, "cust-f")
				active, _ := g.s.rels.Active(SampleWorkspace)
				if partyErr == nil || profileErr == nil || active != before || g.s.orgLabel(SampleWorkspace, "cust-f") != "" {
					t.Errorf("a write that was not journaled is live: %v %v %d", partyErr, profileErr, active)
				}
			}
			live(f)
			f.failed(t, "after failure", f.run(root, "organization.party_create", orgTarget, customerParty("cust-g", "G")), commands.DependencyUnavailable)
			g := f.restart(nil)
			live(g)
			g.mustOK(t, "writes after restart", g.run(g.as(AdminLogin), "organization.party_create", orgTarget, customerParty("cust-g", "G")))
		})
	}
}

func TestAFailedApplyAfterAppendStopsWritesAndTheJournalWins(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	f.s.fault = func(at string) bool { return at == "organizations-apply" }
	f.failed(t, "faulted apply", f.run(root, "organization.party_create", orgTarget, customerParty("cust-h", "H")), commands.DependencyUnavailable)
	f.s.fault = nil
	if _, _, err := f.s.orgs.Party(SampleWorkspace, "cust-h"); err == nil || !f.s.orgBook.failed {
		t.Errorf("party %v failed %v", err, f.s.orgBook.failed)
	}
	f.failed(t, "after failure", f.run(root, "organization.party_create", orgTarget, customerParty("cust-i", "I")), commands.DependencyUnavailable)
	g := f.restart(nil)
	if _, _, err := g.s.orgs.Party(SampleWorkspace, "cust-h"); err != nil || g.s.orgLabel(SampleWorkspace, "cust-h") != "H" {
		t.Errorf("the journaled party did not replay: %v", err)
	}
}

func TestAnOversizedEntryIsRefusedAndTheBookStaysUsable(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	f.s.plans.impact = computedImpact
	id := planID(t, f.run(root, "relationship.attribute_account", relationshipsTarget, attributeFields("acct-big", "sample-le-north", "2026-12-01")))
	before, _ := f.s.rels.Active(SampleWorkspace)
	bound := f.s.orgBook.bound
	f.s.orgBook.bound = 150
	f.failed(t, "oversized plan", f.run(second, "relationship.activate", id, nil), commands.PrerequisiteFailed)
	f.failed(t, "oversized party", f.run(root, "organization.party_create", orgTarget, customerParty("cust-big", strings.Repeat("n", 100))), commands.InvalidRequest)
	if active, _ := f.s.rels.Active(SampleWorkspace); active != before || f.s.orgBook.failed {
		t.Errorf("active %d failed %v", active, f.s.orgBook.failed)
	}
	if _, _, err := f.s.orgs.Party(SampleWorkspace, "cust-big"); err == nil {
		t.Error("an oversized party is live")
	}
	f.s.orgBook.bound = bound
	f.mustOK(t, "activate within the bound", f.run(second, "relationship.activate", id, nil))
	f.mustOK(t, "party within the bound", f.run(root, "organization.party_create", orgTarget, customerParty("cust-big", strings.Repeat("n", 100))))
}

func TestAConsoleNameReplacesTheSampleName(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.orgLabels[planKey(SampleWorkspace, "sample-le-north")] = "Renamed"
	if got := f.s.orgLabel(SampleWorkspace, "sample-le-north"); got != "Renamed" {
		t.Errorf("label %q", got)
	}
	if got := f.s.orgLabel(SampleWorkspace, "sample-le-south"); got == "" {
		t.Error("the sample name is gone")
	}
}

func TestReplayRefusesAnotherExistingWorkspace(t *testing.T) {
	f := setup(t, SeedSample).ready()
	if _, err := f.s.orgs.PutWorkspace(organizations.Workspace{ID: "other-workspace", Profile: organizations.ProfileGroup, State: organizations.Active}, 0); err != nil {
		t.Fatal(err)
	}
	entry := orgEntry{Workspace: "other-workspace", Actor: SampleAdmin, Reason: "r", Party: &orgPartyRecord{ID: "theirs", Kind: "legal_entity", Name: "x"}}
	if err := f.s.replayOrg(2, entry); err == nil {
		t.Error("a record of another workspace replayed")
	}
	if _, _, err := f.s.orgs.Party("other-workspace", "theirs"); err == nil {
		t.Error("another workspace received a party")
	}
	entry.Workspace = SampleWorkspace
	if err := f.s.replayOrg(2, entry); err != nil {
		t.Errorf("the boot workspace record %v", err)
	}
}
