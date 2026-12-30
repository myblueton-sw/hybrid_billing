package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSelfInvoiceFromApprovedCharge(t *testing.T) {
	runSelfIssue(t, false, false)
}

func TestInvoiceTaxSelfIssue(t *testing.T) {
	runSelfIssue(t, true, false)
}
func TestInvoiceTaxDiscountedSelfIssue(t *testing.T) {
	runSelfIssue(t, true, true)
}

func runSelfIssue(t *testing.T, taxed, discount bool) {
	runRegionalIssue(t, taxed, discount, "")
}

func runRegionalIssue(t *testing.T, taxed, discount bool, currency string) {
	t.Helper()
	var j *journeySetup
	f, requester, decider, digest := chargeWorldFor(t, currency, func(f world) { j = completeJourneySetup(t, f, "", true) })
	if f.s.automation != nil {
		currency = f.s.sampleCurrency()
	}
	const id = "self-charge"
	r := chargeRequest(f, requester, id, digest)
	f.ok(t, "request", r, approvals.StatePending, "")
	hash := field(r, "digest")
	f.ok(t, "approve", f.run(decider, "financial_charge.approve", id, map[string]string{"digest": hash}), approvals.StateApproved, "")
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login, MemberLogin} {
		for _, v := range f.s.sessions.byLogin(login) {
			f.s.endProbe(v)
		}
	}
	w := issuedWorld{f: f, j: j, reviewer: provisionJourneyDrafts(t, f, j), draft: "self-draft"}
	gross, net, tax := "15", "13.64", "1.36"
	if discount {
		gross, net, tax = "13.5", "12.27", "1.23"
	}
	if currency == "KRW" {
		net, tax = "14", "1"
	}
	if f.s.automation != nil {
		switch currency {
		case "USD":
			net, tax = "13.86", "1.14"
		case "AED":
			net, tax = "14.28", "0.72"
		case "SAR":
			net, tax = "13.04", "1.96"
		}
	}
	var h *taxFixture
	if taxed {
		h = prepareSelfTax(t, f, id, hash, discount)
		f.must(inputAuthorityAs(f, f.as(MemberLogin), func() error {
			ctx, err := f.s.financialIssuance.draftContextEvidence(SampleWorkspace, SampleMember, id, hash)
			if err == nil && ctx.Fields["total"] != gross {
				t.Errorf("context total %s", ctx.Fields["total"])
			}
			return err
		}))
	}
	f.ok(t, "submit", draftRun(f, f.as(MemberLogin), "issuance_draft.submit", w.draft, journeySubmission(j.configuration, id, hash)), "submitted", "")
	p := f.s.financialIssuance.drafts[w.draft]
	src, err := draftOriginSource(p)
	f.must(err)
	if src.Basis.Result != "" || src.Basis.ApplicationReceipt != "" || src.Basis.Schema != selfSchema || p.Draft.Total != gross {
		t.Fatal("incorrect self source")
	}
	if taxed {
		d := p.Draft.Detail
		if d == nil || d.Rows != 2 || d.Total != net || len(p.Draft.Lines) != map[bool]int{true: 3, false: 4}[currency == "KRW"] || src.Basis.Net != net || src.Basis.Tax != tax || src.Basis.TaxApproval != d.Artifact {
			t.Fatal("net detail", src.Basis.Net, src.Basis.Tax)
		}
		if _, err := (taxDetails{f.s}).Detail("other", d.Artifact); err == nil {
			t.Fatal("foreign detail")
		}
		if !slices.Contains(src.Basis.Contributors, SampleAdmin2) {
			t.Fatal("missing preparer")
		}
	}
	w.contract, w.period = src.Basis.Contract.ContractID, src.Basis.Period
	closingCalendar(t, f)
	w.cycle = closingCycle(t, f, w.period, w.contract, "sample-contract-03")
	w.approveDraft(t)
	j.grant(t, f, "issuance_draft_authority", draftauthority.Inspect, SampleAdmin)
	admin := f.as(AdminLogin)
	complete := item(w.contract, closing.StageApprove)
	complete["approval"] = id
	f.ok(t, "approve item", closingRun(f, admin, closingOpItemComplete, w.cycle, complete), closing.ItemDone, "")
	fields := issueFields(w.contract, w.draft, p.Digest)
	f.code(t, "missing issuance right", issueRun(f, admin, w.cycle, fields), 403, string(commands.PermissionDenied))
	if _, err := f.s.financialIssuance.selfSnapshot(p); err == nil {
		t.Fatal("issued without permission")
	}
	period, err := time.Parse("2006-01", w.period)
	f.must(err)
	month, err := gate.NewMonth(period.Year(), int(period.Month()))
	f.must(err)
	terms := gate.Terms{Action: gate.Issue, Kind: draftauthority.ResourceKind, Period: gate.Months(month, month+1), Scope: gate.Scope{WorkspaceID: SampleWorkspace, Customer: gate.One(src.Basis.Customer), LegalEntity: gate.One(src.Basis.Document.IssuerLegalEntityID), Contract: gate.One(w.contract)}}
	now := f.s.clock()
	valid := gate.Validity{NotBefore: now, NotAfter: now.Add(time.Hour)}
	f.must(f.s.admin.AddGrant(gate.Grant{ID: "self-console", ClientID: ConsoleClient, Terms: terms, Validity: valid}))
	f.must(f.s.admin.AddGrant(gate.Grant{ID: "self-issuer", SubjectID: SampleAdmin, Terms: terms, Validity: valid}))
	if f.s.automation != nil {
		f.must(f.s.admin.AddGrant(gate.Grant{ID: "settings-reviewer", SubjectID: SampleAdmin2, Terms: terms, Validity: valid}))
	}
	if taxed {
		h.revision++
		if currency != "" {
			h.storeEvidence(t)
		}
		if issueRun(f, admin, w.cycle, fields).status < 400 {
			t.Fatal("stale tax issued")
		}
		if _, err := f.s.financialIssuance.selfSnapshot(p); err == nil {
			t.Fatal("stale issuance effect")
		}
		h.revision--
		if currency != "" {
			h.storeEvidence(t)
		}
	}
	if f.s.automation != nil {
		exerciseAutomatic(t, w, admin, h)
		admin = f.as(AdminLogin)
	} else if currency != "" {
		exerciseInvoiceScheduler(t, w, admin, fields)
	}
	for i := 0; i < 2; i++ {
		f.ok(t, "issue", issueRun(f, admin, w.cycle, fields), closing.ItemDone, "")
		snap, err := f.s.financialIssuance.selfSnapshot(p)
		f.must(err)
		if taxed {
			f.must(inputAuthorityAs(f, admin, func() error {
				doc, issued, err := (serverCorrectionLive{f.s}).document(SampleWorkspace, SampleAdmin, w.draft)
				if err != nil || !issued || doc.TaxBasis == nil || len(doc.TaxBasis.Components) != 2 {
					t.Fatal("self credit basis", err)
				}
				return nil
			}))
		}
		if taxed && (snap.Draft.Detail == nil || *snap.Draft.Detail != *p.Draft.Detail) {
			t.Fatal("detail lost")
		}
		if snap.Number == "" || snap.Draft.Total != gross || snap.External {
			t.Fatal("wrong invoice")
		}
		if got := documentRead(f, admin, "issuance_draft.inspect", w.draft, map[string]string{}); got.status != 200 || field(got, "module_observation") != billRunIssuedModule {
			t.Fatal("issued invoice readback failed")
		}
	}
	if f.s.cfg.InvoicePlanDir != "" {
		claims, err := filepath.Glob(filepath.Join(f.s.cfg.InvoicePlanDir, "claim-*.json"))
		f.must(err)
		if len(claims) != 1 {
			t.Fatal("close should reuse issued snapshot")
		}
	}
	if currency != "" {
		scheduledBrowser(t, w)
	}
}
