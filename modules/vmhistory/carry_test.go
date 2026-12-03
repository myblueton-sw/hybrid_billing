package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestAWithheldDayWithholdsItsUsedSeriesAndConfigurationOnAnyDayOfTheRange(t *testing.T) {
	s := newScene(t)
	s.vm("vm-1", "2", "cust-a")
	if state, err := s.r.PutCounter("ws1", "vc-1", level("cpu", "vm-1", QuantityCPUUsed, "MHz", RolePrimary)); err != nil || state != Live {
		t.Fatal(state, err)
	}
	readings := make([]Reading, 0, 3*288)
	for k := range 3 * 288 {
		readings = append(readings, Reading{At: granuleAt(k + 1), Value: fmt.Sprint(100 + k%9), Generation: 1, Revision: 1, Origins: delivery()})
	}
	for len(readings) > 0 {
		size := min(len(readings), 500)
		s.read("cpu", readings[:size]...)
		readings = readings[size:]
	}
	s.seal(3, "vm-1")
	if _, err := s.r.VoidReading("ws1", "vc-1", "cpu", granuleAt(300), 1, WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	views := s.days("vm-1", dayText(0), dayText(2))
	for index, view := range views {
		withheldDay := index == 1
		if (view.Standing == SupersededPending) != withheldDay || len(view.Result.Used) != 1 {
			t.Fatalf("day %d: %+v", index, view)
		}
		used, config := view.Result.Used[0], view.Result.Configuration
		if !withheldDay {
			if used.Result != Complete || used.Total == "" || config.Result != Complete || config.Uncovered != 0 || view.Frozen != nil {
				t.Fatalf("day %d stays usable: %+v", index, view)
			}
			continue
		}
		if used.Result != Incomplete || !slices.Equal(used.Reasons, []string{SupersededPending}) || used.Total != "" || used.Covered != 0 || used.Uncovered != view.Result.Window || used.Quantity != QuantityCPUUsed || used.Unit != "MHz-s" {
			t.Fatalf("the used series of a withheld day that is not the current one: %+v", used)
		}
		if config.Result != Incomplete || config.Uncovered != view.Result.Window || config.Covered != 0 || len(config.Entries) != 0 || config.None != nil || !slices.Equal(config.Reasons, []string{SupersededPending}) {
			t.Fatalf("the configuration of a withheld day: %+v", config)
		}
		if view.Frozen == nil || view.Frozen.Used[0].Result != Complete || view.Frozen.Configuration.Uncovered != 0 {
			t.Fatalf("the frozen result is given apart: %+v", view.Frozen)
		}
	}
}

func TestAZoneChangeStartingAtAMissingOrRepeatedMidnightGivesExactPieces(t *testing.T) {
	for _, c := range []struct {
		zone        string
		year        int
		month       time.Month
		number      int
		first, last string
		want        string
	}{
		{"America/Santiago", 2027, 9, 5, "2027-09-04", "2027-09-06", "[2027-09-04/UTC 09-04T00+24h0m0s - -/UTC 09-05T00+4h0m0s - 2027-09-05/America/Santiago 09-05T04+23h0m0s a2027-09-05 2027-09-06/America/Santiago 09-06T03+24h0m0s -]"},
		{"America/Havana", 2027, 11, 7, "2027-11-06", "2027-11-08", "[2027-11-06/UTC 11-06T00+24h0m0s - -/UTC 11-07T00+4h0m0s - 2027-11-07/America/Havana 11-07T04+25h0m0s a2027-11-07 2027-11-08/America/Havana 11-08T05+24h0m0s -]"},
	} {
		h, _ := zoneHost(t, nil)
		location, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		begins := dayStart(c.year, c.month, c.number, location)
		if begins.In(location).Hour() == 0 && c.zone == "America/Santiago" {
			t.Fatalf("%s: the day was meant to start without a local midnight", c.zone)
		}
		if c.zone == "America/Havana" {
			second := time.Date(2027, 11, 7, 5, 0, 0, 0, time.UTC)
			if second.In(location).Hour() != 0 {
				t.Fatalf("%s: %s is meant to be the second local midnight", c.zone, second)
			}
			_, err := h.r.ProposeZone("ws1", ZoneChange{Zone: c.zone, From: second}, "alice")
			wantErr(t, err, ErrInvalid, "a change at the second occurrence of a repeated midnight")
		}
		if _, err := h.r.ProposeZone("ws1", ZoneChange{Zone: c.zone, From: begins}, "alice"); err != nil {
			t.Fatalf("%s: %v", c.zone, err)
		}
		if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
			t.Fatal(err)
		}
		first, _ := time.Parse(time.DateOnly, c.first)
		h.through(first.AddDate(0, 0, 5))
		h.clock.at = first.AddDate(0, 0, 20)
		day := begins.In(location).Format(time.DateOnly)
		h.aggregate("a"+day, "host", day)
		views := h.days("host", c.first, c.last)
		if got := pieceText(views); got != c.want {
			t.Fatalf("%s: %s", c.zone, got)
		}
		_, err = h.r.ProposeAggregate("ws1", "vc-1", "straddle", "host", c.first, "alice")
		if err != nil {
			t.Fatalf("%s: the UTC day before the change is whole: %v", c.zone, err)
		}
		if _, err := h.r.WithdrawProposal("ws1", "vc-1", "straddle", "alice"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAttributionAndMappingRecordsReplayAndArePinned(t *testing.T) {
	s := threeVMs(t)
	s.record("att-1", "host", 0)
	s.record("att-b", "host", 1)
	if _, err := s.r.VoidPlacement("ws1", "vc-1", "p-vm-3", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	s.record("att-2", "host", 0)
	s.approved(Proposal{ID: "void-b", Kind: VoidOrgMapProposal, Target: "map-b", Reason: WrongReport})
	firsts := map[string]string{}
	var records []Op
	for index, line := range s.journal.lines {
		op := decodeOp(t, line)
		again, err := json.Marshal(op)
		if err != nil || !bytes.Equal(again, line) {
			t.Fatalf("record %d does not re-encode byte-identically:\n%s\n%s", index+1, line, again)
		}
		kind := op.Kind
		if op.Proposal != nil && (op.Proposal.Kind == ProposeOrgMap || op.Proposal.Kind == VoidOrgMapProposal) {
			kind = "proposal/" + string(op.Proposal.Kind)
		}
		if op.Kind == OpAttribution {
			records = append(records, op)
		}
		if _, seen := firsts[kind]; !seen {
			sum := sha256.Sum256(line)
			firsts[kind] = hex.EncodeToString(sum[:8])
		}
	}
	want := map[string]string{
		"attribution":           "36b8e2679d62035b",
		"proposal/org_map":      "cb07bc24361cdae4",
		"proposal/org_map_void": "353507f8c1dbc770",
	}
	for kind, sum := range want {
		if firsts[kind] != sum {
			t.Errorf("%s pin: %s", kind, firsts[kind])
		}
	}
	if string(s.journal.lines[slices.IndexFunc(s.journal.ops(t), func(op Op) bool { return op.Kind == OpAttribution })]) != firstRecord {
		t.Fatalf("the first attribution record is pinned")
	}
	if len(records) != 3 || records[2].Attribution.Supersedes != "att-1" || records[2].Attribution.Revision != 2 {
		t.Fatalf("%+v", records)
	}
	replayed, _ := s.replayed(s.journal, s.settings, Ports{})
	for _, r := range []*Registry{s.r, replayed} {
		views, err := r.AttributionRecords("ws1", "vc-1", "host")
		if err != nil || len(views) != 3 || views[0].State != AttributionSuperseded || views[1].ID != "att-2" || views[2].ID != "att-b" {
			t.Fatalf("%+v %v", views, err)
		}
	}
	ops := s.journal.ops(t)
	for name, forge := range map[string]func([]Op) []Op{
		"a record repeated": func(ops []Op) []Op {
			return append(ops, ops[slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpAttribution })])
		},
		"shares that do not sum to the whole": func(ops []Op) []Op {
			index := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpAttribution })
			changed := ops[index].Attribution.copied()
			changed.Idle = "1"
			ops[index].Attribution = &changed
			return ops
		},
		"a revision without its predecessor": func(ops []Op) []Op {
			index := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpAttribution })
			return slices.Delete(ops, index, index+1)
		},
		"a record beside a span": func(ops []Op) []Op {
			index := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpAttribution })
			ops[index].Span = &Span{ID: "x"}
			return ops
		},
		"a record superseding another day's record": func(ops []Op) []Op {
			index := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpAttribution && op.ID == "att-b" })
			changed := ops[index].Attribution.copied()
			changed.Revision, changed.Supersedes = 2, "att-1"
			ops[index].Attribution = &changed
			return ops
		},
		"a record of a VM": func(ops []Op) []Op {
			index := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpAttribution })
			changed := ops[index].Attribution.copied()
			changed.Host = "vm-1"
			ops[index].Attribution = &changed
			return ops
		},
	} {
		forged := forge(slices.Clone(s.journal.ops(t)))
		if _, _, err := restart(t, &testClock{at: s.clock.at}, forged, s.settings, Ports{}); err == nil {
			t.Fatalf("%s replays", name)
		}
	}
	if _, _, err := restart(t, &testClock{at: s.clock.at}, ops, s.settings, Ports{}); err != nil {
		t.Fatal(err)
	}
}

const firstRecord = `{"kind":"attribution","at":"2026-11-13T09:00:00Z","workspace":"ws1","source":"vc-1","id":"att-1","actor":"carol","attribution":{"Host":"host","Day":"2026-10-01","Zone":"UTC","From":"2026-10-01T00:00:00Z","To":"2026-10-02T00:00:00Z","Revision":1,"Aggregate":"host-d0","Profile":1,"Granule":300,"Energy":"261048276432","Shares":[{"Organization":"org-1","Microjoules":"65262069000"},{"Organization":"org-2","Microjoules":"130524138144"}],"Unattributed":"32631034428","Idle":"32631034860"}}`

func TestMeasuredAttributionRecordBytesForTenOrganisations(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "64", 1, pulse)
	var organisations []string
	for n := range 10 {
		organisations = append(organisations, fmt.Sprintf("org-%08d-0000-4000-8000-%012d", n, n))
	}
	s.orgs.known["ws1"] = organisations
	for n, organisation := range organisations {
		key := fmt.Sprintf("cust-%d", n)
		id := fmt.Sprintf("vm-%02d", n)
		s.vm(id, "4", key)
		s.place("p-"+id, id, "host", at(-240), at(24*20))
		s.mapKey("map-"+key, key, organisation, october.Add(-10*day), time.Time{})
	}
	assets := []string{"host"}
	for n := range 10 {
		assets = append(assets, fmt.Sprintf("vm-%02d", n))
	}
	s.seal(1, assets...)
	s.record("att-0001", "host", 0)
	line := s.journal.lines[len(s.journal.lines)-1]
	if op := decodeOp(t, line); op.Kind != OpAttribution || len(op.Attribution.Shares) != 10 {
		t.Fatalf("%s", line)
	}
	if len(line) > 1300 {
		t.Fatalf("an attribution record of ten organisations takes %d bytes", len(line))
	}
	t.Logf("attribution record of ten organisations: %d bytes", len(line))
}
