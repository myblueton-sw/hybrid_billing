package vmhistory

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"slices"
	"testing"
	"time"
)

const quantitySeeds = 200

func TestEveryQuantityLineSplitsItsAmountIntoStepsAndARemainderExactly(t *testing.T) {
	rnd := rand.New(rand.NewSource(20261203))
	divisors := []*big.Int{big.NewInt(3600), gibHour, gibHour}
	for range 2000 {
		digits := 1 + rnd.Intn(28)
		text := fmt.Sprint(1 + rnd.Intn(9))
		for range digits - 1 {
			text += fmt.Sprint(rnd.Intn(10))
		}
		if rnd.Intn(10) == 0 {
			text = "0"
		}
		stated := QuantityStatement{Quantum: QuantityQuantum, CPUSeconds: text, MemoryByteSeconds: text, DiskByteSeconds: text}
		lines, err := QuantityLines("q", stated)
		if err != nil {
			t.Fatal(err)
		}
		for index, line := range lines {
			steps, exact := new(big.Rat).SetString(line.Quantity)
			left, formed := new(big.Int).SetString(line.Remainder, 10)
			if !exact || !formed || !steps.Mul(steps, big.NewRat(1000000, 1)).IsInt() {
				t.Fatalf("%s: %+v", text, line)
			}
			whole := new(big.Int).Mul(steps.Num(), divisors[index])
			if whole.Add(whole, left).Cmp(new(big.Int).Mul(amount(text), quantitySteps)) != 0 || left.Sign() < 0 || left.Cmp(divisors[index]) >= 0 {
				t.Fatalf("%s: steps × divisor + remainder is not the amount, or the remainder is not below one step: %+v", text, line)
			}
		}
	}
}

type quantityModelClaim struct {
	aggregate, key string
	seconds        int64
}

type quantityWorld struct {
	*scene
	rnd      *rand.Rand
	vms      []string
	keyOrg   map[string]string
	mapID    map[string]string
	claims   map[string][]quantityModelClaim
	sealed   map[string]QuantityStatement
	spans    map[string][]string
	next     int
	refusals int
}

const quantityDays = 4

func newQuantityWorld(t *testing.T, seed int64) *quantityWorld {
	w := &quantityWorld{scene: newScene(t), rnd: rand.New(rand.NewSource(seed)), keyOrg: map[string]string{"k-a": "org-1", "k-b": "org-2"}, mapID: map[string]string{},
		claims: map[string][]quantityModelClaim{}, sealed: map[string]QuantityStatement{}, spans: map[string][]string{}}
	keys := []string{"k-a", "k-b"}
	for index := range 3 {
		vm := fmt.Sprintf("vm-%d", index)
		w.vms = append(w.vms, vm)
		w.asset(machine(vm))
		split := 1 + w.rnd.Intn(24*quantityDays-1)
		w.putSpan(vm, -240, split, keys[w.rnd.Intn(2)])
		w.putSpan(vm, split, 480, keys[w.rnd.Intn(2)])
	}
	for _, key := range keys {
		w.mapID[key] = "map-" + key
		w.mapKey(w.mapID[key], key, w.keyOrg[key], october.Add(-10*day), time.Time{})
	}
	w.seal(quantityDays, w.vms...)
	return w
}

func (w *quantityWorld) putSpan(vm string, from, to int, key string) {
	w.next++
	id := fmt.Sprintf("%s-s%d", vm, w.next)
	w.span(sized(id, vm, from, to, fmt.Sprint(1+w.rnd.Intn(8)), fmt.Sprintf("%d GiB", 1+w.rnd.Intn(8)), fmt.Sprintf("%d GiB", 1+w.rnd.Intn(50)), key))
	w.spans[vm] = append(w.spans[vm], id)
}

func (w *quantityWorld) remap() {
	key := []string{"k-a", "k-b"}[w.rnd.Intn(2)]
	other := map[string]string{"org-1": "org-2", "org-2": "org-1"}[w.keyOrg[key]]
	w.next++
	w.approved(Proposal{ID: fmt.Sprintf("void-%d", w.next), Kind: VoidOrgMapProposal, Target: w.mapID[key], Reason: WrongReport})
	w.mapID[key], w.keyOrg[key] = fmt.Sprintf("map-%s-%d", key, w.next), other
	w.mapKey(w.mapID[key], key, other, october.Add(-10*day), time.Time{})
}

func (w *quantityWorld) revise() {
	vm := w.vms[w.rnd.Intn(len(w.vms))]
	sources, unlock := w.r.enter("ws1")
	held := slices.Clone(sources["vc-1"].assets[vm].live)
	unlock()
	victim := held[w.rnd.Intn(len(held))]
	if _, err := w.r.VoidSpan("ws1", "vc-1", victim.spec.ID, WithdrawnAtSource); err != nil {
		w.t.Fatal(err)
	}
	from, to := int(victim.spec.From.Sub(october)/time.Hour), int(victim.spec.To.Sub(october)/time.Hour)
	w.putSpan(vm, from, to, []string{"k-a", "k-b"}[w.rnd.Intn(2)])
	for n, view := range w.days(vm, dayText(0), dayText(quantityDays-1)) {
		if view.Standing != SupersededPending {
			continue
		}
		w.next++
		id := fmt.Sprintf("%s-r%d", vm, w.next)
		if _, err := w.r.ProposeAggregate("ws1", "vc-1", id, vm, dayText(n), "alice"); err != nil {
			w.t.Fatal(err)
		}
		if _, err := w.r.ApproveProposal("ws1", "vc-1", id, "bob", everyone); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *quantityWorld) modelDays(stated QuantityStatement) map[string][]quantityModelClaim {
	out := map[string][]quantityModelClaim{}
	for _, each := range stated.Citations {
		first, last := int(each.From.Sub(october)/day), int(each.To.Sub(october)/day)-1
		cpu := new(big.Int)
		for n, view := range w.days(each.VM, dayText(first), dayText(last)) {
			var entry *Entry
			for index, held := range view.Result.Configuration.Entries {
				if held.Organization == each.Key {
					entry = &view.Result.Configuration.Entries[index]
				}
			}
			if view.Aggregate == "" || view.Standing != "" || entry == nil {
				w.t.Fatalf("a cited day is not an approved current day: %+v", view)
			}
			cpu.Add(cpu, amount(entry.CPU.Integral))
			day := fmt.Sprintf("%s/%d", each.VM, first+n)
			out[day] = append(out[day], quantityModelClaim{aggregate: view.Aggregate, key: each.Key, seconds: entry.Seconds})
		}
		if cpu.String() != each.CPUSeconds {
			w.t.Fatalf("a citation is not the sum of its frozen entries: %s %s", cpu, each.CPUSeconds)
		}
	}
	return out
}

func (w *quantityWorld) conflicts(days map[string][]quantityModelClaim) bool {
	for day, wanted := range days {
		for _, want := range wanted {
			for _, held := range w.claims[day] {
				if held.aggregate != want.aggregate || held.key == want.key {
					return true
				}
			}
		}
	}
	return false
}

func (w *quantityWorld) attemptSeal() {
	organization := []string{"org-1", "org-2"}[w.rnd.Intn(2)]
	first := w.rnd.Intn(quantityDays)
	last := first + 1 + w.rnd.Intn(quantityDays-first)
	drafted := w.qdraft(organization, october.Add(time.Duration(first)*day), october.Add(time.Duration(last)*day))
	days := w.modelDays(drafted)
	w.next++
	id := fmt.Sprintf("q-%d", w.next)
	_, err := w.r.SealQuantityStatement("ws1", "vc-1", id, drafted, "carol")
	switch {
	case errors.Is(err, ErrQuantityClaimed) && w.conflicts(days):
		w.refusals++
	case err != nil:
		w.t.Fatalf("seal %s: %v (model conflict %v)", id, err, w.conflicts(days))
	case w.conflicts(days):
		w.t.Fatalf("seal %s cites a second the model already holds", id)
	default:
		for day, held := range days {
			w.claims[day] = append(w.claims[day], held...)
		}
		w.sealed[id] = drafted
	}
}

func (w *quantityWorld) check() {
	for day, held := range w.claims {
		seconds, keys := int64(0), map[string]bool{}
		for _, each := range held {
			if each.aggregate != held[0].aggregate || keys[each.key] {
				w.t.Fatalf("%s is billed twice: %+v", day, held)
			}
			keys[each.key] = true
			seconds += each.seconds
		}
		if seconds > 86400 {
			w.t.Fatalf("%s bills %d seconds", day, seconds)
		}
	}
	views, err := w.r.QuantityStatements("ws1", "vc-1")
	if err != nil || len(views) != len(w.sealed) {
		w.t.Fatalf("%d statements, %d sealed: %v", len(views), len(w.sealed), err)
	}
	for _, view := range views {
		if quantityEncoded(view.Statement) != quantityEncoded(w.sealed[view.ID]) {
			w.t.Fatalf("a sealed statement changed: %s", view.ID)
		}
	}
}

func TestNoVMSecondIsBilledTwiceAcrossRemappingsRevisionsAndOrganisations(t *testing.T) {
	refused, sealed := 0, 0
	for seed := range int64(quantitySeeds) {
		w := newQuantityWorld(t, seed)
		for range 14 {
			switch w.rnd.Intn(5) {
			case 0:
				w.remap()
			case 1:
				w.revise()
			default:
				w.attemptSeal()
			}
		}
		w.check()
		w.replayed(w.journal, w.settings, w.ports())
		refused, sealed = refused+w.refusals, sealed+len(w.sealed)
	}
	if refused == 0 || sealed == 0 {
		t.Fatalf("the property never exercised a refusal (%d) or a seal (%d)", refused, sealed)
	}
	t.Logf("%d seals, %d claimed refusals over %d seeds", sealed, refused, quantitySeeds)
}

func TestStatementsOverAdjoiningPeriodsSumToTheStatementOverTheirUnion(t *testing.T) {
	const days = 6
	split, excluded := 0, 0
	for seed := range int64(quantitySeeds) {
		rnd := rand.New(rand.NewSource(seed))
		s := newScene(t)
		count := 1 + rnd.Intn(3)
		for index := range count {
			vm := fmt.Sprintf("vm-%d", index)
			s.asset(machine(vm))
		}
		s.through(october.Add(days * day))
		for index := range count {
			vm := fmt.Sprintf("vm-%d", index)
			split := 1 + rnd.Intn(24*days-1)
			s.span(sized(vm+"-a", vm, -240, split, fmt.Sprint(1+rnd.Intn(8)), fmt.Sprintf("%d MiB", 1+rnd.Intn(9000)), fmt.Sprintf("%d GiB", 1+rnd.Intn(90)), "k-a"))
			s.span(sized(vm+"-b", vm, split, 480, fmt.Sprint(1+rnd.Intn(8)), fmt.Sprintf("%d MiB", 1+rnd.Intn(9000)), "", []string{"k-a", "k-b"}[rnd.Intn(2)]))
			for n := range days {
				if rnd.Intn(4) > 0 {
					s.aggregate(fmt.Sprintf("%s-d%d", vm, n), vm, dayText(n))
				}
			}
		}
		s.mapKey("map-a", "k-a", "org-1", october.Add(-10*day), time.Time{})
		s.mapKey("map-b", "k-b", "org-1", october.Add(-10*day), time.Time{})
		cut := 1 + rnd.Intn(days-1)
		head := s.qdraft("org-1", october, october.Add(time.Duration(cut)*day))
		tail := s.qdraft("org-1", october.Add(time.Duration(cut)*day), october.Add(days*day))
		whole := s.qdraft("org-1", october, october.Add(days*day))
		for index, pick := range []func(QuantityStatement) string{
			func(st QuantityStatement) string { return st.CPUSeconds },
			func(st QuantityStatement) string { return st.MemoryByteSeconds },
			func(st QuantityStatement) string { return st.DiskByteSeconds },
		} {
			if new(big.Int).Add(amount(pick(head)), amount(pick(tail))).Cmp(amount(pick(whole))) != 0 {
				t.Fatalf("seed %d dimension %d: %s + %s != %s", seed, index, pick(head), pick(tail), pick(whole))
			}
		}
		if len(head.Citations)+len(tail.Citations) < len(whole.Citations) {
			t.Fatalf("seed %d: runs", seed)
		}
		if whole.CPUSeconds != "0" && len(whole.Excluded) > 0 {
			split++
		}
		excluded += len(whole.Excluded)
	}
	if split < quantitySeeds/4 || excluded == 0 {
		t.Fatalf("too few seeds cite and exclude days: %d %d", split, excluded)
	}
}
