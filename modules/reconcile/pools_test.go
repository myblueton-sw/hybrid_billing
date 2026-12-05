package reconcile

import (
	"errors"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type sharedAdapter struct{ r *sharedpool.Registry }

func (a sharedAdapter) Allocation(workspaceID string, ref PoolRef) (PoolAllocation, error) {
	if ref.Kind != SharedPool {
		return PoolAllocation{}, ErrPoolUnavailable
	}
	spec, err := a.r.Pool(workspaceID, ref.Pool, ref.Version)
	if err != nil {
		return PoolAllocation{}, ErrNotFound
	}
	view, err := a.r.Run(workspaceID, ref.Pool, ref.Version, ref.Run)
	if err != nil {
		return PoolAllocation{}, ErrNotFound
	}
	out := PoolAllocation{Ref: ref, Currency: spec.Currency, Amount: spec.Amount, Final: view.State == sharedpool.Published}
	if !out.Final {
		return out, nil
	}
	for after := ""; ; {
		page, err := a.r.Shares(workspaceID, ref.Pool, ref.Version, ref.Run, after, 4)
		if err != nil {
			return PoolAllocation{}, err
		}
		for _, share := range page.Items {
			out.Shares = append(out.Shares, PoolShare{Target: share.Target, Bearer: string(share.Bearer), Amount: share.Amount, Residual: share.Residual})
			after = share.Target
		}
		if !page.More {
			return out, nil
		}
	}
}

type droppingAdapter struct{ inner Pools }

func (d droppingAdapter) Allocation(workspaceID string, ref PoolRef) (PoolAllocation, error) {
	out, err := d.inner.Allocation(workspaceID, ref)
	if err == nil && len(out.Shares) > 0 {
		out.Shares = out.Shares[1:]
	}
	return out, err
}

func sharedPools(t *testing.T) *sharedpool.Registry {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "pool", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 12, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	r, err := sharedpool.NewRegistry(sharedpool.Limits{Pools: 3, Versions: 6, Runs: 8, Chunks: 4, ChunkWeights: 8, Targets: 8, Page: 4, MaxPeriod: 40 * 24 * time.Hour, Intermediate: 40}, profile, func() time.Time { return start })
	if err != nil {
		t.Fatal(err)
	}
	from, to := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	for version, capacity := range map[int]string{1: "", 2: "100"} {
		spec := sharedpool.Spec{WorkspaceID: "ws1", Pool: "shared-1", Version: version, Currency: "KRW", PeriodStart: from, PeriodEnd: to, Amount: "1000000", Quantum: "1", Capacity: capacity, Denominator: sharedpool.ByWeights, ResidualBearer: sharedpool.MSP}
		if capacity != "" {
			spec.Denominator = sharedpool.ByCapacity
		}
		if err := r.OpenPool(spec, "opener"); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func publishShared(t *testing.T, r *sharedpool.Registry, version int, id string, publish bool, weights ...sharedpool.Weight) {
	t.Helper()
	if _, err := r.StartRun("ws1", "shared-1", version, sharedpool.RunSpec{ID: id, Purpose: sharedpool.Simulation, Chunks: 1}, "starter"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.StageChunk("ws1", "shared-1", version, id, 1, weights, "starter"); err != nil {
		t.Fatal(err)
	}
	if state, err := r.Seal("ws1", "shared-1", version, id, "starter"); err != nil || state != sharedpool.Sealed {
		t.Fatal(state, err)
	}
	if publish {
		if _, err := r.Publish("ws1", "shared-1", version, id, sharedpool.Approval{Approver: "publisher"}); err != nil {
			t.Fatal(err)
		}
	}
}

func poolDocument(h *harness, id, document, total string) {
	h.t.Helper()
	spec := rev(id, 1, "KRW")
	spec.Document, spec.Total = document, total
	h.open(spec)
	h.post(id, Part{ID: "p-" + id, Amount: total, Currency: "KRW", Kind: Billed, Source: "s-" + id})
	h.close(id)
}

func weight(target string, bearer sharedpool.Bearer, value string) sharedpool.Weight {
	return sharedpool.Weight{Target: target, Bearer: bearer, Weight: value}
}

func TestAPoolDocumentBalancesExactlyAgainstAPublishedSharedPoolRun(t *testing.T) {
	h, journal := journaled(t)
	poolDocument(h, "doc-1", "pool-inv-1", "1000000")
	run := PoolRef{Kind: SharedPool, Pool: "shared-1", Version: 1, Run: "r"}
	wantErr(t, second(h.r.BalancePool("ws1", "doc-1", run)), ErrPoolUnavailable, "no pool port")
	pools := sharedPools(t)
	publishShared(t, pools, 1, "r", true, weight("org-a", sharedpool.Organization, "60"), weight("org-b", sharedpool.Organization, "25"), weight("org-c", sharedpool.Organization, "10"),
		weight("ops", sharedpool.MSP, "3"), weight("lost", sharedpool.Unattributed, "1"))
	publishShared(t, pools, 2, "below", true, weight("org-a", sharedpool.Organization, "60.0"), weight("org-b", sharedpool.Organization, "25"))
	publishShared(t, pools, 1, "held", false, weight("org-a", sharedpool.Organization, "1"))
	if err := h.r.UsePools(sharedAdapter{r: pools}); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.UsePools(sharedAdapter{r: pools}), ErrConflict, "a second port")
	balance, err := h.r.BalancePool("ws1", "doc-1", run)
	if err != nil || balance.Allocated != "1000000" || balance.Total != "1000000" || balance.Residual != "1" || balance.Shares != 6 || len(balance.Digest) != 64 {
		t.Fatalf("%+v %v", balance, err)
	}
	if again, err := h.r.BalancePool("ws1", "doc-1", run); err != nil || again != balance {
		t.Fatal("an identical repeat", again, err)
	}
	poolDocument(h, "doc-2", "pool-inv-2", "1000000")
	wantErr(t, second(h.r.BalancePool("ws1", "doc-2", run)), ErrPoolBalanced, "a pool run balanced against a second document")
	below := PoolRef{Kind: SharedPool, Pool: "shared-1", Version: 2, Run: "below"}
	wantErr(t, second(h.r.BalancePool("ws1", "doc-1", below)), ErrDocumentBalanced, "a document balanced twice")
	residual, err := h.r.BalancePool("ws1", "doc-2", below)
	if err != nil || residual.Allocated != "1000000" || residual.Residual != "150000" || residual.Shares != 3 {
		t.Fatalf("the remainder below the capacity is kept as its own share: %+v %v", residual, err)
	}
	poolDocument(h, "doc-3", "pool-inv-3", "1000000")
	wantErr(t, second(h.r.BalancePool("ws1", "doc-3", PoolRef{Kind: SharedPool, Pool: "shared-1", Version: 1, Run: "held"})), ErrPoolUnsealed, "a run that is not published")
	poolDocument(h, "doc-4", "pool-inv-4", "999999")
	wantErr(t, second(h.r.BalancePool("ws1", "doc-4", run)), ErrPoolSumDiffers, "a document total that differs")
	h.open(rev("open-doc", 1, "KRW"))
	wantErr(t, second(h.r.BalancePool("ws1", "open-doc", run)), ErrRejected, "a document that is not ready")
	wantErr(t, second(h.r.BalancePool("ws1", "doc-3", PoolRef{Kind: CostPool, Pool: "dc-seoul", Version: 1})), ErrPoolUnavailable, "a cost pool without its port")
	wantErr(t, second(h.r.BalancePool("ws1", "doc-3", PoolRef{Kind: CostPool, Pool: "dc-seoul", Version: 1, Run: "r"})), ErrInvalid, "a cost pool names no run")
	wantErr(t, second(h.r.BalancePool("ws2", "doc-1", run)), ErrNotFound, "another workspace")
	if stored, err := h.r.RunPool("ws1", "doc-1"); err != nil || stored == nil || *stored != balance {
		t.Fatal(stored, err)
	}
	restarted, _, err := restart(t, h.clock, journal.ops(t), testSettings())
	if err != nil || restarted.dump() != h.r.dump() {
		t.Fatal("pool balances do not replay", err)
	}
	if replayed, _ := restarted.RunPool("ws1", "doc-2"); replayed == nil || *replayed != residual {
		t.Fatal(replayed)
	}
	if err := restarted.UsePools(sharedAdapter{r: pools}); err != nil {
		t.Fatal(err)
	}
	poolDocument(&harness{t: t, r: restarted, clock: h.clock}, "doc-5", "pool-inv-5", "1000000")
	wantErr(t, second(restarted.BalancePool("ws1", "doc-5", run)), ErrPoolBalanced, "a pool run balanced before the restart")
}

func TestNoShareOrRemainderIsDropped(t *testing.T) {
	h := newHarness(t, nil)
	poolDocument(h, "doc-1", "pool-inv-1", "1000000")
	pools := sharedPools(t)
	publishShared(t, pools, 2, "below", true, weight("org-a", sharedpool.Organization, "60"), weight("org-b", sharedpool.Organization, "25"))
	if err := h.r.UsePools(droppingAdapter{inner: sharedAdapter{r: pools}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.BalancePool("ws1", "doc-1", PoolRef{Kind: SharedPool, Pool: "shared-1", Version: 2, Run: "below"}); !errors.Is(err, ErrPoolSumDiffers) {
		t.Fatalf("an allocation with its remainder dropped: %v", err)
	}
	if stored, _ := h.r.RunPool("ws1", "doc-1"); stored != nil {
		t.Fatal("a refused balance was stored")
	}
	if got := h.ready("doc-1"); got != "ready[] determined" {
		t.Fatal(got)
	}
	h.open(pooled("pool-cost"))
	if got := h.ready("pool-cost"); got != "not_ready[cost_pool_unavailable] undetermined" {
		t.Fatal("an internal cost stays not ready:", got)
	}
}
