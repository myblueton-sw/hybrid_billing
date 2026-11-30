package server

import (
	"errors"
	"fmt"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

func TestARevisionReportedTooHighThenCorrected(t *testing.T) {
	w := newCollectWorld(t, nil).ready()
	high := w.adapter(sourcesim.FaultPlan{ReportedRevision: 7})
	high.before = func(n int) error {
		if n == 2 {
			return connectors.AccessLoss{Reason: connectors.PermissionWithdrawn}
		}
		return nil
	}
	first, err := w.run(request("too-high", connectors.FetchCosts, september))
	if err != nil || first.State != connectors.Interrupted || first.Stored != 3 || w.view("too-high").Spec.Revision != 7 {
		t.Fatalf("the run at the revision reported too high: %+v %v", first, err)
	}
	about := w.view("too-high").Subject
	w.adapter(sourcesim.FaultPlan{})
	if _, err := w.run(request("blocked", connectors.FetchCosts, september)); !errors.Is(err, connectors.ErrRejected) {
		t.Errorf("a run at the true revision before the correction: %v", err)
	}
	alice := connectors.Actor{ID: "alice", Kind: connectors.ActorHuman}
	bob := connectors.Actor{ID: "bob", Kind: connectors.ActorHuman}
	var refusal connectors.Refusal
	if _, err := w.s.connectors.ProposeRevisionCorrection(about, 7, 1, "the source restated revision 7 as 1", alice); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonRunningAbove {
		t.Errorf("a correction while the too-high collection is interrupted: %v", err)
	}
	if err := w.s.connectors.Abandon("w1", "too-high", connectors.ByOperator); err != nil {
		t.Fatal(err)
	}
	proposed, err := w.s.connectors.ProposeRevisionCorrection(about, 7, 1, "the source restated revision 7 as 1", alice)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.s.connectors.ApproveRevisionCorrection(about, proposed.Proposal, alice); !errors.As(err, &refusal) || refusal.Reason != connectors.ReasonSelfApproval {
		t.Errorf("self-approval: %v", err)
	}
	theirs := about
	theirs.WorkspaceID = "w2"
	if _, err := w.s.connectors.ApproveRevisionCorrection(theirs, proposed.Proposal, bob); !errors.Is(err, connectors.ErrNotFound) {
		t.Errorf("an approval through another workspace: %v", err)
	}
	if _, err := w.s.connectors.ApproveRevisionCorrection(about, proposed.Proposal, bob); err != nil {
		t.Fatal(err)
	}
	second, err := w.run(request("corrected", connectors.FetchCosts, september))
	if err != nil || second.State != connectors.Completed || second.Restated != 3 || second.Stored != 2 || second.Unstored != 0 || second.Duplicates != 0 {
		t.Fatalf("the run at the corrected revision: %+v %v", second, err)
	}
	effective, err := w.s.connectors.Effective(about)
	if err != nil || effective.Known != 1 || effective.Collection == nil || effective.Collection.Spec.ID != "corrected" || effective.Stale || effective.Countable {
		t.Errorf("the subject after the correction: %+v %v", effective, err)
	}
	if len(effective.Corrections) != 1 || effective.Corrections[0].Proposer != "alice" || effective.Corrections[0].Approver != "bob" || effective.Corrections[0].To != 1 {
		t.Errorf("the correction is not shown: %+v", effective.Corrections)
	}
	sink := sourceenvelope.Connection{ID: "conn-sim", Workspace: "w1", Source: connectors.EnvelopeSource(sourcesim.Provider, sourcesim.Account), Scopes: []string{sourcesim.Parent}}
	for row := 1; row <= 5; row++ {
		id := fmt.Sprintf("row-2026-09-%03d", row)
		versions, err := w.s.envelopes.Revisions(sink, sourcesim.Parent, id)
		if err != nil || len(versions) != 1 {
			t.Errorf("%s is stored %d times: %v", id, len(versions), err)
		}
	}
	again, err := w.run(request("again", connectors.FetchCosts, september))
	if err != nil || again.State != connectors.Completed || again.Restated != 3 || again.Duplicates != 2 || again.Unstored != 0 {
		t.Errorf("a later run of the same source: %+v %v", again, err)
	}
	if view, _ := w.s.connectors.Effective(about); view.Collection.Spec.ID != "corrected" || len(view.Others) != 1 || view.Others[0].Standing != connectors.Duplicate {
		t.Errorf("the later run is not a duplicate of the effective one: %+v", view)
	}
}
