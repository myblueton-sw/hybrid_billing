package server

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/retention"
)

const chargeEnvelopeSchema = "hb_charge_candidate_v7"

var errSealDigest = errors.New("a preserved evidence item does not match the digest it must equal")

type sealRequest struct {
	workspace  string
	request    string
	evidence   financialEvidence
	correction evidence.CorrectionReason
	reconciled []evidence.Item
}

type sealed struct {
	spec    evidence.BundleSpec
	subject map[string]string
	linked  evidencelink.Outcome
	ordered bool
}

type decisionError struct{ err error }

func (e decisionError) Error() string { return e.err.Error() }

func (e decisionError) Unwrap() error { return e.err }

func bundleID(workspace, request string) string {
	return "cb-" + preservationKey("hb_charge_bundle_v1", workspace, request)
}

func (p *preservation) storedDigest(view evidence.ArtifactView) (string, error) {
	data, err := p.bytesOf(view)
	if err != nil {
		return "", err
	}
	return evidencelink.Digest(data), nil
}

func (p *preservation) sources(workspace, run string) ([]evidence.Item, bool, error) {
	held := p.charges.sources[[2]string{workspace, run}]
	if held == nil || !held.Complete {
		return nil, false, errCandidateInvalid
	}
	var packet sourcePacket
	if err := json.Unmarshal(held.Packet, &packet); err != nil {
		return nil, false, err
	}
	prepared, err := p.charges.prepareSource(packet)
	if err != nil {
		return nil, false, err
	}
	if prepared.print != held.Print || packet.Run.WorkspaceID != workspace || packet.Run.ID != run {
		return nil, false, errCandidateConflict
	}
	var items []evidence.Item
	var ids []string
	for index, spec := range prepared.specs {
		view, err := p.keep(workspace, preservedItem{ID: spec.ID, Kind: evidence.SourceOriginal, Version: sourceVersion(spec.Revision), Body: prepared.bodies[index]})
		if err != nil {
			return nil, false, err
		}
		stored, err := p.storedDigest(view)
		if err != nil {
			return nil, false, err
		}
		taken, err := p.charges.intake.Artifact(workspace, spec.ID)
		if err != nil {
			return nil, false, err
		}
		if stored != taken.Spec.Bytes || stored != spec.Bytes {
			return nil, false, errSealDigest
		}
		items = append(items, evidence.Item{Role: evidence.SourceOriginal, Artifact: spec.ID})
		ids = append(ids, spec.ID)
	}
	return items, slices.IsSorted(ids), nil
}

func (p *preservation) prepareSeal(r sealRequest) (sealed, error) {
	ws, e := r.workspace, r.evidence
	var labelled struct{ Schema string }
	if err := json.Unmarshal(e.Envelope, &labelled); err != nil || !p.charges.candidates.sealable(labelled.Schema, e.Input, e.Envelope) {
		return sealed{}, commands.Fail(commands.EvidenceStale)
	}
	origin := e.Input.Normalized
	run, err := p.charges.normal.Run(ws, origin.Run)
	if err != nil {
		return sealed{}, err
	}
	items, ordered, err := p.runSources(ws, origin.Run, run)
	if err != nil {
		return sealed{}, err
	}
	subject := intake.Subject{WorkspaceID: ws, Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	manifest, err := p.keepManifestItem(subject, run.Spec.Input.Manifest)
	if err != nil {
		return sealed{}, err
	}
	revision, err := p.charges.normal.Revision(run.Spec.Mapping, run.Spec.Revision)
	if err != nil {
		return sealed{}, err
	}
	mapping, err := evidencelink.EncodeMapping(revision)
	if err != nil {
		return sealed{}, err
	}
	profile, err := evidencelink.EncodeProfile(e.Input.Profile)
	if err != nil {
		return sealed{}, err
	}
	if decoded, err := evidencelink.DecodeProfile(profile); err != nil || !reflect.DeepEqual(decoded, e.Input.Profile) {
		return sealed{}, errSealDigest
	}
	kept := []preservedItem{
		{ID: contentID("mp-", mapping), Kind: evidence.Mapping, Version: evidencelink.MappingSchema, Marker: evidence.ProducerEncoding, Body: mapping},
		{ID: contentID("dp-", profile), Kind: evidence.Policy, Version: evidencelink.ProfileSchema, Marker: evidence.ProducerEncoding, Body: profile},
		{ID: contentID("si-", e.Wrappers["input"]), Kind: evidence.InputManifest, Version: evidenceSchemaName, Marker: evidence.SubjectWrapper, Body: e.Wrappers["input"]},
		{ID: contentID("sm-", e.Wrappers["mapping"]), Kind: evidence.Mapping, Version: evidenceSchemaName, Marker: evidence.SubjectWrapper, Body: e.Wrappers["mapping"]},
		{ID: contentID("sr-", e.Wrappers["rule"]), Kind: evidence.Policy, Version: evidenceSchemaName, Marker: evidence.SubjectWrapper, Body: e.Wrappers["rule"]},
		{ID: contentID("sa-", e.Wrappers["attribution"]), Kind: evidence.Attribution, Version: evidenceSchemaName, Body: e.Wrappers["attribution"]},
		{ID: contentID("en-", p.engine), Kind: evidence.Engine, Version: p.rater.version, Body: p.engine},
		{ID: contentID("rs-", e.Envelope), Kind: evidence.Result, Version: labelled.Schema, Body: e.Envelope},
	}
	out := sealed{subject: map[string]string{"input": kept[2].ID, "mapping": kept[3].ID, "rule": kept[4].ID, "attribution": kept[5].ID, "result": kept[7].ID}, ordered: ordered}
	views := map[string]evidence.ArtifactView{manifest.Spec.ID: manifest}
	items = append(items, evidence.Item{Role: evidence.InputManifest, Artifact: manifest.Spec.ID})
	for _, item := range kept {
		view, err := p.keep(ws, item)
		if err != nil {
			return sealed{}, err
		}
		views[item.ID] = view
		items = append(items, evidence.Item{Role: item.Kind, Artifact: item.ID})
	}
	for kind, digest := range e.Subject.Digests {
		id, known := out.subject[kind]
		if !known {
			return sealed{}, errSealDigest
		}
		stored, err := p.storedDigest(views[id])
		if err != nil {
			return sealed{}, err
		}
		if stored != digest {
			return sealed{}, errSealDigest
		}
	}
	policy, err := p.retention.Policy(retention.ClassFinal)
	if err != nil {
		return sealed{}, commands.Fail(commands.PrerequisiteFailed)
	}
	items = append(items, r.reconciled...)
	target := "ft-" + e.Target
	spec := evidence.BundleSpec{WorkspaceID: ws, ID: bundleID(ws, r.request), Customer: e.Input.Customer, Period: origin.Binding.Period, Target: target,
		RetainUntil: p.clock().AddDate(0, 0, policy.Policy.Period), Items: items}
	if r.correction != "" {
		current, err := p.registry.Current(ws, target)
		if err != nil {
			return sealed{}, commands.Fail(commands.PrerequisiteFailed)
		}
		spec.Supersedes, spec.Correction = current, r.correction
	}
	out.linked, err = p.linker.Verify(evidencelink.Request{Bundle: spec, Run: origin.Run})
	if err != nil {
		return sealed{}, err
	}
	if out.linked.Reproducible && ordered && run.Spec.Mapping.SourceVersion != focusExport {
		spec.Linked = out.linked.Proof
	}
	out.spec = spec
	return out, nil
}

func (p *preservation) sealedResult(workspace, request string, envelope []byte) (string, error) {
	id, label := bundleID(workspace, request), ""
	for after := 0; ; after += preservationPage {
		page, err := p.registry.Items(workspace, id, after, preservationPage)
		if err != nil {
			return "", err
		}
		for _, item := range page {
			if item.Role != evidence.Result {
				continue
			}
			view, err := p.registry.Artifact(workspace, item.Artifact)
			if err != nil || label != "" || item.Artifact != contentID("rs-", envelope) {
				return "", errSealDigest
			}
			label = view.Spec.Version
		}
		if len(page) < preservationPage {
			break
		}
	}
	if label == "" {
		return "", errSealDigest
	}
	return label, nil
}

func (p *preservation) seal(spec evidence.BundleSpec, decide func() error) (evidence.Confirmation, error) {
	tx, err := p.registry.Begin(spec.WorkspaceID)
	if err != nil {
		return evidence.Confirmation{}, err
	}
	defer tx.Abort()
	out, err := tx.Check(spec)
	if err != nil {
		return out, err
	}
	p.stage("checked")
	if err := decide(); err != nil {
		return evidence.Confirmation{}, decisionError{err}
	}
	p.stage("decided")
	out, err = tx.Commit()
	if err != nil {
		return out, err
	}
	p.referBundle(spec)
	return out, nil
}

func sealFailure(err error) error {
	var failure *commands.Failure
	switch {
	case errors.As(err, &failure):
		return err
	case errors.Is(err, errSealDigest), errors.Is(err, errPreservationConflict), errors.Is(err, errCandidateConflict), errors.Is(err, errCandidateInvalid):
		return commands.Fail(commands.EvidenceStale)
	case errors.Is(err, evidence.ErrRejected), errors.Is(err, evidence.ErrLimit), errors.Is(err, evidencestore.ErrLimit), errors.Is(err, retention.ErrLimit), errors.Is(err, evidence.ErrInvalid):
		return commands.Fail(commands.PrerequisiteFailed)
	}
	return commands.Fail(commands.DependencyUnavailable)
}
