package server

import (
	"errors"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
)

const (
	billRunListPage   = 24
	billRunRowPage    = 100
	billRunAmountRule = "rated_candidate_total"
	billRunCostRule   = "candidate_input_cost"
)

type adjustmentRateBase struct {
	Amount string `json:"amount"`
	Scale  int    `json:"scale"`
	Mode   string `json:"mode"`
	Bundle bool   `json:"bundle"`
}

type billRunCandidateRead struct {
	SelfIssue         bool                `json:"self_issue,omitempty"`
	AdjustmentLocked  bool                `json:"adjustment_locked,omitempty"`
	RateBase          *adjustmentRateBase `json:"rate_base,omitempty"`
	ID                string              `json:"id"`
	Digest            string              `json:"digest"`
	Total             string              `json:"rating_total"`
	Currency          string              `json:"currency"`
	CostBasis         string              `json:"cost_basis"`
	Cost              string              `json:"cost,omitzero"`
	ApprovalState     string              `json:"approval_state"`
	Approval          string              `json:"approval,omitzero"`
	Rejected          bool                `json:"rejected_request"`
	Converted         string              `json:"converted_total,omitzero"`
	ConvertedCurrency string              `json:"converted_currency,omitzero"`
	Snapshot          string              `json:"fx_snapshot,omitzero"`
}

type billRunItemRead struct {
	Stage         string `json:"stage"`
	State         string `json:"state"`
	WaiverPending bool   `json:"waiver_pending"`
}

type billRunRowRead struct {
	Adjustments       []map[string]string `json:"adjustments,omitempty"`
	Adjusted          []billRunMoney      `json:"charge_after_adjustments,omitempty"`
	AdjustmentBlocked bool                `json:"adjustment_blocked,omitempty"`
	adjustedFigures   []billRunFigure
	Contract          string                 `json:"contract"`
	Name              string                 `json:"contract_name"`
	Customer          string                 `json:"customer,omitzero"`
	Profile           string                 `json:"billing_profile,omitzero"`
	Status            string                 `json:"status"`
	Held              *billRunHeldRead       `json:"held"`
	Blockers          []string               `json:"blockers"`
	Items             []billRunItemRead      `json:"closing_items"`
	Candidates        []billRunCandidateRead `json:"candidates"`
	Charge            []billRunMoney         `json:"charge"`
	Margin            []billRunMargin        `json:"margin"`
}

type billRunBlockerRead struct {
	Code   string `json:"code"`
	Period string `json:"period,omitzero"`
}

type billRunDueRead struct {
	Stage       string    `json:"stage"`
	OriginalDue time.Time `json:"original_due"`
	CurrentDue  time.Time `json:"current_due"`
}

type billRunSummaryRead struct {
	Adjusted          []billRunMoney       `json:"charge_after_adjustments,omitempty"`
	AdjustmentBlocked bool                 `json:"adjustment_blocked,omitempty"`
	Period            string               `json:"period"`
	Cycle             string               `json:"cycle"`
	Status            string               `json:"status"`
	Customers         int                  `json:"customers"`
	Counts            map[string]int       `json:"counts"`
	Charge            []billRunMoney       `json:"charge"`
	Margin            []billRunMargin      `json:"margin"`
	Waived            []billRunMoney       `json:"waived"`
	ApprovalsPending  int                  `json:"approvals_pending"`
	Blockers          []billRunBlockerRead `json:"blockers"`
	CloseReady        bool                 `json:"close_ready"`
	CloseRefusal      string               `json:"close_refusal,omitzero"`
	Close             *closingCloseRead    `json:"close"`
	Dues              []billRunDueRead     `json:"stage_dues"`
}

type billRunReadBody struct {
	Schema      int                   `json:"schema"`
	ReadOnly    bool                  `json:"read_only"`
	AmountBasis string                `json:"amount_basis"`
	CostRule    string                `json:"cost_rule"`
	Runs        *[]billRunSummaryRead `json:"runs,omitempty"`
	Run         *billRunSummaryRead   `json:"run,omitempty"`
	Rows        *[]billRunRowRead     `json:"rows,omitempty"`
	Next        string                `json:"next,omitzero"`
}

func (s *Server) billRunRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/bill-runs/automation/settings", s.invoiceSettings)
	mux.HandleFunc("GET /api/v1/bill-runs", s.billRunRead(false))
	mux.HandleFunc("GET /api/v1/bill-runs/{period}", s.billRunRead(true))
}

func billRunPrior(period string) string {
	at, err := time.Parse("2006-01", period)
	if err != nil {
		return ""
	}
	return at.AddDate(0, -1, 0).Format("2006-01")
}

var errBillRunUnavailable = errors.New("an approval or its evidence cannot be read")

func billRunEvidenceStale(err error) (bool, error) {
	var failure *commands.Failure
	if errors.As(err, &failure) {
		switch failure.Code {
		case commands.DependencyUnavailable, commands.AuthorityUnavailable, commands.UnsupportedCapability:
			return false, errBillRunUnavailable
		}
	}
	return true, nil
}

func (s *Server) candidateApproval(workspace string, ref closingCandidateRef) (billRunApprovalFact, string, error) {
	if covered, ok := s.coveringApproval(workspace, ref); ok {
		return billRunApprovalFact{state: billRunApprovalApproved}, covered.Approval, nil
	}
	ids := []string{}
	for id, b := range s.financialCharges {
		if b.Workspace == workspace && b.Candidate == ref.id && b.CandidateDigest == ref.digest {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	fact, pending := billRunApprovalFact{state: billRunApprovalNone}, ""
	for _, id := range ids {
		v, b, err := s.financialChargeRecord(workspace, id)
		if err != nil {
			return billRunApprovalFact{}, "", errBillRunUnavailable
		}
		switch v.State {
		case approvals.StatePending:
			if pending == "" {
				pending = id
			}
		case approvals.StateRejected:
			fact.rejected = true
		case approvals.StateApproved:
			_, err := s.checkFinancialChargeEvidence(workspace, id, b)
			stale, err := billRunEvidenceStale(err)
			if err != nil {
				return billRunApprovalFact{}, "", err
			}
			fact.stale = fact.stale || stale
		case approvals.StateSuperseded:
			fact.stale = fact.stale || !v.ApprovedAt.IsZero()
		}
	}
	if pending != "" {
		fact.state = billRunApprovalPending
	}
	return fact, pending, nil
}

func billRunChangedAfterClose(c *billRunClose, target string, current []closingCandidateRef) bool {
	recorded := map[[2]string]bool{}
	for _, customer := range c.Customers {
		if customer.Contract == target {
			for _, candidate := range customer.Candidates {
				recorded[[2]string{candidate.Candidate, candidate.CandidateDigest}] = true
			}
		}
	}
	if len(recorded) != len(current) {
		return true
	}
	for _, ref := range current {
		if !recorded[[2]string{ref.id, ref.digest}] {
			return true
		}
	}
	return false
}

func (s *Server) billRunTargetCandidates(workspace, target, period string) (string, []closingCandidateRef, []closingCandidateRef, error) {
	meta := s.contracts.get(workspace, target)
	if meta == nil {
		return "", nil, nil, nil
	}
	current, stale, err := s.periodCandidates(workspace, target, meta.profile, period)
	return meta.profile, current, stale, err
}

func (s *Server) billRunLateAfterClose(workspace, period string) (bool, error) {
	h := s.closing
	prior := billRunPrior(period)
	c := h.close(workspace, closingCyclePrefix+prior)
	if c == nil || c.State != closingCloseClosed {
		return false, nil
	}
	cycle, err := h.registry.CycleOf(workspace, closingCyclePrefix+prior)
	if err != nil {
		return false, err
	}
	for _, target := range cycle.Targets {
		_, current, _, err := s.billRunTargetCandidates(workspace, target, prior)
		if err != nil {
			return false, err
		}
		if billRunChangedAfterClose(c, target, current) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Server) billRunCustomer(workspace, contract string) string {
	if s.orgs == nil {
		return ""
	}
	revision, err := s.orgs.ContractRevision(workspace, contract, 1)
	if err != nil {
		return ""
	}
	return revision.CustomerID
}

func billRunHeldOf(v closing.ItemView) *billRunHeldRead {
	out := &billRunHeldRead{Stage: v.Stage}
	for index := len(v.History) - 1; index >= 0; index-- {
		if v.History[index].Kind == closing.EventHeld {
			out.Reason = v.History[index].Reason
			break
		}
	}
	return out
}

func (s *Server) billRunRow(workspace string, cycle closing.CycleView, target string, now time.Time) (billRunRowRead, []billRunFigure, int, error) {
	h := s.closing
	row := billRunRowRead{Contract: target, Customer: s.billRunCustomer(workspace, target), Items: []billRunItemRead{}, Candidates: []billRunCandidateRead{}}
	if meta := s.contracts.get(workspace, target); meta != nil {
		row.Name = meta.name
	}
	facts := billRunFacts{}
	for _, st := range cycle.Stages {
		v, err := h.registry.Item(workspace, cycle.Cycle.ID, target, st.Spec.Stage, now)
		if err != nil {
			return billRunRowRead{}, nil, 0, err
		}
		row.Items = append(row.Items, billRunItemRead{Stage: v.Stage, State: v.State, WaiverPending: v.Waiver != nil})
		switch {
		case v.State == closing.ItemHeld && facts.held == nil:
			facts.held = billRunHeldOf(v)
		case v.Stage == closing.StageApprove && v.State == closing.ItemWaived:
			facts.waived = true
		case v.Stage == closing.StageApprove && v.State == closing.ItemOpen:
			facts.approveOpen = true
		case v.Stage == closing.StageIssue && v.State == closing.ItemDone:
			facts.invoiced = true
		}
	}
	profile, current, stale, err := s.billRunTargetCandidates(workspace, target, cycle.Cycle.Period)
	if err != nil {
		return billRunRowRead{}, nil, 0, err
	}
	row.Profile, facts.stale = profile, len(stale) > 0
	live := current
	changed := false
	if c := h.close(workspace, cycle.Cycle.ID); c != nil && c.State == closingCloseClosed {
		changed = billRunChangedAfterClose(c, target, current)
		current = nil
		for _, customer := range c.Customers {
			if customer.Contract != target {
				continue
			}
			for _, ref := range customer.Candidates {
				v, err := s.chargeProducer.candidates.financialCandidate(workspace, ref.Candidate)
				if err != nil || v.Digest != ref.CandidateDigest || v.Envelope.Input.Normalized.Binding.Contract != target || v.Envelope.Input.Normalized.Binding.Period != cycle.Cycle.Period {
					return billRunRowRead{}, nil, 0, errBillRunUnavailable
				}
				current = append(current, closingCandidateRef{id: ref.Candidate, digest: ref.CandidateDigest, view: v})
			}
		}
	}
	figures, pending := []billRunFigure{}, 0
	for _, ref := range live {
		fact, approval, err := s.candidateApproval(workspace, ref)
		if err != nil {
			return billRunRowRead{}, nil, 0, err
		}
		facts.current = append(facts.current, fact)
		if fact.state == billRunApprovalPending {
			pending++
		}
		result, in := ref.view.Envelope.Result, ref.view.Envelope.Input
		cost, costable, err := billRunCandidateCost(ref.view)
		if err != nil {
			return billRunRowRead{}, nil, 0, err
		}
		read := billRunCandidateRead{SelfIssue: s.selfConfiguration(workspace, ref.view), AdjustmentLocked: s.adjustmentPrepared(workspace, ref.view) || s.selfReserved(workspace, ref.view), ID: ref.id, Digest: ref.digest, Total: result.Total, Currency: result.Currency, CostBasis: string(result.CostBasis), Cost: cost,
			ApprovalState: fact.state, Approval: approval, Rejected: fact.rejected}
		if converted := ref.view.Envelope.FXResult; converted != nil && in.FX != nil {
			read.Converted, read.ConvertedCurrency, read.Snapshot = converted.Total, converted.Currency, in.FX.Snapshot
		}
		projected := s.replayERP(ref.view)
		if draft, err := adjustmentDraft(ref.id, projected); err == nil && projected.Digest == ref.digest {
			for _, line := range draft.Lines {
				if line.ID == monthlyDocumentLine {
					continue
				}
				if read.RateBase != nil {
					read.RateBase = nil
					break
				}
				read.RateBase = &adjustmentRateBase{line.Amount, draft.Base.Scale, draft.Base.Mode, line.Charge == "monthly-bundle"}
			}
		}
		row.Candidates = append(row.Candidates, read)
		figures = append(figures, billRunFigure{currency: result.Currency, basis: string(result.CostBasis), charge: result.Total, cost: cost, costable: costable})
	}
	row.Status, row.Blockers = billRunRowStatus(facts)
	row.Held = facts.held
	if h.closed(workspace, cycle.Cycle.ID) {
		figures = nil
		for _, ref := range current {
			cost, ok, err := billRunCandidateCost(ref.view)
			if err != nil {
				return billRunRowRead{}, nil, 0, err
			}
			result := ref.view.Envelope.Result
			figures = append(figures, billRunFigure{currency: result.Currency, basis: string(result.CostBasis), charge: result.Total, cost: cost, costable: ok})
		}
	}
	if changed {
		row.Blockers = append(row.Blockers, blockerChangedAfterClose)
	}
	if row.Charge, row.Margin, err = billRunFigures(figures); err != nil {
		return billRunRowRead{}, nil, 0, err
	}
	if err := s.adjustmentFigures(workspace, cycle.Cycle.Period, &row, current, figures); err != nil {
		return billRunRowRead{}, nil, 0, err
	}
	return row, figures, pending, nil
}

func (s *Server) billRunReadiness(workspace string, cycle closing.CycleView) (bool, string, error) {
	if s.closing.closed(workspace, cycle.Cycle.ID) {
		return false, reasonRunClosed, nil
	}
	_, err := s.billRunSnapshot(workspace, cycle)
	var failure *commands.Failure
	switch {
	case err == nil:
		return true, "", nil
	case errors.As(err, &failure) && failure.Code == commands.PrerequisiteFailed && len(failure.Fields) > 0:
		return false, failure.Fields[0], nil
	}
	return false, "", err
}

func (s *Server) billRunOf(workspace string, cycle closing.CycleView, now time.Time) (billRunSummaryRead, []billRunRowRead, error) {
	h := s.closing
	targets := append([]string(nil), cycle.Targets...)
	sort.Strings(targets)
	out := billRunSummaryRead{Period: cycle.Cycle.Period, Cycle: cycle.Cycle.ID, Customers: len(targets), Counts: map[string]int{}, Blockers: []billRunBlockerRead{},
		Close: closingCloseOf(h, workspace, cycle.Cycle.ID), Dues: []billRunDueRead{}}
	for _, status := range billRunRowStatuses {
		out.Counts[status] = 0
	}
	for _, st := range cycle.Stages {
		out.Dues = append(out.Dues, billRunDueRead{Stage: st.Spec.Stage, OriginalDue: st.OriginalDue, CurrentDue: st.CurrentDue})
	}
	rows, statuses, figures := []billRunRowRead{}, []string{}, [][]billRunFigure{}
	for _, target := range targets {
		row, own, pending, err := s.billRunRow(workspace, cycle, target, now)
		if err != nil {
			return billRunSummaryRead{}, nil, err
		}
		rows, statuses, figures = append(rows, row), append(statuses, row.Status), append(figures, own)
		out.Counts[row.Status]++
		out.ApprovalsPending += pending
	}
	out.Status = billRunRunStatus(true, h.closed(workspace, cycle.Cycle.ID), statuses)
	if len(targets) == 0 {
		out.Blockers = append(out.Blockers, billRunBlockerRead{Code: blockerNoCustomers})
	}
	late, err := s.billRunLateAfterClose(workspace, cycle.Cycle.Period)
	if err != nil {
		return billRunSummaryRead{}, nil, err
	}
	if late {
		out.Blockers = append(out.Blockers, billRunBlockerRead{Code: blockerLateAfterClose, Period: billRunPrior(cycle.Cycle.Period)})
	}
	if out.CloseReady, out.CloseRefusal, err = s.billRunReadiness(workspace, cycle); err != nil {
		return billRunSummaryRead{}, nil, err
	}
	if out.Charge, out.Margin, out.Waived, err = billRunTotals(statuses, figures); err != nil {
		return billRunSummaryRead{}, nil, err
	}
	adjusted := make([][]billRunFigure, len(rows))
	for i, row := range rows {
		adjusted[i] = row.adjustedFigures
		if row.AdjustmentBlocked {
			out.AdjustmentBlocked = true
		}
	}
	if out.AdjustmentBlocked {
		out.Margin = []billRunMargin{}
	} else {
		out.Adjusted, out.Margin, _, err = billRunTotals(statuses, adjusted)
		if err != nil {
			return billRunSummaryRead{}, nil, err
		}
	}
	return out, rows, nil
}

func billRunPageOf(after string, keys []string, size int) (int, int, string, error) {
	start := 0
	if after != "" {
		index := slices.Index(keys, after)
		if index < 0 {
			return 0, 0, "", closing.ErrInvalid
		}
		start = index + 1
	}
	end := min(start+size, len(keys))
	next := ""
	if end < len(keys) {
		next = keys[end-1]
	}
	return start, end, next, nil
}

func (s *Server) billRunList(workspace string, now time.Time, r *http.Request) (billRunReadBody, error) {
	ids, err := s.closing.registry.Cycles(workspace)
	if err != nil {
		return billRunReadBody{}, err
	}
	periods := []string{}
	for _, id := range ids {
		v, err := s.closing.registry.CycleOf(workspace, id)
		if err != nil {
			return billRunReadBody{}, err
		}
		periods = append(periods, v.Cycle.Period)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(periods)))
	start, end, next, err := billRunPageOf(r.URL.Query().Get(closingReadAfter), periods, billRunListPage)
	if err != nil {
		return billRunReadBody{}, err
	}
	runs := []billRunSummaryRead{}
	for _, period := range periods[start:end] {
		v, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
		if err != nil {
			return billRunReadBody{}, err
		}
		summary, _, err := s.billRunOf(workspace, v, now)
		if err != nil {
			return billRunReadBody{}, err
		}
		runs = append(runs, summary)
	}
	return billRunReadBody{Schema: 1, ReadOnly: true, AmountBasis: billRunAmountRule, CostRule: billRunCostRule, Runs: &runs, Next: next}, nil
}

func (s *Server) billRunDetail(workspace string, now time.Time, r *http.Request) (billRunReadBody, error) {
	period := r.PathValue("period")
	if !closingPeriodForm.MatchString(period) {
		return billRunReadBody{}, closing.ErrNotFound
	}
	v, err := s.closing.registry.CycleOf(workspace, closingCyclePrefix+period)
	if err != nil {
		return billRunReadBody{}, err
	}
	summary, rows, err := s.billRunOf(workspace, v, now)
	if err != nil {
		return billRunReadBody{}, err
	}
	keys := []string{}
	for _, row := range rows {
		keys = append(keys, row.Contract)
	}
	start, end, next, err := billRunPageOf(r.URL.Query().Get(closingReadAfter), keys, billRunRowPage)
	if err != nil {
		return billRunReadBody{}, err
	}
	page := rows[start:end]
	return billRunReadBody{Schema: 1, ReadOnly: true, AmountBasis: billRunAmountRule, CostRule: billRunCostRule, Run: &summary, Rows: &page, Next: next}, nil
}

func (s *Server) billRunRead(detail bool) http.HandlerFunc {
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
		if !closingQueryAllowed(r) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.closingUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		now := s.clock().UTC().Round(0)
		var body billRunReadBody
		var err error
		if detail {
			body, err = s.billRunDetail(answer.Workspace(), now, r)
		} else {
			body, err = s.billRunList(answer.Workspace(), now, r)
		}
		switch {
		case errors.Is(err, closing.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, closing.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}
