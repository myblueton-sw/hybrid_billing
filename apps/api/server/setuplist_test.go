package server

import (
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func setupRow(t *testing.T, f world, a actor) map[string]any {
	t.Helper()
	list := f.setupRead(a, "")
	rows, _ := list.body["setups"].([]any)
	if list.status != 200 || len(rows) != 1 {
		t.Fatalf("list %s", list.raw)
	}
	return rows[0].(map[string]any)
}

func TestSetupListShowsScopeAndAlwaysMasksTheAccount(t *testing.T) {
	f := setup(t, SeedSample).ready()
	admin := f.as(AdminLogin)
	id := f.startSetup(t, admin)
	if row := setupRow(t, f, admin); row["scope"] != nil || row["account_last4"] != nil {
		t.Fatalf("a new setup %v", row)
	}
	expect(t, "payer", f.setupCommand(admin, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.payer", "option": "direct"}), 200, "")
	expect(t, "kind", f.setupCommand(admin, setupAnswerKind, id, map[string]string{"expected": "2", "question": "aws.kind", "option": "standalone"}), 200, "")
	expect(t, "values", f.setupCommand(admin, setupAnswerKind, id, map[string]string{"expected": "3", "values": `{"aws_account_id":"` + setupAccount + `"}`}), 200, "")
	f.must(f.s.admin.RevokeGrant("installation-"+SampleAdmin3, 1))
	validity := gate.Validity{NotBefore: f.s.clock().Add(-time.Hour), NotAfter: f.s.clock().Add(time.Hour)}
	scope := gate.Scope{WorkspaceID: SampleWorkspace, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	f.must(f.s.admin.AddGrant(gate.Grant{ID: "test-admin3-normalize", SubjectID: SampleAdmin3, Validity: validity,
		Terms: gate.Terms{Action: gate.RunNormalization, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}}))
	third, ok := f.as3()
	if !ok {
		t.Fatal("admin 3 cannot sign in")
	}
	for name, a := range map[string]actor{"the installation administrator": admin, "a data-right holder": third} {
		row := setupRow(t, f, a)
		if row["scope"] != "account" || row["account_last4"] != "••1098" {
			t.Errorf("%s row %v", name, row)
		}
		if raw := f.setupRead(a, "").raw; strings.Contains(raw, setupAccount) {
			t.Errorf("%s list carries the full account", name)
		}
	}
}

func TestSetupLabelsRefuseAccountLengthDigitRuns(t *testing.T) {
	f := setup(t, SeedSample).ready()
	admin := f.as(AdminLogin)
	for _, label := range []string{"Prod 123456789012", "Prod 1234-5678-9012", "Prod 1234 5678 9012", "Prod ١٢٣٤٥٦٧٨٩٠١٢"} {
		got := f.setupCommand(admin, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": label})
		expect(t, label, got, 422, string(commands.InvalidRequest))
		if strings.Contains(got.raw, "5678") || strings.Contains(got.raw, "٥٦٧٨") {
			t.Errorf("the refusal echoes the label: %s", got.raw)
		}
	}
	for _, label := range []string{"Prod 12345678901", "2026-12 payer 123456", "Payer 12345678901x2"} {
		expect(t, label, f.setupCommand(admin, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": label}), 200, "")
	}
}
