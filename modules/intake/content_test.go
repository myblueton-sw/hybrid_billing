package intake

import (
	"testing"
)

func TestContentDigestRecomputesTheManifestContent(t *testing.T) {
	h := newHarness(t, nil)
	rows := []Record{rec("k1", "1.25", "USD"), rec("k2", "-0.5", "EUR")}
	h.sealRows("src-a", "d1", 1, rows)
	h.seal(scan("scan-b", "d2", 1))
	extracted := []Record{rec("k3", "7.0001", "USD")}
	extraction := derived(t, "ext-b", "d2", 1, "scan-b", extracted)
	h.seal(extraction, extracted)
	h.publish(october, 0)
	view, err := h.r.Manifest(october, 1)
	if err != nil {
		t.Fatal(err)
	}
	records := h.all(october, 1)
	if len(records) != 3 || view.Records != 3 {
		t.Fatalf("records %d %d", len(records), view.Records)
	}
	if got := ContentDigest(records); got != view.Content {
		t.Fatalf("content %s, manifest %s", got, view.Content)
	}
	reversed := make([]ManifestRecord, len(records))
	for index, record := range records {
		reversed[len(records)-1-index] = record
	}
	if ContentDigest(reversed) != view.Content {
		t.Fatal("order changed the content digest")
	}
	moved := append([]ManifestRecord(nil), records...)
	for index := range moved {
		moved[index].Artifact = "elsewhere"
	}
	if ContentDigest(moved) != view.Content {
		t.Fatal("attribution changed the content digest")
	}
	for name, change := range map[string]func(*ManifestRecord){
		"amount":   func(r *ManifestRecord) { r.Amount = "7.0002" },
		"currency": func(r *ManifestRecord) { r.Currency = "EUR" },
		"key":      func(r *ManifestRecord) { r.Key = "k9" },
		"digest":   func(r *ManifestRecord) { r.Digest = digestOf("other")[:32] },
		"document": func(r *ManifestRecord) { r.Document = "d9" },
	} {
		changed := append([]ManifestRecord(nil), records...)
		change(&changed[len(changed)-1])
		if ContentDigest(changed) == view.Content {
			t.Fatalf("%s change kept the content digest", name)
		}
	}
	if ContentDigest(records[:2]) == view.Content {
		t.Fatal("a dropped record kept the content digest")
	}
	var fromExtraction []ManifestRecord
	for _, record := range records {
		if record.Artifact == "ext-b" {
			fromExtraction = append(fromExtraction, record)
		}
	}
	if len(fromExtraction) != 1 || fromExtraction[0].Key != "k3" {
		t.Fatalf("extraction records %+v", fromExtraction)
	}
	held := h.view("ext-b")
	if held.Verification == nil || held.Verification.Digest != held.Digest {
		t.Fatalf("verification %+v digest %s", held.Verification, held.Digest)
	}
	if held.Spec.Bytes != extraction.Bytes || held.Spec.Bytes == held.Verification.Digest || held.Spec.Bytes == ContentDigest(fromExtraction) {
		t.Fatal("the extraction byte digest is not distinct from the record digests")
	}
}

func TestContentDigestOfNoRecords(t *testing.T) {
	if ContentDigest(nil) != ContentDigest([]ManifestRecord{}) {
		t.Fatal("nil and empty differ")
	}
}
