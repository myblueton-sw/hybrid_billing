package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcefile"
	"github.com/myblueton-sw/hybrid_billing/packages/contracts/focus"
)

func widened(t *testing.T, extra map[string]string) string {
	t.Helper()
	lines := strings.Split(strings.TrimRight(focusFixture(t), "\n"), "\n")
	names := make([]string, 0, len(extra))
	for name := range extra {
		names = append(names, name)
	}
	for index := range lines {
		for _, name := range names {
			if index == 0 {
				lines[index] += "," + name
			} else {
				lines[index] += "," + extra[name]
			}
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func hexSum(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func (w intakeWorld) declareIgnoring(ignored string) reply {
	return w.run(w.a, nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": w.provider, "source_version": focusExport, "expected": "0", "ignored_columns": ignored})
}

func TestTheIgnorableColumnsAreFocusColumnsOutsideTheSubsetAndAwsExtras(t *testing.T) {
	w := intakeSetup(t)
	known := w.s.chargeProducer.ignorableColumns(focusExport)
	for _, name := range []string{"RegionId", "AvailabilityZone", "SkuMeter", "x_Discounts", "x_Operation", "x_ServiceCode"} {
		if !known[name] {
			t.Errorf("%s is not ignorable", name)
		}
	}
	for _, entry := range w.s.chargeProducer.focus.entries {
		if entry.Source != "" && known[entry.Source] {
			t.Errorf("the mapped source %s is ignorable", entry.Source)
		}
	}
	if len(focus.Columns12()) != 57 || len(known) != 57-28+3 {
		t.Fatalf("columns %d ignorable %d", len(focus.Columns12()), len(known))
	}
	if len(w.s.chargeProducer.ignorableColumns(syntheticCloud)) != 0 {
		t.Fatal("the synthetic source has ignorable columns")
	}
}

func TestIgnoredColumnsAreAdmittedStoredWholeAndNormalizedWhileOthersAreRefused(t *testing.T) {
	w := intakeSetup(t)
	for name, ignored := range map[string]string{
		"unsorted":        "x_Operation,RegionId",
		"twice":           "RegionId,RegionId",
		"unknown":         "RegionId,x_Unknown",
		"a mapped source": "BilledCost",
		"blank entry":     "RegionId,",
	} {
		w.expect(t, name, w.declareIgnoring(ignored), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	synthetic := w.run(w.a, nz(mappingDeclareKind), normalizeTarget, map[string]string{"provider": w.provider, "source_version": syntheticCloud, "expected": "0", "ignored_columns": "RegionId"})
	w.expect(t, "the synthetic source ignores nothing", synthetic, http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	declared := w.declareIgnoring("RegionId,x_Operation")
	if declared.status != http.StatusOK || fieldOf(declared, "revision") != "1" {
		t.Fatalf("declare: %s", declared.raw)
	}
	view, err := w.s.chargeProducer.normal.Revision(normalize.MappingKey{Provider: w.provider, SourceVersion: focusExport, Target: focusTarget}, 1)
	if err != nil || !reflect.DeepEqual(view.Ignored, []string{"RegionId", "x_Operation"}) {
		t.Fatalf("revision %+v %v", view.Ignored, err)
	}
	adoption := map[string]string{"provider": w.provider, "source_version": focusExport, "revision": "1"}
	w.expect(t, "propose", w.run(w.a, nz(mappingAdoptProposeKind), normalizeTarget, adoption), http.StatusOK, "")
	w.expect(t, "approve", w.run(w.b, nz(mappingAdoptApproveKind), normalizeTarget, adoption), http.StatusOK, "")
	adoptions := w.get(w.a, "/api/v1/normalization/adoptions?provider="+w.provider+"&source_version="+focusExport)
	if !strings.Contains(adoptions.raw, `"ignored_columns":["RegionId","x_Operation"]`) {
		t.Errorf("the adoption read: %s", adoptions.raw)
	}
	unknown := widened(t, map[string]string{"x_Operation": "RunInstances", "x_UsageType": "BoxUsage"})
	w.expect(t, "an unknown column beside an ignored one", w.focusUpload("USD=0.2", unknown), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	body := widened(t, map[string]string{"x_Operation": "RunInstances"})
	uploaded := w.focusUpload("USD=0.2", body)
	w.expect(t, "the widened upload", uploaded, http.StatusOK, "")
	id := fieldOf(uploaded, "artifact")
	artifact, err := w.s.chargeProducer.intake.Artifact(SampleWorkspace, id)
	if err != nil || artifact.Spec.Bytes != hexSum(body) || fieldOf(uploaded, "digest") != hexSum(body) || artifact.Rows != 2 || artifact.Spec.Evaluation != nil {
		t.Fatalf("artifact %+v %v", artifact.Spec, err)
	}
	held, err := w.s.preserve.registry.Artifact(SampleWorkspace, id)
	if err != nil {
		t.Fatal(err)
	}
	if stored, err := w.s.preserve.bytesOf(held); err != nil || string(stored) != body {
		t.Fatalf("the stored original differs from the file: %v", err)
	}
	subject := map[string]string{"provider": w.provider, "scope": focusScope, "period": "2026-10", "expected": "0"}
	w.expect(t, "a publication", w.run(w.b, ik(intakePublishKind), intakeTarget, subject), http.StatusOK, "")
	ran := w.run(w.a, nz(normalizationRunKind), normalizeTarget, w.focusRunFields("focus-wide"))
	if ran.status != http.StatusOK || fieldOf(ran, "format") != normalize.SubsetConformant || fieldOf(ran, "standing") != string(normalize.Counted) {
		t.Fatalf("the run over ignored columns: %s", ran.raw)
	}
	read := w.get(w.a, "/api/v1/normalization/runs/focus-wide")
	if !strings.Contains(read.raw, `"evaluation":[]`) {
		t.Errorf("the run read: %s", read.raw)
	}
	if got := w.get(w.a, "/api/v1/intake/artifacts/"+id); !strings.Contains(got.raw, `"evaluation":[]`) {
		t.Errorf("the artifact read: %s", got.raw)
	}
}

func TestAClientCannotStateTheEvaluation(t *testing.T) {
	w := intakeSetup(t)
	values := w.params("2026-08", 1, "USD=15")
	values.Set("evaluation", intake.EvaluationUnscanned)
	w.expect(t, "a client evaluation field", w.send(w.a, "/api/v1/intake/uploads", values, intakeCSV), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	values.Del("evaluation")
	uploaded := w.send(w.a, "/api/v1/intake/uploads", values, intakeCSV)
	w.expect(t, "a scanned upload", uploaded, http.StatusOK, "")
	if artifact, err := w.s.chargeProducer.intake.Artifact(SampleWorkspace, fieldOf(uploaded, "artifact")); err != nil || artifact.Spec.Evaluation != nil || artifact.Spec.Scan != intake.Passed {
		t.Fatalf("a scanned upload carries a mark: %+v %v", artifact.Spec, err)
	}
}

func TestUnscannedAdmissionIsRefusedAtStartWithASampleSeed(t *testing.T) {
	access := DefaultAccessSettings()
	access.IntakeAdmitUnscanned = 1
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedSample, Access: access}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "intake_admit_unscanned") {
		t.Errorf("a sample seed admitting unscanned files: %v", err)
	}
	if DefaultAccessSettings().IntakeAdmitUnscanned != 0 || DefaultAccessSettings().intakeLimits(1).AdmitUnscanned {
		t.Error("unscanned admission is on by default")
	}
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	if !access.intakeLimits(1).AdmitUnscanned || s.chargeProducer.files.Scanning() {
		t.Fatal("the operational server does not admit unscanned files")
	}
}

func operationalFields(provider, scope string) map[string]string {
	return map[string]string{"provider": provider, "scope": scope, "period": "2026-10", "document": "invoice-2026-10", "revision": "1", "sender": "Provider",
		"recipient": "Customer", "original_number": "INV-1", "stated_totals": "USD=15", "source_version": syntheticSources, "cost_field": "billed", "currency_field": "currency"}
}

func operationalHeld(t *testing.T, s *Server, admit bool) *sourcefile.Held {
	t.Helper()
	allow := map[string]bool{"billed": true, "currency": true, "service": true}
	held, err := s.chargeProducer.checkFile("ws-operational", "upload", strings.NewReader(intakeCSV), sourcefile.Expect{Layout: sourcefile.Records,
		Allow: func(name string) bool { return allow[name] }, Required: []string{"billed", "currency"}, Amount: "billed", Currency: "currency",
		Profile: s.chargeProducer.sourceProfile, AdmitUnscanned: admit})
	if err != nil {
		t.Fatal(err)
	}
	return held
}

func TestRegistrationMarksUnscannedFilesAndSampleLabelsFitTheSeed(t *testing.T) {
	access := DefaultAccessSettings()
	access.IntakeAdmitUnscanned = 1
	s, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: access})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.chargeProducer.checkFile("ws-operational", "upload", strings.NewReader(intakeCSV), sourcefile.Expect{Layout: sourcefile.Records,
		Allow: func(string) bool { return true }}); err == nil {
		t.Fatal("a check without admission passed without a scanner")
	}
	uploader := intake.Actor{ID: "operator-1", Kind: intake.Human}
	for name, f := range map[string]map[string]string{
		"a sample provider": operationalFields("sample-provider-a", "acct-1"),
		"a synthetic scope": operationalFields("cloud-a", "synthetic-account-a"),
	} {
		held := operationalHeld(t, s, true)
		_, err := s.storeChecked("ws-operational", uploader, f, held)
		held.Wipe()
		var refusal *commands.Failure
		if !errors.As(err, &refusal) || refusal.Code != commands.InvalidRequest {
			t.Errorf("%s on an operational installation: %v", name, err)
		}
	}
	held := operationalHeld(t, s, true)
	fields, err := s.storeChecked("ws-operational", uploader, operationalFields("cloud-a", "acct-1"), held)
	held.Wipe()
	if err != nil || fields["state"] != string(intake.Sealed) {
		t.Fatalf("an unscanned upload: %v %v", fields, err)
	}
	artifact, err := s.chargeProducer.intake.Artifact("ws-operational", fields["artifact"])
	if err != nil || !reflect.DeepEqual(artifact.Spec.Evaluation, []string{intake.EvaluationUnscanned}) || artifact.Spec.Scan != intake.NotRun || artifact.State != intake.Sealed {
		t.Fatalf("the unscanned artifact %+v %v", artifact.Spec, err)
	}
	if _, err := s.chargeProducer.intake.Artifact("ws-other", fields["artifact"]); err == nil {
		t.Fatal("another workspace reads the marked artifact")
	}
	closed := DefaultAccessSettings()
	off, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: closed})
	if err != nil {
		t.Fatal(err)
	}
	held = operationalHeld(t, off, true)
	_, err = off.storeChecked("ws-operational", uploader, operationalFields("cloud-a", "acct-1"), held)
	held.Wipe()
	if err == nil {
		t.Fatal("the registry admitted an unscanned file with the setting off")
	}
	if artifact, err := off.chargeProducer.intake.Artifact("ws-operational", artifact.Spec.ID); err != nil || artifact.State != intake.Rejected ||
		!reflect.DeepEqual(artifact.Reasons, []string{intake.ScanNotRun}) {
		t.Fatalf("the refused registration %+v %v", artifact, err)
	}
	sample := intakeSetup(t)
	_, err = sample.s.storeChecked(SampleWorkspace, uploader, operationalFields("aws", "acct-1"), nil)
	var refusal *commands.Failure
	if !errors.As(err, &refusal) || refusal.Code != commands.InvalidRequest {
		t.Errorf("a real provider under a sample seed: %v", err)
	}
}
