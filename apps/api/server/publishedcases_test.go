package server

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishedCasePermissions(t *testing.T) {
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.PortalPublication = "@sample"
	f = f.demoReady()
	defer f.s.Close()
	var member, admin actor
	for _, account := range f.s.demo {
		switch account.Login {
		case MemberLogin:
			member = f.signedIn(account.Login, account.Password)
		case AdminLogin:
			admin = f.signedIn(account.Login, account.Password)
		}
	}
	path := filepath.Join(t.TempDir(), "published.json")
	f.s.cfg.PortalPublication = path
	grant := demoPortalGrant(f.s.clock())
	save := func() {
		raw, err := json.Marshal([]portalGrant{grant})
		f.must(err)
		f.must(os.WriteFile(path, raw, 0600))
	}
	call := func(a actor, route string, c *portalCaseCommand) reply {
		method, body := "GET", ""
		if c != nil {
			method = "POST"
			raw, _ := json.Marshal(c)
			body = string(raw)
		}
		return f.do(method, "/api/v1/portal/"+route, body, func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(csrfHeader, a.csrf)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Content-Type", "application/json")
		})
	}
	save()
	if call(member, "cases", nil).status != 404 || call(admin, "cases/access", nil).status != 404 {
		t.Fatal("document.read escalation")
	}
	doc := &grant.Documents[0]
	doc.CasePermission = "case.write"
	doc.CaseOperators = []portalCaseOperator{{User: SampleAdmin, MembershipVersion: "1"}}
	save()
	got := call(member, "invoices", nil)
	tokens, ok := got.body["case_documents"].(map[string]any)
	if !ok || len(tokens) != 1 || tokens[doc.Invoice.Number] == nil {
		t.Fatal("token scope", got.status)
	}
	cmd := portalCaseCommand{ID: "52eb9027-cc03-4627-8278-4027bff3cdf8", Kind: "dispute", Topic: "amount", Document: tokens[doc.Invoice.Number].(string)}
	if got := call(member, "cases", &cmd); got.status != 200 {
		t.Fatal("open", got.status)
	}
	var queue struct {
		ExpiresMS int               `json:"expires_ms"`
		Rows      []json.RawMessage `json:"rows"`
	}
	got = call(admin, "cases", nil)
	f.must(json.Unmarshal([]byte(got.raw), &queue))
	if got.status != 200 || queue.ExpiresMS != 60000 || len(queue.Rows) != 1 {
		t.Fatal("operator", got.status, queue.ExpiresMS, len(queue.Rows))
	}
	reply := portalCaseCommand{ID: cmd.ID, Document: cmd.Document, Reply: "correction_review"}
	if call(member, "cases", &reply).status != 404 {
		t.Fatal("member answered")
	}
	if got := call(admin, "cases", &reply); got.status != 200 {
		t.Fatal("answer", got.status)
	}
	if got := call(member, "cases", nil); got.body["rows"].([]any)[0].(map[string]any)["Reply"] != "correction_review" {
		t.Fatal("missing reply")
	}
	doc.CaseOperators[0].MembershipVersion = "2"
	save()
	if call(admin, "cases", &reply).status != 404 {
		t.Fatal("stale assignment")
	}
	doc.CaseOperators[0].MembershipVersion = "1"
	doc.Invoice.Issuer = "replacement"
	save()
	if call(member, "cases", &cmd).status != 404 {
		t.Fatal("stale document")
	}
	doc.CasePermission = ""
	save()
	if call(member, "cases", nil).status != 404 || call(admin, "cases", nil).status != 404 {
		t.Fatal("revoked")
	}
}
