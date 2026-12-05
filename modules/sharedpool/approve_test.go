package sharedpool

import (
	"testing"
)

func (h *harness) sealedRun(version int, id string, purpose Purpose, weights ...Weight) {
	h.t.Helper()
	h.run(version, id, purpose, 1)
	h.stage(version, id, 1, weights...)
	if state := h.seal(version, id); state != Sealed {
		h.t.Fatalf("%s is %s", id, state)
	}
}

func TestVersionApprovalAndPurposes(t *testing.T) {
	h := newHarness(t, nil)
	spec := capped(1, 10, "100", "")
	wantErr(t, h.r.OpenPool(spec, ""), ErrInvalid, "no opener")
	wantErr(t, h.r.OpenPool(spec, "a b"), ErrInvalid, "a malformed opener")
	if err := h.r.OpenPool(spec, "opener"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.OpenPool(spec, "opener"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.OpenPool(spec, "other"), ErrConflict, "the same version opened by another person")
	for _, purpose := range []Purpose{Showback, Chargeback} {
		wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, RunSpec{ID: "r-" + string(purpose), Purpose: purpose, Chunks: 1}, "starter")), ErrPrerequisiteFailed, "R16: an unapproved version")
	}
	h.run(1, "sim", Simulation, 1)
	wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, RunSpec{ID: "sim", Purpose: Simulation, Chunks: 1}, "other")), ErrConflict, "the same run started by another person")
	before := h.r.dump()
	wantErr(t, h.r.ApproveVersion("ws1", "shared-1", 1, "opener"), ErrSelfApproval, "the opener approves")
	wantErr(t, h.r.ApproveVersion("ws1", "shared-1", 1, ""), ErrInvalid, "no approver")
	wantErr(t, h.r.ApproveVersion("ws1", "shared-1", 2, "approver"), ErrNotFound, "another version")
	h.unchanged(before, "a refused approval")
	if err := h.r.ApproveVersion("ws1", "shared-1", 1, "approver"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.ApproveVersion("ws1", "shared-1", 1, "approver"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.ApproveVersion("ws1", "shared-1", 1, "approver-2"), ErrConflict, "a second approver")
	rows, err := h.r.Versions("ws1", "shared-1", 0, 1)
	if err != nil || rows[0].Opener != "opener" || rows[0].Approver != "approver" {
		t.Fatalf("%+v %v", rows, err)
	}
	h.run(1, "show", Showback, 1)
	h.run(1, "charge", Chargeback, 1)
	view := h.view(1, "charge")
	if view.Starter != "starter" {
		t.Fatalf("%+v", view)
	}
	h.pool(alter(stepped("300", weighed(Direct, "200"), Step{Kind: Common, Amount: "100", ResidualBearer: MSP}), func(s *Spec) { s.Version = 2 }))
	wantErr(t, h.r.ApproveVersion("ws1", "shared-1", 2, "approver"), ErrPrerequisiteFailed, "S2: stated step amounts are not approved")
	h.r.find("ws1", "shared-1", 2).approver = "approver"
	wantErr(t, second(h.r.StartRun("ws1", "shared-1", 2, RunSpec{ID: "forced", Purpose: Showback, Steps: []StepChunks{{Direct, 1}, {Common, 0}}}, "starter")), ErrPrerequisiteFailed, "S2 holds even for an approved stated-steps version")
	h.r.find("ws1", "shared-1", 2).approver = ""
	for _, purpose := range []Purpose{Showback, Chargeback} {
		wantErr(t, second(h.r.StartRun("ws1", "shared-1", 2, RunSpec{ID: "r", Purpose: purpose, Steps: []StepChunks{{Direct, 1}, {Common, 0}}}, "starter")), ErrPrerequisiteFailed, "S2: stated step amounts serve simulation only")
	}
	if _, err := h.r.StartRun("ws1", "shared-1", 2, RunSpec{ID: "r", Purpose: Simulation, Steps: []StepChunks{{Direct, 1}, {Common, 0}}}, "starter"); err != nil {
		t.Fatal(err)
	}
	held := h.r.lookup("ws1", "shared-1", 2, "r")
	held.spec.Purpose = Showback
	if _, err := h.r.StageStep("ws1", "shared-1", 2, "r", Direct, 1, []Weight{w("a", Organization, "1")}, "starter"); err != nil {
		t.Fatal(err)
	}
	h.seal(2, "r")
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 2, "r", shown)), ErrPrerequisiteFailed, "S2: a stated-steps run is never published as showback")
}

func TestInputsAndStatementsArePinned(t *testing.T) {
	h := newHarness(t, nil)
	spec := capped(1, 10, "100", "")
	spec.Inputs = Inputs{CountKey: "count-1", Run: "normalize-7", Manifest: "manifest-7", Revision: "rev-12", Target: "pool-target"}
	wantErr(t, h.r.OpenPool(alter(spec, func(s *Spec) { s.Inputs.Manifest = "a b" }), "opener"), ErrInvalid, "a malformed input")
	h.pool(spec)
	got, err := h.r.Pool("ws1", "shared-1", 1)
	if err != nil || got.Inputs != spec.Inputs {
		t.Fatalf("%+v %v", got, err)
	}
	for _, field := range []func(*Spec){func(s *Spec) { s.Inputs.CountKey = "count-2" }, func(s *Spec) { s.Inputs.Run = "normalize-8" }, func(s *Spec) { s.Inputs.Manifest = "" }, func(s *Spec) { s.Inputs.Revision = "rev-13" }, func(s *Spec) { s.Inputs.Target = "other" }} {
		wantErr(t, h.r.OpenPool(alter(spec, field), "opener"), ErrConflict, "other inputs")
	}
	run := RunSpec{ID: "r", Purpose: Showback, Chunks: 1, Statements: []string{"statement-2", "statement-1"}}
	for name, bad := range map[string][]string{"a malformed statement": {"a b"}, "a repeated statement": {"s", "s"}, "an empty statement": {""}} {
		wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, alter(run, func(s *RunSpec) { s.Statements = bad }), "starter")), ErrInvalid, name)
	}
	many := make([]string, 9)
	for index := range many {
		many[index] = "s" + string(rune('a'+index))
	}
	wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, alter(run, func(s *RunSpec) { s.Statements = many }), "starter")), ErrLimit, "more statements than targets")
	if _, err := h.r.StartRun("ws1", "shared-1", 1, run, "starter"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.StartRun("ws1", "shared-1", 1, alter(run, func(s *RunSpec) { s.Statements = []string{"statement-1", "statement-2"} }), "starter"); err != nil {
		t.Fatalf("the statement order does not matter: %v", err)
	}
	wantErr(t, second(h.r.StartRun("ws1", "shared-1", 1, alter(run, func(s *RunSpec) { s.Statements = []string{"statement-1"} }), "starter")), ErrConflict, "other statements")
	if view := h.view(1, "r"); len(view.Statements) != 2 || view.Statements[0] != "statement-1" || view.Statements[1] != "statement-2" {
		t.Fatalf("%+v", view)
	}
}

func TestReviewAndChargebackPublication(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(capped(1, 10, "100", ""))
	h.sealedRun(1, "s1", Showback, w("a", Organization, "1"))
	wantErr(t, second(h.r.Review("ws1", "shared-1", 1, "s1", "reviewer")), ErrRejected, "a showback is not reviewed")
	wantErr(t, second(h.r.ReviewView("ws1", "shared-1", 1, "s1", "", 1)), ErrRejected, "a showback has no review view")
	h.run(1, "c0", Chargeback, 1)
	wantErr(t, second(h.r.Review("ws1", "shared-1", 1, "c0", "reviewer")), ErrRejected, "a run in staging")
	wantErr(t, second(h.r.ReviewView("ws1", "shared-1", 1, "c0", "", 1)), ErrRejected, "no shares to review")
	h.sealedRun(1, "c1", Chargeback, w("a", Organization, "1"), w("b", Organization, "3"))
	before := h.r.dump()
	for _, actor := range []string{"opener", "starter"} {
		wantErr(t, second(h.r.Review("ws1", "shared-1", 1, "c1", actor)), ErrSelfApproval, "C4: the reviewer is neither the opener nor the starter")
	}
	wantErr(t, second(h.r.Review("ws1", "shared-1", 1, "c1", "")), ErrInvalid, "no reviewer")
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 1, "c1", Approval{Approver: "reviewer"})), ErrRunUnreviewed, "unreviewed")
	h.unchanged(before, "refused reviews")
	digest, err := h.r.Review("ws1", "shared-1", 1, "c1", "reviewer")
	if err != nil || len(digest) != 64 {
		t.Fatal(digest, err)
	}
	page, err := h.r.ReviewView("ws1", "shared-1", 1, "c1", "", 2)
	if err != nil || page.Digest != digest || page.Review != (Review{Run: "c1", Digest: digest, Reviewer: "reviewer"}) || len(page.Items) != 2 || !page.More || page.Current != (RunRef{}) || len(page.Differences) != 3 ||
		page.Differences[1] != (Difference{Target: "a", Amount: "25", Difference: "25"}) {
		t.Fatalf("%+v %v", page, err)
	}
	if view := h.view(1, "c1"); view.Review != page.Review || view.Digest != "" {
		t.Fatalf("the run view shows the review, and the digest only after publication: %+v", view)
	}
	before = h.r.dump()
	for name, c := range map[string]struct {
		approval Approval
		want     error
	}{
		"C4: the opener publishes":   {Approval{Approver: "opener", Digest: digest}, ErrSelfApproval},
		"C4: the starter publishes":  {Approval{Approver: "starter", Digest: digest}, ErrSelfApproval},
		"S1: another digest":         {Approval{Approver: "reviewer", Digest: "other"}, ErrReviewStale},
		"S1: no digest":              {Approval{Approver: "reviewer"}, ErrReviewStale},
		"a supersedes with no match": {Approval{Approver: "reviewer", Digest: digest, Supersedes: RunRef{Version: 1, Run: "c9"}}, ErrRejected},
	} {
		wantErr(t, second(h.r.Publish("ws1", "shared-1", 1, "c1", c.approval)), c.want, name)
	}
	held := h.r.lookup("ws1", "shared-1", 1, "c1")
	for name, tamper := range map[string]func(){"S1: a review of another run": func() { held.review.Run = "c2" }, "S1: a digest that moved": func() { held.digest = "moved" }} {
		review, kept := *held.review, held.digest
		tamper()
		wantErr(t, second(h.r.Publish("ws1", "shared-1", 1, "c1", Approval{Approver: "reviewer", Digest: digest})), ErrReviewStale, name)
		*held.review, held.digest = review, kept
	}
	h.unchanged(before, "refused publications")
	if digest, err := h.r.Review("ws1", "shared-1", 1, "c1", "reviewer-2"); err != nil || h.view(1, "c1").Review.Reviewer != "reviewer-2" {
		t.Fatal(digest, err)
	}
	if state, err := h.r.Publish("ws1", "shared-1", 1, "c1", Approval{Approver: "reviewer-2", Digest: digest}); err != nil || state != Published {
		t.Fatalf("S4: the reviewer publishes: %s %v", state, err)
	}
	h.sealedRun(1, "c2", Chargeback, w("a", Organization, "1"))
	approval := h.approved(1, "c2")
	approval.Approver = "publisher"
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 1, "c2", approval)), ErrChargebackOverlap, "a second chargeback of the period")
}

func TestSupersedeReplacesOneSamePeriodRunAtomically(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(capped(1, 10, "100", ""))
	h.pool(capped(2, 10, "200", ""))
	from, to := month(10)
	h.pool(alter(capped(3, 10, "300", ""), func(s *Spec) { s.PeriodStart, s.PeriodEnd = from.Add(day), to.Add(day) }))
	h.sealedRun(1, "c1", Chargeback, w("a", Organization, "1"), w("b", Organization, "1"), w("z", Organization, "2"))
	h.publish(1, "c1")
	h.sealedRun(2, "c2", Chargeback, w("a", Organization, "3"), w("b", Organization, "1"))
	h.sealedRun(3, "c3", Chargeback, w("a", Organization, "1"))
	approval := h.approved(2, "c2")
	shifted := h.approved(3, "c3")
	page, err := h.r.ReviewView("ws1", "shared-1", 2, "c2", "", 4)
	if err != nil || page.Current != (RunRef{Version: 1, Run: "c1"}) || len(page.Differences) != 4 || page.Differences[1] != (Difference{Target: "a", Amount: "150", Current: "25", Difference: "125"}) || page.Differences[2] != (Difference{Target: "b", Amount: "50", Current: "25", Difference: "25"}) ||
		page.Differences[3] != (Difference{Target: "z", Current: "50", Difference: "-50"}) {
		t.Fatalf("the review shows the difference from the published chargeback of the period: %+v %v", page, err)
	}
	if page, err := h.r.ReviewView("ws1", "shared-1", 3, "c3", "", 4); err != nil || page.Current != (RunRef{}) || len(page.Differences) != 2 || page.Differences[1] != (Difference{Target: "a", Amount: "300", Difference: "300"}) {
		t.Fatalf("a chargeback of another period is not the current one: %+v %v", page, err)
	}
	before := h.r.dump()
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 2, "c2", approval)), ErrChargebackOverlap, "no supersedes")
	for name, named := range map[string]RunRef{"another run of the version": {Version: 1, Run: "c9"}, "the run under another version": {Version: 2, Run: "c1"}} {
		wantErr(t, second(h.r.Publish("ws1", "shared-1", 2, "c2", alter(approval, func(a *Approval) { a.Supersedes = named }))), ErrChargebackOverlap, name)
	}
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 3, "c3", alter(shifted, func(a *Approval) { a.Supersedes = RunRef{Version: 1, Run: "c1"} }))), ErrChargebackOverlap, "a run of another period")
	replaced := h.r.lookup("ws1", "shared-1", 1, "c1")
	replaced.active = 1
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 2, "c2", alter(approval, func(a *Approval) { a.Supersedes = RunRef{Version: 1, Run: "c1"} }))), ErrShareInUse, "a run whose shares are in use")
	wantErr(t, h.r.Withdraw("ws1", "shared-1", 1, "c1", ByOperator, "operator-1"), ErrShareInUse, "a withdrawal while in use")
	replaced.active = 0
	h.unchanged(before, "refused supersessions")
	_, sequence := h.billed(10)
	approval.Supersedes = RunRef{Version: 1, Run: "c1"}
	if state, err := h.r.Publish("ws1", "shared-1", 2, "c2", approval); err != nil || state != Published {
		t.Fatal(state, err)
	}
	if run, after := h.billed(10); run != "c2" || after != sequence+2 {
		t.Fatal(run, after)
	}
	old := h.view(1, "c1")
	if old.State != Withdrawn || old.WithdrawReason != Superseded || old.SupersededBy != (RunRef{Version: 2, Run: "c2"}) || old.Withdrawer != "reviewer" || !old.WasPublished {
		t.Fatalf("%+v", old)
	}
	if state, err := h.r.Publish("ws1", "shared-1", 2, "c2", approval); err != nil || state != Published {
		t.Fatal(state, err)
	}
	wantErr(t, h.r.Withdraw("ws1", "shared-1", 1, "c1", ByOperator, "operator-1"), ErrConflict, "a superseded run withdrawn again")
	wantErr(t, h.r.Withdraw("ws1", "shared-1", 2, "c2", Superseded, "operator-1"), ErrInvalid, "superseded only by publication")
	if err := h.r.Withdraw("ws1", "shared-1", 2, "c2", ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if view := h.view(2, "c2"); view.Withdrawer != "operator-1" || view.WithdrawReason != ByOperator {
		t.Fatalf("%+v", view)
	}
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 3, "c3", alter(shifted, func(a *Approval) { a.Supersedes = RunRef{Version: 2, Run: "c2"} }))), ErrRejected, "a supersedes of a withdrawn run")
	if state, err := h.r.Publish("ws1", "shared-1", 3, "c3", shifted); err != nil || state != Published {
		t.Fatal(state, err)
	}
}

func TestSettlementOfStepVersions(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(stepped("600", weighed(Direct, "100"), Step{Kind: Usage, Amount: "200", Denominator: ByAmount, ResidualBearer: Unattributed}, Step{Kind: Common, Amount: "300", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}))
	h.stepRun(1, "r", StepChunks{Direct, 1}, StepChunks{Usage, 1}, StepChunks{Common, 0})
	h.stageStep(1, "r", Direct, 1, w("a", Organization, "0"))
	h.stageStep(1, "r", Usage, 1, w("a", Organization, "1"))
	if state := h.seal(1, "r"); state != Held {
		t.Fatal(state)
	}
	before := h.r.dump()
	wantErr(t, second(h.r.ProposeSettle("ws1", "shared-1", 1, "r", Settlement{Reference: "d", Bearer: MSP}, "proposer")), ErrRejected, "a step version names the step")
	wantErr(t, second(h.r.ProposeSettle("ws1", "shared-1", 1, "r", Settlement{Step: Usage, Reference: "d", Bearer: Unattributed}, "proposer")), ErrRejected, "another step than the held one")
	wantErr(t, second(h.r.ProposeSettle("ws1", "shared-1", 1, "r", Settlement{Step: Direct, Reference: "d", Bearer: Unattributed}, "proposer")), ErrRejected, "another bearer than the step's, not stated")
	h.unchanged(before, "refused proposals")
	if state, err := h.settled(1, "r", Settlement{Step: Direct, Reference: "d", Bearer: MSP}); err != nil || state != Held {
		t.Fatalf("the settled step is judged and the next step holds: %s %v", state, err)
	}
	if view := h.view(1, "r"); view.Hold != AttributionMismatch || view.HoldStep != Usage || len(view.Settled) != 1 || view.Settled[0].Step != Direct || view.Settled[0].Approver != "checker" {
		t.Fatalf("%+v", view)
	}
	wantErr(t, second(h.r.ProposeSettle("ws1", "shared-1", 1, "r", Settlement{Step: Usage, Reference: "d", Bearer: Unattributed}, "proposer")), ErrRejected, "a mismatch is not settled")
	if state, err := h.r.ApproveSettle("ws1", "shared-1", 1, "r", "checker"); err != nil || state != Held {
		t.Fatal("the last approval repeated", state, err)
	}
	h = newHarness(t, nil)
	h.pool(stepped("600", weighed(Direct, "100"), Step{Kind: Usage, Amount: "200", Denominator: ByWeights, ResidualBearer: Unattributed}, Step{Kind: Common, Amount: "300", Denominator: ByWeights, ResidualBearer: MSP, Key: ProportionalToPrior}))
	h.stepRun(1, "r", StepChunks{Direct, 1}, StepChunks{Usage, 1}, StepChunks{Common, 0})
	h.stageStep(1, "r", Direct, 1, w("a", Organization, "0"), w("m", MSP, "0"))
	h.stageStep(1, "r", Usage, 1, w("a", Organization, "0"))
	h.seal(1, "r")
	if state, err := h.settled(1, "r", Settlement{Step: Direct, Reference: "d", Bearer: Unattributed, Deviation: true}); err != nil || state != Held || h.view(1, "r").HoldStep != Usage {
		t.Fatal(state, err)
	}
	if state, err := h.settled(1, "r", Settlement{Step: Usage, Reference: "d", Bearer: Unattributed}); err != nil || state != Held || h.view(1, "r").HoldStep != Common {
		t.Fatalf("an organisation with no earlier amount holds common: %s %v", state, err)
	}
	if state, err := h.settled(1, "r", Settlement{Step: Common, Reference: "d", Bearer: MSP}); err != nil || state != Sealed {
		t.Fatal(state, err)
	}
	h.publish(1, "r")
	if got := h.shares(1, "r"); got != "direct/:residual:direct=100(unattributed/0/residual) direct/a=0(organization/0) direct/m=0(msp/0) usage/:residual:usage=200(unattributed/0/residual) usage/a=0(organization/0) common/:residual:common=300(msp/0/residual) common/a=0(organization/0)" {
		t.Fatalf("S3: every settled step gives its amount to the residual bearer it names: %s", got)
	}
	view := h.view(1, "r")
	if len(view.Settled) != 3 || !view.Settled[0].Deviation || view.Settled[2].Step != Common || view.Steps[0].ResidualReason != RecordedAlternative || view.ResidualReason != PerStep {
		t.Fatalf("%+v", view)
	}
}

func TestStagersAndProposersNeitherReviewNorPublish(t *testing.T) {
	h := newHarness(t, nil)
	h.pool(capped(1, 10, "100", ""))
	h.run(1, "c1", Chargeback, 2)
	if _, err := h.r.StageChunk("ws1", "shared-1", 1, "c1", 1, []Weight{w("a", Organization, "1")}, "stager"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.StageChunk("ws1", "shared-1", 1, "c1", 1, []Weight{w("a", Organization, "1")}, "repeater"); err != nil {
		t.Fatal(err)
	}
	h.stage(1, "c1", 2, w("b", Organization, "1"))
	h.seal(1, "c1")
	before := h.r.dump()
	wantErr(t, second(h.r.Review("ws1", "shared-1", 1, "c1", "stager")), ErrSelfApproval, "P1: a stager reviews")
	h.unchanged(before, "a refused review")
	digest, err := h.r.Review("ws1", "shared-1", 1, "c1", "repeater")
	if err != nil {
		t.Fatalf("a repeated chunk writes nothing, so its sender is no stager: %v", err)
	}
	before = h.r.dump()
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 1, "c1", Approval{Approver: "stager", Digest: digest})), ErrSelfApproval, "P1: a stager publishes")
	h.unchanged(before, "a refused publication")
	if state, err := h.r.Publish("ws1", "shared-1", 1, "c1", Approval{Approver: "publisher", Digest: digest}); err != nil || state != Published {
		t.Fatal(state, err)
	}
	h.pool(capped(2, 11, "100", ""))
	h.run(2, "c2", Chargeback, 1)
	h.stage(2, "c2", 1, w("a", Organization, "0"))
	h.seal(2, "c2")
	if state, err := h.settled(2, "c2", Settlement{Reference: "d", Bearer: MSP}); err != nil || state != Sealed {
		t.Fatal(state, err)
	}
	wantErr(t, second(h.r.Review("ws1", "shared-1", 2, "c2", "proposer")), ErrSelfApproval, "P1: the proposer of a settlement reviews")
	digest, err = h.r.Review("ws1", "shared-1", 2, "c2", "checker")
	if err != nil {
		t.Fatalf("the settlement approver may review: %v", err)
	}
	wantErr(t, second(h.r.Publish("ws1", "shared-1", 2, "c2", Approval{Approver: "proposer", Digest: digest})), ErrSelfApproval, "P1: the proposer of a settlement publishes")
	if state, err := h.r.Publish("ws1", "shared-1", 2, "c2", Approval{Approver: "checker", Digest: digest}); err != nil || state != Published {
		t.Fatal(state, err)
	}
}
