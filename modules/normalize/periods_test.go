package normalize

import (
	"encoding/json"
	"strings"
	"testing"
)

var billingKey = MappingKey{Provider: "aws", SourceVersion: "focus-1.0", Target: "t2"}

func billingTarget() Target {
	made := testTarget()
	made.ID, made.BillingStart, made.BillingEnd = "t2", "bstart", "bend"
	made.Fields = append(append([]Field(nil), made.Fields...), Field{Name: "bstart", Kind: Time}, Field{Name: "bend", Kind: Time})
	return made
}

func billingEntries() []Entry {
	return append(fullEntries(), from("bstart", "BillingPeriodStart", Time, ""), from("bend", "BillingPeriodEnd", Time, ""))
}

const (
	octStart = "2026-10-01T00:00:00Z"
	novStart = "2026-11-01T00:00:00Z"
)

func billed(key string, more ...string) Row {
	return good(key, "1", "USD", append([]string{"BillingPeriodStart", octStart, "BillingPeriodEnd", novStart}, more...)...)
}

func (h *harness) billingRun(id string, rows ...Row) RunView {
	h.t.Helper()
	if h.r.targets["t2"] == nil {
		if err := h.r.DeclareTarget(billingTarget()); err != nil {
			h.t.Fatal(err)
		}
		if _, err := h.r.DeclareMapping(billingKey, 0, billingEntries()); err != nil {
			h.t.Fatal(err)
		}
		h.adopt("ws1", billingKey, 1)
	}
	s := spec(id, 1, len(rows))
	s.Mapping = billingKey
	h.open(s)
	h.check(id, 1, rows...)
	return h.close(id)
}

func TestBillingPairDeclaration(t *testing.T) {
	cases := map[string]func(*Target){
		"start without end":                    func(x *Target) { x.BillingEnd = "" },
		"end without start":                    func(x *Target) { x.BillingStart = "" },
		"unknown field":                        func(x *Target) { x.BillingEnd = "nothing" },
		"not a time":                           func(x *Target) { x.BillingEnd = "svc" },
		"one field twice":                      func(x *Target) { x.BillingEnd = "bstart" },
		"the charge start":                     func(x *Target) { x.BillingStart = "start" },
		"the charge end":                       func(x *Target) { x.BillingEnd = "end" },
		"no charge pair":                       func(x *Target) { x.PeriodStart, x.PeriodEnd = "", "" },
		"a charge end that is the billing end": func(x *Target) { x.PeriodEnd = "bend" },
	}
	for name, change := range cases {
		h := newHarness(t, nil)
		stated := billingTarget()
		change(&stated)
		before := h.r.dump()
		wantErr(t, h.r.DeclareTarget(stated), ErrInvalid, name)
		h.unchanged(before, name)
	}
	h := newHarness(t, nil)
	if err := h.r.DeclareTarget(billingTarget()); err != nil {
		t.Fatal(err)
	}
	if err := h.r.DeclareTarget(billingTarget()); err != nil {
		t.Fatal("an identical repeat", err)
	}
	plain := billingTarget()
	plain.BillingStart, plain.BillingEnd = "", ""
	wantErr(t, h.r.DeclareTarget(plain), ErrConflict, "the same target without its billing pair")
	for name, change := range map[string]func([]Entry){
		"billing start missing": func(e []Entry) { e[9] = missing("bstart", NotSupported) },
		"billing end missing":   func(e []Entry) { e[10] = missing("bend", NotProvidedBySource) },
		"charge pair missing": func(e []Entry) {
			e[5], e[6] = missing("start", NotSupported), missing("end", NotSupported)
		},
	} {
		entries := billingEntries()
		change(entries)
		before := h.r.dump()
		_, err := h.r.DeclareMapping(billingKey, 0, entries)
		wantErr(t, err, ErrRejected, name)
		h.unchanged(before, name)
	}
	if _, err := h.r.DeclareMapping(billingKey, 0, billingEntries()); err != nil {
		t.Fatal(err)
	}
	h.adopt("ws1", billingKey, 1)
	s := spec("r1", 1, 1)
	s.Mapping, s.Window = billingKey, nil
	before := h.r.dump()
	_, err := h.r.Open(s)
	wantErr(t, err, ErrRejected, "a billing pair needs the run period")
	h.unchanged(before, "a billing pair needs the run period")
}

func TestChargePeriodInsideBillingPeriodEqualToTheRun(t *testing.T) {
	h := newHarness(t, nil)
	view := h.billingRun("r1",
		billed("inside"),
		billed("whole", "PeriodStart", octStart, "PeriodEnd", novStart),
		billed("straddle", "PeriodStart", "2026-10-31T00:00:00Z", "PeriodEnd", "2026-11-02T00:00:00Z"),
		billed("before", "PeriodStart", "2026-09-30T00:00:00Z", "PeriodEnd", "2026-10-02T00:00:00Z"),
		billed("late", "BillingPeriodStart", "2026-10-02T00:00:00Z"),
		billed("longer", "BillingPeriodEnd", "2026-11-02T00:00:00Z"),
		billed("inverted", "BillingPeriodStart", novStart, "BillingPeriodEnd", octStart),
		without(billed("absent"), "BillingPeriodEnd"),
		billed("null", "BillingPeriodStart", null),
		billed("garbled", "BillingPeriodStart", "October"),
		billed("huge", "BilledCost", "1000000000000"),
	)
	if counts(view) != "11=2+9+0" || view.Sums["billed"]["USD"] != "2" {
		t.Fatalf("%s %v", counts(view), view.Sums)
	}
	want := "1.3/straddle/start:outside_window 1.3/straddle/start:charge_outside_billing" +
		" 1.4/before/start:outside_window 1.4/before/start:charge_outside_billing" +
		" 1.5/late/bstart:billing_period_differs" +
		" 1.6/longer/bstart:billing_period_differs" +
		" 1.7/inverted/start:charge_outside_billing 1.7/inverted/bstart:period_inverted 1.7/inverted/bstart:billing_period_differs" +
		" 1.8/absent/bend:period_missing" +
		" 1.9/null/bstart:period_missing" +
		" 1.10/garbled/bstart:not_time" +
		" 1.11/huge/billed:outside_profile"
	if got := h.findings("r1"); got != want {
		t.Fatalf("findings\n%s\nwant\n%s", got, want)
	}
}

func TestATargetWithoutABillingPairKeepsTheRunWindowCheck(t *testing.T) {
	h := newHarness(t, nil)
	view := h.one(fullEntries(), nil, good("inside", "1", "USD"), good("straddle", "1", "USD", "PeriodEnd", "2026-11-02T00:00:00Z"))
	if counts(view) != "2=1+1+0" || h.findings("run-1") != "1.2/straddle/start:outside_window" {
		t.Fatalf("%s %s", counts(view), h.findings("run-1"))
	}
	open := h.one(fullEntries(), func(s *RunSpec) { s.ID, s.Window = "run-2", nil }, good("a", "1", "USD"))
	if verdicts(open) != "conformant[] not_ready[totals_not_expected window_not_declared]" {
		t.Fatal(verdicts(open))
	}
}

func TestTheBillingPairEntersTheEncodingOnlyWhenSet(t *testing.T) {
	plain, err := json.Marshal(testTarget())
	if err != nil {
		t.Fatal(err)
	}
	paired := billingTarget()
	paired.ID = "t1"
	paired.Fields = testTarget().Fields
	withPair, err := json.Marshal(paired)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), `"BillingStart"`) || strings.Contains(string(plain), `"BillingEnd"`) || !strings.HasSuffix(string(plain), `"PeriodStart":"start","PeriodEnd":"end"}`) {
		t.Fatalf("a target without a billing pair encodes differently: %s", plain)
	}
	if string(withPair) != strings.TrimSuffix(string(plain), "}")+`,"BillingStart":"bstart","BillingEnd":"bend"}` {
		t.Fatalf("the billing pair is not part of the encoding: %s", withPair)
	}
}
