package relationships

import (
	"errors"
	"reflect"
	"sync"
	"testing"
)

type fakeSpace struct {
	suspended bool
	nodes     map[string]Node
}

type fakeBinder struct {
	mu     sync.Mutex
	spaces map[string]*fakeSpace
	fail   error
}

type fakeDir map[string]Node

func (d fakeDir) Node(id string) Node { return d[id] }

func (b *fakeBinder) Directory(workspaceID string) (Directory, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fail != nil {
		return nil, b.fail
	}
	space := b.spaces[workspaceID]
	if space == nil {
		return nil, ErrNotFound
	}
	if space.suspended {
		return nil, ErrState
	}
	copied := fakeDir{}
	for id, node := range space.nodes {
		copied[id] = node
	}
	return copied, nil
}

func (b *fakeBinder) put(workspaceID, id string, node Node) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.spaces[workspaceID].nodes[id] = node
}

func (b *fakeBinder) suspend(workspaceID string, suspended bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.spaces[workspaceID].suspended = suspended
}

func entity(id string) Node { return Node{Class: NodeLegalEntity, LegalEntity: id, Active: true} }

func unit(parent string) Node { return Node{Class: NodeUnit, LegalEntity: parent, Active: true} }

func newFakeBinder() *fakeBinder {
	return &fakeBinder{spaces: map[string]*fakeSpace{
		"w1": {nodes: map[string]Node{"le-a": entity("le-a"), "le-b": entity("le-b"), "unit-a1": unit("le-a"), "unit-a2": unit("le-a"), "unit-b1": unit("le-b")}},
		"w2": {nodes: map[string]Node{"le-z": entity("le-z"), "unit-z1": unit("le-z")}},
	}}
}

func boundFixture(t *testing.T) (fixture, *fakeBinder) {
	t.Helper()
	f := setup(t)
	binder := newFakeBinder()
	bound, err := NewBoundRegistry(testLimits, f.clock, binder)
	if err != nil {
		t.Fatal(err)
	}
	f.Registry = bound
	return f, binder
}

func open(t testing.TB, target string) Entry { return Entry{target, From(nov(t, 1))} }

func TestBoundRegistryNeedsABinder(t *testing.T) {
	if _, err := NewBoundRegistry(testLimits, setup(t).clock, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("no binder %v", err)
	}
	if _, err := NewBoundRegistry(Limits{}, setup(t).clock, newFakeBinder()); !errors.Is(err, ErrInvalid) {
		t.Errorf("invalid limits %v", err)
	}
}

func TestUnitsStayUnderTheirOwnLegalEntity(t *testing.T) {
	f, _ := boundFixture(t)
	f.publish("p1", line(Hierarchy, "unit-a1", open(t, "le-a")), line(Hierarchy, "unit-a2", open(t, "unit-a1")), line(Hierarchy, "acct-1", open(t, "unit-a2")))
	if chain, err := f.Chain("w1", 1, "acct-1", nov(t, 5)); err != nil || !reflect.DeepEqual(chain, []string{"unit-a2", "unit-a1", "le-a"}) {
		t.Errorf("chain %v %v", chain, err)
	}
	refused := func(name string, timelines ...Timeline) {
		t.Helper()
		f.refused(name, name, []Violation{{Hierarchy, "unit-b1", RuleLegalEntity}}, timelines...)
	}
	refused("other-entity", line(Hierarchy, "unit-b1", open(t, "le-a")))
	refused("unit-of-other-entity", line(Hierarchy, "unit-b1", open(t, "unit-a1")))
	refused("some-days", line(Hierarchy, "unit-b1", Entry{"le-b", Between(nov(t, 1), nov(t, 10))}, Entry{"le-a", From(nov(t, 10))}))
	f.publish("p2", line(Hierarchy, "unit-b1", Entry{"le-b", Between(nov(t, 1), nov(t, 10))}))
}

func TestBindingRefusesIdentifiersOfTheWrongClass(t *testing.T) {
	f, binder := boundFixture(t)
	binder.put("w1", "unit-off", Node{Class: NodeUnit, LegalEntity: "le-a"})
	f.publish("base", line(Hierarchy, "unit-off", open(t, "le-a")))
	cases := []struct {
		name     string
		timeline Timeline
	}{
		{"entity-member", line(Hierarchy, "le-a", open(t, "le-b"))},
		{"non-party-target", line(Hierarchy, "acct-1", open(t, "acct-2"))},
		{"other-workspace-target", line(Hierarchy, "acct-1", open(t, "unit-z1"))},
		{"party-payer", line(Payer, "unit-a1", open(t, "le-a"))},
		{"entity-payer", line(Payer, "le-b", open(t, "le-a"))},
		{"non-party-payer-target", line(Payer, "acct-1", open(t, "payer-acct"))},
		{"unit-payer-target", line(Payer, "acct-1", open(t, "unit-a1"))},
		{"party-contract-member", line(ContractPool, "unit-a1", open(t, "pool-1"))},
		{"party-allocation-member", line(AllocationPool, "le-a", open(t, "pool-1"))},
		{"party-view-member", line(ViewGroup, "unit-a1", open(t, "view-1"))},
		{"party-pool-target", line(AllocationPool, "acct-1", open(t, "unit-a1"))},
		{"party-view-target", line(ViewGroup, "acct-1", open(t, "le-a"))},
	}
	for _, c := range cases {
		f.refused(c.name, c.name, []Violation{{c.timeline.Kind, c.timeline.Member, RuleBinding}}, c.timeline)
	}
	f.publish("accepted", line(Payer, "acct-1", open(t, "le-a")), line(AllocationPool, "acct-1", open(t, "pool-1")), line(ViewGroup, "acct-1", open(t, "view-1")),
		line(Hierarchy, "acct-1", open(t, "unit-off")))
}

func TestBindingToleratesASuspendedPartyInAnUnchangedTimeline(t *testing.T) {
	f, binder := boundFixture(t)
	f.publish("p1", line(Hierarchy, "unit-a1", open(t, "le-a")), line(Hierarchy, "acct-1", open(t, "unit-a1")))
	binder.put("w1", "unit-a1", Node{Class: NodeUnit, LegalEntity: "le-a"})
	binder.put("w1", "le-a", Node{Class: NodeLegalEntity, LegalEntity: "le-a"})
	if number := f.publish("p2", line(Payer, "acct-2", open(t, "le-b"))); number != 2 {
		t.Errorf("revision %d", number)
	}
}

func TestDraftNeedsAnActiveWorkspace(t *testing.T) {
	f, binder := boundFixture(t)
	f.publish("p1", line(Hierarchy, "unit-a1", open(t, "le-a")))
	if err := f.Draft("nowhere", "p2", 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown workspace %v", err)
	}
	binder.suspend("w1", true)
	if err := f.Draft("w1", "p2", 1); !errors.Is(err, ErrState) {
		t.Errorf("suspended workspace %v", err)
	}
	if info, err := f.Revision("w1", 1); err != nil || info.Number != 1 {
		t.Errorf("a pinned read of a suspended workspace %+v %v", info, err)
	}
	if target, has, err := f.TargetOn("w1", 1, Hierarchy, "unit-a1", nov(t, 3)); err != nil || !has || target != "le-a" {
		t.Errorf("a target read of a suspended workspace %q %v %v", target, has, err)
	}
	binder.suspend("w1", false)
	if err := f.Draft("w1", "p2", 1); err != nil {
		t.Errorf("resumed workspace %v", err)
	}
}

func TestSealRefusesAWorkspaceSuspendedAfterDraft(t *testing.T) {
	f, binder := boundFixture(t)
	if err := f.Draft("w1", "p1", 0); err != nil {
		t.Fatal(err)
	}
	if err := f.AddChunk("w1", "p1", 0, []Timeline{line(Hierarchy, "unit-a1", open(t, "le-a"))}); err != nil {
		t.Fatal(err)
	}
	binder.suspend("w1", true)
	preview, err := f.Seal("w1", "p1", 1)
	if !errors.Is(err, ErrRejected) || !reflect.DeepEqual(preview.Violations, []Violation{{Rule: RuleWorkspace}}) {
		t.Fatalf("seal %v %+v", err, preview.Violations)
	}
	if info, _ := f.Plan("w1", "p1"); info.State != PlanRejected || !reflect.DeepEqual(info.Violations, []Violation{{Rule: RuleWorkspace}}) {
		t.Errorf("plan %+v", info)
	}
}

func TestADirectoryErrorDuringSealLeavesThePlanOpen(t *testing.T) {
	f, binder := boundFixture(t)
	if err := f.Draft("w1", "p1", 0); err != nil {
		t.Fatal(err)
	}
	if err := f.AddChunk("w1", "p1", 0, []Timeline{line(Hierarchy, "unit-a1", open(t, "le-a"))}); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("directory unavailable")
	binder.fail = broken
	if _, err := f.Seal("w1", "p1", 1); !errors.Is(err, broken) {
		t.Fatalf("seal %v", err)
	}
	if info, _ := f.Plan("w1", "p1"); info.State != PlanDraft || len(info.Violations) != 0 {
		t.Errorf("plan after a directory error %+v", info)
	}
	binder.fail = nil
	preview, err := f.Seal("w1", "p1", 1)
	if err != nil {
		t.Fatal(err)
	}
	binder.fail = broken
	if _, err := f.Activate("w1", "p1", preview.Digest, 0); !errors.Is(err, broken) {
		t.Errorf("activate %v", err)
	}
	if info, _ := f.Plan("w1", "p1"); info.State != PlanSealed || len(info.Violations) != 0 {
		t.Errorf("plan after a directory error at activation %+v", info)
	}
	binder.fail = nil
	if number, err := f.Activate("w1", "p1", preview.Digest, 0); err != nil || number != 1 {
		t.Errorf("activate %d %v", number, err)
	}
}

func TestActivateRechecksBindingAgainstTheCurrentDirectory(t *testing.T) {
	f, binder := boundFixture(t)
	preview, err := f.seal("p1", line(Hierarchy, "unit-a1", open(t, "le-a")), line(Hierarchy, "acct-new", open(t, "unit-a1")))
	if err != nil {
		t.Fatal(err)
	}
	binder.put("w1", "acct-new", entity("acct-new"))
	if _, err := f.Activate("w1", "p1", preview.Digest, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("activate %v", err)
	}
	if active, _ := f.Active("w1"); active != 0 {
		t.Errorf("active revision moved to %d", active)
	}
	info, _ := f.Plan("w1", "p1")
	if info.State != PlanSealed || !reflect.DeepEqual(info.Violations, []Violation{{Hierarchy, "acct-new", RuleBinding}}) {
		t.Errorf("plan %+v", info)
	}
}

func TestActivateRefusesAWorkspaceSuspendedAfterSeal(t *testing.T) {
	f, binder := boundFixture(t)
	preview, err := f.seal("p1", line(Hierarchy, "unit-a1", open(t, "le-a")))
	if err != nil {
		t.Fatal(err)
	}
	binder.suspend("w1", true)
	if _, err := f.Activate("w1", "p1", preview.Digest, 0); !errors.Is(err, ErrConflict) {
		t.Fatalf("activate %v", err)
	}
	if info, _ := f.Plan("w1", "p1"); info.State != PlanSealed || !reflect.DeepEqual(info.Violations, []Violation{{Rule: RuleWorkspace}}) {
		t.Errorf("plan %+v", info)
	}
	if active, _ := f.Active("w1"); active != 0 {
		t.Errorf("active revision moved to %d", active)
	}
	binder.suspend("w1", false)
	if number, err := f.Activate("w1", "p1", preview.Digest, 0); err != nil || number != 1 {
		t.Fatalf("activate after resuming %d %v", number, err)
	}
	if info, _ := f.Plan("w1", "p1"); info.State != PlanActivated || len(info.Violations) != 0 {
		t.Errorf("plan %+v", info)
	}
}

func TestAnAccountRegisteredAsAPartyAfterActivationBlocksLaterSeals(t *testing.T) {
	f, binder := boundFixture(t)
	f.publish("p1", line(Hierarchy, "unit-a1", open(t, "le-a")), line(Hierarchy, "acct-1", open(t, "unit-a1")))
	binder.put("w1", "acct-1", entity("acct-1"))
	f.refused("unrelated", "p2", []Violation{{Hierarchy, "acct-1", RuleBinding}}, line(Payer, "acct-2", open(t, "le-a")))
	f.refused("repair-elsewhere", "p3", []Violation{{Hierarchy, "acct-1", RuleBinding}}, line(Hierarchy, "acct-3", open(t, "unit-a1")))
	f.publish("p4", line(Hierarchy, "acct-1"))
}

func TestUnboundRegistryKeepsUncheckedIdentifiers(t *testing.T) {
	f := setup(t)
	f.publish("p1", line(Hierarchy, "le-a", open(t, "anything")), line(Payer, "unit-a1", open(t, "ghost")))
	if err := f.Draft("nowhere", "p2", 0); err != nil {
		t.Errorf("unbound draft %v", err)
	}
}

func TestAdmissibleAnswersAsActivateWithoutActivating(t *testing.T) {
	f, binder := boundFixture(t)
	preview, err := f.seal("p1", line(Hierarchy, "unit-a1", open(t, "le-a")))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Admissible("w1", "p1", [32]byte{1}, 0); !errors.Is(err, ErrConflict) {
		t.Errorf("another digest %v", err)
	}
	if err := f.Admissible("w1", "p1", preview.Digest, 1); !errors.Is(err, ErrConflict) {
		t.Errorf("another base %v", err)
	}
	if err := f.Admissible("w1", "missing", preview.Digest, 0); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing plan %v", err)
	}
	binder.suspend("w1", true)
	if err := f.Admissible("w1", "p1", preview.Digest, 0); !errors.Is(err, ErrConflict) {
		t.Errorf("a suspended workspace %v", err)
	}
	binder.suspend("w1", false)
	if err := f.Admissible("w1", "p1", preview.Digest, 0); err != nil {
		t.Fatalf("admissible %v", err)
	}
	if active, _ := f.Active("w1"); active != 0 {
		t.Errorf("admissible activated revision %d", active)
	}
	if info, _ := f.Plan("w1", "p1"); info.State != PlanSealed || len(info.Violations) != 0 {
		t.Errorf("plan %+v", info)
	}
	if number, err := f.Activate("w1", "p1", preview.Digest, 0); err != nil || number != 1 {
		t.Fatalf("activate %d %v", number, err)
	}
	if err := f.Admissible("w1", "p1", preview.Digest, 0); !errors.Is(err, ErrState) {
		t.Errorf("an activated plan %v", err)
	}
}
