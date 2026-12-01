package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
)

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestAV5CandidateKeepsItsBytesAfterTheTargetChange(t *testing.T) {
	p, b, r, _, pending := pricingFixture(t)
	a := pricingApprove(t, p, r, pending)
	got, err := p.captureGoverned(r, a.Proposal.Spec.Scope, a.Proposal.ID, a.Digest, "operator", "normalized", "governed", pricingBinding(b))
	if err != nil || got.Envelope.Schema != "hb_charge_candidate_v5" {
		t.Fatal(got.Envelope.Schema, err)
	}
	encoded, err := json.Marshal(got.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	if sum := sumOf(encoded); sum != "e7e3a684c077712831e7a702d19047e045ce114e5bfbc8b54cda19521c86b3cf" || got.Digest != sum {
		t.Fatalf("v5 envelope bytes changed: %s %s", sum, got.Digest)
	}
	again, err := p.captureGoverned(r, a.Proposal.Spec.Scope, a.Proposal.ID, a.Digest, "operator", "normalized", "governed", pricingBinding(b))
	if err != nil || again.Digest != got.Digest {
		t.Fatal("a v5 capture does not repeat", err)
	}
}

func TestASealedChargeBundleKeepsItsBytesAndReproducesAfterTheTargetChange(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	p := f.s.preserve
	f.ok(t, "approve", approveCharge(t, f, requester, decider, "charge-one", digest, nil), approvals.StateApproved, "")
	id := bundleID(SampleWorkspace, "charge-one")
	var lines []string
	for _, item := range bundleItems(t, p, id) {
		view, data := storedBytes(t, p, item.Artifact)
		if evidencelink.Digest(data) != view.Spec.Digest {
			t.Fatal(item.Artifact)
		}
		lines = append(lines, string(item.Role)+"="+view.Spec.Digest)
	}
	sort.Strings(lines)
	want := []string{
		"attribution=5e86e033a319aa3eb22dd43a01717c6383d636f713abdd913692ed914406dc53",
		"engine=dc41170b2ace958617eb221934b9dcb36a6b1b0535edb4d40dfd542efcb8c601",
		"input_manifest=cfd6b77afc5e09f8318fbd982ccd41054a5cb0d07e732546413eb08a0f736ad7",
		"input_manifest=e5fcae44bc0172b2fca4d8929f7c4a3368a0e3acefe0be73bc9e30a7bda76aaa",
		"mapping=2e0e076bc5a3c7ade551c5fdabf4bdf4555b92daf1500a99de1db9b2a3ad4775",
		"mapping=af5e49f4ca084f51be171a7c1bedae12aa04550956d199532acddef3a3990ffd",
		"policy=327389859500aa004fca4b5a2612a61eb836ab5c4c72134c3191f5b5d0a7d8c2",
		"policy=7c8db2e1d8bb78d13c1886b1a3e18749cf56cbbef7d2faec95ae41468ea4fb74",
		"result=a17508f08904b173581e803e25754575061c5c5339f6b3b183ff46a055d92414",
		"source_original=bdcc0c92e2bcd1ea1d76808bec508b28f3b4a3f17ead21cff87ff8bfc7e0f7e4",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sealed bundle bytes changed:\n%s", strings.Join(lines, "\n"))
	}
	again, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	if err != nil || again.Outcome != evidencelink.Reproduced {
		t.Fatalf("reproduction %+v %v", again, err)
	}
	if f.s.chargeProducer.target.BillingStart != "" || f.s.chargeProducer.target.BillingEnd != "" {
		t.Fatal("the sample target gained a billing pair retroactively")
	}
}
