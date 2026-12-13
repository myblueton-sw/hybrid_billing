package server

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

func sharedPoolJournalAt(t *testing.T, dir string, write func(j *appendjournal.Journal)) (*sharedPoolHost, error) {
	t.Helper()
	open := func() (*appendjournal.Journal, []appendjournal.Entry) {
		j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: sharedPoolJournalName, MaxBytes: sharedPoolJournalMiB * mib, DropTorn: true})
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
	host, err := newSharedPoolHost(j, func() time.Time { return start }, nil)
	if err != nil {
		t.Fatal(err)
	}
	return host, restoreSharedPools(host, entries)
}

func sharedPoolOpenOp(t *testing.T) json.RawMessage {
	t.Helper()
	from, to := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	spec := sharedpool.Spec{WorkspaceID: SampleWorkspace, Pool: "sp-1", Version: 1, Currency: "KRW", PeriodStart: from, PeriodEnd: to, Amount: "100", Quantum: "1",
		Denominator: sharedpool.ByWeights, ResidualBearer: sharedpool.MSP}
	body, err := json.Marshal(sharedpool.Op{Kind: sharedpool.OpOpen, At: start, Workspace: SampleWorkspace, Actor: SampleAdmin, Spec: &spec})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestSharedPoolHostRefusesAnotherProfileAndNonCanonicalRecords(t *testing.T) {
	op := sharedPoolOpenOp(t)
	canonical, err := json.Marshal(sharedPoolRecord{V: sharedPoolRecordVersion, Op: op})
	if err != nil {
		t.Fatal(err)
	}
	reordered := json.RawMessage(`{"op":` + string(op) + `,"v":1}`)
	current := currentSharedPoolSettings()
	other := current
	other.Profile.ResultScale++
	limited := current
	limited.Runs++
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
			return firstError(j.Append(recordSharedPoolSettings, current), j.AppendPlain(recordSharedPoolOp, canonical))
		}, ""},
		"a changed limit only": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordSharedPoolSettings, limited), j.AppendPlain(recordSharedPoolOp, canonical))
		}, ""},
		"another profile": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordSharedPoolSettings, other), j.AppendPlain(recordSharedPoolOp, canonical))
		}, "a profile change needs a versioned migration"},
		"a later profile change": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordSharedPoolSettings, current), j.AppendPlain(recordSharedPoolOp, canonical), j.Append(recordSharedPoolSettings, other))
		}, "a profile change needs a versioned migration"},
		"a non-canonical record": {func(j *appendjournal.Journal) error {
			return firstError(j.Append(recordSharedPoolSettings, current), j.AppendPlain(recordSharedPoolOp, reordered))
		}, "canonical form"},
		"non-canonical settings": {func(j *appendjournal.Journal) error {
			return firstError(j.AppendPlain(recordSharedPoolSettings, reorderedSettings), j.AppendPlain(recordSharedPoolOp, canonical))
		}, "canonical form"},
		"an op before the settings": {func(j *appendjournal.Journal) error {
			return firstError(j.AppendPlain(recordSharedPoolOp, canonical), j.Append(recordSharedPoolSettings, current))
		}, "the first record is not the settings record"},
	} {
		t.Run(name, func(t *testing.T) {
			host, restored := sharedPoolJournalAt(t, filepath.Join(t.TempDir(), sharedPoolJournalDir), func(j *appendjournal.Journal) {
				if err := c.write(j); err != nil {
					t.Fatal(err)
				}
			})
			switch {
			case c.want == "" && (restored != nil || !host.pools[SampleWorkspace]["sp-1"]):
				t.Fatalf("the canonical journal did not restore: %v", restored)
			case c.want != "" && (restored == nil || !strings.Contains(restored.Error(), c.want)):
				t.Fatalf("got %v, want %q", restored, c.want)
			}
		})
	}
}

func TestSharedPoolProfileIsPinned(t *testing.T) {
	p := sharedPoolProfile()
	if p.ID != "sharedpool" || p.Revision != "1" || p.InputIntegerDigits != 14 || p.InputScale != 8 || p.ResultIntegerDigits != 16 || p.ResultScale != 8 || p.IntermediateDigits != 80 {
		t.Fatalf("the shared pool profile changed without a versioned migration: %+v", p)
	}
	body, err := json.Marshal(currentSharedPoolSettings())
	want := `{"profile":{"id":"sharedpool","revision":"1","input_integer_digits":14,"input_scale":8,"result_integer_digits":16,"result_scale":8,"intermediate_digits":80},` +
		`"pools":200,"versions":100,"runs":50,"chunks":100,"chunk_weights":100,"targets":1000,"page":100,"period_hours":744,"intermediate":80,"journal_mib":64}`
	if err != nil || string(body) != want {
		t.Fatalf("settings %s %v", body, err)
	}
}

func TestSharedPoolStartRefusesAJournalOfAnotherProfile(t *testing.T) {
	f := setup(t, SeedSample).ready()
	sharedPoolApprovedVersion(t, f, "sp-1")
	f.s.Close()
	dir := filepath.Join(f.s.cfg.Data, sharedPoolJournalDir)
	entries, _ := os.ReadDir(dir)
	changed := false
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), `"result_scale":8`) {
			changed = os.WriteFile(path, []byte(strings.Replace(string(data), `"result_scale":8`, `"result_scale":6`, 1)), 0o600) == nil
		}
	}
	if !changed {
		t.Fatal("no settings record to change")
	}
	if _, err := f.restartWith(nil); err == nil {
		t.Fatal("a journal of another profile started")
	}
}

func TestSharedPoolTornFinalLineIsDroppedAtStart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	sharedPoolApprovedVersion(t, f, "sp-1")
	before := sharedPoolGet(f, f.as(Admin3Login), "/sp-1").raw
	f.s.Close()
	dir := filepath.Join(f.s.cfg.Data, sharedPoolJournalDir)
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
	if after := sharedPoolGet(g, g.as(Admin3Login), "/sp-1").raw; after != before {
		t.Fatalf("the torn line changed the state\n%s\n%s", before, after)
	}
}

func TestSharedPoolConservationPropertyHoldsPerCurrency(t *testing.T) {
	const seeds = 300
	for seed := int64(1); seed <= seeds; seed++ {
		rng := rand.New(rand.NewSource(seed))
		shares := []sharedpool.Share{}
		var allocated, unallocated int64
		for index := 0; index < 1+rng.Intn(8); index++ {
			cents := rng.Int63n(1_000_000)
			residual := rng.Intn(3) == 0
			bearer := sharedpool.Organization
			if residual {
				bearer, unallocated = sharedpool.MSP, unallocated+cents
			} else {
				allocated += cents
			}
			shares = append(shares, sharedpool.Share{Target: fmt.Sprintf("t-%d", index), Bearer: bearer, Amount: sharedPoolCents(cents), Residual: residual})
		}
		total := allocated + unallocated
		if rng.Intn(4) == 0 {
			total++
		}
		got, err := sharedPoolConservation("KRW", sharedPoolCents(total), shares)
		if err != nil || got.Currency != "KRW" || got.Allocated != sharedPoolCents(allocated) || got.Unallocated != sharedPoolCents(unallocated) ||
			got.Balanced != (total == allocated+unallocated) {
			t.Fatalf("seed %d: %+v %v (allocated %d unallocated %d total %d)", seed, got, err, allocated, unallocated, total)
		}
	}
	if none, err := sharedPoolConservation("KRW", "1", nil); none != nil || err != nil {
		t.Fatalf("amounts without shares %+v %v", none, err)
	}
}

func sharedPoolCents(cents int64) string {
	text := fmt.Sprintf("%d.%02d", cents/100, cents%100)
	text = strings.TrimSuffix(strings.TrimSuffix(text, "0"), "0")
	return strings.TrimSuffix(text, ".")
}
