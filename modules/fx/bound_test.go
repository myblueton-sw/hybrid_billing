package fx

import (
	"errors"
	"testing"
	"time"
)

func boundedValue(r *Registry, k Key, revision, unit int, value string, bound Bound) error {
	_, err := r.RecordBoundedObservation("ws", ObservationInput{Key: k, Revision: revision, Unit: unit, Value: value, Origin: OriginManual, Evidence: "doc-2", Recorder: "clerk"}, bound)
	return err
}

func TestAManualValueBeyondTheBoundFromItsReferenceIsRefused(t *testing.T) {
	r, _ := open(t)
	bound := Bound{BPS: 200, Lookback: 7}
	day := key("USD", "KRW", "2026-11-10")
	feed(t, r, day, 1, 1, "1350")
	if err := boundedValue(r, day, 2, 1, "1377.01", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("above 200 bps of the feed: %v", err)
	}
	if err := boundedValue(r, day, 2, 1, "1322.99", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("below by more than 200 bps: %v", err)
	}
	if revisions, _ := r.Observation("ws", day); len(revisions) != 1 {
		t.Fatalf("a refused value was written: %+v", revisions)
	}
	if err := boundedValue(r, day, 2, 1, "1377", bound); err != nil {
		t.Fatalf("exactly 200 bps: %v", err)
	}
	if err := boundedValue(r, day, 2, 1, "1377", Bound{BPS: 1, Lookback: 0}); err != nil {
		t.Fatalf("an identical repeat is not judged again: %v", err)
	}
	yen := key("JPY", "KRW", "2026-11-10")
	feed(t, r, yen, 1, 100, "900")
	if err := boundedValue(r, yen, 2, 1, "9.19", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("a value per one against a feed per hundred: %v", err)
	}
	if err := boundedValue(r, yen, 2, 1, "9.18", bound); err != nil {
		t.Fatalf("units are normalised: %v", err)
	}
	if err := boundedValue(r, yen, 3, 100, "918", bound); err != nil {
		t.Fatalf("a manual value per hundred: %v", err)
	}

	earlier := key("EUR", "KRW", "2026-11-09")
	manual(t, r, earlier, 1, 1, "1500")
	if _, err := r.RecordObservationApproval("ws", earlier, 1, "checker", "ok"); err != nil {
		t.Fatal(err)
	}
	later := key("EUR", "KRW", "2026-11-12")
	if err := boundedValue(r, later, 1, 1, "1600", Bound{BPS: 200, Lookback: 3}); !errors.Is(err, ErrDeviates) {
		t.Fatalf("the last approved value on an earlier date within the look-back: %v", err)
	}
	if err := boundedValue(r, later, 1, 1, "1600", Bound{BPS: 200, Lookback: 2}); err != nil {
		t.Fatalf("a value with no reference within the look-back is recorded: %v", err)
	}
	if _, err := r.ApproveBoundedObservation("ws", later, 1, "checker", "ok", Bound{BPS: 200, Lookback: 3}); !errors.Is(err, ErrDeviates) {
		t.Fatalf("no approval accepts a deviating value: %v", err)
	}
	if revisions, _ := r.Observation("ws", later); revisions[0].State != ObservationAwaiting {
		t.Fatalf("a refused approval was written: %+v", revisions)
	}
	if _, err := r.ApproveBoundedObservation("ws", later, 1, "checker", "ok", Bound{BPS: 700, Lookback: 3}); err != nil {
		t.Fatalf("within a wider bound: %v", err)
	}

	pending := key("GBP", "KRW", "2026-11-11")
	manual(t, r, key("GBP", "KRW", "2026-11-10"), 1, 1, "1700")
	manual(t, r, key("GBP", "KRW", "2026-11-09"), 1, 1, "1800")
	if _, err := r.RecordObservationApproval("ws", key("GBP", "KRW", "2026-11-09"), 1, "checker", "ok"); err != nil {
		t.Fatal(err)
	}
	if err := boundedValue(r, pending, 1, 1, "1700", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("a value awaiting approval is not a reference, an earlier approved one is: %v", err)
	}
	if err := boundedValue(r, pending, 1, 1, "1800", bound); err != nil {
		t.Fatal(err)
	}

	own := key("CHF", "KRW", "2026-11-20")
	manual(t, r, own, 1, 1, "1300")
	if _, err := r.RecordObservationApproval("ws", own, 1, "checker", "ok"); err != nil {
		t.Fatal(err)
	}
	if err := boundedValue(r, own, 2, 1, "1400", bound); err != nil {
		t.Fatalf("an approved manual value of the same key is not a feed reference: %v", err)
	}

	masked := key("USD", "JPY", "2026-11-09")
	manual(t, r, masked, 1, 1, "1500")
	if _, err := r.RecordObservationApproval("ws", masked, 1, "checker", "ok"); err != nil {
		t.Fatal(err)
	}
	if err := boundedValue(r, masked, 2, 1, "1501", bound); err != nil {
		t.Fatal(err)
	}
	probe := key("USD", "JPY", "2026-11-12")
	if err := boundedValue(r, probe, 1, 1, "1600", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("a pending revision on the reference date hid the approved one: %v", err)
	}
	if err := boundedValue(r, probe, 1, 1, "1600", Bound{BPS: 200, Lookback: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveBoundedObservation("ws", probe, 1, "checker", "ok", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("the probe was approved: %v", err)
	}
	if _, err := r.VoidObservation("ws", masked, 2, "clerk", "doc-3", "mistake"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RecordVoidApproval("ws", masked, 2, "checker", "ok"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveBoundedObservation("ws", probe, 1, "checker", "ok", bound); !errors.Is(err, ErrDeviates) {
		t.Fatalf("a void top revision hid the approved one beneath: %v", err)
	}

	for name, b := range map[string]Bound{"bps 0": {0, 7}, "bps high": {10001, 7}, "look-back negative": {200, -1}, "look-back high": {200, 32}} {
		if err := boundedValue(r, key("CHF", "KRW", "2026-11-10"), 1, 1, "1", b); kind(err) != "invalid" {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := r.ApproveBoundedObservation("ws", later, 1, "checker", "ok", b); kind(err) != "invalid" {
			t.Errorf("%s approval: %v", name, err)
		}
	}
	if _, err := r.RecordBoundedObservation("ws", ObservationInput{Key: key("CHF", "KRW", "2026-11-10"), Revision: 1, Unit: 1, Value: "1", Origin: OriginFeed, Recorder: "loader"}, bound); kind(err) != "invalid" {
		t.Errorf("a bounded feed value: %v", err)
	}
	if _, err := r.RecordBoundedObservation("ws", ObservationInput{Key: key("CHF", "KRW", "2026-11-10"), Revision: 1, Unit: 1, Value: "1", Origin: OriginFile, Evidence: "f", Recorder: "loader"}, Bound{BPS: 10000, Lookback: 31}); err != nil {
		t.Errorf("a file value at the widest bound: %v", err)
	}
}

func TestEveryWriteThatOpensAWorkspaceRespectsTheWorkspaceBound(t *testing.T) {
	limits := testLimits()
	limits.Workspaces = 1
	r, err := NewRegistry(testProfile(t), limits, func() time.Time { return setup })
	if err != nil {
		t.Fatal(err)
	}
	day := key("USD", "KRW", "2026-11-10")
	if _, err := r.RecordObservation("ws", ObservationInput{Key: day, Revision: 1, Unit: 1, Value: "1350", Origin: OriginFeed, Recorder: "loader"}); err != nil {
		t.Fatal(err)
	}
	writes := map[string]func(workspace string) error{
		"observation": func(w string) error {
			_, err := r.RecordObservation(w, ObservationInput{Key: day, Revision: 1, Unit: 1, Value: "1350", Origin: OriginFeed, Recorder: "loader"})
			return err
		},
		"bounded observation": func(w string) error {
			_, err := r.RecordBoundedObservation(w, ObservationInput{Key: day, Revision: 1, Unit: 1, Value: "1350", Origin: OriginManual, Evidence: "d", Recorder: "clerk"}, Bound{BPS: 200, Lookback: 7})
			return err
		},
		"fetch": func(w string) error {
			_, err := r.RecordFetchOutcome(w, FetchOutcome{Key: day, Attempt: 1, Outcome: OutcomeNotPublished, Provider: "sim", Actor: "fx-fetch"})
			return err
		},
		"calendar": func(w string) error {
			_, err := r.RecordCalendarRevision(w, "kr", calendarInput(1))
			return err
		},
		"policy": func(w string) error {
			_, err := r.RecordPolicyVersion(w, "p1", attrs(LevelMSP, "", "USD", "KRW"), dated(1, "2026-11-01", ConstructionDirect))
			return err
		},
		"snapshot": func(w string) error {
			_, err := r.Prepare(w, "s1", "preparer", []Need{need("n1", "USD", "KRW", "2026-11-10")})
			return err
		},
	}
	for name, write := range writes {
		if err := write("ws2"); kind(err) != "limit" {
			t.Errorf("%s in a second workspace: %v", name, err)
		}
	}
	if len(r.workspaces) != 1 {
		t.Fatalf("a refused write opened a workspace: %d", len(r.workspaces))
	}
	for _, name := range []string{"fetch", "calendar", "policy", "snapshot"} {
		if err := writes[name]("ws"); err != nil {
			t.Errorf("%s in the open workspace: %v", name, err)
		}
	}
}
