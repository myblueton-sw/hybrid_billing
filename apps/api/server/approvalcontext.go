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
	customer string
	period   string
	currency string
	amount   string
	approved bool
}

func (s *Server) approvalChargeFact(ws string, b financialChargeBinding, v approvals.RequestView) approvalChargeFact {
	fact := approvalChargeFact{currency: v.Subject.Currency, amount: v.Subject.Amount, approved: v.State == approvals.StateApproved}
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
	return fact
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

func approvalPreviousOf(fact approvalChargeFact, facts map[string]approvalChargeFact) (*approvalPrevious, error) {
	if fact.customer == "" || fact.period == "" {
		return nil, nil
	}
	prior := billRunPrior(fact.period)
	sums := map[string]billRunAmount{}
	for _, other := range facts {
		if !other.approved || other.customer != fact.customer || other.period != prior {
			continue
		}
		amount, err := parseBillRunAmount(other.amount)
		if err != nil {
			return nil, err
		}
		sum, ok := sums[other.currency]
		if !ok {
			sum = billRunZero()
		}
		sums[other.currency] = sum.plus(amount, 1)
	}
	if previous, ok := sums[fact.currency]; ok {
		current, err := parseBillRunAmount(fact.amount)
		if err != nil {
			return nil, err
		}
		change := current.plus(previous, -1).String()
		return &approvalPrevious{Currency: fact.currency, Amount: previous.String(), Change: &change}, nil
	}
	if len(sums) != 1 {
		return nil, nil
	}
	for currency, previous := range sums {
		return &approvalPrevious{Currency: currency, Amount: previous.String()}, nil
	}
	return nil, nil
}

func approvalWithPrevious(rows []approvalRow, facts map[string]approvalChargeFact) error {
	for i := range rows {
		fact, ok := facts[rows[i].ID]
		if !ok {
			continue
		}
		previous, err := approvalPreviousOf(fact, facts)
		if err != nil {
			return errApprovalProjection
		}
		rows[i].Previous = previous
	}
	return nil
}
