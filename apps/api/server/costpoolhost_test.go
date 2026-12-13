package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/costpool"
)

func costPoolJournalAt(t *testing.T, dir string, write func(j *appendjournal.Journal)) (*costPoolHost, error) {
	t.Helper()
	open := func() (*appendjournal.Journal, []appendjournal.Entry) {
		j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: costPoolJournalName, MaxBytes: costPoolJournalMiB * mib, DropTorn: true})
		if err != nil {
			t.Fatal(err)
		}
		return j, entries
	}
	j, _ := open()
	write(j)
	j.Close()
	j, entries := open()
	t.Cleanup(func() { j.Close() })
	host, err := newCostPoolHost(j, func() time.Time { return start }, nil)
	if err != nil {
		t.Fatal(err)
	}
	return host, restoreCostPools(host, entries)
}

func costPoolOpenOp(t *testing.T) json.RawMessage {
	t.Helper()
	from, to := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	spec := costpool.Spec{WorkspaceID: SampleWorkspace, Pool: "dc-1", Version: 1, Currency: "KRW", PeriodStart: from, PeriodEnd: to, Owner: "owner-1", Quantum: "1"}
	body, err := json.Marshal(costpool.Op{Kind: costpool.OpOpen, At: start, Workspace: SampleWorkspace, Actor: SampleAdmin, Spec: &spec})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestCostPoolHostRefusesAnotherProfileAndNonCanonicalRecords(t *testing.T) {
	op := costPoolOpenOp(t)
	canonical, err := json.Marshal(costPoolRecord{V: costPoolRecordVersion, Op: op})
	if err != nil {
		t.Fatal(err)
	}
	reordered := json.RawMessage(`{"op":` + string(op) + `,"v":1}`)
	current := currentCostPoolSettings()
	other := current
	other.Profile.ResultScale++
	settingsBody, _ := json.Marshal(current)
	reorderedSettings := json.RawMessage(`{"journal_mib":64,` + strings.TrimPrefix(strings.Replace(string(settingsBody), `,"journal_mib":64`, "", 1), "{"))
	if !json.Valid(reorderedSettings) || string(reorderedSettings) == string(settingsBody) {
		t.Fatal("the settings fixture did not change")
	}
	for name, c := range map[string]struct {
		write func(j *appendjournal.Journal) error
		want  string
	}{
		"canonical": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordCostPoolSettings, current), j.AppendPlain(recordCostPoolOp, canonical))
		}, ""},
		"another profile": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordCostPoolSettings, other), j.AppendPlain(recordCostPoolOp, canonical))
		}, "a profile change needs a versioned migration"},
		"a later profile change": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordCostPoolSettings, current), j.AppendPlain(recordCostPoolOp, canonical), j.Append(recordCostPoolSettings, other))
		}, "a profile change needs a versioned migration"},
		"a non-canonical record": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordCostPoolSettings, current), j.AppendPlain(recordCostPoolOp, reordered))
		}, "canonical form"},
		"non-canonical settings": {func(j *appendjournal.Journal) error {
			return firstError(j.AppendPlain(recordCostPoolSettings, reorderedSettings), j.AppendPlain(recordCostPoolOp, canonical))
		}, "canonical form"},
	} {
		t.Run(name, func(t *testing.T) {
			host, restored := costPoolJournalAt(t, filepath.Join(t.TempDir(), costPoolJournalDir), func(j *appendjournal.Journal) {
				if err := c.write(j); err != nil {
					t.Fatal(err)
				}
			})
			switch {
			case c.want == "" && (restored != nil || !host.pools[SampleWorkspace]["dc-1"]):
				t.Fatalf("the canonical journal did not restore: %v", restored)
			case c.want != "" && (restored == nil || !strings.Contains(restored.Error(), c.want)):
				t.Fatalf("got %v, want %q", restored, c.want)
			}
		})
	}
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func TestCostPoolTornFinalLineIsDroppedAtStart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	costPoolApproved(t, f, "dc-1", "vc-1")
	before := costPoolGet(f, f.as(Admin3Login), "/dc-1").raw
	f.s.Close()
	dir := filepath.Join(f.s.cfg.Data, costPoolJournalDir)
	entries, _ := os.ReadDir(dir)
	torn := false
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), `"kind":"op"`) {
			torn = os.WriteFile(path, append(data, []byte(`{"seq":999,"prev":"x","kind":"op","body":{"v":1`)...), 0o600) == nil
		}
	}
	if !torn {
		t.Fatal("no journal file to tear")
	}
	g := f.restart(nil)
	if after := costPoolGet(g, g.as(Admin3Login), "/dc-1").raw; after != before {
		t.Fatalf("the torn line changed the state\n%s\n%s", before, after)
	}
	f.ok(t, "a write after the torn line", costPoolRun(g, g.as(AdminLogin), costPoolOpen, "dc-2", costPoolOpenFields("1", costPoolVCenter("vc-2"))), string(costpool.Draft), "")
}
