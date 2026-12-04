package formula

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func validCounts(impact Impact) bool {
	for _, count := range []int{impact.Epoch, impact.Evaluated, impact.Changed, impact.WithoutValue, impact.Failed} {
		if count < 0 || count > maxCount {
			return false
		}
	}
	return validID(impact.Manifest) && validDigest(impact.ManifestDigest) &&
		(impact.Coverage == CoverageFull || impact.Coverage == CoverageSample) &&
		impact.Changed <= impact.Evaluated && impact.WithoutValue+impact.Failed <= impact.Evaluated-impact.Changed &&
		validDigest(impact.ResultDigest) && validCurrency(impact.Currency) && validID(impact.Requester)
}

func amount(profile decimal.Profile, text string) (decimal.Decimal, error) {
	if text == "" || len(text) > maxNumberBytes {
		return decimal.Decimal{}, ErrInvalid
	}
	value, err := decimal.Parse(profile, text)
	if err != nil {
		return decimal.Decimal{}, ErrInvalid
	}
	return value, nil
}

func amountError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, decimal.ErrInputBound), errors.Is(err, decimal.ErrResultBound), errors.Is(err, decimal.ErrIntermediateBound):
		return ErrAmount
	}
	return ErrInvalid
}

func (r *Registry) checkImpact(impact Impact) error {
	if !validCounts(impact) {
		return ErrInvalid
	}
	if len(impact.Differences) > r.limits.Subjects {
		return ErrLimit
	}
	states := map[string]int{}
	subjects := map[string]bool{}
	total, _ := decimal.Parse(r.profile, "0")
	for _, difference := range impact.Differences {
		if !validID(difference.Subject) || !validDigest(difference.SubjectDigest) || subjects[difference.Subject] {
			return ErrInvalid
		}
		subjects[difference.Subject] = true
		states[difference.State]++
		baseline, err := amount(r.profile, difference.Baseline)
		if err != nil {
			return err
		}
		if difference.State != DifferenceChanged {
			if (difference.State != DifferenceWithout && difference.State != DifferenceFailed) || difference.New != "" || difference.Delta != "" {
				return ErrInvalid
			}
			continue
		}
		after, err := amount(r.profile, difference.New)
		if err != nil {
			return err
		}
		delta, err := amount(r.profile, difference.Delta)
		if err != nil {
			return err
		}
		if delta.Sign() == 0 {
			return ErrInvalid
		}
		moved, err := decimal.Sub(r.profile, after, baseline)
		if err != nil {
			return amountError(err)
		}
		if !moved.Equal(delta) {
			return ErrInvalid
		}
		if delta.Sign() < 0 {
			delta, err = decimal.Neg(r.profile, delta)
		}
		if err == nil {
			total, err = decimal.Add(r.profile, total, delta)
		}
		if err != nil {
			return amountError(err)
		}
	}
	if len(impact.Absolute) > maxNumberBytes {
		return ErrInvalid
	}
	absolute, err := decimal.Parse(r.profile, impact.Absolute)
	if err != nil {
		return amountError(err)
	}
	if !absolute.Equal(total) || states[DifferenceChanged] != impact.Changed ||
		states[DifferenceWithout] != impact.WithoutValue || states[DifferenceFailed] != impact.Failed {
		return ErrInvalid
	}
	return nil
}

func sameImpact(left, right Impact) bool {
	if len(left.Differences) != len(right.Differences) {
		return false
	}
	for index := range left.Differences {
		if left.Differences[index] != right.Differences[index] {
			return false
		}
	}
	left.Differences, right.Differences = nil, nil
	return left.Manifest == right.Manifest && left.ManifestDigest == right.ManifestDigest && left.Epoch == right.Epoch &&
		left.Coverage == right.Coverage && left.Evaluated == right.Evaluated && left.Changed == right.Changed &&
		left.WithoutValue == right.WithoutValue && left.Failed == right.Failed && left.ResultDigest == right.ResultDigest &&
		left.Currency == right.Currency && left.Absolute == right.Absolute && left.Requester == right.Requester
}

func (rev *revision) retire(record ImpactRecord) {
	record.Impact.Differences = nil
	rev.history = append(rev.history, record)
}

func (r *Registry) RecordImpact(workspace, set string, number int, actor string, impact Impact) (RevisionView, error) {
	if !validID(workspace) || !validID(set) || !validRevision(number) || !validID(actor) {
		return RevisionView{}, ErrInvalid
	}
	if err := r.checkImpact(impact); err != nil {
		return RevisionView{}, err
	}
	now := r.enter()
	defer r.leave()
	f, rev, ok := r.find(workspace, set, number)
	if !ok {
		return RevisionView{}, ErrNotFound
	}
	if rev.impact != nil && sameImpact(rev.impact.Impact, impact) {
		if rev.impact.RecordedBy != actor {
			return RevisionView{}, ErrConflict
		}
		return f.view(set, rev), nil
	}
	if rev.impact != nil && rev.impact.Approval != nil && rev.impact.Impact.Epoch == f.epoch {
		return RevisionView{}, ErrConflict
	}
	if (rev.state != StateChecked && rev.state != StateImpactRecorded && rev.state != StateApprovalRecorded) || impact.Epoch != f.epoch {
		return RevisionView{}, ErrRejected
	}
	if rev.impact != nil && len(rev.history) >= r.limits.History {
		return RevisionView{}, ErrLimit
	}
	impact = copyImpact(impact)
	subject := subjectDigest(workspace, set, number, rev.digest, rev.limitsDigest, impact)
	base := Op{Format: OpFormat, At: now, Workspace: workspace, Set: set, Revision: number, Sequence: f.sequence + 1, Actor: actor}
	if err := r.note(impactOps(base, impact, subject)...); err != nil {
		return RevisionView{}, err
	}
	if rev.impact != nil {
		rev.retire(*rev.impact)
	}
	rev.impact = &ImpactRecord{Impact: impact, Subject: subject, RecordedBy: actor, At: now}
	rev.state = StateImpactRecorded
	f.sequence++
	return f.view(set, rev), nil
}
