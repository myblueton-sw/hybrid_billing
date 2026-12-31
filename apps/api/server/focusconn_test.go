package server

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const (
	connAccount   = "111122223333"
	focusBucket   = "synthetic-export-bucket"
	focusPrefix   = "focus"
	focusExportID = "demo-export"
	focusPeriod   = "2026-11"
	focusRole     = "arn:aws:iam::111122223333:role/hb-focus-reader"
)

type focusWorld struct {
	world
	secrets, downloads, source string
	logs                       *bytes.Buffer
}

func newFocusWorld(t *testing.T, configured bool) focusWorld {
	t.Helper()
	w := focusWorld{secrets: t.TempDir(), downloads: t.TempDir(), source: t.TempDir(), logs: &bytes.Buffer{}}
	for _, dir := range []string{w.secrets, w.downloads, w.source} {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	w.world = setupWith(t, func(c *Config) {
		c.Log = slog.New(slog.NewJSONHandler(w.logs, nil))
		if configured {
			c.Focus = FocusSettings{Secrets: w.secrets, Downloads: w.downloads, Source: w.source}
		}
	})
	t.Cleanup(func() { w.s.Close() })
	return w
}

func (f world) focusCommand(a actor, kind, target string, fields map[string]string) reply {
	f.t.Helper()
	return f.setupCommand(a, kind, target, fields)
}

func (f world) focusRead(a actor, path string) reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/onboarding/connections"+path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func (f world) recipeSetup(t *testing.T, a actor, account, kind, scope string) (string, string) {
	t.Helper()
	got := f.setupCommand(a, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": "Billed export " + account[8:]})
	if got.status != 200 {
		t.Fatalf("start %s", got.raw)
	}
	id, seq := setupFields(got)["setup"].(string), setupFields(got)["seq"].(string)
	for _, step := range []map[string]string{{"question": "aws.payer", "option": "direct"}, {"question": "aws.kind", "option": kind},
		{"values": `{"aws_account_id":"` + account + `"}`}, {"question": "aws.scope", "option": scope}, {"question": "aws.basis", "option": "billed"},
		{"question": "aws.destination", "option": "existing_bucket"}, {"question": "aws.kms", "option": "sse_s3"}} {
		step["expected"] = seq
		got = f.setupCommand(a, setupAnswerKind, id, step)
		if got.status != 200 {
			t.Fatalf("answer %v %s", step, got.raw)
		}
		seq = setupFields(got)["seq"].(string)
	}
	return id, seq
}

func (f world) registerFocus(t *testing.T, a actor, account, kind, scope string) reply {
	t.Helper()
	id, seq := f.recipeSetup(t, a, account, kind, scope)
	return f.focusCommand(a, focusConnRegisterKind, id, map[string]string{"expected": seq})
}

func (w focusWorld) initConnection(t *testing.T, connection string) {
	t.Helper()
	if _, err := focusread.Init(focusread.InitRequest{Secrets: w.secrets, Workspace: SampleWorkspace, Connection: connection,
		Location: focusread.Connection{RoleARN: focusRole, Bucket: focusBucket, Region: "us-east-1", Prefix: focusPrefix, Export: focusExportID}}); err != nil {
		t.Fatal(err)
	}
}

func focusCSV(t *testing.T, extra string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "focus", "demo-1.2-2027-01.csv"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "synthetic-account-a", connAccount)
	text = strings.ReplaceAll(text, "2027-01-", "2026-11-")
	text = strings.ReplaceAll(text, "2027-02-", "2026-12-")
	text += extra
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func focusObjects(t *testing.T, period, execution string, rowCount int, files ...[]byte) map[string][]byte {
	t.Helper()
	metadata := strings.Join([]string{focusPrefix, focusExportID, "metadata", "BILLING_PERIOD=" + period, focusExportID + "-Manifest.json"}, "/")
	data := strings.Join([]string{focusPrefix, focusExportID, "data", "BILLING_PERIOD=" + period, execution}, "/") + "/"
	objects := map[string][]byte{}
	var uris []string
	for i, body := range files {
		key := data + fmt.Sprintf("%s-%05d.csv.gz", focusExportID, i+1)
		objects[key] = body
		uris = append(uris, "s3://"+focusBucket+"/"+key)
	}
	manifest, err := json.Marshal(map[string]any{"executionId": execution, "exportArn": "arn:aws:bcm-data-exports:us-east-1:" + connAccount + ":export/" + focusExportID + "-0000",
		"dataFiles": uris, "additionalInfo": map[string]any{"rowCount": rowCount}})
	if err != nil {
		t.Fatal(err)
	}
	objects[metadata] = manifest
	return objects
}

func (w focusWorld) publishExport(t *testing.T, objects map[string][]byte) {
	t.Helper()
	if err := os.RemoveAll(filepath.Join(w.source, focusPrefix)); err != nil {
		t.Fatal(err)
	}
	for key, data := range objects {
		target := filepath.Join(w.source, filepath.FromSlash(key))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func (f world) adoptFocusMapping(t *testing.T) {
	t.Helper()
	declared := f.run(f.as(AdminLogin), nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": focusConnSampleSource, "source_version": focusExport, "expected": "0"})
	if declared.status != http.StatusOK {
		t.Fatalf("declare %s", declared.raw)
	}
	adoption := map[string]string{"provider": focusConnSampleSource, "source_version": focusExport, "revision": "1"}
	expect(t, "propose", f.run(f.as(AdminLogin), nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	expect(t, "approve", f.run(f.as(Admin2Login), nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusOK, "")
}

func (f world) focusView(t *testing.T, id string) focusconn.View {
	t.Helper()
	f.s.domain.RLock()
	defer f.s.domain.RUnlock()
	view, ok := f.s.focusConns.store.Get(SampleWorkspace, id, f.s.clock())
	if !ok {
		t.Fatalf("no connection %s", id)
	}
	return view
}

func (f world) drainAt(d time.Duration) int {
	f.advance(d)
	return f.s.drainFocusConns()
}

func TestFocusConnectionRegistersFromAReachedRecipe(t *testing.T) {
	w := newFocusWorld(t, false)
	a := w.as(AdminLogin)
	id, seq := w.recipeSetup(t, a, connAccount, "standalone", "account")
	expect(t, "a stale setup", w.focusCommand(a, focusConnRegisterKind, id, map[string]string{"expected": "1"}), 409, string(commands.ApprovalStale))
	got := w.focusCommand(a, focusConnRegisterKind, id, map[string]string{"expected": seq})
	fields := setupFields(got)
	if got.status != 200 || fields["connection"] != "conn-1" || fields["grain"] != "month" || fields["window_start"] != "2026-11" || fields["domain_count"] != "1" ||
		fields["lateness_seconds"] != "604800" || fields["replacement_limit"] != "100" || fields["status"] != focusconn.StatusWaiting ||
		fields["credential"] != focusread.CredentialRef(SampleWorkspace, "conn-1") {
		t.Fatalf("register %d %s", got.status, got.raw)
	}
	list := w.focusRead(a, "")
	rows, _ := list.body["connections"].([]any)
	if list.status != 200 || len(rows) != 1 {
		t.Fatalf("list %s", list.raw)
	}
	row := rows[0].(map[string]any)
	if row["account_last4"] != "••3333" || row["scope"] != "account" || row["window"].(map[string]any)["end"] != nil || row["reader_configured"] != false ||
		row["next_check_at"] != nil || row["provider"] != focusConnSampleSource || strings.Contains(list.raw, connAccount) {
		t.Errorf("row %s", list.raw)
	}
	detail := w.focusRead(a, "/conn-1")
	if detail.status != 200 || detail.body["id"] != "conn-1" || len(detail.body["checks"].([]any)) != 0 || strings.Contains(detail.raw, connAccount) {
		t.Errorf("detail %s", detail.raw)
	}
	expect(t, "an unknown connection", w.focusRead(a, "/conn-9"), 404, string(commands.UnsupportedCommand))
	expect(t, "check now without a reader", w.focusCommand(a, focusConnCheckKind, "conn-1", map[string]string{}), 422, string(commands.PrerequisiteFailed))
	open := w.setupCommand(a, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": "Unfinished"})
	unfinished := setupFields(open)["setup"].(string)
	expect(t, "a setup before its recipe", w.focusCommand(a, focusConnRegisterKind, unfinished, map[string]string{"expected": "1"}), 422, string(commands.InvalidStage))
	expect(t, "a missing setup", w.focusCommand(a, focusConnRegisterKind, "setup-99", map[string]string{"expected": "1"}), 403, string(commands.PermissionDenied))
	expect(t, "a missing connection", w.focusCommand(a, focusConnCheckKind, "conn-9", map[string]string{}), 403, string(commands.PermissionDenied))
}

func TestFocusConnectionRefusesAnOverlappingScope(t *testing.T) {
	w := newFocusWorld(t, false)
	a := w.as(AdminLogin)
	expect(t, "first", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	same := w.registerFocus(t, a, connAccount, "management", "organization")
	if same.status != 422 || same.body["code"] != string(commands.PrerequisiteFailed) || fmt.Sprint(same.body["fields"]) != "[overlap_same_account]" {
		t.Errorf("same account %s", same.raw)
	}
	org := w.registerFocus(t, a, "444455556666", "management", "organization")
	if org.status != 422 || fmt.Sprint(org.body["fields"]) != "[overlap_organization_scope]" {
		t.Errorf("organization %s", org.raw)
	}
	expect(t, "another account", w.registerFocus(t, a, "777788889999", "standalone", "account"), 200, "")
}

func TestFocusConnectionsAreBoundToTheirWorkspace(t *testing.T) {
	w := newFocusWorld(t, false)
	a := w.as(AdminLogin)
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	for _, kind := range []string{focusConnRegisterKind, focusConnCheckKind} {
		h := focusConnHandler{s: w.s, kind: kind}
		for _, target := range []string{"setup-1", "conn-1"} {
			if _, res := h.Resolve("elsewhere", target); res != commands.NotFound {
				t.Errorf("%s %s in another workspace %v", kind, target, res)
			}
		}
	}
	w.s.domain.Lock()
	if _, ok := w.s.focusConns.store.Get("elsewhere", "conn-1", w.s.clock()); ok || len(w.s.focusConns.store.List("elsewhere", w.s.clock())) != 0 {
		t.Error("another workspace reads the connection")
	}
	if w.s.registeredConnection("elsewhere", intake.Actor{ID: "conn-1", Kind: intake.Connection}, SampleAdmin) {
		t.Error("another workspace sees the registrant")
	}
	w.s.domain.Unlock()
	w.setPassword(MemberLogin, pw)
	expect(t, "a member", w.focusRead(w.as(MemberLogin), ""), 403, string(commands.PermissionDenied))
}

func TestFocusConnectionsReplayAfterRestart(t *testing.T) {
	w := newFocusWorld(t, true)
	a := w.as(AdminLogin)
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	w.initConnection(t, "conn-1")
	w.adoptFocusMapping(t)
	w.publishExport(t, focusObjects(t, focusPeriod, "20261116T000000Z-exec-0001", 3, focusCSV(t, "")))
	if w.drainAt(15*time.Second) != 1 {
		t.Fatal("no check")
	}
	before := w.focusView(t, "conn-1")
	if len(before.Revisions) != 1 {
		t.Fatalf("%+v", before)
	}
	again := focusWorld{world: w.restart(nil), secrets: w.secrets, downloads: w.downloads, source: w.source, logs: w.logs}
	after := again.focusView(t, "conn-1")
	if after.Seq != before.Seq || len(after.Revisions) != 1 || after.Revisions[0].Artifact != before.Revisions[0].Artifact || after.Status != focusconn.StatusReceiving ||
		after.Connection.WindowStart != before.Connection.WindowStart || !after.LastDelivery.Equal(before.LastDelivery) {
		t.Fatalf("after restart %+v", after)
	}
	b := again.as(AdminLogin)
	dup := again.registerFocus(t, b, connAccount, "standalone", "account")
	if dup.status != 422 || fmt.Sprint(dup.body["fields"]) != "[overlap_same_account]" {
		t.Errorf("overlap after restart %s", dup.raw)
	}
	journal, err := os.ReadFile(filepath.Join(again.s.cfg.Data, focusConnJournalDir, focusConnJournalName+".jsonl"))
	if err != nil || !bytes.Contains(journal, []byte(`"kind":"register"`)) || !bytes.Contains(journal, []byte(`"outcome":"registered"`)) {
		t.Errorf("journal %v", err)
	}
}

func TestStartRefusesFocusDirectoriesInsideTheDataDirectory(t *testing.T) {
	w := newFocusWorld(t, false)
	inside := filepath.Join(w.s.cfg.Data, "secrets")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := w.restartWith(func(c *Config) { c.Focus = FocusSettings{Secrets: inside, Downloads: w.downloads, Source: w.source} }); err == nil {
		t.Error("secrets inside the data directory")
	}
	if _, err := w.restartWith(func(c *Config) { c.Focus = FocusSettings{Secrets: w.secrets} }); err == nil {
		t.Error("secrets without downloads")
	}
}

func TestFocusConnectionOpenAPIEntriesAreAdditive(t *testing.T) {
	w := newFocusWorld(t, false)
	doc, err := w.s.Document()
	w.must(err)
	var listed map[string]any
	w.must(json.Unmarshal(doc, &listed))
	reads := listed["x-reads"].(map[string]any)
	for route := range focusConnReadPaths() {
		entry, ok := reads[route].(map[string]any)
		if !ok || entry["get"].(map[string]any)["x-additive"] != true || !strings.Contains(fmt.Sprint(entry), "another workspace's connection answers 404") {
			t.Errorf("read %s %v", route, entry)
		}
	}
	paths := listed["paths"].(map[string]any)
	for _, id := range []string{setupCommand + focusConnRegisterKind, setupCommand + focusConnCheckKind} {
		if _, ok := paths["/commands/"+id]; !ok {
			t.Errorf("command %s is not documented", id)
		}
	}
}
