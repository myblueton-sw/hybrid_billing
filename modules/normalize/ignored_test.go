package normalize

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func (h *harness) declareIgnoring(ignored []string) (uint64, error) {
	h.t.Helper()
	if h.r.targets["t1"] == nil {
		if err := h.r.DeclareTarget(testTarget()); err != nil {
			h.t.Fatal(err)
		}
	}
	return h.r.DeclareMappingIgnoring(mapping, uint64(len(h.r.mappings[mapping])), testEntries(), ignored)
}

func manyColumns(count int) []string {
	out := make([]string, count)
	for index := range out {
		out[index] = fmt.Sprintf("x_%04d", index)
	}
	return out
}

func TestIgnoredColumnsAreASortedClosedPartOfTheRevision(t *testing.T) {
	h := newHarness(t, nil)
	first, err := h.declareIgnoring(nil)
	if err != nil || first != 1 {
		t.Fatalf("plain %d %v", first, err)
	}
	if again, err := h.declareIgnoring([]string{}); err != nil || again != 1 {
		t.Fatalf("an empty list is the same revision: %d %v", again, err)
	}
	ignored := []string{"x_Discounts", "x_Operation", "x_ServiceCode"}
	second, err := h.declareIgnoring(ignored)
	if err != nil || second != 2 {
		t.Fatalf("ignoring %d %v", second, err)
	}
	if again, err := h.declareIgnoring(append([]string(nil), ignored...)); err != nil || again != 2 {
		t.Fatalf("the same list is the same revision: %d %v", again, err)
	}
	view, err := h.r.Revision(mapping, 2)
	if err != nil || !reflect.DeepEqual(view.Ignored, ignored) {
		t.Fatalf("view %+v %v", view.Ignored, err)
	}
	view.Ignored[0] = "changed"
	if again, _ := h.r.Revision(mapping, 2); again.Ignored[0] != "x_Discounts" {
		t.Fatal("a caller changed the stored list")
	}
	if plain, _ := h.r.Revision(mapping, 1); plain.Ignored != nil {
		t.Fatalf("the first revision gained ignored columns: %+v", plain.Ignored)
	}
	for name, list := range map[string][]string{
		"unsorted": {"x_Operation", "x_Discounts"},
		"twice":    {"x_Operation", "x_Operation"},
		"invalid":  {"x Operation"},
		"empty":    {""},
		"too many": manyColumns(maxIgnored + 1),
	} {
		if _, err := h.declareIgnoring(list); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	if number, err := h.declareIgnoring(manyColumns(maxIgnored)); err != nil || number != 3 {
		t.Errorf("the most columns: %d %v", number, err)
	}
	if _, err := h.declareIgnoring([]string{"BilledCost", "x_Operation"}); err != ErrRejected {
		t.Errorf("a mapped source cannot also be ignored: %v", err)
	}
	if len(h.r.mappings[mapping]) != 3 {
		t.Fatalf("a refused declaration stored a revision: %d", len(h.r.mappings[mapping]))
	}
}

func TestIgnoredColumnsReplayAndAreAbsentFromOlderEncodings(t *testing.T) {
	h, journal := journaled(t)
	if _, err := h.declareIgnoring(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.declareIgnoring([]string{"x_Operation"}); err != nil {
		t.Fatal(err)
	}
	ops := journal.ops(t)
	var mappings []string
	for _, line := range journal.lines {
		if strings.Contains(string(line), `"kind":"mapping"`) {
			mappings = append(mappings, string(line))
		}
	}
	if len(mappings) != 2 || strings.Contains(mappings[0], "ignored_columns") || !strings.Contains(mappings[1], `"ignored_columns":["x_Operation"]`) {
		t.Fatalf("encodings %q", mappings)
	}
	again, _, err := restarted(t, h, ops, testSettings(t))
	if err != nil {
		t.Fatal(err)
	}
	view, err := again.r.Revision(mapping, 2)
	if err != nil || !reflect.DeepEqual(view.Ignored, []string{"x_Operation"}) {
		t.Fatalf("replayed %+v %v", view.Ignored, err)
	}
	if got, want := again.r.dump(), h.r.dump(); got != want {
		t.Fatalf("replay differs:\n%s\n---\n%s", want, got)
	}
	encoded, err := json.Marshal(Input{Scope: "s", Period: "p", Manifest: 1})
	if err != nil || strings.Contains(string(encoded), "Evaluation") {
		t.Fatalf("input %s %v", encoded, err)
	}
	encoded, err = json.Marshal(RevisionView{})
	if err != nil || strings.Contains(string(encoded), "Ignored") {
		t.Fatalf("revision view %s %v", encoded, err)
	}
}

func TestARunCarriesTheManifestEvaluationAndIgnoresTheCallers(t *testing.T) {
	h := newHarness(t, nil)
	h.declare(testEntries())
	h.inputs.set(func(at Subject, state *ManifestState) error {
		if at.Period == "2026-10" {
			state.Evaluation = []string{"unscanned"}
		}
		return nil
	})
	dropped := spec("run-1", 1, 1)
	h.open(dropped)
	if view := h.view("run-1"); !reflect.DeepEqual(view.Spec.Input.Evaluation, []string{"unscanned"}) {
		t.Fatalf("a run dropped the manifest's mark: %+v", view.Spec.Input)
	}
	view := h.view("run-1")
	view.Spec.Input.Evaluation[0] = "changed"
	if again := h.view("run-1"); again.Spec.Input.Evaluation[0] != "unscanned" {
		t.Fatal("a caller changed the stored mark")
	}
	forged := spec("run-2", 1, 1)
	forged.Input.Period = "2026-11"
	forged.Window = nil
	forged.Input.Evaluation = []string{"forged"}
	h.open(forged)
	if view := h.view("run-2"); view.Spec.Input.Evaluation != nil {
		t.Fatalf("a caller-supplied mark was kept: %+v", view.Spec.Input)
	}
	cleared := spec("run-3", 1, 1)
	cleared.Input.Evaluation = []string{}
	h.open(cleared)
	if view := h.view("run-3"); !reflect.DeepEqual(view.Spec.Input.Evaluation, []string{"unscanned"}) {
		t.Fatalf("an empty caller value cleared the mark: %+v", view.Spec.Input)
	}
}

func TestARunReplaysTheRecordedEvaluation(t *testing.T) {
	h, journal := journaled(t)
	h.declare(testEntries())
	h.inputs.set(func(_ Subject, state *ManifestState) error { state.Evaluation = []string{"unscanned"}; return nil })
	h.open(spec("run-1", 1, 1))
	h.inputs.set(nil)
	again, _, err := restarted(t, h, journal.ops(t), testSettings(t))
	if err != nil {
		t.Fatal(err)
	}
	if view := again.view("run-1"); !reflect.DeepEqual(view.Spec.Input.Evaluation, []string{"unscanned"}) {
		t.Fatalf("replay lost the mark: %+v", view.Spec.Input)
	}
}
