package server

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

func (f world) setProfileState(id string, state organizations.State) {
	f.t.Helper()
	p, version, err := f.s.orgs.BillingProfile(SampleWorkspace, id)
	f.must(err)
	p.State = state
	_, err = f.s.orgs.PutBillingProfile(p, version)
	f.must(err)
}

func (f world) addProfile(p organizations.BillingProfile) {
	f.t.Helper()
	p.WorkspaceID, p.State, p.Currency = SampleWorkspace, organizations.Active, "USD"
	_, err := f.s.orgs.PutBillingProfile(p, 0)
	f.must(err)
}

func (f world) useProfile(contract, profile string) {
	f.s.contracts.byKey[planKey(SampleWorkspace, contract)].profile = profile
}

func bindingOfDetail(detail reply) string {
	b := detail.body["binding"].(map[string]any)
	return b["state"].(string) + " " + b["rule"].(string)
}

func TestEachBindingRuleBrokenAloneRefusesAsStated(t *testing.T) {
	cases := []struct {
		rule, contract string
		breakIt        func(f world)
	}{
		{bindingProfile, "sample-contract-01", func(f world) { f.setProfileState("sample-profile-north", organizations.Suspended) }},
		{bindingRevision, "sample-contract-01", func(f world) {
			registry, err := restoredRegistry(f.s.lifecycleLimits, f.s.clock)
			f.must(err)
			f.s.lifecycles = registry
			start := contracts.Event{ID: "ev-s", Kind: contracts.Start, From: contractDay(2026, 1, 1), Revision: 7}
			f.must(testContractWrite(f.s, func() error {
				return errOf(registry.Amend(SampleWorkspace, "sample-contract-01", 0, "cw-s", nil, []contracts.Event{start}, "", defaultContractPolicy()))
			}))
		}},
		{bindingInvoiceParties, "sample-contract-01", func(f world) { f.useProfile("sample-contract-01", "sample-profile-south") }},
		{bindingInvoiceParties, "sample-contract-02", func(f world) {
			f.addProfile(organizations.BillingProfile{ID: "profile-other-issuer", IssuerID: "sample-le-south", BuyerID: "sample-le-north", PayerID: "sample-le-north",
				Path: organizations.ExternalInvoice})
			f.useProfile("sample-contract-02", "profile-other-issuer")
		}},
		{bindingChargebackParties, "sample-contract-05", func(f world) {
			f.addProfile(organizations.BillingProfile{ID: "profile-south-cb", IssuerID: "sample-le-south", BuyerID: "sample-unit-south-web", Path: organizations.InternalChargeback})
			f.useProfile("sample-contract-05", "profile-south-cb")
		}},
		{bindingWorkspace, "sample-contract-01", func(f world) {
			space, version, err := f.s.orgs.Workspace(SampleWorkspace)
			f.must(err)
			space.State = organizations.Suspended
			_, err = f.s.orgs.PutWorkspace(space, version)
			f.must(err)
		}},
	}
	for _, c := range cases {
		t.Run(c.rule+" "+c.contract, func(t *testing.T) {
			f := setup(t, SeedSample).ready()
			root := f.as(AdminLogin)
			if got := bindingOfDetail(f.contract(root, c.contract, "")); got != "bound " {
				t.Fatalf("before %s", got)
			}
			c.breakIt(f)
			detail := f.contract(root, c.contract, "")
			if got := bindingOfDetail(detail); got != "broken "+c.rule {
				t.Fatalf("binding %s", got)
			}
			suspend, resume := actionOf(detail, "contract.suspend"), actionOf(detail, "contract.resume")
			earliest := actionOf(detail, "contract.end")["earliest"].(string)
			if suspend["blocked"] == "binding_broken" || resume["blocked"] != "binding_broken" && resume["blocked"] != "not_suspended" {
				t.Errorf("suspend hint %+v, resume hint %+v", suspend, resume)
			}
			if a := actionOf(detail, "contract.renew"); a["blocked"] != "binding_broken" {
				t.Errorf("renew hint %+v", a)
			}
			if a := actionOf(detail, "contract.end"); a["allowed"] != true {
				t.Errorf("end hint %+v", a)
			}
			seq, _ := f.s.lifecycles.Sequence(SampleWorkspace, c.contract)
			f.code(t, "renew", f.run(root, "contract.renew", c.contract, map[string]string{"from": earliest}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
			resumeCode := string(commands.PrerequisiteFailed)
			if resume["blocked"] == "not_suspended" {
				resumeCode = string(commands.InvalidStage)
			}
			f.code(t, "resume", f.run(root, "contract.resume", c.contract, map[string]string{"from": earliest}), http.StatusUnprocessableEntity, resumeCode)
			if after, _ := f.s.lifecycles.Sequence(SampleWorkspace, c.contract); after != seq {
				t.Fatalf("a refused command was written: %d -> %d", seq, after)
			}
			end := ok(t, "an end with a broken binding", f.run(root, "contract.end", c.contract, map[string]string{"from": earliest}))["event"].(string)
			for _, e := range f.contract(root, c.contract, "").body["events"].([]any) {
				if row := e.(map[string]any); row["id"] == end && row["withdraw_blocked"] != "binding_broken" {
					t.Errorf("withdraw hint %+v", row)
				}
			}
			f.code(t, "withdraw the end", f.run(root, "contract.withdraw", c.contract, map[string]string{"event": end, "cancel": "contract_continues"}),
				http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
		})
	}
}

func TestSettlementRefusesABrokenBinding(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	id := "sample-contract-03"
	ok(t, "held", f.run(root, "contract.evidence", id, map[string]string{"kind": "secured", "reference": f.held("final-03"), "covered_until": "2026-10-01", "resolves": "cw-03-gap"}))
	f.advance(14 * 24 * time.Hour)
	root = f.as(AdminLogin)
	f.setProfileState("sample-profile-south", organizations.Suspended)
	if a := actionOf(f.contract(root, id, ""), "contract.settle"); a["blocked"] != "binding_broken" {
		t.Errorf("settle hint %+v", a)
	}
	f.code(t, "settle with a broken binding", f.run(root, "contract.settle", id, map[string]string{"as_of": "2026-11-30"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "evidence is not a lifecycle write", f.run(root, "contract.evidence", id, map[string]string{"kind": "missing", "reason": "not_attempted", "follow_up": "f"}))
	ok(t, "reopen is not refused", f.run(root, "contract.reopen", "sample-contract-04", map[string]string{"reason": "late_credit"}))
	f.setProfileState("sample-profile-south", organizations.Active)
	if got := bindingOfDetail(f.contract(root, id, "")); got != "bound " {
		t.Errorf("restored %s", got)
	}
}

func TestEverySeededContractIsBound(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	for _, c := range sampleContracts() {
		if got := bindingOfDetail(f.contract(root, c.id, "")); got != "bound " {
			t.Errorf("%s: %s", c.id, got)
		}
	}
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone})
	if err != nil {
		t.Fatal(err)
	}
	if err := run(s.orgWorkspace, s.seedOrganizations); err != nil {
		t.Fatal(err)
	}
	s.lifecycles, _ = restoredRegistry(ContractLimits(), s.clock)
	p, version, _ := s.orgs.BillingProfile(s.Workspace(), "sample-profile-north-cb")
	p.State = organizations.Suspended
	if _, err := s.orgs.PutBillingProfile(p, version); err != nil {
		t.Fatal(err)
	}
	if err := s.seedContracts(); err == nil || err.Error() != "the sample contract sample-contract-05 is not bound: profile" {
		t.Errorf("an unbound sample contract was seeded: %v", err)
	}
}

type fakeBinding struct {
	space     organizations.Workspace
	profiles  map[string]organizations.BillingProfile
	revisions map[uint64]organizations.ContractRevision
	parties   map[string]organizations.Party
}

func (b fakeBinding) Workspace(id string) (organizations.Workspace, uint64, error) {
	if id != b.space.ID {
		return organizations.Workspace{}, 0, organizations.ErrNotFound
	}
	return b.space, 1, nil
}

func (b fakeBinding) BillingProfile(_, id string) (organizations.BillingProfile, uint64, error) {
	p, found := b.profiles[id]
	if !found {
		return p, 0, organizations.ErrNotFound
	}
	return p, 1, nil
}

func (b fakeBinding) ContractRevision(_, _ string, revision uint64) (organizations.ContractRevision, error) {
	r, found := b.revisions[revision]
	if !found {
		return r, organizations.ErrNotFound
	}
	return r, nil
}

func (b fakeBinding) Party(_, id string) (organizations.Party, uint64, error) {
	p, found := b.parties[id]
	if !found {
		return p, 0, organizations.ErrNotFound
	}
	return p, 1, nil
}

func (b fakeBinding) LegalEntityOf(_, id string) (string, error) {
	p, found := b.parties[id]
	switch {
	case !found:
		return "", errors.New("unknown party")
	case p.Kind == organizations.InternalUnit:
		return p.ParentID, nil
	}
	return p.ID, nil
}

func TestBindingRulesOnEveryCondition(t *testing.T) {
	ws := "ws-1"
	base := func() fakeBinding {
		return fakeBinding{
			space: organizations.Workspace{ID: ws, State: organizations.Active},
			profiles: map[string]organizations.BillingProfile{
				"inv": {ID: "inv", WorkspaceID: ws, IssuerID: "le-seller", BuyerID: "le-cust", Path: organizations.ExternalInvoice, State: organizations.Active},
				"cb":  {ID: "cb", WorkspaceID: ws, IssuerID: "le-cust", BuyerID: "unit-cust", Path: organizations.InternalChargeback, State: organizations.Active},
			},
			revisions: map[uint64]organizations.ContractRevision{
				1: {ContractID: "c-1", Revision: 1, WorkspaceID: ws, CustomerID: "le-cust", SellerID: "le-seller"},
				2: {ContractID: "c-1", Revision: 2, WorkspaceID: ws, CustomerID: "le-cust"},
			},
			parties: map[string]organizations.Party{
				"le-cust":    {ID: "le-cust", WorkspaceID: ws, Kind: organizations.LegalEntity},
				"le-other":   {ID: "le-other", WorkspaceID: ws, Kind: organizations.LegalEntity},
				"unit-cust":  {ID: "unit-cust", WorkspaceID: ws, Kind: organizations.InternalUnit, ParentID: "le-cust"},
				"unit-other": {ID: "unit-other", WorkspaceID: ws, Kind: organizations.InternalUnit, ParentID: "le-other"},
			},
		}
	}
	events := []contracts.Event{{Kind: contracts.Start, Revision: 1}, {Kind: contracts.Suspend}, {Kind: contracts.Change, Revision: 2}}
	cases := []struct {
		name, profile, want string
		events              []contracts.Event
		change              func(*fakeBinding)
	}{
		{"invoice bound", "inv", "", events, nil},
		{"chargeback bound", "cb", "", events, nil},
		{"no events", "inv", "", nil, nil},
		{"missing profile", "none", bindingProfile, events, nil},
		{"suspended profile", "inv", bindingProfile, events, func(b *fakeBinding) { p := b.profiles["inv"]; p.State = organizations.Suspended; b.profiles["inv"] = p }},
		{"profile of another workspace", "inv", bindingProfile, events, func(b *fakeBinding) { p := b.profiles["inv"]; p.WorkspaceID = "ws-2"; b.profiles["inv"] = p }},
		{"unknown path", "inv", bindingProfile, events, func(b *fakeBinding) { p := b.profiles["inv"]; p.Path = "other"; b.profiles["inv"] = p }},
		{"missing revision", "inv", bindingRevision, []contracts.Event{{Kind: contracts.Start, Revision: 3}}, nil},
		{"revision of another workspace", "inv", bindingRevision, events, func(b *fakeBinding) { r := b.revisions[2]; r.WorkspaceID = "ws-2"; b.revisions[2] = r }},
		{"revision of another contract", "inv", bindingRevision, events, func(b *fakeBinding) { r := b.revisions[2]; r.ContractID = "c-2"; b.revisions[2] = r }},
		{"a broken revision before a party mismatch", "inv", bindingRevision, events, func(b *fakeBinding) {
			delete(b.revisions, 2)
			r := b.revisions[1]
			r.CustomerID = "le-other"
			b.revisions[1] = r
		}},
		{"invoice buyer", "inv", bindingInvoiceParties, events, func(b *fakeBinding) { r := b.revisions[2]; r.CustomerID = "le-other"; b.revisions[2] = r }},
		{"invoice issuer", "inv", bindingInvoiceParties, events, func(b *fakeBinding) { r := b.revisions[1]; r.SellerID = "le-other"; b.revisions[1] = r }},
		{"chargeback issuer", "cb", bindingChargebackParties, events, func(b *fakeBinding) { p := b.profiles["cb"]; p.IssuerID = "le-other"; b.profiles["cb"] = p }},
		{"chargeback buyer is a legal entity", "cb", bindingChargebackParties, events, func(b *fakeBinding) { p := b.profiles["cb"]; p.BuyerID = "le-cust"; b.profiles["cb"] = p }},
		{"chargeback buyer of another legal entity", "cb", bindingChargebackParties, events, func(b *fakeBinding) { p := b.profiles["cb"]; p.BuyerID = "unit-other"; b.profiles["cb"] = p }},
		{"chargeback buyer unknown", "cb", bindingChargebackParties, events, func(b *fakeBinding) { p := b.profiles["cb"]; p.BuyerID = "unit-none"; b.profiles["cb"] = p }},
		{"chargeback buyer of another workspace", "cb", bindingChargebackParties, events, func(b *fakeBinding) {
			u := b.parties["unit-cust"]
			u.WorkspaceID = "ws-2"
			b.parties["unit-cust"] = u
		}},
		{"suspended workspace", "inv", bindingWorkspace, events, func(b *fakeBinding) { b.space.State = organizations.Suspended }},
		{"missing workspace", "inv", bindingWorkspace, events, func(b *fakeBinding) { b.space.ID = "ws-2" }},
	}
	for _, c := range cases {
		b := base()
		if c.change != nil {
			c.change(&b)
		}
		if got := bindingRule(b, ws, "c-1", c.profile, c.events); got != c.want {
			t.Errorf("%s: %q want %q", c.name, got, c.want)
		}
	}
}
