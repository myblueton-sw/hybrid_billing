package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func (f world) demoConnectionArtifacts() []intake.ArtifactView {
	var out []intake.ArtifactView
	for _, stored := range f.s.chargeProducer.intake.StoredArtifacts() {
		view, err := f.s.chargeProducer.intake.Artifact(stored.WorkspaceID, stored.ID)
		if err == nil && view.Spec.Uploader.Kind == intake.Connection {
			out = append(out, view)
		}
	}
	return out
}

func TestDemoLoadDrivesAFocusConnectionEndToEnd(t *testing.T) {
	f := setupDemo(t, SeedSample, true).demoReady()
	root := filepath.Clean(f.s.cfg.Data) + demoFocusSuffix
	want := FocusSettings{Secrets: filepath.Join(root, "secrets"), Downloads: filepath.Join(root, "downloads"), Source: filepath.Join(root, "source")}
	if f.s.cfg.Focus != want {
		t.Fatalf("derived %+v", f.s.cfg.Focus)
	}
	for _, dir := range []string{root, want.Secrets, want.Downloads, want.Source} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %v %v", dir, info, err)
		}
	}
	admin := f.as(AdminLogin)
	if got := f.demoLoadCall("POST", admin); got.status != http.StatusAccepted {
		t.Fatalf("start %d %s", got.status, got.raw)
	}
	v := f.demoLoadSettled()
	text, _ := json.Marshal(v)
	if v.State != demoLoadDone {
		t.Fatalf("the load ended %s", text)
	}
	for _, step := range []string{"connection: conn-1 registered from setup-1 by admin", "export: AWS Data Exports layout for 2026-11 and 2026-12", "163 rows",
		"check now: conn-1 requested by admin", "delivery: conn-1 revision 1 of aws:demo-export:2026-11 registered, 101 rows", "delivery: conn-1 revision 1 of aws:demo-export:2026-12 registered, 62 rows",
		"status receiving_data", "north-aws 111122223333 (AWS) 2026-12 via connection: 62 rows", "north-aws 111122223333 (AWS) 2026-10 via upload",
		"run focus-2026-12 closed by admin, counted", "charge binding: focus-2026-12-binding for sample-le-north 111122223333 (AWS)"} {
		if !strings.Contains(string(text), step) {
			t.Errorf("the steps lack %q: %s", step, text)
		}
	}
	if strings.Contains(string(text), "north-aws 111122223333 (AWS) 2026-12 via upload") || strings.Contains(string(text), `"status":"skip","text":"connection`) {
		t.Errorf("the load uploaded by hand: %s", text)
	}
	read := f.focusRead(admin, "/conn-1")
	latest, _ := read.body["latest_delivery"].(map[string]any)
	if read.status != 200 || read.body["status"] != focusconn.StatusReceiving || read.body["last_delivery_at"] == nil || latest == nil ||
		latest["period"] != "2026-12" || fmt.Sprint(latest["rows"]) != "62" || fmt.Sprint(latest["revision"]) != "1" {
		t.Fatalf("connection %s", read.raw)
	}
	manifest, err := os.ReadFile(filepath.Join(want.Source, "hb-demo", "demo-export", "metadata", "BILLING_PERIOD=2026-12", "demo-export-Manifest.json"))
	if err != nil || !strings.Contains(string(manifest), `"rowCount":62`) {
		t.Fatalf("manifest %s %v", manifest, err)
	}
	artifacts := f.demoConnectionArtifacts()
	if len(artifacts) != 2 {
		t.Fatalf("artifacts %+v", artifacts)
	}
	for _, a := range artifacts {
		if a.Spec.Subject.WorkspaceID != SampleWorkspace || (a.Spec.StatedRows != 62 && a.Spec.StatedRows != 101) || !slices.Contains(a.Spec.Evaluation, intake.EvaluationComputedTotals) ||
			a.Spec.StatedRows == 62 && a.Spec.ID != latest["artifact"] {
			t.Fatalf("artifact %+v", a.Spec)
		}
	}
	if standing, err := f.s.chargeProducer.normal.Standing(SampleWorkspace, "focus-2026-12"); err != nil || standing != normalize.Counted {
		t.Fatalf("standing %v %v", standing, err)
	}
	if spaces := f.s.focusConns.store.Workspaces(); !slices.Equal(spaces, []string{SampleWorkspace}) {
		t.Fatalf("connection workspaces %v", spaces)
	}
	seq := f.focusView(t, "conn-1").Seq
	again := f.demoLoadCall("POST", admin)
	if again.status != http.StatusAccepted || again.body["state"] != demoLoadDone {
		t.Fatalf("a second start %d %s", again.status, again.raw)
	}
	if view := f.focusView(t, "conn-1"); view.Seq != seq || len(f.demoConnectionArtifacts()) != 2 || len(f.s.focusConns.store.List(SampleWorkspace, f.s.clock())) != 1 {
		t.Fatalf("a second start changed the connection: %d", view.Seq)
	}
}

func TestDemoLoadUploadsByHandWhenNoReaderCanBeDerived(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	if err := os.WriteFile(filepath.Clean(f.s.cfg.Data)+demoFocusSuffix, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f = f.demoReady()
	if f.s.cfg.Focus != (FocusSettings{}) {
		t.Fatalf("derived %+v", f.s.cfg.Focus)
	}
	if got := f.demoLoadCall("POST", f.as(AdminLogin)); got.status != http.StatusAccepted {
		t.Fatalf("start %d %s", got.status, got.raw)
	}
	v := f.demoLoadSettled()
	text, _ := json.Marshal(v)
	if v.State != demoLoadDone || !strings.Contains(string(text), `"status":"skip","text":"connection: the derived FOCUS directories next to the data directory cannot be created, or one is a symbolic link, not owned by this user or open to other users; every file is uploaded by hand instead"`) ||
		!strings.Contains(string(text), "north-aws 111122223333 (AWS) 2026-12 via upload: 62 rows") || !strings.Contains(string(text), "charge binding: focus-2026-12-binding for sample-le-north 111122223333 (AWS)") {
		t.Fatalf("the load %s", text)
	}
	if len(f.demoConnectionArtifacts()) != 0 || len(f.s.focusConns.store.Workspaces()) != 0 {
		t.Fatal("a connection was made without a reader")
	}
}

func TestOnlyADemoStartWithoutFlagsDerivesFocusDirectories(t *testing.T) {
	plain := setupDemo(t, SeedSample, false).ready()
	if plain.s.cfg.Focus != (FocusSettings{}) {
		t.Fatalf("a sample start without demo grants derived %+v", plain.s.cfg.Focus)
	}
	if _, err := os.Lstat(filepath.Clean(plain.s.cfg.Data) + demoFocusSuffix); err == nil {
		t.Fatal("a sample start without demo grants created directories")
	}
	w := newFocusWorld(t, true)
	if w.s.cfg.Focus != (FocusSettings{Secrets: w.secrets, Downloads: w.downloads, Source: w.source}) {
		t.Fatalf("given flags were replaced: %+v", w.s.cfg.Focus)
	}
}

func TestDemoExportsStayInsideTheDemoConnection(t *testing.T) {
	w := newFocusWorld(t, true)
	a := w.as(AdminLogin)
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	good := demoload.Delivery{Connection: "conn-1", Account: connAccount, RoleARN: focusRole, Bucket: focusBucket, Region: "us-east-1", Prefix: "hb-demo", Export: "demo-export",
		Objects: map[string][]byte{"hb-demo/demo-export/metadata/BILLING_PERIOD=2026-12/demo-export-Manifest.json": []byte("{}")}}
	for name, change := range map[string]func(*demoload.Delivery){
		"unknown connection": func(d *demoload.Delivery) { d.Connection = "conn-9" },
		"another account":    func(d *demoload.Delivery) { d.Account = "444455556666" },
		"outside the export": func(d *demoload.Delivery) { d.Objects = map[string][]byte{"other/x.json": nil} },
		"a parent segment":   func(d *demoload.Delivery) { d.Objects = map[string][]byte{"hb-demo/demo-export/../../x.json": nil} },
	} {
		d := good
		change(&d)
		if err := w.s.deliverDemoExport(d); err == nil {
			t.Errorf("%s was written", name)
		}
	}
	if entries, _ := os.ReadDir(w.source); len(entries) != 0 {
		t.Fatalf("a refused export wrote %d entries", len(entries))
	}
	if err := w.s.deliverDemoExport(good); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(w.source, "hb-demo", "demo-export", "metadata", "BILLING_PERIOD=2026-12", "demo-export-Manifest.json")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(w.secrets, SampleWorkspace, "conn-1.json")); err != nil {
		t.Fatal(err)
	}
}

func TestSampleCheckNowAlsoReadsTheNextMonth(t *testing.T) {
	w := newFocusWorld(t, true)
	at := time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC)
	d := focusconn.Due{Connection: focusconn.Connection{Provider: focusConnSampleSource}, Periods: []string{"2026-11", "2026-12"}, Trigger: focusconn.TriggerCheckNow, At: at}
	if got := w.s.focusPeriods(d); !slices.Equal(got, []string{"2027-01", "2026-11", "2026-12"}) {
		t.Fatalf("check now %v", got)
	}
	d.Trigger = focusconn.TriggerPoll
	if got := w.s.focusPeriods(d); !slices.Equal(got, d.Periods) {
		t.Fatalf("poll %v", got)
	}
	d.Trigger, d.Connection.Provider = focusconn.TriggerCheckNow, "aws"
	if got := w.s.focusPeriods(d); !slices.Equal(got, d.Periods) {
		t.Fatalf("another provider %v", got)
	}
}

func TestADemoStartInsideAWorkTreeCreatesNoFocusDirectories(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	if err := os.Mkdir(filepath.Join(filepath.Dir(f.s.cfg.Data), ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	f = f.demoReady()
	if _, err := os.Lstat(filepath.Clean(f.s.cfg.Data) + demoFocusSuffix); err == nil || f.s.cfg.Focus != (FocusSettings{}) || !strings.Contains(f.s.demoFocusRefused, "Git work tree") {
		t.Fatalf("derived %+v, %q", f.s.cfg.Focus, f.s.demoFocusRefused)
	}
}

func TestReusedDerivedDirectoriesMustBePrivateRealDirectories(t *testing.T) {
	openDirectory := func(t *testing.T, path string) {
		t.Helper()
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, prepare := range map[string]func(t *testing.T, root string){
		"an open root": func(t *testing.T, root string) {
			openDirectory(t, root)
		},
		"an open source": func(t *testing.T, root string) {
			if err := os.Mkdir(root, 0o700); err != nil {
				t.Fatal(err)
			}
			openDirectory(t, filepath.Join(root, "source"))
		},
		"a linked secrets": func(t *testing.T, root string) {
			if err := os.Mkdir(root, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), filepath.Join(root, "secrets")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := setupDemo(t, SeedSample, true)
			prepare(t, filepath.Clean(f.s.cfg.Data)+demoFocusSuffix)
			f = f.demoReady()
			if f.s.cfg.Focus != (FocusSettings{}) || !strings.Contains(f.s.demoFocusRefused, "symbolic link") {
				t.Fatalf("derived %+v, %q", f.s.cfg.Focus, f.s.demoFocusRefused)
			}
		})
	}
}

func TestDemoExportsRefuseALinkedSourcePath(t *testing.T) {
	w := newFocusWorld(t, true)
	expect(t, "register", w.registerFocus(t, w.as(AdminLogin), connAccount, "standalone", "account"), 200, "")
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(w.source, "hb-demo")); err != nil {
		t.Fatal(err)
	}
	d := demoload.Delivery{Connection: "conn-1", Account: connAccount, RoleARN: focusRole, Bucket: focusBucket, Region: "us-east-1", Prefix: "hb-demo", Export: "demo-export",
		Objects: map[string][]byte{"hb-demo/demo-export/metadata/BILLING_PERIOD=2026-12/demo-export-Manifest.json": []byte("{}")}}
	if err := w.s.deliverDemoExport(d); err == nil {
		t.Fatal("an export was written through a symbolic link")
	}
	if entries, _ := os.ReadDir(elsewhere); len(entries) != 0 {
		t.Fatalf("the link target holds %d entries", len(entries))
	}
}
