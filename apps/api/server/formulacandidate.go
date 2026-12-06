package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const chargeFormulaSchema = "hb_charge_candidate_v8"

var (
	errFormulaUnavailable  = errors.New("the bound formula revision is not active")
	errFormulaNotEffective = errors.New("the usage period starts before the formula revision is effective")
)

type chargeFormula struct {
	Set      string
	Revision int
	Digest   string
	Epoch    int
}

type candidateFormulas interface {
	bind(workspace string, policy rating.Policy, from time.Time) ([]chargeFormula, error)
	revisions(workspace string, profile decimal.Profile, recorded []chargeFormula) ([]rating.FormulaRevision, error)
}

type formulaCandidates struct{ s *Server }

func policyFormulaRefs(policy rating.Policy) []rating.FormulaRef {
	refs := []rating.FormulaRef{}
	for _, rule := range policy.Rules {
		if rule.Formula != nil {
			refs = append(refs, *rule.Formula)
		}
	}
	return refs
}

func (f formulaCandidates) registry(workspace string) (*formula.Registry, error) {
	s := f.s
	if s.formula == nil || s.formula.failed || workspace != s.bootWorkspace {
		return nil, errFormulaUnavailable
	}
	return s.formula.registry, nil
}

func (f formulaCandidates) bind(workspace string, policy rating.Policy, from time.Time) ([]chargeFormula, error) {
	refs := policyFormulaRefs(policy)
	if len(refs) == 0 {
		return nil, nil
	}
	registry, err := f.registry(workspace)
	if err != nil {
		return nil, err
	}
	seen := map[string]chargeFormula{}
	for _, ref := range refs {
		if prior, ok := seen[ref.Set]; ok {
			if prior.Revision != ref.Revision || prior.Digest != ref.Digest {
				return nil, errFormulaUnavailable
			}
			continue
		}
		active, err := registry.Active(workspace, ref.Set)
		if err != nil || active.Revision != ref.Revision {
			return nil, errFormulaUnavailable
		}
		view, err := registry.Revision(workspace, ref.Set, ref.Revision)
		if err != nil || view.State != formula.StateActive || view.Digest != ref.Digest {
			return nil, errFormulaUnavailable
		}
		if from.Before(view.EffectiveFrom) {
			return nil, errFormulaNotEffective
		}
		seen[ref.Set] = chargeFormula{Set: ref.Set, Revision: ref.Revision, Digest: ref.Digest, Epoch: active.Epoch}
	}
	out := make([]chargeFormula, 0, len(seen))
	for _, use := range seen {
		out = append(out, use)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Set < out[j].Set })
	return out, nil
}

func compiledFormula(registry *formula.Registry, workspace string, profile decimal.Profile, set string, revision int, digest string, epoch int) (rating.FormulaRevision, error) {
	view, err := registry.Revision(workspace, set, revision)
	if err != nil || view.Digest != digest {
		return rating.FormulaRevision{}, errors.Join(formula.ErrNotFound, err)
	}
	content, err := registry.Content(workspace, set, revision)
	if err != nil {
		return rating.FormulaRevision{}, err
	}
	compiled, findings, err := formula.Compile(profile, view.Limits, content)
	if err != nil || len(findings) > 0 || compiled == nil {
		return rating.FormulaRevision{}, errors.Join(formula.ErrInvalid, err)
	}
	return rating.FormulaRevision{Set: set, Revision: revision, Digest: digest, Epoch: epoch, Compiled: compiled}, nil
}

func (f formulaCandidates) revisions(workspace string, profile decimal.Profile, recorded []chargeFormula) ([]rating.FormulaRevision, error) {
	registry, err := f.registry(workspace)
	if err != nil {
		return nil, err
	}
	out := make([]rating.FormulaRevision, 0, len(recorded))
	for _, use := range recorded {
		revision, err := compiledFormula(registry, workspace, profile, use.Set, use.Revision, use.Digest, use.Epoch)
		if err != nil {
			return nil, errFormulaUnavailable
		}
		out = append(out, revision)
	}
	return out, nil
}

func (s *chargeCandidates) bindFormulas(workspace string, policy rating.Policy, from time.Time) ([]chargeFormula, error) {
	if len(policyFormulaRefs(policy)) == 0 {
		return nil, nil
	}
	if s.formulas == nil {
		return nil, errFormulaUnavailable
	}
	return s.formulas.bind(workspace, policy, from)
}

func (s *chargeCandidates) formulaEnvelope(in chargeInput, envelope []byte) error {
	if len(in.Formulas) == 0 || candidateSchema(in) != chargeFormulaSchema {
		return errCandidateConflict
	}
	from, err := time.Parse(time.DateOnly, in.From)
	if err != nil {
		return errCandidateInvalid
	}
	bound, err := s.bindFormulas(in.Workspace, in.Policy, from)
	if err != nil || !reflect.DeepEqual(bound, in.Formulas) {
		return errCandidateConflict
	}
	result, err := rateCandidateInput(in, s.formulas)
	if err != nil {
		return errCandidateConflict
	}
	rebuilt, err := json.Marshal(chargeEnvelope{Schema: chargeFormulaSchema, Input: in, Result: result})
	if err != nil || !bytes.Equal(rebuilt, envelope) {
		return errCandidateConflict
	}
	return nil
}

func (s *chargeCandidates) sealable(schema string, in chargeInput, envelope []byte) bool {
	switch schema {
	case chargeEnvelopeSchema:
		return candidateSchema(in) == chargeEnvelopeSchema
	case chargeFormulaSchema:
		return s.formulaEnvelope(in, envelope) == nil
	case chargeFXSchema:
		return s.fxEnvelope(in, envelope) == nil
	case chargeBillingSchema:
		return s.billing != nil && s.billing(in, envelope) == nil
	}
	return false
}
