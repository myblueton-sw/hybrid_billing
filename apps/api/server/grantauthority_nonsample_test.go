package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
)

var sampleOnlyAuthorities = []string{"pricing_authority", "financial_request_permission", "erp_final_request_permission", "document_authority", "result_authority",
	"issuance_protected_authority", "issuance_term_authority", "issuance_draft_authority"}

func TestGrantAuthoritiesOnANonSampleInstallation(t *testing.T) {
	n := nonSampleWorld(t)
	f := n.world
	for _, a := range []*serverGrantAuthority{f.s.pricingAuthority, f.s.financialPermission, f.s.financialRequestPermission, f.s.erpFinalPermission, f.s.erpFinalRequestPermission,
		f.s.documentAuthority, f.s.resultAuthority, f.s.termAuthority, f.s.protectedAuthority, f.s.draftAuthority} {
		if a != nil {
			t.Fatal("a sample-only authority exists on a non-sample installation")
		}
	}
	if f.s.inputAuthority == nil || f.s.pathAuthority == nil {
		t.Fatal("the input or path authority is missing")
	}
	for domain := grantAuthorityDomain(1); domain <= pathGrantAuthority; domain++ {
		_, err := newServerGrantAuthority(f.s, inputauthority.Limits{Lifetime: time.Hour, MaxGrantValidity: time.Hour, Capacity: 10}, domain)
		if (err == nil) != (domain == inputGrantAuthority || domain == pathGrantAuthority) {
			t.Errorf("domain %d on a non-sample installation: %v", domain, err)
		}
	}
	before, grants := f.s.counter, len(f.s.admin.Grants())
	for _, namespace := range sampleOnlyAuthorities {
		for _, verb := range []string{"propose_console", "propose_human", "approve", "reject", "withdraw"} {
			if strings.HasSuffix(namespace, "request_permission") && strings.HasPrefix(verb, "propose") {
				continue
			}
			fields := map[string]string{"digest": strings.Repeat("a", 64)}
			if strings.HasPrefix(verb, "propose") {
				fields = authorityTimes(f)
			}
			if verb == "propose_human" {
				fields["recipient"], fields["ceiling"] = n.bUser, "synthetic-ceiling"
			}
			n.code(t, namespace+"."+verb, n.cmd(n.a, namespace+"."+verb, "unseeded", fields), 501, string(commands.UnsupportedCapability))
		}
		body, _ := json.Marshal(map[string]any{"request_id": "ns-inspect", "target_id": "unseeded", "body": map[string]string{}})
		n.code(t, namespace+".inspect", f.call(namespace+".inspect", string(body), n.a.cookie, n.a.csrf), 501, string(commands.UnsupportedCapability))
	}
	if f.s.counter != before || len(f.s.admin.Grants()) != grants {
		t.Fatal("a sample-only authority changed state")
	}
	for _, namespace := range []string{"input_authority", "path_authority"} {
		capability := "confirm"
		if namespace == "path_authority" {
			capability = "publish-inputs"
		}
		fields := n.pathTimes(1)
		fields["capability"] = capability
		proposed := n.cmd(n.a, namespace+".propose_console", "one-governor", fields)
		if proposed.status != http.StatusOK {
			t.Fatalf("%s proposal %s", namespace, proposed.raw)
		}
		digest := map[string]string{"digest": field(proposed, "digest")}
		n.code(t, namespace+" self-approval", n.cmd(n.a, namespace+".approve", "one-governor", digest), 403, string(commands.PermissionDenied))
		n.code(t, namespace+" non-governor approval", n.cmd(n.b, namespace+".approve", "one-governor", digest), 403, string(commands.PermissionDenied))
		n.code(t, namespace+" non-governor proposal", n.cmd(n.b, namespace+".propose_console", "by-operator", fields), 403, string(commands.PermissionDenied))
	}
	if len(f.s.admin.Grants()) != grants {
		t.Fatal("one governor added a grant")
	}
	for _, g := range f.s.admin.Grants() {
		if g.Terms.Action == gate.ConfirmInput || strings.HasPrefix(g.ID, "demo-") {
			t.Fatalf("a confirmation or demo grant on a non-sample installation: %s", g.ID)
		}
	}
	n.governor(t)
	ceiling := n.ceiling(t, "input_authority", "confirm")
	n.code(t, "the recipient approving its own grant", func() reply {
		fields := n.pathTimes(1)
		fields["capability"], fields["recipient"], fields["ceiling"] = "confirm", n.gUser, ceiling
		proposed := n.cmd(n.a, "input_authority.propose_human", "to-second", fields)
		return n.cmd(n.g, "input_authority.approve", "to-second", map[string]string{"digest": field(proposed, "digest")})
	}(), 403, string(commands.PermissionDenied))
	granted := n.human(t, "input_authority", "confirm", ceiling, n.bUser)
	if g, ok := f.s.grantView(granted); !ok || g.SubjectID != n.bUser || g.Terms.Action != gate.ConfirmInput {
		t.Fatalf("the confirmation grant %+v", g)
	}
}
