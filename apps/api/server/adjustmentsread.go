package server

import (
	"errors"
	"net/http"
	"net/url"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/adjustments"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

func (s *Server) adjustmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/adjustments", s.adjustmentRead(false))
	mux.HandleFunc("GET /api/v1/adjustments/{id}", s.adjustmentRead(true))
}

func (s *Server) adjustmentRow(ws string, e *adjustmentHistory, detail bool) (map[string]any, bool) {
	v := e.view
	d := v.Draft
	period := d.From[:7]
	row := map[string]any{"id": d.ID, "contract": d.Contract, "customer": d.Customer, "period": period, "state": adjustmentState(v), "candidate": d.Base.Run, "candidate_digest": d.Base.Digest, "currency": d.Base.Currency, "source": v.Source, "adjustment": v.Adjustment, "total": v.Total, "gross": v.Gross, "revision": v.Revision, "opener": v.Opener.ID, "opened_at": correctionTime(v.Opened), "digest": v.Digest, "subject": v.Subject, "withdrawn_at": correctionTime(v.Withdrawn), "withdrawer": v.Withdrawer.ID}
	for _, r := range e.records {
		if r.Op == "submit" {
			row["submitter"] = r.Actor
			row["submitted_at"] = correctionTime(r.At)
		}
	}
	partial := !s.closingUsable() || s.chargeProducer == nil || s.contracts == nil || s.financialIssuance == nil
	flags := []string{}
	if !partial {
		_, refs, _, err := s.billRunTargetCandidates(ws, d.Contract, period)
		partial = err != nil
		current := false
		for _, ref := range refs {
			if ref.id == d.Base.Run && ref.digest == d.Base.Digest {
				current = true
			}
		}
		if !current {
			flags = append(flags, "superseded")
		}
		if c := s.closing.close(ws, closingCyclePrefix+period); c != nil && c.State == closingClosePending && v.State == adjustments.StateOpen {
			flags = append(flags, "open_at_close")
		}
	}
	if partial {
		flags = []string{}
	}
	row["flags"] = flags
	if detail {
		lines := []map[string]any{}
		for i, l := range v.Lines {
			lines = append(lines, map[string]any{"id": l.Line.ID, "charge": l.Line.Charge, "quantity": e.records[0].Draft.Lines[i].Quantity, "amount": l.Line.Amount, "adjusted": l.Adjusted})
		}
		entries := []map[string]any{}
		for _, item := range v.Entries {
			a := item.Entry
			entries = append(entries, map[string]any{"id": a.ID, "kind": a.Kind, "line": a.Line, "amount": a.Amount, "target": a.Target, "reason": a.Reason, "finding": a.Finding, "evidence": a.Evidence, "from": a.From, "to": a.To, "active": item.Active, "author": item.Author.ID, "written_at": correctionTime(item.Written), "removed_by": item.RemovedBy.ID, "removed_at": correctionTime(item.Removed)})
		}
		diffs := []map[string]string{}
		for _, x := range v.Differences {
			diffs = append(diffs, map[string]string{"entry": x.Entry, "kind": x.Kind, "line": x.Line, "charge": x.Charge, "current": x.Current, "target": x.Target, "amount": x.Amount})
		}
		row["entries"] = entries
		row["lines"] = lines
		row["differences"] = diffs
		row["outcome"] = nil
		row["check"] = nil
		if adjustmentState(v) == "submitted" {
			c := v.Check.Check
			row["check"] = map[string]any{"revision": c.Revision, "digest": c.Digest, "tax": c.Tax, "allocation": c.Allocation, "tax_amount": c.TaxAmount, "final": c.Final}
		}
	}
	return row, partial
}

func (s *Server) adjustmentList(ws string, q url.Values) (map[string]any, commands.Code) {
	period, contract, after := q.Get("period"), q.Get("contract"), q.Get("after")
	for key, values := range q {
		if len(values) != 1 || !validRequestID(values[0]) || key != "period" && key != "contract" && key != "after" {
			return nil, commands.InvalidRequest
		}
	}
	if _, ok := correctionPeriod(period); !ok {
		return nil, commands.InvalidRequest
	}
	rows := []map[string]any{}
	result := map[string]any{"adjustments": rows, "partial": false, "next": "", "no_bill_run": false}
	partial := !s.closingUsable() || s.chargeProducer == nil || s.contracts == nil || s.financialIssuance == nil
	if s.closingUsable() {
		_, err := s.closing.registry.CycleOf(ws, closingCyclePrefix+period)
		if errors.Is(err, closing.ErrNotFound) {
			result["no_bill_run"] = true
			return result, ""
		}
		partial = partial || err != nil
	}
	list := []*adjustmentHistory{}
	for k, e := range s.adjustments.entries {
		d := e.view.Draft
		if k.workspace == ws && d.From[:7] == period && (contract == "" || contract == d.Contract) {
			list = append(list, e)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].view, list[j].view
		return a.Opened.Before(b.Opened) || a.Opened.Equal(b.Opened) && a.Draft.ID < b.Draft.ID
	})
	for _, e := range list {
		if after != "" {
			if e.view.Draft.ID == after {
				after = ""
			}
			continue
		}
		if len(rows) == 100 {
			result["next"] = rows[99]["id"]
			break
		}
		row, p := s.adjustmentRow(ws, e, false)
		partial = partial || p
		rows = append(rows, row)
	}
	if after != "" {
		return nil, commands.InvalidRequest
	}
	if !partial {
		result["totals"] = []any{}
	} else {
		for _, row := range rows {
			row["flags"] = []string{}
		}
	}
	result["adjustments"] = rows
	result["partial"] = partial
	return result, ""
}
func (s *Server) adjustmentRead(detail bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.Lock()
		defer s.domain.Unlock()
		found, ok := s.lookup(r)
		if !ok {
			failCode(w, commands.Unauthenticated, request)
			return
		}
		if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
			fail(w, http.StatusForbidden, CodeCSRF, request)
			return
		}
		answer, code := s.access(found)
		if code != "" {
			failCode(w, code, request)
			return
		}
		if code := s.closingReadAllowed(answer); code != "" {
			failCode(w, code, request)
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || detail && len(q) > 0 {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.adjustments.usable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		ws := answer.Workspace()
		if detail {
			e := s.adjustments.entry(ws, r.PathValue("id"))
			if e == nil {
				failCode(w, commands.UnsupportedCommand, request)
				return
			}
			row, partial := s.adjustmentRow(ws, e, true)
			writeJSON(w, http.StatusOK, request, map[string]any{"adjustment": row, "partial": partial})
			return
		}
		body, code := s.adjustmentList(ws, q)
		if code != "" {
			failCode(w, code, request)
			return
		}
		writeJSON(w, http.StatusOK, request, body)
	}
}
