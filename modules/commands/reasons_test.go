package commands

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func reasoned(f world, reasons ...string) *stub {
	f.t.Helper()
	declared := &stub{targets: map[string]*Target{"w1/t1": {CustomerID: "c1", Revision: "r1", AuthorID: "ann"}}}
	f.must(f.c.Register(Definition{ID: "statement.reasoned", Permission: Permission{Action: gate.Issue, Kind: "statement"}, Mutating: true, Rationale: true,
		Reasons: reasons, Handler: declared, Fields: []Field{{Name: "amount", Type: Decimal, Required: true}}}))
	return declared
}

func TestDeclaredReasonsReachTheBody(t *testing.T) {
	f, ann := basic(t)
	declared := reasoned(f, "no_rule", "link_missing")
	for name, c := range map[string]struct {
		code  Code
		given []string
		want  []string
	}{
		"two declared reasons are sorted":          {PrerequisiteFailed, []string{"no_rule", "link_missing"}, []string{"link_missing", "no_rule"}},
		"a repeated reason is listed once":         {PrerequisiteFailed, []string{"link_missing", "link_missing"}, []string{"link_missing"}},
		"no reason":                                {PrerequisiteFailed, nil, nil},
		"an undeclared reason withholds the list":  {PrerequisiteFailed, []string{"link_missing", "undeclared"}, nil},
		"only an undeclared reason":                {PrerequisiteFailed, []string{"undeclared"}, nil},
		"a declared reason on another code":        {RevisionConflict, []string{"link_missing"}, nil},
		"a declared reason as an invalid field":    {InvalidRequest, []string{"link_missing"}, nil},
		"a declared field name still reaches":      {InvalidRequest, []string{"amount", "link_missing"}, []string{"amount"}},
		"a reason that is a declared field name":   {PrerequisiteFailed, []string{"amount"}, nil},
		"a reason with a value in it is withheld":  {PrerequisiteFailed, []string{"link_missing=12.50"}, nil},
		"a reason that differs only in case":       {PrerequisiteFailed, []string{"Link_missing"}, nil},
		"a reason padded with a separator":         {PrerequisiteFailed, []string{"link_missing,no_rule"}, nil},
		"an empty reason among declared reasons":   {PrerequisiteFailed, []string{"link_missing", ""}, nil},
		"declared reasons do not open other codes": {DependencyUnavailable, []string{"no_rule"}, nil},
	} {
		code, given := c.code, c.given
		declared.apply = func(Context, *Target) (Outcome, error) { return Outcome{}, Fail(code, given...) }
		call := adjust(ann, f.next("k"), "1")
		call.Command = "statement.reasoned"
		got := f.code(name, f.c.Execute(call), code)
		rule := errorRules[code]
		if !reflect.DeepEqual(got.Err.Fields, c.want) || got.Err.Status != rule.status || got.Err.Next != rule.next || got.Err.Operation != "" {
			t.Errorf("%s: %+v", name, got.Err)
		}
	}
}

func TestReasonsNeedADeclaringCommand(t *testing.T) {
	f, ann := basic(t)
	reasoned(f, "link_missing")
	f.h.apply = func(Context, *Target) (Outcome, error) { return Outcome{}, Fail(PrerequisiteFailed, "link_missing") }
	got := f.code("an undeclaring command", f.c.Execute(adjust(ann, "k-plain", "1")), PrerequisiteFailed)
	if got.Err.Fields != nil {
		t.Errorf("a command without reasons carries %v", got.Err.Fields)
	}
}

func TestReasonDeclarationsAreBounded(t *testing.T) {
	f := setup(t)
	many := make([]string, maxReasons+1)
	for index := range many {
		many[index] = "r" + strings.Repeat("a", index%8) + string(rune('a'+index%26)) + string(rune('a'+index/26))
	}
	for name, reasons := range map[string][]string{
		"an empty reason":         {""},
		"an upper-case reason":    {"Link_missing"},
		"an inner capital":        {"link_Missing"},
		"a dashed reason":         {"link-missing"},
		"a leading digit":         {"1_link"},
		"a leading underscore":    {"_link"},
		"a spaced reason":         {"link missing"},
		"a reason with a value":   {"link=1"},
		"a long reason":           {strings.Repeat("a", maxReasonBytes+1)},
		"a repeated reason":       {"link_missing", "link_missing"},
		"too many reasons":        many,
		"a non-ASCII letter":      {"línk"},
		"a reason with a newline": {"link\nmissing"},
	} {
		d := Definition{ID: "x." + strings.ReplaceAll(name, " ", "_"), Permission: Permission{Action: gate.Issue, Kind: "statement"}, Mutating: true, Reasons: reasons}
		if err := f.c.Register(d); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	edge := Definition{ID: "x.edge", Permission: Permission{Action: gate.Issue, Kind: "statement"}, Mutating: true, Reasons: append(many[:maxReasons:maxReasons], strings.Repeat("z", maxReasonBytes))[1:]}
	if err := f.c.Register(edge); err != nil {
		t.Errorf("the bounds themselves: %v", err)
	}
}

func TestTheCatalogueAndDocumentPinTheReasons(t *testing.T) {
	f := setup(t)
	reasons := []string{"no_rule", "link_missing"}
	f.must(f.c.Register(Definition{ID: "statement.reasoned", Permission: Permission{Action: gate.Issue, Kind: "statement"}, Mutating: true, Reasons: reasons, Handler: f.h}))
	reasons[0] = "changed"
	for _, e := range f.c.Catalogue() {
		switch {
		case e.ID == "statement.reasoned" && !reflect.DeepEqual(e.Reasons, []string{"no_rule", "link_missing"}):
			t.Errorf("catalogue %v", e.Reasons)
		case e.ID != "statement.reasoned" && e.Reasons != nil:
			t.Errorf("%s declares %v", e.ID, e.Reasons)
		}
	}
	listed := f.c.Catalogue()
	for _, e := range listed {
		if e.ID == "statement.reasoned" {
			e.Reasons[0] = "mutated"
		}
	}
	document, err := f.c.OpenAPI("t", "1")
	f.must(err)
	var parsed map[string]any
	f.must(json.Unmarshal(document, &parsed))
	post := func(command string) map[string]any {
		return parsed["paths"].(map[string]any)["/commands/"+command].(map[string]any)["post"].(map[string]any)
	}
	if got := post("statement.reasoned")["x-reasons"]; !reflect.DeepEqual(got, map[string]any{"prerequisite_failed": []any{"link_missing", "no_rule"}}) {
		t.Errorf("x-reasons %v", got)
	}
	if _, present := post("statement.adjust")["x-reasons"]; present {
		t.Error("a command without reasons is documented with reasons")
	}
}
