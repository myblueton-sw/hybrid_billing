package server

import (
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

type reconcileEvidence struct {
	p *normalizedCharges
}

func unmatched(base error, what string) error { return fmt.Errorf("%w: %s", base, what) }

func (e reconcileEvidence) record(workspace string, ref reconcile.PriceRef) (pricingpolicy.Record, error) {
	if e.p == nil || e.p.pricingPolicies == nil {
		return pricingpolicy.Record{}, reconcile.ErrPriceNotApproved
	}
	if e.p.pricingPolicies.Failed() {
		return pricingpolicy.Record{}, reconcile.ErrInputsUnavailable
	}
	record, err := e.p.pricingPolicies.Record(workspace, ref.Evidence)
	if err != nil {
		return pricingpolicy.Record{}, reconcile.ErrPriceNotApproved
	}
	switch {
	case record.Proposal.Spec.Scope.Customer != ref.Customer:
		return pricingpolicy.Record{}, unmatched(reconcile.ErrPriceUnmatched, "customer")
	case record.Proposal.Spec.Policy.ID != ref.Charge:
		return pricingpolicy.Record{}, unmatched(reconcile.ErrPriceUnmatched, "charge")
	}
	return record, nil
}

func (e reconcileEvidence) Price(workspace string, ref reconcile.PriceRef) error {
	record, err := e.record(workspace, ref)
	if err != nil {
		return err
	}
	from, err := time.Parse("2006-01", ref.Period)
	if err != nil {
		return unmatched(reconcile.ErrPriceUnmatched, "period")
	}
	if _, err := e.p.pricingPolicies.CheckEvidence(record.Proposal.Spec.Scope, ref.Evidence, record.Digest, from, from.AddDate(0, 1, 0)); err != nil {
		return reconcile.ErrPriceNotApproved
	}
	return nil
}

func (e reconcileEvidence) Quantity(workspace string, ref reconcile.PriceRef) error {
	if e.p == nil {
		return reconcile.ErrQuantityNotCount
	}
	run, err := e.p.normal.Run(workspace, ref.Quantity)
	if err != nil {
		return reconcile.ErrQuantityNotCount
	}
	view, err := e.p.normal.Effective(workspace, normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target})
	switch {
	case err != nil:
		return reconcile.ErrInputsUnavailable
	case view.Run != ref.Quantity:
		return reconcile.ErrQuantityNotCount
	case view.Standing == normalize.Counted && !view.Usable, view.Standing == normalize.StandingUnavailable, view.Standing == normalize.StandingNotCountable, view.Standing == normalize.StandingInputsUnreadable:
		return reconcile.ErrInputsUnavailable
	case view.Standing != normalize.Counted:
		return reconcile.ErrQuantityNotCount
	}
	if run.Spec.Input.Period != ref.Period {
		return unmatched(reconcile.ErrQuantityUnmatch, "period")
	}
	record, err := e.record(workspace, ref)
	if err != nil {
		return unmatched(reconcile.ErrQuantityUnmatch, "price")
	}
	contract, err := e.p.orgs.ContractRevision(workspace, record.Proposal.Spec.Scope.Contract, record.Proposal.Target.ContractRevision)
	if err != nil || contract.CustomerID != ref.Customer || contract.ProviderRef != run.Spec.Mapping.Provider {
		return unmatched(reconcile.ErrQuantityUnmatch, "customer")
	}
	return unmatched(reconcile.ErrQuantityUnmatch, "charge")
}
