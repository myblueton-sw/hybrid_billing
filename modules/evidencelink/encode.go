package evidencelink

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var (
	ErrInvalid  = errors.New("request is incomplete or malformed")
	ErrMismatch = errors.New("the encoding does not match what it declares")
)

const (
	ManifestSchema = "hb_evidence_manifest_v1"
	MappingSchema  = "hb_evidence_mapping_v1"
	ProfileSchema  = "hb_evidence_decimal_profile_v1"
	SubjectSchema  = "hb_financial_evidence_v1"
)

const (
	manifestKind = "manifest"
	mappingKind  = "mapping_revision"
	profileKind  = "decimal_profile"
)

var subjectKinds = map[evidence.Kind]string{evidence.InputManifest: "input", evidence.Mapping: "mapping", evidence.Policy: "rule"}

var producerSchemas = map[evidence.Kind]string{evidence.InputManifest: ManifestSchema, evidence.Mapping: MappingSchema, evidence.Policy: ProfileSchema}

type ManifestValue struct {
	Manifest intake.ManifestView
	Records  []intake.ManifestRecord
}

type envelope struct {
	Schema string
	Kind   string
	Value  json.RawMessage
}

func Digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func wrap(schema, kind string, value any) ([]byte, error) {
	return json.Marshal(struct {
		Schema, Kind string
		Value        any
	}{schema, kind, value})
}

func listOf(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

func utc(at time.Time) time.Time {
	if at.IsZero() {
		return at
	}
	return at.UTC()
}

func canonicalManifest(view intake.ManifestView, records []intake.ManifestRecord) ManifestValue {
	view.Sums = copyMap(view.Sums)
	view.Behind.Items = listOf(append([]string(nil), view.Behind.Items...))
	view.SameBytes.Items = listOf(append([]string(nil), view.SameBytes.Items...))
	view.At = utc(view.At)
	held := append([]intake.ManifestRecord{}, records...)
	return ManifestValue{Manifest: view, Records: held}
}

func copyMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func EncodeManifest(view intake.ManifestView, records []intake.ManifestRecord) ([]byte, error) {
	if len(records) != view.Records || intake.ContentDigest(records) != view.Content {
		return nil, ErrMismatch
	}
	return wrap(ManifestSchema, manifestKind, canonicalManifest(view, records))
}

func canonicalRevision(view normalize.RevisionView) normalize.RevisionView {
	view.Entries = append([]normalize.Entry{}, view.Entries...)
	view.Partial = listOf(append([]string(nil), view.Partial...))
	view.NotApplicable = listOf(append([]string(nil), view.NotApplicable...))
	view.BillingGaps = listOf(append([]string(nil), view.BillingGaps...))
	view.At = utc(view.At)
	return view
}

func EncodeMapping(view normalize.RevisionView) ([]byte, error) {
	if view.Number < 1 || view.Key.Provider == "" || view.Key.SourceVersion == "" || view.Key.Target == "" {
		return nil, ErrInvalid
	}
	return wrap(MappingSchema, mappingKind, canonicalRevision(view))
}

func EncodeProfile(spec decimal.ProfileSpec) ([]byte, error) {
	if _, err := decimal.NewProfile(spec); err != nil {
		return nil, ErrInvalid
	}
	return wrap(ProfileSchema, profileKind, spec)
}

func strict(data []byte, out any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(out); err != nil {
		return ErrInvalid
	}
	if decoder.More() {
		return ErrInvalid
	}
	return nil
}

func open(data []byte, schema, kind string, out any) error {
	var held envelope
	if err := strict(data, &held); err != nil {
		return err
	}
	if held.Schema != schema || held.Kind != kind {
		return ErrMismatch
	}
	return strict(held.Value, out)
}

func DecodeManifest(data []byte) (intake.ManifestView, []intake.ManifestRecord, error) {
	var value ManifestValue
	if err := open(data, ManifestSchema, manifestKind, &value); err != nil {
		return intake.ManifestView{}, nil, err
	}
	again, err := EncodeManifest(value.Manifest, value.Records)
	if err != nil {
		return intake.ManifestView{}, nil, err
	}
	if !bytes.Equal(again, data) {
		return intake.ManifestView{}, nil, ErrMismatch
	}
	return value.Manifest, value.Records, nil
}

func DecodeMapping(data []byte) (normalize.RevisionView, error) {
	var view normalize.RevisionView
	if err := open(data, MappingSchema, mappingKind, &view); err != nil {
		return normalize.RevisionView{}, err
	}
	again, err := EncodeMapping(view)
	if err != nil {
		return normalize.RevisionView{}, err
	}
	if !bytes.Equal(again, data) {
		return normalize.RevisionView{}, ErrMismatch
	}
	return view, nil
}

func DecodeProfile(data []byte) (decimal.ProfileSpec, error) {
	var spec decimal.ProfileSpec
	if err := open(data, ProfileSchema, profileKind, &spec); err != nil {
		return decimal.ProfileSpec{}, err
	}
	again, err := EncodeProfile(spec)
	if err != nil {
		return decimal.ProfileSpec{}, err
	}
	if !bytes.Equal(again, data) {
		return decimal.ProfileSpec{}, ErrMismatch
	}
	return spec, nil
}

func schemaOf(data []byte) (string, string) {
	var held envelope
	if err := strict(data, &held); err != nil {
		return "", ""
	}
	return held.Schema, held.Kind
}
