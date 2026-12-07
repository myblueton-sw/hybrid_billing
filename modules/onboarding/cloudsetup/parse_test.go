package cloudsetup

import (
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"
)

func tree(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

func encode(t *testing.T, root map[string]any) []byte {
	t.Helper()
	data, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func questionOf(root map[string]any, id string) map[string]any {
	for _, q := range root["clouds"].(map[string]any)["aws"].(map[string]any)["questions"].([]any) {
		if q.(map[string]any)["id"] == id {
			return q.(map[string]any)
		}
	}
	panic(id)
}

func optionOf(root map[string]any, question, id string) map[string]any {
	for _, o := range questionOf(root, question)["options"].([]any) {
		if o.(map[string]any)["id"] == id {
			return o.(map[string]any)
		}
	}
	panic(id)
}

func stepOf(root map[string]any, guide string) map[string]any {
	return root["guides"].(map[string]any)[guide].([]any)[0].(map[string]any)
}

func TestTheShippedFilesParse(t *testing.T) {
	r := mustLoad(t)
	if r.Schema != 1 || len(r.Clouds) != 1 || r.Clouds["aws"].Start != "aws.payer" {
		t.Fatalf("rules %+v", r)
	}
	guides, err := ParseGuides(contracts.Guides())
	if err != nil {
		t.Fatal(err)
	}
	if guides["aws.data_export"][0].Labels["ko"] != nil || guides["aws.data_export"][0].Checked != "2026-12-07" {
		t.Fatalf("guide %+v", guides["aws.data_export"][0])
	}
}

func TestTheRuleParserFailsClosed(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"unknown root key", func(r map[string]any) { r["extra"] = 1 }, `unknown key "extra"`},
		{"key differing in case", func(r map[string]any) { r["Schema"] = 1 }, `unknown key "Schema"`},
		{"schema 2", func(r map[string]any) { r["schema"] = 2 }, "schema must be 1"},
		{"unknown option key", func(r map[string]any) { optionOf(r, "aws.payer", "direct")["note"] = "x" }, `unknown key "note"`},
		{"duplicate question", func(r map[string]any) { questionOf(r, "aws.resale")["id"] = "aws.payer" }, "duplicate question"},
		{"duplicate option", func(r map[string]any) { optionOf(r, "aws.payer", "resell")["id"] = "direct" }, "duplicate option"},
		{"ID shared across kinds", func(r map[string]any) { questionOf(r, "aws.resale")["id"] = "aws.billed" }, "is both"},
		{"malformed ID", func(r map[string]any) { optionOf(r, "aws.payer", "direct")["id"] = "Direct" }, "malformed"},
		{"unresolved question", func(r map[string]any) {
			optionOf(r, "aws.payer", "direct")["next"] = map[string]any{"question": "aws.nope"}
		}, "unknown question"},
		{"unresolved outcome", func(r map[string]any) {
			optionOf(r, "aws.payer", "direct")["next"] = map[string]any{"outcome": "aws.nope"}
		}, "unknown outcome"},
		{"next with both tags", func(r map[string]any) {
			optionOf(r, "aws.payer", "direct")["next"] = map[string]any{"question": "aws.kind", "outcome": "aws.billed"}
		}, "exactly one of question or outcome"},
		{"next with no tag", func(r map[string]any) { optionOf(r, "aws.payer", "direct")["next"] = map[string]any{} }, "exactly one of question or outcome"},
		{"next to a conflict", func(r map[string]any) {
			optionOf(r, "aws.payer", "direct")["next"] = map[string]any{"outcome": "aws.kind_conflict"}
		}, "only through its confirm question"},
		{"when without disabled", func(r map[string]any) { delete(optionOf(r, "aws.scope", "organization"), "disabled") }, "needs disabled and next"},
		{"always disabled with next", func(r map[string]any) {
			optionOf(r, "aws.basis", "pro_forma")["next"] = map[string]any{"outcome": "aws.billed"}
		}, "cannot lead anywhere"},
		{"option without next", func(r map[string]any) { delete(optionOf(r, "aws.payer", "direct"), "next") }, "needs next"},
		{"unknown mode", func(r map[string]any) { questionOf(r, "aws.payer")["mode"] = "detect" }, "mode must be ask or confirm"},
		{"confirm without fact", func(r map[string]any) { delete(questionOf(r, "aws.kind"), "fact") }, `missing "fact"`},
		{"ask with a fact", func(r map[string]any) { questionOf(r, "aws.payer")["fact"] = "aws.account_kind" }, `unknown key "fact"`},
		{"confirm on unknown fact", func(r map[string]any) { questionOf(r, "aws.kind")["fact"] = "aws.nope" }, "unknown fact"},
		{"confirm options differ from values", func(r map[string]any) {
			q := questionOf(r, "aws.kind")
			q["options"] = q["options"].([]any)[:2]
		}, "options must equal the values"},
		{"unknown evidence", func(r map[string]any) { optionOf(r, "aws.payer", "direct")["evidence"] = "X" }, "is not D, I or U"},
		{"U without fallback", func(r map[string]any) { delete(optionOf(r, "aws.kms", "kms_cmk"), "fallback") }, "needs a fallback"},
		{"fallback without U", func(r map[string]any) { optionOf(r, "aws.payer", "direct")["fallback"] = "aws.stack" }, "needs a fallback"},
		{"unresolved fallback", func(r map[string]any) { optionOf(r, "aws.kms", "kms_cmk")["fallback"] = "aws.nope" }, "unknown fallback guide"},
		{"unresolved recipe guide", func(r map[string]any) {
			r["outcomes"].(map[string]any)["aws.billed"] = map[string]any{"recipe": map[string]any{"id": "aws.billed", "guides": []any{"aws.nope"}}}
		}, "unknown guide"},
		{"outcome with two kinds", func(r map[string]any) {
			r["outcomes"].(map[string]any)["aws.billed"].(map[string]any)["not_supported"] = map[string]any{"reason": "a.b", "alternative": "a.c"}
		}, "exactly one of not_supported"},
		{"orphan conflict", func(r map[string]any) {
			r["outcomes"].(map[string]any)["aws.other_conflict"] = map[string]any{"conflict": map[string]any{"fact": "aws.account_kind", "question": "aws.kind"}}
		}, "names this conflict"},
		{"condition without in", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"answer": "aws.resale"}
		}, `missing "in"`},
		{"condition with two forms", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"answer": "aws.resale", "in": []any{"transfer"}, "not": map[string]any{}}
		}, `unknown key "not"`},
		{"condition on unknown question", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"answer": "aws.nope", "in": []any{"x"}}
		}, "unknown question"},
		{"condition value not an option", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"answer": "aws.resale", "in": []any{"nope"}}
		}, "is not an option"},
		{"condition value not a fact value", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"fact": "aws.account_kind", "in": []any{"nope"}}
		}, "is not a value"},
		{"empty condition list", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"any": []any{}}
		}, "not a non-empty array"},
		{"unknown condition", func(r map[string]any) {
			optionOf(r, "aws.scope", "billing_group")["when"] = map[string]any{"equals": "x"}
		}, "not a condition"},
		{"cycle", func(r map[string]any) {
			optionOf(r, "aws.kms", "sse_s3")["next"] = map[string]any{"question": "aws.payer"}
		}, "cycle"},
		{"unknown start", func(r map[string]any) {
			r["clouds"].(map[string]any)["aws"].(map[string]any)["start"] = "aws.nope"
		}, "unknown start"},
	}
	guides := contracts.Guides()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := tree(t, contracts.Rules())
			tc.mutate(root)
			_, err := Parse(encode(t, root), guides)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTheGuideParserFailsClosed(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"schema 2", func(g map[string]any) { g["schema"] = 2 }, "schema must be 1"},
		{"unknown language", func(g map[string]any) { stepOf(g, "aws.stack")["labels"].(map[string]any)["fr"] = nil }, `unknown key "fr"`},
		{"missing language", func(g map[string]any) { delete(stepOf(g, "aws.stack")["labels"].(map[string]any), "ko") }, `missing "ko"`},
		{"empty label", func(g map[string]any) { stepOf(g, "aws.stack")["labels"].(map[string]any)["en"] = "" }, "not a non-empty string"},
		{"impossible date", func(g map[string]any) { stepOf(g, "aws.stack")["checked"] = "2026-02-30" }, "not a date"},
		{"date format", func(g map[string]any) { stepOf(g, "aws.stack")["checked"] = "7 Dec 2026" }, "malformed"},
		{"plain http source", func(g map[string]any) { stepOf(g, "aws.stack")["source"] = "http://example.com" }, "not an https URL"},
		{"no steps", func(g map[string]any) { g["guides"].(map[string]any)["aws.stack"] = []any{} }, "not a non-empty array"},
		{"unknown step key", func(g map[string]any) { stepOf(g, "aws.stack")["note"] = "x" }, `unknown key "note"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := tree(t, contracts.Guides())
			tc.mutate(root)
			_, err := Parse(contracts.Rules(), encode(t, root))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v, want %q", err, tc.want)
			}
		})
	}
}

func TestTheParserRejectsBrokenDocuments(t *testing.T) {
	for name, data := range map[string]string{
		"empty":    "",
		"trailing": `{"schema":1} {}`,
		"array":    `[]`,
		"invalid":  `{"schema":`,
	} {
		if _, err := Parse([]byte(data), contracts.Guides()); err == nil {
			t.Errorf("%s: parsed", name)
		}
	}
}

func TestARepeatedKeyIsRefusedAtAnyDepth(t *testing.T) {
	shipped := string(contracts.Rules())
	repeated := strings.Replace(shipped, `"outcomes": {`, `"outcomes": {"aws.billed": {"recipe": {"id": "aws.billed", "guides": []}}, `, 1)
	if repeated == shipped {
		t.Fatal("the shipped rules changed shape")
	}
	for name, doc := range map[string]string{
		"root":         `{"schema": 1, "schema": 1}`,
		"nested":       `{"a": {"b": 1, "b": 2}}`,
		"inside array": `{"a": [{"b": 1, "b": 2}]}`,
		"outcome":      repeated,
	} {
		if _, err := Parse([]byte(doc), contracts.Guides()); err == nil || !strings.Contains(err.Error(), "duplicate key") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ParseGuides([]byte(`{"schema": 1, "guides": {}, "guides": {}}`)); err == nil || !strings.Contains(err.Error(), "duplicate key") {
		t.Errorf("guides: %v", err)
	}
	if _, err := Parse([]byte(`{"a": [{"b": 1}, {"b": 2}], "c": {"b": 3}}`), contracts.Guides()); err != nil && strings.Contains(err.Error(), "duplicate key") {
		t.Errorf("keys in sibling objects are not repeats: %v", err)
	}
}
