package server

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func (w intakeWorld) focusCounted(t *testing.T) {
	t.Helper()
	w.focusAdopted(t)
	w.expect(t, "the fixture upload", w.focusUpload("USD=0.2", focusFixture(t)), http.StatusOK, "")
	w.expect(t, "a publication", w.run(w.b, ik(intakePublishKind), intakeTarget, map[string]string{"provider": w.provider, "scope": focusScope, "period": "2026-10", "expected": "0"}), http.StatusOK, "")
	ran := w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.focusRunFields("focus-oct"))
	if fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("the FOCUS run is not counted: %s", ran.raw)
	}
}

func prepareFields(run, field, total string) map[string]string {
	return map[string]string{"run": run, "document": "provider-invoice-1", "document_revision": "1", "currency": "USD", "field": field, "total": total}
}

func focusCapture(w intakeWorld, run, scope, period, currency string) (candidateCaptureBinding, pricingpolicy.Record) {
	var policy pricingpolicy.Record
	policy.Proposal.Spec.Policy.CostBasis = rating.Billed
	policy.Proposal.Spec.Policy.Currency = currency
	return candidateCaptureBinding{SourceRun: run, Binding: normalizedBinding{Provider: w.provider, Scope: scope, Period: period}}, policy
}

func TestACountedFocusRunBecomesAnEligibleInputForCapture(t *testing.T) {
	w := intakeSetup(t)
	w.focusCounted(t)
	third := w.as(Admin3Login)
	w.expect(t, "a person without the reconciliation right", w.run(third, "input.prepare", "focus-review", prepareFields("focus-oct", "billed_cost", "0.2")), http.StatusForbidden, string(commands.PermissionDenied))
	w.must(w.s.grantReconcile(SampleAdmin3, w.s.clock()))
	confirmer := confirmCapability(t, w.world, SampleAdmin3, Admin3Login)
	own := w.run(confirmer, "input.prepare", "focus-own", prepareFields("focus-oct", "billed_cost", "0.2"))
	w.ok(t, "a review the confirmer prepared", own, inputreview.Awaiting, "")
	w.expect(t, "the preparer confirming", w.run(confirmer, "input.confirm_publish", "focus-own", map[string]string{"digest": fieldOf(own, "digest"), "scope_revision": "0"}), http.StatusForbidden, string(commands.PermissionDenied))
	w.expect(t, "a second review of the same document revision", w.run(w.a, "input.prepare", "focus-dup", prepareFields("focus-oct", "billed_cost", "0.2")), http.StatusConflict, string(commands.EvidenceStale))
	fields := prepareFields("focus-oct", "billed_cost", "0.2")
	fields["document"] = "provider-invoice-2"
	prepared := w.run(w.a, "input.prepare", "focus-review", fields)
	w.ok(t, "prepared", prepared, inputreview.Awaiting, "")
	if fieldOf(prepared, "mode") != enteredDocument || fieldOf(prepared, "method") != countedInputMethod || fieldOf(prepared, "document_total") != "0.2" || fieldOf(prepared, "account") != focusScope || fieldOf(prepared, "recorded_verdict") != inputreview.Match {
		t.Fatalf("the prepared review: %s", prepared.raw)
	}
	held := w.s.inputReviews.bindings[[2]string{SampleWorkspace, "focus-review"}]
	if held == nil || !held.Exact || held.Preparer != SampleAdmin || len(held.Parts) != 2 || held.Parts[0].Amount != "0.300001" && held.Parts[1].Amount != "0.300001" {
		t.Fatalf("the counted binding %+v", held)
	}
	if _, err := w.s.inputReviews.basis.Run(SampleWorkspace, held.Spec.ID); err == nil {
		t.Fatal("a FOCUS basis run entered the source-profile registry")
	}
	again := w.run(w.a, "input.prepare", "focus-review", fields)
	if fieldOf(again, "digest") != fieldOf(prepared, "digest") {
		t.Fatalf("a repeated prepare: %s", again.raw)
	}
	fields["total"] = "0.3"
	w.expect(t, "the same review with another total", w.run(w.a, "input.prepare", "focus-review", fields), http.StatusConflict, string(commands.EvidenceStale))
	confirmed := w.run(confirmer, "input.confirm_publish", "focus-review", map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"})
	w.ok(t, "confirmed by a second person", confirmed, inputreview.Eligible, "")
	owned, policy := focusCapture(w, "focus-oct", focusScope, "2026-10", "USD")
	provenance, err := w.s.currentCaptureInputLocked(SampleWorkspace, "focus-review", fieldOf(prepared, "digest"), 1, owned, policy)
	if err != nil || provenance.SourceRun != "focus-oct" || provenance.Document != "provider-invoice-2" {
		t.Fatalf("the capture precondition %+v %v", provenance, err)
	}
	owned.SourceRun = "focus-other"
	if _, err := w.s.currentCaptureInputLocked(SampleWorkspace, "focus-review", fieldOf(prepared, "digest"), 1, owned, policy); !isCode(err, commands.PrerequisiteFailed) {
		t.Fatalf("another source run %v", err)
	}
	owned, policy = focusCapture(w, "focus-oct", focusScope, "2026-10", "EUR")
	if _, err := w.s.currentCaptureInputLocked(SampleWorkspace, "focus-review", fieldOf(prepared, "digest"), 1, owned, policy); !isCode(err, commands.PrerequisiteFailed) {
		t.Fatalf("another policy currency %v", err)
	}
}

func TestCountedInputReviewsRefuseWhatIsNotCountedOrDoesNotAddUp(t *testing.T) {
	w := intakeSetup(t)
	w.focusCounted(t)
	cases := []struct {
		name, run, field, total string
		status                  int
		code                    commands.Code
	}{
		{"a missing run", "focus-none", "billed_cost", "0.2", http.StatusConflict, commands.EvidenceStale},
		{"a cost field that is not billed", "focus-oct", "effective_cost", "0.2", http.StatusUnprocessableEntity, commands.InvalidRequest},
		{"an unknown field", "focus-oct", "billed", "0.2", http.StatusUnprocessableEntity, commands.InvalidRequest},
		{"a total beyond the profile", "focus-oct", "billed_cost", "0.0000000000000000001", http.StatusUnprocessableEntity, commands.InvalidRequest},
	}
	for _, c := range cases {
		w.expect(t, c.name, w.run(w.a, "input.prepare", "focus-"+c.run+"-"+c.field, prepareFields(c.run, c.field, c.total)), c.status, string(c.code))
	}
	euro := prepareFields("focus-oct", "billed_cost", "0.2")
	euro["currency"] = "EUR"
	w.expect(t, "a document in another currency", w.run(w.a, "input.prepare", "focus-euro", euro), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	differs := w.run(w.a, "input.prepare", "focus-differs", prepareFields("focus-oct", "billed_cost", "0.25"))
	w.ok(t, "a total that differs", differs, inputreview.Blocked, "")
	if fieldOf(differs, "recorded_verdict") != inputreview.Difference {
		t.Fatalf("%s", differs.raw)
	}
	if _, err := w.s.inputReviews.prepareCountedLocked("other-workspace", "focus-oct", "focus-foreign", []byte(`{}`)); err == nil {
		t.Fatal("another workspace prepared")
	}
	if _, _, err := w.s.inputReviews.countedRunLocked("other-workspace", "focus-oct"); err != errCandidateConflict {
		t.Fatalf("another workspace's run answers %v", err)
	}
	if _, _, err := w.s.inputReviews.countedRunLocked(SampleWorkspace, "focus-none"); err != errCandidateConflict {
		t.Fatalf("a missing run answers %v", err)
	}
}

func TestACountedSyntheticReviewGoesStaleWhenItsRunIsReplaced(t *testing.T) {
	w := intakeSetup(t)
	w.published(t)
	w.expect(t, "a run", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("aug-1")), http.StatusOK, "")
	w.expect(t, "a second run", w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.runFields("aug-2")), http.StatusOK, "")
	w.expect(t, "an uncounted run", w.run(w.a, "input.prepare", "aug-review-2", prepareFields("aug-2", "billed", "15")), http.StatusConflict, string(commands.EvidenceStale))
	prepared := w.run(w.a, "input.prepare", "aug-review", prepareFields("aug-1", "billed", "15"))
	w.ok(t, "prepared", prepared, inputreview.Awaiting, "")
	held := w.s.inputReviews.bindings[[2]string{SampleWorkspace, "aug-review"}]
	if held == nil || held.Exact || held.Spec.Total != "15" {
		t.Fatalf("the synthetic counted binding %+v", held)
	}
	if _, _, err := w.s.inputReviews.currentEvidenceLocked(SampleWorkspace, "aug-review"); err != nil {
		t.Fatalf("current evidence %v", err)
	}
	w.expect(t, "replace propose", w.run(w.a, nz(replaceProposeKind), normalizeRunTarget+"aug-2", nil), http.StatusOK, "")
	w.expect(t, "replace approve", w.run(w.b, nz(replaceApproveKind), normalizeRunTarget+"aug-2", nil), http.StatusOK, "")
	if _, _, err := w.s.inputReviews.currentEvidenceLocked(SampleWorkspace, "aug-review"); err != errCandidateConflict {
		t.Fatalf("a replaced run is still current %v", err)
	}
	member, _, _ := provisionInputCapability(t, w.world, inputauthority.Confirm)
	w.expect(t, "confirming a replaced run", w.runWith(member, w.s.Revision(), "input.confirm_publish", "aug-review", map[string]string{"digest": fieldOf(prepared, "digest"), "scope_revision": "0"}), http.StatusConflict, string(commands.EvidenceStale))
}

func TestTheSourcePacketPathAndDocumentTotalsFollowTheFocusProfile(t *testing.T) {
	w := intakeSetup(t)
	w.focusCounted(t)
	p := w.s.chargeProducer
	packet := sourcePacket{Mode: "synthetic", CostField: "billed_cost", CurrencyField: "billing_currency"}
	packet.Run.Mapping = normalize.MappingKey{Provider: w.provider, SourceVersion: focusExport, Target: p.focus.target.ID}
	if _, err := p.prepareSource(packet); err != errCandidateInvalid {
		t.Fatalf("a FOCUS source packet %v", err)
	}
	packet.Run.Mapping.Target = p.target.ID
	if _, err := p.prepareSource(packet); err != errCandidateInvalid {
		t.Fatalf("a FOCUS source version on the synthetic target %v", err)
	}
	if profile, known := p.profileNamed("focus-exact"); !known || profile.ID() != "focus-exact" {
		t.Fatal("the FOCUS profile by name")
	}
	if profile, known := p.profileNamed(""); !known || profile.ID() != p.sourceProfile.ID() {
		t.Fatal("the source profile by name")
	}
	if _, known := p.profileNamed("unknown-profile"); known {
		t.Fatal("an unknown profile")
	}
	status, err := p.intake.Status(focusSubject(w))
	w.must(err)
	view, err := p.intake.Manifest(focusSubject(w), status.Latest)
	w.must(err)
	records, err := p.intake.Records(focusSubject(w), view.Number, 0, 10)
	w.must(err)
	profile, err := p.artifactProfile(SampleWorkspace, records)
	if err != nil || profile.ID() != "focus-exact" {
		t.Fatalf("the artifact profile %v %v", profile.ID(), err)
	}
	if _, err := p.artifactProfile("other-workspace", records); err == nil {
		t.Fatal("another workspace's artifact profile")
	}
	var raw []sourceRawRow
	for _, record := range records {
		raw = append(raw, sourceRawRow{Key: record.Key, Cells: []sourceCell{{Name: "BilledCost", Text: record.Amount}}})
	}
	data, err := json.Marshal(raw)
	w.must(err)
	source := evidence.ArtifactView{Spec: evidence.ArtifactSpec{WorkspaceID: SampleWorkspace, ID: "focus-source", Kind: evidence.SourceOriginal, Version: "r1"}}
	decoded, err := w.s.preserve.decodeSource(source, data, records)
	if err != nil || decoded.Spec.Sums["USD"] != "0.2" {
		t.Fatalf("a FOCUS source decodes under its profile %+v %v", decoded.Spec.Sums, err)
	}
	source.Spec.WorkspaceID = "other-workspace"
	if _, err := w.s.preserve.decodeSource(source, data, records); err == nil {
		t.Fatal("another workspace's artifacts decoded")
	}
	subject := intake.Subject{WorkspaceID: SampleWorkspace, Provider: "aws", Scope: "acct-1", Period: "2026-10", Purpose: intake.PurposeDocument}
	spec := intake.Spec{ID: "doc-exact", Subject: subject, Document: "inv-exact", Kind: intake.LocatorKeys, Revision: 1, Bytes: hexOf("doc-exact"), Role: intake.Original, Holds: intake.Rows,
		Chunks: 1, Rows: 2, Sums: map[string]string{"USD": "20.0000002"}, Totals: intake.CallerComputed, Size: 100, Expanded: 200, Location: "store:doc-exact",
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Sender: "aws", Recipient: "acct-1", OriginalNumber: "inv-exact",
		StatedTotals: map[string]string{"USD": "10.0000001"}, Uploader: intake.Actor{ID: "uploader:1", Kind: intake.Human}, Profile: "focus-exact"}
	exact := []intake.Record{documentRecord("total", "10.0000001", intake.EntryTotal), documentRecord("l1", "10.0000001", intake.EntryLine)}
	if _, _, err := p.intake.Register(spec); err != nil {
		t.Fatal(err)
	}
	if _, err := p.intake.Stage(SampleWorkspace, "doc-exact", 1, exact); err != nil {
		t.Fatal(err)
	}
	if state, gaps, err := p.intake.Seal(SampleWorkspace, "doc-exact"); err != nil || state != intake.Sealed {
		t.Fatal(state, gaps, err)
	}
	if _, err := p.intake.Publish(subject, 0); err != nil {
		t.Fatal(err)
	}
	ref := reconcile.DocumentRef{Issuer: "aws", Account: "acct-1", Period: "2026-10", Document: "inv-exact", Revision: 1, Currency: "USD"}
	total, err := reconcileDocuments{s: w.s}.Total(SampleWorkspace, ref)
	if err != nil || total.Total != "10.0000001" {
		t.Fatalf("a FOCUS-profile document total %+v %v", total, err)
	}
}

func focusSubject(w intakeWorld) intake.Subject {
	return intake.Subject{WorkspaceID: SampleWorkspace, Provider: w.provider, Scope: focusScope, Period: "2026-10"}
}

func confirmCapability(t *testing.T, f world, recipient, login string) actor {
	t.Helper()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	fields := authorityTimes(f)
	proposed := f.run(root, "input_authority.propose_console", "console-confirm", fields)
	f.ok(t, "console proposal", proposed, inputauthority.Pending, "")
	ceiling := authorityApprove(f, second, "console-confirm", proposed)
	f.ok(t, "console approval", ceiling, inputauthority.Applied, "")
	fields["recipient"], fields["ceiling"] = recipient, field(ceiling, "grant")
	human := f.run(root, "input_authority.propose_human", "human-confirm", fields)
	f.ok(t, "human proposal", human, inputauthority.Pending, "")
	f.ok(t, "human approval", authorityApprove(f, second, "human-confirm", human), inputauthority.Applied, "")
	return f.as(login)
}
