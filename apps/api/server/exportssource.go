package server

import (
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/exports"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

type exportSource struct {
	request  exports.Request
	record   exportRequestRecord
	review   string
	total    string
	digest   string
	period   string
	contract string
}

func (s *Server) issueRecorded(workspace, cycle, period, contract, document string) (bool, error) {
	v, err := s.closing.registry.Item(workspace, cycle, contract, closing.StageIssue, time.Time{})
	if err != nil {
		return false, nil
	}
	evidence, done := lastCompletion(v)
	if !done || evidence.Reference != document {
		return false, nil
	}
	covered, err := s.issueCandidates(workspace, cycle, contract, period)
	if err != nil {
		return false, err
	}
	return s.documentCovered(workspace, document, covered), nil
}

func (s *Server) exportDocumentState(workspace string, m *exportMeta, period string) (string, error) {
	a := s.financialIssuance
	if a == nil || s.cfg.Seed != SeedSample || s.closing == nil {
		return exportsDocUnavailable, nil
	}
	if owned, ok := a.drafts[m.document]; !ok || owned.Workspace != workspace {
		return exportsDocUnavailable, nil
	}
	p, err := a.retainedDraft(workspace, m.document)
	if err != nil {
		return exportsDocNotCurrent, nil
	}
	p = a.observeDraft(p)
	if p.Draft.Digest != m.documentDigest || !p.HasReview || p.Review.State != billRunIssuedReview || p.Module != billRunIssuedModule || p.Review.Digest != m.reviewDigest {
		return exportsDocNotCurrent, nil
	}
	recorded, err := s.issueRecorded(workspace, closingCyclePrefix+period, period, m.contract, m.document)
	if err != nil {
		return "", err
	}
	if !recorded {
		return exportsDocNotCurrent, nil
	}
	return exportsDocIssued, nil
}

func exportText(text string) bool {
	if text == "" || len(text) > exportsTextBytes || !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func exportDigits(text string, scale int) bool {
	_, fraction, dotted := strings.Cut(strings.TrimPrefix(text, "-"), ".")
	return !dotted || len(fraction) <= scale
}

func exportDraftLines(rows []financialERPResultRow) []issuance.Line {
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b financialERPResultRow) int { return strings.Compare(a.ID, b.ID) })
	out := []issuance.Line{}
	for _, row := range sorted {
		for _, c := range []struct {
			text, amount string
			tax          bool
		}{{"net", row.Net, false}, {"tax", row.Tax, true}} {
			if canonical, ok := exportCanonical(c.amount); ok && canonical != "0" && !strings.HasPrefix(canonical, "-") {
				out = append(out, issuance.Line{Text: "Row " + row.ID + " / " + c.text, Amount: c.amount, Tax: c.tax})
			}
		}
	}
	return out
}

func (s *Server) exportSourceOf(workspace string, p financialDraftObservation, source financialIssuanceSourceView) (exportSource, error) {
	stale := func() (exportSource, error) { return exportSource{}, refuse(commands.EvidenceStale) }
	if source.Basis.Schema == selfSchema && s.issuanceDemo() {
		return s.demoSelfExport(workspace, p, source)
	}
	if s.documentERP == nil {
		return stale()
	}
	_, result, err := s.documentERP.resultRecord(workspace, source.Basis.Result, source.Basis.ResultDigest)
	if err != nil {
		return stale()
	}
	return exportContent(p, source, result)
}

func exportContent(p financialDraftObservation, source financialIssuanceSourceView, result financialERPResultBasis) (exportSource, error) {
	stale := func() (exportSource, error) { return exportSource{}, refuse(commands.EvidenceStale) }
	b, d := source.Basis, p.Draft.Draft
	if !p.HasReview || !validPlanHash(p.Review.Digest) || !reflect.DeepEqual(result.Packet.Rows, b.Rows) || result.Packet.Currency != d.Currency || b.Scale != d.Scale || len(b.Rows) == 0 || len(b.Rows) > exportsLines {
		return stale()
	}
	submission := map[string][]erpledger.Line{}
	for _, line := range result.Preparation.Submission.Lines {
		submission[line.ID] = append(submission[line.ID], line)
	}
	seen := map[string]bool{}
	nets, taxes := []string{}, []string{}
	lines := []exportLineRecord{}
	unsupported := false
	for _, row := range b.Rows {
		match := submission[row.Line]
		if len(match) != 1 || match[0].TaxCode == "" || seen[row.ID] {
			return stale()
		}
		seen[row.ID] = true
		for _, amount := range []string{row.Net, row.Tax, row.Quantity} {
			if _, ok := exportCanonical(amount); !ok || !exportDigits(amount, d.Scale) {
				return stale()
			}
		}
		nets, taxes = append(nets, row.Net), append(taxes, row.Tax)
		for _, text := range []string{match[0].Source, row.Product, match[0].TaxCode} {
			unsupported = unsupported || !exportText(text)
		}
		lines = append(lines, exportLineRecord{Row: row.ID, Source: match[0].Source, Product: row.Product, TaxCode: match[0].TaxCode, Quantity: row.Quantity, Net: row.Net, Tax: row.Tax})
	}
	net, ok1 := exportSum(nets)
	tax, ok2 := exportSum(taxes)
	gross, ok3 := exportSum([]string{net, tax})
	want, ok4 := exportTotalCanonical(d.Total)
	if !ok1 || !ok2 || !ok3 || !ok4 || gross != want || !reflect.DeepEqual(exportDraftLines(b.Rows), d.Lines) {
		return stale()
	}
	if unsupported {
		return exportSource{}, refuse(commands.UnsupportedCapability)
	}
	id := exportIdentity(d.ID, p.Draft.Digest, p.Review.Digest)
	rec := exportRequestRecord{ID: id, Kind: exports.KindSettlement, TimeZone: exportsZone, Connection: result.Packet.Connection, Submission: d.ID, Approval: p.Review.Digest,
		Customer: b.Customer, Period: b.Period, Currency: d.Currency, Scale: d.Scale, Lines: lines}
	return exportSource{request: exportRequestOf(rec), record: rec, review: p.Review.Digest, total: d.Total, digest: p.Draft.Digest, period: b.Period, contract: b.Contract.ContractID}, nil
}

func (s *Server) demoSelfExport(ws string, p financialDraftObservation, source financialIssuanceSourceView) (exportSource, error) {
	stale := func() (exportSource, error) { return exportSource{}, refuse(commands.EvidenceStale) }
	a, b, d := p.Draft.Application, source.Basis, p.Draft.Draft
	if ws != SampleWorkspace || b.Workspace != ws || p.Draft.Workspace != ws || a == nil || !selfSetup(a.Configuration.Spec) || !p.HasReview || p.Review.State != billRunIssuedReview || !validPlanHash(p.Review.Digest) || !reflect.DeepEqual(a.Source, source) || b.Schema != selfSchema || b.Profile != selfProfile || b.Tax != "0.00" || len(b.Rows) == 0 || len(b.Rows) > exportsLines {
		return stale()
	}
	snapshot, err := s.financialIssuance.selfSnapshot(p.Draft)
	if err != nil || !reflect.DeepEqual(snapshot.Draft, d) {
		return stale()
	}
	rebuilt, err := issuanceDraftFromApplication(*a, d.ID, d.Language)
	if err != nil || !reflect.DeepEqual(rebuilt, d) {
		return stale()
	}
	id := exportIdentity(d.ID, p.Draft.Digest, p.Review.Digest)
	rec := exportRequestRecord{ID: id, Kind: exports.KindSettlement, TimeZone: exportsZone, Connection: "synthetic-self-issuance", Submission: d.ID, Approval: p.Review.Digest, Customer: b.Customer, Period: b.Period, Currency: d.Currency, Scale: d.Scale}
	seen := map[string]bool{}
	for _, row := range b.Rows {
		if seen[row.Line] || !exportText(row.Line) || row.Tax != "0" || !exportDigits(row.Net, d.Scale) {
			return stale()
		}
		seen[row.Line] = true
		quantity, ok := exportCanonical(row.Quantity)
		if !ok || !exportDigits(quantity, d.Scale) {
			return exportSource{}, refuse(commands.UnsupportedCapability)
		}
		rec.Lines = append(rec.Lines, exportLineRecord{Row: row.ID, Source: row.Line, Product: syntheticDocumentProduct, TaxCode: a.Configuration.Spec.Tax, Quantity: quantity, Net: row.Net, Tax: row.Tax})
	}
	if !exportRecordTotal(exportRecord{DocumentTotal: d.Total, Request: &rec}) || !sameAmount(b.Net, d.Total) {
		return stale()
	}
	return exportSource{request: exportRequestOf(rec), record: rec, review: p.Review.Digest, total: d.Total, digest: p.Draft.Digest, period: b.Period, contract: b.Contract.ContractID}, nil
}
