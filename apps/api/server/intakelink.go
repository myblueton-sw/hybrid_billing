package server

import (
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const (
	intakePeriod    = "2006-01"
	intakeDayPeriod = "2006-01-02"
)

type intakeLinker struct {
	server *Server
}

func vmLinkMatches(view connectors.CollectionView, at intake.Subject) bool {
	start, err := time.Parse(intakeDayPeriod, at.Period)
	about := view.Subject
	state := view.State
	return err == nil && (state == connectors.Collecting || state == connectors.Interrupted || state == connectors.Completed) && about.Operation == connectors.FetchVMHistory &&
		about.Kind == connectors.SourceHistory && about.WorkspaceID == at.WorkspaceID && about.Provider == at.Provider && about.ScopeID == at.Scope &&
		about.PeriodStart.Equal(start) && about.PeriodEnd.Equal(start.Add(24*time.Hour))
}

func linkMatches(view connectors.CollectionView, at intake.Subject) bool {
	if at.Purpose == intake.PurposeVMHistory {
		return vmLinkMatches(view, at)
	}
	start, err := time.Parse(intakePeriod, at.Period)
	about := view.Subject
	return err == nil && view.State == connectors.Completed && about.Kind == connectors.ProviderOriginal &&
		about.Provider == at.Provider && about.ScopeID == at.Scope && about.PeriodStart.Equal(start) && about.PeriodEnd.Equal(start.AddDate(0, 1, 0))
}

func (l intakeLinker) Link(at intake.Subject, id string) (intake.Link, error) {
	registry := l.server.connectors
	if registry == nil {
		return intake.Link{}, errors.New("connectors are unavailable")
	}
	view, err := registry.Collection(at.WorkspaceID, id)
	if errors.Is(err, connectors.ErrNotFound) {
		return intake.Link{}, nil
	}
	if err != nil {
		return intake.Link{}, err
	}
	out := intake.Link{Found: true, Matches: linkMatches(view, at)}
	if !out.Matches {
		return out, nil
	}
	effective, err := registry.Effective(view.Subject)
	if errors.Is(err, connectors.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Effective = effective.Collection != nil && effective.Collection.Spec.ID == id
	out.Countable = out.Effective && effective.Countable
	out.Stale = out.Effective && effective.Stale
	return out, nil
}

func (s *Server) linkIntake() error {
	if s.chargeProducer == nil || s.connectors == nil {
		return nil
	}
	linker := intakeLinker{server: s}
	s.chargeProducer.links.use(linker)
	return s.chargeProducer.intake.UseLinker(linker)
}
