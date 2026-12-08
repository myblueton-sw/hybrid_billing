package intake

import (
	"slices"
	"strings"
)

const EvaluationUnscanned = "unscanned"

func knownEvaluation(value string) bool { return value == EvaluationUnscanned }

func validEvaluation(s Spec) bool {
	if len(s.Evaluation) == 0 {
		return true
	}
	if s.Subject.Purpose == PurposeVMHistory || !slices.IsSorted(s.Evaluation) || len(slices.Compact(slices.Clone(s.Evaluation))) != len(s.Evaluation) {
		return false
	}
	for _, value := range s.Evaluation {
		if !knownEvaluation(value) {
			return false
		}
	}
	return !slices.Contains(s.Evaluation, EvaluationUnscanned) || s.Scan == NotRun
}

func (r *Registry) admitsUnscanned(s Spec) bool {
	return r.limits.AdmitUnscanned && s.Scan == NotRun && slices.Contains(s.Evaluation, EvaluationUnscanned)
}

func evaluationPrint(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	return []string{"\x04", strings.Join(values, ",")}
}

func evaluationOf(ws *workspace, records []counted) []string {
	seen := map[string]bool{}
	for _, record := range records {
		for a := ws.artifacts[record.artifact]; a != nil; a = a.original {
			for _, value := range a.spec.Evaluation {
				seen[value] = true
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for value := range seen {
		out = append(out, value)
	}
	slices.Sort(out)
	return out
}
