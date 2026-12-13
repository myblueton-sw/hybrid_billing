package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func explainGet(f world, a actor, period, id, query string) reply {
	return pricingGet(f, a, "/bill-runs/"+period+"/customers/"+id+query)
}

func explainOK(t *testing.T, got reply) map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("explanation %d %s", got.status, got.raw)
	}
	return got.body
}

func explainList(t *testing.T, v any) []map[string]any {
	t.Helper()
	out := []map[string]any{}
	for _, item := range v.([]any) {
		out = append(out, readObject(t, item))
	}
	return out
}

func explainTopMatchesRow(t *testing.T, f world, a actor, period, contract string, body map[string]any) {
	t.Helper()
	row := billRunRows(t, billRunGet(f, a, "/"+period))[contract]
	top := map[string]any{}
	for key, value := range readObject(t, body["top"]) {
		if key != "approval_state" && key != "as_of" {
			top[key] = value
		}
	}
	if row == nil || !reflect.DeepEqual(top, row) {
		t.Fatalf("top differs from the bill-run row:\n%v\n%v", top, row)
	}
}

func explainCandidate(t *testing.T, f world, id string) (chargeRecord, chargeCandidate) {
	t.Helper()
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	record := store.records[[2]string{SampleWorkspace, id}]
	store.mu.Unlock()
	v, err := decodeCandidate(record)
	if err != nil {
		t.Fatal(err)
	}
	return record, v
}

func explainPut(t *testing.T, f world, id, account string, base chargeRecord, lines int) {
	t.Helper()
	v, err := decodeCandidate(base)
	if err != nil {
		t.Fatal(err)
	}
	env := v.Envelope
	env.Input.ID, env.Input.Normalized.Binding.Scope = id, account
	env.Input.Lines, env.Input.Normalized.Rows = nil, nil
	env.Result.Charges, env.Result.Excluded, env.Result.NotSold = nil, nil, nil
	currency := env.Result.Currency
	for index := range lines {
		line := fmt.Sprintf("%s-line-%03d", id, index)
		env.Input.Lines = append(env.Input.Lines, rating.Line{ID: line, Class: rating.CSPUsage, SKU: "sku", Service: "svc", Cost: "1.5", Quantity: "2", Currency: currency})
		switch index % 10 {
		case 3:
			env.Result.Excluded = append(env.Result.Excluded, rating.Excluded{Line: line, Reason: "zero_quantity"})
		case 7:
			env.Result.Excluded = append(env.Result.Excluded, rating.Excluded{Line: line, Reason: "ineligible_class"})
		default:
			env.Result.Charges = append(env.Result.Charges, rating.Charge{Rule: "markup", Kind: rating.Rated, Line: line, Amount: "1.75"})
		}
	}
	env.Result.Charges = append(env.Result.Charges, rating.Charge{Rule: "fee", Kind: rating.Rated, Amount: "5"})
	env.Result.Total = "100.25"
	body, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	record := base
	record.envelope, record.digest = body, strings.Repeat(id[:1], 64)
	store := &f.s.chargeProducer.candidates
	store.mu.Lock()
	store.records[[2]string{SampleWorkspace, id}] = record
	store.mu.Unlock()
}

func TestBillRunExplainJoinsLinesKeepsTraceOrderAndMatchesTheRow(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	record, v := explainCandidate(t, f, "subject-candidate")
	a := f.as(AdminLogin)
	body := explainOK(t, explainGet(f, a, period, contract, ""))
	explainTopMatchesRow(t, f, a, period, contract, body)
	top := readObject(t, body["top"])
	if top["approval_state"] != billRunApprovalApproved || top["status"] != billRunApproved || top["as_of"] == "" || body["amount_basis"] != billRunAmountRule || body["cycle"] != closingCyclePrefix+period {
		t.Fatalf("top %v", top)
	}
	account := v.Envelope.Input.Normalized.Binding.Scope
	layers := explainList(t, body["layers"])
	if len(layers) != 1 || layers[0]["candidate"] != "subject-candidate" || layers[0]["account"] != account || layers[0]["has_held_rule"] != !v.Envelope.Result.NoRuleHeld {
		t.Fatalf("layers %v", layers)
	}
	traces := explainList(t, layers[0]["traces"])
	if len(traces) != len(v.Envelope.Result.Traces) || len(traces) == 0 {
		t.Fatalf("traces %v", traces)
	}
	for index, trace := range v.Envelope.Result.Traces {
		steps := explainList(t, traces[index]["steps"])
		if traces[index]["rule"] != trace.Rule || len(steps) != len(trace.Steps) {
			t.Fatalf("trace %d %v", index, traces[index])
		}
		for position, step := range trace.Steps {
			if steps[position]["name"] != step.Name || steps[position]["basis"] != step.Basis || steps[position]["parameter"] != step.Parameter || steps[position]["outcome"] != step.Outcome {
				t.Fatalf("step %d.%d %v, want %+v", index, position, steps[position], step)
			}
		}
	}
	lines := readObject(t, body["lines"])
	items := explainList(t, lines["items"])
	if len(items) != len(v.Envelope.Input.Lines) || lines["next"] != nil {
		t.Fatalf("lines %v", lines)
	}
	for index, line := range v.Envelope.Input.Lines {
		item := items[index]
		want := []string{}
		for _, charge := range v.Envelope.Result.Charges {
			if charge.Line == line.ID {
				want = append(want, charge.Rule+"/"+charge.Amount)
			}
		}
		got := []string{}
		for _, charge := range explainList(t, item["charges"]) {
			got = append(got, fmt.Sprint(charge["rule"], "/", charge["amount"]))
			if charge["currency"] != v.Envelope.Result.Currency {
				t.Fatalf("charge currency %v", charge)
			}
		}
		origins := 0
		for _, row := range v.Envelope.Input.Normalized.Rows {
			if row.Line == line.ID {
				origins++
			}
		}
		if item["id"] != line.ID || item["account"] != account || item["candidate"] != "subject-candidate" || item["cost"] != line.Cost || fmt.Sprint(got) != fmt.Sprint(want) ||
			len(item["sources"].([]any)) != origins || item["unit_cost"] != nil {
			t.Fatalf("line %d %v, want charges %v and %d sources", index, item, want, origins)
		}
	}
	totals := readObject(t, lines["totals"])
	if whole(totals["count"]) != len(v.Envelope.Input.Lines) || totals["complete"] != true {
		t.Fatalf("totals %v", totals)
	}
	evidence := explainList(t, body["evidence"])
	if len(evidence) != 1 || evidence[0]["digest"] != record.digest || evidence[0]["approval"] != "charge-one" || evidence[0]["normalization_run"] != v.Envelope.Input.Normalized.Run || evidence[0]["mapping_digest"] != v.Envelope.Input.Normalized.MappingDigest {
		t.Fatalf("evidence %v", evidence)
	}
	if strings.Contains(fmt.Sprint(body), "Cells") || strings.Contains(fmt.Sprint(body), "\"Policy\"") {
		t.Fatal("internal envelope disclosed")
	}
}

func TestBillRunExplainConcatenatesAccountsGroupsExclusionsAndPagesWithStableTotals(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	base, v := explainCandidate(t, f, "subject-candidate")
	explainPut(t, f, "added-candidate", "acct-0", base, 150)
	a := f.as(AdminLogin)
	first := explainOK(t, explainGet(f, a, period, contract, ""))
	explainTopMatchesRow(t, f, a, period, contract, first)
	layers := explainList(t, first["layers"])
	if len(layers) != 2 || layers[0]["account"] != "acct-0" || layers[0]["candidate"] != "added-candidate" || layers[1]["candidate"] != "subject-candidate" {
		t.Fatalf("concatenation by account %v", layers)
	}
	lines := readObject(t, first["lines"])
	items := explainList(t, lines["items"])
	if len(items) != explainLinePage || items[0]["account"] != "acct-0" || items[0]["id"] != "added-candidate-line-000" || lines["next"] == nil {
		t.Fatalf("first page %v", lines["next"])
	}
	if items[3]["excluded_reason"] != "zero_quantity" || len(items[3]["charges"].([]any)) != 0 || len(items[0]["charges"].([]any)) != 1 {
		t.Fatalf("join %v %v", items[0], items[3])
	}
	second := explainOK(t, explainGet(f, a, period, contract, "?after="+lines["next"].(string)))
	rest := readObject(t, second["lines"])
	restItems := explainList(t, rest["items"])
	total := 150 + len(v.Envelope.Input.Lines)
	if len(restItems) != total-explainLinePage || rest["next"] != nil || restItems[len(restItems)-1]["account"] != v.Envelope.Input.Normalized.Binding.Scope {
		t.Fatalf("second page %d %v", len(restItems), rest["next"])
	}
	if fmt.Sprint(rest["totals"]) != fmt.Sprint(lines["totals"]) || fmt.Sprint(second["top"].(map[string]any)["charge"]) != fmt.Sprint(first["top"].(map[string]any)["charge"]) {
		t.Fatalf("totals depend on the page %v %v", rest["totals"], lines["totals"])
	}
	totals := readObject(t, lines["totals"])
	if whole(totals["count"]) != total || whole(totals["listed"]) != total || whole(totals["excluded"]) != 30+len(v.Envelope.Result.Excluded) {
		t.Fatalf("totals %v", totals)
	}
	if v.Envelope.Result.Currency != "USD" || fmt.Sprint(totals["cost"]) != "[map[amount:240 currency:USD]]" || fmt.Sprint(totals["line_charge"]) != "[map[amount:225 currency:USD]]" ||
		fmt.Sprint(totals["unattached_charge"]) != "[map[amount:5 currency:USD]]" {
		t.Fatalf("money totals: 150 lines cost 225 and charge 210 plus the subject's 15 and 15, and the 5 fee unattached: %v", totals)
	}
	groups := explainList(t, first["excluded"])
	counts := map[string]int{}
	for _, group := range groups {
		counts[group["reason"].(string)] = whole(group["count"])
		if len(group["lines"].([]any)) != whole(group["count"]) {
			t.Fatalf("group %v", group)
		}
	}
	if counts["zero_quantity"] != 15 || counts["ineligible_class"] != 15 {
		t.Fatalf("excluded groups %v", counts)
	}
	unattached := explainList(t, first["unattached_charges"])
	if len(unattached) == 0 || unattached[0]["candidate"] != "added-candidate" || unattached[0]["rule"] != "fee" || unattached[0]["account"] != "acct-0" {
		t.Fatalf("unattached %v", unattached)
	}
	next := lines["next"].(string)
	for _, cursor := range []string{"nope", next[:len(next)-2] + "AA", strings.Repeat("A", len(next))} {
		f.code(t, "cursor "+cursor, explainGet(f, a, period, contract, "?after="+cursor), 422, string(commands.InvalidRequest))
	}
	explainPut(t, f, "third-candidate", "acct-1", base, 3)
	f.code(t, "a cursor for another candidate set", explainGet(f, a, period, contract, "?after="+next), 422, string(commands.InvalidRequest))
	explainTopMatchesRow(t, f, a, period, contract, explainOK(t, explainGet(f, a, period, contract, "")))

	var cut map[string]any
	explainWithCap(&explainLineMax, 100, func() { cut = explainOK(t, explainGet(f, a, period, contract, "")) })
	cutTotals := readObject(t, readObject(t, cut["lines"])["totals"])
	bounds := readObject(t, cut["bounds"])
	if fmt.Sprint(bounds["lines_truncated"]) != "[map[candidate:added-candidate listed:100 total:150]]" || whole(bounds["lines_max_per_candidate"]) != 100 || cutTotals["complete"] != false ||
		whole(cutTotals["count"]) != total+3 || whole(cutTotals["listed"]) != 100+3+len(v.Envelope.Input.Lines) || fmt.Sprint(cutTotals["cost"]) != "[map[amount:169.5 currency:USD]]" {
		t.Fatalf("line truncation %v %v", bounds, cutTotals)
	}
	explainTopMatchesRow(t, f, a, period, contract, cut)
}

func TestBillRunExplainIsSessionBoundAndMapsOutages(t *testing.T) {
	f, contract, period := approvedChargeWorld(t)
	closingCalendar(t, f)
	closingCycle(t, f, period, contract)
	a1 := f.as(AdminLogin)
	foreign := "foreign-contract"
	closingOtherCycle(t, f, closingCyclePrefix+period, "other-workspace-digest")
	closingDirect(t, f, func(c *closingHost) error {
		_, err := c.registry.AddTargets(closingReadOther, closingCyclePrefix+period, closing.Addition{Targets: []string{foreign}, Reason: "monthly"}, closing.Actor{ID: "x", Kind: closing.KindHuman})
		return err
	})
	explainOK(t, explainGet(f, a1, period, contract, ""))
	missing := explainGet(f, a1, period, "no-such-contract", "")
	for _, got := range []reply{missing, explainGet(f, a1, "2026-13", contract, ""), explainGet(f, a1, "2026-1", contract, ""), explainGet(f, a1, "bad", contract, ""), explainGet(f, a1, period, "bad%20id", ""), explainGet(f, a1, period, foreign, ""), explainGet(f, a1, nextPeriod(period), contract, ""), explainGet(f, a1, period, otherSampleContract(contract), "")} {
		if got.status != 404 || got.body["code"] != string(commands.UnsupportedCommand) || fmt.Sprint(got.body["fields"], got.body["next_action"]) != fmt.Sprint(missing.body["fields"], missing.body["next_action"]) ||
			strings.Contains(got.raw, "other-workspace") || strings.Contains(got.raw, foreign) {
			t.Fatalf("not found answers differ: %s", got.raw)
		}
	}
	for _, query := range []string{"?x=1", "?after=", "?after=a&after=b"} {
		f.code(t, "query "+query, explainGet(f, a1, period, contract, query), 422, string(commands.InvalidRequest))
	}
	path := "/api/v1/bill-runs/" + period + "/customers/" + contract
	f.code(t, "unauthenticated", f.do("GET", path, "", nil), 401, string(commands.Unauthenticated))
	f.code(t, "csrf", f.do("GET", path, "", func(r *http.Request) { r.AddCookie(a1.cookie) }), 403, CodeCSRF)
	if got := explainGet(f, f.as(MemberLogin), period, contract, ""); got.status != 401 && got.status != 403 {
		t.Fatalf("member %s", got.raw)
	}
	explainOK(t, explainGet(f, f.as(Admin3Login), period, contract, ""))
	f.must(f.s.admin.RevokeGrant("candidate-"+SampleAdmin3, 1))
	admin3 := f.as(Admin3Login)
	withheld := explainOK(t, explainGet(f, admin3, period, contract, ""))
	for _, key := range []string{"lines", "excluded", "unattached_charges", "evidence"} {
		if _, present := withheld[key]; present {
			t.Fatalf("%s shown without view_cost: %v", key, withheld[key])
		}
	}
	if withheld["withheld"] != explainWithheld || len(explainList(t, withheld["layers"])) != 1 {
		t.Fatalf("withheld %v", withheld)
	}
	explainTopMatchesRow(t, f, admin3, period, contract, withheld)
	f.code(t, "a malformed cursor while withheld", explainGet(f, admin3, period, contract, "?after=nope"), 422, string(commands.InvalidRequest))
	if f.candidateRead(admin3, "/subject-candidate").status != 403 {
		t.Fatal("the candidate read and the explanation disagree on the cost right")
	}
	a1 = f.as(AdminLogin)
	if full := explainOK(t, explainGet(f, a1, period, contract, "")); full["withheld"] != nil || full["lines"] == nil || full["evidence"] == nil {
		t.Fatalf("full viewer %v", full["withheld"])
	}
	f.s.pricing.failed = true
	got := explainGet(f, a1, period, contract, "")
	f.code(t, "a pricing outage", got, 503, string(commands.DependencyUnavailable))
	if strings.Contains(got.raw, blockerApprovalStale) {
		t.Fatal("an outage shown as approval_stale")
	}
	f.s.pricing.failed = false
	f.s.closing.failed = true
	f.code(t, "a closing outage", explainGet(f, a1, period, contract, ""), 503, string(commands.DependencyUnavailable))
	f.s.closing.failed = false
	explainOK(t, explainGet(f, a1, period, contract, ""))
	f.must(f.s.admin.RevokeGrant("installation-"+SampleAdmin3, 1))
	f.code(t, "revoked", explainGet(f, f.as(Admin3Login), period, contract, ""), 403, string(commands.PermissionDenied))
}

func TestCandidateReadLinesCarryTheirAccount(t *testing.T) {
	f := setup(t, SeedSample).ready()
	got := f.candidateRead(f.as(AdminLogin), "/sample-charge-01")
	if got.status != 200 {
		t.Fatalf("detail %s", got.raw)
	}
	record := readObject(t, got.body["record"])
	lines := explainList(t, record["input_lines"])
	if len(lines) == 0 {
		t.Fatal("no lines")
	}
	for _, line := range lines {
		if line["account"] != "sample-acct-01" || line["id"] == nil || line["cost"] == nil {
			t.Fatalf("line %v", line)
		}
	}
}

func TestBillRunExplainIsPinnedInTheDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	entry, ok := listed["x-reads"].(map[string]any)["/bill-runs/{period}/customers/{id}"].(map[string]any)
	if !ok {
		t.Fatal("the explanation is not in x-reads")
	}
	get := entry["get"].(map[string]any)
	if get["operationId"] != "bill_runs.customer_explanation" || fmt.Sprint(get["x-admission"]) != fmt.Sprint([]any{string(gate.OperateClosing), string(gate.ApproveClosing), string(gate.AdministerInstallation)}) ||
		get["x-session"] != true || get["x-csrf"] != true || !strings.Contains(get["x-scope"].(string), "same 404 body") || !strings.Contains(get["x-top"].(string), "exactly") ||
		!strings.Contains(get["x-accounts"].(string), explainNoPricing) || !strings.Contains(get["x-lines"].(string), "never depend on the page") || len(get["responses"].(map[string]any)) != 6 {
		t.Errorf("%v", get)
	}
}
