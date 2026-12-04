package formula

import (
	"strings"
	"testing"
	"time"
)

func TestAnApprovalIsJudgedBeforeItIsRecorded(t *testing.T) {
	r, _ := open(t)
	subject := impacted(t, r, 1, "2")
	cases := map[string]func(*Approval){
		"request":            func(a *Approval) { a.Request = "" },
		"request digest":     func(a *Approval) { a.RequestDigest = "abc" },
		"policy":             func(a *Approval) { a.Policy = "p/1" },
		"requester":          func(a *Approval) { a.Requester = "" },
		"subject":            func(a *Approval) { a.Subject = strings.ToUpper(subject) },
		"no approver":        func(a *Approval) { a.Approvers = nil },
		"four approvers":     func(a *Approval) { a.Approvers = []string{"a", "b", "c", "d"} },
		"an approver twice":  func(a *Approval) { a.Approvers = []string{"a", "a"} },
		"an approver's form": func(a *Approval) { a.Approvers = []string{"a", ""} },
		"no amount":          func(a *Approval) { a.Amount = "" },
		"a zero amount":      func(a *Approval) { a.Amount = "0" },
		"a negative amount":  func(a *Approval) { a.Amount = "-1" },
		"an amount unread":   func(a *Approval) { a.Amount = "1,000" },
		"an amount beyond":   func(a *Approval) { a.Amount = "1.0000001" },
	}
	for name, change := range cases {
		approval := grant("approver", "ref-1", subject)
		change(&approval)
		if _, err := r.RecordApproval("ws", "set", 1, approval); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, request := range map[string][3]string{
		"workspace": {"", "set", "invalid"}, "set": {"ws", "s et", "invalid"},
		"unknown set": {"ws", "none", "not_found"}, "another workspace": {"other", "set", "not_found"},
	} {
		if _, err := r.RecordApproval(request[0], request[1], 1, grant("approver", "ref-1", subject)); kind(err) != request[2] {
			t.Errorf("%s: %v", name, err)
		}
	}
	rejected := map[string]func(*Approval){
		"another subject":           func(a *Approval) { a.Subject = digestA },
		"another requester":         func(a *Approval) { a.Requester = "someone" },
		"the author approves":       func(a *Approval) { a.Approvers = []string{"author"} },
		"the requester approves":    func(a *Approval) { a.Approvers = []string{"approver", "requester"} },
		"the author among three":    func(a *Approval) { a.Approvers = []string{"approver", "second", "author"} },
		"the requester is approver": func(a *Approval) { a.Requester, a.Approvers = "approver", []string{"approver"} },
	}
	for name, change := range rejected {
		approval := grant("approver", "ref-1", subject)
		change(&approval)
		if _, err := r.RecordApproval("ws", "set", 1, approval); kind(err) != "rejected" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := state(t, r, 1); got != "impact_recorded" {
		t.Fatalf("a refusal wrote: %s", got)
	}
	unclean := map[string]Impact{"a sample": counted(0, 4, 0, 0), "a subject without value": counted(0, 4, 1, 0), "a subject that failed": counted(0, 4, 0, 1), "nothing changed": counted(0, 0, 0, 0)}
	sample := unclean["a sample"]
	sample.Coverage = CoverageSample
	unclean["a sample"] = sample
	number := 2
	for name, impact := range unclean {
		checked(t, r, number, "3")
		recorded, err := r.RecordImpact("ws", "set", number, "worker", impact)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, err = r.RecordApproval("ws", "set", number, grant("approver", "ref-1", recorded.Impact.Subject))
		want := "rejected"
		if name == "nothing changed" {
			want = "ok"
		}
		if kind(err) != want {
			t.Errorf("%s: %v", name, err)
		}
		number++
	}
}

func TestAnApprovalIsRecordedWithEveryApprover(t *testing.T) {
	r, clock := open(t)
	subject := impacted(t, r, 1, "2")
	approval := grant("approver", "ref-1", subject)
	approval.Approvers = []string{"approver", "second", "third"}
	clock.add(time.Minute)
	view, err := r.RecordApproval("ws", "set", 1, approval)
	if err != nil || view.State != "approval_recorded" || !view.Current {
		t.Fatalf("%v %+v", err, view)
	}
	recorded := view.Impact.Approval
	if !sameApproval(*recorded, approval) || !recorded.At.Equal(start.Add(time.Minute)) || recorded.Amount != "1000" || recorded.Policy != "policy-1" {
		t.Fatalf("%+v", recorded)
	}
	approval.Approvers[0] = "changed"
	recorded.Approvers[1] = "changed"
	if now, _ := r.Revision("ws", "set", 1); strings.Join(now.Impact.Approval.Approvers, " ") != "approver second third" {
		t.Fatalf("the registry shares its approvers: %v", now.Impact.Approval.Approvers)
	}
	approval.Approvers[0] = "approver"
	before, _ := r.Active("ws", "set")
	clock.add(time.Minute)
	if again, err := r.RecordApproval("ws", "set", 1, approval); err != nil || !again.Impact.Approval.At.Equal(start.Add(time.Minute)) {
		t.Fatalf("an identical repeat: %v", err)
	}
	if after, _ := r.Active("ws", "set"); after.Sequence != before.Sequence {
		t.Fatal("a repeat wrote")
	}
	others := map[string]func(*Approval){
		"request":         func(a *Approval) { a.Request = "ref-2" },
		"request digest":  func(a *Approval) { a.RequestDigest = digestB },
		"policy":          func(a *Approval) { a.Policy = "policy-2" },
		"requester":       func(a *Approval) { a.Requester = "someone" },
		"approvers":       func(a *Approval) { a.Approvers = []string{"approver", "second"} },
		"approver order":  func(a *Approval) { a.Approvers = []string{"second", "approver", "third"} },
		"subject":         func(a *Approval) { a.Subject = digestA },
		"amount":          func(a *Approval) { a.Amount = "1000.5" },
		"an equal amount": func(a *Approval) { a.Amount = "1000.0" },
	}
	for name, change := range others {
		other := grant("approver", "ref-1", subject)
		other.Approvers = []string{"approver", "second", "third"}
		change(&other)
		if _, err := r.RecordApproval("ws", "set", 1, other); kind(err) != "conflict" {
			t.Errorf("another %s: %v", name, err)
		}
	}
}

func TestResetApproval(t *testing.T) {
	r, clock := open(t)
	approved(t, r, 1, "2")
	before, _ := r.Revision("ws", "set", 1)
	sequence, _ := r.Active("ws", "set")
	for name, request := range map[string][4]string{
		"workspace": {"", "set", "server", "invalid"}, "actor": {"ws", "set", "", "invalid"},
		"unknown set": {"ws", "none", "server", "not_found"}, "another workspace": {"other", "set", "server", "not_found"},
	} {
		if _, err := r.ResetApproval(request[0], request[1], 1, request[2]); kind(err) != request[3] {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.ResetApproval("ws", "set", 2, "server"); kind(err) != "not_found" {
		t.Fatal("unknown revision")
	}
	clock.add(time.Minute)
	view, err := r.ResetApproval("ws", "set", 1, "server")
	if err != nil || view.State != "impact_recorded" || view.Impact.Approval != nil || view.Impact.Subject != before.Impact.Subject ||
		!sameImpact(view.Impact.Impact, before.Impact.Impact) || len(view.History) != 1 {
		t.Fatalf("%v %+v", err, view)
	}
	moved := view.History[0]
	if moved.ResetBy != "server" || !moved.ResetAt.Equal(start.Add(time.Minute)) || moved.Approval == nil || !sameApproval(*moved.Approval, *before.Impact.Approval) ||
		moved.Impact.Differences != nil || moved.Subject != before.Impact.Subject || moved.Impact.Changed != 4 {
		t.Fatalf("the history entry: %+v", moved)
	}
	if after, _ := r.Active("ws", "set"); after.Sequence != sequence.Sequence+1 {
		t.Fatal("a reset is one write")
	}
	if _, err := r.ResetApproval("ws", "set", 1, "server"); kind(err) != "rejected" {
		t.Fatalf("a second reset: %v", err)
	}
	if _, err := r.RecordApproval("ws", "set", 1, grant("second", "ref-2", view.Impact.Subject)); err != nil {
		t.Fatalf("a new approval of the same impact: %v", err)
	}
	if _, err := r.ResetApproval("ws", "set", 1, "server"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordApproval("ws", "set", 1, grant("third", "ref-3", view.Impact.Subject)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ResetApproval("ws", "set", 1, "server"); kind(err) != "limit" {
		t.Fatalf("a full history: %v", err)
	}
	if now, _ := r.Revision("ws", "set", 1); now.State != "approval_recorded" || len(now.History) != 2 {
		t.Fatalf("a refused reset wrote: %+v", now)
	}
}

func TestResetApprovalFromEveryState(t *testing.T) {
	reach := map[string]func(testing.TB, *Registry){
		"draft":   func(t testing.TB, r *Registry) { drafted(t, r, 1, "2") },
		"checked": func(t testing.TB, r *Registry) { checked(t, r, 1, "2") },
		"check_failed": func(t testing.TB, r *Registry) {
			r.Draft("ws", "set", 1, "author", setOf(nil, fm("f", usd, ref("f"))))
			r.RunCheck("ws", "set", 1, "checker")
		},
		"impact_recorded":   func(t testing.TB, r *Registry) { impacted(t, r, 1, "2") },
		"approval_recorded": func(t testing.TB, r *Registry) { approved(t, r, 1, "2") },
		"approval_recorded of a past epoch": func(t testing.TB, r *Registry) {
			approved(t, r, 1, "2")
			activated(t, r, 2, "3")
		},
		"active": func(t testing.TB, r *Registry) { activated(t, r, 1, "2") },
		"superseded": func(t testing.TB, r *Registry) {
			activated(t, r, 1, "2")
			activated(t, r, 2, "3")
		},
		"withdrawn": func(t testing.TB, r *Registry) {
			approved(t, r, 1, "2")
			r.Withdraw("ws", "set", 1, "withdrawer", "mistake")
		},
	}
	for name, make := range reach {
		r, _ := open(t)
		make(t, r)
		want := "rejected"
		if name == "approval_recorded" {
			want = "ok"
		}
		if _, err := r.ResetApproval("ws", "set", 1, "server"); kind(err) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestActivationRecordsItsActorAndEffectiveDate(t *testing.T) {
	r, clock := open(t)
	approved(t, r, 1, "2")
	clock.set(start.Add(10 * time.Hour).In(time.FixedZone("KST", 9*3600)))
	tomorrow := today.AddDate(0, 0, 1)
	for name, effective := range map[string]time.Time{
		"yesterday":           today.AddDate(0, 0, -1),
		"not at midnight":     today.Add(time.Hour),
		"midnight elsewhere":  time.Date(2026, 11, 14, 0, 0, 0, 0, time.FixedZone("KST", 9*3600)),
		"UTC midnight in KST": tomorrow.In(time.FixedZone("KST", 9*3600)),
		"beyond 3,660 days":   today.AddDate(0, 0, maxAheadDays+1),
		"the zero time":       {},
		"a second past today": today.Add(time.Second),
	} {
		if _, err := r.Activate("ws", "set", 1, "activator", effective); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := r.Activate("ws", "set", 1, "author", today); kind(err) != "rejected" {
		t.Fatalf("the author activates: %v", err)
	}
	if _, err := r.Activate("ws", "set", 1, "", today); kind(err) != "invalid" {
		t.Fatal("actor")
	}
	if state(t, r, 1) != "approval_recorded" {
		t.Fatal("a refusal wrote")
	}
	view, err := r.Activate("ws", "set", 1, "activator", tomorrow.AddDate(0, 0, maxAheadDays-1))
	if err != nil || view.ActivatedBy != "activator" || !view.EffectiveFrom.Equal(today.AddDate(0, 0, maxAheadDays)) || view.State != "active" {
		t.Fatalf("at the far bound: %v %+v", err, view)
	}
	before, _ := r.Active("ws", "set")
	if _, err := r.Activate("ws", "set", 1, "activator", today.AddDate(0, 0, maxAheadDays)); err != nil {
		t.Fatalf("an identical repeat: %v", err)
	}
	if after, _ := r.Active("ws", "set"); after != before {
		t.Fatal("a repeat wrote")
	}
	for name, request := range map[string]time.Time{"another actor": today.AddDate(0, 0, maxAheadDays), "another date": today} {
		actor := "activator"
		if name == "another actor" {
			actor = "second"
		}
		if _, err := r.Activate("ws", "set", 1, actor, request); kind(err) != "conflict" {
			t.Errorf("%s: %v", name, err)
		}
	}
	approved(t, r, 2, "3")
	clock.set(today.Add(24*time.Hour - time.Nanosecond))
	second, err := r.Activate("ws", "set", 2, "activator", today)
	if err != nil || !second.EffectiveFrom.Equal(today) {
		t.Fatalf("today at the last instant of the day: %v", err)
	}
	first, _ := r.Revision("ws", "set", 1)
	if first.State != "superseded" || !first.EffectiveFrom.Equal(today.AddDate(0, 0, maxAheadDays)) || first.ActivatedBy != "activator" {
		t.Fatalf("a superseded revision keeps its activation: %+v", first)
	}
}

func TestWithdrawalRecordsItsActor(t *testing.T) {
	r, _ := open(t)
	activated(t, r, 1, "2")
	if _, err := r.Withdraw("ws", "set", 1, "", "stopped"); kind(err) != "invalid" {
		t.Fatal("actor")
	}
	view, err := r.Withdraw("ws", "set", 1, "operator", "stopped")
	if err != nil || view.WithdrawnBy != "operator" || view.ActivatedBy != "activator" {
		t.Fatalf("%v %+v", err, view)
	}
	if _, err := r.Withdraw("ws", "set", 1, "operator", "stopped"); err != nil {
		t.Fatalf("an identical repeat: %v", err)
	}
	if _, err := r.Withdraw("ws", "set", 1, "someone", "stopped"); kind(err) != "conflict" {
		t.Fatalf("another actor: %v", err)
	}
}
