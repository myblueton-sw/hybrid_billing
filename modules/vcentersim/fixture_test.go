package vcentersim

import (
	"math/big"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	_ "time/tzdata"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const energy, power, cpu, memory = "power.energy.summation", "power.power.average", "cpu.usagemhz.average", "mem.consumed.average"

func TestTheFixtureCoversTwoHostsTwelveVMsAndThreeMonths(t *testing.T) {
	s := simulator(t, FaultPlan{})
	doc := s.fixture.doc
	if len(doc.Hosts) != 2 || len(doc.VMs) != 12 || !doc.From.Equal(september) || !doc.To.Equal(december) {
		t.Fatalf("hosts %d vms %d from %s to %s", len(doc.Hosts), len(doc.VMs), doc.From, doc.To)
	}
	first, last := inventoryAt(t, s, september.Add(24*time.Hour)), inventoryAt(t, s, december)
	if len(first) != 13 || first["vm-12"].ID != "" || first["vm-11"].ID == "" {
		t.Errorf("the first day lists %d assets", len(first))
	}
	if len(last) != 13 || last["vm-11"].ID != "" || last["vm-12"].Host != "host-b" || last["vm-12"].Created != at("2026-10-05T08:30:00Z") {
		t.Errorf("the last day lists %d assets", len(last))
	}
	if last["host-a"].Kind != vmhistory.Host || last["host-a"].CPUs != "32" || last["vm-07"].Organization != "org-b" || last["vm-12"].Organization != "" {
		t.Errorf("assets %+v %+v", last["host-a"], last["vm-07"])
	}
	uuids := map[string]bool{}
	for _, asset := range last {
		if asset.InstanceUUID == "" || uuids[asset.InstanceUUID] {
			t.Errorf("%s has no unique instance UUID", asset.ID)
		}
		uuids[asset.InstanceUUID] = true
	}
	samples := allSamples(t, s, span(at("2026-10-05T08:00:00Z"), 1))
	if got := series(samples, "vm-12", cpu); len(got) != 6 || !got[0].At.Equal(at("2026-10-05T08:35:00Z")) {
		t.Errorf("a VM created at 08:30 is sampled from 08:35: %+v", got)
	}
}

func TestTheResizeAndTheVMotionArriveAsEventsAndInventory(t *testing.T) {
	s := simulator(t, FaultPlan{})
	events := allEvents(t, s, span(at("2026-10-15T00:00:00Z"), 24))
	if len(events) != 1 || events[0].Type != "VmReconfiguredEvent" || events[0].Asset != "vm-03" || events[0].CPUs != "4" || events[0].Memory != (vmhistory.Size{Value: "16", Unit: "GiB"}) {
		t.Errorf("the resize: %+v", events)
	}
	if before, after := inventoryAt(t, s, at("2026-10-15T00:00:00Z"))["vm-03"], inventoryAt(t, s, at("2026-10-16T00:00:00Z"))["vm-03"]; before.CPUs != "2" || after.CPUs != "4" {
		t.Errorf("the resize in the inventory: %s then %s", before.CPUs, after.CPUs)
	}
	moved := allEvents(t, s, span(at("2026-10-20T09:00:00Z"), 1))
	if len(moved) != 1 || moved[0].Type != "VmMigratedEvent" || moved[0].FromHost != "host-a" || moved[0].Host != "host-b" || moved[0].At != at("2026-10-20T09:12:30Z") {
		t.Errorf("the vMotion: %+v", moved)
	}
	if before, after := inventoryAt(t, s, at("2026-10-20T00:00:00Z"))["vm-05"], inventoryAt(t, s, at("2026-10-21T00:00:00Z"))["vm-05"]; before.Host != "host-a" || after.Host != "host-b" {
		t.Errorf("the vMotion in the inventory: %s then %s", before.Host, after.Host)
	}
	if got := series(allSamples(t, s, span(at("2026-10-20T09:00:00Z"), 1)), "vm-05", cpu); len(got) != 12 {
		t.Errorf("a VM keeps its samples across a vMotion: %d", len(got))
	}
}

func TestTheResetIsAHostRebootWithAMissingStretch(t *testing.T) {
	s := simulator(t, FaultPlan{})
	events := allEvents(t, s, span(at("2026-11-08T03:00:00Z"), 1))
	if len(events) != 2 || events[0].Type != "HostConnectionLostEvent" || events[1].Type != "HostConnectedEvent" || events[1].BootTime != at("2026-11-08T03:10:00Z") {
		t.Errorf("the reboot events: %+v", events)
	}
	samples := allSamples(t, s, span(at("2026-11-08T03:00:00Z"), 1))
	if got := series(samples, "host-b", energy); len(got) != 10 || !got[0].At.Equal(at("2026-11-08T03:15:00Z")) {
		t.Errorf("host-b energy around the reboot: %d", len(got))
	}
	if got := series(samples, "vm-07", cpu); len(got) != 10 {
		t.Errorf("a VM on the rebooted host: %d", len(got))
	}
	if got := series(samples, "host-a", energy); len(got) != 12 {
		t.Errorf("the other host: %d", len(got))
	}
	before, after := inventoryAt(t, s, at("2026-11-08T00:00:00Z"))["host-b"], inventoryAt(t, s, at("2026-11-09T00:00:00Z"))["host-b"]
	if !before.BootTime.Equal(at("2026-08-22T06:00:00Z")) || !after.BootTime.Equal(at("2026-11-08T03:10:00Z")) {
		t.Errorf("boot times %s then %s", before.BootTime, after.BootTime)
	}
}

func TestTheReplacedMeterTheGapAndTheStillMeter(t *testing.T) {
	s := simulator(t, FaultPlan{})
	replaced := series(allSamples(t, s, span(at("2026-10-28T11:00:00Z"), 2)), "host-b", energy)
	if len(replaced) != 24 || replaced[11].Instance != "psu-1" || replaced[12].Instance != "psu-2" || !replaced[11].At.Equal(at("2026-10-28T12:00:00Z")) {
		t.Errorf("the replaced meter: %+v %+v", replaced[11], replaced[12])
	}
	gap := allSamples(t, s, span(at("2026-10-07T09:00:00Z"), 3))
	if got := series(gap, "host-a", energy); len(got) != 24 {
		t.Errorf("the gap leaves %d of 36 energy samples", len(got))
	}
	if got := series(gap, "host-a", power); len(got) != 36 {
		t.Errorf("the redundant meter has no gap: %d", len(got))
	}
	still := allSamples(t, s, span(at("2026-11-03T01:00:00Z"), 4))
	zeros := 0
	for _, sample := range series(still, "host-b", energy) {
		if sample.Value == "0" {
			zeros++
			if !sample.At.After(at("2026-11-03T02:00:00Z")) || sample.At.After(at("2026-11-03T04:00:00Z")) {
				t.Errorf("a still reading outside the stretch at %s", sample.At)
			}
		}
	}
	if zeros != 24 {
		t.Errorf("still readings %d", zeros)
	}
	for _, sample := range series(still, "host-b", power) {
		if sample.Value == "0.00" {
			t.Errorf("the redundant meter stood still at %s", sample.At)
		}
	}
}

func joules(t *testing.T, text string) *big.Rat {
	t.Helper()
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		t.Fatalf("not a decimal: %q", text)
	}
	return value
}

func TestTheRedundantMeterAgreesExactlyAndUnitsAreAsLabelled(t *testing.T) {
	s := simulator(t, FaultPlan{})
	samples := allSamples(t, s, span(october, 24))
	energies, powers := series(samples, "host-a", energy), series(samples, "host-a", power)
	if len(energies) != 288 || len(powers) != 288 {
		t.Fatalf("a day of host samples: %d %d", len(energies), len(powers))
	}
	for index := range energies {
		if energies[index].At != powers[index].At || joules(t, energies[index].Value).Cmp(new(big.Rat).Mul(joules(t, powers[index].Value), big.NewRat(300, 1))) != 0 {
			t.Fatalf("energy %s J is not power %s W over 300 s", energies[index].Value, powers[index].Value)
		}
	}
	units := map[string]string{}
	estimates := map[string]bool{}
	for _, sample := range samples {
		units[sample.Asset[:2]+" "+sample.Counter] = sample.Unit
		if sample.Interval != 300 || !strings.Contains(sample.Value, ".") && sample.Counter != energy && sample.Counter != memory {
			t.Fatalf("sample %+v", sample)
		}
		if sample.Asset[:2] == "vm" && sample.Counter == power {
			estimates[sample.Asset] = true
		}
	}
	want := map[string]string{"ho " + energy: "J", "ho " + power: "W", "vm " + cpu: "MHz", "vm " + memory: "KB", "vm " + power: "W"}
	if len(units) != len(want) {
		t.Errorf("units %v", units)
	}
	for key, unit := range want {
		if units[key] != unit {
			t.Errorf("%s is labelled %q", key, units[key])
		}
	}
	if len(estimates) != 1 || !estimates["vm-01"] {
		t.Errorf("VM power estimates %v", estimates)
	}
}

func TestOneMonthChangesDaylightSavingTime(t *testing.T) {
	s := simulator(t, FaultPlan{})
	zone, err := time.LoadLocation(s.fixture.doc.Zone)
	if err != nil {
		t.Fatal(err)
	}
	changed := map[string]bool{}
	for month := september; month.Before(december); month = month.AddDate(0, 1, 0) {
		_, start := month.In(zone).Zone()
		_, end := month.AddDate(0, 1, 0).Add(-time.Second).In(zone).Zone()
		changed[month.Format("2006-01")] = start != end
	}
	if !changed[s.fixture.doc.DSTMonth] || changed["2026-09"] || changed["2026-11"] || s.fixture.doc.DSTMonth != "2026-10" {
		t.Errorf("months that change offset in %s: %v", s.fixture.doc.Zone, changed)
	}
	events := allEvents(t, s, span(at("2026-10-25T00:00:00Z"), 1))
	if len(events) != 1 || events[0].Asset != "vm-09" {
		t.Errorf("a resize in the DST night: %+v", events)
	}
}

func TestAnInconsistentFixtureIsRefused(t *testing.T) {
	data, err := embedded.ReadFile("fixtures/vcenter.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := load(fstest.MapFS{"fixtures/vcenter.json": {Data: data}}); err != nil {
		t.Fatalf("the embedded fixture through a map: %v", err)
	}
	for name, change := range map[string]func(string) string{
		"an unknown field":         func(text string) string { return strings.Replace(text, `"zone"`, `"zone_name"`, 1) },
		"another source":           func(text string) string { return strings.Replace(text, `"vcenter-sim-1"`, `"vcenter-sim-2"`, 1) },
		"an event out of order":    func(text string) string { return strings.Replace(text, `"key": 1002`, `"key": 1000`, 1) },
		"a creation without event": func(text string) string { return strings.Replace(text, `"VmCreatedEvent"`, `"VmPoweredOnEvent"`, 1) },
		"an unaligned gap": func(text string) string {
			return strings.Replace(text, `"2026-10-07T10:00:00Z"`, `"2026-10-07T10:00:01Z"`, 1)
		},
		"a migration to nowhere": func(text string) string {
			return strings.Replace(text, `"from_host": "host-a"`, `"from_host": "host-z"`, 1)
		},
		"a removal without event":   func(text string) string { return strings.Replace(text, `"VmRemovedEvent"`, `"VmReconfiguredEvent"`, 1) },
		"an unknown measure":        func(text string) string { return strings.Replace(text, `"measure": "cpu"`, `"measure": "load"`, 1) },
		"a replacement off a meter": func(text string) string { return strings.Replace(text, `"instance": "psu-2"`, `"instance": ""`, 1) },
	} {
		changed := change(string(data))
		if changed == string(data) {
			t.Fatalf("%s changed nothing", name)
		}
		if _, err := load(fstest.MapFS{"fixtures/vcenter.json": {Data: []byte(changed)}}); err != ErrFixture {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := load(fstest.MapFS{"fixtures/vcenter.json": {Data: data}, "fixtures/extra.json": {Data: []byte("{}")}}); err != ErrFixture {
		t.Errorf("an extra file: %v", err)
	}
}
