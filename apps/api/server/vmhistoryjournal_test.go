package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

var vmCreated = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

func vmWindow(hour int) vmhistory.Window {
	w := vmhistory.Window{ID: fmt.Sprintf("samples-%02d", hour), Collection: "col-1", Artifact: "art-1"}
	var samples []vmhistory.Sample
	for slot := 1; slot <= 12; slot++ {
		at := vmCreated.Add(time.Duration(hour)*time.Hour + time.Duration(slot)*300*time.Second)
		samples = append(samples, vmhistory.Sample{At: at.Unix(), Value: fmt.Sprint(1000 + slot), Generation: 1, Revision: 1, Record: slot})
	}
	if hour == 0 {
		w.Facts = append(w.Facts, vmhistory.Fact{Asset: &vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: vmCreated, Revision: 1}},
			vmhistory.Fact{Record: 1, Counter: &vmhistory.Counter{ID: "e", Asset: "h", Unit: "J", MaxGap: 900, Quantity: vmhistory.QuantityEnergy, Kind: vmhistory.KindInterval, Role: vmhistory.RolePrimary, Interval: 300}})
	}
	return vmhistory.Window{ID: w.ID, Collection: w.Collection, Artifact: w.Artifact, Facts: append(w.Facts, vmhistory.Fact{Series: &vmhistory.Series{Counter: "e", Samples: samples}})}
}

func vmHistoryRecords(t *testing.T, dir string) []vmhistory.Op {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, vmHistoryJournalDir), Name: vmHistoryJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	ops, err := readVMHistoryJournal(entries)
	if err != nil {
		t.Fatal(err)
	}
	return ops
}

func vmReadingsOf(t *testing.T, r *vmhistory.Registry) string {
	t.Helper()
	page, err := r.Readings(SampleWorkspace, "vc-1", "e", time.Time{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	held, err := r.Held(SampleWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%+v %+v", page, held)
}

func TestTheVMHistoryRecordBoundIsHalfAJournalLine(t *testing.T) {
	if vmhistory.RecordBound != appendjournal.MaxLine/2 || vmhistory.RecordFrame >= vmhistory.RecordBound {
		t.Fatalf("%d %d", vmhistory.RecordBound, vmhistory.RecordFrame)
	}
}

func TestTheVMHistoryJournalOpensAtStartAndReplaysAcrossRestarts(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	book := f.s.vmHistory
	if book == nil {
		t.Fatal("no vm history registry")
	}
	if info, err := os.Stat(filepath.Join(dir, vmHistoryJournalDir, vmHistoryJournalName+".jsonl")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	for hour := 0; hour < 3; hour++ {
		if changed, err := book.registry.ApplyWindow(SampleWorkspace, "vc-1", vmWindow(hour)); err != nil || changed == 0 {
			t.Fatalf("hour %d: %d %v", hour, changed, err)
		}
	}
	capacity := f.s.vmHistoryCapacityRead()
	if !capacity.JournalMeasured || capacity.JournalBytes != book.journal.Size() || capacity.JournalBytes == 0 || capacity.HeldReadings != 36 || capacity.Workspaces != 1 || capacity.HeldReadingBytes != 36*vmReadingMemoryBytes {
		t.Fatalf("%+v", capacity)
	}
	want := vmReadingsOf(t, book.registry)
	f.must(f.s.Close())
	for restart := 1; restart <= 2; restart++ {
		g := setupWith(t, func(c *Config) { c.Data = dir })
		if got := vmReadingsOf(t, g.s.vmHistory.registry); got != want {
			t.Fatalf("restart %d:\n%s\n---\n%s", restart, want, got)
		}
		if profile, err := g.s.vmHistory.registry.ActiveProfile(); err != nil || profile.Version != 1 || !profile.Installed {
			t.Fatalf("%+v %v", profile, err)
		}
		f.must(g.s.Close())
	}
	ops := vmHistoryRecords(t, dir)
	if len(ops) != 2+1+3*2 || ops[0].Kind != vmhistory.OpSettings || ops[1].Kind != vmhistory.OpProfileInstall || ops[2].Kind != vmhistory.OpAdmit || ops[len(ops)-1].Kind != vmhistory.OpWindowApplied {
		t.Fatalf("records after two unchanged restarts: %d %+v", len(ops), ops[:3])
	}
	if ops[0].Settings.JournalBytes != 2112*mib || ops[0].Settings.WorkspaceBytes != 1056*mib || ops[0].Settings.Limits.Batch != 2000 {
		t.Fatalf("%+v", ops[0].Settings)
	}
	h := setupWith(t, func(c *Config) { c.Data = dir; c.Access = DefaultAccessSettings(); c.Access.VMReadings = 5000 })
	if got := vmReadingsOf(t, h.s.vmHistory.registry); got != want {
		t.Fatalf("a changed setting:\n%s\n---\n%s", want, got)
	}
	f.must(h.s.Close())
	if ops := vmHistoryRecords(t, dir); ops[len(ops)-1].Kind != vmhistory.OpSettings || ops[len(ops)-1].Settings.Limits.Readings != 5000 {
		t.Fatalf("a changed setting is recorded: %+v", ops[len(ops)-1])
	}
}

func appendVMHistory(t *testing.T, dir, kind string, body any) {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, vmHistoryJournalDir), Name: vmHistoryJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	if err := journal.Append(kind, body); err != nil {
		t.Fatal(err)
	}
}

func TestADamagedOrUnreplayableVMHistoryJournalStopsTheStart(t *testing.T) {
	path := func(dir string) string { return filepath.Join(dir, vmHistoryJournalDir, vmHistoryJournalName+".jsonl") }
	cases := map[string]func(t *testing.T, dir string){
		"a flipped byte": func(t *testing.T, dir string) {
			data, err := os.ReadFile(path(dir))
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)/2] ^= 0x20
			if err := os.WriteFile(path(dir), data, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"a cut tail": func(t *testing.T, dir string) {
			data, err := os.ReadFile(path(dir))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path(dir), data[:len(data)-5], 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"an unknown record kind": func(t *testing.T, dir string) { appendVMHistory(t, dir, "other", map[string]string{"kind": "asset"}) },
		"an unknown field": func(t *testing.T, dir string) {
			appendVMHistory(t, dir, recordOp, map[string]any{"kind": "span_void", "at": start, "workspace": SampleWorkspace, "source": "vc-1", "id": "s", "void": "operator", "extra": 1})
		},
		"a record that does not replay": func(t *testing.T, dir string) {
			appendVMHistory(t, dir, recordOp, vmhistory.Op{Kind: vmhistory.OpCounterVoid, At: start, Workspace: SampleWorkspace, Source: "vc-1", ID: "missing", Void: vmhistory.ByOperator})
		},
		"a window marker without its records": func(t *testing.T, dir string) {
			appendVMHistory(t, dir, recordOp, vmhistory.Op{Kind: vmhistory.OpWindowApplied, At: start, Workspace: SampleWorkspace, Source: "vc-1", Window: &vmhistory.Window{ID: "w", Parts: 1, Count: 1}})
		},
		"settings that no longer hold the state": func(t *testing.T, dir string) {
			appendVMHistory(t, dir, recordOp, vmhistory.Op{Kind: vmhistory.OpSettings, At: start, Settings: &vmhistory.Settings{Limits: alterLimits(func(l *vmhistory.Limits) { l.Readings = 1 }), JournalBytes: 1, WorkspaceBytes: 1}})
		},
	}
	for name, damage := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(c *Config) { c.Data = dir })
		if _, err := f.s.vmHistory.registry.ApplyWindow(SampleWorkspace, "vc-1", vmWindow(0)); err != nil {
			t.Fatal(err)
		}
		f.must(f.s.Close())
		damage(t, dir)
		err := startReconcile(t, dir, nil)
		if name == "settings that no longer hold the state" {
			if err != nil {
				t.Fatalf("%s: the current settings replace the recorded ones: %v", name, err)
			}
			continue
		}
		if !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	if _, err := f.s.vmHistory.registry.ApplyWindow(SampleWorkspace, "vc-1", vmWindow(0)); err != nil {
		t.Fatal(err)
	}
	f.must(f.s.Close())
	if err := startReconcile(t, dir, func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.VMReadings = 1000
		c.Access.VMCounters = 2
	}); err != nil {
		t.Fatalf("settings that still hold the state: %v", err)
	}
	if err := startReconcile(t, dir, func(c *Config) { c.Access = DefaultAccessSettings(); c.Access.VMMaxGapSeconds = 600 }); !errors.Is(err, ErrConfig) {
		t.Fatalf("a longest gap below a stored counter: %v", err)
	}
}

func alterLimits(change func(*vmhistory.Limits)) vmhistory.Limits {
	limits := DefaultAccessSettings().vmHistoryLimits()
	change(&limits)
	return limits
}

func TestAFailedVMHistoryWriteStopsTheRegistryAndKeepsReads(t *testing.T) {
	f := setupWith(t, func(c *Config) {})
	r := f.s.vmHistory.registry
	if _, err := r.ApplyWindow(SampleWorkspace, "vc-1", vmWindow(0)); err != nil {
		t.Fatal(err)
	}
	want := vmReadingsOf(t, r)
	f.must(f.s.vmHistory.journal.Close())
	if _, err := r.ApplyWindow(SampleWorkspace, "vc-1", vmWindow(1)); !errors.Is(err, vmhistory.ErrJournal) || !r.Failed() {
		t.Fatalf("a write after the journal failed: %v", err)
	}
	if err := r.PutAsset(SampleWorkspace, "vc-1", vmhistory.Asset{ID: "h2", Kind: vmhistory.Host, Created: vmCreated, Revision: 1, Origins: []vmhistory.Origin{{Collection: "c", Artifact: "a"}}}); !errors.Is(err, vmhistory.ErrJournal) {
		t.Fatalf("a second write: %v", err)
	}
	if got := vmReadingsOf(t, r); got != want {
		t.Fatalf("reads after a failed write:\n%s\n---\n%s", want, got)
	}
}

func TestDemoVMInventoryIsScopedAndIdempotent(t *testing.T) {
	for _, demo := range []bool{false, true} {
		f := setupDemo(t, SeedSample, demo)
		f.must(f.s.Start())
		size := f.s.vmHistory.journal.Size()
		f.must(f.s.seedVMHistory(f.s.clock()))
		if f.s.vmHistory.journal.Size() != size {
			t.Fatal("duplicate inventory")
		}
		rows, err := f.s.vmHistory.registry.Sources(SampleWorkspace)
		if err != nil || (!demo && len(rows) != 0) || (demo && (len(rows) != 1 || rows[0].Assets != 6 || rows[0].Placements != 5 || rows[0].Counters != 2 || rows[0].Statements != 0)) {
			t.Fatalf("demo=%t: %+v %v", demo, rows, err)
		}
	}
}

func TestDemoVMRespectsConfiguredCounterGap(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.Access.VMMaxGapSeconds = 300
	f.must(f.s.Start())
	if f.s.vmHistoryCapacityRead().HeldReadings != 24 {
		t.Fatal("missing measurements")
	}
}
