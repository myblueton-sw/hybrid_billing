package server

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	customerPeriodCap     = 12
	customerIssuanceLater = "issuance_not_wired"
	customerTermsLater    = "issuance_payment_terms_not_wired"
	contractUnreadable    = "contract_unreadable"
)

type customerNamed struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type customerProfileRead struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Issuer   customerNamed  `json:"issuer"`
	Buyer    customerNamed  `json:"buyer"`
	Payer    *customerNamed `json:"payer"`
	Path     string         `json:"path"`
	Currency string         `json:"currency"`
	State    string         `json:"state"`
}

type customerHeader struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	Type        string                `json:"type"`
	Kind        string                `json:"party_kind"`
	Parent      *customerNamed        `json:"parent"`
	LegalEntity *customerNamed        `json:"legal_entity"`
	Profiles    []customerProfileRead `json:"billing_profiles"`
	Currencies  []string              `json:"currencies"`
}

type customerContractStatus struct {
	Contract string   `json:"contract"`
	Name     string   `json:"contract_name"`
	Status   string   `json:"status"`
	Blockers []string `json:"blockers"`
}

type customerSummary struct {
	Run          *customerRunRead         `json:"run"`
	Status       string                   `json:"status"`
	Contracts    []customerContractStatus `json:"contracts"`
	Adjusted     []billRunMoney           `json:"charge_after_adjustments,omitempty"`
	Charge       *[]customerMoney         `json:"charge"`
	Margin       *[]customerMargin        `json:"margin"`
	Waived       *[]billRunMoney          `json:"waived"`
	Partial      []string                 `json:"charge_partial,omitempty"`
	PrevPartial  []string                 `json:"previous_partial,omitempty"`
	ChargeAbsent string                   `json:"charge_absent,omitzero"`
	ChangeAbsent string                   `json:"change_absent,omitzero"`
	NextAction   *customerNextRead        `json:"next_action"`
}

type customerTermsRead struct {
	Revision   uint64         `json:"revision"`
	Seller     string         `json:"seller"`
	Path       string         `json:"path"`
	Components []componentRow `json:"components"`
}

type customerContractPanel struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Profile      string             `json:"billing_profile"`
	State        string             `json:"state"`
	Start        string             `json:"start,omitzero"`
	End          string             `json:"end,omitzero"`
	Currency     string             `json:"currency,omitzero"`
	Cycle        string             `json:"cycle,omitzero"`
	Terms        *customerTermsRead `json:"terms"`
	PaymentTerms customerState      `json:"payment_terms"`
}

type customerRecordRead struct {
	ID     string `json:"id"`
	Number int    `json:"number,omitzero"`
	Digest string `json:"digest"`
}

type customerLayerRead struct {
	Level string   `json:"level"`
	Rules []string `json:"rules"`
	Types []string `json:"types"`
}

type customerPricingRead struct {
	Contract  string              `json:"contract"`
	Candidate string              `json:"candidate"`
	Policy    string              `json:"policy"`
	Version   string              `json:"version"`
	Mode      string              `json:"mode"`
	Currency  string              `json:"currency"`
	CostBasis string              `json:"cost_basis"`
	Record    *customerRecordRead `json:"pricing_record"`
	Template  string              `json:"template,omitzero"`
	Layers    []customerLayerRead `json:"layers"`
}

type customerChargeMonth struct {
	Period    string          `json:"period"`
	RunClosed bool            `json:"run_closed"`
	Status    string          `json:"status"`
	Adjusted  []billRunMoney  `json:"charge_after_adjustments,omitempty"`
	Charge    []billRunMoney  `json:"charge"`
	Margin    []billRunMargin `json:"margin"`
	Waived    []billRunMoney  `json:"waived"`
	Partial   []string        `json:"charge_partial,omitempty"`
	Absent    string          `json:"charge_absent,omitzero"`
	Contracts []string        `json:"contracts"`
}

type customerApprovalRead struct {
	ID     string         `json:"id"`
	Kind   string         `json:"kind"`
	Status string         `json:"status"`
	Amount []billRunMoney `json:"amount"`
}

type customerSection[T any] struct {
	Rows      []T  `json:"rows"`
	Truncated bool `json:"truncated"`
}

type customerDetailBody struct {
	Schema       int                                   `json:"schema"`
	ReadOnly     bool                                  `json:"read_only"`
	Profile      *string                               `json:"profile"`
	Period       string                                `json:"period"`
	PeriodSource string                                `json:"period_source"`
	AmountBasis  string                                `json:"amount_basis"`
	CostRule     string                                `json:"cost_rule"`
	Customer     customerHeader                        `json:"customer"`
	Summary      *customerSummary                      `json:"summary,omitempty"`
	Contracts    []customerContractPanel               `json:"contracts"`
	Pricing      *[]customerPricingRead                `json:"pricing,omitempty"`
	Accounts     *customerSection[customerAccountRow]  `json:"accounts,omitempty"`
	AccountScan  customerScanRead                      `json:"account_scan"`
	Charges      *customerSection[customerChargeMonth] `json:"charges,omitempty"`
	Approvals    *[]customerApprovalRead               `json:"approvals,omitempty"`
	Invoices     customerState                         `json:"invoices"`
	Inquiries    customerState                         `json:"inquiries"`
	Omitted      []string                              `json:"omitted_sections"`
}

func (s *Server) customerNamed(workspace, id string) *customerNamed {
	if id == "" {
		return nil
	}
	return &customerNamed{ID: id, Name: s.orgLabel(workspace, id)}
}

func (s *Server) customerHeaderOf(workspace string, book customerBook, party customerEntry) customerHeader {
	out := customerHeader{ID: party.id, Name: party.name, Type: party.kind, Kind: party.partyKind, Parent: s.customerNamed(workspace, party.parent),
		LegalEntity: s.customerNamed(workspace, party.entity), Profiles: []customerProfileRead{}, Currencies: []string{}}
	seen := map[string]bool{}
	for _, p := range book.profilesOf(party.id) {
		out.Profiles = append(out.Profiles, customerProfileRead{ID: p.ID, Name: s.orgLabel(workspace, p.ID), Issuer: *s.customerNamed(workspace, p.IssuerID), Buyer: *s.customerNamed(workspace, p.BuyerID),
			Payer: s.customerNamed(workspace, p.PayerID), Path: string(p.Path), Currency: p.Currency, State: string(p.State)})
		if p.State == organizations.Active && !seen[p.Currency] {
			seen[p.Currency] = true
			out.Currencies = append(out.Currencies, p.Currency)
		}
	}
	sort.Strings(out.Currencies)
	return out
}

func (s *Server) customerContractPanels(workspace string, contracts []*contractMeta, now time.Time) []customerContractPanel {
	out := []customerContractPanel{}
	today := contractToday(now)
	for _, m := range contracts {
		panel := customerContractPanel{ID: m.id, Name: m.name, Profile: m.profile, PaymentTerms: customerState{State: customerUnavailable, Reason: customerTermsLater}}
		if row, _, err := s.contractRow(m, today); err != nil {
			panel.State = contractUnreadable
		} else {
			panel.State, panel.Start, panel.End, panel.Currency, panel.Cycle = row.State, row.Started, row.Ended, row.Currency, row.Cycle
		}
		if terms := s.contractTerms(m); len(terms) > 0 {
			last := terms[len(terms)-1]
			panel.Terms = &customerTermsRead{Revision: last.Revision, Seller: last.Seller, Path: last.Path, Components: last.Components}
		}
		out = append(out, panel)
	}
	return out
}

func customerLayers(policy rating.Policy) []customerLayerRead {
	out := []customerLayerRead{}
	for _, level := range []rating.Level{rating.SKU, rating.Service, rating.Contract, rating.Group, rating.Default} {
		layer := customerLayerRead{Level: string(level), Rules: []string{}, Types: []string{}}
		for _, rule := range policy.Rules {
			if rule.Level != level {
				continue
			}
			layer.Rules = append(layer.Rules, rule.ID)
			if t := string(rule.Type); !contains(layer.Types, t) {
				layer.Types = append(layer.Types, t)
			}
		}
		if len(layer.Rules) > 0 {
			out = append(out, layer)
		}
	}
	return out
}

func (s *Server) customerPricingOf(workspace, period string, contracts []*contractMeta) ([]customerPricingRead, error) {
	out := []customerPricingRead{}
	for _, m := range contracts {
		_, current, _, err := s.billRunTargetCandidates(workspace, m.id, period)
		if err != nil {
			return nil, err
		}
		for _, ref := range current {
			in := ref.view.Envelope.Input
			read := customerPricingRead{Contract: m.id, Candidate: ref.id, Policy: in.Policy.ID, Version: in.Policy.Version, Mode: in.Policy.Mode, Currency: in.Policy.Currency,
				CostBasis: string(in.Policy.CostBasis), Layers: customerLayers(in.Policy)}
			if record := in.Normalized.Pricing; record != nil {
				read.Record = &customerRecordRead{ID: record.Proposal.ID, Number: record.Proposal.Number, Digest: record.Digest}
			}
			if in.Template != nil {
				read.Template = in.Template.ID
			}
			out = append(out, read)
		}
	}
	return out, nil
}

func (s *Server) customerApprovalsOf(workspace, customer string, contracts []*contractMeta) ([]customerApprovalRead, error) {
	rows, err := s.approvalRows(workspace)
	if err != nil {
		return nil, err
	}
	owned := map[string]bool{}
	for _, m := range contracts {
		owned[m.id] = true
	}
	store := &s.chargeProducer.candidates
	out := []customerApprovalRead{}
	for _, row := range rows {
		binding, ok := s.financialCharges[row.ID]
		if !ok || binding.Workspace != workspace {
			continue
		}
		store.mu.Lock()
		record, held := store.records[[2]string{workspace, binding.Candidate}]
		store.mu.Unlock()
		if !held || !owned[record.use.contract] {
			continue
		}
		read := customerApprovalRead{ID: row.ID, Kind: row.Kind, Status: row.Status, Amount: []billRunMoney{}}
		for _, amount := range row.Amounts {
			if amount.Candidate != nil {
				read.Amount = append(read.Amount, billRunMoney{Currency: amount.Currency, Amount: *amount.Candidate})
			}
		}
		out = append(out, read)
	}
	return out, nil
}

func (s *Server) customerChargesOf(workspace string, contracts []*contractMeta, customer string, now time.Time) (customerSection[customerChargeMonth], error) {
	out := customerSection[customerChargeMonth]{Rows: []customerChargeMonth{}}
	ids, err := s.closing.registry.Cycles(workspace)
	if err != nil {
		return out, err
	}
	periods := []string{}
	for _, id := range ids {
		v, err := s.closing.registry.CycleOf(workspace, id)
		if err != nil {
			return out, err
		}
		periods = append(periods, v.Cycle.Period)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(periods)))
	if len(periods) > customerPeriodCap {
		periods, out.Truncated = periods[:customerPeriodCap], true
	}
	only := map[string]bool{}
	for _, m := range contracts {
		only[m.id] = true
	}
	for _, period := range periods {
		p, err := s.customerPeriodOf(workspace, period, now, only)
		if err != nil {
			return out, err
		}
		rows := p.rows[customer]
		month := customerChargeMonth{Period: period, Status: customerStatusOf(p, rows), Charge: []billRunMoney{}, Margin: []billRunMargin{}, Waived: []billRunMoney{}, Contracts: []string{}}
		month.RunClosed = p.closed
		if len(rows) == 0 {
			month.Absent = absentNotInRun
		} else if totals, err := customerFiguresOf(rows); err != nil {
			return out, err
		} else if totals.blocked {
			month.Absent, month.Waived, month.Partial = adjustmentUnavailable, totals.waived, totals.partial
		} else if !totals.calculated {
			month.Absent = absentNotCalculated
		} else {
			if totals.allWaived {
				month.Absent = absentWaived
			}
			month.Adjusted = totals.adjusted
			month.Charge, month.Margin, month.Waived = totals.money, totals.margins, totals.waived
			if len(totals.partial) > 0 {
				month.Partial = totals.partial
			}
		}
		for _, r := range rows {
			month.Contracts = append(month.Contracts, r.row.Contract)
		}
		out.Rows = append(out.Rows, month)
	}
	return out, nil
}

func (s *Server) customerDetail(workspace string, answer identity.Answer, id string, q customerQuery, now time.Time) (customerDetailBody, error) {
	book, err := s.customerBookOf(workspace)
	if err != nil {
		return customerDetailBody{}, err
	}
	party, found := book.byID[id]
	if !found {
		return customerDetailBody{}, errCustomerNotFound
	}
	if err := s.customerPeriod(workspace, &q, now); err != nil {
		return customerDetailBody{}, err
	}
	rights := s.customerRights(answer)
	contracts := book.contracts[id]
	body := customerDetailBody{Schema: 1, ReadOnly: true, Profile: s.workspaceProfile(workspace), Period: q.period, PeriodSource: q.source, AmountBasis: releasedChargeBasis, CostRule: billRunCostRule,
		Customer: s.customerHeaderOf(workspace, book, party), Contracts: s.customerContractPanels(workspace, contracts, now),
		AccountScan: customerScanRead{Scanned: book.accounts.scanned, Stopped: book.accounts.stopped, Budget: customerAccountScan},
		Invoices:    customerState{State: customerUnavailable, Reason: customerIssuanceLater}, Inquiries: customerState{State: customerUnavailable, Reason: customerCasesPending}, Omitted: rights.omitted()}
	if rights.money {
		if err := s.customerMoneySections(workspace, id, q.period, contracts, book, rights, now, &body); err != nil {
			return customerDetailBody{}, err
		}
	}
	if rights.pricing && s.chargeProducer != nil {
		pricing, err := s.customerPricingOf(workspace, q.period, contracts)
		if err != nil {
			return customerDetailBody{}, err
		}
		body.Pricing = &pricing
	}
	if rights.approvals && s.chargeProducer != nil {
		approvals, err := s.customerApprovalsOf(workspace, id, contracts)
		if err != nil {
			return customerDetailBody{}, err
		}
		body.Approvals = &approvals
	}
	return body, nil
}

func (s *Server) customerMoneySections(workspace, id, period string, contracts []*contractMeta, book customerBook, rights customerRights, now time.Time, body *customerDetailBody) error {
	current, err := s.customerPeriodOf(workspace, period, now, nil)
	if err != nil {
		return err
	}
	only := map[string]bool{}
	for _, m := range contracts {
		only[m.id] = true
	}
	previous, err := s.customerPeriodOf(workspace, billRunPrior(period), now, only)
	if err != nil {
		return err
	}
	figures, err := customerMoneyOf(current, previous, id)
	if err != nil {
		return err
	}
	standing, err := s.customerStandingOf(workspace, period, contracts)
	if err != nil {
		return err
	}
	summary := &customerSummary{Status: customerStatusOf(current, current.rows[id]), Contracts: []customerContractStatus{}, Adjusted: figures.adjusted, Charge: figures.charge, Margin: figures.margin,
		Waived: figures.waived, Partial: figures.partial, PrevPartial: figures.previousPartial, ChargeAbsent: figures.chargeAbsent, ChangeAbsent: figures.changeAbsent, NextAction: customerNextOf(current, id, standing, current.rows[id])}
	if current.exists {
		summary.Run = &customerRunRead{Cycle: current.cycle, Status: current.status}
	}
	for _, r := range current.rows[id] {
		summary.Contracts = append(summary.Contracts, customerContractStatus{Contract: r.row.Contract, Name: r.row.Name, Status: r.row.Status, Blockers: r.row.Blockers})
	}
	body.Summary = summary
	facts, err := s.customerChargeFactsOf(workspace, id, period, contracts)
	if err != nil {
		return err
	}
	list := book.accountsOf(id, period, facts)
	charges, err := s.customerChargesOf(workspace, contracts, id, now)
	if err != nil {
		return err
	}
	body.Charges = &charges
	if rights.data {
		months := []string{}
		for _, month := range charges.Rows {
			months = append(months, month.Period)
		}
		if len(months) == 0 {
			months = []string{period}
		}
		index := s.customerDataOf(workspace)
		for i := range list.rows {
			list.rows[i].Data = []customerAccountData{}
			for _, month := range months {
				list.rows[i].Data = append(list.rows[i].Data, customerAccountData{Period: month, State: index.state(list.rows[i].ID, month)})
			}
		}
	}
	for i := range list.rows {
		list.rows[i].Name = s.orgLabel(workspace, list.rows[i].ID)
	}
	body.Accounts = &customerSection[customerAccountRow]{Rows: list.rows, Truncated: list.truncated}
	return nil
}
