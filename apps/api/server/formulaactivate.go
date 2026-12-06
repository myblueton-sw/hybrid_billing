package server

import (
	"errors"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	formulaActivate        = "activate"
	formulaExecutionPrefix = "formula-run-"
	formulaAheadDays       = 3660
)

func formulaExecutionID(subject string) string { return formulaExecutionPrefix + subject[:32] }

func (s *Server) formulaEffective(text string) (time.Time, bool) {
	effective, err := time.Parse(time.DateOnly, text)
	today := s.clock().UTC().Truncate(24 * time.Hour)
	return effective, err == nil && !effective.Before(today) && !effective.After(today.AddDate(0, 0, formulaAheadDays))
}

func (h formulaHandler) activate(ctx commands.Context) (map[string]string, error) {
	s, ws, f := h.s, ctx.Workspace, ctx.Fields
	expected, err := strconv.Atoi(f["expected_epoch"])
	if err != nil || expected < 0 {
		return nil, refuse(commands.InvalidRequest, "expected_epoch")
	}
	effective, ok := s.formulaEffective(f["effective_from"])
	if !ok {
		return nil, refuse(commands.InvalidRequest, "effective_from")
	}
	view, active, err := h.revisionFor(ctx)
	if err != nil {
		return nil, err
	}
	impact, set, number := view.Impact, view.Set, view.Number
	switch {
	case active.Epoch != expected:
		return nil, refuse(commands.RevisionConflict, "expected_epoch")
	case view.State != formula.StateApprovalRecorded || impact.Approval == nil || impact.Impact.Epoch != active.Epoch:
		return nil, refuse(commands.PrerequisiteFailed, "revision")
	case ctx.User == view.Author:
		return nil, refuse(commands.SelfApprovalDenied)
	case !s.formulaRequestLive(ws, impact.Approval):
		return nil, refuse(commands.PrerequisiteFailed, "approval")
	}
	pairs, err := s.chargeProducer.candidates.formulaPairs(ws, view.Set)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	if formulaManifestDigest(ws, view.Set, view.Number, impact.Impact.Epoch, pairs) != impact.Impact.ManifestDigest {
		return nil, refuse(commands.EvidenceStale)
	}
	bound, err := s.formulaBoundElsewhere(ws, view.Set, view.Number)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	if bound {
		return nil, refuse(commands.PrerequisiteFailed, "pricing_policy")
	}
	request, err := s.approvals.RequestOf(ws, impact.Approval.Request)
	if err != nil {
		return nil, formulaApprovalError(err)
	}
	if !s.holdsRight(request.Requester, gate.RunFormulaImpact, s.clock()) {
		return nil, refuse(commands.PrerequisiteFailed, requesterRevoked)
	}
	evidence := formulaEvidence(view)
	execution := approvals.Execution{ID: formulaExecutionID(impact.Subject), Request: request.Subject.ID, Stage: approvals.StageFormula, Target: formulaApprovalTarget(view.Set, view.Number),
		Digests: map[string]string{}, Amount: request.Subject.Amount, Currency: request.Subject.Currency}
	for kind := range request.Subject.Digests {
		execution.Digests[kind] = evidence[kind]
	}
	actor := approvals.Actor{ID: ctx.User, Kind: approvals.KindHuman}
	host := s.formula
	if host.journal.Size()+formulaCommandMax+formulaLineOverhead > host.bound-host.reserve {
		return nil, refuse(commands.PrerequisiteFailed, formulaJournalRoom)
	}
	executed := false
	err = s.formulaWrite(ctx.User, ctx.Rationale, func(r *formula.Registry) (err error) {
		view, err = r.ActivateAfter(ws, set, number, ctx.User, effective, func() error {
			if _, err := s.approvals.Execute(ws, execution, actor); err != nil {
				return err
			}
			executed = true
			return nil
		})
		return err
	})
	switch {
	case !executed && err != nil:
		return nil, formulaApprovalError(err)
	case !executed:
		return nil, refuse(commands.PrerequisiteFailed, "revision")
	case err != nil:
		return nil, s.formulaActivationFailed(ws, execution.ID, actor, set, number, err)
	}
	if _, rerr := s.approvals.Report(ws, execution.ID, approvals.Outcome{Result: approvals.ResultSucceeded}, actor); rerr != nil {
		s.log.Warn("formula_execution_not_reported", "execution", execution.ID)
	}
	after, _ := s.formula.registry.Active(ws, set)
	return map[string]string{"set": set, "revision": strconv.Itoa(number), "state": view.State, "epoch": strconv.Itoa(after.Epoch),
		"effective_from": effective.Format(time.DateOnly), "execution": execution.ID, "subject_digest": impact.Subject}, nil
}

func (s *Server) formulaActivationFailed(workspace, execution string, actor approvals.Actor, set string, number int, err error) error {
	if errors.Is(err, formula.ErrJournal) {
		s.formula.failed = true
	}
	if _, rerr := s.approvals.Report(workspace, execution, approvals.Outcome{Result: approvals.ResultFailed, Reason: "external_error"}, actor); rerr != nil {
		s.log.Warn("formula_execution_not_reported", "execution", execution)
	}
	s.log.Error("formula_activation_not_recorded", "set", set, "revision", number, "execution", execution)
	if errors.Is(err, formula.ErrJournal) {
		return refuse(commands.DependencyUnavailable)
	}
	return mapFormula(err)
}
