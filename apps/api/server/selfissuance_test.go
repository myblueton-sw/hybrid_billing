package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/draftauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"testing"
	"time"
)

func TestSelfInvoiceFromApprovedCharge(t *testing.T) {
	var j *journeySetup
	f, requester, decider, digest := chargeWorld(t, func(f world) { j = completeJourneySetup(t, f, "", true) })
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
	f.ok(t, "submit", draftRun(f, f.as(MemberLogin), "issuance_draft.submit", w.draft, journeySubmission(j.configuration, id, hash)), "submitted", "")
	p := f.s.financialIssuance.drafts[w.draft]
	src, err := draftOriginSource(p)
	f.must(err)
	if src.Basis.Result != "" || src.Basis.ApplicationReceipt != "" || src.Basis.Schema != selfSchema || p.Draft.Total != "15" {
		t.Fatal("incorrect self source")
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
	for i := 0; i < 2; i++ {
		f.ok(t, "issue", issueRun(f, admin, w.cycle, fields), closing.ItemDone, "")
		snap, err := f.s.financialIssuance.selfSnapshot(p)
		f.must(err)
		if snap.Number == "" || snap.Draft.Total != "15" || snap.External {
			t.Fatal("wrong invoice")
		}
		if got := documentRead(f, admin, "issuance_draft.inspect", w.draft, map[string]string{}); got.status != 200 || field(got, "module_observation") != billRunIssuedModule {
			t.Fatal("issued invoice readback failed")
		}
	}
}
