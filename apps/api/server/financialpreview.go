package server

import (
	"errors"
	"math/big"
	"net/http"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	previewSchema        = "hb_charge_preview_v1"
	previewState         = "preview_not_issued"
	previewTax           = "not_computed"
	previewNotCurrent    = "charge_not_current"
	previewChanged       = "charge_evidence_changed"
	previewNotSealable   = "candidate_not_sealable"
	previewSealMissing   = "seal_missing"
	previewDocumentShape = "document_shape"
)

type previewParty struct {
	Issuer         string `json:"issuer_legal_entity"`
	Buyer          string `json:"buyer_legal_entity"`
	Customer       string `json:"customer"`
	Contract       string `json:"contract"`
	ContractRev    uint64 `json:"contract_revision"`
	BillingProfile string `json:"billing_profile"`
	BillingRev     uint64 `json:"billing_profile_revision"`
}

type previewLineNote struct {
	Line string `json:"line"`
	Note string `json:"note"`
}

type previewClaim struct {
	Row       string `json:"row"`
	Rule      string `json:"rule"`
	Mode      string `json:"mode"`
	Component string `json:"component"`
	Instance  string `json:"instance"`
	Start     string `json:"start"`
	End       string `json:"end"`
	Credit    bool   `json:"credit"`
	State     string `json:"state"`
}

type previewBilling struct {
	From          string            `json:"from"`
	ToExclusive   string            `json:"to_exclusive"`
	Run           string            `json:"run"`
	Account       string            `json:"account"`
	Binding       string            `json:"binding"`
	BindingNumber int               `json:"binding_version"`
	BindingDigest string            `json:"binding_digest"`
	NotSold       []previewLineNote `json:"not_sold"`
	Netted        []previewLineNote `json:"netted"`
	Covered       []previewLineNote `json:"covered"`
	Claims        []previewClaim    `json:"claims"`
}

type previewLine struct {
	ProductName string `json:"product_name,omitempty"`
	Line        string `json:"line"`
	Kind        string `json:"kind"`
	Rule        string `json:"rule"`
	SKU         string `json:"sku"`
	Service     string `json:"service"`
	Quantity    string `json:"quantity"`
	Unit        string `json:"unit"`
	Amount      string `json:"amount"`
	Source      string `json:"source_amount,omitempty"`
	Converted   string `json:"converted_amount,omitempty"`
	Fee         string `json:"fee,omitempty"`
}

type chargePreview struct {
	Schema          string          `json:"schema"`
	State           string          `json:"state"`
	Request         string          `json:"request"`
	RequestDigest   string          `json:"request_digest"`
	Candidate       string          `json:"candidate"`
	CandidateDigest string          `json:"candidate_digest"`
	SealLabel       string          `json:"seal_label"`
	Parties         previewParty    `json:"parties"`
	Period          string          `json:"period"`
	From            string          `json:"from"`
	To              string          `json:"to"`
	Currency        string          `json:"currency"`
	SourceCurrency  string          `json:"source_currency"`
	Net             string          `json:"net"`
	Tax             string          `json:"tax"`
	Lines           []previewLine   `json:"lines"`
	FX              map[string]any  `json:"fx,omitempty"`
	Billing         *previewBilling `json:"billing,omitempty"`
}

type previewRefusal struct {
	code   commands.Code
	reason string
}

func (e *previewRefusal) Error() string { return string(e.code) + " " + e.reason }

func previewRefused(code commands.Code, reason string) error {
	return &previewRefusal{code: code, reason: reason}
}

func (s *Server) readChargePreview(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.Lock()
	defer s.domain.Unlock()
	found, ok := s.lookup(r)
	if !ok || s.stale(found) {
		failCode(w, commands.Unauthenticated, request)
		return
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return
	}
	for _, right := range []gate.Request{{Action: gate.View, Kind: approvalKind, Fields: []string{approvalField}}, {Action: gate.ViewCost, Kind: candidateKind, Fields: []string{candidateField}}} {
		right.Resource = gate.Resource{WorkspaceID: answer.Workspace()}
		if decision := s.gate.Decide(answer, ConsoleClient, right); !decision.Allowed {
			code := commands.PermissionDenied
			if decision.Code == gate.AuthorityUnavailable {
				code = commands.AuthorityUnavailable
			}
			failCode(w, code, request)
			return
		}
	}
	id := r.PathValue("id")
	if r.URL.RawQuery != "" || !validRequestID(id) {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	s.caller, s.answer = found.verifier, gate.Answer(answer)
	defer func() { s.caller, s.answer = identity.Verifier{}, gate.Answer{} }()
	preview, err := s.chargePreviewLocked(answer.Workspace(), id, answer.User())
	if err != nil {
		var refusal *previewRefusal
		var failure *commands.Failure
		switch {
		case errors.As(err, &refusal):
			rule := moduleRules[refusal.code]
			writeJSON(w, rule.status, request, errorBody{Code: string(refusal.code), Retry: rule.retry, NextAction: string(rule.next), RequestID: request, Fields: []string{refusal.reason}})
		case errors.As(err, &failure):
			failCode(w, failure.Code, request)
		default:
			failCode(w, commands.DependencyUnavailable, request)
		}
		return
	}
	writeJSON(w, http.StatusOK, request, preview)
}

func (s *Server) chargePreviewLocked(workspace, id, consumer string) (chargePreview, error) {
	if s.chargeProducer == nil || s.preserve == nil {
		return chargePreview{}, commands.Fail(commands.DependencyUnavailable)
	}
	v, b, err := s.financialChargeRecord(workspace, id)
	if errors.Is(err, approvals.ErrNotFound) {
		return chargePreview{}, commands.Fail(commands.UnsupportedCommand)
	}
	if err != nil {
		return chargePreview{}, commands.Fail(commands.DependencyUnavailable)
	}
	subject, err := s.currentFinancialChargeLocked(workspace, id, v.Digest, consumer)
	if err != nil {
		var failure *commands.Failure
		if errors.As(err, &failure) && failure.Code == commands.PrerequisiteFailed {
			return chargePreview{}, previewRefused(commands.PrerequisiteFailed, previewNotCurrent)
		}
		if errors.As(err, &failure) && failure.Code == commands.EvidenceStale {
			return chargePreview{}, previewRefused(commands.EvidenceStale, previewChanged)
		}
		return chargePreview{}, err
	}
	candidate, envelope, err := s.chargeProducer.candidates.financialRecord(workspace, b.Candidate)
	if err != nil || candidate.Digest != b.CandidateDigest {
		return chargePreview{}, previewRefused(commands.EvidenceStale, previewChanged)
	}
	return s.chargePreviewOf(workspace, id, v.Digest, subject, candidate, envelope)
}

func (s *Server) chargePreviewOf(workspace, id, digest string, subject approvals.Subject, candidate chargeCandidate, envelope []byte) (chargePreview, error) {
	in := candidate.Envelope.Input
	if !s.chargeProducer.candidates.sealable(candidate.Envelope.Schema, in, envelope) {
		return chargePreview{}, previewRefused(commands.EvidenceStale, previewNotSealable)
	}
	if label, err := s.preserve.sealedResult(workspace, id, envelope); err != nil || label != candidate.Envelope.Schema {
		return chargePreview{}, previewRefused(commands.EvidenceStale, previewSealMissing)
	}
	source, billed, ok := documentBilled(candidate, subject)
	origin, result := in.Normalized, candidate.Envelope.Result
	n := len(in.Lines)
	if !ok || n < 1 || len(billed) < 1 || len(billed) > financialDocumentLimit || len(result.Excluded) != 0 || result.Currency != source || in.Workspace != workspace || origin.Document.Currency != subject.Currency || !previewTotal(billed, subject.Amount) {
		return chargePreview{}, previewRefused(commands.EvidenceStale, previewDocumentShape)
	}
	inputs := map[string]rating.Line{}
	for _, line := range in.Lines {
		if line.Currency != source || inputs[line.ID].ID != "" {
			return chargePreview{}, previewRefused(commands.EvidenceStale, previewDocumentShape)
		}
		inputs[line.ID] = line
	}
	header, rows := documentFXFacts(candidate)
	link := origin.Binding
	out := chargePreview{Schema: previewSchema, State: previewState, Request: id, RequestDigest: digest, Candidate: in.ID, CandidateDigest: candidate.Digest, SealLabel: candidate.Envelope.Schema,
		Parties: previewParty{Issuer: origin.Document.IssuerLegalEntityID, Buyer: origin.Document.BuyerLegalEntityID, Customer: in.Customer, Contract: origin.Contract.ContractID,
			ContractRev: origin.Contract.Revision, BillingProfile: origin.BillingProfile.ID, BillingRev: link.BillingRevision},
		Period: link.Period, From: in.From, To: in.To, Currency: subject.Currency, SourceCurrency: source, Net: subject.Amount, Tax: previewTax, FX: header, Lines: []previewLine{}}
	items, err := previewItems(billed, inputs, rows)
	if err != nil {
		return chargePreview{}, err
	}
	remaining := 4096
	names := s.chargeProducer.productNames(workspace, in, &remaining, nil)
	fee, monthly := monthlyCharge(candidate)
	for i, item := range items {
		items[i].ProductName = names[item.Line]
		if monthly && item.Rule == fee.Rule {
			items[i].ProductName = "Monthly service fee"
			items[i].Line, items[i].Quantity = monthlyDocumentLine, "1"
		}
	}
	out.Lines = items
	if candidate.Envelope.Schema == chargeBillingSchema {
		billing, err := s.previewBillingOf(workspace, candidate)
		if err != nil {
			return chargePreview{}, previewRefused(commands.EvidenceStale, previewDocumentShape)
		}
		out.Billing = billing
	}
	return out, nil
}

func previewItems(billed []rating.Charge, inputs map[string]rating.Line, rows []map[string]string) ([]previewLine, error) {
	if rows != nil && len(rows) != len(billed) {
		return nil, previewRefused(commands.EvidenceStale, previewDocumentShape)
	}
	items, seen := []previewLine{}, map[string]bool{}
	for index, charge := range billed {
		line, found := inputs[charge.Line]
		if charge.Line != "" && (!found || seen[charge.Line]) || charge.Line == "" && (charge.Kind == rating.Rated || charge.Kind == rating.PassedAtCost) {
			return nil, previewRefused(commands.EvidenceStale, previewDocumentShape)
		}
		seen[charge.Line] = charge.Line != ""
		item := previewLine{Line: charge.Line, Kind: charge.Kind, Rule: charge.Rule, SKU: line.SKU, Service: line.Service, Quantity: line.Quantity, Unit: line.Unit, Amount: charge.Amount}
		if rows != nil {
			item.Source, item.Converted, item.Fee = rows[index]["source_amount"], rows[index]["converted_amount"], rows[index]["fee"]
		}
		items = append(items, item)
	}
	return items, nil
}

func (s *Server) previewBillingOf(workspace string, candidate chargeCandidate) (*previewBilling, error) {
	in, result := candidate.Envelope.Input, candidate.Envelope.Result
	if in.Period == nil || in.Binding == nil {
		return nil, errCandidateInvalid
	}
	use := in.Binding
	out := &previewBilling{From: in.Period.From, ToExclusive: in.Period.To, Run: use.Run, Account: use.Account, Binding: use.Binding.ID, BindingNumber: use.Binding.Number, BindingDigest: use.Binding.Digest,
		NotSold: []previewLineNote{}, Netted: []previewLineNote{}, Covered: []previewLineNote{}, Claims: []previewClaim{}}
	for _, unsold := range result.NotSold {
		out.NotSold = append(out.NotSold, previewLineNote{Line: unsold.Line, Note: unsold.Outcome})
	}
	for _, netted := range result.Netted {
		out.Netted = append(out.Netted, previewLineNote{Line: netted.Line, Note: netted.Into})
	}
	for _, covered := range result.Covered {
		out.Covered = append(out.Covered, previewLineNote{Line: covered.Line, Note: covered.Rule})
	}
	rows, err := s.candidateClaimable(workspace, candidate)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out.Claims = append(out.Claims, previewClaim{Row: row.Row, Rule: row.Rule, Mode: row.Mode, Component: row.Component, Instance: row.Instance, Start: row.Start, End: row.End, Credit: row.Credit, State: row.State})
	}
	return out, nil
}

func previewTotal(billed []rating.Charge, total string) bool {
	sum := new(big.Rat)
	for _, charge := range billed {
		amount, ok := new(big.Rat).SetString(charge.Amount)
		if !ok {
			return false
		}
		sum.Add(sum, amount)
	}
	return sameAmount(sum.RatString(), total)
}

func chargePreviewReadPath() map[string]any {
	refused := func(code commands.Code, reasons ...string) map[string]any {
		return previewCodes(readCodes(readError(code), string(code)), reasons...)
	}
	return map[string]any{"get": map[string]any{"operationId": "financial_charge.preview", "x-action": string(gate.ViewCost), "x-kind": candidateKind, "x-field": candidateField,
		"x-also-required": map[string]any{"action": string(gate.View), "kind": approvalKind, "field": approvalField}, "x-rights": "both rights are checked before the request is looked up, so a refusal does not reveal whether the request exists",
		"parameters": []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}}},
		"x-session":  true, "x-csrf": true, "x-scope": "the session's workspace only; another workspace's request or a missing request is 404 unsupported_command, byte-identical",
		"x-query": "all query parameters refused", "x-effects": "none: no journal, approval, execution, reservation, issuance or ERP record",
		"responses": map[string]any{
			"200": map[string]any{"description": previewSchema + ": state " + previewState + " with no document number and no issuance state; the approved charge request and digest, the candidate and digest, the seal label, the parties (issuer and buyer legal entity, customer, contract and revision, billing profile and revision), the period, from and to, the currency and source currency, net (the approved amount), tax not_computed (tax comes from the ERP result at issuance), and lines {line, kind, rule, sku, service, quantity, unit, amount} in rating order (at most 100; a rule-level charge such as flat, minimum_top_up, maximum_cap, discount or basis_fee has no line and no input facts); for a v10 candidate, billing {from, to_exclusive, run, account, binding, binding_version, binding_digest, not_sold [{line, note: outcome}], netted [{line, note: into}], covered [{line, note: rule}], claims [{row, rule, mode, component, instance, start, end, credit, state mapped or unmapped}]}, the claim projection without cost, quantity or fingerprint, reserving nothing; for a converted candidate the fx header (snapshot and digests, use, source currency and total, amounts, fees, their once-rounded values and differences, total and, when every line shares it, the applied rate) and per line source_amount, converted_amount and fee. For a converted candidate, v9 or v10, currency is the billing currency and source_currency the rating currency; line amount is in currency, and the v10 billing block carries no amounts: its not_sold, netted, covered and claims rows refer to rating lines in source_currency. Amounts are the recorded decimal strings; the ERP scale applies only at issuance. The same recorded state gives the same bytes. A preview is not an invoice and cannot be issued; issuance still requires the ERP final and an applied ERP result."},
			"401": refused(commands.Unauthenticated),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied), string(commands.SelfApprovalDenied)),
			"404": refused(commands.UnsupportedCommand),
			"409": refused(commands.EvidenceStale, previewChanged, previewNotSealable, previewSealMissing, previewDocumentShape),
			"422": previewCodes(readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest), string(commands.PrerequisiteFailed)), previewNotCurrent),
			"501": refused(commands.UnsupportedCapability),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable)),
		}}}
}

func previewCodes(entry map[string]any, reasons ...string) map[string]any {
	if len(reasons) > 0 {
		entry["x-fields"] = reasons
	}
	return entry
}
