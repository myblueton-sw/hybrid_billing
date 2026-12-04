package vmhistory

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func (s *scene) usedVM(id string, spans ...Span) {
	s.t.Helper()
	s.asset(machine(id))
	for _, each := range spans {
		s.span(each)
	}
	if state, err := s.r.PutCounter("ws1", "vc-1", Counter{ID: id + "-c", Asset: id, Unit: "MHz", MaxGap: 3600, Quantity: QuantityCPUUsed, Kind: KindLevel, Role: RolePrimary, Interval: 300, Origins: delivery()}); err != nil || state != Live {
		s.t.Fatal(state, err)
	}
	var used []Reading
	for k := range 2 * 288 {
		used = append(used, Reading{At: granuleAt(k + 1), Value: fmt.Sprint(100 + k%7), Generation: 1, Revision: 1, Origins: delivery()})
	}
	for len(used) > 0 {
		size := min(len(used), 500)
		s.read(id+"-c", used[:size]...)
		used = used[size:]
	}
}

func claimScene(t *testing.T, energy bool) *scene {
	s := newScene(t)
	if energy {
		s.chargeOn()
		s.energyHost("host", "8", 2, pulse)
	} else {
		s.asset(host("host"))
		s.span(sized("host-s", "host", -240, 24*20, "8", "64 GiB", "100 GiB", ""))
	}
	s.usedVM("vm-1", sized("vm-1-s", "vm-1", -240, 24*20, "2", "4 GiB", "10 GiB", "cust-a"))
	s.usedVM("vm-2", sized("vm-2-s", "vm-2", -240, 12, "2", "4 GiB", "10 GiB", "cust-a"), sized("vm-2-t", "vm-2", 12, 24*20, "2", "4 GiB", "10 GiB", "cust-b"))
	s.usedVM("vm-3", sized("vm-3-s", "vm-3", -240, 12, "2", "4 GiB", "10 GiB", "cust-a"), sized("vm-3-t", "vm-3", 12, 24*20, "2", "4 GiB", "10 GiB", ""))
	for _, vm := range []string{"vm-1", "vm-2", "vm-3"} {
		s.place("p-"+vm, vm, "host", at(-240), at(24*20))
	}
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
	s.seal(2, "host", "vm-1", "vm-2", "vm-3")
	s.usesAnswer(UseFree)
	return s
}

func evictedFrom(s *scene, asset string) []int {
	var out []int
	for n := range evictedDays(s, asset) {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func TestOnlyAVMDayWhoseEveryKeyIsClaimedIsEvicted(t *testing.T) {
	s := claimScene(t, false)
	s.clock.advance(retained + time.Hour)
	if out := s.evict(retained); out != (Evicted{}) {
		t.Fatalf("no day is claimed, yet %+v was evicted", out)
	}
	first := s.qseal("q-1", "org-1", october, october.Add(day))
	marks, _ := s.r.QuantityStatementSuperseded("ws1", "vc-1", "q-1")
	if out := s.evict(retained); out.Days != 1 || out.Readings != interior {
		t.Fatalf("only vm-1 day 0 is claimed in full: %+v", out)
	}
	for asset, want := range map[string][]int{"vm-1": {0}, "vm-2": nil, "vm-3": nil, "host": nil} {
		if got := evictedFrom(s, asset); !slices.Equal(got, want) {
			t.Fatalf("%s evicted %v, want %v", asset, got, want)
		}
	}
	s.qseal("q-2", "org-2", october, october.Add(day))
	if out := s.evict(retained); out.Days != 1 || !slices.Equal(evictedFrom(s, "vm-2"), []int{0}) {
		t.Fatalf("vm-2 day 0 once both its keys are claimed: %+v %v", out, evictedFrom(s, "vm-2"))
	}
	if again := s.evict(retained); again != (Evicted{}) || evictedFrom(s, "vm-3") != nil || evictedFrom(s, "host") != nil {
		t.Fatalf("a day with a None entry and every host day stay: %+v", again)
	}
	views, err := s.r.QuantityStatements("ws1", "vc-1")
	if err != nil || len(views) != 2 || quantityEncoded(views[0].Statement) != quantityEncoded(first.Statement) {
		t.Fatalf("%+v %v", views, err)
	}
	if after, _ := s.r.QuantityStatementSuperseded("ws1", "vc-1", "q-1"); !slices.Equal(after, marks) {
		t.Fatalf("marks %v then %v", marks, after)
	}
	_, err = s.r.SealQuantityStatement("ws1", "vc-1", "q-3", s.qdraft("org-1", october, october.Add(day)), "carol")
	wantErr(t, err, ErrQuantityClaimed, "an evicted claimed day sealed again")
	s.replayed(s.journal, s.settings, s.ports())
}

func TestAClaimedVMDayOnARecordedHostDayIsKept(t *testing.T) {
	s := claimScene(t, true)
	s.qseal("q-1", "org-1", october, october.Add(2*day))
	s.record("att-0", "host", 0)
	s.clock.advance(retained + time.Hour)
	s.evict(retained)
	if got := evictedFrom(s, "vm-1"); !slices.Equal(got, []int{1}) || evictedFrom(s, "host") != nil {
		t.Fatalf("vm-1 evicted %v, host %v", got, evictedFrom(s, "host"))
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestARevisionOfAClaimedVMDayIsKept(t *testing.T) {
	s := claimScene(t, false)
	s.qseal("q-1", "org-1", october, october.Add(2*day))
	if _, err := s.r.VoidSpan("ws1", "vc-1", "vm-1-s", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	s.span(sized("vm-1-s2", "vm-1", -240, 24*20, "3", "4 GiB", "10 GiB", "cust-a"))
	if _, err := s.r.ProposeAggregate("ws1", "vc-1", "vm-1-r", "vm-1", dayText(0), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveProposal("ws1", "vc-1", "vm-1-r", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	s.clock.advance(retained + time.Hour)
	s.evict(retained)
	if got := evictedFrom(s, "vm-1"); slices.Contains(got, 0) {
		t.Fatalf("the revised day 0 is claimed only in its earlier revision, yet evicted: %v", got)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestReplayRefusesAnEvictionOfAVMDayWithoutAFullClaim(t *testing.T) {
	s := claimScene(t, false)
	s.qseal("q-1", "org-1", october, october.Add(day))
	s.qseal("q-2", "org-2", october, october.Add(day))
	s.clock.advance(retained + time.Hour)
	if out := s.evict(retained); out.Days != 2 || !slices.Equal(evictedFrom(s, "vm-2"), []int{0}) {
		t.Fatalf("%+v %v", out, evictedFrom(s, "vm-2"))
	}
	ops := s.journal.ops(t)
	at := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpEvict })
	sealed := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpQuantityStatement && op.ID == "q-2" })
	if at < 0 || sealed < 0 || sealed > at {
		t.Fatalf("records %d %d", sealed, at)
	}
	sources, unlock := s.r.enter("ws1")
	chosen, count, digest := sources["vc-1"].assets["vm-3"].cuts(october, october.Add(day), s.r.margin())
	unlock()
	if len(chosen) == 0 || count == 0 {
		t.Fatal("the vm-3 day has readings to remove")
	}
	forged := map[string][]Op{
		"a day of two keys missing one key's claim": slices.Delete(slices.Clone(ops), sealed, sealed+1),
		"a day with a None entry": func() []Op {
			out := slices.Clone(ops)
			made := *out[at].Eviction
			made.Days = []EvictedDay{{Asset: "vm-3", Aggregate: "vm-3-d0", From: october, To: october.Add(day), Readings: count, Digest: digest}}
			out[at].Eviction = &made
			return out
		}(),
	}
	for name, given := range forged {
		if _, _, err := restart(t, &testClock{at: s.clock.at}, given, s.settings, s.ports()); err == nil {
			t.Fatalf("%s: replayed", name)
		}
	}
	stepElevenOnly(t)
	for name, given := range forged {
		if _, _, err := restart(t, &testClock{at: s.clock.at}, given, s.settings, s.ports()); err != nil {
			t.Fatalf("%s is refused for another reason than the claim rule: %v", name, err)
		}
	}
}

func TestOnlyTestsMayRelaxTheClaimRule(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			if assign, ok := node.(*ast.AssignStmt); ok {
				for _, left := range assign.Lhs {
					if ident, ok := left.(*ast.Ident); ok && ident.Name == "evictUnclaimed" {
						t.Errorf("%s assigns evictUnclaimed", name)
					}
				}
			}
			return true
		})
	}
	if evictUnclaimed {
		t.Fatal("the claim rule is relaxed outside a test that restores it")
	}
}
