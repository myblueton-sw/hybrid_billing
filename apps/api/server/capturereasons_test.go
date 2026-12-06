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
	"quarterly_cycle", "rule_held", "sellable_missing", "several_runs", "template_revoked", "unapproved_feed_rate",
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
	if len(declared) != 1 || !slices.Equal(declared["pricing_policy.capture"], pinnedCaptureReasons) {
		t.Fatalf("declared reasons %v", declared)
	}
	if len(captureReasons) != len(pinnedCaptureReasons) {
		t.Fatalf("a repeated capture reason %v", captureReasons)
	}
	got := f.do("GET", "/api/v1/openapi.json", "", nil)
	var doc map[string]any
	if err := json.Unmarshal([]byte(got.raw), &doc); err != nil || got.status != 200 {
		t.Fatal(got.status, err)
	}
	for path, item := range doc["paths"].(map[string]any) {
		post, _ := item.(map[string]any)["post"].(map[string]any)
		reasons, present := post["x-reasons"]
		if path != "/commands/pricing_policy.capture" {
			if present {
				t.Errorf("%s documents reasons %v", path, reasons)
			}
			continue
		}
		listed := reasons.(map[string]any)[string(commands.PrerequisiteFailed)].([]any)
		var names []string
		for _, name := range listed {
			names = append(names, name.(string))
		}
		if len(reasons.(map[string]any)) != 1 || !slices.Equal(names, pinnedCaptureReasons) {
			t.Errorf("documented capture reasons %v", reasons)
		}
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
