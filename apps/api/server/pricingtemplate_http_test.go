package server

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func pricingDay(text string) time.Time {
	day, _ := time.Parse(time.DateOnly, text)
	return day.UTC()
}

func templateHTTPSpec() pricingpolicy.Spec {
	spec := policyHTTPSpec()
	spec.Scope = pricingpolicy.Scope{Workspace: SampleWorkspace}
	spec.From, spec.To = pricingDay("2026-10-01"), pricingDay("2027-10-01")
	spec.Policy.ID = "http-template"
	spec.Policy.Rules = []rating.Rule{{ID: "template-default", Level: rating.Default, Type: rating.PassThrough}}
	return spec
}

func composedHTTPSpec(from, to, version string) pricingpolicy.Spec {
	spec := policyHTTPSpec()
	spec.From, spec.To = pricingDay(from), pricingDay(to)
	spec.Policy.ID, spec.Policy.Version = "http-composed", version
	spec.Policy.Rules = []rating.Rule{{ID: "contract-pass", Level: rating.Contract, Type: rating.PassThrough}}
	return spec
}

func templateRead(f world, a actor, kind, id string, fields map[string]string) reply {
	if fields == nil {
		fields = map[string]string{}
	}
	body, _ := json.Marshal(map[string]any{"request_id": "template-read", "target_id": id, "body": fields})
	return f.call("pricing_template."+kind, string(body), a.cookie, a.csrf)
}

func templateMutate(f world, a actor, kind, id string, fields map[string]string) reply {
	return f.runWith(a, f.s.Revision(), "pricing_template."+kind, id, fields)
}

func proposeTemplate(f world, maker actor, id, spec string, extra map[string]string) reply {
	prepared := templateRead(f, maker, "prepare", id, map[string]string{"spec": spec})
	if prepared.status != 200 {
		return prepared
	}
	fields := map[string]string{"spec": spec, "preparation_digest": field(prepared, "preparation_digest")}
	for name, value := range extra {
		fields[name] = value
	}
	return templateMutate(f, maker, "propose", id, fields)
}

func proposeVersion(f world, maker actor, id, spec string, extra map[string]string) reply {
	prepared := policyRead(f, maker, "prepare", id, map[string]string{"spec": spec})
	if prepared.status != 200 {
		return prepared
	}
	fields := policyProposalFields(prepared, spec)
	for name, value := range extra {
		fields[name] = value
	}
	return policyMutate(f, maker, "propose", id, fields)
}

type pricingHistory struct {
	template, first, second, plain string
	digests                        map[string]string
}

func buildPricingHistory(t *testing.T, f world, maker, checker actor) pricingHistory {
	t.Helper()
	h := pricingHistory{template: "tmpl-a", first: "composed-a", second: "composed-b", plain: "plain-a", digests: map[string]string{}}
	proposed := proposeTemplate(f, maker, h.template, policySpecText(t, templateHTTPSpec()), nil)
	f.ok(t, "template proposed", proposed, pricingpolicy.Pending, "")
	h.digests[h.template] = field(proposed, "digest")
	f.code(t, "template self approval needs the right", templateMutate(f, maker, "approve", h.template, map[string]string{"digest": h.digests[h.template]}), 403, string(commands.PermissionDenied))
	f.ok(t, "template approved", templateMutate(f, checker, "approve", h.template, map[string]string{"digest": h.digests[h.template]}), pricingpolicy.Approved, "")
	first := proposeVersion(f, maker, h.first, policySpecText(t, composedHTTPSpec("2026-12-01", "2027-03-01", "1")),
		map[string]string{"template": h.template, "template_digest": h.digests[h.template], "from": "2026-12-01"})
	f.ok(t, "composed proposed", first, pricingpolicy.Pending, "")
	h.digests[h.first] = field(first, "digest")
	f.ok(t, "composed approved", policyMutate(f, checker, "approve", h.first, map[string]string{"digest": h.digests[h.first]}), pricingpolicy.Approved, "")
	second := proposeVersion(f, maker, h.second, policySpecText(t, composedHTTPSpec("2027-01-01", "2027-03-01", "2")),
		map[string]string{"template": h.template, "template_digest": h.digests[h.template], "supersedes": h.first, "supersedes_digest": h.digests[h.first]})
	f.ok(t, "successor proposed", second, pricingpolicy.Pending, "")
	h.digests[h.second] = field(second, "digest")
	f.ok(t, "successor approved", policyMutate(f, checker, "approve", h.second, map[string]string{"digest": h.digests[h.second]}), pricingpolicy.Approved, "")
	plain := proposeVersion(f, maker, h.plain, policySpecText(t, policyHTTPSpec()), nil)
	f.ok(t, "plain proposed", plain, pricingpolicy.Pending, "")
	h.digests[h.plain] = field(plain, "digest")
	f.ok(t, "plain approved", policyMutate(f, checker, "approve", h.plain, map[string]string{"digest": h.digests[h.plain]}), pricingpolicy.Approved, "")
	f.ok(t, "plain revoked", policyMutate(f, checker, "revoke", h.plain, map[string]string{"digest": h.digests[h.plain]}), pricingpolicy.Revoked, "")
	f.ok(t, "template revoked", templateMutate(f, checker, "revoke", h.template, map[string]string{"digest": h.digests[h.template]}), pricingpolicy.Revoked, "")
	return h
}

func (h pricingHistory) reads(t *testing.T, f world, reader actor) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, id := range []string{h.template, h.first, h.second, h.plain} {
		kind := "pricing_policy."
		got := policyRead(f, reader, "inspect", id, nil)
		if id == h.template {
			kind = "pricing_template."
			got = templateRead(f, reader, "inspect", id, nil)
		}
		if got.status != 200 {
			t.Fatal(kind+"inspect", id, got.raw)
		}
		fields, _ := json.Marshal(got.body["fields"])
		out[id] = string(fields)
	}
	return out
}

func TestPricingTemplateHTTPVersionsInspectAndRestart(t *testing.T) {
	f, maker, checker, _, _ := policyHTTPWorld(t)
	h := buildPricingHistory(t, f, maker, checker)
	first := policyRead(f, maker, "inspect", h.first, nil)
	for name, want := range map[string]string{"recorded_state": pricingpolicy.Superseded, "kind": pricingpolicy.KindPolicy, "family": h.first, "version": "1", "from": "2026-12-01", "to": "2027-01-01",
		"superseded_by": h.second, "superseded_by_version": "2", "template": h.template, "template_version": "1", "template_digest": h.digests[h.template], "current_target": "matched"} {
		if got := field(first, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	second := policyRead(f, maker, "inspect", h.second, nil)
	for name, want := range map[string]string{"recorded_state": pricingpolicy.Approved, "family": h.first, "version": "2", "from": "2027-01-01", "to": "2027-03-01", "supersedes": h.first, "supersedes_digest": h.digests[h.first]} {
		if got := field(second, name); got != want {
			t.Errorf("successor %s = %q, want %q", name, got, want)
		}
	}
	tmpl := templateRead(f, maker, "inspect", h.template, nil)
	if field(tmpl, "template") != h.template || field(tmpl, "recorded_state") != pricingpolicy.Revoked || field(tmpl, "kind") != pricingpolicy.KindTemplate || field(tmpl, "current_target") != "" || field(tmpl, "revocation_by") != SampleAdmin3 {
		t.Fatal("template inspection", tmpl.raw)
	}
	plain := policyRead(f, maker, "inspect", h.plain, nil)
	if field(plain, "kind") != "" || field(plain, "family") != "" {
		t.Fatal("a version 1 record reports version members", plain.raw)
	}
	want := h.reads(t, f, maker)
	g := f.restart(nil)
	provisionPricingCapability(t, g, "inspect", SampleAdmin3)
	provisionPricingCapability(t, g, "propose", SampleAdmin3)
	writer := g.as(Admin3Login)
	if got := h.reads(t, g, writer); !equalStrings(got, want) {
		t.Fatalf("restart changed the reads\n%v\nwant\n%v", got, want)
	}
	third := proposeVersion(g, writer, "composed-c", policySpecText(t, composedHTTPSpec("2027-02-01", "2027-03-01", "3")),
		map[string]string{"supersedes": h.second, "supersedes_digest": h.digests[h.second]})
	g.ok(t, "a write after the restart", third, pricingpolicy.Pending, "")
	g.code(t, "a revoked template refuses composition", proposeVersion(g, writer, "composed-d", policySpecText(t, composedHTTPSpec("2027-02-01", "2027-03-01", "4")),
		map[string]string{"template": h.template, "template_digest": h.digests[h.template], "from": "2027-02-01"}), 403, string(commands.PermissionDenied))
	g.s.Close()
	kinds := []string{}
	for _, entry := range pricingEntries(t, g.s.cfg.Data) {
		kind := entry.Kind
		if kind == recordPricingCommand {
			op, err := decodePricingCommand(entry)
			if err != nil {
				t.Fatal(err)
			}
			kind = op.Kind
		}
		kinds = append(kinds, kind)
	}
	if got := strings.Join(kinds, " "); got != "settings draft approve draft approve draft approve propose approve revoke revoke draft" {
		t.Fatalf("records: %s", got)
	}
}

func equalStrings(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func TestPricingTemplateHTTPRefusals(t *testing.T) {
	f, maker, checker, _, _ := policyHTTPWorld(t)
	provisionPricingCapability(t, f, "use", SampleMember)
	base := templateHTTPSpec()
	for name, change := range map[string]func(*pricingpolicy.Spec){
		"a fee on a basis": func(s *pricingpolicy.Spec) {
			s.Policy.Rules[0].Type, s.Policy.Rules[0].BasisClasses = rating.BasisFee, []rating.Class{rating.CSPUsage}
		},
		"a pool share class": func(s *pricingpolicy.Spec) { s.Policy.Eligible = append(s.Policy.Eligible, rating.PoolShare) },
		"a rule source":      func(s *pricingpolicy.Spec) { s.Policy.Rules[0].Source = "template" },
		"an inclusion": func(s *pricingpolicy.Spec) {
			s.Policy.Rules[0].Type, s.Policy.Rules[0].Amount = rating.Flat, "5"
			s.Policy.Rules[0].Includes = []rating.Inclusion{{Level: rating.Service, Key: "power"}}
		},
		"an alias":        func(s *pricingpolicy.Spec) { s.Policy.Aliases = []rating.Alias{{Alias: "gpt-latest", Key: "gpt-4o"}} },
		"a contract rule": func(s *pricingpolicy.Spec) { s.Policy.Rules[0].Level = rating.Contract },
		"a contract scope": func(s *pricingpolicy.Spec) {
			s.Scope = pricingpolicy.Scope{Workspace: SampleWorkspace, Customer: "sample-le-north", Entity: "sample-le-seller", Contract: "sample-contract-01", BillingProfile: "sample-profile-north"}
		},
		"a sellable list": func(s *pricingpolicy.Spec) { s.Policy.Sellable = []string{"succeeded"} },
	} {
		spec := base
		spec.Policy.Rules = append([]rating.Rule{}, base.Policy.Rules...)
		spec.Policy.Eligible = append([]rating.Class{}, base.Policy.Eligible...)
		change(&spec)
		f.code(t, name, templateRead(f, maker, "prepare", "refused-template", map[string]string{"spec": policySpecText(t, spec)}), 422, string(commands.InvalidRequest))
	}
	windowed := base
	windowed.Policy.Rules = []rating.Rule{{ID: "template-default", Level: rating.Default, Type: rating.PassThrough, From: "2026-12-01"}}
	if got := templateRead(f, maker, "prepare", "windowed-template", map[string]string{"spec": policySpecText(t, windowed)}); got.status != 200 {
		t.Fatalf("a rule window after step 8a: %s", got.raw)
	}
	spec := policySpecText(t, base)
	f.code(t, "the approver cannot propose", proposeTemplate(f, checker, "admin3-template", spec, nil), 403, string(commands.PermissionDenied))
	f.code(t, "a non-grantee cannot prepare", templateRead(f, f.as(AdminLogin), "prepare", "admin-template", map[string]string{"spec": spec}), 403, string(commands.PermissionDenied))
	prepared := templateRead(f, maker, "prepare", "stale-template", map[string]string{"spec": spec})
	f.code(t, "a stale preparation", templateMutate(f, maker, "propose", "stale-template", map[string]string{"spec": spec, "preparation_digest": strings.Repeat("0", 64)}), 409, string(commands.EvidenceStale))
	f.code(t, "half a lineage", templateMutate(f, maker, "propose", "stale-template", map[string]string{"spec": spec, "preparation_digest": field(prepared, "preparation_digest"), "supersedes": "x"}), 422, string(commands.InvalidRequest))
	h := buildPricingHistory(t, f, maker, checker)
	missing := templateRead(f, maker, "inspect", "ghost-template", nil)
	policyAsTemplate := templateRead(f, maker, "inspect", h.first, nil)
	if missing.status != 403 || missing.raw != policyAsTemplate.raw || missing.body["code"] != string(commands.PermissionDenied) {
		t.Fatalf("missing and other kinds differ\n%s\n%s", missing.raw, policyAsTemplate.raw)
	}
	templateAsPolicy := policyRead(f, maker, "inspect", h.template, nil)
	if templateAsPolicy.raw != policyRead(f, maker, "inspect", "ghost-policy", nil).raw {
		t.Fatal("a template is visible as a policy", templateAsPolicy.raw)
	}
	if _, found := (pricingPolicyCommand{s: f.s, kind: "inspect", template: true}).Resolve("other-workspace", h.template); found != commands.NotFound {
		t.Fatal("another workspace resolved")
	}
	f.code(t, "a policy cannot supersede a template", proposeVersion(f, maker, "composed-w", policySpecText(t, composedHTTPSpec("2027-02-01", "2027-03-01", "9")),
		map[string]string{"supersedes": h.template, "supersedes_digest": h.digests[h.template]}), 403, string(commands.PermissionDenied))
	f.code(t, "a template cannot supersede a policy", proposeTemplate(f, maker, "tmpl-w", spec, map[string]string{"supersedes": h.first, "supersedes_digest": h.digests[h.first]}), 403, string(commands.PermissionDenied))
	f.code(t, "a wrong from", proposeVersion(f, maker, "composed-x", policySpecText(t, composedHTTPSpec("2027-02-01", "2027-03-01", "9")), map[string]string{"from": "2027-02-02"}), 422, string(commands.InvalidRequest))
	f.code(t, "a version from today", proposeVersion(f, maker, "composed-y", policySpecText(t, composedHTTPSpec("2026-11-01", "2026-12-01", "9")), map[string]string{"from": "2026-11-01"}), 403, string(commands.PermissionDenied))
	f.code(t, "a version not on a period start", proposeVersion(f, maker, "composed-z", policySpecText(t, composedHTTPSpec("2027-02-02", "2027-03-01", "9")), map[string]string{"from": "2027-02-02"}), 422, string(commands.InvalidRequest))
	capture := map[string]string{"binding": "sample-charge-binding", "input_review": "review-x", "policy": h.second, "input_digest": strings.Repeat("0", 64), "scope_revision": "1", "policy_digest": h.digests[h.second]}
	f.code(t, "a versioned policy names no binding record", policyMutate(f, maker, "capture", "versioned-candidate", capture), 403, string(commands.PermissionDenied))
	host := f.s.pricing
	f.s.pricing = nil
	f.code(t, "no open journal", templateRead(f, maker, "inspect", h.template, nil), 503, string(commands.DependencyUnavailable))
	f.s.pricing = host
	for _, kind := range []string{"prepare", "propose", "approve", "revoke", "inspect"} {
		h := pricingPolicyCommand{s: f.s, kind: kind, template: true}
		client := commands.Context{Workspace: SampleWorkspace, User: SampleMember, Client: "api-client-1", Target: "tmpl-a", Fields: map[string]string{"spec": spec}}
		if err := inputAuthorityAs(f, maker, func() error { _, err := h.Apply(client); return err }); !refusedPermission(err) {
			t.Errorf("%s an API client with a human answer: %v", kind, err)
		}
		console := client
		console.Client = ConsoleClient
		f.s.domain.Lock()
		_, err := h.Apply(console)
		f.s.domain.Unlock()
		if !refusedPermission(err) {
			t.Errorf("%s an assistant or other non-human answer: %v", kind, err)
		}
	}
}

func TestPricingTemplateHTTPHoldAndConcurrentProposals(t *testing.T) {
	f, maker, checker, _, _ := policyHTTPWorld(t)
	spec := policySpecText(t, templateHTTPSpec())
	revision := f.s.Revision()
	prepared := templateRead(f, maker, "prepare", "race-template", map[string]string{"spec": spec})
	results := make([]reply, 8)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "race-template"
			if i%2 == 1 {
				id = "race-template-" + string(rune('a'+i))
			}
			fields := map[string]string{"spec": spec, "preparation_digest": field(prepared, "preparation_digest")}
			if id != "race-template" {
				p := templateRead(f, maker, "prepare", id, map[string]string{"spec": spec})
				fields["preparation_digest"] = field(p, "preparation_digest")
			}
			results[i] = f.runWith(maker, revision, "pricing_template.propose", id, fields)
		}(i)
	}
	wg.Wait()
	success := 0
	for _, result := range results {
		switch {
		case result.status == 200:
			success++
		case result.status == 409 && (result.body["code"] == string(commands.RevisionConflict) || result.body["code"] == string(commands.EvidenceStale)):
		default:
			t.Fatal(result.raw)
		}
	}
	records, err := f.s.chargeProducer.pricingPolicies.Records(SampleWorkspace)
	if err != nil || success < 1 || len(records) != success {
		t.Fatal("concurrent outcomes", success, len(records), err)
	}
	digest, id := records[0].Digest, records[0].Proposal.ID
	pending := proposeTemplate(f, maker, "held-approve", spec, nil)
	f.ok(t, "pending before the hold", pending, pricingpolicy.Pending, "")
	f.ok(t, "approved before the hold", templateMutate(f, checker, "approve", id, map[string]string{"digest": digest}), pricingpolicy.Approved, "")
	f.s.domain.Lock()
	f.s.enterHold("synthetic-test")
	f.s.domain.Unlock()
	f.code(t, "hold propose", proposeTemplate(f, maker, "held-template", spec, nil), 503, string(commands.DependencyUnavailable))
	f.code(t, "hold approve", templateMutate(f, checker, "approve", "held-approve", map[string]string{"digest": field(pending, "digest")}), 503, string(commands.DependencyUnavailable))
	if got := templateRead(f, maker, "inspect", id, nil); got.status != 200 {
		t.Fatal("held read", got.raw)
	}
	if got := templateRead(f, maker, "prepare", "held-template", map[string]string{"spec": spec}); got.status != 200 {
		t.Fatal("held preparation", got.raw)
	}
	f.ok(t, "held revoke", templateMutate(f, checker, "revoke", id, map[string]string{"digest": digest}), pricingpolicy.Revoked, "")
}

func refusedPermission(err error) bool {
	failure, ok := err.(*commands.Failure)
	return ok && failure.Code == commands.PermissionDenied
}
