package server

import (
	"encoding/json"
	"errors"
	"math/big"
	"slices"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/invoicetax"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

var errTaxEvidence = errors.New("invoice tax evidence unavailable")

type taxTerm struct {
	From, Until string
	Basis       invoicetax.Basis
}

type taxScope struct {
	Workspace, Customer, Candidate, Digest string
	Contract                               string
	Revision                               uint64
	Seller, Issuer, Buyer, Currency        string
}

type taxLineEvidence struct {
	ERPProduct                                           string `json:",omitempty"`
	ERPUnit                                              string `json:",omitempty"`
	ERPQuantity                                          string `json:",omitempty"`
	ERPCode                                              string `json:",omitempty"`
	Jurisdiction, DiscountID                             string
	ID, RowDigest, Service, Category, Location, TaxPoint string
	Basis                                                invoicetax.Basis
	Treatment                                            invoicetax.Treatment
	Reason                                               string
	Supplier                                             supplierTaxEvidence
}

type taxBundle struct {
	ERP          bool `json:",omitempty"`
	Jurisdiction string
	Discounts    []invoicetax.Discount
	Scope        taxScope
	Version      string
	Profile      invoicetax.Profile
	Terms        []taxTerm
	Lines        []taxLineEvidence
}

type taxPreview struct {
	AdjustmentDigest string `json:",omitempty"`
	Allocations      []invoicetax.Allocation
	Evidence         taxBundle
	RatedCosts       map[string]string
	Calculation      invoicetax.Document
}

func (s *Server) invoiceTaxLocked(answer gate.Answer, b taxBundle) (taxPreview, error) {
	ws := answer.Workspace()
	if s.cfg.Seed != SeedSample || answer.Kind() != identity.Human || s.identity.Boundary().Recheck(answer) != nil ||
		s.financialChargeBoundary("financial_charge.review", &commands.Call{Answer: answer, Client: ConsoleClient}) != "" ||
		!s.gate.Decide(answer, ConsoleClient, gate.Request{Action: gate.ViewCost, Kind: candidateKind, Fields: []string{candidateField}, Resource: gate.Resource{WorkspaceID: ws}}).Allowed ||
		ws != b.Scope.Workspace {
		return taxPreview{}, errTaxEvidence
	}
	return s.invoiceTaxFacts(ws, b)
}
func (s *Server) invoiceTaxFacts(ws string, b taxBundle) (taxPreview, error) {
	e, err := s.financialEvidenceLocked(ws, "tax-preview", b.Scope.Candidate, b.Scope.Digest)
	if err != nil {
		return taxPreview{}, errTaxEvidence
	}
	var env chargeEnvelope
	if json.Unmarshal(e.Envelope, &env) != nil || env.FXResult != nil || env.Input.FX != nil {
		return taxPreview{}, errTaxEvidence
	}
	if b.ERP {
		c := chargeCandidate{Envelope: env, Digest: b.Scope.Digest}
		link := env.Input.Normalized.Binding
		proof, err := s.adjustmentForDocument(c)
		if err != nil || s.pendingAdjustment(ws, link.Contract, link.Period) {
			return taxPreview{}, errTaxEvidence
		}
		return bindTaxQuotes(ws, e.Subject.Digests["result"], env, b, proof)
	}
	return bindInvoiceTax(ws, e.Subject.Digests["result"], env, b)
}

func taxDay(day string) bool {
	_, err := time.Parse(time.DateOnly, day)
	return err == nil && len(day) == 10 && day[:4] != "0000"
}

func taxBasis(terms []taxTerm, line taxLineEvidence) invoicetax.Basis {
	var match *taxTerm
	for i, t := range terms {
		if t.From <= line.TaxPoint && line.TaxPoint < t.Until {
			if match != nil {
				return ""
			}
			match = &terms[i]
		}
	}
	if match == nil {
		return ""
	}
	if line.Basis == "" {
		return match.Basis
	}
	if match.Basis != "" && line.Basis != match.Basis {
		return ""
	}
	return line.Basis
}

func bindInvoiceTax(ws, digest string, env chargeEnvelope, b taxBundle) (taxPreview, error) {
	return bindTaxQuotes(ws, digest, env, b, nil)
}

func bindTaxQuotes(ws, digest string, env chargeEnvelope, b taxBundle, proof *adjustmentProof) (taxPreview, error) {
	in, r := env.Input, env.Result
	origin := in.Normalized
	c, p, d := origin.Contract, origin.BillingProfile, origin.Document
	scope := taxScope{ws, in.Customer, in.ID, digest, c.ContractID, c.Revision, c.SellerID, d.IssuerLegalEntityID, d.BuyerLegalEntityID, d.Currency}
	n := len(in.Lines)
	candidate := chargeCandidate{Envelope: env, Digest: digest}
	fee, monthly := monthlyCharge(candidate)
	count := n
	if monthly {
		count++
	}
	if b.Scope != scope || ws == "" || digest == "" || in.Workspace != ws || c.WorkspaceID != ws || p.WorkspaceID != ws || d.WorkspaceID != ws ||
		c.CustomerID != in.Customer || p.BuyerID != in.Customer || c.SellerID != p.IssuerID || in.Entity != d.IssuerLegalEntityID ||
		p.Path != organizations.ExternalInvoice || d.Path != p.Path || p.Currency != d.Currency || d.Currency != r.Currency ||
		p.PayerID != d.PayerID || b.Profile.Currency != d.Currency || !validRequestID(b.Version) ||
		n == 0 || n > invoicetax.MaxLines || len(origin.Rows) != n || len(r.Charges) != count || len(b.Lines) != count ||
		len(b.Terms) == 0 || len(b.Terms) > 128 || b.Profile.Scale == nil || *b.Profile.Scale < 0 || *b.Profile.Scale > 9 {
		return taxPreview{}, errTaxEvidence
	}
	for _, rule := range in.Policy.Rules {
		if rule.Type == rating.MonthlyFee && (!b.ERP || !monthly) || len(b.Discounts) > 0 && len(rule.Discounts) > 0 {
			return taxPreview{}, errTaxEvidence
		}
	}
	for _, term := range b.Terms {
		if !taxDay(term.From) || !taxDay(term.Until) || term.From >= term.Until || term.Basis != "" && term.Basis != invoicetax.Inclusive && term.Basis != invoicetax.Exclusive {
			return taxPreview{}, errTaxEvidence
		}
	}
	if len(b.Discounts) > count {
		return taxPreview{}, errTaxEvidence
	}
	b.Discounts = slices.Clone(b.Discounts)
	scale := *b.Profile.Scale
	b.Profile.Scale = &scale
	b.Terms = slices.Clone(b.Terms)
	b.Lines = slices.Clone(b.Lines)
	inputs := make(map[string]rating.Line, n)
	rows := make(map[string]string, n)
	charges := make(map[string]string, n)
	for _, line := range in.Lines {
		inputs[line.ID] = line
	}
	for _, row := range origin.Rows {
		rows[row.Line] = row.Digest
	}
	for _, ch := range r.Charges {
		if len(b.Discounts) > 0 && ch.Kind == rating.DiscountCharge {
			return taxPreview{}, errTaxEvidence
		}
		if monthly && ch == fee {
			ch.Line = monthlyDocumentLine
		}
		charges[ch.Line] = ch.Amount
	}
	if len(inputs) != n || len(rows) != n || len(charges) != count {
		return taxPreview{}, errTaxEvidence
	}
	target := r.Total
	adjustment := ""
	if b.ERP {
		if scale != 2 || d.Currency != "USD" || count > financialDocumentLimit || proof != nil && len(b.Discounts) > 0 {
			return taxPreview{}, errTaxEvidence
		}
		draft, err := adjustmentDraft(in.ID, candidate)
		if err != nil || len(draft.Lines) != count {
			return taxPreview{}, errTaxEvidence
		}
		effective := map[string]rating.Charge{}
		for _, line := range draft.Lines {
			effective[line.ID] = rating.Charge{Amount: line.Amount}
		}
		if restateAdjustment(proof, candidate, effective, scale) != nil {
			return taxPreview{}, errTaxEvidence
		}
		if proof != nil {
			target = proof.Total
			adjustment, err = normalizedDigest(proof)
			if err != nil {
				return taxPreview{}, errTaxEvidence
			}
		}
		for id, ch := range effective {
			charges[id] = ch.Amount
		}
	}
	used := make(map[string]bool)
	costs := make(map[string]string, n)
	var sum big.Int
	quotes := make([]invoicetax.Line, 0, n)
	for _, line := range b.Lines {
		if b.ERP && (!validRequestID(b.Jurisdiction) || line.Jurisdiction != b.Jurisdiction || !validRequestID(line.ERPProduct) || !validRequestID(line.ERPUnit) || !validRequestID(line.ERPCode) || line.ERPQuantity == "") {
			return taxPreview{}, errTaxEvidence
		}
		if !validRequestID(line.Category) || !validRequestID(line.Location) || !taxDay(line.TaxPoint) || line.TaxPoint < in.From || line.TaxPoint > in.To {
			return taxPreview{}, errTaxEvidence
		}
		if monthly && line.ID == monthlyDocumentLine {
			if line.Service != fee.Rule || line.RowDigest != monthlySource(ws, c.ContractID, origin.Binding.Period) || line.Supplier != (supplierTaxEvidence{}) || line.ERPQuantity != "1" || line.ERPProduct != syntheticDocumentProduct {
				return taxPreview{}, errTaxEvidence
			}
		} else {
			input, ok := inputs[line.ID]
			if !ok || input.Currency != scope.Currency || input.Service == "" || input.Service != line.Service ||
				line.RowDigest == "" || rows[line.ID] != line.RowDigest ||
				!line.Supplier.matches(input.Cost, scope.Currency, scale, used) {
				return taxPreview{}, errTaxEvidence
			}
			costs[line.ID] = input.Cost
			delete(inputs, line.ID)
		}
		amount, ok := correctionParse(charges[line.ID], scale)
		if !ok || !amount.IsInt64() {
			return taxPreview{}, errTaxEvidence
		}
		sum.Add(&sum, amount)
		quotes = append(quotes, invoicetax.Line{ID: line.ID, Currency: scope.Currency, QuoteMinor: amount.Int64(), Basis: taxBasis(b.Terms, line), Treatment: line.Treatment, Reason: line.Reason})
	}
	total, ok := correctionParse(target, scale)
	if len(inputs) != 0 || !ok || total.Cmp(&sum) != 0 {
		return taxPreview{}, errTaxEvidence
	}
	var doc invoicetax.Document
	var allocations []invoicetax.Allocation
	var err error
	if len(b.Discounts) == 0 {
		for _, line := range b.Lines {
			if line.DiscountID != "" {
				return taxPreview{}, errTaxEvidence
			}
		}
		doc, err = invoicetax.Calculate(b.Profile, quotes)
	} else {
		scope := invoicetax.DiscountScope{DocumentID: digest, Jurisdiction: b.Jurisdiction, Version: b.Version}
		lines := make([]invoicetax.DiscountLine, count)
		for i, l := range b.Lines {
			lines[i] = invoicetax.DiscountLine{Line: quotes[i], Jurisdiction: l.Jurisdiction, DiscountID: l.DiscountID}
		}
		doc, allocations, err = invoicetax.CalculateDiscounted(b.Profile, scope, lines, b.Discounts)
	}
	if err != nil {
		return taxPreview{}, errTaxEvidence
	}
	return taxPreview{AdjustmentDigest: adjustment, Allocations: allocations, Evidence: b, RatedCosts: costs, Calculation: doc}, nil
}
