package focusconn

import (
	"slices"
	"sort"
	"time"
)

func latest(times ...time.Time) time.Time {
	var out time.Time
	for _, t := range times {
		if t.After(out) {
			out = t
		}
	}
	return out
}

func (rec *record) schedule(now time.Time) (time.Time, bool) {
	anchor := latest(rec.conn.RegisteredAt, rec.resumedAt, rec.lastDelivery)
	quick := latest(rec.conn.RegisteredAt, rec.resumedAt)
	var due time.Time
	switch {
	case rec.requested:
		due = now
	case rec.lastChecked.IsZero() || rec.lastChecked.Before(quick):
		due = quick.Add(QuickEvery)
	case rec.lastChecked.Sub(quick) < QuickFor:
		due = rec.lastChecked.Add(QuickEvery)
	default:
		due = rec.lastChecked.Add(SlowEvery)
	}
	if !rec.requested && (due.Sub(anchor) >= GiveUp || now.Sub(anchor) >= GiveUp) {
		return time.Time{}, true
	}
	return due, false
}

func Periods(windowStart string, now time.Time) []string {
	current := now.UTC().Format("2006-01")
	previous := now.UTC().AddDate(0, 0, -now.UTC().Day()+1).AddDate(0, -1, 0).Format("2006-01")
	var out []string
	if previous >= windowStart {
		out = append(out, previous)
	}
	if current >= windowStart {
		out = append(out, current)
	}
	return out
}

func (st *Store) Due(now time.Time) []Due {
	var out []Due
	for _, ws := range st.Workspaces() {
		sp := st.spaces[ws]
		for _, id := range sp.order {
			rec := sp.records[id]
			due, stopped := rec.schedule(now)
			if stopped || due.After(now) || rec.conn.State != StateActive {
				continue
			}
			trigger := TriggerPoll
			if rec.requested {
				trigger = TriggerCheckNow
			}
			c := rec.conn
			c.Domains = slices.Clone(c.Domains)
			periods := Periods(c.WindowStart, now)
			if trigger == TriggerCheckNow && len(periods) > 0 {
				var missing []string
				for at := c.RegisteredAt.UTC().AddDate(0, 0, 1-c.RegisteredAt.UTC().Day()); at.Format("2006-01") < periods[0]; at = at.AddDate(0, 1, 0) {
					period := at.Format("2006-01")
					last := rec.last[period]
					if last.Outcome != Registered && last.Outcome != Duplicate {
						missing = append(missing, period)
					}
				}
				periods = append(missing, periods...)
			}
			out = append(out, Due{Workspace: ws, Connection: c, Periods: periods, Trigger: trigger, At: now})
		}
	}
	return out
}

func (rec *record) status(stopped bool) string {
	if stopped {
		return StatusAttention
	}
	if n := len(rec.checks); n > 0 {
		last := rec.checks[n-1]
		if last.State == Denied || last.State == Failed || last.Outcome == Refused || last.Outcome == Held {
			return StatusAttention
		}
	}
	for _, held := range rec.revisions {
		if len(held) > 0 {
			return StatusReceiving
		}
	}
	return StatusWaiting
}

func (rec *record) view(now time.Time) View {
	next, stopped := rec.schedule(now)
	c := rec.conn
	c.Domains = slices.Clone(c.Domains)
	checks := make([]Check, 0, len(rec.checks))
	for _, check := range rec.checks {
		check.Files = slices.Clone(check.Files)
		checks = append(checks, check)
	}
	var revisions []Revision
	documents := make([]string, 0, len(rec.revisions))
	for doc := range rec.revisions {
		documents = append(documents, doc)
	}
	sort.Strings(documents)
	for _, doc := range documents {
		revisions = append(revisions, rec.revisions[doc]...)
	}
	observation := rec.observation
	observation.Files = slices.Clone(observation.Files)
	return View{Observation: observation, Connection: c, Seq: rec.seq, Status: rec.status(stopped), Stopped: stopped, NextCheck: next, LastChecked: rec.lastChecked, ResumedAt: rec.resumedAt,
		LastDelivery: rec.lastDelivery, Checks: checks, Revisions: revisions, Held: rec.held()}
}

func (rec *record) held() []HeldRevision {
	periods := make([]string, 0, len(rec.last))
	for period := range rec.last {
		periods = append(periods, period)
	}
	sort.Strings(periods)
	var out []HeldRevision
	for _, period := range periods {
		c := rec.last[period]
		if c.State != Complete || c.Outcome != Held && c.Outcome != Refused {
			continue
		}
		active := 0
		if registered := rec.revisions[c.Document]; len(registered) > 0 {
			active = registered[len(registered)-1].Revision
		}
		if c.Revision > active {
			out = append(out, HeldRevision{Document: c.Document, Period: period, Active: active, Revision: c.Revision, ExecutionID: c.ExecutionID, Outcome: c.Outcome,
				Reason: c.Reason, At: c.At})
		}
	}
	return out
}

func (st *Store) Get(workspace, id string, now time.Time) (View, bool) {
	rec, ok := st.find(workspace, id)
	if !ok {
		return View{}, false
	}
	return rec.view(now), true
}

func (st *Store) List(workspace string, now time.Time) []View {
	sp := st.spaces[workspace]
	if sp == nil {
		return []View{}
	}
	out := make([]View, 0, len(sp.order))
	for _, id := range sp.order {
		out = append(out, sp.records[id].view(now))
	}
	return out
}
