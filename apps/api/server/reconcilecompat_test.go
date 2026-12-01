package server

import (
	"encoding/json"
	"testing"
)

func TestTheCandidateBasisPrintIsUnchanged(t *testing.T) {
	f := setup(t, SeedSample).ready()
	r := f.s.inputReviews
	held := r.bindings[[2]string{SampleWorkspace, sampleInputReview}]
	if held == nil {
		t.Fatal("no sample binding")
	}
	record, err := r.registry.Record(SampleWorkspace, sampleInputReview)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := json.Marshal(held.Spec)
	if err != nil {
		t.Fatal(err)
	}
	if held.Print != "c2720651fa882e0474b7eea59b714c3e6bf9878913d3b8c6396cf91cb9d06696" || record.Evidence.Digest != "828bf1e782f8f388a8d8a8f86b93b507fbbc1cc9c73c0ef0192f9f936d53508e" ||
		sumOf(spec) != "469ee228191f45c077747bcd5dbe9243b7d1d6b69b63d2bb1ae9a49c9680e68c" {
		t.Fatalf("the HYB-225 basis encoding changed: print=%s digest=%s spec=%s", held.Print, record.Evidence.Digest, sumOf(spec))
	}
}
