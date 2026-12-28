package server

import (
	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
	"strconv"
	"strings"
	"time"
)

type cycleAmounts struct{ Cost, Checkout, Insights, Missing, Estimate, Usage int }
type cycleLine struct {
	cycleAmounts
	ID, Name, Account, Version, Unit, Grant, Route, Guide, Target, Digest, Status string
	Rows, Days, Bytes                                                             int
	Received                                                                      int64
}
type cycleSummary struct {
	cycleAmounts
	Period                        string
	Count, Billed, Rows, Unmapped int
	Lines                         []cycleLine
}
type cycleMonth struct {
	cycleSummary
	Digest, Number, IssueDigest, IssuedAt, Due string
}
type cycleView struct {
	Revision, Pending int
	Paused            bool
	Months            []cycleMonth
}

func eligibleCycle(id string) bool { return id != "coreweave" && id != "databricks" }
func (s cycleSummary) ready() bool {
	return s.Count == 21 && len(s.Lines) == 21 && s.Billed == 19 && s.Cost > 0 && s.Unmapped == 0 && s.Missing == 0 && s.Cost == s.Checkout+s.Insights
}
func splitCycle(amount int) int {
	if amount < 0 {
		return -splitCycle(-amount)
	}
	return (amount*60 + 50) / 100
}
func allocateReceipt(p demoload.FocusProfile, period string, r cycleReceipt, target string) (cycleLine, error) {
	var line cycleLine
	start, err := time.Parse("2006-01", period)
	end := start.AddDate(0, 1, 0)
	columns := p.Columns()
	if err != nil || r.Provider != p.ID || r.Account != p.Account() || r.Period != period || r.Version != p.Version || r.Schema != cycleDigest(columns) || r.Data.Days != end.AddDate(0, 0, -1).Day() || r.Data.Bytes <= 0 {
		return line, errSimulation
	}
	dates := map[int]int{}
	seenRows := map[string]bool{}
	credits := 0
	line.Rows = len(r.Data.Rows)
	line.Days = r.Data.Days
	line.Bytes = r.Data.Bytes
	line.Digest = cycleDigest(r)
	if eligibleCycle(p.ID) {
		line.Target = target
	}
	for _, row := range r.Data.Rows {
		if len(row) != len(columns) {
			return line, errSimulation
		}
		v := map[string]string{}
		for j, col := range columns {
			v[col.Name] = row[j]
		}
		from, e := time.Parse(time.RFC3339, v["ChargePeriodStart"])
		to, e2 := time.Parse(time.RFC3339, v["ChargePeriodEnd"])
		if v["BillingAccountId"] != p.Account() || e != nil || e2 != nil || from.Before(start) || !from.Before(to) || to.After(end) {
			return line, errSimulation
		}
		day := from.UTC().Day()
		key := cycleDigest(row)
		if seenRows[key] {
			return line, errSimulation
		}
		seenRows[key] = true
		if v["ChargeCategory"] == "Credit" {
			if p.ID != "aws" || day != 7 || v["BilledCost"] != "-4.50" {
				return line, errSimulation
			}
			credits++
		} else {
			dates[day]++
			if dates[day] > 2 || strings.HasPrefix(v["BilledCost"], "-") {
				return line, errSimulation
			}
		}
		if p.ID == "coreweave" {
			qty, e := strconv.Atoi(v["ConsumedQuantity"])
			if e != nil || qty < 0 || qty > 100000000 || v["BilledCost"] != "" {
				return line, errSimulation
			}
			line.Usage += qty
			continue
		}
		cost := v["BilledCost"]
		n, e := strconv.Atoi(strings.Replace(cost, ".", "", 1))
		if e != nil || n < -10000000 || n > 10000000 || demoload.Cents(n) != cost || v["BillingCurrency"] != "USD" {
			return line, errSimulation
		}
		if p.ID == "databricks" {
			line.Estimate += n
			continue
		}
		line.Cost += n
		mode := target
		if mode == "auto" {
			mode = "shared"
			for _, key := range []string{"SubAccountName", "SubAccountId", "x_ProjectName", "x_ProjectId", "x_ResourceGroupName", "Tags"} {
				val := v[key]
				if val == "checkout-production" || strings.Contains(val, `"checkout"`) {
					mode = "checkout"
					break
				}
				if val == "insights-staging" || strings.Contains(val, `"insights"`) {
					mode = "insights"
					break
				}
			}
		}
		switch mode {
		case "checkout":
			line.Checkout += n
		case "insights":
			line.Insights += n
		case "unmapped":
			line.Missing += n
		case "shared":
			a := splitCycle(n)
			line.Checkout += a
			line.Insights += n - a
		default:
			return line, errSimulation
		}
	}
	if (p.ID == "aws" && credits != 1) || line.Rows != 2*r.Data.Days+credits || len(dates) != r.Data.Days || line.Cost != line.Checkout+line.Insights+line.Missing {
		return line, errSimulation
	}
	return line, nil
}
func (b cycleBook) summary(period string) (cycleSummary, error) {
	result := cycleSummary{Period: period}
	seen := map[string]bool{}
	for _, p := range demoload.FocusProfiles() {
		if seen[p.ID] {
			return result, errSimulation
		}
		seen[p.ID] = true
		s, ok := b.Sources[p.ID]
		var line cycleLine
		if !ok {
			line.Status = "ready"
		} else if s.Received == 0 {
			line.Status = "queued"
			if b.Paused {
				line.Status = "paused"
			}
		} else {
			target := b.Mapping[period+"/"+p.ID]
			if target == "" {
				target = "auto"
			}
			var err error
			line, err = allocateReceipt(p, period, s.Receipts[period], target)
			if err != nil {
				return result, err
			}
			line.Status = "complete"
			line.Received = s.Received
			result.Count++
			if eligibleCycle(p.ID) {
				result.Billed++
			}
			if target == "unmapped" {
				result.Unmapped++
			}
			result.Rows += line.Rows
			result.Cost += line.Cost
			result.Checkout += line.Checkout
			result.Insights += line.Insights
			result.Missing += line.Missing
			result.Estimate += line.Estimate
			result.Usage += line.Usage
		}
		line.ID = p.ID
		line.Account = p.Account()
		line.Name = p.Name
		line.Version = p.Version
		line.Grant = p.Grant
		line.Route = p.Route
		line.Guide = p.Guide
		line.Unit = p.Unit
		result.Lines = append(result.Lines, line)
	}
	return result, nil
}
func (b cycleBook) view() (cycleView, error) {
	v := cycleView{Revision: b.Revision, Pending: b.pending(), Paused: b.Paused}
	for _, period := range cyclePeriods {
		var m cycleMonth
		if x, ok := b.Closed[period]; ok {
			m.cycleSummary = x.Result
			m.Digest = x.Digest
			if i := x.Invoice; i != nil {
				m.Number = i.Number
				m.IssueDigest = i.Digest
				m.IssuedAt = i.Due.IssueDate
				m.Due = i.Due.EffectiveDue
			}
		} else {
			var err error
			m.cycleSummary, err = b.summary(period)
			if err != nil {
				return v, err
			}
		}
		v.Months = append(v.Months, m)
	}
	return v, nil
}
