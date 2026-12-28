package server

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"sort"
)

type explainLineCharge struct {
	Rule     string `json:"rule"`
	Kind     string `json:"kind"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type explainCharge struct {
	explainCandidateRef
	Rule     string `json:"rule"`
	Kind     string `json:"kind"`
	Line     string `json:"line"`
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type explainLine struct {
	ProductName string `json:"product_name,omitempty"`
	Candidate   string `json:"candidate"`
	Provider    string `json:"provider"`
	candidateLine
	Excluded string               `json:"excluded_reason,omitzero"`
	NotSold  string               `json:"not_sold_outcome,omitzero"`
	Charges  []explainLineCharge  `json:"charges"`
	Sources  []candidateOriginRow `json:"sources"`
}

type explainExcludedLine struct {
	explainCandidateRef
	Line string `json:"line"`
}

type explainExcluded struct {
	Reason string                `json:"reason"`
	Count  int                   `json:"count"`
	Lines  []explainExcludedLine `json:"lines"`
}

type explainTotals struct {
	Count      int            `json:"count"`
	Listed     int            `json:"listed"`
	Excluded   int            `json:"excluded"`
	NotSold    int            `json:"not_sold"`
	Cost       []billRunMoney `json:"cost"`
	LineCharge []billRunMoney `json:"line_charge"`
	Unattached []billRunMoney `json:"unattached_charge"`
	Complete   bool           `json:"complete"`
}

type explainLines struct {
	Items  []explainLine `json:"items"`
	Next   string        `json:"next,omitzero"`
	Totals explainTotals `json:"totals"`
}

type explainJoined struct {
	lines      []explainLine
	excluded   []explainExcluded
	unattached []explainCharge
	totals     explainTotals
}

type explainSums map[string]billRunAmount

func (m explainSums) add(currency, amount string) error {
	value, err := parseBillRunAmount(amount)
	if err != nil {
		return err
	}
	prior, ok := m[currency]
	if !ok {
		prior = billRunZero()
	}
	m[currency] = prior.plus(value, 1)
	return nil
}

func (m explainSums) money() []billRunMoney {
	out := []billRunMoney{}
	for currency, amount := range m {
		out = append(out, billRunMoney{Currency: currency, Amount: amount.String()})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Currency < out[b].Currency })
	return out
}

func explainJoin(listed []closingCandidateRef, bounds *explainBounds) (explainJoined, error) {
	out := explainJoined{lines: []explainLine{}, excluded: []explainExcluded{}, unattached: []explainCharge{}, totals: explainTotals{Complete: !bounds.Truncated}}
	cost, charged, loose := explainSums{}, explainSums{}, explainSums{}
	groups := map[string]*explainExcluded{}
	for _, ref := range listed {
		in, result := ref.view.Envelope.Input, ref.view.Envelope.Result
		account := explainAccountOf(ref)
		out.totals.Count += len(in.Lines)
		scanned := in.Lines[:min(len(in.Lines), explainLineMax)]
		if len(scanned) < len(in.Lines) {
			out.totals.Complete = false
			bounds.LinesTruncated = append(bounds.LinesTruncated, explainLineCut{Candidate: ref.id, Listed: len(scanned), Total: len(in.Lines)})
		}
		index := map[string]int{}
		for _, line := range scanned {
			index[line.ID] = len(out.lines)
			out.lines = append(out.lines, explainLine{Candidate: ref.id, Provider: account.Provider,
				candidateLine: candidateLine{line.ID, string(line.Class), line.SKU, line.Service, line.Group, line.Cost, line.Quantity, line.Currency, account.Account},
				Charges:       []explainLineCharge{}, Sources: []candidateOriginRow{}})
			if err := cost.add(line.Currency, line.Cost); err != nil {
				return explainJoined{}, err
			}
		}
		listedAll := len(scanned) == len(in.Lines)
		for _, charge := range result.Charges {
			at, ok := index[charge.Line]
			if charge.Line != "" && !ok && !listedAll {
				continue
			}
			if !ok {
				out.unattached = append(out.unattached, explainCharge{explainCandidateRef: account, Rule: charge.Rule, Kind: charge.Kind, Line: charge.Line, Amount: charge.Amount, Currency: result.Currency})
				if err := loose.add(result.Currency, charge.Amount); err != nil {
					return explainJoined{}, err
				}
				continue
			}
			out.lines[at].Charges = append(out.lines[at].Charges, explainLineCharge{Rule: charge.Rule, Kind: charge.Kind, Amount: charge.Amount, Currency: result.Currency})
			if err := charged.add(result.Currency, charge.Amount); err != nil {
				return explainJoined{}, err
			}
		}
		for _, excluded := range result.Excluded {
			at, ok := index[excluded.Line]
			if !ok {
				continue
			}
			out.lines[at].Excluded = excluded.Reason
			out.totals.Excluded++
			group := groups[excluded.Reason]
			if group == nil {
				group = &explainExcluded{Reason: excluded.Reason, Lines: []explainExcludedLine{}}
				groups[excluded.Reason] = group
			}
			group.Count++
			group.Lines = append(group.Lines, explainExcludedLine{explainCandidateRef: account, Line: excluded.Line})
		}
		for _, unsold := range result.NotSold {
			if at, ok := index[unsold.Line]; ok {
				out.lines[at].NotSold = unsold.Outcome
				out.totals.NotSold++
			}
		}
		for _, row := range in.Normalized.Rows {
			if at, ok := index[row.Line]; ok {
				out.lines[at].Sources = append(out.lines[at].Sources, candidateOriginRow{string(row.Key.Kind), row.Key.Document, row.Key.Key, row.Chunk, row.Position, row.Digest, row.Line})
			}
		}
	}
	for _, group := range groups {
		out.excluded = append(out.excluded, *group)
	}
	sort.Slice(out.excluded, func(a, b int) bool { return out.excluded[a].Reason < out.excluded[b].Reason })
	out.totals.Listed = len(out.lines)
	out.totals.Cost, out.totals.LineCharge, out.totals.Unattached = cost.money(), charged.money(), loose.money()
	return out, nil
}

func explainFingerprint(workspace, target, period string, listed []closingCandidateRef) []byte {
	h := sha256.New()
	for _, part := range []string{"hb_explain_cursor_v1", workspace, target, period} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	for _, ref := range listed {
		h.Write([]byte(ref.id))
		h.Write([]byte{0})
		h.Write([]byte(ref.digest))
		h.Write([]byte{0})
	}
	return h.Sum(nil)[:8]
}

func explainCursor(print []byte, offset int) string {
	raw := make([]byte, 12)
	copy(raw, print)
	binary.BigEndian.PutUint32(raw[8:], uint32(offset))
	return base64.RawURLEncoding.EncodeToString(raw)
}

func explainOffset(print []byte, cursor string, total int) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(raw) != 12 || string(raw[:8]) != string(print) {
		return 0, errExplainInvalid
	}
	offset := int(binary.BigEndian.Uint32(raw[8:]))
	if offset <= 0 || offset >= total || offset%explainLinePage != 0 {
		return 0, errExplainInvalid
	}
	return offset, nil
}

func explainPage(joined explainJoined, print []byte, after string) (explainLines, error) {
	start, err := explainOffset(print, after, len(joined.lines))
	if err != nil {
		return explainLines{}, err
	}
	end := min(start+explainLinePage, len(joined.lines))
	out := explainLines{Items: joined.lines[start:end], Totals: joined.totals}
	if end < len(joined.lines) {
		out.Next = explainCursor(print, end)
	}
	return out, nil
}
