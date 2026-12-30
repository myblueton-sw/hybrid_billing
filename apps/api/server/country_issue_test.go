package server

import (
	"fmt"
	"math/big"
	"reflect"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
)

type countryDetails map[string]issuance.DetailFacts

func (facts countryDetails) Detail(ws, id string) (issuance.DetailFacts, error) {
	v, ok := facts[id]
	if !ok || ws != SampleWorkspace {
		return issuance.DetailFacts{}, errTaxEvidence
	}
	return v, nil
}

type countrySeries struct {
	registry *issuance.Registry
	facts    countryDetails
	kind     issuance.Kind
	series   issuance.Series
	count    int
}

func countryHuman(name string) issuance.Actor {
	return issuance.Actor{ID: name, Kind: issuance.KindHuman}
}

func newCountrySeries(t *testing.T, region, contract string, now time.Time) *countrySeries {
	t.Helper()
	c := &countrySeries{facts: countryDetails{}}
	c.kind = issuance.Kind{ID: "invoice-" + region, Region: region[:2], Class: issuance.ClassSelf, Tax: "synthetic-tax", Zone: "UTC", Languages: []string{"en"}}
	c.series = issuance.Series{ID: "series-" + region, Kind: c.kind.ID, Prefix: region + "-", Width: 6, First: 1}
	resolver := cycleResolver{agreement: contract}
	r, err := issuance.NewRegistry(issuance.Config{Fields: resolver, Terms: resolver, Details: c.facts, Renderer: unavailableIssuanceContent{}, Zones: time.LoadLocation}, issuance.Limits{Workspaces: 1, Kinds: 1, Drafts: 16, Documents: 16, Numbers: 16, Attempts: 3, Downloads: 3, Lease: 10 * time.Minute}, func() time.Time { return now })
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(err)
	c.registry = r
	maker, reviewer := countryHuman("definer"), countryHuman("reviewer")
	_, err = r.Define(SampleWorkspace, c.kind, maker)
	must(err)
	_, err = r.ApproveKind(SampleWorkspace, c.kind.ID, reviewer)
	must(err)
	_, err = r.ProposeSeries(SampleWorkspace, c.series, maker)
	must(err)
	_, err = r.ApproveSeries(SampleWorkspace, c.series.ID, reviewer)
	must(err)
	return c
}

func (c *countrySeries) checkCount(t *testing.T) {
	t.Helper()
	rows, err := c.registry.Numbers(SampleWorkspace, c.series.ID)
	if err != nil || len(rows) != c.count {
		t.Fatal("number history", len(rows), c.count, err)
	}
}

func (c *countrySeries) blocked(t *testing.T, id, digest string) {
	t.Helper()
	actor := issuance.Actor{ID: "country-run", Kind: issuance.KindSystem}
	if _, err := c.registry.IssueApprovedSystem(SampleWorkspace, id, digest, actor); err != issuance.ErrNotFound {
		t.Fatal("unexpected draft for blocked evidence", err)
	}
	c.checkCount(t)
}

func (c *countrySeries) issue(t *testing.T, cases *countryInvoices, id string, v taxPreview) {
	t.Helper()
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s := v.Evidence.Scope
	scale := *v.Evidence.Profile.Scale
	total := v.Calculation.Total
	source := financialIssuanceSource{Schema: selfSchema, Workspace: s.Workspace, Customer: s.Customer, Period: "2026-10", Scale: scale}
	source.Subject.Currency, source.Subject.Amount = s.Currency, "20000"
	source.Contract.ContractID = s.Contract
	source.Document.IssuerLegalEntityID = s.Issuer
	evidence, err := normalizedDigest(v)
	must(err)
	scope := issuedPortalScope{IssuerName: "Example Cloud " + c.kind.Region, Workspace: s.Workspace, Customer: s.Customer, Issuer: s.Issuer, Contract: s.Contract, Period: source.Period, Currency: s.Currency, Region: c.kind.Region, Draft: id, Approval: evidence}
	approval, err := scope.artifact()
	must(err)
	for i, l := range v.Calculation.Lines {
		source.Rows = append(source.Rows, financialERPResultRow{ID: fmt.Sprintf("service-%d", i), Line: l.ID, Net: "10000", Tax: "0"})
	}
	err = applyScaledSelfTax(&source, approval, v)
	if total == nil {
		if err == nil {
			t.Fatal("unresolved evidence accepted")
		}
		c.blocked(t, id, evidence)
		return
	}
	must(err)
	expected := portalInvoice{Number: fmt.Sprintf("%s%06d", c.series.Prefix, c.count+1), Issuer: scope.IssuerName, Period: source.Period, Issued: cases.now.Format(time.DateOnly), Currency: s.Currency, Tax: countryAmount(total.Tax, scale), Total: countryAmount(total.Gross, scale)}
	var rows []issuance.NetRow
	labels := []string{"Cloud compute", "Cloud storage"}
	for i, l := range v.Calculation.Lines {
		rows = append(rows, issuance.NetRow{ID: l.ID, Amount: correctionFormat(big.NewInt(l.Split.Net), scale)})
		expected.Lines = append(expected.Lines, portalLine{Service: labels[i], Amount: countryAmount(l.Split.Net, scale)})
	}
	_, facts, err := issuance.NetDetail(s.Workspace, approval, s.Currency, scale, rows)
	must(err)
	c.facts[approval] = facts
	d, err := issuanceDraftFromEvidence(c.kind, selfMode, selfProfile, source, id, "en")
	must(err)
	index := 0
	for i, l := range d.Lines {
		if !l.Tax {
			d.Lines[i].Text = labels[index]
			index++
		}
	}
	r := c.registry
	draft, err := r.Submit(s.Workspace, d, countryHuman("submitter"))
	must(err)
	system := issuance.Actor{ID: "country-run", Kind: issuance.KindSystem}
	issue := func(digest string) (issuance.DocumentView, error) {
		return r.IssueApprovedSystem(s.Workspace, id, digest, system)
	}
	refuse := func(digest, reason string) {
		t.Helper()
		if _, err := issue(digest); err != (issuance.Refusal{Reason: reason}) {
			t.Fatal("expected", reason, err)
		}
		c.checkCount(t)
	}
	refuse(draft.Digest, issuance.ReasonNotApproved)
	_, err = r.Approve(s.Workspace, id, draft.Digest, countryHuman("approver"))
	must(err)
	refuse(evidence, issuance.ReasonDigestChanged)
	doc, err := issue(draft.Digest)
	must(err)
	c.count++
	c.checkCount(t)
	refuse(evidence, issuance.ReasonDigestChanged)
	retry, err := issue(draft.Digest)
	must(err)
	if retry.Snapshot.Digest != doc.Snapshot.Digest || doc.Snapshot.Number != expected.Number {
		t.Fatal("retry or numbering")
	}
	c.checkCount(t)
	scope.Snapshot = doc.Snapshot.Digest
	g := &cases.grant
	permit := issuedPortalPermit{User: SampleMember, MembershipVersion: "1", Snapshot: scope.Snapshot, Released: true}
	readOnly, err := scope.release(r, *g, permit, cases.now)
	must(err)
	if portalDownloadKey(*g, readOnly, "") != "" {
		t.Fatal("read grant allowed CSV")
	}
	permit.DownloadCSV = true
	for _, change := range []func(*issuedPortalPermit){
		func(p *issuedPortalPermit) { p.User = "foreign" },
		func(p *issuedPortalPermit) { p.MembershipVersion = "2" },
		func(p *issuedPortalPermit) { p.Released = false },
		func(p *issuedPortalPermit) { p.Snapshot = evidence },
	} {
		bad := permit
		change(&bad)
		if _, err := scope.release(r, *g, bad, cases.now); err == nil {
			t.Fatal("release permit mismatch")
		}
	}
	for _, change := range []func(*issuedPortalScope){
		func(x *issuedPortalScope) { x.Customer = "other" },
		func(x *issuedPortalScope) { x.Workspace = "other" },
		func(x *issuedPortalScope) { x.Issuer = "other" },
		func(x *issuedPortalScope) { x.Contract = "other" },
		func(x *issuedPortalScope) { x.Period = "2026-09" },
		func(x *issuedPortalScope) { x.Snapshot = evidence },
		func(x *issuedPortalScope) { x.IssuerName = "changed" },
	} {
		bad := scope
		change(&bad)
		if _, err := bad.release(r, *g, permit, cases.now); err == nil {
			t.Fatal("scope mismatch")
		}
	}
	release, err := scope.release(r, *g, permit, cases.now)
	must(err)
	if !reflect.DeepEqual(release.Invoice, expected) {
		t.Fatal("issued projection", release.Invoice, expected)
	}
	g.Documents = append(g.Documents, release)
	cases.Issued = append(cases.Issued, expected)
}
