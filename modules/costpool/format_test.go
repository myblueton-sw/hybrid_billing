package costpool

import (
	"encoding/json"
	"testing"
	"time"
)

func everyKind(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, nil)
	h.r.UseInventory(stated{"ws1/vc-1": {"h1", "h2"}})
	step := func() { h.clock.advance(7 * time.Minute) }
	h.enrol(recordOf("srv-1", Server, Depreciation, "800", entryOf(10, "400")))
	step()
	h.open(pooled(header(1, 10, 0), "dc-1", host("vc-1", "h1", "h2")))
	step()
	h.asset(1, Asset{ID: "srv-1"})
	h.put(1, scheduled("dep", Depreciation, "srv-1", 10), power("p1", "100", Measured, 10))
	h.basis(1, shares("60", "20", "20"))
	step()
	h.record(1)
	step()
	h.open(header(2, 11, 0))
	if _, err := h.r.SetMeasuredBasis("ws1", "dc-1", 2, MeasuredBasis{ID: "m-1", Capacity: "30", Targets: []MeasuredTarget{{ID: IdleTarget, Bearer: MSP, Quantity: "10", Idle: true}, {ID: "org-a", Bearer: Organization, Quantity: "20"}},
		Provenance: []Provenance{{Record: "vm-9", Revision: 2}}}, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Withdraw("ws1", "dc-1", 2, EnteredInError, "operator-1"); err != nil {
		t.Fatal(err)
	}
	step()
	h.use(1, charge, "t2", "t1")
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.CancelRelease("ws1", charge, "proposer-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ProposeRelease("ws1", charge, gone, "proposer-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveRelease("ws1", charge, gone, "approver-2"); err != nil {
		t.Fatal(err)
	}
	h.use(1, balance)
	if _, err := h.r.ReleaseShares("ws1", balance, "server"); err != nil {
		t.Fatal(err)
	}
	return h
}

var pinnedOps = []string{
	`{"kind":"register","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"author-1","record":{"id":"srv-1","external":"tag-srv-1","pool":"dc-1","kind":"server","method":"depreciation","currency":"KRW","cap":"800","evidence":"invoice-srv-1","entries":[{"from":"2026-10-01T00:00:00Z","to":"2026-11-01T00:00:00Z","amount":"400"}]}}`,
	`{"kind":"asset_approval","at":"2026-11-13T09:00:00Z","workspace":"ws1","actor":"approver-1","number":1,"asset":"srv-1"}`,
	`{"kind":"open","at":"2026-11-13T09:07:00Z","workspace":"ws1","actor":"operator-1","spec":{"workspace":"ws1","pool":"dc-1","version":1,"currency":"KRW","period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","owner":"owner-1","quantum":"1","covers":[{"kind":"host","source":"vc-1","id":"h1","excluding":["h2"]}]},"inventory":[{"source":"vc-1","hosts":["h1","h2"],"known":true}]}`,
	`{"kind":"asset","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"operator-1","pool":"dc-1","number":1,"asset":"srv-1"}`,
	`{"kind":"component","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"operator-1","pool":"dc-1","number":1,"component":{"id":"dep","kind":"depreciation","asset":"srv-1","evidence":"doc-dep","entry":"2026-10-01T00:00:00Z"}}`,
	`{"kind":"basis","at":"2026-11-13T09:14:00Z","workspace":"ws1","actor":"operator-1","pool":"dc-1","number":1,"basis":{"id":"basis-1","measure":"reserved_capacity","capacity":"100","targets":[{"id":"t1","bearer":"organization","weight":"60"},{"id":"t2","bearer":"organization","weight":"20"},{"id":"t3","bearer":"msp","weight":"20"}]}}`,
	`{"kind":"approval","at":"2026-11-13T09:21:00Z","workspace":"ws1","actor":"approver-1","pool":"dc-1","number":1,"approval":{"approver":"approver-1","reference":"approval-doc-1","document":{"artifact":"doc-1","digest":"0123456789abcdef","retain_until":"2037-01-01T00:00:00Z","final_days":3650}},"inventory":[{"source":"vc-1","hosts":["h1","h2"],"known":true}]}`,
	`{"kind":"measured_basis","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"operator-1","pool":"dc-1","number":2,"measured":{"id":"m-1","capacity":"30","targets":[{"id":":idle","bearer":"msp","quantity":"10","idle":true},{"id":"org-a","bearer":"organization","quantity":"20"}],"provenance":[{"record":"vm-9","revision":2}]}}`,
	`{"kind":"withdraw","at":"2026-11-13T09:28:00Z","workspace":"ws1","actor":"operator-1","pool":"dc-1","number":2,"reason":"entered_in_error"}`,
	`{"kind":"use","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"operator-1","pool":"dc-1","number":1,"targets":["t1","t2"],"consumer":{"kind":"charge_basis","id":"candidate-1"}}`,
	`{"kind":"release_proposal","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"proposer-1","consumer":{"kind":"charge_basis","id":"candidate-1"},"stranded":{"consumer_missing":true,"claims_clear":true}}`,
	`{"kind":"release_cancel","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"proposer-1","consumer":{"kind":"charge_basis","id":"candidate-1"}}`,
	`{"kind":"release_approval","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"approver-2","consumer":{"kind":"charge_basis","id":"candidate-1"},"stranded":{"consumer_missing":true,"claims_clear":true}}`,
	`{"kind":"release","at":"2026-11-13T09:35:00Z","workspace":"ws1","actor":"server","consumer":{"kind":"pool_balance","id":"run-2"}}`,
}

func TestOpFormatPins(t *testing.T) {
	h := everyKind(t)
	first := map[string]Op{}
	for _, op := range h.tape.ops(t) {
		if _, ok := first[op.Kind]; !ok {
			first[op.Kind] = op
		}
	}
	if len(first) != 14 || len(first) != len(pinnedOps) {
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

func TestMemberFormatPins(t *testing.T) {
	from, to := month(10)
	made := Component{ID: "p", Kind: PowerCost, Amount: "10.5", Evidence: "e", Power: &Power{Grade: Estimated, Source: "claim:hk-1", PUE: "1.4", From: from, To: to}, Target: "org-a"}
	body, _ := json.Marshal(made)
	if string(body) != `{"id":"p","kind":"power","amount":"10.5","evidence":"e","power":{"grade":"estimated","source":"claim:hk-1","pue":"1.4","from":"2026-10-01T00:00:00Z","to":"2026-11-01T00:00:00Z"},"target":"org-a"}` {
		t.Fatalf("a direct power component: %s", body)
	}
	body, _ = json.Marshal(Power{Grade: GradeNotKnown, From: from, To: to})
	if string(body) != `{"grade":"not_known","from":"2026-10-01T00:00:00Z","to":"2026-11-01T00:00:00Z"}` {
		t.Fatalf("a model without source: %s", body)
	}
	body, _ = json.Marshal(Component{ID: "fee", Kind: Facility, Amount: "1", Evidence: "e", IncludedIn: "lease"})
	if string(body) != `{"id":"fee","kind":"facility","amount":"1","evidence":"e","included_in":"lease"}` {
		t.Fatalf("a plain component: %s", body)
	}
	body, _ = json.Marshal(Cover{Kind: VCenterSource, Source: "vc-1"})
	if string(body) != `{"kind":"vcenter_source","source":"vc-1"}` {
		t.Fatalf("a whole source: %s", body)
	}
	body, _ = json.Marshal(Spec{WorkspaceID: "w", Pool: "p", Version: 2, Currency: "KRW", PeriodStart: from, PeriodEnd: to, Owner: "o", Quantum: "0.01", Supersedes: 1})
	if string(body) != `{"workspace":"w","pool":"p","version":2,"currency":"KRW","period_start":"2026-10-01T00:00:00Z","period_end":"2026-11-01T00:00:00Z","owner":"o","quantum":"0.01","supersedes":1}` {
		t.Fatalf("a spec without covers: %s", body)
	}
	body, _ = json.Marshal(Basis{ID: "b", Measure: FixedAgreement, Capacity: "2", Targets: []Target{{ID: "s", Bearer: MSP, Weight: "1", Idle: true}}})
	if string(body) != `{"id":"b","measure":"fixed_agreement","capacity":"2","targets":[{"id":"s","bearer":"msp","weight":"1","idle":true}]}` {
		t.Fatalf("a basis: %s", body)
	}
	if got := entryKey("srv-1", from.In(time.FixedZone("kst", 9*3600))); got != "5:srv-120:2026-10-01T00:00:00Z" {
		t.Fatalf("the entry key is (asset, From): %s", got)
	}
	if OperatorAttested != "operator_attested" {
		t.Fatal("the attestation label")
	}
}

func TestDecodeOpIsStrict(t *testing.T) {
	for _, body := range []string{``, `{`, `[]`, `{"kind":"use","extra":1}`, `{"kind":"use"} {"kind":"use"}`, `{"kind":"open","spec":{"pool":"p","unknown":1}}`} {
		if _, err := DecodeOp([]byte(body)); err != ErrInvalid {
			t.Errorf("%q: %v", body, err)
		}
	}
}
