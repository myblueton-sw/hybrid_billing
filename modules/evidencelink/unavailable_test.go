package evidencelink

import (
	"strings"
	"testing"
)

func TestManifestsWithUnavailableOriginalsAreRefused(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	source, err := f.intake.Artifact("ws1", "src-a")
	f.must(err, "source")
	f.must(f.intake.MarkUnavailable("ws1", "src-a"), "mark")
	out := f.verify("b1", f.items, "run-1")
	if out.Reproducible || !strings.Contains(codes(out.Reasons), OriginalsUnavailable) {
		t.Fatalf("a bundle over an unavailable original: %s", codes(out.Reasons))
	}
	guarded, err := NewReproducer(ReproduceConfig{Evidence: f.registry, Bytes: f.preserved, Decode: decodeBody, Rater: f.rater, Isolated: func(ws string) bool { return ws == "verify-ws" },
		Target: target(), Intake: intakeLimits, Normalize: normalizeLimits, Clock: f.clock, Page: 2, Manifests: f.intake})
	f.must(err, "reproducer")
	f.expect(f.replay(guarded, "b1", ""), Reproduction{Outcome: NotReproducible, Reason: OriginalsUnavailable}, "an unavailable original")
	f.expect(f.replay(f.reproducer, "b1", ""), Reproduction{Outcome: Reproduced}, "a reproducer without the intake port")
	f.must(f.intake.Reattach("ws1", "src-a", source.Spec.Bytes), "reattach")
	f.expect(f.replay(guarded, "b1", ""), Reproduction{Outcome: Reproduced}, "after re-attaching")
	if again := f.verify("b1", f.items, "run-1"); !again.Reproducible {
		t.Errorf("after re-attaching: %s", codes(again.Reasons))
	}
}
