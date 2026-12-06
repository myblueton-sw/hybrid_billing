package claims

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
)

type tape struct {
	ops  []Op
	fail error
}

func (tp *tape) Record(op Op) error {
	if tp.fail != nil {
		return tp.fail
	}
	body, err := json.Marshal(op)
	if err != nil {
		return err
	}
	decoded, err := DecodeOp(body)
	if err != nil {
		return err
	}
	tp.ops = append(tp.ops, decoded)
	return nil
}

func journalLimits() Limits {
	return Limits{Contracts: 4, Revisions: 3, Components: 6, Applications: 60, Sources: 10, Reversals: 4, Batch: 4}
}

func journaled(t testing.TB, limits Limits) (*Registry, *testClock, *tape) {
	t.Helper()
	clock := &testClock{now: start}
	r, err := NewRegistry(testProfile(t), limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	recorder := &tape{}
	if err := r.Restore(nil, recorder); err != nil {
		t.Fatal(err)
	}
	return r, clock, recorder
}

func restored(t testing.TB, limits Limits, ops []Op) (*Registry, error) {
	t.Helper()
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	return r, r.Restore(ops, &tape{})
}

func dump(r *Registry, at time.Time) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out strings.Builder
	workspaces := sortedKeys(r.workspaces)
	for _, workspace := range workspaces {
		s := r.workspaces[workspace]
		fmt.Fprintf(&out, "workspace %s\n", workspace)
		for _, contract := range sortedKeys(s.contracts) {
			for _, rev := range s.contracts[contract] {
				fmt.Fprintf(&out, "%+v\n", viewEligibility(contract, rev))
			}
		}
		for _, id := range sortedKeys(s.applications) {
			fmt.Fprintf(&out, "%+v\n", r.view(s.applications[id], at))
		}
		for _, id := range sortedKeys(s.reversals) {
			fmt.Fprintf(&out, "%+v\n", viewReversal(s.reversals[id]))
		}
		for _, id := range sortedKeys(s.sources) {
			src := s.sources[id]
			ids := []string{}
			for _, app := range src.apps {
				ids = append(ids, app.a.ID)
			}
			fmt.Fprintf(&out, "source %s %s %s %s %v\n", id, src.quantity, src.amount, src.currency, ids)
		}
		scopes := []string{}
		for scope, apps := range s.scopes {
			ids := []string{}
			for _, app := range apps {
				ids = append(ids, app.a.ID)
			}
			scopes = append(scopes, fmt.Sprintf("scope %v %v", scope, ids))
		}
		sort.Strings(scopes)
		out.WriteString(strings.Join(scopes, "\n"))
		for _, id := range sortedKeys(s.holds) {
			fmt.Fprintf(&out, "%+v\n", viewHold(s, s.holds[id]))
		}
		pairs := []string{}
		for _, d := range s.dismissals {
			pairs = append(pairs, fmt.Sprintf("%+v", d.v))
		}
		sort.Strings(pairs)
		out.WriteString(strings.Join(pairs, "\n"))
	}
	return out.String()
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func journalRevision() Revision {
	return Revision{From: "2026-01-01", To: "2027-01-01", Path: PathResale, Components: []Component{
		comp("usage", KindCSPUsage, true, RoutePlatform, "main"),
		comp("fee", KindMSPService, true, RoutePlatform, "fee-1", "fee-2", "fee-1.rule"),
		comp("ext", KindMSPService, true, RouteExternal, "x-1"),
		comp("open", KindMSPService, true, RouteUnknown, "o-1"),
	}}
}

func everyKind(t testing.TB, r *Registry, clock *testClock) {
	t.Helper()
	ok := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	step := func() { clock.advance(7 * time.Minute) }
	rev := journalRevision()
	rev.Components[1].Rules = []RuleBinding{{Rule: "r-flat", Instance: "fee-1.rule"}}
	ok(r.RecordEligibility("ws", "c1", 1, rev, "author-1"))
	step()
	ok(r.ApproveEligibility("ws", "c1", 1, "approver-1"))
	step()
	pinnedFee := pinned(monthly("a-pin", "c1", "fee-1", "2026-03-01", "2026-04-01", "100"))
	rule := ruleLevel("a-rule", "fee", "fee-1.rule", "5", true)
	views, refusal, err := r.ReserveBatch("ws", []Application{pinnedFee, rule}, "runner-1")
	if err != nil || refusal.Reason != "" || len(views) != 2 {
		t.Fatalf("batch: %v %+v", err, refusal)
	}
	step()
	printedLine := usage("u-1", "c1", "line-1", "10", "5")
	printedLine.Fingerprint = strings.Repeat("a", 64)
	ok(r.Reserve("ws", printedLine, "runner-1"))
	ok(r.Reserve("ws", monthly("a-may", "c1", "fee-2", "2026-05-01", "2026-06-01", "40"), "runner-1"))
	replacement := monthly("a-may2", "c1", "fee-2", "2026-05-01", "2026-06-01", "41")
	replacement.Replaces = "a-may"
	ok(r.Reserve("ws", replacement, "runner-1"))
	ok(r.Reserve("ws", monthly("a-jun", "c1", "fee-2", "2026-06-01", "2026-07-01", "40"), "runner-1"))
	step()
	ok(r.Release("ws", "a-jun", "runner-1"))
	if _, _, err := r.Confirm("ws", []string{"u-1", "a-may2"}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.ConfirmPinned("ws", []string{"a-pin", "a-rule"}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	step()
	ok(r.Reserve("ws", usage("u-2", "c1", "line-1", "3", "1"), "runner-1"))
	if _, _, err := r.Confirm("ws", []string{"u-2"}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	ok(r.Reverse("ws", Reversal{ID: "rv-1", Application: "u-1", Quantity: "4", Amount: "2"}, "clerk-1"))
	ok(r.ApproveReversal("ws", "rv-1", "lead-1"))
	ok(r.Reverse("ws", Reversal{ID: "rv-2", Application: "u-1", Quantity: "1", Amount: "1"}, "clerk-1"))
	ok(r.CancelReversal("ws", "rv-2", "clerk-1"))
	step()
	order := Application{ID: "x-q1", Scope: Scope{Contract: "c1", Component: "ext", Instance: "x-1"}, Start: "2026-01-01", End: "2026-04-01", Mode: ModeInterval,
		Quantity: "1", Amount: "300", Currency: "USD", Calculation: "calc-1"}
	ok(r.RecordExternal("ws", order, "erp-order-1", Term{Start: "2026-01-01", End: "2026-07-01"}, "clerk-1"))
	ok(r.ApproveExternal("ws", "x-q1", "lead-1"))
	opened := order
	opened.ID, opened.Start, opened.End, opened.Amount, opened.Pinned = "x-apr", "2026-04-01", "2026-05-01", "100", true
	ok(r.Reserve("ws", opened, "runner-1"))
	step()
	held := Application{ID: "h-1", Scope: Scope{Contract: "c1", Component: "open", Instance: "o-1"}, Start: "2026-03-01", End: "2026-04-01", Mode: ModeInterval,
		Quantity: "1", Amount: "1", Currency: "USD", Calculation: "calc-1", Lifetime: 60}
	ok(r.Check("ws", []Application{held}, "runner-1", true))
	step()
	held.Calculation = "calc-2"
	ok(r.Check("ws", []Application{held}, "runner-2", true))
	ok(r.RecordConflict("ws", "cand-1", []string{"a-pin", "a-rule"}, "confirm_rejected", "runner-1"))
	ok(r.ResolveConflict("ws", "cand-1", "clerk-1"))
	ok(r.ApproveResolution("ws", "cand-1", "lead-1"))
	step()
	ok(r.DismissRestatement("ws", "line-1", "line-2", "clerk-1"))
	ok(r.ApproveDismissal("ws", "line-1", "line-2", "lead-1"))
	later := journalRevision()
	later.From = "2026-09-01"
	later.Components[3].Route = RoutePlatform
	ok(r.RecordEligibility("ws", "c1", 2, later, "author-1"))
	ok(r.ApproveEligibility("ws", "c1", 2, "approver-1"))
	step()
	ok(r.RecordEligibility("ws2", "c9", 1, resale(), "author-2"))
	ok(r.WithdrawEligibility("ws2", "c9", 1, "author-2"))
}

func TestEveryOpKindRestoresToEqualReads(t *testing.T) {
	r, clock, recorder := journaled(t, journalLimits())
	everyKind(t, r, clock)
	kinds := map[string]bool{}
	for _, op := range recorder.ops {
		kinds[op.Kind] = true
	}
	for _, k := range []string{OpEligibility, OpEligibilityApproval, OpEligibilityWithdrawal, OpBatch, OpHold, OpConfirm, OpConfirmPinned, OpRelease, OpReversal, OpReversalApproval,
		OpReversalCancel, OpExternal, OpExternalApproval, OpConflict, OpConflictResolve, OpConflictApproval, OpDismissal, OpDismissalApproval} {
		if !kinds[k] {
			t.Errorf("no %s record", k)
		}
	}
	again, err := restored(t, journalLimits(), recorder.ops)
	if err != nil {
		t.Fatal(err)
	}
	if dump(again, clock.read()) != dump(r, clock.read()) {
		t.Fatalf("restored state differs:\n%s\n---\n%s", dump(again, clock.read()), dump(r, clock.read()))
	}
	if h, _ := again.Hold("ws", routeHoldID(Application{Scope: Scope{Contract: "c1", Component: "open", Instance: "o-1"}, Start: "2026-03-01", End: "2026-04-01"})); h.Count != 2 || h.State != HoldHeld {
		t.Fatalf("hold: %+v", h)
	}
	count := len(recorder.ops)
	repeats(t, r)
	if len(recorder.ops) != count {
		t.Fatalf("repeats wrote %d records", len(recorder.ops)-count)
	}
}

func repeats(t testing.TB, r *Registry) {
	t.Helper()
	ok := func(_ any, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ok(r.ApproveEligibility("ws", "c1", 1, "approver-1"))
	ok(r.Release("ws", "a-jun", "runner-1"))
	if _, _, err := r.Confirm("ws", []string{"u-1"}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.ConfirmPinned("ws", []string{"a-pin"}, "runner-1"); err != nil {
		t.Fatal(err)
	}
	ok(r.ApproveReversal("ws", "rv-1", "lead-1"))
	ok(r.CancelReversal("ws", "rv-2", "clerk-1"))
	ok(r.ApproveExternal("ws", "x-q1", "lead-1"))
	ok(r.ResolveConflict("ws", "cand-1", "clerk-1"))
	ok(r.ApproveResolution("ws", "cand-1", "lead-1"))
	ok(r.DismissRestatement("ws", "line-1", "line-2", "clerk-1"))
	ok(r.ApproveDismissal("ws", "line-1", "line-2", "lead-1"))
	ok(r.WithdrawEligibility("ws2", "c9", 1, "author-2"))
	if d, _ := r.Reserve("ws", monthly("z", "c1", "fee-2", "2026-05-01", "2026-06-01", "1"), "runner-1"); d.Reason != ReasonAlreadyClaimed {
		t.Fatalf("a refusal: %+v", d)
	}
	if _, err := r.Check("ws", []Application{monthly("z", "c1", "fee-2", "2026-08-01", "2026-09-01", "1")}, "runner-1", true); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRefusesBrokenJournals(t *testing.T) {
	r, clock, recorder := journaled(t, journalLimits())
	everyKind(t, r, clock)
	ops := recorder.ops
	batchAt := -1
	for index, op := range ops {
		if op.Kind == OpBatch && op.Applications[0].ID == "u-1" {
			batchAt = index
		}
	}
	at := func(index int) []Op { return append([]Op{}, ops[:index+1]...) }
	mutate := func(index int, change func(*Op)) []Op {
		out := append([]Op{}, ops...)
		copied := out[index]
		change(&copied)
		out[index] = copied
		return out
	}
	overlap := Op{Kind: OpBatch, At: ops[batchAt].At, Workspace: "ws", Actor: "runner-1", Applications: []Application{monthly("o", "c1", "fee-1", "2026-03-15", "2026-04-15", "1")}}
	overCapacity := ops[batchAt]
	overCapacity.Applications = []Application{usage("u-2", "c1", "line-1", "91", "1")}
	overReverse := Op{Kind: OpReversal, At: ops[len(ops)-1].At, Workspace: "ws", Actor: "clerk-1", Reversal: &Reversal{ID: "rv-9", Application: "u-1", Quantity: "7", Amount: "1"}}
	cases := map[string][]Op{
		"overlap":        append(at(batchAt), overlap),
		"over capacity":  append(at(batchAt), overCapacity),
		"over reversal":  append(append([]Op{}, ops...), overReverse),
		"duplicate":      append(at(batchAt), ops[batchAt]),
		"unknown kind":   mutate(batchAt, func(op *Op) { op.Kind = "rewrite" }),
		"no time":        mutate(batchAt, func(op *Op) { op.At = time.Time{} }),
		"no first time":  mutate(0, func(op *Op) { op.At = time.Time{} }),
		"local time":     mutate(batchAt, func(op *Op) { op.At = op.At.In(time.FixedZone("x", 3600)) }),
		"earlier time":   mutate(batchAt, func(op *Op) { op.At = start.Add(-time.Hour) }),
		"no revision":    mutate(0, func(op *Op) { op.Revision = nil }),
		"no reversal":    mutate(batchAt+0, func(op *Op) { op.Kind, op.Applications = OpReversal, nil }),
		"no application": mutate(batchAt, func(op *Op) { op.Kind, op.Applications = OpExternal, nil }),
		"self approval":  mutate(1, func(op *Op) { op.Actor = "author-1" }),
		"missing first":  append([]Op{}, ops[1:]...),
		"non-canonical amount": mutate(batchAt, func(op *Op) {
			op.Applications = append([]Application{}, op.Applications...)
			op.Applications[0].Amount = "5.0"
		}),
		"unsorted instances": mutate(0, func(op *Op) {
			rev := copyRevision(*op.Revision)
			rev.Components[1].Instances = []string{"fee-2", "fee-1", "fee-1.rule"}
			op.Revision = &rev
		}),
		"refused hold": append(at(batchAt), Op{Kind: OpHold, At: ops[batchAt].At, Workspace: "ws", Actor: "runner-1", Applications: []Application{monthly("q", "c1", "fee-2", "2026-10-01", "2026-11-01", "1")}}),
	}
	for name, broken := range cases {
		again, err := restored(t, journalLimits(), broken)
		if !errors.Is(err, ErrConfig) || !again.Failed() {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := again.RecordEligibility("ws", "c7", 1, resale(), "author-1"); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: a failed registry still writes: %v", name, err)
		}
	}
	smaller := journalLimits()
	smaller.Applications = 3
	if _, err := restored(t, smaller, ops); !errors.Is(err, ErrConfig) {
		t.Fatalf("smaller limits: %v", err)
	}
}

func TestRestorePreconditions(t *testing.T) {
	r, _ := openWith(t)
	if err := r.Restore(nil, nil); kind(err) != "invalid" {
		t.Fatal(err)
	}
	r.Application("ws", "probe")
	if err := r.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Fatalf("a used registry: %v", err)
	}
	failed, _ := NewRegistry(testProfile(t), testLimits(), time.Now)
	if err := failed.Restore([]Op{{Kind: OpRelease, Workspace: "ws", Actor: "a", ID: "x"}}, &tape{}); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if err := failed.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Fatalf("after a failed restore: %v", err)
	}
	fresh, _ := NewRegistry(testProfile(t), testLimits(), time.Now)
	if err := fresh.Restore(nil, &tape{}); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Fatalf("twice: %v", err)
	}
}

func TestRecorderFailures(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	recorder.fail = fmt.Errorf("full: %w", ErrNotRecorded)
	if _, err := r.RecordEligibility("ws", "c1", 1, journalRevision(), "author-1"); !errors.Is(err, ErrNotRecorded) || r.Failed() {
		t.Fatalf("not recorded: %v", err)
	}
	if _, err := r.Eligibility("ws", "c1", 1); kind(err) != "not_found" {
		t.Fatal("nothing changed")
	}
	recorder.fail = nil
	eligible(t, r, "c1", 1, journalRevision())
	recorder.fail = fmt.Errorf("disk")
	if _, _, err := r.ReserveBatch("ws", []Application{monthly("a", "c1", "fee-1", "2026-03-01", "2026-04-01", "1")}, "runner-1"); !errors.Is(err, ErrJournal) || !r.Failed() {
		t.Fatalf("failed: %v", err)
	}
	if _, err := r.Application("ws", "a"); kind(err) != "not_found" {
		t.Fatal("the batch is rolled back")
	}
	recorder.fail = nil
	if _, err := r.Release("ws", "a", "runner-1"); kind(err) != "not_found" {
		t.Fatal(err)
	}
	if _, err := r.RecordEligibility("ws", "c2", 1, journalRevision(), "author-1"); !errors.Is(err, ErrJournal) {
		t.Fatalf("no more writes: %v", err)
	}
	if v, err := r.Eligibility("ws", "c1", 1); err != nil || v.Approver != "approver-1" {
		t.Fatal("reads go on")
	}
}

func TestVerifyFindsBrokenState(t *testing.T) {
	cases := map[string]func(s *space){
		"overlap": func(s *space) { s.applications["x-apr"].a.Start = "2026-03-01" },
		"scope missing": func(s *space) {
			scope := s.applications["u-1"].a.Scope
			s.scopes[scope] = slices.DeleteFunc(slices.Clone(s.scopes[scope]), func(app *application) bool { return app.a.ID == "u-1" })
		},
		"reversal unlisted": func(s *space) { s.applications["u-1"].reversals = nil },
		"source two scopes": func(s *space) {
			app := s.applications["u-2"]
			old := app.a.Scope
			s.scopes[old] = slices.DeleteFunc(slices.Clone(s.scopes[old]), func(other *application) bool { return other == app })
			app.a.Scope.Instance = "main-2"
			s.scopes[app.a.Scope] = []*application{app}
		},
		"over capacity": func(s *space) { s.applications["u-1"].a.Quantity = "1000" },
		"over reversal": func(s *space) { s.reversals["rv-1"].r.Quantity = "11" },
		"identifier":    func(s *space) { s.applications["u-1"].a.ID = "u-9" },
		"two currencies": func(s *space) {
			s.applications["x-apr"].a.Currency = "EUR"
		},
		"source scope":   func(s *space) { s.sources["line-1"].apps = nil },
		"orphan hold":    func(s *space) { s.holds[ConflictHoldID("cand-1")].v.Applications = []string{"gone"} },
		"dismissal pair": func(s *space) { s.dismissals[pairKey("line-1", "line-2")].v.Other = "line-3" },
		"orphan reversal": func(s *space) {
			s.reversals["rv-1"].r.Application = "a-pin"
		},
		"two capacities": func(s *space) { s.sources["line-1"].quantity = "99" },
		"revision order": func(s *space) { s.contracts["c1"][0].number = 2 },
		"scope twice": func(s *space) {
			scope := s.applications["u-1"].a.Scope
			s.scopes[scope] = append(s.scopes[scope], s.applications["u-1"])
		},
		"reversal twice": func(s *space) { s.reversals["rv-9"] = s.reversals["rv-1"] },
		"reversal list": func(s *space) {
			s.applications["u-1"].reversals = append(s.applications["u-1"].reversals, s.reversals["rv-2"], s.reversals["rv-2"])
		},
		"hold identifier": func(s *space) { s.holds["h-other"] = s.holds[ConflictHoldID("cand-1")] },
		"source member": func(s *space) {
			s.sources["line-2"] = &source{quantity: "100", amount: "50", currency: "USD", apps: s.sources["line-1"].apps}
		},
		"withdrawn approval": func(s *space) { s.contracts["c1"][0].withdrawnBy = "author-1" },
		"unconfirmed reversal": func(s *space) {
			s.applications["u-1"].state = StateReserved
		},
	}
	for name, corrupt := range cases {
		r, clock, recorder := journaled(t, journalLimits())
		everyKind(t, r, clock)
		again, err := restored(t, journalLimits(), recorder.ops)
		if err != nil {
			t.Fatal(err)
		}
		again.mu.Lock()
		if err := again.verify(); err != nil {
			t.Fatalf("%s: clean state: %v", name, err)
		}
		corrupt(again.workspaces["ws"])
		if err := again.verify(); err == nil {
			t.Errorf("%s: not found", name)
		}
		again.mu.Unlock()
	}
	r, clock, recorder := journaled(t, journalLimits())
	everyKind(t, r, clock)
	for name, limits := range map[string]func(*Limits){"workspaces": func(l *Limits) { l.Workspaces = 1 }, "holds": func(l *Limits) { l.Holds = 0 },
		"contracts": func(l *Limits) { l.Contracts = 0 }, "applications": func(l *Limits) { l.Applications = 3 }, "sources": func(l *Limits) { l.Sources = 0 },
		"dismissals": func(l *Limits) { l.Dismissals = 0 }, "revisions": func(l *Limits) { l.Revisions = 1 }, "components": func(l *Limits) { l.Components = 1 },
		"reversals": func(l *Limits) { l.Reversals = 1 }} {
		again, _ := restored(t, journalLimits(), recorder.ops)
		changed := again.limits
		limits(&changed)
		again.mu.Lock()
		again.limits = changed
		if err := again.verify(); err == nil {
			t.Errorf("limit %s: not found", name)
		}
		again.mu.Unlock()
	}
}

type refusing struct{ err error }

func (f refusing) Record(Op) error { return f.err }

func TestEveryWriteJournalsBeforeItChanges(t *testing.T) {
	r, clock, recorder := journaled(t, journalLimits())
	everyKind(t, r, clock)
	for index, op := range recorder.ops {
		for _, failure := range []error{ErrNotRecorded, errors.New("disk")} {
			at := op.At
			again, err := NewRegistry(testProfile(t), journalLimits(), func() time.Time { return at })
			if err != nil {
				t.Fatal(err)
			}
			if err := again.Restore(recorder.ops[:index], refusing{failure}); err != nil {
				t.Fatal(err)
			}
			before := dump(again, at)
			err = again.dispatch(op)
			if !errors.Is(err, ErrNotRecorded) && !errors.Is(err, ErrJournal) || dump(again, at) != before {
				t.Fatalf("record %d (%s) with %v: %v", index, op.Kind, failure, err)
			}
			if again.Failed() != (failure != ErrNotRecorded) {
				t.Fatalf("record %d (%s): failed %v", index, op.Kind, again.Failed())
			}
		}
	}
}
