package evidencelink

import (
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

func TestReproductionFollowsThePolicyRecordedOnTheManifest(t *testing.T) {
	f := newReplayFixture(t)
	f.confirm("b1", f.items, false)
	for _, current := range []intake.Limits{intakeLimits, intakeLimits.Recorded(nil)} {
		reproducer, err := NewReproducer(ReproduceConfig{Evidence: f.registry, Bytes: f.preserved, Decode: decodeBody, Rater: f.rater, Isolated: func(ws string) bool { return ws == "verify-ws" },
			Target: target(), Intake: current, Normalize: normalizeLimits, Clock: f.clock, Page: 2})
		f.must(err, "reproducer")
		f.expect(f.replay(reproducer, "b1", ""), Reproduction{Outcome: Reproduced}, "a reproduction under another current policy")
		for _, test := range []struct {
			off          []string
			behind, same bool
		}{{nil, false, false}, {[]string{intake.PolicySameBytes}, false, true}, {[]string{intake.PolicyBehind, intake.PolicySameBytes}, true, true}} {
			r := &replay{p: reproducer, view: intake.ManifestView{BlockingOff: test.off}}
			if got := r.limits(); got.AllowBehind != test.behind || got.AllowSameBytes != test.same || got.Records != current.Records {
				t.Errorf("%v under %+v: %+v", test.off, current, got)
			}
		}
	}
}
