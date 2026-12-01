package evidencelink

import (
	"bytes"
	"errors"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/normalizeinputs"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	Reproduced      = "reproduced"
	Differs         = "differs"
	NotReproducible = "not_reproducible"
)

const (
	EngineUnavailable     = "engine_unavailable"
	RestrictedOperational = "restricted_operational"
	NotHeld               = "not_held"
	NotLinked             = "not_linked"
	OriginalsUnavailable  = "originals_unavailable"
)

const (
	StepSource      = "source"
	StepContent     = "manifest_content"
	StepAttribution = "manifest_attribution"
	StepMapping     = "mapping"
	StepRows        = "normalized_rows"
	StepResult      = "result"
	StepProfile     = "profile"
	StepPolicy      = "policy"
)

const (
	replayRun      = "reproduction"
	replayProposer = "reproduction-proposer"
	replayApprover = "reproduction-approver"
	replayVerifier = "evidencelink-reproduction"
	replayLocation = "reproduction"
	replayParty    = "reproduction"
)

var (
	ErrRowsDiffer    = errors.New("the normalized rows differ from the rows the result was rated from")
	ErrProfileDiffer = errors.New("the rated input names another decimal profile than the bundle preserves")
	ErrPolicyDiffer  = errors.New("the rated input names another policy than the bundle preserves")
)

type Bound struct {
	Profile []byte
	Rule    []byte
}

type Plan struct {
	Window    *normalize.Window
	Expected  map[string]map[string]string
	ChunkRows int
}

type Rater interface {
	Engine() (version, digest string)
	Plan(result []byte) (Plan, error)
	Rate(result []byte, rows []normalize.OutRow, bound Bound) ([]byte, error)
}

type Source struct {
	Spec    intake.Spec
	Records []intake.Record
	Rows    []normalize.Row
}

type Decode func(view evidence.ArtifactView, data []byte, records []intake.ManifestRecord) (Source, error)

type Bundles interface {
	Inspect(workspaceID, id string) (evidence.Inspection, error)
	Items(workspaceID, id string, after, limit int) ([]evidence.Item, error)
	Artifact(workspaceID, id string) (evidence.ArtifactView, error)
}

type ReproduceConfig struct {
	Evidence  Bundles
	Bytes     Bytes
	Decode    Decode
	Rater     Rater
	Isolated  func(workspace string) bool
	Target    normalize.Target
	Intake    intake.Limits
	Normalize normalize.Limits
	Clock     func() time.Time
	Page      int
	Manifests Manifests
}

type Manifests interface {
	Manifest(at intake.Subject, number uint64) (intake.ManifestView, error)
}

type Reproducer struct {
	config ReproduceConfig
}

func NewReproducer(config ReproduceConfig) (*Reproducer, error) {
	if config.Evidence == nil || config.Bytes == nil || config.Decode == nil || config.Clock == nil || config.Page < 1 || config.Target.ID == "" {
		return nil, ErrInvalid
	}
	config.Target.Fields = append([]normalize.Field(nil), config.Target.Fields...)
	return &Reproducer{config: config}, nil
}

type Replay struct {
	WorkspaceID string
	Bundle      string
	Within      string
}

type Reproduction struct {
	Outcome  string
	Reason   string
	Step     string
	Artifact string
	Want     string
	Got      string
}

func ModuleVersion(plugin, version string) (string, error) {
	out := strconv.Itoa(len(plugin)) + ":" + plugin + ":" + version
	if plugin == "" || version == "" || !identifier(out) {
		return "", ErrInvalid
	}
	return out, nil
}

func identifier(id string) bool {
	if len(id) > 128 {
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

func refused(reason string) Reproduction {
	return Reproduction{Outcome: NotReproducible, Reason: reason}
}

func differs(step, artifact, want, got string) *Reproduction {
	return &Reproduction{Outcome: Differs, Step: step, Artifact: artifact, Want: want, Got: got}
}

type replay struct {
	inputs  normalizeinputs.Source
	p       *Reproducer
	ws      string
	items   []evidence.Item
	views   map[string]evidence.ArtifactView
	data    map[string][]byte
	profile decimal.Profile
	view    intake.ManifestView
	records []intake.ManifestRecord
	mapping normalize.RevisionView
	coded   []byte
	bound   Bound
	result  []string
}

func (p *Reproducer) Reproduce(in Replay) (Reproduction, error) {
	if p == nil || in.WorkspaceID == "" || in.Bundle == "" {
		return Reproduction{}, ErrInvalid
	}
	inspection, err := p.config.Evidence.Inspect(in.WorkspaceID, in.Bundle)
	if err != nil {
		return Reproduction{}, err
	}
	switch inspection.Verdict {
	case evidence.Reproducible:
	case evidence.Held:
		return refused(NotLinked), nil
	default:
		return refused(NotHeld), nil
	}
	if inspection.Rerun != evidence.Operational && !p.isolated(in.Within) {
		return refused(RestrictedOperational), nil
	}
	r := &replay{p: p, ws: in.WorkspaceID, views: map[string]evidence.ArtifactView{}, data: map[string][]byte{}}
	if r.items, err = p.items(in.WorkspaceID, in.Bundle); err != nil {
		return Reproduction{}, err
	}
	for _, item := range r.items {
		view, err := p.config.Evidence.Artifact(in.WorkspaceID, item.Artifact)
		if err != nil || view.State != evidence.Registered || view.Spec.Kind != item.Role {
			return refused(NotHeld), nil
		}
		r.views[item.Artifact] = view
	}
	if !r.runnable() {
		return refused(EngineUnavailable), nil
	}
	for _, item := range r.items {
		data, err := p.config.Bytes(r.views[item.Artifact])
		spec := r.views[item.Artifact].Spec
		if err != nil || int64(len(data)) != spec.Size || Digest(data) != spec.Digest {
			return refused(NotHeld), nil
		}
		r.data[item.Artifact] = data
		if item.Role == evidence.Result {
			r.result = append(r.result, item.Artifact)
		}
	}
	if !r.decoded() {
		return refused(NotLinked), nil
	}
	if p.config.Manifests != nil {
		if held, err := p.config.Manifests.Manifest(r.view.Subject, r.view.Number); err == nil && held.OriginalsUnavailable {
			return refused(OriginalsUnavailable), nil
		}
	}
	if out, err := r.run(); out != nil || err != nil {
		if out == nil {
			return Reproduction{}, err
		}
		return *out, err
	}
	return Reproduction{Outcome: Reproduced}, nil
}

func (p *Reproducer) isolated(within string) bool {
	return within != "" && p.config.Isolated != nil && p.config.Isolated(within)
}

func (p *Reproducer) items(ws, id string) ([]evidence.Item, error) {
	var out []evidence.Item
	for {
		page, err := p.config.Evidence.Items(ws, id, len(out), p.config.Page)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			return out, nil
		}
		out = append(out, page...)
	}
}

func (r *replay) runnable() bool {
	rater := r.p.config.Rater
	engines := 0
	for _, item := range r.items {
		spec := r.views[item.Artifact].Spec
		switch item.Role {
		case evidence.Module:
			return false
		case evidence.Engine:
			if rater == nil {
				return false
			}
			version, digest := rater.Engine()
			if version == "" || version != spec.Version || digest != spec.Digest {
				return false
			}
			engines++
		}
	}
	return engines > 0
}

func (r *replay) decoded() bool {
	found := map[evidence.Kind]int{}
	for _, item := range r.items {
		if !evidence.Marked(item.Role) {
			continue
		}
		if r.views[item.Artifact].Spec.Marker != evidence.ProducerEncoding {
			if item.Role == evidence.Policy {
				r.bound.Rule = r.data[item.Artifact]
			}
			continue
		}
		found[item.Role]++
		data := r.data[item.Artifact]
		var err error
		switch item.Role {
		case evidence.InputManifest:
			r.view, r.records, err = DecodeManifest(data)
		case evidence.Mapping:
			r.mapping, err = DecodeMapping(data)
			r.coded = data
		case evidence.Policy:
			var spec decimal.ProfileSpec
			if spec, err = DecodeProfile(data); err == nil {
				r.profile, err = decimal.NewProfile(spec)
			}
			r.bound.Profile = data
		}
		if err != nil {
			return false
		}
	}
	return found[evidence.InputManifest] == 1 && found[evidence.Mapping] == 1 && found[evidence.Policy] == 1 && len(r.result) > 0 && r.view.Subject.WorkspaceID == r.ws
}

func (r *replay) run() (*Reproduction, error) {
	rater := r.p.config.Rater
	first := r.data[r.result[0]]
	plan, err := rater.Plan(first)
	if err != nil || plan.ChunkRows < 1 {
		return differs(StepResult, r.result[0], "", ""), nil
	}
	view, sources, out, err := r.reintake()
	if out != nil || err != nil {
		return out, err
	}
	if view.Content != r.view.Content {
		return differs(StepContent, "", r.view.Content, view.Content), nil
	}
	if view.Attribution != r.view.Attribution {
		return differs(StepAttribution, "", r.view.Attribution, view.Attribution), nil
	}
	rows, out, err := r.renormalize(view.Number, sources, plan)
	if out != nil || err != nil {
		return out, err
	}
	for _, id := range r.result {
		want := r.views[id].Spec.Digest
		rated, err := rater.Rate(r.data[id], rows, r.bound)
		switch {
		case errors.Is(err, ErrProfileDiffer):
			return differs(StepProfile, id, Digest(r.bound.Profile), ""), nil
		case errors.Is(err, ErrPolicyDiffer):
			return differs(StepPolicy, id, Digest(r.bound.Rule), ""), nil
		case errors.Is(err, ErrRowsDiffer):
			return differs(StepRows, id, "", ""), nil
		case err != nil:
			return differs(StepResult, id, want, ""), nil
		}
		if got := Digest(rated); got != want {
			return differs(StepResult, id, want, got), nil
		}
	}
	return nil, nil
}

func (r *replay) verifier(original, extraction string) string {
	for _, item := range r.items {
		links := r.views[item.Artifact].Spec.Links
		if item.Role == evidence.ExtractionVerification && len(links) == 2 && links[0] == original && links[1] == extraction {
			return item.Artifact
		}
	}
	return ""
}

func (r *replay) limits() intake.Limits { return r.p.config.Intake.Recorded(r.view.BlockingOff) }

func (r *replay) reintake() (intake.ManifestView, []normalize.Row, *Reproduction, error) {
	limits := r.limits()
	fresh, err := intake.NewReplayRegistry(limits, r.profile, r.p.config.Clock)
	if err != nil {
		return intake.ManifestView{}, nil, nil, err
	}
	r.inputs = normalizeinputs.Source{Intake: fresh, Page: limits.Page}
	var rows []normalize.Row
	for _, role := range []evidence.Kind{evidence.SourceOriginal, evidence.SourceExtraction} {
		for _, item := range r.items {
			if item.Role != role {
				continue
			}
			made, out := r.source(fresh, item, limits.ChunkRecords)
			if out != nil {
				return intake.ManifestView{}, nil, out, nil
			}
			rows = append(rows, made...)
		}
	}
	published, err := fresh.Publish(r.view.Subject, 0)
	if err != nil || !published.Written || published.BlockerTotal != 0 {
		return intake.ManifestView{}, nil, differs(StepContent, "", r.view.Content, ""), nil
	}
	view, err := fresh.Manifest(r.view.Subject, published.Number)
	if err != nil {
		return intake.ManifestView{}, nil, nil, err
	}
	return view, rows, nil, nil
}

func (r *replay) source(fresh *intake.Registry, item evidence.Item, chunk int) ([]normalize.Row, *Reproduction) {
	view, data := r.views[item.Artifact], r.data[item.Artifact]
	fail := differs(StepSource, item.Artifact, view.Spec.Digest, "")
	var named []intake.ManifestRecord
	for _, record := range r.records {
		if record.Artifact == item.Artifact {
			named = append(named, record)
		}
	}
	decoded, err := r.p.config.Decode(view, data, named)
	if err != nil {
		return nil, fail
	}
	spec := decoded.Spec
	spec.ID, spec.Subject, spec.Bytes, spec.Size, spec.Location = item.Artifact, r.view.Subject, view.Spec.Digest, int64(len(data)), replayLocation
	if spec.Expanded == 0 {
		spec.Expanded = spec.Size
	}
	spec.Role, spec.Original = intake.Original, ""
	if spec.Sender == "" && spec.Recipient == "" && spec.OriginalNumber == "" && len(spec.StatedTotals) == 0 {
		spec.Sender, spec.Recipient, spec.OriginalNumber, spec.StatedTotals = replayParty, replayParty, spec.Document, replayTotals(spec.Sums)
	}
	spec.Uploader, spec.Extractor = intake.Actor{ID: replayParty, Kind: intake.Replay}, intake.Actor{}
	if item.Role == evidence.SourceExtraction {
		spec.Sender, spec.Recipient, spec.OriginalNumber, spec.StatedTotals = "", "", "", nil
		spec.Uploader, spec.Extractor = intake.Actor{}, intake.Actor{ID: replayParty, Kind: intake.Replay}
		if len(view.Spec.Links) != 1 {
			return nil, fail
		}
		spec.Role, spec.Original = intake.Derived, view.Spec.Links[0]
	}
	spec.Rows, spec.Chunks = 0, 0
	if spec.Role == intake.Derived || spec.Holds == intake.Rows {
		spec.Rows, spec.Chunks = len(decoded.Records), (len(decoded.Records)+chunk-1)/chunk
	}
	if _, reasons, err := fresh.Register(spec); err != nil || len(reasons) != 0 {
		return nil, fail
	}
	for number := 1; number <= spec.Chunks; number++ {
		end := number * chunk
		if end > len(decoded.Records) {
			end = len(decoded.Records)
		}
		if _, err := fresh.Stage(r.ws, item.Artifact, number, decoded.Records[(number-1)*chunk:end]); err != nil {
			return nil, fail
		}
	}
	if spec.Role == intake.Derived {
		staged, err := fresh.Staged(r.ws, item.Artifact)
		records, listed := fresh.StagedRecords(r.ws, item.Artifact)
		evidenceID := r.verifier(spec.Original, item.Artifact)
		if err != nil || listed != nil || evidenceID == "" {
			return nil, fail
		}
		claim := intake.Claim{Digest: staged.Digest, Verifier: intake.Actor{ID: replayVerifier, Kind: intake.Replay}, Evidence: evidenceID}
		for _, record := range records {
			claim.Confirmed = append(claim.Confirmed, intake.Confirmation{Key: record.Key, Locator: record.Locator, Amount: record.Amount, Currency: record.Currency, Digest: record.Digest})
		}
		if fresh.Verify(r.ws, item.Artifact, claim) != nil {
			return nil, fail
		}
	}
	if state, _, err := fresh.Seal(r.ws, item.Artifact); err != nil || state != intake.Sealed {
		return nil, fail
	}
	return withDigests(decoded.Rows, decoded.Records), nil
}

func withDigests(rows []normalize.Row, records []intake.Record) []normalize.Row {
	digests := make(map[string]string, len(records))
	for _, record := range records {
		digests[record.Key] = record.Digest
	}
	out := make([]normalize.Row, len(rows))
	for index, row := range rows {
		row.Digest = digests[row.Key.Key]
		out[index] = row
	}
	return out
}

func (r *replay) renormalize(manifest uint64, rows []normalize.Row, plan Plan) ([]normalize.OutRow, *Reproduction, error) {
	limits := r.p.config.Normalize
	fresh, err := normalize.NewRegistry(limits, r.profile, r.p.config.Clock)
	if err != nil {
		return nil, nil, err
	}
	if err := fresh.UseInputs(r.inputs); err != nil {
		return nil, nil, err
	}
	if err := fresh.DeclareTarget(r.p.config.Target); err != nil {
		return nil, nil, err
	}
	key := r.mapping.Key
	mappingDiffers := differs(StepMapping, "", Digest(r.coded), "")
	declare := fresh.DeclareRecordedMapping
	for _, entry := range r.mapping.Entries {
		if entry.Meaning != "" || entry.Unit != "" || entry.Sign != "" || entry.SourceRef != "" {
			declare = fresh.DeclareMapping
		}
	}
	if _, err := declare(key, 0, r.mapping.Entries); err != nil {
		return nil, mappingDiffers, nil
	}
	latest, err := fresh.Latest(key)
	if err != nil {
		return nil, nil, err
	}
	number := latest.Number
	latest.Number, latest.At = r.mapping.Number, r.mapping.At
	again, err := EncodeMapping(latest)
	if err != nil || !bytes.Equal(again, r.coded) {
		mappingDiffers.Got = Digest(again)
		return nil, mappingDiffers, nil
	}
	rowsDiffer := differs(StepRows, "", "", "")
	if _, err := fresh.ProposeAdoption(r.ws, key, number, replayProposer); err != nil {
		return nil, nil, err
	}
	if _, err := fresh.ApproveAdoption(r.ws, key, number, replayApprover, func(string) bool { return true }); err != nil {
		return nil, nil, err
	}
	chunks := (len(rows) + plan.ChunkRows - 1) / plan.ChunkRows
	spec := normalize.RunSpec{WorkspaceID: r.ws, ID: replayRun, Mapping: key, Revision: number, Chunks: chunks, Rows: len(rows), Window: plan.Window, Expected: plan.Expected,
		Input: normalize.Input{Scope: r.view.Subject.Scope, Period: r.view.Subject.Period, Manifest: manifest}}
	if _, err := fresh.Open(spec); err != nil {
		return nil, rowsDiffer, nil
	}
	for chunk := 1; chunk <= chunks; chunk++ {
		end := chunk * plan.ChunkRows
		if end > len(rows) {
			end = len(rows)
		}
		if _, err := fresh.Check(r.ws, replayRun, chunk, rows[(chunk-1)*plan.ChunkRows:end]); err != nil {
			return nil, rowsDiffer, nil
		}
	}
	if state, _, err := fresh.Close(r.ws, replayRun); err != nil || state != normalize.Closed {
		return nil, rowsDiffer, nil
	}
	var out []normalize.OutRow
	for {
		page, err := fresh.Rows(r.ws, replayRun, len(out), limits.Page)
		if err != nil {
			return nil, nil, err
		}
		if len(page.Rows) == 0 {
			return out, nil, nil
		}
		out = append(out, page.Rows...)
	}
}

func replayTotals(sums map[string]string) map[string]string {
	if len(sums) == 0 {
		return map[string]string{"XXX": "0"}
	}
	out := make(map[string]string, len(sums))
	for currency, sum := range sums {
		out[currency] = sum
	}
	return out
}
