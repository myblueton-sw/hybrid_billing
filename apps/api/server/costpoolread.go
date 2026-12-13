package server

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/costpool"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	costPoolReadPage     = 100
	costPoolReadAfter    = "after"
	costPoolReadVersion  = "version"
	costPoolNotReady     = "not_ready"
	costPoolReady        = "ready"
	costPoolWithdrawnCal = "withdrawn"
	costPoolZero         = "0"
)

var costPoolReadRights = []gate.Action{costPoolRight}

type costPoolStandingRead struct {
	Result  string   `json:"result"`
	Reasons []string `json:"reasons"`
}

type costPoolRowRead struct {
	Version     int                  `json:"version"`
	PeriodStart time.Time            `json:"period_start"`
	PeriodEnd   time.Time            `json:"period_end"`
	State       string               `json:"state"`
	Superseded  bool                 `json:"superseded"`
	Standing    costPoolStandingRead `json:"standing"`
	Calculation string               `json:"calculation"`
}

type costPoolSummaryRead struct {
	ID           string            `json:"id"`
	Versions     []costPoolRowRead `json:"versions"`
	Latest       int               `json:"latest"`
	Currency     string            `json:"currency"`
	Owner        string            `json:"owner"`
	Calculation  string            `json:"calculation"`
	Total        *string           `json:"total"`
	Idle         *string           `json:"idle"`
	Unattributed *string           `json:"unattributed"`
	Current      *costPoolAmounts  `json:"current_approved"`
}

type costPoolAmounts struct {
	Version      int       `json:"version"`
	PeriodStart  time.Time `json:"period_start"`
	PeriodEnd    time.Time `json:"period_end"`
	Total        string    `json:"total"`
	Idle         string    `json:"idle"`
	Unattributed string    `json:"unattributed"`
}

type costPoolApprovalRead struct {
	Approver    string    `json:"approver"`
	Reference   string    `json:"reference"`
	Artifact    string    `json:"artifact"`
	Digest      string    `json:"digest"`
	RetainUntil time.Time `json:"retain_until"`
	FinalDays   int       `json:"final_days"`
	Attestation string    `json:"attestation"`
}

type costPoolBlockersRead struct {
	Summed                 int    `json:"summed"`
	WithoutAmount          int    `json:"without_amount"`
	AssetsWithoutComponent int    `json:"assets_without_component"`
	BasisSet               bool   `json:"basis_set"`
	NamedSuperseded        bool   `json:"named_superseded"`
	Multiple               string `json:"multiple"`
	OverlappingTotal       int    `json:"overlapping_total"`
	Overlapping            []int  `json:"overlapping"`
	PowerScopeMissing      bool   `json:"power_scope_missing"`
	Uncited                bool   `json:"asset_not_cited"`
}

type costPoolCalculationRead struct {
	State    string                `json:"state"`
	Reasons  []string              `json:"reasons"`
	Blockers *costPoolBlockersRead `json:"blockers"`
}

type costPoolAssetRead struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Method      string `json:"method"`
	Acquisition string `json:"acquisition,omitzero"`
}

type costPoolBasisRead struct {
	ID            string                `json:"id"`
	Measure       string                `json:"measure"`
	Capacity      string                `json:"capacity,omitzero"`
	Targets       []costpool.Target     `json:"targets"`
	WithoutWeight int                   `json:"without_weight"`
	Held          string                `json:"held,omitzero"`
	Provenance    []costpool.Provenance `json:"provenance"`
}

type costPoolFiguresRead struct {
	Total            string            `json:"total"`
	ByKind           map[string]string `json:"by_kind"`
	PoolLevel        *string           `json:"pool_level"`
	ByGrade          map[string]string `json:"by_grade"`
	ByBearer         map[string]string `json:"by_bearer"`
	Idle             string            `json:"idle"`
	Unattributed     string            `json:"unattributed"`
	Rounding         string            `json:"rounding"`
	Residual         string            `json:"residual"`
	ResidualTarget   string            `json:"residual_target"`
	AssetSums        int               `json:"asset_sums"`
	IncludedKnown    int               `json:"included_known"`
	IncludedNotKnown int               `json:"included_not_known"`
	PricesStated     int               `json:"prices_stated"`
	PricesNotStated  int               `json:"prices_not_stated"`
}

type costPoolShareRead struct {
	Target string `json:"target"`
	Bearer string `json:"bearer"`
	Weight string `json:"weight"`
	Idle   bool   `json:"idle"`
	Amount string `json:"amount"`
	Direct string `json:"direct,omitzero"`
}

type costPoolAssetSumRead struct {
	Asset string `json:"asset"`
	Sum   string `json:"sum"`
}

type costPoolUseRead struct {
	Target       string    `json:"target"`
	ConsumerKind string    `json:"consumer_kind"`
	ConsumerID   string    `json:"consumer_id"`
	Sequence     uint64    `json:"sequence"`
	Actor        string    `json:"actor"`
	Taken        time.Time `json:"taken"`
}

type costPoolVersionRead struct {
	Version        int                     `json:"version"`
	Currency       string                  `json:"currency"`
	PeriodStart    time.Time               `json:"period_start"`
	PeriodEnd      time.Time               `json:"period_end"`
	Owner          string                  `json:"owner"`
	Quantum        string                  `json:"quantum"`
	Supersedes     int                     `json:"supersedes,omitzero"`
	Covers         []costpool.Cover        `json:"covers"`
	State          string                  `json:"state"`
	Standing       costPoolStandingRead    `json:"standing"`
	Superseded     bool                    `json:"superseded"`
	SupersededBy   int                     `json:"superseded_by,omitzero"`
	Opener         string                  `json:"opener"`
	Writers        []string                `json:"writers"`
	OpenedAt       time.Time               `json:"opened_at"`
	ChangedAt      time.Time               `json:"changed_at"`
	WithdrawnBy    string                  `json:"withdrawn_by,omitzero"`
	WithdrawReason string                  `json:"withdraw_reason,omitzero"`
	Approval       *costPoolApprovalRead   `json:"approval"`
	Calculation    costPoolCalculationRead `json:"calculation"`
	Assets         []costPoolAssetRead     `json:"assets"`
	Components     []costpool.Component    `json:"components"`
	Basis          *costPoolBasisRead      `json:"basis"`
	Figures        *costPoolFiguresRead    `json:"figures"`
	Shares         []costPoolShareRead     `json:"shares"`
	AssetSums      []costPoolAssetSumRead  `json:"asset_sums"`
	Uses           []costPoolUseRead       `json:"uses"`
}

type costPoolRevisionRead struct {
	Number       int              `json:"number"`
	State        string           `json:"state"`
	Kind         string           `json:"kind"`
	Cap          string           `json:"cap"`
	Evidence     string           `json:"evidence"`
	Author       string           `json:"author"`
	Approver     string           `json:"approver,omitzero"`
	RegisteredAt time.Time        `json:"registered_at"`
	ChangedAt    time.Time        `json:"changed_at"`
	Entries      []costpool.Entry `json:"entries"`
}

type costPoolRegisteredRead struct {
	ID        string                `json:"id"`
	External  string                `json:"external"`
	Method    string                `json:"method"`
	Currency  string                `json:"currency"`
	Revisions int                   `json:"revisions"`
	Used      int                   `json:"used"`
	Approved  *costPoolRevisionRead `json:"approved"`
	Pending   *costPoolRevisionRead `json:"pending"`
}

type costPoolDetailRead struct {
	ID         string                   `json:"id"`
	Versions   []costPoolRowRead        `json:"versions"`
	Version    costPoolVersionRead      `json:"version"`
	Registered []costPoolRegisteredRead `json:"registered_assets"`
}

type costPoolReadBody struct {
	Schema   int                    `json:"schema"`
	ReadOnly bool                   `json:"read_only"`
	Pools    *[]costPoolSummaryRead `json:"pools,omitempty"`
	Pool     *costPoolDetailRead    `json:"pool,omitempty"`
	Next     string                 `json:"next,omitzero"`
}

func (s *Server) costPoolRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/cost-pools", s.costPoolRead(costPoolList, costPoolReadAfter))
	mux.HandleFunc("GET /api/v1/cost-pools/{id}", s.costPoolRead(costPoolDetail, costPoolReadVersion))
}

type costPoolReader func(h *costPoolHost, workspace string, r *http.Request) (costPoolReadBody, error)

func costPoolStanding(state costpool.State, superseded bool) costPoolStandingRead {
	switch {
	case state == costpool.Withdrawn:
		return costPoolStandingRead{Result: costpool.NotCurrent, Reasons: []string{costpool.IsWithdrawn}}
	case state != costpool.ApprovalRecorded:
		return costPoolStandingRead{Result: costpool.NotCurrent, Reasons: []string{costpool.NoApprovalRecorded}}
	case superseded:
		return costPoolStandingRead{Result: costpool.NotCurrent, Reasons: []string{costpool.IsSuperseded}}
	}
	return costPoolStandingRead{Result: costpool.Current, Reasons: []string{}}
}

func costPoolCalculation(state costpool.State) string {
	switch state {
	case costpool.ApprovalRecorded:
		return costPoolReady
	case costpool.Withdrawn:
		return costPoolWithdrawnCal
	}
	return costPoolNotReady
}

func costPoolRows(h *costPoolHost, workspace, id string) ([]costPoolRowRead, error) {
	rows, err := h.registry.Versions(workspace, id, 0, costPoolLimits.Page)
	if err != nil {
		return nil, err
	}
	out := []costPoolRowRead{}
	for _, row := range rows {
		out = append(out, costPoolRowRead{Version: row.Version, PeriodStart: row.PeriodStart, PeriodEnd: row.PeriodEnd, State: string(row.State), Superseded: row.Superseded,
			Standing: costPoolStanding(row.State, row.Superseded), Calculation: costPoolCalculation(row.State)})
	}
	return out, nil
}

func costPoolIdle(f *costpool.Figures) string {
	if f.HasIdle {
		return f.Idle
	}
	return costPoolZero
}

func costPoolUnattributed(f *costpool.Figures) string {
	if amount, ok := f.ByBearer[costpool.Unattributed]; ok {
		return amount
	}
	return costPoolZero
}

func costPoolIDs(h *costPoolHost, workspace string) []string {
	ids := []string{}
	for id := range h.pools[workspace] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func costPoolPage(r *http.Request, keys []string) (int, int, string, error) {
	start := 0
	if after := r.URL.Query().Get(costPoolReadAfter); after != "" {
		start = sort.SearchStrings(keys, after)
		if start == len(keys) || keys[start] != after {
			return 0, 0, "", costpool.ErrInvalid
		}
		start++
	}
	end := min(start+costPoolReadPage, len(keys))
	next := ""
	if end < len(keys) {
		next = keys[end-1]
	}
	return start, end, next, nil
}

func costPoolList(h *costPoolHost, workspace string, r *http.Request) (costPoolReadBody, error) {
	ids := costPoolIDs(h, workspace)
	start, end, next, err := costPoolPage(r, ids)
	if err != nil {
		return costPoolReadBody{}, err
	}
	out := []costPoolSummaryRead{}
	for _, id := range ids[start:end] {
		rows, err := costPoolRows(h, workspace, id)
		if err != nil {
			return costPoolReadBody{}, err
		}
		if len(rows) == 0 {
			continue
		}
		latest := rows[len(rows)-1].Version
		view, err := h.registry.Version(workspace, id, latest)
		if err != nil {
			return costPoolReadBody{}, err
		}
		row := costPoolSummaryRead{ID: id, Versions: rows, Latest: latest, Currency: view.Spec.Currency, Owner: view.Spec.Owner, Calculation: costPoolCalculation(view.State)}
		if f := view.Figures; f != nil && view.State == costpool.ApprovalRecorded {
			total, idle, unattributed := f.Total, costPoolIdle(f), costPoolUnattributed(f)
			row.Total, row.Idle, row.Unattributed = &total, &idle, &unattributed
		}
		if row.Current, err = costPoolCurrentApproved(h, workspace, id, rows); err != nil {
			return costPoolReadBody{}, err
		}
		out = append(out, row)
	}
	return costPoolReadBody{Schema: 1, ReadOnly: true, Pools: &out, Next: next}, nil
}

func costPoolCurrentApproved(h *costPoolHost, workspace, id string, rows []costPoolRowRead) (*costPoolAmounts, error) {
	latest := rows[len(rows)-1]
	if latest.Standing.Result == costpool.Current {
		return nil, nil
	}
	for index := len(rows) - 1; index >= 0; index-- {
		if rows[index].Standing.Result != costpool.Current {
			continue
		}
		view, err := h.registry.Version(workspace, id, rows[index].Version)
		if err != nil || view.Figures == nil {
			return nil, err
		}
		f := view.Figures
		return &costPoolAmounts{Version: rows[index].Version, PeriodStart: rows[index].PeriodStart, PeriodEnd: rows[index].PeriodEnd, Total: f.Total, Idle: costPoolIdle(f),
			Unattributed: costPoolUnattributed(f)}, nil
	}
	return nil, nil
}

func costPoolNotReadyReasons(view costpool.View) []string {
	b := view.Blockers
	out := []string{}
	if b == nil {
		return out
	}
	add := func(when bool, reason string) {
		if when {
			out = append(out, reason)
		}
	}
	add(b.Summed == 0, "no_cost_components")
	add(b.WithoutAmount > 0, "amount_not_known")
	add(b.AssetsWithoutComponent > 0, "asset_without_component")
	add(!b.BasisSet, "basis_not_set")
	add(view.Held == costpool.WeightNotKnown, costpool.WeightNotKnown)
	add(b.Multiple == costpool.MultipleNo, "total_not_multiple_of_quantum")
	add(b.Overlapping.Total > 0, "overlaps_current_version")
	add(b.NamedSuperseded, "named_version_superseded")
	add(b.PowerScopeMissing, "power_scope_missing")
	add(b.Uncited, "asset_not_cited")
	add(len(out) == 0, "approval_not_recorded")
	return out
}

func costPoolCalculationOf(view costpool.View) costPoolCalculationRead {
	out := costPoolCalculationRead{State: costPoolCalculation(view.State), Reasons: []string{}}
	switch view.State {
	case costpool.Withdrawn:
		out.Reasons = []string{costpool.IsWithdrawn}
	case costpool.Draft:
		out.Reasons = costPoolNotReadyReasons(view)
	}
	if b := view.Blockers; b != nil {
		out.Blockers = &costPoolBlockersRead{Summed: b.Summed, WithoutAmount: b.WithoutAmount, AssetsWithoutComponent: b.AssetsWithoutComponent, BasisSet: b.BasisSet,
			NamedSuperseded: b.NamedSuperseded, Multiple: b.Multiple, OverlappingTotal: b.Overlapping.Total, Overlapping: append([]int{}, b.Overlapping.Items...),
			PowerScopeMissing: b.PowerScopeMissing, Uncited: b.Uncited}
	}
	return out
}

func costPoolFigures(f *costpool.Figures) *costPoolFiguresRead {
	if f == nil {
		return nil
	}
	out := &costPoolFiguresRead{Total: f.Total, ByKind: map[string]string{}, ByGrade: map[string]string{}, ByBearer: map[string]string{}, Idle: costPoolIdle(f), Unattributed: costPoolUnattributed(f),
		Rounding: f.Rounding, Residual: f.Residual, ResidualTarget: f.ResidualTarget, AssetSums: f.AssetSums, IncludedKnown: f.IncludedKnown, IncludedNotKnown: f.IncludedNotKnown,
		PricesStated: f.PricesStated, PricesNotStated: f.PricesNotStated}
	if f.HasPoolLevel {
		level := f.PoolLevel
		out.PoolLevel = &level
	}
	for kind, sum := range f.ByKind {
		out.ByKind[string(kind)] = sum
	}
	for grade, sum := range f.ByGrade {
		out.ByGrade[string(grade)] = sum
	}
	for bearer, sum := range f.ByBearer {
		out.ByBearer[string(bearer)] = sum
	}
	return out
}

func costPoolPages[T any](fetch func(after string, limit int) ([]T, error), key func(T) string) ([]T, error) {
	out := []T{}
	after := ""
	for {
		page, err := fetch(after, costPoolLimits.Page)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < costPoolLimits.Page {
			return out, nil
		}
		after = key(page[len(page)-1])
	}
}

func costPoolVersion(h *costPoolHost, workspace, id string, number int) (costPoolVersionRead, error) {
	reg := h.registry
	view, err := reg.Version(workspace, id, number)
	if err != nil {
		return costPoolVersionRead{}, err
	}
	spec := view.Spec
	out := costPoolVersionRead{Version: spec.Version, Currency: spec.Currency, PeriodStart: spec.PeriodStart, PeriodEnd: spec.PeriodEnd, Owner: spec.Owner, Quantum: spec.Quantum,
		Supersedes: spec.Supersedes, Covers: append([]costpool.Cover{}, spec.Covers...), State: string(view.State), Standing: costPoolStanding(view.State, view.Superseded),
		Superseded: view.Superseded, SupersededBy: view.SupersededBy, Opener: view.Opener, Writers: append([]string{}, view.Writers...), OpenedAt: view.Opened, ChangedAt: view.Changed,
		WithdrawnBy: view.WithdrawnBy, WithdrawReason: string(view.WithdrawReason), Calculation: costPoolCalculationOf(view), Figures: costPoolFigures(view.Figures),
		Shares: []costPoolShareRead{}, AssetSums: []costPoolAssetSumRead{}, Uses: []costPoolUseRead{}}
	if view.Recorded {
		a := view.Approval
		out.Approval = &costPoolApprovalRead{Approver: a.Approver, Reference: a.Reference, Artifact: a.Document.Artifact, Digest: a.Document.Digest, RetainUntil: a.Document.RetainUntil,
			FinalDays: a.Document.FinalDays, Attestation: string(view.Attestation)}
	}
	assets, err := costPoolPages(func(after string, limit int) ([]costpool.Asset, error) {
		return reg.Assets(workspace, id, number, after, limit)
	}, func(a costpool.Asset) string { return a.ID })
	if err != nil {
		return costPoolVersionRead{}, err
	}
	out.Assets = []costPoolAssetRead{}
	for _, a := range assets {
		out.Assets = append(out.Assets, costPoolAssetRead{ID: a.ID, Kind: string(a.Kind), Method: string(a.Method), Acquisition: a.Acquisition})
	}
	if out.Components, err = costPoolPages(func(after string, limit int) ([]costpool.Component, error) {
		return reg.Components(workspace, id, number, after, limit)
	},
		func(c costpool.Component) string { return c.ID }); err != nil {
		return costPoolVersionRead{}, err
	}
	if view.Basis != nil {
		targets, err := costPoolPages(func(after string, limit int) ([]costpool.Target, error) {
			return reg.Targets(workspace, id, number, after, limit)
		}, func(t costpool.Target) string { return t.ID })
		if err != nil {
			return costPoolVersionRead{}, err
		}
		out.Basis = &costPoolBasisRead{ID: view.Basis.ID, Measure: string(view.Basis.Measure), Capacity: view.Basis.Capacity, Targets: targets, WithoutWeight: view.WithoutWeight,
			Held: view.Held, Provenance: append([]costpool.Provenance{}, view.Provenance...)}
	}
	if view.Figures != nil {
		shares, err := costPoolPages(func(after string, limit int) ([]costpool.Share, error) {
			return reg.Shares(workspace, id, number, after, limit)
		}, func(s costpool.Share) string { return s.Target })
		if err != nil {
			return costPoolVersionRead{}, err
		}
		for _, s := range shares {
			out.Shares = append(out.Shares, costPoolShareRead{Target: s.Target, Bearer: string(s.Bearer), Weight: s.Weight, Idle: s.Idle, Amount: s.Amount, Direct: s.Direct})
		}
		sums, err := costPoolPages(func(after string, limit int) ([]costpool.AssetSum, error) {
			return reg.AssetSums(workspace, id, number, after, limit)
		},
			func(s costpool.AssetSum) string { return s.Asset })
		if err != nil {
			return costPoolVersionRead{}, err
		}
		for _, s := range sums {
			out.AssetSums = append(out.AssetSums, costPoolAssetSumRead{Asset: s.Asset, Sum: s.Sum})
		}
	}
	uses, err := reg.Uses(workspace, id, number)
	if err != nil {
		return costPoolVersionRead{}, err
	}
	for _, u := range uses {
		out.Uses = append(out.Uses, costPoolUseRead{Target: u.Target, ConsumerKind: string(u.Consumer.Kind), ConsumerID: u.Consumer.ID, Sequence: u.Sequence, Actor: u.Actor, Taken: u.Taken})
	}
	return out, nil
}

func costPoolRevision(reg *costpool.Registry, workspace, id string, number int) (*costPoolRevisionRead, error) {
	if number == 0 {
		return nil, nil
	}
	v, err := reg.Revision(workspace, id, number)
	if err != nil {
		return nil, err
	}
	return &costPoolRevisionRead{Number: v.Number, State: string(v.State), Kind: string(v.Record.Kind), Cap: v.Record.Cap, Evidence: v.Record.Evidence, Author: v.Author,
		Approver: v.Approver, RegisteredAt: v.Registered, ChangedAt: v.Changed, Entries: append([]costpool.Entry{}, v.Record.Entries...)}, nil
}

func costPoolRegistered(h *costPoolHost, workspace, pool string) ([]costPoolRegisteredRead, error) {
	ids := []string{}
	for id := range h.assets[workspace] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := []costPoolRegisteredRead{}
	for _, id := range ids {
		v, err := h.registry.Registered(workspace, id)
		if err != nil {
			return nil, err
		}
		if v.Pool != pool {
			continue
		}
		row := costPoolRegisteredRead{ID: v.ID, External: v.External, Method: string(v.Method), Currency: v.Currency, Revisions: v.Revisions, Used: v.Used}
		if row.Approved, err = costPoolRevision(h.registry, workspace, id, v.Approved); err != nil {
			return nil, err
		}
		if row.Pending, err = costPoolRevision(h.registry, workspace, id, v.Pending); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func costPoolDetail(h *costPoolHost, workspace string, r *http.Request) (costPoolReadBody, error) {
	id := r.PathValue("id")
	if !closingID(id) || !h.pools[workspace][id] {
		return costPoolReadBody{}, costpool.ErrNotFound
	}
	rows, err := costPoolRows(h, workspace, id)
	if err != nil {
		return costPoolReadBody{}, err
	}
	if len(rows) == 0 {
		return costPoolReadBody{}, costpool.ErrNotFound
	}
	number := rows[len(rows)-1].Version
	if text := r.URL.Query().Get(costPoolReadVersion); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || strconv.Itoa(parsed) != text {
			return costPoolReadBody{}, costpool.ErrInvalid
		}
		number = parsed
	}
	version, err := costPoolVersion(h, workspace, id, number)
	if err != nil {
		return costPoolReadBody{}, err
	}
	registered, err := costPoolRegistered(h, workspace, id)
	if err != nil {
		return costPoolReadBody{}, err
	}
	return costPoolReadBody{Schema: 1, ReadOnly: true, Pool: &costPoolDetailRead{ID: id, Versions: rows, Version: version, Registered: registered}}, nil
}

func costPoolQueryAllowed(r *http.Request, allowed string) bool {
	for name, values := range r.URL.Query() {
		if name != allowed || len(values) != 1 || values[0] == "" {
			return false
		}
	}
	return true
}

func (s *Server) costPoolRead(read costPoolReader, query string) http.HandlerFunc {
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
		if code := s.costPoolReadAllowed(answer); code != "" {
			failCode(w, code, request)
			return
		}
		if !costPoolQueryAllowed(r, query) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		if !s.costPoolUsable() {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		body, err := read(s.costPools, answer.Workspace(), r)
		switch {
		case errors.Is(err, costpool.ErrNotFound):
			failCode(w, commands.UnsupportedCommand, request)
		case errors.Is(err, costpool.ErrInvalid):
			failCode(w, commands.InvalidRequest, request)
		case err != nil:
			failCode(w, commands.DependencyUnavailable, request)
		default:
			writeJSON(w, http.StatusOK, request, body)
		}
	}
}

func (s *Server) costPoolReadAllowed(answer gate.Answer) commands.Code {
	code := commands.PermissionDenied
	for _, action := range costPoolReadRights {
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
