package server

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

func TestSessionEvictionTieEndsEarliestOpened(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(AdminLogin, pw)
	pre := f.pre()
	opened := []identity.Verifier{}
	known := map[identity.Verifier]bool{}
	for round := 0; round < 210; round++ {
		if r := f.auth("login", loginBodyFor(AdminLogin, pw), pre); r.status != 200 {
			t.Fatalf("round %d login %d %s", round, r.status, r.raw)
		}
		fresh := []identity.Verifier{}
		for v, found := range f.s.sessions.byID {
			if found.login == AdminLogin && !known[v] {
				fresh = append(fresh, v)
			}
		}
		if len(fresh) != 1 {
			t.Fatalf("round %d opened %d sessions", round, len(fresh))
		}
		known[fresh[0]] = true
		opened = append(opened, fresh[0])
		if len(opened) > 10 {
			if _, kept := f.s.sessions.byID[opened[0]]; kept {
				t.Fatalf("round %d kept the earliest-opened session", round)
			}
			opened = opened[1:]
		}
		for i, v := range opened {
			if _, kept := f.s.sessions.byID[v]; !kept {
				t.Fatalf("round %d ended the session opened at position %d", round, i)
			}
		}
		if got := len(f.s.sessions.byLogin(AdminLogin)); got != len(opened) {
			t.Fatalf("round %d holds %d sessions, want %d", round, got, len(opened))
		}
	}
	if !f.s.clock().Equal(start) {
		t.Fatal("clock moved")
	}
}
