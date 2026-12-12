package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const auditContract = "sample-contract-01"

type fakeAuditJournal struct{ records []commands.Record }

func (j fakeAuditJournal) JournalStart() uint64 {
	if len(j.records) == 0 {
		return 1
	}
	return j.records[0].Sequence
}

func (j fakeAuditJournal) Journal(after uint64, limit int) []commands.Record {
	out := []commands.Record{}
	for _, r := range j.records {
		if r.Sequence > after && len(out) < limit {
			out = append(out, r)
		}
	}
	return out
}

func auditRecords(first uint64, n int, make func(i int) commands.Record) fakeAuditJournal {
	j := fakeAuditJournal{}
	for i := 0; i < n; i++ {
		r := make(i)
		r.Sequence = first + uint64(i)
		j.records = append(j.records, r)
	}
	return j
}

func (f world) historyRead(a actor, query string) reply {
	f.t.Helper()
	path := "/api/v1/history"
	if query != "" {
		path += "?" + query
	}
	return f.do("GET", path, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func historyEntries(t *testing.T, got reply) []map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("history read %d %s", got.status, got.raw)
	}
	out := []map[string]any{}
	for _, e := range got.body["entries"].([]any) {
		out = append(out, e.(map[string]any))
	}
	return out
}

func auditAdmin(t *testing.T) (world, actor) {
	f := setup(t, SeedSample).ready()
	f.register("contract.audit_probe", &probe{s: f.s, value: f.value}, true)
	f.register("contract.audit_refuse", &probe{s: f.s, value: f.value, named: true}, true)
	f.register("contract.audit_peek", reader{f.s}, false)
	f.grant(SampleAdmin)
	cookie, csrf := f.login()
	return f, actor{cookie, csrf}
}

func (f world) auditCall(a actor, command, key, target string) reply {
	f.t.Helper()
	body := strings.Replace(mutation(key, f.s.Revision()), `"t1"`, `"`+target+`"`, 1)
	return f.call(command, body, a.cookie, a.csrf)
}

func TestHistoryAuditScanKeepsToTheWorkspaceAndPages(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	mutating := map[string]bool{"contract.end": true, "pricing_policy.approve": true}
	j := auditRecords(41, 30, func(i int) commands.Record {
		ws, cmd := "mine", "contract.end"
		switch i % 3 {
		case 1:
			ws = "theirs"
		case 2:
			cmd = "pricing_policy.approve"
		}
		if i == 29 {
			cmd = "contract.inspect"
		}
		return commands.Record{At: at.Add(time.Duration(i) * time.Minute), Workspace: ws, Command: cmd, User: "u" + strconv.Itoa(i%2)}
	})
	all := scanAudit(j, "mine", mutating, auditQuery{limit: 100})
	if len(all.records) != 19 || all.next != 0 || all.stopped {
		t.Fatalf("all: %d next %d stopped %v", len(all.records), all.next, all.stopped)
	}
	for i, r := range all.records {
		if r.Workspace != "mine" || !mutating[r.Command] {
			t.Fatalf("leaked %+v", r)
		}
		if i > 0 && r.Sequence >= all.records[i-1].Sequence {
			t.Fatal("not newest first")
		}
	}
	if got := scanAudit(j, "theirs", map[string]bool{}, auditQuery{limit: 100}); len(got.records) != 0 {
		t.Fatal("non-mutating listed")
	}
	if got := scanAudit(j, "nobody", mutating, auditQuery{limit: 100}); len(got.records) != 0 || got.next != 0 {
		t.Fatal("another workspace sees records")
	}
	walked, before := []uint64{}, uint64(0)
	for pages := 0; pages < 20; pages++ {
		page := scanAudit(j, "mine", mutating, auditQuery{limit: 4, before: before})
		for _, r := range page.records {
			walked = append(walked, r.Sequence)
		}
		if page.next == 0 {
			break
		}
		before = page.next
	}
	if len(walked) != len(all.records) {
		t.Fatalf("paged %v", walked)
	}
	for i := range walked {
		if walked[i] != all.records[i].Sequence {
			t.Fatalf("paged %v", walked)
		}
	}
	group := scanAudit(j, "mine", mutating, auditQuery{limit: 100, group: "pricing"})
	actor := scanAudit(j, "mine", mutating, auditQuery{limit: 100, actor: "u1"})
	period := scanAudit(j, "mine", mutating, auditQuery{limit: 100, from: at.Add(10 * time.Minute), to: at.Add(20 * time.Minute)})
	if len(group.records) != 9 || len(actor.records) != 9 || len(period.records) != 6 {
		t.Fatalf("filters %d %d %d", len(group.records), len(actor.records), len(period.records))
	}
	if got := scanAudit(fakeAuditJournal{}, "mine", mutating, auditQuery{limit: 10}); len(got.records) != 0 || got.next != 0 {
		t.Fatal("empty journal")
	}
	if got := scanAudit(j, "mine", mutating, auditQuery{limit: 10, before: 41}); len(got.records) != 0 || got.next != 0 {
		t.Fatal("before the start")
	}
}

func TestHistoryAuditBudgetCountsOnlyTheSessionWorkspace(t *testing.T) {
	mutating := map[string]bool{"contract.end": true}
	busy := auditRecords(1, auditScanBudget+700, func(i int) commands.Record {
		ws := "theirs"
		if i < 3 {
			ws = "mine"
		}
		return commands.Record{Workspace: ws, Command: "contract.end"}
	})
	first, last, ok := auditLast(busy)
	if !ok || first != 1 || last != uint64(auditScanBudget+700) {
		t.Fatalf("bounds %d %d %v", first, last, ok)
	}
	quiet := scanAudit(busy, "mine", mutating, auditQuery{limit: 50})
	if quiet.stopped || len(quiet.records) != 3 || quiet.next != 0 {
		t.Fatalf("another workspace's volume shows: stopped %v records %d next %d", quiet.stopped, len(quiet.records), quiet.next)
	}
	mine := auditRecords(1, auditScanBudget+10, func(i int) commands.Record {
		cmd := "contract.inspect"
		if i < 2 {
			cmd = "contract.end"
		}
		return commands.Record{Workspace: "mine", Command: cmd}
	})
	stopped := scanAudit(mine, "mine", mutating, auditQuery{limit: 50})
	if !stopped.stopped || len(stopped.records) != 0 || stopped.next != 11 {
		t.Fatalf("own budget: stopped %v records %d next %d", stopped.stopped, len(stopped.records), stopped.next)
	}
	rest := scanAudit(mine, "mine", mutating, auditQuery{limit: 50, before: stopped.next})
	if rest.stopped || len(rest.records) != 2 || rest.next != 0 {
		t.Fatalf("rest %v %d %d", rest.stopped, len(rest.records), rest.next)
	}
}

func TestHistoryAuditTokensAreBoundToTheWorkspace(t *testing.T) {
	token := auditToken(auditCursorKind, "mine", 42)
	if len(token) != 22 || token == auditToken(auditCursorKind, "theirs", 42) || token[:8] == auditToken(auditCursorKind, "mine", 43)[:8] {
		t.Fatalf("token %q", token)
	}
	if seq, ok := auditOpen(auditCursorKind, "mine", token); !ok || seq != 42 {
		t.Fatal("own cursor refused")
	}
	tampered := []byte(token)
	tampered[3] ^= 1
	for name, bad := range map[string][2]string{
		"other workspace": {"theirs", token},
		"entry as cursor": {"mine", auditToken(auditEntryKind, "mine", 42)},
		"tampered":        {"mine", string(tampered)},
		"short":           {"mine", token[:21]},
		"padded":          {"mine", token + "="},
		"number":          {"mine", "42"},
	} {
		if _, ok := auditOpen(auditCursorKind, bad[0], bad[1]); ok {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestHistoryAuditGroups(t *testing.T) {
	for command, want := range map[string]string{"contract.start_propose": "contract", "charge_binding.approve": "pricing", "financial_charge.request": "charge",
		"closing.cycle_open": "closing", "organization.party_create": "organization", "access.grant_bundle": "access", "onboarding.setup_start": "sources", "fx.policy_record": "other"} {
		if got := auditGroup(command); got != want {
			t.Errorf("%s: %s", command, got)
		}
	}
}

func TestHistoryReadServesTheSessionWorkspaceToAdministrators(t *testing.T) {
	f, admin := auditAdmin(t)
	for i, key := range []string{"k1", "k2", "k3"} {
		target := auditContract
		if i == 2 {
			target = "t1"
		}
		if got := f.auditCall(admin, "contract.audit_probe", key, target); got.status != 200 {
			t.Fatalf("probe %d %s", got.status, got.raw)
		}
	}
	if got := f.call("contract.audit_peek", `{"request_id":"r4","target_id":"t1","body":{"note":"x"}}`, admin.cookie, admin.csrf); got.status != 200 {
		t.Fatalf("peek %d %s", got.status, got.raw)
	}
	got := f.historyRead(admin, "group=contract")
	entries := historyEntries(t, got)
	if len(entries) != 3 {
		t.Fatalf("entries %s", got.raw)
	}
	top, named := entries[0], entries[1]
	if top["command"] != "contract.audit_probe" || top["actor"] != SampleAdmin || top["actor_name"] != AdminLogin || top["path"] != ConsoleClient || top["outcome"] != "completed" || top["target"] != "t1" || top["group"] != "contract" {
		t.Fatalf("entry %v", top)
	}
	if named["target"] != auditContract || named["target_name"] == "" {
		t.Fatalf("named %v", named)
	}
	for _, e := range entries {
		for _, key := range []string{"sequence", "digest", "request", "request_id", "operation", "workspace"} {
			if _, ok := e[key]; ok {
				t.Fatalf("entry carries %s: %v", key, e)
			}
		}
		if id, _ := e["id"].(string); len(id) != 22 {
			t.Fatalf("entry id %v", e["id"])
		}
	}
	if strings.Contains(got.raw, SampleWorkspace) || strings.Contains(got.raw, "audit_peek") || strings.Contains(got.raw, "retained_from") || strings.Contains(got.raw, `"sequence"`) {
		t.Fatalf("payload %s", got.raw)
	}
	if got.body["retention_hours"] != 8.0 || fmt.Sprint(got.body["scan_budget"]) != strconv.Itoa(auditScanBudget) {
		t.Fatalf("page %s", got.raw)
	}
	one := f.historyRead(admin, "group=contract&limit=1")
	if e := historyEntries(t, one); len(e) != 1 || one.body["next"] == "" {
		t.Fatalf("limit %s", one.raw)
	}
	older := historyEntries(t, f.historyRead(admin, "group=contract&limit=1&before="+one.body["next"].(string)))
	if len(older) != 1 || older[0]["id"] != named["id"] {
		t.Fatalf("older %v", older)
	}
	single := historyEntries(t, f.historyRead(admin, "entry="+named["id"].(string)))
	if len(single) != 1 || single[0]["id"] != named["id"] || single[0]["target"] != auditContract {
		t.Fatalf("entry read %v", single)
	}
	if e := historyEntries(t, f.historyRead(admin, "actor=nobody-here")); len(e) != 0 {
		t.Fatal("actor filter")
	}
	cursor := one.body["next"].(string)
	tampered := []byte(cursor)
	tampered[5] ^= 1
	foreign := auditToken(auditCursorKind, "other-workspace", 3)
	for _, q := range []string{"group=bad", "group=contract&group=pricing", "workspace=" + SampleWorkspace, "limit=0", "limit=101", "limit=01", "before=0", "before=x", "before=3",
		"before=" + string(tampered), "before=" + foreign, "entry=" + auditToken(auditEntryKind, "other-workspace", 3), "entry=" + cursor, "before=" + named["id"].(string),
		"entry=" + named["id"].(string) + "&limit=1", "from=2026-12-01", "from=2026-12-02T00:00:00Z&to=2026-12-01T00:00:00Z", "actor=bad%20id", "group="} {
		f.code(t, q, f.historyRead(admin, q), 422, string(commands.InvalidRequest))
	}
}

func TestHistoryReadListsRegistryRefusalsAndFiltersByPeriod(t *testing.T) {
	f, admin := auditAdmin(t)
	start := f.s.clock()
	if got := f.auditCall(admin, "contract.audit_refuse", "r1", auditContract); got.status == 200 {
		t.Fatalf("refusal probe %s", got.raw)
	}
	f.advance(4 * time.Minute)
	if got := f.auditCall(admin, "contract.audit_probe", "p1", auditContract); got.status != 200 {
		t.Fatalf("probe %s", got.raw)
	}
	all := historyEntries(t, f.historyRead(admin, "group=contract"))
	if len(all) != 2 || all[1]["outcome"] != string(commands.PrerequisiteFailed) || all[1]["command"] != "contract.audit_refuse" || all[0]["outcome"] != "completed" {
		t.Fatalf("entries %v", all)
	}
	mid := url.QueryEscape(start.Add(2 * time.Minute).UTC().Format(time.RFC3339))
	late := historyEntries(t, f.historyRead(admin, "group=contract&from="+mid))
	early := historyEntries(t, f.historyRead(admin, "group=contract&to="+mid))
	if len(late) != 1 || late[0]["command"] != "contract.audit_probe" || len(early) != 1 || early[0]["command"] != "contract.audit_refuse" {
		t.Fatalf("period late %v early %v", late, early)
	}
}

func TestHistoryReadStopsAtTheOwnBudgetAndContinues(t *testing.T) {
	f, admin := auditAdmin(t)
	for i := 0; i < 4; i++ {
		if got := f.auditCall(admin, "contract.audit_probe", "b"+strconv.Itoa(i), auditContract); got.status != 200 {
			t.Fatalf("probe %s", got.raw)
		}
	}
	saved := auditScanBudget
	auditScanBudget = 2
	defer func() { auditScanBudget = saved }()
	seen, query := 0, "group=contract"
	stops := 0
	for pages := 0; pages < 10; pages++ {
		got := f.historyRead(admin, query)
		seen += len(historyEntries(t, got))
		if got.body["scan_stopped"] == true {
			stops++
		}
		next, _ := got.body["next"].(string)
		if next == "" {
			break
		}
		query = "group=contract&before=" + next
	}
	if seen != 4 || stops == 0 {
		t.Fatalf("seen %d stops %d", seen, stops)
	}
}

func TestHistoryNamesOnlyTheBootWorkspacesPeople(t *testing.T) {
	f := setup(t, SeedSample).ready()
	if _, actors := f.s.auditNames("other-workspace"); len(actors) != 0 {
		t.Fatalf("actors of another workspace %v", actors)
	}
	if _, actors := f.s.auditNames(SampleWorkspace); len(actors) == 0 {
		t.Fatal("no actors")
	}
}

func TestHistoryReadRefusesOthers(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(MemberLogin, pw)
	cookie, csrf := f.login()
	f.code(t, "no session", f.historyRead(actor{nil, csrf}, ""), 401, string(commands.Unauthenticated))
	f.code(t, "no csrf", f.historyRead(actor{cookie, ""}, ""), 403, CodeCSRF)
	signed := f.auth("login", loginBodyFor(MemberLogin, pw), f.pre())
	if signed.status != 200 {
		t.Fatalf("member sign-in %d", signed.status)
	}
	var member actor
	for _, c := range readCookies(signed.header) {
		if c.Name == CookieName {
			member = actor{c, signed.body["csrf_token"].(string)}
		}
	}
	f.code(t, "member", f.historyRead(member, ""), 403, string(commands.PermissionDenied))
	raw := []byte(strings.Repeat("w", 32))
	v := verifierOf(raw)
	f.s.sessions.byID[v] = &session{verifier: v, workspace: "other-workspace", csrf: "c"}
	other := f.historyRead(actor{&http.Cookie{Name: CookieName, Value: encode(raw)}, "c"}, "")
	f.code(t, "other workspace", other, 401, string(commands.Unauthenticated))
	if strings.Contains(other.raw, "entries") {
		t.Fatalf("other workspace %s", other.raw)
	}
}

func TestHistoryAuditWalkStopsAtTheTotalCapAndContinues(t *testing.T) {
	saved := auditWalkCap
	auditWalkCap = 1000
	defer func() { auditWalkCap = saved }()
	mutating := map[string]bool{"contract.end": true}
	j := auditRecords(1, 2500, func(i int) commands.Record {
		ws := "theirs"
		if i == 0 || i == 1 || i == 1700 {
			ws = "mine"
		}
		return commands.Record{Workspace: ws, Command: "contract.end"}
	})
	first := scanAudit(j, "mine", mutating, auditQuery{limit: 50})
	if !first.stopped || len(first.records) != 1 || first.records[0].Sequence != 1701 || first.next != 1501 {
		t.Fatalf("first: stopped %v records %d next %d", first.stopped, len(first.records), first.next)
	}
	second := scanAudit(j, "mine", mutating, auditQuery{limit: 50, before: first.next})
	if !second.stopped || len(second.records) != 0 || second.next != 501 {
		t.Fatalf("second: stopped %v records %d next %d", second.stopped, len(second.records), second.next)
	}
	third := scanAudit(j, "mine", mutating, auditQuery{limit: 50, before: second.next})
	if third.stopped || third.next != 0 || len(third.records) != 2 || third.records[0].Sequence != 2 || third.records[1].Sequence != 1 {
		t.Fatalf("third: stopped %v records %d next %d", third.stopped, len(third.records), third.next)
	}
}

func TestHistoryReadStopsAtTheTotalCapForAQuietWorkspace(t *testing.T) {
	f, admin := auditAdmin(t)
	if got := f.auditCall(admin, "contract.audit_probe", "q1", auditContract); got.status != 200 {
		t.Fatalf("probe %s", got.raw)
	}
	for i := 0; i < 5; i++ {
		if got := f.call("contract.audit_peek", `{"request_id":"p`+strconv.Itoa(i)+`","target_id":"t1","body":{"note":"x"}}`, admin.cookie, admin.csrf); got.status != 200 {
			t.Fatalf("peek %s", got.raw)
		}
	}
	saved := auditWalkCap
	auditWalkCap = 2
	defer func() { auditWalkCap = saved }()
	seen, stops, query := 0, 0, "group=contract"
	for pages := 0; pages < 20; pages++ {
		got := f.historyRead(admin, query)
		seen += len(historyEntries(t, got))
		if got.body["scan_stopped"] == true {
			stops++
		}
		next, _ := got.body["next"].(string)
		if next == "" {
			break
		}
		query = "group=contract&before=" + next
	}
	if seen != 1 || stops == 0 {
		t.Fatalf("seen %d stops %d", seen, stops)
	}
}
