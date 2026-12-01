package server

import (
	"errors"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func TestReconcileSettingsRanges(t *testing.T) {
	if len(ReconcileSettingList()) != 7 {
		t.Fatalf("reconcile settings %d", len(ReconcileSettingList()))
	}
	for _, setting := range ReconcileSettingList() {
		for _, value := range []int{setting.Min, setting.Max} {
			access := DefaultAccessSettings()
			access.ReconcileRunsTotal = 10000000
			setting.Set(&access, value)
			if setting.Name == "reconcile_runs_total" {
				access.ReconcileRuns = min(access.ReconcileRuns, value)
			}
			if err := access.validate(); err != nil {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
		for _, value := range []int{setting.Min - 1, setting.Max + 1, 0} {
			access := DefaultAccessSettings()
			setting.Set(&access, value)
			if err := access.validate(); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), setting.Name) {
				t.Errorf("%s %d: %v", setting.Name, value, err)
			}
		}
	}
	access := DefaultAccessSettings()
	access.ReconcileRunsTotal = access.ReconcileRuns - 1
	if err := access.validate(); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "reconcile_runs_total") {
		t.Errorf("a workspace cap above the total: %v", err)
	}
}

func TestAllZeroReconcileSettingsTakeTheConservativeDefaults(t *testing.T) {
	access := DefaultAccessSettings()
	for _, setting := range ReconcileSettingList() {
		setting.Set(&access, 0)
	}
	got := access.withDefaults().reconcileLimits()
	want := reconcile.Limits{Runs: 1000, Parts: 10000, Lines: 1000, Page: reconcilePage, Listed: reconcileListed, Workspaces: 1000, TotalRuns: 100000}
	if got != want {
		t.Errorf("%+v", got)
	}
}

func TestOneReconcileLimitsValueReachesTheInputReview(t *testing.T) {
	access := DefaultAccessSettings()
	access.ReconcileRuns, access.ReconcileWorkspaces, access.ReconcileParts, access.ReconcileLines, access.ReconcileRunsTotal = 20, 3, 400, 50, 60
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedSample, Access: access, ServiceCatalog: testServiceCatalog(), Passwords: fastPasswords(), Identity: IdentityLimits()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.inputReviews == nil {
		t.Fatal("no input review")
	}
	if _, err := s.inputReviews.basis.Open(reconcile.RunSpec{WorkspaceID: "w", ID: "r", Basis: reconcile.ProviderDocument, Issuer: "i", Account: "a", Document: "d", Revision: 1,
		Currency: "USD", Total: "1", Input: "x", Parts: 401, Rounding: "0"}); !errors.Is(err, reconcile.ErrLimit) {
		t.Fatalf("the part setting is not in force: %v", err)
	}
}
