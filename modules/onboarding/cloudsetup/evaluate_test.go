package cloudsetup

import (
	"bytes"
	"reflect"
	"testing"

	contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"
)

func TestAnUnknownCloudOrMalformedInputIsAnError(t *testing.T) {
	r := mustLoad(t)
	for name, tc := range map[string]struct {
		cloud          string
		answers, facts map[string]string
		want           string
	}{
		"cloud":         {"gcp", nil, nil, ErrUnknownCloud},
		"answer value":  {"aws", map[string]string{"aws.payer": "Direct"}, nil, ErrInvalidInput},
		"answer key":    {"aws", map[string]string{"AWS payer": "direct"}, nil, ErrInvalidInput},
		"unknown fact":  {"aws", nil, map[string]string{"aws.nope": "member"}, ErrInvalidInput},
		"unlisted fact": {"aws", nil, map[string]string{"aws.account_kind": "payer"}, ErrInvalidInput},
	} {
		res := Evaluate(r, tc.cloud, tc.answers, tc.facts)
		if res.Error != tc.want || res.Current != nil || res.Next != nil || len(res.Path) != 0 || len(res.Invalidated) != 0 {
			t.Errorf("%s: %s", name, res.Canonical())
		}
	}
}

func TestADisabledOrUnknownAnswerIsInvalidatedAndTheQuestionStaysOpen(t *testing.T) {
	r := mustLoad(t)
	base := map[string]string{"aws.payer": "resell", "aws.resale": "conductor", "aws.kind": "member"}
	for _, answer := range []string{"organization", "retired"} {
		res := Evaluate(r, "aws", with(base, "aws.scope", answer), nil)
		if res.Current == nil || res.Current.Question != "aws.scope" || !reflect.DeepEqual(res.Invalidated, []string{"aws.scope"}) {
			t.Fatalf("%s: %s", answer, res.Canonical())
		}
	}
}

func TestASingleEnabledOptionIsTakenImplicitly(t *testing.T) {
	r := mustLoad(t)
	res := Evaluate(r, "aws", map[string]string{"aws.payer": "direct", "aws.kind": "member"}, nil)
	want := []Step{{"aws.payer", "direct", false}, {"aws.kind", "member", false}, {"aws.scope", "account", true}, {"aws.basis", "billed", true}}
	if !reflect.DeepEqual(res.Path, want) || res.Current.Question != "aws.destination" {
		t.Fatalf("%s", res.Canonical())
	}
}

func TestADetectedFactAnswersItsConfirmQuestion(t *testing.T) {
	r := mustLoad(t)
	res := Evaluate(r, "aws", map[string]string{"aws.payer": "direct"}, map[string]string{"aws.account_kind": "management"})
	if res.Path[1] != (Step{"aws.kind", "management", true}) || res.Current.Question != "aws.scope" {
		t.Fatalf("%s", res.Canonical())
	}
}

func TestAContradictedFactStopsAtTheConflictAndBothExitsResolveIt(t *testing.T) {
	r := mustLoad(t)
	facts := map[string]string{"aws.account_kind": "member"}
	answers := map[string]string{"aws.payer": "direct", "aws.kind": "management", "aws.scope": "organization", "aws.destination": "new_bucket"}
	res := Evaluate(r, "aws", answers, facts)
	if res.Next == nil || res.Next.Outcome != "aws.kind_conflict" || res.Current != nil {
		t.Fatalf("%s", res.Canonical())
	}
	if !reflect.DeepEqual(res.Invalidated, []string{"aws.destination", "aws.scope"}) {
		t.Fatalf("invalidated %v", res.Invalidated)
	}
	detected := Evaluate(r, "aws", UseDetected(r, res.Next.Outcome, answers, facts), facts)
	if detected.Path[1] != (Step{"aws.kind", "member", false}) || !reflect.DeepEqual(detected.Invalidated, []string{"aws.scope"}) {
		t.Fatalf("use detected: %s", detected.Canonical())
	}
	back := Evaluate(r, "aws", GoBack(r, res.Next.Outcome, answers), facts)
	if back.Path[1] != (Step{"aws.kind", "member", true}) || !reflect.DeepEqual(back.Invalidated, []string{"aws.scope"}) {
		t.Fatalf("go back: %s", back.Canonical())
	}
	if answers["aws.kind"] != "management" {
		t.Fatal("an exit changed the caller's answers")
	}
}

func TestChangingAnEarlierAnswerInvalidatesTheAnswersOffThePath(t *testing.T) {
	r := mustLoad(t)
	answers := map[string]string{"aws.payer": "partner_bills_us", "aws.kind": "management", "aws.scope": "organization", "aws.other": "x"}
	res := Evaluate(r, "aws", answers, nil)
	if res.Next.Outcome != "aws.bill_source" || !reflect.DeepEqual(res.Invalidated, []string{"aws.kind", "aws.other", "aws.scope"}) {
		t.Fatalf("%s", res.Canonical())
	}
}

func TestAQuestionWithNoEnabledOptionIsAnError(t *testing.T) {
	root := tree(t, contracts.Rules())
	for _, o := range questionOf(root, "aws.payer")["options"].([]any) {
		o.(map[string]any)["when"] = map[string]any{"fact": "aws.account_kind", "in": []any{"member"}}
		o.(map[string]any)["disabled"] = map[string]any{"reason": "a.b", "alternative": "a.c"}
	}
	r, err := Parse(encode(t, root), contracts.Guides())
	if err != nil {
		t.Fatal(err)
	}
	res := Evaluate(r, "aws", nil, nil)
	if res.Error != ErrNoEnabledOption || res.Current == nil || res.Current.Question != "aws.payer" {
		t.Fatalf("%s", res.Canonical())
	}
	if Evaluate(r, "aws", nil, map[string]string{"aws.account_kind": "member"}).Error != "" {
		t.Fatal("the fact did not enable the options")
	}
}

func TestEvaluationIsPureAndCanonical(t *testing.T) {
	r := mustLoad(t)
	answers := map[string]string{"aws.payer": "resell", "aws.resale": "transfer"}
	first := Evaluate(r, "aws", answers, nil).Canonical()
	second := Evaluate(r, "aws", copyAnswers(answers), map[string]string{}).Canonical()
	if !bytes.Equal(first, second) || bytes.ContainsAny(first, " \n") {
		t.Fatalf("%s\n%s", first, second)
	}
	if len(answers) != 2 {
		t.Fatal("evaluation changed its input")
	}
}
