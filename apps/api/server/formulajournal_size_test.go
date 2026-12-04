package server

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
)

func widestFormulaOps() []formula.Op {
	id := func(c string) string { return strings.Repeat(c, 128) }
	digest := strings.Repeat("f", 64)
	number := "-99999999999999.99999999"
	at := time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.FixedZone("", -12*3600))
	base := formula.Op{Format: "formula_op_v1", At: at, Workspace: id("w"), Set: id("s"), Revision: 999999, Sequence: math.MaxInt, Actor: id("a")}
	ops := []formula.Op{}
	add := func(kind string, change func(*formula.Op)) {
		op := base
		op.Kind = kind
		change(&op)
		ops = append(ops, op)
	}
	add(formula.OpDraft, func(op *formula.Op) {
		op.Digest, op.Print, op.TextBytes = digest, strings.Repeat("row a number;\n", formula.MaxTextBytes/14+1)[:formula.MaxTextBytes], formula.MaxTextBytes
		op.Limits = &formula.LimitsRecord{Variables: 1000, Formulas: 1000, Nodes: 10000, Depth: 100, Digits: 10000, Rows: 100000, Work: 100000000}
		op.Profile = &formula.ProfileRecord{ID: id("p"), Revision: id("r")}
	})
	add(formula.OpCheck, func(op *formula.Op) {
		op.Digest, op.Profile = digest, &formula.ProfileRecord{ID: id("p"), Revision: id("r")}
		op.Check = &formula.CheckRecord{State: "check_failed", Findings: math.MaxInt, FindingsDigest: digest}
	})
	add(formula.OpImpact, func(op *formula.Op) {
		op.Impact = &formula.ImpactHeader{Manifest: id("m"), ManifestDigest: digest, Epoch: math.MaxInt, Coverage: formula.CoverageSample, Evaluated: 100000,
			Changed: 100000, WithoutValue: 100000, Failed: 100000, ResultDigest: digest, Currency: "USD", Absolute: number[1:], Requester: id("q"), Parts: formula.MaxParts, Subject: digest}
	})
	add(formula.OpImpactPart, func(op *formula.Op) {
		part := &formula.ImpactPart{Index: formula.MaxParts}
		for index := 0; index < formula.PartSize; index++ {
			part.Differences = append(part.Differences, formula.DifferenceRecord{Subject: id("x"), SubjectDigest: digest, State: formula.DifferenceWithout,
				Baseline: number, New: number, Delta: number})
		}
		op.Part = part
	})
	add(formula.OpApproval, func(op *formula.Op) {
		op.Approval = &formula.ApprovalRecord{Request: id("r"), RequestDigest: digest, Policy: id("p"), Requester: id("q"), Approvers: []string{id("1"), id("2"), id("3")},
			Subject: digest, Amount: number[1:]}
	})
	add(formula.OpApprovalReset, func(op *formula.Op) { op.Reason = "impact_replaced" })
	add(formula.OpActivate, func(op *formula.Op) { op.Effective = "2026-12-31" })
	add(formula.OpWithdraw, func(op *formula.Op) { op.Reason, op.WasActive = "superseded_before_activation", true })
	return ops
}

func TestTheWidestFormulaRecordsFitTheirMaxima(t *testing.T) {
	for _, reason := range []string{strings.Repeat(`"`, maxRationale), strings.Repeat("r", maxRationale)} {
		for _, op := range widestFormulaOps() {
			entry := formulaEntry{Actor: strings.Repeat("a", 128), Reason: reason, Op: op}
			if op.Kind == formula.OpImpactPart {
				entry.Reason = ""
			}
			data, err := encodeFormulaRecord(entry)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s with the reason %.3s…: %d of %d bytes", op.Kind, reason, len(data), formulaMaximum(op.Kind))
			if len(data) > formulaMaximum(op.Kind) {
				t.Errorf("%s: %d bytes exceed %d", op.Kind, len(data), formulaMaximum(op.Kind))
			}
		}
	}
	settings, _ := encodeFormulaRecord(formulaJournalSettings{Workspaces: 4096, Sets: 100000, Revisions: 999999, Variables: 1000, Formulas: 1000, Nodes: 10000, Depth: 100,
		Digits: 10000, Rows: 100000, Work: 100000000, TextBytes: 4096, History: 1000, Subjects: 100000, Page: 1000, JournalMiB: 1024, ReserveMiB: 1024,
		Profile: strings.Repeat("p", 128), ProfileRevision: strings.Repeat("r", 128)})
	t.Logf("settings: %d of %d bytes", len(settings), formulaSettingsMax)
	if len(settings) > formulaSettingsMax {
		t.Errorf("settings: %d", len(settings))
	}
	start, _ := encodeFormulaRecord(formulaStartRecord{Actor: strings.Repeat("a", 128), Reason: strings.Repeat(`"`, maxRationale), Workspace: strings.Repeat("w", 128),
		Set: strings.Repeat("s", 128), Revision: 999999, Epoch: math.MaxInt, Attempt: math.MaxInt, Job: strings.Repeat("j", 128), Manifest: strings.Repeat("f", 64),
		Subjects: 100000, At: time.Date(2026, 12, 31, 23, 59, 59, 999999999, time.FixedZone("", -12*3600))})
	t.Logf("impact started: %d of %d bytes", len(start), formulaStartMax)
	if len(start) > formulaStartMax {
		t.Errorf("impact started: %d", len(start))
	}
}

func TestAnOversizedOrReserveEnteringRecordIsRefusedBeforeAnyAppend(t *testing.T) {
	dir := t.TempDir() + "/data"
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.FormulaJournalMiB, c.Access.FormulaJournalReserveMiB, c.Access.FormulaSubjects = 4, 1, 1000
	})
	defer s.Close()
	ws := s.Workspace()
	host := s.formula
	if err := s.formulaWrite("actor", strings.Repeat("r", 9000), func(r *formula.Registry) error {
		return errOf(r.Draft(ws, "pricing", 1, "author", formulaSet(t, "2")))
	}); !strings.Contains(fmt.Sprint(err), "exceeds its maximum encoded size") || host.registry.Failed() {
		t.Fatalf("an oversized draft: %v", err)
	}
	formulaHistory(t, s, clock)
	for _, set := range []string{"stale-a", "stale-b"} {
		formulaDo(t, s, "draft", func(r *formula.Registry) error { return errOf(r.Draft(ws, set, 1, "author", formulaSet(t, "2"))) })
	}
	formulaDo(t, s, "draft 3", func(r *formula.Registry) error { return errOf(r.Draft(ws, "pricing", 3, "author", formulaSet(t, "4"))) })
	host.bound = host.journal.Size() + host.reserve + 100
	size := host.journal.Size()
	for name, call := range map[string]func(r *formula.Registry) error{
		"a draft":                    func(r *formula.Registry) error { return errOf(r.Draft(ws, "pricing", 4, "author", formulaSet(t, "3"))) },
		"a stale draft's withdrawal": func(r *formula.Registry) error { return errOf(r.Withdraw(ws, "stale-a", 1, "author", "mistake")) },
		"another stale withdrawal":   func(r *formula.Registry) error { return errOf(r.Withdraw(ws, "stale-b", 1, "author", "replaced")) },
		"a later draft's withdrawal": func(r *formula.Registry) error { return errOf(r.Withdraw(ws, "pricing", 3, "author", "mistake")) },
	} {
		if err := s.formulaWrite("actor", "reason", call); !strings.Contains(fmt.Sprint(err), "byte reserve") || host.journal.Size() != size || host.registry.Failed() {
			t.Fatalf("%s into the reserve: %v", name, err)
		}
	}
	formulaDo(t, s, "withdraw", func(r *formula.Registry) error { return errOf(r.Withdraw(ws, "pricing", 1, "stopper", "stopped")) })
	if active, _ := host.registry.Active(ws, "pricing"); active.Revision != 0 || host.journal.Size() <= size {
		t.Fatalf("the active withdrawal was not admitted: %+v", active)
	}
	size = host.journal.Size()
	if err := s.formulaWrite("", "reason", func(r *formula.Registry) error {
		return errOf(r.Draft(ws, "pricing", 5, "author", formulaSet(t, "5")))
	}); !strings.Contains(fmt.Sprint(err), "without an actor") || host.journal.Size() != size || host.registry.Failed() {
		t.Fatalf("an unattributed write: %v", err)
	}
	if err := host.Record([]formula.Op{{Kind: formula.OpCheck}}); !strings.Contains(fmt.Sprint(err), "without an actor") {
		t.Fatalf("a record outside a write: %v", err)
	}
}

func TestRecordingTheLargestImpactIsMeasured(t *testing.T) {
	if testing.Short() {
		t.Skip("measures a 100,000-subject impact")
	}
	dir := t.TempDir() + "/data"
	clock := &formulaClock{now: formulaStart}
	s := mustFormulas(t, dir, clock, func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.FormulaSubjects = 100000
	})
	ws := s.Workspace()
	formulaDo(t, s, "draft", func(r *formula.Registry) error { return errOf(r.Draft(ws, "pricing", 1, "author", formulaSet(t, "2"))) })
	formulaDo(t, s, "check", func(r *formula.Registry) error { return errOf(r.RunCheck(ws, "pricing", 1, "checker")) })
	impact := formulaImpact(0, 100000)
	for index := range impact.Differences {
		impact.Differences[index].Subject = fmt.Sprintf("%0128d", index)
	}
	before := s.formula.journal.Size()
	runtime.GC()
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	began := time.Now()
	formulaDo(t, s, "impact", func(r *formula.Registry) error { return errOf(r.RecordImpact(ws, "pricing", 1, "worker", impact)) })
	elapsed := time.Since(began)
	runtime.ReadMemStats(&end)
	written := s.formula.journal.Size() - before
	s.Close()
	t.Logf("a 100,000-subject impact: %d journal bytes in %d records, %d bytes allocated, heap in use %d bytes, %v", written, 1+formula.MaxParts,
		end.TotalAlloc-start.TotalAlloc, end.HeapInuse, elapsed)
	if written > formulaImpactBytes(100000) {
		t.Errorf("%d bytes exceed the room check %d", written, formulaImpactBytes(100000))
	}
	runtime.GC()
	runtime.ReadMemStats(&start)
	began = time.Now()
	again := mustFormulas(t, dir, clock, func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.FormulaSubjects = 100000
	})
	elapsed = time.Since(began)
	runtime.ReadMemStats(&end)
	defer again.Close()
	view, _ := again.formula.registry.Revision(ws, "pricing", 1)
	if view.Impact == nil || len(view.Impact.Impact.Differences) != 100000 {
		t.Fatal("the impact was not restored")
	}
	t.Logf("restoring it: %d bytes allocated, %v", end.TotalAlloc-start.TotalAlloc, elapsed)
}

func TestTheFormulaRestoreCostIsMeasured(t *testing.T) {
	target := int64(16)
	if text := os.Getenv("HYB_FORMULA_RESTORE_MIB"); text != "" {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			t.Fatal(text)
		}
		target = min(int64(n), 960)
	} else if testing.Short() {
		t.Skip("measures a restore")
	}
	dir := t.TempDir() + "/data"
	clock := &formulaClock{now: formulaStart}
	settings := func(c *Config) {
		c.Access = DefaultAccessSettings()
		c.Access.FormulaJournalMiB, c.Access.FormulaSets = min(1024, max(256, int(target)+64)), 1000
	}
	s := mustFormulas(t, dir, clock, settings)
	ws := s.Workspace()
	impacts := 0
	for set := 0; s.formula.journal.Size() < target*mib; set++ {
		name := fmt.Sprintf("set-%d", set)
		formulaDo(t, s, "draft", func(r *formula.Registry) error { return errOf(r.Draft(ws, name, 1, "author", formulaSet(t, "2"))) })
		formulaDo(t, s, "check", func(r *formula.Registry) error { return errOf(r.RunCheck(ws, name, 1, "checker")) })
		for round := 0; round <= s.cfg.Access.FormulaHistory && s.formula.journal.Size() < target*mib; round++ {
			impact := formulaImpact(0, s.cfg.Access.FormulaSubjects-round)
			formulaDo(t, s, "impact", func(r *formula.Registry) error { return errOf(r.RecordImpact(ws, name, 1, "worker", impact)) })
			impacts++
		}
	}
	size := s.formula.journal.Size()
	s.Close()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	peak := atomic.Uint64{}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		var stats runtime.MemStats
		for {
			runtime.ReadMemStats(&stats)
			if stats.HeapAlloc > peak.Load() {
				peak.Store(stats.HeapAlloc)
			}
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
		}
	}()
	began := time.Now()
	again := mustFormulas(t, dir, clock, settings)
	elapsed := time.Since(began)
	close(stop)
	<-done
	runtime.ReadMemStats(&after)
	runtime.GC()
	var settled runtime.MemStats
	runtime.ReadMemStats(&settled)
	again.Close()
	t.Logf("restore of %d journal bytes (%d impacts of up to %d subjects): %v, peak heap %d bytes (%d‰ of the journal), %d bytes allocated, %d bytes live after start",
		size, impacts, s.cfg.Access.FormulaSubjects, elapsed, peak.Load()-before.HeapAlloc, (peak.Load()-before.HeapAlloc)*1000/uint64(size),
		after.TotalAlloc-before.TotalAlloc, settled.HeapAlloc-before.HeapAlloc)
	if settled.HeapAlloc > before.HeapAlloc && settled.HeapAlloc-before.HeapAlloc > uint64(size) {
		t.Errorf("the restored registry keeps more than the journal size live")
	}
}
