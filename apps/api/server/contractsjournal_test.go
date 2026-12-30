package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

func contractJournalEntries(t *testing.T, dir string) []appendjournal.Entry {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, contractJournalDir), Name: contractJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	return entries
}

func contractCommandOf(t *testing.T, entry appendjournal.Entry) contractEntry {
	t.Helper()
	var command contractEntry
	if entry.Kind != recordContractCommand || strictDecode(entry.Body, &command) != nil {
		t.Fatalf("not a command record: %s %s", entry.Kind, entry.Body)
	}
	return command
}

func withoutRevision(got reply) string {
	body := map[string]any{}
	for name, value := range got.body {
		if name != "revision" && name != "request_id" && name != "next" {
			body[name] = value
		}
	}
	data, _ := json.Marshal(body)
	return fmt.Sprint(got.status) + string(data)
}

func (f world) contractReads(a actor) []string {
	f.t.Helper()
	reads := []string{withoutRevision(f.contractsRead(a, "")), withoutRevision(f.contractsRead(a, "?limit=2"))}
	for _, c := range sampleContracts() {
		reads = append(reads, withoutRevision(f.contract(a, c.id, "")), withoutRevision(f.contract(a, c.id, "?from=2026-01-01&until=2027-01-01")))
	}
	return reads
}

func (f world) contractHistory(a actor) {
	f.t.Helper()
	ok(f.t, "suspend", f.run(a, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}))
	resume := ok(f.t, "resume", f.run(a, "contract.resume", "sample-contract-01", map[string]string{"from": "2027-01-01"}))
	ok(f.t, "withdraw", f.run(a, "contract.withdraw", "sample-contract-01", map[string]string{"event": resume["event"].(string)}))
	ok(f.t, "renew", f.run(a, "contract.renew", "sample-contract-01", map[string]string{"from": "2027-02-01"}))
	ok(f.t, "end", f.run(a, "contract.end", "sample-contract-02", map[string]string{"from": "2026-11-20"}))
	gap := ok(f.t, "gap", f.run(a, "contract.evidence", "sample-contract-02", map[string]string{"kind": "missing", "reason": "not_attempted", "follow_up": "task-1"}))
	ok(f.t, "reopen", f.run(a, "contract.reopen", "sample-contract-04", map[string]string{"reason": "late_credit"}))
	ok(f.t, "secured", f.run(a, "contract.evidence", "sample-contract-04", map[string]string{"kind": "secured", "reference": f.held("final-04b"), "covered_until": "2026-08-01"}))
	ok(f.t, "secured again", f.run(a, "contract.evidence", "sample-contract-04", map[string]string{"kind": "secured", "reference": f.held("final-04c"), "covered_until": "2026-08-01"}))
	ok(f.t, "settle", f.settleBoth(a, f.as(Admin2Login), "sample-contract-04", "2026-11-16"))
	if gap["write"] == "" {
		f.t.Fatal("no gap write")
	}
}

func TestContractsRestartReproducesEveryReadByteForByte(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root := f.as(AdminLogin)
	f.contractHistory(root)
	want := f.contractReads(root)
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	if len(entries) != 1+8+11 || entries[0].Kind != recordContractSettings {
		t.Fatalf("records %d, first %s", len(entries), entries[0].Kind)
	}
	proposed, approved := contractCommandOf(t, entries[18]), contractCommandOf(t, entries[19])
	if proposed.Actor != SampleAdmin || proposed.Op != nil || proposed.Proposal.Decision != proposalProposed || approved.Actor != SampleAdmin2 || approved.Op == nil ||
		approved.Op.Record.Kind != contracts.WriteSettle || approved.Proposal.Decision != proposalApproved {
		t.Errorf("settlement records %s / %s", entries[18].Body, entries[19].Body)
	}
	for index, entry := range entries[9:18] {
		command := contractCommandOf(t, entry)
		if command.Actor != SampleAdmin || command.Reason != "sample reason" || command.Op == nil || command.Contract != nil || len(command.Revisions) > 0 {
			t.Errorf("command %d: %s", index, entry.Body)
		}
	}
	for restart := 1; restart <= 2; restart++ {
		g := setupWith(t, func(c *Config) { c.Data = dir })
		g.held("final-04b")
		g.held("final-04c")
		admin := g.as(AdminLogin)
		got := g.contractReads(admin)
		for index := range want {
			if got[index] != want[index] {
				t.Fatalf("restart %d read %d:\n%s\n---\n%s", restart, index, want[index], got[index])
			}
		}
		g.must(g.s.Close())
	}
	if after := contractJournalEntries(t, dir); len(after) != len(entries) {
		t.Errorf("unchanged restarts appended %d records", len(after)-len(entries))
	}
	h := setupWith(t, func(c *Config) { c.Data = dir })
	fields := ok(t, "a write after the restarts", h.run(h.as(AdminLogin), "contract.resume", "sample-contract-01", map[string]string{"from": "2027-03-01"}))
	if fields["sequence"] != "6" {
		t.Errorf("the sequence after restarts %v", fields)
	}
	h.must(h.s.Close())
}

func TestTheSampleSeedWritesThroughTheContractsJournal(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	f.must(f.s.Close())
	entries := contractJournalEntries(t, dir)
	if len(entries) != 9 {
		t.Fatalf("seed records %d", len(entries))
	}
	var settings contractJournalSettings
	if err := strictDecode(entries[0].Body, &settings); err != nil || settings != DefaultAccessSettings().contractJournalSettings() {
		t.Fatalf("settings %s %v", entries[0].Body, err)
	}
	first := contractCommandOf(t, entries[1])
	if first.Actor != contractSeedActor || first.Reason != contractSeedReason || first.Contract == nil || *first.Contract != (contractRecord{Name: "North managed cloud (sample)", Profile: "sample-profile-north"}) ||
		len(first.Revisions) != 2 || first.Revisions[1].Revision != 2 || first.Op == nil || first.Op.Contract != "sample-contract-01" || first.Op.Record.Sequence != 1 {
		t.Fatalf("the first seed record %s", entries[1].Body)
	}
	settle := contractCommandOf(t, entries[7])
	if settle.Op == nil || settle.Op.Contract != "sample-contract-04" || settle.Op.Record.Kind != contracts.WriteSettle || settle.Contract != nil || len(settle.Revisions) != 0 {
		t.Fatalf("the seed settlement record %s", entries[7].Body)
	}
	g := setupWith(t, func(c *Config) { c.Data = dir })
	if revision, err := g.s.orgs.ContractRevision(SampleWorkspace, "sample-contract-01", 2); err != nil || len(revision.Components) != 3 {
		t.Errorf("the replayed revision %+v %v", revision, err)
	}
	if records, err := g.s.lifecycles.Records(SampleWorkspace, "sample-contract-04"); err != nil || len(records) != 3 {
		t.Errorf("the replayed seed %d %v", len(records), err)
	}
	g.must(g.s.Close())
	if after := contractJournalEntries(t, dir); len(after) != 9 {
		t.Errorf("a second boot seeded again: %d", len(after))
	}
}

func startContracts(t *testing.T, dir string, change func(*Config)) (*Server, error) {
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
	return s, s.Start()
}

func appendContractRecord(t *testing.T, dir, kind string, body any) {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, contractJournalDir), Name: contractJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	if err := journal.Append(kind, body); err != nil {
		t.Fatal(err)
	}
}

func damageContractJournal(t *testing.T, dir string, damage func([]byte) []byte) {
	t.Helper()
	path := filepath.Join(dir, contractJournalDir, contractJournalName+".jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, damage(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rewriteContractJournal(t *testing.T, dir string, change func(int, appendjournal.Entry) any) {
	t.Helper()
	entries := contractJournalEntries(t, dir)
	if err := os.RemoveAll(filepath.Join(dir, contractJournalDir)); err != nil {
		t.Fatal(err)
	}
	for index, entry := range entries {
		appendContractRecord(t, dir, entry.Kind, change(index, entry))
	}
}

func TestADamagedOrUnreplayableContractsJournalStopsTheStart(t *testing.T) {
	suspend := func(dir string) contractEntry {
		entries := contractJournalEntries(t, dir)
		command := contractCommandOf(t, entries[len(entries)-1])
		return command
	}
	cases := map[string]struct {
		damage func(t *testing.T, dir string)
		change func(*Config)
		names  string
	}{
		"a flipped byte": {damage: func(t *testing.T, dir string) {
			damageContractJournal(t, dir, func(data []byte) []byte {
				data[len(data)/2] ^= 0x20
				return data
			})
		}},
		"a torn tail": {damage: func(t *testing.T, dir string) {
			damageContractJournal(t, dir, func(data []byte) []byte { return data[:len(data)-5] })
		}},
		"no settings record": {damage: func(t *testing.T, dir string) {
			entries := contractJournalEntries(t, dir)
			if err := os.RemoveAll(filepath.Join(dir, contractJournalDir)); err != nil {
				t.Fatal(err)
			}
			appendContractRecord(t, dir, recordContractCommand, json.RawMessage(entries[1].Body))
		}},
		"an unknown record kind": {damage: func(t *testing.T, dir string) { appendContractRecord(t, dir, "other", map[string]string{"actor": "x"}) }},
		"an unknown field": {damage: func(t *testing.T, dir string) {
			appendContractRecord(t, dir, recordContractCommand, map[string]any{"actor": "x", "reason": "y", "extra": 1})
		}},
		"a command without an actor": {damage: func(t *testing.T, dir string) {
			command := suspend(dir)
			command.Actor = ""
			command.Op.Record.Sequence, command.Op.Record.Write = command.Op.Record.Sequence+1, "cw-again"
			appendContractRecord(t, dir, recordContractCommand, command)
		}},
		"a record that does not replay": {damage: func(t *testing.T, dir string) {
			command := suspend(dir)
			command.Op.Record.Sequence += 2
			appendContractRecord(t, dir, recordContractCommand, command)
		}, names: "sample-contract-01"},
		"a write before the first write": {damage: func(t *testing.T, dir string) {
			command := suspend(dir)
			command.Op.Contract = "sample-contract-99"
			appendContractRecord(t, dir, recordContractCommand, command)
		}, names: "sample-contract-99"},
		"a first write without metadata": {damage: func(t *testing.T, dir string) {
			command := suspend(dir)
			command.Op.Contract, command.Op.Record.Sequence = "sample-contract-99", 1
			appendContractRecord(t, dir, recordContractCommand, command)
		}, names: "sample-contract-99"},
		"metadata outside a first write": {damage: func(t *testing.T, dir string) {
			command := suspend(dir)
			command.Contract = &contractRecord{Name: "x", Profile: "sample-profile-north"}
			appendContractRecord(t, dir, recordContractCommand, command)
		}},
		"a revision of another contract": {damage: func(t *testing.T, dir string) {
			command := suspend(dir)
			first := contractCommandOf(t, contractJournalEntries(t, dir)[1])
			command.Op.Record.Sequence, command.Op.Record.Write = command.Op.Record.Sequence+1, "cw-again"
			command.Op.Contract, command.Revisions = "sample-contract-02", first.Revisions
			appendContractRecord(t, dir, recordContractCommand, command)
		}},
		"revisions naming parties the installation does not hold": {change: func(c *Config) {
			clean := filepath.Join(t.TempDir(), "data")
			if err := os.Mkdir(clean, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(c.Data, contractJournalDir), filepath.Join(clean, contractJournalDir)); err != nil {
				t.Fatal(err)
			}
			c.Data, c.Seed = clean, SeedNone
		}, names: "sample-contract-01"},
		"a missing billing profile": {damage: func(t *testing.T, dir string) {
			rewriteContractJournal(t, dir, func(index int, entry appendjournal.Entry) any {
				if index != 1 {
					return entry.Body
				}
				first := contractCommandOf(t, entry)
				first.Contract.Profile = "missing-profile"
				return first
			})
		}, names: "sample-contract-01"},
	}
	reasons := map[string]string{"a flipped byte": "does not verify", "a torn tail": "shorter than its confirmed head", "no settings record": "not the settings record",
		"an unknown record kind": "an unknown record kind", "an unknown field": "unknown field", "a command without an actor": "without an actor",
		"a record that does not replay": "does not replay", "a write before the first write": "before its first write", "a first write without metadata": "carries no metadata",
		"metadata outside a first write": "metadata outside", "a revision of another contract": "a revision of sample-contract-01 in a write of sample-contract-02",
		"revisions naming parties the installation does not hold": "revision 1 of sample-contract-01 does not apply", "a missing billing profile": "billing profile missing-profile"}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(cfg *Config) { cfg.Data = dir })
		ok(t, name, f.run(f.as(AdminLogin), "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}))
		f.must(f.s.Close())
		if c.damage != nil {
			c.damage(t, dir)
		}
		s, err := startContracts(t, dir, c.change)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.names) || reasons[name] == "" || !strings.Contains(err.Error(), reasons[name]) {
			t.Errorf("%s: %v", name, err)
		}
		if s.contractLog != nil || len(s.contracts.byKey) != 0 {
			t.Errorf("%s: a failed start kept partial contract state", name)
		}
	}
}

func TestACrashAfterTheAppendReplaysTheWholeCommand(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root := f.as(AdminLogin)
	head := filepath.Join(dir, contractJournalDir, contractJournalName+".head")
	before, err := os.ReadFile(head)
	f.must(err)
	fields := ok(t, "suspend", f.run(root, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}))
	want := withoutRevision(f.contract(root, "sample-contract-01", ""))
	f.must(f.s.Close())
	f.must(os.WriteFile(head, before, 0o600))
	g := setupWith(t, func(c *Config) { c.Data = dir })
	admin := g.as(AdminLogin)
	if got := withoutRevision(g.contract(admin, "sample-contract-01", "")); got != want {
		t.Fatalf("a record appended before its head moved:\n%s\n---\n%s", want, got)
	}
	records, err := g.s.lifecycles.Records(SampleWorkspace, "sample-contract-01")
	if err != nil || records[len(records)-1].Write != fields["write"] || g.s.contracts.written(SampleWorkspace, "sample-contract-01", fields["write"].(string)).actor != SampleAdmin {
		t.Errorf("the replayed command lost its write or actor: %+v %v", records, err)
	}
	g.must(g.s.Close())
}

func TestAContractRecordOverItsMaximumIsRefusedBeforeAppend(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	f.s.contractLog.batch = -1
	size := f.s.contractLog.journal.Size()
	got := f.admin(root, "contract.suspend", "sample-contract-01", strings.Repeat("r", maxRationale), map[string]string{"from": "2026-12-01"})
	f.code(t, "a record over the batch maximum", got, http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if f.s.contractLog.journal.Size() != size || f.s.lifecycles.Failed() {
		t.Fatalf("a refused record was appended or failed the registry")
	}
	if seq, _ := f.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-01"); seq != 1 {
		t.Errorf("a refused record changed the contract: %d", seq)
	}
	f.s.contractLog.batch = 1
	ok(t, "a rationale of < is not escaped and fits", f.admin(root, "contract.suspend", "sample-contract-01", strings.Repeat("<", maxRationale), map[string]string{"from": "2026-12-01"}))
}

func TestTheJournalByteReserveAdmitsOnlyStoppingWrites(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	log := f.s.contractLog
	log.reserve = log.bound - log.journal.Size() - 2*contractLineOverhead
	size := log.journal.Size()
	f.code(t, "renew in the reserve", f.run(root, "contract.renew", "sample-contract-01", map[string]string{"from": "2026-12-01"}), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "secured evidence in the reserve", f.run(root, "contract.evidence", "sample-contract-03", map[string]string{"kind": "secured", "reference": f.held("r"), "covered_until": "2026-10-01"}),
		http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if log.journal.Size() != size || f.s.lifecycles.Failed() {
		t.Fatal("a refused ordinary record was appended or failed the registry")
	}
	ok(t, "suspend in the reserve", f.run(root, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}))
	ok(t, "end in the reserve", f.run(root, "contract.end", "sample-contract-01", map[string]string{"from": "2027-01-01"}))
	ok(t, "a gap in the reserve", f.run(root, "contract.evidence", "sample-contract-01", map[string]string{"kind": "missing", "reason": "not_attempted", "follow_up": "f"}))
	ok(t, "reopen in the reserve", f.run(root, "contract.reopen", "sample-contract-04", map[string]string{"reason": "late_credit"}))
	if entry := (contractEntry{Op: &contracts.Op{Record: contracts.Record{Kind: contracts.WriteVoid}}}); !reservable(entry) {
		t.Error("a void is not admitted to the reserve")
	}
	if entry := (contractEntry{Op: &contracts.Op{Record: contracts.Record{Kind: contracts.WriteBatch, Events: []contracts.Event{{Kind: contracts.End}}}}, Contract: &contractRecord{}}); reservable(entry) {
		t.Error("a first write is admitted to the reserve")
	}
}

func TestLoweringAContractLimitBelowTheJournalRefusesStartNamingIt(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	root := f.as(AdminLogin)
	for n := 0; n < 11; n++ {
		ok(t, "gap", f.run(root, "contract.evidence", "sample-contract-01", map[string]string{"kind": "missing", "reason": "not_attempted", "follow_up": "f"}))
	}
	f.must(f.s.Close())
	for _, c := range []struct {
		change  func(*AccessSettings)
		setting string
	}{
		{func(s *AccessSettings) { s.ContractBatch = 1 }, "contract_batch"},
		{func(s *AccessSettings) { s.ContractContracts = 4 }, "contract_contracts"},
		{func(s *AccessSettings) { s.ContractWrites, s.ContractReserve = 10, 1 }, "contract_writes and contract_reserve"},
	} {
		_, err := startContracts(t, dir, func(cfg *Config) {
			cfg.Access = DefaultAccessSettings()
			c.change(&cfg.Access)
		})
		if !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), ": "+c.setting) {
			t.Errorf("%s: %v", c.setting, err)
		}
	}
	entries := len(contractJournalEntries(t, dir))
	raised := DefaultAccessSettings()
	raised.ContractWrites = 300
	if _, err := startContracts(t, dir, func(cfg *Config) { cfg.Access = raised }); err != nil {
		t.Fatal(err)
	}
	after := contractJournalEntries(t, dir)
	var settings contractJournalSettings
	if len(after) != entries+1 || strictDecode(after[len(after)-1].Body, &settings) != nil || settings.Writes != 300 {
		t.Fatalf("the changed settings were not recorded: %d %s", len(after)-entries, after[len(after)-1].Body)
	}
}

func TestAFailedOrUnattributedContractWriteStopsContractWrites(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	start := contracts.Event{ID: "ev-x", Kind: contracts.Start, From: contractDay(2027, 1, 1), Revision: 1}
	if _, err := f.s.lifecycles.Amend(SampleWorkspace, "unattributed", 0, "cw-x", nil, []contracts.Event{start}, "", defaultContractPolicy()); !errors.Is(err, contracts.ErrJournal) || !f.s.lifecycles.Failed() {
		t.Fatalf("an unattributed write: %v", err)
	}
	f.code(t, "a command after the failure", f.run(root, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.code(t, "an unknown contract after the failure", f.run(root, "contract.suspend", "never", map[string]string{"from": "2026-12-01"}), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	if got := f.contract(root, "sample-contract-01", ""); got.status != http.StatusOK {
		t.Errorf("reads after the failure: %s", got.raw)
	}
	g := setup(t, SeedSample).ready()
	admin := g.as(AdminLogin)
	g.must(g.s.contractLog.journal.Close())
	g.code(t, "a write after the journal closed", g.run(admin, "contract.suspend", "sample-contract-01", map[string]string{"from": "2026-12-01"}), http.StatusServiceUnavailable,
		string(commands.DependencyUnavailable))
	if !g.s.lifecycles.Failed() {
		t.Error("a failed append left the registry open")
	}
	if seq, _ := g.s.lifecycles.Sequence(SampleWorkspace, "sample-contract-01"); seq != 1 {
		t.Errorf("a failed append changed the contract: %d", seq)
	}
}
