package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const receiptsGoldenPath = "../../console/src/modules/sources/pages/import-review/native-receipts.fixture.json"

func (w intakeWorld) validReceipts(t *testing.T, query string) map[string]any {
	t.Helper()
	got := w.reader(w.a, focusReceiptsPath+query)
	if got.status != http.StatusOK {
		t.Fatalf("%s: %d %s", query, got.status, got.raw)
	}
	body, err := decodeOverview([]byte(got.raw))
	if err != nil {
		t.Fatal(err)
	}
	values, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if !values.Has("view") {
		values.Set("view", "imports")
	}
	if problems := validReceiptsBody(body, values); len(problems) > 0 {
		t.Fatalf("%s: the console parser would refuse it: %v", query, problems)
	}
	return body
}

func (w intakeWorld) validStatus(t *testing.T, scope map[string]any) map[string]any {
	t.Helper()
	got := w.reader(w.a, focusStatusPath)
	if got.status != http.StatusOK {
		t.Fatalf("status: %d %s", got.status, got.raw)
	}
	body, err := decodeOverview([]byte(got.raw))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validStatusBody(body, scope); len(problems) > 0 {
		t.Fatalf("the console status parser would refuse it: %v", problems)
	}
	return body
}

func foreignFocusUpload(w intakeWorld, t *testing.T) {
	t.Helper()
	other := intake.Spec{ID: "foreign-focus", Subject: intake.Subject{WorkspaceID: "other-workspace", Provider: w.provider, Scope: focusScope, Period: "2026-10"}, Document: "d",
		Kind: intake.EventKeys, Revision: 1, Bytes: strings.Repeat("b", 64), Role: intake.Original, Holds: intake.Empty, Size: 1, Expanded: 1, Location: "x", Scan: intake.Passed,
		Syntax: intake.Passed, Bodies: intake.Passed, Sender: "s", Recipient: "r", OriginalNumber: "n", StatedTotals: map[string]string{"USD": "0"},
		Uploader: intake.Actor{ID: "someone", Kind: intake.Human}, Profile: w.s.chargeProducer.focus.profile.ID()}
	if _, _, err := w.s.chargeProducer.intake.Register(other); err != nil {
		t.Fatal(err)
	}
}

func TestFocusReceiptsListTheWorkspaceFocusDeliveries(t *testing.T) {
	w := focusOverviewWorld(t, 1)
	foreignFocusUpload(w, t)
	body := w.validReceipts(t, "")
	records := jsonList(body["records"])
	if body["total"] != json.Number("1") || len(records) != 1 || body["audience"] != "tenant" || body["member_count"] != json.Number("1") {
		t.Fatalf("receipts %v", body)
	}
	r := jsonObject(records[0])
	if r["kind"] != "delivery" || r["stage"] != "sealed" || r["window_start"] != "2026-10-01T00:00:00Z" || r["window_end"] != "2026-11-01T00:00:00Z" ||
		r["focus_version"] != "1.2" || r["declared_rows"] != "3" || r["source_revision"] != "1" || r["connection"] != nil || r["format"] != nil ||
		r["mapping_digest"] != focus12Mapping() || r["received_at"] != "2026-11-16T09:00:00Z" || strings.Contains(r["file_digest"].(string), "bbbb") {
		t.Fatalf("record %v", r)
	}
	id := r["id"].(string)
	if prefixed := w.validReceipts(t, "?q="+id[:6]); prefixed["total"] != json.Number("1") {
		t.Fatalf("an ID prefix %v", prefixed["total"])
	}
	if none := w.validReceipts(t, "?q=zz"); none["total"] != json.Number("0") || none["snapshot"] == body["snapshot"] {
		t.Fatalf("no match %v", none["total"])
	}
	for _, view := range []string{"quarantine", "completeness", "extraction"} {
		other := w.validReceipts(t, "?view="+view)
		if other["auth_scope"] != body["auth_scope"] || other["permission_revision"] != body["permission_revision"] {
			t.Fatalf("%s changes the scope", view)
		}
	}
	if q := w.validReceipts(t, "?view=quarantine"); q["total"] != json.Number("0") {
		t.Fatalf("quarantine %v", q["total"])
	}
	if c := w.validReceipts(t, "?view=completeness"); c["total"] != nil || jsonObject(c["capabilities"])["completeness"] != "unavailable" {
		t.Fatalf("completeness %v", c)
	}
	snapshot, revision := body["snapshot"].(string), body["permission_revision"].(string)
	pinnedQuery := "view=imports&q=&after=0&snapshot=" + snapshot + "&permission_revision=" + revision
	w.validReceipts(t, "?"+pinnedQuery)
	w.refusals(t, focusReceiptsPath, map[string][2]any{
		"?after=1":              {http.StatusConflict, focusSnapshotNeed},
		"?snapshot=" + snapshot: {http.StatusConflict, focusSnapshotNeed},
		"?after=2&snapshot=" + snapshot + "&permission_revision=" + revision:                 {http.StatusBadRequest, focusPageBad},
		"?snapshot=" + snapshot + "&permission_revision=" + strings.Repeat("0", 64):          {http.StatusConflict, focusSnapshotMoved},
		"?view=extraction&after=1&snapshot=" + snapshot + "&permission_revision=" + revision: {http.StatusConflict, focusSnapshotMoved},
		"?view=other":                   {http.StatusBadRequest, focusRequestBad},
		"?view=":                        {http.StatusBadRequest, focusRequestBad},
		"?q=UPPER":                      {http.StatusBadRequest, focusRequestBad},
		"?after=01":                     {http.StatusBadRequest, focusRequestBad},
		"?after=10001":                  {http.StatusBadRequest, focusRequestBad},
		"?snapshot=xyz":                 {http.StatusBadRequest, focusRequestBad},
		"?workspace=other":              {http.StatusBadRequest, focusRequestBad},
		"?view=imports&view=quarantine": {http.StatusBadRequest, focusRequestBad},
		"?a=1&b=2&c=3&d=4&e=5&f=6":      {http.StatusBadRequest, focusRequestBad},
	})
	scope := map[string]any{"audience": body["audience"], "member_count": body["member_count"], "auth_scope": body["auth_scope"], "permission_revision": body["permission_revision"]}
	status := w.validStatus(t, scope)
	if status["row_count"] != json.Number("3") || status["delivery_count"] != json.Number("1") || jsonList(status["versions"])[0] != "1.2" ||
		jsonObject(status["provenance"])[focusUnclassified] != json.Number("3") {
		t.Fatalf("status %v", status)
	}
	period := jsonObject(jsonList(status["periods"])[0])
	provider := jsonObject(jsonList(status["providers"])[0])
	if period["window_start"] != "2026-10-01T00:00:00Z" || period["row_count"] != json.Number("3") || provider["provider"] != w.provider {
		t.Fatalf("status groups %v %v", period, provider)
	}
	w.refusals(t, focusStatusPath, map[string][2]any{"?view=imports": {http.StatusBadRequest, focusRequestBad}})
	goldenAt(t, receiptsGoldenPath, map[string]any{"cases": []any{
		map[string]any{"view": "imports", "query": "", "body": rawJSON(t, w.reader(w.a, focusReceiptsPath).raw)},
		map[string]any{"view": "quarantine", "query": "view=quarantine", "body": rawJSON(t, w.reader(w.a, focusReceiptsPath+"?view=quarantine").raw)},
		map[string]any{"view": "completeness", "query": "view=completeness", "body": rawJSON(t, w.reader(w.a, focusReceiptsPath+"?view=completeness").raw)},
		map[string]any{"view": "imports", "query": pinnedQuery, "body": rawJSON(t, w.reader(w.a, focusReceiptsPath+"?"+pinnedQuery).raw)}},
		"status": rawJSON(t, w.reader(w.a, focusStatusPath).raw)})
}

func TestFocusReceiptsAreGatedAndBoundToTheSessionWorkspace(t *testing.T) {
	w := focusOverviewWorld(t, 0)
	foreignFocusUpload(w, t)
	for _, path := range []string{focusReceiptsPath, focusStatusPath} {
		w.code(t, path+" without a session", w.reader(actor{}, path), http.StatusUnauthorized, string(commands.Unauthenticated))
		w.code(t, path+" as a post", w.do(http.MethodPost, path, "", func(r *http.Request) { r.AddCookie(w.a.cookie) }), http.StatusNotFound, string(commands.UnsupportedCommand))
	}
	w.s.domain.RLock()
	theirs, theirErr := w.s.focusDeliveries("other-workspace")
	ours, ourErr := w.s.focusDeliveries(SampleWorkspace)
	other, otherErr := w.s.chargeProducer.focusRows("other-workspace")
	w.s.domain.RUnlock()
	if theirErr != nil || ourErr != nil || otherErr != nil || len(theirs) != 1 || len(ours) != 1 || theirs[0]["id"] == ours[0]["id"] || theirs[0]["file_digest"] == ours[0]["file_digest"] {
		t.Fatalf("deliveries %v %v", theirs, ours)
	}
	body := w.validReceipts(t, "")
	if strings.Contains(w.reader(w.a, focusReceiptsPath).raw, strings.Repeat("b", 64)) || body["total"] != json.Number("1") {
		t.Fatal("another workspace's delivery is visible")
	}
	member := readerScope{workspace: "other-workspace", user: "someone", role: "admin"}
	status, err := focusStatusBody(member, other, start)
	if err != nil || status["row_count"] != 0 || status["auth_scope"] == body["auth_scope"] {
		t.Fatalf("another workspace's status %v %v", status, err)
	}
	if err := w.s.admin.RevokeGrant("reader-"+SampleAdmin, 1); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{focusReceiptsPath, focusStatusPath} {
		w.code(t, path+" without the reader grant", w.reader(w.a, path), http.StatusForbidden, string(commands.PermissionDenied))
	}
}

func TestReceiptScopeFollowsTheGateAnswer(t *testing.T) {
	base := readerScope{workspace: "w", user: "u", role: "admin", epoch: 1, membership: 1}
	seen := map[any]bool{base.receiptScope()["permission_revision"]: true}
	for _, changed := range []readerScope{{workspace: "w", user: "u", role: "member", epoch: 1, membership: 1}, {workspace: "w", user: "u", role: "admin", epoch: 2, membership: 1},
		{workspace: "w", user: "u", role: "admin", epoch: 1, membership: 2}} {
		revision := changed.receiptScope()["permission_revision"]
		if seen[revision] || changed.receiptScope()["auth_scope"] != base.receiptScope()["auth_scope"] {
			t.Fatalf("%v keeps the permission revision", changed)
		}
		seen[revision] = true
	}
	if (readerScope{workspace: "w", user: "v"}).receiptScope()["auth_scope"] == base.receiptScope()["auth_scope"] {
		t.Fatal("another actor shares the auth scope")
	}
	for period, ok := range map[string]bool{"2026-12": true, "2026-13": false, "2026": false, "december": false} {
		start, end, got := focusMonthWindow(period)
		if got != ok || ok && (start >= end || !strings.HasSuffix(start, "-01T00:00:00Z")) {
			t.Errorf("%s: %s %s %v", period, start, end, got)
		}
	}
	if start, end, _ := focusMonthWindow("2026-12"); start != "2026-12-01T00:00:00Z" || end != "2027-01-01T00:00:00Z" {
		t.Fatalf("a year end %s %s", start, end)
	}
}

func TestReceiptsNeedAnIntakeRightBesidesTheReaderGrant(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(MemberLogin, pw)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	read := func(login, path string) reply {
		return f.do(http.MethodGet, path, "", func(r *http.Request) { r.AddCookie(f.as(login).cookie) })
	}
	done := f.approveRequest(second, f.requestGrant(root, SampleMember, nil))
	if done.status != http.StatusOK || done.body["business_state"] != "granted" {
		t.Fatalf("grant %s", done.raw)
	}
	if r := read(MemberLogin, focusOverviewPath); r.status != http.StatusOK {
		t.Fatalf("the reader grant opens the overview %d %s", r.status, r.raw)
	}
	for _, path := range []string{focusReceiptsPath, focusStatusPath, focusConnectionsPath} {
		r := read(MemberLogin, path)
		request, _ := r.body["request_id"].(string)
		if r.status != http.StatusForbidden || r.body["error"] != string(commands.PermissionDenied) || len(request) != 32 || strings.Contains(r.raw, "auth_scope") {
			t.Errorf("a reader without an intake right reads %s: %d %s", path, r.status, r.raw)
		}
		if r := read(AdminLogin, path); r.status != http.StatusOK {
			t.Errorf("an administrator with intake rights %s: %d %s", path, r.status, r.raw)
		}
	}
	for _, path := range []string{focusCommitmentsPath, focusMarketplacePath} {
		if r := read(MemberLogin, path); r.status != http.StatusOK {
			t.Errorf("the reader grant opens %s: %d %s", path, r.status, r.raw)
		}
	}
}
