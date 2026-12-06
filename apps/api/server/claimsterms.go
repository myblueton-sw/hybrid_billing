package server

import (
	"errors"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

const (
	claimsRevisionText    = 4096
	claimsRevisionEntries = 512
	claimsInstance        = "main"
	claimsTermsStale      = "terms"
	claimsRulesField      = "rules"
)

var (
	errClaimsNoTerms = errors.New("the contract has no terms revision in this workspace")
	errClaimsPricing = errors.New("the pricing journal is not usable")
)

type claimsTerms struct {
	revision organizations.ContractRevision
	issuer   string
}

func (s *Server) claimsTermsOf(workspace, contract string) (claimsTerms, error) {
	meta := s.contracts.get(workspace, contract)
	if meta == nil {
		return claimsTerms{}, errClaimsNoTerms
	}
	profile, _, err := s.orgs.BillingProfile(workspace, meta.profile)
	if err != nil {
		return claimsTerms{}, errClaimsNoTerms
	}
	var latest organizations.ContractRevision
	for number := uint64(1); ; number++ {
		revision, err := s.orgs.ContractRevision(workspace, contract, number)
		if err != nil {
			break
		}
		latest = revision
	}
	if latest.Revision == 0 {
		return claimsTerms{}, errClaimsNoTerms
	}
	return claimsTerms{revision: latest, issuer: profile.IssuerID}, nil
}

func claimsKindOf(kind organizations.ComponentKind) []string {
	switch kind {
	case organizations.ProviderCharge:
		return []string{claims.KindCSPUsage}
	case organizations.SellerService:
		return []string{claims.KindMSPService, claims.KindOther}
	}
	return nil
}

func (t claimsTerms) derived() claims.Revision {
	out := claims.Revision{Path: string(t.revision.Path)}
	for _, c := range t.revision.Components {
		kinds := claimsKindOf(c.Kind)
		if len(kinds) == 0 {
			continue
		}
		decision := organizations.SellingEligibility(t.revision, c.ID, t.issuer)
		out.Components = append(out.Components, claims.Component{ID: c.ID, Kind: kinds[0], Billable: decision.Eligible, Route: claims.RoutePlatform,
			Instances: []string{claimsInstance}})
	}
	return out
}

func (t claimsTerms) agrees(rev claims.Revision) bool {
	if rev.Path != string(t.revision.Path) {
		return false
	}
	terms := map[string]organizations.Component{}
	for _, c := range t.revision.Components {
		terms[c.ID] = c
	}
	for _, c := range rev.Components {
		found, ok := terms[c.ID]
		if !ok {
			return false
		}
		kindMatches := false
		for _, kind := range claimsKindOf(found.Kind) {
			kindMatches = kindMatches || kind == c.Kind
		}
		if !kindMatches || c.Billable != organizations.SellingEligibility(t.revision, c.ID, t.issuer).Eligible {
			return false
		}
	}
	return true
}

func (s *Server) claimsAgree(workspace, contract string, rev claims.Revision) error {
	terms, err := s.claimsTermsOf(workspace, contract)
	if err != nil {
		return refuse(commands.PrerequisiteFailed, claimsTermsStale)
	}
	if !terms.agrees(rev) {
		return refuse(commands.EvidenceStale, claimsTermsStale)
	}
	return nil
}

func (s *Server) claimsTermsCurrent(workspace, contract, start, end string) error {
	views, err := claimsRevisionViews(s.claims.registry, workspace, contract)
	if err != nil {
		return err
	}
	for _, view := range views {
		if view.Approver != "" && view.Revision.From <= start && end <= view.EffectiveTo {
			return s.claimsAgree(workspace, contract, view.Revision)
		}
	}
	return refuse(commands.PrerequisiteFailed, claims.ReasonNoEligibility)
}

func (s *Server) claimsKnownRules(workspace, contract string) (map[string]bool, error) {
	known := map[string]bool{}
	if s.chargeProducer == nil || s.chargeProducer.pricingPolicies == nil {
		return known, nil
	}
	if !s.pricingUsable() {
		return nil, errClaimsPricing
	}
	records, err := s.chargeProducer.pricingPolicies.Records(workspace)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if record.Proposal.Spec.Scope.Contract != contract || pricingKindOf(record) != pricingpolicy.KindPolicy || record.State != pricingpolicy.Approved {
			continue
		}
		for _, rule := range record.Proposal.Spec.Policy.Rules {
			known[rule.ID] = true
		}
	}
	return known, nil
}

func claimsRevisionShape(text string) (claims.Revision, error) {
	var rev claims.Revision
	if len(text) > claimsRevisionText || strictDecode([]byte(text), &rev) != nil || len(rev.Components) == 0 || len(rev.Components) > claimsComponents {
		return claims.Revision{}, refuse(commands.InvalidRequest, "revision")
	}
	entries := 0
	for _, c := range rev.Components {
		entries += len(c.Instances) + len(c.Rules)
	}
	if entries > claimsRevisionEntries {
		return claims.Revision{}, refuse(commands.InvalidRequest, "revision")
	}
	return rev, nil
}

func (s *Server) claimsRulesKnown(workspace, contract string, rev claims.Revision) error {
	mapped := map[string]bool{}
	for _, c := range rev.Components {
		for _, rule := range c.Rules {
			if mapped[rule.Rule] {
				return refuse(commands.InvalidRequest, claimsRulesField)
			}
			mapped[rule.Rule] = true
		}
	}
	if len(mapped) == 0 {
		return nil
	}
	known, err := s.claimsKnownRules(workspace, contract)
	if err != nil {
		return refuse(commands.DependencyUnavailable)
	}
	for rule := range mapped {
		if !known[rule] {
			return refuse(commands.InvalidRequest, claimsRulesField)
		}
	}
	return nil
}
