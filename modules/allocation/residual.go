package allocation

import (
	"errors"
	"math/big"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const ResidualAlgorithm = "floor_residual_v1"

var ErrResidualTarget = errors.New("allocation residual target is missing")

type ResidualRequest struct {
	Request
	Residual string
}

type ResidualResult struct {
	Result
	Residual string
	Leftover decimal.Decimal
}

func FloorResidualV1(r ResidualRequest) (ResidualResult, error) {
	if !r.Profile.Valid() {
		return ResidualResult{}, decimal.ErrInvalidProfile
	}
	if r.Limits.MaxTargets <= 0 || r.Limits.MaxIntermediateDigits <= 0 {
		return ResidualResult{}, ErrInvalidLimits
	}
	if r.Encoding != EncodingASCIIBytewiseV1 {
		return ResidualResult{}, ErrInvalidEncoding
	}
	if len(r.Targets) == 0 {
		return ResidualResult{}, ErrNoTargets
	}
	if len(r.Targets) > r.Limits.MaxTargets {
		return ResidualResult{}, ErrTooManyTargets
	}
	zero, err := decimal.New(r.Profile, new(big.Int), 0)
	if err != nil {
		return ResidualResult{}, err
	}
	seen := make(map[string]struct{}, len(r.Targets))
	denominator, widest, residual := zero, 0, -1
	for index, target := range r.Targets {
		if !validID(target.ID) {
			return ResidualResult{}, ErrInvalidTargetID
		}
		if _, repeated := seen[target.ID]; repeated {
			return ResidualResult{}, ErrDuplicateTargetID
		}
		seen[target.ID] = struct{}{}
		if target.ID == r.Residual {
			residual = index
		}
		order, err := decimal.Cmp(r.Profile, target.Weight, zero)
		if err != nil {
			return ResidualResult{}, err
		}
		if order < 0 {
			return ResidualResult{}, ErrNegativeWeight
		}
		if denominator, err = decimal.Add(r.Profile, denominator, target.Weight); err != nil {
			return ResidualResult{}, err
		}
		widest = max(widest, target.Weight.Scale())
	}
	if residual < 0 {
		return ResidualResult{}, ErrResidualTarget
	}
	if denominator.Sign() == 0 {
		return ResidualResult{}, ErrZeroTotalWeight
	}
	quanta, err := decimal.Quanta(r.Profile, r.Total, r.Quantum, r.Mode)
	if err != nil {
		return ResidualResult{}, err
	}
	quantized, err := decimal.RoundToQuantum(r.Profile, r.Total, r.Quantum, r.Mode)
	if err != nil {
		return ResidualResult{}, err
	}
	component, err := decimal.Sub(r.Profile, r.Total, quantized)
	if err != nil {
		return ResidualResult{}, err
	}
	negative := quanta.Sign() < 0
	units := new(big.Int).Abs(quanta)
	weights := make([]*big.Int, len(r.Targets))
	sum := new(big.Int)
	for index, target := range r.Targets {
		if widest-target.Weight.Scale()+digitCount(target.Weight.Coefficient()) > r.Limits.MaxIntermediateDigits {
			return ResidualResult{}, ErrIntermediateBound
		}
		scaled := target.Weight.Coefficient()
		scaled.Mul(scaled, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(widest-target.Weight.Scale())), nil))
		weights[index] = scaled
		sum.Add(sum, scaled)
	}
	if digitCount(units)+digitCount(sum) > r.Limits.MaxIntermediateDigits {
		return ResidualResult{}, ErrIntermediateBound
	}
	counts := make([]*big.Int, len(r.Targets))
	assigned := new(big.Int)
	for index, weight := range weights {
		counts[index] = new(big.Int).Quo(new(big.Int).Mul(units, weight), sum)
		assigned.Add(assigned, counts[index])
	}
	left := new(big.Int).Sub(units, assigned)
	if left.Sign() < 0 || left.Cmp(big.NewInt(int64(len(r.Targets)))) >= 0 {
		return ResidualResult{}, ErrConservation
	}
	counts[residual].Add(counts[residual], left)
	if negative {
		left.Neg(left)
	}
	leftover, err := decimal.New(r.Profile, new(big.Int).Mul(left, r.Quantum.Coefficient()), r.Quantum.Scale())
	if err != nil {
		return ResidualResult{}, err
	}
	shares := make([]Share, len(r.Targets))
	total := zero
	for index, target := range r.Targets {
		count := counts[index]
		if negative {
			count.Neg(count)
		}
		amount, err := decimal.New(r.Profile, count.Mul(count, r.Quantum.Coefficient()), r.Quantum.Scale())
		if err != nil {
			return ResidualResult{}, err
		}
		if total, err = decimal.Add(r.Profile, total, amount); err != nil {
			return ResidualResult{}, err
		}
		shares[index] = Share{ID: target.ID, Weight: target.Weight, Amount: amount}
	}
	sort.Slice(shares, func(a, b int) bool { return shares[a].ID < shares[b].ID })
	restored, err := decimal.Add(r.Profile, total, component)
	if err != nil {
		return ResidualResult{}, err
	}
	if !total.Equal(quantized) || !restored.Equal(r.Total) {
		return ResidualResult{}, ErrConservation
	}
	return ResidualResult{Result: Result{
		Algorithm:         ResidualAlgorithm,
		Encoding:          r.Encoding,
		ProfileID:         r.Profile.ID(),
		ProfileRevision:   r.Profile.Revision(),
		Mode:              r.Mode,
		Quantum:           r.Quantum,
		Original:          r.Total,
		Quantized:         quantized,
		RoundingComponent: component,
		Denominator:       denominator,
		Shares:            shares,
	}, Residual: r.Residual, Leftover: leftover}, nil
}
