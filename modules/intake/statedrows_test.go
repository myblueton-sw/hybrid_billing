package intake

import (
	"strings"
	"testing"
)

func connected(t testing.TB, id, document string, revision uint64, chunks ...[]Record) Spec {
	s := original(t, id, document, revision, chunks...)
	s.Totals, s.StatedTotals, s.StatedRows = CallerComputed, nil, int64(s.Rows)
	s.Uploader, s.Evaluation = Actor{ID: "conn-1", Kind: Connection}, []string{EvaluationComputedTotals}
	return s
}

func TestAConnectionOriginalStatesItsRowCountAndCarriesTheMark(t *testing.T) {
	rows := []Record{rec("k1", "1.25", "USD"), rec("k2", "2", "USD")}
	h := newHarness(t, nil)
	s := connected(t, "a1", "d1", 1, rows)
	h.seal(s, rows)
	view := h.view("a1")
	if view.Spec.StatedRows != 2 || len(view.Spec.StatedTotals) != 0 || view.Spec.Totals != CallerComputed || len(view.Spec.Evaluation) != 1 {
		t.Fatalf("%+v", view.Spec)
	}
	published := h.publish(october, 0)
	manifest, err := h.r.Manifest(october, published.Number)
	if err != nil || len(manifest.Evaluation) != 1 || manifest.Evaluation[0] != EvaluationComputedTotals {
		t.Fatalf("manifest %+v %v", manifest.Evaluation, err)
	}
	for name, change := range map[string]func(*Spec){
		"rows that differ":      func(s *Spec) { s.StatedRows = 3 },
		"no mark":               func(s *Spec) { s.Evaluation = nil },
		"a human uploader":      func(s *Spec) { s.Uploader = Actor{ID: "user-1", Kind: Human} },
		"a stated total":        func(s *Spec) { s.StatedTotals = map[string]string{"USD": "3.25"} },
		"source-stated totals":  func(s *Spec) { s.Totals = SourceStated },
		"no original number":    func(s *Spec) { s.OriginalNumber = "" },
		"a negative row count":  func(s *Spec) { s.StatedRows = -1 },
		"the mark without rows": func(s *Spec) { s.StatedRows = 0 },
	} {
		spec := connected(t, "b1", "d2", 1, rows)
		change(&spec)
		if _, _, err := newHarness(t, nil).r.Register(spec); err != ErrInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	plain := original(t, "c1", "d3", 1, rows)
	if strings.Contains(fingerprint(plain, nil), "\x05") || !strings.Contains(fingerprint(connected(t, "c1", "d3", 1, rows), nil), "\x05\x002") {
		t.Error("the stated row count is part of the fingerprint only when present")
	}
}

func TestAComputedTotalIsStillCheckedAgainstTheStagedRows(t *testing.T) {
	rows := []Record{rec("k1", "1.25", "USD")}
	h := newHarness(t, nil)
	s := connected(t, "a1", "d1", 1, rows)
	s.Sums = map[string]string{"USD": "9"}
	h.register(s)
	h.stage(s, rows)
	if state, gaps, err := h.r.Seal("ws1", "a1"); err == nil && state == Sealed {
		t.Fatalf("sealed with a wrong computed sum %v %v", state, gaps)
	}
}
