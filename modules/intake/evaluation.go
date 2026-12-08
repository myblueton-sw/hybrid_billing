package intake

import (
	"slices"
	"strconv"
	"strings"
)

const (
	EvaluationUnscanned      = "unscanned"
	EvaluationComputedTotals = "computed_totals"
)

func knownEvaluation(value string) bool {
	return value == EvaluationUnscanned || value == EvaluationComputedTotals
}

func validEvaluation(s Spec) bool {
	if len(s.Evaluation) == 0 {
		return s.StatedRows == 0
	}
	if s.Subject.Purpose == PurposeVMHistory || !slices.IsSorted(s.Evaluation) || len(slices.Compact(slices.Clone(s.Evaluation))) != len(s.Evaluation) {
		return false
	}
	for _, value := range s.Evaluation {
		if !knownEvaluation(value) {
			return false
		}
	}
	if slices.Contains(s.Evaluation, EvaluationComputedTotals) != (s.StatedRows > 0) {
		return false
	}
	return !slices.Contains(s.Evaluation, EvaluationUnscanned) || s.Scan == NotRun
}

func (r *Registry) statedRows(s Spec) error {
	connected := s.Uploader.Kind == Connection || s.Uploader.Kind == Replay && r.replay
	if s.Role != Original || s.Holds != Rows || s.Totals != CallerComputed || len(s.StatedTotals) != 0 || !connected || int64(s.Rows) != s.StatedRows {
		return ErrInvalid
	}
	if !validParty(s.Sender) || !validParty(s.Recipient) || !validParty(s.OriginalNumber) {
		return ErrInvalid
	}
	return nil
}

func statedRowsPrint(rows int64) []string {
	if rows == 0 {
		return nil
	}
	return []string{"\x05", strconv.FormatInt(rows, 10)}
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
