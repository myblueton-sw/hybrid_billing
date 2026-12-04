package server

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func (s *Server) drainFormulaImpact() int {
	done := 0
	for {
		s.domain.Lock()
		leases, err := s.jobs.Lease(formulaImpactWorker, []string{formulaImpactKind}, 1)
		if err != nil || len(leases) == 0 {
			s.domain.Unlock()
			return done
		}
		s.formulaPart(leases[0])
		s.domain.Unlock()
		done++
	}
}

func (s *Server) formulaPart(lease jobs.Lease) {
	ref := lease.Ref()
	var run *formulaRun
	if s.formula != nil {
		run = s.formula.runs[lease.WorkspaceID+"/"+lease.JobID]
	}
	switch {
	case run == nil || run.start.Workspace != lease.WorkspaceID:
		_, _ = s.jobs.Fail(ref, impactLost, true)
		return
	case run.reason != "":
		_, _ = s.jobs.Fail(ref, run.reason, true)
		return
	case s.faulty("formula-impact-part"):
		run.reason = impactPartFailed
		_, _ = s.jobs.Fail(ref, run.reason, true)
		return
	}
	from, to := taskSpan(lease.Input)
	if from < 0 || to < from || to > len(run.pairs) {
		run.reason = impactPartFailed
		_, _ = s.jobs.Fail(ref, run.reason, true)
		return
	}
	results := make([]formulaSubject, 0, to-from)
	for _, pair := range run.pairs[from:to] {
		subject, current := s.formulaSubject(run, pair)
		if !current {
			run.reason = impactStale
			_, _ = s.jobs.Fail(ref, run.reason, true)
			return
		}
		results = append(results, subject)
	}
	run.parts[from/formula.PartSize] = results
	if len(run.parts) < run.count {
		_, _ = s.jobs.Complete(ref, formulaPartEvaluated)
		return
	}
	reason, unknown := s.finishImpact(run)
	switch {
	case unknown:
		run.reason = reason
		_, _ = s.jobs.Unknown(ref, reason)
	case reason != "":
		run.reason = reason
		_, _ = s.jobs.Fail(ref, reason, true)
	default:
		_, _ = s.jobs.Complete(ref, formulaImpactRecorded)
	}
	s.log.Info("formula_impact", "job", run.start.Job, "set", run.start.Set, "revision", run.start.Revision, "outcome", reason)
}

func (s *Server) formulaSubject(run *formulaRun, pair formulaPair) (formulaSubject, bool) {
	c, err := s.chargeProducer.candidates.read(run.start.Workspace, pair.ID)
	if err != nil || c.Digest != pair.Digest || c.Envelope.Input.Workspace != run.start.Workspace {
		return formulaSubject{}, false
	}
	recorded := c.Envelope.Result
	out := formulaSubject{ID: pair.ID, Digest: pair.Digest, Baseline: recorded.Total, Currency: recorded.Currency, State: formula.DifferenceFailed}
	profile, err := decimal.NewProfile(c.Envelope.Input.Profile)
	if err != nil {
		return out, true
	}
	result, err := s.rateUnderImpact(run, profile, c.Envelope.Input, recorded)
	if err != nil {
		return out, true
	}
	for _, trace := range result.Traces {
		for _, step := range trace.Steps {
			if step.Name == rating.StepFormulaHeld {
				out.State = formula.DifferenceWithout
				return out, true
			}
		}
	}
	baseline, berr := decimal.Parse(profile, recorded.Total)
	after, aerr := decimal.Parse(profile, result.Total)
	if berr != nil || aerr != nil || result.Currency != recorded.Currency {
		return out, true
	}
	delta, err := decimal.Sub(profile, after, baseline)
	switch {
	case err != nil:
	case delta.Sign() == 0:
		out.State = formulaUnchanged
	default:
		out.State, out.New, out.Delta = formula.DifferenceChanged, result.Total, delta.String()
	}
	return out, true
}

func (s *Server) rateUnderImpact(run *formulaRun, profile decimal.Profile, in chargeInput, recorded rating.Result) (rating.Result, error) {
	registry, start := s.formula.registry, run.start
	policy := in.Policy
	policy.Rules = append([]rating.Rule(nil), in.Policy.Rules...)
	revisions := []rating.FormulaRevision{}
	seen := map[formulaRevisionKey]bool{}
	for index, rule := range policy.Rules {
		if rule.Formula == nil {
			continue
		}
		ref := *rule.Formula
		epoch, found := start.Epoch, ref.Set == start.Set
		if found {
			ref.Revision, ref.Digest = start.Revision, run.digest
		}
		policy.Rules[index].Formula = &ref
		key := formulaRevisionKey{start.Workspace, ref.Set, ref.Revision}
		if seen[key] {
			continue
		}
		seen[key] = true
		for _, use := range recorded.Formulas {
			if !found && use.Set == ref.Set && use.Revision == ref.Revision && use.Digest == ref.Digest {
				epoch, found = use.Epoch, true
			}
		}
		view, err := registry.Revision(start.Workspace, ref.Set, ref.Revision)
		if err != nil || !found || view.Digest != ref.Digest {
			return rating.Result{}, errors.Join(formula.ErrNotFound, err)
		}
		content, err := registry.Content(start.Workspace, ref.Set, ref.Revision)
		if err != nil {
			return rating.Result{}, err
		}
		compiled, findings, err := formula.Compile(profile, view.Limits, content)
		if err != nil || len(findings) > 0 || compiled == nil {
			return rating.Result{}, errors.Join(formula.ErrInvalid, err)
		}
		revisions = append(revisions, rating.FormulaRevision{Set: ref.Set, Revision: ref.Revision, Digest: ref.Digest, Epoch: epoch, Compiled: compiled})
	}
	compiled, err := rating.CompileWith(profile, in.Limits, policy, revisions)
	if err != nil {
		return rating.Result{}, err
	}
	return compiled.Rate(in.Lines)
}

func (s *Server) finishImpact(run *formulaRun) (string, bool) {
	host, start := s.formula, run.start
	if host.failed || host.registry.Failed() {
		return impactNotRecorded, false
	}
	active, aerr := host.registry.Active(start.Workspace, start.Set)
	view, verr := host.registry.Revision(start.Workspace, start.Set, start.Revision)
	if aerr != nil || verr != nil || active.Epoch != start.Epoch || view.State != run.state || view.Digest != run.digest {
		return impactSuperseded, false
	}
	subjects := []formulaSubject{}
	for index := range run.count {
		subjects = append(subjects, run.parts[index]...)
	}
	impact := formula.Impact{Manifest: start.Job, ManifestDigest: start.Manifest, Epoch: start.Epoch, Coverage: formula.CoverageFull, Evaluated: len(subjects),
		ResultDigest: formulaResultDigest(start.Manifest, subjects), Currency: run.currency, Requester: start.Actor, Differences: []formula.Difference{}}
	total, _ := decimal.Parse(host.profile, "0")
	for _, subject := range subjects {
		if subject.Currency != run.currency {
			return impactMixedCurrency, false
		}
		switch subject.State {
		case formulaUnchanged:
			continue
		case formula.DifferenceChanged:
			impact.Changed++
			delta, err := decimal.Parse(host.profile, subject.Delta)
			if err == nil && delta.Sign() < 0 {
				delta, err = decimal.Neg(host.profile, delta)
			}
			if err == nil {
				total, err = decimal.Add(host.profile, total, delta)
			}
			if err != nil {
				return impactAmount, false
			}
		case formula.DifferenceWithout:
			impact.WithoutValue++
		default:
			impact.Failed++
		}
		impact.Differences = append(impact.Differences, formula.Difference{Subject: subject.ID, SubjectDigest: subject.Digest, State: subject.State,
			Baseline: subject.Baseline, New: subject.New, Delta: subject.Delta})
	}
	impact.Absolute = total.String()
	err := s.formulaWrite(start.Actor, start.Reason, func(r *formula.Registry) error {
		_, err := r.RecordImpact(start.Workspace, start.Set, start.Revision, start.Actor, impact)
		return err
	})
	switch {
	case err == nil:
		if previous := view.Impact; previous != nil {
			if now, _ := host.registry.Revision(start.Workspace, start.Set, start.Revision); now.Impact != nil && now.Impact.Subject != previous.Subject {
				s.supersedeFormulaRequest(start.Workspace, previous.Subject)
			}
		}
		return "", false
	case errors.Is(err, formula.ErrJournal):
		return impactJournalUnknown, true
	case errors.Is(err, formula.ErrAmount):
		return impactAmount, false
	}
	return impactNotRecorded, false
}
