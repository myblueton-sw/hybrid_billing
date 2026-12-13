package server

import (
	"errors"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

const (
	sharedPoolCommand       = "shared_pool."
	sharedPoolOpen          = "open"
	sharedPoolApprove       = "approve"
	sharedPoolRunStart      = "run_start"
	sharedPoolStage         = "stage"
	sharedPoolSeal          = "seal"
	sharedPoolSettlePropose = "settle_propose"
	sharedPoolSettleApprove = "settle_approve"
	sharedPoolReview        = "review"
	sharedPoolPublish       = "publish"
	sharedPoolWithdraw      = "withdraw"
	sharedPoolRight         = gate.AdministerInstallation
	sharedPoolOpened        = "opened"
	sharedPoolApproved      = "approved"
	sharedPoolReviewed      = "reviewed"
	sharedPoolSettlement    = "settlement_proposed"
)

var sharedPoolCommandOrder = []string{sharedPoolOpen, sharedPoolApprove, sharedPoolRunStart, sharedPoolStage, sharedPoolSeal, sharedPoolSettlePropose, sharedPoolSettleApprove,
	sharedPoolReview, sharedPoolPublish, sharedPoolWithdraw}

var sharedPoolFourEyes = map[string]bool{sharedPoolApprove: true, sharedPoolSettleApprove: true, sharedPoolReview: true, sharedPoolPublish: true}

var sharedPoolSeparation = map[string]string{
	sharedPoolCommand + sharedPoolApprove:       "approves a single-basis pool version; the approver is the caller and must not have opened it (self_approval_denied); a stepped version is never approved (purpose_not_served) and serves simulation only",
	sharedPoolCommand + sharedPoolSettleApprove: "approves the pending settlement of a zero-denominator hold; the approver is the caller and must not have proposed it (self_approval_denied)",
	sharedPoolCommand + sharedPoolReview:        "reviews a sealed chargeback run and records its digest; the reviewer is the caller and must not have opened the version, started the run, staged a chunk or proposed a settlement (self_approval_denied)",
	sharedPoolCommand + sharedPoolPublish:       "publishes a sealed run; for a chargeback the publisher is the caller, must not have opened the version, started the run, staged a chunk or proposed a settlement (self_approval_denied), and must name the reviewed digest (run_unreviewed, review_stale)",
}

var sharedPoolBodies = map[string]string{
	sharedPoolCommand + sharedPoolOpen:     `steps: optional JSON array of {"kind":"direct"|"tag"|"ratio"|"usage"|"reservation"|"common","amount":decimal with at most 4 fraction digits,"denominator":"capacity"|"amount"|"weights","capacity":decimal for denominator capacity only,"residual_bearer":"msp"|"unattributed","key":"residual"|"proportional_to_prior" for common only} in that kind order; the step amounts sum to amount (steps_do_not_add_up is invalid_request on steps); a stepped version takes no denominator, capacity or residual_bearer and serves simulation only`,
	sharedPoolCommand + sharedPoolRunStart: `steps: JSON array of {"kind","chunks":whole number} matching the version's step kinds in order, with chunks 0 for common only; absent for a single-basis version, which takes chunks instead`,
	sharedPoolCommand + sharedPoolStage:    `weights: JSON array of {"target":id not starting with ":","bearer":"organization"|"msp"|"unattributed","weight":decimal or absent when not known}; a target appears once per step and keeps one bearer`,
}

var sharedPoolReasons = []string{"purpose_not_served", "run_unreviewed", "review_stale", "chargeback_overlap", "share_in_use", "not_found", "limit", "rejected"}

var sharedPoolRefusals = []struct {
	err    error
	reason string
}{{sharedpool.ErrPrerequisiteFailed, "purpose_not_served"}, {sharedpool.ErrRunUnreviewed, "run_unreviewed"}, {sharedpool.ErrReviewStale, "review_stale"},
	{sharedpool.ErrChargebackOverlap, "chargeback_overlap"}, {sharedpool.ErrShareInUse, "share_in_use"}}

var sharedPoolStepKinds = []string{string(sharedpool.Direct), string(sharedpool.Tag), string(sharedpool.Ratio), string(sharedpool.Usage), string(sharedpool.Reservation), string(sharedpool.Common)}

type sharedPoolHandler struct {
	s    *Server
	kind string
}

func sharedPoolFields(kind string) []commands.Field {
	version := commands.Field{Name: "version", Type: commands.Integer, Required: true}
	run := commands.Field{Name: "run", Type: commands.ID, Required: true}
	switch kind {
	case sharedPoolOpen:
		return []commands.Field{version, {Name: "currency", Type: commands.ID, Required: true}, {Name: "period_start", Type: commands.Timestamp, Required: true},
			{Name: "period_end", Type: commands.Timestamp, Required: true}, {Name: "amount", Type: commands.Decimal, Required: true},
			{Name: "quantum", Type: commands.Enum, Required: true, Values: []string{"1", "0.1", "0.01", "0.001", "0.0001"}},
			{Name: "denominator", Type: commands.Enum, Values: []string{string(sharedpool.ByCapacity), string(sharedpool.ByAmount), string(sharedpool.ByWeights)}},
			{Name: "capacity", Type: commands.Decimal}, {Name: "residual_bearer", Type: commands.Enum, Values: []string{string(sharedpool.MSP), string(sharedpool.Unattributed)}},
			{Name: "steps", Type: commands.Text}}
	case sharedPoolApprove:
		return []commands.Field{version}
	case sharedPoolRunStart:
		return []commands.Field{version, run, {Name: "purpose", Type: commands.Enum, Required: true, Values: []string{string(sharedpool.Showback), string(sharedpool.Simulation), string(sharedpool.Chargeback)}},
			{Name: "chunks", Type: commands.Integer}, {Name: "steps", Type: commands.Text}}
	case sharedPoolStage:
		return []commands.Field{version, run, {Name: "step", Type: commands.Enum, Values: sharedPoolStepKinds[:5]}, {Name: "position", Type: commands.Integer, Required: true},
			{Name: "weights", Type: commands.Text, Required: true}}
	case sharedPoolSettlePropose:
		return []commands.Field{version, run, {Name: "bearer", Type: commands.Enum, Required: true, Values: []string{string(sharedpool.MSP), string(sharedpool.Unattributed)}},
			{Name: "reference", Type: commands.ID, Required: true}, {Name: "step", Type: commands.Enum, Values: sharedPoolStepKinds}, {Name: "deviation", Type: commands.Boolean}}
	case sharedPoolPublish:
		return []commands.Field{version, run, {Name: "digest", Type: commands.ID}, {Name: "supersedes_version", Type: commands.Integer}, {Name: "supersedes_run", Type: commands.ID}}
	case sharedPoolWithdraw:
		return []commands.Field{version, run, {Name: "reason", Type: commands.Enum, Required: true, Values: []string{string(sharedpool.EnteredInError), string(sharedpool.ByOperator)}}}
	}
	return []commands.Field{version, run}
}

func (s *Server) sharedPoolDefinitions() []commands.Definition {
	out := []commands.Definition{}
	for _, kind := range sharedPoolCommandOrder {
		var refusals []commands.Code
		if sharedPoolFourEyes[kind] {
			refusals = []commands.Code{commands.SelfApprovalDenied}
		}
		out = append(out, commands.Definition{ID: sharedPoolCommand + kind, Permission: commands.Permission{Action: sharedPoolRight, Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: sharedPoolFields(kind), Refusals: refusals, Reasons: sharedPoolReasons, Handler: sharedPoolHandler{s: s, kind: kind}})
	}
	return out
}

func (h sharedPoolHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace || !closingID(target) {
		return commands.Target{}, commands.NotFound
	}
	if !s.sharedPoolUsable() {
		return commands.Target{}, commands.Unavailable
	}
	if h.kind != sharedPoolOpen && !s.sharedPools.pools[workspace][target] {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), Key: target}, commands.Found
}

func sharedPoolRefusal(err error) error {
	var failure *commands.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failure):
		return err
	case errors.Is(err, sharedpool.ErrSelfApproval):
		return refuse(commands.SelfApprovalDenied)
	case errors.Is(err, sharedpool.ErrStepsDoNotAddUp):
		return refuse(commands.InvalidRequest, "steps")
	}
	for _, known := range sharedPoolRefusals {
		if errors.Is(err, known.err) {
			return refuse(commands.PrerequisiteFailed, known.reason)
		}
	}
	switch {
	case errors.Is(err, sharedpool.ErrNotRecorded), errors.Is(err, sharedpool.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, sharedpool.ErrJournal):
		return refuse(commands.DependencyUnavailable)
	case errors.Is(err, sharedpool.ErrNotFound):
		return refuse(commands.PrerequisiteFailed, "not_found")
	case errors.Is(err, sharedpool.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, sharedpool.ErrLimit):
		return refuse(commands.PrerequisiteFailed, "limit")
	case errors.Is(err, sharedpool.ErrRejected):
		return refuse(commands.PrerequisiteFailed, "rejected")
	case errors.Is(err, sharedpool.ErrSelfCheck):
		return refuse(commands.InternalError)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h sharedPoolHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if !s.sharedPoolUsable() {
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if s.answer.Kind() != identity.Human {
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	host := s.sharedPools
	host.rationale = ctx.Rationale
	defer func() { host.rationale = "" }()
	state, fields, err := h.call(host.registry, ctx)
	if err != nil {
		if host.failed || host.registry.Failed() {
			s.log.Error("sharedpool_journal_failed", "kind", h.kind, "error", err.Error())
			return commands.Outcome{}, refuse(commands.DependencyUnavailable)
		}
		return commands.Outcome{}, sharedPoolRefusal(err)
	}
	s.log.Info("sharedpool_command", "kind", h.kind, "target", ctx.Target, "state", state, "user", ctx.User)
	fields["target"] = ctx.Target
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: state, Fields: fields}, nil
}

func sharedPoolNumber(text string) int {
	number, _ := strconv.Atoi(text)
	return number
}

func (h sharedPoolHandler) call(r *sharedpool.Registry, ctx commands.Context) (string, map[string]string, error) {
	ws, pool, user, in := ctx.Workspace, ctx.Target, ctx.User, ctx.Fields
	number, id := sharedPoolNumber(in["version"]), in["run"]
	fields := map[string]string{"pool": pool, "version": in["version"]}
	if id != "" {
		fields["run"] = id
	}
	var state sharedpool.State
	var err error
	switch h.kind {
	case sharedPoolOpen:
		return h.open(r, ctx, fields)
	case sharedPoolApprove:
		return sharedPoolApproved, fields, r.ApproveVersion(ws, pool, number, user)
	case sharedPoolRunStart:
		spec := sharedpool.RunSpec{ID: id, Purpose: sharedpool.Purpose(in["purpose"]), Chunks: sharedPoolNumber(in["chunks"])}
		if text := in["steps"]; text != "" && !costPoolJSON(text, &spec.Steps) {
			return "", nil, refuse(commands.InvalidRequest, "steps")
		}
		state, err = r.StartRun(ws, pool, number, spec, user)
	case sharedPoolStage:
		var weights []sharedpool.Weight
		if !costPoolJSON(in["weights"], &weights) {
			return "", nil, refuse(commands.InvalidRequest, "weights")
		}
		state, err = r.StageFrom(ws, pool, number, id, sharedpool.StepKind(in["step"]), sharedPoolNumber(in["position"]), weights, "", user)
	case sharedPoolSeal:
		state, err = r.Seal(ws, pool, number, id, user)
	case sharedPoolSettlePropose:
		settlement := sharedpool.Settlement{Step: sharedpool.StepKind(in["step"]), Bearer: sharedpool.Bearer(in["bearer"]), Reference: in["reference"], Deviation: in["deviation"] == "true"}
		if _, err = r.ProposeSettle(ws, pool, number, id, settlement, user); err == nil {
			return sharedPoolSettlement, fields, nil
		}
	case sharedPoolSettleApprove:
		state, err = r.ApproveSettle(ws, pool, number, id, user)
	case sharedPoolReview:
		digest, err := r.Review(ws, pool, number, id, user)
		fields["digest"] = digest
		return sharedPoolReviewed, fields, err
	case sharedPoolPublish:
		state, err = sharedPoolPublishRun(r, ctx)
	case sharedPoolWithdraw:
		err = r.Withdraw(ws, pool, number, id, sharedpool.WithdrawReason(in["reason"]), user)
		state = sharedpool.Withdrawn
	}
	if err == nil && (h.kind == sharedPoolSeal || h.kind == sharedPoolSettleApprove) {
		if view, viewErr := r.Run(ws, pool, number, id); viewErr == nil && view.Hold != "" {
			fields["hold"] = view.Hold
		}
	}
	return string(state), fields, err
}

func sharedPoolPublishRun(r *sharedpool.Registry, ctx commands.Context) (sharedpool.State, error) {
	in := ctx.Fields
	approval := sharedpool.Approval{Approver: ctx.User, Digest: in["digest"]}
	if in["supersedes_version"] != "" || in["supersedes_run"] != "" {
		approval.Supersedes = sharedpool.RunRef{Version: sharedPoolNumber(in["supersedes_version"]), Run: in["supersedes_run"]}
	}
	return r.Publish(ctx.Workspace, ctx.Target, sharedPoolNumber(in["version"]), in["run"], approval)
}

func (h sharedPoolHandler) open(r *sharedpool.Registry, ctx commands.Context, fields map[string]string) (string, map[string]string, error) {
	in := ctx.Fields
	spec := sharedpool.Spec{WorkspaceID: ctx.Workspace, Pool: ctx.Target, Version: sharedPoolNumber(in["version"]), Currency: in["currency"], PeriodStart: costPoolTime(in["period_start"]),
		PeriodEnd: costPoolTime(in["period_end"]), Amount: in["amount"], Quantum: in["quantum"], Capacity: in["capacity"], Denominator: sharedpool.Denominator(in["denominator"]),
		ResidualBearer: sharedpool.Bearer(in["residual_bearer"])}
	if text := in["steps"]; text != "" && !costPoolJSON(text, &spec.Steps) {
		return "", nil, refuse(commands.InvalidRequest, "steps")
	}
	if err := r.OpenPool(spec, ctx.User); err != nil {
		return "", nil, err
	}
	return sharedPoolOpened, fields, nil
}

var sharedPoolProposalStores = []fallibleProposalStore{{name: "shared_pool_versions", prefix: "shared_pool", rechecked: false, tally: sharedPoolVersionTally},
	{name: "shared_pool_settlements", prefix: "shared_pool", rechecked: false, tally: sharedPoolSettlementTally},
	{name: "shared_pool_chargeback_runs", prefix: "shared_pool", rechecked: false, tally: sharedPoolChargebackTally}}

func sharedPoolTallyHost(s *Server) (*sharedPoolHost, error) {
	if s.sharedPools == nil {
		return nil, nil
	}
	if !s.sharedPoolUsable() || s.faulty("sharedpool-impact") {
		return nil, gate.ErrUnavailable
	}
	return s.sharedPools, nil
}

func sharedPoolVersionTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	h, err := sharedPoolTallyHost(s)
	if h == nil {
		return out, err
	}
	ws := s.bootWorkspace
	for _, id := range sharedPoolIDs(h, ws) {
		rows, err := h.registry.Versions(ws, id, 0, sharedPoolLimits.Page)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			if row.Approver != "" {
				continue
			}
			spec, err := h.registry.Pool(ws, id, row.Version)
			if err != nil {
				return nil, err
			}
			if len(spec.Steps) == 0 {
				out[row.Opener]++
			}
		}
	}
	return out, nil
}

func sharedPoolEachRun(h *sharedPoolHost, ws string, visit func(view sharedpool.RunView)) error {
	for _, id := range sharedPoolIDs(h, ws) {
		rows, err := h.registry.Versions(ws, id, 0, sharedPoolLimits.Page)
		if err != nil {
			return err
		}
		for _, row := range rows {
			runs, err := sharedPoolRuns(h, ws, id, row.Version)
			if err != nil {
				return err
			}
			for _, one := range runs {
				view, err := h.registry.Run(ws, id, row.Version, one.ID)
				if err != nil {
					return err
				}
				visit(view)
			}
		}
	}
	return nil
}

func sharedPoolSettlementTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	h, err := sharedPoolTallyHost(s)
	if h == nil {
		return out, err
	}
	if err := sharedPoolEachRun(h, s.bootWorkspace, func(view sharedpool.RunView) {
		if view.Pending != nil {
			out[view.Pending.Proposer]++
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

func sharedPoolChargebackTally(s *Server) (map[string]int, error) {
	out := map[string]int{}
	h, err := sharedPoolTallyHost(s)
	if h == nil {
		return out, err
	}
	if err := sharedPoolEachRun(h, s.bootWorkspace, func(view sharedpool.RunView) {
		if view.Purpose == sharedpool.Chargeback && view.State == sharedpool.Sealed {
			out[view.Starter]++
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}
