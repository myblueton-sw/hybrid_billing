package costpool

import (
	"errors"
	"fmt"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/allocation"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type sums struct {
	total     decimal.Decimal
	byKind    map[Kind]decimal.Decimal
	byAsset   map[string]decimal.Decimal
	byGrade   map[Grade]decimal.Decimal
	poolLevel decimal.Decimal
	hasPool   bool
	summed    int
	unknown   int
}

func summed(made *component) bool { return made.spec.IncludedIn == "" }

func (r *Registry) add(target *decimal.Decimal, amount decimal.Decimal) bool {
	sum, err := decimal.Add(r.profile, *target, amount)
	*target = sum
	return err == nil
}

func (r *Registry) total(held *version) (sums, bool) {
	out := sums{total: r.zero, poolLevel: r.zero, byKind: map[Kind]decimal.Decimal{}, byAsset: map[string]decimal.Decimal{}, byGrade: map[Grade]decimal.Decimal{}}
	fits := true
	for _, made := range held.components {
		if !summed(made) {
			continue
		}
		out.summed++
		if !made.known {
			out.unknown++
			continue
		}
		fits = r.add(&out.total, made.amount) && fits
		kind, ok := out.byKind[made.spec.Kind]
		if !ok {
			kind = r.zero
		}
		fits = r.add(&kind, made.amount) && fits
		out.byKind[made.spec.Kind] = kind
		if made.spec.Asset == "" {
			out.hasPool = true
			fits = r.add(&out.poolLevel, made.amount) && fits
		} else {
			owned, ok := out.byAsset[made.spec.Asset]
			if !ok {
				owned = r.zero
			}
			fits = r.add(&owned, made.amount) && fits
			out.byAsset[made.spec.Asset] = owned
		}
		if made.spec.Power != nil {
			graded, ok := out.byGrade[made.spec.Power.Grade]
			if !ok {
				graded = r.zero
			}
			fits = r.add(&graded, made.amount) && fits
			out.byGrade[made.spec.Power.Grade] = graded
		}
	}
	return out, fits
}

func (r *Registry) quantum(held *version) decimal.Decimal {
	value, _ := r.number(held.spec.Quantum)
	return value
}

func (held *version) without() int {
	count := 0
	for _, owned := range held.assets {
		if !owned.component {
			count++
		}
	}
	return count
}

func (r *Registry) overlapping(held *version) []int {
	var out []int
	for number, other := range held.home.versions {
		if number != held.spec.Supersedes && other.current() && held.overlaps(other) {
			out = append(out, number)
		}
	}
	sort.Ints(out)
	return out
}

var ErrRetentionShort = fmt.Errorf("%w: document_retention_short", ErrRejected)

func sameApproval(a, b Approval) bool {
	return a.Approver == b.Approver && a.Reference == b.Reference && a.Document.Artifact == b.Document.Artifact && a.Document.Digest == b.Document.Digest
}

func (r *Registry) RecordApproval(workspaceID, name string, number int, approval Approval) (State, error) {
	defer r.leave()
	document := approval.Document
	if !r.enter() || !validID(workspaceID) || !validID(name) || number < 1 || !validID(approval.Approver) || !validID(approval.Reference) || !validID(document.Artifact) || !validDigest(document.Digest) ||
		document.RetainUntil.IsZero() || document.RetainUntil.Round(0).Nanosecond() != 0 || document.FinalDays < 0 || document.FinalDays > maxFinalDays {
		return "", ErrInvalid
	}
	approval.Document.RetainUntil = document.RetainUntil.UTC().Round(0)
	held := r.find(workspaceID, name, number)
	if held == nil {
		return "", ErrNotFound
	}
	if held.recorded {
		if !sameApproval(held.approval, approval) {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.state != Draft {
		return "", ErrRejected
	}
	if approval.Approver == held.opener || held.writers[approval.Approver] {
		return "", ErrSelfApproval
	}
	if document.FinalDays == 0 || approval.Document.RetainUntil.Before(held.spec.PeriodEnd.AddDate(0, 0, document.FinalDays)) {
		return "", ErrRetentionShort
	}
	figures, fits := r.total(held)
	if figures.summed == 0 || figures.unknown > 0 || held.without() > 0 || held.basis == nil {
		return "", ErrRejected
	}
	if held.basis.without > 0 {
		return "", ErrWeightNotKnown
	}
	if held.powered() && len(held.spec.Covers) == 0 {
		return "", ErrPowerScopeMissing
	}
	if err := r.complete(workspaceID, held.spec); err != nil {
		return "", err
	}
	var named *version
	if held.spec.Supersedes != 0 {
		if named = held.home.versions[held.spec.Supersedes]; named.superseded {
			return "", ErrRejected
		}
		if r.inUse(workspaceID, name, named) {
			return "", ErrShareInUse
		}
	}
	if len(r.overlapping(held)) > 0 || !r.cited(held) {
		return "", ErrRejected
	}
	if !fits {
		return "", ErrLimit
	}
	quantum := r.quantum(held)
	if figures.total.Scale() > quantum.Scale() {
		return "", ErrRejected
	}
	direct, remainder, err := r.direct(held)
	if err != nil {
		return "", err
	}
	targets := make([]allocation.Target, 0, len(held.basis.spec.Targets))
	for _, target := range held.basis.spec.Targets {
		targets = append(targets, allocation.Target{ID: target.ID, Weight: held.basis.weights[target.ID]})
	}
	result, err := allocation.FloorResidualV1(allocation.ResidualRequest{Request: allocation.Request{Profile: r.profile, Limits: allocation.Limits{MaxTargets: r.limits.Targets, MaxIntermediateDigits: r.limits.Intermediate},
		Encoding: allocation.EncodingASCIIBytewiseV1, Total: remainder, Quantum: quantum, Mode: decimal.HalfEven, Targets: targets}, Residual: held.basis.residual})
	switch {
	case errors.Is(err, decimal.ErrResultBound) || errors.Is(err, decimal.ErrIntermediateBound) || errors.Is(err, allocation.ErrIntermediateBound):
		return "", ErrLimit
	case err != nil || len(result.Shares) != len(targets):
		return "", ErrSelfCheck
	}
	stored := &Figures{Total: figures.total.String(), ByKind: map[Kind]string{}, ByGrade: map[Grade]string{}, ByBearer: map[Bearer]string{}, AssetSums: len(figures.byAsset), HasPoolLevel: figures.hasPool}
	shares := make([]Share, len(result.Shares))
	classes := map[Bearer]decimal.Decimal{}
	all, classed, idle := r.zero, r.zero, r.zero
	sound := true
	for index, target := range held.basis.spec.Targets {
		share := result.Shares[index]
		if share.ID != target.ID || share.Amount.Sign() < 0 {
			return "", ErrSelfCheck
		}
		amount := share.Amount
		if added, ok := direct[target.ID]; ok {
			if !r.add(&amount, added) {
				return "", ErrSelfCheck
			}
			shares[index].Direct = added.String()
		}
		shares[index].Target, shares[index].Bearer, shares[index].Weight, shares[index].Idle, shares[index].Amount = target.ID, target.Bearer, target.Weight, target.Idle, amount.String()
		class, ok := classes[target.Bearer]
		if !ok {
			class = r.zero
		}
		sound = r.add(&class, amount) && r.add(&all, amount) && sound
		classes[target.Bearer] = class
		if target.Idle {
			stored.HasIdle = true
			sound = r.add(&idle, share.Amount) && sound
		}
	}
	for class, sum := range classes {
		stored.ByBearer[class] = sum.String()
		sound = r.add(&classed, sum) && sound
	}
	if order, err := decimal.Cmp(r.profile, all, figures.total); !sound || err != nil || order != 0 {
		return "", ErrSelfCheck
	}
	if order, err := decimal.Cmp(r.profile, classed, figures.total); err != nil || order != 0 {
		return "", ErrSelfCheck
	}
	for kind, sum := range figures.byKind {
		stored.ByKind[kind] = sum.String()
	}
	for grade, sum := range figures.byGrade {
		stored.ByGrade[grade] = sum.String()
	}
	if figures.hasPool {
		stored.PoolLevel = figures.poolLevel.String()
	}
	if stored.HasIdle {
		stored.Idle = idle.String()
	}
	residual := idle
	for _, target := range held.basis.spec.Targets {
		if target.ID == held.basis.residual && !target.Idle && !r.add(&residual, result.Leftover) {
			return "", ErrSelfCheck
		}
	}
	stored.Rounding, stored.Residual, stored.ResidualTarget = result.Leftover.String(), residual.String(), held.basis.residual
	for _, made := range held.components {
		switch {
		case summed(made):
		case made.known:
			stored.IncludedKnown++
		default:
			stored.IncludedNotKnown++
		}
	}
	for _, owned := range held.assets {
		if owned.spec.Acquisition != "" {
			stored.PricesStated++
		} else {
			stored.PricesNotStated++
		}
	}
	if err := r.note(Op{Kind: OpApproval, Workspace: workspaceID, Actor: approval.Approver, Pool: name, Number: number, Approval: &approval}); err != nil {
		return "", err
	}
	held.assetSums = make([]AssetSum, 0, len(figures.byAsset))
	for id, sum := range figures.byAsset {
		held.assetSums = append(held.assetSums, AssetSum{Asset: id, Sum: sum.String()})
	}
	sort.Slice(held.assetSums, func(a, b int) bool { return held.assetSums[a].Asset < held.assetSums[b].Asset })
	held.figures, held.shares, held.approval = stored, shares, approval
	held.state, held.recorded = ApprovalRecorded, true
	held.mark()
	if named != nil {
		named.superseded, named.supersededBy, named.changed = true, number, r.now
	}
	held.touch(r)
	return held.state, nil
}

func (r *Registry) Withdraw(workspaceID, name string, number int, reason WithdrawReason, actor string) error {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || (reason != EnteredInError && reason != ByOperator) {
		return ErrInvalid
	}
	held := r.find(workspaceID, name, number)
	if held == nil {
		return ErrNotFound
	}
	if held.state == Withdrawn {
		if held.reason != reason {
			return ErrConflict
		}
		return nil
	}
	if r.inUse(workspaceID, name, held) {
		return ErrShareInUse
	}
	if err := r.note(Op{Kind: OpWithdraw, Workspace: workspaceID, Actor: actor, Pool: name, Number: number, Reason: reason}); err != nil {
		return err
	}
	held.state, held.reason, held.withdrawnBy = Withdrawn, reason, actor
	held.touch(r)
	return nil
}

func (r *Registry) direct(held *version) (map[string]decimal.Decimal, decimal.Decimal, error) {
	out := map[string]decimal.Decimal{}
	remainder := r.zero
	organizations := map[string]bool{}
	for _, target := range held.basis.spec.Targets {
		organizations[target.ID] = target.Bearer == Organization
	}
	for _, made := range held.components {
		if !summed(made) {
			continue
		}
		if made.spec.Target == "" {
			if !r.add(&remainder, made.amount) {
				return nil, decimal.Decimal{}, ErrLimit
			}
			continue
		}
		if !organizations[made.spec.Target] {
			return nil, decimal.Decimal{}, ErrRejected
		}
		added, ok := out[made.spec.Target]
		if !ok {
			added = r.zero
		}
		if !r.add(&added, made.amount) {
			return nil, decimal.Decimal{}, ErrLimit
		}
		out[made.spec.Target] = added
	}
	return out, remainder, nil
}
