package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const claimsOther = "other-workspace"

func claimsDirect(f world, workspace, actor string, call func(*claims.Registry) error) error {
	h := f.s.claims
	h.mu.Lock()
	defer h.mu.Unlock()
	h.actor, h.workspace = actor, workspace
	defer func() { h.actor, h.workspace = "", "" }()
	return call(h.registry)
}

func claimsOtherWorkspace(t *testing.T, f world) {
	t.Helper()
	in := func(a claims.Application) claims.Application {
		a.Scope.Contract = "oc"
		return a
	}
	steps := []struct {
		actor string
		call  func(*claims.Registry) error
	}{
		{"other-author", func(r *claims.Registry) error {
			_, err := r.RecordEligibility(claimsOther, "oc", 1, claimsRevision(), "other-author")
			return err
		}},
		{"other-approver", func(r *claims.Registry) error {
			_, err := r.ApproveEligibility(claimsOther, "oc", 1, "other-approver")
			return err
		}},
		{"other-author", func(r *claims.Registry) error {
			fee, usage := in(claimsMonthly("o-fee", "fee-1", "2026-03-01", "2026-04-01", "10")), in(claimsUsage("o-use", "1", "1"))
			usage.Source = "o-src"
			_, _, err := r.ReserveBatch(claimsOther, []claims.Application{fee, usage}, "other-author")
			return err
		}},
		{"other-author", func(r *claims.Registry) error {
			held := in(claims.Application{ID: "o-held", Scope: claims.Scope{Component: "open", Instance: "o-1"}, Start: "2026-03-01", End: "2026-04-01", Mode: claims.ModeInterval,
				Quantity: "1", Amount: "1", Currency: "USD", Calculation: "calc-1", Lifetime: 60})
			_, err := r.Check(claimsOther, []claims.Application{held}, "other-author", true)
			return err
		}},
		{"other-author", func(r *claims.Registry) error {
			order := in(claims.Application{ID: "o-x", Scope: claims.Scope{Component: "ext", Instance: "x-1"}, Start: "2026-01-01", End: "2026-04-01", Mode: claims.ModeInterval,
				Quantity: "1", Amount: "300", Currency: "USD", Calculation: "calc-1"})
			_, err := r.RecordExternal(claimsOther, order, "erp-order-1", claims.Term{Start: "2026-01-01", End: "2026-07-01"}, "other-author")
			return err
		}},
		{"other-approver", func(r *claims.Registry) error {
			_, err := r.ApproveExternal(claimsOther, "o-x", "other-approver")
			return err
		}},
	}
	for index, step := range steps {
		if err := claimsDirect(f, claimsOther, step.actor, step.call); err != nil {
			t.Fatalf("other workspace step %d: %v", index, err)
		}
	}
	for _, id := range []string{"o-fee", "o-use", "o-x"} {
		if _, err := f.s.claims.registry.Application(claimsOther, id); err != nil {
			t.Fatal(id, err)
		}
	}
	if holds, err := f.s.claims.registry.Holds(claimsOther, "oc"); err != nil || len(holds) != 1 {
		t.Fatal(holds, err)
	}
}

func claimsReadWorld(t *testing.T) world {
	t.Helper()
	f := setup(t, SeedSample)
	f.s.cfg.Access.ClaimsWorkspaces = 2
	f = f.ready()
	claimsEveryKind(t, f)
	claimsOtherWorkspace(t, f)
	support := claims.Revision{From: "2026-01-01", To: "2027-01-01", Path: claims.PathResale, Components: []claims.Component{
		claimsComp("support", claims.KindOther, false, claims.RoutePlatform, "s"), claimsComp("fee", claims.KindMSPService, true, claims.RoutePlatform, "f")}}
	for _, contract := range []string{"c3", "c4"} {
		claimsDo(t, f, claimsAuthor, gate.AuthorClaimRoutes, func(r *claims.Registry) error {
			_, err := r.RecordEligibility(SampleWorkspace, contract, 1, support, SampleAdmin)
			return err
		})
	}
	claimsDo(t, f, claimsApprover, gate.ApproveClaimChanges, func(r *claims.Registry) error {
		_, err := r.ApproveEligibility(SampleWorkspace, "c3", 1, SampleAdmin2)
		return err
	})
	return f
}

func TestClaimsReadsShowTheRegistry(t *testing.T) {
	f := claimsReadWorld(t)
	reader := f.as(Admin2Login)
	get := func(path string) map[string]any {
		t.Helper()
		got := pricingGet(f, reader, path)
		if got.status != 200 || !strings.HasPrefix(got.raw, `{"schema":1,"read_only":true,`) {
			t.Fatalf("%s: %d %s", path, got.status, got.raw)
		}
		return got.body
	}
	contract := get("/claims/contracts/c1")
	revisions := contract["revisions"].([]any)
	first := revisions[0].(map[string]any)
	billing := map[string]string{}
	for _, c := range first["components"].([]any) {
		component := c.(map[string]any)
		billing[component["id"].(string)] = component["billing"].(string)
	}
	if len(revisions) != 1 || first["state"] != "approved" || first["approver"] != SampleAdmin2 || first["effective_to"] != "2027-01-01" ||
		billing["usage"] != claimsPlatform || billing["fee"] != claimsPlatform || billing["ext"] != claimsExternal || billing["open"] != claimsUnknown {
		t.Fatalf("contract %v", contract)
	}
	for contract, want := range map[string]map[string]string{"c3": {"support": claimsNotBillable, "fee": claimsPlatform}, "c4": {"support": claimsPending, "fee": claimsPending}} {
		revision := get("/claims/contracts/" + contract)["revisions"].([]any)[0].(map[string]any)
		for _, c := range revision["components"].([]any) {
			component := c.(map[string]any)
			if component["billing"] != want[component["id"].(string)] {
				t.Errorf("%s %v", contract, component)
			}
		}
		if state := map[string]string{"c3": "approved", "c4": claims.StatePending}[contract]; revision["state"] != state {
			t.Errorf("%s state %v", contract, revision["state"])
		}
	}
	application := get("/claims/applications/u-1")["application"].(map[string]any)
	reversals := application["reversals"].([]any)
	if application["state"] != claims.StateConfirmed || application["reversed_quantity"] != "4" || len(reversals) != 2 ||
		reversals[0].(map[string]any)["state"] != claims.ReversalEffective || reversals[1].(map[string]any)["state"] != claims.ReversalCancelled {
		t.Fatalf("application %v", application)
	}
	released := get("/claims/applications/a-jun")["application"].(map[string]any)
	if released["state"] != claims.StateReleased || released["released_by"] != SampleAdmin || len(released["reversals"].([]any)) != 0 {
		t.Fatalf("released %v", released)
	}
	coverage := get("/claims/coverage?contract=c1&component=fee&instance=fee-2")["applications"].([]any)
	if len(coverage) != 1 || coverage[0].(map[string]any)["application"].(map[string]any)["id"] != "a-may2" {
		t.Fatalf("coverage %v", coverage)
	}
	source := get("/claims/sources/line-1")["source"].(map[string]any)
	if source["quantity"] != "100" || len(source["remaining"].([]any)) != 2 {
		t.Fatalf("source %v", source)
	}
	holds := get("/claims/holds?contract=c1")["holds"].([]any)
	kinds := map[string]bool{}
	for _, h := range holds {
		kinds[h.(map[string]any)["kind"].(string)] = true
	}
	if len(holds) != 2 || !kinds[claims.HoldRouteUnknown] || !kinds[claims.HoldClaimConflict] {
		t.Fatalf("holds %v", holds)
	}
	externals := get("/claims/externals?contract=c1")["applications"].([]any)
	if len(externals) != 1 || externals[0].(map[string]any)["application"].(map[string]any)["id"] != "x-q1" {
		t.Fatalf("externals %v", externals)
	}
	if empty := get("/claims/holds?contract=nothing"); len(empty["holds"].([]any)) != 0 {
		t.Fatalf("empty holds %v", empty)
	}
	for _, path := range []string{"/claims/contracts/missing", "/claims/applications/missing", "/claims/sources/missing", "/claims/coverage?contract=c1&component=fee&instance=missing"} {
		f.code(t, path, pricingGet(f, reader, path), 404, string(commands.UnsupportedCommand))
	}
}

func TestClaimsReadsAreBoundToTheSessionWorkspace(t *testing.T) {
	f := claimsReadWorld(t)
	reader := f.as(AdminLogin)
	for _, pair := range [][2]string{
		{"/claims/contracts/oc", "/claims/contracts/missing"},
		{"/claims/applications/o-fee", "/claims/applications/missing"},
		{"/claims/applications/o-x", "/claims/applications/missing"},
		{"/claims/coverage?contract=oc&component=fee&instance=fee-1", "/claims/coverage?contract=missing&component=fee&instance=fee-1"},
		{"/claims/coverage?contract=oc&component=ext&instance=x-1", "/claims/coverage?contract=c1&component=ext&instance=missing"},
		{"/claims/sources/o-src", "/claims/sources/missing"},
		{"/claims/holds?contract=oc", "/claims/holds?contract=missing"},
		{"/claims/externals?contract=oc", "/claims/externals?contract=missing"},
	} {
		other, missing := pricingGet(f, reader, pair[0]), pricingGet(f, reader, pair[1])
		strip := func(r reply) string {
			return strings.NewReplacer(`"contract":"oc"`, "", `"contract":"missing"`, "").Replace(requestIDs.ReplaceAllString(r.raw, ""))
		}
		if other.status != missing.status || strip(other) != strip(missing) {
			t.Errorf("%s answers differently from a missing record:\n%d %s\n%d %s", pair[0], other.status, other.raw, missing.status, missing.raw)
		}
		if other.status == 404 && other.body["code"] != string(commands.UnsupportedCommand) {
			t.Errorf("%s: %s", pair[0], other.raw)
		}
		if other.status == 200 && (strings.Contains(other.raw, "o-") || strings.Contains(other.raw, "other-")) {
			t.Errorf("%s shows another workspace: %s", pair[0], other.raw)
		}
	}
}

func TestClaimsReadsRefuseWithoutTheRightAndOnAFailedJournal(t *testing.T) {
	f := claimsReadWorld(t)
	paths := []string{"/claims/contracts/c1", "/claims/applications/u-1", "/claims/coverage?contract=c1&component=fee&instance=fee-2", "/claims/sources/line-1",
		"/claims/holds?contract=c1", "/claims/externals?contract=c1"}
	for _, path := range paths {
		f.code(t, "third administrator "+path, pricingGet(f, f.as(Admin3Login), path), 403, string(commands.PermissionDenied))
		if got := pricingGet(f, f.as(MemberLogin), path); got.status != 401 && got.status != 403 || got.body["code"] != string(commands.Unauthenticated) && got.body["code"] != string(commands.PermissionDenied) {
			t.Errorf("member %s: %d %s", path, got.status, got.raw)
		}
		f.code(t, "no session "+path, f.do("GET", "/api/v1"+path, "", nil), 401, string(commands.Unauthenticated))
		reader := f.as(AdminLogin)
		got := f.do("GET", "/api/v1"+path, "", func(r *http.Request) { r.AddCookie(reader.cookie) })
		if got.status != 403 || got.body["code"] != CodeCSRF {
			t.Errorf("no csrf %s: %d %s", path, got.status, got.raw)
		}
	}
	long := strings.Repeat("a", 129)
	reader := f.as(AdminLogin)
	for _, path := range []string{"/claims/contracts/c1?workspace=x", "/claims/holds", "/claims/holds?contract=c1&contract=c2", "/claims/holds?contract=c1&workspace=" + claimsOther,
		"/claims/externals?contract=", "/claims/coverage?contract=c1&component=fee", "/claims/coverage?contract=c1&component=fee&instance=fee-2&limit=1",
		"/claims/contracts/" + long, "/claims/applications/" + long, "/claims/sources/" + long, "/claims/holds?contract=" + long, "/claims/coverage?contract=c1&component=fee&instance=" + long} {
		f.code(t, path, pricingGet(f, reader, path), 422, string(commands.InvalidRequest))
	}
	f.s.claims.failed.Store(true)
	for _, path := range paths {
		f.code(t, "failed "+path, pricingGet(f, reader, path), 503, string(commands.DependencyUnavailable))
	}
	f.s.claims.failed.Store(false)
	if got := pricingGet(f, reader, paths[0]); got.status != 200 {
		t.Fatalf("restored host: %s", got.raw)
	}
	f.s.claims = nil
	f.code(t, "no host", pricingGet(f, reader, paths[0]), 503, string(commands.DependencyUnavailable))
}

func TestClaimsReadsArePinnedInTheDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	documented := claimsReadPaths()
	want := map[string]string{"/claims/contracts/{id}": "claims.contracts.detail", "/claims/applications/{id}": "claims.applications.detail", "/claims/coverage": "claims.coverage",
		"/claims/sources/{id}": "claims.sources.detail", "/claims/holds": "claims.holds", "/claims/externals": "claims.externals"}
	if len(documented) != len(want) {
		t.Fatalf("paths %d", len(documented))
	}
	for path, operation := range want {
		entry, ok := listed["x-reads"].(map[string]any)[path].(map[string]any)
		if !ok {
			t.Fatalf("%s is not in x-reads", path)
		}
		get := entry["get"].(map[string]any)
		responses := get["responses"].(map[string]any)
		if get["operationId"] != operation || get["x-action"] != string(gate.ViewClaims) || get["x-kind"] != gate.InstallationKind || get["x-session"] != true || get["x-csrf"] != true ||
			!strings.Contains(get["x-scope"].(string), "same body") || get["x-detail-bounds"] == "" || len(responses) != 6 || responses["404"] == nil {
			t.Errorf("%s: %v", path, get)
		}
	}
}

func TestTheListReadsArePaged(t *testing.T) {
	f := setup(t, SeedSample).ready()
	reader := f.as(AdminLogin)
	apps := []claims.Application{}
	for index := range claimsPage + 50 {
		id := fmt.Sprintf("u-%03d", index)
		apps = append(apps, claimsNorthUsage(id, "line-"+id, ""))
	}
	claimsReserved(t, f, false, apps...)
	base := "/claims/coverage?contract=" + claimsNorth + "&component=cloud-usage&instance=" + claimsInstance
	first := pricingGet(f, reader, base)
	rows := first.body["applications"].([]any)
	if first.status != 200 || len(rows) != claimsPage || first.body["next"] != "u-099" || rows[0].(map[string]any)["application"].(map[string]any)["id"] != "u-000" {
		t.Fatalf("first page %d %v", first.status, first.body["next"])
	}
	second := pricingGet(f, reader, base+"&after=u-099")
	if rows := second.body["applications"].([]any); second.status != 200 || len(rows) != 50 || second.body["next"] != nil ||
		rows[0].(map[string]any)["application"].(map[string]any)["id"] != "u-100" {
		t.Fatalf("second page %d %s", second.status, second.raw)
	}
	for name, path := range map[string]string{
		"an unknown row":      base + "&after=u-999",
		"a repeated after":    base + "&after=u-001&after=u-002",
		"an empty after":      base + "&after=",
		"after on a detail":   "/claims/contracts/" + claimsNorth + "?after=x",
		"an unknown external": "/claims/externals?contract=" + claimsNorth + "&after=x-none",
	} {
		f.code(t, name, pricingGet(f, reader, path), 422, string(commands.InvalidRequest))
	}
	if got := pricingGet(f, reader, "/claims/holds?contract="+claimsNorth+"&after=h-none"); got.status != 200 || got.body["next"] != nil {
		t.Fatal(got.raw)
	}
	list := []string{"a", "c", "e"}
	for after, want := range map[string]string{"": "a,c,e", "b": "c,e", "c": "e", "e": "", "z": ""} {
		r := httptest.NewRequest("GET", "/claims/holds?after="+after, nil)
		got, _, err := claimsPaged(r, list, func(row string) string { return row }, true)
		if err != nil || strings.Join(got, ",") != want {
			t.Errorf("after %q: %v %v", after, got, err)
		}
	}
	r := httptest.NewRequest("GET", "/claims/coverage?after=b", nil)
	if _, _, err := claimsPaged(r, list, func(row string) string { return row }, false); err == nil {
		t.Fatal("an unordered list with an unknown cursor")
	}
}
