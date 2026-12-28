package server

import (
	"encoding/json"
	"errors"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func TestAdjustmentHTTP(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	cycle := closingCycle(t, f, period, contract)
	maker, other := f.as(AdminLogin), f.as(Admin2Login)
	s := f.s
	complete := item(contract, closing.StageApprove)
	complete["approval"] = "charge-one"
	f.ok(t, "complete approval", closingRun(f, maker, closingOpItemComplete, cycle, complete), closing.ItemDone, "")
	proposal := closingRun(f, maker, billRunOpPropose, cycle, nil)
	f.ok(t, "close proposal", proposal, closingClosePending, "")
	candidate := s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}]
	call := func(a actor, op string, m map[string]string) reply {
		return f.runWith(a, s.Revision(), "adjustment."+op, "draft", m)
	}
	open := map[string]string{"candidate": "subject-candidate", "candidate_digest": candidate.digest}
	got := call(maker, "open", open)
	f.ok(t, "open", got, "open", "")
	size := s.adjustments.journal.Size()
	f.ok(t, "repeat", call(maker, "open", open), "open", "")
	if s.adjustments.journal.Size() != size {
		t.Fatal("repeat appended")
	}
	v := s.adjustments.entry(SampleWorkspace, "draft").view
	line := v.Lines[0].Line.ID
	if s.adjustments.entry("foreign", "draft") != nil {
		t.Fatal("foreign draft")
	}
	if r := pricingGet(f, maker, "/adjustments/draft"); r.status != 200 {
		t.Fatal(r.raw)
	}
	if r := pricingGet(f, maker, "/adjustments/missing"); r.status != 404 {
		t.Fatal(r.raw)
	}
	if r := pricingGet(f, maker, "/adjustments?period="+period); r.status != 200 || len(r.body["adjustments"].([]any)) != 1 {
		t.Fatal(r.raw)
	}
	if r := pricingGet(f, maker, "/adjustments?period=2021-02"); r.body["no_bill_run"] != true {
		t.Fatal(r.raw)
	}
	fields := map[string]string{"revision": field(got, "revision"), "entry": "first", "line": line, "amount": "1", "kind": "fixed", "reason": "goodwill", "evidence": "case"}
	fields["line"] = monthlyDocumentLine
	if result := call(maker, "add", fields); result.status < 400 || !strings.Contains(result.raw, "line_unknown") {
		t.Fatal("protected fee", result.raw)
	}
	fields["line"] = line
	fields["kind"] = "quantity"
	wantReasons(t, "unpriced", call(maker, "add", fields), "no_unit_price")
	fields["kind"] = "fixed"
	fields["alias"] = "지원비"
	got = call(maker, "add", fields)
	f.ok(t, "add", got, "open", "")
	history := s.adjustments.entry(SampleWorkspace, "draft")
	detail, _ := s.adjustmentRow(SampleWorkspace, history, true)
	added := detail["entries"].([]map[string]any)[0]
	if added["alias"] != "지원비" || added["id"] != fields["entry"] || added["description"] != history.records[len(history.records)-1].Rationale {
		t.Fatal("missing adjustment description")
	}
	if !sameAmount(field(got, "total"), "16") {
		t.Fatal(got.raw)
	}
	rev := field(got, "revision")
	wantReasons(t, "unknown", call(maker, "remove", map[string]string{"entry": "missing", "revision": rev}), "entry_unknown")
	got = call(maker, "submit", map[string]string{"revision": rev, "digest": field(got, "digest")})
	f.ok(t, "submit", got, "submitted", "")
	release := map[string]string{"revision": rev, "subject": field(got, "subject")}
	if r := call(maker, "release", release); !strings.Contains(r.raw, string(commands.SelfApprovalDenied)) {
		t.Fatal(r.raw)
	}
	erp := s.documentERP
	s.documentERP = nil
	wantReasons(t, "gated", call(other, "release", release), "document_path_unavailable")
	s.documentERP = erp
	tally, err := adjustmentTally(s)
	if err != nil || tally[SampleAdmin] != 1 || adjustmentProposalStores[0].rechecked {
		t.Fatal(tally, err)
	}
	c, err := s.closing.registry.CycleOf(SampleWorkspace, cycle)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.billRunSnapshot(SampleWorkspace, c)
	adjustmentReason(t, err, "adjustment_pending")
	wantReasons(t, "draft after proposal", closingRun(f, other, billRunOpApprove, cycle, map[string]string{"digest": field(proposal, "digest")}), "adjustment_pending")
	if r := call(maker, "decline", map[string]string{"revision": rev}); !strings.Contains(r.raw, string(commands.SelfApprovalDenied)) {
		t.Fatal(r.raw)
	}
	f.ok(t, "decline", call(other, "decline", map[string]string{"revision": rev}), "withdrawn", "")
	wantReasons(t, "resubmit after decline", call(other, "submit", map[string]string{"revision": rev, "digest": field(got, "digest")}), "withdrawn")
	if s.adjustments.pending != 0 {
		t.Fatal("withdrawal reserve changed")
	}
	if err := s.adjustmentCloseGate(SampleWorkspace, period); err != nil {
		t.Fatal(err)
	}
	if tally, _ := adjustmentTally(s); len(tally) != 0 {
		t.Fatal(tally)
	}
}
func adjustmentReason(t *testing.T, err error, want string) {
	t.Helper()
	var f *commands.Failure
	if !errors.As(err, &f) || f.Code != commands.PrerequisiteFailed || len(f.Fields) != 1 || f.Fields[0] != want {
		t.Fatalf("want %s, got %#v", want, err)
	}
}

func TestAdjustmentReplayAndFault(t *testing.T) {
	s := &Server{bootWorkspace: "ws"}
	s.cfg.Data = t.TempDir()
	if _, err := s.openAdjustmentJournal(); err != nil {
		t.Fatal(err)
	}
	defer func() { s.adjustments.journal.Close() }()
	d := adjustments.Draft{ID: "a", Customer: "customer", Contract: "contract", From: "2026-10-01", To: "2026-10-31", Base: adjustments.Base{Run: "run", Digest: strings.Repeat("a", 64), Currency: "USD", Mode: "half_even", Scale: 2}, Lines: []adjustments.SourceLine{{ID: "line", Charge: "rule", Quantity: "1", Amount: "10"}}}
	r := adjustmentRecord{V: 1, Op: "open", Workspace: "ws", ID: d.ID, Actor: "maker", At: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC), Rationale: "change", Profile: "profile", Draft: &d, Fields: map[string]string{"candidate": "run", "candidate_digest": d.Base.Digest}}
	persist := func() {
		t.Helper()
		if _, err := s.persistAdjustment(r); err != nil {
			t.Fatal(err)
		}
		before := s.adjustments.entry("ws", "a")
		s.adjustments.journal.Close()
		s.adjustments = nil
		if _, err := s.openAdjustmentJournal(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, s.adjustments.entry("ws", "a")) {
			t.Fatal("replay changed state")
		}
	}
	persist()
	r.Draft = nil
	r.Profile = ""
	r.Op = "add"
	r.Fields = map[string]string{"entry": "discount-ri-e", "alias": "RI", "input_rate": "5", "input_basis": "percent", "line": "line", "kind": "fixed", "amount": "-1", "reason": "other", "evidence": "ref", "revision": "1"}
	persist()
	v := s.adjustments.entry("ws", "a").view
	check := adjustmentCheck(v, 2, v.Digest)
	r.Op = "submit"
	r.Actor = "submitter"
	r.Check = &check
	r.Fields = map[string]string{"revision": "2", "digest": v.Digest}
	persist()
	r.Op = "remove"
	r.Actor = "maker"
	r.Check = nil
	r.Fields = map[string]string{"revision": "2", "entry": "discount-ri-e"}
	persist()
	e := s.adjustments.entry("ws", "a")
	if adjustmentState(e.view) != "open" || !e.involved("submitter") {
		t.Fatal("historical submitter lost")
	}
	r.Op = "withdraw"
	r.Fields = map[string]string{"revision": "3"}
	persist()
	entries := []appendjournal.Entry{{Kind: "settings", Body: json.RawMessage("{}")}}
	if _, err := newAdjustmentHost(nil, entries); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	s.fault = func(name string) bool { return name == "adjustments-append" }
	r = s.adjustments.entry("ws", "a").records[0]
	d.ID = "b"
	r.ID = "b"
	r.Draft = &d
	size := s.adjustments.journal.Size()
	if _, err := s.persistAdjustment(r); err == nil || s.adjustments.usable() || s.adjustments.journal.Size() != size {
		t.Fatal("append fault")
	}
	if _, err := adjustmentTally(s); !errors.Is(err, gate.ErrUnavailable) {
		t.Fatal(err)
	}
}

func TestAdjustmentAmountProperties(t *testing.T) {
	for seed := int64(0); seed < 200; seed++ {
		rng := rand.New(rand.NewSource(seed))
		v := adjustments.View{Draft: adjustments.Draft{Base: adjustments.Base{Scale: 2}, Lines: []adjustments.SourceLine{{ID: "a", Amount: "100"}, {ID: "b", Amount: "10"}}}}
		cents := 10000
		for step := 0; step < 150; step++ {
			delta := rng.Intn(24001) - 12000
			if delta == 0 {
				continue
			}
			a := adjustments.Entry{ID: strconv.Itoa(step), Line: "a", Kind: "fixed", Amount: strconv.Itoa(delta)}
			if step%2 == 0 {
				a.Kind = "target_total"
				a.Amount = ""
				a.Target = strconv.Itoa(delta)
			}
			target := cents + delta*100
			if a.Kind == "target_total" {
				target = delta * 100
			}
			err := adjustmentAmounts(v, a, "")
			if (err == nil) != (target > 0) {
				t.Fatal(seed, step, target, err)
			}
			if err == nil {
				cents = target
				v.Entries = append(v.Entries, adjustments.EntryView{Entry: a, Active: true})
			}
		}
	}
}

func TestAdjustmentMetadata(t *testing.T) {
	for _, f := range []map[string]string{
		{"alias": " "}, {"alias": strings.Repeat("가", 49)}, {"alias": "a\nb"}, {"input_rate": "10"}, {"input_basis": "percent"},
		{"entry": "discount-ri-x", "kind": "fixed", "amount": "-1", "input_basis": "scope", "input_rate": "1"},
		{"entry": "once-x", "kind": "fixed", "amount": "1", "input_basis": "scope", "input_rate": "1.23456"},
	} {
		if validEntryMetadata(f) {
			t.Fatal("invalid metadata accepted")
		}
	}
}

func TestAdjustmentBaseRate(t *testing.T) {
	d := adjustments.Draft{Base: adjustments.Base{Scale: 2, Mode: "half_even"}, Lines: []adjustments.SourceLine{{ID: "l", Amount: "1.05"}, {ID: monthlyDocumentLine, Amount: "25"}}}
	a := adjustments.Entry{Line: "l", ID: "discount-general-test", Kind: "fixed"}
	check := func(amount, basis string, want bool) {
		t.Helper()
		a.Amount = amount
		f := map[string]string{"entry": a.ID, "line": a.Line, "amount": a.Amount, "kind": a.Kind, "input_rate": "10", "input_basis": basis}
		if matchesBaseRate(adjustments.View{Draft: d}, a, f) != want {
			t.Fatal(amount, basis)
		}
	}
	check("-0.1", "base_scope", true)
	check("-0.11", "base_line", false)
	d.Base.Mode = "half_up"
	check("-0.11", "base_line", true)
	a.Line = monthlyDocumentLine
	check("-2.50", "base_line", false)
	a.Line = "l"
	d.Lines[0].Amount = "79338.86"
	d.Lines[0].Charge = "monthly-bundle"
	check("-7933.89", "base_scope", true)
	a.ID = "discount-ri-test"
	check("-7933.89", "base_line", false)
	a.ID = "discount-general-test"
	d.Lines = append(d.Lines, adjustments.SourceLine{ID: "l2", Amount: "100"})
	check("-7933.89", "base_scope", false)
}

func TestAdjustmentBaseRateCurrent(t *testing.T) {
	for _, id := range []string{"discount-ri-x", "discount-sp-x", "discount-general-x", "once-x"} {
		for _, basis := range []string{"", "percent", "scope", "base_line", "base_scope"} {
			want := basis == "base_line" || ((basis == "" || basis == "base_scope") && (id == "discount-general-x" || id == "once-x"))
			if currentRateBasis(map[string]string{"entry": id, "input_basis": basis}) != want {
				t.Fatal(id, basis)
			}
		}
	}
}
