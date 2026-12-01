package onboarding

import (
	"testing"
	"time"
)

func TestOneHolderHoldsOneRolePerConnection(t *testing.T) {
	d := open(t, testLimits, ExistingAccount)
	grant := func(role Role, holder string) error {
		duration, condition := time.Duration(0), Condition("")
		if role == Setup {
			duration, condition = 2*time.Hour, AfterSetupComplete
		}
		_, err := d.r.GrantRole(d.space, d.id, d.sequence(), d.next(), role, holder, duration, condition)
		return err
	}
	if err := grant(Setup, "alice"); err != nil {
		t.Fatal(err)
	}
	for _, role := range []Role{ExportWriter, CollectorReader} {
		if err := grant(role, "alice"); err != ErrRejected {
			t.Fatalf("the setup holder took %s: %v", role, err)
		}
	}
	if err := grant(ExportWriter, "export-service"); err != nil {
		t.Fatal(err)
	}
	if err := grant(CollectorReader, "export-service"); err != ErrRejected {
		t.Fatal("the writer took the reader role", err)
	}
	if err := grant(CollectorReader, "collector-credential"); err != nil {
		t.Fatal(err)
	}
	if err := d.withdraw(Setup); err != nil {
		t.Fatal(err)
	}
	view, err := d.r.Readiness(d.space, d.id)
	if err != nil {
		t.Fatal(err)
	}
	active := map[Role]bool{}
	for _, role := range view.Roles {
		active[role.Role] = active[role.Role] || role.Active
	}
	if active[Setup] || !active[ExportWriter] || !active[CollectorReader] {
		t.Fatalf("withdrawing setup leaves the writer and the reader: %+v", view.Roles)
	}
	if err := grant(ExportWriter, "alice"); err != ErrRejected {
		t.Fatal("a second writer while one is active", err)
	}
	other := open(t, testLimits, ExistingAccount)
	if _, err := other.r.Create("w1", "p2", "source-2", ExistingAccount, "hash-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := other.r.GrantRole("w1", "p2", 0, "p2-reader", CollectorReader, "export-service", 0, ""); err != nil {
		t.Fatal("another connection may use the same holder", err)
	}
}
