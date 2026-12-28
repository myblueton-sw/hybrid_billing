package server

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortalCSV(t *testing.T) {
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
	doc := &grant.Documents[0]
	doc.Invoice.Lines[0].Service = "=SUM(1,2)"
	save := func() {
		raw, err := json.Marshal([]portalGrant{grant})
		f.must(err)
		f.must(os.WriteFile(path, raw, 0600))
	}
	call := func(a actor, key string) reply {
		method, route, body := "GET", "invoices", ""
		if key != "" {
			method, route, body = "POST", "invoice-csv", `"`+key+`"`
		}
		return f.do(method, "/api/v1/portal/"+route, body, func(r *http.Request) {
			r.AddCookie(a.cookie)
			r.Header.Set(csrfHeader, a.csrf)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Content-Type", "application/json")
		})
	}
	save()
	page := call(member, "")
	if page.status != 200 || len(page.body["csv_documents"].(map[string]any)) != 0 {
		t.Fatal("read-only")
	}
	doc.DownloadPermission, doc.DownloadFormat, doc.DownloadRevision = "document.download", "csv", "rev-1"
	save()
	keys := call(member, "").body["csv_documents"].(map[string]any)
	key := keys[doc.Invoice.Number].(string)
	noCSRF := member
	noCSRF.csrf = ""
	if len(keys) != 1 || call(admin, key).status != 404 || call(noCSRF, key).status != 403 {
		t.Fatal("boundary")
	}
	got := call(member, key)
	if got.status != 200 || got.header.Get("Cache-Control") != "no-store" || !strings.HasPrefix(got.header.Get("Content-Type"), "text/csv") {
		t.Fatal("download", got.status)
	}
	rows, err := csv.NewReader(strings.NewReader(got.raw)).ReadAll()
	f.must(err)
	if len(rows) != 6 || rows[1][9] != "'=SUM(1,2)" || rows[5][10] != doc.Invoice.Total || strings.Contains(got.raw, grant.Documents[1].Invoice.Number) {
		t.Fatal("csv")
	}
	for _, field := range []*string{&doc.DownloadPermission, &doc.DownloadRevision, &doc.DownloadFormat, &doc.Invoice.Issuer, &grant.Customer, &grant.MembershipVersion, &doc.Release} {
		old := *field
		*field = "changed"
		save()
		if call(member, key).status != 404 {
			t.Fatal("stale key")
		}
		*field = old
	}
	grant.Documents[1].Invoice.Period = doc.Invoice.Period
	doc.Replaces = grant.Documents[1].Invoice.Number
	save()
	if call(member, key).status != 404 || call(member, "").status != 200 {
		t.Fatal("changed lineage")
	}
	grant.Documents[1].Invoice.Issued = doc.Invoice.Issued
	grant.Documents[1].Replaces = doc.Invoice.Number
	save()
	if call(member, "").status != 404 {
		t.Fatal("cycle")
	}
}
