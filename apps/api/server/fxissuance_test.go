package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type fxIssuance struct {
	w         fxWorld
	requester actor
	digest    string
	candidate chargeCandidate
	basis     financialDocumentBasis
}

func fxIssuanceWorld(t *testing.T) fxIssuance {
	t.Helper()
	w, _, _ := fxApprovedCharge(t)
	f := w.world
	v, err := f.s.approvals.RequestOf(SampleWorkspace, "charge-krw")
	f.must(err)
	candidate, err := f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "krw-candidate")
	f.must(err)
	converted := candidate.Envelope.FXResult
	if candidate.Envelope.Schema != chargeFXSchema || converted == nil || v.Subject.Currency != "KRW" || v.Subject.Amount != converted.Total {
		t.Fatalf("the fixture is not the converted v9 charge %+v %+v", v.Subject, converted)
	}
	numbers, err := decimal.NewProfile(candidateProfile())
	f.must(err)
	ledger, err := erpledger.NewRegistry(numbers, erpledger.Limits{Workspaces: 10, Connections: 10, Mappings: 1000, Anchors: 100, Submissions: 100, Lines: 100, Documents: 100, Rows: 100, Observations: 100, Links: 100, Surveys: 100}, f.s.clock)
	f.must(err)
	fixture := erpledger.Actor{ID: "synthetic-document-author", Kind: erpledger.KindHuman}
	input := candidate.Envelope.Input
	conn, err := ledger.Connect(SampleWorkspace, erpledger.Connection{ID: "synthetic-document-erp", Entity: input.Normalized.Document.IssuerLegalEntityID, System: "synthetic-erp", Transport: erpledger.TransportAPI, Capabilities: []string{erpledger.CommandPrepare, erpledger.CommandMapping}, Currency: "KRW", Scale: 0, Interval: time.Hour, Owner: fixture.ID}, fixture)
	f.must(err)
	mappings := []erpledger.MappingView{}
	for _, m := range []erpledger.Mapping{{Connection: conn.Connection.ID, Kind: "customer", Platform: input.Customer, External: "synthetic-customer"}, {Connection: conn.Connection.ID, Kind: "product", Platform: "document-product", External: "synthetic-product"}, {Connection: conn.Connection.ID, Kind: "tax", Platform: "document-tax", External: "synthetic-tax"}} {
		mapped, err := ledger.Map(SampleWorkspace, m, fixture)
		f.must(err)
		mappings = append(mappings, mapped)
	}
	period := input.Normalized.Binding.Period
	survey, err := ledger.Survey(SampleWorkspace, erpledger.Survey{Connection: conn.Connection.ID, Customer: input.Customer, Period: period, Outcome: erpledger.SurveyComplete, Evidence: "synthetic-survey"}, fixture)
	f.must(err)
	b := financialDocumentBasis{ID: "explicit-document-basis", Mode: "synthetic", Profile: "synthetic_individual_net_v1", Evidence: "explicit-synthetic-document-v1", Workspace: SampleWorkspace, Request: "charge-krw", RequestDigest: v.Digest, Candidate: "krw-candidate", CandidateDigest: candidate.Digest, Path: erpledger.PathDirect, Document: input.Normalized.Document, Connection: conn, Mappings: mappings, Survey: survey, ExpectedNet: converted.Total, ExpectedTax: "0"}
	for i, c := range candidate.Envelope.Result.Charges {
		b.Lines = append(b.Lines, financialDocumentLine{Line: c.Line, Rule: c.Rule, Kind: c.Kind, Product: "document-product", Quantity: "1", Unit: "document-unit", TaxCode: "document-tax", Tax: "0", Evidence: fmt.Sprintf("explicit-line-%d", i)})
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
		for _, session := range f.s.sessions.byLogin(login) {
			f.s.endProbe(session)
		}
	}
	actors := map[string]actor{AdminLogin: f.as(AdminLogin), Admin2Login: f.as(Admin2Login), Admin3Login: f.as(Admin3Login)}
	var proposed financialDocumentView
	f.must(inputAuthorityAs(f, actors[Admin2Login], func() error {
		var e error
		proposed, e = a.proposeDocumentLocked(b, SampleAdmin2, "Explicit synthetic converted document packet")
		return e
	}))
	f.must(inputAuthorityAs(f, actors[Admin3Login], func() error {
		_, e := a.decideDocumentLocked(SampleWorkspace, b.ID, proposed.Review.Digest, SampleAdmin3, "Independent document evidence confirmation", false)
		return e
	}))
	dw, packet := resultWorldFromDocument(t, documentWorld{f: f, a: a, ledger: ledger, consumer: actors[Admin2Login], actors: actors, basis: b, digest: proposed.Review.Digest})
	packet.Currency, packet.Period = "KRW", period
	for i := range packet.Rows {
		line := converted.Charges.Lines[i]
		packet.Rows[i].Net, packet.Rows[i].Tax, packet.Rows[i].Quantity = line.Total, "0", "1"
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
	limit["recipient"], limit["currency"], limit["limit"] = SampleAdmin, "KRW", "50000"
	p = f.run(dw.actors[Admin2Login], "erp_final_authority.propose", "command-gross-limit", limit)
	f.ok(t, "final limit proposal", p, "pending", "")
	f.ok(t, "final limit confirm", f.run(dw.actors[Admin3Login], "erp_final_authority.confirm", "command-gross-limit", map[string]string{"digest": field(p, "digest")}), "confirmed", "")
	final := finalRequest(f, dw.actors[Admin3Login], "issuance-final", resultDigest)
	f.ok(t, "request final", final, approvals.StatePending, "")
	f.ok(t, "approve final", f.run(dw.actors[AdminLogin], "erp_final.approve", "issuance-final", map[string]string{"digest": field(final, "digest")}), approvals.StateApproved, "")
	return fxIssuance{w: w, requester: dw.actors[Admin3Login], digest: field(final, "digest"), candidate: candidate, basis: b}
}

func (x fxIssuance) read() (financialIssuanceSourceView, error) {
	return readIssuanceSource(x.w.world, x.requester, SampleWorkspace, x.digest, SampleAdmin3)
}

func TestAV9ChargeReachesTheIssuanceSourceInTheConvertedCurrency(t *testing.T) {
	x := fxIssuanceWorld(t)
	got, err := x.read()
	if err != nil {
		t.Fatalf("the v9 issuance source %v", err)
	}
	b := got.Basis
	converted := x.candidate.Envelope.FXResult
	if b.Candidate != "krw-candidate" || b.Subject.Currency != "KRW" || b.Subject.Amount != converted.Total || b.Net != converted.Total || b.Tax != "0" || b.Scale != 0 || len(b.Rows) != len(converted.Charges.Lines) {
		t.Fatalf("v9 issuance facts %+v", b)
	}
	for i, row := range b.Rows {
		if row.Net != converted.Charges.Lines[i].Total {
			t.Fatalf("row %d carries %s, not the converted line %s", i, row.Net, converted.Charges.Lines[i].Total)
		}
	}
	context := documentRead(x.w.world, x.requester, "document_evidence.context", "charge-krw", map[string]string{"digest": x.basis.RequestDigest})
	var header struct {
		Currency, Total string
		FX              map[string]any `json:"fx"`
	}
	if context.status != 200 {
		t.Fatalf("document context %s", context.raw)
	}
	x.w.must(json.Unmarshal([]byte(field(context, "header")), &header))
	group := converted.Charges.Groups[0]
	if header.Currency != "KRW" || header.Total != converted.Total || header.FX["snapshot"] != "krw-snap" || header.FX["use"] != "billing" || header.FX["source_currency"] != "USD" || header.FX["source_total"] != x.candidate.Envelope.Result.Total || header.FX["amount_difference"] != group.AmountDifference || header.FX["fee_difference"] != group.FeeDifference || header.FX["total"] != group.Total {
		t.Fatalf("the converted document header %s", field(context, "header"))
	}
	row := documentHistoryValue(t, context, 0)
	source := x.candidate.Envelope.Result.Charges[0]
	if row["line"] != source.Line || row["amount"] != converted.Charges.Lines[0].Total || row["source_amount"] != source.Amount || row["converted_amount"] != converted.Charges.Lines[0].Amount || row["fee"] != converted.Charges.Lines[0].Fee {
		t.Fatalf("the converted document row %v", row)
	}
}

func TestAV9SnapshotWithdrawnAfterTheFinalApprovalRefusesTheIssuanceSource(t *testing.T) {
	x := fxIssuanceWorld(t)
	if _, err := x.read(); err != nil {
		t.Fatalf("the v9 issuance source before the withdrawal %v", err)
	}
	fxWithdrawn(x.w, "krw-snap")
	x.w.s.domain.Lock()
	sealable := x.w.s.chargeProducer.candidates.sealable(chargeFXSchema, x.candidate.Envelope.Input, x.w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "krw-candidate"}].envelope)
	x.w.s.domain.Unlock()
	if sealable {
		t.Fatal("fxEnvelope accepted a withdrawn snapshot")
	}
	if _, err := x.read(); !isCode(err, commands.EvidenceStale) {
		t.Fatalf("a v9 charge of a withdrawn snapshot reached issuance: %v", err)
	}
}

func TestAConvertedDocumentItemizesTheConvertedLinesAndRefusesAnyOtherShape(t *testing.T) {
	w, _, _ := fxApprovedCharge(t)
	candidate, err := w.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "krw-candidate")
	w.must(err)
	v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw")
	w.must(err)
	conn := erpledger.ConnectionView{Connection: erpledger.Connection{ID: "synthetic-document-erp", Entity: candidate.Envelope.Input.Normalized.Document.IssuerLegalEntityID, Currency: "KRW", Scale: 0}, At: w.s.clock()}
	converted := candidate.Envelope.FXResult
	if candidate.Envelope.Result.Currency != "USD" || converted == nil || len(converted.Charges.Lines) != len(candidate.Envelope.Result.Charges) {
		t.Fatalf("the fixture is not a USD to KRW charge %+v", candidate.Envelope.Result)
	}
	charges, _, err := documentCandidateShape(candidate, v.Subject, conn)
	if err != nil {
		t.Fatalf("a converted candidate was refused: %v", err)
	}
	for i, source := range candidate.Envelope.Result.Charges {
		if charges[source.Line].Amount != converted.Charges.Lines[i].Total || source.Amount == charges[source.Line].Amount {
			t.Fatalf("line %s itemizes %s, not the converted %s", source.Line, charges[source.Line].Amount, converted.Charges.Lines[i].Total)
		}
	}
	tampered := func(change func(*chargeCandidate, *approvals.Subject, *erpledger.ConnectionView)) bool {
		var copied chargeCandidate
		raw, err := json.Marshal(candidate)
		w.must(err)
		w.must(json.Unmarshal(raw, &copied))
		copied.Digest = candidate.Digest
		subject, connection := v.Subject, conn
		change(&copied, &subject, &connection)
		_, _, err = documentCandidateShape(copied, subject, connection)
		return err == nil
	}
	for name, change := range map[string]func(*chargeCandidate, *approvals.Subject, *erpledger.ConnectionView){
		"a source-currency subject": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			s.Currency, s.Amount = "USD", c.Envelope.Result.Total
		},
		"a source-currency connection": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			n.Connection.Currency = "USD"
		},
		"no conversion": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) { c.Envelope.FXResult = nil },
		"no binding":    func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) { c.Envelope.Input.FX = nil },
		"another label": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.Schema = chargeFormulaSchema
		},
		"another converted currency": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Currency = "JPY"
		},
		"another converted total": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Total += "1"
		},
		"another group total": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Groups[0].Total += "1"
		},
		"another group source": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Groups[0].Source = "1"
		},
		"another group currency": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Groups[0].Currency = "JPY"
		},
		"another group line count": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Groups[0].Lines++
		},
		"two groups": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			g := c.Envelope.FXResult.Charges.Groups
			c.Envelope.FXResult.Charges.Groups = append(g, g[0])
		},
		"another snapshot": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Snapshot = "other-snap"
		},
		"held entries": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Held = 1
		},
		"an unknown use": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Use = "accounting"
		},
		"a missing line": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Lines = c.Envelope.FXResult.Charges.Lines[1:]
		},
		"a renamed line": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Lines[0].Line = "charge-9"
		},
		"a line of another need": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Lines[0].Need = "other-need"
		},
		"a line not converted": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Lines[0].Kind = "held"
		},
		"a line in another currency": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Lines[0].Currency = "USD"
		},
		"lines that miss the total": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Charges.Lines[0].Total += "1"
		},
		"a source line in the target": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.Input.Lines[0].Currency = "KRW"
		},
		"a source result in the target": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.Result.Currency = "KRW"
		},
		"a conversion within one currency": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.Result.Currency = "KRW"
			for i := range c.Envelope.Input.Lines {
				c.Envelope.Input.Lines[i].Currency = "KRW"
			}
		},
		"a converted total beside the lines": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			c.Envelope.FXResult.Total += "1"
			c.Envelope.FXResult.Charges.Groups[0].Total += "1"
		},
		"an extra converted line": func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
			lines := c.Envelope.FXResult.Charges.Lines
			c.Envelope.FXResult.Charges.Lines = append(lines, lines[len(lines)-1])
		},
	} {
		if tampered(change) {
			t.Fatalf("%s was itemized", name)
		}
	}
	if !tampered(func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
		c.Envelope.FXResult.Charges.Use = "correction"
	}) {
		t.Fatal("a correction conversion was refused")
	}
	var feeCharges map[string]rating.Charge
	feeAccepted := tampered(func(c *chargeCandidate, s *approvals.Subject, n *erpledger.ConnectionView) {
		total := 0
		for i := range c.Envelope.FXResult.Charges.Lines {
			line := &c.Envelope.FXResult.Charges.Lines[i]
			amount, err := strconv.Atoi(line.Amount)
			w.must(err)
			line.Fee, line.Total = "5", strconv.Itoa(amount+5)
			total += amount + 5
		}
		group := &c.Envelope.FXResult.Charges.Groups[0]
		group.Total, c.Envelope.FXResult.Total, s.Amount = strconv.Itoa(total), strconv.Itoa(total), strconv.Itoa(total)
		group.Fees = strconv.Itoa(5 * len(c.Envelope.FXResult.Charges.Lines))
		feeCharges, _, _ = documentCandidateShape(*c, *s, *n)
	})
	if !feeAccepted {
		t.Fatal("a converted candidate with a fee was refused")
	}
	for i, source := range candidate.Envelope.Result.Charges {
		amount, err := strconv.Atoi(converted.Charges.Lines[i].Amount)
		w.must(err)
		if feeCharges[source.Line].Amount != strconv.Itoa(amount+5) {
			t.Fatalf("line %s itemizes %s without its fee", source.Line, feeCharges[source.Line].Amount)
		}
	}
}
