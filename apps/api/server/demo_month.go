package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/apps/api/demoload"
)

type samplePeriod struct {
	summary simulationView
	details map[string]simulationDetail
}

func (b cycleBook) month(period string) (samplePeriod, error) {
	var out samplePeriod
	out.details = make(map[string]simulationDetail)
	out.summary.Period = period
	start, _ := time.Parse("2006-01", period)
	out.summary.Days = start.AddDate(0, 1, -1).Day()
	out.summary.Revision = b.Revision
	for _, p := range demoload.FocusProfiles() {
		src := b.Sources[p.ID]
		if src.Received == 0 {
			out.summary.Items = append(out.summary.Items, simulationSummary{FocusProfile: p, Account: p.Account(), Status: "ready", Columns: len(p.Columns())})
			out.details[p.ID] = simulationDetail{Fields: p.Fields(), Rows: [][]string{}}
			continue
		}
		data := src.Receipts[period].Data
		amount, err := simulationAmount(p, data.Rows)
		if err != nil {
			return samplePeriod{}, err
		}
		item := simulationSummary{FocusProfile: p, Account: p.Account(), Status: "complete", Received: data.Days, Rows: len(data.Rows), Bytes: data.Bytes, Columns: len(p.Columns())}
		if p.ID != "coreweave" {
			item.Amount = demoload.Cents(amount)
		}
		out.summary.Items = append(out.summary.Items, item)
		out.summary.Days = data.Days
		out.summary.Used += data.Bytes
		out.details[p.ID] = simulationDetail{Fields: p.Fields(), Rows: data.Rows, Examples: p.Examples(period)}
	}
	return out, nil
}
