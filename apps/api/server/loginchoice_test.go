package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"net/http"
	"testing"
)

func TestPasswordLoginDiscovery(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(AdminLogin, pw)
	pre := f.pre()
	login := func(name, secret string) reply {
		return f.auth("login", `{"login":"`+name+`","password":"`+secret+`"}`, pre)
	}
	bad := login(AdminLogin, "wrong")
	f.code(t, "bad credentials", bad, 401, string(commands.Unauthenticated))
	if bad.body["workspaces"] != nil || len(readCookies(bad.header)) != 0 {
		t.Fatal("information before authentication")
	}
	got := login(AdminLogin, pw)
	if got.status != 200 || got.body["workspace"] != SampleWorkspace || got.body["selection_token"] != nil {
		t.Fatal("single membership")
	}
	_, tok := f.created(f.as(AdminLogin), "choice@example.invalid", "member")
	if f.redeem(tok, pw).status != 204 || login("choice@example.invalid", pw).status != 200 {
		t.Fatal("first sign-in with pending invitation")
	}
}

func TestLoginChoiceBinding(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(AdminLogin, pw)
	pre := f.pre()
	user, epoch, _ := f.s.loginOptions(AdminLogin, f.s.clock())
	issue := func() string {
		c := f.s.issueChoice(loginChoice{login: AdminLogin, user: user, epoch: epoch, generation: f.s.dir.generations[AdminLogin], pre: pre.Value, at: f.s.clock(), spaces: []string{SampleWorkspace, "removed"}})
		return c.Token
	}
	choose := func(token, ws string, p *http.Cookie) reply {
		return f.auth("login", `{"selection_token":"`+token+`","workspace":"`+ws+`"}`, p)
	}
	deny := func(r reply) {
		t.Helper()
		if r.status != 401 || len(readCookies(r.header)) != 0 {
			t.Fatal("expected denial without cookie", r.status)
		}
	}
	token := issue()
	deny(choose(token, SampleWorkspace, f.pre()))
	if len(f.s.sessions.byID) != 0 {
		t.Fatal("premature session")
	}
	got := choose(token, SampleWorkspace, pre)
	if got.status != 200 || got.body["workspace"] != SampleWorkspace {
		t.Fatal("selection failed", got.status)
	}
	deny(choose(token, SampleWorkspace, pre))
	deny(choose(issue(), "removed", pre))
	deny(choose(issue(), "other", pre))
	token = issue()
	f.advance(choiceTTL)
	deny(choose(token, SampleWorkspace, pre))
	token = issue()
	f.s.dir.generations[AdminLogin]++
	deny(choose(token, SampleWorkspace, pre))
}

func TestNonbootSessionIsolation(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(AdminLogin, pw)
	got := f.auth("login", loginBodyFor(AdminLogin, pw), f.pre())
	cookie := readCookies(got.header)[0]
	f.s.bootWorkspace = "other"
	if f.session(cookie).status != 200 {
		t.Fatal("current session unavailable")
	}
	r, _ := http.NewRequest("GET", "/api/v1/identity/users", nil)
	r.AddCookie(cookie)
	if _, ok := f.s.lookup(r); ok {
		t.Fatal("operational lookup crossed workspace")
	}
}
