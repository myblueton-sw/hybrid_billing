package server

import (
	"fmt"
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
	return l.customerGrant(g, now)
}

type samplePortalRelease struct {
	digest, token string
	allocation    *portalAllocation
}
type portalAllocation struct {
	Contract, Service, Provider, Product, Scope, Method, Usage, Allocated, Unit string
}

func (l *sampleLedger) customerGrant(g portalGrant, now time.Time) (portalGrant, bool) {
	if g.Customer != portalCustomer || l.state.Tenant != g.Workspace+"/"+ledgerNames[0] {
		return portalGrant{}, false
	}
	sources := map[string]*sampleReceipt{}
	for i := range l.export.Sources {
		r := &l.export.Sources[i]
		if r.Profile == "msp" {
			sources[r.Account] = r
		}
	}
	plan, e := l.sharesThrough(len(portfolioPeriods) - 1)
	if e != nil {
		return portalGrant{}, false
	}
	for h, month := range slices.Backward(portfolioPeriods) {
		f := l.state.Months[month]
		if f.Published == nil || f.Published.After(now) || !f.Split || f.Final == nil {
			continue
		}
		for _, b := range f.Bills {
			if b.Customer != g.Customer {
				continue
			}
			for _, line := range b.Lines {
				var info *portalAllocation
				if l.export.Origin != "" {
					src := sources[line.Account]
					if src == nil || src.Meters == nil {
						return portalGrant{}, false
					}
					a := l.assignment(src, h, portfolioMapping{})
					r, m, x := l.evaluate(src, h, a, plan)
					if a.Customer != g.Customer || a.Contract != line.Contract || a.Service != line.Service || r.References[h] != line.Reference || m.Charge != line.Charge || m.Cost != line.Cost {
						return portalGrant{}, false
					}
					scope, method := resolvePolicy(a, l.policy(month), l.state.Overrides[month])
					units := func(n int64) string { return fmt.Sprintf("%d.%03d", n/1000, n%1000) }
					info = &portalAllocation{line.Contract, line.Service, src.Name, x.Product, scope, method, units(x.Used), units(x.SharedUnits), x.Unit}
				}
				original := f.Documents[line.Account]
				include := func(doc issuance.Snapshot, previous string, delta int64) bool {
					v := portalInvoice{Number: doc.Number, Issuer: l.name(), Period: month, Issued: doc.IssuedAt.Format(time.DateOnly), Currency: doc.Draft.Currency, Tax: "0", Total: doc.Draft.Total, Lines: []portalLine{{Service: line.Service + " · " + line.Contract, Amount: sampleAmount(line.Charge)}}}
					if delta != 0 {
						amount := sampleAmount(delta)
						if delta < 0 {
							amount = "-" + sampleAmount(-delta)
						}
						v.Lines = append(v.Lines, portalLine{Service: "Invoice correction", Amount: amount})
					}
					if doc.Draft.Customer != g.Customer || doc.Digest == "" || !validPortalInvoice(v, now) {
						return false
					}
					token := cycleDigest([]string{"member-invoice", g.Workspace, g.Customer, g.User, doc.Digest})
					g.Documents = append(g.Documents, portalRelease{Workspace: g.Workspace, Customer: g.Customer, Invoice: v, Replaces: previous, DownloadPermission: "document.download", DownloadFormat: "csv", DownloadRevision: doc.Number, sample: &samplePortalRelease{doc.Digest, token, info}})
					return true
				}
				if ch := f.Changes[line.Account]; ch.Replacement != nil && !include(*ch.Replacement, original.Number, ch.Delta) {
					return portalGrant{}, false
				}
				if !include(original, "", 0) {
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
