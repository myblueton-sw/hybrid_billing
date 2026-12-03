package contracts

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func policyWith(change func(*Policy)) Policy {
	policy := testPolicy
	change(&policy)
	return policy
}

func TestTheWorkspaceBound(t *testing.T) {
	b := open(t, Limits{Workspaces: 1, Contracts: 3, Writes: 10, Reserve: 2, Batch: 4})
	start := evs(t, "a start 2027-01-01 1")
	if _, err := b.r.Amend("w1", "c1", 0, "x", nil, start, "", &testPolicy); err != nil {
		t.Fatal(err)
	}
	if _, err := b.r.Amend("w2", "c1", 0, "x", nil, start, "", &testPolicy); !errors.Is(err, ErrLimit) {
		t.Errorf("a second workspace beyond the bound: %v", err)
	}
	if _, err := b.r.Sequence("w2", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("the refused workspace holds a contract: %v", err)
	}
	if version, _ := b.r.QueryVersion("w2"); version != 0 {
		t.Errorf("the refused workspace moved to %d", version)
	}
	if _, err := b.r.Amend("w1", "c2", 0, "x", nil, start, "", &testPolicy); err != nil {
		t.Errorf("a second contract in the same workspace: %v", err)
	}
	if _, err := b.r.Void("w1", "c1", 1, "v", day(t, "2026-12-03")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.r.Void("w1", "c2", 1, "v", day(t, "2026-12-03")); err != nil {
		t.Fatal(err)
	}
	if _, err := b.r.Amend("w2", "c9", 0, "x", nil, start, "", &testPolicy); !errors.Is(err, ErrLimit) {
		t.Errorf("voided contracts stop counting their workspace: %v", err)
	}
	two := open(t, Limits{Workspaces: 2, Contracts: 1, Writes: 10, Reserve: 2, Batch: 4})
	for _, c := range []struct {
		workspace string
		err       error
	}{{"w1", nil}, {"w2", nil}, {"w3", ErrLimit}, {"w1", ErrLimit}} {
		if _, err := two.r.Amend(c.workspace, "c-"+c.workspace+"-"+two.next(), 0, "x", nil, start, "", &testPolicy); !errors.Is(err, c.err) && !(err == nil && c.err == nil) {
			t.Errorf("%s: %v; want %v", c.workspace, err, c.err)
		}
	}
}

func TestTheFirstPolicy(t *testing.T) {
	b := open(t, testLimits)
	start := evs(t, "a start 2026-06-01 1")
	if _, err := b.r.Amend("w1", "c1", 0, "x", nil, start, "", nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("a first batch without a policy: %v", err)
	}
	if _, err := b.r.Sequence("w1", "c1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a refused first batch created the contract: %v", err)
	}
	for name, policy := range map[string]Policy{
		"an effective day":    policyWith(func(p *Policy) { p.From = day(t, "2026-06-01") }),
		"no day basis":        policyWith(func(p *Policy) { p.Days = "" }),
		"a thirty-day basis":  policyWith(func(p *Policy) { p.Days = "thirty_days" }),
		"no suspended rule":   policyWith(func(p *Policy) { p.Suspended = "" }),
		"no remainder":        policyWith(func(p *Policy) { p.Remainder = "" }),
		"a negative grace":    policyWith(func(p *Policy) { p.GraceDays = -1 }),
		"a grace over a year": policyWith(func(p *Policy) { p.GraceDays = MaxGraceDays + 1 }),
		"no cycle":            policyWith(func(p *Policy) { p.Cycle = "" }),
		"a yearly cycle":      policyWith(func(p *Policy) { p.Cycle = "yearly" }),
		"another remainder":   policyWith(func(p *Policy) { p.Remainder = "refund" }),
		"another rule":        policyWith(func(p *Policy) { p.Suspended = "half" }),
		"the zero value":      {},
	} {
		if _, err := b.r.Amend("w1", "c1", 0, "x", nil, start, "", &policy); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	first := policyWith(func(p *Policy) {
		p.GraceDays, p.Cycle, p.Suspended, p.Remainder = MaxGraceDays, Quarterly, BillSuspended, NoRefund
	})
	if _, err := b.r.Amend("w1", "c1", 0, "x", nil, start, "", &first); err != nil {
		t.Fatal(err)
	}
	first.GraceDays = 1
	if versions, _ := b.r.Policies("w1", "c1", 1); len(versions) != 1 || versions[0].GraceDays != MaxGraceDays || versions[0].Cycle != Quarterly {
		t.Errorf("the stored policy %+v follows the caller's value", versions)
	}
	first.GraceDays = MaxGraceDays
	if versions, _ := b.r.Policies("w1", "c1", 0); len(versions) != 0 {
		t.Errorf("a policy before the first write %+v", versions)
	}
	records, _ := b.r.Records("w1", "c1")
	if records[0].Policy == nil || *records[0].Policy != first {
		t.Errorf("the first record carries %+v", records[0].Policy)
	}
	records[0].Policy.GraceDays = 3
	if again, _ := b.r.Records("w1", "c1"); again[0].Policy.GraceDays != MaxGraceDays {
		t.Error("a caller changed a stored record through its policy")
	}
	if replay, err := b.r.Amend("w1", "c1", 0, "x", nil, start, "", &first); err != nil || !replay.Replay {
		t.Errorf("the same first write again: %+v %v", replay, err)
	}
	if _, err := b.r.Amend("w1", "c1", 0, "x", nil, start, "", &testPolicy); !errors.Is(err, ErrConflict) {
		t.Errorf("the same write with another policy: %v", err)
	}
	if _, err := b.r.Amend("w1", "c1", 1, "y", nil, evs(t, "r renew 2026-06-10"), "", &testPolicy); !errors.Is(err, ErrInvalid) {
		t.Errorf("a later batch with a policy: %v", err)
	}
	if _, err := b.r.Amend("w1", "c1", 1, "y", nil, evs(t, "r renew 2026-06-10"), "", nil); err != nil {
		t.Errorf("a later batch without one: %v", err)
	}
}

func TestPolicyVersions(t *testing.T) {
	b := open(t, testLimits)
	today := day(t, "2026-12-03")
	b.want("the start", b.amend("", nil, "a start 2027-01-15 1"), nil)
	set := func(write string, policy Policy) error {
		_, err := b.r.SetPolicy("w1", "c1", b.sequence(), write, policy, today)
		return err
	}
	monthly := func(from string, change func(*Policy)) Policy {
		return policyWith(func(p *Policy) {
			p.From = day(t, from)
			change(p)
		})
	}
	quarterly := func(from string) Policy { return monthly(from, func(p *Policy) { p.Cycle = Quarterly }) }
	same := func(*Policy) {}
	refused := []struct {
		name   string
		policy Policy
		err    error
	}{
		{"no effective day", policyWith(same), ErrInvalid},
		{"an invalid field", monthly("2027-02-01", func(p *Policy) { p.GraceDays = -1 }), ErrInvalid},
		{"a day that is not a period start", monthly("2027-02-15", same), ErrRejected},
		{"a day before today", monthly("2026-12-01", same), ErrRejected},
		{"a quarterly cycle off a quarter start", quarterly("2027-02-01"), ErrRejected},
	}
	for index, c := range refused {
		b.want(c.name, set(fmt.Sprintf("p-refused-%d", index), c.policy), c.err)
	}
	b.want("a policy from the next month", set("p1", monthly("2027-01-01", func(p *Policy) { p.GraceDays = 5 })), nil)
	b.want("a quarterly cycle on a quarter start", set("p2", quarterly("2027-04-01")), nil)
	b.want("a monthly cycle off a quarter start while quarterly is in force", set("p3", monthly("2027-05-01", same)), ErrRejected)
	b.want("a monthly cycle on a quarter start", set("p3", monthly("2027-07-01", func(p *Policy) { p.Suspended = BillSuspended })), nil)
	before := b.sequence()
	held, _ := b.r.Policies("w1", "c1", before)
	if len(held) != 4 || held[0].From != (Day{}) || held[1].GraceDays != 5 || held[2].Cycle != Quarterly || held[3].Suspended != BillSuspended {
		t.Fatalf("held %+v", held)
	}
	b.want("a version that supersedes the versions from its day on", set("p4", monthly("2027-03-01", func(p *Policy) { p.GraceDays = 30 })), nil)
	if now, _ := b.r.Policies("w1", "c1", b.sequence()); len(now) != 3 || now[1].GraceDays != 5 || now[2].GraceDays != 30 {
		t.Errorf("after superseding %+v", now)
	}
	if then, _ := b.r.Policies("w1", "c1", before); !reflect.DeepEqual(then, held) {
		t.Errorf("an earlier knowledge point changed %+v", then)
	}
	b.want("a version that supersedes one with the same day", set("p5", monthly("2027-03-01", func(p *Policy) { p.GraceDays = 31 })), nil)
	if now, _ := b.r.Policies("w1", "c1", b.sequence()); len(now) != 3 || now[2].GraceDays != 31 {
		t.Errorf("the same day twice %+v", now)
	}
	if replay, err := b.r.SetPolicy("w1", "c1", 0, "p5", monthly("2027-03-01", func(p *Policy) { p.GraceDays = 31 }), today); err != nil || !replay.Replay {
		t.Errorf("a repeated version %+v %v", replay, err)
	}
	if _, err := b.r.SetPolicy("w1", "c1", 0, "p5", monthly("2027-03-01", func(p *Policy) { p.GraceDays = 32 }), today); !errors.Is(err, ErrConflict) {
		t.Errorf("another version under a stored write: %v", err)
	}
	if _, err := b.r.SetPolicy("w1", "c1", b.sequence(), "p6", monthly("2027-03-01", same), Day{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("no today: %v", err)
	}
	if _, err := b.r.SetPolicy("w1", "missing", 0, "p", monthly("2027-03-01", same), today); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown contract: %v", err)
	}
	b.want("an end", b.amend("", nil, "e end 2027-06-01"), nil)
	b.want("a version from the end day", set("p7", monthly("2027-06-01", same)), ErrRejected)
	b.want("a version before the end day", set("p7", monthly("2027-05-01", same)), nil)

	l := open(t, Limits{Workspaces: 1, Contracts: 3, Writes: 2, Reserve: 2, Batch: 4})
	l.want("a start", l.amend("", nil, "a start 2026-06-01 1"), nil)
	l.want("a renewal", l.amend("", nil, "r renew 2026-06-10"), nil)
	if _, err := l.r.SetPolicy("w1", "c1", l.sequence(), "p", policyWith(func(p *Policy) { p.From = day(t, "2027-01-01") }), today); !errors.Is(err, ErrLimit) {
		t.Errorf("a version at the write limit: %v", err)
	}
	s := open(t, testLimits)
	s.want("an ended contract", s.amend("", nil, "a start 2026-06-01 1", "e end 2026-07-01"), nil)
	s.want("secured", s.secured("2026-07-01"), nil)
	s.want("settled", s.settle("2026-07-01"), nil)
	if _, err := s.r.SetPolicy("w1", "c1", s.sequence(), "p", policyWith(func(p *Policy) { p.From = day(t, "2026-06-01") }), day(t, "2026-05-01")); !errors.Is(err, ErrState) {
		t.Errorf("a version on a settled contract: %v", err)
	}
}

func TestProrateAt(t *testing.T) {
	p := profile(t)
	b := open(t, testLimits)
	b.want("a start in the middle of a month", b.amend("", nil, "a start 2026-06-10 1"), nil)
	amounts := prices(t, "1", "3000")
	at := func(point uint64, start, end string) (Result, error) {
		return b.r.ProrateAt(p, "w1", "c1", point, "base", span(t, start, end), amounts, 0, decimal.HalfUp)
	}
	if _, err := at(0, "2026-06-01", "2026-07-01"); !errors.Is(err, ErrPolicyMissing) {
		t.Errorf("before the first write: %v", err)
	}
	first, err := at(1, "2026-06-01", "2026-07-01")
	if err != nil || first.Total.String() != "2100" || first.Basis.Suspended != SkipSuspended || first.Basis.Point != 1 {
		t.Errorf("the start's own period %+v %v", first, err)
	}
	b.want("a suspension in January", b.amend("", nil, "b suspend 2027-01-11", "c resume 2027-01-21"), nil)
	if _, err := b.r.SetPolicy("w1", "c1", 2, "p", policyWith(func(p *Policy) { p.From, p.Suspended = day(t, "2027-01-01"), BillSuspended }), day(t, "2026-12-03")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		point      uint64
		start, end string
		rule       SuspendedRule
		total      string
	}{
		{2, "2027-01-01", "2027-02-01", SkipSuspended, "2032"},
		{3, "2027-01-01", "2027-02-01", BillSuspended, "3000"},
		{2, "2026-12-01", "2027-01-01", SkipSuspended, "3000"},
		{3, "2026-12-01", "2027-01-01", SkipSuspended, "3000"},
		{3, "2026-06-01", "2026-07-01", SkipSuspended, "2100"},
	} {
		got, err := at(c.point, c.start, c.end)
		segments, _ := b.r.SegmentsAt("w1", "c1", c.point, span(t, c.start, c.end))
		basis := Basis{WorkspaceID: "w1", ContractID: "c1", ChargeID: "base", Period: span(t, c.start, c.end), Point: c.point, Days: ActualDays, Suspended: c.rule, Scale: 0, Mode: decimal.HalfUp}
		want, _ := Prorate(p, basis, amounts, segments)
		if err != nil || got.Total.String() != c.total || !reflect.DeepEqual(got, want) {
			t.Errorf("%d %s: %s %v; want %s", c.point, c.start, got.Total, err, c.total)
		}
	}
	for _, c := range []struct {
		name       string
		point      uint64
		start, end string
	}{
		{"a period across a version", 3, "2026-12-15", "2027-01-15"},
		{"the same period before the version", 2, "2026-12-15", "2027-01-15"},
		{"a quarter while monthly is in force", 3, "2027-01-01", "2027-04-01"},
		{"a month cut short", 3, "2027-01-01", "2027-01-31"},
		{"a month that runs over", 3, "2027-01-01", "2027-02-02"},
		{"two months", 3, "2027-01-01", "2027-03-01"},
		{"a start month cut at the start", 1, "2026-06-10", "2026-07-01"},
	} {
		if _, err := at(c.point, c.start, c.end); !errors.Is(err, ErrNotPeriod) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := b.r.SetPolicy("w1", "c1", 3, "q", policyWith(func(p *Policy) { p.From, p.Cycle = day(t, "2027-04-01"), Quarterly }), day(t, "2026-12-03")); err != nil {
		t.Fatal(err)
	}
	quarter, err := at(4, "2027-04-01", "2027-07-01")
	segments, _ := b.r.SegmentsAt("w1", "c1", 4, span(t, "2027-04-01", "2027-07-01"))
	want, _ := Prorate(p, Basis{WorkspaceID: "w1", ContractID: "c1", ChargeID: "base", Period: span(t, "2027-04-01", "2027-07-01"), Point: 4, Days: ActualDays, Suspended: SkipSuspended, Scale: 0, Mode: decimal.HalfUp}, amounts, segments)
	if err != nil || quarter.Total.String() != "3000" || !reflect.DeepEqual(quarter, want) {
		t.Errorf("a quarter under the quarterly version %s %v", quarter.Total, err)
	}
	for _, c := range []struct {
		name       string
		point      uint64
		start, end string
	}{
		{"the quarter before the quarterly version", 3, "2027-04-01", "2027-07-01"},
		{"a month under the quarterly version", 4, "2027-04-01", "2027-05-01"},
		{"a quarter off a quarter start", 4, "2027-05-01", "2027-08-01"},
	} {
		if _, err := at(c.point, c.start, c.end); !errors.Is(err, ErrNotPeriod) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if _, err := at(4, "2027-03-01", "2027-04-01"); err != nil {
		t.Errorf("the last month before the quarterly version: %v", err)
	}
	if _, err := at(5, "2026-06-01", "2026-07-01"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a point beyond the sequence: %v", err)
	}
	if _, err := b.r.ProrateAt(p, "w1", "c1", 3, "base", Interval{}, amounts, 0, decimal.HalfUp); !errors.Is(err, ErrInvalid) {
		t.Errorf("no period: %v", err)
	}
	if _, err := b.r.ProrateAt(p, "w2", "c1", 1, "base", span(t, "2026-06-01", "2026-07-01"), amounts, 0, decimal.HalfUp); !errors.Is(err, ErrNotFound) {
		t.Errorf("another workspace: %v", err)
	}
	if _, err := at(3, "2027-03-01", "2027-04-01"); err != nil {
		t.Errorf("a later period: %v", err)
	}
	if _, err := b.r.ProrateAt(p, "w1", "c1", 3, "base", span(t, "2027-03-01", "2027-04-01"), amounts, 0, decimal.Mode(99)); !errors.Is(err, ErrInvalid) {
		t.Errorf("no rounding mode: %v", err)
	}
	var none *Registry
	if _, err := none.ProrateAt(p, "w1", "c1", 1, "base", span(t, "2026-06-01", "2026-07-01"), amounts, 0, decimal.HalfUp); !errors.Is(err, ErrInvalid) {
		t.Errorf("no registry: %v", err)
	}
	held := b.r.contracts[key{"w1", "c1"}]
	held.policies = append(held.policies, version{policy: policyWith(func(p *Policy) { p.From = day(t, "2027-05-01") }), added: 4})
	if _, err := at(4, "2027-04-01", "2027-07-01"); !errors.Is(err, ErrPolicyChanges) {
		t.Errorf("a version inside the quarter that the write rules cannot produce: %v", err)
	}
}

func TestVoid(t *testing.T) {
	today := day(t, "2026-12-03")
	b := open(t, testLimits)
	void := func(write string, on Day) error {
		_, err := b.r.Void(b.space, b.id, b.sequence(), write, on)
		return err
	}
	if err := void("v", today); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown contract: %v", err)
	}
	b.want("a future start", b.amend("", nil, "a start 2027-01-01 1"), nil)
	b.want("no today", void("v", Day{}), ErrInvalid)
	b.want("on the day before the start", void("v", day(t, "2026-12-31")), nil)
	if b.state() != PendingFinal || b.life(b.sequence()) != "" || b.life(1) != "a start 2027-01-01 1; " {
		t.Errorf("voided: %s %q", b.state(), b.life(b.sequence()))
	}
	if replay, err := b.r.Void(b.space, b.id, 0, "v", day(t, "2026-12-31")); err != nil || !replay.Replay || replay.Sequence != 2 {
		t.Errorf("the same void again %+v %v", replay, err)
	}
	if _, err := b.r.Void(b.space, b.id, 0, "v", today); !errors.Is(err, ErrConflict) {
		t.Errorf("the same write on another day: %v", err)
	}
	b.want("an already voided contract", void("v2", today), ErrRejected)
	if position, _, _ := b.r.CurrentPosition(b.space, b.id, day(t, "2027-02-01")); position.State != NotStarted {
		t.Errorf("a voided contract is %s", position.State)
	}
	b.want("settling a voided contract needs no grace", b.settle("2026-12-03"), nil)

	started := open(t, testLimits)
	started.want("a start today", started.amend("", nil, "a start 2026-12-03 1"), nil)
	if _, err := started.r.Void("w1", "c1", 1, "v", today); !errors.Is(err, ErrRejected) {
		t.Errorf("on the start day: %v", err)
	}
	if _, err := started.r.Void("w1", "c1", 1, "v", day(t, "2026-12-04")); !errors.Is(err, ErrRejected) {
		t.Errorf("after the start: %v", err)
	}

	ended := open(t, testLimits)
	ended.want("a future contract that ends", ended.amend("", nil, "a start 2027-01-01 1", "e end 2027-02-01"), nil)
	if _, err := ended.r.Void("w1", "c1", 1, "v", today); err != nil || ended.state() != PendingFinal {
		t.Errorf("a pending_final contract keeps the state without a cancel reason: %v %s", err, ended.state())
	}
	if records, _ := ended.r.Records("w1", "c1"); records[1].Cancel != "" || records[1].Kind != WriteVoid {
		t.Errorf("the void record %+v", records[1])
	}
	settled := open(t, testLimits)
	settled.want("a future contract that ends", settled.amend("", nil, "a start 2027-01-01 1", "e end 2027-02-01"), nil)
	settled.want("secured", settled.secured("2027-02-01"), nil)
	settled.want("settled", settled.settle("2027-02-01"), nil)
	if _, err := settled.r.Void("w1", "c1", settled.sequence(), "v", today); !errors.Is(err, ErrState) {
		t.Errorf("a settled contract: %v", err)
	}

	many := open(t, Limits{Workspaces: 1, Contracts: 3, Writes: 4, Reserve: 1, Batch: 2})
	many.want("two events", many.amend("", nil, "a start 2027-01-01 1", "b change 2027-02-01 2"), nil)
	many.want("two more", many.amend("", nil, "c change 2027-03-01 3", "d change 2027-04-01 1"), nil)
	many.want("two more", many.amend("", nil, "e suspend 2027-05-01", "f resume 2027-06-01"), nil)
	many.want("a renewal", many.amend("", nil, "g renew 2027-07-01"), nil)
	many.want("at the write limit", many.amend("", nil, "h renew 2027-08-01"), ErrLimit)
	if _, err := many.r.Void("w1", "c1", 4, "v", today); err != nil {
		t.Fatalf("seven events voided by one write from the reserve: %v", err)
	}
	records, _ := many.r.Records("w1", "c1")
	if last := records[len(records)-1]; last.Kind != WriteVoid || len(last.Withdrawals) != 0 || len(last.Events) != 0 || last.Today != today {
		t.Errorf("the void record %+v", last)
	}
	if many.life(5) != "" || many.state() != PendingFinal {
		t.Errorf("after the void %q %s", many.life(5), many.state())
	}
	full := open(t, Limits{Workspaces: 1, Contracts: 3, Writes: 1, Reserve: 1, Batch: 2})
	full.want("the start", full.amend("", nil, "a start 2027-01-01 1"), nil)
	full.want("a suspension from the reserve", full.amend("", nil, "b suspend 2027-02-01"), nil)
	if _, err := full.r.Void("w1", "c1", 2, "v", today); !errors.Is(err, ErrLimit) {
		t.Errorf("with the reserve used: %v", err)
	}
}

func TestTheFinalGrace(t *testing.T) {
	grace := policyWith(func(p *Policy) { p.GraceDays = 60 })
	b := open(t, testLimits)
	if _, err := b.r.Amend("w1", "c1", 0, "x", nil, evs(t, "a start 2026-01-01 1", "e end 2026-08-01"), "", &grace); err != nil {
		t.Fatal(err)
	}
	b.want("secured", b.secured("2026-08-01"), nil)
	for _, asOf := range []string{"2026-07-31", "2026-08-01", "2026-09-29"} {
		b.want("before the grace day "+asOf, b.settle(asOf), ErrRejected)
	}
	b.want("on the grace day", b.settle("2026-09-30"), nil)

	later := open(t, testLimits)
	if _, err := later.r.Amend("w1", "c1", 0, "x", nil, evs(t, "a start 2026-06-01 1"), "", &grace); err != nil {
		t.Fatal(err)
	}
	if _, err := later.r.SetPolicy("w1", "c1", 1, "p", policyWith(func(p *Policy) { p.From = day(t, "2027-02-01") }), day(t, "2026-12-03")); err != nil {
		t.Fatal(err)
	}
	later.want("an end under the later version", later.amend("", nil, "e end 2027-02-01"), nil)
	later.want("secured", later.secured("2027-02-01"), nil)
	later.want("the grace of the version in force on the end day", later.settle("2027-02-01"), nil)
	later.want("reopened", later.reopen(Correcting), nil)
	later.want("an earlier end", later.amend("", nil, "e2 end 2027-01-31"), ErrRejected)
	later.want("an earlier end", later.amend("", []string{"e"}, "e2 end 2027-01-31"), nil)
	later.want("secured", later.secured("2027-01-31"), nil)
	later.want("the grace of the first version", later.settle("2027-02-01"), ErrRejected)
	later.want("the first version's grace day", later.settle("2027-04-01"), nil)
}
