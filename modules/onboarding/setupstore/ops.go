package setupstore

import (
	"bytes"
	"encoding/json"
	"io"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/onboarding/cloudsetup"
)

type View struct {
	Result       cloudsetup.Result
	CloudRemoved bool
	RulesChanged bool
	StaleFacts   []string
	Invalidated  []string
}

func (st *Store) usableFacts(facts map[string]string) (map[string]string, []string) {
	kept := map[string]string{}
	stale := []string{}
	for id, value := range facts {
		fact, ok := st.rules.Fact(id)
		if ok && contains(fact.Values, value) {
			kept[id] = value
			continue
		}
		stale = append(stale, id)
	}
	sort.Strings(stale)
	return kept, stale
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

func onPath(answers map[string]string, res cloudsetup.Result) map[string]string {
	kept := copyMap(answers)
	for _, q := range res.Invalidated {
		delete(kept, q)
	}
	return kept
}

func (st *Store) Evaluate(s Setup) View {
	if _, ok := st.rules.Clouds[s.Cloud]; !ok {
		return View{CloudRemoved: true, RulesChanged: s.RulesDigest != st.digest, StaleFacts: []string{}, Invalidated: []string{}}
	}
	facts, stale := st.usableFacts(s.Facts)
	res := cloudsetup.Evaluate(st.rules, s.Cloud, s.Answers, facts)
	invalidated := append([]string{}, res.Invalidated...)
	return View{Result: res, RulesChanged: s.RulesDigest != st.digest, StaleFacts: stale, Invalidated: invalidated}
}

func (st *Store) Recipe(outcome string) bool {
	found, ok := st.rules.Outcomes[outcome]
	return ok && found.Recipe != nil
}

func (st *Store) Start(workspace, actor, cloud, label string, at time.Time) (Op, error) {
	if _, ok := st.rules.Clouds[cloud]; !ok {
		return Op{}, invalid("cloud")
	}
	if !validLabel(label) {
		return Op{}, invalid("label")
	}
	next, count := uint64(1), 0
	if sp := st.spaces[workspace]; sp != nil {
		next, count = sp.next+1, len(sp.order)
	}
	if count >= MaxSetups {
		return Op{}, ErrLimit
	}
	return Op{Kind: KindStart, At: at, Workspace: workspace, Setup: idPrefix + strconv.FormatUint(next, 10), Seq: 1, Actor: actor, Cloud: cloud, Label: label,
		RulesSchema: st.schema, RulesDigest: st.digest}, nil
}

func (st *Store) current(workspace, id string, expected uint64) (*Setup, error) {
	s, ok := st.find(workspace, id)
	switch {
	case !ok:
		return nil, ErrNotFound
	case s.State != StateOpen:
		return nil, ErrStage
	case expected != s.Seq:
		return nil, ErrStale
	}
	if _, ok := st.rules.Clouds[s.Cloud]; !ok {
		return nil, ErrStage
	}
	return s, nil
}

func (st *Store) saved(s *Setup, kind, actor string, answers, facts, values map[string]string, at time.Time) (Op, cloudsetup.Result, error) {
	res := cloudsetup.Evaluate(st.rules, s.Cloud, answers, facts)
	if res.Error == cloudsetup.ErrInvalidInput || len(answers) > MaxAnswers || len(facts) > MaxFacts {
		return Op{}, cloudsetup.Result{}, invalid("option")
	}
	return Op{Kind: kind, At: at, Workspace: s.Workspace, Setup: s.ID, Seq: s.Seq + 1, Actor: actor, Answers: answers, Facts: facts, Values: values,
		RulesSchema: st.schema, RulesDigest: st.digest}, res, nil
}

func (st *Store) Answer(workspace, id, actor string, expected uint64, question, option string, values map[string]string, at time.Time) (Op, cloudsetup.Result, error) {
	s, err := st.current(workspace, id, expected)
	if err != nil {
		return Op{}, cloudsetup.Result{}, err
	}
	if (question == "") != (option == "") {
		if question == "" {
			return Op{}, cloudsetup.Result{}, invalid("question")
		}
		return Op{}, cloudsetup.Result{}, invalid("option")
	}
	merged := copyMap(s.Values)
	for name, value := range values {
		if value == "" {
			delete(merged, name)
			continue
		}
		merged[name] = value
	}
	if !validValues(merged) {
		return Op{}, cloudsetup.Result{}, invalid("values")
	}
	facts, _ := st.usableFacts(s.Facts)
	before := cloudsetup.Evaluate(st.rules, s.Cloud, s.Answers, facts)
	answers := onPath(s.Answers, before)
	if question != "" {
		reachable := before.Current != nil && before.Current.Question == question
		for _, step := range before.Path {
			reachable = reachable || step.Question == question
		}
		if !reachable {
			return Op{}, cloudsetup.Result{}, invalid("question")
		}
		answers[question] = option
		after := cloudsetup.Evaluate(st.rules, s.Cloud, answers, facts)
		if after.Error == cloudsetup.ErrInvalidInput || contains(after.Invalidated, question) {
			return Op{}, cloudsetup.Result{}, invalid("option")
		}
		answers = onPath(answers, after)
	}
	return st.saved(s, KindAnswer, actor, answers, facts, merged, at)
}

func (st *Store) Exit(workspace, id, actor string, expected uint64, exit string, at time.Time) (Op, cloudsetup.Result, error) {
	s, err := st.current(workspace, id, expected)
	if err != nil {
		return Op{}, cloudsetup.Result{}, err
	}
	if exit != ExitUseDetected && exit != ExitGoBack {
		return Op{}, cloudsetup.Result{}, invalid("exit")
	}
	facts, _ := st.usableFacts(s.Facts)
	before := cloudsetup.Evaluate(st.rules, s.Cloud, s.Answers, facts)
	if before.Next == nil || before.Next.Outcome == "" || st.rules.Outcomes[before.Next.Outcome].Conflict == nil {
		return Op{}, cloudsetup.Result{}, ErrStage
	}
	answers := onPath(s.Answers, before)
	if exit == ExitUseDetected {
		answers = cloudsetup.UseDetected(st.rules, before.Next.Outcome, answers, facts)
	} else {
		answers = cloudsetup.GoBack(st.rules, before.Next.Outcome, answers)
	}
	after := cloudsetup.Evaluate(st.rules, s.Cloud, answers, facts)
	return st.saved(s, KindExit, actor, onPath(answers, after), facts, copyMap(s.Values), at)
}

func (st *Store) Retire(workspace, id, actor string, expected uint64, at time.Time) (Op, error) {
	s, ok := st.find(workspace, id)
	switch {
	case !ok:
		return Op{}, ErrNotFound
	case s.State != StateOpen:
		return Op{}, ErrStage
	case expected != s.Seq:
		return Op{}, ErrStale
	}
	return Op{Kind: KindRetire, At: at, Workspace: workspace, Setup: id, Seq: s.Seq + 1, Actor: actor}, nil
}

func ParseValues(text string) (map[string]string, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, invalid("values")
	}
	out := map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		name, isName := key.(string)
		if err != nil || !isName {
			return nil, invalid("values")
		}
		if _, repeated := out[name]; repeated {
			return nil, invalid("values")
		}
		raw, err := dec.Token()
		value, isText := raw.(string)
		if err != nil || !isText {
			return nil, invalid("values")
		}
		if _, known := valueFormats[name]; !known || len(out) == MaxValues {
			return nil, invalid("values")
		}
		if value != "" && !valueFormats[name].MatchString(value) {
			return nil, invalid("values")
		}
		out[name] = value
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return nil, invalid("values")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, invalid("values")
	}
	return out, nil
}
