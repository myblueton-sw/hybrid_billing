package setupstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/cloudsetup"
	contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"
)

var at = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

func embedded(t *testing.T) *Store {
	t.Helper()
	st, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func changedRules(t *testing.T, change func(map[string]any)) *cloudsetup.Rules {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(contracts.Rules(), &doc); err != nil {
		t.Fatal(err)
	}
	change(doc)
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := cloudsetup.Parse(data, contracts.Guides())
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func must(t *testing.T, st *Store, op Op, err error) Op {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Apply(op); err != nil {
		t.Fatal(err)
	}
	return op
}

func answer(t *testing.T, st *Store, id, question, option string) Op {
	t.Helper()
	s, _ := st.Get("w1", id)
	op, _, err := st.Answer("w1", id, "alice", s.Seq, question, option, nil, at)
	return must(t, st, op, err)
}

func started(t *testing.T, st *Store, workspace string) Op {
	t.Helper()
	op, err := st.Start(workspace, "alice", "aws", "Production payer", at)
	return must(t, st, op, err)
}

func TestTheWizardWalksToARecipe(t *testing.T) {
	st := embedded(t)
	op := started(t, st, "w1")
	if op.Setup != "setup-1" || op.Seq != 1 || op.RulesDigest != contracts.RulesDigest || op.RulesSchema != contracts.RulesSchema {
		t.Fatalf("%+v", op)
	}
	answer(t, st, "setup-1", "aws.payer", "direct")
	answer(t, st, "setup-1", "aws.kind", "standalone")
	answer(t, st, "setup-1", "aws.scope", "account")
	last := answer(t, st, "setup-1", "aws.destination", "new_bucket")
	s, _ := st.Get("w1", "setup-1")
	view := st.Evaluate(s)
	if view.Result.Next == nil || view.Result.Next.Outcome != "aws.billed" || s.Seq != 5 || last.Seq != 5 || view.RulesChanged || view.CloudRemoved {
		t.Fatalf("%+v %+v", s, view)
	}
	answer(t, st, "setup-1", "aws.payer", "partner_bills_us")
	s, _ = st.Get("w1", "setup-1")
	if !reflect.DeepEqual(s.Answers, map[string]string{"aws.payer": "partner_bills_us"}) {
		t.Fatalf("an earlier change keeps only the answers on the path: %v", s.Answers)
	}
}

func TestRefusedAnswersChangeNothing(t *testing.T) {
	st := embedded(t)
	started(t, st, "w1")
	answer(t, st, "setup-1", "aws.payer", "direct")
	answer(t, st, "setup-1", "aws.kind", "standalone")
	before, _ := st.Get("w1", "setup-1")
	cases := map[string]struct {
		question, option string
		expected         uint64
		values           map[string]string
		want             error
		field            string
	}{
		"an off-path question":       {"aws.kms", "sse_s3", 3, nil, ErrInvalid, "question"},
		"an unknown question":        {"aws.nothing", "x", 3, nil, ErrInvalid, "question"},
		"a disabled option":          {"aws.scope", "organization", 3, nil, ErrInvalid, "option"},
		"an unknown option":          {"aws.scope", "everything", 3, nil, ErrInvalid, "option"},
		"a malformed option":         {"aws.scope", "Account", 3, nil, ErrInvalid, "option"},
		"a question with no option":  {"aws.scope", "", 3, nil, ErrInvalid, "option"},
		"an option with no question": {"", "account", 3, nil, ErrInvalid, "question"},
		"a stale expected":           {"aws.scope", "account", 2, nil, ErrStale, ""},
		"a bad value":                {"", "", 3, map[string]string{AccountID: "12345678901"}, ErrInvalid, "values"},
		"an unknown value":           {"", "", 3, map[string]string{"azure_tenant": "x"}, ErrInvalid, "values"},
	}
	for name, c := range cases {
		_, _, err := st.Answer("w1", "setup-1", "alice", c.expected, c.question, c.option, c.values, at)
		var named *InvalidError
		if !errors.Is(err, c.want) || (c.field != "" && (!errors.As(err, &named) || named.Field != c.field)) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && strings.Contains(err.Error(), "12345678901") {
			t.Errorf("%s echoes the value", name)
		}
	}
	if _, _, err := st.Answer("w2", "setup-1", "alice", 3, "", "", nil, at); !errors.Is(err, ErrNotFound) {
		t.Errorf("another workspace: %v", err)
	}
	after, _ := st.Get("w1", "setup-1")
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("a refusal changed the setup: %+v", after)
	}
}

func TestValuesAreSetClearedAndBounded(t *testing.T) {
	st := embedded(t)
	started(t, st, "w1")
	op, _, err := st.Answer("w1", "setup-1", "alice", 1, "", "", map[string]string{AccountID: "123456789012"}, at)
	must(t, st, op, err)
	if s, _ := st.Get("w1", "setup-1"); s.Values[AccountID] != "123456789012" || len(s.Answers) != 0 {
		t.Fatalf("%+v", s)
	}
	op, _, err = st.Answer("w1", "setup-1", "alice", 2, "aws.payer", "direct", map[string]string{AccountID: ""}, at)
	must(t, st, op, err)
	if s, _ := st.Get("w1", "setup-1"); len(s.Values) != 0 || s.Answers["aws.payer"] != "direct" {
		t.Fatalf("an empty value clears: %+v", s)
	}
	for name, text := range map[string]string{
		"a repeated key":   `{"aws_account_id":"123456789012","aws_account_id":"123456789012"}`,
		"an unknown name":  `{"azure_tenant":"x"}`,
		"a bad format":     `{"aws_account_id":"12345678901x"}`,
		"a number":         `{"aws_account_id":123456789012}`,
		"an array":         `["aws_account_id"]`,
		"trailing data":    `{"aws_account_id":"123456789012"} {}`,
		"malformed":        `{"aws_account_id":`,
		"a nested object":  `{"aws_account_id":{"a":"b"}}`,
		"too many entries": `{` + strings.Repeat(`"aws_account_id":"",`, 8) + `"aws_account_id":""}`,
		"empty":            ``,
	} {
		_, err := ParseValues(text)
		var named *InvalidError
		if !errors.As(err, &named) || named.Field != "values" || strings.Contains(err.Error(), "12345") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, err := ParseValues(` {"aws_account_id":"123456789012"} `); err != nil || got[AccountID] != "123456789012" {
		t.Errorf("%v %v", got, err)
	}
	if got, err := ParseValues(`{}`); err != nil || len(got) != 0 {
		t.Errorf("%v %v", got, err)
	}
}

func TestExitsResolveAConflict(t *testing.T) {
	for _, exit := range []string{ExitUseDetected, ExitGoBack} {
		st := embedded(t)
		started(t, st, "w1")
		if _, _, err := st.Exit("w1", "setup-1", "alice", 1, exit, at); !errors.Is(err, ErrStage) {
			t.Fatalf("an exit without a conflict: %v", err)
		}
		answer(t, st, "setup-1", "aws.payer", "direct")
		seeded := Op{Kind: KindAnswer, At: at, Workspace: "w1", Setup: "setup-1", Seq: 3, Actor: "detector", Answers: map[string]string{"aws.payer": "direct"},
			Facts: map[string]string{"aws.account_kind": "management"}, RulesSchema: 1, RulesDigest: contracts.RulesDigest}
		if err := st.Apply(seeded); err != nil {
			t.Fatal(err)
		}
		answer(t, st, "setup-1", "aws.kind", "standalone")
		s, _ := st.Get("w1", "setup-1")
		if view := st.Evaluate(s); view.Result.Next == nil || view.Result.Next.Outcome != "aws.kind_conflict" {
			t.Fatalf("%+v", view.Result)
		}
		if _, _, err := st.Exit("w1", "setup-1", "alice", s.Seq, "stay", at); !errors.Is(err, ErrInvalid) {
			t.Fatalf("an unknown exit: %v", err)
		}
		op, res, err := st.Exit("w1", "setup-1", "alice", s.Seq, exit, at)
		must(t, st, op, err)
		s, _ = st.Get("w1", "setup-1")
		want := map[string]string{"aws.payer": "direct", "aws.kind": "management"}
		if exit == ExitGoBack {
			want = map[string]string{"aws.payer": "direct"}
		}
		if !reflect.DeepEqual(s.Answers, want) || res.Current == nil || res.Current.Question != "aws.scope" {
			t.Fatalf("%s: %v %+v", exit, s.Answers, res)
		}
	}
}

func TestRetiredSetupsRefuseChangesAndStayReadable(t *testing.T) {
	st := embedded(t)
	started(t, st, "w1")
	answer(t, st, "setup-1", "aws.payer", "direct")
	if _, err := st.Retire("w1", "setup-1", "alice", 1, at); !errors.Is(err, ErrStale) {
		t.Fatal(err)
	}
	op, err := st.Retire("w1", "setup-1", "alice", 2, at)
	must(t, st, op, err)
	if _, err := st.Retire("w1", "setup-1", "alice", 3, at); !errors.Is(err, ErrStage) {
		t.Fatal(err)
	}
	if _, err := st.Retire("w1", "setup-9", "alice", 1, at); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, _, err := st.Answer("w1", "setup-1", "alice", 3, "aws.payer", "resell", nil, at); !errors.Is(err, ErrStage) {
		t.Fatal(err)
	}
	if _, _, err := st.Exit("w1", "setup-1", "alice", 3, ExitGoBack, at); !errors.Is(err, ErrStage) {
		t.Fatal(err)
	}
	if s, _ := st.Get("w1", "setup-1"); s.State != StateRetired || s.Answers["aws.payer"] != "direct" {
		t.Fatalf("%+v", s)
	}
}

func TestStartLimitsAndNumbering(t *testing.T) {
	st := embedded(t)
	for name, c := range map[string][2]string{"an unknown cloud": {"azure", "x"}, "an empty label": {"aws", ""}, "a long label": {"aws", strings.Repeat("가", 81)},
		"a control character": {"aws", "a\nb"}, "padding": {"aws", " a"}, "bad bytes": {"aws", "a\xffb"}, "a bidi override": {"aws", "a\u202eb"}, "a zero-width joiner": {"aws", "a\u200db"}, "an account-length digit run": {"aws", "p 1234-5678 9012"}} {
		if _, err := st.Start("w1", "alice", c[0], c[1], at); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := st.Start("w1", "alice", "aws", strings.Repeat("가", 80), at); err != nil {
		t.Error(err)
	}
	for i := 0; i < MaxSetups; i++ {
		started(t, st, "w1")
	}
	if _, err := st.Start("w1", "alice", "aws", "one more", at); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	op := started(t, st, "w2")
	if op.Setup != "setup-1" {
		t.Fatalf("each workspace numbers its own setups: %s", op.Setup)
	}
	list := st.List("w1")
	if len(list) != MaxSetups || list[0].ID != "setup-1" || list[999].ID != "setup-1000" || len(st.List("w3")) != 0 {
		t.Fatalf("%d", len(list))
	}
	if st.Clouds()[0] != "aws" || st.Digest() != contracts.RulesDigest {
		t.Fatal(st.Clouds())
	}
	if _, err := New(nil, 1, "d"); err == nil {
		t.Fatal("a store without rules")
	}
}

func TestOpsAreDeterministicAndReplay(t *testing.T) {
	build := func() (*Store, []Op) {
		st := embedded(t)
		ops := []Op{started(t, st, "w1"), answer(t, st, "setup-1", "aws.payer", "direct")}
		op, _, err := st.Answer("w1", "setup-1", "alice", 2, "", "", map[string]string{AccountID: "123456789012"}, at)
		ops = append(ops, must(t, st, op, err), started(t, st, "w1"))
		retire, err := st.Retire("w1", "setup-2", "alice", 1, at)
		ops = append(ops, must(t, st, retire, err))
		return st, ops
	}
	first, ops := build()
	_, again := build()
	if !reflect.DeepEqual(ops, again) {
		t.Fatal("the same commands built different ops")
	}
	replayed := embedded(t)
	for _, op := range ops {
		data, err := json.Marshal(op)
		if err != nil {
			t.Fatal(err)
		}
		var decoded Op
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatal(err)
		}
		if err := replayed.Apply(decoded); err != nil {
			t.Fatalf("%s: %v", op.Kind, err)
		}
	}
	if !reflect.DeepEqual(first.List("w1"), replayed.List("w1")) {
		t.Fatal("replay differs")
	}
}

func TestReplayRefusesOpsThatDoNotContinue(t *testing.T) {
	base := Op{Kind: KindStart, At: at, Workspace: "w1", Setup: "setup-1", Seq: 1, Actor: "alice", Cloud: "aws", Label: "x", RulesSchema: 1, RulesDigest: "d"}
	next := Op{Kind: KindAnswer, At: at, Workspace: "w1", Setup: "setup-1", Seq: 2, Actor: "alice", RulesSchema: 1, RulesDigest: "d"}
	edit := func(op Op, change func(*Op)) Op { change(&op); return op }
	for name, op := range map[string]Op{
		"no time":            edit(base, func(o *Op) { o.At = time.Time{} }),
		"no actor":           edit(base, func(o *Op) { o.Actor = "" }),
		"an ID gap":          edit(base, func(o *Op) { o.Setup = "setup-2" }),
		"a padded ID":        edit(base, func(o *Op) { o.Setup = "setup-01" }),
		"a start seq":        edit(base, func(o *Op) { o.Seq = 2 }),
		"a bad label":        edit(base, func(o *Op) { o.Label = "" }),
		"start answers":      edit(base, func(o *Op) { o.Answers = map[string]string{"aws.payer": "direct"} }),
		"an unknown kind":    edit(next, func(o *Op) { o.Kind = "rename" }),
		"a seq gap":          edit(next, func(o *Op) { o.Seq = 3 }),
		"an unknown setup":   edit(next, func(o *Op) { o.Setup = "setup-7" }),
		"a bad value format": edit(next, func(o *Op) { o.Values = map[string]string{AccountID: "1234"} }),
		"an unknown value":   edit(next, func(o *Op) { o.Values = map[string]string{"azure": "1"} }),
		"too many facts": edit(next, func(o *Op) {
			o.Facts = map[string]string{}
			for i := 0; i <= MaxFacts; i++ {
				o.Facts[fmt.Sprintf("f%d", i)] = "v"
			}
		}),
		"no digest":      edit(next, func(o *Op) { o.RulesDigest = "" }),
		"a label change": edit(next, func(o *Op) { o.Label = "y" }),
		"retire values":  edit(next, func(o *Op) { o.Kind = KindRetire }),
	} {
		st := embedded(t)
		if op.Kind != KindStart {
			if err := st.Apply(base); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.Apply(op); !errors.Is(err, ErrReplay) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestARulesChangeReWalksWithoutChangingStoredAnswers(t *testing.T) {
	st := embedded(t)
	started(t, st, "w1")
	answer(t, st, "setup-1", "aws.payer", "direct")
	answer(t, st, "setup-1", "aws.kind", "standalone")
	answer(t, st, "setup-1", "aws.scope", "account")
	stored, _ := st.Get("w1", "setup-1")
	rules := changedRules(t, func(doc map[string]any) {
		payer := doc["clouds"].(map[string]any)["aws"].(map[string]any)["questions"].([]any)[0].(map[string]any)
		payer["options"].([]any)[0].(map[string]any)["next"] = map[string]any{"outcome": "aws.bill_source"}
	})
	later, err := New(rules, 1, "another-digest")
	if err != nil {
		t.Fatal(err)
	}
	start := Op{Kind: KindStart, At: at, Workspace: "w1", Setup: "setup-1", Seq: 1, Actor: "alice", Cloud: "aws", Label: "Production payer", RulesSchema: 1, RulesDigest: contracts.RulesDigest}
	saved := Op{Kind: KindAnswer, At: at, Workspace: "w1", Setup: "setup-1", Seq: 2, Actor: "alice", Answers: stored.Answers, RulesSchema: 1, RulesDigest: contracts.RulesDigest}
	for _, op := range []Op{start, saved} {
		if err := later.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	s, _ := later.Get("w1", "setup-1")
	view := later.Evaluate(s)
	if !view.RulesChanged || !reflect.DeepEqual(view.Invalidated, []string{"aws.kind", "aws.scope"}) || len(s.Answers) != 3 {
		t.Fatalf("%+v %v", view, s.Answers)
	}
	op, _, err := later.Answer("w1", "setup-1", "alice", 2, "", "", nil, at)
	must(t, later, op, err)
	s, _ = later.Get("w1", "setup-1")
	if !reflect.DeepEqual(s.Answers, map[string]string{"aws.payer": "direct"}) || s.RulesDigest != "another-digest" || later.Evaluate(s).RulesChanged {
		t.Fatalf("the next save keeps only valid answers with the new digest: %+v", s)
	}
	gone, err := New(changedRules(t, func(doc map[string]any) {
		clouds := doc["clouds"].(map[string]any)
		clouds["gcp"] = clouds["aws"]
		delete(clouds, "aws")
	}), 1, "third")
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []Op{start, saved} {
		if err := gone.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	s, _ = gone.Get("w1", "setup-1")
	if view := gone.Evaluate(s); !view.CloudRemoved || view.Result.Path != nil {
		t.Fatalf("%+v", view)
	}
	if _, _, err := gone.Answer("w1", "setup-1", "alice", 2, "", "", nil, at); !errors.Is(err, ErrStage) {
		t.Fatal(err)
	}
	if _, _, err := gone.Exit("w1", "setup-1", "alice", 2, ExitGoBack, at); !errors.Is(err, ErrStage) {
		t.Fatal(err)
	}
	retire, err := gone.Retire("w1", "setup-1", "alice", 2, at)
	must(t, gone, retire, err)
}

func TestStaleFactsCountAsAbsent(t *testing.T) {
	st := embedded(t)
	started(t, st, "w1")
	seeded := Op{Kind: KindAnswer, At: at, Workspace: "w1", Setup: "setup-1", Seq: 2, Actor: "detector", Answers: map[string]string{"aws.payer": "direct"},
		Facts: map[string]string{"aws.account_kind": "legacy", "aws.retired_fact": "yes"}, RulesSchema: 1, RulesDigest: contracts.RulesDigest}
	if err := st.Apply(seeded); err != nil {
		t.Fatal(err)
	}
	s, _ := st.Get("w1", "setup-1")
	view := st.Evaluate(s)
	if view.Result.Error != "" || view.Result.Current == nil || view.Result.Current.Question != "aws.kind" ||
		!reflect.DeepEqual(view.StaleFacts, []string{"aws.account_kind", "aws.retired_fact"}) {
		t.Fatalf("%+v", view)
	}
	answer(t, st, "setup-1", "aws.kind", "member")
	if s, _ := st.Get("w1", "setup-1"); len(s.Facts) != 0 {
		t.Fatalf("the next save drops stale facts: %v", s.Facts)
	}
}
