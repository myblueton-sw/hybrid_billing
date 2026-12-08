package server

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
)

func TestAHumanUploadOfTheSameDocumentHoldsTheDelivery(t *testing.T) {
	w, a := registeredFocusWorld(t)
	body := focusCSV(t, "")
	in := intakeWorld{world: w.world, a: a, b: w.as(Admin2Login), provider: focusConnSampleSource, target: w.s.chargeProducer.focus.target.ID}
	values := url.Values{"provider": {focusConnSampleSource}, "scope": {connAccount}, "period": {focusPeriod}, "document": {"aws:" + focusExportID + ":" + focusPeriod},
		"revision": {"1"}, "sender": {"Provider"}, "recipient": {"Customer"}, "original_number": {focusExecOne}, "stated_totals": {"USD=0.200000000000000001"},
		"source_version": {focusExport}, "mapping_target": {w.s.chargeProducer.focus.target.ID}, "mapping_revision": {"1"}, "cost_field": {"BilledCost"},
		"currency_field": {"BillingCurrency"}}
	uploaded := in.send(a, "/api/v1/intake/uploads", values, string(body))
	if uploaded.status != 200 {
		t.Fatalf("human upload %s", uploaded.raw)
	}
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, body))
	w.drainAt(15 * time.Second)
	if c := w.lastCheck(t); c.Outcome != focusconn.Held || c.Reason != focusConflict || len(w.connectionArtifacts()) != 0 {
		t.Fatalf("%+v", c)
	}
	if view := w.focusView(t, "conn-1"); len(view.Revisions) != 0 || len(view.Held) != 1 || view.Held[0].Reason != focusConflict {
		t.Errorf("%+v", view)
	}
	read := w.focusRead(a, "/conn-1")
	held, _ := read.body["held_revisions"].([]any)
	if len(held) != 1 || held[0].(map[string]any)["active_revision"] != nil || held[0].(map[string]any)["held_revision"] != 1.0 {
		t.Errorf("read %s", read.raw)
	}
}

func TestShutdownStopsChecksWithoutRecordingThem(t *testing.T) {
	w, _ := registeredFocusWorld(t)
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, focusCSV(t, "")))
	w.advance(15 * time.Second)
	w.s.domain.Lock()
	due := w.s.focusConns.store.Due(w.s.clock())
	w.s.domain.Unlock()
	if len(due) != 1 {
		t.Fatal("not due")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w.s.checkFocusPeriod(ctx, due[0], focusPeriod)
	if view := w.focusView(t, "conn-1"); len(view.Checks) != 0 || !view.LastChecked.IsZero() || len(w.connectionArtifacts()) != 0 {
		t.Fatalf("a cancelled check was recorded %+v", view.Checks)
	}
	if w.s.drainFocusConns() != 1 || w.lastCheck(t).Outcome != focusconn.Registered {
		t.Error("the next check after a cancelled one")
	}
}

func TestRepeatedCheckNowDoesNotGrowTheJournal(t *testing.T) {
	w, a := registeredFocusWorld(t)
	got := w.focusCommand(a, focusConnCheckKind, "conn-1", map[string]string{})
	if got.status != 200 {
		t.Fatal(got.raw)
	}
	seq := w.focusView(t, "conn-1").Seq
	for i := 0; i < 5; i++ {
		again := w.focusCommand(a, focusConnCheckKind, "conn-1", map[string]string{})
		if again.status != 200 || setupFields(again)["state"] != "requested" {
			t.Fatalf("repeat %s", again.raw)
		}
	}
	if view := w.focusView(t, "conn-1"); view.Seq != seq {
		t.Errorf("repeated requests were journaled: %d to %d", seq, view.Seq)
	}
}

func TestForeignAndUnknownConnectionsAnswerAsMissingOverHTTP(t *testing.T) {
	w := newFocusWorld(t, true)
	a := w.as(AdminLogin)
	r := focusconn.Request{Workspace: "elsewhere", Actor: "someone", Setup: "setup-1", SetupSeq: 3, Cloud: "aws", Label: "Other", Provider: focusConnSampleSource,
		Account: "555566667777", Scope: focusconn.ScopeAccount, SourceVersion: focusExport, Target: "focus-1.2-subset", At: w.s.clock()}
	w.s.domain.Lock()
	op, err := w.s.focusConns.store.Register(r)
	if err == nil {
		err = w.s.focusConns.store.Apply(op)
	}
	w.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"conn-1", "conn-9"} {
		expect(t, "check "+target, w.focusCommand(a, focusConnCheckKind, target, map[string]string{}), 403, string(commands.PermissionDenied))
		expect(t, "read "+target, w.focusRead(a, "/"+target), 404, string(commands.UnsupportedCommand))
	}
	for _, target := range []string{"setup-1", "setup-99"} {
		expect(t, "register "+target, w.focusCommand(a, focusConnRegisterKind, target, map[string]string{"expected": "3"}), 403, string(commands.PermissionDenied))
	}
	list := w.focusRead(a, "")
	if list.status != 200 || strings.Contains(list.raw, "conn-1") || strings.Contains(list.raw, "7777") {
		t.Errorf("list %s", list.raw)
	}
}
