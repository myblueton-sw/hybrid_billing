package connectors

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

const (
	pinnedCostJournal = "098f9e9f856d32fcb4aba05c0c8025814e3380a3f59af438e5ea06376143c74f"
	pinnedProfiles    = "7751f3232e5e17ade8f5f62e3d6cdfcf983bb00e46401f6942b54a6261827428"
)

func costJournal(t *testing.T) (string, string) {
	t.Helper()
	j := openJournaled(t, testLimits)
	b := j.bench
	b.completed(files("a", 3))
	b.ok("validate", second(b.r.Validate("w1", "conn-1", false)))
	b.ok("start", b.r.Start(files("b", 4)))
	b.ok("manifest", second(b.r.DeclareManifest("w1", "b", SourceListed, parts(2))))
	b.ok("throttled", b.r.Throttled("w1", "b", time.Minute))
	for _, reason := range []LossReason{PermissionWithdrawn, CredentialExpired, ConnectionDisabled} {
		interruption := b.view("b").Interruption + 1
		b.ok("lost", b.r.AccessLost("w1", "b", interruption, reason))
		b.pass(time.Hour)
		b.ok("resume", b.r.Resume("w1", "b", interruption))
	}
	for _, given := range parts(2) {
		b.ok("part", second(b.r.ReceivePart("w1", "b", given)))
	}
	b.ok("complete", second(b.r.Complete("w1", "b")))
	paged := pages("p", 4)
	paged.ScopeID, paged.Operation = "paged", FetchInvoices
	b.ok("start pages", b.r.Start(paged))
	b.ok("total", second(b.r.DeclareTotal("w1", "p", 2, 30)))
	b.ok("page", second(b.r.ReceivePage("w1", "p", "c0", "c1", 10, sum(1))))
	b.ok("abandon", b.r.Abandon("w1", "p", Restarted))
	var ops []Op
	var profiles []Profile
	for _, op := range j.tape.ops {
		if op.Kind != OpSettings {
			ops = append(ops, op)
			continue
		}
		for _, held := range op.Settings.Profiles {
			if held.ID != "vcentersim-v1" {
				profiles = append(profiles, held)
			}
		}
	}
	return digestOf(t, ops), digestOf(t, profiles)
}

func digestOf(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func TestExistingOperationsEncodeAsBefore(t *testing.T) {
	ops, profiles := costJournal(t)
	if ops != pinnedCostJournal || profiles != pinnedProfiles {
		t.Errorf("the cost journal encodes as %s and the earlier profiles as %s; existing operations, kinds, reasons and profiles must encode byte for byte as before", ops, profiles)
	}
}
