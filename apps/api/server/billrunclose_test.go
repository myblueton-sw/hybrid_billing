package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	gotypes "go/types"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const closingFormatPin = "58e1037fe4648b53236cde780ffae06b05f34efcb149de41a7841fe83577f18a"

func dumpClosing(t testing.TB, h *closingHost, ws string) string {
	t.Helper()
	h.at = start
	var out strings.Builder
	put := func(v any) {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(data)
		out.WriteString("\n")
	}
	calendars, err := h.registry.Calendars(ws)
	if err != nil {
		t.Fatal(err)
	}
	put(calendars)
	cycles, _ := h.registry.Cycles(ws)
	for _, id := range cycles {
		v, _ := h.registry.CycleOf(ws, id)
		put(v)
		for _, target := range v.Targets {
			for _, st := range v.Stages {
				iv, _ := h.registry.Item(ws, id, target, st.Spec.Stage, start)
				put(iv)
			}
		}
		put(h.close(ws, id))
	}
	put(h.policy(ws))
	return out.String()
}

func closeFlowWorld(t *testing.T) (world, string) {
	t.Helper()
	f := setup(t, SeedSample).ready()
	closingCalendar(t, f)
	return f, closingCycle(t, f, closingPeriod, "sample-contract-01", "sample-contract-03")
}

func TestBillRunCloseIsFourEyesRefusesHeldAndNeverReopens(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	wantReasons(t, "not ready", closingRun(f, a1, billRunOpPropose, id, nil), reasonNotReady)
	hold := item("sample-contract-03", closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold a later stage", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	wantReasons(t, "held customer", closingRun(f, a1, billRunOpPropose, id, nil), reasonCustomerHeld)
	f.ok(t, "release", closingRun(f, a1, closingOpItemRelease, id, item("sample-contract-03", closing.StageIssue)), closing.ItemOpen, "")
	closingWaive(t, f, id, "sample-contract-01")
	request := item("sample-contract-03", closing.StageApprove)
	request["reason"], request["evidence"] = "no_usage", "ticket-2"
	f.ok(t, "pending waiver", closingRun(f, a1, closingOpWaiverRequest, id, request), closing.ItemOpen, "")
	wantReasons(t, "waiver pending", closingRun(f, a1, billRunOpPropose, id, nil), closing.RefusalWaiverPending)
	f.ok(t, "waive", closingRun(f, a2, closingOpWaiverApprove, id, item("sample-contract-03", closing.StageApprove)), closing.ItemWaived, "")
	wantReasons(t, "approve nothing", closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": "x"}), closing.RefusalNotPending)
	wantReasons(t, "withdraw nothing", closingRun(f, a1, billRunOpWithdraw, id, nil), closing.RefusalNotPending)
	p := closingRun(f, a1, billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	digest := field(p, "digest")
	if field(p, "customers") != "2" || len(digest) != 64 {
		t.Fatal(p.raw)
	}
	f.ok(t, "propose repeat", closingRun(f, a1, billRunOpPropose, id, nil), closingClosePending, "")
	wantReasons(t, "second proposer", closingRun(f, a2, billRunOpPropose, id, nil), reasonClosePending)
	f.code(t, "self approval", closingRun(f, a1, billRunOpApprove, id, map[string]string{"digest": digest}), 403, string(commands.SelfApprovalDenied))
	f.code(t, "other digest", closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": strings.Repeat("0", 64)}), 409, string(commands.EvidenceStale))
	wantReasons(t, "withdraw by another", closingRun(f, a2, billRunOpWithdraw, id, nil), closing.RefusalNotRequester)
	f.code(t, "no closing right", closingRun(f, f.as(Admin3Login), billRunOpApprove, id, map[string]string{"digest": digest}), 403, string(commands.PermissionDenied))
	f.s.domain.Lock()
	tally, err := billRunTally(f.s)
	f.s.domain.Unlock()
	if err != nil || tally[SampleAdmin] != 1 {
		t.Fatal(tally, err)
	}
	c := closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": digest})
	f.ok(t, "approve", c, closingCloseClosed, "")
	if field(c, "approver") != SampleAdmin2 || field(c, "proposer") != SampleAdmin {
		t.Fatal(c.raw)
	}
	f.ok(t, "approve repeat", closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": digest}), closingCloseClosed, "")
	wantReasons(t, "propose after close", closingRun(f, a1, billRunOpPropose, id, nil), reasonRunClosed)
	wantReasons(t, "withdraw after close", closingRun(f, a1, billRunOpWithdraw, id, nil), reasonRunClosed)
	wantReasons(t, "targets after close", closingRun(f, a1, closingOpTargetsAdd, id, map[string]string{"contracts": "sample-contract-02", "reason": "late"}), reasonRunClosed)
	approveHold := item("sample-contract-01", closing.StageApprove)
	approveHold["reason"] = "late"
	wantReasons(t, "approve stage after close", closingRun(f, a1, closingOpItemHold, id, approveHold), reasonRunClosed)
	f.ok(t, "issue stage stays writable", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	empty := closingCycle(t, f, "2026-11")
	wantReasons(t, "no customers", closingRun(f, a1, billRunOpPropose, empty, nil), reasonNoCustomers)
	reopens := closingReopenSelectors(t)
	if fmt.Sprint(reopens) != "[billrunissue.go:*closingHost.replaceIssue]" {
		t.Fatalf("closing Reopen selectors %v", reopens)
	}
}

func closingReopenSelectors(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	files := []*ast.File{}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		if match, err := build.Default.MatchFile(".", name); err != nil || !match {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	info := &gotypes.Info{Uses: map[*ast.Ident]gotypes.Object{}}
	config := gotypes.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	if _, err := config.Check("github.com/myblueton-sw/hybrid_billing/apps/api/server", fset, files, info); err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, file := range files {
		name := filepath.Base(fset.Position(file.Pos()).Filename)
		for _, decl := range file.Decls {
			owner := name + ":<package>"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				owner = name + ":" + fn.Name.Name
				if fn.Recv != nil && len(fn.Recv.List) == 1 {
					switch recv := fn.Recv.List[0].Type.(type) {
					case *ast.StarExpr:
						if ident, ok := recv.X.(*ast.Ident); ok {
							owner = name + ":*" + ident.Name + "." + fn.Name.Name
						}
					case *ast.Ident:
						owner = name + ":" + recv.Name + "." + fn.Name.Name
					}
				}
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Reopen" {
					return true
				}
				if object := info.Uses[sel.Sel]; object != nil && object.Pkg() != nil && object.Pkg().Path() == "github.com/myblueton-sw/hybrid_billing/modules/closing" {
					out = append(out, owner)
				}
				return true
			})
		}
	}
	return out
}

func TestBillRunWithdrawAllowsANewProposal(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	closingWaive(t, f, id, "sample-contract-01")
	closingWaive(t, f, id, "sample-contract-03")
	f.ok(t, "propose", closingRun(f, a1, billRunOpPropose, id, nil), closingClosePending, "")
	f.ok(t, "withdraw", closingRun(f, a1, billRunOpWithdraw, id, nil), "withdrawn", "")
	p := closingRun(f, a2, billRunOpPropose, id, nil)
	f.ok(t, "new proposer", p, closingClosePending, "")
	f.ok(t, "approve by the first", closingRun(f, a1, billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	f.s.enterHold("test")
	f.code(t, "hold refuses a new open", closingRun(f, a1, closingOpCycleOpen, "bill-run-2026-11", cycleFields("2026-11", "cal-1")), 503, string(commands.DependencyUnavailable))
}

func TestClosingJournalRestoresTheSameStateAndRefusesTampering(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	f.ok(t, "policy off", closingRun(f, a1, closingOpPolicy, closingPolicyTarget, map[string]string{"calendar_approval": "off"}), "off", "")
	closingWaive(t, f, id, "sample-contract-01")
	hold := item("sample-contract-03", closing.StageSettle)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	f.ok(t, "release", closingRun(f, a2, closingOpItemRelease, id, item("sample-contract-03", closing.StageSettle)), closing.ItemOpen, "")
	closingWaive(t, f, id, "sample-contract-03")
	p := closingRun(f, a1, billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	f.ok(t, "approve", closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	f.ok(t, "second calendar", closingRun(f, a1, closingOpCalendarPropose, "cal-2", calendarFields()), closing.StateProposed, "")
	f.ok(t, "self approval", closingRun(f, a1, closingOpCalendarApprove, "cal-2", map[string]string{"revision": "1"}), closing.StateActive, "")
	f.s.domain.Lock()
	before := dumpClosing(t, f.s.closing, SampleWorkspace)
	f.s.domain.Unlock()
	g := f.restart(nil)
	g.s.domain.Lock()
	after := dumpClosing(t, g.s.closing, SampleWorkspace)
	g.s.domain.Unlock()
	if before != after {
		t.Fatalf("restore differs\n%s\n%s", before, after)
	}
	if !g.s.closing.closed(SampleWorkspace, id) || g.s.closing.policy(SampleWorkspace).Value != closingPolicyOff {
		t.Fatal("restored close or policy")
	}
	wantReasons(t, "closed after restart", closingRun(g, g.as(AdminLogin), billRunOpPropose, id, nil), reasonRunClosed)
	g.s.domain.Lock()
	rec := closingRecord{V: closingRecordVersion, Op: closingOpItemHold, Workspace: SampleWorkspace, Actor: SampleAdmin, At: start.Format(closingTimeFormat), CycleID: id,
		Contract: "sample-contract-03", Stage: closing.StageIssue, Reason: "forged", Seq: 99}
	err := g.s.closing.append(recordClosingCommand, rec)
	g.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.restartWith(nil); err == nil || !strings.Contains(err.Error(), "closing journal") {
		t.Fatal("a sequence mismatch started", err)
	}
}

func TestClosingJournalRefusesUnknownOpsAndCorruptLines(t *testing.T) {
	for _, name := range []string{"unknown-op", "corrupt"} {
		t.Run(name, func(t *testing.T) {
			f, _ := closeFlowWorld(t)
			if name == "unknown-op" {
				f.s.domain.Lock()
				err := f.s.closing.append(recordClosingCommand, closingRecord{V: closingRecordVersion, Op: "reopen", Workspace: SampleWorkspace, Actor: SampleAdmin, At: start.Format(closingTimeFormat)})
				f.s.domain.Unlock()
				if err != nil {
					t.Fatal(err)
				}
			} else {
				f.s.Close()
				dir := filepath.Join(f.s.cfg.Data, closingJournalDir)
				entries, _ := os.ReadDir(dir)
				for _, e := range entries {
					path := filepath.Join(dir, e.Name())
					data, err := os.ReadFile(path)
					if err == nil && strings.Contains(string(data), "targets_add") {
						if err := os.WriteFile(path, []byte(strings.Replace(string(data), "monthly", "monthlz", 1)), 0o600); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			if _, err := f.restartWith(nil); err == nil {
				t.Fatal("a tampered journal started")
			}
		})
	}
}

func TestClosingAppendFailureStopsTheWriter(t *testing.T) {
	f, id := closeFlowWorld(t)
	a1 := f.as(AdminLogin)
	f.s.fault = func(step string) bool { return step == "closing-append" }
	f.code(t, "failed append", closingRun(f, a1, closingOpItemHold, id, map[string]string{"contract": "sample-contract-01", "stage": "issue", "reason": "x"}), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	f.code(t, "stopped writer", closingRun(f, a1, closingOpItemRelease, id, item("sample-contract-01", closing.StageIssue)), 503, string(commands.DependencyUnavailable))
	f.s.domain.Lock()
	_, err := closingTally(f.s)
	f.s.domain.Unlock()
	if err == nil {
		t.Fatal("tally over a failed journal")
	}
}

func TestBillRunCloseApproveAfterRestartRechecksItems(t *testing.T) {
	f, id := closeFlowWorld(t)
	customers := []billRunCustomer{{Contract: "sample-contract-01", State: closingCustomerWaived}, {Contract: "sample-contract-03", State: closingCustomerWaived}}
	digest := billRunDigest(customers)
	rec := closingRecord{V: closingRecordVersion, Op: billRunOpPropose, Workspace: SampleWorkspace, Actor: SampleAdmin, At: start.Format(closingTimeFormat), CycleID: id,
		Period: closingPeriod, Digest: digest, Customers: customers}
	f.s.domain.Lock()
	err := f.s.closing.applyClose(rec)
	if err == nil {
		err = f.s.closing.append(recordClosingClose, rec)
	}
	f.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	g := f.restart(nil)
	if c := g.s.closing.close(SampleWorkspace, id); c == nil || c.State != closingClosePending {
		t.Fatal("pending close not restored")
	}
	g.code(t, "approve items are open", closingRun(g, g.as(Admin2Login), billRunOpApprove, id, map[string]string{"digest": digest}), 409, string(commands.EvidenceStale))
}

func TestClosingRecordFormatIsPinned(t *testing.T) {
	recs := []closingRecord{
		{V: 1, Op: closingOpCalendarPropose, Workspace: "ws", Actor: "u1", At: "2026-11-16T09:00:00Z", Rationale: "r", Calendar: &closingCalendarRecord{ID: "cal-1", Zone: "UTC", Weekend: []int{0, 6}, Close: 1080, From: "2026-01-01", To: "2028-12-31"}, Seq: 1},
		{V: 1, Op: closingOpCalendarApprove, Workspace: "ws", Actor: "u1", At: "2026-11-16T09:00:01Z", Calendar: &closingCalendarRecord{ID: "cal-1"}, Revision: 1, Approval: closing.ApprovalPolicyOff},
		{V: 1, Op: closingOpItemComplete, Workspace: "ws", Actor: "u2", At: "2026-11-16T09:00:02Z", CycleID: "bill-run-2026-10", Contract: "c1", Stage: "approve",
			Evidence: &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: "fc-1"}, Seq: 3},
		{V: 1, Op: billRunOpPropose, Workspace: "ws", Actor: "u1", At: "2026-11-16T09:00:03Z", CycleID: "bill-run-2026-10", Period: "2026-10", Digest: "d",
			Customers: []billRunCustomer{{Contract: "c1", State: closingCustomerApproved, Candidates: []billRunCandidate{{Candidate: "k1", CandidateDigest: "kd", Approval: "fc-1", ApprovalDigest: "ad"}}}}},
	}
	hash := sha256.New()
	for _, rec := range recs {
		data, err := encodeClosingRecord(rec)
		if err != nil {
			t.Fatal(err)
		}
		back, err := decodeClosingRecord(data)
		again, _ := encodeClosingRecord(back)
		if err != nil || string(again) != string(data) {
			t.Fatal(err, string(data))
		}
		hash.Write(data)
		hash.Write([]byte("\n"))
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != closingFormatPin {
		t.Fatalf("closing record format changed: %s", got)
	}
}

func TestClosingReplayPropertyRestoresIdenticalViews(t *testing.T) {
	ops := []string{closingOpItemHold, closingOpItemRelease, closingOpWaiverRequest, closingOpWaiverApprove, closingOpWaiverWithdraw, closingOpItemComplete, billRunOpPropose, billRunOpApprove, billRunOpWithdraw}
	for seed := int64(1); seed <= 200; seed++ {
		r := rand.New(rand.NewSource(seed))
		dir := filepath.Join(t.TempDir(), "closing")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		open := func() (*closingHost, []appendjournal.Entry) {
			j, entries, err := appendjournal.Open(appendjournal.Options{Dir: dir, Name: closingJournalName, MaxBytes: closingJournalMiB * mib, DropTorn: true})
			if err != nil {
				t.Fatal(err)
			}
			h, err := newClosingHost(j, nil)
			if err != nil {
				t.Fatal(err)
			}
			return h, entries
		}
		h, entries := open()
		if err := restoreClosing(h, entries); err != nil {
			t.Fatal(err)
		}
		at := start
		write := func(rec closingRecord) {
			at = at.Add(time.Minute)
			rec.V, rec.Workspace, rec.At = closingRecordVersion, "ws", at.Format(closingTimeFormat)
			before, _ := h.registry.CycleOf("ws", rec.CycleID)
			var err error
			if rec.Op == billRunOpPropose || rec.Op == billRunOpApprove || rec.Op == billRunOpWithdraw {
				err = h.applyClose(rec)
				if err == nil {
					err = h.append(recordClosingClose, rec)
				}
			} else if _, err = h.apply(&rec, false); err == nil {
				after, _ := h.registry.CycleOf("ws", rec.CycleID)
				if rec.Op == closingOpCalendarPropose || rec.Op == closingOpCalendarApprove || rec.Op == closingOpCycleOpen || after.Sequence != before.Sequence {
					err = h.append(recordClosingCommand, rec)
				}
			}
			_ = err
		}
		write(closingRecord{Op: closingOpCalendarPropose, Actor: "u1", Calendar: &closingCalendarRecord{ID: "cal", Zone: "UTC", Close: 60, From: "2026-01-01", To: "2027-12-31"}})
		write(closingRecord{Op: closingOpCalendarApprove, Actor: "u2", Calendar: &closingCalendarRecord{ID: "cal"}, Revision: 1, Approval: closing.ApprovalSecondPerson})
		write(closingRecord{Op: closingOpCycleOpen, Actor: "u1", Cycle: &closingCycleRecord{ID: "cy", Period: closingPeriod, Calendar: "cal", Revision: 1,
			Stages: []closingStageRecord{{Stage: closing.StageApprove, Days: 2, Basis: closing.BasisInternal}, {Stage: closing.StageIssue, Days: 4, Basis: closing.BasisInternal}}}})
		write(closingRecord{Op: closingOpTargetsAdd, Actor: "u1", CycleID: "cy", Contracts: []string{"c1", "c2"}, Reason: "monthly"})
		digest := ""
		for step := 0; step < 30; step++ {
			actor := []string{"u1", "u2"}[r.Intn(2)]
			contract := []string{"c1", "c2"}[r.Intn(2)]
			stage := []string{closing.StageApprove, closing.StageIssue}[r.Intn(2)]
			rec := closingRecord{Op: ops[r.Intn(len(ops))], Actor: actor, CycleID: "cy", Contract: contract, Stage: stage, Reason: "r"}
			switch rec.Op {
			case closingOpWaiverRequest:
				rec.Waiver, rec.Reason = &closingWaiverRecord{Reason: "r", Evidence: "e"}, ""
			case closingOpItemRelease, closingOpWaiverApprove, closingOpWaiverWithdraw:
				rec.Reason = ""
			case closingOpItemComplete:
				rec.Evidence, rec.Reason = &closingEvidenceRecord{Kind: closing.EvidenceInternal, Reference: "fc"}, ""
			case billRunOpPropose:
				digest = fmt.Sprint("d", step)
				rec = closingRecord{Op: rec.Op, Actor: actor, CycleID: "cy", Period: closingPeriod, Digest: digest, Customers: []billRunCustomer{{Contract: "c1", State: closingCustomerWaived}}}
			case billRunOpApprove, billRunOpWithdraw:
				rec = closingRecord{Op: rec.Op, Actor: actor, CycleID: "cy", Digest: digest}
			}
			write(rec)
		}
		before := dumpClosing(t, h, "ws")
		h.journal.Close()
		g, entries := open()
		if err := restoreClosing(g, entries); err != nil {
			t.Fatalf("seed %d: %v", seed, err)
		}
		if after := dumpClosing(t, g, "ws"); after != before {
			t.Fatalf("seed %d\n%s\n%s", seed, before, after)
		}
		g.journal.Close()
	}
}

func advancingWorld(t *testing.T) world {
	t.Helper()
	now := start
	mu := &sync.Mutex{}
	s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: t.TempDir() + "/data", Seed: SeedSample, Fields: map[string]gate.FieldClass{"state": gate.General}, Passwords: fastPasswords(),
		Clock: func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			now = now.Add(time.Millisecond)
			return now
		}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Bind(&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8820}); err != nil {
		t.Fatal(err)
	}
	s.manual = true
	t.Cleanup(func() { _ = s.Close() })
	value := 0
	return world{t: t, s: s, now: &now, mu: mu, value: &value}.ready()
}

func TestClosingCommandsUseOneInstantSoReplayMatchesAnAdvancingClock(t *testing.T) {
	f := advancingWorld(t)
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	closingCalendar(t, f)
	id := closingCycle(t, f, closingPeriod, "sample-contract-01", "sample-contract-03")
	hold := item("sample-contract-03", closing.StageIssue)
	hold["reason"] = "dispute"
	f.ok(t, "hold", closingRun(f, a1, closingOpItemHold, id, hold), closing.ItemHeld, "")
	f.ok(t, "release", closingRun(f, a2, closingOpItemRelease, id, item("sample-contract-03", closing.StageIssue)), closing.ItemOpen, "")
	closingWaive(t, f, id, "sample-contract-01")
	closingWaive(t, f, id, "sample-contract-03")
	p := closingRun(f, a1, billRunOpPropose, id, nil)
	f.ok(t, "propose", p, closingClosePending, "")
	if got := closingGet(f, a1, "/cycles/"+id); got.status != 200 {
		t.Fatal(got.raw)
	}
	f.ok(t, "approve", closingRun(f, a2, billRunOpApprove, id, map[string]string{"digest": field(p, "digest")}), closingCloseClosed, "")
	f.s.domain.Lock()
	cycle, err := f.s.closing.registry.CycleOf(SampleWorkspace, id)
	waived, _ := f.s.closing.registry.Item(SampleWorkspace, id, "sample-contract-01", closing.StageApprove, start)
	before := dumpClosing(t, f.s.closing, SampleWorkspace)
	f.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	text := closingJournalText(t, f)
	for _, at := range []time.Time{cycle.Opened, waived.History[len(waived.History)-1].At} {
		if !strings.Contains(text, at.Format(closingTimeFormat)) {
			t.Fatalf("an event time %s is not a journaled record time", at.Format(closingTimeFormat))
		}
	}
	g := f.restart(nil)
	g.s.domain.Lock()
	after := dumpClosing(t, g.s.closing, SampleWorkspace)
	g.s.domain.Unlock()
	if before != after {
		t.Fatalf("restored times differ\n%s\n%s", before, after)
	}
}

func TestClosingIdenticalRepeatsAdvanceTheRevisionLikeClaimsAndJournalNothing(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	off := map[string]string{"calendar_approval": "off"}
	f.ok(t, "policy off", closingRun(f, a1, closingOpPolicy, closingPolicyTarget, off), "off", "")
	journal := closingJournalText(t, f)
	counter := f.s.counter
	repeat := closingRun(f, a1, closingOpPolicy, closingPolicyTarget, off)
	f.ok(t, "unchanged policy", repeat, "off", "")
	if f.s.counter != counter+1 || repeat.body["result_revision"] != fmt.Sprintf("r%d", counter+1) || closingJournalText(t, f) != journal {
		t.Fatalf("a repeat: counter %d to %d, journal changed %v, %s", counter, f.s.counter, closingJournalText(t, f) != journal, repeat.raw)
	}
	closingCalendar(t, f)
	id := closingCycle(t, f, closingPeriod)
	journal, counter = closingJournalText(t, f), f.s.counter
	f.ok(t, "open repeat", closingRun(f, a1, closingOpCycleOpen, id, cycleFields(closingPeriod, "cal-1")), "open", "")
	if f.s.counter != counter+1 || closingJournalText(t, f) != journal {
		t.Fatalf("an open repeat: counter %d to %d", counter, f.s.counter)
	}
}
