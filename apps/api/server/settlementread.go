package server

import (
	"errors"
	"net/http"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	settlementPeriodParam = "period"

	settlementFromQuery   = "query"
	settlementFromOpenRun = "oldest_open_run"
	settlementFromNewest  = "newest_run"
	settlementFromClock   = "server_clock"

	settlementMoneyOK     = "ok"
	releasedChargeBasis   = "charge_after_adjustments"
	adjustmentUnavailable = "adjustment_blocked"
	settlementMoneyNoRun  = "no_bill_run"

	settlementNoPrevious     = "no_previous_bill_run"
	settlementNotInCurrent   = "not_in_current_period"
	settlementNotInPrevious  = "not_in_previous_period"
	settlementMarginNotBoth  = "margin_absent"
	settlementPreviousZero   = "previous_charge_zero"
	settlementSummaryPath    = "/api/v1/settlement/summary"
	settlementSummaryDocPath = "/settlement/summary"
)

type settlementCharge struct {
	Currency      string `json:"currency"`
	Charge        string `json:"charge,omitzero"`
	Previous      string `json:"previous_charge,omitzero"`
	Change        string `json:"change,omitzero"`
	ChangePercent string `json:"change_percent,omitzero"`
	ChangeAbsent  string `json:"change_absent_reason,omitzero"`
	PercentAbsent string `json:"change_percent_absent_reason,omitzero"`
}

type settlementMargin struct {
	Currency     string         `json:"currency"`
	CostBasis    string         `json:"cost_basis"`
	Current      *billRunMargin `json:"current"`
	Previous     *billRunMargin `json:"previous"`
	ChargeChange string         `json:"charge_change,omitzero"`
	CostChange   string         `json:"cost_change,omitzero"`
	MarginChange string         `json:"margin_change,omitzero"`
	ChangeAbsent string         `json:"change_absent_reason,omitzero"`
}

type settlementMoney struct {
	State                  string             `json:"state"`
	AmountBasis            string             `json:"amount_basis"`
	CostRule               string             `json:"cost_rule"`
	Charge                 []settlementCharge `json:"charge"`
	Margin                 []settlementMargin `json:"margin"`
	Waived                 []billRunMoney     `json:"waived"`
	Customers              int                `json:"customers"`
	CustomersNotCalculated int                `json:"customers_not_calculated"`
	CustomersHeld          int                `json:"customers_held"`
	CustomersWaived        int                `json:"customers_waived"`
	PreviousPeriod         string             `json:"previous_period"`
	PreviousState          string             `json:"previous_state"`
}

type settlementPrevious struct {
	Period    string         `json:"period"`
	Status    string         `json:"status"`
	Customers int            `json:"customers"`
	Counts    map[string]int `json:"counts"`
}

type settlementBillRun struct {
	Period           string               `json:"period"`
	Cycle            string               `json:"cycle,omitzero"`
	Status           string               `json:"status"`
	Customers        int                  `json:"customers"`
	Counts           map[string]int       `json:"counts"`
	Ready            int                  `json:"ready"`
	ApprovalsPending int                  `json:"approvals_pending"`
	CloseReady       bool                 `json:"close_ready"`
	CloseRefusal     string               `json:"close_refusal,omitzero"`
	Blockers         []billRunBlockerRead `json:"blockers"`
	Previous         settlementPrevious   `json:"previous"`
}

type settlementBody struct {
	Schema       int                `json:"schema"`
	ReadOnly     bool               `json:"read_only"`
	Period       string             `json:"period"`
	PeriodSource string             `json:"period_source"`
	AsOf         time.Time          `json:"as_of"`
	Money        settlementMoney    `json:"money"`
	BillRun      settlementBillRun  `json:"bill_run"`
	Actions      []settlementAction `json:"actions"`
	Dues         *settlementDues    `json:"due_dates,omitempty"`
}

type settlementRun struct {
	found   bool
	cycle   closing.CycleView
	summary billRunSummaryRead
}

func (s *Server) settlementRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+settlementSummaryPath, s.settlementRead)
}

func settlementQuery(r *http.Request) (string, bool) {
	query := r.URL.Query()
	for name, values := range query {
		if name != settlementPeriodParam || len(values) != 1 || !closingPeriodForm.MatchString(values[0]) {
			return "", false
		}
	}
	return query.Get(settlementPeriodParam), true
}

func (s *Server) settlementDefaultPeriod(workspace string, now time.Time) (string, string, error) {
	ids, err := s.closing.registry.Cycles(workspace)
	if err != nil {
		return "", "", err
	}
	open, all := []string{}, []string{}
	for _, id := range ids {
		v, err := s.closing.registry.CycleOf(workspace, id)
		if err != nil {
			return "", "", err
		}
		all = append(all, v.Cycle.Period)
		if !s.closing.closed(workspace, id) {
			open = append(open, v.Cycle.Period)
		}
	}
	sort.Strings(open)
	sort.Strings(all)
	switch {
	case len(open) > 0:
		return open[0], settlementFromOpenRun, nil
	case len(all) > 0:
		return all[len(all)-1], settlementFromNewest, nil
	}
	return now.Format("2006-01"), settlementFromClock, nil
}

func (s *Server) settlementRunOf(workspace, period string, now time.Time) (settlementRun, error) {
	v, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
	if errors.Is(err, closing.ErrNotFound) {
		return settlementRun{}, nil
	}
	if err != nil {
		return settlementRun{}, err
	}
	summary, _, err := s.billRunOf(workspace, v, now)
	if err != nil {
		return settlementRun{}, err
	}
	return settlementRun{found: true, cycle: v, summary: summary}, nil
}

func settlementChange(current, previous string) (string, string, string, error) {
	now, err := parseBillRunAmount(current)
	if err != nil {
		return "", "", "", err
	}
	before, err := parseBillRunAmount(previous)
	if err != nil {
		return "", "", "", err
	}
	change := now.plus(before, -1)
	percent, ok := change.percentOf(before)
	if !ok {
		return change.String(), "", settlementPreviousZero, nil
	}
	return change.String(), percent, "", nil
}

func settlementCharges(current, previous []billRunMoney, havePrevious bool) ([]settlementCharge, error) {
	rows := map[string]*settlementCharge{}
	for _, m := range current {
		rows[m.Currency] = &settlementCharge{Currency: m.Currency, Charge: m.Amount}
	}
	for _, m := range previous {
		row := rows[m.Currency]
		if row == nil {
			row = &settlementCharge{Currency: m.Currency}
			rows[m.Currency] = row
		}
		row.Previous = m.Amount
	}
	out := []settlementCharge{}
	for _, row := range rows {
		switch {
		case !havePrevious:
			row.ChangeAbsent = settlementNoPrevious
		case row.Charge == "":
			row.ChangeAbsent = settlementNotInCurrent
		case row.Previous == "":
			row.ChangeAbsent = settlementNotInPrevious
		default:
			change, percent, absent, err := settlementChange(row.Charge, row.Previous)
			if err != nil {
				return nil, err
			}
			row.Change, row.ChangePercent, row.PercentAbsent = change, percent, absent
		}
		out = append(out, *row)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Currency < out[b].Currency })
	return out, nil
}

func settlementDifference(current, previous string) (string, error) {
	now, err := parseBillRunAmount(current)
	if err != nil {
		return "", err
	}
	before, err := parseBillRunAmount(previous)
	if err != nil {
		return "", err
	}
	return now.plus(before, -1).String(), nil
}

func settlementMarginOf(row *settlementMargin, havePrevious bool) error {
	switch {
	case !havePrevious:
		row.ChangeAbsent = settlementNoPrevious
		return nil
	case row.Current == nil:
		row.ChangeAbsent = settlementNotInCurrent
		return nil
	case row.Previous == nil:
		row.ChangeAbsent = settlementNotInPrevious
		return nil
	}
	var err error
	if row.ChargeChange, err = settlementDifference(row.Current.Charge, row.Previous.Charge); err != nil {
		return err
	}
	if row.Current.Absent != "" || row.Previous.Absent != "" {
		row.ChangeAbsent = settlementMarginNotBoth
		return nil
	}
	if row.CostChange, err = settlementDifference(row.Current.Cost, row.Previous.Cost); err != nil {
		return err
	}
	row.MarginChange, err = settlementDifference(row.Current.Margin, row.Previous.Margin)
	return err
}

func settlementMargins(current, previous []billRunMargin, havePrevious bool) ([]settlementMargin, error) {
	rows := map[[2]string]*settlementMargin{}
	for _, m := range current {
		copied := m
		rows[[2]string{m.Currency, m.CostBasis}] = &settlementMargin{Currency: m.Currency, CostBasis: m.CostBasis, Current: &copied}
	}
	for _, m := range previous {
		copied := m
		key := [2]string{m.Currency, m.CostBasis}
		row := rows[key]
		if row == nil {
			row = &settlementMargin{Currency: m.Currency, CostBasis: m.CostBasis}
			rows[key] = row
		}
		row.Previous = &copied
	}
	out := []settlementMargin{}
	for _, row := range rows {
		if err := settlementMarginOf(row, havePrevious); err != nil {
			return nil, err
		}
		out = append(out, *row)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Currency != out[b].Currency {
			return out[a].Currency < out[b].Currency
		}
		return out[a].CostBasis < out[b].CostBasis
	})
	return out, nil
}

func settlementMoneyOf(period string, current, previous settlementRun) (settlementMoney, error) {
	out := settlementMoney{State: settlementMoneyNoRun, AmountBasis: releasedChargeBasis, CostRule: billRunCostRule, Charge: []settlementCharge{}, Margin: []settlementMargin{},
		Waived: []billRunMoney{}, PreviousPeriod: billRunPrior(period), PreviousState: settlementMoneyNoRun}
	if previous.found {
		out.PreviousState = settlementMoneyOK
	}
	if !current.found {
		return out, nil
	}
	run := current.summary
	out.State, out.Waived, out.Customers = settlementMoneyOK, run.Waived, run.Customers
	out.CustomersNotCalculated, out.CustomersHeld, out.CustomersWaived = run.Counts[billRunNotCalculated], run.Counts[billRunHeld], run.Counts[billRunWaived]
	if previous.summary.AdjustmentBlocked {
		out.PreviousState = adjustmentUnavailable
		previous.summary.Adjusted = nil
		previous.summary.Margin = nil
	}
	if run.AdjustmentBlocked {
		out.State = adjustmentUnavailable
		return out, nil
	}
	var err error
	if out.Charge, err = settlementCharges(run.Adjusted, previous.summary.Adjusted, previous.found); err != nil {
		return settlementMoney{}, err
	}
	out.Margin, err = settlementMargins(run.Margin, previous.summary.Margin, previous.found)
	if out.PreviousState == adjustmentUnavailable {
		for i := range out.Charge {
			out.Charge[i].ChangeAbsent = adjustmentUnavailable
		}
		for i := range out.Margin {
			out.Margin[i].ChangeAbsent = adjustmentUnavailable
		}
	}
	return out, err
}

func settlementBillRunOf(period string, current, previous settlementRun) settlementBillRun {
	out := settlementBillRun{Period: period, Status: billRunNoRun, Blockers: []billRunBlockerRead{},
		Previous: settlementPrevious{Period: billRunPrior(period), Status: billRunNoRun}}
	if previous.found {
		out.Previous.Status, out.Previous.Customers, out.Previous.Counts = previous.summary.Status, previous.summary.Customers, previous.summary.Counts
	}
	if !current.found {
		return out
	}
	run := current.summary
	out.Cycle, out.Status, out.Customers, out.Counts = run.Cycle, run.Status, run.Customers, run.Counts
	out.Ready = run.Counts[billRunApproved] + run.Counts[billRunWaived] + run.Counts[billRunInvoiced]
	out.ApprovalsPending, out.CloseReady, out.CloseRefusal, out.Blockers = run.ApprovalsPending, run.CloseReady, run.CloseRefusal, run.Blockers
	return out
}

func (s *Server) settlementRead(w http.ResponseWriter, r *http.Request) {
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
	period, ok := settlementQuery(r)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	if !s.closingUsable() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	now := s.clock().UTC().Round(0)
	workspace := answer.Workspace()
	source := settlementFromQuery
	if period == "" {
		var err error
		if period, source, err = s.settlementDefaultPeriod(workspace, now); err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
	}
	current, err := s.settlementRunOf(workspace, period, now)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	previous, err := s.settlementRunOf(workspace, billRunPrior(period), now)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	money, err := settlementMoneyOf(period, current, previous)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	viewer := settlementViewer{answer: answer, workspace: workspace, user: answer.User(), now: now}
	body := settlementBody{Schema: 1, ReadOnly: true, Period: period, PeriodSource: source, AsOf: now, Money: money, BillRun: settlementBillRunOf(period, current, previous),
		Actions: s.settlementActions(viewer, period, current), Dues: s.settlementDues(viewer)}
	writeJSON(w, http.StatusOK, request, body)
}
