package server

import (
	"bytes"
	"encoding/json"
	"reflect"
)

func (s *chargeCandidates) fxEnvelope(in chargeInput, envelope []byte) error {
	if in.FX == nil || candidateSchema(in) != chargeFXSchema || s.fx == nil {
		return errCandidateConflict
	}
	if err := s.fx.current(in); err != nil {
		return errCandidateConflict
	}
	bound, err := s.fx.bind(in)
	if err != nil || !reflect.DeepEqual(bound, in.FX) {
		return errCandidateConflict
	}
	result, err := rateCandidateInput(in, s.formulas)
	if err != nil {
		return errCandidateConflict
	}
	converted, err := s.fx.convert(in, result)
	if err != nil {
		return errCandidateConflict
	}
	rebuilt, err := json.Marshal(chargeEnvelope{Schema: chargeFXSchema, Input: in, Result: result, FXResult: converted})
	if err != nil || !bytes.Equal(rebuilt, envelope) {
		return errCandidateConflict
	}
	return nil
}
