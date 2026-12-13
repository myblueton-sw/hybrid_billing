package server

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

const (
	sharedPoolReadPage       = 100
	sharedPoolReadAfter      = "after"
	sharedPoolReadVersion    = "version"
	sharedPoolReadRun        = "run"
	sharedPoolReady          = "ready"
	sharedPoolInReview       = "review"
	sharedPoolNotReady       = "not_ready"
	sharedPoolWithdrawnCalc  = "withdrawn"
	sharedPoolAwaiting       = "awaiting_approval"
	sharedPoolSimulationOnly = "simulation_only"
	sharedPoolZero           = "0"
)

var sharedPoolReadRights = []gate.Action{sharedPoolRight}

type sharedPoolCalculationRead struct {
	State   string   `json:"state"`
	Reasons []string `json:"reasons"`
}

type sharedPoolConservationRead struct {
	Currency    string            `json:"currency"`
	Total       string            `json:"total"`
	Allocated   string            `json:"allocated"`
	Unallocated string            `json:"unallocated"`
	Balanced    bool              `json:"balanced"`
	ByBearer    map[string]string `json:"by_bearer"`
}

type sharedPoolRunRow struct {
	ID           string                      `json:"id"`
	Purpose      string                      `json:"purpose"`
	State        string                      `json:"state"`
	WasPublished bool                        `json:"was_published"`
	Calculation  sharedPoolCalculationRead   `json:"calculation"`
	Conservation *sharedPoolConservationRead `json:"conservation"`
}

type sharedPoolVersionRow struct {
	Version     int       `json:"version"`
	Currency    string    `json:"currency"`
	PeriodStart time.Time `json:"period_start"`
	PeriodEnd   time.Time `json:"period_end"`
	Total       string    `json:"total"`
	Algorithm   string    `json:"algorithm"`
	Opener      string    `json:"opener"`
	Approver    string    `json:"approver,omitzero"`
	Approval    string    `json:"approval"`
}

type sharedPoolChargebackRead struct {
	Version      int                         `json:"version"`
	Run          string                      `json:"run"`
	PeriodStart  time.Time                   `json:"period_start"`
	PeriodEnd    time.Time                   `json:"period_end"`
	Conservation *sharedPoolConservationRead `json:"conservation"`
}

type sharedPoolSummaryRead struct {
	ID          string                     `json:"id"`
	Latest      sharedPoolVersionRow       `json:"latest"`
	Versions    int                        `json:"versions"`
	Runs        []sharedPoolRunRow         `json:"runs"`
	Chargebacks []sharedPoolChargebackRead `json:"chargebacks"`
}

type sharedPoolStepRead struct {
	Kind           string `json:"kind"`
	Amount         string `json:"amount"`
	Denominator    string `json:"denominator,omitzero"`
	Capacity       string `json:"capacity,omitzero"`
	ResidualBearer string `json:"residual_bearer,omitzero"`
	Key            string `json:"key,omitzero"`
}

type sharedPoolVersionRead struct {
	sharedPoolVersionRow
	Quantum        string               `json:"quantum"`
	Denominator    string               `json:"denominator,omitzero"`
	Capacity       string               `json:"capacity,omitzero"`
	ResidualBearer string               `json:"residual_bearer,omitzero"`
	Steps          []sharedPoolStepRead `json:"steps"`
	Runs           []sharedPoolRunRow   `json:"runs"`
}

type sharedPoolSettlementRead struct {
	Step      string `json:"step,omitzero"`
	Bearer    string `json:"bearer"`
	Reference string `json:"reference"`
	Deviation bool   `json:"deviation"`
	Proposer  string `json:"proposer"`
	Approver  string `json:"approver,omitzero"`
}

type sharedPoolRunRef struct {
	Version int    `json:"version"`
	Run     string `json:"run"`
}

type sharedPoolStepViewRead struct {
	Kind           string `json:"kind"`
	Amount         string `json:"amount"`
	Declared       int    `json:"declared"`
	Staged         int    `json:"staged"`
	WeightSum      string `json:"weight_sum,omitzero"`
	Denominator    string `json:"denominator,omitzero"`
	Residual       string `json:"residual,omitzero"`
	ResidualReason string `json:"residual_reason,omitzero"`
}

type sharedPoolShareRead struct {
	Step     string `json:"step,omitzero"`
	Target   string `json:"target"`
	Bearer   string `json:"bearer"`
	Weight   string `json:"weight"`
	Amount   string `json:"amount"`
	Residual bool   `json:"residual"`
}

type sharedPoolTotalRead struct {
	Target string `json:"target"`
	Bearer string `json:"bearer"`
	Amount string `json:"amount"`
}

type sharedPoolDifferenceRead struct {
	Target     string `json:"target"`
	Amount     string `json:"amount"`
	Current    string `json:"current"`
	Difference string `json:"difference"`
}

type sharedPoolUseRead struct {
	Target       string    `json:"target"`
	ConsumerKind string    `json:"consumer_kind"`
	ConsumerID   string    `json:"consumer_id"`
	Sequence     uint64    `json:"sequence"`
	Actor        string    `json:"actor"`
	Taken        time.Time `json:"taken"`
}

type sharedPoolReviewRead struct {
	Reviewer    string                     `json:"reviewer,omitzero"`
	Digest      string                     `json:"digest"`
	Current     *sharedPoolRunRef          `json:"current_chargeback"`
	Differences []sharedPoolDifferenceRead `json:"differences"`
}

type sharedPoolRunRead struct {
	sharedPoolRunRow
	Algorithm      string                     `json:"algorithm"`
	Declared       int                        `json:"declared"`
	Staged         int                        `json:"staged"`
	Targets        int                        `json:"targets"`
	NotKnown       int                        `json:"not_known"`
	Hold           string                     `json:"hold,omitzero"`
	HoldStep       string                     `json:"hold_step,omitzero"`
	WeightSum      string                     `json:"weight_sum,omitzero"`
	Denominator    string                     `json:"denominator,omitzero"`
	Starter        string                     `json:"starter"`
	Started        time.Time                  `json:"started"`
	Changed        time.Time                  `json:"changed"`
	Steps          []sharedPoolStepViewRead   `json:"steps"`
	Pending        *sharedPoolSettlementRead  `json:"pending_settlement"`
	Settled        []sharedPoolSettlementRead `json:"settled"`
	Review         *sharedPoolReviewRead      `json:"review"`
	Approver       string                     `json:"publisher,omitzero"`
	Digest         string                     `json:"digest,omitzero"`
	Supersedes     *sharedPoolRunRef          `json:"supersedes"`
	SupersededBy   *sharedPoolRunRef          `json:"superseded_by"`
	WithdrawReason string                     `json:"withdraw_reason,omitzero"`
	Withdrawer     string                     `json:"withdrawer,omitzero"`
	Residual       string                     `json:"residual,omitzero"`
	ResidualReason string                     `json:"residual_reason,omitzero"`
	Shares         []sharedPoolShareRead      `json:"shares"`
	Totals         []sharedPoolTotalRead      `json:"totals"`
	Uses           []sharedPoolUseRead        `json:"uses"`
}

type sharedPoolDetailRead struct {
	ID       string                 `json:"id"`
	Versions []sharedPoolVersionRow `json:"versions"`
	Version  sharedPoolVersionRead  `json:"version"`
	Run      *sharedPoolRunRead     `json:"run"`
}

type sharedPoolReadBody struct {
	Schema   int                      `json:"schema"`
	ReadOnly bool                     `json:"read_only"`
	Pools    *[]sharedPoolSummaryRead `json:"pools,omitempty"`
	Pool     *sharedPoolDetailRead    `json:"pool,omitempty"`
	Next     string                   `json:"next,omitzero"`
}

func (s *Server) sharedPoolRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/shared-pools", s.sharedPoolRead(sharedPoolList, sharedPoolReadAfter))
	mux.HandleFunc("GET /api/v1/shared-pools/{id}", s.sharedPoolRead(sharedPoolDetail, sharedPoolReadVersion, sharedPoolReadRun))
}

type sharedPoolReader func(h *sharedPoolHost, workspace string, r *http.Request) (sharedPoolReadBody, error)

func sharedPoolIDs(h *sharedPoolHost, workspace string) []string {
	ids := []string{}
	for id := range h.pools[workspace] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func sharedPoolRuns(h *sharedPoolHost, workspace, id string, number int) ([]sharedpool.RunRow, error) {
	out := []sharedpool.RunRow{}
	after := ""
	for {
		page, err := h.registry.Runs(workspace, id, number, after, sharedPoolLimits.Page)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < sharedPoolLimits.Page {
			return out, nil
		}
		after = page[len(page)-1].ID
	}
}

func sharedPoolVersionRows(h *sharedPoolHost, workspace, id string) ([]sharedPoolVersionRow, error) {
	rows, err := h.registry.Versions(workspace, id, 0, sharedPoolLimits.Page)
	if err != nil {
		return nil, err
	}
	out := []sharedPoolVersionRow{}
	for _, row := range rows {
		spec, err := h.registry.Pool(workspace, id, row.Version)
		if err != nil {
			return nil, err
		}
		approval := sharedPoolAwaiting
		switch {
		case row.Approver != "":
			approval = sharedPoolApproved
		case len(spec.Steps) > 0:
			approval = sharedPoolSimulationOnly
		}
		out = append(out, sharedPoolVersionRow{Version: row.Version, Currency: row.Currency, PeriodStart: row.PeriodStart, PeriodEnd: row.PeriodEnd, Total: spec.Amount,
			Algorithm: row.Algorithm, Opener: row.Opener, Approver: row.Approver, Approval: approval})
	}
	return out, nil
}

func sharedPoolCalculation(view sharedpool.RunView) sharedPoolCalculationRead {
	reasons := []string{}
	switch view.State {
	case sharedpool.Published:
		return sharedPoolCalculationRead{State: sharedPoolReady, Reasons: reasons}
	case sharedpool.Withdrawn:
		return sharedPoolCalculationRead{State: sharedPoolWithdrawnCalc, Reasons: []string{string(view.WithdrawReason)}}
	case sharedpool.Staging:
		if view.Staged < view.Declared {
			reasons = append(reasons, "chunks_missing")
		} else {
			reasons = append(reasons, "seal_pending")
		}
	case sharedpool.Held:
		reasons = append(reasons, view.Hold)
		if view.Pending != nil {
			reasons = append(reasons, "settlement_pending")
		}
	case sharedpool.Sealed:
		if view.Purpose == sharedpool.Chargeback {
			if view.Review.Digest == "" {
				return sharedPoolCalculationRead{State: sharedPoolInReview, Reasons: []string{"review_pending"}}
			}
			return sharedPoolCalculationRead{State: sharedPoolInReview, Reasons: []string{"publication_pending"}}
		}
		reasons = append(reasons, "publication_pending")
	}
	return sharedPoolCalculationRead{State: sharedPoolNotReady, Reasons: reasons}
}

func sharedPoolShares(h *sharedPoolHost, workspace, id string, number int, view sharedpool.RunView) ([]sharedpool.Share, *sharedpool.ReviewPage, error) {
	if !view.WasPublished && !(view.State == sharedpool.Sealed && view.Purpose == sharedpool.Chargeback) {
		return nil, nil, nil
	}
	out := []sharedpool.Share{}
	var review *sharedpool.ReviewPage
	after := ""
	for {
		var items []sharedpool.Share
		var more bool
		if view.WasPublished {
			page, err := h.registry.Shares(workspace, id, number, view.ID, after, sharedPoolLimits.Page)
			if err != nil {
				return nil, nil, err
			}
			items, more = page.Items, page.More
		} else {
			page, err := h.registry.ReviewView(workspace, id, number, view.ID, after, sharedPoolLimits.Page)
			if err != nil {
				return nil, nil, err
			}
			items, more = page.Items, page.More
			if review == nil {
				review = &page
			}
		}
		out = append(out, items...)
		if !more || len(items) == 0 {
			return out, review, nil
		}
		after = items[len(items)-1].Key()
	}
}

func sharedPoolSum(a, b string) (string, error) { return candidateAmountAdd(sharedPoolProfile(), a, b) }

func sharedPoolConservation(currency, total string, shares []sharedpool.Share) (*sharedPoolConservationRead, error) {
	if shares == nil {
		return nil, nil
	}
	allocated, unallocated := sharedPoolZero, sharedPoolZero
	byBearer := map[string]string{}
	var err error
	for _, share := range shares {
		if share.Residual {
			unallocated, err = sharedPoolSum(unallocated, share.Amount)
		} else {
			allocated, err = sharedPoolSum(allocated, share.Amount)
		}
		if err != nil {
			return nil, err
		}
		before, found := byBearer[string(share.Bearer)]
		if !found {
			before = sharedPoolZero
		}
		if byBearer[string(share.Bearer)], err = sharedPoolSum(before, share.Amount); err != nil {
			return nil, err
		}
	}
	whole, err := sharedPoolSum(allocated, unallocated)
	if err != nil {
		return nil, err
	}
	canonical, err := sharedPoolSum(total, sharedPoolZero)
	if err != nil {
		return nil, err
	}
	return &sharedPoolConservationRead{Currency: currency, Total: total, Allocated: allocated, Unallocated: unallocated, Balanced: whole == canonical, ByBearer: byBearer}, nil
}

func sharedPoolRowOf(h *sharedPoolHost, workspace, id string, version sharedPoolVersionRow, view sharedpool.RunView, amounts bool) (sharedPoolRunRow, []sharedpool.Share, *sharedpool.ReviewPage, error) {
	row := sharedPoolRunRow{ID: view.ID, Purpose: string(view.Purpose), State: string(view.State), WasPublished: view.WasPublished, Calculation: sharedPoolCalculation(view)}
	if !amounts {
		return row, nil, nil, nil
	}
	shares, review, err := sharedPoolShares(h, workspace, id, version.Version, view)
	if err != nil {
		return row, nil, nil, err
	}
	row.Conservation, err = sharedPoolConservation(version.Currency, version.Total, shares)
	return row, shares, review, err
}

func sharedPoolRunRows(h *sharedPoolHost, workspace, id string, version sharedPoolVersionRow, amounts bool) ([]sharedPoolRunRow, error) {
	runs, err := sharedPoolRuns(h, workspace, id, version.Version)
	if err != nil {
		return nil, err
	}
	out := []sharedPoolRunRow{}
	for _, one := range runs {
		view, err := h.registry.Run(workspace, id, version.Version, one.ID)
		if err != nil {
			return nil, err
		}
		row, _, _, err := sharedPoolRowOf(h, workspace, id, version, view, amounts)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func sharedPoolChargebacks(h *sharedPoolHost, workspace, id string, versions []sharedPoolVersionRow) ([]sharedPoolChargebackRead, error) {
	out := []sharedPoolChargebackRead{}
	for _, version := range versions {
		runs, err := sharedPoolRuns(h, workspace, id, version.Version)
		if err != nil {
			return nil, err
		}
		for _, one := range runs {
			if one.Purpose != sharedpool.Chargeback || one.State != sharedpool.Published {
				continue
			}
			view, err := h.registry.Run(workspace, id, version.Version, one.ID)
			if err != nil {
				return nil, err
			}
			row, _, _, err := sharedPoolRowOf(h, workspace, id, version, view, true)
			if err != nil {
				return nil, err
			}
			out = append(out, sharedPoolChargebackRead{Version: version.Version, Run: one.ID, PeriodStart: version.PeriodStart, PeriodEnd: version.PeriodEnd, Conservation: row.Conservation})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].PeriodStart.Before(out[b].PeriodStart) })
	return out, nil
}

func sharedPoolList(h *sharedPoolHost, workspace string, r *http.Request) (sharedPoolReadBody, error) {
	ids := sharedPoolIDs(h, workspace)
	start := 0
	if after := r.URL.Query().Get(sharedPoolReadAfter); after != "" {
		start = sort.SearchStrings(ids, after)
		if start == len(ids) || ids[start] != after {
			return sharedPoolReadBody{}, sharedpool.ErrInvalid
		}
		start++
	}
	end := min(start+sharedPoolReadPage, len(ids))
	next := ""
	if end < len(ids) {
		next = ids[end-1]
	}
	out := []sharedPoolSummaryRead{}
	for _, id := range ids[start:end] {
		versions, err := sharedPoolVersionRows(h, workspace, id)
		if err != nil {
			return sharedPoolReadBody{}, err
		}
		if len(versions) == 0 {
			continue
		}
		latest := versions[len(versions)-1]
		runs, err := sharedPoolRunRows(h, workspace, id, latest, false)
		if err != nil {
			return sharedPoolReadBody{}, err
		}
		chargebacks, err := sharedPoolChargebacks(h, workspace, id, versions)
		if err != nil {
			return sharedPoolReadBody{}, err
		}
		out = append(out, sharedPoolSummaryRead{ID: id, Latest: latest, Versions: len(versions), Runs: runs, Chargebacks: chargebacks})
	}
	return sharedPoolReadBody{Schema: 1, ReadOnly: true, Pools: &out, Next: next}, nil
}

func sharedPoolVersionOf(h *sharedPoolHost, workspace, id string, row sharedPoolVersionRow) (sharedPoolVersionRead, error) {
	spec, err := h.registry.Pool(workspace, id, row.Version)
	if err != nil {
		return sharedPoolVersionRead{}, err
	}
	out := sharedPoolVersionRead{sharedPoolVersionRow: row, Quantum: spec.Quantum, Denominator: string(spec.Denominator), Capacity: spec.Capacity, ResidualBearer: string(spec.ResidualBearer),
		Steps: []sharedPoolStepRead{}}
	for _, step := range spec.Steps {
		out.Steps = append(out.Steps, sharedPoolStepRead{Kind: string(step.Kind), Amount: step.Amount, Denominator: string(step.Denominator), Capacity: step.Capacity,
			ResidualBearer: string(step.ResidualBearer), Key: string(step.Key)})
	}
	if out.Runs, err = sharedPoolRunRows(h, workspace, id, row, true); err != nil {
		return sharedPoolVersionRead{}, err
	}
	return out, nil
}

func sharedPoolSettlementOf(a sharedpool.Alternative) sharedPoolSettlementRead {
	return sharedPoolSettlementRead{Step: string(a.Step), Bearer: string(a.Bearer), Reference: a.Reference, Deviation: a.Deviation, Proposer: a.Proposer, Approver: a.Approver}
}

func sharedPoolRefOf(ref sharedpool.RunRef) *sharedPoolRunRef {
	if ref == (sharedpool.RunRef{}) {
		return nil
	}
	return &sharedPoolRunRef{Version: ref.Version, Run: ref.Run}
}

func sharedPoolRunOf(h *sharedPoolHost, workspace, id string, version sharedPoolVersionRow, runID string) (*sharedPoolRunRead, error) {
	view, err := h.registry.Run(workspace, id, version.Version, runID)
	if err != nil {
		return nil, err
	}
	row, shares, review, err := sharedPoolRowOf(h, workspace, id, version, view, true)
	if err != nil {
		return nil, err
	}
	out := &sharedPoolRunRead{sharedPoolRunRow: row, Algorithm: view.Algorithm, Declared: view.Declared, Staged: view.Staged, Targets: view.Targets, NotKnown: view.NotKnown, Hold: view.Hold,
		HoldStep: string(view.HoldStep), WeightSum: view.WeightSum, Denominator: view.Denominator, Starter: view.Starter, Started: view.Started, Changed: view.Changed,
		Steps: []sharedPoolStepViewRead{}, Settled: []sharedPoolSettlementRead{}, Approver: view.Approval.Approver, Digest: view.Digest, Supersedes: sharedPoolRefOf(view.Approval.Supersedes),
		SupersededBy: sharedPoolRefOf(view.SupersededBy), WithdrawReason: string(view.WithdrawReason), Withdrawer: view.Withdrawer, Residual: view.Residual, ResidualReason: view.ResidualReason,
		Shares: []sharedPoolShareRead{}, Totals: []sharedPoolTotalRead{}, Uses: []sharedPoolUseRead{}}
	for _, step := range view.Steps {
		out.Steps = append(out.Steps, sharedPoolStepViewRead{Kind: string(step.Kind), Amount: step.Amount, Declared: step.Declared, Staged: step.Staged, WeightSum: step.WeightSum,
			Denominator: step.Denominator, Residual: step.Residual, ResidualReason: step.ResidualReason})
	}
	if view.Pending != nil {
		pending := sharedPoolSettlementOf(*view.Pending)
		out.Pending = &pending
	}
	for _, settled := range view.Settled {
		out.Settled = append(out.Settled, sharedPoolSettlementOf(settled))
	}
	if review != nil {
		out.Review = &sharedPoolReviewRead{Reviewer: review.Review.Reviewer, Digest: review.Digest, Current: sharedPoolRefOf(review.Current), Differences: []sharedPoolDifferenceRead{}}
		for _, d := range review.Differences {
			out.Review.Differences = append(out.Review.Differences, sharedPoolDifferenceRead{Target: d.Target, Amount: d.Amount, Current: d.Current, Difference: d.Difference})
		}
	} else if view.Review.Digest != "" {
		out.Review = &sharedPoolReviewRead{Reviewer: view.Review.Reviewer, Digest: view.Review.Digest, Differences: []sharedPoolDifferenceRead{}}
	}
	for _, share := range shares {
		out.Shares = append(out.Shares, sharedPoolShareRead{Step: string(share.Step), Target: share.Target, Bearer: string(share.Bearer), Weight: share.Weight, Amount: share.Amount, Residual: share.Residual})
	}
	if !view.WasPublished {
		return out, nil
	}
	after := ""
	for {
		page, err := h.registry.Totals(workspace, id, version.Version, runID, after, sharedPoolLimits.Page)
		if err != nil {
			return nil, err
		}
		for _, total := range page.Items {
			out.Totals = append(out.Totals, sharedPoolTotalRead{Target: total.Target, Bearer: string(total.Bearer), Amount: total.Amount})
		}
		if !page.More || len(page.Items) == 0 {
			break
		}
		after = page.Items[len(page.Items)-1].Target
	}
	uses, err := h.registry.Uses(workspace, id, version.Version, runID)
	if err != nil {
		return nil, err
	}
	for _, u := range uses {
		out.Uses = append(out.Uses, sharedPoolUseRead{Target: u.Target, ConsumerKind: string(u.Consumer.Kind), ConsumerID: u.Consumer.ID, Sequence: u.Sequence, Actor: u.Actor, Taken: u.Taken})
	}
	return out, nil
}

func sharedPoolDetail(h *sharedPoolHost, workspace string, r *http.Request) (sharedPoolReadBody, error) {
	id := r.PathValue("id")
	if !closingID(id) || !h.pools[workspace][id] {
		return sharedPoolReadBody{}, sharedpool.ErrNotFound
	}
	versions, err := sharedPoolVersionRows(h, workspace, id)
	if err != nil {
		return sharedPoolReadBody{}, err
	}
	if len(versions) == 0 {
		return sharedPoolReadBody{}, sharedpool.ErrNotFound
	}
	chosen := versions[len(versions)-1]
	if text := r.URL.Query().Get(sharedPoolReadVersion); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || strconv.Itoa(parsed) != text {
			return sharedPoolReadBody{}, sharedpool.ErrInvalid
		}
		index := sort.Search(len(versions), func(i int) bool { return versions[i].Version >= parsed })
		if index == len(versions) || versions[index].Version != parsed {
			return sharedPoolReadBody{}, sharedpool.ErrNotFound
		}
		chosen = versions[index]
	}
	version, err := sharedPoolVersionOf(h, workspace, id, chosen)
	if err != nil {
		return sharedPoolReadBody{}, err
	}
	runID := r.URL.Query().Get(sharedPoolReadRun)
	if runID != "" && !closingID(runID) {
		return sharedPoolReadBody{}, sharedpool.ErrInvalid
	}
	if runID == "" {
		for _, row := range version.Runs {
			if row.Purpose == string(sharedpool.Chargeback) && row.State == string(sharedpool.Published) {
				runID = row.ID
			}
		}
	}
	body := sharedPoolDetailRead{ID: id, Versions: versions, Version: version}
	if runID != "" {
		if body.Run, err = sharedPoolRunOf(h, workspace, id, chosen, runID); err != nil {
			return sharedPoolReadBody{}, err
		}
	}
	return sharedPoolReadBody{Schema: 1, ReadOnly: true, Pool: &body}, nil
}

func sharedPoolQueryAllowed(r *http.Request, allowed ...string) bool {
	for name, values := range r.URL.Query() {
		known := false
		for _, one := range allowed {
			known = known || name == one
		}
		if !known || len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

func (s *Server) sharedPoolRead(read sharedPoolReader, query ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request := r.Header.Get("X-Request-Id")
		s.domain.RLock()
		defer s.domain.RUnlock()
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
		if code := s.sharedPoolReadAllowed(answer); code != "" {
			failCode(w, code, request)
			return
		}
		if !sharedPoolQueryAllowed(r, query...) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.sharedPoolUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body, err := read(s.sharedPools, answer.Workspace(), r)
		switch {
		case errors.Is(err, sharedpool.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, sharedpool.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func (s *Server) sharedPoolReadAllowed(answer gate.Answer) commands.Code {
	code := commands.PermissionDenied
	for _, action := range sharedPoolReadRights {
		decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: action, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
		if decision.Allowed {
			return ""
		}
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
	}
	return code
}
