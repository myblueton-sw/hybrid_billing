package sourceenvelope

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func testProfile(t *testing.T) decimal.Profile {
	t.Helper()
	p, err := decimal.NewProfile(decimal.ProfileSpec{ID: "envelope", Revision: "1", InputIntegerDigits: 18, InputScale: 9, ResultIntegerDigits: 18, ResultScale: 9, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func testStore(t *testing.T, limits Limits) *Store {
	t.Helper()
	at := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	s, err := NewStore(Config{Profile: testProfile(t), Now: func() time.Time { return at }}, limits)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func wide() Limits { return Limits{Workspaces: 4, Sources: 4, Envelopes: 100, Corrections: 100} }

func conn(workspace, source string) Connection {
	return Connection{ID: "conn-" + workspace, Workspace: workspace, Source: source, Scopes: []string{"usage"}}
}

func meterEnvelope(id string) Envelope {
	return Envelope{Workspace: "ws-a", Scope: "usage", Class: ClassMeter, MeasurementKind: KindInterval, SourceID: "urn:src:a", SourceEventID: id, SchemaVersion: "1.0", ResourceID: "vm-1", MeterID: "cpu-hours", EventTime: "2026-11-01T01:00:00+09:00", PeriodStart: "2026-11-01T00:00:00Z", PeriodEnd: "2026-11-01T01:00:00Z", Quantity: "1.50", Unit: "h", Quality: "measured", SourceRevision: "1"}
}

func requestEnvelope(id string) Envelope {
	e := meterEnvelope(id)
	e.Class, e.RequestID, e.AttemptID, e.WorkloadID = ClassRequest, "req-1", "att-1", "wl-1"
	return e
}

func costEnvelope(id string) Envelope {
	e := meterEnvelope(id)
	e.Class, e.Amount, e.Currency, e.CostOrigin, e.CostStatus = ClassCost, "12.3400", "KRW", "provider_invoice", CostFinal
	return e
}

func TestNormalizeAcceptsEachClass(t *testing.T) {
	p := testProfile(t)
	for _, e := range []Envelope{meterEnvelope("e1"), requestEnvelope("e2"), costEnvelope("e3")} {
		n, revision, err := normalize(p, e)
		if err != nil {
			t.Fatalf("%s: %v", e.Class, err)
		}
		if revision != 1 || n.Quantity != "1.5" || n.EventTime != "2026-10-31T16:00:00Z" {
			t.Fatalf("%s: %+v %d", e.Class, n, revision)
		}
		if e.Class == ClassCost && n.Amount != "12.34" {
			t.Fatalf("amount %q", n.Amount)
		}
	}
	w := requestEnvelope("e4")
	w.Class = ClassWorkload
	if _, _, err := normalize(p, w); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{KindCumulative, KindInstant} {
		e := meterEnvelope("e5")
		e.MeasurementKind = kind
		if _, _, err := normalize(p, e); err != nil {
			t.Fatal(kind, err)
		}
	}
}

func TestNormalizeRefusesEachField(t *testing.T) {
	p := testProfile(t)
	long := strings.Repeat("a", maxIDBytes+1)
	cases := []struct {
		field string
		base  func(string) Envelope
		edit  func(*Envelope)
	}{
		{"workspace", meterEnvelope, func(e *Envelope) { e.Workspace = "" }},
		{"workspace", meterEnvelope, func(e *Envelope) { e.Workspace = long }},
		{"scope", meterEnvelope, func(e *Envelope) { e.Scope = "a b" }},
		{"source_event_id", meterEnvelope, func(e *Envelope) { e.SourceEventID = "" }},
		{"schema_version", meterEnvelope, func(e *Envelope) { e.SchemaVersion = "" }},
		{"resource_id", meterEnvelope, func(e *Envelope) { e.ResourceID = "" }},
		{"meter_id", meterEnvelope, func(e *Envelope) { e.MeterID = "" }},
		{"unit", meterEnvelope, func(e *Envelope) { e.Unit = "" }},
		{"quality", meterEnvelope, func(e *Envelope) { e.Quality = "" }},
		{"class", meterEnvelope, func(e *Envelope) { e.Class = "usage" }},
		{"measurement_kind", meterEnvelope, func(e *Envelope) { e.MeasurementKind = "" }},
		{"measurement_kind", meterEnvelope, func(e *Envelope) { e.MeasurementKind = "rate" }},
		{"source_id", meterEnvelope, func(e *Envelope) { e.SourceID = "" }},
		{"source_id", meterEnvelope, func(e *Envelope) { e.SourceID = "urn:a b" }},
		{"source_id", meterEnvelope, func(e *Envelope) { e.SourceID = strings.Repeat("s", maxSourceBytes+1) }},
		{"event_time", meterEnvelope, func(e *Envelope) { e.EventTime = "" }},
		{"event_time", meterEnvelope, func(e *Envelope) { e.EventTime = "2026-11-01T00:00:00" }},
		{"period_start", meterEnvelope, func(e *Envelope) { e.PeriodStart = "" }},
		{"period_end", meterEnvelope, func(e *Envelope) { e.PeriodEnd = "" }},
		{"period_end", meterEnvelope, func(e *Envelope) { e.PeriodEnd = "2026-10-31T23:59:59Z" }},
		{"quantity", meterEnvelope, func(e *Envelope) { e.Quantity = "" }},
		{"quantity", meterEnvelope, func(e *Envelope) { e.Quantity = "1e3" }},
		{"quantity", meterEnvelope, func(e *Envelope) { e.Quantity = "1.0000000001" }},
		{"quantity", meterEnvelope, func(e *Envelope) { e.Quantity = "NaN" }},
		{"source_revision", meterEnvelope, func(e *Envelope) { e.SourceRevision = "" }},
		{"source_revision", meterEnvelope, func(e *Envelope) { e.SourceRevision = "01" }},
		{"source_revision", meterEnvelope, func(e *Envelope) { e.SourceRevision = "-1" }},
		{"source_revision", meterEnvelope, func(e *Envelope) { e.SourceRevision = "99999999999999999999" }},
		{"request_id", meterEnvelope, func(e *Envelope) { e.RequestID = "req-1" }},
		{"attempt_id", meterEnvelope, func(e *Envelope) { e.AttemptID = "att-1" }},
		{"workload_id", meterEnvelope, func(e *Envelope) { e.WorkloadID = "wl-1" }},
		{"request_id", requestEnvelope, func(e *Envelope) { e.RequestID = "" }},
		{"attempt_id", requestEnvelope, func(e *Envelope) { e.AttemptID = "" }},
		{"workload_id", requestEnvelope, func(e *Envelope) { e.WorkloadID = "" }},
		{"workload_id", requestEnvelope, func(e *Envelope) { e.WorkloadID = "w l" }},
		{"amount", meterEnvelope, func(e *Envelope) { e.Amount = "1" }},
		{"currency", meterEnvelope, func(e *Envelope) { e.Currency = "KRW" }},
		{"cost_origin", meterEnvelope, func(e *Envelope) { e.CostOrigin = "x" }},
		{"cost_status", meterEnvelope, func(e *Envelope) { e.CostStatus = CostFinal }},
		{"amount", costEnvelope, func(e *Envelope) { e.Amount = "" }},
		{"amount", costEnvelope, func(e *Envelope) { e.Amount = "1.2.3" }},
		{"currency", costEnvelope, func(e *Envelope) { e.Currency = "" }},
		{"currency", costEnvelope, func(e *Envelope) { e.Currency = "krw" }},
		{"cost_origin", costEnvelope, func(e *Envelope) { e.CostOrigin = "" }},
		{"cost_origin", costEnvelope, func(e *Envelope) { e.CostOrigin = "a/b" }},
		{"cost_status", costEnvelope, func(e *Envelope) { e.CostStatus = "" }},
		{"cost_status", costEnvelope, func(e *Envelope) { e.CostStatus = "estimated" }},
		{"request_id", costEnvelope, func(e *Envelope) { e.RequestID = "req-1" }},
		{"amount", requestEnvelope, func(e *Envelope) { e.Amount = "1" }},
		{"supersedes_id", meterEnvelope, func(e *Envelope) { e.CorrectionReason = "late_meter" }},
		{"correction_reason", meterEnvelope, func(e *Envelope) { e.SupersedesID = "e0" }},
		{"supersedes_id", meterEnvelope, func(e *Envelope) { e.SupersedesID, e.CorrectionReason = "a b", "late_meter" }},
		{"correction_reason", meterEnvelope, func(e *Envelope) { e.SupersedesID, e.CorrectionReason = "e0", "late meter" }},
	}
	for _, c := range cases {
		e := c.base("e1")
		c.edit(&e)
		_, _, err := normalize(p, e)
		var fe FieldError
		if !errors.As(err, &fe) || fe.Field != c.field || !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: got %v", c.field, err)
		}
	}
}

func TestDigestCoversEveryField(t *testing.T) {
	base := costEnvelope("e1")
	base.SupersedesID, base.CorrectionReason = "e0", "late"
	seen := map[[32]byte]bool{digest(base): true}
	edits := []func(*Envelope){
		func(e *Envelope) { e.Workspace += "x" }, func(e *Envelope) { e.Scope += "x" }, func(e *Envelope) { e.Class += "x" },
		func(e *Envelope) { e.MeasurementKind += "x" }, func(e *Envelope) { e.SourceID += "x" }, func(e *Envelope) { e.SourceEventID += "x" },
		func(e *Envelope) { e.SchemaVersion += "x" }, func(e *Envelope) { e.ResourceID += "x" }, func(e *Envelope) { e.MeterID += "x" },
		func(e *Envelope) { e.EventTime += "x" }, func(e *Envelope) { e.PeriodStart += "x" }, func(e *Envelope) { e.PeriodEnd += "x" },
		func(e *Envelope) { e.Quantity += "x" }, func(e *Envelope) { e.Unit += "x" }, func(e *Envelope) { e.Quality += "x" },
		func(e *Envelope) { e.SourceRevision += "x" }, func(e *Envelope) { e.RequestID += "x" }, func(e *Envelope) { e.AttemptID += "x" },
		func(e *Envelope) { e.WorkloadID += "x" }, func(e *Envelope) { e.Amount += "x" }, func(e *Envelope) { e.Currency += "x" },
		func(e *Envelope) { e.CostOrigin += "x" }, func(e *Envelope) { e.CostStatus += "x" }, func(e *Envelope) { e.SupersedesID += "x" },
		func(e *Envelope) { e.CorrectionReason += "x" },
	}
	for i, edit := range edits {
		e := base
		edit(&e)
		d := digest(e)
		if seen[d] {
			t.Fatalf("edit %d did not change the digest", i)
		}
		seen[d] = true
	}
	a, b := base, base
	a.Unit, a.Quality = "ab", "c"
	b.Unit, b.Quality = "a", "bc"
	if digest(a) == digest(b) {
		t.Fatal("field boundaries are not bound")
	}
}
