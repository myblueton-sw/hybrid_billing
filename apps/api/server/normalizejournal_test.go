package server

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func sampleCountKey(t *testing.T, p *normalizedCharges) normalize.CountKey {
	t.Helper()
	run, err := p.normal.Run(SampleWorkspace, "sample-normalized-charge")
	if err != nil {
		t.Fatal(err)
	}
	return normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target}
}

func TestTheNormalizeJournalKeepsTheCountedRunAcrossRestarts(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	p := f.s.chargeProducer
	key := sampleCountKey(t, p)
	before, err := p.normal.Run(SampleWorkspace, "sample-normalized-charge")
	f.must(err)
	f.must(f.s.Close())
	for restart := 1; restart <= 2; restart++ {
		g := setupWith(t, func(c *Config) { c.Data = dir })
		q := g.s.chargeProducer
		if !q.restoredRuns[[2]string{SampleWorkspace, "sample-normalized-charge"}] {
			t.Fatal("the sample run was not restored", restart)
		}
		after, err := q.normal.Run(SampleWorkspace, "sample-normalized-charge")
		if err != nil || !after.Opened.Equal(before.Opened) || after.State != normalize.Closed || verdicts(after) != verdicts(before) {
			t.Fatalf("restart %d: %+v %v", restart, after, err)
		}
		view, err := q.normal.Effective(SampleWorkspace, key)
		if err != nil || view.Run != "sample-normalized-charge" || view.Standing == normalize.StandingNone {
			t.Fatalf("restart %d: the counted run was lost: %+v %v", restart, view, err)
		}
		if other, err := q.normal.Effective("elsewhere", key); err != nil || other.Run != "" {
			t.Fatal("another workspace sees the counted run", other, err)
		}
		f.must(g.s.Close())
	}
}

func verdicts(view normalize.RunView) string {
	if view.Format == nil || view.Billing == nil {
		return "none"
	}
	return view.Format.Result + "/" + view.Billing.Result
}

func TestADamagedNormalizeJournalStopsTheStart(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	f.must(f.s.Close())
	matches, _ := filepath.Glob(filepath.Join(dir, normalizeJournalDir, normalizeJournalName) + "*")
	if len(matches) == 0 {
		t.Fatal("no normalize journal was written")
	}
	for _, path := range matches {
		data, err := os.ReadFile(path)
		f.must(err)
		if len(data) > 40 {
			data[len(data)/2] ^= 0x20
		}
		f.must(os.WriteFile(path, data, 0o600))
	}
	s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedSample, Passwords: fastPasswords(), Identity: IdentityLimits()})
	f.must(err)
	defer s.Close()
	if err := s.Start(); !errors.Is(err, ErrConfig) {
		t.Errorf("a damaged normalize journal: %v", err)
	}
}

func TestANormalizeJournalRecordThatDoesNotReplayStopsTheStart(t *testing.T) {
	for name, records := range map[string][]normalizeRecordBody{
		"unknown kind":  {{kind: "rename", body: map[string]string{"x": "y"}}},
		"no settings":   {{kind: recordOp, body: normalize.Op{Kind: normalize.OpAbandon, Workspace: "w", ID: "a"}}},
		"unknown field": {{kind: recordOp, body: map[string]string{"kind": "close", "colour": "red"}}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir() + "/data"
			writeNormalizeJournal(t, dir, records)
			s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedNone})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.Start(); !errors.Is(err, ErrConfig) {
				t.Errorf("%v", err)
			}
		})
	}
}

type normalizeRecordBody struct {
	kind string
	body any
}

func writeNormalizeJournal(t *testing.T, dir string, records []normalizeRecordBody) {
	t.Helper()
	intake := make([]intakeRecordBody, 0, len(records))
	for _, record := range records {
		intake = append(intake, intakeRecordBody(record))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	journalAt(t, filepath.Join(dir, normalizeJournalDir), normalizeJournalName, intake)
}

func TestNormalizeSettingsMayChangeBetweenRestarts(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	f.must(f.s.Close())
	wider := setupWith(t, func(c *Config) {
		c.Data = dir
		c.Access = DefaultAccessSettings()
		c.Access.NormalizeRuns = 2000
	})
	if wider.s.chargeProducer.limits.Runs != 2000 {
		t.Fatal("the current setting is not in force")
	}
	f.must(wider.s.Close())
	precise := setupWith(t, func(c *Config) {
		c.Data = dir
		c.Access = DefaultAccessSettings()
		c.Access.NormalizeInputDigits, c.Access.NormalizeInputScale = 18, 12
	})
	run, err := precise.s.chargeProducer.normal.Run(SampleWorkspace, "sample-normalized-charge")
	if err != nil || run.ProfileID != candidateProfile().ID || precise.s.chargeProducer.normalSpec.ID != "normalize-input" {
		t.Fatalf("a stored run keeps the profile it was judged under: %+v %v", run, err)
	}
	f.must(precise.s.Close())
}
