package server

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

type countryInvoices struct {
	now     time.Time
	grant   portalGrant
	Issued  []portalInvoice
	Blocked []string
}

func countryAmount(n int64, scale int) string {
	denominator := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
	return new(big.Rat).SetFrac(big.NewInt(n), denominator).FloatString(scale)
}

func TestCountryPortalBrowser(t *testing.T) {
	cases := countryInvoices{now: start, grant: demoPortalGrant(start)}
	cases.grant.Documents = nil
	cases.grant.Customer = "sample-le-north"
	runCountryScenarios(t, &cases)
	if t.Failed() || len(cases.Issued) != 12 || len(cases.Blocked) != 40 {
		t.Fatal("unexpected publication matrix")
	}
	f := setupDemo(t, SeedSample, true)
	f.s.cfg.PortalPublication = "@sample"
	f = f.demoReady()
	defer f.s.Close()
	path := filepath.Join(t.TempDir(), "published.json")
	f.s.cfg.PortalPublication = path
	g := cases.grant
	save := func() { raw, err := json.Marshal([]portalGrant{g}); f.must(err); f.must(os.WriteFile(path, raw, 0600)) }
	save()
	if _, ok := readPortalGrant(path, "foreign", SampleMember, 1, f.s.clock()); ok {
		t.Fatal("foreign workspace")
	}
	var memberPassword string
	var admin actor
	for _, account := range f.s.demo {
		if account.Login == AdminLogin {
			admin = f.signedIn(account.Login, account.Password)
		}
		if account.Login == MemberLogin {
			memberPassword = account.Password
		}
	}
	if memberPassword == "" {
		t.Fatal("missing synthetic member")
	}
	member := f.signedIn(MemberLogin, memberPassword)
	download := func(a actor, key string) int {
		return f.do("POST", "/api/v1/portal/invoice-csv", strconv.Quote(key), func(r *http.Request) {
			r.Header.Set(csrfHeader, a.csrf)
			r.Header.Set(clientHeader, ConsoleClient)
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(a.cookie)
		}).status
	}
	key := portalDownloadKey(g, g.Documents[0], "")
	if download(member, key) != 200 || download(admin, key) != 404 {
		t.Fatal("download role boundary")
	}
	unknown := g.Documents[0]
	unknown.Invoice.Number = cases.Blocked[0]
	if download(member, portalDownloadKey(g, unknown, "")) != 404 {
		t.Fatal("unpublished invoice")
	}
	workspace := g.Workspace
	g.Workspace = "foreign"
	save()
	if download(member, key) != 404 {
		t.Fatal("foreign publication")
	}
	g.Workspace = workspace
	save()
	if download(member, key) != 200 {
		t.Fatal("restored publication")
	}
	issuedRevision := g.Documents[0].DownloadRevision
	g.Documents[0].DownloadRevision = "rev-2"
	save()
	if download(member, key) != 404 || download(member, portalDownloadKey(g, g.Documents[0], "")) != 200 {
		t.Fatal("revision boundary")
	}
	rotatedKey := portalDownloadKey(g, g.Documents[0], "")
	g.Documents[0].DownloadRevision = issuedRevision
	save()
	if download(member, key) != 200 || download(member, rotatedKey) != 404 {
		t.Fatal("issued snapshot revision was not restored")
	}
	t.Run("Chromium", func(t *testing.T) {
		output := os.Getenv("HB_COUNTRY_QA_OUTPUT")
		if output == "" {
			t.Skip("isolated country browser configuration required")
		}
		runPortalBrowser(t, f, memberPassword, cases, "country-portal-qa.mjs")
	})
}

func runPortalBrowser(t *testing.T, f world, memberPassword string, cases countryInvoices, runner string) {
	runConsoleJourney(t, f, MemberLogin, memberPassword, cases, runner)
}

func TestERPGuideBrowser(t *testing.T) {
	if os.Getenv("HB_ERP_GUIDE_OUTPUT") == "" {
		t.Skip("explicit isolated browser configuration required")
	}
	f := setup(t, SeedSample).ready()
	f.setPassword(AdminLogin, pw)
	runConsoleJourney(t, f, AdminLogin, pw, countryInvoices{}, "erp-guide-qa.mjs")
}

func runConsoleJourney(t *testing.T, f world, login, password string, cases countryInvoices, runner string) {
	dist := "../../console/dist"
	if _, err := os.Stat(filepath.Join(dist, "index.html")); err != nil {
		t.Fatal("build the console first")
	}
	mux := http.NewServeMux()
	mux.Handle("/api/", f.h)
	mux.Handle("/", http.FileServer(http.Dir(dist)))
	server := httptest.NewUnstartedServer(mux)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	f.must(err)
	server.Listener.Close()
	server.Listener = listener
	hosts := f.s.hosts
	defer func() { f.s.hostMu.Lock(); f.s.hosts = hosts; f.s.hostMu.Unlock() }()
	f.must(f.s.Bind(listener.Addr()))
	f.s.origins["http://"+listener.Addr().String()] = true
	server.Start()
	defer server.Close()
	packet, err := json.Marshal(map[string]any{"url": server.URL, "login": login, "password": password, "cases": cases})
	f.must(err)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../../../tools/"+runner)
	cmd.Env = []string{}
	for _, key := range []string{"HOME", "PATH", "TMPDIR", "TEMP", "TMP", "SystemRoot", "HB_SETTINGS_BROWSER", "HB_SETTINGS_INPUT", "HB_SETTINGS_REVIEWER", "HB_PROJECTION_QA_PLAYWRIGHT", "HB_PROJECTION_QA_CHROMIUM", "HB_COUNTRY_QA_HEADED", "HB_COUNTRY_QA_OUTPUT", "HB_ERP_GUIDE_OUTPUT"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	cmd.Stdin = bytes.NewReader(packet)
	cmd.Stdout = os.Stdout
	if err := cmd.Run(); err != nil {
		t.Fatalf("country browser: %v", err)
	}
}

func TestCountryAmount(t *testing.T) {
	if countryAmount(-5, 2) != "-0.05" || countryAmount(-5, 0) != "-5" || countryAmount(100, 2) != "1.00" {
		t.Fatal("signed minor unit conversion")
	}
}
