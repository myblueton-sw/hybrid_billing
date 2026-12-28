package server

import (
	"errors"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func (p *preservation) runSources(workspace, id string, run normalize.RunView) ([]evidence.Item, bool, error) {
	if !focusVersion(run.Spec.Mapping.SourceVersion) {
		return p.sources(workspace, id)
	}
	return p.focusSources(workspace, id, run)
}

func (p *preservation) focusSources(workspace, id string, run normalize.RunView) ([]evidence.Item, bool, error) {
	if run.Spec.ID != id {
		return nil, false, errCandidateInvalid
	}
	source, err := p.charges.focusSource(workspace, run, billingCost(p.charges.targetFor(run.Spec.Mapping.SourceVersion)))
	if err != nil {
		return nil, false, err
	}
	seen := map[string]bool{}
	var ids []string
	for _, row := range source.Rows {
		if !seen[row.Artifact] {
			seen[row.Artifact] = true
			ids = append(ids, row.Artifact)
		}
	}
	items := make([]evidence.Item, 0, len(ids))
	for _, artifact := range ids {
		taken, err := p.charges.intake.Artifact(workspace, artifact)
		if err != nil {
			return nil, false, err
		}
		view, err := p.registry.Artifact(workspace, artifact)
		if errors.Is(err, evidence.ErrNotFound) {
			return nil, false, errSealDigest
		}
		if err != nil {
			return nil, false, err
		}
		if view.State != evidence.Registered || view.Spec.Kind != evidence.SourceOriginal || view.Spec.Version != sourceVersion(taken.Spec.Revision) {
			return nil, false, errSealDigest
		}
		stored, err := p.storedDigest(view)
		if err != nil {
			return nil, false, err
		}
		if stored != taken.Spec.Bytes {
			return nil, false, errSealDigest
		}
		items = append(items, evidence.Item{Role: evidence.SourceOriginal, Artifact: artifact})
	}
	return items, slices.IsSorted(ids), nil
}
