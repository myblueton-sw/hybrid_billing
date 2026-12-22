package server

import (
	"errors"
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

const (
	customerNotInRun = "not_in_run"

	absentNoRun          = "no_bill_run"
	absentNotInRun       = "not_in_run"
	absentNotCalculated  = "not_calculated"
	absentNoPreviousRun  = "no_previous_run"
	absentNotInPrevious  = "not_in_previous_run"
	absentPreviousNoCalc = "previous_not_calculated"
	absentNotInPrevPer   = "not_in_previous_period"
	absentNotInCurPer    = "not_in_current_period"
	absentWaived         = "waived"

	nextCalculate      = "calculate_charge"
	nextRequest        = "request_approval"
	nextDecide         = "decide_approval"
	nextRecordApproval = "record_closing_approval"
	nextReleaseHold    = "release_hold"
	nextAddToRun       = "add_to_bill_run"
	nextStartContract  = "start_contract"
)

var customerStatusOrder = []string{billRunHeld, billRunNotCalculated, billRunCalculated, billRunInReview, billRunApproved, billRunWaived, billRunInvoiced}

type customerRunRow struct {
	row     billRunRowRead
	figures []billRunFigure
}

type customerPeriodRows struct {
	period string
	cycle  string
	exists bool
	closed bool
	status string
	rows   map[string][]customerRunRow
}

type customerMoney struct {
	Currency     string `json:"currency"`
	Amount       string `json:"amount,omitzero"`
	Previous     string `json:"previous,omitzero"`
	Change       string `json:"change,omitzero"`
	ChangeAbsent string `json:"change_absent,omitzero"`
}

type customerMargin struct {
	billRunMargin
	PreviousCharge string `json:"previous_charge,omitzero"`
	PreviousCost   string `json:"previous_cost,omitzero"`
	PreviousMargin string `json:"previous_margin,omitzero"`
	ChargeChange   string `json:"charge_change,omitzero"`
	CostChange     string `json:"cost_change,omitzero"`
	MarginChange   string `json:"margin_change,omitzero"`
	ChangeAbsent   string `json:"change_absent,omitzero"`
}

type customerNextTarget struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Period string `json:"period,omitzero"`
}

type customerNextRead struct {
	Code   string             `json:"code"`
	Target customerNextTarget `json:"target"`
}

type customerFigures struct {
	adjusted        []billRunMoney
	charge          *[]customerMoney
	margin          *[]customerMargin
	waived          *[]billRunMoney
	partial         []string
	previousPartial []string
	chargeAbsent    string
	changeAbsent    string
}

type customerTotals struct {
	blocked    bool
	adjusted   []billRunMoney
	money      []billRunMoney
	margins    []billRunMargin
	waived     []billRunMoney
	partial    []string
	calculated bool
	allWaived  bool
}

func (s *Server) customerPeriodOf(workspace, period string, now time.Time, only map[string]bool) (customerPeriodRows, error) {
	out := customerPeriodRows{period: period, rows: map[string][]customerRunRow{}}
	if !closingPeriodForm.MatchString(period) {
		return out, nil
	}
	cycle, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
	if errors.Is(err, closing.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.exists, out.cycle, out.closed = true, cycle.Cycle.ID, s.closing.closed(workspace, cycle.Cycle.ID)
	targets := append([]string(nil), cycle.Targets...)
	sort.Strings(targets)
	statuses := []string{}
	for _, target := range targets {
		if only != nil && !only[target] {
			continue
		}
		row, figures, _, err := s.billRunRow(workspace, cycle, target, now)
		if err != nil {
			return out, err
		}
		statuses = append(statuses, row.Status)
		out.rows[row.Customer] = append(out.rows[row.Customer], customerRunRow{row: row, figures: figures})
	}
	out.status = billRunRunStatus(true, out.closed, statuses)
	return out, nil
}

func customerStatusOf(p customerPeriodRows, rows []customerRunRow) string {
	if !p.exists {
		return billRunNoRun
	}
	if len(rows) == 0 {
		return customerNotInRun
	}
	best := rows[0].row.Status
	for _, r := range rows[1:] {
		if slices.Index(customerStatusOrder, r.row.Status) < slices.Index(customerStatusOrder, best) {
			best = r.row.Status
		}
	}
	return best
}

func customerFiguresOf(rows []customerRunRow) (customerTotals, error) {
	out := customerTotals{partial: []string{}, allWaived: len(rows) > 0}
	statuses, figures := []string{}, [][]billRunFigure{}
	for _, r := range rows {
		out.allWaived = out.allWaived && r.row.Status == billRunWaived
		statuses, figures = append(statuses, r.row.Status), append(figures, r.figures)
		out.calculated = out.calculated || len(r.figures) > 0
		if (r.row.Status == billRunNotCalculated || r.row.Status == billRunHeld) && !slices.Contains(out.partial, r.row.Status) {
			out.partial = append(out.partial, r.row.Status)
		}
	}
	sort.Strings(out.partial)
	var err error
	out.money, out.margins, out.waived, err = billRunTotals(statuses, figures)
	if err != nil {
		return out, err
	}
	for i, r := range rows {
		if r.row.AdjustmentBlocked {
			out.blocked = true
			out.money = []billRunMoney{}
			out.margins = []billRunMargin{}
			return out, nil
		}
		if r.row.adjustedFigures != nil {
			figures[i] = r.row.adjustedFigures
		}
	}
	out.adjusted, out.margins, _, err = billRunTotals(statuses, figures)
	out.money = out.adjusted
	return out, err
}

func customerDifference(current, previous string) (string, error) {
	a, err := parseBillRunAmount(current)
	if err != nil {
		return "", err
	}
	b, err := parseBillRunAmount(previous)
	if err != nil {
		return "", err
	}
	return a.plus(b, -1).String(), nil
}

func customerMoneyOf(current, previous customerPeriodRows, customer string) (customerFigures, error) {
	out := customerFigures{}
	switch {
	case !current.exists:
		out.chargeAbsent = absentNoRun
		return out, nil
	case len(current.rows[customer]) == 0:
		out.chargeAbsent = absentNotInRun
		return out, nil
	}
	now, err := customerFiguresOf(current.rows[customer])
	if err != nil {
		return out, err
	}
	if !now.calculated && !now.blocked {
		out.chargeAbsent = absentNotCalculated
		return out, nil
	}
	charge, margin, waived := []customerMoney{}, []customerMargin{}, append([]billRunMoney{}, now.waived...)
	for _, m := range now.money {
		charge = append(charge, customerMoney{Currency: m.Currency, Amount: m.Amount})
	}
	for _, m := range now.margins {
		margin = append(margin, customerMargin{billRunMargin: m})
	}
	out.adjusted = now.adjusted
	out.charge, out.margin, out.waived = &charge, &margin, &waived
	if len(now.partial) > 0 {
		out.partial = now.partial
	}
	if now.blocked {
		out.chargeAbsent, out.changeAbsent = adjustmentUnavailable, adjustmentUnavailable
		return out, nil
	}
	missingNow, missingBefore := absentNotInCurPer, absentNotInPrevPer
	if now.allWaived {
		out.chargeAbsent, missingNow = absentWaived, absentWaived
	}
	var prior customerTotals
	switch {
	case !previous.exists:
		out.changeAbsent = absentNoPreviousRun
	case len(previous.rows[customer]) == 0:
		out.changeAbsent = absentNotInPrevious
	default:
		if prior, err = customerFiguresOf(previous.rows[customer]); err != nil {
			return out, err
		}
		if prior.blocked {
			out.changeAbsent = adjustmentUnavailable
		} else if !prior.calculated {
			out.changeAbsent = absentPreviousNoCalc
		}
	}
	if out.changeAbsent != "" {
		return out, nil
	}
	if len(prior.partial) > 0 {
		out.previousPartial = prior.partial
	}
	if prior.allWaived {
		missingBefore = absentWaived
	}
	for index := range charge {
		charge[index].ChangeAbsent = missingBefore
		for _, p := range prior.money {
			if p.Currency == charge[index].Currency {
				charge[index].Previous, charge[index].ChangeAbsent = p.Amount, ""
				if charge[index].Change, err = customerDifference(charge[index].Amount, p.Amount); err != nil {
					return out, err
				}
			}
		}
	}
	for _, p := range prior.money {
		if !slices.ContainsFunc(charge, func(m customerMoney) bool { return m.Currency == p.Currency }) {
			charge = append(charge, customerMoney{Currency: p.Currency, Previous: p.Amount, ChangeAbsent: missingNow})
		}
	}
	sort.Slice(charge, func(a, b int) bool { return charge[a].Currency < charge[b].Currency })
	out.charge = &charge
	for index := range margin {
		m := &margin[index]
		m.ChangeAbsent = missingBefore
		for _, p := range prior.margins {
			if p.Currency != m.Currency || p.CostBasis != m.CostBasis {
				continue
			}
			m.PreviousCharge, m.ChangeAbsent = p.Charge, ""
			if m.ChargeChange, err = customerDifference(m.Charge, p.Charge); err != nil {
				return out, err
			}
			if m.Cost != "" && p.Cost != "" {
				m.PreviousCost = p.Cost
				if m.CostChange, err = customerDifference(m.Cost, p.Cost); err != nil {
					return out, err
				}
			}
			if m.Margin != "" && p.Margin != "" {
				m.PreviousMargin = p.Margin
				if m.MarginChange, err = customerDifference(m.Margin, p.Margin); err != nil {
					return out, err
				}
			}
		}
	}
	return out, nil
}

type customerStanding int

const (
	standingNone customerStanding = iota
	standingDormant
	standingInForce
)

func (s *Server) customerStandingOf(workspace, period string, list []*contractMeta) (customerStanding, error) {
	month, err := time.Parse("2006-01", period)
	if err != nil {
		return standingNone, nil
	}
	start, err := contracts.NewDay(month.Year(), int(month.Month()), 1)
	if err != nil {
		return standingNone, err
	}
	next := month.AddDate(0, 1, 0)
	end, err := contracts.NewDay(next.Year(), int(next.Month()), 1)
	if err != nil {
		return standingNone, err
	}
	interval, err := contracts.Between(start, end)
	if err != nil {
		return standingNone, err
	}
	out := standingNone
	for _, m := range list {
		sequence, err := s.lifecycles.Sequence(workspace, m.id)
		if errors.Is(err, contracts.ErrNotFound) {
			continue
		}
		if err != nil {
			return standingNone, err
		}
		segments, err := s.lifecycles.SegmentsAt(workspace, m.id, sequence, interval)
		if err != nil {
			return standingNone, err
		}
		out = max(out, customerStandingOfSegments(segments))
		if out == standingInForce {
			return out, nil
		}
	}
	return out, nil
}

func customerStandingOfSegments(segments []contracts.Segment) customerStanding {
	out := standingNone
	for _, g := range segments {
		switch g.State {
		case contracts.Active:
			return standingInForce
		case contracts.Suspended, contracts.Lapsed:
			out = standingDormant
		}
	}
	return out
}

func customerNextOf(p customerPeriodRows, customer string, standing customerStanding, rows []customerRunRow) *customerNextRead {
	if p.closed {
		return nil
	}
	if len(rows) == 0 && standing == standingNone {
		return &customerNextRead{Code: nextStartContract, Target: customerNextTarget{Kind: "customer", ID: customer}}
	}
	if len(rows) == 0 && standing == standingDormant || !p.exists {
		return nil
	}
	if len(rows) == 0 {
		return &customerNextRead{Code: nextAddToRun, Target: customerNextTarget{Kind: "bill_run", ID: p.period, Period: p.period}}
	}
	ordered := append([]customerRunRow(nil), rows...)
	sort.SliceStable(ordered, func(a, b int) bool {
		return slices.Index(customerStatusOrder, ordered[a].row.Status) < slices.Index(customerStatusOrder, ordered[b].row.Status)
	})
	r := ordered[0].row
	contract := customerNextTarget{Kind: "contract", ID: r.Contract, Period: p.period}
	switch r.Status {
	case billRunHeld:
		return &customerNextRead{Code: nextReleaseHold, Target: contract}
	case billRunNotCalculated:
		return &customerNextRead{Code: nextCalculate, Target: contract}
	case billRunCalculated:
		for _, c := range r.Candidates {
			if c.ApprovalState == billRunApprovalNone {
				return &customerNextRead{Code: nextRequest, Target: customerNextTarget{Kind: "candidate", ID: c.ID, Period: p.period}}
			}
		}
	case billRunInReview:
		for _, c := range r.Candidates {
			if c.ApprovalState == billRunApprovalPending {
				return &customerNextRead{Code: nextDecide, Target: customerNextTarget{Kind: "approval", ID: c.Approval, Period: p.period}}
			}
		}
	case billRunApproved:
		if slices.Contains(r.Blockers, blockerApprovalNotRecord) {
			return &customerNextRead{Code: nextRecordApproval, Target: contract}
		}
	}
	return nil
}
