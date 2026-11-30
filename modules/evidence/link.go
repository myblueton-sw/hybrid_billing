package evidence

import (
	"crypto/sha256"
	"encoding/hex"
)

type Marker string

const (
	ProducerEncoding Marker = "producer_encoding"
	SubjectWrapper   Marker = "subject_wrapper"
)

const (
	LinkMissing    = "link_missing"
	LinkUnverified = "link_unverified"
)

const Reproducible = "reproducible"

func Marked(role Kind) bool {
	return role == InputManifest || role == Mapping || role == Policy
}

func (m Marker) fits(role Kind) bool {
	switch m {
	case "":
		return true
	case ProducerEncoding, SubjectWrapper:
		return Marked(role)
	}
	return false
}

func tag(role Kind, marker Marker) string {
	if marker == "" {
		return string(role)
	}
	return string(role) + "@" + string(marker)
}

func (s ArtifactSpec) linksValid() bool {
	want := 0
	switch s.Kind {
	case SourceExtraction:
		want = 1
	case ExtractionVerification:
		want = 2
	}
	if len(s.Links) != want {
		return false
	}
	for index, id := range s.Links {
		if !validID(id) || id == s.ID {
			return false
		}
		for _, earlier := range s.Links[:index] {
			if earlier == id {
				return false
			}
		}
	}
	return true
}

func LinkProof(workspaceID, bundleID string, items []Item, specs map[string]ArtifactSpec) string {
	h := sha256.New()
	for _, field := range []string{"evidence-links-v1", workspaceID, bundleID} {
		put(h, field)
	}
	for _, item := range ordered(items) {
		held := specs[item.Artifact]
		put(h, tag(item.Role, held.Marker))
		put(h, item.Artifact)
		put(h, held.Digest)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func verifies(held *artifact, original, extraction string) bool {
	return held != nil && held.spec.Kind == ExtractionVerification && held.spec.Links[0] == original && held.spec.Links[1] == extraction
}

func linkReasons(spec BundleSpec, items []Item, entries []entry) []Reason {
	byID := map[string]entry{}
	for _, item := range entries {
		if item.artifact == nil {
			return nil
		}
		byID[item.artifact.spec.ID] = item
	}
	present := func(id string, role Kind) bool {
		found, known := byID[id]
		return known && found.role == role && found.artifact.spec.Kind == role
	}
	var reasons []Reason
	for _, item := range entries {
		held := item.artifact
		if held.spec.Kind != item.role {
			continue
		}
		id := held.spec.ID
		switch item.role {
		case SourceExtraction:
			original := held.spec.Links[0]
			verified := false
			for _, other := range entries {
				if other.role == ExtractionVerification && verifies(other.artifact, original, id) {
					verified = true
				}
			}
			if !present(original, SourceOriginal) || !verified {
				reasons = append(reasons, Reason{Code: LinkMissing, Role: item.role, Artifact: id})
			}
		case ExtractionVerification:
			original, extraction := held.spec.Links[0], held.spec.Links[1]
			if !present(original, SourceOriginal) || !present(extraction, SourceExtraction) || byID[extraction].artifact.spec.Links[0] != original {
				reasons = append(reasons, Reason{Code: LinkMissing, Role: item.role, Artifact: id})
			}
		}
	}
	if spec.Linked != "" {
		specs := make(map[string]ArtifactSpec, len(entries))
		for _, item := range entries {
			specs[item.artifact.spec.ID] = item.artifact.spec
		}
		if LinkProof(spec.WorkspaceID, spec.ID, items, specs) != spec.Linked {
			reasons = append(reasons, Reason{Code: LinkUnverified})
		}
	}
	return reasons
}
