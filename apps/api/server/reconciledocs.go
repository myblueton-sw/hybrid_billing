package server

import (
	"slices"
	"sync"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const onPremisesContract = "on_premises"

type reconcileDocuments struct {
	s    *Server
	memo *documentMemo
}

type memoKey struct {
	subject  intake.Subject
	number   uint64
	content  string
	document string
}

type documentMemo struct {
	mu      sync.Mutex
	key     memoKey
	held    bool
	records []intake.ManifestRecord
	scans   int
}

func (m *documentMemo) find(key memoKey) ([]intake.ManifestRecord, bool) {
	if m == nil {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.held || m.key != key {
		return nil, false
	}
	return slices.Clone(m.records), true
}

func (m *documentMemo) keep(key memoKey, records []intake.ManifestRecord) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.key, m.held, m.records = key, true, slices.Clone(records)
	m.scans++
}

func (d reconcileDocuments) OnPremises(issuer string) bool {
	if d.s.connectors == nil {
		return true
	}
	profiles, err := d.s.connectors.Profiles()
	if err != nil {
		return true
	}
	for _, profile := range profiles {
		if profile.Provider == issuer && slices.Contains(profile.Contracts, onPremisesContract) {
			return true
		}
	}
	return false
}

func (d reconcileDocuments) records(at intake.Subject, view intake.ManifestView, document string) ([]intake.ManifestRecord, error) {
	number := view.Number
	key := memoKey{subject: at, number: number, content: view.Content, document: document}
	if found, ok := d.memo.find(key); ok {
		return found, nil
	}
	p := d.s.chargeProducer
	var out []intake.ManifestRecord
	for after := 0; ; {
		page, err := p.intake.Records(at, number, after, p.inputLimits.Page)
		if err != nil {
			return nil, reconcile.ErrInputsUnavailable
		}
		for _, record := range page {
			if record.Document == document {
				out = append(out, record)
			}
		}
		if len(page) < p.inputLimits.Page {
			d.memo.keep(key, out)
			return out, nil
		}
		after += len(page)
	}
}

func (d reconcileDocuments) tooLarge(view intake.ManifestView) bool {
	return view.Records > d.s.cfg.Access.ReconcileSyncRows
}

func (d reconcileDocuments) Total(workspace string, ref reconcile.DocumentRef) (reconcile.DocumentTotal, error) {
	p := d.s.chargeProducer
	if p == nil {
		return reconcile.DocumentTotal{}, reconcile.ErrInputsUnavailable
	}
	at := intake.Subject{WorkspaceID: workspace, Provider: ref.Issuer, Scope: ref.Account, Period: ref.Period, Purpose: intake.PurposeDocument}
	status, err := p.intake.Status(at)
	switch {
	case err != nil || status.Latest == 0:
		return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
	case status.OriginalsUnavailable:
		return reconcile.DocumentTotal{}, reconcile.ErrInputsUnavailable
	}
	view, err := p.intake.Manifest(at, status.Latest)
	if err != nil || view.OriginalsUnavailable {
		return reconcile.DocumentTotal{}, reconcile.ErrInputsUnavailable
	}
	if d.tooLarge(view) {
		return reconcile.DocumentTotal{}, reconcile.ErrSyncRows
	}
	records, err := d.records(at, view, ref.Document)
	if err != nil {
		return reconcile.DocumentTotal{}, err
	}
	if len(records) == 0 {
		return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
	}
	artifact := records[0].Artifact
	var totals, lines []string
	for _, record := range records {
		if record.Entry != intake.EntryTotal && record.Entry != intake.EntryLine {
			return reconcile.DocumentTotal{}, reconcile.ErrMixedPurpose
		}
		if record.Artifact != artifact {
			return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
		}
		if record.Currency != ref.Currency {
			continue
		}
		if record.Entry == intake.EntryTotal {
			totals = append(totals, record.Amount)
		} else {
			lines = append(lines, record.Amount)
		}
	}
	if len(totals) != 1 {
		return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
	}
	held, err := p.intake.Artifact(workspace, artifact)
	if err != nil || held.Unavailable {
		return reconcile.DocumentTotal{}, reconcile.ErrInputsUnavailable
	}
	profile, known := p.profileNamed(held.Spec.Profile)
	total, parsed := reconcile.SumAmounts(profile, totals)
	sum, summed := reconcile.SumAmounts(profile, lines)
	if !known || !parsed || !summed {
		return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
	}
	if held.Spec.Revision > uint64(ref.Revision) {
		return reconcile.DocumentTotal{}, reconcile.ErrRevisionNewer
	}
	if held.Spec.Revision < uint64(ref.Revision) {
		return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
	}
	stated := held.Spec
	extracted := held.Spec.Role == intake.Derived
	if extracted {
		if held.Verification == nil {
			return reconcile.DocumentTotal{}, reconcile.ErrNotVerified
		}
		original, err := p.intake.Artifact(workspace, held.Spec.Original)
		if err != nil || original.Unavailable {
			return reconcile.DocumentTotal{}, reconcile.ErrInputsUnavailable
		}
		stated = original.Spec
	}
	if stated.Sender != ref.Issuer || stated.Recipient != ref.Account || stated.OriginalNumber != ref.Document {
		return reconcile.DocumentTotal{}, reconcile.ErrMetadataDiffers
	}
	if extracted && len(lines) > 0 && sum != total {
		return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
	}
	if !extracted {
		claimed, known := reconcile.SumAmounts(profile, []string{stated.StatedTotals[ref.Currency]})
		if stated.StatedTotals[ref.Currency] == "" || !known || claimed != total || sum != total {
			return reconcile.DocumentTotal{}, reconcile.ErrTotalNotEligible
		}
	}
	return reconcile.DocumentTotal{Total: total, Manifest: status.Latest, Content: intake.ContentDigest(records), Artifact: artifact, Extracted: extracted, Lines: len(lines)}, nil
}

func (d reconcileDocuments) Line(workspace string, ref reconcile.DocumentRef, key string) (reconcile.DocumentLineRecord, error) {
	p := d.s.chargeProducer
	if p == nil {
		return reconcile.DocumentLineRecord{}, reconcile.ErrInputsUnavailable
	}
	at := intake.Subject{WorkspaceID: workspace, Provider: ref.Issuer, Scope: ref.Account, Period: ref.Period, Purpose: intake.PurposeDocument}
	status, err := p.intake.Status(at)
	switch {
	case err != nil || status.Latest == 0:
		return reconcile.DocumentLineRecord{}, reconcile.ErrLineMissing
	case status.OriginalsUnavailable:
		return reconcile.DocumentLineRecord{}, reconcile.ErrInputsUnavailable
	}
	view, err := p.intake.Manifest(at, status.Latest)
	if err != nil || view.OriginalsUnavailable || d.tooLarge(view) {
		return reconcile.DocumentLineRecord{}, reconcile.ErrInputsUnavailable
	}
	records, err := d.records(at, view, ref.Document)
	if err != nil {
		return reconcile.DocumentLineRecord{}, err
	}
	for _, record := range records {
		if record.Key != key {
			continue
		}
		if record.Entry != intake.EntryLine {
			return reconcile.DocumentLineRecord{}, reconcile.ErrLineMissing
		}
		held, err := p.intake.Artifact(workspace, record.Artifact)
		switch {
		case err != nil || held.Unavailable:
			return reconcile.DocumentLineRecord{}, reconcile.ErrInputsUnavailable
		case held.Spec.Revision > uint64(ref.Revision):
			return reconcile.DocumentLineRecord{}, reconcile.ErrRevisionNewer
		case held.Spec.Revision < uint64(ref.Revision):
			return reconcile.DocumentLineRecord{}, reconcile.ErrLineMissing
		case held.Spec.Role == intake.Derived && held.Verification == nil:
			return reconcile.DocumentLineRecord{}, reconcile.ErrNotVerified
		}
		return reconcile.DocumentLineRecord{Amount: record.Amount, Currency: record.Currency, Digest: record.Digest, Artifact: record.Artifact, Extracted: held.Spec.Role == intake.Derived}, nil
	}
	return reconcile.DocumentLineRecord{}, reconcile.ErrLineMissing
}
