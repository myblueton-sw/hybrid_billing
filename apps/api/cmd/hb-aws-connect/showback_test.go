package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestShowbackConnect(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "records")
	w, e := openWorkspace(dir, "primary", "fixture")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	for _, p := range []string{"aws", "azure", "gcp", "oci"} {
		w.choices[p] = candidate{Provider: p, Account: p, Pin: p, Expires: now.Add(time.Hour)}
		if _, code := w.apply(action{Op: "connect", ID: p, Revision: w.db.Book.Revision}, now); code != "" {
			t.Fatal(code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := 0
	w.poll = func(s subscription, t time.Time) (cloudMonth, error) {
		n++
		if n == 4 {
			cancel()
		}
		m := cloudMonth{Source: s.Config.Pin, Period: t.Format("2006-01"), Groups: map[string]string{}}
		return m, m.add("payer", "unit", "compute", "USD", "12", 1)
	}
	w.schedule(ctx)
	if n != 4 {
		t.Fatal(n)
	}
	for _, s := range w.db.Sources {
		if s.State != "received" || len(s.History) != 1 {
			t.Fatal(s.State)
		}
		a := action{Op: "show", Source: s.ID}
		out, code := w.show(a, now)
		if code != "" {
			t.Fatal(code)
		}
		view := out["showback"].(object)
		a.Snapshot = view["snapshot"].(string)
		a.Revision = w.db.Book.Revision
		a.Op = "service"
		a.Name = s.Config.Provider
		a.Center = "C"
		a.Owner = "A"
		a.Start = now.Format("2006-01")
		if _, code = w.show(a, now); code != "" {
			t.Fatal(code)
		}
		a.Op = "assign"
		a.Revision++
		a.ID = view["rows"].([]object)[0]["id"].(string)
		a.Mode = "once"
		a.Reason = "test"
		a.Target = w.db.Catalog.Services[len(w.db.Catalog.Services)-1].ID
		if _, code = w.show(a, now); code != "" {
			t.Fatal(code)
		}
		a.Revision++
		m := cloudMonth{Source: s.Config.Pin, Period: a.Start, Groups: map[string]string{}}
		if m.add("payer", "unit", "compute", "USD", "13", 1) != nil || w.finish(s, m, nil, now, now) != nil {
			t.Fatal("replace")
		}
		if _, code = w.show(a, now); code != "conflict" {
			t.Fatal("stale snapshot")
		}
	}
	again, e := openWorkspace(dir, "primary", "fixture")
	if e != nil || len(again.db.Catalog.Rules) != 4 || len(again.db.Book.Drafts) != 0 {
		t.Fatal("persistence")
	}
}
