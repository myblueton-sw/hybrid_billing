package claims

import (
	"encoding/json"
	"testing"
)

var pinnedOps = []string{
	`{"kind":"eligibility","at":"2026-11-14T03:00:00Z","workspace":"ws","actor":"author-1","contract":"c1","number":1,"revision":{"from":"2026-01-01","to":"2027-01-01","path":"resale","components":[{"id":"ext","kind":"msp_service","billable":true,"route":"external_order","reference":"erp-order-1","instances":["x-1"]},{"id":"fee","kind":"msp_service","billable":true,"route":"platform","instances":["fee-1","fee-1.rule","fee-2"],"rules":[{"rule":"r-flat","instance":"fee-1.rule"}]},{"id":"open","kind":"msp_service","billable":true,"route":"unknown","instances":["o-1"]},{"id":"usage","kind":"csp_usage","billable":true,"route":"platform","instances":["main"]}]}}`,
	`{"kind":"eligibility_approval","at":"2026-11-14T03:07:00Z","workspace":"ws","actor":"approver-1","contract":"c1","number":1}`,
	`{"kind":"eligibility_withdrawal","at":"2026-11-14T04:10:00Z","workspace":"ws2","actor":"author-2","contract":"c9","number":1}`,
	`{"kind":"batch","at":"2026-11-14T03:14:00Z","workspace":"ws","actor":"runner-1","applications":[{"id":"a-pin","scope":{"contract":"c1","component":"fee","instance":"fee-1"},"start":"2026-03-01","end":"2026-04-01","mode":"interval","quantity":"1","amount":"100","currency":"USD","calculation":"calc-1","pinned":true},{"id":"a-rule","scope":{"contract":"c1","component":"fee","instance":"fee-1.rule"},"start":"2026-03-01","end":"2026-04-01","mode":"interval","quantity":"1","amount":"5","currency":"USD","calculation":"calc-1","credit":true,"pinned":true}]}`,
	`{"kind":"release","at":"2026-11-14T03:28:00Z","workspace":"ws","actor":"runner-1","id":"a-jun"}`,
	`{"kind":"confirm","at":"2026-11-14T03:28:00Z","workspace":"ws","actor":"runner-1","ids":["u-1","a-may2"]}`,
	`{"kind":"confirm_pinned","at":"2026-11-14T03:28:00Z","workspace":"ws","actor":"runner-1","ids":["a-pin","a-rule"]}`,
	`{"kind":"reversal","at":"2026-11-14T03:35:00Z","workspace":"ws","actor":"clerk-1","reversal":{"id":"rv-1","application":"u-1","quantity":"4","amount":"2"}}`,
	`{"kind":"reversal_approval","at":"2026-11-14T03:35:00Z","workspace":"ws","actor":"lead-1","id":"rv-1"}`,
	`{"kind":"reversal_cancel","at":"2026-11-14T03:35:00Z","workspace":"ws","actor":"clerk-1","id":"rv-2"}`,
	`{"kind":"external","at":"2026-11-14T03:42:00Z","workspace":"ws","actor":"clerk-1","application":{"id":"x-q1","scope":{"contract":"c1","component":"ext","instance":"x-1"},"start":"2026-01-01","end":"2026-04-01","mode":"interval","quantity":"1","amount":"300","currency":"USD","calculation":"calc-1"},"reference":"erp-order-1","term":{"start":"2026-01-01","end":"2026-07-01"}}`,
	`{"kind":"external_approval","at":"2026-11-14T03:42:00Z","workspace":"ws","actor":"lead-1","id":"x-q1"}`,
	`{"kind":"hold","at":"2026-11-14T03:49:00Z","workspace":"ws","actor":"runner-1","applications":[{"id":"h-1","scope":{"contract":"c1","component":"open","instance":"o-1"},"start":"2026-03-01","end":"2026-04-01","mode":"interval","quantity":"1","amount":"1","currency":"USD","calculation":"calc-1","lifetime":60}]}`,
	`{"kind":"conflict","at":"2026-11-14T03:56:00Z","workspace":"ws","actor":"runner-1","ids":["a-pin","a-rule"],"candidate":"cand-1","reason":"confirm_rejected"}`,
	`{"kind":"conflict_resolve","at":"2026-11-14T03:56:00Z","workspace":"ws","actor":"clerk-1","candidate":"cand-1"}`,
	`{"kind":"conflict_approval","at":"2026-11-14T03:56:00Z","workspace":"ws","actor":"lead-1","candidate":"cand-1"}`,
	`{"kind":"dismissal","at":"2026-11-14T04:03:00Z","workspace":"ws","actor":"clerk-1","source":"line-1","other":"line-2"}`,
	`{"kind":"dismissal_approval","at":"2026-11-14T04:03:00Z","workspace":"ws","actor":"lead-1","source":"line-1","other":"line-2"}`,
}

func TestOpFormatPins(t *testing.T) {
	r, clock, recorder := journaled(t, journalLimits())
	everyKind(t, r, clock)
	first := map[string]Op{}
	for _, op := range recorder.ops {
		if _, ok := first[op.Kind]; !ok {
			first[op.Kind] = op
		}
	}
	if len(first) != len(pinnedOps) {
		t.Fatalf("%d kinds, %d pins", len(first), len(pinnedOps))
	}
	for _, pin := range pinnedOps {
		decoded, err := DecodeOp([]byte(pin))
		if err != nil {
			t.Fatalf("decode %s: %v", pin, err)
		}
		again, _ := json.Marshal(decoded)
		live, _ := json.Marshal(first[decoded.Kind])
		if string(again) != pin || string(live) != pin {
			t.Fatalf("pin of %s:\n%s\n%s", decoded.Kind, again, live)
		}
	}
}

func TestApplicationFormatPins(t *testing.T) {
	base := usage("u", "c1", "line-1", "1", "0.5")
	body, _ := json.Marshal(base)
	if string(body) != `{"id":"u","scope":{"contract":"c1","component":"usage","instance":"main"},"start":"2026-03-01","end":"2026-04-01","mode":"source","source":"line-1","cap_quantity":"100","cap_amount":"50","quantity":"1","amount":"0.5","currency":"USD","calculation":"calc-1","lifetime":3600}` {
		t.Fatalf("an application without new members: %s", body)
	}
	full := Application{ID: "a", Scope: Scope{Contract: "c", Component: "k", Instance: "i"}, Start: "2026-01-01", End: "2026-02-01", Mode: ModeInterval, Quantity: "1",
		Amount: "2", Currency: "EUR", Calculation: "calc", Replaces: "b", CorrectsKind: CorrectsReversal, Corrects: "rv", Lifetime: 5, Credit: true, Pinned: true,
		Origin: OriginExternal, Reference: "erp", Fingerprint: "f", Term: Term{Start: "2026-01-01", End: "2026-03-01"}}
	body, _ = json.Marshal(full)
	if string(body) != `{"id":"a","scope":{"contract":"c","component":"k","instance":"i"},"start":"2026-01-01","end":"2026-02-01","mode":"interval","quantity":"1","amount":"2","currency":"EUR","calculation":"calc","replaces":"b","corrects_kind":"reversal","corrects":"rv","lifetime":5,"credit":true,"pinned":true,"origin":"external","reference":"erp","fingerprint":"f","term":{"start":"2026-01-01","end":"2026-03-01"}}` {
		t.Fatalf("every member: %s", body)
	}
	rev, _ := json.Marshal(Revision{From: "2026-01-01", To: "2027-01-01", Path: PathDirect, Components: []Component{{ID: "c", Kind: KindOther, Route: RoutePlatform, Instances: []string{"i"}}}})
	if string(rev) != `{"from":"2026-01-01","to":"2027-01-01","path":"direct","components":[{"id":"c","kind":"other","billable":false,"route":"platform","instances":["i"]}]}` {
		t.Fatalf("revision: %s", rev)
	}
}

func TestDecodeOpIsStrict(t *testing.T) {
	for _, body := range []string{``, `{`, `[]`, `{"kind":"batch","extra":1}`, `{"kind":"batch"} {"kind":"batch"}`, `{"kind":"batch","applications":[{"id":"a","unknown":1}]}`} {
		if _, err := DecodeOp([]byte(body)); kind(err) != "invalid" {
			t.Errorf("%q: %v", body, err)
		}
	}
}
