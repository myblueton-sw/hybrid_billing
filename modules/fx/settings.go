package fx

import (
	"crypto/sha256"
	"sort"
	"time"
)

const (
	versionLabel = "fx_policy_version_v1"
	maxQuanta    = 50
)

func seedQuanta() map[string]string {
	return map[string]string{"KRW": "1", "JPY": "1", "USD": "0.01", "EUR": "0.01"}
}

func copyApprovals(approvals *Approvals) *Approvals {
	if approvals == nil {
		return nil
	}
	made := *approvals
	made.Approvers = append([]string{}, approvals.Approvers...)
	return &made
}

func versionDigest(workspace, id string, attrs PolicyAttributes, in VersionInput) string {
	p := printer{sum: sha256.New()}
	for _, text := range []string{versionLabel, workspace, id, attrs.Level, attrs.Key, attrs.Purpose, attrs.Source, attrs.Target} {
		p.field(text)
	}
	p.number(in.Version)
	for _, text := range []string{in.Effective, in.Author, in.Method} {
		p.field(text)
	}
	p.number(in.Unit)
	for _, text := range []string{in.Value, in.Evidence, in.RateSource, in.Series, in.Construction, in.Pivot, in.Rule} {
		p.field(text)
	}
	p.number(in.MaxDays)
	p.field(in.Month)
	p.field(in.Averaging)
	p.number(in.LeastDays)
	p.field(in.Spread)
	p.field(in.Fee)
	p.number(in.QuoteScale)
	for _, text := range []string{in.QuoteMode, in.Tolerance, in.Quantum, in.AmountMode, in.Order, in.Calendar} {
		p.field(text)
	}
	return p.hex()
}

func (r *Registry) recordingDate(now time.Time) time.Time {
	at := now.Add(time.Duration(r.offset) * time.Minute)
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
}

func (r *Registry) quantumFits(target string, in VersionInput) bool {
	if in.Method == MethodEnded || in.Method == MethodDefaultAllowed {
		return true
	}
	quantum, ok := r.table[target]
	return ok && quantum == in.Quantum
}

func validQuanta(table map[string]string) bool {
	if len(table) < 1 || len(table) > maxQuanta {
		return false
	}
	for code, quantum := range table {
		if _, known := quanta[quantum]; !validCurrency(code) || !known {
			return false
		}
	}
	return true
}

func (r *Registry) SetQuanta(table map[string]string) error {
	if !validQuanta(table) {
		return ErrInvalid
	}
	made := make(map[string]string, len(table))
	for code, quantum := range table {
		made[code] = quantum
	}
	now := r.enter()
	defer r.leave()
	changed := map[string]bool{}
	for code, quantum := range made {
		if r.table[code] != quantum {
			changed[code] = true
		}
	}
	for code := range r.table {
		if _, kept := made[code]; !kept {
			changed[code] = true
		}
	}
	if len(changed) == 0 {
		return nil
	}
	names := make([]string, 0, len(r.workspaces))
	for workspace := range r.workspaces {
		names = append(names, workspace)
	}
	sort.Strings(names)
	marks := []Mark{}
	for _, workspace := range names {
		s := r.workspaces[workspace]
		ids := map[string]bool{}
		for code := range changed {
			for id := range s.index.currencies[code] {
				ids[id] = true
			}
		}
		marks = append(marks, s.linked(workspace, ids, nil)...)
	}
	if err := r.note(Op{Kind: OpQuanta, At: now, Quanta: quantaList(made), Marks: marks}); err != nil {
		return err
	}
	r.table = made
	r.apply(marks)
	return nil
}

func (r *Registry) Quanta() []string {
	r.enter()
	defer r.leave()
	return quantaList(r.table)
}

func (r *Registry) SetOffset(minutes int) error {
	if minutes < minOffset || minutes > maxOffset {
		return ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	if r.offset == minutes {
		return nil
	}
	if err := r.note(Op{Kind: OpOffset, At: now, Offset: &minutes}); err != nil {
		return err
	}
	r.offset = minutes
	return nil
}

func (r *Registry) versionMarks(workspace, id string, v *version) []Mark {
	attrs := r.workspaces[workspace].policies[id].attrs
	return r.placeMarks(workspace, place{attrs.Level, attrs.Key, attrs.Purpose, attrs.Source, attrs.Target}, v.effective)
}
