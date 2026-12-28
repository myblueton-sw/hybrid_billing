package server

import (
	"bytes"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/financialrequestauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func setupDemo(t *testing.T, seed string, demo bool) world {
	t.Helper()
	return setupDemoWithReplay(t, seed, demo, "")
}

func setupDemoWithReplay(t *testing.T, seed string, demo bool, replay string) world {
	t.Helper()
	return setupDemoMode(t, seed, demo, replay, false)
}

func setupDemoMode(t *testing.T, seed string, demo bool, replay string, issuance bool) world {
	t.Helper()
	now := start
	mu := &sync.Mutex{}
	s, err := New(Config{DemoIssuance: issuance, ReplayPath: replay, ServiceCatalog: testServiceCatalog(), Data: t.TempDir() + "/data", Seed: seed, DemoGrants: demo, Fields: map[string]gate.FieldClass{"state": gate.General}, Passwords: fastPasswords(), Clock: func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bind(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8820}); err != nil {
		t.Fatal(err)
	}
	s.manual = true
	value := 0
	return world{t: t, s: s, now: &now, mu: mu, value: &value}
}

func (f world) demoReady() world {
	f.t.Helper()
	if err := f.s.Start(); err != nil {
		f.t.Fatal(err)
	}
	if f.s.counter <= 25 {
		f.t.Fatalf("demo seed steps %d", f.s.counter)
	}
	f.s.counter = 2
	f.h = f.s.Handler()
	return f
}

type demoRight struct {
	name    string
	request gate.Request
}

func demoRights() []demoRight {
	ws := gate.Resource{WorkspaceID: SampleWorkspace}
	return []demoRight{
		{"confirm input", gate.Request{Action: gate.ConfirmInput, Kind: inputauthority.ResourceKind, Resource: ws}},
		{"inspect input", gate.Request{Action: gate.ViewCost, Kind: inputauthority.ResourceKind, Fields: []string{inputauthority.EvidenceField}, Resource: ws}},
		{"inspect pricing", gate.Request{Action: gate.ViewCost, Kind: pricingauthority.ResourceKind, Fields: []string{pricingauthority.EvidenceField}, Resource: ws}},
		{"propose pricing", gate.Request{Action: gate.ProposePricingPolicy, Kind: pricingauthority.ResourceKind, Resource: ws}},
		{"use pricing", gate.Request{Action: gate.UsePricingPolicy, Kind: pricingauthority.ResourceKind, Resource: ws}},
		{"approve pricing", gate.Request{Action: gate.ApprovePricingPolicy, Kind: pricingauthority.ResourceKind, Resource: ws}},
		{"request charge approval", gate.Request{Action: gate.RequestApproval, Kind: financialrequestauthority.ResourceKind, Resource: ws}},
		{"approve charge", gate.Request{Action: gate.Approve, Kind: financialrequestauthority.ResourceKind, Resource: ws}},
	}
}

func demoHeld(t *testing.T, f world, login string) []string {
	t.Helper()
	held := []string{}
	f.must(inputAuthorityAs(f, f.as(login), func() error {
		for _, r := range demoRights() {
			allowed := f.s.gate.Decide(f.s.answer, ConsoleClient, r.request).Allowed
			if r.request.Action == gate.Approve {
				allowed = f.s.gate.CheckApproval(f.s.answer, SampleAdmin2, r.request).Allowed
			}
			if allowed {
				held = append(held, r.name)
			}
		}
		return nil
	}))
	return held
}

var demoExpected = map[string][]string{
	AdminLogin:  {"inspect input", "inspect pricing", "propose pricing", "use pricing", "approve charge"},
	Admin2Login: {"confirm input", "inspect input", "inspect pricing", "propose pricing", "use pricing"},
	Admin3Login: {"inspect input", "inspect pricing", "approve pricing", "request charge approval"},
	MemberLogin: {},
}

func TestDemoUsersHoldExactlyTheirPathRights(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	f.setPassword(MemberLogin, pw)
	for login, want := range demoExpected {
		if held := demoHeld(t, f, login); !slices.Equal(held, want) {
			t.Errorf("%s holds %v, want %v", login, held, want)
		}
	}
	installation := map[string][]gate.Action{
		AdminLogin:  {gate.AdministerInstallation, gate.ImportSources, gate.DeclareMappings, gate.AdoptMappings, gate.RunNormalization, gate.RunReconciliation},
		Admin2Login: {gate.AdministerInstallation, gate.PublishInputs, gate.AdoptMappings},
	}
	for login, actions := range installation {
		f.must(inputAuthorityAs(f, f.as(login), func() error {
			for _, action := range append(actions, gate.FXRights()...) {
				if !f.s.gate.Decide(f.s.answer, ConsoleClient, gate.Request{Action: action, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: SampleWorkspace}}).Allowed {
					t.Errorf("%s lacks %s", login, action)
				}
			}
			return nil
		}))
	}
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login} {
		f.must(inputAuthorityAs(f, f.as(login), func() error {
			for _, right := range []gate.Request{{Action: gate.View, Kind: approvalKind, Fields: []string{approvalField}}, {Action: gate.ViewCost, Kind: candidateKind, Fields: []string{candidateField}}} {
				right.Resource = gate.Resource{WorkspaceID: SampleWorkspace}
				if !f.s.gate.Decide(f.s.answer, ConsoleClient, right).Allowed {
					t.Errorf("%s cannot read the preview: %s", login, right.Action)
				}
			}
			return nil
		}))
	}
	admins, err := f.s.approvals.Admins(SampleWorkspace)
	f.must(err)
	if !slices.Equal(admins, []string{SampleAdmin, SampleAdmin2, SampleAdmin3}) {
		t.Errorf("approval administrators %v", admins)
	}
}

func TestARestartWithDemoGrantsProvisionsTheSameRightsAgain(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	f.advance(demoGrantValidity + time.Hour)
	var logged bytes.Buffer
	g := f.restart(func(c *Config) { c.Log = slog.New(slog.NewTextHandler(&logged, nil)) })
	if line := logged.String(); strings.Count(line, `msg="demo grants active for sample users" hours=24`) != 1 || strings.Contains(line, "@") {
		t.Errorf("the start log %q", line)
	}
	g.setPassword(MemberLogin, pw)
	for login, want := range demoExpected {
		if held := demoHeld(t, g, login); !slices.Equal(held, want) {
			t.Errorf("after a restart %s holds %v, want %v", login, held, want)
		}
	}
	admins, err := g.s.approvals.Admins(SampleWorkspace)
	g.must(err)
	if !slices.Equal(admins, []string{SampleAdmin, SampleAdmin2, SampleAdmin3}) {
		t.Errorf("approval administrators after a restart %v", admins)
	}
}

func TestASampleStartWithoutDemoGrantsHoldsNoneOfThem(t *testing.T) {
	f := setupDemo(t, SeedSample, false).ready()
	f.setPassword(MemberLogin, pw)
	for login := range demoExpected {
		if held := demoHeld(t, f, login); len(held) != 0 {
			t.Errorf("%s holds %v without demo grants", login, held)
		}
	}
	admins, err := f.s.approvals.Admins(SampleWorkspace)
	f.must(err)
	if !slices.Equal(admins, []string{SampleAdmin, SampleAdmin2}) {
		t.Errorf("approval administrators %v", admins)
	}
}

func TestANonSampleStartProvisionsNoDemoGrants(t *testing.T) {
	if _, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: t.TempDir() + "/data", Seed: SeedNone, DemoGrants: true}); !errors.Is(err, ErrConfig) {
		t.Fatalf("demo grants on a start without the sample seed: %v", err)
	}
	f := setupDemo(t, SeedNone, false).ready()
	before := slices.Clone(f.s.admin.Grants())
	f.s.cfg.DemoGrants = true
	f.must(f.s.Change("demo", func() (bool, error) { return false, f.s.seedDemoGrants(f.s.clock()) }))
	if len(f.s.admin.Grants()) != len(before) {
		t.Fatalf("a start without the sample seed provisioned demo grants: %d then %d", len(before), len(f.s.admin.Grants()))
	}
}

func TestDemoUsersWalkTheFocusPathWithFourEyes(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	admin, admin2, admin3 := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	contract, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	in := intakeWorld{world: f, a: admin, b: admin2, m: admin3, provider: contract.ProviderRef, target: f.s.chargeProducer.target.ID}
	in.focusAdopted(t)
	december := strings.NewReplacer("2026-10-", "2026-12-", "2026-11-01", "2027-01-01").Replace(focusFixture(t)) + focusFineRow
	values := in.params("2026-12", 1, "USD="+focusFineTotal)
	values.Set("scope", focusScope)
	values.Set("source_version", focusExport)
	values.Set("mapping_target", f.s.chargeProducer.focus.target.ID)
	values.Set("cost_field", "BilledCost")
	values.Set("currency_field", "BillingCurrency")
	in.expect(t, "1 upload", in.send(admin, "/api/v1/intake/uploads", values, december), http.StatusOK, "")
	in.expect(t, "1 publication", in.run(admin2, ik(intakePublishKind), intakeTarget, map[string]string{"provider": in.provider, "scope": focusScope, "period": "2026-12", "expected": "0"}), http.StatusOK, "")
	run := in.focusRunFields("focus-dec")
	run["period"], run["expected"] = "2026-12", "USD="+focusFineTotal
	if ran := in.run(admin, nz(normalizationRunKind), normalizeTarget, run); fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("2 the run is not counted: %s", ran.raw)
	}
	prepared := in.run(admin, "input.prepare", "focus-review", prepareFields("focus-dec", "billed_cost", focusFineTotal))
	in.ok(t, "3 prepared", prepared, inputreview.Awaiting, "")
	confirm := map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"}
	f.code(t, "3 the preparer confirming", f.runWith(admin, f.s.Revision(), "input.confirm_publish", "focus-review", confirm), http.StatusForbidden, string(commands.PermissionDenied))
	in.ok(t, "3 confirmed", f.runWith(admin2, f.s.Revision(), "input.confirm_publish", "focus-review", confirm), inputreview.Eligible, "")
	f.mustOK(t, "4 customer", f.run(admin, "organization.party_create", orgTarget, customerParty("demo-customer", "Demo Customer")))
	plan := planID(t, f.run(admin, "relationship.attribute_account", relationshipsTarget, attributeFields("demo-account", "demo-customer", "2026-12-01")))
	f.s.plans.impact = computedImpact
	f.failed(t, "4 own activation", f.run(admin, "relationship.activate", plan, nil), commands.PrerequisiteFailed)
	f.mustOK(t, "4 activation", f.run(admin2, "relationship.activate", plan, nil))
	proposed := proposeBinding(f, admin2, "focus-bm", bindingText(t, focusMapping(t, f)), nil)
	f.ok(t, "5 binding proposed", proposed, pricingpolicy.Pending, "")
	bindingDigest := map[string]string{"digest": field(proposed, "digest")}
	f.code(t, "5 the proposer approving the binding", bindingMutate(f, admin2, "approve", "focus-bm", bindingDigest), http.StatusForbidden, string(commands.PermissionDenied))
	f.ok(t, "5 binding approved", bindingMutate(f, admin3, "approve", "focus-bm", bindingDigest), pricingpolicy.Approved, "")
	spec := focusPolicy()
	spec.Policy.ID = "focus-bp"
	policy := proposeVersion(f, admin2, "focus-bp", policySpecText(t, spec), map[string]string{"from": spec.From.Format(time.DateOnly)})
	f.ok(t, "5 policy proposed", policy, pricingpolicy.Pending, "")
	policyDigest := map[string]string{"digest": field(policy, "digest")}
	f.code(t, "5 the proposer approving the policy", policyMutate(f, admin2, "approve", "focus-bp", policyDigest), http.StatusForbidden, string(commands.PermissionDenied))
	f.ok(t, "5 policy approved", policyMutate(f, admin3, "approve", "focus-bp", policyDigest), pricingpolicy.Approved, "")
	f.ok(t, "5 linked", linkRecord(f, admin2, "focus-bm", "focus-dec", "2026-12-01"), "linked", "")
	w := billingWorld{world: f, maker: admin2, checker: admin3}
	got := w.capture("focus-c", "focus-bm", "focus-bp", field(policy, "digest"), billingInput{review: "focus-review", digest: fieldOf(prepared, "digest"), revision: "1"})
	f.ok(t, "6 captured", got, "captured", "")
	request := f.runWith(admin3, f.s.Revision(), "financial_charge.request", "focus-charge", map[string]string{"candidate": "focus-c", "digest": field(got, "digest")})
	f.ok(t, "7 requested", request, approvals.StatePending, "")
	for _, a := range []actor{admin, admin2, admin3} {
		preview := f.do("GET", "/api/v1/financial-charges/focus-charge/preview", "", func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(csrfHeader, a.csrf)
		})
		if preview.status == http.StatusForbidden || preview.status == http.StatusUnauthorized {
			t.Fatalf("8 the preview reader is not admitted: %s", preview.raw)
		}
	}
	decision := map[string]string{"digest": field(request, "digest")}
	f.code(t, "7 the author approving", f.run(admin2, "financial_charge.approve", "focus-charge", decision), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "7 the requester approving", f.run(admin3, "financial_charge.approve", "focus-charge", decision), http.StatusForbidden, string(commands.PermissionDenied))
	if approved := f.run(admin, "financial_charge.approve", "focus-charge", decision); approved.status == http.StatusForbidden || approved.status == http.StatusUnauthorized {
		t.Fatalf("7 the approver is not admitted: %s", approved.raw)
	}
}

func TestDemoProvisioningKeepsFourEyes(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	times := map[string]string{"not_before": f.s.clock().Format(time.RFC3339Nano), "not_after": f.s.clock().Add(time.Hour).Format(time.RFC3339Nano)}
	f.must(f.s.Change("again", func() (bool, error) {
		ceiling := map[string]string{"capability": inputauthority.Confirm, "not_before": times["not_before"], "not_after": times["not_after"]}
		if _, err := f.s.demoTwoPerson(AdminLogin, AdminLogin, "input_authority", "approve", "demo-self", ceiling); !errors.Is(err, errDemoGrant) {
			t.Errorf("a ceiling approved by its proposer: %v", err)
		}
		decision := map[string]string{"recipient": SampleAdmin3, "not_before": times["not_before"], "not_after": times["not_after"]}
		if _, err := f.s.demoTwoPerson(Admin2Login, Admin2Login, "financial_permission", "approve", "demo-self-decision", decision); !errors.Is(err, errDemoGrant) {
			t.Errorf("a decision permission approved by its proposer: %v", err)
		}
		return false, nil
	}))
}

func TestReplaySetupInspection(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	defer f.s.Close()
	drafts := issuanceGrantCount(f, draftGrantAuthority)
	if err := f.s.seedReplayERPGrants(*f.now, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	f.must(f.s.currentOwnedFinancialAuthorityCoverage(SampleWorkspace, SampleAdmin, erpFinalPolicyStage, "USD", "1133.85"))
	if f.s.currentOwnedFinancialAuthorityCoverage(SampleWorkspace, SampleAdmin, erpFinalPolicyStage, "USD", "1200.01") == nil {
		t.Fatal("the replay final ceiling was exceeded")
	}
	if issuanceGrantCount(f, protectedGrantAuthority) != 10 || issuanceGrantCount(f, termGrantAuthority) != 12 || issuanceGrantCount(f, draftGrantAuthority) != drafts+4 {
		t.Fatal("unexpected issuance grant scope")
	}

	for _, c := range []struct {
		domain            grantAuthorityDomain
		capability, login string
	}{
		{protectedGrantAuthority, "register_channel", Admin3Login},
		{protectedGrantAuthority, "admit_channel", AdminLogin},
		{protectedGrantAuthority, "request_change", ""},
		{protectedGrantAuthority, "verify_change", ""},
		{protectedGrantAuthority, "approve_change", ""},
		{termGrantAuthority, "record", Admin2Login}, {termGrantAuthority, "approve", AdminLogin}, {termGrantAuthority, "bind", Admin2Login}, {termGrantAuthority, "approve_binding", AdminLogin}, {draftGrantAuthority, "submit", Admin2Login}, {draftGrantAuthority, "approve", AdminLogin},
	} {
		terms, err := c.domain.terms(SampleWorkspace, c.capability)
		f.must(err)
		request := gate.Request{Action: terms.Action, Kind: terms.Kind, Fields: terms.Fields, Resource: gate.Resource{WorkspaceID: SampleWorkspace}}
		for _, login := range []string{AdminLogin, Admin2Login, Admin3Login} {
			f.must(inputAuthorityAs(f, f.as(login), func() error {
				if f.s.gate.Decide(f.s.answer, ConsoleClient, request).Allowed != (login == c.login) {
					t.Fatal(c.capability, login)
				}
				return nil
			}))
		}
	}
}

func TestPinnedIssuanceRoles(t *testing.T) {
	path := os.Getenv("HB_FOCUS_REPLAY_TEST")
	if path == "" {
		t.Skip("requires local pinned FOCUS summary")
	}
	f := setupDemoWithReplay(t, SeedSample, true, path).demoReady()
	defer f.s.Close()
	if len(f.s.demo) != 6 {
		t.Fatal("missing separate replay actors")
	}
	period := demoload.FirstMonthAfter(*f.now)
	month, err := gate.NewMonth(period.Year(), int(period.Month()))
	f.must(err)
	req := gate.Request{Action: gate.Issue, Kind: draftauthority.ResourceKind, Resource: gate.Resource{WorkspaceID: SampleWorkspace, CustomerID: "demo-retail", LegalEntityID: "sample-le-seller", ContractID: "demo-contract-retail", Month: month, HasMonth: true}}
	for _, login := range []string{AdminLogin, Admin2Login, replayReviewLogin} {
		f.must(inputAuthorityAs(f, f.as(login), func() error {
			if f.s.gate.Decide(f.s.answer, ConsoleClient, req).Allowed != (login == AdminLogin) {
				t.Fatal("issuer scope", login)
			}
			for _, edit := range []func(*gate.Resource){func(r *gate.Resource) { r.ContractID = "demo-contract-media" }, func(r *gate.Resource) { r.CustomerID = "other" }, func(r *gate.Resource) { r.LegalEntityID = "other" }, func(r *gate.Resource) { r.Month++ }} {
				other := req
				edit(&other.Resource)
				if f.s.gate.Decide(f.s.answer, ConsoleClient, other).Allowed {
					t.Fatal("issued outside Retail scope")
				}
			}
			return nil
		}))
	}
	f.advance(25 * time.Hour)
	for _, stage := range []financialPolicyStage{chargePolicyStage, erpFinalPolicyStage} {
		f.must(f.s.currentOwnedFinancialAuthorityCoverage(SampleWorkspace, SampleAdmin, stage, "USD", "80000"))
		if f.s.currentOwnedFinancialAuthorityCoverage(SampleWorkspace, SampleAdmin, stage, "USD", "80000.01") == nil || f.s.currentOwnedFinancialAuthorityCoverage(SampleWorkspace, SampleAdmin2, stage, "USD", "80000") == nil {
			t.Fatal("unbounded replay authority")
		}
	}
	for _, c := range []struct {
		domain            grantAuthorityDomain
		capability, login string
	}{
		{protectedGrantAuthority, "request_change", replayRequestLogin},
		{protectedGrantAuthority, "verify_change", replayVerifyLogin},
		{protectedGrantAuthority, "approve_change", Admin2Login},
		{protectedGrantAuthority, "register_channel", Admin3Login},
		{protectedGrantAuthority, "admit_channel", AdminLogin},
		{draftGrantAuthority, "approve", AdminLogin},
		{draftGrantAuthority, "submit", Admin2Login},
	} {
		terms, err := c.domain.terms(SampleWorkspace, c.capability)
		f.must(err)
		req := gate.Request{Action: terms.Action, Kind: terms.Kind, Fields: terms.Fields, Resource: gate.Resource{WorkspaceID: SampleWorkspace}}
		for _, a := range f.s.demo {
			f.must(inputAuthorityAs(f, f.as(a.Login), func() error {
				allowed := a.Login == c.login || c.domain == draftGrantAuthority && c.capability == "approve" && a.Login == replayReviewLogin
				if f.s.gate.Decide(f.s.answer, ConsoleClient, req).Allowed != allowed {
					t.Fatal(c.capability, a.Login)
				}
				return nil
			}))
		}
	}
}

func TestDemoIssuanceIsolation(t *testing.T) {
	for _, change := range []func(*Config){
		func(c *Config) { c.Seed = SeedNone },
		func(c *Config) { c.DemoGrants = false },
		func(c *Config) { c.PortalPublication = "@sample" },
		func(c *Config) { c.ReplayPath = "replay" },
		func(c *Config) { c.AWSCostAccount = "123456789012" },
		func(c *Config) { c.Readers = map[string]string{"external": "active"} },
	} {
		c := Config{Data: t.TempDir(), Seed: SeedSample, DemoGrants: true, DemoIssuance: true}
		change(&c)
		if _, err := New(c); !errors.Is(err, ErrConfig) {
			t.Fatalf("incompatible sample configuration: %v", err)
		}
	}
}

func TestDemoIssuanceExactGrants(t *testing.T) {
	f := setupDemoMode(t, SeedSample, true, "", true).demoReady()
	f.must(f.s.demoLoad.setupERP(*f.now))
	period := demoload.FirstMonthAfter(*f.now)
	month, err := gate.NewMonth(period.Year(), int(period.Month()))
	f.must(err)
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login, replayReviewLogin} {
		f.must(inputAuthorityAs(f, f.as(login), func() error {
			for _, party := range replayRecipients {
				req := gate.Request{Action: gate.Issue, Kind: draftauthority.ResourceKind, Resource: gate.Resource{WorkspaceID: SampleWorkspace, CustomerID: party.customer, LegalEntityID: "sample-le-seller", ContractID: party.contract, Month: month, HasMonth: true}}
				check := func(r gate.Request, want bool) {
					if f.s.gate.Decide(f.s.answer, ConsoleClient, r).Allowed != want {
						t.Fatal("unexpected issue right", login, r.Resource)
					}
				}
				check(req, login == AdminLogin)
				wrong := req
				wrong.Resource.Month++
				check(wrong, login == AdminLogin && party.customer == "demo-fintech" && party.contract == "demo-contract-fintech")
				wrong.Resource.Month++
				check(wrong, false)
				wrong = req
				wrong.Resource.ContractID = "different-contract"
				check(wrong, false)
				wrong = req
				wrong.Resource.CustomerID = "other-customer"
				check(wrong, false)
				wrong = req
				wrong.Resource.LegalEntityID = "other-seller"
				check(wrong, false)
			}
			return nil
		}))
	}
}
