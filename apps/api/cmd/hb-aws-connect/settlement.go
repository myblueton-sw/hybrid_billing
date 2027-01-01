package main

import (
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
	"time"
)

type internalLine struct {
	Row     string        `json:"row"`
	Product string        `json:"product"`
	Amount  string        `json:"amount"`
	Rule    string        `json:"rule,omitempty"`
	Service *ownedService `json:"service,omitempty"`
}

type internalMonth struct {
	Source      string         `json:"source"`
	Period      string         `json:"period"`
	Currency    string         `json:"currency"`
	Lines       []internalLine `json:"lines"`
	Total       string         `json:"total"`
	Fingerprint string         `json:"fingerprint"`
	Missing     int            `json:"missing"`
	Version     int            `json:"version"`
	Saved       string         `json:"saved,omitempty"`
}

var internalPrecision, _ = decimal.NewProfile(decimal.ProfileSpec{ID: "internal", Revision: "1", InputIntegerDigits: 38, InputScale: 38, ResultIntegerDigits: 48, ResultScale: 38, IntermediateDigits: 120})

func (c catalog) allocation(row object) internalLine {
	line := internalLine{Row: row["id"].(string), Product: row["product"].(string), Amount: row["amount"].(string)}
	month := row["month"].(string)
	rank := 0
	target := ""
	conflict := false
	for _, r := range c.Rules {
		if r.Withdrawn || r.Start > month || r.Scope != row["scope"] || r.Currency != row["currency"] {
			continue
		}
		var priority int
		switch {
		case r.Mode == "once" && r.Row == line.Row:
			priority = 3
		case r.Mode == "product" && r.Product == line.Product:
			priority = 2
		case r.Mode == "scope":
			priority = 1
		default:
			continue
		}
		if priority > rank {
			target, rank, conflict, line.Rule = r.Target, priority, false, r.ID
		} else if priority == rank && target != r.Target {
			conflict = true
		}
	}
	if conflict || target == "" {
		return line
	}
	for i := range c.Services {
		s := &c.Services[i]
		if s.ID == target && s.Start <= month && (line.Service == nil || line.Service.Start < s.Start) {
			line.Service = s
		}
	}
	if line.Service != nil && line.Service.End != "" && line.Service.End < month {
		line.Service = nil
	}
	return line
}

func (w *workspace) calculateInternal(rows []object, a action) (internalMonth, bool) {
	m := internalMonth{Source: a.Source, Period: a.Period, Currency: a.Currency}
	total, _ := decimal.Parse(internalPrecision, "0")
	for _, r := range rows {
		if r["month"] != a.Period || r["currency"] != a.Currency {
			continue
		}
		line := w.db.Catalog.allocation(r)
		if line.Service == nil {
			m.Missing++
		}
		v, err := decimal.Parse(internalPrecision, line.Amount)
		if err != nil {
			return m, false
		}
		total, err = decimal.Add(internalPrecision, total, v)
		if err != nil {
			return m, false
		}
		m.Lines = append(m.Lines, line)
	}
	m.Total = total.String()
	m.Fingerprint = showKey(w.binding, m)
	return m, len(m.Lines) > 0
}

func (w *workspace) settle(a action, now time.Time) (object, string) {
	if !goodMonth(a.Period) || len(a.Currency) != 3 {
		return nil, "invalid"
	}
	rows, e := w.inventory(a.Source, now)
	if e != nil {
		return nil, "unavailable"
	}
	current, ok := w.calculateInternal(rows, a)
	if !ok {
		return nil, "invalid"
	}
	key := showKey(w.binding, a.Source, a.Period, a.Currency)
	records := w.db.Settlements[key]
	var last *internalMonth
	if len(records) > 0 {
		last = &records[len(records)-1]
	}
	eligible := current.Missing == 0 && a.Period < now.UTC().Format("2006-01")
	same := last != nil && last.Fingerprint == current.Fingerprint
	if a.Op == "settle" {
		if !eligible {
			return nil, "invalid"
		}
		if a.Snapshot != current.Fingerprint {
			return nil, "conflict"
		}
		if !same {
			if a.Revision != w.db.Book.Revision {
				return nil, "conflict"
			}
			d := w.clone()
			if d.Settlements == nil {
				d.Settlements = map[string][]internalMonth{}
			}
			current.Version = len(records) + 1
			current.Saved = now.UTC().Format(time.RFC3339)
			d.Settlements[key] = append(d.Settlements[key], current)
			d.Book.Revision++
			if w.commit(d) != nil {
				return nil, "unavailable"
			}
			last = &current
			same = true
		}
	}
	answer := w.state(now)
	answer["settlement"] = object{"current": current, "saved": last, "eligible": eligible && !same, "revision": w.db.Book.Revision}
	return answer, ""
}
