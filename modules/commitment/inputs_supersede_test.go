package commitment

import (
	"strings"
	"testing"
)

func TestAnApprovedInputIsSupersededByTwoPeople(t *testing.T) {
	r, ports, _, accts := inputsReady(t)
	accts.customers["ws/acct-c"] = "C"
	first := proposed(t, r, ports, attributionInput(1, "2026-01", "2026-12"))
	if _, err := approveInput(r, ports, first, "bob"); err != nil {
		t.Fatal(err)
	}
	pins := []InputPin{{Kind: InputAttribution, Number: 1, Digest: first.Digest}}
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-05", pins); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Input{
		func() Input { in := attributionInput(2, "2026-02", "2026-12"); in.Supersedes = 1; return in }(),
		func() Input { in := attributionInput(2, "2026-01", "2026-11"); in.Supersedes = 1; return in }(),
	} {
		if _, err := r.ProposeInput("ws", bad, ports); kind(err) != "rejected" {
			t.Fatalf("a supersede with other months: %v", err)
		}
	}
	for _, bad := range []int{2, 3, -1} {
		in := attributionInput(2, "2026-01", "2026-12")
		in.Supersedes = bad
		if _, err := r.ProposeInput("ws", in, ports); kind(err) != "invalid" {
			t.Fatalf("supersedes %d: %v", bad, err)
		}
	}
	next := attributionInput(2, "2026-01", "2026-12")
	next.Supersedes = 1
	next.Attribution.Mappings = append(next.Attribution.Mappings, Mapping{Account: "acct-c", Customer: "C"})
	second := proposed(t, r, ports, next)
	plain := next
	plain.Supersedes = 0
	if inputDigest("ws", plain) == second.Digest || inputDigest("ws", allocationInput(1, "2026-01", "2026-12")) != pinnedInputPrint {
		t.Fatal("supersedes is printed only when set")
	}
	if _, err := approveInput(r, ports, second, "alice"); kind(err) != "rejected" {
		t.Fatalf("self-approval: %v", err)
	}
	done, err := approveInput(r, ports, second, "bob")
	if err != nil || done.Status != InputApproved {
		t.Fatalf("supersede: %+v %v", done, err)
	}
	versions, _ := r.InputVersions("ws", InputAttribution, "aws", "payer-1")
	if versions[0].Status != InputSuperseded || versions[1].Status != InputApproved {
		t.Fatalf("statuses: %s %s", versions[0].Status, versions[1].Status)
	}
	got, _ := r.Inputs("ws", "aws", "payer-1", "2026-05")
	if len(got.Inputs) != 1 || got.Inputs[0].Number != 2 || len(got.Inputs[0].Attribution.Mappings) != 3 {
		t.Fatalf("in force: %+v", got.Inputs)
	}
	if err := r.CheckInputs("ws", "aws", "payer-1", "2026-05", pins); refusal(err) != ReasonEvidenceStale {
		t.Fatalf("a pin of the superseded version: %v", err)
	}
	again := attributionInput(3, "2026-01", "2026-12")
	again.Supersedes = 1
	if _, err := r.ProposeInput("ws", again, ports); kind(err) != "rejected" {
		t.Fatalf("superseding a superseded version: %v", err)
	}
	overlap := attributionInput(3, "2026-12", "2027-02")
	view := proposed(t, r, ports, overlap)
	if _, err := approveInput(r, ports, view, "bob"); refusal(err) != ReasonInputOverlap {
		t.Fatalf("overlap with the superseding version: %v", err)
	}
}

func TestAPendingInputIsRejectedByAnApprover(t *testing.T) {
	r, ports, rights, _ := inputsReady(t)
	view := proposed(t, r, ports, allocationInput(1, "2026-01", "2026-12"))
	if _, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 1, "wrong bearer", "alice", ports); kind(err) != "rejected" {
		t.Fatalf("the author rejects: %v", err)
	}
	rights.set("ws", "bob", RightApprove, false)
	if _, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 1, "wrong bearer", "bob", ports); refusal(err) != ReasonRightMissing {
		t.Fatalf("without the right: %v", err)
	}
	rights.set("ws", "bob", RightApprove, true)
	for _, reason := range []string{"", "bad\nline", strings.Repeat("a", maxReasonBytes+1), "\xff"} {
		if _, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 1, reason, "bob", ports); kind(err) != "invalid" {
			t.Fatalf("reason %q: %v", reason, err)
		}
	}
	done, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 1, "wrong bearer", "bob", ports)
	if err != nil || done.Status != InputWithdrawn || done.RejectedBy != "bob" || done.Rejection != "wrong bearer" {
		t.Fatalf("reject: %+v %v", done, err)
	}
	if again, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 1, "wrong bearer", "bob", ports); err != nil || again.RejectedBy != "bob" {
		t.Fatalf("repeat: %v", err)
	}
	if _, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 1, "other", "bob", ports); kind(err) != "rejected" {
		t.Fatalf("a changed repeat: %v", err)
	}
	if _, err := approveInput(r, ports, view, "bob"); kind(err) != "rejected" {
		t.Fatalf("approve a rejected version: %v", err)
	}
	next := proposed(t, r, ports, allocationInput(2, "2026-01", "2026-12"))
	if _, err := approveInput(r, ports, next, "bob"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 2, "late", "carol", ports); kind(err) != "rejected" {
		t.Fatalf("reject an approved version: %v", err)
	}
	if _, err := r.RejectInput("ws", InputAllocation, "aws", "payer-1", 9, "late", "bob", ports); kind(err) != "not_found" {
		t.Fatalf("reject nothing: %v", err)
	}
}
