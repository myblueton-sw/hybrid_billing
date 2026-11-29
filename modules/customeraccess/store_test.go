package customeraccess_test

import (
	"context"
	"testing"
	"time"

	ca "github.com/myblueton-sw/hybrid_billing/modules/customeraccess"
)

func TestRemovedGrantsCannotBeResurrected(t *testing.T) {
	f := newFixture(t)
	f.source.change("subject-a", func(u *fakeUser) { u.epoch = 2 })
	s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) { return []ca.Row{rowA()}, nil })
	if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("old credential restored: %v %v", rows, err)
	}
	f.source.change("subject-a", func(u *fakeUser) { u.active = false })
	f.principal.Epoch = 2
	if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("disabled credential allowed: %v %v", rows, err)
	}
	f.source.change("subject-a", func(u *fakeUser) { u.active = true; u.epoch = 3 })
	if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("disabled credential restored: %v %v", rows, err)
	}
	f.principal.Epoch = 3
	if rows, err := s.Query(f.ctx(), f.request); err != nil || len(rows) != 1 {
		t.Fatalf("fresh credential: %v %v", rows, err)
	}
}

func TestInvalidUpdatesPreserveDataAndVersion(t *testing.T) {
	cases := map[string]func(*fixture){
		"unknown field":   func(f *fixture) { f.grants[0].Fields = []string{"private"} },
		"duplicate field": func(f *fixture) { f.grants[0].Fields = []string{"amount", "amount"} },
		"no fields":       func(f *fixture) { f.grants[0].Fields = nil },
		"unknown action":  func(f *fixture) { f.grants[0].Action = "admin" },
		"no expiry":       func(f *fixture) { f.grants[0].ExpiresAt = time.Time{} },
		"wrong company":   func(f *fixture) { f.grants[0].Scope.CompanyID = scopeB.CompanyID },
		"unknown tenant":  func(f *fixture) { f.grants[0].Scope.TenantID = "missing" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			change(f)
			if _, err := f.store.PutGrants("subject-a", f.grants, 1); err != ca.ErrInvalidPolicy {
				t.Fatalf("invalid update: %v", err)
			}
			s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) { return []ca.Row{rowA()}, nil })
			if rows, err := s.Query(f.ctx(), f.request); err != nil || len(rows) != 1 {
				t.Fatalf("state damaged: %v %v", rows, err)
			}
			v, err := f.store.PutGrants("subject-a", nil, 1)
			if err != nil || v != 2 {
				t.Fatalf("version changed after rejection: %d %v", v, err)
			}
		})
	}
}

func TestPutGrantsAcceptsOnlyActiveHumanMembers(t *testing.T) {
	cases := map[string]struct {
		change func(*fakeSource)
		want   error
	}{
		"service subject": {func(s *fakeSource) { s.change("subject-b", func(u *fakeUser) { u.kind = "service" }) }, ca.ErrInvalidPolicy},
		"suspended":       {func(s *fakeSource) { s.change("subject-b", func(u *fakeUser) { u.active = false }) }, ca.ErrInvalidPolicy},
		"not a member":    {func(s *fakeSource) { s.change("subject-b", func(u *fakeUser) { u.member = false }) }, ca.ErrInvalidPolicy},
		"unknown kind":    {func(s *fakeSource) { s.change("subject-b", func(u *fakeUser) { u.kind = "robot" }) }, ca.ErrInvalidPolicy},
		"unknown subject": {func(s *fakeSource) { s.mu.Lock(); delete(s.users, "subject-b"); s.mu.Unlock() }, ca.ErrInvalidPolicy},
		"unavailable":     {func(s *fakeSource) { s.setGeneration(0) }, ca.ErrUnavailable},
		"changing source": {func(s *fakeSource) { s.duringNextSubject(func() { s.human("someone") }) }, ca.ErrConflict},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.source.human("subject-b")
			tc.change(f.source)
			if v, err := f.store.PutGrants("subject-b", f.grants, 0); v != 0 || err != tc.want {
				t.Fatalf("grant accepted: %d %v", v, err)
			}
			v, err := f.store.PutGrants("subject-b", nil, 0)
			if err != nil || v != 1 {
				t.Fatalf("revocation: %d %v", v, err)
			}
		})
	}
}

func TestGrantsRecordTheMembershipTheyWereGivenTo(t *testing.T) {
	f := newFixture(t)
	s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) { return []ca.Row{rowA()}, nil })
	f.source.change("subject-a", func(u *fakeUser) { u.member = false })
	f.source.change("subject-a", func(u *fakeUser) { u.member = true; u.joined = 2 })
	if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("grant survived a recreated membership: %v %v", rows, err)
	}
	f.putGrants(t, 1)
	if rows, err := s.Query(f.ctx(), f.request); err != nil || len(rows) != 1 {
		t.Fatalf("grant to the new membership: %v %v", rows, err)
	}
}

func TestStaleSnapshotsDoNotRestoreRevokedGrants(t *testing.T) {
	f := newFixture(t)
	v, err := f.store.PutGrants("subject-a", nil, 1)
	requireWrite(t, v, err)
	if _, err := f.store.PutGrants("subject-a", f.grants, 1); err != ca.ErrConflict {
		t.Fatalf("stale restore: %v", err)
	}
	s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) {
		t.Error("revoked grant reached reader")
		return nil, nil
	})
	if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("revoked grant restored: %v %v", rows, err)
	}
	if _, err := f.store.PutCompany(ca.Company{ID: scopeA.CompanyID}, 0); err != ca.ErrConflict {
		t.Fatalf("company CAS: %v", err)
	}
	if _, err := f.store.PutTenant(ca.Tenant{ID: scopeA.TenantID, CompanyID: scopeA.CompanyID}, 0); err != ca.ErrConflict {
		t.Fatalf("tenant CAS: %v", err)
	}
}

func TestStoreOwnsGrantAndCatalogCopies(t *testing.T) {
	f := newFixture(t)
	f.grants[0].Scope = scopeB
	f.grants[0].Fields[0] = "quantity"
	f.grants = nil
	s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) { return []ca.Row{rowA()}, nil })
	if rows, err := s.Query(f.ctx(), f.request); err != nil || len(rows) != 1 {
		t.Fatalf("grant alias: %v %v", rows, err)
	}
	fields := []string{"amount"}
	source := newSource()
	source.human("s")
	store, err := ca.NewStore("installation", "workspace-a", fields, time.Now, source)
	if err != nil {
		t.Fatal(err)
	}
	fields[0] = "private"
	v, err := store.PutCompany(ca.Company{ID: "c", Active: true}, 0)
	requireWrite(t, v, err)
	v, err = store.PutTenant(ca.Tenant{ID: "t", CompanyID: "c", Active: true}, 0)
	requireWrite(t, v, err)
	grants := []ca.Grant{{Scope: ca.Scope{CompanyID: "c", TenantID: "t"}, Action: ca.UsageRead, Fields: []string{"amount"}, ExpiresAt: time.Now().Add(time.Hour)}}
	v, err = store.PutGrants("s", grants, 0)
	requireWrite(t, v, err)
	grants[0].Fields[0] = "private"
	if _, err := store.PutGrants("s", grants, v); err != ca.ErrInvalidPolicy {
		t.Fatalf("catalog alias: %v", err)
	}
}

func TestConstructionFailsClosed(t *testing.T) {
	source := newSource()
	for _, fields := range [][]string{nil, {""}, {"*"}, {"amount", "amount"}} {
		if _, err := ca.NewStore("installation", "workspace-a", fields, time.Now, source); err != ca.ErrInvalidPolicy {
			t.Fatalf("invalid catalog: %v", err)
		}
	}
	if _, err := ca.NewStore("installation", "workspace-a", []string{"amount"}, nil, source); err != ca.ErrInvalidPolicy {
		t.Fatalf("nil clock: %v", err)
	}
	if _, err := ca.NewStore("installation", "workspace-a", []string{"amount"}, time.Now, nil); err != ca.ErrInvalidPolicy {
		t.Fatalf("nil source: %v", err)
	}
	if _, err := ca.NewStore("installation", "workspace-a", []string{"amount"}, time.Now, &fakeSource{}); err != ca.ErrInvalidPolicy {
		t.Fatalf("keyless source: %v", err)
	}
	for _, workspace := range []string{"", " workspace", "*", "work\x00space"} {
		if _, err := ca.NewStore("installation", workspace, []string{"amount"}, time.Now, source); err != ca.ErrInvalidPolicy {
			t.Fatalf("invalid workspace %q: %v", workspace, err)
		}
	}
	f := newFixture(t)
	read := func(context.Context, ca.Selection) ([]ca.Row, error) { return nil, nil }
	limits := ca.Limits{MaxRows: 1, MaxScopes: 1, MaxFields: 1}
	if _, err := ca.NewService(nil, f.store, read, limits); err != ca.ErrInvalidPolicy {
		t.Fatalf("nil admitter: %v", err)
	}
	if _, err := ca.NewService(f.admit, nil, read, limits); err != ca.ErrInvalidPolicy {
		t.Fatalf("nil store: %v", err)
	}
	if _, err := ca.NewService(f.admit, &ca.Store{}, read, limits); err != ca.ErrInvalidPolicy {
		t.Fatalf("zero store: %v", err)
	}
	if _, err := ca.NewService(f.admit, f.store, nil, limits); err != ca.ErrInvalidPolicy {
		t.Fatalf("nil reader: %v", err)
	}
	if _, err := ca.NewService(f.admit, f.store, read, ca.Limits{}); err != ca.ErrInvalidPolicy {
		t.Fatalf("empty limits: %v", err)
	}
	fresh, err := ca.NewStore("installation-a", "workspace-a", []string{"amount", "currency"}, time.Now, f.source)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ca.NewService(f.admit, fresh, func(context.Context, ca.Selection) ([]ca.Row, error) {
		t.Error("empty store reached reader")
		return nil, nil
	}, limits)
	if err != nil {
		t.Fatal(err)
	}
	request := ca.Selection{Scopes: []ca.Scope{scopeA}, Fields: []string{"amount"}, Limit: 1}
	if rows, err := s.Query(f.ctx(), request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("empty store: %v %v", rows, err)
	}
}
