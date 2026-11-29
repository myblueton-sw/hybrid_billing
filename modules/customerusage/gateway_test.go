package customerusage

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	ca "github.com/myblueton-sw/hybrid_billing/modules/customeraccess"
	"github.com/myblueton-sw/hybrid_billing/modules/customeraccess/identityadmit"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

func TestBridgeHelper(t *testing.T) {
	if len(os.Args) < 4 || os.Args[len(os.Args)-3] != "usage-helper" {
		return
	}
	mode, marker := os.Args[len(os.Args)-2], os.Args[len(os.Args)-1]
	input := bufio.NewReader(os.Stdin)
	line, _ := input.ReadBytes('\n')
	var req struct {
		Profile string
		Limit   int
		Mode    string
	}
	if json.Unmarshal(line, &req) != nil {
		os.Exit(2)
	}
	var p Profile
	if json.Unmarshal([]byte(req.Profile), &p) != nil {
		os.Exit(2)
	}
	if mode == "oversized" {
		fmt.Println(strings.Repeat("x", 5000))
		os.Exit(0)
	}
	if mode == "malformed" {
		fmt.Println("not-json")
		os.Exit(0)
	}
	if mode == "timeout" {
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
	if mode == "paused" {
		os.WriteFile(marker, []byte("started"), 0600)
		for {
			if _, err := os.Stat(marker + "-release"); err == nil {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	digest := sha256.Sum256([]byte(req.Profile))
	values := map[string]string{"service": "Compute", "quantity": "0.000000000000000000", "unit": "hours", "usage_start": "2026-08-01T00:00:00+00:00", "usage_end": "2026-08-02T00:00:00+00:00", "measurement_state": "source-reported"}
	if mode == "changed" {
		values["quantity"] = "1.000000000000000000"
	}
	if mode == "formula" {
		values["service"] = "=HYPERLINK(\"https://example.invalid\")"
	}
	row := ca.Row{Scope: ca.Scope{CompanyID: p.CompanyID, TenantID: p.TenantID}, ID: strings.Repeat("b", 64), Values: values}
	if mode == "foreign" {
		row.Scope.CompanyID = "foreign"
	}
	if mode == "hidden" {
		row.Values["cost"] = "private"
	}
	revision := hex.EncodeToString(digest[:])
	if mode == "revision" {
		revision = "wrong"
	}
	response := map[string]any{"status": "ready", "revision": revision, "rows": []ca.Row{row}}
	if req.Mode == "export" && mode != "page-marker" {
		response["selection"] = "complete-supported-selection"
		response["row_count"] = 1
	}
	if mode == "wrong-count" {
		response["row_count"] = 2
	}
	json.NewEncoder(os.Stdout).Encode(response)
	if mode == "dead" {
		os.Exit(0)
	}
	line, _ = input.ReadBytes('\n')
	if string(line) != "release\n" {
		os.Exit(2)
	}
	if mode == "bad-ack" {
		fmt.Println(`{"status":"wrong"}`)
		os.Exit(0)
	}
	fmt.Println(`{"status":"released"}`)
	if mode == "trailing" {
		fmt.Println("private trailing")
	}
	if mode == "exit-failure" {
		os.Exit(2)
	}
	os.Exit(0)
}

type usageIdentityKey struct{}

type usageWorld struct {
	t       *testing.T
	reg     *identity.Registry
	binding *identityadmit.Binding
	store   *ca.Store
	grants  []ca.Grant
	mu      sync.Mutex
	answers map[string]identity.Answer
	count   int
}

var usageOperator = identity.Operator{Reference: "synthetic-operator", Reason: "synthetic-reason"}

func usageVerifier(label string) identity.Verifier {
	return identity.Verifier(sha256.Sum256([]byte("synthetic-secret-" + label)))
}

func usageTriple(subject string) identity.Triple {
	return identity.Triple{Connection: "synthetic-connection", Issuer: "https://issuer.invalid", Subject: subject}
}

func newUsageWorld(t *testing.T, p Profile) *usageWorld {
	t.Helper()
	limits := identity.Limits{BootstrapValidity: time.Hour, InvitationValidity: 72 * time.Hour, CredentialValidity: 720 * time.Hour,
		SessionIdle: 30 * time.Minute, SessionAbsolute: 8 * time.Hour, Reauthentication: 5 * time.Minute,
		Attempts: 3, PendingInvitations: 100, SessionsPerUser: 100, CredentialsPerServiceUser: 2, PageSize: 100}
	reg, err := identity.New(p.Installation, limits, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	w := &usageWorld{t: t, reg: reg, binding: identityadmit.New(reg), answers: map[string]identity.Answer{}}
	w.must(reg.Installation().ArmBootstrap(usageVerifier("boot"), identity.Validity{NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(50 * time.Minute)}, "w1"))
	w.must(reg.Boundary().Bootstrap(usageVerifier("boot"), "root", usageTriple("root"), ""))
	w.store, err = ca.NewStore(p.Installation, "w1", Fields(), time.Now, w.binding.Source())
	w.must(err)
	_, err = w.store.PutCompany(ca.Company{ID: p.CompanyID, Active: true}, 0)
	w.must(err)
	_, err = w.store.PutTenant(ca.Tenant{ID: p.TenantID, CompanyID: p.CompanyID, Active: true}, 0)
	w.must(err)
	w.grants = []ca.Grant{{Scope: ca.Scope{CompanyID: p.CompanyID, TenantID: p.TenantID}, Action: ca.UsageRead, Fields: Fields(), ExpiresAt: time.Now().Add(time.Hour)}}
	w.member("subject")
	_, err = w.store.PutGrants("subject", w.grants, 0)
	w.must(err)
	return w
}

func (w *usageWorld) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *usageWorld) login(id string) identity.Verifier {
	w.t.Helper()
	w.count++
	verifier := usageVerifier(fmt.Sprintf("session-%s-%d", id, w.count))
	w.must(w.reg.Boundary().OpenSession(usageTriple(id), verifier, 30*time.Minute, 8*time.Hour))
	return verifier
}

func (w *usageWorld) member(id string) {
	w.t.Helper()
	w.must(w.reg.Installation().CreateUser(usageOperator, id, usageTriple(id), ""))
	w.count++
	invitation := fmt.Sprintf("invitation-%d", w.count)
	w.must(w.reg.Workspace().Invite(w.login("root"), "w1", invitation, identity.Member, usageVerifier(invitation), identity.Validity{NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(48 * time.Hour)}, id))
	w.must(w.reg.Workspace().Accept("w1", invitation, usageVerifier(invitation), w.login(id)))
	answer, err := w.reg.Boundary().Access(w.login(id), "w1")
	w.must(err)
	w.mu.Lock()
	w.answers[id] = answer
	w.mu.Unlock()
}

func (w *usageWorld) admit(ctx context.Context) (ca.Admitted, error) {
	id := "subject"
	if value, ok := ctx.Value(usageIdentityKey{}).(string); ok {
		id = value
	}
	w.mu.Lock()
	answer := w.answers[id]
	w.mu.Unlock()
	return w.binding.Admit(answer)
}

func as(id string) context.Context {
	return context.WithValue(context.Background(), usageIdentityKey{}, id)
}

func testProfile() Profile {
	return Profile{Kind: "source-usage-v1", Installation: "00000000-0000-0000-0000-000000000002", Source: "synthetic", Actor: "reader-synthetic", CompanyID: "company-a", TenantID: "00000000-0000-0000-0000-000000000001", Snapshot: strings.Repeat("a", 64), Start: "2026-08-01T00:00:00Z", End: "2026-09-01T00:00:00Z", Grain: "month", Services: map[string]string{"source": "Compute"}, Units: map[string]string{"source": "hours"}}
}

func testGateway(t *testing.T, mode string, timeout time.Duration) (*Gateway, *usageWorld, ca.Selection, string) {
	t.Helper()
	p := testProfile()
	w := newUsageWorld(t, p)
	scope := ca.Scope{CompanyID: p.CompanyID, TenantID: p.TenantID}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "marker")
	g, err := NewGateway(w.admit, w.store, []string{executable, "-test.run=^TestBridgeHelper$", "usage-helper", mode, marker}, p, Budget{Rows: 10, Bytes: 4096, Timeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	p.Services["source"] = "mutated"
	if g.profile.Services["source"] != "Compute" {
		t.Fatal("profile aliased")
	}
	return g, w, ca.Selection{Scopes: []ca.Scope{scope}, Fields: Fields(), Limit: 2}, marker
}

func TestSuccessfulHeldBridge(t *testing.T) {
	g, _, request, _ := testGateway(t, "ok", 5*time.Second)
	page, err := g.Query(context.Background(), request)
	if err != nil || page == nil || len(page.Rows) != 1 {
		t.Fatalf("page=%v err=%v", page, err)
	}
	if page.Rows[0].Values["quantity"] != "0.000000000000000000" || page.AmountBasis != "usage-only" || page.Currency != "not-applicable" || page.ProfileRevision != g.revision || page.Snapshot != g.profile.Snapshot {
		t.Fatal("wrong result basis")
	}
}

func TestBridgeFailuresReturnNoPage(t *testing.T) {
	for _, mode := range []string{"oversized", "malformed", "foreign", "hidden", "revision", "dead", "bad-ack", "trailing", "exit-failure", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			timeout := 5 * time.Second
			if mode == "timeout" {
				timeout = 100 * time.Millisecond
			}
			g, _, request, _ := testGateway(t, mode, timeout)
			page, err := g.Query(context.Background(), request)
			if page != nil || err == nil {
				t.Fatalf("page=%v err=%v", page, err)
			}
		})
	}
}

func TestRevocationWhileBridgeIsPaused(t *testing.T) {
	g, w, request, marker := testGateway(t, "paused", 5*time.Second)
	type result struct {
		page *Page
		err  error
	}
	done := make(chan result, 1)
	go func() { p, e := g.Query(context.Background(), request); done <- result{p, e} }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not start")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := w.store.PutGrants("subject", nil, 1); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker+"-release", []byte("release"), 0600); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.page != nil || r.err != ca.ErrDenied {
		t.Fatalf("page=%v err=%v", r.page, r.err)
	}
}

func TestCallerCannotChooseSourceOrHiddenField(t *testing.T) {
	g, _, request, _ := testGateway(t, "timeout", time.Second)
	request.Fields = []string{"cost"}
	if p, e := g.Query(context.Background(), request); p != nil || e != ca.ErrDenied {
		t.Fatal("hidden field allowed")
	}
	request.Fields = Fields()
	request.Scopes[0].TenantID = "foreign"
	if p, e := g.Query(context.Background(), request); p != nil || e != ca.ErrDenied {
		t.Fatal("foreign scope allowed")
	}
	request.Scopes[0].TenantID = g.profile.TenantID
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if p, e := g.Query(ctx, request); p != nil || e != context.Canceled {
		t.Fatal("cancelled request allowed")
	}
}
