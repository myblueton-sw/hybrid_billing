package claims

import (
	"strconv"
	"testing"
	"time"
)

func externalRevision() Revision {
	return Revision{From: "2026-01-01", To: "2027-01-01", Path: PathResale, Components: []Component{
		comp("usage", KindCSPUsage, true, RouteExternal, "main"),
		comp("fee", KindMSPService, true, RouteExternal, "fee-1"),
		comp("plain", KindMSPService, true, RoutePlatform, "p"),
	}}
}

func external(a Application) Application {
	a.Origin, a.Reference, a.Lifetime, a.Pinned = OriginExternal, "erp-order-1", 0, false
	if a.Mode == ModeInterval {
		a.Term = Term{Start: a.Start, End: a.End}
	}
	return a
}

func submit(r *Registry, workspace string, a Application, author string) (Decision, error) {
	reference, term := a.Reference, a.Term
	if a.Origin == OriginExternal {
		a.Origin, a.Reference, a.Term = "", "", Term{}
	}
	return r.RecordExternal(workspace, a, reference, term, author)
}

func recorded(t testing.TB, r *Registry, a Application) {
	t.Helper()
	if d, err := submit(r, "ws", a, "clerk-1"); err != nil || d.Reason != "" || d.Application.State != StatePending {
		t.Fatalf("record external %s: %v %+v", a.ID, err, d)
	}
}

func approvedExternal(t testing.TB, r *Registry, a Application) {
	t.Helper()
	recorded(t, r, a)
	if d, err := r.ApproveExternal("ws", a.ID, "lead-1"); err != nil || d.Reason != "" || d.Application.State != StateConfirmed {
		t.Fatalf("approve external %s: %v %+v", a.ID, err, d)
	}
}

func TestPartialExternalOrderInSourceMode(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, externalRevision())
	if reason := refused(t, r, usage("p0", "c1", "line-1", "1", "1")); reason != ReasonRoutedExternally {
		t.Fatalf("no external application yet: %s", reason)
	}
	ordered := external(usage("x1", "c1", "line-1", "40", "20"))
	recorded(t, r, ordered)
	if reason := refused(t, r, usage("p1", "c1", "line-1", "1", "1")); reason != ReasonRoutedExternally {
		t.Fatalf("a pending external application opens nothing: %s", reason)
	}
	if _, err := r.Source("ws", "line-1"); kind(err) != "not_found" {
		t.Fatal("a pending external application consumes nothing")
	}
	if _, _, err := r.Confirm("ws", []string{"x1"}, "lead-1"); kind(err) != "rejected" {
		t.Fatalf("Confirm does not approve an external application: %v", err)
	}
	if _, err := r.Release("ws", "x1", "lead-1"); kind(err) != "rejected" {
		t.Fatalf("a pending external application is not released: %v", err)
	}
	if _, err := r.ApproveExternal("ws", "x1", "clerk-1"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	if d, err := r.ApproveExternal("ws", "x1", "lead-1"); err != nil || d.Application.ConfirmedBy != "lead-1" {
		t.Fatalf("approve: %v %+v", err, d)
	}
	if reason := refused(t, r, usage("p2", "c1", "line-1", "61", "30")); reason != ReasonCapacityExceeded {
		t.Fatalf("61 / 30 beside 40 / 20: %s", reason)
	}
	reserved(t, r, usage("p3", "c1", "line-1", "60", "30"))
	if reason := refused(t, r, usage("p4", "c1", "line-2", "1", "1")); reason != ReasonRoutedExternally {
		t.Fatalf("another line is not opened: %s", reason)
	}
	confirm(t, r, "p3")
	src, _ := r.Source("ws", "line-1")
	if src.UsedQuantity != "100" || src.UsedAmount != "50" || len(src.Remaining) != 2 {
		t.Fatalf("source: %+v", src)
	}
	reverse(t, r, "rx", "x1", "40", "20")
	if v, _ := r.Application("ws", "x1"); v.State != StateReversed {
		t.Fatalf("an external application is reversed like any other: %+v", v)
	}
}

func TestPartialExternalOrderInIntervalMode(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, externalRevision())
	quarter := external(monthly("x-q1", "c1", "fee-1", "2026-01-01", "2026-04-01", "300"))
	quarter.Term = Term{Start: "2026-01-01", End: "2026-07-01"}
	approvedExternal(t, r, quarter)
	if v, _ := r.Application("ws", "x-q1"); v.Application.Term != quarter.Term {
		t.Fatalf("term kept: %+v", v.Application.Term)
	}
	reserved(t, r, monthly("apr", "c1", "fee-1", "2026-04-01", "2026-05-01", "100"))
	if reason := refused(t, r, monthly("jul", "c1", "fee-1", "2026-07-01", "2026-08-01", "100")); reason != ReasonRoutedExternally {
		t.Fatalf("July is outside the term: %s", reason)
	}
	if reason := refused(t, r, monthly("jun-jul", "c1", "fee-1", "2026-06-01", "2026-08-01", "100")); reason != ReasonRoutedExternally {
		t.Fatalf("an interval crossing the term end: %s", reason)
	}
	if reason := refused(t, r, monthly("feb", "c1", "fee-1", "2026-02-01", "2026-03-01", "100")); reason != ReasonAlreadyClaimed {
		t.Fatalf("February is externally billed: %s", reason)
	}
	confirm(t, r, "apr")
	recorded(t, r, external(monthly("x-may", "c1", "fee-1", "2026-05-01", "2026-07-01", "200")))
	reserved(t, r, monthly("may", "c1", "fee-1", "2026-05-01", "2026-06-01", "100"))
	if d, err := r.ApproveExternal("ws", "x-may", "lead-1"); err != nil || d.Reason != ReasonAlreadyClaimed {
		t.Fatalf("approval judges the scope again: %v %+v", err, d)
	}
	if v, _ := r.Application("ws", "x-may"); v.State != StatePending {
		t.Fatalf("unchanged: %s", v.State)
	}
	if d, err := submit(r, "ws", external(monthly("x-may2", "c1", "fee-1", "2026-05-15", "2026-06-15", "1")), "clerk-1"); err != nil || d.Reason != ReasonAlreadyClaimed {
		t.Fatalf("record judges the scope: %v %+v", err, d)
	}
	later := externalRevision()
	later.From = "2026-06-01"
	eligible(t, r, "c1", 2, later)
	moved := externalRevision()
	moved.From = "2026-07-01"
	moved.Components[1].Route, moved.Components[1].Reference = RoutePlatform, ""
	if _, err := r.RecordEligibility("ws", "c1", 3, moved, "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveEligibility("ws", "c1", 3, "approver-1"); err != nil {
		t.Fatalf("no active application after July: %v", err)
	}
}

func TestExternalApplicationRefusals(t *testing.T) {
	r, _ := openWith(t)
	if _, err := submit(r, "ws", external(monthly("x0", "c1", "fee-1", "2026-01-01", "2026-02-01", "1")), "clerk-1"); kind(err) != "rejected" {
		t.Fatalf("no workspace: %v", err)
	}
	eligible(t, r, "c1", 1, externalRevision())
	platform := external(monthly("x1", "c1", "plain", "2026-01-01", "2026-02-01", "1"))
	platform.Scope.Instance = "p"
	wrongRef := external(monthly("x2", "c1", "fee-1", "2026-01-01", "2026-02-01", "1"))
	wrongRef.Reference = "erp-order-2"
	undeclared := external(monthly("x3", "c1", "fee-1", "2026-01-01", "2026-02-01", "1"))
	undeclared.Scope.Instance = "fee-9"
	outside := external(monthly("x4", "c1", "fee-1", "2025-01-01", "2025-02-01", "1"))
	for _, a := range []Application{platform, wrongRef, undeclared, outside} {
		if _, err := submit(r, "ws", a, "clerk-1"); kind(err) != "rejected" {
			t.Fatalf("%s: %v", a.ID, err)
		}
	}
	good := external(monthly("x5", "c1", "fee-1", "2026-01-01", "2026-02-01", "1"))
	good.Term.End = "2026-03-01"
	withLifetime := good
	withLifetime.Lifetime = 60
	withPin := good
	withPin.Pinned = true
	noRef := good
	noRef.Reference = ""
	odd := good
	odd.Origin = "partner"
	replacing := good
	replacing.Replaces = "x9"
	correcting := good
	correcting.CorrectsKind, correcting.Corrects = CorrectsApplication, "x9"
	platformRef := monthly("x6", "c1", "fee-1", "2026-01-01", "2026-02-01", "1")
	platformRef.Reference = "erp-order-1"
	for _, a := range []Application{withLifetime, withPin, noRef, odd, replacing, correcting} {
		if _, err := submit(r, "ws", a, "clerk-1"); kind(err) != "invalid" {
			t.Fatalf("form %+v: %v", a, err)
		}
	}
	if _, err := submit(r, "ws", monthly("x7", "c1", "fee-1", "2026-01-01", "2026-02-01", "1"), "clerk-1"); kind(err) != "invalid" {
		t.Fatal("a platform application is not recorded as external")
	}
	for _, a := range []Application{good, platformRef} {
		if _, err := r.Reserve("ws", a, "runner-1"); kind(err) != "invalid" {
			t.Fatalf("Reserve takes platform applications only: %s %v", a.ID, err)
		}
	}
	for _, c := range []struct {
		ws, actor string
		want      string
	}{{"bad ws", "clerk-1", "invalid"}, {"ws", "", "invalid"}} {
		if _, err := submit(r, c.ws, good, c.actor); kind(err) != c.want {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	recorded(t, r, good)
	recorded(t, r, good)
	changed := good
	changed.Amount = "2"
	if _, err := submit(r, "ws", changed, "clerk-1"); kind(err) != "conflict" {
		t.Fatalf("conflict: %v", err)
	}
	if _, err := r.ApproveExternal("ws", "x5", "lead-1"); err != nil {
		t.Fatal(err)
	}
	if d, err := r.ApproveExternal("ws", "x5", "lead-1"); err != nil || d.Application.State != StateConfirmed {
		t.Fatalf("repeat approval: %v", err)
	}
	if _, err := r.ApproveExternal("ws", "x5", "lead-2"); kind(err) != "conflict" {
		t.Fatalf("another approver: %v", err)
	}
	reserved(t, r, monthly("pl", "c1", "fee-1", "2026-02-01", "2026-03-01", "1"))
	for _, c := range []struct{ ws, id, actor, want string }{{"ws", "missing", "a", "not_found"}, {"ws", "pl", "a", "not_found"}, {"other", "x5", "a", "not_found"},
		{"bad ws", "x5", "a", "invalid"}, {"ws", "", "a", "invalid"}, {"ws", "x5", "", "invalid"}} {
		if _, err := r.ApproveExternal(c.ws, c.id, c.actor); kind(err) != c.want {
			t.Fatalf("%+v: %v", c, err)
		}
	}
	if _, err := r.Release("ws", "x5", "runner-1"); kind(err) != "rejected" {
		t.Fatal("an external application is not released")
	}
	if _, _, err := r.Confirm("ws", []string{"x5"}, "runner-1"); err != nil {
		t.Fatalf("a confirmed external application is a repeat in Confirm: %v", err)
	}
}

func TestExternalLimits(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, externalRevision())
	for index := 0; index < 3; index++ {
		approvedExternal(t, r, external(usage("s"+string(rune('a'+index)), "c1", "line-"+string(rune('a'+index)), "1", "1")))
	}
	recorded(t, r, external(usage("sd", "c1", "line-d", "1", "1")))
	if _, err := r.ApproveExternal("ws", "sd", "lead-1"); kind(err) != "limit" {
		t.Fatalf("sources: %v", err)
	}
	for index := 0; index < 8; index++ {
		month := time.Date(2026, time.Month(index+1), 1, 0, 0, 0, 0, time.UTC)
		recorded(t, r, external(monthly("m"+month.Format("01"), "c1", "fee-1", month.Format(time.DateOnly), month.AddDate(0, 1, 0).Format(time.DateOnly), "1")))
	}
	if _, err := submit(r, "ws", external(monthly("m09", "c1", "fee-1", "2026-09-01", "2026-10-01", "1")), "clerk-1"); kind(err) != "limit" {
		t.Fatalf("applications: %v", err)
	}
}

func TestExternalDigest(t *testing.T) {
	a := external(usage("x", "c1", "line-1", "1", "1"))
	a.Fingerprint = fingerprint("1")
	base := []string{applicationLabel, "ws", "x", "c1", "usage", "main", "2026-03-01", "2026-04-01", ModeSource, "line-1", "100", "50", "1", "1", "USD", "calc-1", "", "", ""}
	if applicationDigest("ws", a) != printed(append(append([]string{}, base...), "", "", OriginExternal, "erp-order-1", a.Fingerprint)...) {
		t.Fatal("external and fingerprint print after the flags")
	}
	plain := usage("x", "c1", "line-1", "1", "1")
	plain.Fingerprint = fingerprint("1")
	if applicationDigest("ws", plain) != printed(append(append([]string{}, base...), "", "", "", "", plain.Fingerprint)...) {
		t.Fatal("fingerprint alone")
	}
}

func TestRuleBindings(t *testing.T) {
	r, _ := openWith(t)
	rev := withRule()
	rev.Components[1].Rules = []RuleBinding{{Rule: "r-flat", Instance: "fee-1"}, {Rule: "r-disc", Instance: "fee-2"}}
	if _, err := r.RecordEligibility("ws", "c1", 1, rev, "author-1"); err != nil {
		t.Fatal(err)
	}
	if v, _ := r.RecordEligibility("ws", "c1", 1, rev, "author-1"); v.Revision.Components[0].Rules[0].Rule != "r-disc" {
		t.Fatalf("rules sorted and an identical repeat: %+v", v.Revision.Components[0].Rules)
	}
	other := withRule()
	other.Components[1].Rules = []RuleBinding{{Rule: "r-flat", Instance: "fee-2"}, {Rule: "r-disc", Instance: "fee-1"}}
	if _, err := r.RecordEligibility("ws", "c1", 1, other, "author-1"); kind(err) != "conflict" {
		t.Fatalf("rules are compared: %v", err)
	}
	if _, err := r.ApproveEligibility("ws", "c1", 1, "approver-1"); err != nil {
		t.Fatal(err)
	}
	clash := withRule()
	clash.Components[1].Rules = []RuleBinding{{Rule: "r-flat", Instance: "fee-1"}, {Rule: "r-min", Instance: "fee-1"}}
	if _, err := r.RecordEligibility("ws", "c2", 1, clash, "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveEligibility("ws", "c2", 1, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("two rules on one rule-level scope: %v", err)
	}
	across := withRule()
	across.Components[0].Rules = []RuleBinding{{Rule: "r-flat", Instance: "main"}}
	across.Components[1].Rules = []RuleBinding{{Rule: "r-min", Instance: "fee-1"}}
	eligible(t, r, "c3", 1, across)
	for name, rules := range map[string][]RuleBinding{"undeclared": {{Rule: "r", Instance: "fee-9"}}, "twice": {{Rule: "r", Instance: "fee-1"}, {Rule: "r", Instance: "fee-2"}},
		"bad rule": {{Rule: "bad rule", Instance: "fee-1"}}} {
		bad := withRule()
		bad.Components[1].Rules = rules
		if _, err := r.RecordEligibility("ws", "c4", 1, bad, "author-1"); kind(err) != "invalid" {
			t.Fatalf("%s: %v", name, err)
		}
	}
	many := withRule()
	many.Components[1].Rules = make([]RuleBinding, 1001)
	if _, err := r.RecordEligibility("ws", "c4", 1, many, "author-1"); kind(err) != "limit" {
		t.Fatalf("rule count: %v", err)
	}
	plain := withRule()
	ruled := withRule()
	ruled.Components[1].Rules = []RuleBinding{{Rule: "r-flat", Instance: "fee-1"}}
	canonical, _ := revisionForm(ruled)
	if eligibilityDigest("ws", "c1", 1, canonical) == eligibilityDigest("ws", "c1", 1, plain) {
		t.Fatal("rules are printed")
	}
	fields := []string{eligibilityLabel, "ws", "c1", "1", ruled.From, ruled.To, ruled.Path, "3"}
	for _, c := range canonical.Components {
		fields = append(fields, c.ID, c.Kind, "true", c.Route, c.Reference, strconv.Itoa(len(c.Instances)))
		fields = append(fields, c.Instances...)
	}
	fields = append(fields, "fee", "1", "r-flat", "fee-1", "open", "0", "usage", "0")
	if eligibilityDigest("ws", "c1", 1, canonical) != printed(fields...) {
		t.Fatal("rule print")
	}
}

func TestWorkspaceLimit(t *testing.T) {
	limits := testLimits()
	limits.Workspaces = 1
	r, err := NewRegistry(testProfile(t), limits, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordEligibility("ws", "c1", 1, resale(), "author-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordEligibility("ws2", "c1", 1, resale(), "author-1"); kind(err) != "limit" {
		t.Fatalf("workspaces: %v", err)
	}
	if _, err := r.RecordEligibility("ws", "c2", 1, resale(), "author-1"); err != nil {
		t.Fatal("an existing workspace still records")
	}
	for _, bad := range []Limits{{1, 1, 1, 1, 1, 1, 1, -1, 0, 0}, {1, 1, 1, 1, 1, 1, 1, 0, -1, 0}, {1, 1, 1, 1, 1, 1, 1, 0, 0, -1},
		{1, 1, 1, 1, 1, 1, 1, 1000001, 0, 0}, {1, 1, 1, 1, 1, 1, 1, 0, 1000001, 0}, {1, 1, 1, 1, 1, 1, 1, 0, 0, 1000001}} {
		if _, err := NewRegistry(testProfile(t), bad, time.Now); kind(err) != "invalid" {
			t.Fatalf("%+v", bad)
		}
	}
	fewDismissals := testLimits()
	fewDismissals.Workspaces, fewDismissals.Holds, fewDismissals.Dismissals = 2, 2, 1
	if _, err := NewRegistry(testProfile(t), fewDismissals, time.Now); kind(err) != "invalid" {
		t.Fatal("a share of zero dismissals")
	}
	tooMany := testLimits()
	tooMany.Workspaces = 4
	if _, err := NewRegistry(testProfile(t), tooMany, time.Now); kind(err) != "invalid" {
		t.Fatal("a share of zero sources")
	}
	defaults, _ := NewRegistry(testProfile(t), testLimits(), time.Now)
	if defaults.limits.Holds != 100000 || defaults.limits.Dismissals != 100000 || defaults.limits.Workspaces != 0 {
		t.Fatalf("defaults: %+v", defaults.limits)
	}
}

func TestWorkspaceShare(t *testing.T) {
	limits := testLimits()
	limits.Workspaces, limits.Holds, limits.Dismissals = 2, 2, 2
	clock := &testClock{now: start}
	r, err := NewRegistry(testProfile(t), limits, clock.read)
	if err != nil {
		t.Fatal(err)
	}
	for _, ws := range []string{"ws", "ws2"} {
		if _, err := r.RecordEligibility(ws, "c1", 1, unknownRevision(), "author-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ApproveEligibility(ws, "c1", 1, "approver-1"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.RecordEligibility("ws3", "c1", 1, unknownRevision(), "author-1"); kind(err) != "limit" {
		t.Fatalf("workspaces: %v", err)
	}
	if d, err := r.Reserve("ws", usage("u1", "c1", "line-1", "1", "1"), "runner-1"); err != nil || d.Reason != "" {
		t.Fatal(err)
	}
	if _, err := r.Reserve("ws", usage("u2", "c1", "line-2", "1", "1"), "runner-1"); kind(err) != "limit" {
		t.Fatalf("one source per workspace: %v", err)
	}
	for index := 2; index <= 7; index++ {
		month := time.Date(2026, time.Month(index), 1, 0, 0, 0, 0, time.UTC)
		a := monthly("p"+month.Format("01"), "c1", "fee-1", month.Format(time.DateOnly), month.AddDate(0, 1, 0).Format(time.DateOnly), "1")
		a.Scope.Component, a.Scope.Instance = "usage", "main"
		a.Mode, a.Source, a.CapQuantity, a.CapAmount, a.Start, a.End = ModeSource, "line-1", "100", "50", "2026-03-01", "2026-04-01"
		if index == 7 {
			if _, err := r.Reserve("ws", a, "runner-1"); kind(err) != "limit" {
				t.Fatalf("six applications per workspace: %v", err)
			}
			continue
		}
		if d, err := r.Reserve("ws", a, "runner-1"); err != nil || d.Reason != "" {
			t.Fatalf("%d: %v %+v", index, err, d)
		}
	}
	if d, err := r.Reserve("ws2", usage("u1", "c1", "line-1", "1", "1"), "runner-1"); err != nil || d.Reason != "" {
		t.Fatal("the other workspace keeps its share")
	}
	r.Check("ws", []Application{monthly("h1", "c1", "fee-1", "2026-03-01", "2026-04-01", "1")}, "runner-1", true)
	if _, err := r.Check("ws", []Application{monthly("h2", "c1", "fee-2", "2026-03-01", "2026-04-01", "1")}, "runner-1", true); kind(err) != "limit" {
		t.Fatalf("one hold per workspace: %v", err)
	}
	if _, err := r.Check("ws2", []Application{monthly("h2", "c1", "fee-2", "2026-03-01", "2026-04-01", "1")}, "runner-1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DismissRestatement("ws", "line-1", "line-8", "clerk-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DismissRestatement("ws", "line-1", "line-9", "clerk-1"); kind(err) != "limit" {
		t.Fatalf("one dismissal per workspace: %v", err)
	}
	if _, err := r.DismissRestatement("ws2", "line-1", "line-9", "clerk-1"); err != nil {
		t.Fatal(err)
	}
}

func TestRevisionsAgainstExternalApplications(t *testing.T) {
	toPlatform := externalRevision()
	toPlatform.Components[1].Route, toPlatform.Components[1].Reference = RoutePlatform, ""
	otherOrder := externalRevision()
	otherOrder.Components[1].Reference = "erp-order-2"
	for name, c := range map[string]struct {
		rev  Revision
		want string
	}{"platform": {toPlatform, "rejected"}, "other order": {otherOrder, "rejected"}, "same order": {externalRevision(), "ok"}} {
		r, _ := openWith(t)
		eligible(t, r, "c1", 1, externalRevision())
		approvedExternal(t, r, external(monthly("x-q1", "c1", "fee-1", "2026-01-01", "2026-04-01", "300")))
		c.rev.From = "2026-02-01"
		if _, err := r.RecordEligibility("ws", "c1", 2, c.rev, "author-1"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ApproveEligibility("ws", "c1", 2, "approver-1"); kind(err) != c.want {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestExternalOnANonBillableComponent(t *testing.T) {
	r, _ := openWith(t)
	rev := externalRevision()
	rev.Components[1].Billable = false
	eligible(t, r, "c1", 1, rev)
	if _, err := submit(r, "ws", external(monthly("x", "c1", "fee-1", "2026-01-01", "2026-02-01", "1")), "clerk-1"); kind(err) != "rejected" {
		t.Fatalf("not billable: %v", err)
	}
	withRef := external(monthly("y", "c1", "fee-1", "2026-01-01", "2026-02-01", "1"))
	withRef.Origin, withRef.Reference, withRef.Term = "", "erp-order-9", Term{}
	if _, err := r.RecordExternal("ws", withRef, "erp-order-1", Term{Start: "2026-01-01", End: "2026-02-01"}, "clerk-1"); kind(err) != "invalid" {
		t.Fatalf("a reference inside the application: %v", err)
	}
}

func TestExternalTerms(t *testing.T) {
	r, _ := openWith(t)
	eligible(t, r, "c1", 1, externalRevision())
	october := external(monthly("x-oct", "c1", "fee-1", "2026-10-01", "2026-11-01", "100"))
	october.Term = Term{Start: "2026-10-01", End: "2027-01-01"}
	recorded(t, r, october)
	if reason := refused(t, r, monthly("nov-0", "c1", "fee-1", "2026-11-01", "2026-12-01", "100")); reason != ReasonRoutedExternally {
		t.Fatalf("a pending term opens nothing: %s", reason)
	}
	if _, err := r.ApproveExternal("ws", "x-oct", "lead-1"); err != nil {
		t.Fatal(err)
	}
	reserved(t, r, monthly("nov", "c1", "fee-1", "2026-11-01", "2026-12-01", "100"))
	confirm(t, r, "nov")
	if reason := refused(t, r, monthly("dec", "c1", "fee-1", "2026-09-01", "2026-10-01", "100")); reason != ReasonRoutedExternally {
		t.Fatalf("before the term: %s", reason)
	}
	reverse(t, r, "rv-oct", "x-oct", "1", "100")
	if reason := refused(t, r, monthly("dec-1", "c1", "fee-1", "2026-12-01", "2027-01-01", "100")); reason != ReasonRoutedExternally {
		t.Fatalf("a reversed external application opens nothing: %s", reason)
	}
	next := externalRevision()
	next.From, next.To = "2027-01-01", "2028-01-01"
	eligible(t, r, "c2", 1, next)
	january := monthly("jan", "c2", "fee-1", "2027-01-01", "2027-02-01", "100")
	if reason := refused(t, r, january); reason != ReasonRoutedExternally {
		t.Fatalf("January after an October to December term: %s", reason)
	}
	for name, c := range map[string]struct {
		term Term
		want string
	}{
		"not containing": {Term{Start: "2026-05-01", End: "2026-06-01"}, "invalid"},
		"ending early":   {Term{Start: "2026-04-01", End: "2026-04-15"}, "invalid"},
		"open end":       {Term{Start: "2026-04-01"}, "invalid"},
		"open start":     {Term{End: "2026-12-01"}, "invalid"},
		"unbounded":      {Term{}, "invalid"},
		"not a date":     {Term{Start: "2026-04-01", End: "2026-13-01"}, "invalid"},
		"past validity":  {Term{Start: "2026-04-01", End: "2027-02-01"}, "rejected"},
		"before":         {Term{Start: "2025-12-01", End: "2026-06-01"}, "rejected"},
	} {
		a := monthly("t-"+name[:3], "c1", "fee-1", "2026-04-01", "2026-05-01", "1")
		a.Lifetime = 0
		if _, err := r.RecordExternal("ws", a, "erp-order-1", c.term, "clerk-1"); kind(err) != c.want {
			t.Fatalf("%s: %v", name, err)
		}
	}
	source := external(usage("x-src", "c1", "line-1", "1", "1"))
	if _, err := r.RecordExternal("ws", Application{ID: source.ID, Scope: source.Scope, Start: source.Start, End: source.End, Mode: ModeSource, Source: source.Source,
		CapQuantity: source.CapQuantity, CapAmount: source.CapAmount, Quantity: "1", Amount: "1", Currency: "USD", Calculation: "calc-1"}, "erp-order-1",
		Term{Start: "2026-03-01", End: "2026-04-01"}, "clerk-1"); kind(err) != "invalid" {
		t.Fatalf("a term in source mode: %v", err)
	}
	withTerm := monthly("p-term", "c1", "fee-1", "2026-04-01", "2026-05-01", "1")
	withTerm.Term = Term{Start: "2026-04-01", End: "2026-05-01"}
	if _, err := r.Reserve("ws", withTerm, "runner-1"); kind(err) != "invalid" {
		t.Fatalf("a platform application has no term: %v", err)
	}
	inTerm := withTerm
	inTerm.Lifetime = 0
	if _, err := r.RecordExternal("ws", inTerm, "erp-order-1", withTerm.Term, "clerk-1"); kind(err) != "invalid" {
		t.Fatalf("the term is given apart from the application: %v", err)
	}
	termed := external(monthly("x", "c1", "fee-1", "2026-03-01", "2026-04-01", "1"))
	base := []string{applicationLabel, "ws", "x", "c1", "fee", "fee-1", "2026-03-01", "2026-04-01", ModeInterval, "", "", "", "1", "1", "USD", "calc-1", "", "", ""}
	if applicationDigest("ws", termed) != printed(append(append([]string{}, base...), "", "", OriginExternal, "erp-order-1", "", "2026-03-01", "2026-04-01")...) {
		t.Fatal("the term prints after the external fields")
	}
}
