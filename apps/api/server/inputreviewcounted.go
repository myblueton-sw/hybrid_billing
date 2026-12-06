package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const (
	countedInputMethod = "counted-run-entered-document-v1"
	countedInputSchema = "hb_counted_input_v1"
	enteredDocument    = "entered"
)

type countedAttestation struct {
	Schema          string
	Target          string
	Manifest        uint64
	Spec            normalize.RunSpec
	State           normalize.State
	Checked         int
	Normal          int
	Sums            map[string]map[string]string
	Format          *normalize.Verdict
	Billing         *normalize.Verdict
	ProfileID       string
	ProfileRevision string
}

func (r *candidateInputReviews) countedRunLocked(workspace, sourceRun string) (normalize.RunView, normalize.Target, error) {
	p := r.producer
	run, err := p.normal.Run(workspace, sourceRun)
	if err != nil {
		return normalize.RunView{}, normalize.Target{}, errCandidateConflict
	}
	version := run.Spec.Mapping.SourceVersion
	target := p.targetFor(version)
	profile, _ := p.profileFor(version)
	key := normalize.CountKey{Provider: run.Spec.Mapping.Provider, Scope: run.Spec.Input.Scope, Period: run.Spec.Input.Period, Target: run.Spec.Mapping.Target}
	view, err := p.normal.Effective(workspace, key)
	if err != nil || view.Run != sourceRun || view.Standing != normalize.Counted || !view.Usable || view.Manifest != run.Spec.Input.Manifest || target.ID != key.Target {
		return normalize.RunView{}, normalize.Target{}, errCandidateConflict
	}
	if run.State != normalize.Closed || run.Format == nil || !normalize.FormatAccepted(run.Format.Result) || run.Billing == nil || run.Billing.Result != normalize.Ready || run.Errors != 0 || run.Quarantined != 0 || run.Contradiction != 0 ||
		run.Spec.Rows < 1 || run.Spec.Rows > 1000 || run.Normal != run.Spec.Rows || run.ProfileID != profile.ID() {
		return normalize.RunView{}, normalize.Target{}, errCandidateConflict
	}
	return run, target, nil
}

func (r *candidateInputReviews) prepareCountedLocked(workspace, sourceRun, id string, body []byte) (*candidateBasisBinding, error) {
	p := r.producer
	if !validRequestID(workspace) || !validRequestID(sourceRun) || !validRequestID(id) || len(body) == 0 || len(body) > candidateBytes {
		return nil, errCandidateInvalid
	}
	document, err := decodeCandidateDocument(body)
	if err != nil {
		return nil, err
	}
	if document.Mode != enteredDocument || !validRequestID(document.ID) || document.Revision < 1 || document.Revision > 999999 || document.Basis != normalize.Billed || !validRequestID(document.Field) || !validRequestID(document.Currency) {
		return nil, errCandidateInvalid
	}
	run, target, err := r.countedRunLocked(workspace, sourceRun)
	if err != nil {
		return nil, err
	}
	version := run.Spec.Mapping.SourceVersion
	scope := inputreview.Scope{Workspace: workspace, Provider: run.Spec.Mapping.Provider, Account: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	found := false
	for _, field := range target.Fields {
		if field.Name == document.Field && field.Kind == normalize.Cost && field.Cost == document.Basis {
			found = true
		}
	}
	if document.Scope != scope || !found {
		return nil, errCandidateInvalid
	}
	total, err := p.amountFor(version, document.Total)
	if err != nil {
		return nil, errCandidateInvalid
	}
	attested, err := json.Marshal(countedAttestation{Schema: countedInputSchema, Target: target.ID, Manifest: run.Spec.Input.Manifest, Spec: run.Spec, State: run.State, Checked: run.Checked, Normal: run.Normal, Sums: run.Sums,
		Format: run.Format, Billing: run.Billing, ProfileID: run.ProfileID, ProfileRevision: run.ProfileRevision})
	if err != nil {
		return nil, err
	}
	attestedSum := sha256.Sum256(attested)
	documentSum := sha256.Sum256(body)
	documentID, err := normalizedDigest(candidateDocumentKey{document.Scope, document.ID})
	if err != nil {
		return nil, err
	}
	runID, err := normalizedDigest([2]string{workspace, id})
	if err != nil {
		return nil, err
	}
	held := &candidateBasisBinding{ID: id, SourceRun: sourceRun, Document: document, Bytes: append([]byte(nil), body...), Digest: hex.EncodeToString(documentSum[:]), Comparison: hex.EncodeToString(attestedSum[:]),
		Counted: true, Exact: version == focusExport, Version: version, Attested: attested}
	for after := 0; after < run.Normal; {
		page, err := p.normal.Rows(workspace, sourceRun, after, p.page)
		if err != nil {
			return nil, errCandidateConflict
		}
		if len(page.Rows) == 0 || len(page.Rows) > p.page || after+len(page.Rows) > run.Normal {
			return nil, errCandidateInvalid
		}
		for _, row := range page.Rows {
			cell, currency := row.Cells[document.Field], row.Cells[target.CostCurrency]
			if cell.State != normalize.Value || currency.State != normalize.Value || currency.Text != document.Currency {
				return nil, errCandidateInvalid
			}
			amount, err := p.amountFor(version, cell.Text)
			if err != nil {
				return nil, errCandidateInvalid
			}
			identity, err := normalizedDigest(struct {
				Scope inputreview.Scope
				Key   normalize.RowKey
			}{scope, row.Key})
			if err != nil {
				return nil, err
			}
			held.Parts = append(held.Parts, reconcile.Part{ID: identity, Amount: amount, Currency: currency.Text, Kind: reconcile.Billed, Source: identity})
		}
		after += len(page.Rows)
	}
	sort.Slice(held.Parts, func(i, j int) bool { return held.Parts[i].ID < held.Parts[j].ID })
	held.Spec = reconcile.RunSpec{WorkspaceID: workspace, ID: runID, Basis: reconcile.ProviderDocument, Issuer: scope.Provider, Account: scope.Account, Document: documentID, Revision: document.Revision, Currency: document.Currency, Total: total, Input: held.Comparison, Parts: len(held.Parts), Rounding: "0"}
	held.Print, err = normalizedDigest(struct {
		Method, ID, SourceRun string
		Body                  []byte
		Attested              string
		Spec                  reconcile.RunSpec
		Parts                 []reconcile.Part
	}{countedInputMethod, id, sourceRun, body, held.Comparison, held.Spec, held.Parts})
	if err != nil {
		return nil, err
	}
	return held, nil
}

func (r *candidateInputReviews) rebindLocked(workspace, id string, held *candidateBasisBinding) (*candidateBasisBinding, error) {
	if held.Counted {
		return r.prepareCountedLocked(workspace, held.SourceRun, id, held.Bytes)
	}
	return r.prepareBindingLocked(workspace, held.SourceRun, id, held.Bytes, held.Units)
}

func (r *candidateInputReviews) comparisonLocked(workspace string, held, prepared *candidateBasisBinding) ([]byte, error) {
	if held.Counted {
		return prepared.Attested, nil
	}
	comparison, err := r.producer.compareSourceLocked(workspace, held.SourceRun, held.Units)
	if err != nil {
		return nil, err
	}
	if comparison.Evidence.Digest != held.Comparison || comparison.Evidence.Verdict != inputreview.Match {
		return nil, errCandidateConflict
	}
	return comparison.Envelope, nil
}

func (r *candidateInputReviews) costField(held *candidateBasisBinding, b normalizedBinding) (string, error) {
	if !held.Counted {
		cost, _, err := r.producer.fields(b)
		return cost, err
	}
	cost := ""
	for _, field := range r.producer.targetFor(held.Version).Fields {
		if field.Kind == normalize.Cost && string(field.Cost) == string(b.Policy.CostBasis) {
			if cost != "" {
				return "", errCandidateInvalid
			}
			cost = field.Name
		}
	}
	if cost == "" {
		return "", errCandidateInvalid
	}
	return cost, nil
}

func inputReviewMode(method string) string {
	if method == countedInputMethod {
		return enteredDocument
	}
	return "synthetic"
}

func (h inputReviewCommand) prepare(ctx commands.Context) (commands.Outcome, error) {
	r := h.s.inputReviews
	revision, err := strconv.Atoi(ctx.Fields["document_revision"])
	if err != nil || strconv.Itoa(revision) != ctx.Fields["document_revision"] {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest, "document_revision")
	}
	run, err := h.s.chargeProducer.normal.Run(ctx.Workspace, ctx.Fields["run"])
	if err != nil {
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	}
	scope := inputreview.Scope{Workspace: ctx.Workspace, Provider: run.Spec.Mapping.Provider, Account: run.Spec.Input.Scope, Period: run.Spec.Input.Period}
	body, err := json.Marshal(candidateDocument{Mode: enteredDocument, Scope: scope, ID: ctx.Fields["document"], Revision: revision, Currency: ctx.Fields["currency"], Field: ctx.Fields["field"], Basis: normalize.Billed, Total: ctx.Fields["total"]})
	if err != nil {
		return commands.Outcome{}, err
	}
	prepared, err := r.prepareCountedLocked(ctx.Workspace, ctx.Fields["run"], ctx.Target, body)
	if err != nil {
		return commands.Outcome{}, inputReviewError(err)
	}
	prepared.Preparer = ctx.User
	record, err := r.openLocked(ctx.Workspace, ctx.Target, prepared)
	switch {
	case errors.Is(err, reconcile.ErrConflict), errors.Is(err, reconcile.ErrRejected):
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	case errors.Is(err, reconcile.ErrLimit):
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	case err != nil:
		return commands.Outcome{}, inputReviewError(err)
	}
	fields := inputReviewFields(record)
	fields["run"], fields["document"], fields["document_total"] = prepared.SourceRun, prepared.Document.ID, prepared.Spec.Total
	return commands.Outcome{Fields: fields, BusinessState: record.State, ResultRevision: h.s.Next()}, nil
}

func (h inputReviewCommand) preparer(workspace, id string) string {
	if held := h.s.inputReviews.bindings[[2]string{workspace, id}]; held != nil {
		return held.Preparer
	}
	return ""
}
