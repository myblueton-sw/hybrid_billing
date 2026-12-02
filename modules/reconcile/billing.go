package reconcile

import (
	"fmt"
	"slices"
	"sort"
	"time"
)

var ErrSealedBundle = fmt.Errorf("%w: sealed_bundle", ErrRejected)

const maxSealedBundles = 1000

type BillingRecord struct {
	Customer string `json:"customer,omitempty"`
	Period   string `json:"period,omitempty"`
	Artifact string `json:"artifact,omitempty"`
	Bundle   string `json:"bundle,omitempty"`
}

type BillingLink struct {
	Run      string
	Customer string
	Period   string
	Artifact string
	Bundles  []string
	Linked   time.Time
}

type SealedBundles interface {
	Cited(workspaceID string, artifacts []string) (bool, error)
}

type sealedBox struct{ sealed SealedBundles }

func (r *Registry) UseSealedBundles(sealed SealedBundles) error {
	if r == nil || !r.built || sealed == nil {
		return ErrInvalid
	}
	if !r.bundles.CompareAndSwap(nil, &sealedBox{sealed: sealed}) {
		return ErrConflict
	}
	return nil
}

func (r *Registry) cited(workspaceID string, stated Correction) error {
	if r.replaying.Load() {
		return nil
	}
	box := r.bundles.Load()
	if box == nil {
		return nil
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil
	}
	var artifacts []string
	for _, held := range ws.byDoc[stated.key()] {
		if held.state != Voided && held.spec.Revision > stated.To && held.billing != nil {
			artifacts = append(artifacts, held.billing.artifact)
		}
	}
	ws.mu.Unlock()
	return box.citing(workspaceID, artifacts)
}

func (b *sealedBox) citing(workspaceID string, artifacts []string) error {
	if len(artifacts) == 0 {
		return nil
	}
	found, err := b.sealed.Cited(workspaceID, artifacts)
	if err != nil {
		return ErrInputsUnavailable
	}
	if found {
		return ErrSealedBundle
	}
	return nil
}

type billing struct {
	customer string
	period   string
	artifact string
	bundles  []string
	linked   time.Time
}

func (held *run) sealed() bool { return held.billing != nil && len(held.billing.bundles) > 0 }

func (r *Registry) LinkBilling(workspaceID, id string, stated BillingRecord) (BillingLink, error) {
	at, err := r.tick()
	if err != nil {
		return BillingLink{}, err
	}
	if !validID(workspaceID) || !validID(id) || !validID(stated.Customer) || !validID(stated.Period) || !validID(stated.Artifact) || stated.Bundle != "" {
		return BillingLink{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return BillingLink{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return BillingLink{}, ws.missing(id)
	}
	if held.billing != nil {
		if held.billing.customer == stated.Customer && held.billing.period == stated.Period && held.billing.artifact == stated.Artifact {
			return held.billingView(), nil
		}
		return BillingLink{}, ErrConflict
	}
	if held.state != Closed || ws.superseded(held) {
		return BillingLink{}, ErrRejected
	}
	held.billing = &billing{customer: stated.Customer, period: stated.Period, artifact: stated.Artifact, linked: at}
	if err := r.note(Op{Kind: OpBillingLink, At: at, Workspace: workspaceID, ID: id, Billing: &stated}); err != nil {
		return BillingLink{}, err
	}
	return held.billingView(), nil
}

func (r *Registry) MarkSealed(workspaceID, id, bundle string) error {
	at, err := r.tick()
	if err != nil {
		return err
	}
	if !validID(workspaceID) || !validID(id) || !validID(bundle) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return ws.missing(id)
	}
	if held.billing == nil {
		return ErrNotFound
	}
	if slices.Contains(held.billing.bundles, bundle) {
		return nil
	}
	if held.state == Voided || ws.superseded(held) {
		return ErrRejected
	}
	if len(held.billing.bundles) >= maxSealedBundles {
		return ErrLimit
	}
	held.billing.bundles = append(held.billing.bundles, bundle)
	return r.note(Op{Kind: OpBillingSealed, At: at, Workspace: workspaceID, ID: id, Billing: &BillingRecord{Bundle: bundle}})
}

func (held *run) billingView() BillingLink {
	return BillingLink{Run: held.spec.ID, Customer: held.billing.customer, Period: held.billing.period, Artifact: held.billing.artifact, Bundles: append([]string(nil), held.billing.bundles...), Linked: held.billing.linked}
}

func (r *Registry) BillingLinks(workspaceID, customer, period string) ([]BillingLink, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) || !validID(customer) || !validID(period) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil
	}
	defer ws.mu.Unlock()
	var out []BillingLink
	for _, held := range ws.runs {
		if held.billing != nil && held.billing.customer == customer && held.billing.period == period {
			out = append(out, held.billingView())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Run < out[j].Run })
	return out, nil
}

func (r *Registry) applyBilling(op Op) error {
	if op.Billing == nil {
		return ErrInvalid
	}
	if op.Kind == OpBillingLink {
		_, err := r.LinkBilling(op.Workspace, op.ID, *op.Billing)
		return err
	}
	return r.MarkSealed(op.Workspace, op.ID, op.Billing.Bundle)
}
