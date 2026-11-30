package evidence

import "testing"

func TestRemoteCustodyIsAcceptedOnlyWhenTheVerifierAttestsIt(t *testing.T) {
	h := newHarness(t, nil)
	h.book.strict = true
	until := start.Add(400 * day)
	spec := art("a1", Result, remote("a1", until))
	if _, err := h.r.Register(spec); err != ErrRejected {
		t.Fatalf("an unattested verified remote custody: %v", err)
	}
	if _, err := h.r.Artifact("ws1", "a1"); err != ErrNotFound {
		t.Fatalf("a refused registration wrote: %v", err)
	}
	h.book.attest("ws1", "a1", spec.Digest, spec.Size, spec.Custody)
	other := spec
	other.Size++
	if _, err := h.r.Register(other); err != ErrRejected {
		t.Fatalf("an attestation for another size: %v", err)
	}
	h.register(spec)
	view, err := h.r.Artifact("ws1", "a1")
	if err != nil || len(view.Instances) != 1 || view.Instances[0].Assurance != "attested" {
		t.Fatalf("the registry does not show the verifier's assurance: %+v %v", view, err)
	}
	longer := remote("a1", until.Add(day))
	longer.Evidence = "check:a1-again"
	if _, err := h.r.AddCustody("ws1", "a1", longer); err != ErrRejected {
		t.Fatalf("an unattested extension: %v", err)
	}
	if view, _ := h.r.Artifact("ws1", "a1"); !view.Instances[0].Custody.VerifiedUntil.Equal(until) {
		t.Fatal("a refused extension moved the verified end")
	}
	h.book.attest("ws1", "a1", spec.Digest, spec.Size, longer)
	if got, err := h.r.AddCustody("ws1", "a1", longer); err != nil || !got.Equal(until.Add(day)) {
		t.Fatalf("an attested extension: %v %v", got, err)
	}
	plain := art("a2", Result, Custody{Kind: Remote, Location: "bucket:a2"})
	asked := h.book.count()
	h.register(plain)
	if h.book.count() != asked {
		t.Fatal("an unverified remote custody asked the verifier")
	}
	if view, _ := h.r.Artifact("ws1", "a2"); view.Instances[0].Assurance != "" {
		t.Fatal("an unverified remote custody carries an assurance")
	}
}
