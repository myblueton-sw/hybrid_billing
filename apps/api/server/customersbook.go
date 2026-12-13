package server

import (
	"errors"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
)

const (
	customerExternal = "external_customer"
	customerInternal = "internal_unit"
	customerGroup    = "group_entity"
	customerAll      = "all"

	customerCasesPending = "cases_not_wired"

	sectionMoney     = "money"
	sectionData      = "account_data"
	sectionPricing   = "pricing"
	sectionApprovals = "approvals"
)

var customerTypeSets = map[string][]string{
	customerExternal: {customerExternal},
	customerInternal: {customerInternal},
	customerGroup:    {customerGroup},
	customerAll:      {customerExternal, customerGroup, customerInternal},
}

var customerProfileDefault = map[string]string{
	string(organizations.ProfileMSP):              customerExternal,
	string(organizations.ProfileSingleEnterprise): customerInternal,
	string(organizations.ProfileGroup):            customerAll,
}

var errCustomerCap = errors.New("organization listing above the pre-launch cap")

type customerEntry struct {
	id, name, kind, partyKind, parent, entity string
}

type customerBook struct {
	parties   []customerEntry
	byID      map[string]customerEntry
	isParty   map[string]bool
	profiles  []organizations.BillingProfile
	contracts map[string][]*contractMeta
	accounts  customerAccountScanResult
}

type customerRights struct {
	money, data, pricing, approvals bool
}

func (r customerRights) omitted() []string {
	out := []string{}
	for _, section := range []struct {
		name string
		ok   bool
	}{{sectionMoney, r.money}, {sectionData, r.data}, {sectionPricing, r.pricing}, {sectionApprovals, r.approvals}} {
		if !section.ok {
			out = append(out, section.name)
		}
	}
	return out
}

func (s *Server) anyRight(answer identity.Answer, kind string, fields []string, actions ...gate.Action) bool {
	for _, action := range actions {
		if s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: action, Kind: kind, Fields: fields, Resource: gate.Resource{WorkspaceID: answer.Workspace()}}).Allowed {
			return true
		}
	}
	return false
}

func (s *Server) customerRights(answer identity.Answer) customerRights {
	return customerRights{
		money:     s.anyRight(answer, gate.InstallationKind, nil, closingReadRights...),
		data:      s.chargeProducer != nil && s.chargeProducer.normal != nil && s.anyRight(answer, gate.InstallationKind, nil, gate.NormalizeRights()...),
		pricing:   s.anyRight(answer, pricingauthority.ResourceKind, []string{pricingauthority.EvidenceField}, gate.ViewCost),
		approvals: s.anyRight(answer, approvalKind, []string{approvalField}, gate.View),
	}
}

func (s *Server) customerBookOf(workspace string) (customerBook, error) {
	parties, errParties := s.orgs.Parties(workspace)
	profiles, errProfiles := s.orgs.BillingProfiles(workspace)
	if err := errors.Join(errParties, errProfiles); err != nil {
		return customerBook{}, err
	}
	if len(parties) > orgCap || len(profiles) > orgCap {
		return customerBook{}, errCustomerCap
	}
	buyers := map[string]bool{}
	for _, p := range profiles {
		if p.Path == organizations.ExternalInvoice && p.State == organizations.Active {
			buyers[p.BuyerID] = true
		}
	}
	book := customerBook{byID: map[string]customerEntry{}, isParty: map[string]bool{}, profiles: profiles, contracts: map[string][]*contractMeta{}}
	for _, p := range parties {
		party := customerEntry{id: p.ID, name: s.orgLabel(workspace, p.ID), partyKind: string(p.Kind), parent: p.ParentID, kind: customerInternal, entity: p.ParentID}
		if p.Kind == organizations.LegalEntity {
			party.kind, party.entity = customerGroup, p.ID
			if buyers[p.ID] {
				party.kind = customerExternal
			}
		}
		book.parties = append(book.parties, party)
		book.byID[p.ID], book.isParty[p.ID] = party, true
	}
	for _, m := range s.workspaceContracts(workspace) {
		if customer := s.billRunCustomer(workspace, m.id); customer != "" {
			book.contracts[customer] = append(book.contracts[customer], m)
		}
	}
	scan, err := s.customerAccountScan(workspace, book.isParty)
	if err != nil {
		return customerBook{}, err
	}
	book.accounts = scan
	return book, nil
}

func (b customerBook) profilesOf(customer string) []organizations.BillingProfile {
	out := []organizations.BillingProfile{}
	for _, p := range b.profiles {
		if p.BuyerID == customer {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(a, c int) bool { return out[a].ID < out[c].ID })
	return out
}
