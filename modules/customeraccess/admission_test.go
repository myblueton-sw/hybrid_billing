package customeraccess_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	ca "github.com/myblueton-sw/hybrid_billing/modules/customeraccess"
	"github.com/myblueton-sw/hybrid_billing/modules/customeraccess/internal/seal"
)

func TestIdentityStateDeniesBeforeRead(t *testing.T) {
	cases := map[string]struct {
		change func(*fixture)
		want   error
	}{
		"suspension":            {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.active = false }) }, ca.ErrDenied},
		"departure":             {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.active = false; u.epoch = 2 }) }, ca.ErrDenied},
		"epoch change":          {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.epoch = 2 }) }, ca.ErrDenied},
		"membership removal":    {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.member = false }) }, ca.ErrDenied},
		"membership recreation": {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.joined = 2 }) }, ca.ErrDenied},
		"service subject":       {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.kind = "service" }) }, ca.ErrDenied},
		"unknown kind":          {func(f *fixture) { f.source.change("subject-a", func(u *fakeUser) { u.kind = "robot" }) }, ca.ErrDenied},
		"subject not found": {func(f *fixture) {
			f.source.mu.Lock()
			delete(f.source.users, "subject-a")
			f.source.mu.Unlock()
		}, ca.ErrDenied},
		"unavailable source":       {func(f *fixture) { f.source.setGeneration(0) }, ca.ErrUnavailable},
		"generation during decide": {func(f *fixture) { f.source.duringNextSubject(func() { f.source.human("someone") }) }, ca.ErrDenied},
		"installation mismatch":    {func(f *fixture) { f.principal.Installation = "installation-b" }, ca.ErrDenied},
		"workspace mismatch":       {func(f *fixture) { f.principal.Workspace = "workspace-b" }, ca.ErrDenied},
		"recheck before decision":  {func(f *fixture) { f.failRecheck.Store(1) }, ca.ErrDenied},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			tc.change(f)
			s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) {
				t.Error("denied request reached reader")
				return []ca.Row{rowA()}, nil
			})
			if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != tc.want {
				t.Fatalf("rows=%v error=%v want=%v", rows, err, tc.want)
			}
			if pin, err := exportService(t, f, func(context.Context, ca.Selection) ([]ca.Row, error) { return nil, nil }).Capture(f.ctx(), f.request); pin != nil || err == nil {
				t.Fatalf("capture: %v %v", pin, err)
			}
		})
	}
}

func TestRecheckAfterTheDecisionDenies(t *testing.T) {
	f := newFixture(t)
	calls := 0
	s := f.service(t, func(context.Context, ca.Selection) ([]ca.Row, error) {
		calls++
		if calls == 1 {
			f.failRecheck.Store(f.rechecks.Load() + 1)
		}
		return []ca.Row{rowA()}, nil
	})
	if rows, err := s.Query(f.ctx(), f.request); rows != nil || err != ca.ErrDenied || calls != 1 || f.rechecks.Load() != 2 {
		t.Fatalf("rows=%v error=%v calls=%d rechecks=%d", rows, err, calls, f.rechecks.Load())
	}
	f.failRecheck.Store(0)
	if rows, err := s.Query(f.ctx(), f.request); err != nil || len(rows) != 1 {
		t.Fatalf("recovered recheck: %v %v", rows, err)
	}
}

func TestRecheckRunsOutsideTheStoreLock(t *testing.T) {
	f := newFixture(t)
	written := 0
	s, err := ca.NewService(func(context.Context) (ca.Admitted, error) {
		p := f.principal
		return ca.Admit(seal.New(f.source.key), p.Installation, p.Workspace, p.SubjectID, p.Epoch, p.ValidUntil, func() error {
			if _, err := f.store.PutCompany(ca.Company{ID: fmt.Sprintf("probe-%d", written), Active: true}, 0); err != nil {
				return err
			}
			written++
			return nil
		})
	}, f.store, func(context.Context, ca.Selection) ([]ca.Row, error) { return []ca.Row{rowA()}, nil }, ca.Limits{MaxRows: 10, MaxScopes: 2, MaxFields: 3})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if rows, err := s.Query(context.Background(), f.request); err != nil || len(rows) != 1 {
			t.Errorf("rows=%v error=%v", rows, err)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a recheck waited on the store lock")
	}
	if written != 2 {
		t.Fatalf("rechecks: %d", written)
	}
}

func TestAdmissionRequiresTheSourceKey(t *testing.T) {
	f := newFixture(t)
	foreign := seal.NewKey()
	reader := func(context.Context, ca.Selection) ([]ca.Row, error) {
		t.Error("foreign admission reached reader")
		return nil, nil
	}
	for name, token := range map[string]seal.Seal{"foreign key": seal.New(foreign), "zero seal": {}, "zero key": seal.New(seal.Key{})} {
		t.Run(name, func(t *testing.T) {
			s, err := ca.NewService(func(context.Context) (ca.Admitted, error) {
				p := f.principal
				return ca.Admit(token, p.Installation, p.Workspace, p.SubjectID, p.Epoch, p.ValidUntil, func() error { return nil })
			}, f.store, reader, ca.Limits{MaxRows: 10, MaxScopes: 2, MaxFields: 3})
			if err != nil {
				t.Fatal(err)
			}
			if rows, err := s.Query(context.Background(), f.request); rows != nil || err != ca.ErrDenied {
				t.Fatalf("rows=%v error=%v", rows, err)
			}
		})
	}
	if _, err := ca.Admit(seal.New(f.source.key), "installation-a", "workspace-a", "subject-a", 1, f.base.Add(time.Hour), nil); err != ca.ErrDenied {
		t.Fatalf("nil recheck: %v", err)
	}
	s, err := ca.NewService(func(context.Context) (ca.Admitted, error) { return ca.Admitted{}, nil }, f.store, reader, ca.Limits{MaxRows: 10, MaxScopes: 2, MaxFields: 3})
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := s.Query(context.Background(), f.request); rows != nil || err != ca.ErrDenied {
		t.Fatalf("zero admitted: %v %v", rows, err)
	}
	admitted, err := f.mint(f.principal)
	if err != nil || admitted.Installation() != "installation-a" || admitted.Workspace() != "workspace-a" || admitted.Subject() != "subject-a" || admitted.Epoch() != 1 || !admitted.ValidUntil().Equal(f.base.Add(time.Hour)) {
		t.Fatalf("accessors: %+v %v", admitted, err)
	}
}
