package intake

import (
	"reflect"
	"strings"
	"testing"
)

func TestOriginalsNeedTheirAR03Metadata(t *testing.T) {
	h := newHarness(t, nil)
	for name, change := range map[string]func(*Spec){
		"sender":         func(s *Spec) { s.Sender = "" },
		"recipient":      func(s *Spec) { s.Recipient = "" },
		"number":         func(s *Spec) { s.OriginalNumber = "" },
		"totals":         func(s *Spec) { s.StatedTotals = nil },
		"total currency": func(s *Spec) { s.StatedTotals = map[string]string{"usd": "1"} },
		"total amount":   func(s *Spec) { s.StatedTotals = map[string]string{"USD": "1.2.3"} },
		"control":        func(s *Spec) { s.Sender = "Provider\nA" },
		"long":           func(s *Spec) { s.Recipient = strings.Repeat("r", maxPartyBytes+1) },
		"encoding":       func(s *Spec) { s.OriginalNumber = "No.\xff" },
	} {
		s := base("a-"+strings.ReplaceAll(name, " ", "-"), "d1", 1)
		change(&s)
		if _, _, err := h.r.Register(s); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	edge := base("edge", "d1", 1)
	edge.Recipient = strings.Repeat("r", maxPartyBytes)
	edge.Sender = "공급자 Provider"
	h.register(edge)
	h.register(scan("scan", "d2", 1))
	chunk := []Record{rec("k1", "1", "USD")}
	for name, change := range map[string]func(*Spec){
		"sender": func(s *Spec) { s.Sender = "x" }, "recipient": func(s *Spec) { s.Recipient = "x" },
		"number": func(s *Spec) { s.OriginalNumber = "x" }, "totals": func(s *Spec) { s.StatedTotals = map[string]string{"USD": "1"} },
	} {
		s := derived(t, "ocr-"+name, "d2", 1, "scan", chunk)
		change(&s)
		if _, _, err := h.r.Register(s); err != ErrInvalid {
			t.Errorf("a derived artifact with its own %s: %v", name, err)
		}
	}
	h.register(derived(t, "ocr", "d2", 1, "scan", chunk))
}

func TestStatedTotalsAreHeldExactlyAndCompareByValue(t *testing.T) {
	h := newHarness(t, nil)
	s := base("a", "d1", 1)
	s.StatedTotals = map[string]string{"USD": "10.50", "EUR": "-0"}
	h.register(s)
	again := s
	again.StatedTotals = map[string]string{"USD": "10.5", "EUR": "0"}
	h.register(again)
	view := h.view("a")
	if !reflect.DeepEqual(view.Spec.StatedTotals, map[string]string{"USD": "10.5", "EUR": "0"}) || view.Spec.Sender != "Provider A" || view.Spec.OriginalNumber != "No. d1" {
		t.Fatalf("%+v", view.Spec)
	}
	view.Spec.StatedTotals["USD"] = "99"
	if h.view("a").Spec.StatedTotals["USD"] != "10.5" {
		t.Error("a caller changed the stated totals")
	}
	changed := s
	changed.StatedTotals = map[string]string{"USD": "10.51", "EUR": "0"}
	if _, _, err := h.r.Register(changed); err != ErrConflict {
		t.Errorf("different stated totals: %v", err)
	}
	other := s
	other.Sender = "Provider C"
	if _, _, err := h.r.Register(other); err != ErrConflict {
		t.Errorf("a different sender: %v", err)
	}
}

func TestRecordsCarryTheirLocators(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1", "USD")}
	s := original(t, "a", "d1", 1, chunk, chunk)
	h.register(s)
	for name, locator := range map[string]string{"missing": "", "spaced": "csv r1", "long": strings.Repeat("l", 129)} {
		bad := []Record{rec("k1", "1", "USD")}
		bad[0].Locator = locator
		if _, err := h.r.Stage("ws1", "a", 1, bad); err != ErrInvalid {
			t.Errorf("%s locator: %v", name, err)
		}
	}
	h.stage(s, chunk)
	moved := []Record{rec("k1", "1", "USD")}
	moved[0].Locator = "csv:r9"
	if state, err := h.r.Stage("ws1", "a", 1, moved); err != nil || state != Inconsistent {
		t.Errorf("the same chunk read elsewhere: %v %v", state, err)
	}
	b := original(t, "b", "d2", 1, []Record{rec("k2", "2", "USD")})
	h.seal(b, []Record{rec("k2", "2", "USD")})
	h.publish(october, 0)
	if records := h.all(october, 1); len(records) != 1 || records[0].Locator != "csv:r-k2" {
		t.Errorf("records %+v", records)
	}
}

func TestSourceStatedTotalsMustEqualTheDeclaredSums(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1.5", "USD"), rec("k2", "2", "EUR")}
	for name, stated := range map[string]map[string]string{
		"amount": {"USD": "1.51", "EUR": "2"}, "missing": {"USD": "1.5"}, "extra": {"USD": "1.5", "EUR": "2", "KRW": "0"}, "other currency": {"USD": "1.5", "JPY": "2"},
	} {
		s := original(t, "a-"+strings.ReplaceAll(name, " ", "-"), "d1", 1, chunk)
		s.StatedTotals = stated
		if _, _, err := h.r.Register(s); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	equal := original(t, "equal", "d1", 1, chunk)
	equal.StatedTotals = map[string]string{"USD": "1.50", "EUR": "2.0"}
	h.register(equal)
	computed := original(t, "computed", "d2", 1, chunk)
	computed.Totals, computed.StatedTotals = CallerComputed, map[string]string{"USD": "9"}
	h.register(computed)
}
