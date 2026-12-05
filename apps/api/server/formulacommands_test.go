package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const formulaCommandText = "variable cost money(USD);formula price target price rank 1 output money(USD) quantum 0.01 mode half_even = mul(var(cost),num(%s));"

var formulaRequests atomic.Int64

type formulaWorld struct {
	world
	a, b, c, m actor
}

func formulaSetup(t *testing.T, change func(*Config)) formulaWorld {
	t.Helper()
	f := setup(t, SeedSample).ready()
	if change != nil {
		f = f.restart(change)
	}
	f.setPassword(MemberLogin, pw)
	return formulaWorld{world: f, a: f.as(AdminLogin), b: f.as(Admin2Login), c: f.as(Admin3Login), m: f.as(MemberLogin)}
}

func fc(kind string) string { return formulaCommand + kind }

func (w formulaWorld) parse(a actor, text string) reply {
	w.t.Helper()
	body, _ := json.Marshal(map[string]any{"request_id": fmt.Sprintf("parse-%d", formulaRequests.Add(1)), "target_id": formulaTarget, "body": map[string]string{"text": text}})
	return w.call(fc(formulaParse), string(body), a.cookie, a.csrf)
}

func (w formulaWorld) get(a actor, path string) reply {
	w.t.Helper()
	return w.do(http.MethodGet, "/api/v1/formulas"+path, "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func draftFields(set string, revision int, factor string) map[string]string {
	return map[string]string{"set": set, "revision": fmt.Sprint(revision), "text": fmt.Sprintf(formulaCommandText, factor)}
}

func revisionFields(set string, revision int, more ...string) map[string]string {
	out := map[string]string{"set": set, "revision": fmt.Sprint(revision)}
	for index := 0; index+1 < len(more); index += 2 {
		out[more[index]] = more[index+1]
	}
	return out
}

func (w formulaWorld) entries(t *testing.T) []formulaEntry {
	t.Helper()
	out := []formulaEntry{}
	for _, record := range fxRecords(t, formulaJournalPath(w.s.cfg.Data)) {
		if string(record["kind"]) != `"`+recordFormulaCommand+`"` {
			continue
		}
		var command formulaEntry
		if err := strictDecode(record["body"], &command); err != nil {
			t.Fatal(err)
		}
		out = append(out, command)
	}
	return out
}

func TestFormulaCommandsCarryTheirRightsHoldRowsAndSeedGrants(t *testing.T) {
	f := setup(t, SeedSample).ready()
	count := 0
	for _, entry := range f.s.commands.Catalogue() {
		if !strings.HasPrefix(entry.ID, formulaCommand) {
			continue
		}
		count++
		mutating, action, refusals := entry.ID != fc(formulaParse), gate.AuthorFormulas, "[]"
		switch entry.ID {
		case fc(formulaImpactStart):
			action = gate.RunFormulaImpact
		case fc(formulaRequestApproval):
			action, refusals = gate.RunFormulaImpact, "[evidence_stale]"
		case fc(formulaApprove), fc(formulaReject):
			action, refusals = gate.ApproveFormulaChanges, "[evidence_stale self_approval_denied]"
		case fc(formulaActivate):
			action, refusals = gate.ActivateFormulas, "[evidence_stale self_approval_denied]"
		}
		if entry.Permission.Action != action || entry.Permission.Kind != gate.InstallationKind || entry.Mutating != mutating || entry.Rationale != mutating ||
			entry.Approval || entry.Author || fmt.Sprint(entry.Refusals) != refusals || f.s.stepUp(entry.ID) != mutating {
			t.Errorf("%s: %+v", entry.ID, entry)
		}
		rule, known := holdTable[entry.ID]
		switch entry.ID {
		case fc(formulaParse):
			if known || !f.s.holdAllows(entry.ID, commands.Call{}, identity.Verifier{}) {
				t.Errorf("parse during a hold %+v", rule)
			}
		case fc(formulaWithdraw):
			if rule != (holdRule{holdAllow, reasonStop}) {
				t.Errorf("withdraw hold %+v", rule)
			}
		case fc(formulaReject):
			if rule != (holdRule{holdAllow, reasonPending}) {
				t.Errorf("reject hold %+v", rule)
			}
		default:
			if rule != (holdRule{holdRefuse, reasonChange}) {
				t.Errorf("%s hold %+v", entry.ID, rule)
			}
		}
	}
	if count != 9 {
		t.Fatalf("formula commands %d", count)
	}
	now := f.s.clock()
	for _, right := range gate.FormulaRights() {
		if !gate.InstallationAction(right) || !f.s.holdsRight(SampleAdmin, right, now) || !f.s.holdsRight(SampleAdmin2, right, now) || f.s.holdsRight(SampleAdmin3, right, now) ||
			f.s.holdsRight(SampleMember, right, now) {
			t.Errorf("%s holders", right)
		}
		request := gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: "other-ws"}}
		if f.s.admin.ExplainInstallation(SampleAdmin, ConsoleClient, request, now).Allowed {
			t.Errorf("%s reaches another workspace", right)
		}
	}
	handler := formulaHandler{s: f.s, kind: formulaDraft}
	for name, call := range map[string][2]string{"another workspace": {"other-ws", formulaTarget}, "another target": {f.s.Workspace(), "other"}} {
		if _, found := handler.Resolve(call[0], call[1]); found != commands.NotFound {
			t.Errorf("%s resolved", name)
		}
	}
	if _, found := handler.Resolve(f.s.Workspace(), formulaTarget); found != commands.Found {
		t.Error("the boot workspace did not resolve")
	}
}

func TestFormulaParseAnswersOnlyACodeAndOffsetForBadText(t *testing.T) {
	logs := &logBuffer{}
	w := formulaSetup(t, capturing(logs))
	secret := "zz_secret_name"
	for _, c := range []struct {
		name, text, code, offset string
	}{
		{"an unknown byte", "variable " + secret + " number;?", formula.CodeSyntaxByte, "31"},
		{"an unexpected word", "variable " + secret + " numeral;", formula.CodeSyntaxUnexpected, "24"},
		{"a missing semicolon", "variable " + secret + " number", formula.CodeSyntaxUnexpected, "30"},
	} {
		got := w.parse(w.a, c.text)
		fields := ok(t, c.name, got)
		if len(fields) != 3 || fields["outcome"] != formulaSyntax || fields["syntax_code"] != c.code || fields["syntax_offset"] != c.offset || strings.Contains(got.raw, secret) {
			t.Errorf("%s: %s", c.name, got.raw)
		}
	}
	if got := w.parse(w.a, strings.Repeat(" ", 4097)); got.status != http.StatusUnprocessableEntity || fmt.Sprint(got.body["fields"]) != "[text]" {
		t.Errorf("above the command value cap: %d %s", got.status, got.raw)
	}
	parsed := ok(t, "a parse", w.parse(w.a, fmt.Sprintf(formulaCommandText, "2")))
	if parsed["outcome"] != formulaParsed || !strings.Contains(parsed["print"].(string), "mul(var(cost), num(2))") || len(parsed["digest"].(string)) != 64 ||
		parsed["findings"] != "" || parsed["findings_count"] != "0" {
		t.Fatalf("parsed %v", parsed)
	}
	mismatch := ok(t, "a type mismatch", w.parse(w.a, strings.Replace(fmt.Sprintf(formulaCommandText, "2"), "output money(USD)", "output number", 1)))
	if mismatch["findings"] != "type_mismatch:price" || mismatch["findings_count"] != "1" {
		t.Fatalf("findings %v", mismatch)
	}
	w.code(t, "a member", w.parse(w.m, "variable a number;"), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "an administrator without the right", w.parse(w.c, "variable a number;"), http.StatusForbidden, string(commands.PermissionDenied))
	if strings.Contains(logs.String(), secret) || !strings.Contains(logs.String(), "code=syntax_byte offset=31") {
		t.Fatalf("the log holds the text or not the code: %s", logs.String())
	}
	g := formulaWorld{world: w.restart(func(c *Config) { c.Access.FormulaTextBytes = 256 })}
	g.a = g.as(AdminLogin)
	dense := ""
	for index := 1; index <= 17; index++ {
		dense += fmt.Sprintf("row r%02d number;", index)
	}
	if len(dense) > 256 || len(dense)+3 <= 256 {
		t.Fatalf("dense %d", len(dense))
	}
	for name, text := range map[string]string{"text above a lowered bound": dense + "   ", "a print above the bound": dense} {
		fields := ok(t, name, g.parse(g.a, text))
		if fields["syntax_code"] != formula.CodeSyntaxTooLong || fields["syntax_offset"] != "0" {
			t.Errorf("%s: %v", name, fields)
		}
	}
}

func TestFormulaDraftCheckAndWithdrawThroughCommands(t *testing.T) {
	w := formulaSetup(t, nil)
	draft, check, withdraw := fc(formulaDraft), fc(formulaCheck), fc(formulaWithdraw)
	ws := w.s.Workspace()
	w.code(t, "a bad text", w.run(w.a, draft, formulaTarget, revisionFields("pricing", 1, "text", "variable a number;?")), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	if got := w.run(w.a, draft, formulaTarget, revisionFields("pricing", 1, "text", "variable zz_secret number")); fmt.Sprint(got.body["fields"]) != "[text]" ||
		strings.Contains(got.raw, "zz_secret") {
		t.Errorf("a syntax refusal: %s", got.raw)
	}
	w.code(t, "a member", w.runWith(w.m, w.revision(w.a), draft, formulaTarget, draftFields("pricing", 1, "2")), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "an administrator without the right", w.run(w.c, draft, formulaTarget, draftFields("pricing", 1, "2")), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "another target", w.run(w.a, draft, "other", draftFields("pricing", 1, "2")), http.StatusForbidden, string(commands.PermissionDenied))
	long := w.admin(w.a, draft, formulaTarget, strings.Repeat("r", maxRationale+1), draftFields("pricing", 1, "2"))
	if long.status != http.StatusUnprocessableEntity || long.body["code"] != string(commands.InvalidRequest) {
		t.Errorf("a long rationale: %d %s", long.status, long.raw)
	}
	w.code(t, "a zero revision", w.run(w.a, draft, formulaTarget, draftFields("pricing", 0, "2")), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	if len(w.entries(t)) != 0 {
		t.Fatal("a refused draft was written")
	}
	drafted := ok(t, "the draft", w.run(w.a, draft, formulaTarget, draftFields("pricing", 1, "2")))
	if drafted["state"] != formula.StateDraft || drafted["set"] != "pricing" || drafted["revision"] != "1" || len(drafted["digest"].(string)) != 64 || drafted["epoch"] != "0" {
		t.Fatalf("drafted %v", drafted)
	}
	if entry := w.entries(t)[0]; entry.Actor != SampleAdmin || entry.Reason != "sample reason" || entry.Op.Kind != formula.OpDraft || entry.Op.Actor != SampleAdmin ||
		entry.Op.TextBytes != 4096 {
		t.Fatalf("journal %+v", entry)
	}
	ok(t, "the same draft again", w.run(w.a, draft, formulaTarget, draftFields("pricing", 1, "2")))
	w.code(t, "another text for the revision", w.run(w.a, draft, formulaTarget, draftFields("pricing", 1, "3")), http.StatusConflict, string(commands.RevisionConflict))
	w.code(t, "another author for the revision", w.run(w.b, draft, formulaTarget, draftFields("pricing", 1, "2")), http.StatusConflict, string(commands.RevisionConflict))
	w.code(t, "a missing set", w.run(w.a, check, formulaTarget, revisionFields("missing", 1)), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	checked := ok(t, "the check", w.run(w.b, check, formulaTarget, revisionFields("pricing", 1)))
	if checked["state"] != formula.StateChecked || w.entries(t)[1].Op.Actor != SampleAdmin2 {
		t.Fatalf("checked %v", checked)
	}
	ok(t, "a mismatching draft", w.run(w.a, draft, formulaTarget, revisionFields("pricing", 2, "text",
		strings.Replace(fmt.Sprintf(formulaCommandText, "2"), "output money(USD)", "output number", 1))))
	failed := ok(t, "a failing check", w.run(w.a, check, formulaTarget, revisionFields("pricing", 2)))
	if failed["state"] != formula.StateCheckFailed || failed["findings"] != "type_mismatch:price" {
		t.Fatalf("failed %v", failed)
	}
	w.code(t, "a withdrawal without a reason", w.run(w.a, withdraw, formulaTarget, revisionFields("pricing", 2)), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	w.code(t, "an unknown reason", w.run(w.a, withdraw, formulaTarget, revisionFields("pricing", 2, "reason", "bored")), http.StatusUnprocessableEntity,
		string(commands.InvalidRequest))
	gone := ok(t, "the withdrawal", w.run(w.a, withdraw, formulaTarget, revisionFields("pricing", 2, "reason", "mistake")))
	if gone["state"] != formula.StateWithdrawn || w.entries(t)[len(w.entries(t))-1].Op.WasActive {
		t.Fatalf("withdrawn %v", gone)
	}
	w.code(t, "a check of a withdrawn revision", w.run(w.a, check, formulaTarget, revisionFields("pricing", 2)), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
	w.code(t, "another reason later", w.run(w.a, withdraw, formulaTarget, revisionFields("pricing", 2, "reason", "replaced")), http.StatusConflict,
		string(commands.RevisionConflict))

	if err := w.s.admin.AddGrant(gate.Grant{ID: "formula-author-3", SubjectID: SampleAdmin3, Terms: gate.Terms{Action: gate.AuthorFormulas, Kind: gate.InstallationKind,
		Period: gate.AnyPeriod(), Scope: gate.Scope{WorkspaceID: ws, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}},
		Validity: gate.Validity{NotBefore: w.s.clock(), NotAfter: w.s.clock().Add(installationGrants)}}); err != nil {
		t.Fatal(err)
	}
	w.s.domain.Lock()
	err := w.s.formulaWrite("tester", "test", func(r *formula.Registry) error {
		view, err := r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 2))
		if err != nil {
			return err
		}
		if _, err := r.RecordApproval(ws, "pricing", 1, formula.Approval{Request: "req-1", RequestDigest: formulaDigestA, Policy: "policy-1", Requester: "requester",
			Approvers: []string{"approver"}, Subject: view.Impact.Subject, Amount: "1000"}); err != nil {
			return err
		}
		return errOf(r.Activate(ws, "pricing", 1, "activator", w.s.clock().UTC().Truncate(24*3600*1e9)))
	})
	w.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	w.code(t, "an author without activate_formulas stops the active revision", w.run(w.c, withdraw, formulaTarget, revisionFields("pricing", 1, "reason", "stopped")),
		http.StatusForbidden, string(commands.PermissionDenied))
	ok(t, "an author may withdraw a draft", w.run(w.c, draft, formulaTarget, draftFields("pricing", 3, "4")))
	ok(t, "and withdraw it", w.run(w.c, withdraw, formulaTarget, revisionFields("pricing", 3, "reason", "mistake")))
	stopped := ok(t, "the active withdrawal", w.run(w.b, withdraw, formulaTarget, revisionFields("pricing", 1, "reason", "stopped")))
	entries := w.entries(t)
	if stopped["state"] != formula.StateWithdrawn || stopped["epoch"] != "2" || !entries[len(entries)-1].Op.WasActive || entries[len(entries)-1].Actor != SampleAdmin2 {
		t.Fatalf("stopped %v %+v", stopped, entries[len(entries)-1])
	}
	g := formulaWorld{world: w.restart(nil)}
	if view, err := g.s.formula.registry.Revision(ws, "pricing", 1); err != nil || view.State != formula.StateWithdrawn || view.WithdrawnBy != SampleAdmin2 {
		t.Fatalf("after a restart %+v %v", view, err)
	}
}

func TestAFormulaCommandRequestIsBoundedAndItsMemoryMeasured(t *testing.T) {
	w := formulaSetup(t, nil)
	nodes := "num(1)"
	for depth := 1; depth < 19; depth++ {
		nodes = "add(" + nodes + ",num(" + strings.Repeat("9", 14) + "))"
	}
	text := "variable cost money(USD);formula price target price rank 1 output number quantum 1 mode floor = " + nodes + ";"
	text += strings.Repeat(" ", formula.MaxTextBytes-len(text))
	if fields := ok(t, "the widest text", w.parse(w.a, text)); fields["outcome"] != formulaParsed {
		t.Fatalf("%v", fields)
	}
	rounds := 50
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	for round := 0; round < rounds; round++ {
		w.parse(w.a, text)
	}
	runtime.ReadMemStats(&after)
	perParse := (after.TotalAlloc - before.TotalAlloc) / uint64(rounds)
	drafts := 8
	runtime.ReadMemStats(&before)
	for round := 0; round < drafts; round++ {
		if got := w.admin(w.a, fc(formulaDraft), formulaTarget, strings.Repeat("r", maxRationale), revisionFields("pricing", round+1, "text", text)); got.status != 200 {
			t.Fatalf("draft %d: %s", round+1, got.raw)
		}
	}
	runtime.ReadMemStats(&after)
	perDraft := (after.TotalAlloc - before.TotalAlloc) / uint64(drafts)
	t.Logf("a %d-byte formula request: %d bytes allocated per parse, %d per draft with a %d-byte rationale", len(text), perParse, perDraft, maxRationale)
	if perParse > 4<<20 || perDraft > 4<<20 {
		t.Errorf("a formula request allocates more than 4 MiB")
	}
	if entries := w.entries(t); len(entries) != drafts || entries[0].Op.TextBytes != formula.MaxTextBytes {
		t.Fatalf("%d drafts", len(entries))
	}
	huge := `{"request_id":"r","target_id":"formulas","body":{"text":"` + strings.Repeat(" ", 1<<20) + `"}}`
	if got := w.call(fc(formulaParse), huge, w.a.cookie, w.a.csrf); got.status < 400 || got.status >= 500 {
		t.Fatalf("a body above 1 MiB: %d", got.status)
	}
}
