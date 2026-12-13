package server

import (
	"bytes"
	"encoding/json"
	"reflect"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func (s *chargeCandidates) fxRebuilt(in chargeInput, result rating.Result) (*fxCaptureResult, error) {
	if in.FX == nil || s.fx == nil {
		return nil, errCandidateConflict
	}
	if err := s.fx.current(in); err != nil {
		return nil, errCandidateConflict
	}
	bound, err := s.fx.bind(in)
	if err != nil || !reflect.DeepEqual(bound, in.FX) {
		return nil, errCandidateConflict
	}
	converted, err := s.fx.convert(in, result)
	if err != nil {
		return nil, errCandidateConflict
	}
	return converted, nil
}

func (s *chargeCandidates) fxEnvelope(in chargeInput, envelope []byte) error {
	if in.FX == nil || candidateSchema(in) != chargeFXSchema || s.fx == nil {
		return errCandidateConflict
	}
	result, err := rateCandidateInput(in, s.formulas)
	if err != nil {
		return errCandidateConflict
	}
	converted, err := s.fxRebuilt(in, result)
	if err != nil {
		return err
	}
	rebuilt, err := json.Marshal(chargeEnvelope{Schema: chargeFXSchema, Input: in, Result: result, FXResult: converted})
	if err != nil || !bytes.Equal(rebuilt, envelope) {
		return errCandidateConflict
	}
	return nil
}
