package main

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/allocation"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type statement struct {
	Status, Ref, Difference, Invoice, Total, Error, Residual, Rounding, Leftover string
	Lines                                                                        []allocation.Share
}

var money, _ = decimal.NewProfile(decimal.ProfileSpec{ID: "aws-internal", Revision: "1", InputIntegerDigits: 26, InputScale: 18, ResultIntegerDigits: 28, ResultScale: 18, IntermediateDigits: 90})
var positive = regexp.MustCompile(`^[1-9][0-9]{0,8}$`)
var reference = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,59}$`)

func calculate(rows []focusread.ServiceCost, f url.Values, l ledgerText) statement {
	s := statement{Status: l.Pending}
	for _, row := range rows {
		if !row.Total {
			continue
		}
		if row.Currency != "USD" || s.Total != "" {
			return statement{Error: l.Unsupported}
		}
		s.Total = row.Amount
	}
	total, err := decimal.Parse(money, s.Total)
	if err != nil {
		return statement{Error: l.Unsupported}
	}
	ref, amount := strings.TrimSpace(f.Get("invoice")), strings.TrimSpace(f.Get("amount"))
	if ref != "" || amount != "" {
		supplied, e := decimal.Parse(money, amount)
		if !reference.MatchString(ref) || e != nil {
			s.Status = l.Invalid
		} else {
			diff, e := decimal.Sub(money, total, supplied)
			if e != nil {
				return statement{Error: l.Invalid}
			}
			s.Ref = ref
			s.Invoice = supplied.String()
			s.Difference = diff.String()
			s.Status = l.Different
			if diff.Sign() == 0 {
				s.Status = l.Match
			}
		}
	}
	text := strings.TrimSpace(f.Get("contracts"))
	if text == "" {
		s.Error = l.Unassigned
		return s
	}
	targets := []allocation.Target{}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || !reference.MatchString(fields[0]) || !reference.MatchString(fields[1]) || !positive.MatchString(fields[2]) || len(targets) >= 100 {
			s.Error = l.Bad
			return s
		}
		id := fields[0] + ":" + fields[1]
		if seen[id] {
			s.Error = l.Bad
			return s
		}
		seen[id] = true
		w, e := decimal.Parse(money, fields[2])
		if e != nil {
			s.Error = l.Bad
			return s
		}
		targets = append(targets, allocation.Target{ID: id, Weight: w})
	}
	cent, _ := decimal.Parse(money, "0.01")
	a, e := allocation.FloorResidualV1(allocation.ResidualRequest{Request: allocation.Request{Profile: money, Limits: allocation.Limits{MaxTargets: 100, MaxIntermediateDigits: 90}, Encoding: allocation.EncodingASCIIBytewiseV1, Total: total, Quantum: cent, Mode: decimal.HalfEven, Targets: targets}, Residual: targets[0].ID})
	if e != nil {
		s.Error = l.Bad
		return s
	}
	s.Lines = a.Shares
	s.Total = a.Quantized.String()
	s.Residual = a.Residual
	s.Leftover = a.Leftover.String()
	s.Rounding = a.RoundingComponent.String()
	return s
}

func displayAmount(v any) string {
	text := fmt.Sprint(v)
	_, frac, ok := strings.Cut(text, ".")
	if !ok {
		return text + ".00"
	}
	if len(frac) == 1 {
		return text + "0"
	}
	return text
}
