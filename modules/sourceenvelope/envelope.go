package sourceenvelope

import (
	"crypto/sha256"
	"encoding/binary"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

func validID(id string) bool {
	if id == "" || len(id) > maxIDBytes {
		return false
	}
	for index := 0; index < len(id); index++ {
		c := id[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func validSource(source string) bool {
	if source == "" || len(source) > maxSourceBytes {
		return false
	}
	for index := 0; index < len(source); index++ {
		if source[index] <= ' ' || source[index] > '~' {
			return false
		}
	}
	return true
}

func parseRevision(text string) (uint64, bool) {
	if text == "" || len(text) > maxRevisionBytes || len(text) > 1 && text[0] == '0' {
		return 0, false
	}
	for index := 0; index < len(text); index++ {
		if text[index] < '0' || text[index] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(text, 10, 64)
	return n, err == nil
}

func parseTime(text string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}, false
	}
	return at.UTC(), true
}

func canonicalTime(at time.Time) string { return at.Format(time.RFC3339Nano) }

func parseNumber(p decimal.Profile, text string) (string, bool) {
	n, err := decimal.Parse(p, text)
	if err != nil || !n.Valid() {
		return "", false
	}
	return n.String(), true
}

type field struct {
	name, value string
}

func requireIDs(fields []field) error {
	for _, f := range fields {
		if !validID(f.value) {
			return FieldError{Field: f.name}
		}
	}
	return nil
}

func classFields(e *Envelope, p decimal.Profile) error {
	work := e.Class == ClassRequest || e.Class == ClassWorkload
	for _, f := range []field{{"request_id", e.RequestID}, {"attempt_id", e.AttemptID}, {"workload_id", e.WorkloadID}} {
		if work != (f.value != "") || work && !validID(f.value) {
			return FieldError{Field: f.name}
		}
	}
	cost := e.Class == ClassCost
	for _, f := range []field{{"amount", e.Amount}, {"currency", e.Currency}, {"cost_origin", e.CostOrigin}, {"cost_status", e.CostStatus}} {
		if cost != (f.value != "") {
			return FieldError{Field: f.name}
		}
	}
	if !cost {
		return nil
	}
	parsed, err := decimal.Parse(p, e.Amount)
	if err != nil || !parsed.Valid() {
		return FieldError{Field: "amount"}
	}
	if _, err := decimal.NewMoney(parsed, e.Currency); err != nil {
		return FieldError{Field: "currency"}
	}
	if !validID(e.CostOrigin) {
		return FieldError{Field: "cost_origin"}
	}
	if e.CostStatus != CostFinal && e.CostStatus != CostProvisional {
		return FieldError{Field: "cost_status"}
	}
	e.Amount = parsed.String()
	return nil
}

func normalize(p decimal.Profile, e Envelope) (Envelope, uint64, error) {
	if err := requireIDs([]field{{"workspace", e.Workspace}, {"scope", e.Scope}, {"source_event_id", e.SourceEventID}, {"schema_version", e.SchemaVersion}, {"resource_id", e.ResourceID}, {"meter_id", e.MeterID}, {"unit", e.Unit}, {"quality", e.Quality}}); err != nil {
		return Envelope{}, 0, err
	}
	switch e.Class {
	case ClassMeter, ClassRequest, ClassWorkload, ClassCost:
	default:
		return Envelope{}, 0, FieldError{Field: "class"}
	}
	switch e.MeasurementKind {
	case KindCumulative, KindInterval, KindInstant:
	default:
		return Envelope{}, 0, FieldError{Field: "measurement_kind"}
	}
	if !validSource(e.SourceID) {
		return Envelope{}, 0, FieldError{Field: "source_id"}
	}
	eventTime, ok := parseTime(e.EventTime)
	if !ok {
		return Envelope{}, 0, FieldError{Field: "event_time"}
	}
	start, ok := parseTime(e.PeriodStart)
	if !ok {
		return Envelope{}, 0, FieldError{Field: "period_start"}
	}
	end, ok := parseTime(e.PeriodEnd)
	if !ok || end.Before(start) {
		return Envelope{}, 0, FieldError{Field: "period_end"}
	}
	e.EventTime, e.PeriodStart, e.PeriodEnd = canonicalTime(eventTime), canonicalTime(start), canonicalTime(end)
	if e.Quantity, ok = parseNumber(p, e.Quantity); !ok {
		return Envelope{}, 0, FieldError{Field: "quantity"}
	}
	revision, ok := parseRevision(e.SourceRevision)
	if !ok {
		return Envelope{}, 0, FieldError{Field: "source_revision"}
	}
	if err := classFields(&e, p); err != nil {
		return Envelope{}, 0, err
	}
	if (e.SupersedesID == "") != (e.CorrectionReason == "") {
		if e.SupersedesID == "" {
			return Envelope{}, 0, FieldError{Field: "supersedes_id"}
		}
		return Envelope{}, 0, FieldError{Field: "correction_reason"}
	}
	if e.SupersedesID != "" && !validID(e.SupersedesID) {
		return Envelope{}, 0, FieldError{Field: "supersedes_id"}
	}
	if e.CorrectionReason != "" && !validID(e.CorrectionReason) {
		return Envelope{}, 0, FieldError{Field: "correction_reason"}
	}
	return e, revision, nil
}

func digest(e Envelope) [32]byte {
	h := sha256.New()
	for _, value := range []string{e.Workspace, e.Scope, e.Class, e.MeasurementKind, e.SourceID, e.SourceEventID, e.SchemaVersion, e.ResourceID, e.MeterID, e.EventTime, e.PeriodStart, e.PeriodEnd, e.Quantity, e.Unit, e.Quality, e.SourceRevision, e.RequestID, e.AttemptID, e.WorkloadID, e.Amount, e.Currency, e.CostOrigin, e.CostStatus, e.SupersedesID, e.CorrectionReason} {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		h.Write(size[:])
		h.Write([]byte(value))
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
