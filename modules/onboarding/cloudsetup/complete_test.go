package cloudsetup

import (
	"testing"
)

type reach struct {
	questions  map[string]bool
	outcomes   map[string]bool
	enabled    map[string]bool
	disabled   map[string]bool
	mechanisms map[string]bool
}

func walkAll(t *testing.T, r *Rules, cloud string) reach {
	t.Helper()
	c := r.Clouds[cloud]
	got := reach{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
	for _, facts := range factAssignments(r) {
		visited := map[string]bool{}
		var walk func(answers map[string]string)
		walk = func(answers map[string]string) {
			key := string(canonical(answers))
			if visited[key] {
				return
			}
			visited[key] = true
			res := Evaluate(r, cloud, answers, facts)
			if res.Error != "" {
				t.Fatalf("%v %v: error %s", answers, facts, res.Error)
			}
			if len(res.Invalidated) > 0 {
				t.Fatalf("%v %v: a valid choice was invalidated: %v", answers, facts, res.Invalidated)
			}
			if len(res.Path) > len(c.Questions) {
				t.Fatalf("%v: the walk is deeper than the question count", answers)
			}
			onPath := map[string]string{}
			prefix := map[string]string{}
			note := func(q Question) []OptionState {
				got.questions[q.ID] = true
				states := optionStates(q, onPath, facts)
				enabled := 0
				for _, s := range states {
					if s.Enabled {
						enabled++
						got.enabled[q.ID+"/"+s.ID] = true
					} else {
						got.disabled[q.ID+"/"+s.ID] = true
						got.mechanisms["disabled:"+q.ID+"/"+s.ID] = true
					}
				}
				if enabled == 0 {
					t.Fatalf("%v %v: %s has no enabled option", answers, facts, q.ID)
				}
				return states
			}
			for _, s := range res.Path {
				q, _ := c.Question(s.Question)
				states := note(q)
				if s.Implicit {
					for _, o := range states {
						if o.Enabled {
							walk(with(prefix, q.ID, o.ID))
						}
					}
				} else {
					prefix[q.ID] = s.Answer
				}
				onPath[q.ID] = s.Answer
			}
			switch {
			case res.Current != nil:
				q, _ := c.Question(res.Current.Question)
				for _, o := range note(q) {
					if o.Enabled {
						walk(with(answers, q.ID, o.ID))
					}
				}
			case res.Next != nil && res.Next.Outcome != "":
				id := res.Next.Outcome
				got.outcomes[id] = true
				o := r.Outcomes[id]
				switch {
				case o.NotSupported != nil:
					got.mechanisms["not_supported:"+id] = true
				case o.Conflict != nil:
					got.mechanisms["conflict:"+id] = true
				case o.Recipe != nil:
					got.mechanisms["recipe:"+id] = true
				}
			default:
				t.Fatalf("%v %v: the walk ends without an outcome", answers, facts)
			}
		}
		walk(map[string]string{})
	}
	return got
}

func TestEveryReachableStateEndsInAnOutcome(t *testing.T) {
	r := mustLoad(t)
	outcomes := map[string]bool{}
	mechanisms := map[string]bool{}
	for _, cloud := range sortedKeys(r.Clouds) {
		got := walkAll(t, r, cloud)
		for id := range got.outcomes {
			outcomes[id] = true
		}
		for m := range got.mechanisms {
			mechanisms[m] = true
		}
		for _, q := range r.Clouds[cloud].Questions {
			if !got.questions[q.ID] {
				t.Errorf("%s is unreachable", q.ID)
			}
			for _, o := range q.Options {
				key := q.ID + "/" + o.ID
				switch {
				case o.When != nil && !got.enabled[key]:
					t.Errorf("%s is disabled in every reachable state", key)
				case o.When == nil && o.Disabled != nil && got.enabled[key]:
					t.Errorf("%s is always disabled but was enabled", key)
				case o.When == nil && o.Disabled == nil && !got.enabled[key]:
					t.Errorf("%s is never offered", key)
				}
			}
		}
	}
	for id := range r.Outcomes {
		if !outcomes[id] {
			t.Errorf("outcome %s is unreachable", id)
		}
	}
	for _, want := range []string{
		"not_supported:aws.bill_source",
		"conflict:aws.kind_conflict",
		"disabled:aws.scope/organization",
		"disabled:aws.scope/billing_group",
		"disabled:aws.basis/pro_forma",
		"not_supported:aws.group_pro_forma",
		"recipe:aws.billed",
		"recipe:aws.billed_kms",
	} {
		if !mechanisms[want] {
			t.Errorf("the section 6 case %s is not reached through its mechanism", want)
		}
	}
}

func TestAMemberAccountSeesOrganizationScopeDisabledWithItsReason(t *testing.T) {
	r := mustLoad(t)
	res := Evaluate(r, "aws", map[string]string{"aws.payer": "resell", "aws.resale": "conductor", "aws.kind": "member"}, nil)
	if res.Current == nil || res.Current.Question != "aws.scope" {
		t.Fatalf("current %+v", res.Current)
	}
	org := res.Current.Options[0]
	if org.ID != "organization" || org.Enabled || org.Disabled == nil || org.Disabled.Reason != "aws.reason.scope_organization" {
		t.Fatalf("organization %+v", org)
	}
}

func TestConditionsReferOnlyToEarlierQuestions(t *testing.T) {
	r := mustLoad(t)
	for _, cloud := range sortedKeys(r.Clouds) {
		c := r.Clouds[cloud]
		for _, q := range c.Questions {
			for _, o := range q.Options {
				if o.When == nil {
					continue
				}
				for _, ref := range answerRefs(*o.When) {
					if ref == q.ID || !leadsTo(c, ref, q.ID) {
						t.Errorf("%s/%s refers to %s, which does not precede it", q.ID, o.ID, ref)
					}
				}
			}
		}
	}
}

func TestEveryUncertainOptionHasAResolvingFallback(t *testing.T) {
	r := mustLoad(t)
	for _, cloud := range sortedKeys(r.Clouds) {
		for _, q := range r.Clouds[cloud].Questions {
			for _, o := range q.Options {
				if o.Evidence != "U" {
					continue
				}
				if _, ok := r.Guides[o.Fallback]; !ok {
					t.Errorf("%s/%s has no resolving fallback", q.ID, o.ID)
				}
			}
		}
	}
}

func answerRefs(c Condition) []string {
	var out []string
	if c.Answer != "" {
		out = append(out, c.Answer)
	}
	if c.Not != nil {
		out = append(out, answerRefs(*c.Not)...)
	}
	for _, inner := range append(append([]Condition(nil), c.All...), c.Any...) {
		out = append(out, answerRefs(inner)...)
	}
	return out
}

func leadsTo(c *Cloud, from, to string) bool {
	q, _ := c.Question(from)
	for _, o := range q.Options {
		if o.Next == nil || o.Next.Question == "" {
			continue
		}
		if o.Next.Question == to || leadsTo(c, o.Next.Question, to) {
			return true
		}
	}
	return false
}
