package normalizeinputs

import (
	"errors"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

var ErrUnavailable = errors.New("intake or the collection link could not be read")

type Source struct {
	Intake *intake.Registry
	Page   int
	Link   func(at intake.Subject, collection string) (intake.Link, error)
}

func (s Source) Manifest(at normalize.Subject, number uint64) (normalize.ManifestState, error) {
	if s.Intake == nil || s.Page < 1 {
		return normalize.ManifestState{}, ErrUnavailable
	}
	subject := intake.Subject{WorkspaceID: at.WorkspaceID, Provider: at.Provider, Scope: at.Scope, Period: at.Period}
	view, err := s.Intake.Manifest(subject, number)
	switch {
	case errors.Is(err, intake.ErrNotFound), errors.Is(err, intake.ErrEvicted), errors.Is(err, intake.ErrInvalid):
		return normalize.ManifestState{}, normalize.ErrManifestMissing
	case err != nil:
		return normalize.ManifestState{}, ErrUnavailable
	}
	status, err := s.Intake.Status(subject)
	if err != nil {
		return normalize.ManifestState{}, ErrUnavailable
	}
	state := normalize.ManifestState{Number: view.Number, Latest: status.Latest, Records: view.Records, OriginalsUnavailable: view.OriginalsUnavailable,
		Evaluation: view.Evaluation}
	artifacts := map[string]bool{}
	digests := map[normalize.RowKey]string{}
	for after := 0; ; {
		page, err := s.Intake.Records(subject, number, after, s.Page)
		if err != nil {
			return normalize.ManifestState{}, ErrUnavailable
		}
		if len(page) == 0 {
			break
		}
		for _, record := range page {
			artifacts[record.Artifact] = true
			digests[normalize.RowKey{Kind: normalize.KeyKind(record.Kind), Document: record.Document, Key: record.Key}] = record.Digest
		}
		after += len(page)
	}
	state.Holds = func(key normalize.RowKey, digest string) bool {
		held, found := digests[key]
		return found && digest != "" && held == digest
	}
	ids := make([]string, 0, len(artifacts))
	for id := range artifacts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	seen := map[string]bool{}
	for _, id := range ids {
		artifact, err := s.Intake.Artifact(at.WorkspaceID, id)
		if err != nil {
			return normalize.ManifestState{}, ErrUnavailable
		}
		collection := artifact.Spec.Collection
		if collection == "" || seen[collection] {
			continue
		}
		seen[collection] = true
		link := normalize.LinkState{Collection: collection}
		switch {
		case s.Link != nil:
			answer, err := s.Link(subject, collection)
			if err != nil {
				return normalize.ManifestState{}, ErrUnavailable
			}
			link.Effective = answer.Found && answer.Matches && answer.Effective
			link.Countable, link.Stale = link.Effective && answer.Countable, answer.Stale
		case artifact.Link != nil:
			link.Effective, link.Countable, link.Stale = artifact.Link.Effective, artifact.Link.Effective && artifact.Link.Countable, artifact.Link.Stale
		}
		state.Links = append(state.Links, link)
	}
	return state, nil
}
