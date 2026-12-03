package vmhistory

import (
	"fmt"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

const attributionCases = 60

type stay struct {
	host     string
	from, to time.Time
}

type vmCase struct {
	id, key string
	cpus    [2]string
	resize  time.Time
	stays   []stay
}

type attributionCase struct {
	cpus   [2]string
	energy [2][]string
	vms    []vmCase
	split  time.Time
	skip   string
	day    int
}

var caseHosts = []string{"host", "host-b"}

func attributionCaseOf(rnd *rand.Rand) attributionCase {
	c := attributionCase{day: -1, split: october.Add(time.Duration(rnd.Intn(192)) * 900 * time.Second)}
	for index := range caseHosts {
		c.cpus[index] = fmt.Sprint(1 + rnd.Intn(16))
		for range 2 * 288 {
			value := "0"
			if rnd.Intn(8) > 0 {
				value = fmt.Sprintf("%d.%06d", rnd.Intn(5000), rnd.Intn(1000000))
			}
			c.energy[index] = append(c.energy[index], value)
		}
	}
	keys := []string{"", "cust-a", "cust-b", "cust-c"}
	for n := range rnd.Intn(7) {
		vm := vmCase{id: fmt.Sprintf("vm-%d", n), key: keys[rnd.Intn(len(keys))], cpus: [2]string{fmt.Sprint(1 + rnd.Intn(8)), fmt.Sprint(1 + rnd.Intn(8))}, resize: october.Add(time.Duration(1+rnd.Intn(2*daySeconds-1)) * time.Second)}
		cuts := []time.Time{at(-240)}
		for range rnd.Intn(4) {
			cuts = append(cuts, october.Add(time.Duration(1+rnd.Intn(2*daySeconds-1))*time.Second))
		}
		cuts = append(cuts, at(24*20))
		sortTimes(cuts)
		for index := 0; index+1 < len(cuts); index++ {
			if !cuts[index+1].After(cuts[index]) {
				continue
			}
			if target := []string{"host", "host-b", ""}[rnd.Intn(3)]; target != "" {
				vm.stays = append(vm.stays, stay{host: target, from: cuts[index], to: cuts[index+1]})
			}
		}
		c.vms = append(c.vms, vm)
	}
	if rnd.Intn(3) == 0 {
		assets := append([]string{}, caseHosts...)
		for _, vm := range c.vms {
			assets = append(assets, vm.id)
		}
		c.skip, c.day = assets[rnd.Intn(len(assets))], rnd.Intn(2)
	}
	return c
}

func sortTimes(list []time.Time) {
	for a := 1; a < len(list); a++ {
		for b := a; b > 0 && list[b].Before(list[b-1]); b-- {
			list[b], list[b-1] = list[b-1], list[b]
		}
	}
}

func (c attributionCase) usable(asset string, n int) bool { return c.skip != asset || c.day != n }

func (c attributionCase) blocked(hostID string, n int) bool {
	if !c.usable(hostID, n) {
		return true
	}
	from, to := october.Add(time.Duration(n)*day), october.Add(time.Duration(n+1)*day)
	for _, vm := range c.vms {
		for _, held := range vm.stays {
			if held.host == hostID && held.from.Before(to) && from.Before(held.to) && !c.usable(vm.id, n) {
				return true
			}
		}
	}
	return false
}

func (c attributionCase) build(t *testing.T, order *rand.Rand) *scene {
	s := newScene(t)
	for index, id := range caseHosts {
		values := c.energy[index]
		s.energyHost(id, c.cpus[index], 2, func(k int) string { return values[k] })
	}
	vms := append([]vmCase(nil), c.vms...)
	order.Shuffle(len(vms), func(a, b int) { vms[a], vms[b] = vms[b], vms[a] })
	var stays []func()
	for _, vm := range vms {
		s.asset(machine(vm.id))
		first := sized(vm.id+"-s1", vm.id, -240, 0, vm.cpus[0], "4 GiB", "10 GiB", vm.key)
		first.To = vm.resize
		second := sized(vm.id+"-s2", vm.id, 0, 24*20, vm.cpus[1], "4 GiB", "10 GiB", vm.key)
		second.From = vm.resize
		s.span(second)
		s.span(first)
		for index, held := range vm.stays {
			id, vmID, placed := fmt.Sprintf("%s-p%d", vm.id, index), vm.id, held
			stays = append(stays, func() { s.place(id, vmID, placed.host, placed.from, placed.to) })
		}
	}
	order.Shuffle(len(stays), func(a, b int) { stays[a], stays[b] = stays[b], stays[a] })
	for _, place := range stays {
		place()
	}
	maps := []func(){
		func() { s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{}) },
		func() { s.mapKey("map-b1", "cust-b", "org-2", october.Add(-10*day), c.split) },
		func() { s.mapKey("map-b2", "cust-b", "org-3", c.split, time.Time{}) },
		func() { s.mapKey("map-c", "cust-c", "org-3", october.Add(-10*day), time.Time{}) },
	}
	order.Shuffle(len(maps), func(a, b int) { maps[a], maps[b] = maps[b], maps[a] })
	for _, add := range maps {
		add()
	}
	s.through(october.Add(2 * day))
	assets := append([]string{}, caseHosts...)
	for _, vm := range vms {
		assets = append(assets, vm.id)
	}
	for n := range 2 {
		for _, id := range assets {
			if c.usable(id, n) {
				s.aggregate(fmt.Sprintf("%s-d%d", id, n), id, dayText(n))
			}
		}
	}
	return s
}

func (s *scene) grains(hostID string, from, to time.Time) apportioned {
	profile, number := s.r.activeProfile()
	sources, unlock := s.r.enter("ws1")
	defer unlock()
	home := sources["vc-1"]
	return s.r.apportion("ws1", "vc-1", home, home.assets[hostID], from, to, profile, number, func(*asset) bool { return true })
}

func bearerSums(records ...Attribution) map[string]string {
	sums := map[string]*big.Int{}
	add := func(key, text string) {
		if sums[key] == nil {
			sums[key] = new(big.Int)
		}
		sums[key].Add(sums[key], amount(text))
	}
	for _, record := range records {
		add("energy", record.Energy)
		add("idle", record.Idle)
		add("unattributed", record.Unattributed)
		for _, share := range record.Shares {
			add(share.Organization, share.Microjoules)
		}
	}
	out := map[string]string{}
	for key, sum := range sums {
		if sum.Sign() != 0 || key == "energy" || key == "idle" || key == "unattributed" {
			out[key] = sum.String()
		}
	}
	return out
}

func grainSums(split apportioned) map[string]string {
	made := Attribution{Energy: "0", Idle: "0", Unattributed: "0"}
	energy, idle, unattributed := new(big.Int), new(big.Int), new(big.Int)
	shares := map[string]*big.Int{}
	for _, part := range split.grains {
		energy.Add(energy, part.energy)
		idle.Add(idle, part.idle)
		for _, each := range part.portions {
			if each.bearer == "" {
				unattributed.Add(unattributed, each.share)
				continue
			}
			if shares[each.bearer] == nil {
				shares[each.bearer] = new(big.Int)
			}
			shares[each.bearer].Add(shares[each.bearer], each.share)
		}
	}
	made.Energy, made.Idle, made.Unattributed = energy.String(), idle.String(), unattributed.String()
	for key, sum := range shares {
		made.Shares = append(made.Shares, Share{Organization: key, Microjoules: sum.String()})
	}
	return bearerSums(made)
}

func checkGrains(t *testing.T, label string, split apportioned) {
	t.Helper()
	if len(split.blockers) != 0 {
		t.Fatalf("%s: %v", label, split.blocked())
	}
	for _, part := range split.grains {
		total, sum := new(big.Int), new(big.Int).Set(part.idle)
		for _, each := range part.portions {
			total.Add(total, each.weight)
			sum.Add(sum, each.share)
		}
		divisor := new(big.Int).Set(part.capacity)
		if total.Cmp(divisor) > 0 {
			divisor.Set(total)
		}
		if sum.Cmp(part.energy) != 0 || part.idle.Sign() < 0 {
			t.Fatalf("%s %s: shares and idle do not sum to the granule energy", label, part.from)
		}
		for _, each := range part.portions {
			exact := new(big.Int).Mul(part.energy, each.weight)
			low := new(big.Int).Mul(each.share, divisor)
			high := new(big.Int).Add(low, divisor)
			if divisor.Sign() > 0 && (low.Cmp(exact) > 0 || high.Cmp(exact) <= 0) {
				t.Fatalf("%s %s: %s's share %s is not the floor of its exact value", label, part.from, each.vm, each.share)
			}
		}
		if total.Sign() > 0 && total.Cmp(part.capacity) >= 0 && part.idle.Cmp(big.NewInt(int64(len(part.portions)))) >= 0 {
			t.Fatalf("%s %s: an overcommitted granule keeps more idle than its remainders", label, part.from)
		}
		exactIdle := new(big.Int).Mul(part.energy, new(big.Int).Sub(divisor, total))
		excess := new(big.Int).Sub(new(big.Int).Mul(part.idle, divisor), exactIdle)
		if divisor.Sign() == 0 && part.idle.Cmp(part.energy) != 0 || divisor.Sign() > 0 && (excess.Sign() < 0 || excess.Sign() > 0 && excess.Cmp(new(big.Int).Mul(divisor, big.NewInt(int64(len(part.portions))))) >= 0) {
			t.Fatalf("%s %s: idle exceeds its exact value by the number of portions or more", label, part.from)
		}
	}
}

func TestAttributionProperties(t *testing.T) {
	rnd := rand.New(rand.NewSource(9))
	counts := map[string]int{}
	for index := range attributionCases {
		c := attributionCaseOf(rnd)
		seed := rnd.Int63()
		s := c.build(t, rand.New(rand.NewSource(seed)))
		label := fmt.Sprintf("case %d", index)
		recorded := map[string]Attribution{}
		for _, hostID := range caseHosts {
			split := s.grains(hostID, october, october.Add(2*day))
			checkGrains(t, label+" "+hostID, split)
			for n := range 2 {
				days := s.attributionDays(hostID, n, n)
				before := s.journal.count()
				view, err := s.r.RecordAttribution("ws1", "vc-1", fmt.Sprintf("att-%s-%d", hostID, n), hostID, dayText(n), "carol")
				if c.blocked(hostID, n) {
					counts["blocked"]++
					if days[0].Record != nil || len(days[0].Blockers) == 0 || err != ErrAttributionBlocked || s.journal.count() != before {
						t.Fatalf("%s: a day that is not usable attributed: %+v %v", label, days[0], err)
					}
					continue
				}
				counts["recorded"]++
				if len(days[0].Blockers) != 0 || err != nil {
					t.Fatalf("%s %s day %d: %+v %v", label, hostID, n, days[0], err)
				}
				conserved(t, view.Attribution)
				if view.Attribution.Energy != frozenMicro(t, s, hostID, n) {
					t.Fatalf("%s: the record's whole is not the frozen host day", label)
				}
				recorded[fmt.Sprintf("%s-%d", hostID, n)] = view.Attribution
			}
			first, firstOK := recorded[hostID+"-0"]
			second, secondOK := recorded[hostID+"-1"]
			if firstOK && secondOK {
				counts["additive"]++
				if got, want := fmt.Sprint(bearerSums(first, second)), fmt.Sprint(grainSums(split)); got != want {
					t.Fatalf("%s %s: day records %s, the two-day period %s", label, hostID, got, want)
				}
			}
		}
		again := c.build(t, rand.New(rand.NewSource(seed+1)))
		for key, held := range recorded {
			var hostID string
			var n int
			fmt.Sscanf(key[len(key)-1:], "%d", &n)
			hostID = key[:len(key)-2]
			view, err := again.r.RecordAttribution("ws1", "vc-1", "att-"+key, hostID, dayText(n), "carol")
			if err != nil || contentOf(view.Attribution) != contentOf(held) {
				t.Fatalf("%s %s: the record depends on input order: %v\n%s\n%s", label, key, err, sharesText(view.Attribution), sharesText(held))
			}
		}
		s.replayed(s.journal, s.settings, s.ports())
		if held, found := recorded["host-0"]; found {
			if _, err := s.r.VoidReading("ws1", "vc-1", "host-e", granuleAt(5), 1, WithdrawnAtSource); err != nil {
				t.Fatal(err)
			}
			days := s.attributionDays("host", 0, 0)
			if days[0].Record != nil || days[0].Standing != SupersededPending || days[0].Frozen == nil || contentOf(days[0].Frozen.Attribution) != contentOf(held) {
				t.Fatalf("%s: a record over a day that is no longer usable is still offered: %+v", label, days[0])
			}
			counts["withheld"]++
		}
	}
	if counts["blocked"] < 3 || counts["recorded"] < 40 || counts["additive"] < 20 || counts["withheld"] < 10 {
		t.Fatalf("the generator exercises too little: %v", counts)
	}
	t.Logf("%v", counts)
}
