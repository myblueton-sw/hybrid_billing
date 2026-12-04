package fx

import (
	"strings"
	"testing"
	"time"
)

func calendarInput(revision int) CalendarInput {
	return CalendarInput{Revision: revision, From: "2026-01-01", To: "2026-12-31", Weekend: []int{0, 6}, Holidays: []string{"2026-11-09"}, Evidence: "gazette-1", Author: "clerk"}
}

func recordCalendar(t testing.TB, r *Registry, id string, in CalendarInput, approvers ...string) {
	t.Helper()
	if _, err := r.RecordCalendarRevision("ws", id, in); err != nil {
		t.Fatalf("calendar %s r%d: %v", id, in.Revision, err)
	}
	if len(approvers) > 0 {
		if _, err := r.RecordCalendarApproval("ws", id, in.Revision, approvers, "ok"); err != nil {
			t.Fatalf("calendar approval %s r%d: %v", id, in.Revision, err)
		}
	}
}

func daysOf(from string, count int) []string {
	day, _ := parseDate(from)
	out := []string{}
	for index := 0; index < count; index++ {
		out = append(out, dateText(day.AddDate(0, 0, index)))
	}
	return out
}

func TestRecordCalendarRevision(t *testing.T) {
	r, clock := open(t)
	good := calendarInput(1)
	view, err := r.RecordCalendarRevision("ws", "kr", good)
	if err != nil || view.State != VersionAwaiting || !view.RecordedAt.Equal(setup) || view.Approval != nil || view.From != "2026-01-01" || len(view.Holidays) != 1 {
		t.Fatalf("recorded: %v %+v", err, view)
	}
	view.Weekend[0], view.Holidays[0] = 3, "2026-11-10"
	clock.set(start.Add(time.Hour))
	if again, err := r.RecordCalendarRevision("ws", "kr", good); err != nil || !again.RecordedAt.Equal(setup) || again.Weekend[0] != 0 || again.Holidays[0] != "2026-11-09" {
		t.Fatalf("an identical repeat writes nothing and a view is a copy: %v %+v", err, again)
	}
	change := func(apply func(*CalendarInput)) CalendarInput {
		in := good
		in.Weekend = append([]int{}, good.Weekend...)
		in.Holidays = append([]string{}, good.Holidays...)
		apply(&in)
		return in
	}
	cases := []struct {
		name      string
		workspace string
		id        string
		in        CalendarInput
		want      string
	}{
		{"holidays beyond the limit before the form", "", "", change(func(c *CalendarInput) { c.Holidays = daysOf("2026-02-01", 11) }), "limit"},
		{"workspace", "", "kr", good, "invalid"},
		{"id", "ws", "k r", good, "invalid"},
		{"revision zero", "ws", "kr", change(func(c *CalendarInput) { c.Revision = 0 }), "invalid"},
		{"revision beyond the limit", "ws", "kr", change(func(c *CalendarInput) { c.Revision = 4 }), "invalid"},
		{"from", "ws", "kr", change(func(c *CalendarInput) { c.From = "2026-02-30" }), "invalid"},
		{"to", "ws", "kr", change(func(c *CalendarInput) { c.To = "2026-12-32" }), "invalid"},
		{"from after to", "ws", "kr", change(func(c *CalendarInput) { c.From, c.To, c.Holidays = "2026-12-31", "2026-12-30", nil }), "invalid"},
		{"a span of 3,661 days", "ws", "kr", change(func(c *CalendarInput) { c.From, c.To, c.Holidays = "2020-01-01", "2030-01-09", nil }), "invalid"},
		{"seven weekend days", "ws", "kr", change(func(c *CalendarInput) { c.Weekend = []int{0, 1, 2, 3, 4, 5, 6} }), "invalid"},
		{"a weekend day above six", "ws", "kr", change(func(c *CalendarInput) { c.Weekend = []int{0, 7} }), "invalid"},
		{"a weekend day below zero", "ws", "kr", change(func(c *CalendarInput) { c.Weekend = []int{-1, 6} }), "invalid"},
		{"weekend days descending", "ws", "kr", change(func(c *CalendarInput) { c.Weekend = []int{6, 0} }), "invalid"},
		{"a weekend day twice", "ws", "kr", change(func(c *CalendarInput) { c.Weekend = []int{0, 0} }), "invalid"},
		{"holidays descending", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = []string{"2026-11-09", "2026-10-09"} }), "invalid"},
		{"a holiday twice", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = []string{"2026-11-09", "2026-11-09"} }), "invalid"},
		{"a holiday before from", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = []string{"2025-12-31"} }), "invalid"},
		{"a holiday after to", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = []string{"2027-01-01"} }), "invalid"},
		{"a holiday not a date", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = []string{"2026-11-31"} }), "invalid"},
		{"evidence", "ws", "kr", change(func(c *CalendarInput) { c.Evidence = "" }), "invalid"},
		{"author", "ws", "kr", change(func(c *CalendarInput) { c.Author = "a b" }), "invalid"},
		{"form before the lookup", "ws", "new", change(func(c *CalendarInput) { c.Revision, c.Evidence = 2, "" }), "invalid"},
		{"a new calendar not at one", "ws", "new", change(func(c *CalendarInput) { c.Revision = 2 }), "not_found"},
		{"another workspace", "other", "kr", change(func(c *CalendarInput) { c.Revision = 2 }), "not_found"},
		{"another weekend", "ws", "kr", change(func(c *CalendarInput) { c.Weekend = []int{0} }), "conflict"},
		{"another holiday", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = []string{"2026-11-10"} }), "conflict"},
		{"no holiday", "ws", "kr", change(func(c *CalendarInput) { c.Holidays = nil }), "conflict"},
		{"another range", "ws", "kr", change(func(c *CalendarInput) { c.From = "2026-01-02" }), "conflict"},
		{"another end", "ws", "kr", change(func(c *CalendarInput) { c.To = "2026-12-30" }), "conflict"},
		{"another evidence", "ws", "kr", change(func(c *CalendarInput) { c.Evidence = "gazette-2" }), "conflict"},
		{"another author", "ws", "kr", change(func(c *CalendarInput) { c.Author = "other" }), "conflict"},
		{"a gap", "ws", "kr", change(func(c *CalendarInput) { c.Revision = 3 }), "rejected"},
	}
	for _, c := range cases {
		if _, err := r.RecordCalendarRevision(c.workspace, c.id, c.in); kind(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if view, _ := r.Calendar("ws", "kr"); len(view.Revisions) != 1 {
		t.Fatalf("a refusal wrote: %+v", view)
	}
	bounds := []struct {
		name string
		in   CalendarInput
		want string
	}{
		{"a span of 3,660 days", change(func(c *CalendarInput) { c.From, c.To, c.Holidays = "2020-01-01", "2030-01-08", nil }), "ok"},
		{"one day", change(func(c *CalendarInput) { c.From, c.To, c.Holidays = "2026-11-09", "2026-11-09", []string{"2026-11-09"} }), "ok"},
		{"no weekend", change(func(c *CalendarInput) { c.Weekend = nil }), "ok"},
		{"six weekend days", change(func(c *CalendarInput) { c.Weekend = []int{0, 1, 2, 3, 4, 5} }), "ok"},
		{"holidays at from and to and at the limit", change(func(c *CalendarInput) {
			c.Holidays = append(append([]string{"2026-01-01"}, daysOf("2026-03-01", 8)...), "2026-12-31")
		}), "ok"},
	}
	roomy := testLimits()
	roomy.Calendars = 10
	b, _ := NewRegistry(testProfile(t), roomy, clock.read)
	for index, c := range bounds {
		if _, err := b.RecordCalendarRevision("ws", "b"+string(rune('a'+index)), c.in); kind(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	for revision := 2; revision <= 3; revision++ {
		if _, err := r.RecordCalendarRevision("ws", "kr", change(func(c *CalendarInput) { c.Revision = revision })); err != nil {
			t.Fatalf("revision %d: %v", revision, err)
		}
	}
	for _, id := range []string{"c2", "c3"} {
		if _, err := r.RecordCalendarRevision("ws", id, good); err != nil {
			t.Fatalf("calendar %s: %v", id, err)
		}
	}
	if _, err := r.RecordCalendarRevision("ws", "kr", change(func(c *CalendarInput) { c.Revision = 4 })); kind(err) != "invalid" {
		t.Fatalf("a revision beyond the limit of revisions: %v", err)
	}
	if _, err := r.RecordCalendarRevision("ws", "full", good); kind(err) != "limit" {
		t.Fatalf("a calendar beyond the limit of calendars: %v", err)
	}
	if _, err := r.RecordCalendarRevision("ws", "kr", good); err != nil {
		t.Fatalf("a repeat in a full workspace: %v", err)
	}
	if _, err := r.RecordCalendarRevision("ws2", "full", good); err != nil {
		t.Fatalf("another workspace has its own room: %v", err)
	}
	top := testLimits()
	top.Holidays = 1000
	wide, _ := NewRegistry(testProfile(t), top, clock.read)
	many := change(func(c *CalendarInput) {
		c.From, c.To, c.Holidays = "2026-01-01", "2028-12-31", daysOf("2026-01-01", 1000)
	})
	if _, err := wide.RecordCalendarRevision("ws", "many", many); err != nil {
		t.Fatalf("1,000 holidays: %v", err)
	}
	many.Holidays = daysOf("2026-01-01", 1001)
	if _, err := wide.RecordCalendarRevision("ws", "more", many); kind(err) != "limit" {
		t.Fatalf("1,001 holidays: %v", err)
	}
}

func TestRecordCalendarApproval(t *testing.T) {
	r, clock := open(t)
	recordCalendar(t, r, "kr", calendarInput(1))
	recordCalendar(t, r, "kr", calendarInput(2))
	cases := []struct {
		name      string
		workspace string
		id        string
		revision  int
		approvers []string
		reference string
		want      string
	}{
		{"workspace", "", "kr", 1, []string{"boss"}, "ok", "invalid"},
		{"id", "ws", "", 1, []string{"boss"}, "ok", "invalid"},
		{"revision zero", "ws", "kr", 0, []string{"boss"}, "ok", "invalid"},
		{"revision beyond the limit", "ws", "kr", 4, []string{"boss"}, "ok", "invalid"},
		{"no approver", "ws", "kr", 1, nil, "ok", "invalid"},
		{"four approvers", "ws", "kr", 1, []string{"a", "b", "c", "d"}, "ok", "invalid"},
		{"an approver twice", "ws", "kr", 1, []string{"a", "b", "a"}, "ok", "invalid"},
		{"an approver form", "ws", "kr", 1, []string{"a", ""}, "ok", "invalid"},
		{"reference", "ws", "kr", 1, []string{"boss"}, "o k", "invalid"},
		{"form before the lookup", "ws", "none", 1, nil, "ok", "invalid"},
		{"a missing calendar", "ws", "none", 1, []string{"boss"}, "ok", "not_found"},
		{"a missing revision", "ws", "kr", 3, []string{"boss"}, "ok", "not_found"},
		{"another workspace", "other", "kr", 1, []string{"boss"}, "ok", "not_found"},
		{"the author", "ws", "kr", 2, []string{"clerk"}, "ok", "rejected"},
		{"the author among three", "ws", "kr", 2, []string{"boss", "auditor", "clerk"}, "ok", "rejected"},
		{"a revision that is no longer the highest", "ws", "kr", 1, []string{"boss"}, "ok", "rejected"},
	}
	for _, c := range cases {
		if _, err := r.RecordCalendarApproval(c.workspace, c.id, c.revision, c.approvers, c.reference); kind(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	if view, _ := r.Calendar("ws", "kr"); view.Revisions[0].Approval != nil || view.Revisions[1].State != VersionAwaiting || view.Revisions[1].Approval != nil {
		t.Fatalf("a refusal approved: %+v", view.Revisions)
	}
	approvers := []string{"boss", "auditor", "cfo"}
	view, err := r.RecordCalendarApproval("ws", "kr", 2, approvers, "ok")
	if err != nil || view.State != VersionApproved || view.Approval == nil || len(view.Approval.Approvers) != 3 || !view.Approval.At.Equal(setup) || view.Approval.Reference != "ok" {
		t.Fatalf("three approvers: %v %+v", err, view)
	}
	approvers[0] = "changed"
	view.Approval.Approvers[1] = "changed"
	clock.set(start.Add(time.Hour))
	again, err := r.RecordCalendarApproval("ws", "kr", 2, []string{"boss", "auditor", "cfo"}, "ok")
	if err != nil || again.Approval.Approvers[0] != "boss" || again.Approval.Approvers[1] != "auditor" || !again.Approval.At.Equal(setup) {
		t.Fatalf("an identical repeat writes nothing and keeps its own copy: %v %+v", err, again)
	}
	for name, c := range map[string]struct {
		approvers []string
		reference string
	}{
		"another order":     {[]string{"auditor", "boss", "cfo"}, "ok"},
		"fewer approvers":   {[]string{"boss", "auditor"}, "ok"},
		"another reference": {[]string{"boss", "auditor", "cfo"}, "ok-2"},
		"the author":        {[]string{"clerk"}, "ok"},
	} {
		if _, err := r.RecordCalendarApproval("ws", "kr", 2, c.approvers, c.reference); kind(err) != "conflict" {
			t.Errorf("%s after an approval: %v", name, err)
		}
	}
	recordCalendar(t, r, "kr", calendarInput(3))
	if view, err := r.RecordCalendarApproval("ws", "kr", 3, []string{"boss"}, "ok"); err != nil || view.State != VersionApproved || len(view.Approval.Approvers) != 1 {
		t.Fatalf("one approver: %v %+v", err, view)
	}
}

func TestCalendarRead(t *testing.T) {
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	recordCalendar(t, r, "kr", calendarInput(2))
	view, err := r.Calendar("ws", "kr")
	if err != nil || view.ID != "kr" || len(view.Revisions) != 2 || view.Revisions[0].State != VersionApproved || view.Revisions[1].State != VersionAwaiting {
		t.Fatalf("read: %v %+v", err, view)
	}
	view.Revisions[0].Approval.Approvers[0] = "changed"
	view.Revisions[0].Holidays[0] = "changed"
	if again, _ := r.Calendar("ws", "kr"); again.Revisions[0].Approval.Approvers[0] != "boss" || again.Revisions[0].Holidays[0] != "2026-11-09" {
		t.Fatal("a read shares its slices")
	}
	secret := "secret-name"
	for _, c := range []struct {
		workspace, id, want string
	}{{"", "kr", "invalid"}, {"ws", "", "invalid"}, {"ws", "none", "not_found"}, {"other", "kr", "not_found"}, {secret, secret, "not_found"}} {
		_, err := r.Calendar(c.workspace, c.id)
		if kind(err) != c.want || strings.Contains(err.Error(), secret) {
			t.Errorf("read %v: %v", c, err)
		}
	}
}

func TestPolicyVersionsNameACalendar(t *testing.T) {
	r, _ := open(t)
	recordCalendar(t, r, "kr", calendarInput(1), "boss")
	if _, err := r.RecordCalendarRevision("other", "elsewhere", calendarInput(1)); err != nil {
		t.Fatal(err)
	}
	business := func(apply func(*VersionInput)) VersionInput {
		v := dated(1, "2026-01-01", ConstructionDirect)
		v.Rule, v.MaxDays, v.Calendar = RulePreviousBusinessDay, 3, "kr"
		apply(&v)
		return v
	}
	averaged := func(apply func(*VersionInput)) VersionInput {
		v := pricing(VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodMonthlyAverage, RateSource: "bank", Series: "deal",
			Construction: ConstructionDirect, Month: MonthPrevious, Averaging: AveragingBusinessDays, Calendar: "kr"})
		apply(&v)
		return v
	}
	fixed := pricing(VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodFixed, Construction: ConstructionDirect, Unit: 1, Value: "1300", Evidence: "doc", Calendar: "kr"})
	cases := []struct {
		name  string
		level string
		in    VersionInput
		want  string
	}{
		{"business days at one day", LevelContract, business(func(v *VersionInput) { v.MaxDays = 1 }), "ok"},
		{"business days at 31 days", LevelContract, business(func(v *VersionInput) { v.MaxDays = 31 }), "ok"},
		{"business days at zero days", LevelContract, business(func(v *VersionInput) { v.MaxDays = 0 }), "invalid"},
		{"business days at 32 days", LevelContract, business(func(v *VersionInput) { v.MaxDays = 32 }), "invalid"},
		{"business days without a calendar", LevelContract, business(func(v *VersionInput) { v.Calendar = "" }), "invalid"},
		{"a calendar not an identifier", LevelContract, business(func(v *VersionInput) { v.Calendar = "k r" }), "invalid"},
		{"hold with a calendar", LevelContract, business(func(v *VersionInput) { v.Rule, v.MaxDays = RuleHold, 0 }), "invalid"},
		{"recorded days with a calendar", LevelContract, business(func(v *VersionInput) { v.Rule = RulePreviousRecorded }), "invalid"},
		{"a business average", LevelContract, averaged(func(v *VersionInput) {}), "ok"},
		{"a business average with least days", LevelContract, averaged(func(v *VersionInput) { v.LeastDays = 1 }), "invalid"},
		{"a business average without a calendar", LevelContract, averaged(func(v *VersionInput) { v.Calendar = "" }), "invalid"},
		{"a recorded average with a calendar", LevelContract, averaged(func(v *VersionInput) { v.Averaging, v.LeastDays = Averaging, 1 }), "invalid"},
		{"a recorded average without least days", LevelContract, averaged(func(v *VersionInput) { v.Averaging, v.Calendar = Averaging, "" }), "invalid"},
		{"a fixed rate with a calendar", LevelContract, fixed, "invalid"},
		{"ended with a calendar", LevelContract, VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodEnded, Calendar: "kr"}, "invalid"},
		{"default allowed with a calendar", LevelContract, VersionInput{Version: 1, Effective: "2026-01-01", Author: "author", Method: MethodDefaultAllowed, Calendar: "kr"}, "invalid"},
		{"a missing calendar", LevelContract, business(func(v *VersionInput) { v.Calendar = "none" }), "not_found"},
		{"another workspace's calendar", LevelContract, business(func(v *VersionInput) { v.Calendar = "elsewhere" }), "not_found"},
		{"form before the lookup", LevelContract, business(func(v *VersionInput) { v.Calendar, v.MaxDays = "none", 0 }), "invalid"},
	}
	for index, c := range cases {
		id := "p" + string(rune('a'+index))
		if _, err := r.RecordPolicyVersion("ws", id, attrs(c.level, "con-"+id, "USD", "KRW"), c.in); kind(err) != c.want {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	view, err := r.Policy("ws", "pa")
	if err != nil || view.Versions[0].Calendar != "kr" {
		t.Fatalf("a version keeps its calendar: %v %+v", err, view)
	}
	if _, err := r.RecordPolicyVersion("ws", "pa", attrs(LevelContract, "con-pa", "USD", "KRW"), business(func(v *VersionInput) { v.MaxDays = 1 })); err != nil {
		t.Fatalf("a repeat: %v", err)
	}
	if _, err := r.RecordPolicyVersion("ws", "pa", attrs(LevelContract, "con-pa", "USD", "KRW"), business(func(v *VersionInput) { v.MaxDays = 2 })); kind(err) != "conflict" {
		t.Fatalf("another number of days: %v", err)
	}
}
