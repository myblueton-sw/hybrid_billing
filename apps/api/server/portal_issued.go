package server

import (
	"math/big"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

type issuedPortalScope struct {
	Workspace, Customer, Contract, Issuer, Period, Currency, Region string
	IssuerName, Draft, Approval, Snapshot                           string
}

func (scope issuedPortalScope) artifact() (string, error) {
	scope.Snapshot = ""
	return normalizedDigest(scope)
}

type issuedPortalPermit struct {
	User, MembershipVersion, Snapshot string
	Released, DownloadCSV             bool
}

func (scope issuedPortalScope) release(r *issuance.Registry, g portalGrant, permit issuedPortalPermit, now time.Time) (portalRelease, error) {
	var empty portalRelease
	if !permit.Released || permit.Snapshot != scope.Snapshot || permit.User != g.User || permit.MembershipVersion == "" || permit.MembershipVersion != g.MembershipVersion {
		return empty, errTaxEvidence
	}
	if g.Workspace != scope.Workspace || g.Customer != scope.Customer || g.Permission != "document.read" || !portalText(g.User) || now.Before(g.From) || !now.Before(g.Until) || !validPlanHash(scope.Snapshot) || !validPlanHash(scope.Approval) {
		return empty, errTaxEvidence
	}
	view, err := r.DocumentOf(scope.Workspace, scope.Draft)
	if err != nil {
		return empty, err
	}
	artifact, err := scope.artifact()
	if err != nil {
		return empty, err
	}
	return scope.project(view.Snapshot, g, permit, artifact, now)
}

func (scope issuedPortalScope) project(s issuance.Snapshot, g portalGrant, permit issuedPortalPermit, artifact string, now time.Time) (portalRelease, error) {
	var empty portalRelease
	d := s.Draft
	if s.Digest != scope.Snapshot || s.Workspace != scope.Workspace || s.Class != issuance.ClassSelf || s.External || s.Statutory || s.IssuerKind != issuance.KindSystem || s.Approver == "" || s.IssuedAt.After(now) || s.Region != scope.Region || d.ID != scope.Draft || d.Customer != scope.Customer || d.Contract != scope.Contract || d.Entity != scope.Issuer || d.Currency != scope.Currency || d.Original != "" || d.Detail == nil || d.Detail.Artifact != artifact {
		return empty, errTaxEvidence
	}
	scale, ok := selfCurrencyScale(d.Currency)
	if !ok || scale != d.Scale {
		return empty, errTaxEvidence
	}
	fixed := func(text string) (string, bool) {
		n, ok := new(big.Rat).SetString(text)
		if !ok || !portalAmount.MatchString(text) || n.Sign() < 0 {
			return "", false
		}
		value := n.FloatString(scale)
		exact, _ := new(big.Rat).SetString(value)
		return value, n.Cmp(exact) == 0
	}
	v := portalInvoice{Number: s.Number, Issuer: scope.IssuerName, Period: scope.Period, Issued: s.IssuedAt.UTC().Format(time.DateOnly), Currency: d.Currency}
	if v.Total, ok = fixed(d.Total); !ok {
		return empty, errTaxEvidence
	}
	tax := new(big.Rat)
	for _, l := range d.Lines {
		amount, ok := fixed(l.Amount)
		if !ok {
			return empty, errTaxEvidence
		}
		if l.Tax {
			n, _ := new(big.Rat).SetString(amount)
			tax.Add(tax, n)
		} else {
			v.Lines = append(v.Lines, portalLine{Service: l.Text, Amount: amount})
		}
	}
	v.Tax = tax.FloatString(scale)
	if !validPortalInvoice(v, now) {
		return empty, errTaxEvidence
	}
	revision, err := normalizedDigest(scope)
	if err != nil {
		return empty, err
	}
	release := portalRelease{Workspace: g.Workspace, Customer: g.Customer, State: "issued", Release: "released", Invoice: v}
	if permit.DownloadCSV {
		release.DownloadPermission, release.DownloadFormat, release.DownloadRevision = "document.download", "csv", revision
	}
	return release, nil
}

func (s *Server) scheduledRelease(g portalGrant, d portalRelease, now time.Time) (portalRelease, bool) {
	var empty portalRelease
	a := s.financialIssuance
	if a == nil || s.held() || s.checkpoint != nil && s.checkpoint.failed.Load() || d.State != "issued" || d.Workspace != g.Workspace || d.Customer != g.Customer || d.Replaces != "" || !validPlanHash(d.DraftDigest) || !validRequestID(d.Draft) {
		return empty, false
	}
	p := a.drafts[d.Draft]
	if p.Workspace != g.Workspace || p.Spec.ID != d.Draft || p.Application == nil || p.Digest != d.DraftDigest {
		return empty, false
	}
	digest, err := draftIntentDigest(p)
	if err != nil || digest != p.Digest {
		return empty, false
	}
	v, err := a.selfSnapshot(p)
	if err != nil || v.Number != d.Invoice.Number || v.Digest != d.DownloadRevision || !validPlanHash(v.Digest) {
		return empty, false
	}
	b := p.Application.Source.Basis
	spec := p.Application.Configuration.Spec
	if d.Invoice.Issuer != orgName(b.Document.IssuerLegalEntityID) || !selfSetup(spec) || b.Customer != g.Customer || !validPlanHash(b.TaxApproval) || b.Period != d.Invoice.Period || b.Subject.Currency != d.Invoice.Currency {
		return empty, false
	}
	scope := issuedPortalScope{Workspace: p.Workspace, Customer: b.Customer, Issuer: b.Document.IssuerLegalEntityID, IssuerName: d.Invoice.Issuer, Period: b.Period, Contract: b.Contract.ContractID, Currency: b.Subject.Currency, Region: spec.Region, Draft: d.Draft, Approval: b.TaxApproval, Snapshot: v.Digest}
	permit := issuedPortalPermit{User: g.User, MembershipVersion: g.MembershipVersion, Snapshot: v.Digest, Released: true, DownloadCSV: d.DownloadPermission == "document.download" && d.DownloadFormat == "csv"}
	release, err := scope.project(v, g, permit, b.TaxApproval, now)
	if err != nil {
		return empty, false
	}
	release.Draft, release.DraftDigest = d.Draft, d.DraftDigest
	return release, true
}
