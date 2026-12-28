package server

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const (
	focusExecOne = "20261116T000000Z-exec-0001"
	focusExecTwo = "20261117T000000Z-exec-0002"
)

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func gunzip(t *testing.T, data []byte) []byte {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func registeredFocusWorld(t *testing.T) (focusWorld, actor) {
	t.Helper()
	w := newFocusWorld(t, true)
	a := w.as(AdminLogin)
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	w.initConnection(t, "conn-1")
	w.adoptFocusMapping(t)
	return w, a
}

func (f world) lastCheck(t *testing.T) focusconn.Check {
	t.Helper()
	view := f.focusView(t, "conn-1")
	if len(view.Checks) == 0 {
		t.Fatal("no recorded check")
	}
	return view.Checks[len(view.Checks)-1]
}

func (f world) connectionArtifacts() []intake.ArtifactView {
	var out []intake.ArtifactView
	for _, stored := range f.s.chargeProducer.intake.StoredArtifacts() {
		view, err := f.s.chargeProducer.intake.Artifact(stored.WorkspaceID, stored.ID)
		if err == nil && view.Spec.Uploader.Kind == intake.Connection {
			out = append(out, view)
		}
	}
	return out
}

func TestACompleteDeliveryEntersIntakeAsAConnectionWithTheMarker(t *testing.T) {
	w, a := registeredFocusWorld(t)
	body := focusCSV(t, "")
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, body))
	if w.drainAt(10*time.Second) != 0 {
		t.Fatal("checked before 15 seconds")
	}
	if w.drainAt(5*time.Second) != 1 {
		t.Fatal("no check at 15 seconds")
	}
	check := w.lastCheck(t)
	if check.State != focusconn.Complete || check.Outcome != focusconn.Registered || check.Revision != 1 || check.ExecutionID != focusExecOne || check.Rows != 3 ||
		len(check.Files) != 1 || check.Files[0].SHA256 != sha256Hex(body) || check.Trigger != focusconn.TriggerPoll {
		t.Fatalf("%+v", check)
	}
	artifacts := w.connectionArtifacts()
	if len(artifacts) != 1 {
		t.Fatalf("artifacts %d", len(artifacts))
	}
	spec := artifacts[0].Spec
	if artifacts[0].State != intake.Sealed || spec.Uploader != (intake.Actor{ID: "conn-1", Kind: intake.Connection}) || spec.StatedRows != 3 || len(spec.StatedTotals) != 0 ||
		spec.Totals != intake.CallerComputed || !slices.Equal(spec.Evaluation, []string{intake.EvaluationComputedTotals}) || spec.Bytes != sha256Hex(body) ||
		spec.Subject.Provider != focusConnSampleSource || spec.Subject.Scope != connAccount || spec.Subject.Period != focusPeriod || spec.Document != "aws:demo-export:2026-11" ||
		spec.OriginalNumber != focusExecOne || check.Files[0].Artifact != spec.ID {
		t.Fatalf("spec %+v", spec)
	}
	expect(t, "the registrant publishes", w.run(a, "intake.source_publish", "intake", map[string]string{"provider": focusConnSampleSource, "scope": connAccount,
		"period": focusPeriod, "expected": "0"}), 403, string(commands.SelfApprovalDenied))
	published := w.run(w.as(Admin2Login), "intake.source_publish", "intake", map[string]string{"provider": focusConnSampleSource, "scope": connAccount, "period": focusPeriod, "expected": "0"})
	if published.status != 200 || published.body["business_state"] != "published" {
		t.Fatalf("publish %s", published.raw)
	}
	if logs := w.logs.String(); !strings.Contains(logs, `"msg":"intake_manifest_published"`) || !strings.Contains(logs, `"scope":"••3333"`) || strings.Contains(logs, connAccount) {
		t.Errorf("the published scope is not masked: %s", logs)
	}
	manifest := w.do("GET", "/api/v1/intake/manifests/1?provider="+focusConnSampleSource+"&scope="+connAccount+"&period="+focusPeriod, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
	if !strings.Contains(manifest.raw, intake.EvaluationComputedTotals) {
		t.Errorf("manifest %d %s", manifest.status, manifest.raw)
	}
	read := w.focusRead(a, "/conn-1")
	if read.status != 200 || read.body["status"] != focusconn.StatusReceiving || len(read.body["deliveries"].([]any)) != 1 {
		t.Errorf("read %s", read.raw)
	}
}

func TestDuplicatesAreNoOpsAndRevisionsSupersede(t *testing.T) {
	w, _ := registeredFocusWorld(t)
	body := focusCSV(t, "")
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, body))
	w.drainAt(15 * time.Second)
	seq := w.focusView(t, "conn-1").Seq
	w.drainAt(15 * time.Second)
	if view := w.focusView(t, "conn-1"); view.Seq != seq || len(w.connectionArtifacts()) != 1 || view.LastChecked.IsZero() {
		t.Fatalf("the same execution was recorded again: %d %d", view.Seq, len(w.connectionArtifacts()))
	}
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecTwo, 3, body))
	w.drainAt(15 * time.Second)
	if view := w.focusView(t, "conn-1"); view.Seq != seq+1 || view.Observation.Outcome != focusconn.Duplicate || len(w.connectionArtifacts()) != 1 {
		t.Fatalf("expected only a duplicate watermark: %d", view.Seq)
	}
	changed := focusCSV(t, strings.Replace(strings.Split(string(gunzip(t, body)), "\n")[1], "SyntheticCompute", "SyntheticStorage", 1)+"\n")
	w.publishExport(t, focusObjects(t, focusPeriod, "20261118T000000Z-exec-0003", 4, changed))
	w.drainAt(15 * time.Second)
	check := w.lastCheck(t)
	if check.Outcome != focusconn.Registered || check.Revision != 3 || check.Rows != 4 {
		t.Fatalf("%+v", check)
	}
	artifacts := w.connectionArtifacts()
	if len(artifacts) != 2 {
		t.Fatalf("artifacts %d", len(artifacts))
	}
	at := intake.Subject{WorkspaceID: SampleWorkspace, Provider: focusConnSampleSource, Scope: connAccount, Period: focusPeriod}
	w.s.domain.Lock()
	published, err := w.s.chargeProducer.intake.Publish(at, 0)
	w.s.domain.Unlock()
	if err != nil {
		t.Fatalf("%+v %v", published, err)
	}
	manifest, err := w.s.chargeProducer.intake.Manifest(at, published.Number)
	if err != nil || manifest.Records != 4 {
		t.Errorf("the subject sums revisions: %d %v", manifest.Records, err)
	}
}

func TestHeldDeliveriesAreRecordedWithoutIntake(t *testing.T) {
	w, _ := registeredFocusWorld(t)
	if w.drainAt(15*time.Second) != 1 || w.lastCheck(t).State != focusconn.Awaiting {
		t.Fatalf("awaiting %+v", w.lastCheck(t))
	}
	body := focusCSV(t, "")
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 5, body))
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.State != focusconn.Partial || c.Reason != focusRowsDiffer || c.Outcome != "" || len(c.Files) != 0 {
		t.Errorf("partial %+v", c)
	}
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecTwo, 6, body, body))
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.State != focusconn.Complete || c.Outcome != focusconn.Held || c.Reason != focusconn.ReasonMultipleFiles || c.FileCount != 2 {
		t.Errorf("two files %+v", c)
	}
	w.publishExport(t, focusObjects(t, focusPeriod, "20261118T000000Z-exec-0003", 3, body))
	manifest := filepath.Join(w.source, focusPrefix, focusExportID, "metadata", "BILLING_PERIOD="+focusPeriod, focusExportID+"-Manifest.json")
	if err := os.Chmod(manifest, 0); err != nil {
		t.Fatal(err)
	}
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.State != focusconn.Denied {
		t.Errorf("denied %+v", c)
	}
	os.Chmod(manifest, 0o600)
	if err := os.Remove(filepath.Join(w.secrets, SampleWorkspace, "conn-1.json")); err != nil {
		t.Fatal(err)
	}
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.State != focusconn.Failed || c.Reason != focusconn.ReasonNotConfigured {
		t.Errorf("not configured %+v", c)
	}
	if n := len(w.connectionArtifacts()); n != 0 {
		t.Errorf("artifacts %d", n)
	}
	if view := w.focusView(t, "conn-1"); view.Status != focusconn.StatusAttention || len(view.Checks) != 5 {
		t.Errorf("view %s %d", view.Status, len(view.Checks))
	}
}

func TestAnUnadoptedMappingHoldsTheDelivery(t *testing.T) {
	w := newFocusWorld(t, true)
	a := w.as(AdminLogin)
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	w.initConnection(t, "conn-1")
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, focusCSV(t, "")))
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.Outcome != focusconn.Held || c.Reason != focusconn.ReasonMappingNotAdopted {
		t.Fatalf("%+v", c)
	}
	w.adoptFocusMapping(t)
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.Outcome != focusconn.Registered {
		t.Fatalf("after adoption %+v", c)
	}
}

func TestCheckNowRestartsAStoppedConnection(t *testing.T) {
	w, a := registeredFocusWorld(t)
	w.drainAt(15 * time.Second)
	for i := 0; i < 8*24; i++ {
		w.drainAt(time.Hour)
	}
	if view := w.focusView(t, "conn-1"); !view.Stopped || view.Status != focusconn.StatusAttention {
		t.Fatalf("not stopped %+v", view)
	}
	if w.drainAt(time.Hour) != 0 {
		t.Error("a stopped connection was checked")
	}
	a = w.as(AdminLogin)
	got := w.focusCommand(a, focusConnCheckKind, "conn-1", map[string]string{})
	if got.status != 200 || setupFields(got)["state"] != "requested" {
		t.Fatalf("check now %s", got.raw)
	}
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, focusCSV(t, "")))
	if w.s.drainFocusConns() != 1 {
		t.Fatal("check now did not check")
	}
	if c := w.lastCheck(t); c.Trigger != focusconn.TriggerCheckNow || c.Outcome != focusconn.Registered {
		t.Errorf("%+v", c)
	}
	if view := w.focusView(t, "conn-1"); view.Stopped || view.Status != focusconn.StatusReceiving {
		t.Errorf("after check now %+v", view)
	}
}

func TestNoSecretReachesJournalsLogsOrReads(t *testing.T) {
	w, a := registeredFocusWorld(t)
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, focusCSV(t, "")))
	w.drainAt(15 * time.Second)
	conn, err := focusread.LoadConnection(w.secrets, SampleWorkspace, "conn-1")
	if err != nil {
		t.Fatal(err)
	}
	journal, err := os.ReadFile(filepath.Join(w.s.cfg.Data, focusConnJournalDir, focusConnJournalName+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	reads := w.focusRead(a, "").raw + w.focusRead(a, "/conn-1").raw
	for _, secret := range []string{conn.ExternalID, focusRole, focusBucket, "us-east-1"} {
		if bytes.Contains(journal, []byte(secret)) || strings.Contains(w.logs.String(), secret) || strings.Contains(reads, secret) {
			t.Errorf("%q leaked", secret)
		}
	}
	if strings.Contains(w.logs.String(), connAccount) || strings.Contains(reads, connAccount) {
		t.Error("the account reached logs or reads")
	}
	if !strings.Contains(w.logs.String(), `"msg":"focus_connection_checked"`) || !strings.Contains(w.logs.String(), `"account":"acct:`) {
		t.Errorf("logs %s", w.logs.String())
	}
}

func TestTheServerRefusesTheS3TransportUntilEgressApproval(t *testing.T) {
	w := newFocusWorld(t, false)
	if _, err := w.restartWith(func(c *Config) { c.Focus = FocusSettings{Secrets: w.secrets, Downloads: w.downloads} }); err == nil || !strings.Contains(err.Error(), "egress approval") {
		t.Fatalf("started without a source directory: %v", err)
	}
	if (FocusSettings{Secrets: w.secrets, Downloads: w.downloads}).configured() {
		t.Error("the job would run without a source directory")
	}
}

func TestFocusPartsRecoveryAndNewerDuplicateSurviveRestart(t *testing.T) {
	demo := setupDemo(t, SeedSample, true)
	demo.s.cfg.PersistDemo = true
	demo = demo.demoReady()
	t.Cleanup(func() { demo.s.Close() })
	dirs := demo.s.cfg.Focus
	w := focusWorld{world: demo, secrets: dirs.Secrets, downloads: dirs.Downloads, source: dirs.Source}
	expect(t, "register", w.registerFocus(t, w.as(AdminLogin), connAccount, "standalone", "account"), 200, "")
	w.initConnection(t, "conn-1")
	w.adoptFocusMapping(t)
	pack := func(data []byte, level int) []byte {
		var buf bytes.Buffer
		z, err := gzip.NewWriterLevel(&buf, level)
		w.must(err)
		_, err = z.Write(data)
		w.must(err)
		w.must(z.Close())
		return buf.Bytes()
	}
	raw := gunzip(t, focusCSV(t, ""))
	lines := bytes.Split(raw, []byte("\n"))
	part := func(price string, level int) []byte {
		return pack(bytes.ReplaceAll(bytes.Join(lines[:2], []byte("\n")), []byte("0.300001"), []byte(price)), level)
	}
	read := func(execution string, files ...[]byte) focusconn.Check {
		w.publishExport(t, focusObjects(t, focusPeriod, execution, 2, files...))
		w.drainAt(15 * time.Second)
		return w.lastCheck(t)
	}
	a, b := part("100", 0), part("30", 0)
	if c := read(focusExecOne, a, part("100", 1)); c.Outcome != focusconn.Held || len(w.connectionArtifacts()) != 0 {
		t.Fatalf("recompressed part %+v", c)
	}
	if c := read(focusExecTwo, a, []byte("damaged")); c.State != focusconn.Partial || len(w.connectionArtifacts()) != 0 {
		t.Fatalf("damaged %+v", c)
	}
	first := read(focusExecTwo, a, b)
	if first.Outcome != focusconn.Registered || first.Files[0].Artifact != first.Files[1].Artifact || first.AssembledSHA256 == "" || len(w.connectionArtifacts()) != 1 {
		t.Fatalf("retry %+v", first)
	}
	if c := read("20261119T000000Z-exec-0003", a, b); c.Outcome != focusconn.Duplicate {
		t.Fatalf("duplicate %+v", c)
	}
	w = focusWorld{world: w.restart(nil), secrets: w.secrets, downloads: w.downloads, source: w.source, logs: w.logs}
	if c := read("20261118T000000Z-exec-0004", a, part("50", 0)); c.Outcome != focusconn.Superseded || len(w.connectionArtifacts()) != 1 {
		t.Fatalf("stale %+v", c)
	}
	if c := read("20261120T000000Z-exec-0005", a, part("20", 0)); c.Outcome != focusconn.Registered || len(w.connectionArtifacts()) != 2 {
		t.Fatalf("correction %+v", c)
	}
	at := intake.Subject{WorkspaceID: SampleWorkspace, Provider: focusConnSampleSource, Scope: connAccount, Period: focusPeriod}
	published, err := w.s.chargeProducer.intake.Publish(at, 0)
	w.must(err)
	manifest, err := w.s.chargeProducer.intake.Manifest(at, published.Number)
	w.must(err)
	if manifest.Records != 2 || manifest.Sums["USD"] != "120" {
		t.Fatalf("latest %+v", manifest.Sums)
	}
}
