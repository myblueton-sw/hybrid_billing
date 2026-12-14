package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	captureInputNotEligible    = "input_review_not_eligible"
	captureInputMismatch       = "input_review_mismatch"
	formulaCaptureUnavailable  = "formula_unavailable"
	formulaCaptureNotEffective = "formula_not_effective"
)

var captureReasons = []string{captureInputNotEligible, captureInputMismatch, formulaCaptureUnavailable, formulaCaptureNotEffective,
	billingLink, billingInForce, billingPeriod, billingQuarterly, billingRuns, billingSellable, billingQuanta, billingTemplate, billingFields, billingFX, billingFormula, billingCredit, billingFlat,
	rating.ClassNotEligible, rating.NoRule, rating.CostNotKnown, rating.QuantityNotKnown, rating.AliasNotEffective, rating.PriceNotEffective, rating.RuleHeld,
	fxCaptureUnavailable, fxCaptureFormula, fxCaptureAmbiguous, fxCaptureHeld, fxCaptureUnconverted, fxUnapproved, fxCorrectionUnknown, fxCorrectionUnconverted, fxCorrectionVoided, sourceCurrencyMixed}

type candidateCaptureBinding struct {
	Scope     pricingpolicy.Scope
	SourceRun string
	Binding   normalizedBinding
}

type candidateInputProvenance struct {
	Review           inputreview.Record
	Publication      inputreview.Publication
	SourceRun        string
	Document         string
	DocumentRevision int
	DocumentDigest   string
	ComparisonDigest string
	BindingDigest    string
}

func (p *normalizedCharges) retainCaptureBindingLocked(workspace, run string, b normalizedBinding) error {
	if !validRequestID(workspace) || !validRequestID(run) || !validRequestID(b.ID) || !validRequestID(b.Version) || b.SourceMode != "synthetic" {
		return errCandidateInvalid
	}
	contract, _, document, err := p.attribution(workspace, b)
	if err != nil {
		return err
	}
	var empty normalizedBinding
	b.Policy, b.Profile, b.Limits = empty.Policy, empty.Profile, empty.Limits
	value := candidateCaptureBinding{Scope: pricingpolicy.Scope{Workspace: workspace, Customer: contract.CustomerID, Entity: document.IssuerLegalEntityID, Contract: b.Contract, BillingProfile: b.BillingProfile}, SourceRun: run, Binding: b}
	body, err := json.Marshal(value)
	if err != nil || len(body) > candidateBytes {
		return errCandidateInvalid
	}
	key := [2]string{workspace, b.ID}
	if prior, ok := p.captureBindings[key]; ok {
		if !bytes.Equal(prior, body) {
			return errCandidateConflict
		}
		return nil
	}
	if len(p.captureBindings) >= 1000 {
		return errCandidateLimit
	}
	if p.captureBindings == nil {
		p.captureBindings = make(map[[2]string][]byte)
	}
	p.captureBindings[key] = body
	return nil
}

func (p *normalizedCharges) captureBinding(workspace, id string) (candidateCaptureBinding, error) {
	var out candidateCaptureBinding
	body, ok := p.captureBindings[[2]string{workspace, id}]
	if !ok {
		return out, errCandidateMissing
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return out, err
	}
	if out.Scope.Workspace != workspace || out.Binding.ID != id {
		return out, errCandidateInvalid
	}
	return out, nil
}

func validCandidateInput(in chargeInput) bool {
	p := in.Normalized.InputEligibility
	if author := in.Normalized.CaptureAuthor; author != "" && (!validRequestID(author) || p == nil) {
		return false
	}
	if p == nil {
		return true
	}
	r, publication := p.Review, p.Publication
	scope := inputreview.Scope{Workspace: in.Workspace, Provider: in.Normalized.Binding.Provider, Account: in.Normalized.Binding.Scope, Period: in.Normalized.Binding.Period}
	return in.Normalized.Pricing != nil && in.Policy.CostBasis == rating.Billed && r.State == inputreview.Eligible && r.Evidence.Verdict == inputreview.Match && r.Decision != nil &&
		r.Evidence.Scope == scope && publication.Scope == scope && publication.Record == r.ID && publication.Digest == r.Evidence.Digest && r.Decision.Digest == r.Evidence.Digest &&
		publication.Revision > 0 && publication.Revision <= inputreview.MaxRevision && publication.Revision == r.Decision.ScopeRevision &&
		p.SourceRun == in.Normalized.Run && validRequestID(p.Document) && p.DocumentRevision > 0 && len(p.DocumentDigest) == 64 && len(p.ComparisonDigest) == 64 && len(p.BindingDigest) == 64
}

func (s *Server) eligibleCaptureInput(ctx commands.Context, owned candidateCaptureBinding, policy pricingpolicy.Record) (*candidateInputProvenance, error) {
	if s.inputReviews == nil || s.inputReviews.producer != s.chargeProducer {
		return nil, commands.Fail(commands.UnsupportedCapability)
	}
	revision, err := strconv.ParseUint(ctx.Fields["scope_revision"], 10, 32)
	if err != nil || revision == 0 || strconv.FormatUint(revision, 10) != ctx.Fields["scope_revision"] {
		return nil, commands.Fail(commands.InvalidRequest, "scope_revision")
	}
	return s.currentCaptureInputLocked(ctx.Workspace, ctx.Fields["input_review"], ctx.Fields["input_digest"], revision, owned, policy)
}

func (s *Server) currentCaptureInputLocked(workspace, review, digest string, revision uint64, owned candidateCaptureBinding, policy pricingpolicy.Record) (*candidateInputProvenance, error) {
	r := s.inputReviews
	if r == nil || r.producer != s.chargeProducer {
		return nil, commands.Fail(commands.UnsupportedCapability)
	}
	if revision == 0 || revision > inputreview.MaxRevision {
		return nil, commands.Fail(commands.InvalidRequest)
	}
	record, err := r.registry.Record(workspace, review)
	if err != nil {
		return nil, inputReviewError(err)
	}
	b := owned.Binding
	scope := inputreview.Scope{Workspace: workspace, Provider: b.Provider, Account: b.Scope, Period: b.Period}
	if record.State != inputreview.Eligible || record.Decision == nil || record.Evidence.Verdict != inputreview.Match {
		return nil, refuse(commands.PrerequisiteFailed, captureInputNotEligible)
	}
	if record.Evidence.Scope != scope || record.Evidence.Digest != digest || record.Decision.Digest != record.Evidence.Digest || record.Decision.ScopeRevision != revision {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	publication, err := r.registry.Current(scope)
	if err != nil {
		return nil, inputReviewError(err)
	}
	if publication.Record != record.ID || publication.Digest != record.Evidence.Digest || publication.Revision != revision {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	fresh, _, err := r.currentEvidenceLocked(workspace, record.Evidence.Run)
	if err != nil {
		return nil, inputReviewError(err)
	}
	if !reflect.DeepEqual(fresh, record.Evidence) {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	held := r.bindings[[2]string{workspace, record.Evidence.Run}]
	if held == nil || held.SourceRun != owned.SourceRun || held.Document.Scope != scope || held.Document.Basis != normalize.Billed || policy.Proposal.Spec.Policy.CostBasis != rating.Billed || held.Document.Currency != policy.Proposal.Spec.Policy.Currency {
		return nil, refuse(commands.PrerequisiteFailed, captureInputMismatch)
	}
	b.Policy = policy.Proposal.Spec.Policy
	cost, err := r.costField(held, b)
	if err != nil || held.Document.Field != cost {
		return nil, refuse(commands.PrerequisiteFailed, captureInputMismatch)
	}
	return &candidateInputProvenance{Review: record, Publication: publication, SourceRun: owned.SourceRun, Document: held.Document.ID, DocumentRevision: held.Document.Revision, DocumentDigest: held.Digest, ComparisonDigest: held.Comparison, BindingDigest: held.Print}, nil
}

func (h pricingPolicyCommand) capture(ctx commands.Context) (commands.Outcome, error) {
	p := h.s.chargeProducer
	if record, err := p.pricingPolicies.Record(ctx.Workspace, ctx.Fields["policy"]); err == nil && record.Proposal.Kind != "" {
		return h.captureVersioned(ctx, record)
	}
	owned, err := p.captureBinding(ctx.Workspace, ctx.Fields["binding"])
	if err != nil {
		return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
	}
	policy, err := p.pricingPolicies.Record(ctx.Workspace, ctx.Fields["policy"])
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	if policy.Proposal.Spec.Scope != owned.Scope {
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	}
	input, err := h.s.eligibleCaptureInput(ctx, owned, policy)
	if err != nil {
		return commands.Outcome{}, err
	}
	candidate, err := p.captureGovernedInputLocked(p.pricingPolicies, owned.Scope, ctx.Fields["policy"], ctx.Fields["policy_digest"], ctx.User, owned.SourceRun, ctx.Target, owned.Binding, input, ctx.User, ctx.Fields["corrects"])
	reason := ""
	switch {
	case errors.Is(err, errFormulaUnavailable):
		reason = formulaCaptureUnavailable
	case errors.Is(err, errFormulaNotEffective):
		reason = formulaCaptureNotEffective
	}
	var refused *fxCaptureError
	switch {
	case reason != "":
		h.s.log.Info("formula_capture_refused", "reason", reason, "candidate", ctx.Target, "user", ctx.User)
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, reason)
	case errors.Is(err, errCandidateLive):
		return commands.Outcome{}, commands.Fail(commands.RevisionConflict)
	case errors.As(err, &refused):
		h.s.log.Info("fx_capture_refused", "reason", refused.reason, "candidate", ctx.Target, "user", ctx.User)
		return commands.Outcome{}, refuse(refused.code, refused.reason)
	case err != nil:
		return commands.Outcome{}, pricingPolicyError(err)
	}
	return commands.Outcome{ResultRevision: h.s.Next(), BusinessState: "captured", Fields: map[string]string{"mode": "synthetic", "candidate": ctx.Target, "digest": candidate.Digest, "receipt": "historical_capture"}}, nil
}

func (f fxCandidates) corrected(workspace, request string) string {
	if b, known := f.s.financialCharges[request]; known && b.Workspace == workspace {
		return b.Candidate
	}
	return ""
}

func (s *Server) fxRetired(workspace, snapshot string) bool {
	if s.fxUnavailable() || workspace != s.bootWorkspace {
		return false
	}
	snap, err := s.fx.registry.Snapshot(workspace, snapshot)
	return err == nil && (snap.State == fx.SnapshotWithdrawn || snap.State == fx.SnapshotStale || snap.State == fx.SnapshotRecheckPending)
}

var billingFieldNames = map[string]bool{"class": true, "quantity": true, "sku": true, "service": true, "group": true}

func billingError(err error) error {
	var refused *billingRefusal
	if errors.As(err, &refused) {
		return refuse(refused.code, refused.reasons...)
	}
	return pricingPolicyError(err)
}

func (h pricingPolicyCommand) captureVersioned(ctx commands.Context, policy pricingpolicy.Record) (commands.Outcome, error) {
	s, p := h.s, h.s.chargeProducer
	r := p.pricingPolicies
	if policy.Proposal.Kind != pricingpolicy.KindPolicy {
		return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
	}
	mapping, err := r.Record(ctx.Workspace, ctx.Fields["binding"])
	if err == nil && mapping.Proposal.Kind != pricingpolicy.KindBinding {
		err = pricingpolicy.ErrNotFound
	}
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	if mapping.Proposal.Spec.Scope != policy.Proposal.Spec.Scope {
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	}
	reviews := s.inputReviews
	if reviews == nil || reviews.producer != p {
		return commands.Outcome{}, commands.Fail(commands.UnsupportedCapability)
	}
	review, err := reviews.registry.Record(ctx.Workspace, ctx.Fields["input_review"])
	if err != nil {
		return commands.Outcome{}, inputReviewError(err)
	}
	held := reviews.bindings[[2]string{ctx.Workspace, review.Evidence.Run}]
	if held == nil {
		return commands.Outcome{}, refuse(commands.PrerequisiteFailed, captureInputNotEligible)
	}
	owned, use, err := s.billingCapture(ctx.Workspace, ctx.Target, policy, mapping, held.SourceRun)
	var candidate chargeCandidate
	if err == nil {
		input, failure := s.eligibleCaptureInput(ctx, owned, policy)
		if failure != nil {
			return commands.Outcome{}, failure
		}
		candidate, err = p.captureBillingLocked(r, owned.Scope, ctx.Fields["policy"], ctx.Fields["policy_digest"], ctx.User, owned.SourceRun, ctx.Target, owned.Binding, input, ctx.User, ctx.Fields["corrects"], use)
	}
	if err != nil {
		var refused *billingRefusal
		var converting *fxCaptureError
		switch {
		case errors.As(err, &refused):
			s.log.Info("billing_capture_refused", "code", string(refused.code), "reasons", strings.Join(refused.reasons, ","), "candidate", ctx.Target, "user", ctx.User)
		case errors.As(err, &converting):
			s.log.Info("fx_capture_refused", "reason", converting.reason, "candidate", ctx.Target, "user", ctx.User)
			return commands.Outcome{}, refuse(converting.code, converting.reason)
		}
		return commands.Outcome{}, billingError(err)
	}
	fields := map[string]string{"mode": "synthetic", "candidate": ctx.Target, "digest": candidate.Digest, "receipt": "historical_capture", "schema": candidate.Envelope.Schema,
		"binding": use.Binding.ID, "binding_version": strconv.Itoa(use.Binding.Number), "binding_digest": use.Binding.Digest, "run": use.Run}
	if bound, converted := candidate.Envelope.Input.FX, candidate.Envelope.FXResult; bound != nil && converted != nil {
		fields["fx_snapshot"], fields["fx_snapshot_digest"], fields["converted_total"], fields["converted_currency"] = bound.Snapshot, bound.Digest, converted.Total, converted.Currency
	}
	if err := notSoldFields(candidate.Envelope.Input, candidate.Envelope.Result, fields); err != nil {
		return commands.Outcome{}, commands.Fail(commands.DependencyUnavailable)
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: "captured", Fields: fields}, nil
}

func (s *Server) billingCapture(workspace, candidate string, policy, mapping pricingpolicy.Record, run string) (candidateCaptureBinding, *chargeBindingUse, error) {
	p := s.chargeProducer
	r := p.pricingPolicies
	scope := policy.Proposal.Spec.Scope
	links, err := r.Links(workspace)
	if err != nil {
		return candidateCaptureBinding{}, nil, err
	}
	var found []pricingpolicy.BindingLink
	for _, link := range links {
		if link.Scope == scope && link.Run == run {
			found = append(found, link)
		}
	}
	if len(found) != 1 {
		return candidateCaptureBinding{}, nil, billingRefused(billingLink)
	}
	link := found[0]
	if link.Binding.ID != mapping.Proposal.ID {
		return candidateCaptureBinding{}, nil, pricingpolicy.ErrConflict
	}
	inForce, err := r.Binding(scope, link.From, link.To)
	if errors.Is(err, pricingpolicy.ErrNotFound) || err == nil && (inForce.Proposal.ID != link.Binding.ID || inForce.Digest != link.Binding.Digest || inForce.Proposal.Binding == nil) {
		return candidateCaptureBinding{}, nil, billingRefused(billingInForce)
	}
	if err != nil {
		return candidateCaptureBinding{}, nil, err
	}
	if err := s.billingPeriod(scope, link.From, link.To); err != nil {
		return candidateCaptureBinding{}, nil, err
	}
	m := *inForce.Proposal.Binding
	if err := p.singleRun(workspace, m, link); err != nil {
		return candidateCaptureBinding{}, nil, err
	}
	from, last := link.From.UTC().Format(time.DateOnly), link.To.UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	live, err := p.candidates.live(workspace, scope.Contract, "", from, last, []string{candidate}, nil, r)
	if err != nil {
		return candidateCaptureBinding{}, nil, err
	}
	if live {
		return candidateCaptureBinding{}, nil, &billingRefusal{code: commands.RevisionConflict}
	}
	terms := policy.Proposal.Spec.Policy
	if m.Outcome != "" && len(terms.Sellable) == 0 {
		return candidateCaptureBinding{}, nil, billingRefused(billingSellable)
	}
	if quantum, ok := s.pricingGuards().Quanta[terms.Currency]; !ok || quantum != terms.Quantum {
		return candidateCaptureBinding{}, nil, billingRefused(billingQuanta)
	}
	if t := policy.Proposal.Template; t != nil {
		template, err := r.Record(workspace, t.ID)
		if err != nil || template.State == pricingpolicy.Revoked || template.Digest != t.Digest {
			return candidateCaptureBinding{}, nil, billingRefused(billingTemplate)
		}
	}
	view, err := p.normal.Run(workspace, run)
	if err != nil {
		return candidateCaptureBinding{}, nil, err
	}
	revision, err := strconv.ParseUint(m.MappingRevision, 10, 64)
	if err != nil || strconv.FormatUint(revision, 10) != m.MappingRevision || m.Fields["class"] == "" {
		return candidateCaptureBinding{}, nil, billingRefused(billingFields)
	}
	var classes []normalizedClass
	for value, class := range m.Classes {
		classes = append(classes, normalizedClass{Source: value, Class: class})
	}
	sort.Slice(classes, func(i, j int) bool { return classes[i].Source < classes[j].Source })
	for name := range m.Fields {
		if !billingFieldNames[name] {
			return candidateCaptureBinding{}, nil, billingRefused(billingFields)
		}
	}
	target := policy.Proposal.Target
	b := normalizedBinding{SourceMode: "synthetic", SourceVersion: m.SourceVersion, ID: inForce.Proposal.ID, Version: strconv.Itoa(inForce.Proposal.Number), Provider: m.Provider, Scope: link.Account,
		Period: view.Spec.Input.Period, MappingRevision: revision, Contract: scope.Contract, ContractRevision: target.ContractRevision, BillingProfile: scope.BillingProfile, BillingRevision: target.BillingRevision,
		From: from, To: last, Class: m.Fields["class"], Classes: classes, Quantity: m.Fields["quantity"], SKU: m.Fields["sku"], Service: m.Fields["service"], Group: m.Fields["group"], Usage: m.Usage, Outcome: m.Outcome}
	use := &chargeBindingUse{Binding: link.Binding, Run: run, Account: link.Account, From: from, To: link.To.UTC().Format(time.DateOnly)}
	return candidateCaptureBinding{Scope: scope, SourceRun: run, Binding: b}, use, nil
}

func (p *normalizedCharges) singleRun(workspace string, m pricingpolicy.BindingMapping, link pricingpolicy.BindingLink) error {
	ids, _, err := p.normal.RunIDs(workspace)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == link.Run {
			continue
		}
		view, err := p.normal.Run(workspace, id)
		if err != nil {
			return err
		}
		spec := view.Spec
		if spec.Window == nil || spec.Mapping.Provider != m.Provider || spec.Mapping.Target != p.targetFor(m.SourceVersion).ID || !slices.Contains(m.Accounts, spec.Input.Scope) || !spec.Window.From.Before(link.To) || !link.From.Before(spec.Window.To) {
			continue
		}
		standing, err := p.normal.Standing(workspace, id)
		if err != nil {
			return err
		}
		if standing == normalize.Counted {
			return billingRefused(billingRuns)
		}
	}
	return nil
}
