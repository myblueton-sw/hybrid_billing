package reconcile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strconv"
	"time"
)

var (
	ErrPoolUnavailable  = fmt.Errorf("%w: cost_pool_unavailable", ErrRejected)
	ErrPoolUnsealed     = fmt.Errorf("%w: pool_unsealed", ErrRejected)
	ErrPoolSumDiffers   = fmt.Errorf("%w: pool_sum_differs", ErrRejected)
	ErrPoolBalanced     = fmt.Errorf("%w: pool_balanced_twice", ErrConflict)
	ErrDocumentBalanced = fmt.Errorf("%w: document_balanced_twice", ErrConflict)
)

type PoolKind string

const (
	CostPool   PoolKind = "cost_pool"
	SharedPool PoolKind = "shared_pool"
)

func (k PoolKind) known() bool { return k == CostPool || k == SharedPool }

type PoolRef struct {
	Kind    PoolKind `json:"kind,omitempty"`
	Pool    string   `json:"pool,omitempty"`
	Version int      `json:"version,omitempty"`
	Run     string   `json:"run,omitempty"`
}

func (p PoolRef) valid() bool {
	return p.Kind.known() && validID(p.Pool) && p.Version >= 1 && (p.Kind == CostPool && p.Run == "" || p.Kind == SharedPool && validID(p.Run))
}

func (p PoolRef) key() string { return join(string(p.Kind), p.Pool, strconv.Itoa(p.Version), p.Run) }

type PoolShare struct {
	Target   string
	Bearer   string
	Amount   string
	Residual bool
}

type PoolAllocation struct {
	Ref      PoolRef
	Currency string
	Amount   string
	Final    bool
	Shares   []PoolShare
}

type Pools interface {
	Allocation(workspaceID string, ref PoolRef) (PoolAllocation, error)
}

type poolsBox struct{ pools Pools }

type PoolBalance struct {
	Ref       PoolRef   `json:"ref,omitempty"`
	Total     string    `json:"total,omitempty"`
	Allocated string    `json:"allocated,omitempty"`
	Residual  string    `json:"residual,omitempty"`
	Shares    int       `json:"shares,omitempty"`
	Digest    string    `json:"digest,omitempty"`
	At        time.Time `json:"at,omitempty"`
}

func (r *Registry) UsePools(pools Pools) error {
	if r == nil || !r.built || pools == nil {
		return ErrInvalid
	}
	if !r.pools.CompareAndSwap(nil, &poolsBox{pools: pools}) {
		return ErrConflict
	}
	return nil
}

func (r *Registry) BalancePool(workspaceID, id string, ref PoolRef) (PoolBalance, error) {
	at, err := r.tick()
	if err != nil {
		return PoolBalance{}, err
	}
	if !validID(workspaceID) || !validID(id) || !ref.valid() {
		return PoolBalance{}, ErrInvalid
	}
	box := r.pools.Load()
	if box == nil {
		return PoolBalance{}, ErrPoolUnavailable
	}
	ready, err := r.Readiness(workspaceID, id)
	if err != nil {
		return PoolBalance{}, err
	}
	view, err := r.Run(workspaceID, id)
	if err != nil {
		return PoolBalance{}, err
	}
	if view.Spec.Basis != ProviderDocument || ready.Verdict != Ready {
		return PoolBalance{}, ErrRejected
	}
	got, err := box.pools.Allocation(workspaceID, ref)
	if err != nil {
		return PoolBalance{}, err
	}
	if !got.Final {
		return PoolBalance{}, ErrPoolUnsealed
	}
	total, parsed := parse(r.profile, view.Spec.Total)
	amount, stated := parse(r.profile, got.Amount)
	if got.Ref != ref || got.Currency != view.Spec.Currency || !parsed || !stated || amount.text() != total.text() || len(got.Shares) == 0 {
		return PoolBalance{}, ErrPoolSumDiffers
	}
	shares := append([]PoolShare(nil), got.Shares...)
	sort.Slice(shares, func(i, j int) bool { return shares[i].Target < shares[j].Target })
	allocated, residual := zero(), zero()
	h := sha256.New()
	for index, share := range shares {
		value, ok := parse(r.profile, share.Amount)
		if !ok || !validID(share.Target) || index > 0 && shares[index-1].Target == share.Target {
			return PoolBalance{}, ErrPoolSumDiffers
		}
		allocated.add(value, 1)
		if share.Residual {
			residual.add(value, 1)
		}
		h.Write([]byte(join(share.Target, share.Bearer, value.text(), strconv.FormatBool(share.Residual))))
	}
	if allocated.text() != total.text() {
		return PoolBalance{}, ErrPoolSumDiffers
	}
	balance := &PoolBalance{Ref: ref, Total: total.text(), Allocated: allocated.text(), Residual: residual.text(), Shares: len(shares), Digest: hex.EncodeToString(h.Sum(nil)), At: at}
	return r.recordPool(workspaceID, id, balance)
}

func (r *Registry) recordPool(workspaceID, id string, balance *PoolBalance) (PoolBalance, error) {
	if !balance.Ref.valid() || !validID(balance.Digest) || balance.Shares < 1 || balance.At.IsZero() {
		return PoolBalance{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return PoolBalance{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return PoolBalance{}, ws.missing(id)
	}
	if held.pool != nil {
		if held.pool.Ref == balance.Ref && held.pool.Digest == balance.Digest && held.pool.Total == balance.Total {
			return *held.pool, nil
		}
		return PoolBalance{}, ErrDocumentBalanced
	}
	if other := ws.balanced[balance.Ref.key()]; other != "" && other != id {
		return PoolBalance{}, ErrPoolBalanced
	}
	if held.state == Voided || held.spec.Basis != ProviderDocument {
		return PoolBalance{}, ErrRejected
	}
	stored := *balance
	held.pool = &stored
	ws.balanced[balance.Ref.key()] = id
	if err := r.note(Op{Kind: OpPoolBalance, At: balance.At, Workspace: workspaceID, ID: id, Pool: &stored}); err != nil {
		return PoolBalance{}, err
	}
	return stored, nil
}

func (r *Registry) RunPool(workspaceID, id string) (*PoolBalance, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) || !validID(id) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return nil, ws.missing(id)
	}
	if held.pool == nil {
		return nil, nil
	}
	copied := *held.pool
	return &copied, nil
}
