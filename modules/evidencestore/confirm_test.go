package evidencestore

import (
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

func TestOnlyVerifierAttachedRemoteCustodyIsRegistered(t *testing.T) {
	r := newRemoteRig(t)
	remote := r.synthetic("s1")
	body := []byte("remote original")
	lock := remoteStart.AddDate(2, 0, 0)
	made := r.write(remote, "ws1", "a1", body, lock)
	spec := evidence.ArtifactSpec{WorkspaceID: "ws1", ID: "a1", Kind: evidence.Result, Version: "v1", Digest: sum(body), Size: int64(len(body)),
		Custody: evidence.Custody{Kind: evidence.Remote, Location: made.Location, VerifiedUntil: lock, Evidence: "rv-forged"}}
	if _, err := r.reg.Register(spec); err != evidence.ErrRejected {
		t.Fatalf("a caller-declared remote custody: %v", err)
	}
	verified, err := r.verifier.Verify(remote, "ws1", "a1", sum(body), int64(len(body)), made.Location, remoteStart.AddDate(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*evidence.ArtifactSpec){
		"another end":       func(s *evidence.ArtifactSpec) { s.Custody.VerifiedUntil = lock.Add(time.Hour) },
		"another location":  func(s *evidence.ArtifactSpec) { s.Custody.Location = flipped(made.Location) },
		"another size":      func(s *evidence.ArtifactSpec) { s.Size++ },
		"another artifact":  func(s *evidence.ArtifactSpec) { s.ID = "a2" },
		"another workspace": func(s *evidence.ArtifactSpec) { s.WorkspaceID = "ws2" },
	} {
		forged := spec
		forged.Custody = verified.Custody()
		change(&forged)
		if _, err := r.reg.Register(forged); err != evidence.ErrRejected {
			t.Fatalf("%s: %v", name, err)
		}
	}
	spec.Custody = verified.Custody()
	if _, err := r.reg.Register(spec); err != nil {
		t.Fatal(err)
	}
	view, err := r.reg.Artifact("ws1", "a1")
	if err != nil || len(view.Instances) != 1 || view.Instances[0].Assurance != Assurance {
		t.Fatalf("the registry does not read %q: %+v %v", Assurance, view.Instances, err)
	}
	other := evidence.ArtifactSpec{WorkspaceID: "ws1", ID: "b1", Kind: evidence.Result, Version: "v1", Digest: sum([]byte("b")), Size: 1, Custody: evidence.Custody{Kind: evidence.Remote, Location: "rl-" + made.Location[3:]}}
	if _, err := r.reg.Register(other); err != nil {
		t.Fatal(err)
	}
	if _, err := r.reg.AddCustody("ws1", "b1", verified.Custody()); err != evidence.ErrRejected {
		t.Fatalf("another artifact's verification attached: %v", err)
	}
	held := remote.data.(*synthetic)
	held.mu.Lock()
	delete(held.records, held.key("ws1", made.Location))
	held.mu.Unlock()
	r.clock.advance(DefaultRecheckHours * time.Hour)
	if _, err := r.verifier.Recheck(); err != nil {
		t.Fatal(err)
	}
	again := spec
	again.ID = "a3"
	if _, err := r.reg.Register(again); err != evidence.ErrRejected {
		t.Fatalf("a withdrawn verification attested: %v", err)
	}
}

func flipped(location string) string {
	last := byte('0')
	if location[len(location)-1] == last {
		last = '1'
	}
	return location[:len(location)-1] + string(last)
}

func sweepRig(t *testing.T) (*Store, *evidence.Registry) {
	t.Helper()
	store, err := newStore(Config{BudgetMiB: MinBudgetMiB}, keySource())
	if err != nil {
		t.Fatal(err)
	}
	config := evidence.DefaultConfig()
	config.Required = []evidence.Kind{evidence.Result}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	reg, err := evidence.NewConfiguredRegistry(registryLimits(), func() time.Time { return at }, store, config)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Bind(reg); err != nil {
		t.Fatal(err)
	}
	return store, reg
}

func corrupt(store *Store, location string) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.data.objects[location].sealed[0] ^= 1
}

func failed(store *Store, location string) bool {
	store.mu.RLock()
	defer store.mu.RUnlock()
	return store.data.objects[location].failed != nil
}

func TestASweepDuringAConfirmationLandsAfterItsCommit(t *testing.T) {
	for _, stage := range []string{"before_decide", "before_commit", "decide_fails"} {
		t.Run(stage, func(t *testing.T) {
			store, reg := sweepRig(t)
			r := &rig{t: t, store: store, reg: reg}
			receipt := r.register("ws1", "res", []byte("rated result"))
			spec := evidence.BundleSpec{WorkspaceID: "ws1", ID: "b1", Customer: "c1", Period: "2026-10", Target: "t1", RetainUntil: time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC),
				Items: []evidence.Item{{Role: evidence.Result, Artifact: "res"}}}
			tx, err := reg.Begin("ws1")
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Abort()
			if _, err := tx.Check(spec); err != nil {
				t.Fatal(err)
			}
			swept := make(chan Sweep, 1)
			release := func() {
				corrupt(store, receipt.Location)
				go func() {
					out, _ := store.Sweep()
					swept <- out
				}()
				for !failed(store, receipt.Location) {
					time.Sleep(time.Millisecond)
				}
			}
			if stage == "before_decide" {
				release()
			}
			if stage == "decide_fails" {
				release()
				tx.Abort()
				if out := <-swept; len(out.Failed) != 1 {
					t.Fatalf("the sweep did not report: %+v", out)
				}
				if _, err := reg.Bundle("ws1", "b1"); err != evidence.ErrNotFound {
					t.Fatalf("an aborted confirmation wrote a bundle: %v", err)
				}
				return
			}
			if stage == "before_commit" {
				release()
			}
			if _, err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if out := <-swept; len(out.Failed) != 1 {
				t.Fatalf("the sweep did not report: %+v", out)
			}
			seen, err := reg.Inspect("ws1", "b1")
			if err != nil || seen.Verdict != evidence.Broken {
				t.Fatalf("the loss did not land after the commit: %+v %v", seen, err)
			}
		})
	}
	store, reg := sweepRig(t)
	r := &rig{t: t, store: store, reg: reg}
	receipt := r.register("ws1", "res", []byte("rated result"))
	corrupt(store, receipt.Location)
	if _, err := store.Sweep(); err != nil {
		t.Fatal(err)
	}
	out, err := reg.Confirm(evidence.BundleSpec{WorkspaceID: "ws1", ID: "b1", Customer: "c1", Period: "2026-10", Target: "t1", RetainUntil: time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC),
		Items: []evidence.Item{{Role: evidence.Result, Artifact: "res"}}})
	if err != evidence.ErrRejected || len(out.Reasons) != 1 || out.Reasons[0].Code != evidence.NotHeld {
		t.Fatalf("a sweep before the transaction did not refuse: %+v %v", out, err)
	}
}
