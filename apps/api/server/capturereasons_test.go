package server

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

var pinnedCaptureReasons = []string{
	"alias_not_effective", "billing_period", "binding_fields", "binding_not_in_force", "class_not_eligible", "cost_not_known", "credit_without_usage",
	"flat_without_lines", "formula_not_effective", "formula_unavailable", "formula_with_v10", "fx_correction_unconverted", "fx_correction_unknown",
	"fx_correction_voided", "fx_currency_quanta", "fx_line_held", "fx_not_converted", "fx_snapshot_ambiguous", "fx_unavailable", "fx_with_formula",
	"fx_with_v10", "input_review_mismatch", "input_review_not_eligible", "link_missing", "no_rule", "price_not_effective", "quantity_not_known",
	"quarterly_cycle", "rule_held", "sellable_missing", "several_runs", "source_currency_mixed", "template_revoked", "unapproved_feed_rate",
}

var pinnedClosingReasons = []string{
	"approval_not_current", "calendar_not_approved", "calendar_pending", "close_pending", "customer_held", "issue_evidence_stale", "limit", "no_customers", "not_found", "not_pending",
	"not_ready", "not_requester", "outside_calendar", "run_closed", "stage_not_available", "stage_order", "state", "target_present", "unknown_contract",
	"waiver_pending", "zone_unavailable",
}

var pinnedCostPoolReasons = []string{
	"asset_identity", "asset_in_other_pool", "asset_ref_taken", "cover_in_other_pool", "cover_incomplete", "document_retention_short", "entry_in_use", "limit",
	"not_found", "power_scope_missing", "rejected", "share_in_use", "weight_not_known",
}

var pinnedSharedPoolReasons = []string{
	"chargeback_overlap", "limit", "not_found", "purpose_not_served", "rejected", "review_stale", "run_unreviewed", "share_in_use",
}

var pinnedCorrectionReasons = []string{
	"correction_applied", "correction_pending", "credit_used", "document_not_evidence", "document_not_issued", "limit", "line_exceeds_remaining", "line_unknown",
	"not_requested", "not_requester", "original_replaced", "replacement_in_use", "replacement_mismatch", "replacement_not_current", "replacement_not_issued",
	"run_not_closed", "scale_mismatch",
}

func pinnedCommandReasons() map[string][]string {
	pinned := map[string][]string{
		"pricing_policy.capture":         pinnedCaptureReasons,
		"pricing_policy.propose":         {"source_currency_mixed"},
		"pricing_policy.approve":         {"source_currency_mixed"},
		"onboarding.connection_check":    {"reader_not_configured"},
		"onboarding.connection_register": {"account_missing", "connection_limit", "overlap_organization_scope", "overlap_same_account"},
	}
	for _, id := range []string{"bill_run.close_approve", "bill_run.close_propose", "bill_run.close_withdraw", "closing.approval_policy_set", "closing.calendar_approve",
		"closing.calendar_propose", "closing.cycle_open", "closing.item_complete", "closing.item_hold", "closing.item_release", "closing.targets_add",
		"closing.waiver_approve", "closing.waiver_request", "closing.waiver_withdraw"} {
		pinned[id] = pinnedClosingReasons
	}
	issue := append(append([]string(nil), pinnedClosingReasons...), "document_mismatch", "document_not_issued")
	issue = append(issue, "adjustment_superseded", "adjustment_missing", "adjustment_pending")
	slices.Sort(issue)
	pinned["bill_run.issue_complete"] = issue
	pinned["bill_run.schedule_issue"] = issue
	pinned["bill_run.automation"] = issue
	exportReasons := []string{"document_mismatch", "document_not_current", "document_not_issued", "document_unavailable", "export_confirmed", "issue_not_recorded", "limit"}
	pinned["export.generate"], pinned["export.confirm"] = exportReasons, exportReasons
	for _, id := range []string{"cost_pool.approve", "cost_pool.asset_add", "cost_pool.asset_approve", "cost_pool.asset_register", "cost_pool.basis_set",
		"cost_pool.component_put", "cost_pool.measured_basis_set", "cost_pool.open", "cost_pool.withdraw"} {
		pinned[id] = pinnedCostPoolReasons
	}
	for _, id := range []string{"shared_pool.approve", "shared_pool.open", "shared_pool.publish", "shared_pool.review", "shared_pool.run_start",
		"shared_pool.seal", "shared_pool.settle_approve", "shared_pool.settle_propose", "shared_pool.stage", "shared_pool.withdraw"} {
		pinned[id] = pinnedSharedPoolReasons
	}
	for _, id := range []string{"correction.approve", "correction.request", "correction.withdraw"} {
		pinned[id] = pinnedCorrectionReasons
	}
	for _, id := range []string{"bill_run.close_approve", "bill_run.close_propose"} {
		pinned[id] = append([]string{"adjustment_missing", "adjustment_pending", "adjustment_superseded"}, pinnedClosingReasons...)
	}
	pinned["adjustment.open"] = strings.Fields("base_consumed candidate_mismatch candidate_not_current contract_waived document_issued fx_unsupported limit negative_quantity nonpositive_line run_closed scale_unsupported target_missing")
	pinned["adjustment.add"] = strings.Fields("candidate_not_current contract_waived document_issued limit line_required line_unknown negative_total no_unit_price nonpositive_line outside_period released run_closed scale_unsupported target_missing withdrawn zero_difference")
	pinned["adjustment.remove"] = strings.Fields("candidate_not_current contract_waived document_issued entry_removed entry_unknown limit negative_total nonpositive_line released run_closed target_missing withdrawn")
	pinned["adjustment.submit"] = strings.Fields("candidate_not_current contract_waived document_issued limit negative_total nothing_to_adjust released run_closed target_missing withdrawn zero_difference")
	pinned["adjustment.release"] = strings.Fields("already_released base_consumed candidate_not_current contract_waived document_issued document_path_unavailable limit negative_total not_submitted nothing_to_adjust run_closed scale_unsupported target_missing withdrawn zero_difference")
	pinned["adjustment.withdraw"] = strings.Fields("limit not_opener released withdrawn")
	pinned["adjustment.decline"] = strings.Fields("limit released withdrawn")
	for _, op := range []string{"retire_request", "retire_cancel", "retire_approve"} {
		pinned["adjustment."+op] = []string{"limit"}
	}
	pinned["closing.waiver_approve"] = append([]string{"adjustment_superseded"}, pinnedClosingReasons...)
	return pinned
}

func bodyReasons(got reply) []string {
	listed, _ := got.body["fields"].([]any)
	var reasons []string
	for _, reason := range listed {
		text, _ := reason.(string)
		reasons = append(reasons, text)
	}
	return reasons
}

func wantReasons(t *testing.T, name string, got reply, want ...string) {
	t.Helper()
	if reasons := bodyReasons(got); !slices.Equal(reasons, want) {
		t.Fatalf("%s: reasons %v, want %v in %s", name, reasons, want, got.raw)
	}
}

func TestTheCaptureReasonsArePinnedInTheCatalogueAndDocument(t *testing.T) {
	f := setup(t, SeedSample).ready()
	declared := map[string][]string{}
	for _, e := range f.s.commands.Catalogue() {
		if e.Reasons != nil {
			declared[e.ID] = slices.Sorted(slices.Values(e.Reasons))
		}
	}
	pinned := pinnedCommandReasons()
	if len(declared) != len(pinned) {
		t.Fatalf("declared reasons %v", declared)
	}
	for id, want := range pinned {
		if got, present := declared[id]; !present || !slices.Equal(got, want) {
			t.Fatalf("%s declares reasons %v, want %v", id, got, want)
		}
	}
	if len(captureReasons) != len(pinnedCaptureReasons) {
		t.Fatalf("a repeated capture reason %v", captureReasons)
	}
	got := f.do("GET", "/api/v1/openapi.json", "", nil)
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.raw), &doc); err != nil || got.status != 200 {
		t.Fatal(got.status, err)
	}
	documentedPaths := 0
	for path, item := range doc["paths"].(map[string]any) {
		post, _ := item.(map[string]any)["post"].(map[string]any)
		reasons, present := post["x-reasons"]
		want, isPinned := pinned[strings.TrimPrefix(path, "/commands/")]
		if !isPinned || !strings.HasPrefix(path, "/commands/") {
			if present {
				t.Errorf("%s documents reasons %v", path, reasons)
			}
			continue
		}
		documented, _ := reasons.(map[string]any)
		listed, _ := documented[string(commands.PrerequisiteFailed)].([]any)
		var names []string
		for _, name := range listed {
			text, _ := name.(string)
			names = append(names, text)
		}
		if len(documented) != 1 || !slices.Equal(names, want) {
			t.Errorf("%s documents reasons %v, want %v", path, reasons, want)
		}
		documentedPaths++
	}
	if documentedPaths != len(pinned) {
		t.Errorf("documented reasons on %d commands, want %d", documentedPaths, len(pinned))
	}
}

func TestACaptureRefusalCarriesNoReasonsBeyondTheCallersRights(t *testing.T) {
	w := newBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	digest := w.policy(t, "bp", billingSpec(), nil)
	in := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	refused := w.capture("bc", "bm", "bp", digest, in)
	w.code(t, "the maker without a link", refused, 422, string(commands.PrerequisiteFailed))
	wantReasons(t, "the maker without a link", refused, "link_missing")
	for name, got := range map[string]reply{
		"an administrator without the use grant": policyMutate(w.world, w.as(AdminLogin), "capture", "bc", map[string]string{"binding": "bm", "input_review": in.review, "input_digest": in.digest, "scope_revision": in.revision, "policy": "bp", "policy_digest": digest}),
		"a binding of no record":                 w.capture("bc", "ghost", "bp", digest, in),
	} {
		w.code(t, name, got, 403, string(commands.PermissionDenied))
		if _, present := got.body["fields"]; present || strings.Contains(got.raw, "link_missing") {
			t.Fatalf("%s: %s", name, got.raw)
		}
	}
}

func TestACaptureNamesTheInputReviewItCannotUse(t *testing.T) {
	w := newBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	digest := w.policy(t, "bp", billingSpec(), nil)
	in := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	review, err := w.s.inputReviews.registry.Record(SampleWorkspace, in.review)
	w.must(err)
	key := [2]string{SampleWorkspace, review.Evidence.Run}
	w.s.domain.Lock()
	held := w.s.inputReviews.bindings[key]
	delete(w.s.inputReviews.bindings, key)
	w.s.domain.Unlock()
	got := w.capture("bc", "bm", "bp", digest, in)
	w.code(t, "a review without a held binding", got, 422, string(commands.PrerequisiteFailed))
	wantReasons(t, "a review without a held binding", got, "input_review_not_eligible")
	w.s.domain.Lock()
	moved := *held
	moved.Document.Currency = "EUR"
	w.s.inputReviews.bindings[key] = &moved
	w.s.domain.Unlock()
	got = w.capture("bc", "bm", "bp", digest, in)
	w.code(t, "a review in another currency", got, 422, string(commands.PrerequisiteFailed))
	wantReasons(t, "a review in another currency", got, "input_review_mismatch")
	w.s.domain.Lock()
	w.s.inputReviews.bindings[key] = held
	w.s.domain.Unlock()
	w.ok(t, "the restored review", w.capture("bc", "bm", "bp", digest, in), "captured", "")
}

func ratingExclusionReasons(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("../../../modules/rating/*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("rating sources", err)
	}
	values, used := map[string]string{}, map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.ValueSpec:
				for index, id := range n.Names {
					if index < len(n.Values) {
						if lit, ok := n.Values[index].(*ast.BasicLit); ok && lit.Kind == token.STRING {
							values[id.Name], _ = strconv.Unquote(lit.Value)
						}
					}
				}
			case *ast.CallExpr:
				if fn, ok := n.Fun.(*ast.Ident); ok && fn.Name == "exclude" && len(n.Args) == 2 {
					if id, ok := n.Args[1].(*ast.Ident); ok {
						used[id.Name] = true
					} else {
						t.Errorf("%s: an exclusion reason that is not a named constant", name)
					}
				}
			case *ast.RangeStmt:
				builds := false
				ast.Inspect(n.Body, func(inner ast.Node) bool {
					if field, ok := inner.(*ast.SelectorExpr); ok && field.Sel.Name == "Exclusions" {
						builds = true
					}
					return true
				})
				if list, ok := n.X.(*ast.CompositeLit); ok && builds {
					for _, element := range list.Elts {
						if id, ok := element.(*ast.Ident); ok {
							used[id.Name] = true
						}
					}
				}
			}
			return true
		})
	}
	var reasons []string
	for name := range used {
		value, ok := values[name]
		if !ok {
			t.Fatalf("exclusion reason %s has no string constant", name)
		}
		reasons = append(reasons, value)
	}
	slices.Sort(reasons)
	return reasons
}

func TestEveryRatingExclusionIsADeclaredCaptureReason(t *testing.T) {
	reasons := ratingExclusionReasons(t)
	if len(reasons) < 7 {
		t.Fatalf("found only %v", reasons)
	}
	for _, reason := range reasons {
		if !slices.Contains(captureReasons, reason) {
			t.Errorf("rating exclusion %s is not a declared capture reason, so a refusal naming it would be withheld", reason)
		}
	}
}
