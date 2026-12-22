package identity

import "testing"

func TestLoginMemberships(t *testing.T) {
	f := setup(t)
	f.user("ann")
	f.seed("w2", "adm2")
	f.must(f.w.Invite(f.login("adm2"), "w2", "j", Member, v("j"), f.window(), "ann"))
	h := f.r.Subjects()
	if m, _ := h.LoginMemberships("ann", "w2", "j", v("wrong")); len(m) != 0 {
		t.Fatal("wrong invitation proof")
	}
	if m, _ := h.LoginMemberships("ann", "w2", "j", v("j")); m["w2"] != Member {
		t.Fatal("live invitation")
	}
	f.must(f.w.Accept("w2", "j", v("j"), f.login("ann")))
	f.must(f.w.Invite(f.login("root"), "w1", "k", Member, v("k"), f.window(), "ann"))
	f.must(f.w.Accept("w1", "k", v("k"), f.login("ann")))
	if m, _ := h.LoginMemberships("ann", "", "", Verifier{}); len(m) != 2 || m["w1"] != Member || m["w2"] != Member {
		t.Fatal("missing membership")
	}
	f.r.memberships["w2"]["ann"].until = start
	if m, _ := h.LoginMemberships("ann", "", "", Verifier{}); len(m) != 1 || m["w1"] != Member {
		t.Fatal("expired role")
	}
}
