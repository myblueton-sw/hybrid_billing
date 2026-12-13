package server

import (
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/costpool"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	costPoolCommand       = "cost_pool."
	costPoolOpen          = "open"
	costPoolAssetAdd      = "asset_add"
	costPoolComponentPut  = "component_put"
	costPoolBasisSet      = "basis_set"
	costPoolMeasuredSet   = "measured_basis_set"
	costPoolApprove       = "approve"
	costPoolWithdraw      = "withdraw"
	costPoolAssetRegister = "asset_register"
	costPoolAssetApprove  = "asset_approve"
	costPoolRight         = gate.AdministerInstallation
)

var costPoolCommandOrder = []string{costPoolAssetRegister, costPoolAssetApprove, costPoolOpen, costPoolAssetAdd, costPoolComponentPut, costPoolBasisSet, costPoolMeasuredSet,
	costPoolApprove, costPoolWithdraw}

var costPoolSeparation = map[string]string{
	costPoolCommand + costPoolApprove:      "records the customer approval of a pool version; the approver is the caller and must not have opened or written the version (self_approval_denied); the module refuses a version that is not ready",
	costPoolCommand + costPoolAssetApprove: "approves an asset revision; the approver is the caller and must not be its author (self_approval_denied)",
}

var costPoolBodies = map[string]string{
	costPoolCommand + costPoolOpen:          `covers: optional JSON array of {"kind":"vcenter_source"|"host"|"hawkeye_source","source":id,"id":host id for kind host only,"excluding":[host ids]}; a host cover needs a known host inventory and is refused with cover_incomplete while none is wired; a cover that overlaps a cover of another pool in an overlapping period is refused with cover_in_other_pool`,
	costPoolCommand + costPoolComponentPut:  `component: JSON {"id","kind":"depreciation"|"lease"|"power"|"facility"|"licence"|"operations","amount":decimal with at most 4 fraction digits (absent for depreciation and lease, which cite the approved schedule entry),"asset","evidence","included_in","entry":RFC 3339 start of the schedule entry,"power":{"grade":"measured"|"estimated"|"not_known","source","pue","from","to"},"target"}`,
	costPoolCommand + costPoolBasisSet:      `basis: JSON {"id","measure":"reserved_capacity"|"fixed_agreement","capacity":decimal,"targets":[{"id","bearer":"organization"|"msp"|"unattributed","weight":decimal,"idle":bool}]}; weights sum to the capacity and one msp target is required`,
	costPoolCommand + costPoolMeasuredSet:   `basis: JSON {"id","capacity":whole number,"targets":[{"id","bearer","quantity":whole number or absent,"idle":bool}],"provenance":[{"record","revision"}]}; the target :idle (msp, idle) is required and :unattributed is the unattributed bearer`,
	costPoolCommand + costPoolAssetRegister: `entries: JSON array of {"from":RFC 3339,"to":RFC 3339,"amount":decimal with at most 4 fraction digits}; the entries never overlap and sum to at most cap`,
}

var costPoolReasons = []string{"cover_in_other_pool", "cover_incomplete", "power_scope_missing", "asset_ref_taken", "asset_identity", "entry_in_use", "asset_in_other_pool",
	"document_retention_short", "weight_not_known", "share_in_use", "not_found", "limit", "rejected"}

var costPoolRefusals = []struct {
	err    error
	reason string
}{{costpool.ErrCoverInOtherPool, "cover_in_other_pool"}, {costpool.ErrCoverIncomplete, "cover_incomplete"}, {costpool.ErrPowerScopeMissing, "power_scope_missing"},
	{costpool.ErrRefTaken, "asset_ref_taken"}, {costpool.ErrAssetIdentity, "asset_identity"}, {costpool.ErrEntryInUse, "entry_in_use"}, {costpool.ErrOtherPool, "asset_in_other_pool"},
	{costpool.ErrRetentionShort, "document_retention_short"}, {costpool.ErrWeightNotKnown, "weight_not_known"}, {costpool.ErrShareInUse, "share_in_use"}}

type costPoolHandler struct {
	s    *Server
	kind string
}

func costPoolFields(kind string) []commands.Field {
	version := commands.Field{Name: "version", Type: commands.Integer, Required: true}
	switch kind {
	case costPoolOpen:
		return []commands.Field{version, {Name: "currency", Type: commands.ID, Required: true}, {Name: "period_start", Type: commands.Timestamp, Required: true},
			{Name: "period_end", Type: commands.Timestamp, Required: true}, {Name: "owner", Type: commands.ID, Required: true},
			{Name: "quantum", Type: commands.Enum, Required: true, Values: []string{"1", "0.1", "0.01", "0.001", "0.0001"}}, {Name: "supersedes", Type: commands.Integer},
			{Name: "covers", Type: commands.Text}}
	case costPoolAssetAdd:
		return []commands.Field{version, {Name: "asset", Type: commands.ID, Required: true}}
	case costPoolComponentPut:
		return []commands.Field{version, {Name: "component", Type: commands.Text, Required: true}}
	case costPoolBasisSet, costPoolMeasuredSet:
		return []commands.Field{version, {Name: "basis", Type: commands.Text, Required: true}}
	case costPoolApprove:
		return []commands.Field{version, {Name: "reference", Type: commands.ID, Required: true}, {Name: "artifact", Type: commands.ID, Required: true},
			{Name: "digest", Type: commands.ID, Required: true}, {Name: "retain_until", Type: commands.Timestamp, Required: true}, {Name: "final_days", Type: commands.Integer, Required: true}}
	case costPoolWithdraw:
		return []commands.Field{version, {Name: "reason", Type: commands.Enum, Required: true, Values: []string{string(costpool.EnteredInError), string(costpool.ByOperator)}}}
	case costPoolAssetRegister:
		return []commands.Field{{Name: "external", Type: commands.ID, Required: true}, {Name: "pool", Type: commands.ID, Required: true},
			{Name: "kind", Type: commands.Enum, Required: true, Values: []string{string(costpool.Server), string(costpool.GPU), string(costpool.Storage), string(costpool.Network), string(costpool.FacilityRoom), string(costpool.OtherAsset)}},
			{Name: "method", Type: commands.Enum, Required: true, Values: []string{string(costpool.Depreciation), string(costpool.Lease)}},
			{Name: "currency", Type: commands.ID, Required: true}, {Name: "cap", Type: commands.Decimal, Required: true}, {Name: "evidence", Type: commands.ID, Required: true},
			{Name: "entries", Type: commands.Text, Required: true}}
	case costPoolAssetApprove:
		return []commands.Field{{Name: "revision", Type: commands.Integer, Required: true}}
	}
	return []commands.Field{}
}

func (s *Server) costPoolDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range costPoolCommandOrder {
		var refusals []commands.Code
		if kind == costPoolApprove || kind == costPoolAssetApprove {
			refusals = []commands.Code{commands.SelfApprovalDenied}
		}
		out = append(out, commands.Definition{ID: costPoolCommand + kind, Permission: commands.Permission{Action: costPoolRight, Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: costPoolFields(kind), Refusals: refusals, Reasons: costPoolReasons, Handler: costPoolHandler{s: s, kind: kind}})
	}
	return out
}

func (h costPoolHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace || !closingID(target) {
		return commands.Target{}, commands.NotFound
	}
	if !s.costPoolUsable() {
		return commands.Target{}, commands.Unavailable
	}
	found := true
	switch h.kind {
	case costPoolOpen, costPoolAssetRegister:
	case costPoolAssetApprove:
		found = s.costPools.assets[workspace][target]
	default:
		found = s.costPools.pools[workspace][target]
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func costPoolRefusal(err error) error {
	var failure *commands.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failure):
		return err
	case errors.Is(err, costpool.ErrSelfApproval):
		return refuse(commands.SelfApprovalDenied)
	}
	for _, known := range costPoolRefusals {
		if errors.Is(err, known.err) {
			return refuse(commands.PrerequisiteFailed, known.reason)
		}
	}
	switch {
	case errors.Is(err, costpool.ErrNotRecorded), errors.Is(err, costpool.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, costpool.ErrJournal):
		return refuse(commands.DependencyUnavailable)
	case errors.Is(err, costpool.ErrNotFound):
		return refuse(commands.PrerequisiteFailed, "not_found")
	case errors.Is(err, costpool.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, costpool.ErrLimit):
		return refuse(commands.PrerequisiteFailed, "limit")
	case errors.Is(err, costpool.ErrRejected):
		return refuse(commands.PrerequisiteFailed, "rejected")
	case errors.Is(err, costpool.ErrSelfCheck):
		return refuse(commands.InternalError)
	}
	return refuse(commands.DependencyUnavailable)
}

func costPoolJSON(raw string, into any) bool {
	if raw == "" || len(raw) > pricingPolicyFieldBytes || !pricingJSONUnicode(raw) {
		return false
	}
	check := json.NewDecoder(strings.NewReader(raw))
	if !uniqueJSONKeys(check, 0) {
		return false
	}
	if _, err := check.Token(); err != io.EOF {
		return false
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(into) == nil && !d.More()
}

func costPoolTime(text string) time.Time {
	at, _ := time.Parse(time.RFC3339, text)
	return at
}

func (h costPoolHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.costPoolUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	host := s.costPools
	host.rationale = ctx.Rationale
	defer func() { host.rationale = "" }()
	state, fields, err := h.call(host.registry, ctx)
	if err != nil {
		if host.failed || host.registry.Failed() {
			s.log.Error("costpool_journal_failed", "kind", h.kind, "error", err.Error())
			return commands.Outcome{}, refuse(commands.DependencyUnavailable)
		}
		return commands.Outcome{}, costPoolRefusal(err)
	}
	s.log.Info("costpool_command", "kind", h.kind, "target", ctx.Target, "state", state, "user", ctx.User)
	fields["target"] = ctx.Target
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: state, Fields: fields}, nil
}

func (h costPoolHandler) call(r *costpool.Registry, ctx commands.Context) (string, map[string]string, error) {
	ws, pool, user := ctx.Workspace, ctx.Target, ctx.User
	number, _ := strconv.Atoi(ctx.Fields["version"])
	fields := map[string]string{"version": ctx.Fields["version"]}
	var state costpool.State
	var err error
	switch h.kind {
	case costPoolAssetRegister:
		return h.register(r, ctx)
	case costPoolAssetApprove:
		revision, _ := strconv.Atoi(ctx.Fields["revision"])
		approved, err := r.ApproveAsset(ws, pool, revision, user)
		return string(approved), map[string]string{"asset": pool, "revision": ctx.Fields["revision"]}, err
	case costPoolOpen:
		spec := costpool.Spec{WorkspaceID: ws, Pool: pool, Version: number, Currency: ctx.Fields["currency"], PeriodStart: costPoolTime(ctx.Fields["period_start"]),
			PeriodEnd: costPoolTime(ctx.Fields["period_end"]), Owner: ctx.Fields["owner"], Quantum: ctx.Fields["quantum"]}
		if text := ctx.Fields["supersedes"]; text != "" {
			spec.Supersedes, _ = strconv.Atoi(text)
		}
		if text := ctx.Fields["covers"]; text != "" && !costPoolJSON(text, &spec.Covers) {
			return "", nil, refuse(commands.InvalidRequest, "covers")
		}
		state, err = r.Open(spec, user)
	case costPoolAssetAdd:
		state, err = r.PutAsset(ws, pool, number, costpool.Asset{ID: ctx.Fields["asset"]}, user)
	case costPoolComponentPut:
		var component costpool.Component
		if !costPoolJSON(ctx.Fields["component"], &component) {
			return "", nil, refuse(commands.InvalidRequest, "component")
		}
		state, err = r.PutComponent(ws, pool, number, component, user)
	case costPoolBasisSet:
		var basis costpool.Basis
		if !costPoolJSON(ctx.Fields["basis"], &basis) {
			return "", nil, refuse(commands.InvalidRequest, "basis")
		}
		state, err = r.SetBasis(ws, pool, number, basis, user)
	case costPoolMeasuredSet:
		var basis costpool.MeasuredBasis
		if !costPoolJSON(ctx.Fields["basis"], &basis) {
			return "", nil, refuse(commands.InvalidRequest, "basis")
		}
		state, err = r.SetMeasuredBasis(ws, pool, number, basis, user)
	case costPoolApprove:
		days, _ := strconv.Atoi(ctx.Fields["final_days"])
		approval := costpool.Approval{Approver: user, Reference: ctx.Fields["reference"], Document: costpool.Document{Artifact: ctx.Fields["artifact"], Digest: ctx.Fields["digest"],
			RetainUntil: costPoolTime(ctx.Fields["retain_until"]), FinalDays: days}}
		state, err = r.RecordApproval(ws, pool, number, approval)
	case costPoolWithdraw:
		err = r.Withdraw(ws, pool, number, costpool.WithdrawReason(ctx.Fields["reason"]), user)
		state = costpool.Withdrawn
	}
	fields["pool"] = pool
	return string(state), fields, err
}

func (h costPoolHandler) register(r *costpool.Registry, ctx commands.Context) (string, map[string]string, error) {
	record := costpool.Record{ID: ctx.Target, External: ctx.Fields["external"], Pool: ctx.Fields["pool"], Kind: costpool.AssetKind(ctx.Fields["kind"]),
		Method: costpool.Kind(ctx.Fields["method"]), Currency: ctx.Fields["currency"], Cap: ctx.Fields["cap"], Evidence: ctx.Fields["evidence"]}
	if !costPoolJSON(ctx.Fields["entries"], &record.Entries) {
		return "", nil, refuse(commands.InvalidRequest, "entries")
	}
	number, err := r.RegisterAsset(ctx.Workspace, record, ctx.User)
	if err != nil {
		return "", nil, err
	}
	view, err := r.Revision(ctx.Workspace, ctx.Target, number)
	if err != nil {
		return "", nil, err
	}
	return string(view.State), map[string]string{"asset": ctx.Target, "revision": strconv.Itoa(number)}, nil
}

var costPoolProposalStores = []fallibleProposalStore{{name: "cost_pool_drafts", prefix: "cost_pool", rechecked: false, tally: costPoolDraftTally},
	{name: "cost_pool_asset_revisions", prefix: "cost_pool", rechecked: false, tally: costPoolAssetTally}}

func costPoolTallyHost(s *Server) (*costPoolHost, error) {
	if s.costPools == nil {
		return nil, nil
	}
	if !s.costPoolUsable() || s.faulty("costpool-impact") {
		return nil, gate.ErrUnavailable
	}
	return s.costPools, nil
}

func costPoolDraftTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	h, err := costPoolTallyHost(s)
	if h == nil {
		return out, err
	}
	ws := s.bootWorkspace
	for _, id := range costPoolIDs(h, ws) {
		rows, err := h.registry.Versions(ws, id, 0, costPoolLimits.Page)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.State != costpool.Draft {
				continue
			}
			view, err := h.registry.Version(ws, id, row.Version)
			if err != nil {
				return nil, err
			}
			out[view.Opener]++
		}
	}
	return out, nil
}

func costPoolAssetTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	h, err := costPoolTallyHost(s)
	if h == nil {
		return out, err
	}
	ws := s.bootWorkspace
	for id := range h.assets[ws] {
		held, err := h.registry.Registered(ws, id)
		if err != nil {
			return nil, err
		}
		if held.Pending == 0 {
			continue
		}
		revision, err := h.registry.Revision(ws, id, held.Pending)
		if err != nil {
			return nil, err
		}
		out[revision.Author]++
	}
	return out, nil
}
