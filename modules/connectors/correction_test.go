package connectors

import (
	"errors"
	"fmt"
	"math/rand"
	"testing"
)

var (
	alice = Actor{ID: "alice", Kind: ActorHuman}
	bobby = Actor{ID: "bob", Kind: ActorHuman}
)

func (b bench) completed(spec Spec) {
	b.t.Helper()
	b.ok("start "+spec.ID, b.r.Start(spec))
	b.ok("manifest", second(b.r.DeclareManifest(spec.WorkspaceID, spec.ID, SourceListed, parts(1))))
	b.ok("part", second(b.r.ReceivePart(spec.WorkspaceID, spec.ID, parts(1)[0])))
	if missing, err := b.r.Complete(spec.WorkspaceID, spec.ID); err != nil {
		b.t.Fatalf("complete %s: %v %+v", spec.ID, err, missing)
	}
}

func TestRevisionCorrectionRefusals(t *testing.T) {
	b := open(t, testLimits)
	b.completed(files("a", 3))
	b.ok("a running collection below the coming revision", b.r.Start(files("s", 4)))
	b.ok("a collection at a revision reported too high", b.r.Start(files("b", 9)))
	about := b.about(files("a", 3))
	b.no("a start below the known revision", b.r.Start(files("c", 3)), ErrRejected)
	for _, c := range []struct {
		name     string
		from, to uint64
		reason   string
	}{
		{"below the highest completion", 9, 2, ReasonBelowCompletion},
		{"no lower", 9, 9, ReasonNotLower},
		{"higher", 9, 10, ReasonNotLower},
		{"from a revision that is not current", 8, 3, ReasonFromNotCurrent},
	} {
		refused(t, c.name, second(b.r.ProposeRevisionCorrection(about, c.from, c.to, "invoice reissued", alice)), c.reason)
	}
	refused(t, "an assistant", second(b.r.ProposeRevisionCorrection(about, 9, 3, "x", Actor{ID: "helper", Kind: ActorAssistant})), ReasonAINotAllowed)
	refused(t, "a system actor", second(b.r.ProposeRevisionCorrection(about, 9, 3, "x", Actor{ID: "system:collector", Kind: ActorSystem})), ReasonNotHuman)
	for name, err := range map[string]error{
		"no actor":             second(b.r.ProposeRevisionCorrection(about, 9, 3, "x", Actor{Kind: ActorHuman})),
		"no rationale":         second(b.r.ProposeRevisionCorrection(about, 9, 3, "", alice)),
		"a control character":  second(b.r.ProposeRevisionCorrection(about, 9, 3, "a\nb", alice)),
		"a rationale too long": second(b.r.ProposeRevisionCorrection(about, 9, 3, string(make([]byte, 2001)), alice)),
		"a revision of zero":   second(b.r.ProposeRevisionCorrection(about, 9, 0, "x", alice)),
		"a malformed subject":  second(b.r.ProposeRevisionCorrection(Subject{}, 9, 3, "x", alice)),
		"no proposal":          second(b.r.ApproveRevisionCorrection(about, 0, bobby)),
	} {
		b.no(name, err, ErrInvalid)
	}
	other := about
	other.ScopeID = "payer-2"
	b.no("a subject with no collection", second(b.r.ProposeRevisionCorrection(other, 9, 3, "x", alice)), ErrNotFound)
	refused(t, "a collection still running at the reported revision", second(b.r.ProposeRevisionCorrection(about, 9, 3, "x", alice)), ReasonRunningAbove)
	b.ok("the operator abandons it", b.r.Abandon("w1", "b", ByOperator))
	proposed, err := b.r.ProposeRevisionCorrection(about, 9, 3, "the source restated the invoice", alice)
	if err != nil || proposed.State != CorrectionOpen || proposed.Proposal != 1 || proposed.Proposer != "alice" {
		t.Fatalf("a proposal: %+v %v", proposed, err)
	}
	refused(t, "a second proposal while one is open", second(b.r.ProposeRevisionCorrection(about, 9, 4, "x", bobby)), ReasonCorrectionOpen)
	refused(t, "self-approval", second(b.r.ApproveRevisionCorrection(about, 1, alice)), ReasonSelfApproval)
	refused(t, "another proposal number", second(b.r.ApproveRevisionCorrection(about, 2, bobby)), ReasonProposalChanged)
	refused(t, "an assistant approval", second(b.r.ApproveRevisionCorrection(about, 1, Actor{ID: "helper", Kind: ActorAssistant})), ReasonAINotAllowed)
	theirs := files("a", 3)
	theirs.WorkspaceID = "w2"
	b.completed(theirs)
	theirAbout := b.about(theirs)
	refused(t, "an approval through another workspace's subject", second(b.r.ApproveRevisionCorrection(theirAbout, 1, bobby)), ReasonNoCorrection)
	if view, _ := b.r.Effective(theirAbout); view.Known != 3 || len(view.Corrections) != 0 {
		t.Errorf("another workspace's subject changed: %+v", view)
	}
	approved, err := b.r.ApproveRevisionCorrection(about, 1, bobby)
	if err != nil || approved.State != CorrectionApproved || approved.Approver != "bob" || approved.Proposer != "alice" || approved.From != 9 || approved.To != 3 {
		t.Fatalf("an approval: %+v %v", approved, err)
	}
	view, _ := b.r.Effective(about)
	if view.Known != 3 || len(view.Corrections) != 1 || view.Corrections[0] != approved || view.Collection.Spec.ID != "a" || view.Stale {
		t.Errorf("the subject after the correction: %+v", view)
	}
	if b.view("s").State != Superseded || b.view("b").State != Abandoned {
		t.Errorf("states after the correction: s %s b %s", b.view("s").State, b.view("b").State)
	}
	refused(t, "an approval repeated", second(b.r.ApproveRevisionCorrection(about, 1, bobby)), ReasonNoCorrection)
	b.ok("a start at the corrected revision", b.r.Start(files("c", 3)))
	refused(t, "a correction below the completion after it", second(b.r.ProposeRevisionCorrection(about, 3, 2, "x", alice)), ReasonBelowCompletion)

	stale := files("p", 5)
	stale.ScopeID = "payer-9"
	b.ok("a start at revision 5", b.r.Start(stale))
	b.ok("abandoned", b.r.Abandon("w1", "p", ByOperator))
	staleAbout := b.about(stale)
	b.ok("a proposal", second(b.r.ProposeRevisionCorrection(staleAbout, 5, 2, "x", alice)))
	moved := files("p2", 6)
	moved.ScopeID = "payer-9"
	b.ok("the source moves on", b.r.Start(moved))
	if got, err := b.r.ApproveRevisionCorrection(staleAbout, 1, bobby); !errors.Is(err, ErrRejected) || got.State != CorrectionStale || got.Reason != ReasonFromNotCurrent {
		t.Errorf("an approval after the revision moved: %+v %v", got, err)
	}
	b.ok("abandoned again", b.r.Abandon("w1", "p2", ByOperator))
	b.ok("a proposal again", second(b.r.ProposeRevisionCorrection(staleAbout, 6, 2, "x", alice)))
	again := files("q", 6)
	again.ScopeID = "payer-9"
	b.ok("a start at the reported revision while the correction is open", b.r.Start(again))
	if got, err := b.r.ApproveRevisionCorrection(staleAbout, 2, bobby); !errors.Is(err, ErrRejected) || got.State != CorrectionStale || got.Reason != ReasonRunningAbove {
		t.Errorf("an approval while a collection runs above the correction: %+v %v", got, err)
	}
	if view, _ := b.r.Effective(staleAbout); view.Known != 6 || len(view.Corrections) != 2 || view.Corrections[1].Proposal != 2 {
		t.Errorf("the stale corrections: %+v", view)
	}
	var none *Registry
	b.no("a registry that is not built", second(none.ProposeRevisionCorrection(about, 9, 3, "x", alice)), ErrInvalid)
	b.no("a registry that is not built", second(none.ApproveRevisionCorrection(about, 1, bobby)), ErrInvalid)
}

func TestCorrectionsNeverGoBelowACompletion(t *testing.T) {
	random := rand.New(rand.NewSource(1855))
	reached := map[string]int{}
	actors := []Actor{alice, bobby, {ID: "carol", Kind: ActorHuman}, {ID: "helper", Kind: ActorAssistant}}
	for round := 0; round < 200; round++ {
		b := open(t, Limits{Capabilities: 12, Collections: 60, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: 1 << 40})
		known, highest, proposal := uint64(0), uint64(0), uint64(0)
		var open *CorrectionView
		running := map[string]uint64{}
		superseded := map[string]bool{}
		about := Subject{}
		for step := 0; step < 50; step++ {
			var err error
			accepted, kind := false, ""
			switch choice := random.Intn(11); {
			case choice < 3 || known == 0:
				kind = "start"
				revision := uint64(1 + random.Intn(9))
				id := fmt.Sprintf("c%d", step)
				err = b.r.Start(files(id, revision))
				accepted = revision >= known
				if accepted {
					for other, at := range running {
						if at < revision {
							delete(running, other)
							superseded[other] = true
						}
					}
					running[id], known = revision, max(known, revision)
					about = b.about(files(id, revision))
				}
			case choice < 5:
				kind = "complete"
				for id, revision := range running {
					b.r.DeclareManifest("w1", id, SourceListed, parts(1))
					b.r.ReceivePart("w1", id, parts(1)[0])
					_, err = b.r.Complete("w1", id)
					accepted = true
					delete(running, id)
					highest = max(highest, revision)
					break
				}
				if kind == "complete" && !accepted {
					continue
				}
			case choice < 6:
				kind = "abandon"
				for id := range running {
					err = b.r.Abandon("w1", id, ByOperator)
					accepted = true
					delete(running, id)
					break
				}
				if !accepted {
					continue
				}
			case choice < 8:
				kind = "propose"
				from, to, actor := known, uint64(1+random.Intn(9)), actors[random.Intn(len(actors))]
				if random.Intn(5) == 0 {
					from = uint64(1 + random.Intn(9))
				}
				var got CorrectionView
				got, err = b.r.ProposeRevisionCorrection(about, from, to, "restated", actor)
				accepted = open == nil && actor.Kind == ActorHuman && to < from && from == known && to >= highest && to >= runningTop(running)
				if accepted {
					proposal++
					open = &got
				}
			default:
				kind = "approve"
				actor := actors[random.Intn(len(actors))]
				number := proposal
				if random.Intn(6) == 0 {
					number++
				}
				_, err = b.r.ApproveRevisionCorrection(about, max(number, 1), actor)
				accepted = open != nil && actor.Kind == ActorHuman && number == open.Proposal && actor.ID != open.Proposer && open.From == known && open.To >= highest && open.To >= runningTop(running)
				closes := open != nil && actor.Kind == ActorHuman && number == open.Proposal && actor.ID != open.Proposer
				if accepted {
					known = open.To
				}
				if closes {
					open = nil
				}
			}
			if (err == nil) != accepted {
				t.Fatalf("round %d step %d: %s ended with %v; the model says accepted=%v", round, step, kind, err, accepted)
			}
			reached[fmt.Sprintf("%s %v", kind, accepted)]++
			view, err := b.r.Effective(about)
			if err != nil || view.Known != known || known < highest {
				t.Fatalf("round %d step %d after %s: known %d (model %d), highest completion %d, %v", round, step, kind, view.Known, known, highest, err)
			}
			for id := range superseded {
				if b.view(id).State != Superseded {
					t.Fatalf("round %d step %d: %s left supersession", round, step, id)
				}
			}
		}
	}
	for _, name := range []string{"start true", "start false", "complete true", "abandon true", "propose true", "propose false", "approve true", "approve false"} {
		if reached[name] < 20 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}

func runningTop(running map[string]uint64) uint64 {
	top := uint64(0)
	for _, revision := range running {
		top = max(top, revision)
	}
	return top
}

func TestARetiredCompletionStillBoundsACorrection(t *testing.T) {
	b := open(t, testLimits)
	b.completed(files("a", 3))
	b.ok("retired", b.r.Retire("w1", "a", RetireByOperator))
	b.ok("a start at a revision reported too high", b.r.Start(files("b", 9)))
	b.ok("abandoned", b.r.Abandon("w1", "b", ByOperator))
	about := b.about(files("a", 3))
	refused(t, "below a retired completion", second(b.r.ProposeRevisionCorrection(about, 9, 2, "x", alice)), ReasonBelowCompletion)
	b.ok("at the retired completion", second(b.r.ProposeRevisionCorrection(about, 9, 3, "x", alice)))
}

func TestOpenProposers(t *testing.T) {
	b := open(t, testLimits)
	b.ok("start", b.r.Start(files("a", 9)))
	b.ok("abandon", b.r.Abandon("w1", "a", ByOperator))
	if got := b.r.OpenProposers("w1"); len(got) != 0 {
		t.Errorf("no open correction %v", got)
	}
	b.ok("propose", second(b.r.ProposeRevisionCorrection(b.about(files("a", 9)), 9, 3, "x", alice)))
	if got := b.r.OpenProposers("w1"); len(got) != 1 || got[0] != "alice" {
		t.Errorf("open proposers %v", got)
	}
	if got := b.r.OpenProposers("w2"); len(got) != 0 {
		t.Errorf("another workspace %v", got)
	}
	var none *Registry
	if got := none.OpenProposers("w1"); len(got) != 0 {
		t.Errorf("a registry that is not built %v", got)
	}
}
