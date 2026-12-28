package adjustments

import (
	"math/big"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

func (b Base) MatchesRate(amount, signedRate, result *big.Int) bool {
	if amount == nil || signedRate == nil || result == nil || b.Scale < 0 || b.Scale > 4 || !exact.ValidMode(b.Mode) {
		return false
	}
	principal, ok := exact.Units(amount, b.Scale)
	if !ok {
		return false
	}
	factor, ok := exact.Units(signedRate, 6)
	if !ok {
		return false
	}
	expected, ok := principal.Times(factor).Quanta(b.Scale, b.Mode)
	return ok && expected.Sign() != 0 && expected.Cmp(result) == 0
}
