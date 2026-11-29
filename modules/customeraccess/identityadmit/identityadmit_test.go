package identityadmit_test

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
	"time"

	ca "github.com/myblueton-sw/hybrid_billing/modules/customeraccess"
	"github.com/myblueton-sw/hybrid_billing/modules/customeraccess/identityadmit"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

var (
	start    = time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	operator = identity.Operator{Reference: "synthetic-operator", Reason: "synthetic-reason"}
	limits   = identity.Limits{BootstrapValidity: time.Hour, InvitationValidity: 72 * time.Hour, CredentialValidity: 720 * time.Hour,
		SessionIdle: 30 * time.Minute, SessionAbsolute: 8 * time.Hour, Reauthentication: 5 * time.Minute,
		Attempts: 3, PendingInvitations: 1000, SessionsPerUser: 1000, CredentialsPerServiceUser: 10, PageSize: 100}
	scope = ca.Scope{CompanyID: "company-a", TenantID: "tenant-a"}
)

type world struct {
	t       *testing.T
	reg     *identity.Registry
	in      *identity.Installation
	b       *identity.Boundary
	w       *identity.Workspace
	binding *identityadmit.Binding
	store   *ca.Store
	count   *int
}

func v(label string) identity.Verifier {
	return identity.Verifier(sha256.Sum256([]byte("synthetic-secret-" + label)))
}

func triple(subject string) identity.Triple {
	return identity.Triple{Connection: "synthetic-connection", Issuer: "https://issuer.invalid", Subject: subject}
}

func registry(t *testing.T) *identity.Registry {
	t.Helper()
	reg, err := identity.New("synthetic-installation", limits, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Installation().ArmBootstrap(v("boot"), identity.Validity{NotBefore: start, NotAfter: start.Add(time.Hour)}, "w1"); err != nil {
		t.Fatal(err)
	}
	if err := reg.Boundary().Bootstrap(v("boot"), "root", triple("root"), ""); err != nil {
		t.Fatal(err)
	}
	return reg
}

func setup(t *testing.T) world {
	t.Helper()
	reg := registry(t)
	count := 0
	f := world{t: t, reg: reg, in: reg.Installation(), b: reg.Boundary(), w: reg.Workspace(), binding: identityadmit.New(reg), count: &count}
	store, err := ca.NewStore("synthetic-installation", "w1", []string{"amount"}, func() time.Time { return start }, f.binding.Source())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutCompany(ca.Company{ID: scope.CompanyID, Active: true}, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PutTenant(ca.Tenant{ID: scope.TenantID, CompanyID: scope.CompanyID, Active: true}, 0); err != nil {
		t.Fatal(err)
	}
	f.store = store
	f.member("ann")
	f.grant("ann")
	return f
}

func (f world) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

func (f world) login(id string) identity.Verifier {
	f.t.Helper()
	*f.count++
	verifier := v(fmt.Sprintf("session-%s-%d", id, *f.count))
	f.must(f.b.OpenSession(triple(id), verifier, 30*time.Minute, 8*time.Hour))
	return verifier
}

func (f world) member(id string) {
	f.t.Helper()
	f.must(f.in.CreateUser(operator, id, triple(id), ""))
	*f.count++
	invitation := fmt.Sprintf("invitation-%d", *f.count)
	f.must(f.w.Invite(f.login("root"), "w1", invitation, identity.Member, v(invitation), identity.Validity{NotBefore: start, NotAfter: start.Add(48 * time.Hour)}, id))
	f.must(f.w.Accept("w1", invitation, v(invitation), f.login(id)))
}

func (f world) grant(id string) {
	f.t.Helper()
	if _, err := f.store.PutGrants(id, []ca.Grant{{Scope: scope, Action: ca.UsageRead, Fields: []string{"amount"}, ExpiresAt: start.Add(time.Hour)}}, 0); err != nil {
		f.t.Fatal(err)
	}
}

func (f world) answer(id string) (identity.Answer, identity.Verifier) {
	f.t.Helper()
	verifier := f.login(id)
	answer, err := f.b.Access(verifier, "w1")
	f.must(err)
	return answer, verifier
}

func (f world) version(id string) uint64 {
	f.t.Helper()
	members, err := f.w.Members(f.login("root"), "w1", "", 100)
	f.must(err)
	for _, found := range members {
		if found.User == id {
			return found.Version
		}
	}
	f.t.Fatalf("no member %s", id)
	return 0
}

func (f world) service(admit ca.AdmitFunc) *ca.Service {
	f.t.Helper()
	s, err := ca.NewService(admit, f.store, func(_ context.Context, selection ca.Selection) ([]ca.Row, error) {
		return []ca.Row{{Scope: scope, ID: "row-1", Values: map[string]string{"amount": "1.00"}}}, nil
	}, ca.Limits{MaxRows: 10, MaxScopes: 1, MaxFields: 1})
	f.must(err)
	return s
}

func request() ca.Selection {
	return ca.Selection{Scopes: []ca.Scope{scope}, Fields: []string{"amount"}, Limit: 10}
}

func (f world) holding(admitted ca.Admitted) ca.AdmitFunc {
	return func(context.Context) (ca.Admitted, error) { return admitted, nil }
}

func (f world) fresh(answer identity.Answer) ca.AdmitFunc {
	return func(context.Context) (ca.Admitted, error) { return f.binding.Admit(answer) }
}

func TestAnAdmittedMemberReads(t *testing.T) {
	f := setup(t)
	answer, _ := f.answer("ann")
	admitted, err := f.binding.Admit(answer)
	f.must(err)
	if admitted.Installation() != "synthetic-installation" || admitted.Workspace() != "w1" || admitted.Subject() != "ann" || admitted.Epoch() != answer.Epoch() || !admitted.ValidUntil().Equal(answer.NotAfter()) {
		t.Fatalf("admitted fields: %+v", admitted)
	}
	rows, err := f.service(f.fresh(answer)).Query(context.Background(), request())
	if err != nil || len(rows) != 1 || rows[0].Values["amount"] != "1.00" {
		t.Fatalf("rows=%v error=%v", rows, err)
	}
	f.member("bob")
	bob, _ := f.answer("bob")
	if rows, err := f.service(f.fresh(bob)).Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
		t.Fatalf("an ungranted member read: %v %v", rows, err)
	}
}

func TestTheSameAnswerIsDeniedAfterIdentityChanges(t *testing.T) {
	cases := map[string]func(world, identity.Verifier){
		"suspension": func(f world, _ identity.Verifier) { f.must(f.in.SuspendUser(operator, "ann", 1)) },
		"departure":  func(f world, _ identity.Verifier) { f.must(f.in.DepartUser(operator, "ann", 1)) },
		"membership removal": func(f world, _ identity.Verifier) {
			f.must(f.w.RemoveMembership(f.login("root"), "w1", "ann", f.version("ann")))
		},
		"membership suspension": func(f world, _ identity.Verifier) {
			f.must(f.w.SuspendMembership(f.login("root"), "w1", "ann", f.version("ann")))
		},
		"session ended": func(f world, session identity.Verifier) { f.must(f.b.EndSession(session)) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			answer, session := f.answer("ann")
			admitted, err := f.binding.Admit(answer)
			f.must(err)
			held := f.service(f.holding(admitted))
			if rows, err := held.Query(context.Background(), request()); err != nil || len(rows) != 1 {
				t.Fatalf("before the change: %v %v", rows, err)
			}
			change(f, session)
			if rows, err := held.Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
				t.Fatalf("held admission: %v %v", rows, err)
			}
			if rows, err := f.service(f.fresh(answer)).Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
				t.Fatalf("readmitted answer: %v %v", rows, err)
			}
			if _, err := f.binding.Admit(answer); err != ca.ErrDenied {
				t.Fatalf("admission: %v", err)
			}
		})
	}
}

func TestAChangeDuringTheReadDenies(t *testing.T) {
	f := setup(t)
	answer, session := f.answer("ann")
	s, err := ca.NewService(f.fresh(answer), f.store, func(context.Context, ca.Selection) ([]ca.Row, error) {
		f.must(f.b.EndSession(session))
		return []ca.Row{{Scope: scope, ID: "row-1", Values: map[string]string{"amount": "1.00"}}}, nil
	}, ca.Limits{MaxRows: 10, MaxScopes: 1, MaxFields: 1})
	f.must(err)
	if rows, err := s.Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
		t.Fatalf("a revoked session read: %v %v", rows, err)
	}
}

func TestServicesAreRefused(t *testing.T) {
	f := setup(t)
	f.must(f.w.CreateServiceUser(f.login("root"), "w1", "svc", "ann"))
	f.must(f.w.AddCredential(f.login("root"), "w1", "svc", "c1", v("c1"), identity.Validity{NotBefore: start, NotAfter: start.Add(time.Hour)}))
	answer, err := f.b.AccessByCredential("c1", v("c1"))
	f.must(err)
	if f.b.Recheck(answer) != nil {
		t.Fatal("the service answer is not current")
	}
	if _, err := f.binding.Admit(answer); err != ca.ErrDenied {
		t.Fatalf("service admission: %v", err)
	}
	if _, err := f.store.PutGrants("svc", []ca.Grant{{Scope: scope, Action: ca.UsageRead, Fields: []string{"amount"}, ExpiresAt: start.Add(time.Hour)}}, 0); err != ca.ErrInvalidPolicy {
		t.Fatalf("service grant: %v", err)
	}
}

func TestAnAnswerFromAForeignRegistryIsDenied(t *testing.T) {
	f := setup(t)
	foreign := registry(t)
	other := world{t: t, reg: foreign, in: foreign.Installation(), b: foreign.Boundary(), w: foreign.Workspace(), binding: identityadmit.New(foreign), count: f.count}
	other.member("ann")
	answer, _ := other.answer("ann")
	home, _ := f.answer("ann")
	if answer.Installation() != home.Installation() || answer.User() != home.User() || answer.Epoch() != home.Epoch() || answer.Workspace() != home.Workspace() {
		t.Fatal("the foreign answer does not match")
	}
	admitted, err := other.binding.Admit(answer)
	f.must(err)
	if rows, err := f.service(f.holding(admitted)).Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
		t.Fatalf("foreign binding admission: %v %v", rows, err)
	}
	if rows, err := f.service(f.fresh(answer)).Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
		t.Fatalf("foreign answer through the home binding: %v %v", rows, err)
	}
	second := identityadmit.New(f.reg)
	admitted, err = second.Admit(home)
	f.must(err)
	if rows, err := f.service(f.holding(admitted)).Query(context.Background(), request()); rows != nil || err != ca.ErrDenied {
		t.Fatalf("a second binding of the same registry: %v %v", rows, err)
	}
}

func TestTheSourceMapsKindAndState(t *testing.T) {
	f := setup(t)
	f.member("bob")
	f.member("cat")
	f.must(f.w.CreateServiceUser(f.login("root"), "w1", "svc", "ann"))
	f.must(f.in.SuspendUser(operator, "bob", 1))
	f.must(f.in.DepartUser(operator, "cat", 1))
	source := f.binding.Source()
	for id, want := range map[string]struct {
		kind   string
		active bool
		epoch  uint64
	}{"root": {"human", true, 1}, "ann": {"human", true, 1}, "bob": {"human", false, 2}, "cat": {"human", false, 2}, "svc": {"service", true, 1}} {
		kind, active, epoch, found := source.Subject(id)
		if !found || kind != want.kind || active != want.active || epoch != want.epoch {
			t.Errorf("%s: %s %v %d %v; want %+v", id, kind, active, epoch, found, want)
		}
	}
	if kind, active, epoch, found := source.Subject("nobody"); found || kind != "" || active || epoch != 0 {
		t.Errorf("an unknown user: %s %v %d %v", kind, active, epoch, found)
	}
	if joined, member := source.Member("w1", "ann"); !member || joined == 0 {
		t.Errorf("membership: %d %v", joined, member)
	}
	if _, member := source.Member("w1", "bob"); member {
		t.Error("a suspended user is a member")
	}
	if source.Generation() != f.reg.Subjects().Generation() || source.Generation() == 0 {
		t.Errorf("generation: %d", source.Generation())
	}
	if !source.Key().Valid() || source.Key() == identityadmit.New(f.reg).Source().Key() {
		t.Error("bindings share a key")
	}
}

func TestAnUnboundBindingFailsClosed(t *testing.T) {
	if identityadmit.New(nil) != nil || identityadmit.New(&identity.Registry{}) != nil {
		t.Fatal("a binding without a registry")
	}
	var none *identityadmit.Binding
	if none.Source() != nil {
		t.Fatal("a source without a registry")
	}
	if _, err := none.Admit(identity.Answer{}); err != ca.ErrUnavailable {
		t.Fatalf("admission without a registry: %v", err)
	}
	f := setup(t)
	if _, err := f.binding.Admit(identity.Answer{}); err != ca.ErrDenied {
		t.Fatalf("the zero answer: %v", err)
	}
}

type wrapped struct {
	ca.SubjectSource
}

func (wrapped) Subject(string) (string, bool, uint64, bool) { return "human", true, 1, true }

func TestAWrappedSourceIsRefusedByTheStore(t *testing.T) {
	reg := registry(t)
	binding := identityadmit.New(reg)
	if _, err := ca.NewStore("synthetic-installation", "w1", []string{"amount"}, func() time.Time { return start }, wrapped{binding.Source()}); err != ca.ErrInvalidPolicy {
		t.Fatalf("a source wrapped around a real binding was accepted: %v", err)
	}
	if _, err := ca.NewStore("synthetic-installation", "w1", []string{"amount"}, func() time.Time { return start }, binding.Source()); err != nil {
		t.Fatal(err)
	}
}
