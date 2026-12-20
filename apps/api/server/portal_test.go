package server

import (
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortalPublication(t *testing.T) {
	path := filepath.Join(t.TempDir(), "published.json")
	load := func(want bool, gs ...portalGrant) {
		t.Helper()
		raw, err := json.Marshal(gs)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		_, ok := readPortalGrant(path, SampleWorkspace, SampleMember, 1, start)
		if ok != want {
			t.Fatalf("publication allowed %v", ok)
		}
	}
	grant := demoPortalGrant(start)
	load(true, grant)
	load(false, grant, grant)
	for _, change := range []func(*portalGrant){
		func(g *portalGrant) { g.Workspace = "other" },
		func(g *portalGrant) { g.User = "other" },
		func(g *portalGrant) { g.MembershipVersion = "2" },
		func(g *portalGrant) { g.Permission = "revoked" },
		func(g *portalGrant) { g.Until = start },
		func(g *portalGrant) { g.From = start.Add(time.Second) },
		func(g *portalGrant) { g.Documents[0].Workspace = "other" },
		func(g *portalGrant) { g.Documents[0].Customer = "other" },
		func(g *portalGrant) { g.Documents[0].Release = "pending" },
		func(g *portalGrant) { g.Documents[0].State = "approved" },
		func(g *portalGrant) { g.Documents[0].Invoice.Number = g.Documents[1].Invoice.Number },
		func(g *portalGrant) { g.Documents[0].Invoice.Total = "1100.000000000000000001" },
		func(g *portalGrant) { g.Documents[0].Invoice.Lines[0].Amount = "1e2" },
	} {
		altered := demoPortalGrant(start)
		change(&altered)
		load(false, altered)
	}
	raw, _ := json.Marshal([]portalGrant{grant})
	for _, invalid := range []string{string(raw) + "[]", strings.Replace(string(raw), "{", `{"User":"tampered",`, 1), strings.Replace(string(raw), "{", `{"cost":12,`, 1)} {
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, ok := readPortalGrant(path, SampleWorkspace, SampleMember, 1, start); ok {
			t.Fatal("malformed publication")
		}
	}
}

func TestPortalSession(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.PortalPublication = "@sample"
	f = f.demoReady()
	var member, admin actor
	for _, account := range f.s.demo {
		switch account.Login {
		case MemberLogin:
			member = f.signedIn(account.Login, account.Password)
		case AdminLogin:
			admin = f.signedIn(account.Login, account.Password)
		}
	}
	get := func(a actor, query string) reply {
		return f.do("GET", "/api/v1/portal/invoices"+query, "", func(r *http.Request) {
			if a.cookie != nil {
				r.AddCookie(a.cookie)
			}
			r.Header.Set(csrfHeader, a.csrf)
			r.Header.Set(clientHeader, ConsoleClient)
		})
	}
	if get(member, "").status != 404 {
		t.Fatal("requires pinned replay")
	}
	f.s.cfg.replay = &demoload.Replay{}
	got := get(member, "")
	if got.status != 200 || got.header.Get("Cache-Control") != "no-store" || len(got.body["invoices"].([]any)) != 0 || got.body["statement"] != nil || got.body["demo"] != true {
		t.Fatalf("portal status %d", got.status)
	}
	raw, _ := json.Marshal(got.body)
	for _, forbidden := range []string{"Workspace", "Customer", "MembershipVersion", "Permission", "sample-member", "margin", "cost"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatal("private field", forbidden)
		}
	}
	if get(admin, "").status != 404 || get(member, "?customer=other").status != 404 || get(actor{}, "").status != 401 || get(actor{cookie: member.cookie}, "").status != 403 {
		t.Fatal("scope or session checks")
	}
	f.s.cfg.PortalPublication = ""
	if get(member, "").status != 404 {
		t.Fatal("stale grant")
	}
}

func demoPortalGrant(now time.Time) portalGrant {
	grant := portalGrant{Workspace: SampleWorkspace, User: SampleMember, MembershipVersion: "1", Customer: "demo-northwind", Recipient: "Northwind Studio", Permission: "document.read", From: now.Add(-time.Hour), Until: now.Add(time.Hour)}
	for _, v := range []portalInvoice{
		{Number: "DEMO-2025-10", Issuer: "Example Cloud Services", Period: "2025-10", Issued: "2025-11-03", Currency: "USD", Lines: []portalLine{{"Amazon EC2", "684.50"}, {"Amazon RDS", "246.75"}, {"Amazon S3", "68.75"}}, Tax: "100.00", Total: "1100.00"},
		{Number: "DEMO-2025-09", Issuer: "Example Cloud Services", Period: "2025-09", Issued: "2025-10-03", Currency: "USD", Lines: []portalLine{{"Amazon EC2", "605.50"}, {"Amazon RDS", "234.50"}, {"Amazon S3", "60.00"}}, Tax: "90.00", Total: "990.00"},
	} {
		grant.Documents = append(grant.Documents, portalRelease{Workspace: grant.Workspace, Customer: grant.Customer, State: "issued", Release: "released", Invoice: v})
	}
	return grant
}

func TestReplayPortalMembers(t *testing.T) {
	path := os.Getenv("HB_FOCUS_REPLAY_TEST")
	if path == "" {
		t.Skip("requires pinned replay")
	}
	f := setupDemoWithReplay(t, SeedSample, true, path)
	f.s.cfg.PortalPublication = "@sample"
	f = f.demoReady()
	defer f.s.Close()
	expected := map[string]string{MemberLogin: "Demo Media Group", "fintech@example.invalid": "Demo Fintech Ltd.", "north@example.invalid": "North Holdings", "retail@example.invalid": "Demo Retail Co."}
	for _, account := range f.s.demo {
		name, ok := expected[account.Login]
		if !ok && account.Login != AdminLogin {
			continue
		}
		a := f.signedIn(account.Login, account.Password)
		get := func(q string) reply {
			return f.do("GET", "/api/v1/portal/invoices"+q, "", func(r *http.Request) {
				r.AddCookie(a.cookie)
				r.Header.Set(csrfHeader, a.csrf)
				r.Header.Set(clientHeader, ConsoleClient)
			})
		}
		if get("?customer=demo-media").status != 404 {
			t.Fatal("accepted a client-selected customer")
		}
		got := get("")
		if !ok {
			if got.status != 404 {
				t.Fatal("operator in portal")
			}
			continue
		}
		items, valid := got.body["invoices"].([]any)
		if got.status != 200 || got.body["recipient"] != name || !valid || len(items) != 0 {
			t.Fatal("unexpected recipient", name, got.status)
		}
		delete(expected, account.Login)
	}
	if len(expected) != 0 {
		t.Fatal("missing members")
	}
}
