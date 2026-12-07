package cloudsetup

import (
	"bytes"
	"flag"
	"os"
	"testing"

	contracts "github.com/myblueton-sw/hybrid_billing/packages/contracts/onboarding"
)

var update = flag.Bool("update", false, "rewrite packages/contracts/onboarding/vectors.json")

const vectorsPath = "../../../packages/contracts/onboarding/vectors.json"

type vector struct {
	cloud   string
	answers map[string]string
	facts   map[string]string
	exit    string
	output  []byte
}

func mustLoad(t *testing.T) *Rules {
	t.Helper()
	r, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func run(r *Rules, cloud string, answers, facts map[string]string, exit string) Result {
	if exit == "" {
		return Evaluate(r, cloud, answers, facts)
	}
	first := Evaluate(r, cloud, answers, facts)
	if first.Next == nil || first.Next.Outcome == "" || r.Outcomes[first.Next.Outcome].Conflict == nil {
		panic("an exit vector must start at a conflict")
	}
	if exit == "use_detected" {
		return Evaluate(r, cloud, UseDetected(r, first.Next.Outcome, answers, facts), facts)
	}
	return Evaluate(r, cloud, GoBack(r, first.Next.Outcome, answers), facts)
}

func with(answers map[string]string, key, value string) map[string]string {
	out := copyAnswers(answers)
	out[key] = value
	return out
}

func factAssignments(r *Rules) []map[string]string {
	sets := []map[string]string{{}}
	for _, f := range r.Facts {
		var next []map[string]string
		for _, base := range sets {
			next = append(next, copyAnswers(base))
			for _, v := range f.Values {
				next = append(next, with(base, f.ID, v))
			}
		}
		sets = next
	}
	return sets
}

func generate(r *Rules) []vector {
	var out []vector
	seen := map[string]bool{}
	add := func(cloud string, answers, facts map[string]string, exit string) (Result, bool) {
		key := string(canonical(map[string]any{"c": cloud, "a": answers, "f": facts, "e": exit}))
		res := run(r, cloud, answers, facts, exit)
		if seen[key] {
			return res, false
		}
		seen[key] = true
		out = append(out, vector{cloud, answers, facts, exit, res.Canonical()})
		return res, true
	}
	for _, cloud := range sortedKeys(r.Clouds) {
		c := r.Clouds[cloud]
		for _, facts := range factAssignments(r) {
			visited := map[string]bool{}
			var explore func(answers map[string]string)
			explore = func(answers map[string]string) {
				key := string(canonical(answers))
				if visited[key] {
					return
				}
				visited[key] = true
				res, _ := add(cloud, answers, facts, "")
				if res.Current != nil {
					for _, o := range res.Current.Options {
						next := with(answers, res.Current.Question, o.ID)
						if o.Enabled {
							explore(next)
						} else {
							add(cloud, next, facts, "")
						}
					}
					add(cloud, with(answers, res.Current.Question, "retired_option"), facts, "")
				}
				prefix := map[string]string{}
				for _, s := range res.Path {
					if s.Implicit {
						q, _ := c.Question(s.Question)
						for _, o := range q.Options {
							if o.ID != s.Answer {
								explore(with(prefix, s.Question, o.ID))
							}
						}
					} else {
						prefix[s.Question] = s.Answer
					}
				}
				if res.Next == nil {
					return
				}
				if r.Outcomes[res.Next.Outcome].Conflict != nil {
					add(cloud, answers, facts, "use_detected")
					add(cloud, answers, facts, "go_back")
				}
				if len(facts) > 0 {
					return
				}
				for _, s := range res.Path {
					if s.Implicit {
						continue
					}
					q, _ := c.Question(s.Question)
					for _, o := range q.Options {
						if o.ID != s.Answer {
							add(cloud, with(answers, s.Question, o.ID), facts, "")
						}
					}
				}
			}
			explore(map[string]string{})
			add(cloud, map[string]string{c.Start: c.Questions[0].Options[0].ID, cloud + ".retired_question": "retired_option"}, facts, "")
		}
		add(cloud, map[string]string{c.Start: "Not An ID"}, map[string]string{}, "")
		add(cloud, map[string]string{}, map[string]string{cloud + ".unknown_fact": "x"}, "")
		add(cloud, map[string]string{}, map[string]string{r.Facts[0].ID: "not_a_value"}, "")
	}
	add("unknown", map[string]string{}, map[string]string{}, "")
	return out
}

func encodeVectors(r *Rules, vs []vector) []byte {
	var buf bytes.Buffer
	buf.WriteString(`{"digest":"` + contracts.RulesDigest + `","schema":1,"vectors":[`)
	for i, v := range vs {
		if i > 0 {
			buf.WriteString(",")
		}
		m := map[string]any{"cloud": v.cloud, "answers": v.answers, "facts": v.facts, "output": string(v.output)}
		if v.exit != "" {
			m["exit"] = v.exit
		}
		buf.WriteString("\n")
		buf.Write(canonical(m))
	}
	buf.WriteString("\n]}\n")
	return buf.Bytes()
}

func TestTheVectorsFileMatchesTheGeneratorAndTheRuleDigest(t *testing.T) {
	r := mustLoad(t)
	want := encodeVectors(r, generate(r))
	if *update {
		if err := os.WriteFile(vectorsPath, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(vectorsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("vectors.json differs from the generator; run go test ./modules/onboarding/cloudsetup -update and review the diff")
	}
}

func TestTheVectorsCoverEveryKindOfInput(t *testing.T) {
	r := mustLoad(t)
	vs := generate(r)
	seen := map[string]bool{}
	for _, v := range vs {
		switch {
		case v.exit != "":
			seen["exit:"+v.exit] = true
		case bytes.Contains(v.output, []byte(`"error":"`)):
			seen["error"] = true
		}
		if bytes.Contains(v.output, []byte(`"invalidated":["`)) {
			seen["invalidated"] = true
		}
		for q, a := range v.answers {
			if a == "retired_option" {
				seen["unknown option"] = true
			}
			if q == "aws.retired_question" {
				seen["unknown question"] = true
			}
		}
		if bytes.Contains(v.output, []byte(`"outcome":"aws.kind_conflict"`)) {
			seen["conflict"] = true
		}
	}
	for _, want := range []string{"exit:use_detected", "exit:go_back", "error", "invalidated", "unknown option", "unknown question", "conflict"} {
		if !seen[want] {
			t.Errorf("no vector covers %s", want)
		}
	}
}
