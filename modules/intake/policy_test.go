package intake

import (
	"reflect"
	"testing"
)

func blocking(behind, same bool) func(*Limits) {
	return func(l *Limits) { l.AllowBehind, l.AllowSameBytes = !behind, !same }
}

func TestADocumentBehindBlocksOnlyWhileItsPolicyIsOn(t *testing.T) {
	for _, on := range []bool{true, false} {
		h := newHarness(t, blocking(on, true))
		h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
		h.register(original(t, "a2", "d1", 2, []Record{rec("k1", "2", "USD")}))
		view := h.status(october)
		if !reflect.DeepEqual(view.Behind.Items, []string{"d1"}) {
			t.Fatalf("behind %+v", view.Behind)
		}
		if on {
			want := Blocker{What: DocumentBehind, Document: "d1"}
			if view.Differs != Blocked || view.WouldRefuse != RefuseBlocked || view.BlockerTotal != 1 || view.Blockers[0] != want || len(view.BlockingOff) != 0 {
				t.Errorf("blocking on: %+v", view)
			}
			if out, err := h.r.Publish(october, 0); err != ErrRejected || out.Blockers[0] != want {
				t.Errorf("published behind: %+v %v", out, err)
			}
			continue
		}
		if view.Differs == Blocked || view.WouldRefuse != RefuseNone || !reflect.DeepEqual(view.BlockingOff, []string{PolicyBehind}) {
			t.Errorf("blocking off: %+v", view)
		}
		h.publish(october, 0)
		manifest := h.manifest(october, 1)
		if !reflect.DeepEqual(manifest.Behind.Items, []string{"d1"}) || !reflect.DeepEqual(manifest.BlockingOff, []string{PolicyBehind}) {
			t.Errorf("the manifest does not say blocking was off: %+v", manifest)
		}
		manifest.BlockingOff[0] = "changed"
		if h.manifest(october, 1).BlockingOff[0] != PolicyBehind {
			t.Error("a caller changed the manifest")
		}
	}
}

func TestTheSameBytesUnderTwoDocumentsBlockOnlyWhileItsPolicyIsOn(t *testing.T) {
	for _, on := range []bool{true, false} {
		h := newHarness(t, blocking(true, on))
		first := original(t, "a1", "d1", 1, []Record{rec("k1", "1", "USD")})
		second := original(t, "a2", "d2", 1, []Record{rec("k2", "1", "USD")})
		second.Bytes = first.Bytes
		h.seal(first, []Record{rec("k1", "1", "USD")})
		h.seal(second, []Record{rec("k2", "1", "USD")})
		view := h.status(october)
		if !reflect.DeepEqual(view.SameBytes.Items, []string{"d1+d2"}) {
			t.Fatalf("same bytes %+v", view.SameBytes)
		}
		if on {
			want := Blocker{What: SameBytesTwice, Document: "d1", HeldBy: "d2"}
			if view.WouldRefuse != RefuseBlocked || view.BlockerTotal != 1 || view.Blockers[0] != want {
				t.Errorf("blocking on: %+v", view)
			}
			if _, err := h.r.Publish(october, 0); err != ErrRejected {
				t.Errorf("published the same bytes twice: %v", err)
			}
			continue
		}
		if view.WouldRefuse != RefuseNone || !reflect.DeepEqual(view.BlockingOff, []string{PolicySameBytes}) {
			t.Errorf("blocking off: %+v", view)
		}
		h.publish(october, 0)
		if manifest := h.manifest(october, 1); !reflect.DeepEqual(manifest.SameBytes.Items, []string{"d1+d2"}) || !reflect.DeepEqual(manifest.BlockingOff, []string{PolicySameBytes}) {
			t.Errorf("%+v", manifest)
		}
	}
}

func TestAConflictBlocksWhateverThePolicies(t *testing.T) {
	h := newHarness(t, blocking(false, false))
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.sealRows("a2", "d2", 1, []Record{rec("k1", "2", "USD")})
	view := h.status(october)
	if view.WouldRefuse != RefuseBlocked || view.BlockerTotal != 1 || view.Blockers[0].What != KeyConflict ||
		!reflect.DeepEqual(view.BlockingOff, []string{PolicyBehind, PolicySameBytes}) {
		t.Errorf("%+v", view)
	}
	if out, err := h.r.Publish(october, 0); err != ErrRejected || out.Number != 0 || len(h.r.workspaces["ws1"].subjects[october].manifests) != 0 {
		t.Errorf("a partial manifest: %+v %v", out, err)
	}
}

func TestBlockingBothWaysReportsNothingOff(t *testing.T) {
	h := newHarness(t, blocking(true, true))
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.publish(october, 0)
	if view := h.status(october); view.BlockingOff != nil {
		t.Errorf("%+v", view.BlockingOff)
	}
	if manifest := h.manifest(october, 1); len(manifest.BlockingOff) != 0 {
		t.Errorf("%+v", manifest.BlockingOff)
	}
}

func TestRecordedPolicyFollowsTheManifest(t *testing.T) {
	current := Limits{AllowBehind: true, AllowSameBytes: true, Listed: 7}
	for _, test := range []struct {
		off          []string
		behind, same bool
	}{
		{nil, false, false}, {[]string{PolicyBehind}, true, false}, {[]string{PolicySameBytes}, false, true},
		{[]string{PolicyBehind, PolicySameBytes}, true, true}, {[]string{"unknown"}, false, false},
	} {
		for _, base := range []Limits{current, {Listed: 7}} {
			got := base.Recorded(test.off)
			if got.AllowBehind != test.behind || got.AllowSameBytes != test.same || got.Listed != 7 {
				t.Errorf("%v from %+v: %+v", test.off, base, got)
			}
		}
	}
	h := newHarness(t, blocking(false, true))
	h.sealRows("a1", "d1", 1, []Record{rec("k1", "1", "USD")})
	h.publish(october, 0)
	if got := testLimits().Recorded(h.manifest(october, 1).BlockingOff); !got.AllowBehind || got.AllowSameBytes {
		t.Errorf("%+v", got)
	}
}
