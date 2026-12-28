package server

import (
	"errors"
	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	syntheticCloud   = "synthetic-cloud"
	syntheticSources = "synthetic-source-v1"
)

var (
	errMappingDenied  = errors.New("the actor may not declare or adopt this mapping")
	errMappingBlocked = errors.New("provider or mapping is not available in this installation")
)

func syntheticMapping(key normalize.MappingKey) bool {
	return (key.SourceVersion == syntheticCloud || focusVersion(key.SourceVersion)) && strings.HasPrefix(key.Provider, "sample-provider-")
}

func syntheticCloudEntries(target normalize.Target) []normalize.Entry {
	units := map[normalize.Kind]string{normalize.Cost: "currency-amount", normalize.Currency: "iso-4217", normalize.Time: "rfc3339-instant", normalize.Text: "label", normalize.Quantity: "usage-unit"}
	var entries []normalize.Entry
	for _, field := range target.Fields {
		entries = append(entries, normalize.Entry{Field: field.Name, Source: field.Name, SourceKind: field.Kind, SourceCost: field.Cost, Transform: normalize.Copy,
			Meaning: "synthetic-cloud-" + field.Name, Unit: units[field.Kind], Sign: normalize.PositiveCharge, SourceRef: "synthetic-cloud:" + field.Name})
	}
	return entries
}

func (s *Server) declareMapping(user string, key normalize.MappingKey, expected uint64, entries []normalize.Entry, ignored []string) (uint64, error) {
	if !s.holdsRight(user, gate.DeclareMappings, s.clock()) {
		return 0, errMappingDenied
	}
	if key.Provider == focusread.ProviderAWS {
		if s.cfg.Seed != SeedNone || key.SourceVersion != focusExport || key.Target != focusTarget || len(ignored) != 0 {
			return 0, errMappingBlocked
		}
		entries = s.chargeProducer.declaredEntries(focusExport)
	} else if !s.chargeProducer.declarable(key) {
		return 0, errMappingBlocked
	}
	return s.chargeProducer.normal.DeclareMappingIgnoring(key, expected, entries, ignored)
}

func (s *Server) mayAdoptMappings(user, workspace string) bool {
	return workspace == s.bootWorkspace && s.holdsRight(user, gate.AdoptMappings, s.clock())
}

func (s *Server) proposeMappingAdoption(user, workspace string, key normalize.MappingKey, revision uint64) (normalize.AdoptionView, error) {
	if !s.mayAdoptMappings(user, workspace) {
		return normalize.AdoptionView{}, errMappingDenied
	}
	return s.chargeProducer.normal.ProposeAdoption(workspace, key, revision, user)
}

func (s *Server) approveMappingAdoption(user, workspace string, key normalize.MappingKey, revision uint64) (normalize.AdoptionView, error) {
	return s.chargeProducer.normal.ApproveAdoption(workspace, key, revision, user, func(actor string) bool { return s.mayAdoptMappings(actor, workspace) })
}

func (s *Server) withdrawMappingAdoption(user, workspace string, key normalize.MappingKey, revision uint64) error {
	return s.chargeProducer.normal.WithdrawAdoption(workspace, key, revision, user)
}
