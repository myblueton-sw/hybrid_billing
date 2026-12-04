package vmhistory

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"testing"
	"time"
)

const evictionCases = 30

type evictionCase struct {
	cumulative bool
	still      int64
	charge     bool
	values     []int64
	voids      []int
	used       bool
	sealed     [4]bool
	vmSealed   [4]bool
	recorded   [4]bool
	statement  bool
	windows    [][2]int
}

func evictionCaseOf(rnd *rand.Rand) evictionCase {
	c := evictionCase{cumulative: rnd.Intn(2) == 0, still: []int64{0, 1800, 0, 7200}[rnd.Intn(4)], charge: rnd.Intn(2) == 0, used: rnd.Intn(2) == 0, statement: rnd.Intn(2) == 0}
	for k := range 4 * 288 {
		value := int64(0)
		if edge := (k + 1) % 288; !(edge < 20 || edge > 268) || rnd.Intn(3) == 0 {
			value = int64(rnd.Intn(5000))
		}
		if rnd.Intn(10) == 0 {
			value = 0
		}
		c.values = append(c.values, value)
	}
	for range rnd.Intn(3) {
		c.voids = append(c.voids, rnd.Intn(4*288-1))
	}
	for n := range 4 {
		c.sealed[n], c.vmSealed[n], c.recorded[n] = rnd.Intn(5) > 0, rnd.Intn(5) > 0, rnd.Intn(3) == 0
	}
	for range 6 {
		from := rnd.Intn(4*96 - 1)
		c.windows = append(c.windows, [2]int{from, from + 1 + rnd.Intn(4*96-from)})
	}
	return c
}

func (c evictionCase) build(t *testing.T) *scene {
	s := newScene(t)
	if c.charge {
		s.chargeOn()
	}
	if c.still > 0 {
		version := 2
		if c.charge {
			version = 3
		}
		s.profileChange(version, func(p *Profile) {
			p.StillSeconds = c.still
			if c.charge {
				p.EnergyCharge = "on"
			}
		})
	}
	s.asset(host("host"))
	s.span(sized("host-s", "host", -240, 24*20, "8", "64 GiB", "100 GiB", ""))
	meter := energyInterval("host-e", "host")
	if c.cumulative {
		meter = Counter{ID: "host-e", Asset: "host", Unit: "J", MaxGap: 3600, Quantity: QuantityEnergy, Kind: KindCumulative, Role: RolePrimary, Origins: delivery()}
	}
	if _, err := s.r.PutCounter("ws1", "vc-1", meter); err != nil {
		t.Fatal(err)
	}
	var readings []Reading
	total := int64(0)
	for k, value := range c.values {
		total += value
		shown := value
		if c.cumulative {
			shown = total
		}
		readings = append(readings, Reading{At: granuleAt(k + 1), Value: fmt.Sprint(shown), Generation: 1, Revision: 1, Origins: delivery()})
	}
	if c.cumulative {
		readings = append([]Reading{{At: october, Value: "0", Generation: 1, Revision: 1, Origins: delivery()}}, readings...)
	}
	for len(readings) > 0 {
		size := min(len(readings), 500)
		s.read("host-e", readings[:size]...)
		readings = readings[size:]
	}
	for _, k := range c.voids {
		if _, err := s.r.VoidReading("ws1", "vc-1", "host-e", granuleAt(k+1), 1, WrongReport); err != nil {
			t.Fatal(err)
		}
	}
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-2", "3", "")
	if c.used {
		if _, err := s.r.PutCounter("ws1", "vc-1", Counter{ID: "vm-1-c", Asset: "vm-1", Unit: "MHz", MaxGap: 3600, Quantity: QuantityCPUUsed, Kind: KindLevel, Role: RolePrimary, Interval: 300, Origins: delivery()}); err != nil {
			t.Fatal(err)
		}
		var used []Reading
		for k := range 4 * 288 {
			used = append(used, Reading{At: granuleAt(k + 1), Value: fmt.Sprint(c.values[k] % 900), Generation: 1, Revision: 1, Origins: delivery()})
		}
		for len(used) > 0 {
			size := min(len(used), 500)
			s.read("vm-1-c", used[:size]...)
			used = used[size:]
		}
	}
	s.place("p-vm-1", "vm-1", "host", at(-240), at(24*20))
	s.place("p-vm-2", "vm-2", "host", at(-240), at(24*20))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.through(october.Add(4 * day))
	for n := range 4 {
		if c.sealed[n] {
			s.aggregate(fmt.Sprintf("host-d%d", n), "host", dayText(n))
		}
		if c.vmSealed[n] {
			s.aggregate(fmt.Sprintf("vm-1-d%d", n), "vm-1", dayText(n))
			s.aggregate(fmt.Sprintf("vm-2-d%d", n), "vm-2", dayText(n))
		}
	}
	for n := range 4 {
		if c.recorded[n] {
			_, _ = s.r.RecordAttribution("ws1", "vc-1", fmt.Sprintf("att-%d", n), "host", dayText(n), "carol")
		}
	}
	if c.statement {
		uses := useBook{}
		if draft, err := s.r.DraftStatement("ws1", "vc-1", "org-1", october, october.Add(4*day), uses.check); err == nil {
			_, _ = s.r.SealStatement("ws1", "vc-1", "st-1", draft, "carol", uses.check)
		}
	}
	return s
}

type evictionView struct {
	days       map[string][]string
	attributed []string
	usage      []string
	draft      string
	statements string
	records    string
}

func usagePrint(given Result) string {
	given.Sequence, given.Change = 0, 0
	data, _ := json.Marshal(given)
	return string(data)
}

func (c evictionCase) view(s *scene) evictionView {
	out := evictionView{days: map[string][]string{}}
	for _, asset := range []string{"host", "vm-1", "vm-2"} {
		out.days[asset] = s.dayPrints(asset, 0, 3)
	}
	for _, each := range s.attributionDays("host", 0, 3) {
		data, _ := json.Marshal(each)
		out.attributed = append(out.attributed, string(data))
	}
	for _, window := range c.windows {
		for _, asset := range []string{"host", "vm-1"} {
			out.usage = append(out.usage, usagePrint(s.usage(asset, october.Add(time.Duration(window[0])*900*time.Second), october.Add(time.Duration(window[1])*900*time.Second))))
		}
	}
	uses := useBook{}
	draft, err := s.r.DraftStatement("ws1", "vc-1", "org-1", october, october.Add(4*day), uses.check)
	out.draft = fmt.Sprint(draft.Microjoules, draft.Citations, err)
	statements, err := s.r.Statements("ws1", "vc-1")
	out.statements = fmt.Sprint(statements, err)
	records, err := s.r.Records("ws1")
	out.records = fmt.Sprint(records, err)
	return out
}

func evictedDays(s *scene, asset string) map[int]bool {
	stones, err := s.r.Evictions("ws1", "vc-1", asset)
	if err != nil {
		s.t.Fatal(err)
	}
	out := map[int]bool{}
	for _, stone := range stones {
		out[int(stone.Day.From.Sub(october)/day)] = true
	}
	return out
}

func TestEvictingNeverChangesARetainedPeriodAndReplaysEqually(t *testing.T) {
	rnd := rand.New(rand.NewSource(20261203))
	evictedAny, keptAny := 0, 0
	for index := range evictionCases {
		c := evictionCaseOf(rnd)
		s := c.build(t)
		before := c.view(s)
		s.clock.advance(retained + time.Hour)
		out := s.evict(retained)
		after := c.view(s)
		gone := map[string]map[int]bool{}
		for _, asset := range []string{"host", "vm-1", "vm-2"} {
			gone[asset] = evictedDays(s, asset)
			for n := range 4 {
				if gone[asset][n] {
					if !c.sealed[n] && asset == "host" || after.days[asset][n] == before.days[asset][n] {
						t.Fatalf("case %d: %s day %d evicted without an approved day or without a standing", index, asset, n)
					}
					continue
				}
				if after.days[asset][n] != before.days[asset][n] {
					t.Fatalf("case %d: retained %s day %d changed:\n%s\n%s", index, asset, n, before.days[asset][n], after.days[asset][n])
				}
			}
		}
		for n := range 4 {
			if gone["host"][n] || gone["vm-1"][n] || gone["vm-2"][n] {
				evictedAny++
				var day AttributionDay
				if json.Unmarshal([]byte(after.attributed[n]), &day) != nil || day.Record != nil {
					t.Fatalf("case %d: an evicted day %d is still usable: %s", index, n, after.attributed[n])
				}
				wantErr(t, second(s.r.RecordAttribution("ws1", "vc-1", fmt.Sprintf("att-x%d", n), "host", dayText(n), "carol")), ErrRejected, "recording an evicted day")
				continue
			}
			keptAny++
			if after.attributed[n] != before.attributed[n] {
				t.Fatalf("case %d: retained attribution day %d changed:\n%s\n%s", index, n, before.attributed[n], after.attributed[n])
			}
		}
		for at, window := range c.windows {
			from, to := october.Add(time.Duration(window[0])*900*time.Second), october.Add(time.Duration(window[1])*900*time.Second)
			for position, asset := range []string{"host", "vm-1"} {
				touched := false
				for n := range gone[asset] {
					if october.Add(time.Duration(n)*day).Before(to) && from.Before(october.Add(time.Duration(n+1)*day)) {
						touched = true
					}
				}
				if got, was := after.usage[2*at+position], before.usage[2*at+position]; !touched && got != was {
					t.Fatalf("case %d: a retained %s window %v changed:\n%s\n%s", index, asset, window, was, got)
				}
			}
		}
		if after.draft != before.draft || after.statements != before.statements || after.records != before.records {
			t.Fatalf("case %d: statements, citations or records changed:\n%s\n%s", index, before.draft, after.draft)
		}
		if again := s.evict(retained); again != (Evicted{}) {
			t.Fatalf("case %d: a second eviction %+v", index, again)
		}
		if out.Days > 0 {
			s.replayed(s.journal, s.settings, s.ports())
		}
		for asset, days := range gone {
			for n := range days {
				wantErr(t, second(s.r.ProposeAggregate("ws1", "vc-1", fmt.Sprintf("%s-x%d", asset, n), asset, dayText(n), "alice")), ErrEvicted, "a revision of an evicted day")
			}
		}
	}
	if evictedAny < evictionCases || keptAny < evictionCases {
		t.Fatalf("the cases evict %d and keep %d days", evictedAny, keptAny)
	}
}
