package evidencelink

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func (f *replayFixture) expect(got Reproduction, want Reproduction, what string) {
	f.t.Helper()
	if got != want {
		f.t.Fatalf("%s: got %+v, want %+v", what, got, want)
	}
}

func TestReproduceWithTheInjectedRaterGivesTheSameResult(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	f.expect(f.replay(f.reproducer, "b1", ""), Reproduction{Outcome: Reproduced}, "operational")
	f.expect(f.replay(f.reproducer, "b1", "verify-ws"), Reproduction{Outcome: Reproduced}, "isolated")
	if _, err := f.intake.Manifest(october, 2); !errors.Is(err, intake.ErrNotFound) {
		t.Fatalf("operational intake gained a manifest: %v", err)
	}
	if _, err := f.norm.Run("ws1", replayRun); !errors.Is(err, normalize.ErrNotFound) {
		t.Fatalf("operational normalize gained a run: %v", err)
	}
	if _, err := f.intake.Artifact("ws1", "src-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reproducer.Reproduce(Replay{WorkspaceID: "ws2", Bundle: "b1"}); !errors.Is(err, evidence.ErrNotFound) {
		t.Fatalf("another workspace: %v", err)
	}
	if _, err := f.reproducer.Reproduce(Replay{WorkspaceID: "ws1"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("no bundle: %v", err)
	}
}

func TestReproduceDetectsAMismatch(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	want := f.views("res")
	altered := f.rater
	altered.alter = true
	got := f.replay(f.replayer(altered, decodeBody), "b1", "")
	if got.Outcome != Differs || got.Step != StepResult || got.Artifact != "res" || got.Want != want.Spec.Digest || got.Got == "" || got.Got == got.Want {
		t.Fatalf("rated differently: %+v", got)
	}
	chunked := f.rater
	chunked.chunk = 1
	f.expect(f.replay(f.replayer(chunked, decodeBody), "b1", ""), Reproduction{Outcome: Differs, Step: StepRows, Artifact: "res"}, "rows laid out differently")
	misread := f.replay(f.replayer(f.rater, misreading), "b1", "")
	if misread.Outcome != Differs || misread.Step != StepContent || misread.Want == misread.Got || misread.Got == "" {
		t.Fatalf("misread extraction: %+v", misread)
	}
	broken := func(view evidence.ArtifactView, data []byte, records []intake.ManifestRecord) (Source, error) {
		if view.Spec.ID == "src-a" {
			return Source{}, errors.New("unreadable")
		}
		return decodeBody(view, data, records)
	}
	f.expect(f.replay(f.replayer(f.rater, broken), "b1", ""), Reproduction{Outcome: Differs, Step: StepSource, Artifact: "src-a", Want: f.views("src-a").Spec.Digest}, "undecodable source")
	other := f.replayer(f.rater, decodeBody)
	other.config.Target = target()
	other.config.Target.ID = "t2"
	if got := f.replay(other, "b1", ""); got.Outcome != Differs || got.Step != StepMapping || got.Want != Digest(f.bytes["map-p"]) {
		t.Fatalf("another target: %+v", got)
	}
}

func (f *replayFixture) swapped(from, to string) []evidence.Item {
	out := append([]evidence.Item(nil), f.items...)
	for index := range out {
		if out[index].Artifact == from {
			out[index].Artifact = to
		}
	}
	return out
}

func TestReproduceComparesTheRatedProfileAndPolicyWithTheBundle(t *testing.T) {
	f := newReplayFixture(t)
	other := ruleWrapper("discount")
	f.put("pol-s2", evidence.Policy, evidence.SubjectWrapper, nil, other)
	f.confirm("b-policy", f.swapped("pol-s", "pol-s2"), false)
	f.expect(f.replay(f.reproducer, "b-policy", ""), Reproduction{Outcome: Differs, Step: StepPolicy, Artifact: "res", Want: Digest(other)}, "another policy")
	wider := profileSpec
	wider.IntermediateDigits = 41
	f.put("pol-p2", evidence.Policy, evidence.ProducerEncoding, nil, profileBytes(wider))
	f.confirm("b-profile", f.swapped("pol-p", "pol-p2"), false)
	f.expect(f.replay(f.reproducer, "b-profile", ""), Reproduction{Outcome: Differs, Step: StepProfile, Artifact: "res", Want: Digest(profileBytes(wider))}, "another profile")
	f.confirm("b-same", f.items, false)
	f.expect(f.replay(f.reproducer, "b-same", ""), Reproduction{Outcome: Reproduced}, "the preserved profile and policy")
}

func TestModuleVersionsNeverCollide(t *testing.T) {
	parts := []string{"a", ":", "1", ".", "a:", ":1", "1.0", "a:1", "1:a", "::"}
	seen := map[string][2]string{}
	for _, plugin := range parts {
		for _, version := range parts {
			key, err := ModuleVersion(plugin, version)
			if err != nil {
				t.Fatalf("%q %q: %v", plugin, version, err)
			}
			if prior, taken := seen[key]; taken {
				t.Fatalf("%q collides: %v and %v", key, prior, [2]string{plugin, version})
			}
			seen[key] = [2]string{plugin, version}
		}
	}
	if key, _ := ModuleVersion("sample-ledger-export", "1.0.0"); key != "20:sample-ledger-export:1.0.0" {
		t.Fatalf("encoding %q", key)
	}
	for _, pair := range [][2]string{{"", "1.0.0"}, {"p", ""}, {"p@x", "1.0.0"}, {strings.Repeat("p", 125), "1.0.0"}} {
		if _, err := ModuleVersion(pair[0], pair[1]); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%q: %v", pair, err)
		}
	}
}

func (f *replayFixture) views(id string) evidence.ArtifactView {
	f.t.Helper()
	view, err := f.registry.Artifact("ws1", id)
	f.must(err, "artifact "+id)
	return view
}

func TestRestrictedVersionIsRefusedOutsideIsolation(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	f.must(f.registry.Restrict(evidence.Engine, "v1", "plugin_vulnerable"), "restrict")
	inspection, err := f.registry.Inspect("ws1", "b1")
	if err != nil || inspection.Rerun != evidence.IsolatedOnly || inspection.Verdict != evidence.Reproducible {
		t.Fatalf("inspection %+v %v", inspection, err)
	}
	refusal := refused(RestrictedOperational)
	f.expect(f.replay(f.reproducer, "b1", ""), refusal, "no context")
	f.expect(f.replay(f.reproducer, "b1", "tenant-ws"), refusal, "operational workspace")
	f.expect(f.replay(f.replayer(nil, decodeBody), "b1", ""), refusal, "restriction before engine")
	f.expect(f.replay(f.reproducer, "b1", "verify-ws"), Reproduction{Outcome: Reproduced}, "verification workspace")
	open, err := NewReproducer(ReproduceConfig{Evidence: f.registry, Bytes: f.preserved, Decode: decodeBody, Rater: f.rater, Target: target(), Intake: intakeLimits, Normalize: normalizeLimits, Clock: f.clock, Page: 2})
	f.must(err, "reproducer without isolation")
	f.expect(f.replay(open, "b1", "verify-ws"), refusal, "no isolation source")
	for _, id := range []string{"res", "att"} {
		role := f.views(id).Spec.Kind
		download, err := f.registry.Download("ws1", "b1", role, id)
		if err != nil || len(download.Instances) != 1 {
			t.Fatalf("download %s under restriction: %+v %v", id, download, err)
		}
	}
}

func TestBlockedReproductionsAreRefused(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	unavailable := refused(EngineUnavailable)
	f.expect(f.replay(f.replayer(nil, decodeBody), "b1", ""), unavailable, "no rater")
	older := f.rater
	older.version = "v0"
	f.expect(f.replay(f.replayer(older, decodeBody), "b1", "verify-ws"), unavailable, "an engine other than the running build")
	foreign := f.rater
	foreign.digest = Digest([]byte("another build"))
	f.expect(f.replay(f.replayer(foreign, decodeBody), "b1", ""), unavailable, "same version, other descriptor")

	f.put("mod", evidence.Module, "", nil, []byte(`{"plugin":"plugin-x","version":"1.0.0"}`))
	modular := append(append([]evidence.Item(nil), f.items...), evidence.Item{Role: evidence.Module, Artifact: "mod"})
	spec := f.bundle("b2", modular)
	spec.Modules = true
	out, err := f.linker.Verify(Request{Bundle: spec, Run: "run-1"})
	if err != nil || !out.Reproducible {
		t.Fatalf("module bundle links: %+v %v", out, err)
	}
	spec.Linked = out.Proof
	if _, err := f.registry.Confirm(spec); err != nil {
		t.Fatal(err)
	}
	f.expect(f.replay(f.reproducer, "b2", ""), unavailable, "module binary")
	f.expect(f.replay(f.reproducer, "b2", "verify-ws"), unavailable, "module binary in isolation")

	unlinked := f.bundle("b3", f.items)
	if _, err := f.registry.Confirm(unlinked); err != nil {
		t.Fatal(err)
	}
	f.expect(f.replay(f.reproducer, "b3", ""), refused(NotLinked), "held without links")

	held := f.views("map-p")
	if _, err := f.registry.ReportLoss("ws1", "map-p", evidence.Product, held.Instances[0].Custody.Location, evidence.Corrupted); err != nil {
		t.Fatal(err)
	}
	f.expect(f.replay(f.reproducer, "b1", ""), refused(NotHeld), "lost item")
}

func TestReproductionsRunInParallelWithoutSharedState(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	var wg sync.WaitGroup
	results := make([]Reproduction, 8)
	failures := make([]error, 8)
	for index := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], failures[index] = f.reproducer.Reproduce(Replay{WorkspaceID: "ws1", Bundle: "b1", Within: "verify-ws"})
		}(index)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for index := 0; index < 5; index++ {
			if err := f.registry.Restrict(evidence.Module, fmt.Sprintf("other:%d.0.0", index), "plugin_vulnerable"); err != nil {
				t.Error(err)
			}
		}
	}()
	wg.Wait()
	for index, out := range results {
		if failures[index] != nil || out.Outcome != Reproduced {
			t.Fatalf("reproduction %d: %+v %v", index, out, failures[index])
		}
	}
}

func TestReproducerRefusesAnIncompleteConfiguration(t *testing.T) {
	f := newReplayFixture(t)
	full := ReproduceConfig{Evidence: f.registry, Bytes: f.preserved, Decode: decodeBody, Target: target(), Intake: intakeLimits, Normalize: normalizeLimits, Clock: f.clock, Page: 2}
	for name, change := range map[string]func(*ReproduceConfig){
		"evidence": func(c *ReproduceConfig) { c.Evidence = nil },
		"bytes":    func(c *ReproduceConfig) { c.Bytes = nil },
		"decode":   func(c *ReproduceConfig) { c.Decode = nil },
		"clock":    func(c *ReproduceConfig) { c.Clock = nil },
		"page":     func(c *ReproduceConfig) { c.Page = 0 },
		"target":   func(c *ReproduceConfig) { c.Target = normalize.Target{} },
	} {
		config := full
		change(&config)
		if _, err := NewReproducer(config); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := NewReproducer(full); err != nil {
		t.Fatal(err)
	}
}
