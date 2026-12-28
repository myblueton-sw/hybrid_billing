package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func demoNetted(c chargeCandidate) chargeCandidate {
	in, result := &c.Envelope.Input, c.Envelope.Result
	if in.Workspace != SampleWorkspace || in.SourceMode != "synthetic" || c.Digest == "" || in.FX != nil || c.Envelope.FXResult != nil || len(result.Excluded) != 0 || len(in.Lines) != len(in.Normalized.Rows) || len(result.Netted) >= len(in.Lines) {
		return chargeCandidate{}
	}
	profile, err := decimal.NewProfile(in.Profile)
	if err != nil {
		return chargeCandidate{}
	}
	add := func(a, b string) (string, bool) {
		if a == "" || b == "" {
			return "", true
		}
		x, e := decimal.Parse(profile, a)
		y, f := decimal.Parse(profile, b)
		if e != nil || f != nil {
			return "", false
		}
		sum, e := decimal.Add(profile, x, y)
		if e != nil {
			return "", false
		}
		return sum.String(), true
	}
	lines := map[string]rating.Line{}
	for _, l := range in.Lines {
		if !validRequestID(l.ID) || lines[l.ID].ID != "" || l.Currency != result.Currency {
			return chargeCandidate{}
		}
		lines[l.ID] = l
	}
	seen := map[normalize.RowKey]bool{}
	rows := map[string]normalizedRowOrigin{}
	for _, r := range in.Normalized.Rows {
		if lines[r.Line].ID == "" || rows[r.Line].Line != "" || r.Key.Key == "" || seen[r.Key] {
			return chargeCandidate{}
		}
		rows[r.Line] = r
		seen[r.Key] = true
	}
	fee, monthly := monthlyCharge(c)
	charged := map[string]bool{}
	usages := map[string]bool{}
	for _, ch := range result.Charges {
		if monthly && ch == fee {
			continue
		}
		l := lines[ch.Line]
		if ch.Kind != rating.Rated || l.ID == "" || charged[l.ID] || l.Usage != "" && usages[l.Usage] {
			return chargeCandidate{}
		}
		charged[l.ID] = true
		usages[l.Usage] = true
	}
	if len(charged)+len(result.Netted) != len(lines) {
		return chargeCandidate{}
	}
	for _, pair := range result.Netted {
		l, target := lines[pair.Line], lines[pair.Into]
		if l.Usage == "" || charged[l.ID] || !charged[target.ID] {
			return chargeCandidate{}
		}
		match := l
		match.ID, match.Cost, match.Quantity = target.ID, target.Cost, target.Quantity
		if match != target {
			return chargeCandidate{}
		}
		var ok bool
		if target.Quantity, ok = add(target.Quantity, l.Quantity); !ok {
			return chargeCandidate{}
		}
		if target.Cost, ok = add(target.Cost, l.Cost); !ok {
			return chargeCandidate{}
		}
		lines[target.ID] = target
		delete(lines, l.ID)
	}
	original := in.Lines
	in.Lines = make([]rating.Line, 0, len(charged))
	in.Normalized.Rows = make([]normalizedRowOrigin, 0, len(charged))
	for _, l := range original {
		if charged[l.ID] {
			in.Lines = append(in.Lines, lines[l.ID])
			in.Normalized.Rows = append(in.Normalized.Rows, rows[l.ID])
		}
	}
	return c
}
