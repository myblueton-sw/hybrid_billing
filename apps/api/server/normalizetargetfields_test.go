package server

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func captureTakes(p *normalizedCharges, base normalizedBinding, role bindingRole, field targetFieldRead) bool {
	b := base
	switch role {
	case roleClass:
		b.Class = field.Name
	case roleSKU:
		b.SKU = field.Name
	case roleService:
		b.Service = field.Name
	case roleGroup:
		b.Group = field.Name
	case roleUsage:
		b.Usage = field.Name
	case roleOutcome:
		b.Outcome = field.Name
	case roleQuantity:
		b.Quantity = field.Name
	case roleCostBasis:
		b.Policy.CostBasis = rating.Basis(field.Cost)
	}
	cost, _, err := p.fields(b)
	switch role {
	case roleCostBasis:
		return err == nil && cost == field.Name
	case roleCurrency:
		return err == nil && field.Name == p.targetFor(b.SourceVersion).CostCurrency
	}
	return err == nil
}

func rolesMatchCapture(t *testing.T, p *normalizedCharges, version string, body targetFieldsBody) {
	t.Helper()
	base := normalizedBinding{SourceMode: "synthetic", SourceVersion: version, ID: "picker", Version: "1", Classes: []normalizedClass{{Source: "Usage", Class: rating.CSPUsage}}}
	for _, field := range body.Fields {
		if base.Class == "" && slices.Contains(field.Roles, string(roleClass)) {
			base.Class = field.Name
		}
		if base.Policy.CostBasis == "" && slices.Contains(field.Roles, string(roleCostBasis)) {
			base.Policy.CostBasis = rating.Basis(field.Cost)
		}
	}
	if _, _, err := p.fields(base); err != nil {
		t.Fatalf("%s: the base binding %+v %v", body.Target, base, err)
	}
	offered := map[bindingRole]int{}
	for _, field := range body.Fields {
		for _, role := range bindingRoles {
			named := slices.Contains(field.Roles, string(role))
			if named {
				offered[role]++
			}
			if taken := captureTakes(p, base, role, field); taken != named {
				t.Errorf("%s: %s as %s offered %v, capture takes %v", body.Target, field.Name, role, named, taken)
			}
		}
	}
	for _, role := range bindingRoles {
		if offered[role] == 0 && (body.Target == p.focus.target.ID || role != roleQuantity) {
			t.Errorf("%s: no field offered for %s", body.Target, role)
		}
	}
}

func TestTargetFieldRolesAreTheCaptureFieldCheck(t *testing.T) {
	f, _, _ := bindingWorld(t)
	p := f.s.chargeProducer
	want := map[string][]string{p.target.ID: {syntheticCloud, syntheticSources}, p.focus.target.ID: {focusExport}}
	for id, versions := range want {
		body, found := p.targetFields(id)
		if !found || !reflect.DeepEqual(body.SourceVersions, versions) || len(body.Fields) != len(p.targetFor(versions[0]).Fields) {
			t.Fatalf("%s %+v", id, body)
		}
		for _, version := range versions {
			rolesMatchCapture(t, p, version, body)
		}
	}
	focus, _ := p.targetFields(p.focus.target.ID)
	roles := map[string]targetFieldRead{}
	for _, field := range focus.Fields {
		roles[field.Name] = field
	}
	if focus.Currency != "billing_currency" || !reflect.DeepEqual(roles["billing_currency"].Roles, []string{"currency"}) || roles["billed_cost"].Cost != "billed" ||
		!reflect.DeepEqual(roles["billed_cost"].Roles, []string{"cost_basis"}) || !reflect.DeepEqual(roles["pricing_quantity"].Roles, []string{"quantity"}) ||
		!reflect.DeepEqual(roles["consumed_quantity"].Roles, []string{"quantity"}) || !reflect.DeepEqual(roles["list_unit_price"].Roles, []string{}) ||
		!reflect.DeepEqual(roles["contracted_unit_price"].Roles, []string{}) ||
		!slices.Contains(roles["charge_category"].Roles, "class") || len(roles["charge_period_start"].Roles) != 0 || roles["charge_period_start"].Roles == nil {
		t.Fatalf("FOCUS roles %+v", focus)
	}
	for _, id := range []string{"", "synthetic-charge", "FOCUS-1.2-SUBSET", "focus-1.2-export"} {
		if _, found := p.targetFields(id); found {
			t.Fatalf("an unknown target %q was found", id)
		}
	}
	ambiguous := &normalizedCharges{target: normalize.Target{ID: "v", CostCurrency: "currency", Fields: []normalize.Field{{Name: "billed", Kind: normalize.Cost, Cost: normalize.Billed},
		{Name: "billed_too", Kind: normalize.Cost, Cost: normalize.Billed}, {Name: "list", Kind: normalize.Cost, Cost: normalize.List}, {Name: "currency", Kind: normalize.Currency},
		{Name: "label", Kind: normalize.Text}, {Name: "units", Kind: normalize.Quantity}}}}
	body, _ := ambiguous.targetFields("v")
	if !reflect.DeepEqual(body.Fields[0].Roles, []string{}) || !reflect.DeepEqual(body.Fields[2].Roles, []string{"cost_basis"}) ||
		!reflect.DeepEqual(body.Fields[5].Roles, []string{"quantity"}) {
		t.Fatalf("an ambiguous cost basis %+v", body)
	}
	rolesMatchCapture(t, ambiguous, syntheticSources, body)
	if _, found := ambiguous.targetFields(""); found {
		t.Fatal("an empty target matched a producer without a FOCUS target")
	}
	textCurrency := &normalizedCharges{target: normalize.Target{ID: "v", CostCurrency: "label", Fields: []normalize.Field{{Name: "billed", Kind: normalize.Cost, Cost: normalize.Billed},
		{Name: "currency", Kind: normalize.Currency}, {Name: "label", Kind: normalize.Text}}}}
	body, _ = textCurrency.targetFields("v")
	if slices.ContainsFunc(body.Fields, func(f targetFieldRead) bool { return slices.Contains(f.Roles, "currency") }) {
		t.Fatalf("a currency role on a text field %+v", body)
	}
	if _, _, err := textCurrency.fields(normalizedBinding{SourceMode: "synthetic", SourceVersion: syntheticSources, ID: "picker", Version: "1", Class: "label", Classes: []normalizedClass{{Source: "Usage", Class: rating.CSPUsage}},
		Policy: rating.Policy{CostBasis: rating.Billed}}); err == nil {
		t.Fatal("capture took a text currency field")
	}
}

func TestTargetFieldsRead(t *testing.T) {
	f, maker, _ := bindingWorld(t)
	before := f.s.Revision()
	focusID := f.s.chargeProducer.focus.target.ID
	path := "/normalization/targets/" + focusID + "/fields"
	first, second := pricingGet(f, maker, path), pricingGet(f, maker, path)
	if first.status != 200 || first.raw != second.raw || first.body["target"] != focusID || first.body["read_only"] != true || len(first.body["fields"].([]any)) != 30 {
		t.Fatalf("FOCUS fields %s", first.raw)
	}
	var decoded targetFieldsBody
	f.must(json.Unmarshal([]byte(first.raw), &decoded))
	if direct, _ := f.s.chargeProducer.targetFields(focusID); !reflect.DeepEqual(decoded, direct) {
		t.Fatalf("the read differs from the role source %+v", decoded)
	}
	synthetic := pricingGet(f, maker, "/normalization/targets/synthetic-charge-target/fields")
	if synthetic.status != 200 || synthetic.body["currency"] != "currency" || len(synthetic.body["fields"].([]any)) != 6 {
		t.Fatalf("synthetic fields %s", synthetic.raw)
	}
	missing := pricingGet(f, maker, "/normalization/targets/ghost/fields")
	f.code(t, "an unknown target", missing, 404, string(commands.UnsupportedCommand))
	if other := pricingGet(f, maker, "/normalization/targets/focus-1.2-export/fields"); other.status != 404 || refusalBody(other) != refusalBody(missing) {
		t.Fatalf("a source version as a target %s", other.raw)
	}
	for _, query := range []string{"?workspace=x", "?after=1", "?target=" + focusID} {
		f.code(t, query, pricingGet(f, maker, path+query), 422, string(commands.InvalidRequest))
	}
	f.code(t, "a non-grantee", pricingGet(f, f.as(AdminLogin), path), 403, string(commands.PermissionDenied))
	nocsrf := maker
	nocsrf.csrf = "wrong"
	f.code(t, "a wrong CSRF token", pricingGet(f, nocsrf, path), 403, CodeCSRF)
	f.code(t, "no session", f.do("GET", "/api/v1"+path, "", nil), 401, string(commands.Unauthenticated))
	if f.s.Revision() != before {
		t.Fatalf("the read changed the revision %s %s", before, f.s.Revision())
	}
	if after, _ := f.s.chargeProducer.targetFields(focusID); !reflect.DeepEqual(after, decoded) {
		t.Fatal("the read changed the target")
	}
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	get := listed["x-reads"].(map[string]any)["/normalization/targets/{target}/fields"].(map[string]any)["get"].(map[string]any)
	responses := get["responses"].(map[string]any)
	codes := func(status string) []any { return responses[status].(map[string]any)["x-codes"].([]any) }
	if get["operationId"] != "normalization_target_fields.read" || get["x-action"] != "view_cost" || get["x-csrf"] != true || get["x-session"] != true ||
		get["x-query"] != "all query parameters refused" || !reflect.DeepEqual(codes("401"), []any{"unauthenticated"}) ||
		!reflect.DeepEqual(codes("403"), []any{"csrf_refused", "permission_denied"}) || !reflect.DeepEqual(codes("404"), []any{"unsupported_command"}) ||
		!reflect.DeepEqual(codes("422"), []any{"invalid_request"}) || !reflect.DeepEqual(codes("503"), []any{"authority_unavailable", "dependency_unavailable"}) {
		t.Fatalf("the OpenAPI entry %v", get)
	}
}

func TestFocusQuantityIsAUsageColumn(t *testing.T) {
	f, _, _ := bindingWorld(t)
	p := f.s.chargeProducer
	b := normalizedBinding{SourceMode: "synthetic", SourceVersion: focusExport, ID: "picker", Version: "1", Class: "charge_category", Classes: []normalizedClass{{Source: "Usage", Class: rating.CSPUsage}},
		Policy: rating.Policy{CostBasis: rating.Billed}}
	for _, column := range []string{"consumed_quantity", "pricing_quantity", "list_unit_price", "contracted_unit_price"} {
		b.Quantity = column
		_, _, err := p.fields(b)
		if usage := slices.Contains(usageQuantities[p.focus.target.ID], column); (err == nil) != usage {
			t.Fatalf("a FOCUS quantity %s: %v", column, err)
		}
	}
	if p.focus.target.ID != focusTarget {
		t.Fatalf("the FOCUS target %s is not the allow-list key", p.focus.target.ID)
	}
}

func TestBindingSourceVersionsAreTheDeclarableOnesAndTheSeed(t *testing.T) {
	f, _, _ := bindingWorld(t)
	want := []string{syntheticSources}
	for _, definition := range f.s.normalizeDefinitions() {
		if definition.ID != normalizeCommand+mappingDeclareKind {
			continue
		}
		for _, field := range definition.Fields {
			if field.Name == "source_version" {
				want = append(want, field.Values...)
			}
		}
	}
	slices.Sort(want)
	if !slices.IsSorted(bindingSourceVersions) || !reflect.DeepEqual(bindingSourceVersions, want) {
		t.Fatalf("binding source versions %v, want %v", bindingSourceVersions, want)
	}
}
