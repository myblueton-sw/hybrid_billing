package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	fxPostingRecord     = "posting_record"
	recordFXPosting     = "posting"
	fxPostingLabel      = "fx_posting_intent_v1"
	fxPostingState      = "recorded_not_sent"
	fxPostingHeader     = 2 << 10
	fxPostingLineBytes  = 640
	fxPostingBooksOff   = "fx_books_currency"
	fxPostingSameBooks  = "books_currency_is_document_currency"
	fxPostingScale      = "books_quantum_differs_from_erp_scale"
	fxPostingNeed       = "snapshot_lacks_document_need"
	fxPostingUnreleased = "snapshot_not_released"
	fxPostingHeld       = "accounting_line_held"
)

type fxPostingLine struct {
	Line       string `json:"line"`
	Source     string `json:"source"`
	Billing    string `json:"billing"`
	Accounting string `json:"accounting"`
}

type fxPosting struct {
	Label            string          `json:"label"`
	Workspace        string          `json:"workspace"`
	Document         string          `json:"document"`
	FinalDigest      string          `json:"final_digest"`
	IssuanceDigest   string          `json:"issuance_source_digest"`
	Candidate        string          `json:"candidate"`
	CandidateDigest  string          `json:"candidate_digest"`
	Snapshot         string          `json:"snapshot"`
	Digest           string          `json:"snapshot_digest"`
	ContentDigest    string          `json:"content_digest"`
	Need             string          `json:"need"`
	SourceCurrency   string          `json:"source_currency"`
	BillingCurrency  string          `json:"billing_currency"`
	BooksCurrency    string          `json:"books_currency"`
	Scale            int             `json:"erp_scale"`
	BillingTotal     string          `json:"billing_total"`
	AccountingTotal  string          `json:"accounting_total"`
	AccountingOnce   string          `json:"accounting_once"`
	AccountingSpread string          `json:"accounting_difference"`
	State            string          `json:"state"`
	Lines            []fxPostingLine `json:"lines"`
}

type fxPostingEntry struct {
	Actor   string    `json:"actor"`
	Reason  string    `json:"reason"`
	Posting fxPosting `json:"posting"`
}

type fxPostingPage struct {
	Postings []fxPosting `json:"postings"`
	Next     string      `json:"next"`
}

func fxQuantumScale(quantum string) (int, bool) {
	if !fxQuantumValues[quantum] {
		return 0, false
	}
	_, fraction, _ := strings.Cut(quantum, ".")
	return len(fraction), true
}

func fxBooksQuantum(quanta []string, currency string) (string, bool) {
	for _, entry := range quanta {
		if code, quantum, found := strings.Cut(entry, ":"); found && code == currency {
			return quantum, true
		}
	}
	return "", false
}

func fxPostingSources(in chargeInput, target string) (map[string]string, error) {
	out := map[string]string{}
	for _, row := range in.Normalized.Rows {
		source, err := normalizedDigest(struct {
			Schema, Workspace, Target string
			Row                       normalize.RowKey
		}{"hb_erp_economic_source_v1", in.Workspace, target, row.Key})
		if err != nil {
			return nil, err
		}
		out["line-"+source] = row.Line
	}
	return out, nil
}

func (h fxHandler) posting(ctx commands.Context) (map[string]string, error) {
	s, f, ws := h.s, ctx.Fields, ctx.Workspace
	books := s.cfg.Access.FXBooksCurrency
	if books == "" {
		return nil, refuse(commands.PrerequisiteFailed, fxPostingBooksOff)
	}
	key := [2]string{ws, f["document"]}
	if held, found := s.fx.postings[key]; found {
		if held.Snapshot != f["snapshot"] {
			return nil, refuse(commands.RevisionConflict, "snapshot")
		}
		return fxPostingFields(held), nil
	}
	if fxPostingCount(s.fx.postings, ws) >= s.cfg.Access.FXSnapshots {
		return nil, refuse(commands.PrerequisiteFailed, "postings")
	}
	final, _, err := s.financialFinalRecord(ws, f["document"])
	if err != nil {
		return nil, fx.ErrNotFound
	}
	source, err := s.financialIssuanceSourceLocked(ws, f["document"], final.Digest, ctx.User)
	if err != nil {
		return nil, err
	}
	registry := s.fx.registry
	snap, err := registry.Snapshot(ws, f["snapshot"])
	if err != nil {
		return nil, err
	}
	basis := source.Basis
	posting, err := s.fxPostingOf(snap, basis, source.Digest, books)
	if err != nil {
		return nil, err
	}
	posting.Document, posting.FinalDigest = f["document"], final.Digest
	if err := s.fx.recorder.recordPosting(fxPostingEntry{Actor: ctx.User, Reason: ctx.Rationale, Posting: posting}); err != nil {
		if !errors.Is(err, fx.ErrNotRecorded) {
			s.fx.failed = true
		}
		return nil, err
	}
	s.fx.postings[key] = posting
	return fxPostingFields(posting), nil
}

func (s *Server) fxPostingOf(snap fx.Snapshot, basis financialIssuanceSource, issuance, books string) (fxPosting, error) {
	ws, registry := basis.Workspace, s.fx.registry
	document := basis.Subject.Currency
	quantum, known := fxBooksQuantum(registry.Quanta(), books)
	scale, valid := fxQuantumScale(quantum)
	switch {
	case document == books:
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxPostingSameBooks)
	case !known || !valid || scale != basis.Scale:
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxPostingScale)
	case snap.State != fx.SnapshotReleased:
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxPostingUnreleased)
	case !s.fxFeedTrusted() && fxUsesUnapprovedFeed(snap):
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxUnapproved)
	}
	candidate, _, err := s.chargeProducer.candidates.financialRecord(ws, basis.Candidate)
	if err != nil || candidate.Digest != basis.CandidateDigest {
		return fxPosting{}, refuse(commands.EvidenceStale)
	}
	in := candidate.Envelope.Input
	target, err := financialSubjectTarget(in)
	if err != nil {
		return fxPosting{}, refuse(commands.EvidenceStale)
	}
	lines, err := fxPostingSources(in, "financial-target-"+target)
	if err != nil {
		return fxPosting{}, refuse(commands.EvidenceStale)
	}
	rated := map[string]string{}
	for _, charge := range candidate.Envelope.Result.Charges {
		rated[charge.Line] = charge.Amount
	}
	parts := []string{fx.UseAccounting, document, books, basis.Customer, basis.Contract.ContractID, fxPostingDate(basis, registry.Offset())}
	need := fx.Need{ID: fxNeedID(parts), Purpose: parts[0], Source: parts[1], Target: parts[2], Customer: parts[3], Contract: parts[4], Date: parts[5], Offset: registry.Offset()}
	if !fxHolds(snap, need) {
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxPostingNeed)
	}
	asked := make([]fx.Line, 0, len(basis.Rows))
	for index, row := range basis.Rows {
		if rated[lines[row.Line]] == "" {
			return fxPosting{}, refuse(commands.EvidenceStale)
		}
		asked = append(asked, fx.Line{ID: "line-" + strconv.Itoa(index+1), Need: need.ID, Amount: row.Net, Currency: document, State: fx.StateSource})
	}
	charges, err := registry.ConvertCharges(ws, snap.ID, fx.UseAccounting, asked)
	switch {
	case err != nil:
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxCaptureUnconverted)
	case charges.Held > 0:
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxPostingHeld)
	case charges.Digest != snap.Digest || charges.ContentDigest != snap.ContentDigest || len(charges.Groups) != 1 || len(charges.Lines) != len(basis.Rows) || charges.Groups[0].Currency != books || !sameAmount(charges.Groups[0].Source, basis.Net):
		return fxPosting{}, refuse(commands.PrerequisiteFailed, fxCaptureUnconverted)
	}
	group := charges.Groups[0]
	out := fxPosting{Label: fxPostingLabel, Workspace: ws, IssuanceDigest: issuance, Candidate: basis.Candidate, CandidateDigest: basis.CandidateDigest, Snapshot: snap.ID,
		Digest: snap.Digest, ContentDigest: snap.ContentDigest, Need: need.ID, SourceCurrency: candidate.Envelope.Result.Currency, BillingCurrency: document, BooksCurrency: books,
		Scale: basis.Scale, BillingTotal: basis.Net, AccountingTotal: group.Total, AccountingOnce: group.AmountOnce, AccountingSpread: group.AmountDifference, State: fxPostingState}
	for index, row := range basis.Rows {
		converted := charges.Lines[index]
		if converted.Kind != fx.ResultConverted || converted.Currency != books {
			return fxPosting{}, refuse(commands.PrerequisiteFailed, fxCaptureUnconverted)
		}
		out.Lines = append(out.Lines, fxPostingLine{Line: row.Line, Source: rated[lines[row.Line]], Billing: row.Net, Accounting: converted.Total})
	}
	return out, nil
}

func fxPostingCount(postings map[[2]string]fxPosting, workspace string) int {
	n := 0
	for key := range postings {
		if key[0] == workspace {
			n++
		}
	}
	return n
}

func fxPostingDate(basis financialIssuanceSource, offset int) string {
	return basis.Decision.At.UTC().Add(time.Duration(offset) * time.Minute).Format(time.DateOnly)
}

func fxPostingFields(p fxPosting) map[string]string {
	return map[string]string{"state": p.State, "document": p.Document, "snapshot": p.Snapshot, "snapshot_digest": p.Digest, "content_digest": p.ContentDigest,
		"books_currency": p.BooksCurrency, "accounting_total": p.AccountingTotal, "lines": strconv.Itoa(len(p.Lines))}
}

func fxPostingMaximum(p fxPosting) int64 {
	return fxPostingHeader + int64(len(p.Lines))*fxPostingLineBytes
}

func (r *fxRecorder) recordPosting(entry fxPostingEntry) error {
	if entry.Actor == "" || entry.Reason == "" {
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXUnattributed)
	}
	encoded, err := encodeFXPosting(entry)
	if err != nil {
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, err)
	}
	size := r.journal.Size() + int64(len(encoded)) + fxLineOverhead + int64(len(r.header))*fxSettingsMaximum
	switch {
	case int64(len(encoded)) > fxPostingMaximum(entry.Posting):
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXTooLarge)
	case size > r.bound:
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXFull)
	case size > r.bound-r.reserve:
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXReserve)
	case r.fault != nil && r.fault():
		return errFXAppend
	}
	for len(r.header) > 0 {
		if err := r.journal.Append(r.header[0].kind, r.header[0].body); err != nil {
			return err
		}
		r.header = r.header[1:]
	}
	return r.journal.AppendPlain(recordFXPosting, encoded)
}

func encodeFXPosting(entry fxPostingEntry) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(entry); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

func fxPostingValid(p fxPosting) bool {
	if p.Label != fxPostingLabel || p.State != fxPostingState || !validRequestID(p.Workspace) || !validRequestID(p.Document) || !validRequestID(p.Snapshot) || len(p.Lines) < 1 || len(p.Lines) > financialDocumentLimit {
		return false
	}
	for _, line := range p.Lines {
		if line.Line == "" || line.Source == "" || line.Billing == "" || line.Accounting == "" {
			return false
		}
	}
	return true
}

func restoreFXPostings(registry *fx.Registry, entries []fxPostingEntry) (map[[2]string]fxPosting, error) {
	out := map[[2]string]fxPosting{}
	for _, entry := range entries {
		p := entry.Posting
		key := [2]string{p.Workspace, p.Document}
		if _, repeated := out[key]; repeated || entry.Actor == "" || entry.Reason == "" || !fxPostingValid(p) {
			return nil, errors.New("a malformed or repeated posting intent")
		}
		snap, err := registry.Snapshot(p.Workspace, p.Snapshot)
		if err != nil || snap.Digest != p.Digest || snap.ContentDigest != p.ContentDigest {
			return nil, errors.New("a posting intent whose snapshot is unknown or changed")
		}
		out[key] = p
	}
	return out, nil
}
