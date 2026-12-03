package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func errOf[T any](_ T, err error) error { return err }

func errOf3[A, B any](_ A, _ B, err error) error { return err }

func linkedDocuments(t *testing.T, f world) *documentFixture {
	return &documentFixture{t: t, f: f, subject: intake.Subject{WorkspaceID: SampleWorkspace, Provider: "aws", Scope: "acct-1", Period: "2026-10", Purpose: intake.PurposeDocument}}
}

func (d *documentFixture) publishRevision(id string, revision int) {
	d.t.Helper()
	d.add(id+"-doc", "inv-1", uint64(revision), "aws", "10", documentRecord("total", "10", intake.EntryTotal), documentRecord("line", "10", intake.EntryLine))
}

func (d *documentFixture) openLinked(id string, revision int) error {
	d.t.Helper()
	d.publishRevision(id, revision)
	_, err := d.f.s.reconciliation.OpenDocument(documentRun(id, "aws", "inv-1", revision), "2026-10")
	return err
}

func reconcileSnapshot(t *testing.T, r *reconcile.Registry, ids ...string) string {
	t.Helper()
	active, err := r.ActiveProfile()
	if err != nil {
		t.Fatal(err)
	}
	out := fmt.Sprintf("%+v", active)
	for _, id := range ids {
		view, err := r.Run(SampleWorkspace, id)
		if err != nil {
			t.Fatal(id, err)
		}
		link, err := r.RunDocument(SampleWorkspace, id)
		if err != nil {
			t.Fatal(id, err)
		}
		version, err := r.RunProfile(SampleWorkspace, id)
		if err != nil {
			t.Fatal(id, err)
		}
		out += fmt.Sprintf("\n%+v %+v %d", view, *link, version)
	}
	return out
}

func reconcileRecords(t *testing.T, dir string) []reconcile.Op {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, reconcileJournalDir), Name: reconcileJournalName, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	ops, err := readReconcileJournal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

func TestTheReconcileJournalKeepsRunsAndTheProfileAcrossRestarts(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	r := f.s.reconciliation
	if r == nil {
		t.Fatal("no reconciliation registry")
	}
	if _, err := f.s.inputReviews.basis.Run(SampleWorkspace, "anything"); !errors.Is(err, reconcile.ErrNotFound) {
		t.Fatal(err)
	}
	d := linkedDocuments(t, f)
	f.must(d.openLinked("doc-1", 1))
	changed := reconcile.DefaultProfile()
	changed.Bases = []reconcile.Basis{reconcile.IndependentPrice}
	proposed, err := r.ProposeProfile(1, changed, "alice")
	f.must(err)
	if _, err := r.ApproveProfile(proposed.Version, changed.Bases, "alice", func(string) bool { return true }); !errors.Is(err, reconcile.ErrRejected) {
		t.Fatalf("self-approval: %v", err)
	}
	f.must(errOf(r.ApproveProfile(proposed.Version, changed.Bases, "bob", func(string) bool { return true })))
	if err := d.openLinked("doc-2", 2); !errors.Is(err, reconcile.ErrScopeUndetermined) {
		t.Fatalf("a basis outside the active profile: %v", err)
	}
	changed.Bases = []reconcile.Basis{reconcile.ProviderDocument}
	again, err := r.ProposeProfile(2, changed, "alice")
	f.must(err)
	f.must(errOf(r.ApproveProfile(again.Version, changed.Bases, "bob", func(string) bool { return true })))
	_, err = r.OpenDocument(documentRun("doc-2", "aws", "inv-1", 2), "2026-10")
	f.must(err)
	want := reconcileSnapshot(t, r, "doc-1", "doc-2")
	f.must(f.s.Close())
	for restart := 1; restart <= 2; restart++ {
		g := setupWith(t, func(c *Config) { c.Data = dir })
		if got := reconcileSnapshot(t, g.s.reconciliation, "doc-1", "doc-2"); got != want {
			t.Fatalf("restart %d:\n%s\n---\n%s", restart, want, got)
		}
		for id, allowed := range map[string]map[string]bool{
			"doc-1": {reconcile.NotClosed: true, reconcile.Superseded: true, reconcile.InputsUnavailable: true},
			"doc-2": {reconcile.NotClosed: true, reconcile.InputsUnavailable: true},
		} {
			ready, err := g.s.reconciliation.Readiness(SampleWorkspace, id)
			if err != nil {
				t.Fatal(id, err)
			}
			for _, reason := range ready.Reasons {
				if !allowed[reason] {
					t.Fatalf("restart %d: %s gained the reason %s: %v", restart, id, reason, ready.Reasons)
				}
			}
		}
		if number, err := g.s.reconciliation.RunProfile(SampleWorkspace, "doc-1"); err != nil || number != 1 {
			t.Fatalf("restart %d: the run left its profile version: %d %v", restart, number, err)
		}
		if _, err := g.s.reconciliation.Run("elsewhere", "doc-1"); !errors.Is(err, reconcile.ErrNotFound) {
			t.Fatal("another workspace sees the run", err)
		}
		f.must(g.s.Close())
	}
	ops := reconcileRecords(t, dir)
	if len(ops) != 8 || ops[0].Kind != reconcile.OpSettings || ops[1].Kind != reconcile.OpProfileInstall || ops[0].Settings.Profile != f.s.chargeProducer.profileSpec || ops[7].Version != 3 ||
		ops[2].Document == nil || ops[7].Document == nil {
		t.Fatalf("records after two unchanged restarts: %+v", ops)
	}
}

func damageReconcileJournal(t *testing.T, dir string, damage func([]byte) []byte) {
	t.Helper()
	path := filepath.Join(dir, reconcileJournalDir, reconcileJournalName+".jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, damage(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func startReconcile(t *testing.T, dir string, change func(*Config)) error {
	t.Helper()
	cfg := Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedSample, Passwords: fastPasswords(), Identity: IdentityLimits()}
	if change != nil {
		change(&cfg)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	return s.Start()
}

func TestADamagedOrUnreplayableReconcileJournalStopsTheStart(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"a flipped byte": func(t *testing.T, dir string) {
			damageReconcileJournal(t, dir, func(data []byte) []byte {
				data[len(data)/2] ^= 0x20
				return data
			})
		},
		"a cut tail": func(t *testing.T, dir string) {
			damageReconcileJournal(t, dir, func(data []byte) []byte { return data[:len(data)-5] })
		},
		"an unknown record kind": func(t *testing.T, dir string) {
			appendReconcile(t, dir, "other", map[string]string{"kind": "open"})
		},
		"an unknown field": func(t *testing.T, dir string) {
			appendReconcile(t, dir, recordOp, map[string]any{"kind": "close", "at": start, "workspace": SampleWorkspace, "id": "doc-1", "extra": 1})
		},
		"an unknown operation": func(t *testing.T, dir string) {
			appendReconcile(t, dir, recordOp, reconcile.Op{Kind: "rewrite", At: start, Workspace: SampleWorkspace, ID: "doc-1"})
		},
		"a record that does not replay": func(t *testing.T, dir string) {
			appendReconcile(t, dir, recordOp, reconcile.Op{Kind: reconcile.OpClose, At: start, Workspace: SampleWorkspace, ID: "missing"})
		},
	}
	for name, damage := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(c *Config) { c.Data = dir })
		f.must(linkedDocuments(t, f).openLinked("doc-1", 1))
		f.must(f.s.Close())
		damage(t, dir)
		if err := startReconcile(t, dir, nil); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func appendReconcile(t *testing.T, dir, kind string, body any) {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, reconcileJournalDir), Name: reconcileJournalName, MaxBytes: 1 << 20})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	if err := journal.Append(kind, body); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileSettingsChangesBetweenRestarts(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	d := linkedDocuments(t, f)
	for index := 0; index < 11; index++ {
		f.must(d.openLinked(fmt.Sprintf("doc-%d", index), index+1))
	}
	f.must(f.s.Close())
	lowered := func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.ReconcileRuns = 10
	}
	if err := startReconcile(t, dir, lowered); !errors.Is(err, ErrConfig) {
		t.Fatalf("a run limit below what is stored: %v", err)
	}
	raised := func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.ReconcileRuns = 2000
	}
	if err := startReconcile(t, dir, raised); err != nil {
		t.Fatal(err)
	}
	ops := reconcileRecords(t, dir)
	if last := ops[len(ops)-1]; last.Kind != reconcile.OpSettings || last.Settings.Limits.Runs != 2000 {
		t.Fatalf("the changed settings were not recorded: %+v", last)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	if view, err := g.s.reconciliation.Current(SampleWorkspace, "aws", "acct-1", "inv-1"); err != nil || view.Revision != 11 {
		t.Fatalf("%+v %v", view, err)
	}
	f.must(g.s.Close())
}

func TestAFailedReconcileWriteStopsTheRegistry(t *testing.T) {
	f := setupWith(t, func(c *Config) {})
	r := f.s.reconciliation
	d := linkedDocuments(t, f)
	f.must(d.openLinked("doc-1", 1))
	d.publishRevision("doc-2", 2)
	f.must(f.s.reconcileJournal.Close())
	if _, err := r.OpenDocument(documentRun("doc-2", "aws", "inv-1", 2), "2026-10"); !errors.Is(err, reconcile.ErrJournal) || !r.Failed() {
		t.Fatalf("a write after the journal failed: %v", err)
	}
	for index, err := range []error{errOf(r.Run(SampleWorkspace, "doc-1")), errOf(r.Readiness(SampleWorkspace, "doc-1")), errOf(r.ActiveProfile())} {
		if !errors.Is(err, reconcile.ErrJournal) {
			t.Errorf("read %d after a failed write: %v", index, err)
		}
	}
	f.s.reconcileJournal = nil
}
