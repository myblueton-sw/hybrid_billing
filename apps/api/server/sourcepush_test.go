package server

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

var (
	pushAt      = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	pushOctober = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	pushProfile = connectors.Profile{ID: "test-cloud-profile", Provider: "test-cloud", Mode: connectors.ModeProvider, Revision: connectors.RevisionStated,
		AccountRoles: []string{"payer"}, Contracts: []string{"direct"}, Kinds: []connectors.Kind{connectors.ProviderOriginal}, Alternative: "file-import"}
	ann = trust.Actor{ID: "ann", Kind: trust.KindHuman}
	bob = trust.Actor{ID: "bob", Kind: trust.KindHuman}
)

type authority struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

func newAuthority(t *testing.T, name string) authority {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: pushAt.Add(-time.Hour), NotAfter: pushAt.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, _ := x509.ParseCertificate(raw)
	return authority{certificate: certificate, key: key}
}

func (a authority) issue(t *testing.T, name string, usage x509.ExtKeyUsage) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: name}, NotBefore: pushAt.Add(-time.Hour), NotAfter: pushAt.Add(24 * time.Hour),
		ExtKeyUsage: []x509.ExtKeyUsage{usage}, DNSNames: []string{"localhost"}}
	raw, err := x509.CreateCertificate(rand.Reader, template, a.certificate, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, _ := x509.ParseCertificate(raw)
	return certificate, key
}

func verifiedState(leaf *x509.Certificate, ca authority) *tls.ConnectionState {
	return &tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}, VerifiedChains: [][]*x509.Certificate{{leaf, ca.certificate}}}
}

func fingerprintOf(c *x509.Certificate) trust.Fingerprint {
	return trust.Fingerprint(sha256.Sum256(c.Raw))
}

type pushWorld struct {
	t      *testing.T
	s      *Server
	ca     authority
	client *x509.Certificate
	signer ed25519.PrivateKey
	now    *time.Time
}

func pushRegistry(t *testing.T, s *Server, access AccessSettings) {
	t.Helper()
	config := access.connectorConfig()
	config.Trust, config.Profiles, config.AllowVerified = s.sourceTrust, []connectors.Profile{pushProfile}, true
	registry, err := connectors.NewRegistry(access.connectorLimits(), s.clock, config)
	if err != nil {
		t.Fatal(err)
	}
	s.connectors = registry
}

func newPushServer(t *testing.T, dir string, seed string, now *time.Time) *Server {
	t.Helper()
	access := DefaultAccessSettings()
	s, err := New(Config{Data: dir, Seed: seed, Clock: func() time.Time { return *now }, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	pushRegistry(t, s, s.cfg.Access.withDefaults())
	return s
}

func (w pushWorld) connect(workspace, id string, endpoints []string, prints ...trust.Fingerprint) {
	w.t.Helper()
	view, err := w.s.sourceTrust.ProposeConnection(workspace, trust.Connection{ID: id, Fingerprints: prints, Endpoints: endpoints}, ann)
	if err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.s.sourceTrust.ApproveConnection(workspace, id, view.Proposal, bob); err != nil {
		w.t.Fatal(err)
	}
}

func (w pushWorld) key(workspace, id, version string, public ed25519.PublicKey, from, to time.Time) {
	w.t.Helper()
	if _, err := w.s.sourceTrust.AddKey(workspace, id, trust.Key{Version: version, Public: public, NotBefore: from, NotAfter: to}, ann); err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.s.sourceTrust.ApproveKey(workspace, id, version, bob); err != nil {
		w.t.Fatal(err)
	}
}

func (w pushWorld) setUp() {
	w.t.Helper()
	w.connect("w1", "trust-1", []string{endpointPush, endpointFiles}, fingerprintOf(w.client))
	w.key("w1", "trust-1", "v1", w.signer.Public().(ed25519.PublicKey), pushAt.Add(-time.Hour), pushAt.Add(24*time.Hour))
	binding := connectors.Binding{Connection: "conn-1", TrustConnection: "trust-1", Provider: "test-cloud", Mode: connectors.ModeProvider, Profile: pushProfile.ID,
		Condition: connectors.Condition{Contract: "direct", Region: "us-east", Source: "cur2"}, SourceAccount: "acct-1", AccountRole: "payer",
		Credential: connectors.StageCollector, Scopes: []string{"payer-1"}, Members: []connectors.Member{{Scope: "member-a", From: pushOctober.AddDate(0, 1, 0), To: pushOctober.AddDate(0, 2, 0)}},
		From: pushOctober, To: pushOctober.AddDate(0, 2, 0)}
	if _, err := w.s.connectors.Bind("w1", binding); err != nil {
		w.t.Fatal(err)
	}
	w.permit()
}

func (w pushWorld) permit() {
	w.t.Helper()
	stated := connectors.Capability{Provider: "test-cloud", Version: endpointPush, Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal,
		Condition: connectors.Condition{Contract: "direct", Region: "us-east", Source: "cur2"}, State: connectors.Verified,
		Evidence: connectors.Evidence{Level: connectors.LevelSandbox, Reference: "diag-1", Verifier: "operator-1", ProductVersion: "v1", CheckedAt: w.now.Add(-time.Hour), ValidUntil: w.now.Add(24 * time.Hour)}}
	if _, err := w.s.connectors.Declare(stated); err != nil {
		w.t.Fatal(err)
	}
}

func openPushWorld(t *testing.T, seed string) pushWorld {
	t.Helper()
	now := pushAt
	ca := newAuthority(t, "test-ca")
	client, _ := ca.issue(t, "source-1", x509.ExtKeyUsageClientAuth)
	seedKey := sha256.Sum256([]byte("source-signing-key"))
	w := pushWorld{t: t, s: newPushServer(t, t.TempDir()+"/d", seed, &now), ca: ca, client: client, signer: ed25519.NewKeyFromSeed(seedKey[:]), now: &now}
	w.setUp()
	return w
}

func pushEnvelope(id string) sourceenvelope.Envelope {
	return sourceenvelope.Envelope{Workspace: "w1", Scope: "payer-1", Class: sourceenvelope.ClassCost, MeasurementKind: sourceenvelope.KindInterval,
		SourceID: connectors.EnvelopeSource("test-cloud", "acct-1"), SourceEventID: id, SchemaVersion: "v1", ResourceID: "vm-1", MeterID: "compute_hours",
		EventTime: "2026-10-02T00:00:00Z", PeriodStart: "2026-10-01T00:00:00Z", PeriodEnd: "2026-10-02T00:00:00Z", Quantity: "24", Unit: "hour", Quality: "measured",
		SourceRevision: "1", Amount: "12.5", Currency: "USD", CostOrigin: "provider", CostStatus: "final"}
}

type pushRequest struct {
	workspace string
	envelopes []sourceenvelope.Envelope
	signer    ed25519.PrivateKey
	version   string
	signed    time.Time
	tls       *tls.ConnectionState
	connected string
	body      []byte
	signature string
}

func (w pushWorld) request(ids ...string) pushRequest {
	envelopes := []sourceenvelope.Envelope{}
	for _, id := range ids {
		envelopes = append(envelopes, pushEnvelope(id))
	}
	return pushRequest{workspace: "w1", envelopes: envelopes, signer: w.signer, version: "v1", signed: *w.now, tls: verifiedState(w.client, w.ca), connected: "trust-1"}
}

func (w pushWorld) send(p pushRequest) (int, string) {
	w.t.Helper()
	body := p.body
	if body == nil {
		body, _ = json.Marshal(pushBody{Envelopes: p.envelopes})
	}
	ids := []string{}
	for _, envelope := range p.envelopes {
		ids = append(ids, envelope.SourceEventID)
	}
	signature := p.signature
	if signature == "" {
		message := trust.Message(p.workspace, p.connected, trust.Push{EventIDs: ids, KeyVersion: p.version, Signed: p.signed, Body: body})
		signature = base64.StdEncoding.EncodeToString(ed25519.Sign(p.signer, message))
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sources/"+p.workspace+"/push", bytes.NewReader(body))
	req.Header.Set(headerKey, p.version)
	req.Header.Set(headerSigned, p.signed.Format(time.RFC3339Nano))
	req.Header.Set(headerSignature, signature)
	req.TLS = p.tls
	rec := httptest.NewRecorder()
	w.s.SourceHandler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (w pushWorld) expect(name string, p pushRequest, status int, code string) {
	w.t.Helper()
	got, body := w.send(p)
	if got != status || !strings.Contains(body, code) {
		w.t.Errorf("%s: %d %s; want %d %s", name, got, body, status, code)
	}
}

func TestACorrectlySignedPushIsAdmitted(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	status, body := w.send(w.request("e1", "e2"))
	var result pushResult
	json.Unmarshal([]byte(body), &result)
	if status != http.StatusOK || result != (pushResult{Workspace: "w1", Connection: "conn-1", Stored: 2}) {
		t.Fatalf("a signed push: %d %s", status, body)
	}
	sink := sourceenvelope.Connection{ID: "conn-1", Workspace: "w1", Source: connectors.EnvelopeSource("test-cloud", "acct-1"), Scopes: []string{"payer-1"}}
	if got, err := w.s.envelopes.Get(sink, "payer-1", "e1"); err != nil || got.Connection != "conn-1" || got.Envelope.Workspace != "w1" {
		t.Errorf("the stored envelope: %+v %v", got, err)
	}
	w.expect("the same push again", w.request("e1", "e2"), http.StatusConflict, trust.ReasonAlreadyAccepted)
	w.expect("an overlapping push", w.request("e2", "e3"), http.StatusConflict, trust.ReasonDuplicate)
}

func TestPushRefusals(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	other, _ := w.ca.issue(t, "source-2", x509.ExtKeyUsageClientAuth)
	third, _ := w.ca.issue(t, "source-3", x509.ExtKeyUsageClientAuth)
	fourth, _ := w.ca.issue(t, "source-4", x509.ExtKeyUsageClientAuth)
	w.connect("w2", "trust-2", []string{endpointPush}, fingerprintOf(other))
	w.connect("w3", "trust-3", []string{"usage"}, fingerprintOf(third))
	stranger := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32))
	w.key("w1", "trust-1", "old", w.signer.Public().(ed25519.PublicKey), pushAt.Add(-2*time.Hour), pushAt.Add(-time.Hour))
	cases := []struct {
		name   string
		change func(*pushRequest)
		status int
		code   string
	}{
		{"no TLS", func(p *pushRequest) { p.tls = nil }, http.StatusUnauthorized, pushNoCertificate},
		{"a certificate that was not verified", func(p *pushRequest) { p.tls.VerifiedChains = nil }, http.StatusUnauthorized, pushNoCertificate},
		{"a leaf that is not the verified one", func(p *pushRequest) { p.tls.PeerCertificates = []*x509.Certificate{other} }, http.StatusUnauthorized, pushNoCertificate},
		{"another certificate", func(p *pushRequest) { p.tls = verifiedState(fourth, w.ca) }, http.StatusForbidden, trust.ReasonUnknownCertificate},
		{"a path workspace that is not the pinned one", func(p *pushRequest) { p.workspace = "w2" }, http.StatusForbidden, trust.ReasonWorkspaceMismatch},
		{"an endpoint that is not approved", func(p *pushRequest) { p.workspace, p.tls, p.connected = "w3", verifiedState(third, w.ca), "trust-3" }, http.StatusForbidden, trust.ReasonEndpointNotRegistered},
		{"a forged signature", func(p *pushRequest) { p.signer = stranger }, http.StatusForbidden, trust.ReasonForged},
		{"a signature for another connection", func(p *pushRequest) { p.connected = "trust-2" }, http.StatusForbidden, trust.ReasonForged},
		{"an unknown key", func(p *pushRequest) { p.version = "v9" }, http.StatusForbidden, trust.ReasonUnknownKey},
		{"an expired key", func(p *pushRequest) { p.version = "old" }, http.StatusForbidden, trust.ReasonKeyExpired},
		{"a stale push", func(p *pushRequest) { p.signed = pushAt.Add(-10 * time.Minute) }, http.StatusForbidden, trust.ReasonStale},
		{"a push from the future", func(p *pushRequest) { p.signed = pushAt.Add(10 * time.Minute) }, http.StatusForbidden, trust.ReasonStale},
		{"another tenant in the envelope", func(p *pushRequest) { p.envelopes[0].Workspace = "w2" }, http.StatusForbidden, pushTenantMismatch},
		{"another source in the envelope", func(p *pushRequest) { p.envelopes[0].SourceID = "test-cloud:acct-2" }, http.StatusForbidden, pushTenantMismatch},
		{"a scope that is not bound", func(p *pushRequest) { p.envelopes[1].Scope = "payer-9" }, http.StatusForbidden, pushTenantMismatch},
		{"a signature that is not base64", func(p *pushRequest) { p.signature = "%%%" }, http.StatusBadRequest, pushMalformed},
		{"a body with an unknown field", func(p *pushRequest) { p.body = []byte(`{"Envelopes":[],"Extra":1}`) }, http.StatusBadRequest, pushMalformed},
		{"no envelopes", func(p *pushRequest) { p.envelopes = nil }, http.StatusBadRequest, pushMalformed},
		{"one event twice", func(p *pushRequest) { p.envelopes[1].SourceEventID = p.envelopes[0].SourceEventID }, http.StatusBadRequest, pushMalformed},
		{"a body over the bound", func(p *pushRequest) { p.body = bytes.Repeat([]byte("a"), trustBody+1) }, http.StatusRequestEntityTooLarge, pushTooLarge},
		{"a workspace with no connection", func(p *pushRequest) { p.workspace = "w9" }, http.StatusForbidden, pushNotConnected},
	}
	for _, c := range cases {
		p := w.request("e1", "e2")
		c.change(&p)
		w.expect(c.name, p, c.status, c.code)
	}
	w.expect("the refused ids were not consumed", w.request("e1", "e2"), http.StatusOK, `"stored":2`)
	if _, err := w.s.sourceTrust.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	w.expect("a revoked connection", w.request("e5"), http.StatusForbidden, pushNotConnected)
	retired := openPushWorld(t, SeedNone)
	retired.s.connectors.RetireBinding("w1", "conn-1")
	retired.expect("a retired binding", retired.request("e1"), http.StatusForbidden, pushTenantMismatch)
}

func TestTheStandInIsOnlyForTheSampleWorkspace(t *testing.T) {
	w := openPushWorld(t, SeedSample)
	if _, ok := w.s.verifierFor(SampleWorkspace).(standInVerifier); !ok {
		t.Errorf("the sample workspace without a connection: %T", w.s.verifierFor(SampleWorkspace))
	}
	p := w.request("e1")
	p.workspace = SampleWorkspace
	w.expect("the stand-in on the push endpoint", p, http.StatusForbidden, pushStandIn)
	if _, ok := w.s.verifierFor("w9").(closedVerifier); !ok {
		t.Errorf("another workspace without a connection: %T", w.s.verifierFor("w9"))
	}
	if _, ok := w.s.verifierFor("w1").(trustVerifier); !ok {
		t.Errorf("a workspace with a connection: %T", w.s.verifierFor("w1"))
	}
	other, _ := w.ca.issue(t, "sample-source", x509.ExtKeyUsageClientAuth)
	w.connect(SampleWorkspace, "trust-s", []string{endpointPush}, fingerprintOf(other))
	if _, ok := w.s.verifierFor(SampleWorkspace).(trustVerifier); !ok {
		t.Errorf("the sample workspace with a connection still uses the stand-in: %T", w.s.verifierFor(SampleWorkspace))
	}
	e := events.Event{ID: "x1", Source: "erp", Type: typeERPStatus, SchemaVersion: schemaVersion, Subject: "s1", ObjectRevision: "1",
		Data: map[string]string{"submission": "s1", "state": string(erpledger.StateDraft)}}
	got, err := w.s.erpWebhook(Inbound{PathWorkspace: SampleWorkspace, Claimed: "anything", Event: e})
	var refusal inboundRefusal
	if !errors.As(err, &refusal) || refusal.Reason != events.ReasonUnverified || got.Verification != verificationTrust {
		t.Errorf("an unsigned webhook once a connection exists: %+v %v", got, err)
	}
	none := openPushWorld(t, SeedNone)
	if _, err := none.s.erpWebhook(Inbound{PathWorkspace: "w9", Claimed: "x", Event: e}); !errors.As(err, &refusal) || refusal.Reason != events.ReasonUnverified {
		t.Errorf("a webhook for a workspace with no connection: %v", err)
	}
}

func TestAReplayAfterARestartIsRefused(t *testing.T) {
	dir := t.TempDir() + "/d"
	now := pushAt
	ca := newAuthority(t, "test-ca")
	client, _ := ca.issue(t, "source-1", x509.ExtKeyUsageClientAuth)
	seedKey := sha256.Sum256([]byte("source-signing-key"))
	signer := ed25519.NewKeyFromSeed(seedKey[:])
	first := newPushServer(t, dir, SeedNone, &now)
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	w := pushWorld{t: t, s: first, ca: ca, client: client, signer: signer, now: &now}
	w.setUp()
	accepted := w.request("e1", "e2")
	w.expect("the first push", accepted, http.StatusOK, `"stored":2`)
	first.Close()
	now = now.Add(time.Minute)
	second := newPushServer(t, dir, SeedNone, &now)
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	again := pushWorld{t: t, s: second, ca: ca, client: client, signer: signer, now: &now}
	if !second.sourceTrust.Active("w1") {
		t.Fatalf("the trust connection was not restored")
	}
	again.expect("the same push after the restart", accepted, http.StatusConflict, trust.ReasonAlreadyAccepted)
	again.expect("a new push after the restart", again.request("e3"), http.StatusOK, `"stored":1`)
	if got, err := second.connectors.BindingsOfTrust("w1", "trust-1"); err != nil || len(got) != 1 {
		t.Errorf("the binding was not restored: %+v %v", got, err)
	}
}

func writePEM(t *testing.T, dir, name, kind string, raw []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTheSourceTLSConfiguration(t *testing.T) {
	dir := t.TempDir()
	ca := newAuthority(t, "client-ca")
	serverCertificate, serverKey := ca.issue(t, "hb-api", x509.ExtKeyUsageServerAuth)
	keyRaw, _ := x509.MarshalECPrivateKey(serverKey)
	certificate := writePEM(t, dir, "server.pem", "CERTIFICATE", serverCertificate.Raw)
	key := writePEM(t, dir, "server-key.pem", "EC PRIVATE KEY", keyRaw)
	authorities := writePEM(t, dir, "ca.pem", "CERTIFICATE", ca.certificate.Raw)
	config, err := SourceTLSConfig(certificate, key, authorities)
	if err != nil || config.ClientAuth != tls.RequireAndVerifyClientCert || config.MinVersion != tls.VersionTLS13 || len(config.Certificates) != 1 || config.ClientCAs == nil {
		t.Fatalf("the TLS configuration: %+v %v", config, err)
	}
	empty := filepath.Join(dir, "empty.pem")
	os.WriteFile(empty, []byte("no certificate"), 0o600)
	for name, files := range map[string][3]string{
		"no certificate file": {filepath.Join(dir, "none.pem"), key, authorities}, "a key that does not match": {authorities, key, authorities},
		"no client CA file": {certificate, key, filepath.Join(dir, "none.pem")}, "a client CA with no certificate": {certificate, key, empty},
	} {
		if _, err := SourceTLSConfig(files[0], files[1], files[2]); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPushedDataMustFitTheRelationshipAndCapability(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	end := pushOctober.AddDate(0, 2, 0)
	for _, c := range []struct {
		name       string
		scope      string
		start, end time.Time
		status     int
		code       string
	}{
		{"data before the binding", "payer-1", pushOctober.Add(-24 * time.Hour), pushOctober, http.StatusForbidden, connectors.ReasonOutsideRelationship},
		{"data past the binding", "payer-1", end.Add(-time.Hour), end.Add(time.Hour), http.StatusForbidden, connectors.ReasonOutsideRelationship},
		{"a member before its membership", "member-a", pushOctober, pushOctober.Add(24 * time.Hour), http.StatusForbidden, connectors.ReasonOutsideRelationship},
		{"a period that is not a time", "payer-1", time.Time{}, time.Time{}, http.StatusBadRequest, pushMalformed},
		{"the first day of the binding", "payer-1", pushOctober, pushOctober.Add(24 * time.Hour), http.StatusOK, `"stored":1`},
		{"the last day of the binding", "payer-1", end.Add(-24 * time.Hour), end, http.StatusOK, `"stored":1`},
		{"the first day of a membership", "member-a", pushOctober.AddDate(0, 1, 0), pushOctober.AddDate(0, 1, 1), http.StatusOK, `"stored":1`},
		{"the last day of a membership", "member-a", end.Add(-24 * time.Hour), end, http.StatusOK, `"stored":1`},
	} {
		p := w.request("p-" + strings.ReplaceAll(c.name, " ", "-"))
		p.envelopes[0].Scope = c.scope
		if c.start.IsZero() {
			p.envelopes[0].PeriodStart = "yesterday"
		} else {
			p.envelopes[0].PeriodStart, p.envelopes[0].PeriodEnd = c.start.Format(time.RFC3339), c.end.Format(time.RFC3339)
			p.envelopes[0].EventTime = c.end.Format(time.RFC3339)
		}
		w.expect(c.name, p, c.status, c.code)
	}
	w.expect("refused data did not consume its id", w.request("p-data-before-the-binding"), http.StatusOK, `"stored":1`)
	limited := connectors.Capability{Provider: "test-cloud", Version: endpointPush, Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal,
		Condition: connectors.Condition{Contract: "direct", Region: "us-east", Source: "cur2"}, State: connectors.Limited, Reason: "partial",
		Evidence: connectors.Evidence{Level: connectors.LevelSandbox, Reference: "diag-2", Verifier: "operator-1", ProductVersion: "v1", CheckedAt: pushAt.Add(-time.Hour), ValidUntil: pushAt.Add(24 * time.Hour)}}
	if _, err := w.s.connectors.Declare(limited); err != nil {
		t.Fatal(err)
	}
	w.expect("a limited capability", w.request("c1"), http.StatusForbidden, collectNotPermit)
	w.expect("the refused id was not consumed", w.request("c1"), http.StatusForbidden, collectNotPermit)
	w.permit()
	w.expect("a renewed capability", w.request("c1"), http.StatusOK, `"stored":1`)
	*w.now = pushAt.Add(25 * time.Hour)
	stale := w.request("c2")
	stale.signed = *w.now
	w.expect("an expired capability", stale, http.StatusForbidden, collectNotPermit)
}

func TestARevokedConnectionStaysRevokedAfterARestart(t *testing.T) {
	dir := t.TempDir() + "/d"
	now := pushAt
	ca := newAuthority(t, "test-ca")
	client, _ := ca.issue(t, "source-1", x509.ExtKeyUsageClientAuth)
	seedKey := sha256.Sum256([]byte("source-signing-key"))
	signer := ed25519.NewKeyFromSeed(seedKey[:])
	first := newPushServer(t, dir, SeedNone, &now)
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	w := pushWorld{t: t, s: first, ca: ca, client: client, signer: signer, now: &now}
	w.setUp()
	w.expect("a push before the revocation", w.request("e1"), http.StatusOK, `"stored":1`)
	if _, err := first.sourceTrust.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	first.Close()
	second := newPushServer(t, dir, SeedNone, &now)
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	again := pushWorld{t: t, s: second, ca: ca, client: client, signer: signer, now: &now}
	again.expect("a push after the revocation and a restart", again.request("e2"), http.StatusForbidden, pushNotConnected)
	var refusal connectors.Refusal
	if err := second.connectors.FitsData("w1", "conn-1", "payer-1", pushOctober, pushOctober); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonTrustUnapproved {
		t.Errorf("new data after the revocation and a restart: %v", err)
	}
	if got, err := second.connectors.BindingsOfTrust("w1", "trust-1"); err != nil || len(got) != 1 {
		t.Errorf("the binding history was not restored: %+v %v", got, err)
	}
}
