package costpool

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"strings"
	"testing"
)

func measuredOf(quantities ...string) MeasuredBasis {
	made := MeasuredBasis{ID: "energy-1", Provenance: []Provenance{{Record: "attr-2", Revision: 1}, {Record: "attr-1", Revision: 3}}}
	sum := new(big.Int)
	known := true
	for index, quantity := range quantities {
		target := MeasuredTarget{ID: fmt.Sprintf("org-%c", 'a'+index), Bearer: Organization, Quantity: quantity}
		switch index {
		case len(quantities) - 1:
			target = MeasuredTarget{ID: IdleTarget, Bearer: MSP, Quantity: quantity, Idle: true}
		case len(quantities) - 2:
			if len(quantities) > 2 {
				target = MeasuredTarget{ID: UnattributedTarget, Bearer: Unattributed, Quantity: quantity}
			}
		}
		made.Targets = append(made.Targets, target)
		value, ok := new(big.Int).SetString(quantity, 10)
		if !ok {
			known = false
			continue
		}
		sum.Add(sum, value)
	}
	if known {
		made.Capacity = sum.String()
	}
	return made
}

func TestAMeasuredBasisAllocates(t *testing.T) {
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	h.put(1, cost("fee", Facility, "1200000"))
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 1, measuredOf("600", "200", "150", "50"), "operator-1"); err != nil {
		t.Fatal(err)
	}
	h.record(1)
	if got := h.shares(1); got != ":idle=60000(msp/50/idle) :unattributed=180000(unattributed/150) org-a=720000(organization/600) org-b=240000(organization/200)" {
		t.Fatal(got)
	}
	view := h.view(1)
	if got := flat(view.Figures); !strings.Contains(got, "idle=60000 rounding=0 residual=:idle/60000 bearer/msp=60000 bearer/organization=960000 bearer/unattributed=180000") {
		t.Fatal(got)
	}
	if view.Basis.Measure != MeasuredEnergy || view.Basis.Capacity != "1000" || view.Held != "" || view.WithoutWeight != 0 || fmt.Sprint(view.Provenance) != "[{attr-1 3} {attr-2 1}]" {
		t.Fatalf("%+v %+v", view, view.Basis)
	}
	view.Provenance[0].Record = "changed"
	if h.view(1).Provenance[0].Record != "attr-1" {
		t.Fatal("a view shares its provenance")
	}
	odd := newHarness(t, nil)
	odd.open(header(1, 10, 0))
	odd.put(1, cost("fee", Facility, "1000"))
	if _, err := odd.r.SetMeasuredBasis("ws1", "dc-1", 1, measuredOf("1", "1", "1"), "operator-1"); err != nil {
		t.Fatal(err)
	}
	odd.record(1)
	if got := odd.shares(1); got != ":idle=334(msp/1/idle) :unattributed=333(unattributed/1) org-a=333(organization/1)" {
		t.Fatal(got)
	}
	if got := flat(odd.view(1).Figures); !strings.Contains(got, "idle=334 rounding=1 residual=:idle/334 ") {
		t.Fatalf("idle and rounding are one msp residual: %s", got)
	}
}

func TestTheRemainderGoesToMSP(t *testing.T) {
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	h.put(1, cost("fee", Facility, "100"))
	before := h.r.dump()
	orgs := Basis{ID: "b", Measure: FixedAgreement, Capacity: "2", Targets: []Target{{ID: "a", Bearer: Organization, Weight: "1"}, {ID: "b", Bearer: Organization, Weight: "1"}}}
	err := second(h.r.SetBasis("ws1", "dc-1", 1, orgs, "operator-1"))
	wantErr(t, err, ErrMSPMissing, "a basis without an msp target")
	if !strings.HasSuffix(err.Error(), "msp_target_missing") {
		t.Fatal(err)
	}
	orgs.Targets[1].Bearer = Unattributed
	wantErr(t, second(h.r.SetBasis("ws1", "dc-1", 1, orgs, "operator-1")), ErrMSPMissing, "an unattributed target is not msp")
	h.unchanged(before, "no msp target")
	h.basis(1, Basis{ID: "b", Measure: FixedAgreement, Capacity: "3", Targets: []Target{{ID: "org-1", Bearer: Organization, Weight: "1"}, {ID: "org-2", Bearer: Organization, Weight: "1"}, {ID: "z-msp", Bearer: MSP, Weight: "1"}}})
	h.record(1)
	if got := h.shares(1); got != "org-1=33(organization/1) org-2=33(organization/1) z-msp=34(msp/1)" {
		t.Fatal(got)
	}
	two := newHarness(t, nil)
	two.open(header(1, 10, 0))
	two.put(1, cost("fee", Facility, "100"))
	two.basis(1, Basis{ID: "b", Measure: FixedAgreement, Capacity: "3", Targets: []Target{{ID: "m2", Bearer: MSP, Weight: "1"}, {ID: "m1", Bearer: MSP, Weight: "1", Idle: true}, {ID: "o", Bearer: Organization, Weight: "1"}}})
	two.record(1)
	if got := two.shares(1); got != "m1=34(msp/1/idle) m2=33(msp/1) o=33(organization/1)" {
		t.Fatalf("the msp target with the least identifier takes the remainder: %s", got)
	}
	if got := flat(two.view(1).Figures); !strings.Contains(got, "rounding=1 residual=m1/34 ") {
		t.Fatal(got)
	}
	plain := newHarness(t, nil)
	plain.open(header(1, 10, 0))
	plain.put(1, cost("fee", Facility, "100"))
	plain.basis(1, Basis{ID: "b", Measure: FixedAgreement, Capacity: "3", Targets: []Target{{ID: "m", Bearer: MSP, Weight: "1"}, {ID: "o", Bearer: Organization, Weight: "1"}, {ID: "s", Bearer: MSP, Weight: "1", Idle: true}}})
	plain.record(1)
	if got := flat(plain.view(1).Figures); !strings.Contains(got, "idle=33 rounding=1 residual=m/34 ") {
		t.Fatalf("a residual that is not idle adds the rounding to the idle share: %s", got)
	}
}

func TestMeasuredBasisForms(t *testing.T) {
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	good := measuredOf("600", "200", "150", "50")
	malformed := map[string]func(*MeasuredBasis){
		"identifier":                      func(m *MeasuredBasis) { m.ID = "" },
		"a capacity that differs":         func(m *MeasuredBasis) { m.Capacity = "999" },
		"no capacity when all are known":  func(m *MeasuredBasis) { m.Capacity = "" },
		"a capacity with a fraction":      func(m *MeasuredBasis) { m.Capacity = "1000.0" },
		"a capacity with a leading zero":  func(m *MeasuredBasis) { m.Capacity = "01000" },
		"a negative capacity":             func(m *MeasuredBasis) { m.Capacity = "-1000" },
		"a quantity with a fraction":      func(m *MeasuredBasis) { m.Targets[0].Quantity, m.Capacity = "599.5", "999.5" },
		"a negative quantity":             func(m *MeasuredBasis) { m.Targets[0].Quantity = "-600" },
		"a quantity with a leading zero":  func(m *MeasuredBasis) { m.Targets[0].Quantity = "0600" },
		"a quantity with an exponent":     func(m *MeasuredBasis) { m.Targets[0].Quantity = "6e2" },
		"an idle target borne by another": func(m *MeasuredBasis) { m.Targets[3].Bearer = Organization },
		"an idle target not marked idle":  func(m *MeasuredBasis) { m.Targets[3].Idle = false },
		"an unattributed target as msp":   func(m *MeasuredBasis) { m.Targets[2].Bearer = MSP },
		"an organisation borne by msp":    func(m *MeasuredBasis) { m.Targets[0].Bearer = MSP },
		"an organisation marked idle":     func(m *MeasuredBasis) { m.Targets[0].Idle = true },
		"an unattributed target as idle":  func(m *MeasuredBasis) { m.Targets[2].Idle = true },
		"a target twice":                  func(m *MeasuredBasis) { m.Targets[1].ID = m.Targets[0].ID },
		"a malformed target":              func(m *MeasuredBasis) { m.Targets[0].ID = "org a" },
		"a malformed record":              func(m *MeasuredBasis) { m.Provenance[0].Record = "attr 2" },
		"a revision of zero":              func(m *MeasuredBasis) { m.Provenance[0].Revision = 0 },
		"a record twice":                  func(m *MeasuredBasis) { m.Provenance[1].Record = m.Provenance[0].Record },
		"a quantity of 007":               func(m *MeasuredBasis) { m.Targets[0].Quantity, m.Capacity = "007", "407" },
		"a capacity of 007":               func(m *MeasuredBasis) { m.Targets[0].Quantity, m.Capacity = "0", "007" },
		"weights all zero": func(m *MeasuredBasis) {
			m.Capacity, m.Targets[0].Quantity, m.Targets[1].Quantity, m.Targets[2].Quantity, m.Targets[3].Quantity = "0", "0", "0", "0", "0"
		},
		"a malformed capacity while held": func(m *MeasuredBasis) { m.Targets[0].Quantity, m.Capacity = "", "1e3" },
		"a malformed target while held":   func(m *MeasuredBasis) { m.Targets[0].Quantity, m.Targets[1].Bearer = "", MSP },
	}
	for name, apply := range malformed {
		spec := good
		spec.Targets = append([]MeasuredTarget(nil), good.Targets...)
		spec.Provenance = append([]Provenance(nil), good.Provenance...)
		apply(&spec)
		before := h.r.dump()
		wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 1, spec, "operator-1")), ErrInvalid, name)
		wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 9, spec, "operator-1")), ErrInvalid, name+" before the version is looked up")
		h.unchanged(before, name)
	}
	noIdle := measuredOf("600", "200", "150", "50")
	noIdle.Targets, noIdle.Capacity = noIdle.Targets[:3], "950"
	wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 1, noIdle, "operator-1")), ErrMSPMissing, "a measured basis without an idle target")
	wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 9, good, "operator-1")), ErrNotFound, "a version that does not exist")
	wantErr(t, second(h.r.SetMeasuredBasis("ws2", "dc-1", 1, good, "operator-1")), ErrNotFound, "another workspace")
	wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 1, good, "")), ErrInvalid, "no actor")
	wantErr(t, second(h.r.SetBasis("ws1", "dc-1", 1, Basis{ID: "b", Measure: MeasuredEnergy, Capacity: "1", Targets: []Target{{ID: IdleTarget, Bearer: MSP, Weight: "1", Idle: true}}}, "operator-1")), ErrInvalid, "weights typed for a measured basis")
	many := measuredOf("1", "1", "1", "1", "1", "1", "1")
	wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 1, many, "operator-1")), ErrLimit, "a seventh target")
	sources := good
	sources.Provenance = []Provenance{{"a", 1}, {"b", 1}, {"c", 1}, {"d", 1}, {"e", 1}}
	wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 1, sources, "operator-1")), ErrLimit, "a fifth record")
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 1, good, "operator-1"); err != nil {
		t.Fatal(err)
	}
	before := h.r.dump()
	reordered := good
	reordered.Targets = []MeasuredTarget{good.Targets[3], good.Targets[1], good.Targets[0], good.Targets[2]}
	reordered.Provenance = []Provenance{good.Provenance[1], good.Provenance[0]}
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 1, reordered, "operator-2"); err != nil {
		t.Fatalf("the order of targets and records is not part of a repeat: %v", err)
	}
	h.unchanged(before, "a repeat")
	for name, apply := range map[string]func(*MeasuredBasis){
		"another record": func(m *MeasuredBasis) {
			m.Provenance = []Provenance{{Record: "attr-9", Revision: 1}, good.Provenance[1]}
		},
		"another revision": func(m *MeasuredBasis) {
			m.Provenance = []Provenance{{Record: "attr-2", Revision: 2}, good.Provenance[1]}
		},
		"no provenance": func(m *MeasuredBasis) { m.Provenance = nil },
		"another quantity": func(m *MeasuredBasis) {
			m.Targets = append([]MeasuredTarget(nil), good.Targets...)
			m.Targets[0].Quantity, m.Capacity = "601", "1001"
		},
		"a held basis": func(m *MeasuredBasis) {
			m.Targets = append([]MeasuredTarget(nil), good.Targets...)
			m.Targets[0].Quantity = ""
		},
	} {
		spec := good
		apply(&spec)
		wantErr(t, second(h.r.SetMeasuredBasis("ws1", "dc-1", 1, spec, "operator-1")), ErrConflict, name)
	}
	wantErr(t, second(h.r.SetBasis("ws1", "dc-1", 1, shares("1", "1"), "operator-1")), ErrConflict, "a stated basis over a measured one")
	h.unchanged(before, "provenance is in the digest")
}

func TestAHeldBasis(t *testing.T) {
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	h.put(1, cost("fee", Facility, "1200000"))
	held := measuredOf("600", "", "150", "")
	held.Capacity = "1000"
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 1, held, "operator-1"); err != nil {
		t.Fatal(err)
	}
	view := h.view(1)
	if view.Held != WeightNotKnown || view.WithoutWeight != 2 || view.Targets != 4 || !view.Blockers.BasisSet {
		t.Fatalf("%+v", view)
	}
	before := h.r.dump()
	err := second(h.r.RecordApproval("ws1", "dc-1", 1, approved))
	wantErr(t, err, ErrWeightNotKnown, "a held basis")
	if !strings.HasSuffix(err.Error(), "weight_not_known") {
		t.Fatal(err)
	}
	h.unchanged(before, "a held basis")
	wantErr(t, second(h.r.Shares("ws1", "dc-1", 1, "", 4)), ErrRejected, "shares of a held basis")
	page, err := h.r.Targets("ws1", "dc-1", 1, "", 4)
	if err != nil || len(page) != 4 || page[0].Weight != "" || page[2].Weight != "600" {
		t.Fatalf("%+v %v", page, err)
	}
	none := measuredOf("", "")
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 2, none, "operator-1"); err == nil {
		t.Fatal("a version that does not exist")
	}
	h.open(header(2, 11, 0))
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 2, none, "operator-1"); err != nil {
		t.Fatalf("every quantity unknown and no capacity: %v", err)
	}
	if view := h.view(2); view.WithoutWeight != 2 || view.Basis.Capacity != "" {
		t.Fatalf("%+v", view)
	}
	if err := h.r.Withdraw("ws1", "dc-1", 1, EnteredInError, "operator-1"); err != nil {
		t.Fatalf("a held basis is left by withdrawing: %v", err)
	}
	h.open(header(3, 10, 0))
	h.put(3, cost("fee", Facility, "1200000"))
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 3, measuredOf("600", "200", "150", "50"), "operator-1"); err != nil {
		t.Fatal(err)
	}
	h.record(3)
}

func TestRandomMeasuredBasesHoldOrFloor(t *testing.T) {
	reached := map[string]int{}
	rnd := rand.New(rand.NewSource(1993))
	for round := 0; round < 400; round++ {
		h := newHarness(t, func(l *Limits) { l.Targets, l.Page = 8, 8 })
		spec := header(1, 10, 0)
		spec.Quantum = []string{"1", "0.01", "0.1"}[rnd.Intn(3)]
		h.open(spec)
		total := fmt.Sprint(rnd.Intn(5000000))
		h.put(1, cost("fee", Facility, total))
		count := 2 + rnd.Intn(6)
		var quantities []string
		unknown := 0
		for index := 0; index < count; index++ {
			if rnd.Intn(12) == 0 {
				quantities = append(quantities, "")
				unknown++
				continue
			}
			quantities = append(quantities, fmt.Sprint([]int{0, 1, 7, 1000, 123456789}[rnd.Intn(5)]+rnd.Intn(3)))
		}
		made := measuredOf(quantities...)
		if made.Capacity == "0" {
			continue
		}
		if unknown > 0 {
			made.Capacity = []string{"", "1000"}[rnd.Intn(2)]
		}
		if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 1, made, "operator-1"); err != nil {
			t.Fatalf("%+v: %v", made, err)
		}
		_, err := h.r.RecordApproval("ws1", "dc-1", 1, approved)
		if unknown > 0 {
			wantErr(t, err, ErrWeightNotKnown, "a held basis")
			if _, err := h.r.Shares("ws1", "dc-1", 1, "", 4); err == nil || h.view(1).Figures != nil || h.view(1).WithoutWeight != unknown {
				t.Fatalf("a held basis yields shares: %v", err)
			}
			reached["held"]++
			continue
		}
		if err != nil {
			t.Fatalf("%+v: %v", made, err)
		}
		reached["recorded"]++
		capacity, _ := new(big.Rat).SetString(made.Capacity)
		quantum, _ := new(big.Rat).SetString(spec.Quantum)
		pool, _ := new(big.Rat).SetString(total)
		sum := new(big.Rat)
		page, err := h.r.Shares("ws1", "dc-1", 1, "", 8)
		if err != nil {
			t.Fatal(err)
		}
		for _, share := range page {
			amount, _ := new(big.Rat).SetString(share.Amount)
			weight, _ := new(big.Rat).SetString(share.Weight)
			exact := new(big.Rat).Quo(new(big.Rat).Mul(pool, weight), capacity)
			sum.Add(sum, amount)
			gap := new(big.Rat).Sub(exact, amount)
			if share.Bearer == MSP {
				if gap.Sign() > 0 {
					t.Fatalf("the idle target %s is below its exact share", share.Amount)
				}
				if gap.Sign() < 0 {
					reached["rounding"]++
				}
				continue
			}
			if gap.Sign() < 0 || gap.Cmp(quantum) >= 0 {
				t.Fatalf("%s=%s is not the floor of %s", share.Target, share.Amount, exact.FloatString(6))
			}
			if share.Bearer == Organization && gap.Sign() > 0 {
				reached["organisation floored"]++
			}
		}
		if sum.Cmp(pool) != 0 {
			t.Fatalf("the shares add to %s of %s", sum.FloatString(4), total)
		}
	}
	for key, least := range map[string]int{"held": 60, "recorded": 200, "rounding": 100, "organisation floored": 100} {
		if reached[key] < least {
			t.Errorf("%s reached %d times, want at least %d", key, reached[key], least)
		}
	}
}

func TestCanonicalQuantitiesAndTheirBound(t *testing.T) {
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	h.put(1, cost("fee", Facility, "100"))
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 1, measuredOf("0", "7", "0", "3"), "operator-1"); err != nil {
		t.Fatalf("a quantity of 0: %v", err)
	}
	h.record(1)
	if got := h.shares(1); got != ":idle=30(msp/3/idle) :unattributed=0(unattributed/0) org-a=0(organization/0) org-b=70(organization/7)" {
		t.Fatal(got)
	}
	for name, c := range map[string]struct {
		spec MeasuredBasis
		want error
	}{
		"twelve digits":                         {measuredOf("999999999999", "0"), nil},
		"thirteen digits":                       {measuredOf("1000000000000", "0"), ErrLimit},
		"a capacity of thirteen digits":         {change(measuredOf("1", ""), func(m *MeasuredBasis) { m.Capacity = "1000000000000" }), ErrLimit},
		"thirteen digits while held":            {measuredOf("1000000000000", ""), ErrLimit},
		"a malformed target before the bound":   {change(measuredOf("1000000000000", "0"), func(m *MeasuredBasis) { m.Targets[0].Bearer = MSP }), ErrInvalid},
		"no msp target before the bound":        {change(measuredOf("1000000000000", "0"), func(m *MeasuredBasis) { m.Targets = m.Targets[:1] }), ErrMSPMissing},
		"a sum the profile cannot hold":         {change(measuredOf("999999999999", "999999999999", "1"), func(m *MeasuredBasis) { m.Capacity = "1" }), ErrLimit},
		"a sum within the profile that differs": {change(measuredOf("999999999999", "0"), func(m *MeasuredBasis) { m.Capacity = "1" }), ErrInvalid},
	} {
		tight, err := NewRegistry(testLimits(), profileOf(t, 12, 12), h.clock.read)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tight.Open(header(1, 10, 0), "operator-1"); err != nil {
			t.Fatal(err)
		}
		_, err = tight.SetMeasuredBasis("ws1", "dc-1", 1, c.spec, "operator-1")
		if c.want == nil {
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			continue
		}
		wantErr(t, err, c.want, name)
		if errors.Is(c.want, ErrLimit) && errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: a bound is not malformed", name)
		}
	}
}
