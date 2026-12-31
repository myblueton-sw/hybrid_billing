package server

import (
	"encoding/json"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/focusconn"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const (
	connectionsGoldenPath = "../../console/src/modules/onboarding/pages/retained-connections/native-connections.fixture.json"
	hubGoldenPath         = "../../console/src/modules/onboarding/setup/connections.fixture.json"
)

var connectionRecordKeys = []string{"id", "connection", "focus_version", "grain", "window_start", "window_end", "registered_domains", "semantic_profile",
	"allowed_lateness_seconds", "replacement_limit"}

func receiptMicros(v any) bool {
	s, _ := v.(string)
	m := receiptInstant.FindStringSubmatch(s)
	return receiptISO(v) && (m == nil || len(m[5]) <= 6)
}

func (c *overviewCheck) connectionRecord(r map[string]any) {
	c.need(exactKeys(r, connectionRecordKeys), "record keys %v", r)
	name, _ := r["connection"].(string)
	version, _ := r["focus_version"].(string)
	c.need(evidenceSha(r["id"]) && receiptConnName.MatchString(name) && len(version) <= 8 && receiptVersion.MatchString(version), "identity %v", r)
	c.need(r["grain"] == "day" || r["grain"] == "month", "grain")
	c.need(r["semantic_profile"] == "focus-consumed-v1" || r["semantic_profile"] == "exploratory-query-only", "semantic profile")
	c.need(receiptDecimalIn(r["registered_domains"], big.NewInt(1), big.NewInt(10000)), "registered_domains")
	c.need(receiptDecimalIn(r["allowed_lateness_seconds"], big.NewInt(0), big.NewInt(604800)), "allowed_lateness_seconds")
	c.need(receiptDecimalIn(r["replacement_limit"], big.NewInt(1), big.NewInt(100)), "replacement_limit")
	start, _ := r["window_start"].(string)
	end, _ := r["window_end"].(string)
	c.need(receiptMicros(start) && receiptMicros(end) && strings.HasSuffix(start, "T00:00:00Z") && strings.HasSuffix(end, "T00:00:00Z"), "window instants %s %s", start, end)
	from, ferr := time.Parse(time.RFC3339, start)
	to, terr := time.Parse(time.RFC3339, end)
	months := (to.Year()-from.Year())*12 + int(to.Month()) - int(from.Month())
	c.need(ferr == nil && terr == nil && from.Before(to) && from.Day() == 1 && to.Day() == 1 && months > 0 && months <= 3660, "window %s %s", start, end)
}

func validConnectionsBody(d map[string]any, q url.Values) []string {
	c := &overviewCheck{}
	c.need(exactKeys(d, []string{"schema", "profile", "read_only", "financial_authority", "commands", "view", "selection", "audience", "member_count", "auth_scope",
		"permission_revision", "snapshot", "observed_at", "total", "next_after", "capabilities", "records"}), "envelope keys")
	view := q.Get("view")
	after, _ := strconv.Atoi(q.Get("after"))
	selection, _ := d["selection"].(map[string]any)
	c.need(d["schema"] == json.Number("1") && d["profile"] == connectionsProfile && d["read_only"] == true && d["financial_authority"] == false && d["commands"] == "unconnected" &&
		d["view"] == view, "envelope literals")
	c.need(exactKeys(selection, []string{"q", "after"}) && selection["q"] == q.Get("q") && selection["after"] == json.Number(strconv.Itoa(after)), "selection %v", selection)
	c.need(d["audience"] == "tenant" || d["audience"] == "company", "audience")
	members, _ := jsonInt(d["member_count"])
	c.need(members >= 1 && members <= 10000, "member_count")
	c.need(evidenceSha(d["auth_scope"]) && evidenceSha(d["permission_revision"]) && evidenceSha(d["snapshot"]) && receiptMicros(d["observed_at"]), "digests and time %v", d["observed_at"])
	if q.Has("snapshot") {
		c.need(d["snapshot"] == q.Get("snapshot") && d["permission_revision"] == q.Get("permission_revision"), "pinned snapshot")
	}
	caps, _ := d["capabilities"].(map[string]any)
	c.need(exactKeys(caps, []string{"connections", "capability_evidence", "provider_authentication", "diagnostics"}) && caps["connections"] == "fully-owned-registrations-only" &&
		caps["capability_evidence"] == "registration-only" && caps["provider_authentication"] == "unconnected" && caps["diagnostics"] == "unconnected", "capabilities %v", caps)
	records := jsonList(d["records"])
	c.need(len(records) <= 25, "page size")
	ids, names, previous := map[any]bool{}, map[any]bool{}, ""
	for _, raw := range records {
		r, _ := raw.(map[string]any)
		c.connectionRecord(r)
		name, _ := r["connection"].(string)
		id, _ := r["id"].(string)
		c.need(!ids[id] && !names[name] && (previous == "" || previous < name), "order and uniqueness %s", name)
		c.need(strings.HasPrefix(id, q.Get("q")) || strings.HasPrefix(name, q.Get("q")), "query match")
		ids[id], names[name], previous = true, true, name
	}
	if view == "security" || view == "diagnostics" {
		c.need(after == 0 && d["total"] == nil && d["next_after"] == nil && len(records) == 0, "unsupported view")
		return c.problems
	}
	total, counted := jsonInt(d["total"])
	c.need(counted && total >= 0 && total <= 10000 && after <= total && len(records) == min(25, total-after), "total %v", d["total"])
	var next any
	if after+len(records) < total {
		next = json.Number(strconv.Itoa(after + len(records)))
	}
	c.need(d["next_after"] == next && (next == nil || len(records) == 25), "next_after %v", d["next_after"])
	return c.problems
}

func (f world) nativeConnections(a actor, query string) reply {
	f.t.Helper()
	return f.do(http.MethodGet, focusConnectionsPath+query, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set("X-HB-Local-Client", "1")
	})
}

func (f world) validConnections(t *testing.T, a actor, query string) map[string]any {
	t.Helper()
	got := f.nativeConnections(a, query)
	if got.status != http.StatusOK {
		t.Fatalf("%s: %d %s", query, got.status, got.raw)
	}
	body, err := decodeOverview([]byte(got.raw))
	if err != nil {
		t.Fatal(err)
	}
	values, _ := url.ParseQuery(strings.TrimPrefix(query, "?"))
	if !values.Has("view") {
		values.Set("view", "connections")
	}
	if problems := validConnectionsBody(body, values); len(problems) > 0 {
		t.Fatalf("%s: the console parser would refuse it: %v", query, problems)
	}
	return body
}

func TestFocusConnectionsAnswerTheRegisteredConnections(t *testing.T) {
	w := newFocusWorld(t, false)
	a := w.as(AdminLogin)
	empty := w.validConnections(t, a, "")
	if empty["total"] != json.Number("0") || len(jsonList(empty["records"])) != 0 {
		t.Fatalf("an empty workspace %v", empty)
	}
	expect(t, "first", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	w.advance(16 * 24 * time.Hour)
	a = w.as(AdminLogin)
	expect(t, "second", w.registerFocus(t, a, "777788889999", "standalone", "account"), 200, "")
	body := w.validConnections(t, a, "")
	records := jsonList(body["records"])
	if body["total"] != json.Number("2") || len(records) != 2 {
		t.Fatalf("records %v", body)
	}
	first, second := records[0].(map[string]any), records[1].(map[string]any)
	if first["connection"] != "conn-1" || first["focus_version"] != "1.2" || first["grain"] != "month" || first["window_start"] != "2026-11-01T00:00:00Z" ||
		first["window_end"] != "2027-01-01T00:00:00Z" || first["registered_domains"] != "1" || first["semantic_profile"] != connectionsSemantic ||
		first["allowed_lateness_seconds"] != "604800" || first["replacement_limit"] != "100" || second["connection"] != "conn-2" ||
		second["window_start"] != "2026-12-01T00:00:00Z" || second["window_end"] != "2027-01-01T00:00:00Z" {
		t.Fatalf("records %v %v", first, second)
	}
	raw := w.nativeConnections(a, "").raw
	for _, secret := range []string{connAccount, "777788889999", "3333", "cred-"} {
		if strings.Contains(raw, secret) {
			t.Errorf("the read names %s", secret)
		}
	}
	prefix := first["id"].(string)[:12]
	byID := w.validConnections(t, a, "?q="+prefix)
	byName := w.validConnections(t, a, "?q=conn-2")
	if byID["total"] != json.Number("1") || byName["total"] != json.Number("1") || jsonList(byName["records"])[0].(map[string]any)["connection"] != "conn-2" {
		t.Errorf("search %v %v", byID["total"], byName["total"])
	}
	for _, view := range []string{"security", "diagnostics"} {
		got := w.validConnections(t, a, "?view="+view)
		if got["total"] != nil || len(jsonList(got["records"])) != 0 {
			t.Errorf("%s %v", view, got)
		}
	}
	capabilities := w.validConnections(t, a, "?view=capabilities")
	if capabilities["total"] != json.Number("2") || capabilities["snapshot"] == body["snapshot"] {
		t.Errorf("capabilities %v", capabilities)
	}
	pinned := "snapshot=" + body["snapshot"].(string) + "&permission_revision=" + body["permission_revision"].(string)
	again := w.validConnections(t, a, "?"+pinned)
	if again["snapshot"] != body["snapshot"] {
		t.Error("a pinned read moved")
	}
	for query, want := range map[string][2]any{
		"?view=other":                          {http.StatusBadRequest, focusRequestBad},
		"?q=Upper":                             {http.StatusBadRequest, focusRequestBad},
		"?after=01":                            {http.StatusBadRequest, focusRequestBad},
		"?after=10001":                         {http.StatusBadRequest, focusRequestBad},
		"?workspace=elsewhere":                 {http.StatusBadRequest, focusRequestBad},
		"?after=1":                             {http.StatusConflict, focusSnapshotNeed},
		"?snapshot=" + strings.Repeat("a", 64): {http.StatusConflict, focusSnapshotNeed},
		"?snapshot=" + strings.Repeat("a", 64) + "&permission_revision=" + body["permission_revision"].(string): {http.StatusConflict, focusSnapshotMoved},
		"?" + pinned + "&after=3": {http.StatusBadRequest, focusPageBad},
		"?view=security&after=1&" + "snapshot=" + strings.Repeat("a", 64) + "&permission_revision=" + strings.Repeat("b", 64): {http.StatusConflict, focusSnapshotMoved},
	} {
		got := w.nativeConnections(a, query)
		request, _ := got.body["request_id"].(string)
		if got.status != want[0] || got.body["error"] != want[1] || len(request) != 32 {
			t.Errorf("%s: %d %s", query, got.status, got.raw)
		}
	}
	goldenAt(t, connectionsGoldenPath, map[string]any{"cases": []any{
		map[string]any{"view": "connections", "query": "", "body": rawJSON(t, w.nativeConnections(a, "").raw)},
		map[string]any{"view": "connections", "query": "q=conn-2", "body": rawJSON(t, w.nativeConnections(a, "?q=conn-2").raw)},
		map[string]any{"view": "security", "query": "view=security", "body": rawJSON(t, w.nativeConnections(a, "?view=security").raw)},
		map[string]any{"view": "connections", "query": pinned, "body": rawJSON(t, w.nativeConnections(a, "?"+pinned).raw)}}})
}

func TestFocusConnectionsPageAtTwentyFive(t *testing.T) {
	views := []focusconn.View{}
	for i := 1; i <= 30; i++ {
		views = append(views, focusconn.View{Connection: focusconn.Connection{Workspace: "w", ID: "conn-" + string(rune('a'+i/26)) + string(rune('a'+i%26)), Target: focusTarget,
			Grain: focusconn.GrainMonth, Domains: []string{"d"}, WindowStart: "2026-11", Lateness: 604800, Replacements: 10}})
	}
	records, err := focusConnectionRecords("w", "1.2", views, start)
	if err != nil {
		t.Fatal(err)
	}
	scope := readerScope{workspace: "w", user: "u", role: "admin", epoch: 1, membership: 1}
	first, err := focusConnectionsBody(scope, "connections", "", 0, map[string]string{}, records, start)
	if err != nil || first["next_after"] != 25 || len(first["records"].([]any)) != 25 {
		t.Fatalf("first page %v %v", first["next_after"], err)
	}
	values := map[string]string{"snapshot": first["snapshot"].(string), "permission_revision": first["permission_revision"].(string)}
	second, err := focusConnectionsBody(scope, "connections", "", 25, values, records, start)
	if err != nil || second["next_after"] != nil || len(second["records"].([]any)) != 5 || second["snapshot"] != first["snapshot"] {
		t.Fatalf("second page %v %v", second["next_after"], err)
	}
	broken := append([]focusconn.View{}, views[0])
	broken[0].Connection.Replacements = 101
	if _, err := focusConnectionRecords("w", "1.2", broken, start); err != errFocusSource {
		t.Errorf("a replacement limit outside the contract %v", err)
	}
	broken[0].Connection.Replacements, broken[0].Connection.Workspace = 10, "other"
	if _, err := focusConnectionRecords("w", "1.2", broken, start); err != errFocusSource {
		t.Errorf("a record of another workspace %v", err)
	}
}

func TestFocusConnectionsAreBoundToTheSessionWorkspace(t *testing.T) {
	w := newFocusWorld(t, false)
	a := w.as(AdminLogin)
	expect(t, "register", w.registerFocus(t, a, connAccount, "standalone", "account"), 200, "")
	w.s.domain.Lock()
	op, err := w.s.focusConns.store.Register(focusconn.Request{Workspace: "elsewhere", Actor: "someone", Setup: "setup-1", SetupSeq: 1, Cloud: "aws", Label: "theirs",
		Provider: focusConnSampleSource, Account: "999988887777", Scope: "account", SourceVersion: focusExport, Target: focusTarget, At: w.s.clock()})
	if err == nil {
		err = w.s.focusConns.store.Apply(op)
	}
	w.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	body := w.validConnections(t, a, "")
	records := jsonList(body["records"])
	if body["total"] != json.Number("1") || len(records) != 1 || records[0].(map[string]any)["connection"] != "conn-1" {
		t.Fatalf("another workspace's connection is listed %v", body)
	}
	w.s.domain.RLock()
	theirs, err := focusConnectionRecords("elsewhere", "1.2", w.s.focusConns.store.List("elsewhere", w.s.clock()), w.s.clock())
	w.s.domain.RUnlock()
	if err != nil || len(theirs) != 1 || theirs[0]["id"] == records[0].(map[string]any)["id"] {
		t.Fatalf("the record identity ignores the workspace %v %v", theirs, err)
	}
	other := readerScope{workspace: "elsewhere", user: "someone", role: "admin"}
	if other.connectionScope()["auth_scope"] == body["auth_scope"] {
		t.Error("another workspace shares the auth scope")
	}
	w.code(t, "no session", w.nativeConnections(actor{}, ""), http.StatusUnauthorized, string(commands.Unauthenticated))
	w.code(t, "a post", w.do(http.MethodPost, focusConnectionsPath, "", func(r *http.Request) { r.AddCookie(a.cookie) }), http.StatusNotFound, string(commands.UnsupportedCommand))
	if err := w.s.admin.RevokeGrant("reader-"+SampleAdmin, 1); err != nil {
		t.Fatal(err)
	}
	w.code(t, "no reader grant", w.nativeConnections(a, ""), http.StatusForbidden, string(commands.PermissionDenied))
}

func TestReceiptsNameTheConnectionThatDeliveredThem(t *testing.T) {
	w, a := registeredFocusWorld(t)
	w.publishExport(t, focusObjects(t, focusPeriod, focusExecOne, 3, focusCSV(t, "")))
	if w.drainAt(15*time.Second) != 1 {
		t.Fatal("no check")
	}
	got := w.nativeConnections(a, "")
	if got.status != http.StatusOK {
		t.Fatal(got.raw)
	}
	read := w.do(http.MethodGet, focusReceiptsPath, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set("X-HB-Local-Client", "1")
	})
	body, err := decodeOverview([]byte(read.raw))
	if read.status != http.StatusOK || err != nil {
		t.Fatalf("%d %s", read.status, read.raw)
	}
	if problems := validReceiptsBody(body, url.Values{"view": {"imports"}}); len(problems) > 0 {
		t.Fatalf("the console parser would refuse it: %v", problems)
	}
	records := jsonList(body["records"])
	if len(records) != 1 || records[0].(map[string]any)["connection"] != "conn-1" {
		t.Fatalf("receipts %s", read.raw)
	}
	goldenAt(t, hubGoldenPath, rawJSON(t, w.focusRead(a, "?limit=100").raw))
	job := intake.Spec{Uploader: intake.Actor{ID: "conn-1", Kind: intake.Connection}, StatedRows: 3, Evaluation: []string{intake.EvaluationComputedTotals}}
	pushed := job
	pushed.StatedRows, pushed.Evaluation = 0, nil
	marked := job
	marked.Evaluation = nil
	human := job
	human.Uploader.Kind = intake.Human
	w.s.domain.RLock()
	linked := []string{w.s.receiptConnection(SampleWorkspace, job), w.s.receiptConnection(SampleWorkspace, pushed), w.s.receiptConnection(SampleWorkspace, marked),
		w.s.receiptConnection(SampleWorkspace, human), w.s.receiptConnection("elsewhere", job)}
	w.s.domain.RUnlock()
	if !slices.Equal(linked, []string{"conn-1", "", "", "", ""}) {
		t.Errorf("only the connection job's own uploads are linked: %q", linked)
	}
	w.s.domain.RLock()
	theirs, err := w.s.focusDeliveries("elsewhere")
	w.s.domain.RUnlock()
	if err != nil || len(theirs) != 0 {
		t.Fatalf("another workspace %v %v", theirs, err)
	}
}
