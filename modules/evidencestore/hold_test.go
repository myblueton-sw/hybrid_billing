package evidencestore

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

func (r *remoteRig) remoteItem(remote *RemoteStore, id string, kind evidence.Kind, body []byte) RemoteObject {
	r.t.Helper()
	lock := remoteStart.AddDate(2, 0, 0)
	object, err := remote.Write("ws1", id, sum(body), int64(len(body)), lock, bytes.NewReader(body))
	if err != nil {
		r.t.Fatal(err)
	}
	verified, err := r.verifier.Verify(remote, "ws1", id, sum(body), int64(len(body)), object.Location, remoteStart.AddDate(1, 0, 0))
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.reg.Register(evidence.ArtifactSpec{WorkspaceID: "ws1", ID: id, Kind: kind, Version: "v1", Digest: sum(body), Size: int64(len(body)), Custody: verified.Custody()}); err != nil {
		r.t.Fatal(err)
	}
	return object
}

func (r *remoteRig) productItem(id string, kind evidence.Kind) {
	r.t.Helper()
	body := []byte("body of " + id)
	receipt := r.put("ws1", id, body)
	if _, err := r.reg.Register(evidence.ArtifactSpec{WorkspaceID: "ws1", ID: id, Kind: kind, Version: "v1", Digest: sum(body), Size: int64(len(body)), Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}); err != nil {
		r.t.Fatal(err)
	}
}

func TestAHoldCopyOverBudgetRecordsACopyGap(t *testing.T) {
	r := newRemoteRig(t)
	remote := r.synthetic("s1")
	large := bytes.Repeat([]byte{7}, (MinBudgetMiB+1)<<20)
	small := []byte("a small remote manifest")
	bigObject := r.remoteItem(remote, "src-1", evidence.SourceOriginal, large)
	smallObject := r.remoteItem(remote, "man-1", evidence.InputManifest, small)
	items := []evidence.Item{{Role: evidence.SourceOriginal, Artifact: "src-1"}, {Role: evidence.InputManifest, Artifact: "man-1"}}
	for id, kind := range map[string]evidence.Kind{"map-1": evidence.Mapping, "att-1": evidence.Attribution, "pol-1": evidence.Policy, "eng-1": evidence.Engine, "res-1": evidence.Result} {
		r.productItem(id, kind)
		items = append(items, evidence.Item{Role: kind, Artifact: id})
	}
	spec := evidence.BundleSpec{WorkspaceID: "ws1", ID: "b1", Customer: "cust-1", Period: "2026-11", Target: "t1", RetainUntil: remoteStart.AddDate(1, 0, 0), Items: items}
	if out, err := r.reg.Confirm(spec); err != nil || out.State != evidence.Confirmed {
		t.Fatalf("%+v %v", out, err)
	}
	hold := evidence.HoldSpec{WorkspaceID: "ws1", ID: "h1", Reason: "case", Placer: "op-7", Scope: evidence.Scope{Customer: "cust-1", Period: "2026-11"}}
	held, err := r.reg.PlaceHold(hold)
	if err != nil || held.State != evidence.Active || !reflect.DeepEqual(held.CopyNeeded, []string{"man-1", "src-1"}) {
		t.Fatalf("%+v %v", held, err)
	}
	copied, err := r.store.Import(remote, "ws1", "man-1", sum(small), smallObject.Location)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.reg.AddCustody("ws1", "man-1", evidence.Custody{Kind: evidence.Product, Location: copied.Location, Receipt: copied.Receipt}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.Import(remote, "ws1", "src-1", sum(large), bigObject.Location); !errors.Is(err, ErrLimit) {
		t.Fatalf("the copy over budget: %v", err)
	}
	gaps, err := r.reg.RecordCopyFailure("ws1", "h1", "src-1")
	if err != nil || gaps.Total != 1 {
		t.Fatalf("%+v %v", gaps, err)
	}
	open, err := r.reg.Gaps("ws1", "cust-1", "2026-11")
	if err != nil || !reflect.DeepEqual(open, gaps) {
		t.Fatalf("%+v %v", open, err)
	}
	again, err := r.reg.PlaceHold(hold)
	if err != nil || !reflect.DeepEqual(again.CopyNeeded, []string{"src-1"}) {
		t.Fatalf("only the failed copy is still needed: %+v %v", again, err)
	}
	inspection, err := r.reg.Inspect("ws1", "b1")
	if err != nil || inspection.Verdict != evidence.Held || inspection.AtRiskTotal != 1 || !reflect.DeepEqual(inspection.Open, gaps) {
		t.Fatalf("%+v %v", inspection, err)
	}
}
