package server

import (
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
)

func bundleItems(t *testing.T, p *preservation, id string) []evidence.Item {
	t.Helper()
	var out []evidence.Item
	for {
		page, err := p.registry.Items(SampleWorkspace, id, len(out), preservationPage)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) == 0 {
			return out
		}
		out = append(out, page...)
	}
}

func storedBytes(t *testing.T, p *preservation, id string) (evidence.ArtifactView, []byte) {
	t.Helper()
	view, err := p.registry.Artifact(SampleWorkspace, id)
	if err != nil {
		t.Fatal(err)
	}
	data, err := p.bytesOf(view)
	if err != nil {
		t.Fatal(err)
	}
	return view, data
}

func approveCharge(t *testing.T, f world, requester, decider actor, id, digest string, extra map[string]string) reply {
	t.Helper()
	fields := map[string]string{"candidate": "subject-candidate", "digest": digest}
	for name, value := range extra {
		fields[name] = value
	}
	p := f.runWith(requester, f.s.Revision(), "financial_charge.request", id, fields)
	f.ok(t, "request "+id, p, approvals.StatePending, "")
	return f.run(decider, "financial_charge.approve", id, map[string]string{"digest": field(p, "digest")})
}

func TestAnApprovedChargeSealsOneReproducibleBundle(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	p := f.s.preserve
	f.ok(t, "approve", approveCharge(t, f, requester, decider, "charge-one", digest, nil), approvals.StateApproved, "")
	v, err := f.s.approvals.RequestOf(SampleWorkspace, "charge-one")
	if err != nil {
		t.Fatal(err)
	}
	id := bundleID(SampleWorkspace, "charge-one")
	bundle, err := p.registry.Bundle(SampleWorkspace, id)
	if err != nil || !bundle.Current || bundle.State != evidence.Confirmed || bundle.Spec.Linked == "" {
		t.Fatalf("no current linked bundle: %+v %v", bundle, err)
	}
	if current, err := p.registry.Current(SampleWorkspace, bundle.Spec.Target); err != nil || current != id {
		t.Fatalf("the bundle is not current for its target: %s %v", current, err)
	}
	subjects := map[string]string{}
	for _, item := range bundleItems(t, p, id) {
		view, data := storedBytes(t, p, item.Artifact)
		if evidencelink.Digest(data) != view.Spec.Digest || int64(len(data)) != view.Spec.Size {
			t.Fatalf("%s: stored bytes differ from the registered digest", item.Artifact)
		}
		switch {
		case item.Role == evidence.SourceOriginal:
			taken, err := f.s.chargeProducer.intake.Artifact(SampleWorkspace, item.Artifact)
			if err != nil || taken.Spec.Bytes != evidencelink.Digest(data) {
				t.Fatalf("R1: %s does not equal intake Bytes: %v", item.Artifact, err)
			}
		case view.Spec.Marker == evidence.SubjectWrapper || item.Role == evidence.Attribution || item.Role == evidence.Result:
			kind := map[evidence.Kind]string{evidence.InputManifest: "input", evidence.Mapping: "mapping", evidence.Policy: "rule", evidence.Attribution: "attribution", evidence.Result: "result"}[item.Role]
			subjects[kind] = evidencelink.Digest(data)
		}
		standing, err := f.s.retention.Standing(evidence.RetentionArtifact(SampleWorkspace, item.Artifact, item.Role).ID)
		if err != nil || !standing.Referenced {
			t.Fatalf("%s is not referenced in retention: %+v %v", item.Artifact, standing, err)
		}
	}
	if len(v.Subject.Digests) != 5 {
		t.Fatal(v.Subject.Digests)
	}
	for kind, want := range v.Subject.Digests {
		if subjects[kind] != want {
			t.Fatalf("R2: the %s subject digest %s differs from its item %s", kind, want, subjects[kind])
		}
	}
	seen, err := p.registry.Inspect(SampleWorkspace, id)
	if err != nil || seen.Verdict != evidence.Reproducible {
		t.Fatalf("verdict %+v %v", seen, err)
	}
	again, err := p.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: SampleWorkspace, Bundle: id})
	if err != nil || again.Outcome != evidencelink.Reproduced {
		t.Fatalf("reproduction %+v %v", again, err)
	}
	f.code(t, "the same target needs a correction", approveCharge(t, f, requester, decider, "charge-two", digest, nil), 422, string(commands.PrerequisiteFailed))
	if v, _ := f.s.approvals.RequestOf(SampleWorkspace, "charge-two"); v.State != approvals.StatePending {
		t.Fatalf("a refused seal recorded a decision: %s", v.State)
	}
	if _, err := p.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-two")); err != evidence.ErrNotFound {
		t.Fatalf("a refused seal wrote a bundle: %v", err)
	}
	f.ok(t, "corrected", approveCharge(t, f, requester, decider, "charge-three", digest, map[string]string{"correction": string(evidence.Recalculated)}), approvals.StateApproved, "")
	old, _ := p.registry.Bundle(SampleWorkspace, id)
	fresh, _ := p.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-three"))
	if old.Current || !fresh.Current || old.Superseded.New != fresh.Spec.ID || old.Superseded.Reason != evidence.Recalculated || fresh.Spec.Supersedes != id {
		t.Fatalf("the correction did not supersede: %+v %+v", old, fresh)
	}
	audit := chargeRead(f, decider, "charge-three")
	if audit.status != 200 || field(audit, "correction") != string(evidence.Recalculated) || field(audit, "supersedes") != id || field(audit, "recorded_state") != approvals.StateApproved {
		t.Fatalf("the review does not show the correction after approval: %s", audit.raw)
	}
	if plain := chargeRead(f, decider, "charge-one"); field(plain, "correction") != "" || field(plain, "supersedes") != "" {
		t.Fatalf("an uncorrected approval shows a correction: %s", plain.raw)
	}
	doc, err := f.s.Document()
	if err != nil || !strings.Contains(string(doc), `"x-correction"`) || !strings.Contains(string(doc), "the requester only") {
		t.Fatalf("the OpenAPI document does not describe correction: %v", err)
	}
}

func TestARejectedChargeSealsNothing(t *testing.T) {
	f, requester, decider, digest := chargeWorld(t)
	p := f.runWith(requester, f.s.Revision(), "financial_charge.request", "charge-no", map[string]string{"candidate": "subject-candidate", "digest": digest})
	f.ok(t, "request", p, approvals.StatePending, "")
	f.ok(t, "reject", f.run(decider, "financial_charge.reject", "charge-no", map[string]string{"digest": field(p, "digest"), "reason": "other"}), approvals.StateRejected, "")
	if _, err := f.s.preserve.registry.Bundle(SampleWorkspace, bundleID(SampleWorkspace, "charge-no")); err != evidence.ErrNotFound {
		t.Fatalf("a rejection wrote a bundle: %v", err)
	}
}
