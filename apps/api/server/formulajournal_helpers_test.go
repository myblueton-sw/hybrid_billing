package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const formulaText = "variable cost money(USD);\nformula price target price rank 1 output money(USD) quantum 0.01 mode half_even = mul(var(cost), num(%s));\n"

var (
	formulaDigestA = fmt.Sprintf("%064d", 1)
	formulaDigestB = fmt.Sprintf("%064d", 2)
	formulaStart   = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
)

type formulaClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *formulaClock) read() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *formulaClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func startFormulas(t testing.TB, dir string, clock *formulaClock, change func(*Config)) (*Server, error) {
	t.Helper()
	cfg := Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedNone, Passwords: fastPasswords(), Identity: IdentityLimits(), Clock: clock.read}
	if change != nil {
		change(&cfg)
	}
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func mustFormulas(t testing.TB, dir string, clock *formulaClock, change func(*Config)) *Server {
	t.Helper()
	s, err := startFormulas(t, dir, clock, change)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func formulaSet(t testing.TB, factor string) formula.Set {
	t.Helper()
	profile, _ := decimal.NewProfile(formulaProfileSpec())
	set, failure, err := formula.Parse(profile, DefaultAccessSettings().formulaLimits().Limits, formula.MaxTextBytes, fmt.Sprintf(formulaText, factor))
	if err != nil || failure != nil {
		t.Fatalf("%v %+v", err, failure)
	}
	return set
}

func formulaImpact(epoch, changed int) formula.Impact {
	impact := formula.Impact{Manifest: "m-1", ManifestDigest: formulaDigestA, Epoch: epoch, Coverage: formula.CoverageFull, Evaluated: changed,
		Changed: changed, ResultDigest: formulaDigestB, Currency: "USD", Requester: "requester"}
	for index := 1; index <= changed; index++ {
		impact.Differences = append(impact.Differences, formula.Difference{Subject: fmt.Sprintf("c-%d", index), SubjectDigest: formulaDigestA,
			State: formula.DifferenceChanged, Baseline: "10", New: "11", Delta: "1"})
	}
	impact.Absolute = fmt.Sprint(changed)
	return impact
}

func formulaDo(t testing.TB, s *Server, what string, call func(*formula.Registry) error) {
	t.Helper()
	if err := s.formulaWrite("actor-"+what, "reason for "+what, call); err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func formulaHistory(t testing.TB, s *Server, clock *formulaClock) {
	t.Helper()
	ws := s.Workspace()
	step := func(what string, call func(r *formula.Registry) error) {
		clock.add(time.Minute)
		formulaDo(t, s, what, call)
	}
	step("draft", func(r *formula.Registry) error { return errOf(r.Draft(ws, "pricing", 1, "author", formulaSet(t, "2"))) })
	step("check", func(r *formula.Registry) error { return errOf(r.RunCheck(ws, "pricing", 1, "checker")) })
	step("impact", func(r *formula.Registry) error {
		return errOf(r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 600)))
	})
	view, _ := s.formula.registry.Revision(ws, "pricing", 1)
	grant := formula.Approval{Request: "req-1", RequestDigest: formulaDigestA, Policy: "policy-1", Requester: "requester", Approvers: []string{"approver"}, Subject: view.Impact.Subject, Amount: "1000"}
	step("approval", func(r *formula.Registry) error { return errOf(r.RecordApproval(ws, "pricing", 1, grant)) })
	step("reset", func(r *formula.Registry) error { return errOf(r.ResetApproval(ws, "pricing", 1, "server")) })
	step("impact again", func(r *formula.Registry) error {
		return errOf(r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 3)))
	})
	view, _ = s.formula.registry.Revision(ws, "pricing", 1)
	grant.Subject = view.Impact.Subject
	step("approval again", func(r *formula.Registry) error { return errOf(r.RecordApproval(ws, "pricing", 1, grant)) })
	today := clock.read().UTC().Truncate(24 * time.Hour)
	step("activate", func(r *formula.Registry) error { return errOf(r.Activate(ws, "pricing", 1, "activator", today)) })
	step("draft 2", func(r *formula.Registry) error { return errOf(r.Draft(ws, "pricing", 2, "author", formulaSet(t, "3"))) })
	step("withdraw 2", func(r *formula.Registry) error { return errOf(r.Withdraw(ws, "pricing", 2, "author", "mistake")) })
}

func formulaReads(t testing.TB, s *Server) string {
	t.Helper()
	ws := s.Workspace()
	var out bytes.Buffer
	for _, set := range []string{"pricing", "other"} {
		active, err := s.formula.registry.Active(ws, set)
		fmt.Fprintf(&out, "%s %+v %v\n", set, active, err)
		for number := 1; number <= 3; number++ {
			view, err := s.formula.registry.Revision(ws, set, number)
			encoded, _ := json.Marshal(view)
			fmt.Fprintf(&out, "%d %s %v\n", number, encoded, err)
		}
	}
	return out.String()
}

func formulaEntries(t testing.TB, dir string) []appendjournal.Entry {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, formulaJournalDir), Name: formulaJournalName, MaxBytes: 1 << 34})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	return entries
}

func copyFormulaEntries(t testing.TB, dir string, entries []appendjournal.Entry) {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, formulaJournalDir), Name: formulaJournalName, MaxBytes: 1 << 34})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	for _, entry := range entries {
		if err := journal.AppendPlain(entry.Kind, entry.Body); err != nil {
			t.Fatal(err)
		}
	}
}

func formulaJournalPath(dir string) string {
	return filepath.Join(dir, formulaJournalDir, formulaJournalName+".jsonl")
}

func rewriteFormulaJournal(t testing.TB, dir string, change func([]byte) []byte) {
	t.Helper()
	data, err := os.ReadFile(formulaJournalPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(formulaJournalPath(dir), change(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(data)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

func capturing(buffer *logBuffer) func(*Config) {
	return func(c *Config) { c.Log = slog.New(slog.NewTextHandler(buffer, nil)) }
}
