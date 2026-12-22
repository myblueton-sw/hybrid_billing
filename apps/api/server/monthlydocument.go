package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const monthlyDocumentLine = "monthly-service-fee"

func monthlySource(workspace, contract, period string) string {
	hash, _ := normalizedDigest([]string{"hb_monthly_service_v1", workspace, contract, period})
	return hash
}

func monthlyCharge(c chargeCandidate) (rating.Charge, bool) {
	in, res := c.Envelope.Input, c.Envelope.Result
	var rule rating.Rule
	count := 0
	for _, r := range in.Policy.Rules {
		if r.Type == rating.MonthlyFee {
			rule = r
			count++
		}
	}
	p := in.Normalized.Pricing
	if count != 1 || rule.ID == "" || rule.Level != rating.Contract || in.Policy.Path != rating.Resale || in.FX != nil || c.Envelope.FXResult != nil || c.Envelope.Schema != chargeBillingSchema || !billingUse(in) || p.State != pricingpolicy.Approved || p.Approval == nil || in.Normalized.Contract.ContractID == "" || p.Proposal.Spec.Scope.Contract != in.Normalized.Contract.ContractID || p.Proposal.Spec.Scope.Workspace != in.Workspace || p.Proposal.Spec.Scope.Customer != in.Customer || res.Currency != in.Policy.Currency || p.Proposal.Spec.Policy.Currency != res.Currency || res.PolicyID != in.Policy.ID || res.Version != in.Policy.Version {
		return rating.Charge{}, false
	}
	matched := 0
	for _, r := range p.Proposal.Spec.Policy.Rules {
		if r.Type == rating.MonthlyFee && r.ID == rule.ID && r.Level == rating.Contract && r.Amount == rule.Amount {
			matched++
		}
	}
	if matched != 1 {
		return rating.Charge{}, false
	}
	var fee rating.Charge
	for _, ch := range res.Charges {
		if ch.Rule != rule.ID {
			continue
		}
		if fee.Rule != "" || ch.Kind != rating.FlatCharge || ch.Line != "" || !sameAmount(rule.Amount, ch.Amount) {
			return rating.Charge{}, false
		}
		fee = ch
	}
	return fee, fee.Rule != ""
}
