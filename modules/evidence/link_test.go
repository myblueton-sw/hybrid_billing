package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"sync"
	"testing"
)

func linked(id string, kind Kind, links ...string) ArtifactSpec {
	spec := art(id, kind, product(id))
	spec.Links = links
	return spec
}

func marked(id string, kind Kind, marker Marker) ArtifactSpec {
	spec := art(id, kind, product(id))
	spec.Marker = marker
	return spec
}

func TestRegisterChecksLinksAndMarkers(t *testing.T) {
	cases := []struct {
		name string
		spec ArtifactSpec
	}{
		{"an extraction without its original", linked("e1", SourceExtraction)},
		{"an extraction with two originals", linked("e1", SourceExtraction, "o1", "o2")},
		{"an extraction linking itself", linked("e1", SourceExtraction, "e1")},
		{"a verification with one link", linked("v1", ExtractionVerification, "o1")},
		{"a verification with three links", linked("v1", ExtractionVerification, "o1", "e1", "x1")},
		{"a verification linking one artifact twice", linked("v1", ExtractionVerification, "o1", "o1")},
		{"a verification linking itself", linked("v1", ExtractionVerification, "o1", "v1")},
		{"a malformed link", linked("e1", SourceExtraction, "bad link")},
		{"links on an original", linked("o1", SourceOriginal, "e1")},
		{"links on a policy", linked("p1", Policy, "o1")},
		{"a marker on an engine", marked("g1", Engine, ProducerEncoding)},
		{"a marker on a source", marked("o1", SourceOriginal, SubjectWrapper)},
		{"an unknown marker", marked("p1", Policy, "other")},
	}
	for _, c := range cases {
		h := newHarness(t, nil)
		before := h.r.dump()
		_, err := h.r.Register(c.spec)
		wantErr(t, err, ErrInvalid, c.name)
		h.unchanged(before, c.name)
	}
	h := newHarness(t, nil)
	h.register(linked("e1", SourceExtraction, "o1"))
	h.register(linked("e1", SourceExtraction, "o1"))
	_, err := h.r.Register(linked("e1", SourceExtraction, "o2"))
	wantErr(t, err, ErrConflict, "other links")
	for _, marker := range []Marker{ProducerEncoding, SubjectWrapper} {
		for _, kind := range []Kind{InputManifest, Mapping, Policy} {
			h.register(marked(string(kind)+"-"+string(marker), kind, marker))
		}
	}
	h.register(marked("m1", Mapping, ProducerEncoding))
	_, err = h.r.Register(marked("m1", Mapping, SubjectWrapper))
	wantErr(t, err, ErrConflict, "other marker")
	view, err := h.r.Artifact("ws1", "e1")
	if err != nil || len(view.Spec.Links) != 1 || view.Spec.Links[0] != "o1" {
		t.Fatalf("view %+v %v", view.Spec, err)
	}
	view.Spec.Links[0] = "changed"
	if again, _ := h.r.Artifact("ws1", "e1"); again.Spec.Links[0] != "o1" {
		t.Fatal("a read shares the stored links")
	}
}

func (h *harness) extractionSet() {
	h.register(art("o1", SourceOriginal, product("o1")))
	h.register(art("o2", SourceOriginal, product("o2")))
	h.register(linked("e1", SourceExtraction, "o1"))
	h.register(linked("v1", ExtractionVerification, "o1", "e1"))
	h.register(linked("v2", ExtractionVerification, "o2", "e1"))
	h.register(linked("e2", SourceExtraction, "o2"))
	h.register(linked("v3", ExtractionVerification, "o1", "e2"))
}

func TestExtractionItemsStayTogether(t *testing.T) {
	h := newHarness(t, nil)
	h.extractionSet()
	o1, o2 := Item{SourceOriginal, "o1"}, Item{SourceOriginal, "o2"}
	e1, e2 := Item{SourceExtraction, "e1"}, Item{SourceExtraction, "e2"}
	v1, v2, v3 := Item{ExtractionVerification, "v1"}, Item{ExtractionVerification, "v2"}, Item{ExtractionVerification, "v3"}
	cases := []struct {
		name  string
		extra []Item
		want  string
	}{
		{"no original", []Item{e1, v1}, "link_missing:source_extraction:e1 link_missing:extraction_verification:v1"},
		{"no verification", []Item{o1, e1}, "link_missing:source_extraction:e1"},
		{"a verification of another original", []Item{o1, o2, e1, v2}, "link_missing:source_extraction:e1 link_missing:extraction_verification:v2"},
		{"a verification without its extraction", []Item{o1, v1}, "link_missing:extraction_verification:v1"},
		{"an extraction that is not the one verified", []Item{o1, o2, e2, v3}, "link_missing:source_extraction:e2 link_missing:extraction_verification:v3"},
	}
	for index, c := range cases {
		items := append(h.set("b"), c.extra...)
		h.refused(bundleSpec("bad"+string(rune('a'+index)), items), c.want)
	}
	h.confirm(bundleSpec("b1", append(h.set("b"), o1, e1, v1)))
	if got := h.inspect("b1"); got.Verdict != Held {
		t.Fatal(got.Verdict)
	}
	view, err := h.r.Bundle("ws1", "b1")
	if err != nil || view.Counts[SourceExtraction] != 1 || view.Counts[ExtractionVerification] != 1 || view.Counts[SourceOriginal] != 2 {
		t.Fatalf("counts %v %v", view.Counts, err)
	}
	if err := h.r.Purge("ws1", "b1", PurgedBy); err != ErrRejected {
		t.Fatal(err)
	}
	if out, err := h.r.DeleteArtifact("ws1", "v1", DeletedBy); err != ErrRejected || out.Blocking.Total != 1 {
		t.Fatalf("delete a verification under a bundle: %+v %v", out, err)
	}
}

func v1Digest(spec BundleSpec, digests map[string]string) string {
	h := sha256.New()
	for _, field := range []string{"evidence-bundle-v1", spec.WorkspaceID, spec.ID, spec.Customer, spec.Period, "no_fx", "no_modules"} {
		put(h, field)
	}
	for _, item := range ordered(spec.Items) {
		put(h, string(item.Role))
		put(h, item.Artifact)
		put(h, digests[item.Artifact])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (h *harness) specs(items []Item) map[string]ArtifactSpec {
	h.t.Helper()
	out := map[string]ArtifactSpec{}
	for _, item := range items {
		view, err := h.r.Artifact("ws1", item.Artifact)
		if err != nil {
			h.t.Fatal(err)
		}
		out[item.Artifact] = view.Spec
	}
	return out
}

func digests(specs map[string]ArtifactSpec) map[string]string {
	out := map[string]string{}
	for id, spec := range specs {
		out[id] = spec.Digest
	}
	return out
}

func TestMarkersEnterTheDigestOnlyWhenSet(t *testing.T) {
	h := newHarness(t, nil)
	plain := bundleSpec("b1", h.set("p"))
	h.confirm(plain)
	view, _ := h.r.Bundle("ws1", "b1")
	if want := v1Digest(plain, digests(h.specs(plain.Items))); view.Digest != want {
		t.Fatalf("unmarked digest %s, v1 %s", view.Digest, want)
	}
	h.register(marked("m-man", InputManifest, ProducerEncoding))
	h.register(marked("m-wrap", InputManifest, SubjectWrapper))
	items := append(h.set("p", "src", "map", "att", "pol", "eng", "res"), Item{InputManifest, "m-man"}, Item{InputManifest, "m-wrap"})
	marks := bundleSpec("b2", items)
	h.confirm(marks)
	view, _ = h.r.Bundle("ws1", "b2")
	if view.Digest == v1Digest(marks, digests(h.specs(items))) || view.Counts[InputManifest] != 2 {
		t.Fatalf("marked digest %s counts %v", view.Digest, view.Counts)
	}
}

func TestLinkedBundlesAreReproducible(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("l")
	proof := LinkProof("ws1", "b1", items, h.specs(items))
	forged := bundleSpec("b1", items)
	forged.Linked = digestOf("forged")
	h.refused(forged, "link_unverified")
	other := bundleSpec("b9", items)
	other.Linked = proof
	h.refused(other, "link_unverified")
	fewer := bundleSpec("b1", items[1:])
	fewer.Linked = proof
	h.refused(fewer, "role_missing:source_original link_unverified")
	malformed := bundleSpec("b1", items)
	malformed.Linked = "not-hex"
	_, err := h.r.Confirm(malformed)
	wantErr(t, err, ErrInvalid, "malformed proof")
	spec := bundleSpec("b1", items)
	spec.Linked = proof
	h.confirm(spec)
	h.confirm(spec)
	changed := spec
	changed.Linked = ""
	_, err = h.r.Confirm(changed)
	wantErr(t, err, ErrConflict, "repeat without the proof")
	if got := h.inspect("b1"); got.Verdict != Reproducible {
		t.Fatal(got.Verdict)
	}
	view, _ := h.r.Bundle("ws1", "b1")
	if view.Spec.Linked != proof {
		t.Fatal(view.Spec.Linked)
	}
	if _, err := h.r.ReportLoss("ws1", "l-map", Product, "store:l-map", Corrupted); err != nil {
		t.Fatal(err)
	}
	if got := h.inspect("b1"); got.Verdict != Broken {
		t.Fatal(got.Verdict)
	}
}

func TestLinkedConfirmationsRace(t *testing.T) {
	h := newHarness(t, nil)
	items := h.set("r")
	specs := h.specs(items)
	var group sync.WaitGroup
	for index := 0; index < 8; index++ {
		group.Add(1)
		go func(index int) {
			defer group.Done()
			id := "race-" + string(rune('a'+index))
			spec := bundleSpec(id, items)
			spec.Linked = LinkProof("ws1", id, items, specs)
			if _, err := h.r.Confirm(spec); err != nil {
				t.Error(err)
			}
			if got, err := h.r.Inspect("ws1", id); err != nil || got.Verdict != Reproducible {
				t.Error(got.Verdict, err)
			}
		}(index)
	}
	group.Wait()
}
