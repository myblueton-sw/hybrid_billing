package server

import (
	"encoding/json"
	"errors"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const reconciliationSchema = "hb_reconciliation_v1"

var (
	errCustomerUnbound   = errors.New("customer_unbound")
	errCustomerAmbiguous = errors.New("customer_ambiguous")
	errBillingMismatch   = errors.New("billing_mismatch")
	errNotReconciled     = errors.New("reconciliation_not_ready")
	errReconcileStale    = errors.New("reconciliation_stale")
)

type reconciliationRecord struct {
	Schema    string
	Workspace string
	Customer  string
	Period    string
	Profile   int
	Run       reconcile.RunView
	Readiness reconcile.Readiness
	Parts     []reconcile.Part
	Lines     []reconcile.Line
	Checks    []reconcile.LineCheck
	Document  *reconcile.DocumentLink
	Counted   *reconcile.CountedLink
}

func (s *Server) billingCustomerLocked(workspace string, spec reconcile.RunSpec, link *reconcile.DocumentLink) (string, string, error) {
	if spec.Basis != reconcile.ProviderDocument {
		return spec.Customer, spec.Period, nil
	}
	p := s.chargeProducer
	if link == nil || p == nil {
		return "", "", errCustomerUnbound
	}
	customers := map[string]bool{}
	for key := range p.captureBindings {
		if key[0] != workspace {
			continue
		}
		owned, err := p.captureBinding(workspace, key[1])
		if err != nil || owned.Binding.Provider != spec.Issuer || owned.Binding.Scope != spec.Account || owned.Binding.Period != link.Period {
			continue
		}
		contract, err := p.orgs.ContractRevision(workspace, owned.Binding.Contract, owned.Binding.ContractRevision)
		if err != nil || contract.CustomerID != owned.Scope.Customer {
			continue
		}
		customers[owned.Scope.Customer] = true
	}
	switch len(customers) {
	case 0:
		return "", "", errCustomerUnbound
	case 1:
		for customer := range customers {
			return customer, link.Period, nil
		}
	}
	return "", "", errCustomerAmbiguous
}

func (s *Server) reconciliationBodyLocked(workspace, id string) (reconciliationRecord, []byte, error) {
	r := s.reconciliation
	if r == nil {
		return reconciliationRecord{}, nil, errNotReconciled
	}
	ready, err := r.Readiness(workspace, id)
	if err != nil {
		return reconciliationRecord{}, nil, err
	}
	if ready.Verdict != reconcile.Ready {
		return reconciliationRecord{}, nil, errNotReconciled
	}
	view, err := r.Run(workspace, id)
	if err != nil {
		return reconciliationRecord{}, nil, err
	}
	record := reconciliationRecord{Schema: reconciliationSchema, Workspace: workspace, Run: view, Readiness: ready}
	if record.Profile, err = r.RunProfile(workspace, id); err != nil {
		return reconciliationRecord{}, nil, err
	}
	if record.Document, err = r.RunDocument(workspace, id); err != nil {
		return reconciliationRecord{}, nil, err
	}
	if record.Counted, err = r.RunCounted(workspace, id); err != nil {
		return reconciliationRecord{}, nil, err
	}
	if record.Checks, _, err = r.LineChecks(workspace, id); err != nil {
		return reconciliationRecord{}, nil, err
	}
	if view.Spec.Basis == reconcile.ProviderDocument {
		for after := 0; after < view.Posted; after += reconcilePage {
			page, err := r.Parts(workspace, id, after, reconcilePage)
			if err != nil {
				return reconciliationRecord{}, nil, err
			}
			record.Parts = append(record.Parts, page...)
		}
		for after := 0; after < view.Lines; after += reconcilePage {
			page, err := r.Lines(workspace, id, after, reconcilePage)
			if err != nil {
				return reconciliationRecord{}, nil, err
			}
			record.Lines = append(record.Lines, page...)
		}
	}
	if record.Customer, record.Period, err = s.billingCustomerLocked(workspace, view.Spec, record.Document); err != nil {
		return reconciliationRecord{}, nil, err
	}
	body, err := json.Marshal(record)
	if err != nil {
		return reconciliationRecord{}, nil, err
	}
	return record, body, nil
}

func (s *Server) linkReconciliationLocked(workspace, id, customer, period string) (reconcile.BillingLink, error) {
	if s.preserve == nil {
		return reconcile.BillingLink{}, errReconcileStale
	}
	record, body, err := s.reconciliationBodyLocked(workspace, id)
	if err != nil {
		return reconcile.BillingLink{}, err
	}
	if record.Customer != customer || record.Period != period {
		return reconcile.BillingLink{}, errBillingMismatch
	}
	item := preservedItem{ID: contentID("rc-", body), Kind: evidence.Reconciliation, Version: reconciliationSchema, Body: body}
	if _, err := s.preserve.keep(workspace, item); err != nil {
		return reconcile.BillingLink{}, err
	}
	return s.reconciliation.LinkBilling(workspace, id, reconcile.BillingRecord{Customer: customer, Period: period, Artifact: item.ID})
}

func (s *Server) reconciledItemsLocked(workspace, customer, period string) ([]evidence.Item, []string, error) {
	if s.reconciliation == nil {
		return nil, nil, nil
	}
	links, err := s.reconciliation.BillingLinks(workspace, customer, period)
	if err != nil {
		return nil, nil, err
	}
	bodies := make([][]byte, len(links))
	for index, link := range links {
		record, body, err := s.reconciliationBodyLocked(workspace, link.Run)
		if err != nil {
			return nil, nil, errors.Join(errReconcileStale, err)
		}
		if record.Customer != customer || record.Period != period {
			return nil, nil, errors.Join(errReconcileStale, errBillingMismatch)
		}
		if contentID("rc-", body) != link.Artifact {
			return nil, nil, errReconcileStale
		}
		bodies[index] = body
	}
	var items []evidence.Item
	var runs []string
	for index, link := range links {
		view, err := s.preserve.keep(workspace, preservedItem{ID: link.Artifact, Kind: evidence.Reconciliation, Version: reconciliationSchema, Body: bodies[index]})
		if err != nil || view.Spec.ID != link.Artifact {
			return nil, nil, errors.Join(errReconcileStale, err)
		}
		items = append(items, evidence.Item{Role: evidence.Reconciliation, Artifact: link.Artifact})
		runs = append(runs, link.Run)
	}
	sort.Strings(runs)
	return items, runs, nil
}

type reconcileSealed struct {
	s *Server
}

func (c reconcileSealed) Cited(workspace string, artifacts []string) (bool, error) {
	if c.s.preserve == nil {
		return false, nil
	}
	for _, artifact := range artifacts {
		view, err := c.s.preserve.registry.Artifact(workspace, artifact)
		switch {
		case errors.Is(err, evidence.ErrNotFound):
		case err != nil:
			return false, err
		case view.Bundles > 0:
			return true, nil
		}
	}
	return false, nil
}
