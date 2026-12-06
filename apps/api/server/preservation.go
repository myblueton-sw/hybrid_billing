package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/retention"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	preservationActor  = "evidence-preservation"
	preservationStore  = "evidence-product"
	evidenceRemoteDir  = "evidence-remote"
	evidenceSchemaName = "hb_financial_evidence_v1"
)

var (
	errPreservationConflict    = errors.New("an evidence artifact is already kept under this identifier with other bytes")
	errPreservationUnavailable = errors.New("no held instance of the evidence artifact could be read")
	errPreservationMode        = errors.New("remote evidence stores are available only under the sample seed")
)

type preservedItem struct {
	ID      string
	Kind    evidence.Kind
	Version string
	Marker  evidence.Marker
	Links   []string
	Body    []byte
}

type preservation struct {
	mu         sync.Mutex
	holds      sync.Mutex
	registry   *evidence.Registry
	store      *evidencestore.Store
	verifier   *evidencestore.Verifier
	retention  *retention.Registry
	charges    *normalizedCharges
	linker     *evidencelink.Linker
	reproducer *evidencelink.Reproducer
	rater      chargeRater
	engine     []byte
	clock      func() time.Time
	data       string
	mode       evidencestore.Mode
	remotes    map[string]*evidencestore.RemoteStore
	every      time.Duration
	swept      time.Time
	stage      func(string)
	p04        func(evidence.RetentionRef) (bool, error)
	unreferred []evidence.BundleSpec
	book       *preservationBook
}

type preservationParts struct {
	settings  AccessSettings
	seed      string
	data      string
	clock     func() time.Time
	retention *retention.Registry
	charges   *normalizedCharges
	isolated  func(string) bool
}

func newPreservation(parts preservationParts) (*preservation, error) {
	if parts.retention == nil || parts.charges == nil || parts.clock == nil || parts.data == "" {
		return nil, errCandidateInvalid
	}
	store, err := evidencestore.New(evidencestore.Config{BudgetMiB: parts.settings.EvidenceStoreMiB})
	if err != nil {
		return nil, err
	}
	verifier, err := evidencestore.NewVerifier(store, evidencestore.VerifierConfig{RecheckHours: parts.settings.EvidenceRecheckHours, Clock: parts.clock})
	if err != nil {
		return nil, err
	}
	rater, engine, err := newChargeRater(parts.charges.sourceChunk)
	if err != nil {
		return nil, err
	}
	rater.candidates = &parts.charges.candidates
	p := &preservation{store: store, verifier: verifier, retention: parts.retention, charges: parts.charges, rater: rater, engine: engine, clock: parts.clock, data: parts.data,
		mode: evidencestore.Operational, remotes: map[string]*evidencestore.RemoteStore{}, every: time.Duration(parts.settings.EvidenceRecheckHours) * time.Hour, stage: func(string) {}, book: newPreservationBook()}
	if parts.seed == SeedSample {
		p.mode = evidencestore.SampleSeed
	}
	config := parts.settings.evidenceConfig()
	p.p04 = p.held
	config.Held = func(ref evidence.RetentionRef) (bool, error) { return p.p04(ref) }
	if p.registry, err = evidence.NewConfiguredRegistry(parts.settings.evidenceLimits(), parts.clock, store, config); err != nil {
		return nil, err
	}
	if err := store.Bind(p.registry); err != nil {
		return nil, err
	}
	page := parts.charges.page
	if p.linker, err = evidencelink.New(evidencelink.Config{Evidence: p.registry, Intake: parts.charges.intake, Normalize: parts.charges.normal, Bytes: p.bytesOf, Page: page}); err != nil {
		return nil, err
	}
	limits := parts.charges.limits
	p.reproducer, err = evidencelink.NewReproducer(evidencelink.ReproduceConfig{Evidence: p.registry, Bytes: p.bytesOf, Decode: p.decodeSource, Rater: rater, Isolated: parts.isolated, Target: parts.charges.target,
		Intake:    parts.charges.inputLimits,
		Normalize: limits, Clock: parts.clock, Page: page, Manifests: parts.charges.intake})
	if err != nil {
		return nil, err
	}
	parts.charges.keeper = p
	return p, nil
}

func (p *preservation) actor() retention.Actor {
	return retention.Actor{ID: preservationActor, Kind: retention.KindSystem}
}

func (p *preservation) keep(workspace string, item preservedItem) (evidence.ArtifactView, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	digest, size := evidencelink.Digest(item.Body), int64(len(item.Body))
	view, err := p.registry.Artifact(workspace, item.ID)
	switch {
	case err == nil:
		if view.State != evidence.Registered || view.Spec.Kind != item.Kind || view.Spec.Digest != digest || view.Spec.Size != size || view.Spec.Version != item.Version || view.Spec.Marker != item.Marker || !slices.Equal(view.Spec.Links, item.Links) {
			return evidence.ArtifactView{}, errPreservationConflict
		}
		return view, p.retain(workspace, view.Spec)
	case !errors.Is(err, evidence.ErrNotFound):
		return evidence.ArtifactView{}, err
	}
	receipt, err := p.store.Put(workspace, item.ID, digest, size, bytes.NewReader(item.Body))
	if err != nil {
		return evidence.ArtifactView{}, err
	}
	spec := evidence.ArtifactSpec{WorkspaceID: workspace, ID: item.ID, Kind: item.Kind, Version: item.Version, Digest: digest, Size: size, Marker: item.Marker, Links: item.Links,
		Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}
	if _, err := p.registry.Register(spec); err != nil {
		return evidence.ArtifactView{}, err
	}
	if err := p.retain(workspace, spec); err != nil {
		return evidence.ArtifactView{}, err
	}
	return p.registry.Artifact(workspace, item.ID)
}

func sourceVersion(revision uint64) string { return "r" + strconv.FormatUint(revision, 10) }

func (p *preservation) keepSource(spec intake.Spec, body []byte) (string, error) {
	view, err := p.keep(spec.Subject.WorkspaceID, preservedItem{ID: spec.ID, Kind: evidence.SourceOriginal, Version: sourceVersion(spec.Revision), Body: body})
	if err != nil {
		return "", err
	}
	return view.Spec.Digest, nil
}

func (p *preservation) manifestBytes(subject intake.Subject, number uint64) ([]byte, error) {
	view, err := p.charges.intake.Manifest(subject, number)
	if err != nil {
		return nil, err
	}
	var records []intake.ManifestRecord
	for {
		page, err := p.charges.intake.Records(subject, number, len(records), p.charges.page)
		if err != nil {
			return nil, err
		}
		if len(page) == 0 {
			break
		}
		records = append(records, page...)
	}
	return evidencelink.EncodeManifest(view, records)
}

func contentID(prefix string, body []byte) string { return prefix + evidencelink.Digest(body) }

func (p *preservation) keepManifest(subject intake.Subject, number uint64) error {
	_, err := p.keepManifestItem(subject, number)
	return err
}

func (p *preservation) keepManifestItem(subject intake.Subject, number uint64) (evidence.ArtifactView, error) {
	data, err := p.manifestBytes(subject, number)
	if err != nil {
		return evidence.ArtifactView{}, err
	}
	return p.keep(subject.WorkspaceID, preservedItem{ID: contentID("im-", data), Kind: evidence.InputManifest, Version: evidencelink.ManifestSchema, Marker: evidence.ProducerEncoding, Body: data})
}

func (p *preservation) bytesOf(view evidence.ArtifactView) ([]byte, error) {
	spec := view.Spec
	for _, held := range view.Instances {
		if held.Lost || held.Custody.Kind != evidence.Product {
			continue
		}
		if data, err := p.store.Get(spec.WorkspaceID, spec.ID, spec.Digest, held.Custody.Location); err == nil {
			return data, nil
		}
	}
	for _, held := range view.Instances {
		if held.Lost || held.Custody.Kind != evidence.Remote || held.Custody.Evidence == "" {
			continue
		}
		verified, err := p.verifier.Lookup(spec.WorkspaceID, held.Custody.Evidence)
		if err != nil || verified.Withdrawn {
			continue
		}
		p.mu.Lock()
		remote := p.remotes[verified.Store]
		p.mu.Unlock()
		if remote == nil {
			continue
		}
		if data, _, err := remote.Read(spec.WorkspaceID, spec.ID, spec.Digest, held.Custody.Location); err == nil {
			return data, nil
		}
	}
	return nil, errPreservationUnavailable
}

func (p *preservation) held(ref evidence.RetentionRef) (bool, error) {
	var holds []evidence.ExternalHold
	for _, h := range p.retention.HoldsCovering(ref.Class) {
		holds = append(holds, evidence.ExternalHold{ID: h.Hold.ID, Released: h.Released, Artifacts: h.Hold.Artifacts, Tenants: h.Hold.Tenants, Classes: h.Hold.Classes})
	}
	if len(evidence.Covering(ref, holds)) > 0 {
		return true, nil
	}
	standing, err := p.retention.Standing(ref.ID)
	switch {
	case errors.Is(err, retention.ErrNotFound):
		return false, nil
	case err != nil:
		return false, err
	}
	return standing.Held, nil
}

func remoteRoot(data, name string) (string, error) {
	if !validRequestID(name) || name == "." || name == ".." || !filepath.IsAbs(data) || filepath.Clean(data) != data {
		return "", errCandidateInvalid
	}
	root := filepath.Join(data, evidenceRemoteDir, name)
	if filepath.Dir(filepath.Dir(root)) != data || filepath.Base(root) != name {
		return "", errCandidateInvalid
	}
	return root, nil
}

func (p *preservation) openRemote(kind evidencestore.RemoteKind, name string) (*evidencestore.RemoteStore, error) {
	if p.mode != evidencestore.SampleSeed {
		return nil, errPreservationMode
	}
	config := evidencestore.RemoteConfig{Kind: kind, Name: name, Mode: p.mode}
	if kind == evidencestore.LocalFS {
		data, err := filepath.Abs(p.data)
		if err != nil {
			return nil, err
		}
		if err := checkData(data); err != nil {
			return nil, err
		}
		root, err := remoteRoot(data, name)
		if err != nil {
			return nil, err
		}
		if err := checkData(filepath.Dir(root)); err != nil {
			return nil, err
		}
		config.Root = root
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if held := p.remotes[name]; held != nil {
		if held.Describe().Kind != kind {
			return nil, errPreservationConflict
		}
		return held, nil
	}
	remote, err := p.store.OpenRemote(config)
	if err != nil {
		return nil, err
	}
	p.remotes[name] = remote
	return remote, nil
}

func (p *preservation) maintain() {
	p.referPending()
	p.verifier.Recheck()
	if now := p.clock(); p.swept.IsZero() || !now.Before(p.swept.Add(p.every)) {
		p.swept = now
		p.store.Sweep()
	}
	p.registry.Compact()
}

func (p *preservation) decodeSource(view evidence.ArtifactView, data []byte, records []intake.ManifestRecord) (evidencelink.Source, error) {
	var raw []sourceRawRow
	if err := json.Unmarshal(data, &raw); err != nil {
		return evidencelink.Source{}, err
	}
	again, err := json.Marshal(raw)
	version, known := strings.CutPrefix(view.Spec.Version, "r")
	revision, bad := strconv.ParseUint(version, 10, 64)
	if err != nil || !bytes.Equal(again, data) || view.Spec.Kind != evidence.SourceOriginal || !known || bad != nil || revision == 0 || len(raw) == 0 || len(raw) != len(records) {
		return evidencelink.Source{}, errCandidateInvalid
	}
	kind, document := records[0].Kind, records[0].Document
	byKey := make(map[string]intake.ManifestRecord, len(records))
	for _, record := range records {
		if _, twice := byKey[record.Key]; twice || record.Kind != kind || record.Document != document {
			return evidencelink.Source{}, errCandidateInvalid
		}
		byKey[record.Key] = record
	}
	profile, err := p.charges.artifactProfile(view.Spec.WorkspaceID, records)
	if err != nil {
		return evidencelink.Source{}, err
	}
	sums := map[string]decimal.Decimal{}
	out := evidencelink.Source{}
	for _, row := range raw {
		record, named := byKey[row.Key]
		amount, err := decimal.Parse(profile, record.Amount)
		if !named || err != nil {
			return evidencelink.Source{}, errCandidateInvalid
		}
		if held, seen := sums[record.Currency]; seen {
			if amount, err = decimal.Add(profile, held, amount); err != nil {
				return evidencelink.Source{}, err
			}
		}
		sums[record.Currency] = amount
		cells := make(map[string]normalize.Cell, len(row.Cells))
		for _, cell := range row.Cells {
			if _, twice := cells[cell.Name]; twice {
				return evidencelink.Source{}, errCandidateInvalid
			}
			cells[cell.Name] = normalize.Cell{Text: cell.Text, Null: cell.Null}
		}
		out.Records = append(out.Records, intake.Record{Key: record.Key, Digest: record.Digest, Amount: record.Amount, Currency: record.Currency, Locator: record.Locator})
		out.Rows = append(out.Rows, normalize.Row{Key: normalize.RowKey{Kind: normalize.KeyKind(kind), Document: record.Document, Key: record.Key}, Cells: cells})
	}
	if kind == intake.EventKeys {
		document = view.Spec.ID
	}
	declared := make(map[string]string, len(sums))
	for currency, sum := range sums {
		declared[currency] = sum.String()
	}
	out.Spec = intake.Spec{Document: document, Kind: kind, Revision: revision, Holds: intake.Rows, Sums: declared, Totals: intake.SourceStated, Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed}
	return out, nil
}
