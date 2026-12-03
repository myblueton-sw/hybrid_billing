package vmhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"
)

func from(collection string) []Origin {
	return []Origin{{Collection: collection, Artifact: "art-" + collection, Record: 3}}
}

func (h *harness) wire(c collections) {
	h.r.Wire(Ports{Collections: c})
}

func TestAnEmptyOrExtendedBasisIsNeverBillable(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	for name, basis := range map[string]Basis{"operator": BasisOperator, "unknown": "guess", "upper case": "Event"} {
		_, err := h.r.PutSpan("ws1", "vc-1", alter(sized("s", "vm-1", 0, 4, "2", "1 GiB", "", ""), func(s *Span) { s.Basis = basis }))
		wantErr(t, err, ErrInvalid, name)
	}
	cases := []struct {
		basis Basis
		want  string
	}{
		{BasisEvent, "complete[] 3600/0 none=-:3600 cpu=7200/0 mem=3600/0 disk=3600/0"},
		{BasisBracketed, "complete[] 3600/0 none=-:3600 cpu=7200/0 mem=3600/0 disk=3600/0"},
		{"", "incomplete[basis_not_billable] 3600/0 none=-:3600 cpu=7200/0 mem=3600/0 disk=3600/0"},
		{BasisExtended, "incomplete[basis_not_billable] 3600/0 none=-:3600 cpu=7200/0 mem=3600/0 disk=3600/0"},
	}
	for index, c := range cases {
		spec := alter(sized(fmt.Sprintf("s%d", index), "vm-1", index, index+1, "2", "1 B", "1 B", ""), func(s *Span) { s.Basis = c.basis })
		if state, err := h.r.PutSpan("ws1", "vc-1", spec); err != nil || state != Live {
			t.Fatal(state, err)
		}
		if got := cfg(h.usage("vm-1", at(index), at(index+1))); got != c.want {
			t.Fatalf("basis %q: %s", c.basis, got)
		}
	}
	if got := cfg(h.usage("vm-1", at(0), at(4))); got != "incomplete[basis_not_billable] 14400/0 none=-:14400 cpu=28800/0 mem=14400/0 disk=14400/0" {
		t.Fatal(got)
	}
	h.span(alter(sized("full", "vm-1", 10, 20, "2", "1 GiB", "1 GiB", "org-a"), func(s *Span) { s.Basis = BasisExtended }))
	if got := cfg(h.usage("vm-1", at(10), at(20))); got != "incomplete[basis_not_billable] 36000/0 org-a:36000 cpu=72000/0 mem=38654705664000/0 disk=38654705664000/0" {
		t.Fatalf("an extended span that covers every second is still not complete: %s", got)
	}
	h.span(sized("before", "vm-1", 9, 10, "2", "1 GiB", "1 GiB", "org-a"))
	if got := cfg(h.usage("vm-1", at(9), at(11))); got != "incomplete[basis_not_billable] 7200/0 org-a:7200 cpu=14400/0 mem=7730941132800/0 disk=7730941132800/0" {
		t.Fatalf("one extended span makes the window not billable: %s", got)
	}
	if got := cfg(h.usage("vm-1", at(9), at(10))); got != "complete[] 3600/0 org-a:3600 cpu=7200/0 mem=3865470566400/0 disk=3865470566400/0" {
		t.Fatalf("an extended span outside the window does not count: %s", got)
	}
	stated := DefaultProfile()
	if _, err := h.r.InstallProfile(stated); err != nil {
		t.Fatal(err)
	}
	stated.Bases = []string{"event"}
	if _, err := h.r.ProposeProfile(1, stated, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveProfile(2, "bob", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	h.span(alter(sized("bracketed", "vm-1", 30, 31, "2", "1 GiB", "1 GiB", "org-a"), func(s *Span) { s.Basis = BasisBracketed }))
	if got := h.usage("vm-1", at(30), at(31)); cfg(got) != "incomplete[basis_not_billable] 3600/0 org-a:3600 cpu=7200/0 mem=3865470566400/0 disk=3865470566400/0" || got.Profile != 2 {
		t.Fatalf("the active profile names the billable bases: %s %d", cfg(got), got.Profile)
	}
	if got := cfg(h.usage("vm-1", at(9), at(10))); got != "complete[] 3600/0 org-a:3600 cpu=7200/0 mem=3865470566400/0 disk=3865470566400/0" {
		t.Fatal(got)
	}
}

func TestAVMIsOnOneHostAtATime(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Placements = 2 })
	h.asset(machine("vm-1"))
	h.asset(machine("vm-2"))
	h.asset(alter(machine("host-a"), func(a *Asset) { a.Kind = Host }))
	h.asset(alter(machine("host-b"), func(a *Asset) { a.Kind = Host; a.Created = at(2) }))
	place := func(id, vm, host string, from, to int) Placement {
		return Placement{ID: id, VM: vm, Host: host, From: at(from), To: at(to), Basis: BasisEvent, Origins: delivery()}
	}
	good := place("p1", "vm-1", "host-a", 0, 5)
	for name, spec := range map[string]Placement{
		"no identifier": alter(good, func(p *Placement) { p.ID = "" }), "a VM on itself": alter(good, func(p *Placement) { p.Host = "vm-1" }),
		"an empty stretch": alter(good, func(p *Placement) { p.To = p.From }), "an operator basis": alter(good, func(p *Placement) { p.Basis = BasisOperator }),
		"no origin": alter(good, func(p *Placement) { p.Origins = nil }), "two origins": alter(good, func(p *Placement) { p.Origins = append(delivery(), fed) }),
		"a proposal origin": alter(good, func(p *Placement) { p.Origins = []Origin{{Proposal: "x"}} }), "an instant with a fraction": alter(good, func(p *Placement) { p.To = p.To.Add(time.Millisecond) }),
	} {
		_, err := h.r.PutPlacement("ws1", "vc-1", spec)
		wantErr(t, err, ErrInvalid, name)
	}
	for name, spec := range map[string]Placement{"an unknown host": alter(good, func(p *Placement) { p.Host = "host-z" }), "an unknown VM": alter(good, func(p *Placement) { p.VM = "vm-z" })} {
		_, err := h.r.PutPlacement("ws1", "vc-1", spec)
		wantErr(t, err, ErrNotFound, name)
	}
	_, err := h.r.PutPlacement("ws2", "vc-1", good)
	wantErr(t, err, ErrNotFound, "another workspace")
	before := h.r.dump()
	for name, spec := range map[string]Placement{
		"a host placed on a VM":       alter(good, func(p *Placement) { p.VM, p.Host = "host-a", "vm-2" }),
		"a VM placed on a VM":         alter(good, func(p *Placement) { p.Host = "vm-2" }),
		"before the host was created": place("p1", "vm-1", "host-b", 0, 5),
		"after the registry's time":   alter(good, func(p *Placement) { p.To = start.Add(time.Hour) }),
		"before the VM was created":   alter(good, func(p *Placement) { p.From = machine("vm-1").Created.Add(-time.Hour) }),
	} {
		_, err := h.r.PutPlacement("ws1", "vc-1", spec)
		wantErr(t, err, ErrRejected, name)
	}
	h.unchanged(before, "refused placements")
	if state, err := h.r.PutPlacement("ws1", "vc-1", good); err != nil || state != Live {
		t.Fatal(state, err)
	}
	before = h.r.dump()
	if state, err := h.r.PutPlacement("ws1", "vc-1", good); err != nil || state != Live {
		t.Fatalf("a repeat: %v %v", state, err)
	}
	h.unchanged(before, "a repeat")
	_, err = h.r.PutPlacement("ws1", "vc-1", alter(good, func(p *Placement) { p.Basis = BasisBracketed }))
	wantErr(t, err, ErrConflict, "the same identifier with another basis")
	for name, spec := range map[string]Placement{
		"on two hosts at once":       place("p2", "vm-1", "host-b", 4, 6),
		"on the same host twice":     place("p2", "vm-1", "host-a", 1, 2),
		"around the first placement": place("p2", "vm-1", "host-b", -1, 6),
	} {
		_, err := h.r.PutPlacement("ws1", "vc-1", spec)
		wantErr(t, err, ErrRejected, name)
	}
	if _, err := h.r.PutPlacement("ws1", "vc-1", place("p2", "vm-1", "host-b", 5, 9)); err != nil {
		t.Fatalf("a vMotion that touches the first placement: %v", err)
	}
	if _, err := h.r.PutPlacement("ws1", "vc-1", place("p3", "vm-2", "host-b", 5, 9)); err != nil {
		t.Fatalf("two VMs on one host: %v", err)
	}
	page, err := h.r.Placements("ws1", "vc-1", "vm-1", time.Time{}, 1)
	if err != nil || len(page.Items) != 1 || !page.More || page.Items[0].Host != "host-a" || fmt.Sprint(page.Items[0].Origins) != fmt.Sprint(delivery()) {
		t.Fatalf("%+v %v", page, err)
	}
	page.Items[0].Origins[0].Collection = "changed"
	if page, err = h.r.Placements("ws1", "vc-1", "vm-1", at(0), 4); err != nil || len(page.Items) != 1 || page.More || page.Items[0].ID != "p2" {
		t.Fatalf("%+v %v", page, err)
	}
	if again, _ := h.r.Placements("ws1", "vc-1", "vm-1", time.Time{}, 4); again.Items[0].Origins[0].Collection != "col-1" {
		t.Fatal("a listed placement shares its origins")
	}
	if _, err := h.r.Placements("ws2", "vc-1", "vm-1", time.Time{}, 4); err != ErrNotFound {
		t.Fatal(err)
	}
	hostChange := func() uint64 {
		page, _ := h.r.Spans("ws1", "vc-1", "host-a", time.Time{}, 1)
		return page.Change
	}
	seen := hostChange()
	err = h.r.PutAsset("ws1", "vc-1", alter(machine("vm-1"), func(a *Asset) { a.Revision, a.Deleted = 2, at(7) }))
	wantErr(t, err, ErrRejected, "a deletion inside a placement")
	err = h.r.PutAsset("ws1", "vc-1", alter(machine("host-a"), func(a *Asset) { a.Revision = 2 }))
	wantErr(t, err, ErrRejected, "a host revised into a VM while it holds a placement")
	err = h.r.PutAsset("ws1", "vc-1", alter(machine("host-a"), func(a *Asset) { a.Kind, a.Revision, a.Deleted = Host, 2, at(3) }))
	wantErr(t, err, ErrRejected, "a host deleted before its placement ends")
	if state, err := h.r.VoidPlacement("ws1", "vc-1", "p1", WithdrawnAtSource); err != nil || state != Voided {
		t.Fatal(state, err)
	}
	if hostChange() == seen {
		t.Fatal("voiding a placement leaves the change number of its host")
	}
	_, err = h.r.VoidPlacement("ws1", "vc-1", "p1", ByOperator)
	wantErr(t, err, ErrConflict, "a second reason")
	if state, err := h.r.VoidPlacement("ws1", "vc-1", "p1", WithdrawnAtSource); err != nil || state != Voided {
		t.Fatal(state, err)
	}
	_, err = h.r.VoidPlacement("ws1", "vc-1", "p9", ByOperator)
	wantErr(t, err, ErrNotFound, "an unknown placement")
	_, err = h.r.VoidPlacement("ws1", "vc-1", "p2", "")
	wantErr(t, err, ErrInvalid, "no reason")
	if err := h.r.PutAsset("ws1", "vc-1", alter(machine("host-a"), func(a *Asset) { a.Kind, a.Revision, a.Deleted = Host, 2, at(3) })); err != nil {
		t.Fatalf("the voided placement no longer holds the host: %v", err)
	}
	if state, err := h.r.PutPlacement("ws1", "vc-1", good); err != nil || state != Voided {
		t.Fatalf("a repeat of a voided placement: %v %v", state, err)
	}
	_, err = h.r.PutPlacement("ws1", "vc-1", place("p4", "vm-1", "host-b", 9, 10))
	wantErr(t, err, ErrLimit, "voided placements count for good")
}

func TestAUtilisationInputIsRefusedAndKBIsKiB(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	for _, unit := range []string{"%", "percent", "pct", "MHz%"} {
		_, err := h.r.PutCounter("ws1", "vc-1", level("cpu", "vm-1", QuantityCPUUsed, unit, RolePrimary))
		wantErr(t, err, ErrInvalid, "a cpu_used counter in "+unit)
	}
	_, err := h.r.PutCounter("ws1", "vc-1", level("mem", "vm-1", QuantityMemoryUsed, "KB", RolePrimary))
	wantErr(t, err, ErrInvalid, "KB is not a stored unit")
	label, err := h.r.Label(VM, "mem.consumed.average", "KB")
	if err != nil || label.Unit != "KiB" || label.Quantity != "memory_used" || label.Kind != "level" || label.Role != "primary" || label.Interval != 300 {
		t.Fatalf("%+v %v", label, err)
	}
	if label, err := h.r.Label(VM, "mem.consumed.average", "KiB"); err != nil || label.Unit != "KiB" {
		t.Fatalf("%+v %v", label, err)
	}
	for _, unit := range []string{"kB", "B", "MB", "percent"} {
		_, err := h.r.Label(VM, "mem.consumed.average", unit)
		wantErr(t, err, ErrRejected, "memory in "+unit)
	}
	_, err = h.r.Label(VM, "cpu.usagemhz.average", "percent")
	wantErr(t, err, ErrRejected, "used CPU in percent")
	for name, kind := range map[string]AssetKind{"cpu.usage.average": VM, "mem.usage.average": VM, "cpu.usagemhz.average": Host} {
		_, err := h.r.Label(kind, name, "percent")
		wantErr(t, err, ErrNotFound, name)
	}
	for name, call := range map[string]func() error{
		"an unknown asset kind": func() error { return second(h.r.Label("disk", "mem.consumed.average", "KB")) },
		"no source unit":        func() error { return second(h.r.Label(VM, "mem.consumed.average", "")) },
		"no name":               func() error { return second(h.r.Label(VM, "", "KB")) },
		"a percent sign":        func() error { return second(h.r.Label(VM, "cpu.usagemhz.average", "%")) },
	} {
		wantErr(t, call(), ErrInvalid, name)
	}
	if label, err := h.r.Label(Host, "power.energy.summation", "J"); err != nil || label.Quantity != "energy" || label.Kind != "interval" || !label.Collected {
		t.Fatalf("%+v %v", label, err)
	}
	h.put(level("mem", "vm-1", QuantityMemoryUsed, label.Unit, RolePrimary))
}

func TestAnAssetSeenUnderAnotherSourceIsRefused(t *testing.T) {
	h := newHarness(t, nil)
	const id = "4215a7e2-0c1b-4b6e-9f2a-6f7d8e9a0b1c"
	twin := alter(machine("vm-1"), func(a *Asset) { a.InstanceUUID, a.Deleted = id, at(10) })
	h.asset(twin)
	for name, text := range map[string]string{"upper case": "4215A7E2-0C1B-4B6E-9F2A-6F7D8E9A0B1C", "no dashes": "4215a7e20c1b4b6e9f2a6f7d8e9a0b1c", "too short": id[:35], "a letter past f": "g" + id[1:]} {
		err := h.r.PutAsset("ws1", "vc-2", alter(twin, func(a *Asset) { a.InstanceUUID = text }))
		wantErr(t, err, ErrInvalid, name)
	}
	before := h.r.dump()
	for name, spec := range map[string]Asset{
		"an overlapping life":     alter(twin, func(a *Asset) { a.ID = "other" }),
		"a later start inside":    alter(twin, func(a *Asset) { a.Created, a.Deleted = at(5), time.Time{} }),
		"a life around the first": alter(twin, func(a *Asset) { a.Created, a.Deleted = twin.Created.Add(-time.Hour), at(20) }),
	} {
		err := h.r.PutAsset("ws1", "vc-2", spec)
		if !errors.Is(err, ErrSeenElsewhere) || !errors.Is(err, ErrRejected) || err.Error() != "the stored state or a rule does not allow this step: asset_seen_elsewhere" {
			t.Fatalf("%s: %v", name, err)
		}
	}
	h.unchanged(before, "refused twins")
	if err := h.r.PutAsset("ws1", "vc-2", alter(twin, func(a *Asset) { a.Created, a.Deleted = at(10), time.Time{} })); err != nil {
		t.Fatalf("a life that starts where the first ends: %v", err)
	}
	if err := h.r.PutAsset("ws1", "vc-1", alter(twin, func(a *Asset) { a.ID = "clone" })); err != nil {
		t.Fatalf("the same source is not another source: %v", err)
	}
	if err := h.r.PutAsset("ws2", "vc-9", twin); err != nil {
		t.Fatalf("another workspace is not seen: %v", err)
	}
	err := h.r.PutAsset("ws1", "vc-1", alter(twin, func(a *Asset) { a.Revision, a.Deleted = 2, time.Time{} }))
	wantErr(t, err, ErrSeenElsewhere, "a revision that reaches the twin's life")
	h.asset(machine("plain"))
	err = h.r.PutAsset("ws1", "vc-2", alter(machine("plain-2"), func(a *Asset) { a.InstanceUUID = id }))
	wantErr(t, err, ErrSeenElsewhere, "a new asset under the later twin's identity")
	if err := h.r.PutAsset("ws1", "vc-1", alter(twin, func(a *Asset) { a.Revision, a.InstanceUUID = 2, "" })); err != nil {
		t.Fatal(err)
	}
	if err := h.r.PutAsset("ws1", "vc-1", alter(machine("clone"), func(a *Asset) { a.InstanceUUID, a.Deleted, a.Revision = "", at(10), 2 })); err != nil {
		t.Fatal(err)
	}
	if err := h.r.PutAsset("ws1", "vc-2", alter(machine("plain-2"), func(a *Asset) { a.InstanceUUID = id; a.Created = at(-24) })); err != nil {
		t.Fatalf("an identity released by a revision: %v", err)
	}
	page, err := h.r.Assets("ws1", "vc-2", "", 4)
	if err != nil || len(page.Items) != 2 || page.Items[1].InstanceUUID != id {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestOriginsDecideCountabilityAtUse(t *testing.T) {
	h := newHarness(t, roomy)
	h.asset(alter(machine("vm-1"), func(a *Asset) { a.Origins = from("inv") }))
	h.span(alter(sized("s1", "vm-1", 0, 2, "2", "1 GiB", "1 GiB", "org-a"), func(s *Span) { s.Origins = from("inv") }))
	h.put(alter(summed("e", "vm-1", "J", RolePrimary), func(c *Counter) { c.Origins = from("inv") }))
	var batch []Reading
	for index := 1; index <= 24; index++ {
		batch = append(batch, Reading{At: five(index), Value: "10", Generation: 1, Revision: 1, Origins: from("samples")})
	}
	h.read("e", batch[:12]...)
	h.read("e", batch[12:]...)
	usage := func() string {
		out := h.usage("vm-1", at(0), at(2))
		return fmt.Sprintf("%s%v | %s%v J=%s", out.Configuration.Result, out.Configuration.Reasons, out.Energy.Result, out.Energy.Reasons, absent(out.Energy.Joules))
	}
	if got := usage(); got != "complete[] | complete[] J=240" {
		t.Fatal(got)
	}
	for _, c := range []struct {
		port collections
		want string
	}{
		{collections{"samples": Running}, "complete[] | incomplete[collection_running] J=240"},
		{collections{"samples": Unavailable}, "complete[] | incomplete[dependency_unavailable] J=240"},
		{collections{"samples": Superseded}, "complete[] | incomplete[collection_superseded] J=240"},
		{collections{"samples": NotCountable}, "complete[] | incomplete[collection_not_countable] J=240"},
		{collections{"samples": "unheard_of"}, "complete[] | incomplete[dependency_unavailable] J=240"},
		{collections{"inv": Superseded}, "incomplete[collection_superseded] | incomplete[collection_superseded] J=240"},
		{collections{"inv": NotCountable, "samples": Running}, "incomplete[collection_not_countable] | incomplete[collection_running collection_not_countable] J=240"},
		{collections{"inv": Effective, "samples": Effective}, "complete[] | complete[] J=240"},
	} {
		h.wire(c.port)
		if got := usage(); got != c.want {
			t.Fatalf("%v: %s", c.port, got)
		}
	}
	h.r.Wire(Ports{})
	if got := usage(); got != "incomplete[dependency_unavailable] | incomplete[dependency_unavailable] J=240" {
		t.Fatalf("an unwired registry cannot count a collected fact: %s", got)
	}
	unwired, err := NewRegistry(testLimits(), func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	g := &harness{t: t, r: unwired}
	g.asset(machine("vm-1"))
	g.span(sized("s1", "vm-1", 0, 1, "2", "1 GiB", "1 GiB", "org-a"))
	if got := cfg(g.usage("vm-1", at(0), at(1))); got != "incomplete[dependency_unavailable] 3600/0 org-a:3600 cpu=7200/0 mem=3865470566400/0 disk=3865470566400/0" {
		t.Fatalf("the truthful default of a new registry: %s", got)
	}
	if got := en(g.usage("vm-1", at(0), at(1))); got != "incomplete[no_counter dependency_unavailable] 0/3600 total=-" {
		t.Fatal(got)
	}
	h.wire(collections{"samples": Running})
	if got := used(h.usage("vm-1", at(0), at(2))); got != "" {
		t.Fatal(got)
	}
	h.put(alter(level("cpu", "vm-1", QuantityCPUUsed, "MHz", RolePrimary), func(c *Counter) { c.Origins = from("samples") }))
	h.read("cpu", Reading{At: five(1), Value: "1", Generation: 1, Revision: 1, Origins: from("inv")})
	if got := used(h.usage("vm-1", at(0), at(2))); got != "cpu_used MHz-s incomplete[not_read collection_running] 300/6900 total=300;" {
		t.Fatalf("a used series judges its own facts: %s", got)
	}
}

func TestARepeatAddsItsOriginOnlyWhenNoOriginIsEffective(t *testing.T) {
	h := newHarness(t, roomy)
	port := collections{}
	h.wire(port)
	h.asset(alter(machine("vm-1"), func(a *Asset) { a.Origins = from("c1") }))
	span := alter(sized("s1", "vm-1", 0, 2, "2", "1 GiB", "1 GiB", "org-a"), func(s *Span) { s.Origins = from("c1") })
	h.span(span)
	meter := alter(summed("e", "vm-1", "J", RolePrimary), func(c *Counter) { c.Origins = from("c1") })
	h.put(meter)
	reading := Reading{At: five(1), Value: "10", Generation: 1, Revision: 1, Origins: from("c1")}
	h.read("e", reading)
	before := h.r.dump()
	spans := func() string {
		page, err := h.r.Spans("ws1", "vc-1", "vm-1", time.Time{}, 4)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%v change=%d", page.Items[0].Origins, page.Change)
	}
	first := spans()
	repeatAll := func(collection string) {
		t.Helper()
		if err := h.r.PutAsset("ws1", "vc-1", alter(machine("vm-1"), func(a *Asset) { a.Origins = from(collection) })); err != nil {
			t.Fatal(err)
		}
		if state, err := h.r.PutSpan("ws1", "vc-1", alter(span, func(s *Span) { s.Origins = from(collection) })); err != nil || state != Live {
			t.Fatal(state, err)
		}
		if state, err := h.r.PutCounter("ws1", "vc-1", alter(meter, func(c *Counter) { c.Origins = from(collection) })); err != nil || state != Live {
			t.Fatal(state, err)
		}
		if states, err := h.r.PutReadings("ws1", "vc-1", "e", []Reading{alter(reading, func(r *Reading) { r.Origins = from(collection) })}); err != nil || fmt.Sprint(states) != "[live]" {
			t.Fatal(states, err)
		}
	}
	repeatAll("c2")
	h.unchanged(before, "a repeat while the first collection is effective")
	if spans() != first {
		t.Fatal(spans())
	}
	port["c1"] = Superseded
	port["c2"] = Effective
	if got := h.usage("vm-1", at(0), at(2)); got.Configuration.Result != Incomplete || got.Energy.Result != Incomplete {
		t.Fatalf("%s | %s", cfg(got), en(got))
	}
	_, err := h.r.PutReadings("ws1", "vc-1", "e", []Reading{alter(reading, func(r *Reading) { r.Origins = from("c2") }), {At: five(2), Value: "1", Generation: 1, Revision: 1, Origins: from("c2")}, {At: five(1).Add(time.Minute), Value: "1", Generation: 1, Revision: 1, Origins: from("c2")}})
	wantErr(t, err, ErrInvalid, "a batch that is refused")
	h.unchanged(before, "a refused batch adds no origin")
	repeatAll("c2")
	if got := spans(); got == first || got[:len("[{c1 art-c1 3 } {c2 art-c2 3 }]")] != "[{c1 art-c1 3 } {c2 art-c2 3 }]" {
		t.Fatalf("the redelivered span gains the effective collection: %s", got)
	}
	if got := h.usage("vm-1", at(0), at(2)); got.Configuration.Result != Complete || got.Energy.Reasons[0] != NotRead {
		t.Fatalf("%s | %s", cfg(got), en(got))
	}
	after := h.r.dump()
	repeatAll("c2")
	h.unchanged(after, "a second repeat of one collection")
	page, _ := h.r.Readings("ws1", "vc-1", "e", time.Time{}, 4)
	counters, _ := h.r.Counters("ws1", "vc-1", "vm-1", "", 4)
	assets, _ := h.r.Assets("ws1", "vc-1", "", 4)
	for name, got := range map[string][]Origin{"reading": page.Items[0].Origins, "counter": counters.Items[0].Counter.Origins, "asset": assets.Items[0].Origins} {
		if fmt.Sprint(got) != "[{c1 art-c1 3 } {c2 art-c2 3 }]" {
			t.Fatalf("%s: %v", name, got)
		}
	}
	page.Items[0].Origins[0].Collection = "changed"
	if again, _ := h.r.Readings("ws1", "vc-1", "e", time.Time{}, 4); again.Items[0].Origins[0].Collection != "c1" {
		t.Fatal("a listed reading shares its origins")
	}
	for _, collection := range []string{"c2", "c3", "c4", "c5"} {
		port[collection] = Superseded
	}
	for _, collection := range []string{"c3", "c4", "c5"} {
		if _, err := h.r.PutSpan("ws1", "vc-1", alter(span, func(s *Span) { s.Origins = from(collection) })); err != nil {
			t.Fatal(err)
		}
	}
	if got := spans(); got[:len("[{c2 art-c2 3 } {c3 art-c3 3 } {c4 art-c4 3 } {c5 art-c5 3 }]")] != "[{c2 art-c2 3 } {c3 art-c3 3 } {c4 art-c4 3 } {c5 art-c5 3 }]" {
		t.Fatalf("at most four origins, the oldest dropped first: %s", got)
	}
	if _, err := h.r.VoidSpan("ws1", "vc-1", "s1", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	port["c6"] = Effective
	voided := h.r.dump()
	if state, err := h.r.PutSpan("ws1", "vc-1", alter(span, func(s *Span) { s.Origins = from("c6") })); err != nil || state != Voided {
		t.Fatal(state, err)
	}
	h.unchanged(voided, "a repeat of a voided span")
}

func TestStep3FieldsKeepTheHB200Encodings(t *testing.T) {
	for name, c := range map[string]struct {
		value any
		want  string
	}{
		"asset":         {Asset{ID: "a", Kind: VM, Revision: 1}, `{"ID":"a","Kind":"vm","Created":"0001-01-01T00:00:00Z","Deleted":"0001-01-01T00:00:00Z","Revision":1}`},
		"span":          {Span{ID: "s", Asset: "a", CPUs: "2"}, `{"ID":"s","Asset":"a","From":"0001-01-01T00:00:00Z","To":"0001-01-01T00:00:00Z","CPUs":"2","Memory":{"Value":"","Unit":""},"Disk":{"Value":"","Unit":""},"Organization":""}`},
		"reading":       {Reading{Value: "1", Generation: 1, Revision: 1}, `{"At":"0001-01-01T00:00:00Z","Value":"1","Generation":1,"Revision":1}`},
		"origin":        {Origin{}, `{}`},
		"configuration": {Configuration{Result: Complete}, `{"Result":"complete","Reasons":null,"Covered":0,"Uncovered":0,"Entries":null,"None":null}`},
	} {
		data, err := json.Marshal(c.value)
		if err != nil || string(data) != c.want {
			t.Errorf("%s: %s %v", name, data, err)
		}
	}
}
