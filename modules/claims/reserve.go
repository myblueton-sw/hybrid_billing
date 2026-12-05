package claims

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func (r *Registry) applicationForm(a Application) (Application, bool) {
	out := a
	if !validID(a.ID) || !validID(a.Scope.Contract) || !validID(a.Scope.Component) || !validID(a.Scope.Instance) {
		return Application{}, false
	}
	if !validDate(a.Start) || !validDate(a.End) || a.End <= a.Start || !modes[a.Mode] || !validCurrency(a.Currency) || !validID(a.Calculation) {
		return Application{}, false
	}
	if !originForm(a) || a.Lifetime < 0 || a.Lifetime > maxLifetime || a.Credit && a.Mode != ModeInterval || !optionalID(a.Replaces) || a.Replaces == a.ID || !optionalID(a.Corrects) {
		return Application{}, false
	}
	if a.Fingerprint != "" && (a.Mode != ModeSource || !validFingerprint(a.Fingerprint)) {
		return Application{}, false
	}
	if (a.CorrectsKind == "") != (a.Corrects == "") || a.CorrectsKind != "" && a.CorrectsKind != CorrectsApplication && a.CorrectsKind != CorrectsReversal {
		return Application{}, false
	}
	if a.CorrectsKind == CorrectsApplication && a.Corrects == a.ID {
		return Application{}, false
	}
	quantity, okQ := r.amount(a.Quantity)
	amount, okA := r.amount(a.Amount)
	if !okQ || !okA {
		return Application{}, false
	}
	out.Quantity, out.Amount = quantity, amount
	if a.Mode == ModeInterval {
		return out, a.Source == "" && a.CapQuantity == "" && a.CapAmount == ""
	}
	capQuantity, okCQ := r.amount(a.CapQuantity)
	capAmount, okCA := r.amount(a.CapAmount)
	if !validID(a.Source) || !okCQ || !okCA {
		return Application{}, false
	}
	out.CapQuantity, out.CapAmount = capQuantity, capAmount
	return out, true
}

func sameRequest(a, b Application) bool { return a == b }

func originForm(a Application) bool {
	switch a.Origin {
	case "":
		return a.Pinned == (a.Lifetime == 0) && a.Reference == "" && a.Term == Term{}
	case OriginExternal:
		return a.Lifetime == 0 && !a.Pinned && validID(a.Reference) && a.Replaces == "" && a.Corrects == "" && a.CorrectsKind == "" && termForm(a)
	}
	return false
}

func (r *Registry) reversed(app *application) (exact.Fraction, exact.Fraction) {
	quantity, amount := exact.Whole(0), exact.Whole(0)
	for _, rev := range app.reversals {
		if rev.state == ReversalEffective {
			quantity, amount = quantity.Plus(r.value(rev.r.Quantity)), amount.Plus(r.value(rev.r.Amount))
		}
	}
	return quantity, amount
}

func (r *Registry) whollyReversed(app *application) bool {
	effective := false
	for _, rev := range app.reversals {
		effective = effective || rev.state == ReversalEffective
	}
	quantity, amount := r.reversed(app)
	if !effective {
		return false
	}
	return same(quantity, r.value(app.a.Quantity)) && same(amount, r.value(app.a.Amount))
}

func (r *Registry) stateOf(app *application, now time.Time) string {
	switch {
	case app.state == StateReserved && !app.a.Pinned && !now.Before(app.expiry):
		return StateExpired
	case app.state == StateConfirmed && r.whollyReversed(app):
		return StateReversed
	}
	return app.state
}

func (r *Registry) active(app *application, now time.Time) bool {
	state := r.stateOf(app, now)
	return state == StateReserved || state == StateConfirmed
}

func (r *Registry) remaining(app *application) (exact.Fraction, exact.Fraction) {
	quantity, amount := r.reversed(app)
	return r.value(app.a.Quantity).Minus(quantity), r.value(app.a.Amount).Minus(amount)
}

func (r *Registry) scopeReason(s *space, a Application, skip *application, now time.Time) string {
	for _, other := range s.scopes[a.Scope] {
		if other == skip || !r.active(other, now) {
			continue
		}
		if other.a.Mode != a.Mode {
			return ReasonModeMismatch
		}
	}
	for _, other := range s.scopes[a.Scope] {
		if other != skip && r.active(other, now) && other.a.Currency != a.Currency {
			return ReasonCurrencyMismatch
		}
	}
	if a.Mode == ModeInterval {
		for _, other := range s.scopes[a.Scope] {
			if other != skip && r.active(other, now) && other.a.Start < a.End && a.Start < other.a.End {
				return ReasonAlreadyClaimed
			}
		}
		return ""
	}
	src := s.sources[a.Source]
	if src == nil || r.capacityOpen(src, skip, now) {
		if r.restated(s, a, skip, now) {
			return ReasonUsageRestated
		}
		if r.value(a.CapQuantity).Less(r.value(a.Quantity)) || r.value(a.CapAmount).Less(r.value(a.Amount)) {
			return ReasonCapacityExceeded
		}
		return ""
	}
	if src.quantity != a.CapQuantity || src.amount != a.CapAmount || src.currency != a.Currency {
		return ReasonCapacityMismatch
	}
	usedQ, usedA := r.value(a.Quantity), r.value(a.Amount)
	for _, other := range src.apps {
		if other == skip || !r.active(other, now) {
			continue
		}
		if other.a.Scope != a.Scope {
			return ReasonSourceInOtherScope
		}
	}
	if r.restated(s, a, skip, now) {
		return ReasonUsageRestated
	}
	for _, other := range src.apps {
		if other != skip && r.active(other, now) {
			q, m := r.remaining(other)
			usedQ, usedA = usedQ.Plus(q), usedA.Plus(m)
		}
	}
	if r.value(src.quantity).Less(usedQ) || r.value(src.amount).Less(usedA) {
		return ReasonCapacityExceeded
	}
	return ""
}

func (r *Registry) capacityOpen(src *source, skip *application, now time.Time) bool {
	for _, other := range src.apps {
		if other != skip && (other.state == StateConfirmed || r.active(other, now)) {
			return false
		}
	}
	return true
}

func (r *Registry) view(app *application, now time.Time) ApplicationView {
	quantity, amount := r.reversed(app)
	q, _ := format(quantity)
	m, _ := format(amount)
	return ApplicationView{Application: app.a, State: r.stateOf(app, now), Expiry: app.expiry, ReversedQuantity: q, ReversedAmount: m,
		ReservedBy: app.reservedBy, ReservedAt: app.reservedAt, ConfirmedBy: app.confirmedBy, ConfirmedAt: app.confirmedAt,
		ReleasedBy: app.releasedBy, ReleasedAt: app.releasedAt, ReplacedBy: app.replacedBy, ReplacedAt: app.replacedAt, Digest: app.digest}
}

func termForm(a Application) bool {
	if a.Mode != ModeInterval {
		return a.Term == Term{}
	}
	return validDate(a.Term.Start) && validDate(a.Term.End) && a.Term.Start <= a.Start && a.End <= a.Term.End
}
