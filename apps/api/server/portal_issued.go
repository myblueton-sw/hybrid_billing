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
	s := view.Snapshot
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
