package server

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const pushedCSV = "billed,currency,service\n10,USD,vm\n5,USD,vm\n"

func (w pushWorld) filesReady() {
	w.t.Helper()
	w.filesMapping()
	w.collected()
}

func (w pushWorld) filesMapping() {
	w.t.Helper()
	p := w.s.chargeProducer
	files, err := sourcefile.New(w.s.cfg.Access.withDefaults().sourceFileLimits(), sourcefile.Synthetic{}, w.s.clock)
	if err != nil {
		w.t.Fatal(err)
	}
	p.files = files
	key := normalize.MappingKey{Provider: "test-cloud", SourceVersion: "v1", Target: p.target.ID}
	var entries []normalize.Entry
	for _, field := range p.target.Fields {
		entries = append(entries, normalize.Entry{Field: field.Name, Source: field.Name, SourceKind: field.Kind, SourceCost: field.Cost, Transform: normalize.Copy})
	}
	if _, err := p.normal.DeclareMapping(key, 0, entries); err != nil {
		w.t.Fatal(err)
	}
}

func (w pushWorld) collected() {
	w.t.Helper()
	spec := connectors.Spec{ID: "col-oct", WorkspaceID: "w1", Connection: "conn-1", Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal, ScopeID: "payer-1",
		PeriodStart: pushOctober, PeriodEnd: pushOctober.AddDate(0, 1, 0), Version: endpointPush, Revision: 1, Shape: connectors.Files}
	part := connectors.Part{ID: "part-1", Bytes: 100, Rows: 2, Checksum: "00000001"}
	if err := w.s.connectors.Start(spec); err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.s.connectors.DeclareManifest("w1", "col-oct", connectors.SourceListed, []connectors.Part{part}); err != nil {
		w.t.Fatal(err)
	}
	if _, err := w.s.connectors.ReceivePart("w1", "col-oct", part); err != nil {
		w.t.Fatal(err)
	}
	if missing, err := w.s.connectors.Complete("w1", "col-oct"); err != nil {
		w.t.Fatalf("%v %+v", err, missing)
	}
}

func (w pushWorld) metadata(id, body string) fileMetadata {
	sum := sha256.Sum256([]byte(body))
	return fileMetadata{PushID: id, FileDigest: hex.EncodeToString(sum[:]), Provider: "test-cloud", Scope: "payer-1", Period: "2026-10", Document: "invoice-" + id,
		Revision: 1, Sender: "Test Cloud", Recipient: "Customer", OriginalNumber: "INV-" + id, StatedTotals: map[string]string{"USD": "15"}, SourceVersion: "v1",
		MappingTarget: w.s.chargeProducer.target.ID, MappingRevision: 1, CostField: "billed", CurrencyField: "currency", Collection: "col-oct"}
}

func (w pushWorld) pushFile(workspace string, meta fileMetadata, body string) (int, string) {
	w.t.Helper()
	raw, _ := json.Marshal(meta)
	message := trust.Message(workspace, "trust-1", trust.Push{EventIDs: []string{meta.PushID}, KeyVersion: "v1", Signed: *w.now, Body: raw})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sources/"+workspace+"/files", strings.NewReader(body))
	req.Header.Set(headerKey, "v1")
	req.Header.Set(headerSigned, w.now.Format(time.RFC3339Nano))
	req.Header.Set(headerSignature, base64.StdEncoding.EncodeToString(ed25519.Sign(w.signer, message)))
	req.Header.Set(headerMetadata, base64.StdEncoding.EncodeToString(raw))
	req.TLS = verifiedState(w.client, w.ca)
	rec := httptest.NewRecorder()
	w.s.SourceHandler().ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func (w pushWorld) fileExpect(name string, workspace string, meta fileMetadata, body string, status int, code string) {
	w.t.Helper()
	got, text := w.pushFile(workspace, meta, body)
	if got != status || !strings.Contains(text, code) {
		w.t.Errorf("%s: %d %s; want %d %s", name, got, text, status, code)
	}
}

func (w pushWorld) storedNothing(name, id string) {
	w.t.Helper()
	for _, stored := range w.s.chargeProducer.intake.StoredArtifacts() {
		view, _ := w.s.chargeProducer.intake.Artifact(stored.WorkspaceID, stored.ID)
		if view.Spec.Document == "invoice-"+id {
			w.t.Errorf("%s registered %s", name, stored.ID)
		}
	}
	ids, _, err := w.s.preserve.registry.ArtifactIDs("w1", 0, 100)
	if err == nil && len(ids) > w.evidence() {
		w.t.Errorf("%s kept bytes as evidence: %v", name, ids)
	}
}

func (w pushWorld) evidence() int {
	count := 0
	for _, stored := range w.s.chargeProducer.intake.StoredArtifacts() {
		if stored.WorkspaceID == "w1" {
			count++
		}
	}
	return count
}

func TestASignedFileIsPushedIntoIntake(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	w.filesReady()
	status, body := w.pushFile("w1", w.metadata("file-1", pushedCSV), pushedCSV)
	var result filePushResult
	json.Unmarshal([]byte(body), &result)
	if status != http.StatusOK || result.State != string(intake.Sealed) || result.Rows != "2" || result.Connection != "conn-1" {
		t.Fatalf("%d %s", status, body)
	}
	view, err := w.s.chargeProducer.intake.Artifact("w1", result.Artifact)
	if err != nil || view.Spec.Uploader != (intake.Actor{ID: "trust-1", Kind: intake.Connection}) || view.Link == nil || view.Spec.Collection != "col-oct" {
		t.Fatalf("%+v %v", view, err)
	}
	if held, err := w.s.preserve.registry.Artifact("w1", result.Artifact); err != nil || held.Spec.Digest != view.Spec.Bytes {
		t.Errorf("the bytes were not kept: %v", err)
	}
	w.fileExpect("the same push again", "w1", w.metadata("file-1", pushedCSV), pushedCSV, http.StatusConflict, trust.ReasonAlreadyAccepted)
}

func TestFilePushRefusals(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	w.filesReady()
	w.fileExpect("another workspace", "w2", w.metadata("f1", pushedCSV), pushedCSV, http.StatusForbidden, "")
	missing := w.metadata("f2", pushedCSV)
	missing.Collection = ""
	w.fileExpect("no collection", "w1", missing, pushedCSV, http.StatusUnprocessableEntity, pushCollectionRequired)
	outside := w.metadata("f3", pushedCSV)
	outside.Period = "2027-03"
	w.fileExpect("outside the binding period", "w1", outside, pushedCSV, http.StatusForbidden, connectors.ReasonOutsideRelationship)
	provider := w.metadata("f4", pushedCSV)
	provider.Provider = "other-cloud"
	w.fileExpect("another provider", "w1", provider, pushedCSV, http.StatusForbidden, pushProviderMismatch)
	bad := "billed,currency,note\n1,USD,SENTINEL-PUSH\n"
	w.fileExpect("a file that fails its checks", "w1", w.metadata("f5", bad), bad, http.StatusUnprocessableEntity, pushFileRefused)
	w.storedNothing("a refused file", "f5")
	w.fileExpect("the refused push again", "w1", w.metadata("f5", bad), bad, http.StatusConflict, trust.ReasonAlreadyAccepted)
	w.fileExpect("a digest that is not the file's", "w1", w.metadata("f6", "other"), pushedCSV, http.StatusUnprocessableEntity, pushDigestMismatch)
	w.storedNothing("a mismatched file", "f6")
	unknown := w.metadata("f7", pushedCSV)
	unknown.Collection = "col-missing"
	w.fileExpect("an unknown collection", "w1", unknown, pushedCSV, http.StatusUnprocessableEntity, pushFileNotStored)
	w.storedNothing("an unregistered file", "f7")
	big := w.metadata("f8", pushedCSV)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/sources/w1/files", bytes.NewReader(make([]byte, w.s.chargeProducer.files.Limit()+1)))
	raw, _ := json.Marshal(big)
	req.Header.Set(headerKey, "v1")
	req.Header.Set(headerSigned, w.now.Format(time.RFC3339Nano))
	req.Header.Set(headerSignature, base64.StdEncoding.EncodeToString(ed25519.Sign(w.signer, trust.Message("w1", "trust-1", trust.Push{EventIDs: []string{"f8"}, KeyVersion: "v1", Signed: *w.now, Body: raw}))))
	req.Header.Set(headerMetadata, base64.StdEncoding.EncodeToString(raw))
	req.TLS = verifiedState(w.client, w.ca)
	rec := httptest.NewRecorder()
	w.s.SourceHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a file over the cap: %d %s", rec.Code, rec.Body.String())
	}
	if status, _ := w.pushFile("w1", w.metadata("f8", pushedCSV), pushedCSV); status != http.StatusOK {
		t.Error("a file over the cap consumed its push id")
	}
	tampered := w.metadata("f9", pushedCSV)
	raw, _ = json.Marshal(tampered)
	tampered.Document = "changed"
	changed, _ := json.Marshal(tampered)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/sources/w1/files", strings.NewReader(pushedCSV))
	req.Header.Set(headerKey, "v1")
	req.Header.Set(headerSigned, w.now.Format(time.RFC3339Nano))
	req.Header.Set(headerSignature, base64.StdEncoding.EncodeToString(ed25519.Sign(w.signer, trust.Message("w1", "trust-1", trust.Push{EventIDs: []string{"f9"}, KeyVersion: "v1", Signed: *w.now, Body: raw}))))
	req.Header.Set(headerMetadata, base64.StdEncoding.EncodeToString(changed))
	req.TLS = verifiedState(w.client, w.ca)
	rec = httptest.NewRecorder()
	w.s.SourceHandler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("metadata other than the signed metadata: %d %s", rec.Code, rec.Body.String())
	}
	noCert := httptest.NewRequest(http.MethodPost, "/api/v1/sources/w1/files", strings.NewReader(pushedCSV))
	rec = httptest.NewRecorder()
	w.s.SourceHandler().ServeHTTP(rec, noCert)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("no client certificate: %d", rec.Code)
	}
}

func TestAFilePushReplayAfterARestartIsRefused(t *testing.T) {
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
	w.filesReady()
	w.fileExpect("the first push", "w1", w.metadata("file-1", pushedCSV), pushedCSV, http.StatusOK, "sealed")
	first.Close()
	now = now.Add(time.Minute)
	second := newPushServer(t, dir, SeedNone, &now)
	if err := second.Start(); err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	again := pushWorld{t: t, s: second, ca: ca, client: client, signer: signer, now: &now}
	again.filesMapping()
	again.fileExpect("the same push after the restart", "w1", w.metadata("file-1", pushedCSV), pushedCSV, http.StatusConflict, trust.ReasonAlreadyAccepted)
}

func TestTheConnectionIsTheUploaderInVerification(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	w.filesReady()
	inputs := w.s.chargeProducer.intake
	at := intake.Subject{WorkspaceID: "w1", Provider: "test-cloud", Scope: "payer-1", Period: "2026-10"}
	scan := intake.Spec{ID: "pushed-scan", Subject: at, Document: "scanned", Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("d", 64), Role: intake.Original,
		Holds: intake.AwaitingExtraction, Size: 10, Expanded: 10, Location: "x", Collection: "col-oct", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed,
		Sender: "s", Recipient: "r", OriginalNumber: "n", StatedTotals: map[string]string{"USD": "3"}, Uploader: intake.Actor{ID: "trust-1", Kind: intake.Connection}}
	ocr := intake.Spec{ID: "pushed-ocr", Subject: at, Document: "scanned", Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("d", 64), Role: intake.Derived,
		Original: "pushed-scan", Method: "synthetic-fixture:v1", Chunks: 1, Rows: 1, Sums: map[string]string{"USD": "3"}, Totals: intake.CallerComputed, Size: 10, Expanded: 10,
		Location: "x", Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Extractor: intake.Actor{ID: "extractor", Kind: intake.System}}
	for _, spec := range []intake.Spec{scan, ocr} {
		if _, _, err := inputs.Register(spec); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := inputs.Stage("w1", "pushed-ocr", 1, []intake.Record{{Key: "l1", Digest: strings.Repeat("e", 32), Amount: "3", Currency: "USD", Locator: "p1:l1"}}); err != nil {
		t.Fatal(err)
	}
	verify := func(user string) error {
		_, err := w.s.verifyExtraction(commands.Context{Workspace: "w1", User: user, Target: intakeArtifactTarget + "pushed-ocr", Fields: map[string]string{"evidence": "c1", "entries": "l1=3:USD"}})
		return err
	}
	if err := verify("erin"); err == nil || !strings.Contains(err.Error(), string(commands.PrerequisiteFailed)) {
		t.Errorf("binding people unknown, as after a restart: %v", err)
	}
	w.s.bindingPeople[[2]string{"w1", "conn-1"}] = [2]string{"carol", "dave"}
	for _, person := range []string{"trust-1", ann.ID, bob.ID, "carol", "dave"} {
		if err := verify(person); err == nil || !strings.Contains(err.Error(), string(commands.SelfApprovalDenied)) {
			t.Errorf("%s verified a pushed file: %v", person, err)
		}
	}
	if err := verify("erin"); err != nil {
		t.Errorf("an independent verifier: %v", err)
	}
}

func TestAFilePushNeedsThePushCapability(t *testing.T) {
	w := openPushWorld(t, SeedNone)
	w.filesReady()
	limited := connectors.Capability{Provider: "test-cloud", Version: endpointPush, Operation: connectors.FetchCosts, Kind: connectors.ProviderOriginal,
		Condition: connectors.Condition{Contract: "direct", Region: "us-east", Source: "cur2"}, State: connectors.Limited, Reason: "partial",
		Evidence: connectors.Evidence{Level: connectors.LevelSandbox, Reference: "diag-2", Verifier: "operator-1", ProductVersion: "v1", CheckedAt: pushAt.Add(-time.Hour), ValidUntil: pushAt.Add(24 * time.Hour)}}
	if _, err := w.s.connectors.Declare(limited); err != nil {
		t.Fatal(err)
	}
	w.fileExpect("a limited capability", "w1", w.metadata("c1", pushedCSV), pushedCSV, http.StatusForbidden, collectNotPermit)
	w.storedNothing("a push without the capability", "c1")
	w.permit()
	w.fileExpect("the refused push id was not consumed", "w1", w.metadata("c1", pushedCSV), pushedCSV, http.StatusOK, "sealed")
}
