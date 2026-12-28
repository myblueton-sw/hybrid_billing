package server

import (
	"os"
	"testing"
)

func TestDemoCheckpointRestart(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.PersistDemo = true
	f = f.demoReady()
	if r := f.demoLoadCall("POST", f.as(AdminLogin)); r.status != 202 {
		t.Fatal(r.status)
	}
	if v := f.demoLoadSettled(); v.State != demoLoadDone {
		t.Fatalf("demo load failed: %v", v.State)
	}
	path := f.s.checkpoint.path(f.s.checkpoint.head.Slot)
	if err := f.s.Close(); err != nil {
		t.Fatal(err)
	}
	restart := func() world {
		g := setupDemo(t, SeedSample, true)
		g.s.cfg.PersistDemo = true
		g.s.cfg.Data = f.s.cfg.Data
		*g.now = *f.now
		return g
	}
	g := restart().demoReady()
	if g.s.demoLoad.view().State != demoLoadDone {
		t.Fatal("missing demo load")
	}
	admin := g.as(AdminLogin)
	g.demoBillRunInReview(t, admin)
	if r := g.demoLoadCall("POST", admin); r.body["state"] != demoLoadDone {
		t.Fatal("duplicate load")
	}
	if err := g.s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 8); err != nil {
		t.Fatal(err)
	}
	bad := restart()
	defer bad.s.Close()
	if err := bad.s.Start(); err == nil {
		t.Fatal("corrupt data accepted")
	}
}
