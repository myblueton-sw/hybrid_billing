package cloudsetup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

var (
	idPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)*$`)
	localPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	datePattern  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)
)

type parseError struct{ msg string }

func fail(format string, args ...any) {
	panic(parseError{fmt.Sprintf(format, args...)})
}

func guard(err *error) {
	if r := recover(); r != nil {
		p, ok := r.(parseError)
		if !ok {
			panic(r)
		}
		*err = errors.New(p.msg)
	}
}

func Parse(rulesData, guidesData []byte) (rules *Rules, err error) {
	defer guard(&err)
	guides := readGuides(decode(guidesData))
	r := readRules(decode(rulesData))
	r.Guides = guides
	resolve(r)
	return r, nil
}

func ParseGuides(data []byte) (guides map[string][]GuideStep, err error) {
	defer guard(&err)
	return readGuides(decode(data)), nil
}

func decode(data []byte) any {
	uniqueKeys(data)
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		fail("invalid JSON: %v", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		fail("trailing data after the document")
	}
	return v
}

func object(v any, where string, required, optional []string) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		fail("%s: not an object", where)
	}
	allowed := map[string]bool{}
	for _, k := range required {
		allowed[k] = true
		if _, ok := m[k]; !ok {
			fail("%s: missing %q", where, k)
		}
	}
	for _, k := range optional {
		allowed[k] = true
	}
	for k := range m {
		if !allowed[k] {
			fail("%s: unknown key %q", where, k)
		}
	}
	return m
}

func array(v any, where string) []any {
	a, ok := v.([]any)
	if !ok || len(a) == 0 {
		fail("%s: not a non-empty array", where)
	}
	return a
}

func text(v any, where string) string {
	s, ok := v.(string)
	if !ok || s == "" {
		fail("%s: not a non-empty string", where)
	}
	return s
}

func matching(v any, where string, pattern *regexp.Regexp) string {
	s := text(v, where)
	if !pattern.MatchString(s) {
		fail("%s: malformed %q", where, s)
	}
	return s
}

func schema(v any, where string) int {
	n, ok := v.(json.Number)
	if !ok || n.String() != "1" {
		fail("%s: schema must be 1", where)
	}
	return 1
}

func optionalString(m map[string]any, key, where string, pattern *regexp.Regexp) string {
	v, ok := m[key]
	if !ok {
		return ""
	}
	return matching(v, where+"."+key, pattern)
}

func readGuides(v any) map[string][]GuideStep {
	root := object(v, "guides", []string{"schema", "guides"}, nil)
	schema(root["schema"], "guides")
	all, ok := root["guides"].(map[string]any)
	if !ok || len(all) == 0 {
		fail("guides: not a non-empty object")
	}
	out := map[string][]GuideStep{}
	for id, raw := range all {
		if !idPattern.MatchString(id) {
			fail("guides: malformed ID %q", id)
		}
		var steps []GuideStep
		for i, s := range array(raw, id) {
			where := fmt.Sprintf("%s[%d]", id, i)
			step := object(s, where, []string{"labels", "checked", "source", "alternative"}, nil)
			labels := object(step["labels"], where+".labels", []string{"en", "ko", "ar"}, nil)
			parsed := map[string]*string{}
			for _, lang := range []string{"en", "ko", "ar"} {
				if labels[lang] == nil {
					parsed[lang] = nil
					continue
				}
				label := text(labels[lang], where+".labels."+lang)
				parsed[lang] = &label
			}
			checked := matching(step["checked"], where+".checked", datePattern)
			if _, err := time.Parse("2006-01-02", checked); err != nil {
				fail("%s.checked: not a date", where)
			}
			source := text(step["source"], where+".source")
			if !strings.HasPrefix(source, "https://") || strings.ContainsAny(source, " \t\r\n") {
				fail("%s.source: not an https URL", where)
			}
			steps = append(steps, GuideStep{
				Labels:      parsed,
				Checked:     checked,
				Source:      source,
				Alternative: matching(step["alternative"], where+".alternative", idPattern),
			})
		}
		out[id] = steps
	}
	return out
}

func readRules(v any) *Rules {
	root := object(v, "rules", []string{"schema", "facts", "clouds", "outcomes"}, nil)
	r := &Rules{
		Schema:   schema(root["schema"], "rules"),
		Clouds:   map[string]*Cloud{},
		Outcomes: map[string]Outcome{},
		facts:    map[string]Fact{},
	}
	for i, raw := range array(root["facts"], "facts") {
		where := fmt.Sprintf("facts[%d]", i)
		m := object(raw, where, []string{"id", "values"}, []string{"evidence"})
		f := Fact{
			ID:       matching(m["id"], where+".id", idPattern),
			Values:   localList(m["values"], where+".values"),
			Evidence: evidence(m, where),
		}
		if _, dup := r.facts[f.ID]; dup {
			fail("%s: duplicate fact %q", where, f.ID)
		}
		r.facts[f.ID] = f
		r.Facts = append(r.Facts, f)
	}
	outcomes, ok := root["outcomes"].(map[string]any)
	if !ok || len(outcomes) == 0 {
		fail("outcomes: not a non-empty object")
	}
	for id, raw := range outcomes {
		if !idPattern.MatchString(id) {
			fail("outcomes: malformed ID %q", id)
		}
		r.Outcomes[id] = readOutcome(raw, id)
	}
	clouds, ok := root["clouds"].(map[string]any)
	if !ok || len(clouds) == 0 {
		fail("clouds: not a non-empty object")
	}
	for id, raw := range clouds {
		if !localPattern.MatchString(id) {
			fail("clouds: malformed ID %q", id)
		}
		r.Clouds[id] = readCloud(raw, id)
	}
	return r
}

func evidence(m map[string]any, where string) string {
	v, ok := m["evidence"]
	if !ok {
		return ""
	}
	e := text(v, where+".evidence")
	if e != "D" && e != "I" && e != "U" {
		fail("%s.evidence: %q is not D, I or U", where, e)
	}
	return e
}

func localList(v any, where string) []string {
	seen := map[string]bool{}
	var out []string
	for i, item := range array(v, where) {
		s := matching(item, fmt.Sprintf("%s[%d]", where, i), localPattern)
		if seen[s] {
			fail("%s: duplicate %q", where, s)
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func readOutcome(v any, id string) Outcome {
	m := object(v, id, nil, []string{"not_supported", "conflict", "recipe"})
	if len(m) != 1 {
		fail("%s: an outcome is exactly one of not_supported, conflict or recipe", id)
	}
	switch {
	case m["not_supported"] != nil:
		return Outcome{NotSupported: readReason(m["not_supported"], id+".not_supported")}
	case m["conflict"] != nil:
		c := object(m["conflict"], id+".conflict", []string{"fact", "question"}, nil)
		return Outcome{Conflict: &Conflict{
			Fact:     matching(c["fact"], id+".conflict.fact", idPattern),
			Question: matching(c["question"], id+".conflict.question", idPattern),
		}}
	case m["recipe"] != nil:
		c := object(m["recipe"], id+".recipe", []string{"id", "guides"}, nil)
		recipe := &Recipe{ID: matching(c["id"], id+".recipe.id", idPattern)}
		for i, g := range array(c["guides"], id+".recipe.guides") {
			recipe.Guides = append(recipe.Guides, matching(g, fmt.Sprintf("%s.recipe.guides[%d]", id, i), idPattern))
		}
		return Outcome{Recipe: recipe}
	}
	fail("%s: an outcome is exactly one of not_supported, conflict or recipe", id)
	return Outcome{}
}

func readReason(v any, where string) *Reason {
	m := object(v, where, []string{"reason", "alternative"}, nil)
	return &Reason{
		Reason:      matching(m["reason"], where+".reason", idPattern),
		Alternative: matching(m["alternative"], where+".alternative", idPattern),
	}
}

func readCloud(v any, id string) *Cloud {
	m := object(v, id, []string{"start", "questions"}, nil)
	c := &Cloud{Start: matching(m["start"], id+".start", idPattern), index: map[string]int{}}
	for i, raw := range array(m["questions"], id+".questions") {
		q := readQuestion(raw, fmt.Sprintf("%s.questions[%d]", id, i))
		if _, dup := c.index[q.ID]; dup {
			fail("%s: duplicate question %q", id, q.ID)
		}
		c.index[q.ID] = len(c.Questions)
		c.Questions = append(c.Questions, q)
	}
	return c
}

func readQuestion(v any, where string) Question {
	pre, ok := v.(map[string]any)
	if !ok {
		fail("%s: not an object", where)
	}
	var m map[string]any
	switch pre["mode"] {
	case "ask":
		m = object(v, where, []string{"id", "mode", "copy", "options"}, nil)
	case "confirm":
		m = object(v, where, []string{"id", "mode", "fact", "copy", "conflict", "options"}, nil)
	default:
		fail("%s: mode must be ask or confirm", where)
	}
	q := Question{
		ID:   matching(m["id"], where+".id", idPattern),
		Mode: m["mode"].(string),
		Copy: matching(m["copy"], where+".copy", idPattern),
	}
	if q.Mode == "confirm" {
		q.Fact = matching(m["fact"], where+".fact", idPattern)
		q.Conflict = matching(m["conflict"], where+".conflict", idPattern)
	}
	seen := map[string]bool{}
	for i, raw := range array(m["options"], where+".options") {
		o := readOption(raw, fmt.Sprintf("%s.options[%d]", where, i))
		if seen[o.ID] {
			fail("%s: duplicate option %q", where, o.ID)
		}
		seen[o.ID] = true
		q.Options = append(q.Options, o)
	}
	return q
}

func readOption(v any, where string) Option {
	m := object(v, where, []string{"id", "copy"}, []string{"next", "when", "disabled", "evidence", "fallback"})
	o := Option{
		ID:       matching(m["id"], where+".id", localPattern),
		Copy:     matching(m["copy"], where+".copy", idPattern),
		Evidence: evidence(m, where),
		Fallback: optionalString(m, "fallback", where, idPattern),
	}
	_, hasNext := m["next"]
	_, hasWhen := m["when"]
	_, hasDisabled := m["disabled"]
	switch {
	case hasWhen && (!hasDisabled || !hasNext):
		fail("%s: an option with when needs disabled and next", where)
	case !hasWhen && hasDisabled && hasNext:
		fail("%s: an always disabled option cannot lead anywhere", where)
	case !hasWhen && !hasDisabled && !hasNext:
		fail("%s: an option needs next", where)
	}
	if hasNext {
		n := object(m["next"], where+".next", nil, []string{"question", "outcome"})
		if len(n) != 1 {
			fail("%s.next: must be exactly one of question or outcome", where)
		}
		o.Next = &Next{
			Question: optionalString(n, "question", where+".next", idPattern),
			Outcome:  optionalString(n, "outcome", where+".next", idPattern),
		}
	}
	if hasWhen {
		c := readCondition(m["when"], where+".when")
		o.When = &c
	}
	if hasDisabled {
		o.Disabled = readReason(m["disabled"], where+".disabled")
	}
	if (o.Evidence == "U") != (o.Fallback != "") {
		fail("%s: a U option needs a fallback, and only a U option has one", where)
	}
	return o
}

func readCondition(v any, where string) Condition {
	m, ok := v.(map[string]any)
	if !ok {
		fail("%s: not an object", where)
	}
	switch {
	case m["answer"] != nil:
		m = object(v, where, []string{"answer", "in"}, nil)
		return Condition{Answer: matching(m["answer"], where+".answer", idPattern), In: localList(m["in"], where+".in")}
	case m["fact"] != nil:
		m = object(v, where, []string{"fact", "in"}, nil)
		return Condition{Fact: matching(m["fact"], where+".fact", idPattern), In: localList(m["in"], where+".in")}
	case m["all"] != nil, m["any"] != nil:
		key := "all"
		if m["any"] != nil {
			key = "any"
		}
		m = object(v, where, []string{key}, nil)
		var list []Condition
		for i, item := range array(m[key], where+"."+key) {
			list = append(list, readCondition(item, fmt.Sprintf("%s.%s[%d]", where, key, i)))
		}
		if key == "all" {
			return Condition{All: list}
		}
		return Condition{Any: list}
	case m["not"] != nil:
		m = object(v, where, []string{"not"}, nil)
		inner := readCondition(m["not"], where+".not")
		return Condition{Not: &inner}
	}
	fail("%s: not a condition", where)
	return Condition{}
}

func uniqueKeys(data []byte) {
	dec := json.NewDecoder(bytes.NewReader(data))
	type frame struct {
		object bool
		key    bool
		seen   map[string]bool
	}
	stack := []*frame{}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			fail("invalid JSON: %v", err)
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if key, isKey := tok.(string); isKey && top != nil && top.object && top.key {
			if top.seen[key] {
				fail("duplicate key %q", key)
			}
			top.seen[key] = true
			top.key = false
			continue
		}
		switch tok {
		case json.Delim('{'):
			stack = append(stack, &frame{object: true, key: true, seen: map[string]bool{}})
			continue
		case json.Delim('['):
			stack = append(stack, &frame{})
			continue
		case json.Delim('}'), json.Delim(']'):
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 && stack[len(stack)-1].object {
			stack[len(stack)-1].key = true
		}
	}
}
