package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func TestDemoAdministratorReadsPricingAndInputEvidence(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login} {
		a := f.as(login)
		for _, path := range []string{"/api/v1/pricing-templates", "/api/v1/pricing-policies", "/api/v1/charge-bindings", "/api/v1/input-reviews"} {
			got := f.do("GET", path, "", func(r *http.Request) {
				r.AddCookie(a.cookie)
				r.Header.Set(csrfHeader, a.csrf)
			})
			if got.status != http.StatusOK {
				t.Errorf("%s reading %s: %d %s", login, path, got.status, got.raw)
			}
		}
	}
}

func TestDemoAdministratorGrantsAreRecordedWithTwoPeople(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	checks := []struct {
		authority  *serverGrantAuthority
		capability string
	}{
		{f.s.inputAuthority, inputauthority.Inspect},
		{f.s.pricingAuthority, pricingauthority.Inspect},
		{f.s.pricingAuthority, pricingauthority.Propose},
		{f.s.pricingAuthority, pricingauthority.Use},
	}
	for _, c := range checks {
		id := "demo-" + c.capability + "-" + SampleAdmin
		record, err := c.authority.registry.Record(SampleWorkspace, id)
		if err != nil {
			t.Fatalf("%v %s: %v", c.authority.domain, id, err)
		}
		d := record.Decision
		if record.State != inputauthority.Applied || record.Proposal.Proposer != SampleAdmin2 || record.Proposal.Rationale != demoReason || record.Proposal.Spec.Recipient != SampleAdmin || d == nil || d.Actor != SampleAdmin3 || d.At.IsZero() || d.GrantID == "" {
			t.Fatalf("%v %s is not recorded as a two-person decision: %+v", c.authority.domain, id, record)
		}
		grant, ok := f.s.grantView(d.GrantID)
		if !ok || !grant.Active || grant.SubjectID != SampleAdmin {
			t.Fatalf("%v %s grant %s is not active for the administrator: %+v", c.authority.domain, id, d.GrantID, grant)
		}
	}
}

func TestDemoAdministratorSetsUpPricingAndCapturesWithFourEyes(t *testing.T) {
	december := strings.NewReplacer("2026-10-", "2026-12-", "2026-11-01", "2027-01-01").Replace(focusFixture(t)) + focusFineRow
	demoCharge(t, december, focusFineTotal, false)
}

func TestCommitmentUsageToApprovedPreview(t *testing.T) {
	header, _, _ := strings.Cut(focusFixture(t), "\n")
	row := func(sku, status, cost, quantity string) string {
		unit := "Hours"
		if quantity == "" {
			unit = ""
		}
		return strings.NewReplacer(",Hours,Hours", ","+unit+",Hours", "Compute,,synthetic-sku-fine", "Compute,"+status+","+sku, "0.000000000000000001", cost, ",1,1,", ","+quantity+",1,").Replace(focusFineRow)
	}
	csv := header + "\n" + row("sku-a", "Used", "60", "1") + row("sku-b", "Used", "25", "1") + row("sku-c", "Unused", "15", "")
	f := demoCharge(t, csv, "100", true)
	preview := previewBody(t, f.previewGet(f.as(AdminLogin), "admin-charge"))
	amounts := map[string]string{}
	for _, line := range preview.Lines {
		amounts[line.SKU] = line.Amount
	}
	if preview.Net != "93.5" || preview.Currency != "USD" || len(preview.Lines) != 2 || amounts["sku-a"] != "66" || amounts["sku-b"] != "27.5" {
		t.Fatalf("approved preview %s %v", preview.Net, amounts)
	}
}

func demoCharge(t *testing.T, december, total string, usedOnly bool) world {
	t.Helper()
	f := setupDemo(t, SeedSample, true).demoReady()
	admin, admin2, admin3 := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	contract, err := f.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2)
	f.must(err)
	in := intakeWorld{world: f, a: admin, b: admin2, m: admin3, provider: contract.ProviderRef, target: f.s.chargeProducer.target.ID}
	in.focusAdopted(t)
	values := in.params("2026-12", 1, "USD="+total)
	values.Set("scope", focusScope)
	values.Set("source_version", focusExport)
	values.Set("mapping_target", f.s.chargeProducer.focus.target.ID)
	values.Set("cost_field", "BilledCost")
	values.Set("currency_field", "BillingCurrency")
	in.expect(t, "upload", in.send(admin, "/api/v1/intake/uploads", values, december), http.StatusOK, "")
	in.expect(t, "publication", in.run(admin2, ik(intakePublishKind), intakeTarget, map[string]string{"provider": in.provider, "scope": focusScope, "period": "2026-12", "expected": "0"}), http.StatusOK, "")
	run := in.focusRunFields("admin-dec")
	run["period"], run["expected"] = "2026-12", "USD="+total
	if ran := in.run(admin, nz(normalizationRunKind), normalizeTarget, run); fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("the run is not counted: %s", ran.raw)
	}
	prepared := in.run(admin, "input.prepare", "admin-review", prepareFields("admin-dec", "billed_cost", total))
	in.ok(t, "prepared", prepared, inputreview.Awaiting, "")
	confirm := map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"}
	in.ok(t, "confirmed", f.runWith(admin2, f.s.Revision(), "input.confirm_publish", "admin-review", confirm), inputreview.Eligible, "")
	f.mustOK(t, "customer", f.run(admin, "organization.party_create", orgTarget, customerParty("admin-customer", "Admin Customer")))
	plan := planID(t, f.run(admin, "relationship.attribute_account", relationshipsTarget, attributeFields("admin-account", "admin-customer", "2026-12-01")))
	f.s.plans.impact = computedImpact
	f.mustOK(t, "activation", f.run(admin2, "relationship.activate", plan, nil))

	mapping := focusMapping(t, f)
	spec := focusPolicy()
	if usedOnly {
		mapping.Outcome = "commitment_discount_status"
		spec.Policy.Sellable = []string{"Used"}
		spec.Policy.Rules = []rating.Rule{{ID: "markup", Level: rating.Default, Type: rating.Markup, Rate: "0.1"}}
	}
	proposed := proposeBinding(f, admin, "admin-bm", bindingText(t, mapping), nil)
	f.ok(t, "binding proposed by the administrator", proposed, pricingpolicy.Pending, "")
	bindingDigest := map[string]string{"digest": field(proposed, "digest")}
	f.code(t, "the administrator without pricing approval approving its binding", bindingMutate(f, admin, "approve", "admin-bm", bindingDigest), http.StatusForbidden, string(commands.PermissionDenied))
	f.ok(t, "binding approved by a second person", bindingMutate(f, admin3, "approve", "admin-bm", bindingDigest), pricingpolicy.Approved, "")
	spec.Policy.ID = "admin-bp"
	policy := proposeVersion(f, admin, "admin-bp", policySpecText(t, spec), map[string]string{"from": spec.From.Format(time.DateOnly)})
	f.ok(t, "policy proposed by the administrator", policy, pricingpolicy.Pending, "")
	policyDigest := map[string]string{"digest": field(policy, "digest")}
	f.code(t, "the administrator without pricing approval approving its policy", policyMutate(f, admin, "approve", "admin-bp", policyDigest), http.StatusForbidden, string(commands.PermissionDenied))
	f.ok(t, "policy approved by a second person", policyMutate(f, admin3, "approve", "admin-bp", policyDigest), pricingpolicy.Approved, "")
	f.ok(t, "linked by the administrator", linkRecord(f, admin, "admin-bm", "admin-dec", "2026-12-01"), "linked", "")

	w := billingWorld{world: f, maker: admin, checker: admin3}
	got := w.capture("admin-c", "admin-bm", "admin-bp", field(policy, "digest"), billingInput{review: "admin-review", digest: fieldOf(prepared, "digest"), revision: "1"})
	f.ok(t, "captured by the administrator", got, "captured", "")
	if usedOnly && field(got, "not_sold_cost") != "USD:15" {
		t.Fatalf("unused cost %s", got.raw)
	}
	request := f.runWith(admin3, f.s.Revision(), "financial_charge.request", "admin-charge", map[string]string{"candidate": "admin-c", "digest": field(got, "digest")})
	f.ok(t, "requested", request, approvals.StatePending, "")
	decision := map[string]string{"digest": field(request, "digest")}
	f.code(t, "the capturing administrator approving its own charge", f.run(admin, "financial_charge.approve", "admin-charge", decision), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "the requester approving", f.run(admin3, "financial_charge.approve", "admin-charge", decision), http.StatusForbidden, string(commands.PermissionDenied))
	f.ok(t, "the second approver approving the administrator's charge", f.run(admin2, "financial_charge.approve", "admin-charge", decision), approvals.StateApproved, "")
	return f
}

func TestAdministratorWithoutDemoGrantsCannotListIssuanceDrafts(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.code(t, "list without a draft grant", documentRead(f, f.as(AdminLogin), "issuance_draft.list", SampleWorkspace, map[string]string{}), 403, string(commands.PermissionDenied))
}

func TestDemoAdministratorReadsIssuanceDraftsButCannotSubmitOrApprove(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login} {
		a := f.as(login)
		listed := documentRead(f, a, "issuance_draft.list", SampleWorkspace, map[string]string{})
		if listed.status != 200 || field(listed, "count") != "0" || field(listed, "mode") != "synthetic" {
			t.Errorf("%s listing drafts: %d %s", login, listed.status, listed.raw)
		}
		inspected := documentRead(f, a, "issuance_draft.inspect", "admin-unknown-draft", map[string]string{})
		f.code(t, login+" inspecting a draft that is not in the workspace", inspected, 409, string(commands.EvidenceStale))
		submit := map[string]string{"configuration": "admin-configuration", "configuration_digest": strings.Repeat("0", 64), "final_request": "admin-final", "final_digest": strings.Repeat("0", 64), "language": "en"}
		f.code(t, login+" submitting", draftRun(f, a, "issuance_draft.submit", "admin-draft", submit), 403, string(commands.PermissionDenied))
		f.code(t, login+" approving", draftRun(f, a, "issuance_draft.approve", "admin-review", map[string]string{"digest": strings.Repeat("0", 64)}), 403, string(commands.PermissionDenied))
	}
}

func TestDemoIssuanceDraftReadGrantsAreRecordedWithTwoPeople(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	for _, c := range demoCapabilities {
		if c.domain != "issuance_draft_authority" {
			continue
		}
		if c.capability != draftauthority.Inspect {
			t.Fatalf("a demo draft grant other than inspection: %+v", c)
		}
		id := "demo-" + c.capability + "-" + c.recipient
		record, err := f.s.draftAuthority.registry.Record(SampleWorkspace, id)
		f.must(err)
		d := record.Decision
		if record.State != inputauthority.Applied || record.Proposal.Proposer == c.recipient || record.Proposal.Rationale != demoReason || record.Proposal.Spec.Recipient != c.recipient || d == nil || d.Actor == record.Proposal.Proposer || d.Actor == c.recipient || d.At.IsZero() || d.GrantID == "" {
			t.Fatalf("%s is not recorded as a two-person decision: %+v", id, record)
		}
		grant, ok := f.s.grantView(d.GrantID)
		if !ok || !grant.Active || grant.SubjectID != c.recipient {
			t.Fatalf("%s grant %s is not active: %+v", id, d.GrantID, grant)
		}
	}
	history := issuanceAuthorityRead(f, f.as(Admin3Login), "issuance_draft_authority", "demo-inspect-"+SampleAdmin)
	if history.status != 200 || field(history, "state") != inputauthority.Applied || field(history, "recipient") != SampleAdmin {
		t.Fatalf("the administrator's draft grant is not readable: %s", history.raw)
	}
}
