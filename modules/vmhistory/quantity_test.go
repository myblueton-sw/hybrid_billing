package vmhistory

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func five(minutes int) time.Time { return at(0).Add(time.Duration(minutes) * 5 * time.Minute) }

func level(id, asset string, quantity Quantity, unit string, role Role) Counter {
	return Counter{ID: id, Asset: asset, Quantity: quantity, Kind: KindLevel, Unit: unit, Role: role, Interval: 300, MaxGap: 3600, Origins: delivery()}
}

func summed(id, asset, unit string, role Role) Counter {
	return Counter{ID: id, Asset: asset, Quantity: QuantityEnergy, Kind: KindInterval, Unit: unit, Role: role, Interval: 300, MaxGap: 3600, Origins: delivery()}
}

func (h *harness) put(spec Counter) {
	h.t.Helper()
	if spec.Origins == nil {
		spec.Origins = delivery()
	}
	if state, err := h.r.PutCounter("ws1", "vc-1", spec); err != nil || state != Live {
		h.t.Fatalf("counter %s: %v %v", spec.ID, state, err)
	}
}

func (h *harness) samples(id string, first int, values ...string) {
	h.t.Helper()
	var batch []Reading
	for index, value := range values {
		batch = append(batch, Reading{At: five(first + index), Value: value, Generation: 1, Revision: 1, Origins: delivery()})
	}
	h.read(id, batch...)
}

func used(out Result) string {
	var text string
	for _, entry := range out.Used {
		text += fmt.Sprintf("%s %s %s%v %d/%d total=%s;", entry.Quantity, entry.Unit, entry.Result, entry.Reasons, entry.Covered, entry.Uncovered, absent(entry.Total))
	}
	return text
}

func joulesOf(out Result) string {
	text := fmt.Sprintf("%s%v J=%s Wh=%s", out.Energy.Result, out.Energy.Reasons, absent(out.Energy.Joules), absent(out.Energy.Total))
	for _, entry := range out.Energy.Counters {
		text += fmt.Sprintf(" %s:%s=%s", entry.Counter, absent(string(entry.Role)), absent(entry.Joules))
	}
	return text
}

func roomy(l *Limits) { l.Counters, l.Batch = 8, 20 }

func TestTheLiteralValuesOfAVCenterLikeHost(t *testing.T) {
	h := newHarness(t, roomy)
	h.asset(machine("vm-1"))
	h.put(level("power", "vm-1", QuantityPower, "W", RolePrimary))
	h.put(level("cpu", "vm-1", QuantityCPUUsed, "MHz", RolePrimary))
	h.put(level("memory", "vm-1", QuantityMemoryUsed, "KiB", RolePrimary))
	h.samples("power", 1, "350.25")
	h.samples("cpu", 1, "2400.5")
	h.samples("memory", 1, "4194304")
	out := h.usage("vm-1", five(0), five(1))
	if got := joulesOf(out); got != "complete[] J=105075 Wh=29.1875 power:primary=105075" {
		t.Fatalf("350.25 W over 300 s: %s", got)
	}
	if got := used(out); got != "cpu_used MHz-s complete[] 300/0 total=720150;memory_used B-s complete[] 300/0 total=1288490188800;" {
		t.Fatalf("2,400.5 MHz and 4,194,304 KiB over 300 s: %s", got)
	}
	if out.Energy.Counters[0].Quantity != QuantityPower || out.Used[1].Counters[0].Amount != "1288490188800" || out.Used[1].Counters[0].Seconds != 300 || out.Profile != 0 {
		t.Fatalf("%+v", out)
	}
	h.put(summed("joules", "vm-1", "J", RolePrimary))
	h.put(summed("kilo", "vm-1", "kJ", RoleEstimate))
	h.samples("joules", 2, "1", "0.000001")
	h.samples("kilo", 2, "1.5")
	if got := joulesOf(h.usage("vm-1", five(1), five(3))); got != "complete[] J=1.000001 Wh=- joules:primary=1.000001 kilo:estimate=1500 power:primary=-" {
		t.Fatalf("an amount in joules that is no exact watt-hour states joules alone: %s", got)
	}
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "complete[] J=105076 Wh=- joules:primary=1 kilo:estimate=1500 power:primary=105075" {
		t.Fatalf("an estimate is listed and never summed: %s", got)
	}
	for _, c := range []struct {
		unit string
		want string
	}{{"MJ", "2000000"}, {"Wh", "7200"}, {"kWh", "7200000"}, {"MWh", "7200000000"}} {
		g := newHarness(t, nil)
		g.asset(machine("vm-1"))
		g.put(summed("e", "vm-1", c.unit, RolePrimary))
		g.samples("e", 1, "2")
		if got := g.usage("vm-1", five(0), five(1)).Energy.Joules; got != c.want {
			t.Fatalf("2 %s: %s J", c.unit, got)
		}
	}
	g := newHarness(t, nil)
	g.asset(machine("vm-1"))
	g.put(level("kw", "vm-1", QuantityPower, "kW", RolePrimary))
	g.put(level("ghz", "vm-1", QuantityCPUUsed, "GHz", RolePrimary))
	g.put(level("gib", "vm-1", QuantityMemoryUsed, "GiB", RolePrimary))
	g.samples("kw", 1, "0.000001")
	g.samples("ghz", 1, "2.4005")
	g.samples("gib", 1, "0.5")
	out = g.usage("vm-1", five(0), five(1))
	if joulesOf(out) != "complete[] J=0.3 Wh=- kw:primary=0.3" || used(out) != "cpu_used MHz-s complete[] 300/0 total=720150;memory_used B-s complete[] 300/0 total=161061273600;" {
		t.Fatalf("kW, GHz and GiB: %s %s", joulesOf(out), used(out))
	}
}

func TestAUsedSeriesNeverEntersEnergy(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(Asset{Origins: delivery(), ID: "host", Kind: Host, Created: october.Add(-day), Revision: 1})
	h.put(level("cpu", "host", QuantityCPUUsed, "MHz", RolePrimary))
	h.put(level("memory", "host", QuantityMemoryUsed, "KiB", RolePrimary))
	h.samples("cpu", 1, "100", "100", "100", "100")
	h.samples("memory", 1, "1", "1", "1", "1")
	out := h.usage("host", five(0), five(4))
	if en(out) != "incomplete[no_counter] 0/1200 total=-" || out.Energy.Joules != "" || len(out.Used) != 2 || out.Used[0].Result != Complete {
		t.Fatalf("used series alone give no energy: %s %s", en(out), used(out))
	}
	h.put(summed("energy", "host", "J", RolePrimary))
	h.samples("energy", 1, "10", "20", "30", "40")
	out = h.usage("host", five(0), five(4))
	if got := joulesOf(out); got != "complete[] J=100 Wh=- energy:primary=100" {
		t.Fatalf("an energy counter beside used series that cover the same seconds: %s", got)
	}
	if got := used(out); got != "cpu_used MHz-s complete[] 1200/0 total=120000;memory_used B-s complete[] 1200/0 total=1228800;" {
		t.Fatal(got)
	}
	h.put(level("cpu-2", "host", QuantityCPUUsed, "MHz", RolePrimary))
	h.samples("cpu-2", 1, "5")
	out = h.usage("host", five(0), five(4))
	if joulesOf(out) != "complete[] J=100 Wh=- energy:primary=100" || used(out) != "cpu_used MHz-s incomplete[counters_overlap] 1200/0 total=-;memory_used B-s complete[] 1200/0 total=1228800;" {
		t.Fatalf("an overlap of used CPU stays in its group: %s | %s", joulesOf(out), used(out))
	}
}

func TestAnEmptyRoleIsNeverSummed(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	h.put(summed("unstated", "vm-1", "J", ""))
	h.samples("unstated", 1, "7", "7")
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "incomplete[no_counter role_unstated] J=- Wh=- unstated:-=14" {
		t.Fatalf("an empty role alone: %s", got)
	}
	h.put(summed("primary", "vm-1", "J", RolePrimary))
	h.samples("primary", 1, "5", "5")
	out := h.usage("vm-1", five(0), five(2))
	if got := joulesOf(out); got != "incomplete[role_unstated] J=10 Wh=- primary:primary=10 unstated:-=14" || out.Energy.Covered != 600 {
		t.Fatalf("an empty role beside a primary: %s", got)
	}
	h.put(level("cpu", "vm-1", QuantityCPUUsed, "MHz", ""))
	h.samples("cpu", 1, "1")
	if got := used(h.usage("vm-1", five(0), five(1))); got != "cpu_used MHz-s incomplete[no_counter role_unstated] 0/300 total=-;" {
		t.Fatalf("an empty role of used CPU: %s", got)
	}
	_, err := h.r.PutCounter("ws1", "vc-1", summed("other", "vm-1", "J", "auxiliary"))
	wantErr(t, err, ErrInvalid, "an unknown role")
}

func TestCounterFormsByQuantityKindAndUnit(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(Asset{Origins: delivery(), ID: "vm-1", Kind: VM, Created: at(0), Revision: 1})
	good := summed("c", "vm-1", "J", RolePrimary)
	for name, spec := range map[string]Counter{
		"no quantity":                     alter(good, func(c *Counter) { c.Quantity = "" }),
		"an unknown quantity":             alter(good, func(c *Counter) { c.Quantity = "heat" }),
		"no kind":                         alter(good, func(c *Counter) { c.Kind = "" }),
		"energy as a level":               alter(good, func(c *Counter) { c.Kind = KindLevel }),
		"power as an interval":            alter(good, func(c *Counter) { c.Quantity, c.Unit = QuantityPower, "W" }),
		"kW as cumulative energy":         alter(good, func(c *Counter) { c.Kind, c.Unit, c.Interval = KindCumulative, "kW", 0 }),
		"W as interval energy":            alter(good, func(c *Counter) { c.Unit = "W" }),
		"a cumulative counter with steps": alter(good, func(c *Counter) { c.Kind = KindCumulative }),
		"an interval of zero":             alter(good, func(c *Counter) { c.Interval = 0 }),
		"an interval not dividing a day":  alter(good, func(c *Counter) { c.Interval = 7 }),
		"an interval above a day":         alter(good, func(c *Counter) { c.Interval = 2 * daySeconds }),
		"the source label KB":             level("c", "vm-1", QuantityMemoryUsed, "KB", RolePrimary),
		"MHz as power":                    level("c", "vm-1", QuantityPower, "MHz", RolePrimary),
		"KiB as used CPU":                 level("c", "vm-1", QuantityCPUUsed, "KiB", RolePrimary),
		"a cumulative used CPU":           alter(level("c", "vm-1", QuantityCPUUsed, "MHz", RolePrimary), func(c *Counter) { c.Kind, c.Interval = KindCumulative, 0 }),
		"a malformed meter":               alter(good, func(c *Counter) { c.Meter = "a meter" }),
	} {
		_, err := h.r.PutCounter("ws1", "vc-1", spec)
		wantErr(t, err, ErrInvalid, name)
	}
	h.put(level("kw", "vm-1", QuantityPower, "kW", RolePrimary))
	h.put(alter(good, func(c *Counter) { c.ID, c.Kind, c.Interval = "cumulative-joules", KindCumulative, 0 }))
	h.put(good)
	before := h.r.dump()
	h.put(good)
	for name, apply := range map[string]func(*Counter){
		"quantity": func(c *Counter) { c.Quantity, c.Kind, c.Unit = QuantityPower, KindLevel, "W" }, "kind": func(c *Counter) { c.Kind, c.Interval = KindCumulative, 0 },
		"role": func(c *Counter) { c.Role = RoleRedundant }, "interval": func(c *Counter) { c.Interval = 600 }, "meter": func(c *Counter) { c.Meter = "m" },
	} {
		_, err := h.r.PutCounter("ws1", "vc-1", alter(good, apply))
		wantErr(t, err, ErrConflict, name)
	}
	put := func(readings ...Reading) error {
		_, err := h.r.PutReadings("ws1", "vc-1", "c", readings)
		return err
	}
	wantErr(t, put(Reading{Origins: delivery(), At: five(1).Add(time.Minute), Value: "1", Generation: 1, Revision: 1}), ErrInvalid, "an instant off the interval")
	wantErr(t, put(Reading{Origins: delivery(), At: five(0), Value: "1", Generation: 1, Revision: 1}), ErrRejected, "an interval that opens before the creation")
	h.unchanged(before, "refused forms and readings")
	if err := put(Reading{Origins: delivery(), At: five(1), Value: "1", Generation: 1, Revision: 1}); err != nil {
		t.Fatalf("the first interval after the creation: %v", err)
	}
	err := h.r.PutAsset("ws1", "vc-1", Asset{Origins: delivery(), ID: "vm-1", Kind: VM, Created: five(1).Add(-time.Minute), Revision: 2})
	wantErr(t, err, ErrRejected, "a creation inside a stored interval")
	page, err := h.r.Counters("ws1", "vc-1", "vm-1", "", 4)
	if err != nil || len(page.Items) != 3 || fmt.Sprint(page.Items[0].Counter) != fmt.Sprint(good) {
		t.Fatalf("%+v %v", page, err)
	}
}

func TestARedundantMeterIsComparedAndNeverSummed(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	h.put(summed("meter", "vm-1", "J", RolePrimary))
	h.put(level("check", "vm-1", QuantityPower, "W", RoleRedundant))
	h.samples("meter", 1, "30000", "30000")
	h.samples("check", 1, "100.5", "101")
	out := h.usage("vm-1", five(0), five(2))
	if got := joulesOf(out); got != "complete[] J=60000 Wh=- check:redundant=60450 meter:primary=60000" {
		t.Fatalf("within 200 basis points: %s", got)
	}
	h.samples("check", 3, "200")
	h.samples("meter", 3, "30000")
	if got := joulesOf(h.usage("vm-1", five(0), five(3))); got != "incomplete[meters_disagree] J=90000 Wh=25 check:redundant=120450 meter:primary=90000" {
		t.Fatalf("beyond the tolerance: %s", got)
	}
	if got := joulesOf(h.usage("vm-1", five(0), five(4))); got != "incomplete[not_read] J=90000 Wh=25 check:redundant=120450 meter:primary=90000" {
		t.Fatalf("no comparison over seconds the primary does not cover: %s", got)
	}
	installed := DefaultProfile()
	installed.RedundantToleranceBP = 0
	if _, err := h.r.InstallProfile(installed); err != nil {
		t.Fatal(err)
	}
	out = h.usage("vm-1", five(0), five(2))
	if got := joulesOf(out); got != "incomplete[meters_disagree] J=60000 Wh=- check:redundant=60450 meter:primary=60000" || out.Profile != 1 {
		t.Fatalf("the tolerance of the active profile: %s %d", got, out.Profile)
	}
	if got := joulesOf(h.usage("vm-1", five(1), five(3))); got != "incomplete[meters_disagree] J=60000 Wh=- check:redundant=90300 meter:primary=60000" {
		t.Fatal(got)
	}
}

func TestAHostMeterThatStandsStillIsNotComplete(t *testing.T) {
	h := newHarness(t, roomy)
	h.asset(Asset{Origins: delivery(), ID: "host", Kind: Host, Created: october.Add(-day), Revision: 1})
	h.asset(machine("vm-1"))
	h.put(summed("energy", "host", "J", RolePrimary))
	h.put(summed("energy-vm", "vm-1", "J", RolePrimary))
	zeros := make([]string, 13)
	for index := range zeros {
		zeros[index] = "0"
	}
	h.samples("energy", 1, zeros[:11]...)
	h.samples("energy", 12, "5", "0")
	h.samples("energy-vm", 1, zeros...)
	if got := joulesOf(h.usage("host", five(0), five(11))); got != "complete[] J=0 Wh=0 energy:primary=0" {
		t.Fatalf("eleven still intervals are below an hour: %s", got)
	}
	if _, err := h.r.PutReadings("ws1", "vc-1", "energy", []Reading{{Origins: delivery(), At: five(12), Value: "0", Generation: 1, Revision: 2}}); err != nil {
		t.Fatal(err)
	}
	for name, window := range map[string][2]int{"an hour": {0, 12}, "five minutes inside a still hour": {5, 6}, "a window that ends inside the hour": {12, 13}} {
		if got := joulesOf(h.usage("host", five(window[0]), five(window[1]))); got != "incomplete[meter_still] J=0 Wh=0 energy:primary=0" {
			t.Fatalf("%s: %s", name, got)
		}
	}
	if got := joulesOf(h.usage("vm-1", five(0), five(13))); got != "complete[] J=0 Wh=0 energy-vm:primary=0" {
		t.Fatalf("a virtual machine may be switched off: %s", got)
	}
	installed := DefaultProfile()
	installed.StillSeconds = 7200
	if _, err := h.r.InstallProfile(installed); err != nil {
		t.Fatal(err)
	}
	if got := joulesOf(h.usage("host", five(0), five(13))); got != "complete[] J=0 Wh=0 energy:primary=0" {
		t.Fatalf("the still seconds of the active profile: %s", got)
	}
	g := newHarness(t, nil)
	g.asset(Asset{Origins: delivery(), ID: "host", Kind: Host, Created: october.Add(-day), Revision: 1})
	g.counter("wh", "host", "Wh")
	g.read("wh", rd(0, "50", 1), rd(1, "50", 1), rd(2, "60", 1))
	if got := en(g.usage("host", at(0), at(2))); got != "incomplete[meter_still] 7200/0 total=10 wh=10/7200" {
		t.Fatalf("a still hour of a cumulative meter: %s", got)
	}
	if got := en(g.usage("host", at(1), at(2))); got != "complete[] 3600/0 total=10 wh=10/3600" {
		t.Fatalf("a still hour that only touches the window: %s", got)
	}
	g.put(level("redundant", "host", QuantityPower, "W", RoleRedundant))
	if got := en(g.usage("host", at(0), at(2))); got != "incomplete[meter_still] 7200/0 total=10 redundant=-/0 wh=10/7200" {
		t.Fatal(got)
	}
}

func TestMeterGroupsSumDisjointMeters(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	h.asset(machine("vm-2"))
	h.put(summed("a", "vm-1", "J", RolePrimary))
	h.put(summed("b", "vm-1", "J", RolePrimary))
	h.put(summed("check", "vm-1", "J", RoleRedundant))
	h.put(summed("elsewhere", "vm-2", "J", RolePrimary))
	h.samples("a", 1, "10", "10")
	h.samples("b", 1, "20", "20")
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "incomplete[counters_overlap] J=- Wh=- a:primary=20 b:primary=40 check:redundant=-" {
		t.Fatalf("two primaries without a group: %s", got)
	}
	group := MeterGroup{ID: "g", Asset: "vm-1", Group: GroupEnergy, Members: []string{"b", "a"}, Additive: true}
	for name, spec := range map[string]MeterGroup{
		"one member": alter(group, func(g *MeterGroup) { g.Members = []string{"a"} }), "a member twice": alter(group, func(g *MeterGroup) { g.Members = []string{"a", "a"} }),
		"an unknown group": alter(group, func(g *MeterGroup) { g.Group = "power" }), "no identifier": alter(group, func(g *MeterGroup) { g.ID = "" }),
		"more members than counters": alter(group, func(g *MeterGroup) { g.Members = []string{"a", "b", "c", "d", "e"} }),
	} {
		_, err := h.r.putMeterGroup("ws1", "vc-1", spec)
		wantErr(t, err, ErrInvalid, name)
	}
	for name, spec := range map[string]MeterGroup{
		"a redundant member":          alter(group, func(g *MeterGroup) { g.Members = []string{"a", "check"} }),
		"a member of another asset":   alter(group, func(g *MeterGroup) { g.Members = []string{"a", "elsewhere"} }),
		"members of another quantity": alter(group, func(g *MeterGroup) { g.Group = GroupCPUUsed }),
	} {
		_, err := h.r.putMeterGroup("ws1", "vc-1", spec)
		wantErr(t, err, ErrRejected, name)
	}
	_, err := h.r.putMeterGroup("ws1", "vc-1", alter(group, func(g *MeterGroup) { g.Members = []string{"a", "z"} }))
	wantErr(t, err, ErrNotFound, "an unknown member")
	_, err = h.r.putMeterGroup("ws2", "vc-1", group)
	wantErr(t, err, ErrNotFound, "another workspace")
	parallel := alter(group, func(g *MeterGroup) { g.ID, g.Additive = "p", false })
	if state, err := h.r.putMeterGroup("ws1", "vc-1", parallel); err != nil || state != Live {
		t.Fatal(state, err)
	}
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "incomplete[counters_overlap] J=- Wh=- a:primary=20 b:primary=40 check:redundant=-" {
		t.Fatalf("a group that is not additive keeps the overlap: %s", got)
	}
	_, err = h.r.putMeterGroup("ws1", "vc-1", group)
	wantErr(t, err, ErrRejected, "a member of another live group")
	if _, err := h.r.voidMeterGroup("ws1", "vc-1", "p", ByOperator); err != nil {
		t.Fatal(err)
	}
	if state, err := h.r.putMeterGroup("ws1", "vc-1", group); err != nil || state != Live {
		t.Fatal(state, err)
	}
	before := h.r.dump()
	if state, err := h.r.putMeterGroup("ws1", "vc-1", alter(group, func(g *MeterGroup) { g.Members = []string{"a", "b"} })); err != nil || state != Live {
		t.Fatalf("a repeat in another order: %v %v", state, err)
	}
	_, err = h.r.putMeterGroup("ws1", "vc-1", alter(group, func(g *MeterGroup) { g.Additive = false }))
	wantErr(t, err, ErrConflict, "a repeat that is not additive")
	h.unchanged(before, "a repeat and a conflict")
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "complete[] J=60 Wh=- a:primary=20 b:primary=40 check:redundant=-" {
		t.Fatalf("an additive group sums its members: %s", got)
	}
	views, err := h.r.MeterGroups("ws1", "vc-1", "vm-1")
	if err != nil || fmt.Sprint(views) != "[{{g vm-1 energy [a b] true [{  0 g}]} live} {{p vm-1 energy [a b] false [{  0 p}]} voided}]" {
		t.Fatalf("%v %v", views, err)
	}
	views[0].Group.Members[0] = "x"
	if again, _ := h.r.MeterGroups("ws1", "vc-1", "vm-1"); again[0].Group.Members[0] != "a" {
		t.Fatal("a listed group shares its members")
	}
	if _, err := h.r.MeterGroups("ws2", "vc-1", "vm-1"); err != ErrNotFound {
		t.Fatal(err)
	}
	if state, err := h.r.voidMeterGroup("ws1", "vc-1", "g", WrongReport); err != nil || state != Voided {
		t.Fatal(state, err)
	}
	_, err = h.r.voidMeterGroup("ws1", "vc-1", "g", ByOperator)
	wantErr(t, err, ErrConflict, "a second reason")
	_, err = h.r.voidMeterGroup("ws1", "vc-1", "g", "")
	wantErr(t, err, ErrInvalid, "no reason")
	_, err = h.r.voidMeterGroup("ws1", "vc-1", "zz", ByOperator)
	wantErr(t, err, ErrNotFound, "an unknown group")
	if got := joulesOf(h.usage("vm-1", five(0), five(2))); got != "incomplete[counters_overlap] J=- Wh=- a:primary=20 b:primary=40 check:redundant=-" {
		t.Fatalf("a voided group sums nothing: %s", got)
	}
	limited := newHarness(t, func(l *Limits) { l.Counters = 2 })
	limited.asset(machine("vm-1"))
	limited.put(summed("a", "vm-1", "J", RolePrimary))
	limited.put(summed("b", "vm-1", "J", RolePrimary))
	for index := 0; index < 2; index++ {
		id := fmt.Sprintf("g%d", index)
		if _, err := limited.r.putMeterGroup("ws1", "vc-1", alter(group, func(g *MeterGroup) { g.ID = id })); err != nil {
			t.Fatal(err)
		}
		if _, err := limited.r.voidMeterGroup("ws1", "vc-1", id, ByOperator); err != nil {
			t.Fatal(err)
		}
	}
	_, err = limited.r.putMeterGroup("ws1", "vc-1", alter(group, func(g *MeterGroup) { g.ID = "g2" }))
	wantErr(t, err, ErrLimit, "voided groups count for good")
}

func TestEpochsOfOneMeterTouchAtADayEdge(t *testing.T) {
	h := newHarness(t, nil)
	h.asset(machine("vm-1"))
	first := alter(hb200(Counter{Origins: delivery(), ID: "e1", Asset: "vm-1", Unit: "Wh", MaxGap: 3600}), func(c *Counter) { c.Meter = "m" })
	h.put(first)
	_, err := h.r.PutCounter("ws1", "vc-1", alter(first, func(c *Counter) { c.ID, c.Unit = "e2", "kWh" }))
	wantErr(t, err, ErrRejected, "an epoch in another unit")
	_, err = h.r.PutCounter("ws1", "vc-1", alter(first, func(c *Counter) { c.ID, c.Role = "e2", RoleRedundant }))
	wantErr(t, err, ErrRejected, "an epoch in another role")
	h.put(alter(first, func(c *Counter) { c.ID = "e2" }))
	h.put(alter(first, func(c *Counter) { c.ID, c.Meter = "other", "n" }))
	h.read("e1", rd(22, "100", 1), rd(23, "110", 1), rd(24, "120", 1))
	before := h.r.dump()
	for name, batch := range map[string][]Reading{
		"an epoch inside another":          {rd(23, "0", 1)},
		"epochs that overlap":              {rd(23, "0", 1), rd(25, "5", 1)},
		"epochs that touch off a day edge": {rd(21, "0", 1), rd(22, "5", 1)},
		"an epoch around another":          {rd(21, "0", 1), rd(25, "5", 1)},
	} {
		_, err := h.r.PutReadings("ws1", "vc-1", "e2", batch)
		wantErr(t, err, ErrRejected, name)
	}
	h.unchanged(before, "overlapping epochs")
	h.read("e2", rd(24, "0", 1), rd(25, "7", 1))
	if got := en(h.usage("vm-1", at(22), at(26))); got != "incomplete[not_read] 10800/3600 total=27 e1=20/7200 e2=7/3600 other=-/0" {
		t.Fatalf("epochs that touch at a day edge are one meter: %s", got)
	}
	if got := en(h.usage("vm-1", at(22), at(25))); got != "complete[] 10800/0 total=27 e1=20/7200 e2=7/3600 other=-/0" {
		t.Fatal(got)
	}
	_, err = h.r.PutReadings("ws1", "vc-1", "e1", []Reading{rd(25, "130", 1)})
	wantErr(t, err, ErrRejected, "an earlier epoch that grows into a later one")
	if _, err := h.r.VoidCounter("ws1", "vc-1", "e2", ByOperator); err != nil {
		t.Fatal(err)
	}
	h.read("e1", rd(25, "130", 1))
	_, err = h.r.PutCounter("ws1", "vc-1", alter(first, func(c *Counter) { c.ID, c.MaxGap = "e3", 60 }))
	wantErr(t, err, ErrRejected, "an epoch with another longest gap")
}

func TestHB200EncodingsAreUnchanged(t *testing.T) {
	for name, c := range map[string]struct {
		value any
		want  string
	}{
		"counter": {Counter{ID: "c", Asset: "a", Unit: "Wh", MaxGap: 3600}, `{"ID":"c","Asset":"a","Unit":"Wh","MaxGap":3600}`},
		"energy": {Energy{Result: Complete, Counters: []CounterEnergy{{Counter: "c", Energy: "1.5", Seconds: 60}}, Total: "1.5"},
			`{"Result":"complete","Reasons":null,"Covered":0,"Uncovered":0,"Counters":[{"Counter":"c","Energy":"1.5","Seconds":60}],"Total":"1.5"}`},
		"result":       {Result{Asset: "a", Sequence: 3, Change: 2}, `{"Asset":"a","WindowStart":"0001-01-01T00:00:00Z","WindowEnd":"0001-01-01T00:00:00Z","Window":0,"Configuration":{"Result":"","Reasons":null,"Covered":0,"Uncovered":0,"Entries":null,"None":null},"Energy":{"Result":"","Reasons":null,"Covered":0,"Uncovered":0,"Counters":null,"Total":""},"Sequence":3,"Change":2}`},
		"counter view": {CounterView{Counter: Counter{ID: "c", Asset: "a", Unit: "kWh", MaxGap: 1}, State: Live}, `{"Counter":{"ID":"c","Asset":"a","Unit":"kWh","MaxGap":1},"State":"live"}`},
		"meter group":  {MeterGroup{}, `{}`},
		"measured":     {Measured{}, `{}`},
	} {
		data, err := json.Marshal(c.value)
		if err != nil || string(data) != c.want {
			t.Errorf("%s: %s %v", name, data, err)
		}
	}
}
