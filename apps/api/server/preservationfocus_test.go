package server

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
)

type focusCharge struct {
	focusBilling
	candidate chargeCandidate
	request   reply
}

func focusRequested(t *testing.T) focusCharge {
	t.Helper()
	w := focusBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "focus-bm", focusMapping(t, w.world), nil)
	spec := focusPolicy()
	spec.Profile.ID = "focus-exact"
	digest := w.policy(t, "focus-bp", spec, nil)
	w.ok(t, "linked", linkRecord(w.world, w.maker, "focus-bm", "focus-dec", "2026-12-01"), "linked", "")
	w.ok(t, "captured", w.capture("focus-c", "focus-bm", "focus-bp", digest, w.input), "captured", "")
	candidate := w.candidate(t, "focus-c")
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	approvalAdminister(t, w.s, approvals.Proposal{ID: "charge-governor", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3})
	ceiling := provisionRequestCeiling(t, w.world)
	chargeRequestGrant(t, w.world, SampleAdmin3, "requester", field(ceiling, "grant"))
	chargeDecisionGrant(t, w.world, SampleAdmin, "decider")
	limit := financialAuthorityFields(w.world)
	limit["recipient"], limit["limit"] = SampleAdmin, "1000"
	proposed := w.world.run(w.as(Admin2Login), "financial_authority.propose", "focus-limit", limit)
	w.ok(t, "limit proposal", proposed, approvals.StatePending, "")
	w.ok(t, "limit confirm", w.world.run(w.as(Admin3Login), "financial_authority.confirm", "focus-limit", map[string]string{"digest": field(proposed, "digest")}), approvals.StateConfirmed, "")
	requested := w.runWith(w.as(Admin3Login), w.s.Revision(), "financial_charge.request", "focus-charge", map[string]string{"candidate": "focus-c", "digest": candidate.Digest})
	w.ok(t, "requested", requested, approvals.StatePending, "")
	return focusCharge{focusBilling: w, candidate: candidate, request: requested}
}

func TestAFocusChargeSealsAtApprovalPreviewsAndDeclaresItsReproduction(t *testing.T) {
	c := focusRequested(t)
	approver := c.as(AdminLogin)
	c.ok(t, "approved by another person", c.world.run(approver, "financial_charge.approve", "focus-charge", map[string]string{"digest": field(c.request, "digest")}), approvals.StateApproved, "")
	bundle, err := c.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "focus-charge"))
	c.must(err)
	inspection, err := c.s.preserve.registry.Inspect(SampleWorkspace, bundle.Spec.ID)
	c.must(err)
	if bundle.Spec.Linked != "" || inspection.Verdict != evidence.Held || bundle.Spec.Customer != c.candidate.Envelope.Input.Customer || bundle.Spec.Period != "2026-12" {
		t.Fatalf("the FOCUS bundle %+v", bundle.Spec)
	}
	roles := map[evidence.Kind][]string{}
	for _, item := range bundleItems(t, c.s.preserve, bundle.Spec.ID) {
		roles[item.Role] = append(roles[item.Role], item.Artifact)
	}
	spec := bundle.Spec
	spec.Items = bundleItems(t, c.s.preserve, spec.ID)
	linked, err := c.s.preserve.linker.Verify(evidencelink.Request{Bundle: spec, Run: "focus-dec"})
	if err != nil || !linked.Reproducible {
		t.Fatalf("the FOCUS bundle's links %+v %v", linked, err)
	}
	originals := roles[evidence.SourceOriginal]
	if len(originals) != 1 || len(roles[evidence.InputManifest]) != 2 || len(roles[evidence.Result]) != 1 {
		t.Fatalf("the FOCUS bundle items %v", roles)
	}
	upload, err := c.s.chargeProducer.intake.Artifact(SampleWorkspace, originals[0])
	c.must(err)
	kept, err := c.s.preserve.registry.Artifact(SampleWorkspace, originals[0])
	c.must(err)
	if upload.Spec.Profile != "focus-exact" || kept.Spec.Digest != upload.Spec.Bytes || kept.Spec.Version != sourceVersion(upload.Spec.Revision) {
		t.Fatalf("the sealed FOCUS original %+v %+v", upload.Spec, kept.Spec)
	}
	preview := previewBody(t, c.previewGet(approver, "focus-charge"))
	if preview.Request != "focus-charge" || preview.Net != "0.2" || preview.Currency != "USD" {
		t.Fatalf("the FOCUS preview %+v", preview)
	}
	replayed := reproduceCall(c.world, approver, preservationBundle+bundle.Spec.ID, nil)
	if replayed.status != 200 || field(replayed, "outcome") != "not_reproducible" || field(replayed, "reason") != "not_linked" {
		t.Fatalf("the FOCUS reproduction %s", replayed.raw)
	}
}

func TestFocusSealSourcesRefuseWhatTheyCannotProve(t *testing.T) {
	c := focusRequested(t)
	p, charges := c.s.preserve, c.s.chargeProducer
	run, err := charges.normal.Run(SampleWorkspace, "focus-dec")
	c.must(err)
	c.s.domain.Lock()
	defer c.s.domain.Unlock()
	items, ordered, err := p.runSources(SampleWorkspace, "focus-dec", run)
	if err != nil || !ordered || len(items) != 1 || items[0].Role != evidence.SourceOriginal {
		t.Fatalf("the FOCUS seal sources %+v %v", items, err)
	}
	if _, _, err := p.runSources(SampleWorkspace, "focus-other", run); err != errCandidateInvalid {
		t.Fatalf("another run's view %v", err)
	}
	if _, _, err := p.runSources("other-workspace", "focus-dec", run); err != errCandidateInvalid {
		t.Fatalf("another workspace %v", err)
	}
	other := run
	other.ProfileID = charges.sourceProfile.ID()
	if _, _, err := p.runSources(SampleWorkspace, "focus-dec", other); err != errCandidateInvalid {
		t.Fatalf("another profile %v", err)
	}
	other = run
	other.Spec.Mapping.SourceVersion = syntheticSources
	if _, _, err := p.runSources(SampleWorkspace, "focus-dec", other); err != errCandidateInvalid {
		t.Fatalf("a FOCUS run read as a source packet %v", err)
	}
	upload := items[0].Artifact
	view, err := p.registry.Artifact(SampleWorkspace, upload)
	c.must(err)
	taken, err := charges.intake.Artifact(SampleWorkspace, upload)
	c.must(err)
	if view.Spec.Digest != taken.Spec.Bytes || len(view.Instances) == 0 {
		t.Fatalf("the kept original %+v %s", view, taken.Spec.Bytes)
	}
	if _, err := p.registry.DeleteArtifact(SampleWorkspace, upload, evidence.WrongRegistration); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.runSources(SampleWorkspace, "focus-dec", run); err != errSealDigest {
		t.Fatalf("a deleted original %v", err)
	}
	if sealFailure(errSealDigest).(*commands.Failure).Code != commands.EvidenceStale {
		t.Fatal("a seal digest failure is not stale")
	}
}

func TestFocusSealSourcesNeedTheKeptUploadOriginal(t *testing.T) {
	c := focusRequested(t)
	p := c.s.preserve
	run, err := c.s.chargeProducer.normal.Run(SampleWorkspace, "focus-dec")
	c.must(err)
	c.s.domain.Lock()
	defer c.s.domain.Unlock()
	items, _, err := p.runSources(SampleWorkspace, "focus-dec", run)
	if err != nil || len(items) != 1 {
		t.Fatalf("the FOCUS seal sources %+v %v", items, err)
	}
	upload := items[0].Artifact
	taken, err := c.s.chargeProducer.intake.Artifact(SampleWorkspace, upload)
	c.must(err)
	view, err := p.registry.Artifact(SampleWorkspace, upload)
	c.must(err)
	body, err := p.bytesOf(view)
	c.must(err)
	registry, store := p.registry, p.store
	defer func() { p.registry, p.store = registry, store }()
	for _, tc := range []struct {
		name    string
		kind    evidence.Kind
		version string
		body    []byte
		want    error
	}{
		{"the same original", evidence.SourceOriginal, sourceVersion(taken.Spec.Revision), body, nil},
		{"another kind", evidence.Module, sourceVersion(taken.Spec.Revision), body, errSealDigest},
		{"another version", evidence.SourceOriginal, sourceVersion(taken.Spec.Revision + 1), body, errSealDigest},
		{"other bytes", evidence.SourceOriginal, sourceVersion(taken.Spec.Revision), append(slices.Clone(body), '\n'), errSealDigest},
		{"a missing original", "", "", nil, errSealDigest},
	} {
		m := newModuleEvidence(t)
		p.registry, p.store = m.registry, m.store
		if tc.kind != "" {
			digest := evidencelink.Digest(tc.body)
			receipt, err := m.store.Put(SampleWorkspace, upload, digest, int64(len(tc.body)), bytes.NewReader(tc.body))
			c.must(err)
			spec := evidence.ArtifactSpec{WorkspaceID: SampleWorkspace, ID: upload, Kind: tc.kind, Version: tc.version, Digest: digest, Size: int64(len(tc.body)),
				Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}
			_, err = m.registry.Register(spec)
			c.must(err)
		}
		if _, _, err := p.runSources(SampleWorkspace, "focus-dec", run); err != tc.want {
			t.Fatalf("%s %v", tc.name, err)
		}
	}
	if sealFailure(errSealDigest).(*commands.Failure).Code != commands.EvidenceStale {
		t.Fatal("a missing original is not stale")
	}
}

func TestAFocusChargeKeepsFourEyesAndRefusesARepublishedManifest(t *testing.T) {
	c := focusRequested(t)
	decision := map[string]string{"digest": field(c.request, "digest")}
	c.code(t, "the requester approving", c.world.run(c.as(Admin3Login), "financial_charge.approve", "focus-charge", decision), http.StatusForbidden, string(commands.PermissionDenied))
	in := c.intake
	in.b = c.as(Admin2Login)
	december := strings.NewReplacer("2026-10-", "2026-12-", "2026-11-01", "2027-01-01").Replace(focusFixture(t)) + focusFineRow
	values := in.params("2026-12", 2, "USD="+focusFineTotal)
	values.Set("scope", focusScope)
	values.Set("source_version", focusExport)
	values.Set("mapping_target", c.s.chargeProducer.focus.target.ID)
	values.Set("cost_field", "BilledCost")
	values.Set("currency_field", "BillingCurrency")
	in.expect(t, "a corrected upload", in.send(in.a, "/api/v1/intake/uploads", values, december), http.StatusOK, "")
	in.expect(t, "a republication", in.run(in.b, ik(intakePublishKind), intakeTarget, map[string]string{"provider": in.provider, "scope": focusScope, "period": "2026-12", "expected": "1"}), http.StatusOK, "")
	c.code(t, "approval over a republished manifest", c.world.run(c.as(AdminLogin), "financial_charge.approve", "focus-charge", decision), http.StatusConflict, string(commands.EvidenceStale))
	if _, err := c.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "focus-charge")); err == nil {
		t.Fatal("a republished manifest was sealed")
	}
}
