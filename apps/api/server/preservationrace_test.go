package server

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/retention"
)

type movableClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *movableClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *movableClock) advance(by time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(by)
}

func testPreservation(t *testing.T, seed string, change func(*AccessSettings)) (*preservation, *movableClock) {
	t.Helper()
	f := setup(t, SeedSample)
	settings := DefaultAccessSettings()
	settings.EvidenceRequiredRoles = string(evidence.Result)
	if change != nil {
		change(&settings)
	}
	clock := &movableClock{at: start}
	ret, err := retention.NewRegistry(clock.now)
	if err != nil {
		t.Fatal(err)
	}
	keeper := f.s.chargeProducer.keeper
	p, err := newPreservation(preservationParts{settings: settings, seed: seed, data: filepath.Join(t.TempDir(), "data"), clock: clock.now, retention: ret, charges: f.s.chargeProducer, isolated: func(string) bool { return false }})
	f.s.chargeProducer.keeper = keeper
	if err != nil {
		t.Fatal(err)
	}
	return p, clock
}

func remoteResult(t *testing.T, p *preservation, remote *evidencestore.RemoteStore, workspace, id string) evidencestore.Verification {
	t.Helper()
	body := []byte("remote result " + id)
	digest := evidencelink.Digest(body)
	made, err := remote.Write(workspace, id, digest, int64(len(body)), start.AddDate(2, 0, 0), bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	verified, err := p.verifier.Verify(remote, workspace, id, digest, int64(len(body)), made.Location, start.AddDate(1, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	spec := evidence.ArtifactSpec{WorkspaceID: workspace, ID: id, Kind: evidence.Result, Version: "v1", Digest: digest, Size: int64(len(body)), Custody: verified.Custody()}
	if _, err := p.registry.Register(spec); err != nil {
		t.Fatal(err)
	}
	if err := p.retain(workspace, spec); err != nil {
		t.Fatal(err)
	}
	return verified
}

func removeRemote(t *testing.T, p *preservation, name, location string) {
	t.Helper()
	root, err := remoteRoot(p.data, name)
	if err != nil {
		t.Fatal(err)
	}
	removed := false
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && entry.Name() == location {
			removed = true
			return os.Remove(path)
		}
		return err
	})
	if err != nil || !removed {
		t.Fatalf("remote object %s not removed: %v", location, err)
	}
}

func resultBundle(workspace, id, item string, until time.Time) evidence.BundleSpec {
	return evidence.BundleSpec{WorkspaceID: workspace, ID: id, Customer: "customer-1", Period: "2026-10", Target: "target-" + id, RetainUntil: until, Items: []evidence.Item{{Role: evidence.Result, Artifact: item}}}
}

func TestARecheckDuringTheSealLandsAfterTheBundle(t *testing.T) {
	for _, stage := range []string{"checked", "decided", "decision_fails", "before_begin"} {
		t.Run(stage, func(t *testing.T) {
			p, clock := testPreservation(t, SeedSample, nil)
			remote, err := p.openRemote(evidencestore.LocalFS, "race")
			if err != nil {
				t.Fatal(err)
			}
			verified := remoteResult(t, p, remote, SampleWorkspace, "res-remote")
			spec := resultBundle(SampleWorkspace, "b1", "res-remote", start.AddDate(0, 6, 0))
			done := make(chan struct{})
			withdraw := func() {
				removeRemote(t, p, "race", verified.Location)
				clock.advance(evidencestore.DefaultRecheckHours * time.Hour)
				go func() {
					defer close(done)
					p.verifier.Recheck()
				}()
				for {
					if got, _ := p.verifier.Lookup(SampleWorkspace, verified.Evidence); got.Withdrawn {
						return
					}
					time.Sleep(time.Millisecond)
				}
			}
			at := map[string]string{"checked": "checked", "decision_fails": "checked", "decided": "decided"}[stage]
			p.stage = func(now string) {
				if now == at {
					withdraw()
				}
			}
			if stage == "before_begin" {
				withdraw()
				<-done
			}
			decided := false
			_, err = p.seal(spec, func() error {
				decided = true
				if stage == "decision_fails" {
					return errors.New("decision refused")
				}
				return nil
			})
			<-done
			_, read := p.registry.Bundle(SampleWorkspace, "b1")
			switch stage {
			case "before_begin":
				if !errors.Is(err, evidence.ErrRejected) || decided || read != evidence.ErrNotFound {
					t.Fatalf("a withdrawal before the transaction: %v decided=%v bundle=%v", err, decided, read)
				}
			case "decision_fails":
				var refused decisionError
				if !errors.As(err, &refused) || read != evidence.ErrNotFound {
					t.Fatalf("a failed decision left a bundle: %v %v", err, read)
				}
				if _, err := p.retention.Artifact(bundleRetentionID(SampleWorkspace, "b1")); !errors.Is(err, retention.ErrNotFound) {
					t.Fatalf("a refused decision left a bundle retention record: %v", err)
				}
				if standing, _ := p.retention.Standing(evidence.RetentionArtifact(SampleWorkspace, "res-remote", evidence.Result).ID); standing.Referenced {
					t.Fatal("a refused decision left a requires reference")
				}
			default:
				if err != nil || !decided || read != nil {
					t.Fatalf("approval and bundle are not both written: %v decided=%v bundle=%v", err, decided, read)
				}
				if standing, _ := p.retention.Standing(evidence.RetentionArtifact(SampleWorkspace, "res-remote", evidence.Result).ID); !standing.Referenced {
					t.Fatal("a sealed bundle took no requires reference")
				}
				seen, err := p.registry.Inspect(SampleWorkspace, "b1")
				if err != nil || seen.Verdict != evidence.Broken || len(seen.Broken) != 1 || seen.Broken[0].Reason != evidence.LostDeleted {
					t.Fatalf("the withdrawal did not land after the commit: %+v %v", seen, err)
				}
			}
		})
	}
}

func TestTheBundleLimitIsCheckedBeforeTheDecision(t *testing.T) {
	p, _ := testPreservation(t, SeedSample, func(s *AccessSettings) { s.EvidenceBundles = 1 })
	if _, err := p.keep(SampleWorkspace, preservedItem{ID: "res-1", Kind: evidence.Result, Version: "v1", Body: []byte("rated")}); err != nil {
		t.Fatal(err)
	}
	parallel := make(chan error, 1)
	p.stage = func(now string) {
		if now == "checked" {
			go func() {
				_, err := p.registry.Confirm(resultBundle(SampleWorkspace, "b0", "res-1", start.AddDate(1, 0, 0)))
				parallel <- err
			}()
		}
	}
	decided := 0
	if _, err := p.seal(resultBundle(SampleWorkspace, "b1", "res-1", start.AddDate(1, 0, 0)), func() error { decided++; return nil }); err != nil || decided != 1 {
		t.Fatalf("the first seal: %v %d", err, decided)
	}
	if err := <-parallel; err != evidence.ErrLimit {
		t.Fatalf("a parallel confirmation past the limit: %v", err)
	}
	p.stage = func(string) {}
	if _, err := p.seal(resultBundle(SampleWorkspace, "b2", "res-1", start.AddDate(1, 0, 0)), func() error { decided++; return nil }); err != evidence.ErrLimit || decided != 1 {
		t.Fatalf("a seal at the limit reached the decision: %v %d", err, decided)
	}
}

func TestLinkedIsSetOnlyFromAReproducibleVerification(t *testing.T) {
	f, requester, _, digest := chargeWorld(t)
	p := f.runWith(requester, f.s.Revision(), "financial_charge.request", "charge-linked", map[string]string{"candidate": "subject-candidate", "digest": digest})
	v, b, err := f.s.financialChargeRecord(SampleWorkspace, "charge-linked")
	if err != nil || field(p, "digest") != v.Digest {
		t.Fatal(err)
	}
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	e, err := f.s.checkFinancialChargeEvidence(SampleWorkspace, "charge-linked", b)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := f.s.preserve.prepareSeal(sealRequest{workspace: SampleWorkspace, request: "charge-linked", evidence: e})
	if err != nil || !plan.linked.Reproducible || plan.spec.Linked == "" || plan.spec.Linked != plan.linked.Proof {
		t.Fatalf("a reproducible verification: %+v %v", plan.linked, err)
	}
	changed := e
	changed.Input.Profile.ID = "another-profile"
	plan, err = f.s.preserve.prepareSeal(sealRequest{workspace: SampleWorkspace, request: "charge-unlinked", evidence: changed})
	if err != nil || plan.linked.Reproducible || plan.spec.Linked != "" {
		t.Fatalf("an unreproducible verification set Linked: %+v %q %v", plan.linked, plan.spec.Linked, err)
	}
	found := false
	for _, reason := range plan.linked.Reasons {
		found = found || reason.Code == evidencelink.ProfileMismatch
	}
	if !found {
		t.Fatalf("the profile content was not compared: %+v", plan.linked.Reasons)
	}
}

func TestP04HoldsBlockPurgeAndDeletion(t *testing.T) {
	p, clock := testPreservation(t, SeedSample, nil)
	for _, ws := range []string{SampleWorkspace, "other-workspace"} {
		if _, err := p.keep(ws, preservedItem{ID: "res-1", Kind: evidence.Result, Version: "v1", Body: []byte("rated")}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.registry.Confirm(resultBundle(ws, "b1", "res-1", start.Add(24*time.Hour))); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"loose-1", "loose-2"} {
			if _, err := p.keep(ws, preservedItem{ID: id, Kind: evidence.Result, Version: "v1", Body: []byte("loose " + id)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	human := retention.Actor{ID: SampleAdmin, Kind: retention.KindHuman}
	if _, err := p.retention.PlaceHold(retention.Hold{ID: "tenant-hold", Owner: SampleAdmin2, Reason: "Dispute", Tenants: []string{SampleWorkspace}, Classes: []string{retention.ClassFinal}}, human); err != nil {
		t.Fatal(err)
	}
	other := evidence.RetentionArtifact("other-workspace", "loose-2", evidence.Result).ID
	if _, err := p.retention.PlaceHold(retention.Hold{ID: "artifact-hold", Owner: SampleAdmin2, Reason: "Dispute", Artifacts: []string{other}}, human); err != nil {
		t.Fatal(err)
	}
	clock.advance(48 * time.Hour)
	if err := p.purge(SampleWorkspace, "b1", evidence.PurgeRetentionEnded); !errors.Is(err, evidence.ErrRejected) {
		t.Fatalf("a tenant hold did not block the purge: %v", err)
	}
	if _, err := p.deleteArtifact(SampleWorkspace, "loose-1", evidence.DeletedBy); !errors.Is(err, evidence.ErrRejected) {
		t.Fatalf("a tenant hold did not block the deletion: %v", err)
	}
	if _, err := p.deleteArtifact("other-workspace", "loose-2", evidence.DeletedBy); !errors.Is(err, evidence.ErrRejected) {
		t.Fatalf("an artifact hold read through Standing did not block the deletion: %v", err)
	}
	p.p04 = func(evidence.RetentionRef) (bool, error) { return false, errors.New("retention briefly unavailable") }
	if _, err := p.deleteArtifact("other-workspace", "loose-1", evidence.DeletedBy); !errors.Is(err, evidence.ErrRejected) {
		t.Fatalf("a retention error did not refuse the deletion: %v", err)
	}
	if view, err := p.registry.Artifact("other-workspace", "loose-1"); err != nil || view.State != evidence.Registered {
		t.Fatalf("a refused deletion marked the artifact deleted: %+v %v", view, err)
	} else if _, err := p.bytesOf(view); err != nil {
		t.Fatalf("a refused deletion lost the bytes: %v", err)
	}
	p.p04 = p.held
	if err := p.purge("other-workspace", "b1", evidence.PurgeRetentionEnded); err != nil {
		t.Fatalf("an uncovered workspace could not purge: %v", err)
	}
	view, err := p.registry.Artifact("other-workspace", "loose-1")
	if err != nil {
		t.Fatal(err)
	}
	deletion, err := p.deleteArtifact("other-workspace", "loose-1", evidence.DeletedBy)
	if err != nil || len(deletion.Tokens) != 1 {
		t.Fatalf("an unheld deletion: %+v %v", deletion, err)
	}
	if _, err := p.store.Get("other-workspace", "loose-1", view.Spec.Digest, view.Instances[0].Custody.Location); !errors.Is(err, evidencestore.ErrNotFound) {
		t.Fatalf("deleted bytes are still readable: %v", err)
	}
}

func TestAHoldCopiesRemoteOnlyItemsAndRecordsFailures(t *testing.T) {
	p, _ := testPreservation(t, SeedSample, nil)
	remote, err := p.openRemote(evidencestore.Synthetic, "hold-copy")
	if err != nil {
		t.Fatal(err)
	}
	local, err := p.openRemote(evidencestore.LocalFS, "hold-lost")
	if err != nil {
		t.Fatal(err)
	}
	remoteResult(t, p, remote, SampleWorkspace, "res-copied")
	lost := remoteResult(t, p, local, SampleWorkspace, "res-lost")
	for _, id := range []string{"res-copied", "res-lost"} {
		if _, err := p.registry.Confirm(resultBundle(SampleWorkspace, "b-"+id, id, start.AddDate(0, 6, 0))); err != nil {
			t.Fatal(err)
		}
	}
	removeRemote(t, p, "hold-lost", lost.Location)
	holding, err := p.placeHold(evidence.HoldSpec{WorkspaceID: SampleWorkspace, ID: "h1", Reason: "dispute", Placer: SampleAdmin, Scope: evidence.Scope{Customer: "customer-1", Period: "2026-10"}})
	if err != nil || len(holding.CopyNeeded) != 2 {
		t.Fatalf("%+v %v", holding, err)
	}
	copied, _ := p.registry.Artifact(SampleWorkspace, "res-copied")
	if len(copied.Instances) != 2 || copied.Instances[1].Custody.Kind != evidence.Product {
		t.Fatalf("no product copy: %+v", copied.Instances)
	}
	seen, err := p.registry.Inspect(SampleWorkspace, "b-res-lost")
	if err != nil || seen.Open.Total != 1 {
		t.Fatalf("a failed copy recorded no gap: %+v %v", seen, err)
	}
}

func TestRemoteStoresAreRootedInTheDataDirectoryAndGated(t *testing.T) {
	data := t.TempDir()
	root, err := remoteRoot(data, "store-1")
	if err != nil || root != filepath.Join(data, evidenceRemoteDir, "store-1") {
		t.Fatalf("%s %v", root, err)
	}
	for _, name := range []string{"", ".", "..", "a/b", "../x", `a\b`} {
		if _, err := remoteRoot(data, name); err == nil {
			t.Fatalf("store name %q accepted", name)
		}
	}
	for _, dir := range []string{"relative", data + "/../" + filepath.Base(data), data + "/"} {
		if _, err := remoteRoot(dir, "store-1"); err == nil {
			t.Fatalf("data directory %q accepted", dir)
		}
	}
	p, _ := testPreservation(t, SeedNone, nil)
	for _, kind := range []evidencestore.RemoteKind{evidencestore.Synthetic, evidencestore.LocalFS} {
		if _, err := p.openRemote(kind, "store-1"); !errors.Is(err, errPreservationMode) {
			t.Fatalf("%s opened outside the sample seed: %v", kind, err)
		}
	}
}

func TestEvidenceSettingsValidateAndSeedTheFinalPolicy(t *testing.T) {
	for name, change := range map[string]func(*AccessSettings){
		"evidence_confirm_open_gaps": func(s *AccessSettings) { s.EvidenceOpenGaps = "sometimes" },
		"evidence_hold_copy":         func(s *AccessSettings) { s.EvidenceHoldCopy = "never" },
		"evidence_required_roles":    func(s *AccessSettings) { s.EvidenceRequiredRoles = "result,result" },
		"evidence_workspaces":        func(s *AccessSettings) { s.EvidenceWorkspaces = 0 },
	} {
		settings := DefaultAccessSettings()
		change(&settings)
		if err := settings.validate(); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	if roles, ok := evidenceRoles(defaultEvidenceRoles()); !ok || len(roles) != 7 {
		t.Fatal(roles)
	}
	f := setup(t, SeedSample)
	f.s.cfg.Access.EvidenceRetentionDays = 4000
	f.s.AddStep("vulnerable-mark", func() (bool, error) {
		_, err := f.s.plugins.MarkVulnerable(samplePlugin, "1.1.0", "seeded finding", sampleAdminPlugin)
		return false, err
	})
	f = f.ready()
	policy, err := f.s.retention.Policy(retention.ClassFinal)
	if err != nil || policy.Policy.Period != 4000 {
		t.Fatalf("the final policy was not seeded from the setting: %+v %v", policy, err)
	}
	key, err := evidencelink.ModuleVersion(samplePlugin, "1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.preserve.registry.Restrict(evidence.Module, key, "another_reason"); err != evidence.ErrConflict {
		t.Fatalf("the start did not restrict the seeded vulnerable plugin version: %v", err)
	}
}
