package cloudsetup

import (
	"bytes"
	"encoding/json"
	"sort"
)

const (
	ErrUnknownCloud    = "unknown_cloud"
	ErrInvalidInput    = "invalid_input"
	ErrNoEnabledOption = "no_enabled_option"
)

type Step struct {
	Question string
	Answer   string
	Implicit bool
}

type OptionState struct {
	ID          string
	Enabled     bool
	Preselected bool
	Disabled    *Reason
}

type Current struct {
	Question string
	Options  []OptionState
}

type Result struct {
	Path        []Step
	Current     *Current
	Next        *Next
	Invalidated []string
	Error       string
}

func Evaluate(r *Rules, cloud string, answers, facts map[string]string) Result {
	c, ok := r.Clouds[cloud]
	if !ok {
		return Result{Error: ErrUnknownCloud}
	}
	if !validInput(r, answers, facts) {
		return Result{Error: ErrInvalidInput}
	}
	res := Result{}
	rejected := map[string]bool{}
	onPath := map[string]string{}
	id := c.Start
	for depth := 0; depth <= len(c.Questions); depth++ {
		q, _ := c.Question(id)
		states := optionStates(q, onPath, facts)
		enabled := 0
		for _, s := range states {
			if s.Enabled {
				enabled++
			}
		}
		if enabled == 0 {
			res.Current = &Current{Question: q.ID, Options: states}
			res.Error = ErrNoEnabledOption
			break
		}
		fact, hasFact := "", false
		if q.Mode == "confirm" {
			fact, hasFact = facts[q.Fact]
		}
		answer, hasAnswer := answers[q.ID]
		if hasAnswer && !isEnabled(states, answer) {
			rejected[q.ID] = true
			hasAnswer = false
		}
		step := Step{Question: q.ID, Answer: answer}
		switch {
		case hasAnswer:
		case hasFact && isEnabled(states, fact):
			step = Step{Question: q.ID, Answer: fact, Implicit: true}
		case enabled == 1:
			for _, s := range states {
				if s.Enabled {
					step = Step{Question: q.ID, Answer: s.ID, Implicit: true}
				}
			}
		default:
			res.Current = &Current{Question: q.ID, Options: states}
		}
		if res.Current != nil {
			break
		}
		res.Path = append(res.Path, step)
		onPath[q.ID] = step.Answer
		if hasFact && step.Answer != fact {
			res.Next = &Next{Outcome: q.Conflict}
			break
		}
		next := option(q, step.Answer).Next
		if next.Outcome != "" {
			res.Next = &Next{Outcome: next.Outcome}
			break
		}
		id = next.Question
	}
	for q := range answers {
		if _, ok := onPath[q]; !ok || rejected[q] {
			res.Invalidated = append(res.Invalidated, q)
		}
	}
	sort.Strings(res.Invalidated)
	return res
}

func validInput(r *Rules, answers, facts map[string]string) bool {
	for q, a := range answers {
		if !idPattern.MatchString(q) || !localPattern.MatchString(a) {
			return false
		}
	}
	for id, v := range facts {
		f, ok := r.facts[id]
		if !ok || !contains(f.Values, v) {
			return false
		}
	}
	return true
}

func optionStates(q Question, onPath, facts map[string]string) []OptionState {
	fact, hasFact := "", false
	if q.Mode == "confirm" {
		fact, hasFact = facts[q.Fact]
	}
	states := make([]OptionState, 0, len(q.Options))
	for _, o := range q.Options {
		enabled := o.Disabled == nil || (o.When != nil && holds(*o.When, onPath, facts))
		s := OptionState{ID: o.ID, Enabled: enabled, Preselected: hasFact && o.ID == fact}
		if !enabled {
			s.Disabled = o.Disabled
		}
		states = append(states, s)
	}
	return states
}

func holds(c Condition, onPath, facts map[string]string) bool {
	switch {
	case c.Answer != "":
		v, ok := onPath[c.Answer]
		return ok && contains(c.In, v)
	case c.Fact != "":
		v, ok := facts[c.Fact]
		return ok && contains(c.In, v)
	case c.Not != nil:
		return !holds(*c.Not, onPath, facts)
	case c.All != nil:
		for _, inner := range c.All {
			if !holds(inner, onPath, facts) {
				return false
			}
		}
		return true
	default:
		for _, inner := range c.Any {
			if holds(inner, onPath, facts) {
				return true
			}
		}
		return false
	}
}

func isEnabled(states []OptionState, id string) bool {
	for _, s := range states {
		if s.ID == id {
			return s.Enabled
		}
	}
	return false
}

func option(q Question, id string) Option {
	for _, o := range q.Options {
		if o.ID == id {
			return o
		}
	}
	return Option{}
}

func UseDetected(r *Rules, outcome string, answers, facts map[string]string) map[string]string {
	out := copyAnswers(answers)
	if o, ok := r.Outcomes[outcome]; ok && o.Conflict != nil {
		if v, ok := facts[o.Conflict.Fact]; ok {
			out[o.Conflict.Question] = v
		}
	}
	return out
}

func GoBack(r *Rules, outcome string, answers map[string]string) map[string]string {
	out := copyAnswers(answers)
	if o, ok := r.Outcomes[outcome]; ok && o.Conflict != nil {
		delete(out, o.Conflict.Question)
	}
	return out
}

func copyAnswers(answers map[string]string) map[string]string {
	out := make(map[string]string, len(answers))
	for k, v := range answers {
		out[k] = v
	}
	return out
}

func (res Result) Canonical() []byte {
	path := []any{}
	for _, s := range res.Path {
		path = append(path, map[string]any{"question": s.Question, "answer": s.Answer, "implicit": s.Implicit})
	}
	var current any
	if res.Current != nil {
		options := []any{}
		for _, o := range res.Current.Options {
			m := map[string]any{"id": o.ID, "enabled": o.Enabled, "preselected": o.Preselected}
			if o.Disabled != nil {
				m["disabled"] = map[string]any{"reason": o.Disabled.Reason, "alternative": o.Disabled.Alternative}
			}
			options = append(options, m)
		}
		current = map[string]any{"question": res.Current.Question, "options": options}
	}
	var next any
	if res.Next != nil {
		if res.Next.Outcome != "" {
			next = map[string]any{"outcome": res.Next.Outcome}
		} else {
			next = map[string]any{"question": res.Next.Question}
		}
	}
	var code any
	if res.Error != "" {
		code = res.Error
	}
	invalidated := []any{}
	for _, q := range res.Invalidated {
		invalidated = append(invalidated, q)
	}
	return canonical(map[string]any{
		"path": path, "current": current, "next": next, "invalidated": invalidated, "error": code,
	})
}

func canonical(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}
