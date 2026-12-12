package closing

import "testing"

func TestSelfApprovalRecordsPolicyOffAndKeepsTheSecondPersonPath(t *testing.T) {
	f := open(t, testLimits())
	must(f.r.ProposeCalendar("ws", seoul(), human("planner")))
	expect(t, "form", second(f.r.SelfApproveCalendar("ws", "kr", 0, human("planner"))), "invalid")
	expect(t, "workspace", second(f.r.SelfApproveCalendar("", "kr", 1, human("planner"))), "invalid")
	expect(t, "actor", second(f.r.SelfApproveCalendar("ws", "kr", 1, Actor{ID: "planner"})), "invalid")
	expect(t, "assistant", second(f.r.SelfApproveCalendar("ws", "kr", 1, assistant("planner"))), RefusalAINotAllowed)
	expect(t, "system", second(f.r.SelfApproveCalendar("ws", "kr", 1, system("planner"))), RefusalNotHuman)
	expect(t, "unknown revision", second(f.r.SelfApproveCalendar("ws", "kr", 2, human("planner"))), "not_found")
	expect(t, "unknown workspace", second(f.r.SelfApproveCalendar("ws9", "kr", 1, human("planner"))), "not_found")
	expect(t, "not the proposer", second(f.r.SelfApproveCalendar("ws", "kr", 1, human("lead"))), RefusalNotRequester)
	v := must(f.r.SelfApproveCalendar("ws", "kr", 1, human("planner")))
	if v.State != StateActive || v.Approver != "planner" || v.Approval != ApprovalPolicyOff {
		t.Fatalf("%+v", v)
	}
	if again := must(f.r.SelfApproveCalendar("ws", "kr", 1, human("planner"))); again.Approver != "planner" || again.Approval != ApprovalPolicyOff {
		t.Fatalf("repeat %+v", again)
	}
	if repeat := must(f.r.ApproveCalendar("ws", "kr", 1, human("planner"))); repeat.Approval != ApprovalPolicyOff {
		t.Fatalf("approver repeat %+v", repeat)
	}
	expect(t, "other person after self approval", second(f.r.ApproveCalendar("ws", "kr", 1, human("lead"))), "conflict")
	c := seoul()
	c.ID = "us"
	must(f.r.ProposeCalendar("ws", c, human("planner")))
	w := must(f.r.ApproveCalendar("ws", "us", 1, human("lead")))
	if w.Approval != ApprovalSecondPerson {
		t.Fatalf("%+v", w)
	}
	expect(t, "self approval of a second-person calendar", second(f.r.SelfApproveCalendar("ws", "us", 1, human("lead"))), "conflict")
}

func TestCalendarAndCycleListsAreSortedCopiesPerWorkspace(t *testing.T) {
	f := open(t, testLimits())
	if list, err := f.r.Calendars("ws"); err != nil || list != nil {
		t.Fatal(list, err)
	}
	if ids, err := f.r.Cycles("ws"); err != nil || ids != nil {
		t.Fatal(ids, err)
	}
	expect(t, "calendar workspace", second(f.r.Calendars("")), "invalid")
	expect(t, "cycle workspace", second(f.r.Cycles("")), "invalid")
	f.cycle(t, "b")
	must(f.r.OpenCycle("ws", Cycle{ID: "a", Period: "2026-10", Calendar: "kr", Revision: 1, Stages: stages()}, human("planner")))
	c := seoul()
	c.ID = "aa"
	must(f.r.ProposeCalendar("ws", c, human("planner")))
	list := must(f.r.Calendars("ws"))
	if len(list) != 2 || list[0].Calendar.ID != "aa" || list[0].State != StateProposed || list[1].Calendar.ID != "kr" || list[1].State != StateActive {
		t.Fatalf("%+v", list)
	}
	list[1].Calendar.Holidays[0] = "changed"
	if must(f.r.Calendars("ws"))[1].Calendar.Holidays[0] == "changed" {
		t.Fatal("aliased holidays")
	}
	if ids := must(f.r.Cycles("ws")); len(ids) != 2 || ids[0] != "a" || ids[1] != "b" {
		t.Fatal(ids)
	}
	if ids := must(f.r.Cycles("ws2")); ids != nil {
		t.Fatal(ids)
	}
}
