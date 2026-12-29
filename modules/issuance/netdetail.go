package issuance

import (
	"math/big"
	"slices"
	"strings"
)

type NetRow struct{ ID, Amount string }

func NetDetail(workspace, approval, currency string, scale int, rows []NetRow) ([]byte, DetailFacts, error) {
	if !validID(workspace) || !validDigest(approval) || !validCurrency(currency) || scale < 0 || scale > maxScale || len(rows) == 0 || len(rows) > maxLines {
		return nil, DetailFacts{}, ErrInvalid
	}
	rows = slices.Clone(rows)
	slices.SortFunc(rows, func(a, b NetRow) int { return strings.Compare(a.ID, b.ID) })
	e := (&encoder{}).text("issuance_net_detail_v1").text(workspace).text(approval).text(currency).number(int64(scale)).number(int64(len(rows)))
	sum := new(big.Int)
	for i, row := range rows {
		n, ok := amount(row.Amount, scale)
		if !ok || !validID(row.ID) || i > 0 && rows[i-1].ID == row.ID {
			return nil, DetailFacts{}, ErrInvalid
		}
		e.text(row.ID).text(row.Amount)
		sum.Add(sum, n)
	}
	digits := sum.String()
	if len(digits) <= scale {
		digits = strings.Repeat("0", scale+1-len(digits)) + digits
	}
	cut := len(digits) - scale
	total := strings.TrimRight(strings.TrimRight(digits[:cut]+"."+digits[cut:], "0"), ".")
	if _, ok := amount(total, scale); !ok {
		return nil, DetailFacts{}, ErrInvalid
	}
	return []byte(e.b.String()), DetailFacts{Digest: e.digest(), Rows: int64(len(rows)), Total: total, Currency: currency, Scale: scale}, nil
}
