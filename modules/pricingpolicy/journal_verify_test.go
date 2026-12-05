package pricingpolicy

import (
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func put(t *testing.T, r *Registry, record Record) {
	t.Helper()
	sum, err := digest(record.Proposal)
	if err != nil {
		t.Fatal(err)
	}
	old := record.Digest
	record.Digest = sum
	r.records[[2]string{record.Proposal.Spec.Scope.Workspace, record.Proposal.ID}] = record
	for key, other := range r.records {
		for _, ref := range []*Ref{other.SupersededBy, other.Proposal.Supersedes, other.Proposal.Template} {
			if ref != nil && ref.ID == record.Proposal.ID && ref.Digest == old {
				ref.Digest = sum
				if ref.Number != 0 {
					ref.Number = record.Proposal.Number
				}
			}
		}
		if other.Proposal.Supersedes != nil && other.Proposal.Supersedes.ID == record.Proposal.ID || other.Proposal.Template != nil && other.Proposal.Template.ID == record.Proposal.ID {
			fixed, _ := digest(other.Proposal)
			if fixed != other.Digest {
				was := other.Digest
				other.Digest = fixed
				r.records[key] = other
				for inner, linked := range r.records {
					if linked.SupersededBy != nil && linked.SupersededBy.Digest == was {
						linked.SupersededBy.Digest = fixed
						r.records[inner] = linked
					}
				}
			}
		}
	}
}

var expected = map[string]string{
	"a record under another key":                 "the key does not match",
	"another digest":                             "the digest does not match",
	"another schema":                             "the key does not match",
	"no proposal time":                           "the decisions are out of order",
	"the proposer approved":                      "the decisions are out of order",
	"an approval before the proposal":            "the decisions are out of order",
	"a revocation before the approval":           "the decisions are out of order",
	"a revocation without an approval":           "the decisions are out of order",
	"a pending record with an approval":          "a pending record carries decisions",
	"an approved record without approval":        "an approved record without its approval",
	"an approved record with a revocation":       "an approved record without its approval",
	"an approved record with a shortened window": "an approved record without its approval",
	"a superseded record without its successor":  "a superseded record without its successor",
	"a superseded record with a revocation":      "a superseded record without its successor",
	"a window without a successor":               "a shortened window without its successor",
	"an unknown state":                           "is not known",
	"a version one record with a family":         "a version one record carries",
	"a version one record with a window":         "a version one record carries",
	"an unknown kind":                            "the version members are malformed",
	"a second version without a predecessor":     "the version members are malformed",
	"a family number twice":                      "share family b-b1 number 1",
	"two approved versions with one number":      "share family family number 2",
	"a successor that was never approved":        "names a successor that does not succeed it",
	"a successor of another digest":              "the successor reference does not match",
	"a window that ends elsewhere":               "the shortened window does not end at the successor",
	"a successor of another number":              "the successor reference does not match",
	"a window ending at its own end":             "the shortened window does not end at the successor",
	"a predecessor named under another family":   "the superseded record is of another family",
	"a template of another number":               "the template reference does not match",
	"a revoked record without its revocation":    "a revoked record without its decisions",
	"a predecessor of another digest":            "the superseded reference does not match",
	"a predecessor of another family":            "the superseded record is of another family",
	"a template of another digest":               "the template reference does not match",
	"a template that is a policy":                "the template is not a template",
	"one policy version with two contents":       "two contents",
	"two policies in force for one period":       "are in force for one period",
	"two bindings for one contract":              "are in force for one period",
	"one account in two bindings":                "are in force for one period",
	"a link twice":                               "repeats a run and period",
	"a run linked for an overlapping period":     "reuses a run",
	"a link to another binding digest":           "names another binding version",
	"a link to another binding number":           "names another binding version",
	"a link to a policy":                         "names no approved binding",
	"a link to a pending binding":                "names no approved binding",
	"a link of another scope":                    "is of another scope",
	"a link before its binding":                  "lies outside its binding",
	"a link after its binding":                   "lies outside its binding",
	"a link of another account":                  "an account outside its binding",
	"more records than the limit":                "5 records and 1 links exceed the limit 4",
	"more links than the limit":                  "5 records and 41 links exceed the limit 40",
}

func TestVerifyFindsBrokenState(t *testing.T) {
	cases := map[string]func(*testing.T, *Registry){
		"a record under another key": func(_ *testing.T, r *Registry) {
			r.records[[2]string{"ws", "moved"}] = r.records[[2]string{"ws", "legacy"}]
		},
		"another digest": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.Digest = strings.Repeat("b", 64)
			r.records[[2]string{"ws", "legacy"}] = record
		},
		"another schema": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.Proposal.Schema = "other"
			put(t, r, record)
		},
		"no proposal time": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.ProposedAt = time.Time{}
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"the proposer approved": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			approval := *record.Approval
			approval.Actor = record.Proposal.Proposer
			record.Approval = &approval
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"an approval before the proposal": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			approval := *record.Approval
			approval.At = record.ProposedAt.Add(-time.Second)
			record.Approval = &approval
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"a revocation before the approval": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			revocation := *record.Revocation
			revocation.At = record.Approval.At.Add(-time.Second)
			record.Revocation = &revocation
			r.records[[2]string{"ws", "legacy"}] = record
		},
		"a revocation without an approval": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.Approval = nil
			r.records[[2]string{"ws", "legacy"}] = record
		},
		"a pending record with an approval": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.State = Pending
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"an approved record without approval": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.Approval = nil
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"an approved record with a revocation": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.Revocation = record.Approval
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"an approved record with a shortened window": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v1"}]
			record.State = Approved
			r.records[[2]string{"ws", "v1"}] = record
		},
		"a superseded record without its successor": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.State = Superseded
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"a superseded record with a revocation": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v1"}]
			record.Revocation = record.Approval
			r.records[[2]string{"ws", "v1"}] = record
		},
		"a window without a successor": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v1"}]
			record.SupersededBy = nil
			r.records[[2]string{"ws", "v1"}] = record
		},
		"an unknown state": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.State = "archived"
			r.records[[2]string{"ws", "tmpl"}] = record
		},
		"a version one record with a family": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.Proposal.Family = "family"
			put(t, r, record)
		},
		"a version one record with a window": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.Until, record.SupersededBy = day("2027-01-01"), &Ref{ID: "v2", Digest: strings.Repeat("b", 64)}
			r.records[[2]string{"ws", "legacy"}] = record
		},
		"an unknown kind": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.Proposal.Kind = "rule"
			put(t, r, record)
		},
		"a second version without a predecessor": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.Proposal.Number = 2
			put(t, r, record)
		},
		"a family number twice": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "b1"}]
			record.Proposal.ID = "b1-copy"
			record.State, record.Approval = Pending, nil
			put(t, r, record)
		},
		"two approved versions with one number": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.ID, record.State, record.Revocation = "v2-copy", Approved, nil
			put(t, r, record)
		},
		"a successor that was never approved": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.State, record.Approval, record.Revocation = Pending, nil, nil
			r.records[[2]string{"ws", "v2"}] = record
		},
		"a successor of another digest": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v1"}]
			ref := *record.SupersededBy
			ref.Digest = strings.Repeat("b", 64)
			record.SupersededBy = &ref
			r.records[[2]string{"ws", "v1"}] = record
		},
		"a successor of another number": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v1"}]
			ref := *record.SupersededBy
			ref.Number = 3
			record.SupersededBy = &ref
			r.records[[2]string{"ws", "v1"}] = record
		},
		"a window ending at its own end": func(t *testing.T, r *Registry) {
			next := r.records[[2]string{"ws", "v2"}]
			next.Proposal.Spec.From = r.records[[2]string{"ws", "v1"}].Proposal.Spec.To
			put(t, r, next)
			record := r.records[[2]string{"ws", "v1"}]
			record.Until = next.Proposal.Spec.From
			r.records[[2]string{"ws", "v1"}] = record
		},
		"a predecessor named under another family": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.Family = "other"
			put(t, r, record)
		},
		"a template of another number": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.Template = &Ref{ID: "tmpl", Number: 2, Digest: record.Proposal.Template.Digest}
			put(t, r, record)
		},
		"a revoked record without its revocation": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.Revocation = nil
			r.records[[2]string{"ws", "legacy"}] = record
		},
		"a window that ends elsewhere": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v1"}]
			record.Until = day("2027-02-01")
			r.records[[2]string{"ws", "v1"}] = record
		},
		"a predecessor of another digest": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.Supersedes = &Ref{ID: "v1", Digest: strings.Repeat("b", 64)}
			put(t, r, record)
		},
		"a predecessor of another family": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.Supersedes = &Ref{ID: "tmpl", Digest: r.records[[2]string{"ws", "tmpl"}].Digest}
			put(t, r, record)
		},
		"a template of another digest": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.Template = &Ref{ID: "tmpl", Number: 1, Digest: strings.Repeat("b", 64)}
			put(t, r, record)
		},
		"a template that is a policy": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "v2"}]
			record.Proposal.Template = &Ref{ID: "legacy", Number: 1, Digest: r.records[[2]string{"ws", "legacy"}].Digest}
			put(t, r, record)
		},
		"one policy version with two contents": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "tmpl"}]
			record.Proposal.Spec.Policy.Version = r.records[[2]string{"ws", "v1"}].Proposal.Spec.Policy.Version
			record.Proposal.Spec.Policy.ID = r.records[[2]string{"ws", "v1"}].Proposal.Spec.Policy.ID
			put(t, r, record)
		},
		"two policies in force for one period": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "legacy"}]
			record.State, record.Revocation = Approved, nil
			record.Proposal.Spec.Scope.Contract = "contract"
			put(t, r, record)
		},
		"two bindings for one contract": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "b1"}]
			record.Proposal.ID, record.Proposal.Family = "b2", "b-b2"
			record.Proposal.Binding = &BindingMapping{Provider: "aws", SourceVersion: "v1", MappingRevision: "m1", Accounts: []string{"acct-9"}, Classes: map[string]rating.Class{"u": rating.CSPUsage}}
			put(t, r, record)
		},
		"one account in two bindings": func(t *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "b1"}]
			record.Proposal.ID, record.Proposal.Family = "b2", "b-b2"
			record.Proposal.Spec.Scope.Contract = "contract-2"
			put(t, r, record)
		},
		"a link twice": func(_ *testing.T, r *Registry) { r.links = append(r.links, r.links[0]) },
		"a run linked for an overlapping period": func(_ *testing.T, r *Registry) {
			link := r.links[0]
			link.To = day("2027-03-01")
			r.links = append(r.links, link)
		},
		"a link to another binding digest": func(_ *testing.T, r *Registry) { r.links[0].Binding.Digest = strings.Repeat("b", 64) },
		"a link to another binding number": func(_ *testing.T, r *Registry) { r.links[0].Binding.Number = 2 },
		"a link to a policy": func(_ *testing.T, r *Registry) {
			r.links[0].Binding = Ref{ID: "tmpl", Number: 1, Digest: r.records[[2]string{"ws", "tmpl"}].Digest}
		},
		"a link of another scope":   func(_ *testing.T, r *Registry) { r.links[0].Scope.Contract = "contract-2" },
		"a link before its binding": func(_ *testing.T, r *Registry) { r.links[0].From = day("2026-11-01") },
		"a link after its binding":  func(_ *testing.T, r *Registry) { r.links[0].To = day("2028-01-01") },
		"a link of another account": func(_ *testing.T, r *Registry) { r.links[0].Account = "acct-9" },
		"a link to a pending binding": func(_ *testing.T, r *Registry) {
			record := r.records[[2]string{"ws", "b1"}]
			record.State, record.Approval = Pending, nil
			r.records[[2]string{"ws", "b1"}] = record
		},
		"more records than the limit": func(_ *testing.T, r *Registry) { r.limit = 4 },
		"more links than the limit": func(_ *testing.T, r *Registry) {
			for len(r.links) <= r.limit {
				link := r.links[0]
				link.Run += "x"
				r.links = append(r.links, link)
			}
		},
	}
	if len(expected) != len(cases) {
		t.Fatalf("%d expectations for %d cases", len(expected), len(cases))
	}
	for name, corrupt := range cases {
		f, _ := journaled(t)
		everyKind(t, f)
		if err := f.r.verify(); err != nil {
			t.Fatal("the live state fails verification", err)
		}
		corrupt(t, f.r)
		err := f.r.verify()
		if err == nil || !strings.Contains(err.Error(), expected[name]) {
			t.Errorf("%s: %v, want %q", name, err, expected[name])
		}
	}
}
