package costpool

import (
	"fmt"
	"sort"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrMSPMissing     = fmt.Errorf("%w: msp_target_missing", ErrInvalid)
	ErrWeightNotKnown = fmt.Errorf("%w: weight_not_known", ErrRejected)
)

const (
	IdleTarget         = ":idle"
	UnattributedTarget = ":unattributed"
	WeightNotKnown     = "weight_not_known"
)

func residualOf(targets []Target) string {
	for _, target := range targets {
		if target.Bearer == MSP {
			return target.ID
		}
	}
	return ""
}

func wholeNumber(text string) bool {
	if text == "" || len(text) > 1 && text[0] == '0' {
		return false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return false
		}
	}
	return true
}

func (r *Registry) place(workspaceID, name string, number int, made *basis, actor string, op Op) (State, error) {
	held := r.find(workspaceID, name, number)
	if held == nil {
		return "", ErrNotFound
	}
	if held.basis != nil {
		if held.basis.print != made.print {
			return "", ErrConflict
		}
		return held.state, nil
	}
	if held.state != Draft {
		return "", ErrRejected
	}
	if !held.admits(r, actor) {
		return "", ErrLimit
	}
	op.Workspace, op.Actor, op.Pool, op.Number = workspaceID, actor, name, number
	if err := r.note(op); err != nil {
		return "", err
	}
	held.writers[actor] = true
	held.basis = made
	held.touch(r)
	return held.state, nil
}

func (r *Registry) SetMeasuredBasis(workspaceID, name string, number int, spec MeasuredBasis, actor string) (State, error) {
	defer r.leave()
	if !r.enter() || !validID(actor) || !validID(workspaceID) || !validID(name) || number < 1 || !validID(spec.ID) || spec.Capacity != "" && !wholeNumber(spec.Capacity) {
		return "", ErrInvalid
	}
	if len(spec.Targets) > r.limits.Targets || len(spec.Provenance) > r.limits.Provenance {
		return "", ErrLimit
	}
	made := &basis{spec: Basis{ID: spec.ID, Measure: MeasuredEnergy, Capacity: spec.Capacity}, weights: map[string]decimal.Decimal{}}
	for _, stated := range spec.Targets {
		made.spec.Targets = append(made.spec.Targets, Target{ID: stated.ID, Bearer: stated.Bearer, Weight: stated.Quantity, Idle: stated.Idle})
	}
	sort.Slice(made.spec.Targets, func(a, b int) bool { return made.spec.Targets[a].ID < made.spec.Targets[b].ID })
	prints := []string{spec.ID, string(MeasuredEnergy), spec.Capacity}
	seen := map[string]bool{}
	sum, bounded := r.zero, false
	for _, target := range made.spec.Targets {
		var bearer Bearer
		switch target.ID {
		case IdleTarget:
			bearer = MSP
		case UnattributedTarget:
			bearer = Unattributed
		default:
			bearer = Organization
		}
		if !validID(target.ID) || seen[target.ID] || target.Bearer != bearer || target.Idle != (target.ID == IdleTarget) || target.Weight != "" && !wholeNumber(target.Weight) {
			return "", ErrInvalid
		}
		seen[target.ID] = true
		prints = append(prints, target.ID, string(target.Bearer), target.Weight, strconv.FormatBool(target.Idle))
		if target.Weight == "" {
			made.without++
			continue
		}
		weight, parsed := r.number(target.Weight)
		if !parsed || !r.add(&sum, weight) {
			bounded = true
			continue
		}
		made.weights[target.ID] = weight
	}
	if made.without == 0 && spec.Capacity == "" {
		return "", ErrInvalid
	}
	made.provenance = append([]Provenance(nil), spec.Provenance...)
	sort.Slice(made.provenance, func(a, b int) bool { return made.provenance[a].Record < made.provenance[b].Record })
	prints = append(prints, "provenance")
	for index, source := range made.provenance {
		if !validID(source.Record) || source.Revision < 1 || index > 0 && made.provenance[index-1].Record == source.Record {
			return "", ErrInvalid
		}
		prints = append(prints, source.Record, strconv.Itoa(source.Revision))
	}
	if !seen[IdleTarget] {
		return "", ErrMSPMissing
	}
	var capacity decimal.Decimal
	if spec.Capacity != "" {
		var parsed bool
		if capacity, parsed = r.number(spec.Capacity); !parsed {
			bounded = true
		}
	}
	if bounded {
		return "", ErrLimit
	}
	if made.without == 0 {
		if order, err := decimal.Cmp(r.profile, sum, capacity); err != nil || order != 0 || capacity.Sign() <= 0 {
			return "", ErrInvalid
		}
	}
	made.residual, made.print = IdleTarget, join(prints...)
	recorded := MeasuredBasis{ID: spec.ID, Capacity: spec.Capacity, Provenance: append([]Provenance(nil), made.provenance...)}
	for _, target := range made.spec.Targets {
		recorded.Targets = append(recorded.Targets, MeasuredTarget{ID: target.ID, Bearer: target.Bearer, Quantity: target.Weight, Idle: target.Idle})
	}
	return r.place(workspaceID, name, number, made, actor, Op{Kind: OpMeasuredBasis, Measured: &recorded})
}
