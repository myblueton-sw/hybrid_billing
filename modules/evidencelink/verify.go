package evidencelink

import (
	"bytes"
	"errors"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	ArtifactMissing      = "artifact_missing"
	BytesUnavailable     = "bytes_unavailable"
	DigestMismatch       = "digest_mismatch"
	MarkerMissing        = "marker_missing"
	MarkerMismatch       = "marker_mismatch"
	EncodingMissing      = "encoding_missing"
	EncodingTwice        = "encoding_twice"
	NotCanonical         = "not_canonical"
	ProducerMissing      = "producer_missing"
	ProducerMismatch     = "producer_mismatch"
	ContentMismatch      = "content_mismatch"
	RecordUnlinked       = "record_unlinked"
	SourceMissing        = "source_missing"
	SourceMismatch       = "source_mismatch"
	LinkMismatch         = "link_mismatch"
	VerificationMissing  = "verification_missing"
	VerificationMismatch = "verification_mismatch"
	RunMissing           = "run_missing"
	RunMismatch          = "run_mismatch"
	RevisionMismatch     = "revision_mismatch"
	ProfileMismatch      = "profile_mismatch"
)

type Evidence interface {
	Artifact(workspaceID, id string) (evidence.ArtifactView, error)
}

type Intake interface {
	Artifact(workspaceID, id string) (intake.ArtifactView, error)
	Manifest(at intake.Subject, number uint64) (intake.ManifestView, error)
	Records(at intake.Subject, number uint64, after, limit int) ([]intake.ManifestRecord, error)
}

type Normalize interface {
	Revision(key normalize.MappingKey, number uint64) (normalize.RevisionView, error)
	Run(workspaceID, id string) (normalize.RunView, error)
}

type Bytes func(view evidence.ArtifactView) ([]byte, error)

type Config struct {
	Evidence  Evidence
	Intake    Intake
	Normalize Normalize
	Bytes     Bytes
	Page      int
}

type Linker struct {
	config Config
}

func New(config Config) (*Linker, error) {
	if config.Evidence == nil || config.Intake == nil || config.Normalize == nil || config.Bytes == nil || config.Page < 1 {
		return nil, ErrInvalid
	}
	return &Linker{config: config}, nil
}

type Request struct {
	Bundle evidence.BundleSpec
	Run    string
}

type Outcome struct {
	Reproducible bool
	Reasons      []evidence.Reason
	Proof        string
}

type check struct {
	l        *Linker
	ws       string
	items    []evidence.Item
	specs    map[string]evidence.ArtifactSpec
	roles    map[string]evidence.Kind
	data     map[string][]byte
	sound    map[string]bool
	producer map[evidence.Kind]string
	reasons  []evidence.Reason
	run      *normalize.RunView
}

func (c *check) note(code string, role evidence.Kind, artifact string) {
	c.reasons = append(c.reasons, evidence.Reason{Code: code, Role: role, Artifact: artifact})
}

func (l *Linker) Verify(request Request) (Outcome, error) {
	spec := request.Bundle
	if l == nil || spec.WorkspaceID == "" || spec.ID == "" || request.Run == "" || len(spec.Items) == 0 {
		return Outcome{}, ErrInvalid
	}
	c := &check{l: l, ws: spec.WorkspaceID, items: spec.Items, specs: map[string]evidence.ArtifactSpec{}, roles: map[string]evidence.Kind{}, data: map[string][]byte{},
		sound: map[string]bool{}, producer: map[evidence.Kind]string{}}
	for _, item := range spec.Items {
		if _, twice := c.roles[item.Artifact]; twice || item.Artifact == "" {
			return Outcome{}, ErrInvalid
		}
		c.roles[item.Artifact] = item.Role
	}
	for _, item := range spec.Items {
		c.preserved(item)
	}
	c.markers()
	c.bindRun(request.Run)
	c.manifest()
	c.mapping()
	c.profile()
	for _, item := range spec.Items {
		switch item.Role {
		case evidence.SourceOriginal:
			c.original(item.Artifact)
		case evidence.SourceExtraction:
			c.extraction(item.Artifact)
		}
	}
	sort.SliceStable(c.reasons, func(i, j int) bool {
		a, b := c.reasons[i], c.reasons[j]
		if a.Role != b.Role {
			return a.Role < b.Role
		}
		if a.Artifact != b.Artifact {
			return a.Artifact < b.Artifact
		}
		return a.Code < b.Code
	})
	if len(c.reasons) > 0 {
		return Outcome{Reasons: c.reasons}, nil
	}
	return Outcome{Reproducible: true, Proof: evidence.LinkProof(spec.WorkspaceID, spec.ID, spec.Items, c.specs)}, nil
}

func (c *check) preserved(item evidence.Item) {
	view, err := c.l.config.Evidence.Artifact(c.ws, item.Artifact)
	if err != nil || view.State != evidence.Registered || view.Spec.Kind != item.Role {
		c.note(ArtifactMissing, item.Role, item.Artifact)
		return
	}
	c.specs[item.Artifact] = view.Spec
	data, err := c.l.config.Bytes(view)
	if err != nil {
		c.note(BytesUnavailable, item.Role, item.Artifact)
		return
	}
	if int64(len(data)) != view.Spec.Size || Digest(data) != view.Spec.Digest {
		c.note(DigestMismatch, item.Role, item.Artifact)
		return
	}
	c.sound[item.Artifact] = true
	if evidence.Marked(item.Role) {
		c.data[item.Artifact] = data
	}
}

func (c *check) markers() {
	producers := map[evidence.Kind]int{}
	wrappers := map[evidence.Kind]int{}
	for _, item := range c.items {
		if !evidence.Marked(item.Role) {
			continue
		}
		spec, known := c.specs[item.Artifact]
		if !known {
			continue
		}
		switch spec.Marker {
		case evidence.ProducerEncoding:
			producers[item.Role]++
			if !c.sound[item.Artifact] {
				continue
			}
			if schema, _ := schemaOf(c.data[item.Artifact]); schema != producerSchemas[item.Role] {
				c.note(MarkerMismatch, item.Role, item.Artifact)
				continue
			}
			c.producer[item.Role] = item.Artifact
		case evidence.SubjectWrapper:
			wrappers[item.Role]++
			if !c.sound[item.Artifact] {
				continue
			}
			if schema, kind := schemaOf(c.data[item.Artifact]); schema != SubjectSchema || kind != subjectKinds[item.Role] {
				c.note(MarkerMismatch, item.Role, item.Artifact)
			}
		default:
			c.note(MarkerMissing, item.Role, item.Artifact)
		}
	}
	for _, role := range []evidence.Kind{evidence.InputManifest, evidence.Mapping, evidence.Policy} {
		switch {
		case producers[role] == 0:
			c.note(EncodingMissing, role, "")
		case producers[role] > 1:
			c.note(EncodingTwice, role, "")
			delete(c.producer, role)
		}
		if wrappers[role] > 1 {
			c.note(EncodingTwice, role, "")
		}
	}
}

func (c *check) bindRun(id string) {
	run, err := c.l.config.Normalize.Run(c.ws, id)
	if err != nil {
		c.note(RunMissing, "", "")
		return
	}
	if run.State != normalize.Closed || run.Spec.WorkspaceID != c.ws {
		c.note(RunMismatch, "", "")
		return
	}
	c.run = &run
}

func (c *check) decodeFailed(err error, role evidence.Kind, artifact string) {
	if errors.Is(err, ErrMismatch) || errors.Is(err, ErrInvalid) {
		c.note(NotCanonical, role, artifact)
	}
}

func (c *check) records(at intake.Subject, number uint64) ([]intake.ManifestRecord, error) {
	var out []intake.ManifestRecord
	for {
		page, err := c.l.config.Intake.Records(at, number, len(out), c.l.config.Page)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return out, nil
		}
		out = append(out, page...)
	}
}

func (c *check) manifest() {
	role := evidence.InputManifest
	id, known := c.producer[role]
	if !known {
		return
	}
	data := c.data[id]
	view, records, err := DecodeManifest(data)
	if err != nil {
		var value ManifestValue
		if open(data, ManifestSchema, manifestKind, &value) == nil && intake.ContentDigest(value.Records) != value.Manifest.Content {
			c.note(ContentMismatch, role, id)
			return
		}
		c.decodeFailed(err, role, id)
		return
	}
	if view.Subject.WorkspaceID != c.ws {
		c.note(ProducerMismatch, role, id)
		return
	}
	held, err := c.l.config.Intake.Manifest(view.Subject, view.Number)
	if err != nil {
		c.note(ProducerMissing, role, id)
		return
	}
	if held.OriginalsUnavailable {
		c.note(OriginalsUnavailable, role, id)
		return
	}
	stored, err := c.records(view.Subject, view.Number)
	if err != nil {
		c.note(ProducerMissing, role, id)
		return
	}
	again, err := EncodeManifest(held, stored)
	if err != nil {
		c.note(ContentMismatch, role, id)
		return
	}
	if !bytes.Equal(again, data) {
		c.note(ProducerMismatch, role, id)
		return
	}
	if run := c.run; run != nil {
		input := run.Spec.Input
		if input.Manifest != view.Number || input.Scope != view.Subject.Scope || input.Period != view.Subject.Period || run.Spec.Mapping.Provider != view.Subject.Provider {
			c.note(RunMismatch, role, id)
		}
	}
	unlinked := map[string]bool{}
	for _, record := range records {
		switch c.roles[record.Artifact] {
		case evidence.SourceOriginal, evidence.SourceExtraction:
		default:
			unlinked[record.Artifact] = true
		}
	}
	for artifact := range unlinked {
		c.note(RecordUnlinked, role, artifact)
	}
}

func (c *check) mapping() {
	role := evidence.Mapping
	id, known := c.producer[role]
	if !known {
		return
	}
	view, err := DecodeMapping(c.data[id])
	if err != nil {
		c.decodeFailed(err, role, id)
		return
	}
	held, err := c.l.config.Normalize.Revision(view.Key, view.Number)
	if err != nil {
		c.note(ProducerMissing, role, id)
		return
	}
	again, err := EncodeMapping(held)
	if err != nil || !bytes.Equal(again, c.data[id]) {
		c.note(ProducerMismatch, role, id)
		return
	}
	if run := c.run; run != nil && (run.Spec.Mapping != view.Key || run.Spec.Revision != view.Number) {
		c.note(RevisionMismatch, role, id)
	}
}

func (c *check) profile() {
	role := evidence.Policy
	id, known := c.producer[role]
	if !known {
		return
	}
	spec, err := DecodeProfile(c.data[id])
	if err != nil {
		c.decodeFailed(err, role, id)
		return
	}
	if _, err := decimal.NewProfile(spec); err != nil {
		c.note(ProducerMismatch, role, id)
		return
	}
	if run := c.run; run != nil && (run.ProfileID != spec.ID || run.ProfileRevision != spec.Revision) {
		c.note(ProfileMismatch, role, id)
	}
}

func (c *check) source(id string, role evidence.Kind, want intake.Role) (intake.ArtifactView, bool) {
	spec, known := c.specs[id]
	if !known {
		return intake.ArtifactView{}, false
	}
	view, err := c.l.config.Intake.Artifact(c.ws, id)
	if err != nil {
		c.note(SourceMissing, role, id)
		return intake.ArtifactView{}, false
	}
	if view.Spec.Role != want || view.State != intake.Sealed || view.Spec.Bytes != spec.Digest || view.Spec.Subject.WorkspaceID != c.ws {
		c.note(SourceMismatch, role, id)
		return intake.ArtifactView{}, false
	}
	return view, true
}

func (c *check) original(id string) {
	c.source(id, evidence.SourceOriginal, intake.Original)
}

func (c *check) extraction(id string) {
	role := evidence.SourceExtraction
	view, ok := c.source(id, role, intake.Derived)
	if !ok {
		return
	}
	original := c.specs[id].Links[0]
	if view.Spec.Original != original {
		c.note(LinkMismatch, role, id)
		return
	}
	if view.Verification == nil {
		c.note(VerificationMissing, role, id)
		return
	}
	if view.Verification.Digest != view.Digest {
		c.note(VerificationMismatch, role, id)
		return
	}
	verifier := ""
	for _, item := range c.items {
		spec, known := c.specs[item.Artifact]
		if item.Role == evidence.ExtractionVerification && known && len(spec.Links) == 2 && spec.Links[0] == original && spec.Links[1] == id {
			verifier = item.Artifact
		}
	}
	if verifier == "" {
		c.note(evidence.LinkMissing, role, id)
		return
	}
	if view.Verification.Evidence != verifier {
		c.note(VerificationMismatch, role, id)
	}
}
