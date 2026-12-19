package server

import (
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func (p *normalizedCharges) runSource(workspace, id string, run normalize.RunView, cost string) (candidateSource, error) {
	if !focusVersion(run.Spec.Mapping.SourceVersion) {
		return p.sourceForRun(workspace, id, run.Spec)
	}
	return p.focusSource(workspace, run, cost)
}

func (p *normalizedCharges) focusSource(workspace string, run normalize.RunView, cost string) (candidateSource, error) {
	version := run.Spec.Mapping.SourceVersion
	profileForRun, _ := p.profileFor(version)
	target := p.targetFor(version)
	number := run.Spec.Input.Manifest
	if run.Spec.WorkspaceID != workspace || run.Spec.Mapping.Target != target.ID || run.ProfileID != profileForRun.ID() || number == 0 {
		return candidateSource{}, errCandidateInvalid
	}
	subject := intake.Subject{WorkspaceID: workspace, Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	status, err := p.intake.Status(subject)
	if err != nil {
		return candidateSource{}, err
	}
	admission, err := sourceObserve(status, number)
	if err != nil {
		return candidateSource{}, err
	}
	if status.Differs != intake.Same {
		return candidateSource{}, sourceCondition{Reason: "unpublished_" + status.Differs, Observed: admission, Expected: number}
	}
	manifest, err := p.intake.Manifest(subject, number)
	if err != nil {
		return candidateSource{}, err
	}
	if manifest.OriginalsUnavailable {
		return candidateSource{}, sourceCondition{Reason: "originals_unavailable", Observed: admission, Expected: number}
	}
	if manifest.Subject != subject || manifest.Number != number || manifest.Records != run.Spec.Rows {
		return candidateSource{}, errCandidateInvalid
	}
	out := candidateSource{Workspace: workspace, Provider: subject.Provider, Scope: subject.Scope, Period: subject.Period, Version: version, CostField: cost, Currency: target.CostCurrency,
		Manifest: manifest.Number, Content: manifest.Content, Attribution: manifest.Attribution, Admission: admission, Rows: []candidateSourceRow{}}
	var records []intake.ManifestRecord
	for after := 0; after < manifest.Records; {
		page, err := p.intake.Records(subject, number, after, p.page)
		if err != nil {
			return candidateSource{}, err
		}
		if len(page) == 0 || len(page) > p.page || after+len(page) > manifest.Records {
			return candidateSource{}, errCandidateInvalid
		}
		records = append(records, page...)
		after += len(page)
	}
	profile, err := p.artifactProfile(workspace, records)
	if err != nil || profile.ID() != profileForRun.ID() {
		return candidateSource{}, errCandidateInvalid
	}
	for _, record := range records {
		out.Rows = append(out.Rows, candidateSourceRow{Kind: string(record.Kind), Document: record.Document, Key: record.Key, Artifact: record.Artifact, Digest: record.Digest, Amount: record.Amount, Currency: record.Currency})
	}
	return out, nil
}

func focusUnitsFollowCost(sourceVersion, cost, quantity string) bool {
	if !focusVersion(sourceVersion) || strings.Trim(quantity, "-0.") == "" {
		return true
	}
	return strings.HasPrefix(cost, "-") == strings.HasPrefix(quantity, "-")
}
