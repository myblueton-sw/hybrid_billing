package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func (s *chargeCandidates) financialCandidate(workspace, id string) (chargeCandidate, error) {
	value, _, err := s.financialRecord(workspace, id)
	return value, err
}

func (s *chargeCandidates) financialRecord(workspace, id string) (chargeCandidate, []byte, error) {
	if !validRequestID(workspace) || !validRequestID(id) {
		return chargeCandidate{}, nil, errCandidateInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record, found := s.records[[2]string{workspace, id}]
	if !found {
		return chargeCandidate{}, nil, errCandidateMissing
	}
	if len(record.envelope) > candidateBytes || len(record.input) > candidateBytes {
		return chargeCandidate{}, nil, errCandidateLimit
	}
	sum := sha256.Sum256(record.envelope)
	if hex.EncodeToString(sum[:]) != record.digest {
		return chargeCandidate{}, nil, errCandidateConflict
	}
	value, err := decodeCandidate(record)
	if err != nil {
		return chargeCandidate{}, nil, err
	}
	input, err := json.Marshal(value.Envelope.Input)
	if err != nil {
		return chargeCandidate{}, nil, err
	}
	if !bytes.Equal(input, record.input) {
		return chargeCandidate{}, nil, errCandidateConflict
	}
	return value, bytes.Clone(record.envelope), nil
}

func billingMembers(in *chargeInput, use *chargeBindingUse, approved pricingpolicy.Record, last time.Time) {
	period := rating.Period{From: in.Normalized.Binding.From, To: last.AddDate(0, 0, 1).Format(time.DateOnly)}
	in.Period, in.Binding = &period, use
	if template := approved.Proposal.Template; template != nil {
		copied := *template
		in.Template = &copied
	}
}

func (s *Server) billingEvidenceLocked(workspace, candidateID string, in chargeInput, from, end time.Time) (candidateCaptureBinding, *chargeBindingUse, pricingpolicy.Record, error) {
	r, recorded := s.chargeProducer.pricingPolicies, in.Normalized.Pricing
	if in.Binding == nil || recorded == nil {
		return candidateCaptureBinding{}, nil, pricingpolicy.Record{}, errCandidateConflict
	}
	policy, err := r.CheckEvidence(recorded.Proposal.Spec.Scope, recorded.Proposal.ID, recorded.Digest, from, end)
	if err != nil || !sameVersion(policy, *recorded) {
		return candidateCaptureBinding{}, nil, pricingpolicy.Record{}, errCandidateConflict
	}
	mapping, err := r.Record(workspace, in.Binding.Binding.ID)
	if err != nil {
		return candidateCaptureBinding{}, nil, pricingpolicy.Record{}, errCandidateConflict
	}
	owned, use, err := s.billingCapture(workspace, candidateID, policy, mapping, in.Normalized.Run)
	if err != nil {
		return candidateCaptureBinding{}, nil, pricingpolicy.Record{}, errCandidateConflict
	}
	return owned, use, *recorded, nil
}

func sameVersion(current, recorded pricingpolicy.Record) bool {
	return current.Digest == recorded.Digest && reflect.DeepEqual(current.Proposal, recorded.Proposal) && reflect.DeepEqual(current.Approval, recorded.Approval)
}

func (s *Server) billingEnvelope(in chargeInput, envelope []byte) error {
	p := s.chargeProducer
	recorded := in.Normalized.Pricing
	if p == nil || p.pricingPolicies == nil || in.Period == nil || in.Binding == nil || recorded == nil || candidateSchema(in) != chargeBillingSchema || !s.pricingUsable() {
		return errCandidateConflict
	}
	from, e1 := time.Parse(time.DateOnly, in.Period.From)
	end, e2 := time.Parse(time.DateOnly, in.Period.To)
	if e1 != nil || e2 != nil {
		return errCandidateConflict
	}
	r := p.pricingPolicies
	policy, err := r.CheckEvidence(recorded.Proposal.Spec.Scope, recorded.Proposal.ID, recorded.Digest, from, end)
	if err != nil || !sameVersion(policy, *recorded) || !reflect.DeepEqual(policy.Proposal.Template, in.Template) {
		return errCandidateConflict
	}
	mapping, err := r.Binding(recorded.Proposal.Spec.Scope, from, end)
	if err != nil || (pricingpolicy.Ref{ID: mapping.Proposal.ID, Number: mapping.Proposal.Number, Digest: mapping.Digest}) != in.Binding.Binding {
		return errCandidateConflict
	}
	result, err := rateCandidateInput(in, nil)
	if err != nil {
		return errCandidateConflict
	}
	var converted *fxCaptureResult
	if in.FX != nil {
		if converted, err = p.candidates.fxRebuilt(in, result); err != nil {
			return errCandidateConflict
		}
	}
	rebuilt, err := json.Marshal(chargeEnvelope{Schema: chargeBillingSchema, Input: in, Result: result, FXResult: converted})
	if err != nil || !bytes.Equal(rebuilt, envelope) {
		return errCandidateConflict
	}
	return nil
}

func financialEvidenceBytes(kind string, value any) ([]byte, error) {
	return json.Marshal(struct {
		Schema, Kind string
		Value        any
	}{"hb_financial_evidence_v1", kind, value})
}

func financialEvidenceDigest(kind string, value any) (string, error) {
	data, err := financialEvidenceBytes(kind, value)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

type financialEvidence struct {
	Subject  approvals.Subject
	Input    chargeInput
	Envelope []byte
	Wrappers map[string][]byte
	Target   string
}

func (s *Server) financialSubjectLocked(workspace, request, candidateID, digest string) (approvals.Subject, error) {
	e, err := s.financialEvidenceLocked(workspace, request, candidateID, digest)
	return e.Subject, err
}

func (s *Server) financialEvidenceLocked(workspace, request, candidateID, digest string) (financialEvidence, error) {
	if s.cfg.Seed != SeedSample || s.chargeProducer == nil || s.approvals == nil {
		return financialEvidence{}, commands.Fail(commands.UnsupportedCapability)
	}
	if workspace != s.bootWorkspace || !validRequestID(request) {
		return financialEvidence{}, errCandidateInvalid
	}
	p := s.chargeProducer
	value, envelope, err := p.candidates.financialRecord(workspace, candidateID)
	if err != nil {
		return financialEvidence{}, err
	}
	in, origin := value.Envelope.Input, value.Envelope.Input.Normalized
	if value.Envelope.Schema != "hb_charge_candidate_v7" && value.Envelope.Schema != chargeFormulaSchema && value.Envelope.Schema != chargeFXSchema && value.Envelope.Schema != chargeBillingSchema || value.Envelope.Schema != candidateSchema(in) || in.Workspace != workspace || in.ID != candidateID || value.Digest != digest || !candidateForm(in) || !validCandidateInput(in) || !validRequestID(origin.CaptureAuthor) || origin.InputEligibility == nil || origin.Pricing == nil || !value.Envelope.Result.NoRuleHeld || len(value.Envelope.Result.Excluded) != 0 {
		return financialEvidence{}, errCandidateInvalid
	}
	if err := s.fxCandidateUsable(in); err != nil {
		return financialEvidence{}, err
	}
	actual, err := normalizedDigest(value.Envelope)
	if err != nil {
		return financialEvidence{}, err
	}
	if actual != digest {
		return financialEvidence{}, errCandidateConflict
	}
	from, e1 := time.Parse(time.DateOnly, in.From)
	last, e2 := time.Parse(time.DateOnly, in.To)
	if e1 != nil || e2 != nil || last.AddDate(0, 0, 1).Year() > 9999 {
		return financialEvidence{}, errCandidateInvalid
	}
	if p.pricingPolicies == nil {
		return financialEvidence{}, errCandidateConflict
	}
	if !s.pricingUsable() {
		return financialEvidence{}, commands.Fail(commands.DependencyUnavailable)
	}
	var owned candidateCaptureBinding
	var use *chargeBindingUse
	var policy pricingpolicy.Record
	if value.Envelope.Schema == chargeBillingSchema {
		owned, use, policy, err = s.billingEvidenceLocked(workspace, candidateID, in, from, last.AddDate(0, 0, 1))
	} else if owned, err = p.captureBinding(workspace, origin.Binding.ID); err == nil {
		policy, err = p.pricingPolicies.CheckEvidence(owned.Scope, origin.Pricing.Proposal.ID, origin.Pricing.Digest, from, last.AddDate(0, 0, 1))
	}
	if err != nil {
		return financialEvidence{}, err
	}
	if owned.SourceRun != origin.Run || !reflect.DeepEqual(policy, *origin.Pricing) {
		return financialEvidence{}, errCandidateConflict
	}
	input, err := s.currentCaptureInputLocked(workspace, origin.InputEligibility.Review.ID, origin.InputEligibility.Review.Evidence.Digest, origin.InputEligibility.Publication.Revision, owned, policy)
	if err != nil {
		return financialEvidence{}, err
	}
	b := owned.Binding
	b.Policy, b.Profile, b.Limits = policy.Proposal.Spec.Policy, policy.Proposal.Spec.Profile, policy.Proposal.Spec.Limits
	rebuilt, err := p.prepareEvidenceInputLocked(workspace, owned.SourceRun, candidateID, b, &policy, input, origin.CaptureAuthor)
	if err != nil {
		return financialEvidence{}, err
	}
	if use != nil {
		billingMembers(&rebuilt, use, policy, last)
	}
	if rebuilt.Formulas, err = p.candidates.bindFormulas(workspace, rebuilt.Policy, from); err != nil {
		return financialEvidence{}, errCandidateConflict
	}
	rebuilt.FX = fxCorrecting(in.FX)
	if rebuilt.FX, err = p.candidates.bindFX(rebuilt); err != nil {
		return financialEvidence{}, errCandidateConflict
	}
	if !reflect.DeepEqual(rebuilt, in) {
		return financialEvidence{}, errCandidateConflict
	}
	result, err := rateCandidateInput(in, p.candidates.formulas)
	if err != nil {
		return financialEvidence{}, err
	}
	if !reflect.DeepEqual(result, value.Envelope.Result) {
		return financialEvidence{}, errCandidateConflict
	}
	amount, currency := result.Total, result.Currency
	if in.FX != nil || value.Envelope.FXResult != nil {
		if in.FX == nil || p.candidates.fx == nil {
			return financialEvidence{}, errCandidateConflict
		}
		converted, err := p.candidates.fx.convert(in, result)
		if err != nil || !reflect.DeepEqual(converted, value.Envelope.FXResult) {
			return financialEvidence{}, errCandidateConflict
		}
		amount, currency = converted.Total, converted.Currency
	}
	financialPolicy, err := s.currentOwnedFinancialPolicyLocked(workspace)
	if err != nil {
		return financialEvidence{}, err
	}
	target, err := financialSubjectTarget(in)
	if err != nil {
		return financialEvidence{}, err
	}
	subject := approvals.Subject{ID: request, Stage: approvals.StageCharge, Target: "financial-target-" + target, Author: origin.CaptureAuthor, Amount: amount, Currency: currency, Digests: map[string]string{}}
	wrappers, err := financialWrappers(origin, input, policy)
	if err != nil {
		return financialEvidence{}, err
	}
	for _, kind := range financialPolicy.Required {
		if kind == "result" {
			subject.Digests[kind] = digest
			continue
		}
		data, known := wrappers[kind]
		if !known {
			return financialEvidence{}, commands.Fail(commands.PrerequisiteFailed)
		}
		hash := sha256.Sum256(data)
		subject.Digests[kind] = hex.EncodeToString(hash[:])
	}
	prepared, err := s.approvals.PrepareSubject(subject)
	if err != nil {
		return financialEvidence{}, err
	}
	if prepared.Amount != subject.Amount {
		return financialEvidence{}, errCandidateInvalid
	}
	return financialEvidence{Subject: prepared, Input: in, Envelope: envelope, Wrappers: wrappers, Target: target}, nil
}

func financialWrappers(origin normalizedOrigin, input *candidateInputProvenance, policy pricingpolicy.Record) (map[string][]byte, error) {
	values := map[string]any{
		"input": input,
		"rule":  policy,
		"mapping": struct {
			Target, Mapping string
			Key             normalize.MappingKey
			Revision        uint64
		}{origin.TargetDigest, origin.MappingDigest, origin.Mapping, origin.MappingRevision},
		"attribution": struct {
			Contract  organizations.ContractRevision
			Profile   organizations.BillingProfile
			Document  organizations.DocumentKey
			Lifecycle candidateLifecycle
			Target    pricingpolicy.Target
		}{origin.Contract, origin.BillingProfile, origin.Document, origin.Lifecycle, policy.Proposal.Target},
	}
	out := make(map[string][]byte, len(values))
	for kind, value := range values {
		data, err := financialEvidenceBytes(kind, value)
		if err != nil {
			return nil, err
		}
		out[kind] = data
	}
	return out, nil
}

func financialSubjectTarget(in chargeInput) (string, error) {
	b := in.Normalized.Binding
	return normalizedDigest(struct {
		Schema, Workspace, Customer, Entity, Contract, BillingProfile, Provider, Account, Period, From, To string
	}{"hb_financial_target_v1", in.Workspace, in.Customer, in.Entity, b.Contract, b.BillingProfile, b.Provider, b.Scope, b.Period, in.From, in.To})
}
