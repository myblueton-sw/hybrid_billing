package server

import (
	"net/http"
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
	for _, r := range period.records {
		if r.At.Before(at.Add(10*time.Minute)) || !r.At.Before(at.Add(20*time.Minute)) {
			t.Fatalf("period %+v", r)
		}
	}
	if got := scanAudit(fakeAuditJournal{}, "mine", mutating, auditQuery{limit: 10}); len(got.records) != 0 || got.next != 0 {
		t.Fatal("empty journal")
	}
	if got := scanAudit(j, "mine", mutating, auditQuery{limit: 10, before: 41}); len(got.records) != 0 || got.next != 0 {
		t.Fatal("before the start")
	}
}

func TestHistoryAuditScanStopsAtTheBudget(t *testing.T) {
	mutating := map[string]bool{"contract.end": true}
	j := auditRecords(1, auditScanBudget+700, func(i int) commands.Record {
		ws := "theirs"
		if i < 3 {
			ws = "mine"
		}
		return commands.Record{Workspace: ws, Command: "contract.end"}
	})
	first, last, ok := auditLast(j)
	if !ok || first != 1 || last != uint64(auditScanBudget+700) {
		t.Fatalf("bounds %d %d %v", first, last, ok)
	}
	page := scanAudit(j, "mine", mutating, auditQuery{limit: 50})
	if !page.stopped || len(page.records) != 0 || page.next != 701 {
		t.Fatalf("stopped %v records %d next %d", page.stopped, len(page.records), page.next)
	}
	rest := scanAudit(j, "mine", mutating, auditQuery{limit: 50, before: page.next})
	if rest.stopped || len(rest.records) != 3 || rest.next != 0 {
		t.Fatalf("rest %v %d %d", rest.stopped, len(rest.records), rest.next)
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
	f := setup(t, SeedSample).ready()
	f.register("contract.audit_probe", &probe{s: f.s, value: f.value}, true)
	f.register("contract.audit_peek", reader{f.s}, false)
	f.grant(SampleAdmin)
	cookie, csrf := f.login()
	admin := actor{cookie, csrf}
	for i, key := range []string{"k1", "k2", "k3"} {
		body := strings.Replace(mutation(key, f.s.Revision()), `"t1"`, `"`+auditContract+`"`, 1)
		if i == 2 {
			body = mutation(key, f.s.Revision())
		}
		if got := f.call("contract.audit_probe", body, cookie, csrf); got.status != 200 {
			t.Fatalf("probe %d %s", got.status, got.raw)
		}
	}
	if got := f.call("contract.audit_peek", `{"request_id":"r4","target_id":"t1","body":{"note":"x"}}`, cookie, csrf); got.status != 200 {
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
		for _, key := range []string{"digest", "request", "request_id", "operation", "workspace"} {
			if _, ok := e[key]; ok {
				t.Fatalf("entry carries %s: %v", key, e)
			}
		}
	}
	if strings.Contains(got.raw, SampleWorkspace) || strings.Contains(got.raw, "audit_peek") {
		t.Fatalf("payload %s", got.raw)
	}
	if got.body["retention_hours"] != 8.0 || got.body["retained_from"] == "" || got.body["scan_budget"] != auditScanBudget * 1.0 {
		t.Fatalf("page %s", got.raw)
	}
	if actors := got.body["actors"].([]any); len(actors) == 0 {
		t.Fatal("no actors")
	}
	one := f.historyRead(admin, "group=contract&limit=1")
	if e := historyEntries(t, one); len(e) != 1 || one.body["next"] == "" {
		t.Fatalf("limit %s", one.raw)
	}
	older := historyEntries(t, f.historyRead(admin, "group=contract&limit=1&before="+one.body["next"].(string)))
	if len(older) != 1 || older[0]["sequence"] != named["sequence"] {
		t.Fatalf("older %v", older)
	}
	if e := historyEntries(t, f.historyRead(admin, "actor=nobody-here")); len(e) != 0 {
		t.Fatal("actor filter")
	}
	for _, q := range []string{"group=bad", "group=contract&group=pricing", "workspace=" + SampleWorkspace, "limit=0", "limit=101", "limit=01", "before=0", "before=x",
		"from=2026-12-01", "from=2026-12-02T00:00:00Z&to=2026-12-01T00:00:00Z", "actor=bad%20id", "group="} {
		f.code(t, q, f.historyRead(admin, q), 422, string(commands.InvalidRequest))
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
	if other.status == 200 || strings.Contains(other.raw, "entries") {
		t.Fatalf("other workspace %d %s", other.status, other.raw)
	}
}
