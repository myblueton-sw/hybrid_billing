package server

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/egress"
	"github.com/myblueton-sw/hybrid_billing/modules/webhooks"
)

const (
	destinationPropose = integrationCommand + destProposeKind
	destinationApprove = integrationCommand + destApproveKind
	erpDestination     = destinationTarget + "sample-erp-webhook"
)

func TestEgressSeedFeedsDestinations(t *testing.T) {
	f := setup(t, SeedSample).ready()
	d := integrationDestinations{s: f.s}
	for id, want := range map[string]string{"sample-erp-webhook": "active", "sample-legacy-webhook": "inactive", "sample-payments-webhook": "active", "unknown": "inactive"} {
		if got, err := d.State(SampleWorkspace, id); err != nil || got != want {
			t.Errorf("%s: %s %v", id, got, err)
		}
	}
	v, err := f.s.egress.Destination(SampleWorkspace, "sample-erp-webhook")
	if err != nil || v.Proposer != SampleAdmin || v.Approver != SampleAdmin2 || v.Destination.Host != "sample-erp.invalid" || len(v.Destination.PrivateAllowlist) != 0 {
		t.Errorf("seeded %+v %v", v, err)
	}
	if _, err := f.s.egress.Propose(SampleWorkspace, egress.Destination{ID: "fresh-hook", URL: "https://fresh.example.com/in"}, egress.Actor{ID: SampleAdmin, Kind: egress.KindHuman}); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.State(SampleWorkspace, "fresh-hook"); got != webhooks.DestinationInactive {
		t.Errorf("an unapproved destination is %s", got)
	}
	if _, err := f.s.egress.Revoke(SampleWorkspace, "fresh-hook", egress.Actor{ID: SampleAdmin, Kind: egress.KindHuman}); err != nil {
		t.Fatal(err)
	}
	if got, _ := d.State(SampleWorkspace, "fresh-hook"); got != webhooks.DestinationRevoked {
		t.Errorf("a revoked destination is %s", got)
	}
}

func TestEgressCommandsDualControl(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	fields := func(id, url, allow string) map[string]string {
		return map[string]string{"destination": id, "url": url, "allowlist": allow}
	}
	for name, c := range map[string]struct {
		fields map[string]string
		field  string
	}{
		"http":       {fields("new-hook", "http://hooks.example.com/in", ""), "url"},
		"user info":  {fields("new-hook", "https://user:pw@hooks.example.com/in", ""), "url"},
		"public":     {fields("new-hook", "https://hooks.example.com/in", "8.8.8.0/24"), "allowlist"},
		"mapped":     {fields("new-hook", "https://hooks.example.com/in", "::ffff:10.0.0.0/104"), "allowlist"},
		"unmasked":   {fields("new-hook", "https://hooks.example.com/in", "10.0.0.1/8"), "allowlist"},
		"no scheme":  {fields("new-hook", "hooks.example.com/in", ""), "url"},
		"bare https": {fields("new-hook", "https://", ""), "url"},
	} {
		got := f.run(root, destinationPropose, webhooksTarget, c.fields)
		if got.status != 422 || got.body["code"] != "invalid_request" || fmt.Sprint(got.body["fields"]) != "["+c.field+"]" {
			t.Errorf("%s: %s", name, got.raw)
		}
	}
	f.ok(t, "propose", f.run(root, destinationPropose, webhooksTarget, fields("new-hook", "https://hooks.example.com/in", "10.20.0.0/16")), "proposed",
		"map[destination:new-hook target:webhook-destination:new-hook]")
	f.unchanged(t, "a second proposer", f.run(second, destinationPropose, webhooksTarget, fields("new-hook", "https://hooks.example.com/other", "")), "invalid_stage")
	f.unchanged(t, "self approval", f.run(root, destinationApprove, destinationTarget+"new-hook", nil), "prerequisite_failed")
	if _, err := f.s.egress.Target(SampleWorkspace, "new-hook"); err == nil {
		t.Error("an unapproved destination is a target")
	}
	f.ok(t, "approve", f.run(second, destinationApprove, destinationTarget+"new-hook", nil), "active", "")
	v, _ := f.s.egress.Destination(SampleWorkspace, "new-hook")
	if v.Proposer != SampleAdmin || v.Approver != SampleAdmin2 || v.Destination.PrivateAllowlist[0] != netip.MustParsePrefix("10.20.0.0/16") {
		t.Errorf("approved %+v", v)
	}
	f.unchanged(t, "approve twice", f.run(root, destinationApprove, destinationTarget+"new-hook", nil), "invalid_stage")
	f.unchanged(t, "the same configuration", f.run(second, destinationPropose, webhooksTarget, fields("new-hook", "https://hooks.example.com/in", "10.20.0.0/16")), "invalid_stage")
	f.code(t, "a missing destination", f.run(second, destinationApprove, destinationTarget+"missing", nil), 403, "permission_denied")
	f.code(t, "a wrong target", f.run(root, destinationPropose, erpDestination, fields("x", "https://x.example.com/", "")), 403, "permission_denied")
	f.ok(t, "stop", f.run(root, integrationCommand+destStopKind, destinationTarget+"new-hook", nil), "stopped", "")
	f.unchanged(t, "stop twice", f.run(root, integrationCommand+destStopKind, destinationTarget+"new-hook", nil), "invalid_stage")
	f.ok(t, "revoke", f.run(root, integrationCommand+destRevokeKind, destinationTarget+"new-hook", nil), "revoked", "")
	f.unchanged(t, "propose after revoke", f.run(root, destinationPropose, webhooksTarget, fields("new-hook", "https://hooks.example.com/in", "")), "invalid_stage")
	f.ok(t, "change the erp url", f.run(second, destinationPropose, webhooksTarget, fields("sample-erp-webhook", "https://erp.example.com/in", "")), "active", "")
	f.setRights(t, SampleAdmin2)
	f.ok(t, "a proposer who lost the right", f.run(root, destinationApprove, erpDestination, nil), integrationClosed, "")
	if v, _ := f.s.egress.Destination(SampleWorkspace, "sample-erp-webhook"); v.Pending != nil || v.Destination.URL != "https://sample-erp.invalid/webhooks" ||
		v.Reason != egress.ReasonRequesterLostRight {
		t.Errorf("closed %+v", v)
	}
}

func armTestKey(t *testing.T, f world) {
	t.Helper()
	public, private, _ := ed25519.GenerateKey(rand.Reader)
	f.s.signer.arm(SampleWorkspace, sampleSubscription, "test-key-2", private)
	now := f.s.clock()
	ann, bob := webhooks.Actor{ID: SampleAdmin, Kind: webhooks.KindHuman}, webhooks.Actor{ID: SampleAdmin2, Kind: webhooks.KindHuman}
	if _, err := f.s.webhooks.ProposeKey(SampleWorkspace, sampleSubscription, webhooks.Key{Version: "test-key-2", Public: public, NotBefore: now, NotAfter: now.Add(sampleKeyLife)}, ann); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.webhooks.ApproveKey(SampleWorkspace, sampleSubscription, "test-key-2", bob); err != nil {
		t.Fatal(err)
	}
}

func newDeliveryRig(t *testing.T, f world, handler http.HandlerFunc) *senderRig {
	t.Helper()
	rig := newSenderRig(t, handler)
	rig.answer("10.20.30.40")
	f.s.sender = rig.sender()
	armTestKey(t, f)
	return rig
}

var testRelay = webhooks.Actor{ID: "test-relay", Kind: webhooks.KindSystem}

func TestWebhookDeliveryThroughTheRegistry(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	var signature, body []byte
	var headers http.Header
	rig := newDeliveryRig(t, f, func(w http.ResponseWriter, r *http.Request) {
		headers, body = r.Header.Clone(), readAll(r.Body)
		w.WriteHeader(http.StatusNoContent)
	})
	url := "https://example.com:" + strconv.Itoa(int(rig.port)) + "/hook"
	f.ok(t, "propose loopback", f.run(root, destinationPropose, webhooksTarget, map[string]string{"destination": "sample-erp-webhook", "url": url, "allowlist": "10.20.30.0/24"}),
		"active", "")
	if target, _ := f.s.egress.Target(SampleWorkspace, "sample-erp-webhook"); target.URL == url {
		t.Error("a pending change is the target")
	}
	f.ok(t, "approve loopback", f.run(second, destinationApprove, erpDestination, nil), "active", "")
	f.advance(2 * time.Hour)
	views, err := f.s.deliverWebhooks(context.Background(), 1, testRelay)
	if err != nil || len(views) != 1 || views[0].State != webhooks.JobSucceeded || rig.hits.Load() != 1 {
		t.Fatalf("delivery %+v %v hits %d", views, err, rig.hits.Load())
	}
	if rig.dialled[0] != net.JoinHostPort("10.20.30.40", strconv.Itoa(int(rig.port))) || headers.Get("webhook-key-version") != "test-key-2" {
		t.Errorf("dialled %v headers %v", rig.dialled, headers)
	}
	signature, _ = base64.StdEncoding.DecodeString(headers.Get("webhook-signature"))
	if len(signature) != ed25519.SignatureSize || len(body) == 0 || headers.Get("webhook-delivery") != views[0].ID {
		t.Errorf("signed request %q %v", body, headers)
	}
}

func TestWebhookDeliveryRefusesUnapprovedDestinations(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	rig := newDeliveryRig(t, f, ok200)
	f.ok(t, "stop", f.run(root, integrationCommand+destStopKind, erpDestination, nil), "stopped", "")
	f.advance(2 * time.Hour)
	views, err := f.s.deliverWebhooks(context.Background(), 1, testRelay)
	if err != nil || len(views) != 0 || rig.hits.Load() != 0 || rig.resolved != 0 {
		t.Fatalf("a stopped destination was sent to: %+v %v", views, err)
	}
	sub, _ := f.s.subscriptionOf(sampleSubscription)
	if sub.State != webhooks.SubscriptionSuspended || sub.Reason != webhooks.ReasonDestinationInactive {
		t.Errorf("subscription %+v", sub)
	}
	g := setup(t, SeedSample).ready()
	blocked := newDeliveryRig(t, g, ok200)
	g.advance(2 * time.Hour)
	views, err = g.s.deliverWebhooks(context.Background(), 1, testRelay)
	if err != nil || len(views) != 1 || views[0].Kind != webhooks.KindDead || blocked.hits.Load() != 0 || len(blocked.dialled) != 0 {
		t.Errorf("a loopback answer without an allowlist: %+v %v", views, err)
	}
}

func TestDestinationApprovalRefusesAPIClients(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.ok(t, "propose", f.run(f.as(AdminLogin), destinationPropose, webhooksTarget, map[string]string{"destination": "api-hook", "url": "https://api.example.com/in"}),
		"proposed", "")
	h := egressHandler{s: f.s, kind: destApproveKind}
	for _, client := range []string{"service-client-1", ""} {
		_, err := h.Apply(commands.Context{Workspace: SampleWorkspace, User: SampleAdmin2, Client: client, Target: destinationTarget + "api-hook", Rationale: "api"})
		var failure *commands.Failure
		if !errors.As(err, &failure) || failure.Code != commands.PermissionDenied {
			t.Errorf("client %q: %v", client, err)
		}
	}
	if v, _ := f.s.egress.Destination(SampleWorkspace, "api-hook"); v.State != egress.StateProposed || v.Pending == nil {
		t.Errorf("an API client approved %+v", v)
	}
	f.ok(t, "console approval", f.run(f.as(Admin2Login), destinationApprove, destinationTarget+"api-hook", nil), "active", "")
}
