package reconcile

import (
	"errors"
	"fmt"
)

var (
	ErrPriceNotApproved = fmt.Errorf("%w: price_not_approved", ErrRejected)
	ErrQuantityNotCount = fmt.Errorf("%w: quantity_not_counted", ErrRejected)
	ErrPriceUnmatched   = fmt.Errorf("%w: price_unmatched", ErrRejected)
	ErrQuantityUnmatch  = fmt.Errorf("%w: quantity_unmatched", ErrRejected)
	ErrNoEvidence       = errors.New("no basis evidence source is configured")
)

const (
	EvidenceUnchecked   = "evidence_unchecked"
	PriceNotApproved    = "price_not_approved"
	QuantityNotCounted  = "quantity_not_counted"
	PriceUnmatched      = "price_unmatched"
	QuantityUnmatched   = "quantity_unmatched"
	CostPoolUnavailable = "cost_pool_unavailable"
	InternalZero        = "internal_zero"
)

type PriceRef struct {
	Customer string
	Period   string
	Charge   string
	Evidence string
	Quantity string
}

type BasisEvidence interface {
	Price(workspaceID string, ref PriceRef) error
	Quantity(workspaceID string, ref PriceRef) error
}

type evidenceBox struct{ evidence BasisEvidence }

func (r *Registry) UseEvidence(evidence BasisEvidence) error {
	if r == nil || !r.built || evidence == nil {
		return ErrInvalid
	}
	if !r.evidence.CompareAndSwap(nil, &evidenceBox{evidence: evidence}) {
		return ErrConflict
	}
	return nil
}

func standingOf(err error, refused string) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, ErrInputsUnavailable):
		return InputsUnavailable
	case errors.Is(err, ErrPriceUnmatched):
		return PriceUnmatched
	case errors.Is(err, ErrQuantityUnmatch):
		return QuantityUnmatched
	}
	return refused
}

func (r *Registry) priceStanding(workspaceID, id string) []string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil
	}
	held := ws.runs[id]
	var spec RunSpec
	priced := held != nil && held.spec.Basis == IndependentPrice && held.state != Voided
	if priced {
		spec = held.spec
	}
	ws.mu.Unlock()
	if !priced {
		return nil
	}
	box := r.evidence.Load()
	if box == nil {
		return []string{EvidenceUnchecked}
	}
	var out []string
	ref := PriceRef{Customer: spec.Customer, Period: spec.Period, Charge: spec.Charge, Evidence: spec.PriceEvidence, Quantity: spec.QuantityEvidence}
	if reason := standingOf(box.evidence.Price(workspaceID, ref), PriceNotApproved); reason != "" {
		out = append(out, reason)
	}
	if reason := standingOf(box.evidence.Quantity(workspaceID, ref), QuantityNotCounted); reason != "" && (len(out) == 0 || out[0] != reason) {
		out = append(out, reason)
	}
	return out
}

func (held *run) internalZero() bool {
	if held.counted == nil {
		return false
	}
	made := held.parts[internalPart]
	return made != nil && made.amount.sign() == 0
}
