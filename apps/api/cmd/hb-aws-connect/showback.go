package main

import (
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type catalog struct {
	Services []ownedService `json:"services"`
	Rules    []assignment   `json:"rules"`
}
type ownedService struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Owner  string `json:"owner"`
	Center string `json:"center"`
	Start  string `json:"start"`
	End    string `json:"end"`
}
type assignment struct {
	ID        string `json:"id"`
	Target    string `json:"target"`
	Mode      string `json:"mode"`
	Reason    string `json:"reason"`
	Row       string `json:"row"`
	Start     string `json:"start"`
	Scope     string `json:"scope"`
	Product   string `json:"product"`
	Currency  string `json:"currency"`
	Withdrawn bool   `json:"withdrawn"`
}

func showKey(v ...any) string { b, _ := json.Marshal(v); return hashBytes(b) }
func (w *workspace) inventory(source string, now time.Time) ([]object, error) {
	rows := []object{}
	if source == "" {
		months, e := focusread.ReadConsoleMonths(filepath.Join(filepath.Dir(w.dir), "console"), "workspace", w.primary, now)
		if e != nil {
			return nil, e
		}
		scope := showKey(w.binding, "primary")
		for _, c := range months {
			for _, r := range c.Services {
				if r.Total {
					continue
				}
				rows = append(rows, object{"id": showKey(scope, c.Period, c.Revision, r), "scope": scope, "label": masked(w.primary), "provider": "AWS", "product": r.Service, "month": c.Period, "currency": r.Currency, "amount": r.Amount})
			}
		}
	} else {
		rev := map[string]string{}
		for _, s := range w.db.Sources {
			if s.ID != source {
				continue
			}
			if s.State != "received" {
				return nil, unsafeScope
			}
			for i, r := range s.History {
				rev[r.Period] = showKey(r.Hash, i)
			}
		}
		lines, e := w.results(source)
		if e != nil {
			return nil, e
		}
		for _, v := range lines {
			period := v["period"].(string)
			label := v["account"].(string)
			if v["scope"] != "aws" {
				label += " / " + v["sub"].(string)
			}
			rows = append(rows, object{"id": showKey(w.binding, rev[period], v), "scope": v["key"], "label": label, "provider": strings.ToUpper(v["scope"].(string)), "product": v["service"], "month": period, "currency": v["currency"], "amount": v["amount"]})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i]["id"].(string) < rows[j]["id"].(string) })
	return rows, nil
}
func (w *workspace) show(a action, now time.Time) (object, string) {
	rows, e := w.inventory(a.Source, now)
	if e != nil {
		return nil, "unavailable"
	}
	snapshot := showKey(a.Source, rows)
	if a.Op != "show" {
		if a.Snapshot != snapshot || a.Revision != w.db.Book.Revision {
			return nil, "conflict"
		}
		d := w.clone()
		c := &d.Catalog
		switch a.Op {
		case "service":
			if !goodMonth(a.Start) || a.End != "" && (!goodMonth(a.End) || a.End < a.Start) {
				return nil, "invalid"
			}
			for _, x := range []string{a.Name, a.Owner, a.Center} {
				if x == "" || !label(x, 80) {
					return nil, "invalid"
				}
			}
			id := a.ID
			if id == "" {
				id = nonce()
			}
			found := a.ID == ""
			for _, s := range c.Services {
				if s.ID == id {
					found = true
					if s.Start >= a.Start {
						return nil, "invalid"
					}
				} else if strings.EqualFold(s.Name, a.Name) {
					return nil, "duplicate"
				}
			}
			if !found {
				return nil, "invalid"
			}
			c.Services = append(c.Services, ownedService{id, a.Name, a.Owner, a.Center, a.Start, a.End})
		case "assign":
			if a.Mode != "once" && a.Mode != "product" && a.Mode != "scope" || !label(a.Reason, 200) || a.Reason == "" {
				return nil, "invalid"
			}
			var r object
			for _, x := range rows {
				if x["id"] == a.ID {
					r = x
					break
				}
			}
			if r == nil {
				return nil, "invalid"
			}
			m := r["month"].(string)
			valid := false
			for _, s := range c.Services {
				if s.ID == a.Target && s.Start <= m {
					valid = s.End == "" || s.End >= m
				}
			}
			if !valid {
				return nil, "invalid"
			}
			c.Rules = append(c.Rules, assignment{nonce(), a.Target, a.Mode, a.Reason, a.ID, m, r["scope"].(string), r["product"].(string), r["currency"].(string), false})
		case "withdraw":
			ok := false
			for i, x := range c.Rules {
				if x.ID == a.ID && !x.Withdrawn {
					for _, r := range rows {
						if r["scope"] == x.Scope {
							c.Rules[i].Withdrawn = true
							ok = true
							break
						}
					}
				}
			}
			if !ok {
				return nil, "invalid"
			}
		default:
			return nil, "invalid"
		}
		d.Book.Revision++
		if w.commit(d) != nil {
			return nil, "unavailable"
		}
	}
	ans := w.state(now)
	ans["showback"] = object{"services": w.db.Catalog.Services, "rules": w.db.Catalog.Rules, "snapshot": snapshot, "rows": rows, "revision": w.db.Book.Revision}
	return ans, ""
}
