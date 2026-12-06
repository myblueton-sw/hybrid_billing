package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const (
	fxCorrectionUnknown     = "fx_correction_unknown"
	fxCorrectionUnrequested = "fx_correction_unrequested"
	fxCorrectionNotCurrent  = "fx_correction_not_current"
	fxCorrectionUnconverted = "fx_correction_unconverted"
	fxReversalUnwired       = "fx_reversal_unwired"
	fxCorrectionVoided      = "fx_correction_voided"
)

func fxUse(b *fxBinding) string {
	if b != nil && b.Corrects != "" {
		return fx.UseCorrection
	}
	return fx.UseBilling
}

func fxCorrecting(b *fxBinding) *fxBinding {
	if b == nil || b.Corrects == "" {
		return nil
	}
	return &fxBinding{Corrects: b.Corrects}
}

func (f fxCandidates) original(in chargeInput) (*fxBinding, error) {
	unknown := fxRefusal(commands.PrerequisiteFailed, fxCorrectionUnknown)
	b, known := f.s.financialCharges[in.FX.Corrects]
	if !known || b.Workspace != in.Workspace || f.s.chargeProducer == nil {
		return nil, unknown
	}
	value, _, err := f.s.chargeProducer.candidates.financialRecord(in.Workspace, b.Candidate)
	if err != nil || value.Digest != b.CandidateDigest || value.Envelope.Input.FX == nil {
		return nil, unknown
	}
	was, e1 := financialSubjectTarget(value.Envelope.Input)
	now, e2 := financialSubjectTarget(in)
	if e1 != nil || e2 != nil || was != now {
		return nil, unknown
	}
	recorded := value.Envelope.Input.FX
	if err := f.unvoided(in.Workspace, recorded.Snapshot); err != nil {
		return nil, err
	}
	return &fxBinding{Snapshot: recorded.Snapshot, Digest: recorded.Digest, ContentDigest: recorded.ContentDigest, Corrects: in.FX.Corrects}, nil
}

func (s *Server) supersededCharge(workspace string, in chargeInput) (string, bool, error) {
	if s.preserve == nil || s.chargeProducer == nil {
		return "", false, nil
	}
	target, err := financialSubjectTarget(in)
	if err != nil {
		return "", false, err
	}
	current, err := s.preserve.registry.Current(workspace, "ft-"+target)
	if err != nil {
		return "", false, nil
	}
	for id, b := range s.financialCharges {
		if b.Workspace != workspace || bundleID(workspace, id) != current {
			continue
		}
		value, _, err := s.chargeProducer.candidates.financialRecord(workspace, b.Candidate)
		if err != nil {
			return id, false, err
		}
		return id, value.Envelope.Input.FX != nil, nil
	}
	return "", false, nil
}

func (s *Server) fxCorrection(workspace string, in chargeInput, correction string) error {
	corrects := ""
	if in.FX != nil {
		corrects = in.FX.Corrects
	}
	if correction == "" {
		if corrects != "" {
			return refuse(commands.PrerequisiteFailed, fxCorrectionUnrequested)
		}
		return nil
	}
	superseded, converted, err := s.supersededCharge(workspace, in)
	switch {
	case err != nil:
		return refuse(commands.PrerequisiteFailed, fxCorrectionUnknown)
	case !converted && corrects == "":
		return nil
	case correction != string(evidence.Recalculated) && correction != string(evidence.WrongItems):
		return refuse(commands.PrerequisiteFailed, fxReversalUnwired)
	case !converted || corrects == "":
		return refuse(commands.PrerequisiteFailed, fxCorrectionUnknown)
	case corrects != superseded:
		return refuse(commands.EvidenceStale, fxCorrectionNotCurrent)
	}
	return nil
}

func (f fxCandidates) unvoided(workspace, id string) error {
	registry, err := f.registry(workspace)
	if err != nil {
		return err
	}
	snap, err := registry.Snapshot(workspace, id)
	if err != nil {
		return fxRefusal(commands.PrerequisiteFailed, fxCorrectionUnknown)
	}
	for _, entry := range snap.Entries {
		for _, used := range entry.Observations {
			revisions, err := registry.Observation(workspace, used.Key)
			if err != nil {
				return fxRefusal(commands.PrerequisiteFailed, fxCorrectionUnknown)
			}
			for _, revision := range revisions {
				if revision.Revision == used.Revision && revision.State == fx.ObservationVoid {
					return fxRefusal(commands.PrerequisiteFailed, fxCorrectionVoided)
				}
			}
		}
	}
	return nil
}
