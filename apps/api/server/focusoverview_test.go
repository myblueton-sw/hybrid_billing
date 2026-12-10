package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	focusTinyRow    = "synthetic-account-a,synthetic-sub-a,USD,2026-10-01T00:00:00Z,2026-11-01T00:00:00Z,2026-10-01T00:00:00Z,2026-10-02T00:00:00Z,Usage,,SyntheticCompute,Compute,,synthetic-sku-fine,,{},SyntheticProvider,SyntheticPublisher,SyntheticIssuer,0.000000000000000001,0.000000000000000001,0.000000000000000001,0.000000000000000001,1,1,0.000000000000000001,0.000000000000000001,Hours,Hours\r\n"
	focusGoldenPath = "../../console/src/modules/sources/collected-focus/native-overview.fixture.json"
)

func focusOverviewWorld(t *testing.T, tiny int) intakeWorld {
	t.Helper()
	w := intakeSetup(t)
	w.focusAdopted(t)
	totals := "USD=0.2"
	if tiny > 0 {
		totals = fmt.Sprintf("USD=0.2%017d", tiny)
	}
	w.expect(t, "the upload", w.focusUpload(totals, focusFixture(t)+strings.Repeat(focusTinyRow, tiny)), http.StatusOK, "")
	w.expect(t, "a publication", w.run(w.b, ik(intakePublishKind), intakeTarget, map[string]string{"provider": w.provider, "scope": focusScope, "period": "2026-10", "expected": "0"}), http.StatusOK, "")
	fields := w.focusRunFields("focus-oct")
	fields["expected"] = totals
	ran := w.run(w.a, nz(normalizationRunKind), normalizeTarget, fields)
	if fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("the run %s", ran.raw)
	}
	return w
}

func (w intakeWorld) overview(a actor, query string) reply {
	w.t.Helper()
	return w.do(http.MethodGet, focusOverviewPath+query, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set("X-HB-Local-Client", "1")
	})
}

func (w intakeWorld) validOverview(t *testing.T, a actor, query string) map[string]any {
	t.Helper()
	got := w.overview(a, query)
	if got.status != http.StatusOK {
		t.Fatalf("%s: %d %s", query, got.status, got.raw)
	}
	body, err := decodeOverview([]byte(got.raw))
	if err != nil {
		t.Fatal(err)
	}
	values, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if problems := validOverviewBody(body, values); len(problems) > 0 {
		t.Fatalf("%s: the console parser would refuse it: %v", query, problems)
	}
	return body
}

func measureOf(body map[string]any, basis string) map[string]any {
	return jsonObject(jsonObject(jsonList(body["amounts"])[0])[basis])
}

func TestFocusOverviewSumsCountedRowsExactly(t *testing.T) {
	w := focusOverviewWorld(t, 1)
	body := w.validOverview(t, w.a, "")
	if body["row_count"] != json.Number("3") || body["authorized_rows"] != json.Number("3") || body["delivery_count"] != json.Number("1") {
		t.Fatalf("counts %v %v", body["row_count"], body["authorized_rows"])
	}
	for _, basis := range focusBases {
		if m := measureOf(body, basis); m["coefficient"] != "200000000000000001" || m["present"] != json.Number("3") || m["missing"] != json.Number("0") {
			t.Fatalf("%s %v", basis, m)
		}
	}
	options := jsonObject(body["options"])
	if jsonList(options["providers"])[0] != w.provider || jsonList(options["periods"])[0] != "2026-10" || jsonList(body["versions"])[0] != "1.2" {
		t.Fatalf("options %v %v", options, body["versions"])
	}
	if jsonObject(body["provenance"])[focusUnclassified] != json.Number("3") || jsonObject(body["coverage"])["complete_through"] != nil || jsonObject(body["coverage"])["finalized_slices"] != json.Number("0") {
		t.Fatalf("provenance %v coverage %v", body["provenance"], body["coverage"])
	}
	tenant := jsonObject(jsonList(body["tenants"])[0])
	if tenant["key"] != SampleWorkspace || tenant["timezone"] != "UTC" || body["company"] != nil {
		t.Fatalf("tenants %v", body["tenants"])
	}
	row := jsonObject(jsonList(body["rows"])[2])
	if row["billed_cost"] != "1" || row["list_unit_price"] != "1" || row["consumed_quantity"] != "1000000000000000000" || row["charge_month"] != "2026-10" ||
		row["charge_start"] != "2026-10-01T00:00:00Z" || row["evidence_class"] != focusUnclassified || row["batch"] != "focus-oct" || row["ordinal"] != "3" ||
		row["sub_account"] != "synthetic-sub-a" || row["service"] != "SyntheticCompute" {
		t.Fatalf("row %v", row)
	}
	account := jsonObject(jsonList(body["accounts"])[0])
	if account["id"] != pyDigest([]any{SampleWorkspace, w.provider, "synthetic-account-a", "synthetic-sub-a"}) || account["id"] != row["account"] || account["rows"] != json.Number("3") {
		t.Fatalf("account %v", account)
	}
	effective := w.validOverview(t, w.a, "?basis=effective_cost&period=2026-10&provider="+w.provider+"&account="+account["id"].(string))
	if effective["row_count"] != json.Number("3") || effective["snapshot"] == body["snapshot"] || effective["source_snapshot"] != body["source_snapshot"] {
		t.Fatalf("a narrowed selection %v", effective["selection"])
	}
	none := w.validOverview(t, w.a, "?q=nobody")
	if none["account_matches"] != json.Number("0") || none["account_count"] != json.Number("1") || none["row_count"] != json.Number("3") {
		t.Fatalf("a search %v %v", none["account_matches"], none["account_count"])
	}
	if found := w.validOverview(t, w.a, "?q=SYNTHETIC-SUB"); found["account_matches"] != json.Number("1") {
		t.Fatalf("a case-insensitive search %v", found["account_matches"])
	}
}

func TestFocusOverviewPagesAgainstItsSnapshot(t *testing.T) {
	w := focusOverviewWorld(t, 28)
	first := w.validOverview(t, w.a, "")
	if first["row_count"] != json.Number("30") || first["next_after"] != json.Number("25") || len(jsonList(first["rows"])) != 25 {
		t.Fatalf("the first page %v %v", first["row_count"], first["next_after"])
	}
	if m := measureOf(first, "billed_cost"); m["coefficient"] != "200000000000000028" {
		t.Fatalf("the sum %v", m)
	}
	snapshot := first["snapshot"].(string)
	second := w.validOverview(t, w.a, "?after=25&snapshot="+snapshot)
	if len(jsonList(second["rows"])) != 5 || second["next_after"] != nil || jsonObject(jsonList(second["rows"])[0])["ordinal"] != "26" || second["snapshot"] != snapshot {
		t.Fatalf("the second page %v", second["rows"])
	}
	refusals := map[string]struct {
		status int
		code   string
	}{
		"?after=25":        {http.StatusConflict, focusSnapshotNeed},
		"?account_after=1": {http.StatusConflict, focusSnapshotNeed},
		"?after=25&snapshot=" + strings.Repeat("0", 64): {http.StatusConflict, focusSnapshotMoved},
		"?after=31&snapshot=" + snapshot:                {http.StatusBadRequest, focusPageBad},
		"?account_after=2&snapshot=" + snapshot:         {http.StatusBadRequest, focusPageBad},
		"?after=10001&snapshot=" + snapshot:             {http.StatusBadRequest, focusRequestBad},
		"?after=-1":                                     {http.StatusBadRequest, focusRequestBad},
		"?provider=aws":                                 {http.StatusBadRequest, focusUnselectable},
		"?period=2026-11":                               {http.StatusBadRequest, focusUnselectable},
		"?account=" + strings.Repeat("a", 64):           {http.StatusBadRequest, focusUnselectable},
		"?period=2026-13":                               {http.StatusBadRequest, focusRequestBad},
		"?basis=list_cost":                              {http.StatusBadRequest, focusRequestBad},
		"?account=ABC":                                  {http.StatusBadRequest, focusRequestBad},
		"?workspace=other":                              {http.StatusBadRequest, focusRequestBad},
		"?period=all&period=all":                        {http.StatusBadRequest, focusRequestBad},
		"?period":                                       {http.StatusBadRequest, focusRequestBad},
		"?q=" + strings.Repeat("x", 129):                {http.StatusBadRequest, focusRequestBad},
		"?snapshot=xyz":                                 {http.StatusBadRequest, focusRequestBad},
		"?q=%zz":                                        {http.StatusBadRequest, focusRequestBad},
		"?a=1&b=2&c=3&d=4&e=5&f=6&g=7&h=8&i=9":          {http.StatusBadRequest, focusRequestBad},
	}
	for query, want := range refusals {
		got := w.overview(w.a, query)
		if got.status != want.status || got.body["error"] != want.code || got.body["request_id"] == nil {
			t.Errorf("%s: %d %s", query, got.status, got.raw)
		}
	}
	golden(t, map[string]any{"cases": []any{map[string]any{"query": "", "body": rawJSON(t, w.overview(w.a, "").raw)},
		map[string]any{"query": "after=25&snapshot=" + snapshot, "body": rawJSON(t, w.overview(w.a, "?after=25&snapshot="+snapshot).raw)}}})
}

func rawJSON(t *testing.T, raw string) json.RawMessage {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return json.RawMessage(strings.TrimSpace(raw))
}

func golden(t *testing.T, v any) {
	t.Helper()
	goldenAt(t, focusGoldenPath, v)
}

func goldenAt(t *testing.T, path string, v any) {
	t.Helper()
	made, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	made = append(made, '\n')
	if os.Getenv("HB_UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, made, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	kept, err := os.ReadFile(path)
	if err != nil || string(kept) != string(made) {
		t.Fatalf("the console fixture differs from the Go response; rerun with HB_UPDATE_GOLDEN=1 and the console test (%v)", err)
	}
}

func TestFocusOverviewIsGatedAndBoundToTheSessionWorkspace(t *testing.T) {
	w := focusOverviewWorld(t, 0)
	w.code(t, "no session", w.overview(actor{}, ""), http.StatusUnauthorized, string(commands.Unauthenticated))
	w.code(t, "a post", w.do(http.MethodPost, focusOverviewPath, "", func(r *http.Request) { r.AddCookie(w.a.cookie) }), http.StatusNotFound, string(commands.UnsupportedCommand))
	if head := w.do(http.MethodHead, focusOverviewPath, "", func(r *http.Request) { r.AddCookie(w.a.cookie) }); head.status != http.StatusNotFound {
		t.Fatalf("head %d", head.status)
	}
	if err := w.s.admin.RevokeGrant("reader-"+SampleAdmin, 1); err != nil {
		t.Fatal(err)
	}
	w.code(t, "no reader grant", w.overview(w.a, ""), http.StatusForbidden, string(commands.PermissionDenied))
	w.s.domain.RLock()
	other, err := w.s.focusOverview("other-workspace", &url.URL{})
	mine, mineErr := w.s.focusOverview(SampleWorkspace, &url.URL{})
	w.s.domain.RUnlock()
	if err != nil || mineErr != nil || other["row_count"] != 0 || other["authorized_rows"] != 0 || mine["row_count"] != 2 {
		t.Fatalf("another workspace %v %v %v %v", other["row_count"], mine["row_count"], err, mineErr)
	}
	if other["snapshot"] == mine["snapshot"] || len(jsonList(other["rows"])) != 0 {
		t.Fatal("another workspace shares the snapshot")
	}
}

func TestOnlyASampleStartAnswersTheReadersNatively(t *testing.T) {
	native := []string{focusOverviewPath, focusCommitmentsPath, focusMarketplacePath, focusReceiptsPath, focusStatusPath, focusConnectionsPath}
	none := setup(t, SeedNone).ready()
	for _, path := range ReaderPaths {
		none.code(t, "a non-sample start "+path, none.do(http.MethodGet, path, "", nil), http.StatusNotFound, string(commands.UnsupportedCommand))
	}
	var got seen
	up := upstream(t, &got)
	routes := map[string]string{}
	for _, path := range ReaderPaths {
		routes[path] = up.URL
	}
	proxied := readerWorldWith(t, routes)
	cookie, _ := proxied.login()
	for _, path := range ReaderPaths {
		if r := proxied.do(http.MethodGet, path, "", func(r *http.Request) { r.AddCookie(cookie) }); r.status != 200 || r.raw != `{"ok":true}` || got.url != path {
			t.Fatalf("a configured reader %s is still proxied %d %s", path, r.status, r.raw)
		}
	}
	sample := setup(t, SeedSample).ready()
	cookie, _ = sample.login()
	for _, path := range native {
		if r := sample.do(http.MethodGet, path, "", func(r *http.Request) { r.AddCookie(cookie) }); r.status != http.StatusOK || !strings.Contains(r.raw, `"row_count":0,`) && !strings.Contains(r.raw, `"total":0,`) {
			t.Fatalf("an empty sample %s %d %s", path, r.status, r.raw)
		}
	}
}

func TestFocusCoefficientsAreExactOrRefused(t *testing.T) {
	for text, want := range map[string]string{"0.000000000000000001": "1", "-0.100001": "-100001000000000000", "2": "2000000000000000000", "-0": "0",
		"99999999999999999999.999999999999999999": "99999999999999999999999999999999999999"} {
		if got, err := focusCoefficient(text); err != nil || got.String() != want {
			t.Errorf("%s: %v %v", text, got, err)
		}
	}
	for _, text := range []string{"0.0000000000000000001", "100000000000000000000", "1e5", "", "+1", "1.", ".5", "0x1", strings.Repeat("1", 129)} {
		if _, err := focusCoefficient(text); !errors.Is(err, errFocusSource) {
			t.Errorf("%q accepted", text)
		}
	}
	big19 := []*focusFact{focusFactFor("p", "USD", "2026-10", "99999999999999999999999999999999999999"), focusFactFor("p", "USD", "2026-10", "1")}
	if _, err := focusAmounts(big19); !errors.Is(err, errFocusBound) {
		t.Fatalf("an overflowing sum %v", err)
	}
	many := make([]*focusFact, focusCountCap+1)
	for i := range many {
		many[i] = focusFactFor("p", "USD", "2026-10", "1")
	}
	if _, err := focusProject("w", focusSelection{period: "all", basis: "billed_cost"}, focusCollected{facts: many}, start); !errors.Is(err, errFocusBound) {
		t.Fatalf("more rows than the console counts %v", err)
	}
}

func TestPythonCanonicalDigests(t *testing.T) {
	list := []any{"ws-1", "sample-provider-01", "acct \"a\"\\ é\U0001F600<&>\n\x7f", nil}
	if got := pyDigest(list); got != "0ebc53ff971c6cc36702b7ae3c0421b165a2000bebae27f0fffcc2ef3508a6d7" {
		t.Fatalf("account digest %s", got)
	}
	q := focusSelection{period: "all", basis: "billed_cost"}
	if got := pyDigest(map[string]any{"projection": 2, "source": strings.Repeat("a", 64), "selection": q.identity()}); got != "9b493d191cbf06fb19db47898f8ec329ab9c4823e0d19e536a3e6e8fb6cf1f79" {
		t.Fatalf("snapshot digest %s", got)
	}
}

func focusFactFor(provider, currency, month, coefficient string) *focusFact {
	n, _ := new(big.Int).SetString(coefficient, 10)
	return &focusFact{id: strings.Repeat("1", 64), run: "r", batch: "r", ordinal: 1, month: month, account: pyDigest([]any{provider}), provider: provider, billing: "b", currency: currency,
		billingStart: "x", billingEnd: "x", chargeStart: "x", chargeEnd: "x", numbers: map[string]*big.Int{"billed_cost": n}}
}

func TestProviderTotalsEqualOverallTotals(t *testing.T) {
	random := rand.New(rand.NewSource(485))
	for seed := 0; seed < 300; seed++ {
		var facts []*focusFact
		for i := random.Intn(80); i >= 0; i-- {
			f := focusFactFor([]string{"p1", "p2", "p3"}[random.Intn(3)], []string{"USD", "EUR", "KRW"}[random.Intn(3)], []string{"2026-09", "2026-10"}[random.Intn(2)], "0")
			for _, basis := range focusBases {
				if random.Intn(5) == 0 {
					delete(f.numbers, basis)
					continue
				}
				n := new(big.Int).Rand(random, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(1+random.Intn(30))), nil))
				if random.Intn(2) == 0 {
					n.Neg(n)
				}
				f.numbers[basis] = n
			}
			f.ordinal = i + 1
			facts = append(facts, f)
		}
		body, err := focusProject("w", focusSelection{period: "all", basis: "billed_cost"}, focusCollected{facts: facts, snapshot: strings.Repeat("a", 64), versions: []string{}}, start)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(body)
		decoded, _ := decodeOverview(raw)
		if problems := validOverviewBody(decoded, url.Values{}); len(problems) > 0 {
			t.Fatalf("seed %d: %v", seed, problems)
		}
	}
}

func TestFocusOverviewNamesAProviderOnlyFromOneDistinctProviderName(t *testing.T) {
	w := focusOverviewWorld(t, 0)
	body := w.validOverview(t, w.a, "")
	names := jsonList(body["provider_names"])
	if len(names) != 1 || jsonObject(names[0])["provider"] != w.provider || jsonObject(names[0])["name"] != "SyntheticProvider" {
		t.Fatalf("provider_names %v", body["provider_names"])
	}
	text := func(v string) *string { return &v }
	facts := []*focusFact{{provider: "p-1", providerName: text("AWS")}, {provider: "p-1", providerName: text(" AWS ")}, {provider: "p-2", providerName: text("Microsoft Azure")},
		{provider: "p-2", providerName: text("Google Cloud")}, {provider: "p-3"}, {provider: "p-4", providerName: text(strings.Repeat("n", 129))}, {provider: "p-5", providerName: text("  ")},
		{provider: "p-6", providerName: text(strings.Repeat("名", 128))}, {provider: "p-7", providerName: text(strings.Repeat("\U0001F600", 128))},
		{provider: "p-8", providerName: text(strings.Repeat("\U0001F600", 129))}, {provider: "p-9", providerName: text("\uFEFF")}, {provider: "p-a", providerName: text("\uFEFF\u3000VMware\uFEFF")}}
	got, _ := json.Marshal(focusProviderNames(facts))
	if want := `[{"name":"AWS","provider":"p-1"},{"name":"` + strings.Repeat("名", 128) + `","provider":"p-6"},{"name":"` + strings.Repeat("\U0001F600", 128) + `","provider":"p-7"},{"name":"VMware","provider":"p-a"}]`; string(got) != want {
		t.Fatalf("names %s", got)
	}
	if got, _ := json.Marshal(focusProviderNames(nil)); string(got) != "[]" {
		t.Fatalf("no rows %s", got)
	}
	c := &overviewCheck{}
	c.providerNames([]any{map[string]any{"provider": "unknown", "name": "X"}}, map[string]any{"providers": []any{}})
	if len(c.problems) != 1 {
		t.Fatalf("an unknown provider passed the mirror check: %v", c.problems)
	}
}
