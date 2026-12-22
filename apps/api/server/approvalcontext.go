package server

import "github.com/myblueton-sw/hybrid_billing/modules/approvals"

const (
	approvalOriginSample = "sample"
	approvalOriginLive   = "live"
)

var approvalOrigins = []string{approvalOriginLive, approvalOriginSample}

type approvalPrevious struct {
	Currency string  `json:"currency"`
	Amount   string  `json:"amount"`
	Change   *string `json:"change"`
}

type approvalChargeFact struct {
	request    string
	customer   string
	contract   string
	provider   string
	account    string
	period     string
	currency   string
	amount     string
	approved   bool
	bundle     string
	supersedes string
}

func (s *Server) approvalChargeFact(ws string, b financialChargeBinding, v approvals.RequestView) approvalChargeFact {
	fact := approvalChargeFact{currency: v.Subject.Currency, amount: v.Subject.Amount, approved: v.State == approvals.StateApproved, bundle: bundleID(ws, b.Subject.ID), supersedes: b.Supersedes}
	if s.chargeProducer == nil {
		return fact
	}
	c, err := s.chargeProducer.candidates.read(ws, b.Candidate)
	if err != nil || c.Digest != b.CandidateDigest || c.Envelope.Input.Workspace != ws {
		return fact
	}
	binding := c.Envelope.Input.Normalized.Binding
	if closingPeriodForm.MatchString(binding.Period) {
		fact.period = binding.Period
	}
	fact.customer = s.billRunCustomer(ws, binding.Contract)
	if fact.customer == "" {
		fact.customer = c.Envelope.Input.Customer
	}
	fact.contract, fact.provider, fact.account = binding.Contract, binding.Provider, binding.Scope
	return fact
}

func (f approvalChargeFact) sameTarget(o approvalChargeFact) bool {
	return f.customer != "" && f.contract != "" && f.provider != "" && f.account != "" &&
		f.customer == o.customer && f.contract == o.contract && f.provider == o.provider && f.account == o.account
}

func (s *Server) approvalCustomerName(ws, customer string) *string {
	if customer == "" || s.orgs == nil {
		return nil
	}
	if _, _, err := s.orgs.Party(ws, customer); err != nil {
		return nil
	}
	return approvalString(s.orgLabel(ws, customer))
}

func approvalPreviousOf(fact approvalChargeFact, facts map[string]approvalChargeFact, superseded map[string]bool) (*approvalPrevious, error) {
	if fact.period == "" {
		return nil, nil
	}
	prior := billRunPrior(fact.period)
	matches := []approvalChargeFact{}
	for _, other := range facts {
		if other.approved && !superseded[other.bundle] && other.period == prior && fact.sameTarget(other) {
			matches = append(matches, other)
		}
	}
	if len(matches) != 1 {
		return nil, nil
	}
	previous, err := parseBillRunAmount(matches[0].amount)
	if err != nil {
		return nil, err
	}
	out := &approvalPrevious{Currency: matches[0].currency, Amount: previous.String()}
	if matches[0].currency != fact.currency {
		return out, nil
	}
	current, err := parseBillRunAmount(fact.amount)
	if err != nil {
		return nil, err
	}
	change := current.plus(previous, -1).String()
	out.Change = &change
	return out, nil
}

func approvalWithPrevious(rows []approvalRow, facts map[string]approvalChargeFact) error {
	superseded := map[string]bool{}
	for _, fact := range facts {
		if fact.supersedes != "" {
			superseded[fact.supersedes] = true
		}
	}
	for i := range rows {
		fact, ok := facts[rows[i].ID]
		if !ok {
			continue
		}
		previous, err := approvalPreviousOf(fact, facts, superseded)
		if err != nil {
			return errApprovalProjection
		}
		rows[i].Previous = previous
	}
	return nil
}

func (s *Server) finalApprovalContext(ws string, c financialFinalCandidate, facts map[string]approvalChargeFact) (approvalChargeFact, bool) {
	if s.documentERP == nil {
		return approvalChargeFact{}, false
	}
	_, result, err := s.documentERP.resultRecord(ws, c.ResultID, c.ResultDigest)
	if err != nil || result.Document.Workspace != ws {
		return approvalChargeFact{}, false
	}
	doc := result.Document
	charge, ok := s.financialCharges[doc.Request]
	fact, found := facts[doc.Request]
	if !ok || !found || !fact.approved || charge.Workspace != ws || charge.Digest != doc.RequestDigest || charge.Candidate != doc.Candidate || charge.CandidateDigest != doc.CandidateDigest || fact.customer == "" || fact.customer != result.Packet.Customer || fact.period == "" || fact.period != result.Packet.Period {
		return approvalChargeFact{}, false
	}
	candidate, err := s.chargeProducer.candidates.read(ws, doc.Candidate)
	if err == nil && candidate.Digest == doc.CandidateDigest && fact.contract != "" && candidate.Envelope.Input.Normalized.Binding.Contract == fact.contract && s.adjustmentDocumentCurrent(doc, candidate) {
		fact.request = doc.Request
	}
	return fact, true
}
