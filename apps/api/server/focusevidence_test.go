package server

import (
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	commitmentsGoldenPath = "../../console/src/modules/pricing/pages/commitment-benefits/native-commitments.fixture.json"
	marketplaceGoldenPath = "../../console/src/modules/pricing/pages/marketplace/native-marketplace.fixture.json"
)

func (w intakeWorld) reader(a actor, path string) reply {
	w.t.Helper()
	return w.do(http.MethodGet, path, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set("X-HB-Local-Client", "1")
	})
}

func (w intakeWorld) validReader(t *testing.T, path, query string, valid func(map[string]any, url.Values) []string) map[string]any {
	t.Helper()
	got := w.reader(w.a, path+query)
	if got.status != http.StatusOK {
		t.Fatalf("%s%s: %d %s", path, query, got.status, got.raw)
	}
	body, err := decodeOverview([]byte(got.raw))
	if err != nil {
		t.Fatal(err)
	}
	values, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if problems := valid(body, values); len(problems) > 0 {
		t.Fatalf("%s%s: the console parser would refuse it: %v", path, query, problems)
	}
	return body
}

func (w intakeWorld) refusals(t *testing.T, path string, cases map[string][2]any) {
	t.Helper()
	for query, want := range cases {
		got := w.reader(w.a, path+query)
		request, _ := got.body["request_id"].(string)
		if got.status != want[0] || got.body["error"] != want[1] || len(request) != 32 || strings.Trim(request, "0123456789abcdef") != "" {
			t.Errorf("%s%s: %d %s", path, query, got.status, got.raw)
		}
	}
}

func TestFocusCommitmentsShowEveryRowUnidentifiedWithExactTotals(t *testing.T) {
	w := focusOverviewWorld(t, 1)
	body := w.validReader(t, focusCommitmentsPath, "", validCommitmentsBody)
	if body["row_count"] != json.Number("3") || body["unidentified_rows"] != json.Number("3") || body["identified_rows"] != json.Number("0") || body["group_count"] != json.Number("0") {
		t.Fatalf("counts %v", body)
	}
	reasons := jsonObject(body["unidentified_reasons"])
	if reasons[focusUnmappedVersion] != json.Number("3") || reasons["absent"] != json.Number("0") {
		t.Fatalf("reasons %v", reasons)
	}
	amount := jsonObject(jsonList(body["unidentified_amounts"])[0])
	for _, basis := range focusBases {
		if m := jsonObject(amount[basis]); m["coefficient"] != "200000000000000001" || m["present"] != json.Number("3") {
			t.Fatalf("%s %v", basis, m)
		}
	}
	if jsonList(body["versions"])[0] != "1.2" || jsonList(jsonObject(body["options"])["providers"])[0] != w.provider || body["company"] != nil {
		t.Fatalf("versions %v options %v", body["versions"], body["options"])
	}
	account := jsonObject(jsonList(body["accounts"])[0])
	if account["rows"] != json.Number("3") || account["id"] != pyDigest([]any{SampleWorkspace, w.provider, "synthetic-account-a", "synthetic-sub-a"}) {
		t.Fatalf("account %v", account)
	}
	narrowed := w.validReader(t, focusCommitmentsPath, "?provider="+w.provider+"&period=2026-10&account="+account["id"].(string), validCommitmentsBody)
	if narrowed["snapshot"] == body["snapshot"] || narrowed["source_snapshot"] != body["source_snapshot"] || narrowed["unidentified_rows"] != json.Number("3") {
		t.Fatalf("narrowed %v", narrowed["selection"])
	}
	snapshot := body["snapshot"].(string)
	w.validReader(t, focusCommitmentsPath, "?account_after=1&snapshot="+snapshot, validCommitmentsBody)
	w.refusals(t, focusCommitmentsPath, map[string][2]any{
		"?provider=AWS":                         {http.StatusBadRequest, focusUnselectable},
		"?period=2026-11":                       {http.StatusBadRequest, focusUnselectable},
		"?group=" + strings.Repeat("a", 64):     {http.StatusConflict, focusSnapshotNeed},
		"?row_after=1":                          {http.StatusBadRequest, focusRequestBad},
		"?group=xyz&snapshot=" + snapshot:       {http.StatusBadRequest, focusRequestBad},
		"?after=1":                              {http.StatusConflict, focusSnapshotNeed},
		"?after=1&snapshot=" + snapshot:         {http.StatusBadRequest, focusPageBad},
		"?account_after=2&snapshot=" + snapshot: {http.StatusBadRequest, focusPageBad},
		"?group=" + strings.Repeat("a", 64) + "&snapshot=" + snapshot: {http.StatusBadRequest, focusUnselectable},
		"?snapshot=" + strings.Repeat("0", 64):                        {http.StatusConflict, focusSnapshotMoved},
		"?row=1":                                                      {http.StatusBadRequest, focusRequestBad},
		"?a=1&b=2&c=3&d=4&e=5&f=6&g=7&h=8&i=9&j=10&k=11":              {http.StatusBadRequest, focusRequestBad},
	})
	console := "provider=&period=all"
	paged := console + "&account_after=1&snapshot=" + snapshot
	w.validReader(t, focusCommitmentsPath, "?"+console, validCommitmentsBody)
	goldenAt(t, commitmentsGoldenPath, map[string]any{"cases": []any{map[string]any{"query": console, "body": rawJSON(t, w.reader(w.a, focusCommitmentsPath+"?"+console).raw)},
		map[string]any{"query": paged, "body": rawJSON(t, w.reader(w.a, focusCommitmentsPath+"?"+paged).raw)}}})
}

func TestFocusMarketplaceShowsNoCandidatesForFocus12Rows(t *testing.T) {
	w := focusOverviewWorld(t, 1)
	body := w.validReader(t, focusMarketplacePath, "?provider=", validMarketplaceBody)
	counts := jsonObject(body["counts"])
	if counts["candidate"] != json.Number("0") || counts["no_difference"] != json.Number("0") || counts["unknown"] != json.Number("3") || len(jsonList(body["rows"])) != 0 {
		t.Fatalf("counts %v", counts)
	}
	unknown := jsonObject(jsonList(body["unknown_amounts"])[0])
	if m := jsonObject(unknown["billed_cost"]); m["coefficient"] != "200000000000000001" || len(jsonList(body["candidate_amounts"])) != 0 {
		t.Fatalf("unknown %v", unknown)
	}
	snapshot := body["snapshot"].(string)
	w.refusals(t, focusMarketplacePath, map[string][2]any{
		"?provider=AWS":                   {http.StatusBadRequest, focusUnselectable},
		"?row=" + strings.Repeat("a", 64): {http.StatusConflict, focusSnapshotNeed},
		"?row=ABC":                        {http.StatusBadRequest, focusRequestBad},
		"?provider=&row=" + strings.Repeat("a", 64) + "&snapshot=" + snapshot: {http.StatusBadRequest, focusUnselectable},
		"?after=1&snapshot=" + snapshot:                                       {http.StatusBadRequest, focusPageBad},
		"?provider=&snapshot=" + strings.Repeat("0", 64):                      {http.StatusConflict, focusSnapshotMoved},
		"?group=" + strings.Repeat("a", 64):                                   {http.StatusBadRequest, focusRequestBad},
	})
	console := "provider=&period=all"
	w.validReader(t, focusMarketplacePath, "?"+console, validMarketplaceBody)
	goldenAt(t, marketplaceGoldenPath, map[string]any{"cases": []any{map[string]any{"query": console, "body": rawJSON(t, w.reader(w.a, focusMarketplacePath+"?"+console).raw)}}})
}

func TestFocusEvidenceReadsAreGatedAndBoundToTheSessionWorkspace(t *testing.T) {
	w := focusOverviewWorld(t, 0)
	for _, path := range []string{focusCommitmentsPath, focusMarketplacePath} {
		w.code(t, path+" without a session", w.reader(actor{}, path), http.StatusUnauthorized, string(commands.Unauthenticated))
		w.code(t, path+" as a post", w.do(http.MethodPost, path, "", func(r *http.Request) { r.AddCookie(w.a.cookie) }), http.StatusNotFound, string(commands.UnsupportedCommand))
	}
	w.s.domain.RLock()
	other, otherErr := w.s.chargeProducer.focusRows("other-workspace")
	mine, mineErr := w.s.chargeProducer.focusRows(SampleWorkspace)
	w.s.domain.RUnlock()
	if otherErr != nil || mineErr != nil {
		t.Fatal(otherErr, mineErr)
	}
	q := focusSelection{period: "all", basis: "billed_cost"}
	for name, project := range map[string]func(string, focusCollected) (map[string]any, error){
		"commitments": func(ws string, c focusCollected) (map[string]any, error) {
			return focusCommitments(ws, q, "", 0, c, start)
		},
		"marketplace": func(ws string, c focusCollected) (map[string]any, error) {
			return focusMarketplace(ws, q, "", c, start)
		},
	} {
		theirs, err := project("other-workspace", other)
		ours, oursErr := project(SampleWorkspace, mine)
		if err != nil || oursErr != nil || theirs["row_count"] != 0 || theirs["authorized_rows"] != 0 || ours["row_count"] != 2 || theirs["snapshot"] == ours["snapshot"] {
			t.Fatalf("%s: another workspace %v %v %v %v", name, theirs["row_count"], ours["row_count"], err, oursErr)
		}
	}
	if err := w.s.admin.RevokeGrant("reader-"+SampleAdmin, 1); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{focusCommitmentsPath, focusMarketplacePath} {
		w.code(t, path+" without the reader grant", w.reader(w.a, path), http.StatusForbidden, string(commands.PermissionDenied))
	}
}

func TestFocusEvidenceSumsAreBoundedLikeThePythonReader(t *testing.T) {
	large := "9" + strings.Repeat("0", 37)
	facts := []*focusFact{}
	for i := 0; i < 11; i++ {
		facts = append(facts, focusFactFor("p", "USD", "2026-10", large))
	}
	q := focusSelection{period: "all", basis: "billed_cost"}
	source := focusCollected{facts: facts, snapshot: strings.Repeat("a", 64), versions: []string{}}
	body, err := focusCommitments("w", q, "", 0, source, start)
	if err != nil {
		t.Fatal(err)
	}
	want := new(big.Int).Mul(big.NewInt(11), func() *big.Int { n, _ := new(big.Int).SetString(large, 10); return n }())
	if got := jsonObject(jsonObject(toAnyList(body["unidentified_amounts"])[0])["billed_cost"])["coefficient"]; got != want.String() {
		t.Fatalf("a sum above 10^38 %v", got)
	}
	huge := []*focusFact{}
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(37), nil)
	for i := 0; i < 10000; i++ {
		f := focusFactFor("p", "USD", "2026-10", "0")
		f.numbers["billed_cost"] = new(big.Int).Sub(new(big.Int).Mul(limit, big.NewInt(10)), big.NewInt(1))
		huge = append(huge, f)
	}
	if _, err := focusMarketplace("w", q, "", focusCollected{facts: huge, snapshot: strings.Repeat("a", 64), versions: []string{}}, start); err != nil {
		t.Fatalf("10000 rows below 10^38 stay below 10^50 %v", err)
	}
	over := append([]*focusFact{}, huge...)
	over = append(over, focusFactFor("p", "USD", "2026-10", "1"))
	if _, err := focusMarketplace("w", q, "", focusCollected{facts: over, snapshot: strings.Repeat("a", 64), versions: []string{}}, start); !errors.Is(err, errFocusBound) {
		t.Fatalf("more rows than the console counts %v", err)
	}
}

func toAnyList(v any) []any {
	switch x := v.(type) {
	case []map[string]any:
		out := []any{}
		for _, item := range x {
			out = append(out, item)
		}
		return out
	default:
		return jsonList(v)
	}
}
