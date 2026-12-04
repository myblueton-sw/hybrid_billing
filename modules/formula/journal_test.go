package formula

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func pinOp(t *testing.T, name string, op Op, want string) {
	t.Helper()
	data, err := EncodeOp(op)
	if err != nil || string(data) != want {
		t.Errorf("%s: %v\n%s\nwant\n%s", name, err, data, want)
	}
	back, err := DecodeOp(data)
	if err != nil || !sameOps([]Op{back}, []Op{op}) {
		t.Errorf("%s does not decode to itself: %v", name, err)
	}
}

func TestEveryRecordKindIsPinned(t *testing.T) {
	at := time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)
	base := Op{Format: OpFormat, At: at, Workspace: "ws", Set: "set", Revision: 2, Sequence: 7}
	head := `{"format":"formula_op_v1","kind":"%s","at":"2026-12-04T09:30:00Z","workspace":"ws","set":"set","revision":2,"sequence":7`
	with := func(kind string, change func(*Op)) Op {
		op := base
		op.Kind = kind
		change(&op)
		return op
	}
	limits := `"limits":{"variables":6,"formulas":6,"nodes":15,"depth":4,"digits":30,"rows":4,"work":1000},"profile":{"id":"synthetic","revision":"7"}}`
	pinOp(t, "draft", with(OpDraft, func(o *Op) {
		o.Actor, o.Digest, o.Print, o.TextBytes, o.Limits, o.Profile = "author", digestA, "variable a number;\n", 4096, limitsRecord(testLimits()), &ProfileRecord{ID: "synthetic", Revision: "7"}
	}), fmt.Sprintf(head, "draft")+`,"actor":"author","digest":"`+digestA+`","print":"variable a number;\n","text_bytes":4096,`+limits)
	pinOp(t, "check", with(OpCheck, func(o *Op) {
		o.Actor, o.Limits, o.Profile = "checker", limitsRecord(testLimits()), &ProfileRecord{ID: "synthetic", Revision: "7"}
		o.Check = &CheckRecord{State: StateCheckFailed, Findings: 2, FindingsDigest: digestB}
	}), fmt.Sprintf(head, "check")+`,"actor":"checker",`+strings.TrimSuffix(limits, "}")+`,"check":{"state":"check_failed","findings":2,"findings_digest":"`+digestB+`"}}`)
	ops := impactOps(base, counted(3, 1, 1, 0), digestB)
	pinOp(t, "impact", ops[0], fmt.Sprintf(head, "impact")+`,"impact":{"manifest":"m-1","manifest_digest":"`+digestA+`","epoch":3,"coverage":"full","evaluated":10,"changed":1,"without_value":1,"failed":0,"result_digest":"`+digestB+`","currency":"USD","absolute":"1","requester":"requester","parts":1,"subject":"`+digestB+`"}}`)
	pinOp(t, "impact part", ops[1], fmt.Sprintf(head, "impact_part")+`,"part":{"index":1,"differences":[{"subject":"c-1","subject_digest":"`+digestA+`","state":"changed","baseline":"10","new":"11","delta":"1"},{"subject":"w-1","subject_digest":"`+digestA+`","state":"without_value","baseline":"10"}]}}`)
	approval := grant("approver", "ref-1", digestB)
	approval.Approvers = append(approval.Approvers, "second")
	pinOp(t, "approval", with(OpApproval, func(o *Op) { o.Approval = approvalRecord(approval) }),
		fmt.Sprintf(head, "approval")+`,"approval":{"request":"ref-1","request_digest":"`+digestA+`","policy":"policy-1","requester":"requester","approvers":["approver","second"],"subject":"`+digestB+`","amount":"1000"}}`)
	pinOp(t, "approval reset", with(OpApprovalReset, func(o *Op) { o.Actor = "server" }), fmt.Sprintf(head, "approval_reset")+`,"actor":"server"}`)
	pinOp(t, "activate", with(OpActivate, func(o *Op) { o.Actor, o.Effective = "activator", "2026-12-05" }), fmt.Sprintf(head, "activate")+`,"actor":"activator","effective":"2026-12-05"}`)
	pinOp(t, "withdraw", with(OpWithdraw, func(o *Op) { o.Actor, o.Reason = "operator", "stopped" }), fmt.Sprintf(head, "withdraw")+`,"actor":"operator","reason":"stopped"}`)
	pinOp(t, "active withdraw", with(OpWithdraw, func(o *Op) { o.Actor, o.Reason, o.WasActive = "operator", "stopped", true }),
		fmt.Sprintf(head, "withdraw")+`,"actor":"operator","reason":"stopped","was_active":true}`)
	if len(ops) != 2 || len(impactOps(base, counted(0, 0, 0, 0), digestB)) != 1 || len(impactOps(base, counted(0, 2*PartSize, 0, 0), digestB)) != 3 ||
		len(impactOps(base, counted(0, 2*PartSize+1, 0, 0), digestB)) != 4 {
		t.Fatal("parts of 250")
	}
}

func TestTheSubjectAndLimitsEncodingsArePinned(t *testing.T) {
	if got := limitsDigest("synthetic", "7", testLimits()); got != "29f7b21bc327a6de659ec0022f39febf51da04977b031b80f8b677f88124452b" {
		t.Errorf("limits v1: %s", got)
	}
	if got := subjectDigest("ws", "set", 1, digestA, recordedLimits(), counted(0, 2, 1, 1)); got != "29e3de51345971efc594edce338d2ec0d9eb33713633665e922e051a68683287" {
		t.Errorf("subject v2: %s", got)
	}
	if got := findingsDigest(nil); got != "7bb185daf415e30368eb153a2a6ca7f2bfc15c27baf4c5d2a2f39581b0d88c39" {
		t.Errorf("no findings: %s", got)
	}
	if got := findingsDigest([]Finding{{Code: CodeUnknownName, Formula: "price"}, {Code: CodeTooDeep, Formula: "total"}}); got != "6dc1ca267f17ec61095e0c31d0ba58f148f63438a3eb3c1f0256ad04f43661ed" {
		t.Errorf("two findings: %s", got)
	}
}

func TestDecodingRefusesWhatItDoesNotKnow(t *testing.T) {
	good := `{"format":"formula_op_v1","kind":"check","at":"2026-12-04T09:30:00Z","workspace":"ws","set":"set","revision":1,"sequence":2,"actor":"a"}`
	if _, err := DecodeOp([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"an unknown member":      strings.Replace(good, `"actor"`, `"actors"`, 1),
		"an unknown nested":      strings.Replace(good, `"actor":"a"`, `"actor":"a","limits":{"variables":1,"extra":2}`, 1),
		"another format":         strings.Replace(good, "formula_op_v1", "formula_op_v2", 1),
		"no format":              strings.Replace(good, `"format":"formula_op_v1",`, "", 1),
		"two records":            good + good,
		"trailing text":          good + " x",
		"a number as text":       strings.Replace(good, `"revision":1`, `"revision":"1"`, 1),
		"not an object":          `[]`,
		"nothing":                ``,
		"a truncated record":     good[:len(good)-5],
		"a fractional revision":  strings.Replace(good, `"revision":1`, `"revision":1.5`, 1),
		"a time that is no time": strings.Replace(good, `2026-12-04T09:30:00Z`, `yesterday`, 1),
	} {
		if _, err := DecodeOp([]byte(text)); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestARecorderFailureIsSticky(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	drafted(t, r, 1, "2")
	recorder.refuse = true
	if _, err := r.RunCheck("ws", "set", 1, "checker"); !errors.Is(err, ErrNotRecorded) || r.Failed() || state(t, r, 1) != "draft" {
		t.Fatalf("a write the recorder refused before recording: %v", err)
	}
	recorder.refuse = false
	recorder.fail = errors.New("disk")
	if _, err := r.RunCheck("ws", "set", 1, "checker"); !errors.Is(err, ErrJournal) || !r.Failed() || state(t, r, 1) != "draft" {
		t.Fatalf("a failed append: %v", err)
	}
	recorder.fail = nil
	if _, err := r.RunCheck("ws", "set", 1, "checker"); !errors.Is(err, ErrJournal) {
		t.Fatalf("a later write after the failure: %v", err)
	}
	if _, err := r.Draft("ws", "set", 1, "author", plain("2")); err != nil {
		t.Fatalf("an identical repeat writes nothing: %v", err)
	}
	if view, err := r.Revision("ws", "set", 1); err != nil || view.State != "draft" {
		t.Fatal("reads stay available")
	}
	if len(recorder.lines) != 1 {
		t.Fatalf("records: %d", len(recorder.lines))
	}
}

func TestRestoreIsForAFreshRegistryOnly(t *testing.T) {
	r, _ := open(t)
	if err := r.Restore(nil, nil); kind(err) != "invalid" {
		t.Fatalf("no recorder: %v", err)
	}
	drafted(t, r, 1, "2")
	if err := r.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Fatalf("a used registry: %v", err)
	}
	fresh, _ := open(t)
	if err := fresh.Restore(nil, &tape{}); err != nil {
		t.Fatal(err)
	}
	if err := fresh.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Fatalf("a second restore: %v", err)
	}
	read, _ := open(t)
	read.Active("ws", "set")
	if err := read.Restore(nil, &tape{}); kind(err) != "conflict" {
		t.Fatalf("a registry that has read the clock: %v", err)
	}
}

func TestADraftReplaysUnderItsRecordedLimitsAndText(t *testing.T) {
	r, clock, recorder := journaled(t, journalLimits())
	set := setOf(vars(decl("cost", usd)), fm("price", usd, op(NodeMul, vr("cost"), op(NodeAdd, con("1", number), op(NodeAdd, con("2", number), con("3", number))))))
	if _, err := r.Draft("ws", "set", 1, "author", set); err != nil {
		t.Fatal(err)
	}
	clock.add(time.Minute)
	checkedView, err := r.RunCheck("ws", "set", 1, "checker")
	if err != nil || checkedView.State != "checked" {
		t.Fatalf("%v %+v", err, checkedView)
	}
	impact, _ := r.RecordImpact("ws", "set", 1, "worker", full(0))
	before := snapshot(t, r)
	smaller := journalLimits()
	smaller.Nodes, smaller.Depth, smaller.Work, smaller.TextBytes = 3, 2, 50, MinTextBytes
	if _, found := structure(testProfile(t), smaller.Limits, set); found == nil {
		t.Fatal("the content fits the smaller limits")
	}
	again, err := restored(t, smaller, recorder.ops(t))
	if err != nil {
		t.Fatalf("restore under smaller limits: %v", err)
	}
	if snapshot(t, again) != before {
		t.Fatalf("the state differs:\n%s\n%s", snapshot(t, again), before)
	}
	view, _ := again.Revision("ws", "set", 1)
	if view.Limits != testLimits() || view.Impact.Subject != impact.Impact.Subject || view.CheckedBy != "checker" {
		t.Fatalf("%+v", view)
	}
	if _, err := again.Draft("ws", "set", 2, "author", set); kind(err) != "limit" {
		t.Fatalf("a new draft uses the current limits: %v", err)
	}
	drafted(t, again, 3, "4")
	if checked, err := again.RunCheck("ws", "set", 3, "checker"); err != nil || checked.Limits != smaller.Limits {
		t.Fatalf("a new check uses the current limits: %v %+v", err, checked.Limits)
	}
	wider := journalLimits()
	wider.Rows, wider.Work = 9, 99999
	if widened, err := restored(t, wider, recorder.ops(t)); err != nil || snapshot(t, widened) != before {
		t.Fatalf("restore under wider limits: %v", err)
	}
}

func TestAnotherProfileDoesNotReplay(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	drafted(t, r, 1, "2")
	other := profileOf(t, 12, 6, 14)
	spec := decimal.ProfileSpec{ID: "synthetic", Revision: "8", InputIntegerDigits: 12, InputScale: 6, ResultIntegerDigits: 14, ResultScale: 6, IntermediateDigits: 60}
	revised, err := decimal.NewProfile(spec)
	if err != nil {
		t.Fatal(err)
	}
	for name, profile := range map[string]decimal.Profile{"the same profile": other, "another revision": revised} {
		fresh, _ := NewRegistry(profile, journalLimits(), func() time.Time { return start })
		err := fresh.Restore(recorder.ops(t), &tape{})
		if (name == "the same profile") != (err == nil) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheJournalOfALargeImpact(t *testing.T) {
	limits := journalLimits()
	limits.Subjects = maxSubjects
	r, _, recorder := journaled(t, limits)
	checked(t, r, 1, "2")
	written := recorder.written
	impact := counted(0, maxSubjects/2, maxSubjects/4, maxSubjects/4)
	impact.Evaluated = maxSubjects
	began := time.Now()
	if _, err := r.RecordImpact("ws", "set", 1, "worker", impact); err != nil {
		t.Fatal(err)
	}
	recorded := time.Since(began)
	largest := 0
	for _, line := range recorder.lines[3:] {
		if len(line) > largest {
			largest = len(line)
		}
	}
	size := recorder.written - written
	if len(recorder.lines) != 2+1+maxSubjects/PartSize || largest > 160*1024 {
		t.Fatalf("%d records, the largest %d bytes", len(recorder.lines), largest)
	}
	began = time.Now()
	again, err := restored(t, limits, recorder.ops(t))
	if err != nil {
		t.Fatal(err)
	}
	view, _ := again.Revision("ws", "set", 1)
	if len(view.Impact.Impact.Differences) != maxSubjects {
		t.Fatal("differences")
	}
	t.Logf("a %d-subject impact: %d records, %d bytes, largest part %d bytes, header %d bytes; recorded in %v, restored in %v",
		maxSubjects, 1+maxSubjects/PartSize, size, largest, len(recorder.lines[2]), recorded, time.Since(began))
}

func TestARestoredRegistryRecordsLaterWrites(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	approved(t, r, 1, "2")
	clock := &testClock{now: start.Add(time.Hour)}
	again, err := NewRegistry(testProfile(t), journalLimits(), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	later := &tape{}
	if err := again.Restore(recorder.ops(t), later); err != nil {
		t.Fatal(err)
	}
	if snapshot(t, again) != snapshot(t, r) {
		t.Fatal("the restored state differs")
	}
	view, err := again.Activate("ws", "set", 1, "activator", today)
	if err != nil || !view.ActivatedAt.Equal(start.Add(time.Hour)) || len(later.lines) != 1 {
		t.Fatalf("%v %+v %d", err, view, len(later.lines))
	}
	op, _ := DecodeOp(later.lines[0])
	if op.Kind != OpActivate || op.Sequence != 5 || op.Actor != "activator" || op.Effective != "2026-11-13" {
		t.Fatalf("%+v", op)
	}
	clock.set(start)
	if _, err := again.Withdraw("ws", "set", 1, "operator", "stopped"); err != nil {
		t.Fatal(err)
	}
	op, _ = DecodeOp(later.lines[1])
	if !op.At.Equal(start.Add(time.Hour)) {
		t.Fatalf("a clock that goes back records the highest time: %v", op.At)
	}
}

func TestAFailedImpactWriteChangesNothing(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	impacted(t, r, 1, "2")
	before := snapshot(t, r)
	recorder.fail = errors.New("disk")
	replaced := counted(0, PartSize+3, 1, 0)
	if _, err := r.RecordImpact("ws", "set", 1, "worker", replaced); !errors.Is(err, ErrJournal) || snapshot(t, r) != before {
		t.Fatalf("a failed impact write: %v", err)
	}
}

func TestAPartCountThatOverflowsIsRefused(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	impacted(t, r, 1, "2")
	ops := recorder.ops(t)
	for _, parts := range []int{int(^uint(0) >> 1), 1 + maxSubjects/PartSize, -1} {
		forged := append([]Op{}, ops...)
		header := *forged[2].Impact
		header.Parts = parts
		forged[2].Impact = &header
		if _, err := restored(t, journalLimits(), forged); !errors.Is(err, ErrJournal) {
			t.Fatalf("%d parts: %v", parts, err)
		}
	}
}

func TestACheckWhoseRecordedOutcomeDiffersIsRefused(t *testing.T) {
	r, _, recorder := journaled(t, journalLimits())
	checked(t, r, 1, "2")
	failing := setOf(vars(decl("cost", usd)), fm("price", usd, vr("missing")))
	if _, err := r.Draft("ws", "set", 2, "author", failing); err != nil {
		t.Fatal(err)
	}
	view, err := r.RunCheck("ws", "set", 2, "checker")
	if err != nil || view.State != StateCheckFailed || len(view.Findings) == 0 {
		t.Fatalf("%v %+v", err, view)
	}
	ops := recorder.ops(t)
	if ops[1].Check.State != StateChecked || ops[1].Check.Findings != 0 || ops[3].Check.State != StateCheckFailed || ops[3].Check.Findings != len(view.Findings) ||
		ops[3].Check.FindingsDigest != findingsDigest(view.Findings) || ops[1].Check.FindingsDigest != findingsDigest(nil) {
		t.Fatalf("%+v %+v", ops[1].Check, ops[3].Check)
	}
	if _, err := restored(t, journalLimits(), ops); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*CheckRecord){
		"another compile decision": func(c *CheckRecord) {
			c.State = map[string]string{StateChecked: StateCheckFailed, StateCheckFailed: StateChecked}[c.State]
		},
		"another findings count":  func(c *CheckRecord) { c.Findings++ },
		"another findings digest": func(c *CheckRecord) { c.FindingsDigest = digestA },
		"no outcome":              nil,
	} {
		for _, index := range []int{1, 3} {
			forged := append([]Op{}, ops...)
			if change == nil {
				forged[index].Check = nil
			} else {
				outcome := *forged[index].Check
				change(&outcome)
				forged[index].Check = &outcome
			}
			if _, err := restored(t, journalLimits(), forged); !errors.Is(err, ErrJournal) {
				t.Errorf("%s at record %d: %v", name, index+1, err)
			}
		}
	}
}
