package server

import (
	"errors"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func TestPoolsAreRefusedUntilTheirWiringExists(t *testing.T) {
	f := setup(t, SeedSample).ready()
	run := readyReconciliation(t, f, "rec-pool", "inv-pool", 1)
	for _, ref := range []reconcile.PoolRef{{Kind: reconcile.SharedPool, Pool: "shared-1", Version: 1, Run: "r"}, {Kind: reconcile.CostPool, Pool: "dc-seoul", Version: 1}} {
		if _, err := f.s.reconciliation.BalancePool(SampleWorkspace, run.id, ref); !errors.Is(err, reconcile.ErrPoolUnavailable) {
			t.Fatalf("%s: %v", ref.Kind, err)
		}
	}
	spec := reconcile.RunSpec{WorkspaceID: SampleWorkspace, ID: "pool-cost", Basis: reconcile.InternalCost, Customer: "customer", Period: "2026-10", Pool: "dc-seoul", Cost: "10", Currency: "USD",
		PoolEvidence: "ledger:1", AllocationEvidence: "alloc:1"}
	if _, err := f.s.reconciliation.Open(spec); !errors.Is(err, reconcile.ErrLinkRequired) {
		t.Fatalf("the production registry opened an internal cost run: %v", err)
	}
}
