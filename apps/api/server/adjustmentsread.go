package server

import (
	"errors"
	"net/http"
	"net/url"
	"reflect"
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
	row["subject"] = e.subject(v.Subject)
	row["resolution"] = e.resolution
	row["replaced_by"] = e.replacedBy
	row["replaces"] = e.records[0].Fields["replaces"]
	row["replaces_subject"] = e.records[0].Fields["replaces_subject"]
	if next := s.adjustments.entry(ws, e.replacedBy); next != nil {
		row["replaced_by_subject"] = next.subject(next.view.Subject)
	}
	if e.retirement != nil {
		row["request"] = e.retirement.Fields["request"]
		row["requester"] = e.retirement.Actor
		row["request_digest"] = e.retireDigest(*e.retirement)
	}
	if v.Outcome != nil {
		row["approver"] = v.Outcome.Actor.ID
		row["released_at"] = correctionTime(v.Outcome.Released)
	}
	history := []map[string]string{}
	additions := map[string]adjustmentRecord{}
	for _, r := range e.records {
		if detail {
			if r.Op == "add" && r.Fields["entry"] != "" {
				additions[r.Fields["entry"]] = r
			}
			history = append(history, map[string]string{"action": r.Op, "actor": r.Actor, "at": correctionTime(r.At), "reason": r.Rationale, "request": r.Fields["request"]})
		}
		if r.Op == "submit" {
			row["submitter"] = r.Actor
			row["submitted_at"] = correctionTime(r.At)
		}
	}
	partial := !s.closingUsable() || s.chargeProducer == nil || s.contracts == nil || s.financialIssuance == nil
	flags := []string{}
	if !partial {
		stale, err := s.adjustmentStale(ws, e)
		partial = err != nil
		if stale && e.resolution == "" {
			flags = append(flags, "superseded")
		}
		if e.active() && !stale {
			found, missing := false, false
			for draftID, draft := range s.financialIssuance.drafts {
				if draft.Workspace != ws {
					continue
				}
				origin, err := draftOriginSource(draft)
				if err != nil {
					partial = true
					continue
				}
				b := origin.Basis
				if b.Contract.ContractID != d.Contract || b.Period != period {
					continue
				}
				observed, err := s.financialIssuance.retainedDraft(ws, draftID)
				if err != nil {
					partial = true
					continue
				}
				status := s.financialIssuance.observeDraft(observed)
				if !status.HasReview || status.Review.State != billRunIssuedReview {
					continue
				}
				if reflect.DeepEqual(b.Adjustment, e.proof()) {
					found = true
				} else {
					missing = true
				}
			}
			if missing && !found {
				flags = append(flags, "not_on_document")
			}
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
			entry := map[string]any{"id": a.ID, "kind": a.Kind, "line": a.Line, "amount": a.Amount, "target": a.Target, "reason": a.Reason, "finding": a.Finding, "evidence": a.Evidence, "from": a.From, "to": a.To, "active": item.Active, "author": item.Author.ID, "written_at": correctionTime(item.Written), "removed_by": item.RemovedBy.ID, "removed_at": correctionTime(item.Removed)}
			if add, ok := additions[a.ID]; ok {
				entry["description"] = add.Rationale
				for _, key := range []string{"alias", "input_basis", "input_rate"} {
					if value, ok := add.Fields[key]; ok {
						entry[key] = value
					}
				}
			}
			entries = append(entries, entry)
		}
		diffs := []map[string]string{}
		for _, x := range v.Differences {
			diffs = append(diffs, map[string]string{"entry": x.Entry, "kind": x.Kind, "line": x.Line, "charge": x.Charge, "current": x.Current, "target": x.Target, "amount": x.Amount})
		}
		row["rate_mode"] = d.Base.Mode
		row["rate_scale"] = d.Base.Scale
		row["entries"] = entries
		row["lines"] = lines
		row["differences"] = diffs
		row["history"] = history
		row["outcome"] = nil
		if v.Outcome != nil {
			row["outcome"] = e.proof()
		}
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
	blocked := false
	totals := map[string]map[string]billRunAmount{}
	for _, e := range list {
		if !e.active() {
			continue
		}
		v := e.view
		_, err := s.adjustmentBinding(ws, v.Draft.Contract, period)
		if adjustmentBlocked(err) {
			blocked = true
			break
		}
		if err != nil {
			partial = true
			break
		}
		currency := v.Draft.Base.Currency
		if totals[currency] == nil {
			totals[currency] = map[string]billRunAmount{"source": billRunZero(), "adjustment": billRunZero(), "total": billRunZero()}
		}
		for k, value := range map[string]string{"source": v.Source, "adjustment": v.Adjustment, "total": v.Total} {
			n, err := parseBillRunAmount(value)
			if err != nil {
				return nil, commands.DependencyUnavailable
			}
			totals[currency][k] = totals[currency][k].plus(n, 1)
		}
	}
	if !partial {
		values := []map[string]string{}
		for currency, t := range totals {
			values = append(values, map[string]string{"currency": currency, "total": t["total"].String(), "source": t["source"].String(), "adjustment": t["adjustment"].String()})
		}
		sort.Slice(values, func(i, j int) bool { return values[i]["currency"] < values[j]["currency"] })
		if !blocked {
			result["totals"] = values
		}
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
