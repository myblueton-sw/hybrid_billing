package claims

import "testing"

func TestAWithdrawnRevisionKeepsItsNumberAndIsNeverApproved(t *testing.T) {
	r, _ := openWith(t)
	if _, err := r.RecordEligibility("ws", "c1", 1, resale(), "author-1"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		workspace, contract string
		number              int
		actor, want         string
	}{
		{"ws", "c1", 1, "approver-1", "rejected"},
		{"ws", "c1", 2, "author-1", "not_found"},
		{"ws", "c9", 1, "author-1", "not_found"},
		{"other", "c1", 1, "author-1", "not_found"},
		{"ws", "c1", 0, "author-1", "invalid"},
		{"ws", "c1", 1, "", "invalid"},
	} {
		if _, err := r.WithdrawEligibility(tc.workspace, tc.contract, tc.number, tc.actor); kind(err) != tc.want {
			t.Errorf("%+v: %v", tc, err)
		}
	}
	view, err := r.WithdrawEligibility("ws", "c1", 1, "author-1")
	if err != nil || view.WithdrawnBy != "author-1" || view.WithdrawnAt.IsZero() || view.Number != 1 || view.Approver != "" {
		t.Fatalf("%+v %v", view, err)
	}
	if again, err := r.WithdrawEligibility("ws", "c1", 1, "author-1"); err != nil || again.WithdrawnAt != view.WithdrawnAt || again.WithdrawnBy != view.WithdrawnBy {
		t.Fatalf("a repeat %+v %v", again, err)
	}
	if _, err := r.ApproveEligibility("ws", "c1", 1, "approver-1"); kind(err) != "rejected" {
		t.Fatalf("an approval after withdrawal %v", err)
	}
	if _, err := r.RecordEligibility("ws", "c1", 1, resale(), "author-1"); err != nil {
		t.Fatalf("a repeat of the withdrawn record %v", err)
	}
	if read, err := r.Eligibility("ws", "c1", 1); err != nil || read.WithdrawnBy != "author-1" {
		t.Fatalf("read %+v %v", read, err)
	}
	eligible(t, r, "c1", 2, resale())
	if _, err := r.WithdrawEligibility("ws", "c1", 2, "author-1"); kind(err) != "rejected" {
		t.Fatalf("withdrawing an approved revision %v", err)
	}
	if d, err := r.Reserve("ws", monthly("a-1", "c1", "fee-1", "2026-03-01", "2026-04-01", "1"), "runner"); err != nil || d.Reason != "" {
		t.Fatalf("the later approved revision covers %+v %v", d, err)
	}
}
