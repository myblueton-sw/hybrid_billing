package evidencelink

import (
	"bytes"
	"encoding/json"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

type alteredEvidence struct {
	base   Evidence
	change func(*evidence.ArtifactView)
}

func (a alteredEvidence) Artifact(workspaceID, id string) (evidence.ArtifactView, error) {
	view, err := a.base.Artifact(workspaceID, id)
	if err == nil {
		a.change(&view)
	}
	return view, err
}

type alteredIntake struct {
	*intake.Registry
	change func(*intake.ArtifactView)
}

func (a alteredIntake) Artifact(workspaceID, id string) (intake.ArtifactView, error) {
	view, err := a.Registry.Artifact(workspaceID, id)
	if err == nil {
		a.change(&view)
	}
	return view, err
}

func (f *fixture) linkerWith(evidenceSide Evidence, intakeSide Intake) *Linker {
	f.t.Helper()
	made, err := New(Config{Evidence: evidenceSide, Intake: intakeSide, Normalize: f.norm, Bytes: f.preserved, Page: 2})
	f.must(err, "linker")
	return made
}

func swap(items []evidence.Item, from string, to evidence.Item) []evidence.Item {
	out := make([]evidence.Item, 0, len(items))
	for _, item := range items {
		if item.Artifact == from {
			item = to
		}
		out = append(out, item)
	}
	return out
}

func TestEveryRoleIsCheckedAgainstItsDigest(t *testing.T) {
	f := newFixture(t)
	for _, item := range f.items {
		stored := f.bytes[item.Artifact]
		flipped := append([]byte(nil), stored...)
		flipped[len(flipped)-1] ^= 1
		for name, data := range map[string][]byte{"flipped": flipped, "truncated": stored[:len(stored)-1], "extended": append(append([]byte(nil), stored...), ' ')} {
			f.tamper[item.Artifact] = data
			f.refused(f.verify("b1", f.items, "run-1"), "digest_mismatch:"+string(item.Role)+":"+item.Artifact, name+" "+item.Artifact)
		}
		delete(f.tamper, item.Artifact)
	}
	for _, item := range f.items {
		view, err := f.registry.Artifact("ws1", item.Artifact)
		f.must(err, "artifact")
		if Digest(f.bytes[item.Artifact]) != view.Spec.Digest {
			t.Fatalf("%s: stored bytes do not hash to the registered digest", item.Artifact)
		}
	}
	for _, id := range []string{"src-a", "scan-b", "ext-b"} {
		source, err := f.intake.Artifact("ws1", id)
		f.must(err, "intake artifact")
		view, err := f.registry.Artifact("ws1", id)
		f.must(err, "artifact")
		if source.Spec.Bytes != view.Spec.Digest {
			t.Fatalf("%s: intake bytes %s, item %s", id, source.Spec.Bytes, view.Spec.Digest)
		}
	}
	for id, want := range map[string][]byte{"man-p": f.manifestBytes(1), "map-p": f.mappingBytes(1), "pol-p": profileBytes(profileSpec)} {
		view, err := f.registry.Artifact("ws1", id)
		f.must(err, "artifact")
		if Digest(want) != view.Spec.Digest {
			t.Fatalf("%s: the producer encoding does not hash to the item digest", id)
		}
	}
	if out := f.verify("b1", f.items, "run-1"); !out.Reproducible {
		t.Fatal(codes(out.Reasons))
	}
}

func TestMarkersTellSameRoleItemsApart(t *testing.T) {
	f := newFixture(t)
	f.put("a-wrap", evidence.InputManifest, evidence.SubjectWrapper, nil, f.bytes["man-s"])
	if out := f.verify("b0", swap(f.items, "man-s", evidence.Item{Role: evidence.InputManifest, Artifact: "a-wrap"}), "run-1"); !out.Reproducible {
		t.Fatalf("a wrapper sorted before the producer: %s", codes(out.Reasons))
	}
	f.put("man-p2", evidence.InputManifest, evidence.SubjectWrapper, nil, f.bytes["man-p"])
	f.put("man-s2", evidence.InputManifest, evidence.ProducerEncoding, nil, f.bytes["man-s"])
	f.put("man-u1", evidence.InputManifest, "", nil, f.bytes["man-p"])
	f.put("man-u2", evidence.InputManifest, "", nil, f.bytes["man-s"])
	f.put("man-p3", evidence.InputManifest, evidence.ProducerEncoding, nil, f.bytes["man-p"])
	f.put("man-s3", evidence.InputManifest, evidence.SubjectWrapper, nil, f.bytes["man-s"])
	f.put("map-s2", evidence.Mapping, evidence.SubjectWrapper, nil, f.bytes["man-s"])
	f.put("pol-s2", evidence.Policy, evidence.SubjectWrapper, nil, f.bytes["map-s"])
	cases := []struct {
		name  string
		items []evidence.Item
		want  string
	}{
		{"swapped markers", append(f.without("man-p", "man-s"), evidence.Item{Role: evidence.InputManifest, Artifact: "man-p2"}, evidence.Item{Role: evidence.InputManifest, Artifact: "man-s2"}),
			"marker_mismatch:input_manifest:man-p2 marker_mismatch:input_manifest:man-s2"},
		{"no markers", append(f.without("man-p", "man-s"), evidence.Item{Role: evidence.InputManifest, Artifact: "man-u1"}, evidence.Item{Role: evidence.InputManifest, Artifact: "man-u2"}),
			"encoding_missing:input_manifest marker_missing:input_manifest:man-u1 marker_missing:input_manifest:man-u2"},
		{"two producer encodings", append(f.items, evidence.Item{Role: evidence.InputManifest, Artifact: "man-p3"}), "encoding_twice:input_manifest"},
		{"two subject wrappers", append(f.items, evidence.Item{Role: evidence.InputManifest, Artifact: "man-s3"}), "encoding_twice:input_manifest"},
		{"a wrapper of another subject digest", swap(f.items, "map-s", evidence.Item{Role: evidence.Mapping, Artifact: "map-s2"}), "marker_mismatch:mapping:map-s2"},
		{"a mapping wrapper as the rule", swap(f.items, "pol-s", evidence.Item{Role: evidence.Policy, Artifact: "pol-s2"}), "marker_mismatch:policy:pol-s2"},
	}
	for _, c := range cases {
		f.refused(f.verify("b1", c.items, "run-1"), c.want, c.name)
	}
}

func encodeRaw(t testing.TB, value ManifestValue) []byte {
	data, err := wrap(ManifestSchema, manifestKind, value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestTamperedLinksAreNotReproducible(t *testing.T) {
	f := newFixture(t)
	view, err := f.intake.Manifest(october, 1)
	f.must(err, "manifest")
	records := f.records(1)
	altered := append([]intake.ManifestRecord(nil), records...)
	altered[0].Amount = "9.99"
	f.put("man-x1", evidence.InputManifest, evidence.ProducerEncoding, nil, encodeRaw(t, canonicalManifest(view, altered)))
	recomputed := view
	recomputed.Content = intake.ContentDigest(altered)
	data, err := EncodeManifest(recomputed, altered)
	f.must(err, "encode")
	f.put("man-x2", evidence.InputManifest, evidence.ProducerEncoding, nil, data)
	foreign := view
	foreign.Subject.WorkspaceID = "ws2"
	data, err = EncodeManifest(foreign, records)
	f.must(err, "encode")
	f.put("man-x3", evidence.InputManifest, evidence.ProducerEncoding, nil, data)
	var indented bytes.Buffer
	f.must(json.Indent(&indented, f.bytes["man-p"], "", " "), "indent")
	f.put("man-x4", evidence.InputManifest, evidence.ProducerEncoding, nil, indented.Bytes())
	later := view
	later.Number = 2
	data, err = EncodeManifest(later, records)
	f.must(err, "encode")
	f.put("man-x5", evidence.InputManifest, evidence.ProducerEncoding, nil, data)
	f.put("ver-c", evidence.ExtractionVerification, "", []string{"scan-b", "ext-b"}, []byte(`{"verifier":"someone-else"}`))
	f.openRun("run-2", normalize.Input{Scope: "payer-1", Period: "2026-10", Manifest: 2})
	f.openRun("run-3", normalize.Input{Scope: "payer-2", Period: "2026-10", Manifest: 1})
	manifest := func(id string) []evidence.Item {
		return swap(f.items, "man-p", evidence.Item{Role: evidence.InputManifest, Artifact: id})
	}
	cases := []struct {
		name  string
		items []evidence.Item
		run   string
		want  string
	}{
		{"a record changed without its content digest", manifest("man-x1"), "run-1", "content_mismatch:input_manifest:man-x1"},
		{"a record changed with a recomputed content digest", manifest("man-x2"), "run-1", "producer_mismatch:input_manifest:man-x2"},
		{"a manifest of another workspace", manifest("man-x3"), "run-1", "producer_mismatch:input_manifest:man-x3"},
		{"a manifest that is not canonical", manifest("man-x4"), "run-1", "not_canonical:input_manifest:man-x4"},
		{"a manifest that was never published", manifest("man-x5"), "run-1", "producer_missing:input_manifest:man-x5"},
		{"a run over another manifest", f.items, "run-2", "run_mismatch:input_manifest:man-p"},
		{"a run over another scope", f.items, "run-3", "run_mismatch:input_manifest:man-p"},
		{"an unknown run", f.items, "run-9", "run_missing"},
		{"records naming an artifact that is not an item", f.without("src-a"), "run-1", "record_unlinked:input_manifest:src-a"},
		{"another verification", swap(f.items, "ver-b", evidence.Item{Role: evidence.ExtractionVerification, Artifact: "ver-c"}), "run-1", "verification_mismatch:source_extraction:ext-b"},
		{"no verification", f.without("ver-b"), "run-1", "link_missing:source_extraction:ext-b"},
		{"an item the registry does not know", append(f.items, evidence.Item{Role: evidence.Result, Artifact: "res-9"}), "run-1", "artifact_missing:result:res-9"},
		{"an item under another role", swap(f.items, "res", evidence.Item{Role: evidence.Engine, Artifact: "res"}), "run-1", "artifact_missing:engine:res"},
	}
	for _, c := range cases {
		f.refused(f.verify("b1", c.items, c.run), c.want, c.name)
	}
	relinked := f.linkerWith(alteredEvidence{f.registry, func(view *evidence.ArtifactView) {
		switch view.Spec.ID {
		case "ext-b":
			view.Spec.Links = []string{"src-a"}
		case "ver-b":
			view.Spec.Links = []string{"src-a", "ext-b"}
		}
	}}, f.intake)
	out, err := relinked.Verify(Request{Bundle: f.bundle("b1", f.items), Run: "run-1"})
	f.must(err, "verify")
	f.refused(out, "link_mismatch:source_extraction:ext-b", "an extraction linked to another original")
	intakeCases := []struct {
		name   string
		change func(*intake.ArtifactView)
		want   string
	}{
		{"a derived source without a verification", func(v *intake.ArtifactView) {
			if v.Spec.ID == "ext-b" {
				v.Verification = nil
			}
		}, "verification_missing:source_extraction:ext-b"},
		{"a verification of other rows", func(v *intake.ArtifactView) {
			if v.Spec.ID == "ext-b" {
				copied := *v.Verification
				copied.Digest = Digest([]byte("other rows"))
				v.Verification = &copied
			}
		}, "verification_mismatch:source_extraction:ext-b"},
		{"an original whose intake bytes differ", func(v *intake.ArtifactView) {
			if v.Spec.ID == "src-a" {
				v.Spec.Bytes = Digest([]byte("other body"))
			}
		}, "source_mismatch:source_original:src-a"},
		{"an extraction registered as an original", func(v *intake.ArtifactView) {
			if v.Spec.ID == "ext-b" {
				v.Spec.Role = intake.Original
			}
		}, "source_mismatch:source_extraction:ext-b"},
		{"an original that is not sealed", func(v *intake.ArtifactView) {
			if v.Spec.ID == "scan-b" {
				v.State = intake.Staging
			}
		}, "source_mismatch:source_original:scan-b"},
	}
	for _, c := range intakeCases {
		out, err := f.linkerWith(f.registry, alteredIntake{f.intake, c.change}).Verify(Request{Bundle: f.bundle("b1", f.items), Run: "run-1"})
		f.must(err, c.name)
		f.refused(out, c.want, c.name)
	}
	good := f.verify("b1", f.items, "run-1")
	if !good.Reproducible {
		t.Fatal(codes(good.Reasons))
	}
	stale := f.bundle("b1", f.without("att"))
	stale.Items = append(stale.Items, evidence.Item{Role: evidence.Attribution, Artifact: "att"}, evidence.Item{Role: evidence.ExtractionVerification, Artifact: "ver-c"})
	stale.Linked = good.Proof
	confirmed, err := f.registry.Confirm(stale)
	if err != evidence.ErrRejected || codes(confirmed.Reasons) != "link_unverified" {
		t.Fatalf("a stale proof: %s %v", codes(confirmed.Reasons), err)
	}
}

func TestMissingMappingRevisionOrProfileIsNotReproducible(t *testing.T) {
	f := newFixture(t)
	revision, err := f.norm.Revision(mappingKey, 1)
	f.must(err, "revision")
	undeclared := revision
	undeclared.Number = 2
	data, err := EncodeMapping(undeclared)
	f.must(err, "encode")
	f.put("map-x1", evidence.Mapping, evidence.ProducerEncoding, nil, data)
	changed := revision
	changed.Entries = append([]normalize.Entry(nil), revision.Entries...)
	changed.Entries[0].Transform = normalize.Negate
	data, err = EncodeMapping(changed)
	f.must(err, "encode")
	f.put("map-x2", evidence.Mapping, evidence.ProducerEncoding, nil, data)
	other := profileSpec
	other.Revision = "2"
	f.put("pol-x1", evidence.Policy, evidence.ProducerEncoding, nil, profileBytes(other))
	renamed := profileSpec
	renamed.ID = "other"
	f.put("pol-x2", evidence.Policy, evidence.ProducerEncoding, nil, profileBytes(renamed))
	broken := []byte(`{"Schema":"hb_evidence_decimal_profile_v1","Kind":"decimal_profile","Value":{"ID":"synthetic","Revision":"1","InputIntegerDigits":12,"InputScale":4,"ResultIntegerDigits":14,"ResultScale":4,"IntermediateDigits":1}}`)
	f.put("pol-x3", evidence.Policy, evidence.ProducerEncoding, nil, broken)
	cases := []struct {
		name  string
		items []evidence.Item
		run   string
		want  string
	}{
		{"no mapping revision", f.without("map-p"), "run-1", "encoding_missing:mapping"},
		{"no decimal profile", f.without("pol-p"), "run-1", "encoding_missing:policy"},
		{"neither", f.without("map-p", "pol-p"), "run-1", "encoding_missing:mapping encoding_missing:policy"},
		{"a revision that does not exist", swap(f.items, "map-p", evidence.Item{Role: evidence.Mapping, Artifact: "map-x1"}), "run-1", "producer_missing:mapping:map-x1"},
		{"a revision whose entries differ", swap(f.items, "map-p", evidence.Item{Role: evidence.Mapping, Artifact: "map-x2"}), "run-1", "producer_mismatch:mapping:map-x2"},
		{"a profile of another revision", swap(f.items, "pol-p", evidence.Item{Role: evidence.Policy, Artifact: "pol-x1"}), "run-1", "profile_mismatch:policy:pol-x1"},
		{"a profile of another identifier", swap(f.items, "pol-p", evidence.Item{Role: evidence.Policy, Artifact: "pol-x2"}), "run-1", "profile_mismatch:policy:pol-x2"},
		{"a profile that is not valid", swap(f.items, "pol-p", evidence.Item{Role: evidence.Policy, Artifact: "pol-x3"}), "run-1", "not_canonical:policy:pol-x3"},
	}
	for _, c := range cases {
		f.refused(f.verify("b1", c.items, c.run), c.want, c.name)
	}
	number, err := f.norm.DeclareRecordedMapping(mappingKey, 1, changed.Entries)
	if err != nil || number != 2 {
		t.Fatalf("second revision %d %v", number, err)
	}
	f.openRun("run-4", normalize.Input{Scope: "payer-1", Period: "2026-10", Manifest: 1})
	f.refused(f.verify("b1", f.items, "run-4"), "revision_mismatch:mapping:map-p", "a run bound to a later revision")
}

func TestEncodingsRoundTrip(t *testing.T) {
	f := newFixture(t)
	view, records, err := DecodeManifest(f.bytes["man-p"])
	if err != nil || view.Number != 1 || len(records) != 3 || intake.ContentDigest(records) != view.Content {
		t.Fatalf("manifest %+v %d %v", view, len(records), err)
	}
	revision, err := DecodeMapping(f.bytes["map-p"])
	if err != nil || revision.Key != mappingKey || revision.Number != 1 {
		t.Fatalf("mapping %+v %v", revision, err)
	}
	profile, err := DecodeProfile(f.bytes["pol-p"])
	if err != nil || profile != profileSpec {
		t.Fatalf("profile %+v %v", profile, err)
	}
	if _, _, err := DecodeManifest(f.bytes["map-p"]); err != ErrMismatch {
		t.Fatal(err)
	}
	if _, err := DecodeMapping(f.bytes["man-s"]); err != ErrMismatch {
		t.Fatal(err)
	}
	if _, err := DecodeProfile([]byte(`{"Schema":"hb_evidence_decimal_profile_v1","Kind":"decimal_profile","Value":{},"Extra":1}`)); err != ErrInvalid {
		t.Fatal(err)
	}
	short := records[:2]
	if _, err := EncodeManifest(view, short); err != ErrMismatch {
		t.Fatal(err)
	}
	if _, err := EncodeProfile(profileSpec); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{}); err != ErrInvalid {
		t.Fatal(err)
	}
	if _, err := f.linker.Verify(Request{Bundle: f.bundle("b1", f.items)}); err != ErrInvalid {
		t.Fatal(err)
	}
	if _, err := f.linker.Verify(Request{Bundle: f.bundle("b1", append(f.items, f.items[0])), Run: "run-1"}); err != ErrInvalid {
		t.Fatal(err)
	}
}

func TestVerifyAndConfirmRace(t *testing.T) {
	f := newFixture(t)
	var group sync.WaitGroup
	for index := 0; index < 6; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			id := "race-" + string(rune('a'+index))
			out, err := f.linker.Verify(Request{Bundle: f.bundle(id, f.items), Run: "run-1"})
			if err != nil || !out.Reproducible {
				t.Error(codes(out.Reasons), err)
				return
			}
			spec := f.bundle(id, f.items)
			spec.Linked = out.Proof
			if _, err := f.registry.Confirm(spec); err != nil {
				t.Error(err)
			}
			if got, err := f.registry.Inspect("ws1", id); err != nil || got.Verdict != evidence.Reproducible {
				t.Error(got.Verdict, err)
			}
		}(index)
	}
	group.Wait()
}
