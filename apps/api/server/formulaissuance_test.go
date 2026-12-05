package server

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type formulaIssuance struct {
	w         formulaWorld
	f         world
	fields    map[string]string
	requester actor
	digest    string
}

func formulaIssuanceWorld(t *testing.T) formulaIssuance {
	t.Helper()
	w, requester, decider, candidateDigest, fields := formulaChargeWorld(t)
	f := w.world
	requested := f.run(requester, "financial_charge.request", "document-charge", map[string]string{"candidate": "formula-candidate", "digest": candidateDigest})
	f.ok(t, "formula charge", requested, approvals.StatePending, "")
	f.ok(t, "approve formula charge", f.run(decider, "financial_charge.approve", "document-charge", map[string]string{"digest": field(requested, "digest")}), approvals.StateApproved, "")
	candidate, err := f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "formula-candidate")
	f.must(err)
	if candidate.Envelope.Schema != chargeFormulaSchema || len(candidate.Envelope.Result.Charges) != 2 || candidate.Envelope.Result.Total != "30" {
		t.Fatalf("the fixture is not the two-line v8 candidate %+v", candidate.Envelope.Result)
	}
	numbers, err := decimal.NewProfile(candidateProfile())
	f.must(err)
	ledger, err := erpledger.NewRegistry(numbers, erpledger.Limits{Workspaces: 10, Connections: 10, Mappings: 1000, Anchors: 100, Submissions: 100, Lines: 100, Documents: 100, Rows: 100, Observations: 100, Links: 100, Surveys: 100}, f.s.clock)
	f.must(err)
	fixture := erpledger.Actor{ID: "synthetic-document-author", Kind: erpledger.KindHuman}
	input := candidate.Envelope.Input
	conn, err := ledger.Connect(SampleWorkspace, erpledger.Connection{ID: "synthetic-document-erp", Entity: input.Normalized.Document.IssuerLegalEntityID, System: "synthetic-erp", Transport: erpledger.TransportAPI, Capabilities: []string{erpledger.CommandPrepare, erpledger.CommandMapping}, Currency: "USD", Scale: 2, Interval: time.Hour, Owner: fixture.ID}, fixture)
	f.must(err)
	mappings := []erpledger.MappingView{}
	for _, m := range []erpledger.Mapping{{Connection: conn.Connection.ID, Kind: "customer", Platform: input.Customer, External: "synthetic-customer"}, {Connection: conn.Connection.ID, Kind: "product", Platform: "document-product", External: "synthetic-product"}, {Connection: conn.Connection.ID, Kind: "tax", Platform: "document-tax", External: "synthetic-tax"}} {
		v, err := ledger.Map(SampleWorkspace, m, fixture)
		f.must(err)
		mappings = append(mappings, v)
	}
	survey, err := ledger.Survey(SampleWorkspace, erpledger.Survey{Connection: conn.Connection.ID, Customer: input.Customer, Period: "2026-10", Outcome: erpledger.SurveyComplete, Evidence: "synthetic-survey"}, fixture)
	f.must(err)
	b := financialDocumentBasis{ID: "explicit-document-basis", Mode: "synthetic", Profile: "synthetic_individual_net_v1", Evidence: "explicit-synthetic-document-v1", Workspace: SampleWorkspace, Request: "document-charge", RequestDigest: field(requested, "digest"), Candidate: "formula-candidate", CandidateDigest: candidateDigest, Path: erpledger.PathDirect, Document: input.Normalized.Document, Connection: conn, Mappings: mappings, Survey: survey, ExpectedNet: "30", ExpectedTax: "1"}
	for i, c := range candidate.Envelope.Result.Charges {
		b.Lines = append(b.Lines, financialDocumentLine{Line: c.Line, Rule: c.Rule, Kind: c.Kind, Product: "document-product", Quantity: []string{"2", "3"}[i], Unit: "document-unit", TaxCode: "document-tax", Tax: []string{"0.25", "0.75"}[i], Evidence: []string{"explicit-line-a", "explicit-line-b"}[i]})
	}
	a, err := newFinancialERP(f.s, ledger)
	f.must(err)
	for _, capability := range []string{"propose", "prepare", "inspect"} {
		documentGrantTo(t, f, capability, SampleAdmin2)
	}
	for _, capability := range []string{"confirm", "revoke", "inspect"} {
		documentGrantTo(t, f, capability, SampleAdmin3)
	}
	for _, login := range []string{AdminLogin, Admin2Login, Admin3Login} {
		for _, v := range f.s.sessions.byLogin(login) {
			f.s.endProbe(v)
		}
	}
	actors := map[string]actor{AdminLogin: f.as(AdminLogin), Admin2Login: f.as(Admin2Login), Admin3Login: f.as(Admin3Login)}
	var proposed financialDocumentView
	f.must(inputAuthorityAs(f, actors[Admin2Login], func() error {
		var e error
		proposed, e = a.proposeDocumentLocked(b, SampleAdmin2, "Explicit synthetic document packet")
		return e
	}))
	f.must(inputAuthorityAs(f, actors[Admin3Login], func() error {
		_, e := a.decideDocumentLocked(SampleWorkspace, b.ID, proposed.Review.Digest, SampleAdmin3, "Independent document evidence confirmation", false)
		return e
	}))
	dw, packet := resultWorldFromDocument(t, documentWorld{f: f, a: a, ledger: ledger, consumer: actors[Admin2Login], actors: actors, basis: b, digest: proposed.Review.Digest})
	for i := range packet.Rows {
		packet.Rows[i].Net = []string{"20.5", "9.5"}[i]
	}
	dw.f.s.documentERP = dw.a
	raw, err := json.Marshal(packet)
	f.must(err)
	resultProposal := f.run(dw.actors[Admin2Login], "result_evidence.propose", "public-result", map[string]string{"packet": string(raw)})
	f.ok(t, "result proposal", resultProposal, "pending", "")
	resultDigest := field(resultProposal, "digest")
	f.ok(t, "result confirmation", f.run(dw.actors[Admin3Login], "result_evidence.confirm", "public-result", map[string]string{"digest": resultDigest}), "confirmed", "")
	f.ok(t, "apply result", f.run(dw.actors[Admin2Login], "erp_result.apply", "public-result", map[string]string{"digest": resultDigest}), "recorded", "")
	p := f.run(dw.actors[AdminLogin], "erp_final_policy.propose", "http-final-policy", financialFields("2"))
	f.ok(t, "final policy proposal", p, "pending", "")
	f.ok(t, "final policy confirm", f.run(dw.actors[Admin2Login], "erp_final_policy.confirm", "http-final-policy", map[string]string{"digest": field(p, "digest")}), "confirmed", "")
	provisionFinalHTTPRights(t, dw)
	limit := financialAuthorityFields(f)
	limit["recipient"], limit["limit"] = SampleAdmin, "31"
	p = f.run(dw.actors[Admin2Login], "erp_final_authority.propose", "command-gross-limit", limit)
	f.ok(t, "final limit proposal", p, "pending", "")
	f.ok(t, "final limit confirm", f.run(dw.actors[Admin3Login], "erp_final_authority.confirm", "command-gross-limit", map[string]string{"digest": field(p, "digest")}), "confirmed", "")
	final := finalRequest(f, dw.actors[Admin3Login], "issuance-final", resultDigest)
	f.ok(t, "request final", final, approvals.StatePending, "")
	f.ok(t, "approve final", f.run(dw.actors[AdminLogin], "erp_final.approve", "issuance-final", map[string]string{"digest": field(final, "digest")}), approvals.StateApproved, "")
	return formulaIssuance{w: w, f: f, fields: fields, requester: dw.actors[Admin3Login], digest: field(final, "digest")}
}

func (x formulaIssuance) read() (financialIssuanceSourceView, error) {
	return readIssuanceSource(x.f, x.requester, SampleWorkspace, x.digest, SampleAdmin3)
}

func (x formulaIssuance) refreshed() formulaIssuance {
	x.w.a, x.w.b, x.w.c = x.f.as(AdminLogin), x.f.as(Admin2Login), x.f.as(Admin3Login)
	x.requester = x.w.c
	return x
}

func TestAFormulaChargeReachesTheIssuanceSourceUntilAnotherRevisionActivates(t *testing.T) {
	x := formulaIssuanceWorld(t)
	got, err := x.read()
	if err != nil {
		t.Fatalf("the v8 issuance source %v", err)
	}
	b := got.Basis
	if b.Candidate != "formula-candidate" || b.Subject.Amount != "31" || b.Net != "30.00" || b.Tax != "1.00" || len(b.Rows) != 2 || b.Rows[0].Net != "20.5" || b.Rows[1].Net != "9.5" {
		t.Fatalf("v8 issuance facts %+v", b)
	}
	x = x.refreshed()
	w := x.w
	w.checked(t, "pricing", 2, "3")
	second := w.approvedAt(t, 2, 1)
	ok(t, "revoke the revision 1 policy", policyMutate(w.world, w.c, "revoke", "capture-policy", map[string]string{"digest": x.fields["policy_digest"]}))
	w.bindPolicy(t, "capture-policy-2", 2)
	ok(t, "activate revision 2", w.activate(w.b, 2, second, 1, "2026-10-01"))
	x = x.refreshed()
	if _, err := x.read(); !isCode(err, commands.EvidenceStale) {
		t.Fatalf("a v8 charge of a superseded revision reached issuance: %v", err)
	}
}

func copiedPreservation(t *testing.T, f world, request, label string, other, twice bool) *preservation {
	t.Helper()
	held := f.s.preserve
	fresh, err := newPreservation(preservationParts{settings: f.s.cfg.Access, seed: f.s.cfg.Seed, data: t.TempDir(), clock: f.s.clock, retention: f.s.retention, charges: f.s.chargeProducer,
		isolated: func(string) bool { return false }})
	f.s.chargeProducer.keeper = held
	f.must(err)
	id := bundleID(SampleWorkspace, request)
	bundle, err := held.registry.Bundle(SampleWorkspace, id)
	f.must(err)
	var items []evidence.Item
	for _, item := range bundleItems(t, held, id) {
		view, data := storedBytes(t, held, item.Artifact)
		kept := []preservedItem{{ID: view.Spec.ID, Kind: view.Spec.Kind, Version: view.Spec.Version, Marker: view.Spec.Marker, Links: view.Spec.Links, Body: data}}
		if item.Role == evidence.Result {
			kept[0].Version = label
			changed := append(bytes.Clone(data), ' ')
			extra := preservedItem{ID: contentID("rs-", changed), Kind: evidence.Result, Version: label, Body: changed}
			switch {
			case other:
				kept = []preservedItem{extra}
			case twice:
				kept = append(kept, extra)
			}
		}
		for _, k := range kept {
			if _, err := fresh.keep(SampleWorkspace, k); err != nil {
				t.Fatalf("keep %s %s: %v", item.Role, k.ID, err)
			}
			items = append(items, evidence.Item{Role: item.Role, Artifact: k.ID})
		}
	}
	spec := bundle.Spec
	spec.Linked, spec.Items = "", items
	if _, err := fresh.seal(spec, func() error { return nil }); err != nil {
		t.Fatalf("seal %+v: %v", spec, err)
	}
	return fresh
}

func TestIssuanceRefusesAV8ChargeWhoseSealedResultCarriesTheV7Label(t *testing.T) {
	x := formulaIssuanceWorld(t)
	held := x.f.s.preserve
	t.Cleanup(func() { x.f.s.preserve = held })
	x.f.s.preserve = copiedPreservation(t, x.f, "document-charge", chargeFormulaSchema, false, false)
	if _, err := x.read(); err != nil {
		t.Fatalf("a faithful copy of the sealed bundle was refused: %v", err)
	}
	x.f.s.preserve = copiedPreservation(t, x.f, "document-charge", chargeEnvelopeSchema, false, false)
	if _, err := x.read(); !isCode(err, commands.EvidenceStale) {
		t.Fatalf("a v8 charge sealed under the v7 label reached issuance: %v", err)
	}
	x.f.s.preserve = copiedPreservation(t, x.f, "document-charge", chargeFormulaSchema, true, false)
	if _, err := x.read(); !isCode(err, commands.EvidenceStale) {
		t.Fatalf("a bundle whose result is another envelope reached issuance: %v", err)
	}
	x.f.s.preserve = copiedPreservation(t, x.f, "document-charge", chargeFormulaSchema, false, true)
	if _, err := x.read(); !isCode(err, commands.EvidenceStale) {
		t.Fatalf("a bundle with two results reached issuance: %v", err)
	}
	x.f.s.preserve = nil
	if _, err := x.read(); !isCode(err, commands.DependencyUnavailable) {
		t.Fatalf("issuance without preservation: %v", err)
	}
	x.f.s.preserve = held
	if _, err := x.read(); err != nil {
		t.Fatalf("the original bundle %v", err)
	}
}
