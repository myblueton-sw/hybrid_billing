package evidencestore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

var testKey = bytes.Repeat([]byte{0xa7, 0x3c, 0x51, 0xe9}, 8)

var testLabel = []byte{1, 2, 3, 4, 5, 6, 7, 8}

func keySource() *bytes.Reader {
	return bytes.NewReader(append(append([]byte{}, testKey...), testLabel...))
}

type rig struct {
	t     testing.TB
	store *Store
	reg   *evidence.Registry
}

func registryLimits() evidence.Limits {
	return evidence.Limits{Workspaces: 8, Tombstones: 100, RecordDays: 30, Artifacts: 5000, Bundles: 100, Holds: 50, Gaps: 50, Instances: 6, Items: 40, HoldBundles: 10, Restricted: 10, Page: 5, Listed: 3}
}

func newRig(t testing.TB, budgetMiB int) *rig {
	t.Helper()
	store, err := newStore(Config{BudgetMiB: budgetMiB}, keySource())
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	reg, err := evidence.NewRegistry(registryLimits(), func() time.Time { return at }, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Bind(reg); err != nil {
		t.Fatal(err)
	}
	return &rig{t: t, store: store, reg: reg}
}

func sum(body []byte) string {
	digest := sha256.Sum256(body)
	return hex.EncodeToString(digest[:])
}

func (r *rig) put(workspaceID, artifactID string, body []byte) Receipt {
	r.t.Helper()
	receipt, err := r.store.Put(workspaceID, artifactID, sum(body), int64(len(body)), bytes.NewReader(body))
	if err != nil {
		r.t.Fatalf("put %s/%s: %v", workspaceID, artifactID, err)
	}
	return receipt
}

func (r *rig) register(workspaceID, artifactID string, body []byte) Receipt {
	r.t.Helper()
	receipt := r.put(workspaceID, artifactID, body)
	spec := evidence.ArtifactSpec{WorkspaceID: workspaceID, ID: artifactID, Kind: evidence.Result, Version: "v1", Digest: sum(body), Size: int64(len(body)), Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}
	if _, err := r.reg.Register(spec); err != nil {
		r.t.Fatalf("register %s/%s: %v", workspaceID, artifactID, err)
	}
	return receipt
}

func (r *rig) object(location string) *object {
	r.t.Helper()
	r.store.mu.RLock()
	defer r.store.mu.RUnlock()
	held := r.store.data.objects[location]
	if held == nil {
		r.t.Fatalf("no object at %s", location)
	}
	return held
}

func (r *rig) loss(workspaceID, artifactID, location string) (bool, evidence.LossReason) {
	r.t.Helper()
	view, err := r.reg.Artifact(workspaceID, artifactID)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, held := range view.Instances {
		if held.Custody.Location == location {
			return held.Lost, held.Reason
		}
	}
	r.t.Fatalf("no instance at %s", location)
	return false, ""
}

func want(t testing.TB, got, expected error) {
	t.Helper()
	if !errors.Is(got, expected) {
		t.Fatalf("error %v, want %v", got, expected)
	}
}
