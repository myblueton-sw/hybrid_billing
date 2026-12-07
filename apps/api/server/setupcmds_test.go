package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/cloudsetup"
	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/setupstore"
	contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"
)

const (
	setupLabel   = "Quarterly payer zeta"
	setupAccount = "987654321098"
)

func (f world) setupCommand(a actor, kind, target string, fields map[string]string) reply {
	f.t.Helper()
	n := keys.Add(1)
	body, _ := json.Marshal(map[string]any{"request_id": fmt.Sprintf("req-%d", n), "target_id": target, "idempotency_key": fmt.Sprintf("key-%d", n),
		"expected_revision": f.s.Revision(), "body": fields})
	return f.call(setupCommand+kind, string(body), a.cookie, a.csrf)
}

func (f world) setupRead(a actor, path string) reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/onboarding/setups"+path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func setupFields(got reply) map[string]any {
	fields, _ := got.body["fields"].(map[string]any)
	return fields
}

func (f world) startSetup(t *testing.T, a actor) string {
	t.Helper()
	got := f.setupCommand(a, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": setupLabel})
	if got.status != 200 || got.body["business_state"] != setupstore.StateOpen {
		t.Fatalf("start %d %s", got.status, got.raw)
	}
	return setupFields(got)["setup"].(string)
}

func expect(t *testing.T, name string, got reply, status int, code string) {
	t.Helper()
	if got.status != status || (code != "" && got.body["code"] != code) {
		t.Errorf("%s: %d %s", name, got.status, got.raw)
	}
}

func seedNoneAdmin(t *testing.T) (world, actor) {
	f := setup(t, SeedNone).ready()
	t.Cleanup(func() { f.s.Close() })
	login := "first@example.invalid"
	if got := f.auth("redeem", activationBody(f.links()[""], login), f.pre()); got.status != 204 {
		t.Fatal("bootstrap", got.status)
	}
	cookie, csrf, err := f.s.openFor(LoginTriple(login), EmptyWorkspace, false)
	if err != nil {
		t.Fatal(err)
	}
	return f, actor{cookie, csrf}
}

func TestSetupCommandsWalkTheWizardOverHTTP(t *testing.T) {
	sample := setup(t, SeedSample).ready()
	none, first := seedNoneAdmin(t)
	for name, c := range map[string]struct {
		f world
		a actor
	}{"sample": {sample, sample.as(AdminLogin)}, "none": {none, first}} {
		f, a := c.f, c.a
		id := f.startSetup(t, a)
		if id != "setup-1" {
			t.Fatalf("%s: %s", name, id)
		}
		got := f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.payer", "option": "direct"})
		if got.status != 200 || setupFields(got)["seq"] != "2" || !strings.Contains(setupFields(got)["evaluation"].(string), `"question":"aws.kind"`) {
			t.Fatalf("%s answer %s", name, got.raw)
		}
		expect(t, name+" a stale expected", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.kind", "option": "member"}),
			409, string(commands.ApprovalStale))
		expect(t, name+" an off-path question", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "2", "question": "aws.kms", "option": "sse_s3"}),
			422, string(commands.InvalidRequest))
		expect(t, name+" an exit without a conflict", f.setupCommand(a, setupExitKind, id, map[string]string{"expected": "2", "exit": "go_back"}),
			422, string(commands.InvalidStage))
		got = f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "2", "values": `{"aws_account_id":"` + setupAccount + `"}`})
		expect(t, name+" values", got, 200, "")
		read := f.setupRead(a, "/"+id)
		values, _ := read.body["values"].(map[string]any)
		if read.status != 200 || values[setupstore.AccountID] != setupAccount || read.body["label"] != setupLabel || read.body["values_masked"] != false ||
			read.body["evaluation"].(map[string]any)["current"].(map[string]any)["question"] != "aws.kind" {
			t.Fatalf("%s read %s", name, read.raw)
		}
		expect(t, name+" retire", f.setupCommand(a, setupRetireKind, id, map[string]string{"expected": "3"}), 200, "")
		expect(t, name+" an answer after retire", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "4", "question": "aws.payer", "option": "resell"}),
			422, string(commands.InvalidStage))
		expect(t, name+" retire twice", f.setupCommand(a, setupRetireKind, id, map[string]string{"expected": "4"}), 422, string(commands.InvalidStage))
		list := f.setupRead(a, "")
		rows, _ := list.body["setups"].([]any)
		if list.status != 200 || len(rows) != 1 || rows[0].(map[string]any)["state"] != setupstore.StateRetired {
			t.Fatalf("%s list %s", name, list.raw)
		}
	}
}

func TestSetupListsPage(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := f.as(AdminLogin)
	for i := 0; i < 3; i++ {
		f.startSetup(t, a)
	}
	got := f.setupRead(a, "?after=1&limit=1")
	rows, _ := got.body["setups"].([]any)
	page, _ := got.body["page"].(map[string]any)
	if got.status != 200 || len(rows) != 1 || rows[0].(map[string]any)["id"] != "setup-2" || fmt.Sprint(page["next"], page["total"]) != "2 3" {
		t.Fatalf("%s", got.raw)
	}
	if got := f.setupRead(a, ""); fmt.Sprint(got.body["page"].(map[string]any)["limit"]) != "50" {
		t.Fatalf("%s", got.raw)
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?after=-1", "?other=1"} {
		expect(t, query, f.setupRead(a, query), 422, string(commands.InvalidRequest))
	}
	expect(t, "detail with a query", f.setupRead(a, "/setup-1?limit=1"), 422, string(commands.InvalidRequest))
}

func TestSetupsStayInTheirWorkspace(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := f.as(AdminLogin)
	store := f.s.setups.store
	for i := 0; i < 2; i++ {
		op, err := store.Start("elsewhere", "someone", "aws", "Foreign", f.s.clock())
		f.must(err)
		f.must(store.Apply(op))
	}
	if id := f.startSetup(t, a); id != "setup-1" {
		t.Fatalf("IDs are numbered per workspace: %s", id)
	}
	for _, id := range []string{"setup-2", "setup-9"} {
		expect(t, "answer "+id, f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1"}), 403, string(commands.PermissionDenied))
		expect(t, "retire "+id, f.setupCommand(a, setupRetireKind, id, map[string]string{"expected": "1"}), 403, string(commands.PermissionDenied))
		expect(t, "read "+id, f.setupRead(a, "/"+id), 404, string(commands.UnsupportedCommand))
	}
	if got := f.setupRead(a, ""); strings.Contains(got.raw, "Foreign") || fmt.Sprint(got.body["page"].(map[string]any)["total"]) != "1" {
		t.Fatalf("%s", got.raw)
	}
	if foreign, _ := store.Get("elsewhere", "setup-1"); foreign.Label != "Foreign" || foreign.Seq != 1 {
		t.Fatalf("%+v", foreign)
	}
}

func TestSetupAdmissionNeedsTheAdministratorRoleAndAnInstallationRight(t *testing.T) {
	f := setup(t, SeedSample).ready()
	admin := f.as(AdminLogin)
	id := f.startSetup(t, admin)
	expect(t, "values", f.setupCommand(admin, setupAnswerKind, id, map[string]string{"expected": "1", "values": `{"aws_account_id":"` + setupAccount + `"}`}), 200, "")
	member := f.withMember()
	validity := gate.Validity{NotBefore: f.s.clock().Add(-time.Hour), NotAfter: f.s.clock().Add(time.Hour)}
	scope := gate.Scope{WorkspaceID: SampleWorkspace, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	f.must(f.s.admin.AddGrant(gate.Grant{ID: "test-member-view-cost", SubjectID: SampleMember, Validity: validity,
		Terms: gate.Terms{Action: gate.ViewCost, Kind: inputauthority.ResourceKind, Fields: []string{inputauthority.EvidenceField}, Period: gate.AnyPeriod(), Scope: scope}}))
	expect(t, "a member lists", f.setupRead(member, ""), 403, string(commands.PermissionDenied))
	expect(t, "a member reads", f.setupRead(member, "/"+id), 403, string(commands.PermissionDenied))
	expect(t, "a member starts", f.setupCommand(member, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": "x"}), 403, string(commands.PermissionDenied))
	expect(t, "a member answers", f.setupCommand(member, setupAnswerKind, id, map[string]string{"expected": "2"}), 403, string(commands.PermissionDenied))
	f.must(f.s.admin.RevokeGrant("installation-"+SampleAdmin3, 1))
	third, ok := f.as3()
	if !ok {
		t.Fatal("admin 3 cannot sign in")
	}
	expect(t, "no installation right", f.setupRead(third, "/"+id), 403, string(commands.PermissionDenied))
	f.must(f.s.admin.AddGrant(gate.Grant{ID: "test-admin3-normalize", SubjectID: SampleAdmin3, Validity: validity,
		Terms: gate.Terms{Action: gate.RunNormalization, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}}))
	masked := f.setupRead(third, "/"+id)
	values, _ := masked.body["values"].(map[string]any)
	if masked.status != 200 || values[setupstore.AccountID] != "********1098" || masked.body["values_masked"] != true || strings.Contains(masked.raw, setupAccount) {
		t.Fatalf("a data-right holder sees the masked account: %s", masked.raw)
	}
	expect(t, "a data-right holder lists", f.setupRead(third, ""), 200, "")
	expect(t, "a data-right holder answers", f.setupCommand(third, setupAnswerKind, id, map[string]string{"expected": "2"}), 403, string(commands.PermissionDenied))
	full := f.setupRead(admin, "/"+id)
	if full.body["values"].(map[string]any)[setupstore.AccountID] != setupAccount {
		t.Fatalf("%s", full.raw)
	}
}

func setupRules(t *testing.T, change func(map[string]any)) *cloudsetup.Rules {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(contracts.Rules(), &doc); err != nil {
		t.Fatal(err)
	}
	change(doc)
	data, _ := json.Marshal(doc)
	rules, err := cloudsetup.Parse(data, contracts.Guides())
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestACloudRemovedFromTheRulesOnlyRetires(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := f.as(AdminLogin)
	id := f.startSetup(t, a)
	rules := setupRules(t, func(doc map[string]any) {
		clouds := doc["clouds"].(map[string]any)
		clouds["gcp"] = clouds["aws"]
		delete(clouds, "aws")
	})
	later, err := setupstore.New(rules, contracts.RulesSchema, "later-digest")
	f.must(err)
	stored, _ := f.s.setups.store.Get(SampleWorkspace, id)
	f.must(later.Apply(setupstore.Op{Kind: setupstore.KindStart, At: stored.CreatedAt, Workspace: SampleWorkspace, Setup: id, Seq: 1, Actor: stored.CreatedBy,
		Cloud: stored.Cloud, Label: stored.Label, RulesSchema: stored.RulesSchema, RulesDigest: stored.RulesDigest}))
	f.s.setups.store = later
	read := f.setupRead(a, "/"+id)
	if read.status != 200 || read.body["cloud_removed"] != true || read.body["evaluation"] != nil || read.body["rules_changed"] != true {
		t.Fatalf("%s", read.raw)
	}
	if row := setupRow(t, f, a); row["scope"] != nil || row["cloud_removed"] != true {
		t.Fatalf("a removed cloud's row %v", row)
	}
	expect(t, "answer", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.payer", "option": "direct"}), 422, string(commands.InvalidStage))
	expect(t, "exit", f.setupCommand(a, setupExitKind, id, map[string]string{"expected": "1", "exit": "go_back"}), 422, string(commands.InvalidStage))
	expect(t, "retire", f.setupCommand(a, setupRetireKind, id, map[string]string{"expected": "1"}), 200, "")
}

func TestAFailedSetupAppendStopsCommandsAndReads(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a := f.as(AdminLogin)
	id := f.startSetup(t, a)
	before, _ := f.s.setups.store.Get(SampleWorkspace, id)
	f.s.setups.record = func(setupstore.Op) error { return appendjournal.ErrFull }
	expect(t, "the failing answer", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.payer", "option": "direct"}),
		503, string(commands.DependencyUnavailable))
	if after, _ := f.s.setups.store.Get(SampleWorkspace, id); after.Seq != before.Seq || len(after.Answers) != 0 {
		t.Fatalf("a failed append applied the change: %+v", after)
	}
	f.s.setups.record = nil
	expect(t, "an answer after", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.payer", "option": "direct"}),
		503, string(commands.DependencyUnavailable))
	expect(t, "a start after", f.setupCommand(a, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": "x"}), 503, string(commands.DependencyUnavailable))
	expect(t, "the list", f.setupRead(a, ""), 503, string(commands.DependencyUnavailable))
	expect(t, "the detail", f.setupRead(a, "/"+id), 503, string(commands.DependencyUnavailable))
	if len(f.s.setups.store.List(SampleWorkspace)) != 1 {
		t.Fatal("a stopped store started a setup")
	}
}

func TestSetupLabelsAndAccountsStayOutOfLogsAndErrors(t *testing.T) {
	var logs bytes.Buffer
	f := setupWith(t, func(c *Config) { c.Log = slog.New(slog.NewJSONHandler(&logs, nil)) })
	a := f.as(AdminLogin)
	id := f.startSetup(t, a)
	replies := []reply{
		f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "values": `{"aws_account_id":"` + setupAccount + `"}`}),
		f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "2", "values": `{"aws_account_id":"` + setupAccount[:11] + `x"}`}),
		f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "2", "values": `{"aws_account_id":"` + setupAccount + `","aws_account_id":"1"}`}),
		f.setupCommand(a, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": setupLabel + strings.Repeat("z", 80)}),
		f.setupCommand(a, setupStartKind, setupTarget, map[string]string{"cloud": "aws", "label": " " + setupLabel}),
		f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "2", "question": "aws.payer", "option": "direct"}),
	}
	for i, got := range replies {
		if i > 0 && i < 5 {
			fields, _ := got.body["fields"].([]any)
			if got.status != 422 || len(fields) != 1 {
				t.Errorf("refusal %d: %s", i, got.raw)
			}
		}
		if strings.Contains(got.raw, setupLabel) || strings.Contains(got.raw, setupAccount[:11]) {
			t.Errorf("reply %d echoes a label or an account: %s", i, got.raw)
		}
	}
	if !strings.Contains(logs.String(), "onboarding_setup_changed") {
		t.Fatal("no setup log line")
	}
	if strings.Contains(logs.String(), setupLabel) || strings.Contains(logs.String(), setupAccount[:11]) {
		t.Fatalf("a log line carries a label or an account: %s", logs.String())
	}
}

func setupJournalWith(t *testing.T, dir string, bodies ...any) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, setupJournalDir), Name: setupJournalName, MaxBytes: mib})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	for _, body := range bodies {
		kind := recordOp
		if text, ok := body.(string); ok {
			kind, body = text, map[string]any{}
		}
		if err := journal.Append(kind, body); err != nil {
			t.Fatal(err)
		}
	}
}

func startsWithSetupJournal(t *testing.T, bodies ...any) error {
	t.Helper()
	dir := t.TempDir() + "/data"
	setupJournalWith(t, dir, bodies...)
	s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedSample, Passwords: fastPasswords(), Identity: IdentityLimits()})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	return s.Start()
}

func TestSetupReplayValidatesEveryRecord(t *testing.T) {
	at := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	start := setupstore.Op{Kind: setupstore.KindStart, At: at, Workspace: SampleWorkspace, Setup: "setup-1", Seq: 1, Actor: SampleAdmin, Cloud: "aws", Label: "x",
		RulesSchema: 1, RulesDigest: contracts.RulesDigest}
	answer := setupstore.Op{Kind: setupstore.KindAnswer, At: at, Workspace: SampleWorkspace, Setup: "setup-1", Seq: 2, Actor: SampleAdmin,
		Answers: map[string]string{"aws.payer": "direct"}, RulesSchema: 1, RulesDigest: contracts.RulesDigest}
	if err := startsWithSetupJournal(t, start, answer); err != nil {
		t.Fatalf("a sound journal: %v", err)
	}
	edit := func(op setupstore.Op, change func(*setupstore.Op)) setupstore.Op { change(&op); return op }
	for name, bodies := range map[string][]any{
		"a seq gap":          {start, edit(answer, func(o *setupstore.Op) { o.Seq = 3 })},
		"a bad value format": {start, edit(answer, func(o *setupstore.Op) { o.Values = map[string]string{setupstore.AccountID: "12345"} })},
		"an ID gap":          {edit(start, func(o *setupstore.Op) { o.Setup = "setup-2" })},
		"another workspace":  {edit(start, func(o *setupstore.Op) { o.Workspace = "elsewhere" })},
		"no time":            {edit(start, func(o *setupstore.Op) { o.At = time.Time{} })},
		"an unknown field":   {start, map[string]any{"kind": "answer", "extra": true}},
		"an unknown kind":    {"other"},
		"too many answers":   {start, edit(answer, func(o *setupstore.Op) { o.Answers = manyAnswers() })},
		"an op after retire": {start, setupstore.Op{Kind: setupstore.KindRetire, At: at, Workspace: SampleWorkspace, Setup: "setup-1", Seq: 2, Actor: SampleAdmin},
			edit(answer, func(o *setupstore.Op) { o.Seq = 3 })},
	} {
		if err := startsWithSetupJournal(t, bodies...); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func manyAnswers() map[string]string {
	out := map[string]string{}
	for i := 0; i <= setupstore.MaxAnswers; i++ {
		out[fmt.Sprintf("q%d", i)] = "a"
	}
	return out
}

func TestSetupsSurviveARestart(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	a := f.as(AdminLogin)
	id := f.startSetup(t, a)
	expect(t, "answer", f.setupCommand(a, setupAnswerKind, id, map[string]string{"expected": "1", "question": "aws.payer", "option": "direct",
		"values": `{"aws_account_id":"` + setupAccount + `"}`}), 200, "")
	f.startSetup(t, a)
	before := f.s.setups.store.List(SampleWorkspace)
	f.must(f.s.Close())
	g := setupWith(t, func(c *Config) { c.Data = dir })
	after := g.s.setups.store.List(SampleWorkspace)
	if fmt.Sprint(before) != fmt.Sprint(after) || len(after) != 2 || after[0].Values[setupstore.AccountID] != setupAccount {
		t.Fatalf("%+v\n%+v", before, after)
	}
	b := g.as(AdminLogin)
	if id := g.startSetup(t, b); id != "setup-3" {
		t.Fatalf("the sequence continues after a restart: %s", id)
	}
	f.must(g.s.Close())
	matches, _ := filepath.Glob(filepath.Join(dir, setupJournalDir, setupJournalName) + "*")
	for _, path := range matches {
		data, err := os.ReadFile(path)
		f.must(err)
		if len(data) > 40 {
			data[len(data)/2] ^= 0x20
		}
		f.must(os.WriteFile(path, data, 0o600))
	}
	s, err := New(Config{ServiceCatalog: testServiceCatalog(), Data: dir, Seed: SeedSample, Passwords: fastPasswords(), Identity: IdentityLimits()})
	f.must(err)
	defer s.Close()
	if err := s.Start(); !errors.Is(err, ErrConfig) {
		t.Errorf("a damaged setup journal: %v", err)
	}
}

func TestSetupCommandsNeedStepUp(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(AdminLogin, pw)
	a := f.signedIn(AdminLogin, pw)
	id := f.startSetup(t, a)
	f.advance(stepUpDefault + time.Nanosecond)
	for kind, fields := range map[string]map[string]string{
		setupStartKind:  {"cloud": "aws", "label": "x"},
		setupAnswerKind: {"expected": "1"},
		setupExitKind:   {"expected": "1", "exit": "go_back"},
		setupRetireKind: {"expected": "1"},
	} {
		target := id
		if kind == setupStartKind {
			target = setupTarget
		}
		refused(t, kind, f.setupCommand(a, kind, target, fields))
		if !f.s.stepUp(setupCommand+kind) || holdTable[setupCommand+kind].rule != holdRefuse {
			t.Errorf("%s needs step-up and a refusing hold row", kind)
		}
	}
}

func TestSetupReadsAreDocumented(t *testing.T) {
	f := setup(t, SeedSample).ready()
	raw, err := f.s.Document()
	f.must(err)
	var doc map[string]any
	f.must(json.Unmarshal(raw, &doc))
	reads := doc["x-reads"].(map[string]any)
	for _, path := range []string{"/onboarding/setups", "/onboarding/setups/{id}"} {
		get, _ := reads[path].(map[string]any)["get"].(map[string]any)
		admission, _ := get["x-admission"].([]any)
		if get == nil || len(admission) != 8 || get["x-tenant"] == nil || get["x-role"] != "administrator" || get["x-masking"] == nil {
			t.Errorf("%s: %v", path, get)
		}
		for _, right := range admission {
			if right == string(gate.ConfirmInput) || right == string(gate.ViewCost) {
				t.Errorf("%s admits %s", path, right)
			}
		}
	}
	paths := doc["paths"].(map[string]any)
	for _, kind := range []string{setupStartKind, setupAnswerKind, setupExitKind, setupRetireKind} {
		post, _ := paths["/commands/"+setupCommand+kind].(map[string]any)["post"].(map[string]any)
		if post == nil || post["x-step-up"] != true {
			t.Errorf("%s: %v", kind, post)
		}
	}
}
