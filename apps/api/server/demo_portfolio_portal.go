package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"slices"
	"time"
)

func (s *Server) trainingPortal() bool {
	return s.issuanceDemo() && s.simulation != nil && s.cfg.PortalPublication == "" && s.cfg.AWSCostAccount == ""
}

func (s *Server) portfolioMember(active session, a identity.Answer, user string) bool {
	return s.trainingPortal() && active.directDemo && !active.alternateSample && a.Workspace() == SampleWorkspace && a.Kind() == identity.Human && a.Role() == identity.Member && a.User() == user && a.MembershipVersion() == 1 && !s.held()
}

func (s *Server) invoiceGrant(active session, a identity.Answer) (portalGrant, bool) {
	now := s.clock()
	if !s.trainingPortal() {
		return s.selectPortalGrant(readPortalGrants(s.publicationPath()), a.Workspace(), a.User(), a.MembershipVersion(), now)
	}
	if !s.portfolioMember(active, a, SampleMember) {
		return portalGrant{}, false
	}
	l, e := s.simulation.ledger(active, now)
	if e != nil {
		return portalGrant{}, false
	}
	g := portalGrant{Workspace: SampleWorkspace, User: SampleMember, MembershipVersion: "1", Customer: portalCustomer, Recipient: portfolioCustomer(1), Permission: "document.read", From: l.state.Collected, Until: active.created.Add(sessionAbsolute)}
	if !now.Before(g.Until) {
		return portalGrant{}, false
	}
	for _, month := range slices.Backward(portfolioPeriods) {
		f := l.state.Months[month]
		if f.Published == nil || f.Published.After(now) {
			continue
		}
		for _, b := range f.Bills {
			if b.Customer != portalCustomer {
				continue
			}
			for _, line := range b.Lines {
				include := func(doc issuance.Snapshot, previous string) bool {
					v := portalInvoice{Number: doc.Number, Issuer: l.name(), Period: month, Issued: doc.IssuedAt.Format(time.DateOnly), Currency: doc.Draft.Currency, Tax: "0", Total: doc.Draft.Total, Lines: []portalLine{{Service: line.Service + " · " + line.Contract + " · " + line.Account, Amount: doc.Draft.Total}}}
					if doc.Draft.Customer != g.Customer || !validPortalInvoice(v, now) {
						return false
					}
					g.Documents = append(g.Documents, portalRelease{Workspace: g.Workspace, Customer: g.Customer, Invoice: v, Replaces: previous, DownloadPermission: "document.download", DownloadFormat: "csv", DownloadRevision: doc.Number})
					return true
				}
				original := f.Documents[line.Account]
				if r := f.Changes[line.Account].Replacement; r != nil && !include(*r, original.Number) {
					return portalGrant{}, false
				}
				if !include(original, "") {
					return portalGrant{}, false
				}
			}
		}
	}
	return g, true
}

func (l *sampleLedger) pending() []ledgerInvoice {
	rows := []ledgerInvoice{}
	for _, month := range portfolioPeriods {
		f := l.state.Months[month]
		for _, b := range f.Bills {
			for _, line := range b.Lines {
				if c, ok := f.Changes[line.Account]; ok && c.Replacement == nil {
					rows = append(rows, f.invoice(month, b, line))
				}
			}
		}
	}
	return rows
}
