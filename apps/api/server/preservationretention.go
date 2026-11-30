package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/retention"
)

func (p *preservation) register(id, class, tenant string) error {
	if _, err := p.retention.Artifact(id); err == nil {
		return nil
	} else if !errors.Is(err, retention.ErrNotFound) {
		return err
	}
	return p.retention.Register(retention.Artifact{ID: id, Class: class, Tenants: []string{tenant}, Anchor: p.clock(), Stores: []string{preservationStore}}, p.actor())
}

func (p *preservation) retain(workspace string, spec evidence.ArtifactSpec) error {
	ref := evidence.RetentionArtifact(workspace, spec.ID, spec.Kind)
	return p.register(ref.ID, ref.Class, ref.Tenant)
}

func preservationKey(fields ...string) string {
	h := sha256.New()
	for _, field := range fields {
		h.Write([]byte(strconv.Itoa(len(field)) + ":" + field))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func bundleRetentionID(workspace, bundle string) string {
	return "evidence-bundle:" + preservationKey("hb_evidence_bundle_retention_v1", workspace, bundle)
}

func (p *preservation) retainBundle(workspace, bundle string, items []evidence.Item) error {
	from := bundleRetentionID(workspace, bundle)
	if err := p.register(from, retention.ClassFinal, workspace); err != nil {
		return err
	}
	for _, item := range items {
		to := evidence.RetentionArtifact(workspace, item.Artifact, item.Role).ID
		if err := p.retention.Refer(retention.Reference{From: from, To: to, Kind: retention.Requires}, p.actor()); err != nil {
			return err
		}
	}
	return nil
}

func (p *preservation) referBundle(spec evidence.BundleSpec) {
	if err := p.retainBundle(spec.WorkspaceID, spec.ID, spec.Items); err != nil {
		p.mu.Lock()
		p.unreferred = append(p.unreferred, spec)
		p.mu.Unlock()
	}
}

func (p *preservation) referPending() {
	p.mu.Lock()
	pending := p.unreferred
	p.unreferred = nil
	p.mu.Unlock()
	for _, spec := range pending {
		p.referBundle(spec)
	}
}

func (p *preservation) purge(workspace, bundle string, reason evidence.PurgeReason) error {
	p.holds.Lock()
	defer p.holds.Unlock()
	return p.registry.Purge(workspace, bundle, reason)
}

func (p *preservation) deleteArtifact(workspace, id string, reason evidence.DeleteReason) (evidence.Deletion, error) {
	p.holds.Lock()
	defer p.holds.Unlock()
	view, err := p.registry.Artifact(workspace, id)
	if err != nil {
		return evidence.Deletion{}, err
	}
	held, err := p.p04(evidence.RetentionArtifact(workspace, id, view.Spec.Kind))
	switch {
	case err != nil:
		return evidence.Deletion{}, evidence.Refusal{Code: evidence.HoldUnknown}
	case held:
		return evidence.Deletion{}, evidence.Refusal{Code: evidence.UnderHold}
	}
	deletion, err := p.registry.DeleteArtifact(workspace, id, reason)
	if err != nil {
		return deletion, err
	}
	receipts := map[string]string{}
	for _, instance := range view.Instances {
		if instance.Custody.Kind == evidence.Product {
			receipts[instance.Custody.Location] = instance.Custody.Receipt
		}
	}
	for _, token := range deletion.Tokens {
		err := p.store.Remove(workspace, evidencestore.Receipt{Location: token.Location, Receipt: receipts[token.Location]}, token)
		if err != nil {
			return deletion, err
		}
	}
	return deletion, nil
}

func (p *preservation) placeHold(spec evidence.HoldSpec) (evidence.Holding, error) {
	holding, err := p.registry.PlaceHold(spec)
	if err != nil {
		return holding, err
	}
	for _, id := range holding.CopyNeeded {
		if p.copyRemote(spec.WorkspaceID, id) != nil {
			if _, err := p.registry.RecordCopyFailure(spec.WorkspaceID, spec.ID, id); err != nil {
				return holding, err
			}
		}
	}
	return holding, nil
}

func (p *preservation) copyRemote(workspace, id string) error {
	view, err := p.registry.Artifact(workspace, id)
	if err != nil {
		return err
	}
	for _, instance := range view.Instances {
		if instance.Lost || instance.Custody.Kind != evidence.Remote || instance.Custody.Evidence == "" {
			continue
		}
		verified, err := p.verifier.Lookup(workspace, instance.Custody.Evidence)
		if err != nil || verified.Withdrawn {
			continue
		}
		p.mu.Lock()
		remote := p.remotes[verified.Store]
		p.mu.Unlock()
		if remote == nil {
			continue
		}
		receipt, err := p.store.Import(remote, workspace, id, view.Spec.Digest, instance.Custody.Location)
		if err != nil {
			return err
		}
		_, err = p.registry.AddCustody(workspace, id, evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt})
		return err
	}
	return errPreservationUnavailable
}

func (s *Server) holdingP04(run func() error) error {
	if s.preserve == nil {
		return run()
	}
	s.preserve.holds.Lock()
	defer s.preserve.holds.Unlock()
	return run()
}
