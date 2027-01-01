package main

import (
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPrivateSettlement(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	const account = "111122223333"
	data := filepath.Join(root, "console")
	if e := os.Mkdir(data, 0700); e != nil {
		t.Fatal(e)
	}
	makeMonth := func(m string) focusread.PriorConsole {
		req := focusread.Request{Workspace: "aws-" + account, SubAccountID: account, Connection: "aws-focus", Period: m, Export: "fixture", Downloads: filepath.Join(root, "downloads")}
		dir := filepath.Join(req.Downloads, req.Workspace, req.Connection, "aws_fixture_"+m)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(object{"revisions": []object{{"revision": 1, "execution_id": "run"}}})
		if e := os.WriteFile(filepath.Join(dir, "ledger.json"), b, 0600); e != nil {
			t.Fatal(e)
		}
		return focusread.PriorConsole{Request: req, Result: focusread.Result{State: focusread.Complete, Rows: 2, Revision: 1, ExecutionID: "run"}, Services: []focusread.ServiceCost{{Service: "Credit", Amount: "-0.01", Currency: "USD"}, {Service: "Compute", Amount: "1.01234", Currency: "USD"}, {Amount: "1.00234", Currency: "USD", Total: true}}}
	}
	cur, prior := makeMonth("2027-01"), makeMonth("2026-12")
	if err := focusread.PublishConsoleMonths(data, "workspace", cur.Request, cur.Result, cur.Services, now, []focusread.PriorConsole{prior}); err != nil {
		t.Fatal(err)
	}
	if err := focusread.PublishConsoleMonths(data, "workspace", cur.Request, cur.Result, cur.Services, now.Add(time.Second), []focusread.PriorConsole{prior, prior}); err == nil {
		t.Fatal("duplicate month")
	}
	if months, err := focusread.ReadConsoleMonths(data, "workspace", account, now); err != nil || len(months) != 2 {
		t.Fatal("failed publication invalidated previous receipt")
	}
	open := func() *workspace {
		w, e := openWorkspace(filepath.Join(root, "store"), account, "fixture")
		if e != nil {
			t.Fatal(e)
		}
		return w
	}
	w := open()
	rows, e := w.inventory("", now)
	if e != nil || len(rows) != 4 {
		t.Fatal(e, len(rows))
	}
	a := action{Op: "settle", Period: "2026-12", Currency: "USD"}
	if _, code := w.settle(a, now); code != "invalid" {
		t.Fatal("unassigned")
	}
	w.db.Catalog = catalog{Services: []ownedService{{ID: "a", Name: "Compute", Owner: "Ops", Center: "O", Start: "2026-10"}}, Rules: []assignment{{ID: "1", Target: "a", Mode: "scope", Start: "2026-10", Scope: showKey(w.binding, "primary"), Currency: "USD"}}}
	m, ok := w.calculateInternal(rows, a)
	if !ok || m.Total != "1.00234" || m.Missing != 0 {
		t.Fatal(m)
	}
	if _, code := w.settle(a, now); code != "conflict" {
		t.Fatal("snapshot")
	}
	a.Snapshot = m.Fingerprint
	stale := a
	stale.Revision = 2
	if _, code := w.settle(stale, now); code != "conflict" {
		t.Fatal("revision")
	}
	for i := 0; i < 2; i++ {
		if _, code := w.settle(a, now); code != "" {
			t.Fatal(code)
		}
		w = open()
		if w.db.Book.Revision != 1 || len(w.db.Settlements) != 1 {
			t.Fatal("duplicate")
		}
	}
	current := a
	current.Period = "2027-01"
	if _, code := w.settle(current, now); code != "invalid" {
		t.Fatal("open")
	}
	w.db.Catalog.Rules = append(w.db.Catalog.Rules, assignment{ID: "2", Mode: "product", Scope: showKey(w.binding, "primary"), Product: "Credit", Currency: "USD", Start: "2026-12", Target: "b"})
	w.db.Catalog.Services = append(w.db.Catalog.Services, ownedService{ID: "b", Start: "2026-10", End: "2026-11"})
	if x, _ := w.calculateInternal(rows, a); x.Missing != 1 {
		t.Fatal("expired")
	}
	w.db.Catalog.Services = append(w.db.Catalog.Services, ownedService{ID: "b", Start: "2026-12", Name: "Credits", Owner: "Finance", Center: "F"})
	changed, _ := w.calculateInternal(rows, a)
	if changed.Missing != 0 || changed.Fingerprint == a.Snapshot {
		t.Fatal("priority")
	}
	a.Revision = 1
	if _, code := w.settle(a, now); code != "conflict" {
		t.Fatal("stale")
	}
	a.Snapshot = changed.Fingerprint
	if _, code := w.settle(a, now); code != "" {
		t.Fatal(code)
	}
	if len(open().db.Settlements[showKey(w.binding, "", a.Period, a.Currency)]) != 2 {
		t.Fatal("version")
	}
	collision := w.db.Catalog.Rules[1]
	collision.Target = "a"
	w.db.Catalog.Rules = append(w.db.Catalog.Rules, collision)
	if x, _ := w.calculateInternal(rows, a); x.Missing != 1 {
		t.Fatal("conflict")
	}
	if e := os.WriteFile(filepath.Join(data, "aws-console.json"), []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, code := w.settle(a, now); code != "unavailable" {
		t.Fatal("tamper")
	}
}
