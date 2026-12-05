package pricingpolicy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type v2Authority struct{}

func (v2Authority) Check(scope Scope, actor, action string) error {
	if scope.Workspace != "ws" && scope.Workspace != "ws2" {
		return ErrRejected
	}
	if action == ProposeAction && actor == "maker" || action == ApproveAction && (actor == "checker" || actor == "maker") || action == RevokeAction && actor == "revoker" || action == UseAction && actor == "consumer" {
		return nil
	}
	return ErrRejected
}

type testCycles struct {
	quarterly bool
	err       error
	asked     []time.Time
}

func (c *testCycles) Starts(scope Scope, day time.Time) (bool, error) {
	c.asked = append(c.asked, day)
	if c.err != nil {
		return false, c.err
	}
	return day.Day() == 1 && (!c.quarterly && scope.Contract != "contract-q" || int(day.Month())%3 == 1), nil
}

func (c *testCycles) Period(scope Scope, from, to time.Time) (bool, error) {
	if c.err != nil {
		return false, c.err
	}
	starts, _ := c.Starts(scope, from)
	months := 1
	if scope.Contract == "contract-q" {
		months = 3
	}
	return starts && to.Equal(from.AddDate(0, months, 0)), nil
}

type v2 struct {
	r      *Registry
	cycles *testCycles
	now    time.Time
	spec   Spec
	guards Guards
}

func day(text string) time.Time {
	at, _ := time.Parse(time.DateOnly, text)
	return at.UTC()
}

func newV2(t *testing.T) *v2 {
	t.Helper()
	base := setup(t)
	f := &v2{cycles: &testCycles{}, now: day("2026-11-20").Add(9 * time.Hour), spec: base.spec,
		guards: Guards{Types: []rating.Type{rating.PassThrough, rating.Markup, rating.Flat}, Discounts: 1, Quanta: map[string]string{"USD": "0.01", "KRW": "1"}}}
	f.spec.From, f.spec.To = day("2026-12-01"), day("2027-12-01")
	var err error
	if f.r, err = New(40, v2Authority{}, base.targets, func() time.Time { return f.now }); err != nil {
		t.Fatal(err)
	}
	if err = f.r.UseCycles(f.cycles); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *v2) draft(family string, supersedes *Record) Draft {
	d := Draft{Kind: KindPolicy, Family: family, Spec: f.spec, Guards: f.guards}
	if supersedes != nil {
		d.Supersedes = &Ref{ID: supersedes.Proposal.ID, Digest: supersedes.Digest}
	}
	stamp(&d)
	return d
}

func stamp(d *Draft) {
	if d.Kind == KindBinding {
		return
	}
	d.Spec.Policy.Version = ""
	text, _ := json.Marshal([]any{d.Spec.Policy, d.Template})
	sum := sha256.Sum256(text)
	d.Spec.Policy.Version = hex.EncodeToString(sum[:8])
}

func (f *v2) propose(t *testing.T, id string, d Draft) Record {
	t.Helper()
	stamp(&d)
	record, err := f.r.ProposeDraft(id, "maker", "Synthetic version", d)
	if err != nil {
		t.Fatalf("propose %s: %v", id, err)
	}
	return record
}

func (f *v2) approve(t *testing.T, record Record) Record {
	t.Helper()
	out, err := f.r.Approve(record.Proposal.Spec.Scope.Workspace, record.Proposal.ID, record.Digest, "checker", "Independent review")
	if err != nil {
		t.Fatalf("approve %s: %v", record.Proposal.ID, err)
	}
	return out
}

func (f *v2) resolve(record Record, from, to string) error {
	_, err := f.r.Resolve(record.Proposal.Spec.Scope, record.Proposal.ID, record.Digest, "consumer", day(from), day(to))
	return err
}

func want(t *testing.T, err, target error, what string) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("%s: got %v, want %v", what, err, target)
	}
}

func TestAVersionOneRecordKeepsItsDigest(t *testing.T) {
	f := setup(t)
	if p := f.propose(t, "p"); p.Digest != "1fc8d200952d48664a48753afaeeeea6b49f97dd7ce8e9b6b3620ecb3be00446" {
		t.Fatal(p.Digest)
	}
	f2 := newV2(t)
	v1 := f2.propose(t, "v1", f2.draft("family", nil))
	if !strings.Contains(v1.Digest, "") || v1.Proposal.Kind != KindPolicy || v1.Proposal.Number != 1 || v1.Proposal.Family != "family" || v1.Proposal.Guards == nil {
		t.Fatalf("%+v", v1.Proposal)
	}
}

func TestVersionsSupersedeAtAPeriodStart(t *testing.T) {
	f := newV2(t)
	v1 := f.approve(t, f.propose(t, "v1", f.draft("family", nil)))
	f.spec.From = day("2027-03-01")
	f.spec.To = day("2028-03-01")
	v2 := f.propose(t, "v2", f.draft("family", &v1))
	if v2.Proposal.Number != 2 || v2.Proposal.Supersedes.ID != "v1" || v2.Proposal.Supersedes.Digest != v1.Digest {
		t.Fatalf("%+v", v2.Proposal)
	}
	want(t, f.resolve(v1, "2027-04-01", "2027-05-01"), nil, "before the approval the old version covers its window")
	_, err := f.r.Approve("ws", "v2", v2.Digest, "maker", "Self")
	want(t, err, ErrRejected, "the proposer approving")
	v2 = f.approve(t, v2)
	old, _ := f.r.Record("ws", "v1")
	if old.State != Superseded || !old.Until.Equal(day("2027-03-01")) || old.SupersededBy.ID != "v2" || old.SupersededBy.Number != 2 || old.Digest != v1.Digest || !old.Proposal.Spec.To.Equal(day("2027-12-01")) {
		t.Fatalf("%+v", old)
	}
	want(t, f.resolve(v1, "2027-02-01", "2027-03-01"), nil, "a superseded version inside its shortened window")
	want(t, f.resolve(v1, "2027-03-01", "2027-04-01"), ErrRejected, "a superseded version outside its window")
	want(t, f.resolve(v1, "2027-02-01", "2027-04-01"), ErrRejected, "an interval spanning the change, old")
	want(t, f.resolve(v2, "2027-02-01", "2027-04-01"), ErrRejected, "an interval spanning the change, new")
	want(t, f.resolve(v2, "2027-03-01", "2027-04-01"), nil, "the new version")
	_, err = f.r.Approve("ws", "v1", v1.Digest, "checker", "Independent review")
	want(t, err, ErrRejected, "approving a superseded version again")
	if _, err = f.r.Revoke("ws", "v2", v2.Digest, "revoker", "Stop"); err != nil {
		t.Fatal(err)
	}
	want(t, f.resolve(v2, "2027-03-01", "2027-04-01"), ErrRejected, "a revoked version")
	want(t, f.resolve(v1, "2027-03-01", "2027-04-01"), ErrRejected, "revocation does not reopen the superseded version")
	want(t, f.resolve(v1, "2027-02-01", "2027-03-01"), nil, "the superseded window stays")
	if _, err = f.r.Revoke("ws", "v1", v1.Digest, "revoker", "Stop"); err != nil {
		t.Fatal(err)
	}
	want(t, f.resolve(v1, "2027-02-01", "2027-03-01"), ErrRejected, "a revoked superseded version")
	want(t, f.resolve(v1, "2026-12-01", "2027-01-01"), ErrRejected, "a revoked version for every period")
}

func TestVersionRefusals(t *testing.T) {
	f := newV2(t)
	v1 := f.propose(t, "v1", f.draft("family", nil))
	f.spec.From = day("2027-03-01")
	_, err := f.r.ProposeDraft("v2", "maker", "Synthetic", f.draft("family", &v1))
	want(t, err, ErrRejected, "superseding a pending version")
	v1 = f.approve(t, v1)
	for name, c := range map[string]struct {
		edit func(*Draft)
		err  error
	}{
		"an unknown version":          {func(d *Draft) { d.Supersedes.ID = "v9" }, ErrNotFound},
		"another digest":              {func(d *Draft) { d.Supersedes.Digest = strings.Repeat("b", 64) }, ErrConflict},
		"another family":              {func(d *Draft) { d.Family = "other" }, ErrConflict},
		"another contract":            {func(d *Draft) { d.Spec.Scope.Contract = "contract-2" }, ErrConflict},
		"a template kind":             {func(d *Draft) { d.Kind, d.Spec.Scope = KindTemplate, Scope{Workspace: "ws"} }, ErrConflict},
		"from at the old start":       {func(d *Draft) { d.Spec.From = day("2026-12-01") }, ErrRejected},
		"from at the old end":         {func(d *Draft) { d.Spec.From, d.Spec.To = day("2027-12-01"), day("2028-12-01") }, ErrRejected},
		"from today":                  {func(d *Draft) { d.Spec.From = day("2026-11-20") }, ErrRejected},
		"from not a period start":     {func(d *Draft) { d.Spec.From = day("2027-03-02") }, ErrInvalid},
		"to not a period start":       {func(d *Draft) { d.Spec.To = day("2028-02-15") }, ErrInvalid},
		"a window not a period start": {func(d *Draft) { d.Spec.Policy.Rules[0].From = "2027-04-15" }, ErrInvalid},
		"an alias not a period start": {func(d *Draft) {
			d.Spec.Policy.Aliases = []rating.Alias{{Alias: "old-sku", Key: "sku", From: "2027-03-01", To: "2027-06-10"}}
		}, ErrInvalid},
		"a from with an hour": {func(d *Draft) { d.Spec.From = day("2027-03-01").Add(time.Hour) }, ErrInvalid},
		"an excluded type": {func(d *Draft) {
			d.Spec.Policy.Rules[0].Type, d.Spec.Policy.Rules[0].Rate = rating.Markup, "0.2"
			d.Guards.Types = []rating.Type{rating.PassThrough}
		}, ErrInvalid},
		"zero discounts allowed":   {func(d *Draft) { d.Guards.Discounts = 0 }, ErrInvalid},
		"a quantum off the table":  {func(d *Draft) { d.Spec.Policy.Quantum = "0.001" }, ErrInvalid},
		"a currency off the table": {func(d *Draft) { d.Guards.Quanta = map[string]string{"KRW": "1"} }, ErrInvalid},
		"no guards":                {func(d *Draft) { d.Guards = Guards{} }, ErrInvalid},
		"an unknown guard type":    {func(d *Draft) { d.Guards.Types = []rating.Type{"barter"} }, ErrInvalid},
		"a kind":                   {func(d *Draft) { d.Kind = "rule" }, ErrInvalid},
		"a malformed family":       {func(d *Draft) { d.Family = "a b" }, ErrInvalid},
		"a numbered supersession":  {func(d *Draft) { d.Supersedes.Number = 1 }, ErrInvalid},
		"a binding on a policy":    {func(d *Draft) { d.Binding = &BindingMapping{} }, ErrInvalid},
		"two discounts on one rule": {func(d *Draft) {
			d.Spec.Policy.Rules[0].Type, d.Spec.Policy.Rules[0].Rate = rating.Markup, "0.2"
			d.Spec.Policy.Rules[0].Discounts = []rating.Discount{{Percent: "0.1"}, {Fixed: "1"}}
		}, ErrInvalid},
		"a binding superseding a policy": {func(d *Draft) {
			d.Kind, d.Guards, d.Spec.Policy, d.Spec.Profile, d.Spec.Limits = KindBinding, Guards{}, rating.Policy{}, decimal.ProfileSpec{}, rating.Limits{}
			d.Binding = &BindingMapping{Provider: "p", SourceVersion: "v1", MappingRevision: "m1", Accounts: []string{"x"}, Classes: map[string]rating.Class{"u": rating.CSPUsage}}
		}, ErrConflict},
	} {
		f.spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.PassThrough}}
		f.spec.Policy.Aliases = nil
		d := f.draft("family", &v1)
		d.Spec.Policy.Rules = append([]rating.Rule(nil), d.Spec.Policy.Rules...)
		d.Supersedes = &Ref{ID: "v1", Digest: v1.Digest}
		c.edit(&d)
		_, err := f.r.ProposeDraft("v2", "maker", "Synthetic", d)
		want(t, err, c.err, name)
	}
	_, err = f.r.ProposeDraft("v1b", "maker", "Synthetic", f.draft("family", nil))
	want(t, err, ErrConflict, "a second first version of a family")
	f.cycles.err = errors.New("port down")
	_, err = f.r.ProposeDraft("v2", "maker", "Synthetic", f.draft("family", &v1))
	want(t, err, f.cycles.err, "the contract reference port fails")
	f.cycles.err = nil
	other := f.propose(t, "v2b", f.draft("family", &v1))
	f.spec.From = day("2027-05-01")
	v2 := f.propose(t, "v2", f.draft("family", &v1))
	again, err := f.r.ProposeDraft("v2", "maker", "Synthetic version", f.draft("family", &v1))
	if err != nil || !reflect.DeepEqual(again, v2) {
		t.Fatal("a repeat", err)
	}
	f.spec.From = day("2027-06-01")
	_, err = f.r.ProposeDraft("v2", "maker", "Synthetic version", f.draft("family", &v1))
	want(t, err, ErrConflict, "another proposal under the same identifier")
	f.approve(t, v2)
	_, err = f.r.Approve("ws", "v2b", other.Digest, "checker", "Independent review")
	want(t, err, ErrRejected, "a second successor of one version")
}

func TestTheApproverRechecksTheDayAndTheCycle(t *testing.T) {
	f := newV2(t)
	v1 := f.approve(t, f.propose(t, "v1", f.draft("family", nil)))
	f.now = day("2027-02-28").Add(23 * time.Hour)
	f.spec.From = day("2027-03-01")
	late := f.propose(t, "late", f.draft("family", &v1))
	f.now = day("2027-03-01").Add(time.Minute)
	_, err := f.r.Approve("ws", "late", late.Digest, "checker", "Independent review")
	want(t, err, ErrRejected, "a proposal made yesterday for today")
	f.now = day("2027-03-02")
	f.spec.From = day("2027-05-01")
	f.spec.To = day("2028-05-01")
	cycle := f.propose(t, "cycle", f.draft("family", &v1))
	f.cycles.quarterly = true
	_, err = f.r.Approve("ws", "cycle", cycle.Digest, "checker", "Independent review")
	want(t, err, ErrInvalid, "a From that is no period start of the cycle in force at approval")
	f.cycles.quarterly = false
	f.spec.From, f.spec.To = day("2027-04-01"), day("2028-04-01")
	f.spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.PassThrough, From: "2027-04-01", To: "2027-05-01"}, {ID: "later", Level: rating.Default, Type: rating.PassThrough, From: "2027-05-01"}}
	windows := f.propose(t, "windows", f.draft("family", &v1))
	f.cycles.quarterly = true
	_, err = f.r.Approve("ws", "windows", windows.Digest, "checker", "Independent review")
	want(t, err, ErrInvalid, "a window boundary rechecked at approval")
	f.cycles.quarterly = false
	f.spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.PassThrough}}
	f.spec.Policy.Aliases = []rating.Alias{{Alias: "old", Key: "sku", From: "2027-04-01", To: "2027-05-01"}}
	aliases := f.propose(t, "aliases", f.draft("family", &v1))
	f.cycles.quarterly = true
	_, err = f.r.Approve("ws", "aliases", aliases.Digest, "checker", "Independent review")
	want(t, err, ErrInvalid, "an alias boundary rechecked at approval")
	f.cycles.quarterly = false
	f.approve(t, aliases)
	asked := map[string]bool{}
	for _, at := range f.cycles.asked {
		asked[at.Format(time.DateOnly)] = true
	}
	for _, text := range []string{"2027-04-01", "2027-05-01", "2028-04-01"} {
		if !asked[text] {
			t.Fatalf("%s was not checked against the cycle: %v", text, asked)
		}
	}
	bare, err := New(10, v2Authority{}, &testTargets{value: Target{ContractRevision: 1, BillingRevision: 1, Currency: "USD", Path: rating.Resale, Fingerprint: strings.Repeat("a", 64)}}, func() time.Time { return f.now })
	if err != nil {
		t.Fatal(err)
	}
	_, err = bare.ProposeDraft("v1", "maker", "Synthetic", f.draft("family", nil))
	want(t, err, ErrRejected, "no contract reference port")
	want(t, bare.UseCycles(nil), ErrInvalid, "a nil port")
	if err = bare.UseCycles(f.cycles); err != nil {
		t.Fatal(err)
	}
	want(t, bare.UseCycles(f.cycles), ErrConflict, "a second port")
}

func (f *v2) template(t *testing.T, id string, workspace string, supersedes *Record) Record {
	t.Helper()
	spec := f.spec
	spec.Scope = Scope{Workspace: workspace}
	spec.Policy.Rules = []rating.Rule{{ID: "shared", Level: rating.Default, Type: rating.Markup, Rate: "0.2"}, {ID: "group-a", Level: rating.Group, Key: "a", Type: rating.PassThrough}}
	spec.Policy.Aliases = nil
	d := Draft{Kind: KindTemplate, Family: "t-" + id, Spec: spec, Guards: f.guards}
	if supersedes != nil {
		d.Family, d.Supersedes = supersedes.Proposal.Family, &Ref{ID: supersedes.Proposal.ID, Digest: supersedes.Digest}
	}
	return f.propose(t, id, d)
}

func TestTemplatesCompose(t *testing.T) {
	f := newV2(t)
	pending := f.template(t, "tmpl", "ws", nil)
	d := f.draft("family", nil)
	d.Template = &Ref{ID: "tmpl", Number: 1, Digest: pending.Digest}
	_, err := f.r.ProposeDraft("p", "maker", "Synthetic", d)
	want(t, err, ErrRejected, "a pending template")
	tmpl := f.approve(t, pending)
	elsewhere := f.draft("policy-family", nil)
	elsewhere.Spec.Scope.Contract = "contract-other"
	policy := f.approve(t, f.propose(t, "tmpl-policy", elsewhere))
	foreign := f.template(t, "foreign", "ws2", nil)
	for name, c := range map[string]struct {
		ref Ref
		err error
	}{
		"another workspace's template": {Ref{ID: "foreign", Number: 1, Digest: foreign.Digest}, ErrNotFound},
		"a missing template":           {Ref{ID: "none", Number: 1, Digest: foreign.Digest}, ErrNotFound},
		"a policy named as a template": {Ref{ID: "tmpl-policy", Number: 1, Digest: policy.Digest}, ErrNotFound},
		"another digest":               {Ref{ID: "tmpl", Number: 1, Digest: foreign.Digest}, ErrConflict},
		"another number":               {Ref{ID: "tmpl", Number: 2, Digest: tmpl.Digest}, ErrConflict},
	} {
		d.Template = &c.ref
		stamp(&d)
		_, err := f.r.ProposeDraft("p", "maker", "Synthetic", d)
		want(t, err, c.err, name)
	}
	d.Template = &Ref{ID: "tmpl", Number: 1, Digest: tmpl.Digest}
	d.Spec.Policy.Rules = []rating.Rule{{ID: "group-a2", Level: rating.Group, Key: "a", Type: rating.Flat, Amount: "10"}}
	composed := f.propose(t, "p", d)
	rules := composed.Proposal.Spec.Policy.Rules
	if len(rules) != 2 || rules[0].ID != "group-a2" || rules[0].Source != rating.FromContract || rules[1].ID != "shared" || rules[1].Source != rating.FromTemplate || composed.Proposal.Template.Digest != tmpl.Digest {
		t.Fatalf("the composition is stored: %+v", rules)
	}
	plain := d
	plain.Template = nil
	plain.Family = "plain"
	if alone := f.propose(t, "alone", plain); alone.Digest == composed.Digest {
		t.Fatal("the composition is digested")
	}
	d.Spec.Policy.Rules = []rating.Rule{{ID: "shared", Level: rating.Default, Type: rating.Flat, Amount: "10"}}
	d.Family = "clash"
	_, err = f.r.ProposeDraft("clash", "maker", "Synthetic", d)
	want(t, err, ErrInvalid, "a colliding rule identifier")
	composed = f.approve(t, composed)
	want(t, f.resolve(composed, "2027-01-01", "2027-02-01"), nil, "a composed policy")
	f.spec.From = day("2027-01-01")
	next := f.approve(t, f.template(t, "tmpl2", "ws", &tmpl))
	if next.Proposal.Number != 2 {
		t.Fatal(next.Proposal.Number)
	}
	want(t, f.resolve(composed, "2027-01-01", "2027-02-01"), nil, "a superseded template keeps its policies")
	if _, err = f.r.Revoke("ws", "tmpl", tmpl.Digest, "revoker", "Stop"); err != nil {
		t.Fatal(err)
	}
	want(t, f.resolve(composed, "2027-01-01", "2027-02-01"), ErrRejected, "a revoked template stops its policies")
	want(t, f.resolve(tmpl, "2026-12-01", "2027-01-01"), ErrInvalid, "a template has no contract scope to resolve")
	_, err = f.r.Resolve(f.spec.Scope, "tmpl", tmpl.Digest, "consumer", day("2026-12-01"), day("2027-01-01"))
	want(t, err, ErrConflict, "a template under a contract scope")
	for name, edit := range map[string]func(*Spec){
		"a template with a contract": func(s *Spec) { s.Scope.Contract = "contract" },
		"a template sku rule": func(s *Spec) {
			s.Policy.Rules = []rating.Rule{{ID: "s", Level: rating.SKU, Key: "k", Type: rating.PassThrough}}
		},
		"a template with aliases": func(s *Spec) { s.Policy.Aliases = []rating.Alias{{Alias: "a", Key: "b"}} },
	} {
		spec := f.spec
		spec.Scope = Scope{Workspace: "ws"}
		spec.Policy.Rules = []rating.Rule{{ID: "x", Level: rating.Default, Type: rating.PassThrough}}
		edit(&spec)
		_, err := f.r.ProposeDraft("bad", "maker", "Synthetic", Draft{Kind: KindTemplate, Family: "bad", Spec: spec, Guards: f.guards})
		want(t, err, ErrInvalid, name)
	}
}

func (f *v2) binding(t *testing.T, id, contract, provider string, accounts []string, supersedes *Record) Record {
	t.Helper()
	spec := Spec{Mode: "synthetic", Scope: f.spec.Scope, From: f.spec.From, To: f.spec.To}
	spec.Scope.Contract = contract
	m := &BindingMapping{Provider: provider, SourceVersion: "v1", MappingRevision: "m1", Accounts: accounts, Fields: map[string]string{"cost": "Cost"}, Classes: map[string]rating.Class{"usage": rating.CSPUsage}, Usage: "UsageKey"}
	d := Draft{Kind: KindBinding, Family: "b-" + id, Spec: spec, Binding: m}
	if supersedes != nil {
		d.Family, d.Supersedes = supersedes.Proposal.Family, &Ref{ID: supersedes.Proposal.ID, Digest: supersedes.Digest}
	}
	return f.propose(t, id, d)
}

func TestBindings(t *testing.T) {
	f := newV2(t)
	b1 := f.approve(t, f.binding(t, "b1", "contract", "azure", []string{"acct-2", "acct-1"}, nil))
	if strings.Join(b1.Proposal.Binding.Accounts, ",") != "acct-1,acct-2" || b1.Proposal.Guards != nil {
		t.Fatalf("%+v", b1.Proposal)
	}
	same := f.binding(t, "b2", "contract", "aws", []string{"acct-9"}, nil)
	_, err := f.r.Approve("ws", "b2", same.Digest, "checker", "Independent review")
	want(t, err, ErrConflict, "a second binding for one contract and billing profile")
	shared := f.binding(t, "b3", "contract-2", "azure", []string{"acct-2"}, nil)
	_, err = f.r.Approve("ws", "b3", shared.Digest, "checker", "Independent review")
	want(t, err, ErrConflict, "an account scope in two mappings")
	f.approve(t, f.binding(t, "b4", "contract-3", "aws", []string{"acct-2"}, nil))
	f.spec.From = day("2027-02-01")
	b5 := f.approve(t, f.binding(t, "b5", "contract", "azure", []string{"acct-1", "acct-2", "acct-3"}, &b1))
	if got, err := f.r.Binding(b1.Proposal.Spec.Scope, day("2027-01-01"), day("2027-02-01")); err != nil || got.Proposal.ID != "b1" {
		t.Fatal(got.Proposal.ID, err)
	}
	if got, err := f.r.Binding(b1.Proposal.Spec.Scope, day("2027-02-01"), day("2027-03-01")); err != nil || got.Proposal.ID != "b5" {
		t.Fatal(got.Proposal.ID, err)
	}
	_, err = f.r.Binding(b1.Proposal.Spec.Scope, day("2027-01-01"), day("2027-03-01"))
	want(t, err, ErrNotFound, "a span over the change")
	want(t, f.resolve(b5, "2027-02-01", "2027-03-01"), ErrRejected, "a binding is not a policy")
	scope := b1.Proposal.Spec.Scope
	run := Run{ID: "run-1", Closed: true, Effective: true, Provider: "azure", Account: "acct-1", SourceVersion: "v1", MappingRevision: "m1", From: day("2027-01-01"), To: day("2027-02-01")}
	link, err := f.r.RecordLink(scope, "consumer", run, false)
	if err != nil || link.Binding.ID != "b1" || link.Binding.Number != 1 || link.Binding.Digest != b1.Digest || link.Run != "run-1" {
		t.Fatal(link, err)
	}
	if again, err := f.r.RecordLink(scope, "consumer", run, true); err != nil || !reflect.DeepEqual(again, link) {
		t.Fatal("a repeat", err)
	}
	for name, c := range map[string]struct {
		edit  func(*Run, *Scope)
		live  bool
		err   error
		actor string
	}{
		"not closed":                   {func(r *Run, _ *Scope) { r.ID, r.Closed = "run-2", false }, false, ErrRejected, "consumer"},
		"not effective":                {func(r *Run, _ *Scope) { r.ID, r.Effective = "run-2", false }, false, ErrRejected, "consumer"},
		"another provider":             {func(r *Run, _ *Scope) { r.ID, r.Provider = "run-2", "aws" }, false, ErrConflict, "consumer"},
		"another source version":       {func(r *Run, _ *Scope) { r.ID, r.SourceVersion = "run-2", "v2" }, false, ErrConflict, "consumer"},
		"another mapping revision":     {func(r *Run, _ *Scope) { r.ID, r.MappingRevision = "run-2", "m2" }, false, ErrConflict, "consumer"},
		"an account outside":           {func(r *Run, _ *Scope) { r.ID, r.Account = "run-2", "acct-3" }, false, ErrConflict, "consumer"},
		"a window of two periods":      {func(r *Run, _ *Scope) { r.ID, r.From, r.To = "run-2", day("2026-12-01"), day("2027-02-01") }, false, ErrRejected, "consumer"},
		"a window off the period":      {func(r *Run, _ *Scope) { r.ID, r.From, r.To = "run-2", day("2027-01-02"), day("2027-02-02") }, false, ErrRejected, "consumer"},
		"no binding in force":          {func(r *Run, _ *Scope) { r.ID, r.From, r.To = "run-2", day("2028-01-01"), day("2028-02-01") }, false, ErrRejected, "consumer"},
		"a second link while live":     {func(r *Run, _ *Scope) { r.ID = "run-2" }, true, ErrConflict, "consumer"},
		"the run for another contract": {func(r *Run, s *Scope) { s.Contract, r.Provider = "contract-3", "aws"; r.Account = "acct-2" }, false, ErrConflict, "consumer"},
		"an actor without the right":   {func(r *Run, _ *Scope) { r.ID = "run-2" }, false, ErrRejected, "maker"},
		"a malformed run":              {func(r *Run, _ *Scope) { r.ID = "" }, false, ErrInvalid, "consumer"},
	} {
		changed, at := run, scope
		c.edit(&changed, &at)
		_, err := f.r.RecordLink(at, c.actor, changed, c.live)
		want(t, err, c.err, name)
	}
	second, err := f.r.RecordLink(scope, "consumer", Run{ID: "run-2", Closed: true, Effective: true, Provider: "azure", Account: "acct-2", SourceVersion: "v1", MappingRevision: "m1", From: day("2027-01-01"), To: day("2027-02-01")}, false)
	if err != nil || second.Account != "acct-2" {
		t.Fatal("a second run without a live candidate", err)
	}
	f.spec.From, f.spec.To = day("2027-01-01"), day("2028-01-01")
	f.approve(t, f.binding(t, "bq", "contract-q", "gcp", []string{"acct-7"}, nil))
	quarter := Scope{"ws", "customer", "entity", "contract-q", "billing"}
	_, err = f.r.RecordLink(quarter, "consumer", Run{ID: "run-1", Closed: true, Effective: true, Provider: "gcp", Account: "acct-7", SourceVersion: "v1", MappingRevision: "m1", From: day("2027-01-01"), To: day("2027-04-01")}, false)
	want(t, err, ErrConflict, "a run linked for an overlapping period of another contract")
	links, err := f.r.Links("ws")
	if err != nil || len(links) != 2 {
		t.Fatal(links, err)
	}
	if other, _ := f.r.Links("ws2"); len(other) != 0 {
		t.Fatal("links leak across workspaces")
	}
	for name, edit := range map[string]func(*BindingMapping, *Spec){
		"no accounts":        func(m *BindingMapping, _ *Spec) { m.Accounts = nil },
		"an account twice":   func(m *BindingMapping, _ *Spec) { m.Accounts = []string{"a", "a"} },
		"an unknown class":   func(m *BindingMapping, _ *Spec) { m.Classes = map[string]rating.Class{"u": "barter"} },
		"no class map":       func(m *BindingMapping, _ *Spec) { m.Classes = nil },
		"a malformed field":  func(m *BindingMapping, _ *Spec) { m.Fields = map[string]string{"a b": "c"} },
		"a policy on it":     func(_ *BindingMapping, s *Spec) { s.Policy.ID = "p" },
		"a profile on it":    func(_ *BindingMapping, s *Spec) { s.Profile.ID = "p" },
		"no provider":        func(m *BindingMapping, _ *Spec) { m.Provider = "" },
		"a malformed usage":  func(m *BindingMapping, _ *Spec) { m.Usage = "a b" },
		"no billing profile": func(_ *BindingMapping, s *Spec) { s.Scope.BillingProfile = "" },
	} {
		m := &BindingMapping{Provider: "p", SourceVersion: "v1", MappingRevision: "m1", Accounts: []string{"x"}, Classes: map[string]rating.Class{"u": rating.CSPUsage}}
		spec := Spec{Mode: "synthetic", Scope: scope, From: day("2029-01-01"), To: day("2029-02-01")}
		edit(m, &spec)
		_, err := f.r.ProposeDraft("bad", "maker", "Synthetic", Draft{Kind: KindBinding, Family: "bad", Spec: spec, Binding: m})
		want(t, err, ErrInvalid, name)
	}
	_ = decimal.ProfileSpec{}
}

func TestPrepareReportsUnreachableAndContestedRules(t *testing.T) {
	policy := rating.Policy{Rules: []rating.Rule{
		{ID: "c", Level: rating.Contract, Type: rating.Markup},
		{ID: "g", Level: rating.Group, Key: "x", Type: rating.PassThrough},
		{ID: "d", Level: rating.Default, Type: rating.PassThrough},
		{ID: "f1", Level: rating.Group, Key: "y", Type: rating.Flat, Includes: []rating.Inclusion{{Level: rating.SKU, Key: "power-sku"}}},
		{ID: "f2", Level: rating.Group, Key: "z", Type: rating.Flat, Includes: []rating.Inclusion{{Level: rating.Service, Key: "power"}}},
		{ID: "u", Level: rating.SKU, Key: "k", Type: rating.UnitPrice, Includes: []rating.Inclusion{{Level: rating.Service, Key: "power"}}},
		{ID: "f3", Level: rating.Group, Key: "w", Type: rating.Flat},
	}}
	got := Prepare(policy)
	if strings.Join(got.Unreachable, ",") != "d,f1,f2,f3,g" || len(got.Contested) != 1 || got.Contested[0] != [2]string{"f1", "f2"} {
		t.Fatalf("%+v", got)
	}
	policy.Rules = policy.Rules[1:]
	if got := Prepare(policy); len(got.Unreachable) != 0 || len(got.Contested) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestFirstVersionsStartAfterTodayAndSuccessorsLeaveNoGap(t *testing.T) {
	f := newV2(t)
	today := f.propose(t, "today", f.draft("today", nil))
	f.spec.Scope.Contract = "contract-2"
	past := f.propose(t, "past", f.draft("past", nil))
	f.spec.Scope.Contract = "contract-3"
	f.now = day("2026-12-01").Add(9 * time.Hour)
	for name, from := range map[string]string{"a first version from today": "2026-12-01", "a first version in the past": "2026-11-01"} {
		f.spec.From = day(from)
		_, err := f.r.ProposeDraft("early", "maker", "Synthetic", f.draft("early", nil))
		want(t, err, ErrRejected, name+" at propose")
		_, err = f.r.ProposeDraft("early-b", "maker", "Synthetic", Draft{Kind: KindBinding, Family: "early-b", Spec: Spec{Mode: "synthetic", Scope: f.spec.Scope, From: day(from), To: f.spec.To},
			Binding: &BindingMapping{Provider: "p", SourceVersion: "v1", MappingRevision: "m1", Accounts: []string{"x"}, Classes: map[string]rating.Class{"u": rating.CSPUsage}}})
		want(t, err, ErrRejected, name+" for a binding at propose")
	}
	_, err := f.r.Approve("ws", "today", today.Digest, "checker", "Independent review")
	want(t, err, ErrRejected, "a first version from today at approve")
	f.now = day("2026-12-15")
	_, err = f.r.Approve("ws", "past", past.Digest, "checker", "Independent review")
	want(t, err, ErrRejected, "a first version in the past at approve")
	g := newV2(t)
	v1 := g.approve(t, g.propose(t, "v1", g.draft("family", nil)))
	g.spec.From, g.spec.To = day("2027-03-01"), day("2027-11-01")
	_, err = g.r.ProposeDraft("short", "maker", "Synthetic", g.draft("family", &v1))
	want(t, err, ErrRejected, "a shorter successor")
	g.spec.To = day("2027-12-01")
	g.approve(t, g.propose(t, "v2", g.draft("family", &v1)))
}

func TestPolicyIdentifierAndVersionNameOneContent(t *testing.T) {
	f := newV2(t)
	first := f.propose(t, "first", f.draft("first", nil))
	other := f.draft("other", nil)
	other.Spec.Scope.Contract = "contract-2"
	other.Spec.Policy.Version = first.Proposal.Spec.Policy.Version
	other.Spec.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.Markup, Rate: "0.1"}}
	_, err := f.r.ProposeDraft("other", "maker", "Synthetic", other)
	want(t, err, ErrConflict, "one policy identifier and version with other rules")
	other.Spec.Policy.Rules = first.Proposal.Spec.Policy.Rules
	other.Spec.Limits.Lines = first.Proposal.Spec.Limits.Lines + 1
	_, err = f.r.ProposeDraft("other", "maker", "Synthetic", other)
	want(t, err, ErrConflict, "one policy identifier and version with other limits")
	other.Spec.Limits = first.Proposal.Spec.Limits
	if _, err = f.r.ProposeDraft("other", "maker", "Synthetic", other); err != nil {
		t.Fatal("the same content under the same identifier and version", err)
	}
	legacy := f.spec
	legacy.Scope.Contract = "contract-3"
	legacy.Policy.Version = first.Proposal.Spec.Policy.Version
	legacy.Policy.Rules = []rating.Rule{{ID: "base", Level: rating.Default, Type: rating.Markup, Rate: "0.3"}}
	_, err = f.r.Propose("legacy", "maker", "Synthetic", legacy)
	want(t, err, ErrConflict, "a v1 proposal reusing a v2 identifier and version")
	b := f.binding(t, "b", "contract", "p", []string{"x"}, nil)
	if b.Proposal.Spec.Policy.ID != "" {
		t.Fatal(b.Proposal.Spec.Policy)
	}
	f.binding(t, "b2", "contract-4", "p", []string{"y"}, nil)
}
