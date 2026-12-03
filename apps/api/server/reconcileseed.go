package server

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const (
	sampleReconcilePeriod   = "2026-10"
	sampleReconcileAccount  = "sample-acct-01"
	sampleReconcileAccount2 = "sample-acct-02"
)

type reconcileSeed struct {
	s        *Server
	r        *reconcile.Registry
	p        *normalizedCharges
	issuer   string
	numbers  map[string]uint64
	internal map[string]string
}

func seedDigest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func seedDocumentRecord(document, key, amount, entry string) intake.Record {
	return intake.Record{Key: key, Digest: seedDigest(document + ":" + key + ":" + amount)[:32], Amount: amount, Currency: "USD", Locator: "page1:" + key, Entry: entry}
}

func (s *Server) seedReconcileSample(now time.Time) error {
	if !s.cfg.ReconcileSample || s.reconciliation == nil || s.chargeProducer == nil {
		return nil
	}
	if ids, err := s.reconciliation.RunIDs(s.Workspace()); err != nil || len(ids) > 0 {
		return err
	}
	if _, err := s.chargeProducer.intake.Artifact(s.Workspace(), "sample-recon-doc-ready"); err == nil {
		return nil
	}
	contract, err := s.orgs.ContractRevision(s.Workspace(), "sample-contract-01", 2)
	if err != nil {
		return err
	}
	seed := reconcileSeed{s: s, r: s.reconciliation, p: s.chargeProducer, issuer: contract.ProviderRef, numbers: map[string]uint64{}, internal: map[string]string{}}
	if err := seed.secondScope(now); err != nil {
		return err
	}
	for _, account := range []string{sampleReconcileAccount, sampleReconcileAccount2} {
		if err := seed.internalSum(account); err != nil {
			return err
		}
	}
	steps := []func() error{
		func() error {
			return seed.document(sampleReconcileAccount, "sample-recon-doc-ready", "SYN-RECON-READY", 1, seedDocumentRecord("SYN-RECON-READY", "tax", "1.50", intake.EntryLine))
		},
		func() error {
			return seed.closedAndChecked(sampleReconcileAccount, "sample-recon-ready", "SYN-RECON-READY", 1, "tax", "1.50")
		},
		func() error {
			return seed.document(sampleReconcileAccount, "sample-recon-doc-gap", "SYN-RECON-GAP", 1, seedDocumentRecord("SYN-RECON-GAP", "support", "2.00", intake.EntryLine))
		},
		func() error {
			return seed.closedUnexplained(sampleReconcileAccount, "sample-recon-gap", "SYN-RECON-GAP", 1)
		},
		func() error {
			return seed.document(sampleReconcileAccount, "sample-recon-doc-old", "SYN-RECON-REVISED", 1, seedDocumentRecord("SYN-RECON-REVISED", "tax", "0.75", intake.EntryLine))
		},
		func() error {
			return seed.closedAndChecked(sampleReconcileAccount, "sample-recon-superseded", "SYN-RECON-REVISED", 1, "tax", "0.75")
		},
		func() error {
			return seed.document(sampleReconcileAccount, "sample-recon-doc-new", "SYN-RECON-REVISED", 2, seedDocumentRecord("SYN-RECON-REVISED", "tax", "0.80", intake.EntryLine))
		},
		func() error { return seed.open(sampleReconcileAccount, "sample-recon-open", "SYN-RECON-REVISED", 2) },
		func() error {
			return seed.document(sampleReconcileAccount2, "sample-recon-doc-held", "SYN-RECON-HELD", 1, seedDocumentRecord("SYN-RECON-HELD", "tax", "0.50", intake.EntryLine))
		},
		func() error {
			return seed.closedAndChecked(sampleReconcileAccount2, "sample-recon-temporary", "SYN-RECON-HELD", 1, "tax", "0.50")
		},
		func() error { return seed.p.intake.MarkUnavailable(s.Workspace(), "sample-recon-doc-held") },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

func (seed *reconcileSeed) secondScope(now time.Time) error {
	p, ws := seed.p, seed.s.Workspace()
	key := normalize.MappingKey{Provider: seed.issuer, SourceVersion: syntheticSources, Target: p.target.ID}
	from := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	row := normalize.Row{Key: normalize.RowKey{Kind: normalize.EventKeys, Key: "sample-recon-line-c"}, Cells: map[string]normalize.Cell{
		"billed": {Text: "8.00"}, "currency": {Text: "USD"}, "start": {Text: from.Format(time.RFC3339)}, "end": {Text: to.Format(time.RFC3339)}, "class": {Text: "compute"}, "service": {Text: "virtual-machine"},
	}}
	_, err := p.assembleSourceLocked(sourcePacket{Mode: "synthetic", CostField: "billed", CurrencyField: "currency", Run: normalize.RunSpec{WorkspaceID: ws, ID: "sample-recon-cost-02", Mapping: key, Revision: 1,
		Input: normalize.Input{Scope: sampleReconcileAccount2, Period: sampleReconcilePeriod}, Window: &normalize.Window{From: from, To: to}, Expected: map[string]map[string]string{"billed": {"USD": "8.00"}}},
		Artifacts: []sourceArtifact{{ID: "sample-recon-source-02", Document: "sample-recon-cost-document", Revision: 1, Kind: intake.EventKeys, Sums: map[string]string{"USD": "8.00"}, Rows: []normalize.Row{row}}}})
	return err
}

func (seed *reconcileSeed) internalSum(account string) error {
	scope := reconcile.CountedScope{Provider: seed.issuer, Account: account, Period: sampleReconcilePeriod, Currency: "USD"}
	rows, err := reconcileCounted{p: seed.p}.Rows(seed.s.Workspace(), scope, 100000)
	if err != nil {
		return err
	}
	var amounts []string
	for _, row := range rows.Rows {
		amounts = append(amounts, row.Amount)
	}
	sum, ok := reconcile.SumAmounts(seed.p.sourceProfile, amounts)
	if !ok {
		return errors.New("reconcile seed: internal sum")
	}
	seed.internal[account] = sum
	return nil
}

func (seed *reconcileSeed) document(account, id, document string, revision uint64, extra ...intake.Record) error {
	ws := seed.s.Workspace()
	subject := intake.Subject{WorkspaceID: ws, Provider: seed.issuer, Scope: account, Period: sampleReconcilePeriod, Purpose: intake.PurposeDocument}
	amounts := []string{seed.internal[account]}
	for _, record := range extra {
		amounts = append(amounts, record.Amount)
	}
	total, ok := reconcile.SumAmounts(seed.p.sourceProfile, amounts)
	if !ok {
		return errors.New("reconcile seed: document total")
	}
	records := append([]intake.Record{seedDocumentRecord(document, "total", total, intake.EntryTotal), seedDocumentRecord(document, "usage", seed.internal[account], intake.EntryLine)}, extra...)
	all := []string{}
	for _, record := range records {
		all = append(all, record.Amount)
	}
	rows, ok := reconcile.SumAmounts(seed.p.sourceProfile, all)
	if !ok {
		return errors.New("reconcile seed: record sum")
	}
	spec := intake.Spec{ID: id, Subject: subject, Document: document, Kind: intake.LocatorKeys, Revision: revision, Bytes: seedDigest(id), Role: intake.Original, Holds: intake.Rows,
		Chunks: 1, Rows: len(records), Sums: map[string]string{"USD": rows}, Totals: intake.CallerComputed, Size: 100, Expanded: 200, Location: "synthetic-memory",
		Scan: intake.Passed, Syntax: intake.Passed, Bodies: intake.Passed, Sender: seed.issuer, Recipient: account, OriginalNumber: document,
		StatedTotals: map[string]string{"USD": total}, Uploader: intake.Actor{ID: SampleAdmin3, Kind: intake.Human}}
	if _, _, err := seed.p.intake.Register(spec); err != nil {
		return err
	}
	if _, err := seed.p.intake.Stage(ws, id, 1, records); err != nil {
		return err
	}
	if state, gaps, err := seed.p.intake.Seal(ws, id); err != nil || state != intake.Sealed {
		return errors.Join(fmt.Errorf("reconcile seed: seal %s %s %v", id, state, gaps), err)
	}
	published, err := seed.p.intake.Publish(subject, seed.numbers[account])
	if err != nil {
		return err
	}
	seed.numbers[account] = published.Number
	return nil
}

func (seed *reconcileSeed) open(account, run, document string, revision int) error {
	ws := seed.s.Workspace()
	spec := reconcile.RunSpec{WorkspaceID: ws, ID: run, Basis: reconcile.ProviderDocument, Issuer: seed.issuer, Account: account, Document: document,
		Revision: revision, Currency: "USD", Input: reconcileInput, Parts: 1, Rounding: "0"}
	if _, err := seed.r.OpenDocument(spec, sampleReconcilePeriod); err != nil {
		return err
	}
	_, err := seed.r.ComputeInternal(ws, run)
	return err
}

func (seed *reconcileSeed) closedUnexplained(account, run, document string, revision int) error {
	if err := seed.open(account, run, document, revision); err != nil {
		return err
	}
	_, _, err := seed.r.Close(seed.s.Workspace(), run)
	return err
}

func (seed *reconcileSeed) closedAndChecked(account, run, document string, revision int, item, amount string) error {
	ws := seed.s.Workspace()
	if err := seed.open(account, run, document, revision); err != nil {
		return err
	}
	line := reconcile.Line{ID: run + "-line-1", Category: reconcile.Tax, Amount: amount, Currency: "USD", ItemType: reconcile.DocumentLine, Item: item, Evidence: "synthetic:" + document + ":" + item}
	if _, err := seed.r.Explain(ws, run, line); err != nil {
		return err
	}
	if _, _, err := seed.r.Close(ws, run); err != nil {
		return err
	}
	_, err := seed.r.CheckLine(ws, run, line.ID)
	return err
}
