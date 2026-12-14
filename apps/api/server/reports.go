package server

import (
	"encoding/base64"
	"errors"
	"net/http"
	"regexp"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	reportPath           = "/reports/margin"
	reportPage           = 100
	reportMonths         = 12
	reportKeyBytes       = 128
	reportCursorChars    = 347
	reportProviderNone   = "~none"
	reportByMonth        = "month"
	reportByCustomer     = "customer"
	reportByProvider     = "provider"
	reportFinal          = "final"
	reportProvisional    = "provisional"
	reportNoBillRun      = "no_bill_run"
	reportUnavailable    = "unavailable"
	reportNotRetained    = "candidates_not_retained"
	reportCloseMismatch  = "close_record_inconsistent"
	reportParamFrom      = "from"
	reportParamTo        = "to"
	reportParamBy        = "by"
	reportParamCustomer  = "customer"
	reportParamProvider  = "provider"
	reportParamAfter     = "after"
	reportCursorFinal    = 0
	reportCursorInterim  = 1
	reportCursorHeadSize = 2
)

var (
	errReportInvalid  = errors.New("the report query is invalid")
	reportCursorForm  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,347}$`)
	reportDimensions  = map[string]byte{reportByMonth: 'm', reportByCustomer: 'c', reportByProvider: 'p'}
	reportParamsKnown = map[string]bool{reportParamFrom: true, reportParamTo: true, reportParamBy: true, reportParamCustomer: true, reportParamProvider: true, reportParamAfter: true}
)

type reportCursor struct {
	by    string
	basis string
	key   string
	id    string
}

type reportQuery struct {
	from, to     string
	periods      []string
	by           string
	customer     string
	provider     string
	providerSet  bool
	providerNone bool
	after        *reportCursor
}

type reportWaivedMoney = billRunMoney

type reportMonthRead struct {
	Period          string               `json:"period"`
	State           string               `json:"state"`
	Reason          string               `json:"reason,omitzero"`
	Customers       int                  `json:"customers,omitzero"`
	WaivedCustomers *int                 `json:"waived_customers,omitempty"`
	WaivedLive      *[]reportWaivedMoney `json:"waived_live,omitempty"`
}

type reportRowRead struct {
	Cursor           string            `json:"cursor"`
	Basis            string            `json:"basis"`
	Month            string            `json:"month,omitzero"`
	Customer         *string           `json:"customer,omitempty"`
	CustomerName     *string           `json:"customer_name,omitempty"`
	Provider         *string           `json:"provider,omitempty"`
	ProviderRecorded *bool             `json:"provider_recorded,omitempty"`
	Figures          reportFiguresRead `json:"figures"`
}

type reportTotalsRead struct {
	Final       reportFiguresRead `json:"final"`
	Provisional reportFiguresRead `json:"provisional"`
}

type reportBody struct {
	Schema      int               `json:"schema"`
	ReadOnly    bool              `json:"read_only"`
	AmountBasis string            `json:"amount_basis"`
	CostRule    string            `json:"cost_rule"`
	By          string            `json:"by"`
	From        string            `json:"from"`
	To          string            `json:"to"`
	AsOf        string            `json:"as_of"`
	Months      []reportMonthRead `json:"months"`
	Rows        []reportRowRead   `json:"rows"`
	Totals      reportTotalsRead  `json:"totals"`
	Next        string            `json:"next,omitzero"`
}

type reportCandidate struct {
	id       string
	month    string
	basis    string
	customer string
	provider string
	view     chargeCandidate
}

type reportStoreEntry struct {
	id     string
	record chargeRecord
}

type reportStore struct {
	byID     map[string]chargeRecord
	byTarget map[[2]string][]reportStoreEntry
	decoded  map[string]chargeCandidate
	retired  func(workspace, snapshot string) bool
	present  bool
}

func (s *Server) reportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1"+reportPath, s.reportRead)
}

func reportPeriodsOf(from, to string) ([]string, bool) {
	start, errFrom := time.Parse("2006-01", from)
	end, errTo := time.Parse("2006-01", to)
	if errFrom != nil || errTo != nil || !closingPeriodForm.MatchString(from) || !closingPeriodForm.MatchString(to) || end.Before(start) {
		return nil, false
	}
	out := []string{}
	for at := start; !at.After(end); at = at.AddDate(0, 1, 0) {
		if len(out) == reportMonths {
			return nil, false
		}
		out = append(out, at.Format("2006-01"))
	}
	return out, true
}

func reportQueryOf(r *http.Request) (reportQuery, error) {
	values := r.URL.Query()
	for name, list := range values {
		if !reportParamsKnown[name] || len(list) != 1 || list[0] == "" {
			return reportQuery{}, errReportInvalid
		}
	}
	q := reportQuery{from: values.Get(reportParamFrom), to: values.Get(reportParamTo), by: values.Get(reportParamBy), customer: values.Get(reportParamCustomer)}
	periods, ok := reportPeriodsOf(q.from, q.to)
	if !ok {
		return reportQuery{}, errReportInvalid
	}
	q.periods = periods
	if _, ok := reportDimensions[q.by]; !ok {
		return reportQuery{}, errReportInvalid
	}
	if q.customer != "" && !validRequestID(q.customer) {
		return reportQuery{}, errReportInvalid
	}
	if provider := values.Get(reportParamProvider); provider != "" {
		q.providerSet = true
		switch {
		case provider == reportProviderNone:
			q.providerNone = true
		case validRequestID(provider):
			q.provider = provider
		default:
			return reportQuery{}, errReportInvalid
		}
	}
	if after := values.Get(reportParamAfter); after != "" {
		c, ok := reportCursorOf(after)
		if !ok || c.by != q.by {
			return reportQuery{}, errReportInvalid
		}
		q.after = &c
	}
	return q, nil
}

func reportCursorText(c reportCursor) string {
	basis := byte(reportCursorFinal)
	if c.basis == reportProvisional {
		basis = reportCursorInterim
	}
	key, id := c.key, c.id
	if len(key) > reportKeyBytes {
		key = key[:reportKeyBytes]
	}
	if len(id) > reportKeyBytes {
		id = id[:reportKeyBytes]
	}
	raw := make([]byte, 0, reportCursorHeadSize+2+len(key)+len(id))
	raw = append(raw, reportDimensions[c.by], basis, byte(len(key)))
	raw = append(raw, key...)
	raw = append(raw, byte(len(id)))
	raw = append(raw, id...)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func reportCursorOf(text string) (reportCursor, bool) {
	if len(text) > reportCursorChars || !reportCursorForm.MatchString(text) {
		return reportCursor{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(raw) < reportCursorHeadSize+2 {
		return reportCursor{}, false
	}
	out := reportCursor{}
	for name, code := range reportDimensions {
		if code == raw[0] {
			out.by = name
		}
	}
	switch raw[1] {
	case reportCursorFinal:
		out.basis = reportFinal
	case reportCursorInterim:
		out.basis = reportProvisional
	default:
		return reportCursor{}, false
	}
	keyLength := int(raw[2])
	if out.by == "" || keyLength > reportKeyBytes || len(raw) < reportCursorHeadSize+1+keyLength+1 {
		return reportCursor{}, false
	}
	out.key = string(raw[3 : 3+keyLength])
	rest := raw[3+keyLength:]
	idLength := int(rest[0])
	if idLength > reportKeyBytes || len(rest) != 1+idLength {
		return reportCursor{}, false
	}
	out.id = string(rest[1:])
	return out, true
}

func reportBasisRank(basis string) int {
	if basis == reportProvisional {
		return 1
	}
	return 0
}

func reportLess(by string, a, b reportCursor) bool {
	if by == reportByProvider && (a.id == "") != (b.id == "") {
		return b.id == ""
	}
	if a.key != b.key {
		return a.key < b.key
	}
	if a.id != b.id {
		return a.id < b.id
	}
	return reportBasisRank(a.basis) < reportBasisRank(b.basis)
}

func (s *Server) reportStoreOf(workspace string) reportStore {
	out := reportStore{byID: map[string]chargeRecord{}, byTarget: map[[2]string][]reportStoreEntry{}, decoded: map[string]chargeCandidate{}}
	p := s.chargeProducer
	if p == nil {
		return out
	}
	store := &p.candidates
	store.mu.Lock()
	out.retired, out.present = store.retired, true
	for key, record := range store.records {
		if key[0] != workspace {
			continue
		}
		out.byID[key[1]] = record
		target := [2]string{record.use.contract, record.use.profile}
		out.byTarget[target] = append(out.byTarget[target], reportStoreEntry{id: key[1], record: record})
	}
	store.mu.Unlock()
	for target := range out.byTarget {
		entries := out.byTarget[target]
		sort.Slice(entries, func(a, b int) bool { return entries[a].id < entries[b].id })
	}
	return out
}

func (st *reportStore) decode(id string, record chargeRecord) (chargeCandidate, error) {
	if v, ok := st.decoded[id]; ok {
		return v, nil
	}
	v, err := decodeCandidate(record)
	if err != nil {
		return chargeCandidate{}, err
	}
	st.decoded[id] = v
	return v, nil
}

func (s *Server) reportCurrent(workspace string, st *reportStore, target, period string) ([]closingCandidateRef, error) {
	meta := s.contracts.get(workspace, target)
	if meta == nil || meta.profile == "" || !st.present {
		return nil, nil
	}
	out := []closingCandidateRef{}
	for _, entry := range st.byTarget[[2]string{target, meta.profile}] {
		v, err := st.decode(entry.id, entry.record)
		if err != nil {
			return nil, err
		}
		if v.Envelope.Input.Normalized.Binding.Period != period {
			continue
		}
		live, err := candidateLive(workspace, entry.record.use, st.retired, s.chargeProducer.pricingPolicies.Record)
		if err != nil {
			return nil, err
		}
		if live {
			out = append(out, closingCandidateRef{id: entry.id, digest: entry.record.digest, view: v})
		}
	}
	return out, nil
}

func (q reportQuery) keeps(customer, provider string) bool {
	if q.customer != "" && customer != q.customer {
		return false
	}
	switch {
	case q.providerNone:
		return provider == ""
	case q.provider != "":
		return provider == q.provider
	}
	return true
}

func reportCandidateOf(ref closingCandidateRef, month, basis, customer string) reportCandidate {
	return reportCandidate{id: ref.id, month: month, basis: basis, customer: customer, provider: ref.view.Envelope.Input.Normalized.Binding.Provider, view: ref.view}
}

func (s *Server) reportFinalMonth(workspace string, st *reportStore, q reportQuery, month *reportMonthRead, c *billRunClose) ([]reportCandidate, error) {
	if billRunDigest(c.Customers) != c.Digest {
		month.State, month.Reason = reportUnavailable, reportCloseMismatch
		return nil, nil
	}
	out, waived := []reportCandidate{}, 0
	for _, customer := range c.Customers {
		party := s.billRunCustomer(workspace, customer.Contract)
		if customer.State == closingCustomerWaived {
			if q.customer == "" || q.customer == party {
				waived++
			}
			continue
		}
		for _, ref := range customer.Candidates {
			record, ok := st.byID[ref.Candidate]
			if !ok || record.digest != ref.CandidateDigest {
				month.State, month.Reason = reportUnavailable, reportNotRetained
				return nil, nil
			}
			v, err := st.decode(ref.Candidate, record)
			if err != nil {
				return nil, err
			}
			candidate := reportCandidateOf(closingCandidateRef{id: ref.Candidate, digest: record.digest, view: v}, month.Period, reportFinal, party)
			if q.keeps(candidate.customer, candidate.provider) {
				out = append(out, candidate)
			}
		}
	}
	if !q.providerSet {
		month.WaivedCustomers = &waived
	}
	return out, nil
}

func (s *Server) reportOpenMonth(workspace string, st *reportStore, q reportQuery, month *reportMonthRead, cycle closing.CycleView, now time.Time) ([]reportCandidate, error) {
	targets := append([]string(nil), cycle.Targets...)
	sort.Strings(targets)
	out, waived, waivedFigures := []reportCandidate{}, 0, []billRunFigure{}
	for _, target := range targets {
		facts := billRunFacts{}
		for _, stage := range cycle.Stages {
			v, err := s.closing.registry.Item(workspace, cycle.Cycle.ID, target, stage.Spec.Stage, now)
			if err != nil {
				return nil, err
			}
			switch {
			case v.State == closing.ItemHeld && facts.held == nil:
				facts.held = billRunHeldOf(v)
			case v.Stage == closing.StageApprove && v.State == closing.ItemWaived:
				facts.waived = true
			}
		}
		status, _ := billRunRowStatus(facts)
		isWaived := status == billRunWaived
		party := s.billRunCustomer(workspace, target)
		current, err := s.reportCurrent(workspace, st, target, month.Period)
		if err != nil {
			return nil, err
		}
		if isWaived {
			if q.customer == "" || q.customer == party {
				waived++
				for _, ref := range current {
					result := ref.view.Envelope.Result
					waivedFigures = append(waivedFigures, billRunFigure{currency: result.Currency, basis: string(result.CostBasis), charge: result.Total})
				}
			}
			continue
		}
		for _, ref := range current {
			candidate := reportCandidateOf(ref, month.Period, reportProvisional, party)
			if q.keeps(candidate.customer, candidate.provider) {
				out = append(out, candidate)
			}
		}
	}
	if !q.providerSet {
		money, _, err := billRunFigures(waivedFigures)
		if err != nil {
			return nil, err
		}
		month.WaivedCustomers, month.WaivedLive = &waived, &money
	}
	return out, nil
}

func (s *Server) reportCollect(workspace string, q reportQuery, now time.Time) ([]reportMonthRead, []reportCandidate, error) {
	st := s.reportStoreOf(workspace)
	months, all := []reportMonthRead{}, []reportCandidate{}
	for _, period := range q.periods {
		month := reportMonthRead{Period: period}
		cycle, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
		if errors.Is(err, closing.ErrNotFound) {
			month.State = reportNoBillRun
			months = append(months, month)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		var found []reportCandidate
		if c := s.closing.close(workspace, cycle.Cycle.ID); c != nil && c.State == closingCloseClosed {
			month.State = reportFinal
			found, err = s.reportFinalMonth(workspace, &st, q, &month, c)
		} else {
			month.State = reportProvisional
			found, err = s.reportOpenMonth(workspace, &st, q, &month, cycle, now)
		}
		if err != nil {
			return nil, nil, err
		}
		customers := map[string]bool{}
		for _, candidate := range found {
			customers[candidate.customer] = true
		}
		month.Customers = len(customers)
		months, all = append(months, month), append(all, found...)
	}
	return months, all, nil
}

func reportRowKey(by string, c reportCandidate, label func(string) string) reportCursor {
	switch by {
	case reportByMonth:
		return reportCursor{by: by, basis: c.basis, key: c.month, id: c.month}
	case reportByCustomer:
		name := ""
		if c.customer != "" {
			name = label(c.customer)
		}
		return reportCursor{by: by, basis: c.basis, key: name, id: c.customer}
	}
	return reportCursor{by: by, basis: c.basis, key: c.provider, id: c.provider}
}

func (s *Server) reportBodyOf(workspace string, q reportQuery, now time.Time) (reportBody, error) {
	months, candidates, err := s.reportCollect(workspace, q, now)
	if err != nil {
		return reportBody{}, err
	}
	return reportPageOf(q, months, candidates, func(id string) string { return s.orgLabel(workspace, id) }, now)
}

func reportPageOf(q reportQuery, months []reportMonthRead, candidates []reportCandidate, label func(string) string, now time.Time) (reportBody, error) {
	groups := map[reportCursor][]reportCandidate{}
	finals, interims := []reportCandidate{}, []reportCandidate{}
	for _, c := range candidates {
		key := reportRowKey(q.by, c, label)
		groups[key] = append(groups[key], c)
		if c.basis == reportFinal {
			finals = append(finals, c)
		} else {
			interims = append(interims, c)
		}
	}
	keys := make([]reportCursor, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(a, b int) bool { return reportLess(q.by, keys[a], keys[b]) })
	start := 0
	if q.after != nil {
		start = sort.Search(len(keys), func(index int) bool { return reportLess(q.by, *q.after, keys[index]) })
	}
	end := min(start+reportPage, len(keys))
	body := reportBody{Schema: 1, ReadOnly: true, AmountBasis: billRunAmountRule, CostRule: billRunCostRule, By: q.by, From: q.from, To: q.to, AsOf: stamp(now), Months: months, Rows: []reportRowRead{}}
	for _, key := range keys[start:end] {
		figures, err := reportFiguresOf(groups[key])
		if err != nil {
			return reportBody{}, err
		}
		row := reportRowRead{Cursor: reportCursorText(key), Basis: key.basis, Figures: figures}
		switch q.by {
		case reportByMonth:
			row.Month = key.id
		case reportByCustomer:
			id, name := key.id, key.key
			row.Customer, row.CustomerName = &id, &name
		default:
			provider, recorded := key.id, key.id != ""
			row.Provider, row.ProviderRecorded = &provider, &recorded
		}
		body.Rows = append(body.Rows, row)
	}
	if end < len(keys) {
		body.Next = reportCursorText(keys[end-1])
	}
	var err error
	if body.Totals.Final, err = reportFiguresOf(finals); err != nil {
		return reportBody{}, err
	}
	if body.Totals.Provisional, err = reportFiguresOf(interims); err != nil {
		return reportBody{}, err
	}
	return body, nil
}

func (s *Server) reportRead(w http.ResponseWriter, r *http.Request) {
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
	q, err := reportQueryOf(r)
	if err != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if !s.closingUsable() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	body, err := s.reportBodyOf(answer.Workspace(), q, s.clock().UTC().Round(0))
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	writeJSON(w, http.StatusOK, request, body)
}
