package intake

import (
	"errors"
	"testing"
)

func (h *harness) extraction(scanID, id string, uploader Actor, chunk []Record) Spec {
	h.t.Helper()
	original := scan(scanID, "d-"+scanID, 1)
	original.Uploader = uploader
	if uploader.Kind == Connection {
		original.Collection = "col-" + scanID
	}
	h.register(original)
	s := derived(h.t, id, "d-"+scanID, 1, scanID, chunk)
	h.register(s)
	h.stage(s, chunk)
	return s
}

func (h *harness) claim(id, verifier string) Claim {
	h.t.Helper()
	staged, err := h.r.Staged("ws1", id)
	if err != nil {
		h.t.Fatal(err)
	}
	return claimOf(h.r, "ws1", id, staged.Digest, verifier, "comparison:1")
}

func TestTheVerifierIsAnIndependentHuman(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1.5", "USD")}
	h.extraction("scan", "ocr", Actor{ID: "uploader:1", Kind: Human}, chunk)
	for name, change := range map[string]func(*Claim){
		"the extractor":  func(c *Claim) { c.Verifier.ID = "extractor:1" },
		"the uploader":   func(c *Claim) { c.Verifier.ID = "uploader:1" },
		"an assistant":   func(c *Claim) { c.Verifier.Kind = Assistant },
		"a system":       func(c *Claim) { c.Verifier.Kind = System },
		"a connection":   func(c *Claim) { c.Verifier.Kind = Connection },
		"a replay":       func(c *Claim) { c.Verifier.Kind = Replay },
		"stray approver": func(c *Claim) { c.Approvers = []string{"someone"} },
	} {
		claim := h.claim("ocr", "verifier:1")
		change(&claim)
		if err := h.r.Verify("ws1", "ocr", claim); err != ErrVerifier || !errors.Is(err, ErrRejected) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := h.r.Verify("ws1", "ocr", h.claim("ocr", "verifier:1")); err != nil {
		t.Fatal(err)
	}
	if view := h.view("ocr"); view.Verification.Verifier != (Actor{ID: "verifier:1", Kind: Human}) || view.Verification.Confirmed != 1 || view.Verification.Evidence != "comparison:1" {
		t.Errorf("%+v", view.Verification)
	}
}

func TestAPushedOriginalIsVerifiedOutsideItsConnectionApprovers(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "2", "EUR")}
	h.extraction("pushed", "ocr", Actor{ID: "conn-1", Kind: Connection}, chunk)
	approvers := []string{"approver:1", "approver:2"}
	for name, change := range map[string]func(*Claim){
		"no approvers stated": func(c *Claim) { c.Approvers = nil },
		"empty approvers":     func(c *Claim) { c.Approvers = []string{} },
		"an approver":         func(c *Claim) { c.Approvers, c.Verifier.ID = approvers, "approver:2" },
		"the connection":      func(c *Claim) { c.Approvers, c.Verifier.ID = approvers, "conn-1" },
		"a malformed list":    func(c *Claim) { c.Approvers = []string{"approver 1"} },
	} {
		claim := h.claim("ocr", "verifier:1")
		change(&claim)
		if err := h.r.Verify("ws1", "ocr", claim); err != ErrVerifier {
			t.Errorf("%s: %v", name, err)
		}
	}
	claim := h.claim("ocr", "verifier:1")
	claim.Approvers = approvers
	if err := h.r.Verify("ws1", "ocr", claim); err != nil {
		t.Fatal(err)
	}
	none := h.claim("ocr", "verifier:1")
	none.Approvers = []string{}
	if err := h.r.Verify("ws1", "ocr", none); err != nil {
		t.Errorf("a repeated verification: %v", err)
	}
}

func TestTheEvidenceConfirmsEveryRecordAtItsLocator(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1.5", "USD"), rec("k2", "20", "EUR")}
	h.extraction("scan", "ocr", Actor{ID: "uploader:1", Kind: Human}, chunk)
	for name, change := range map[string]func(*Claim){
		"partial":   func(c *Claim) { c.Confirmed = c.Confirmed[:1] },
		"none":      func(c *Claim) { c.Confirmed = nil },
		"twice":     func(c *Claim) { c.Confirmed[1] = c.Confirmed[0] },
		"other key": func(c *Claim) { c.Confirmed[1].Key = "k9" },
		"amount":    func(c *Claim) { c.Confirmed[0].Amount = "15" },
		"bad text":  func(c *Claim) { c.Confirmed[0].Amount = "1,5" },
		"currency":  func(c *Claim) { c.Confirmed[1].Currency = "USD" },
		"locator":   func(c *Claim) { c.Confirmed[0].Locator = "csv:r9" },
		"digest":    func(c *Claim) { c.Confirmed[0].Digest = digestOf("x") },
		"extra":     func(c *Claim) { c.Confirmed = append(c.Confirmed, Confirmation{Key: "k3"}) },
	} {
		claim := h.claim("ocr", "verifier:1")
		change(&claim)
		if err := h.r.Verify("ws1", "ocr", claim); err != ErrEvidence || !errors.Is(err, ErrRejected) {
			t.Errorf("%s: %v", name, err)
		}
	}
	claim := h.claim("ocr", "verifier:1")
	claim.Confirmed[0].Amount = "1.50"
	if err := h.r.Verify("ws1", "ocr", claim); err != nil {
		t.Errorf("an equal amount written otherwise: %v", err)
	}
}

func TestAnUnverifiedExtractionNeverReachesAManifest(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k1", "1.5", "USD")}
	h.extraction("scan", "ocr", Actor{ID: "uploader:1", Kind: Human}, chunk)
	if _, _, err := h.r.Seal("ws1", "scan"); err != nil {
		t.Fatal(err)
	}
	if state, gaps, err := h.r.Seal("ws1", "ocr"); err != ErrRejected || state != "" || len(gaps) != 1 || gaps[0].What != GapVerified {
		t.Fatalf("%v %v %v", state, gaps, err)
	}
	if view := h.status(october); view.WouldRefuse != RefuseBlocked || view.BlockerTotal != 1 || view.Blockers[0].What != Unreadable {
		t.Errorf("%+v", view)
	}
	at := Subject{WorkspaceID: "ws1", Provider: "aws", Scope: "payer-1", Period: "2026-10"}
	if _, err := h.r.Publish(at, 0); err == nil {
		t.Fatal("published an unverified extraction")
	}
	if err := h.r.Verify("ws1", "ocr", h.claim("ocr", "verifier:1")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.r.Seal("ws1", "ocr"); err != nil {
		t.Fatal(err)
	}
	h.publish(at, 0)
	if records := h.all(at, 1); len(records) != 1 || records[0].Artifact != "ocr" || records[0].Locator != "csv:r-k1" {
		t.Errorf("%+v", records)
	}
}

func TestArtifactsNameTheirActors(t *testing.T) {
	h := newHarness(t, nil)
	h.register(scan("scan", "d1", 1))
	chunk := []Record{rec("k1", "1", "USD")}
	for name, change := range map[string]func(*Spec){
		"original without uploader": func(s *Spec) { *s = base("o1", "d2", 1); s.Uploader = Actor{} },
		"original with extractor":   func(s *Spec) { *s = base("o2", "d2", 1); s.Extractor = Actor{ID: "x", Kind: System} },
		"assistant uploader":        func(s *Spec) { *s = base("o3", "d2", 1); s.Uploader.Kind = Assistant },
		"replay uploader":           func(s *Spec) { *s = base("o4", "d2", 1); s.Uploader.Kind = Replay },
		"malformed uploader":        func(s *Spec) { *s = base("o5", "d2", 1); s.Uploader.ID = "a b" },
		"extraction without method": func(s *Spec) { s.Extractor = Actor{} },
		"extraction with uploader":  func(s *Spec) { s.Uploader = Actor{ID: "u", Kind: Human} },
		"connection extractor":      func(s *Spec) { s.Extractor.Kind = Connection },
		"replay extractor":          func(s *Spec) { s.Extractor.Kind = Replay },
	} {
		s := derived(t, "ocr", "d1", 1, "scan", chunk)
		change(&s)
		if _, _, err := h.r.Register(s); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, kind := range []ActorKind{Human, Assistant, System} {
		s := derived(t, "ocr-"+string(kind), "d1", 1, "scan", chunk)
		s.Extractor.Kind = kind
		h.register(s)
	}
	pushed := base("pushed", "d3", 1)
	pushed.Uploader = Actor{ID: "conn-1", Kind: Connection}
	pushed.Collection = "col-pushed"
	h.register(pushed)
	changed := pushed
	changed.Uploader.ID = "conn-2"
	if _, _, err := h.r.Register(changed); err != ErrConflict {
		t.Errorf("another uploader: %v", err)
	}
}

func TestAReplayRegistryRestatesRecordedActors(t *testing.T) {
	clock := &testClock{at: start}
	r, err := NewReplayRegistry(testLimits(), testProfile(t), clock.read)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewReplayRegistry(Limits{}, testProfile(t), clock.read); err != ErrInvalid {
		t.Error(err)
	}
	h := &harness{t: t, r: r, clock: clock}
	original := scan("scan", "d1", 1)
	original.Uploader = Actor{ID: "reproduction", Kind: Replay}
	h.register(original)
	chunk := []Record{rec("k1", "1", "USD")}
	s := derived(t, "ocr", "d1", 1, "scan", chunk)
	s.Extractor = Actor{ID: "reproduction", Kind: Replay}
	h.register(s)
	h.stage(s, chunk)
	claim := h.claim("ocr", "replayer")
	claim.Verifier.Kind = Replay
	if err := r.Verify("ws1", "ocr", claim); err != nil {
		t.Fatal(err)
	}
}

func TestStagedRecordsAreACopyInKeyOrder(t *testing.T) {
	h := newHarness(t, nil)
	chunk := []Record{rec("k2", "2", "USD"), rec("k1", "1.50", "EUR")}
	s := original(t, "a", "d1", 1, chunk)
	h.register(s)
	h.stage(s, chunk)
	records, err := h.r.StagedRecords("ws1", "a")
	want := []Record{rec("k1", "1.5", "EUR"), rec("k2", "2", "USD")}
	want[0].Digest = chunk[1].Digest
	if err != nil || len(records) != 2 || records[0] != want[0] || records[1] != want[1] {
		t.Errorf("%+v %v", records, err)
	}
	for name, call := range map[string]func() error{
		"malformed": func() error { _, err := h.r.StagedRecords("ws1", ""); return err },
		"workspace": func() error { _, err := h.r.StagedRecords("ws9", "a"); return err },
		"artifact":  func() error { _, err := h.r.StagedRecords("ws1", "zz"); return err },
	} {
		if err := call(); err != ErrInvalid && err != ErrNotFound {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := h.r.Abandon("ws1", "a", Superseded); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.StagedRecords("ws1", "a"); err != ErrRejected {
		t.Errorf("an abandoned artifact: %v", err)
	}
}
