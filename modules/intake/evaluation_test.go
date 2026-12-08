package intake

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func unscanned(t testing.TB, id, document string, revision uint64, chunks ...[]Record) Spec {
	s := original(t, id, document, revision, chunks...)
	s.Scan, s.Evaluation = NotRun, []string{EvaluationUnscanned}
	return s
}

func admitting(l *Limits) { l.AdmitUnscanned = true }

func TestAnUnscannedOriginalRegistersOnlyWithTheMarkAndTheLimit(t *testing.T) {
	rows := []Record{rec("k1", "1", "USD")}
	for _, c := range []struct {
		name   string
		change func(*Limits)
		spec   func() Spec
		state  State
		want   []string
	}{
		{"no mark and no limit", nil, func() Spec { s := unscanned(t, "a1", "d1", 1, rows); s.Evaluation = nil; return s }, Rejected, []string{ScanNotRun}},
		{"no mark under the limit", admitting, func() Spec { s := unscanned(t, "a1", "d1", 1, rows); s.Evaluation = nil; return s }, Rejected, []string{ScanNotRun}},
		{"the mark without the limit", nil, func() Spec { return unscanned(t, "a1", "d1", 1, rows) }, Rejected, []string{ScanNotRun}},
		{"the mark under the limit", admitting, func() Spec { return unscanned(t, "a1", "d1", 1, rows) }, Staging, nil},
		{"the mark does not lift a syntax fault", admitting, func() Spec { s := unscanned(t, "a1", "d1", 1, rows); s.Syntax = NotRun; return s }, Rejected, []string{SyntaxNotRun}},
		{"the mark does not lift a failed scan", admitting, func() Spec { s := unscanned(t, "a1", "d1", 1, rows); s.Scan = Failed; return s }, "", nil},
	} {
		h := newHarness(t, c.change)
		state, reasons, err := h.r.Register(c.spec())
		if c.state == "" {
			wantErr(t, err, ErrInvalid, c.name)
			continue
		}
		if err != nil || state != c.state || !reflect.DeepEqual(reasons, c.want) {
			t.Errorf("%s: %v %v %v", c.name, state, reasons, err)
		}
	}
}

func TestTheEvaluationMarkIsAClosedSortedVocabulary(t *testing.T) {
	for name, values := range map[string][]string{
		"unknown":          {"provider_limited"},
		"twice":            {EvaluationUnscanned, EvaluationUnscanned},
		"empty value":      {""},
		"unsorted unknown": {EvaluationUnscanned, "a"},
	} {
		h := newHarness(t, admitting)
		s := unscanned(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")})
		s.Evaluation = values
		_, _, err := h.r.Register(s)
		wantErr(t, err, ErrInvalid, name)
	}
	h := newHarness(t, admitting)
	scanned := original(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	scanned.Evaluation = []string{EvaluationUnscanned}
	_, _, err := h.r.Register(scanned)
	wantErr(t, err, ErrInvalid, "a scanned file cannot carry the unscanned mark")
	window := Spec{ID: "w1", Subject: Subject{WorkspaceID: "ws1", Provider: "vm", Scope: "host-1", Period: "2026-10", Purpose: PurposeVMHistory}, Document: "w1", Kind: LocatorKeys,
		Revision: 1, Bytes: digestOf("w1"), Role: Original, Holds: Empty, Size: 1, Expanded: 1, Location: "store:w1", Collection: "c1", Scan: NotRun, Syntax: NotRun,
		Bodies: NotRun, Uploader: Actor{ID: "collector", Kind: System}, Evaluation: []string{EvaluationUnscanned}}
	_, _, err = h.r.Register(window)
	wantErr(t, err, ErrInvalid, "a VM window cannot carry the mark")
}

func TestTheMarkIsPartOfTheFingerprintOnlyWhenPresent(t *testing.T) {
	s := original(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	plain := fingerprint(s, nil)
	if strings.Contains(plain, "\x04") {
		t.Fatal("an unmarked spec gained an evaluation part")
	}
	s.Evaluation = []string{}
	if fingerprint(s, nil) != plain {
		t.Fatal("an empty mark changed the fingerprint")
	}
	s.Scan, s.Evaluation = NotRun, []string{EvaluationUnscanned}
	if fingerprint(s, nil) == plain {
		t.Fatal("the mark is not in the fingerprint")
	}
	h := newHarness(t, admitting)
	h.register(unscanned(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")}))
	bare := unscanned(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	bare.Evaluation = nil
	_, _, err := h.r.Register(bare)
	wantErr(t, err, ErrConflict, "the same artifact without its mark")
}

func TestEncodingsWithoutTheMarkKeepTheirBytes(t *testing.T) {
	spec, err := json.Marshal(original(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")}))
	if err != nil || strings.Contains(string(spec), "Evaluation") {
		t.Fatalf("spec %s %v", spec, err)
	}
	limits, err := json.Marshal(testLimits())
	if err != nil || strings.Contains(string(limits), "AdmitUnscanned") {
		t.Fatalf("limits %s %v", limits, err)
	}
	view, err := json.Marshal(ManifestView{})
	if err != nil || strings.Contains(string(view), "Evaluation") {
		t.Fatalf("manifest %s %v", view, err)
	}
}

func TestAManifestCarriesTheUnionOfItsArtifactsMarksAndReplaysIt(t *testing.T) {
	journal := &memoryJournal{}
	h := journaled(t, admitting, journal)
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.publish(october, 0)
	clean, err := h.r.Manifest(october, 1)
	if err != nil || len(clean.Evaluation) != 0 {
		t.Fatalf("a scanned manifest %+v %v", clean.Evaluation, err)
	}
	rows := []Record{rec("k2", "2", "USD")}
	marked := unscanned(t, "a2", "d2", 1, rows)
	h.seal(marked, rows)
	if view := h.view("a2"); !reflect.DeepEqual(view.Spec.Evaluation, []string{EvaluationUnscanned}) || view.State != Sealed {
		t.Fatalf("artifact %+v", view)
	}
	h.publish(october, 1)
	view, err := h.r.Manifest(october, 2)
	if err != nil || !reflect.DeepEqual(view.Evaluation, []string{EvaluationUnscanned}) {
		t.Fatalf("union %+v %v", view.Evaluation, err)
	}
	view.Evaluation[0] = "changed"
	if again, _ := h.r.Manifest(october, 2); again.Evaluation[0] != EvaluationUnscanned {
		t.Fatal("a caller changed the stored mark")
	}
	again := restarted(t, admitting, journal, h.clock.at)
	if got, err := again.r.Manifest(october, 2); err != nil || !reflect.DeepEqual(got.Evaluation, []string{EvaluationUnscanned}) {
		t.Fatalf("replayed %+v %v", got.Evaluation, err)
	}
	if got := again.view("a2"); got.State != Sealed || !reflect.DeepEqual(got.Spec.Evaluation, []string{EvaluationUnscanned}) {
		t.Fatalf("replayed artifact %+v", got)
	}
	off := restarted(t, nil, journal, h.clock.at)
	if got := off.view("a2"); got.State != Sealed {
		t.Fatalf("the recorded limit did not govern the replay: %+v", got)
	}
	if state := off.register(unscanned(t, "a3", "d3", 1, rows)); state != Rejected {
		t.Fatalf("the current limit is not in force for a new artifact: %v", state)
	}
}

func TestTheMarkIsNotVisibleAcrossWorkspaces(t *testing.T) {
	h := newHarness(t, admitting)
	rows := []Record{rec("k1", "1", "USD")}
	h.seal(unscanned(t, "a1", "d1", 1, rows), rows)
	if _, err := h.r.Artifact("ws2", "a1"); err == nil {
		t.Fatal("another workspace read the marked artifact")
	}
	other := october
	other.WorkspaceID = "ws2"
	if _, err := h.r.Manifest(other, 1); err == nil {
		t.Fatal("another workspace read a manifest")
	}
}

func TestAnEvictedManifestKeepsItsMark(t *testing.T) {
	h := newHarness(t, admitting)
	rows := []Record{rec("k1", "1", "USD")}
	h.seal(unscanned(t, "a1", "d1", 1, rows), rows)
	h.publish(october, 0)
	h.sealRows("a2", "d2", 1, []Record{rec("k2", "2", "USD")})
	h.publish(october, 1)
	h.clock.advance(3650 * day)
	if out := h.evict(30*day, 3650*day, none); out.Manifests != 1 {
		t.Fatalf("evicted %+v", out)
	}
	view, err := h.r.Manifest(october, 1)
	if err != ErrEvicted || !view.Evicted || !reflect.DeepEqual(view.Evaluation, []string{EvaluationUnscanned}) {
		t.Fatalf("the evicted manifest lost its mark: %+v %v", view, err)
	}
	if latest, err := h.r.Manifest(october, 2); err != nil || !reflect.DeepEqual(latest.Evaluation, []string{EvaluationUnscanned}) {
		t.Fatalf("the latest manifest %+v %v", latest.Evaluation, err)
	}
}
