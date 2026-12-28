package focusconn

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

var registeredAt = time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)

func request(account, scope string) Request {
	return Request{Workspace: "ws-one", Actor: "user-a", Setup: "setup-1", SetupSeq: 8, Cloud: "aws", Label: "Billed export", Provider: "sample-provider-01",
		Account: account, Scope: scope, SourceVersion: "focus-1.2-export", Target: "focus-1.2-subset", At: registeredAt}
}

func registered(t *testing.T, st *Store, r Request) Connection {
	t.Helper()
	op, err := st.Register(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(op); err != nil {
		t.Fatal(err)
	}
	return *op.Register
}

func complete(at time.Time, revision int, execution, sha string, rows int64) Check {
	return Check{At: at, Trigger: TriggerPoll, Period: "2026-11", Document: "aws:demo:2026-11", State: Complete, Revision: revision, ExecutionID: execution,
		Manifest: strings.Repeat("a", 64), Files: []File{{Name: "demo-00001.csv.gz", SHA256: sha, Bytes: 10, Rows: rows}}, FileCount: 1, Rows: rows, ExpectedRows: rows}
}

func registerDelivery(t *testing.T, st *Store, c Check) {
	t.Helper()
	planned, register := st.Plan("ws-one", "conn-1", c)
	if !register {
		t.Fatalf("not registered: %+v", planned)
	}
	planned.Outcome, planned.Files[0].Artifact = Registered, "upload-"+planned.ExecutionID
	op, write := st.Record("ws-one", "conn-1", planned)
	if !write {
		t.Fatal("a registration is always journaled")
	}
	if err := st.Apply(op); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationDerivesTheRecordAndRefusesOverlap(t *testing.T) {
	st := New()
	c := registered(t, st, request("111122223333", ScopeAccount))
	if c.ID != "conn-1" || c.Grain != GrainMonth || c.WindowStart != "2026-11" || c.Lateness != 604800 || c.Replacements != 100 ||
		len(c.Domains) != 1 || c.Domains[0] != "aws:account:111122223333" || c.State != StateActive {
		t.Fatalf("%+v", c)
	}
	var overlap *OverlapError
	if _, err := st.Register(request("111122223333", ScopeAccount)); !errors.As(err, &overlap) || overlap.Reason != OverlapSameAccount || overlap.With != "conn-1" {
		t.Errorf("same account %v", err)
	}
	if _, err := st.Register(request("999988887777", ScopeOrganization)); !errors.As(err, &overlap) || overlap.Reason != OverlapOrganization {
		t.Errorf("organization over an account %v", err)
	}
	other := request("111122223333", ScopeAccount)
	other.Workspace = "ws-two"
	if _, err := st.Register(other); err != nil {
		t.Errorf("another workspace %v", err)
	}
	azure := request("111122223333", ScopeAccount)
	azure.Cloud = "azure"
	if _, err := st.Register(azure); err != nil {
		t.Errorf("another cloud %v", err)
	}
	if c := registered(t, st, request("444455556666", ScopeAccount)); c.ID != "conn-2" {
		t.Errorf("second %s", c.ID)
	}
	for name, change := range map[string]func(*Request){
		"account": func(r *Request) { r.Account = "12345" }, "scope": func(r *Request) { r.Scope = "billing_group" }, "actor": func(r *Request) { r.Actor = "" },
		"time": func(r *Request) { r.At = time.Time{} }, "seq": func(r *Request) { r.SetupSeq = 0 }, "cloud": func(r *Request) { r.Cloud = "AWS" },
	} {
		r := request("777788889999", ScopeAccount)
		change(&r)
		if _, err := st.Register(r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s %v", name, err)
		}
	}
}

func TestOrganizationsOfDifferentAccountsDoNotOverlap(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeOrganization))
	if _, err := st.Register(request("444455556666", ScopeOrganization)); err != nil {
		t.Error(err)
	}
	var overlap *OverlapError
	if _, err := st.Register(request("444455556666", ScopeAccount)); !errors.As(err, &overlap) || overlap.Reason != OverlapOrganization {
		t.Errorf("an account beside an organization %v", err)
	}
}

func TestReplayRebuildsTheSameStateAndRefusesBrokenOps(t *testing.T) {
	st := New()
	var ops []Op
	first, _ := st.Register(request("111122223333", ScopeAccount))
	ops = append(ops, first)
	if err := st.Apply(first); err != nil {
		t.Fatal(err)
	}
	c := complete(registeredAt.Add(time.Hour), 1, "exec-1", strings.Repeat("b", 64), 3)
	planned, _ := st.Plan("ws-one", "conn-1", c)
	planned.Outcome, planned.Files[0].Artifact = Registered, "upload-1"
	op, _ := st.Record("ws-one", "conn-1", planned)
	ops = append(ops, op)
	if err := st.Apply(op); err != nil {
		t.Fatal(err)
	}
	resume, _ := st.Resume("ws-one", "conn-1", "user-b", registeredAt.Add(2*time.Hour))
	ops = append(ops, resume)
	if err := st.Apply(resume); err != nil {
		t.Fatal(err)
	}
	again := New()
	for _, op := range ops {
		if err := again.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	at := registeredAt.Add(3 * time.Hour)
	want, _ := st.Get("ws-one", "conn-1", at)
	got, _ := again.Get("ws-one", "conn-1", at)
	if got.Seq != 3 || len(got.Revisions) != 1 || got.Revisions[0].Artifact != "upload-1" || got.Status != want.Status || !got.LastDelivery.Equal(want.LastDelivery) || !got.ResumedAt.Equal(want.ResumedAt) {
		t.Fatalf("%+v", got)
	}
	broken := []Op{ops[1], first}
	fresh := New()
	if err := fresh.Apply(broken[0]); !errors.Is(err, ErrReplay) {
		t.Errorf("a check before its registration %v", err)
	}
	if err := again.Apply(first); !errors.Is(err, ErrReplay) {
		t.Errorf("a repeated registration %v", err)
	}
	if err := again.Apply(ops[1]); !errors.Is(err, ErrReplay) {
		t.Errorf("a repeated check %v", err)
	}
	tampered := *ops[1].Check
	tampered.Files = append([]File{}, tampered.Files...)
	tampered.Files[0].Artifact = ""
	if err := again.Apply(Op{Kind: KindCheck, At: tampered.At, Workspace: "ws-one", Connection: "conn-1", Seq: 4, Actor: "connection:conn-1", Check: &tampered}); !errors.Is(err, ErrReplay) {
		t.Errorf("a registration without an artifact %v", err)
	}
	bad := *first.Register
	bad.Lateness = MaxLatenessSeconds + 1
	if err := New().Apply(Op{Kind: KindRegister, At: first.At, Workspace: "ws-one", Connection: "conn-1", Seq: 1, Actor: "user-a", Register: &bad}); !errors.Is(err, ErrReplay) {
		t.Errorf("lateness beyond the cap %v", err)
	}
}

func TestDeliveriesSupersedeAndDuplicatesAreNoOps(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	at := registeredAt.Add(time.Minute)
	first := complete(at, 1, "exec-1", strings.Repeat("b", 64), 3)
	registerDelivery(t, st, first)
	again := complete(at.Add(time.Hour), 1, "exec-1", strings.Repeat("b", 64), 3)
	if planned, register := st.Plan("ws-one", "conn-1", again); register || planned.Outcome != Duplicate {
		t.Errorf("same execution %+v", planned)
	} else if _, write := st.Record("ws-one", "conn-1", planned); write {
		t.Error("a duplicate was journaled")
	}
	sameBytes := complete(at.Add(2*time.Hour), 2, "exec-2", strings.Repeat("b", 64), 3)
	if planned, register := st.Plan("ws-one", "conn-1", sameBytes); register || planned.Outcome != Duplicate {
		t.Errorf("same bytes %+v", planned)
	}
	registerDelivery(t, st, complete(at.Add(3*time.Hour), 3, "exec-3", strings.Repeat("c", 64), 4))
	older := complete(at.Add(4*time.Hour), 2, "exec-2", strings.Repeat("d", 64), 3)
	planned, register := st.Plan("ws-one", "conn-1", older)
	if register || planned.Outcome != Superseded {
		t.Errorf("older %+v", planned)
	}
	op, write := st.Record("ws-one", "conn-1", planned)
	if !write || st.Apply(op) != nil {
		t.Fatal("a superseded delivery is journaled once")
	}
	if _, write := st.Record("ws-one", "conn-1", planned); write {
		t.Error("an unchanged superseded delivery was journaled twice")
	}
	view, _ := st.Get("ws-one", "conn-1", at.Add(5*time.Hour))
	if len(view.Revisions) != 2 || view.Revisions[0].Revision != 1 || view.Revisions[1].Revision != 3 || view.Status != StatusReceiving {
		t.Errorf("%+v", view.Revisions)
	}
	two := complete(at.Add(5*time.Hour), 4, "exec-4", strings.Repeat("e", 64), 3)
	two.FileCount, two.Files = 2, append(two.Files, File{Name: "demo-00002.csv.gz", SHA256: strings.Repeat("f", 64), Bytes: 1, Rows: 1})
	if planned, register := st.Plan("ws-one", "conn-1", two); register || planned.Outcome != Held || planned.Reason != ReasonMultipleFiles {
		t.Errorf("two files %+v", planned)
	}
	empty := complete(at.Add(5*time.Hour), 4, "exec-4", strings.Repeat("e", 64), 0)
	if planned, register := st.Plan("ws-one", "conn-1", empty); register || planned.Reason != ReasonNoRows {
		t.Errorf("no rows %+v", planned)
	}
}

func TestReplacementLimitHoldsNextRevision(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	at := registeredAt.Add(time.Minute)
	for n := 1; n <= ReplacementLimit+1; n++ {
		registerDelivery(t, st, complete(at.Add(time.Duration(n)*time.Hour), n, fmt.Sprintf("exec-%d", n), fmt.Sprintf("%064x", n), 3))
	}
	planned, register := st.Plan("ws-one", "conn-1", complete(at.Add(110*time.Hour), ReplacementLimit+2, "exec-over", strings.Repeat("9", 64), 3))
	if register || planned.Outcome != Held || planned.Reason != ReasonReplacementLimit {
		t.Errorf("%+v", planned)
	}
}

func TestALateFirstDeliveryIsMarked(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	c := complete(time.Date(2026, 12, 8, 0, 0, 1, 0, time.UTC), 1, "exec-1", strings.Repeat("b", 64), 3)
	planned, register := st.Plan("ws-one", "conn-1", c)
	if !register || !planned.Late {
		t.Errorf("%+v", planned)
	}
	c.At = time.Date(2026, 12, 7, 23, 59, 0, 0, time.UTC)
	if planned, _ := st.Plan("ws-one", "conn-1", c); planned.Late {
		t.Error("within lateness")
	}
}

func TestNonCompleteStatesAreJournaledOnlyWhenTheyChange(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	at := registeredAt.Add(15 * time.Second)
	for i, c := range []Check{{State: Awaiting}, {State: Awaiting}, {State: Partial, Document: "aws:demo:2026-11", Revision: 1, ExecutionID: "exec-1", Rows: 2, ExpectedRows: 3},
		{State: Denied}, {State: Failed, Reason: ReasonNotConfigured}, {State: Failed, Reason: ReasonNotConfigured}} {
		c.At, c.Trigger, c.Period = at.Add(time.Duration(i)*time.Minute), TriggerPoll, "2026-11"
		op, write := st.Record("ws-one", "conn-1", c)
		if write != (i != 1 && i != 5) {
			t.Errorf("%d %s write %v", i, c.State, write)
		}
		if write {
			if err := st.Apply(op); err != nil {
				t.Fatalf("%d %v", i, err)
			}
		}
	}
	view, _ := st.Get("ws-one", "conn-1", at.Add(time.Hour))
	if len(view.Checks) != 4 || view.Status != StatusAttention || len(view.Revisions) != 0 {
		t.Errorf("%+v", view)
	}
	bad := Check{At: at.Add(time.Hour), Trigger: TriggerPoll, Period: "2026-11", State: Awaiting, Outcome: Registered}
	if err := st.Apply(Op{Kind: KindCheck, At: bad.At, Workspace: "ws-one", Connection: "conn-1", Seq: view.Seq + 1, Actor: "connection:conn-1", Check: &bad}); !errors.Is(err, ErrReplay) {
		t.Errorf("an outcome without a delivery %v", err)
	}
}

func TestTheHistoryIsBounded(t *testing.T) {
	st := New()
	registered(t, st, request("111122223333", ScopeAccount))
	at := registeredAt
	for i := 0; i < MaxChecks+20; i++ {
		state := Awaiting
		if i%2 == 1 {
			state = Denied
		}
		op, write := st.Record("ws-one", "conn-1", Check{At: at.Add(time.Duration(i+1) * time.Minute), Trigger: TriggerPoll, Period: "2026-11", State: state})
		if !write || st.Apply(op) != nil {
			t.Fatal(i)
		}
	}
	view, _ := st.Get("ws-one", "conn-1", at.Add(2*time.Hour))
	if len(view.Checks) != MaxChecks {
		t.Errorf("%d", len(view.Checks))
	}
}
