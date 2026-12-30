package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/issuance"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"strconv"
	"strings"
	"testing"
)

func TestMonthlyDocumentThroughERP(t *testing.T) {
	b, c, s := documentFixtureValues(t)
	in, res := &c.Envelope.Input, &c.Envelope.Result
	n := &in.Normalized
	c.Envelope.Schema = chargeBillingSchema
	in.Period = &rating.Period{From: in.From, To: "2026-11-01"}
	in.Binding = &chargeBindingUse{Run: n.Run, Account: n.Binding.Scope, From: in.From, To: in.Period.To, Binding: pricingpolicy.Ref{ID: n.Binding.ID, Number: 1, Digest: strings.Repeat("a", 64)}}
	rule := rating.Rule{ID: "contract-fee", Level: rating.Contract, Type: rating.MonthlyFee, Amount: "25.00"}
	in.Policy.Rules = append(in.Policy.Rules, rule)
	n.Pricing = &pricingpolicy.Record{State: pricingpolicy.Approved, Approval: &pricingpolicy.Decision{}, Proposal: pricingpolicy.Proposal{Kind: pricingpolicy.KindPolicy, Spec: pricingpolicy.Spec{Policy: in.Policy, Scope: pricingpolicy.Scope{Workspace: in.Workspace, Customer: in.Customer, Contract: n.Contract.ContractID}}}}
	res.Charges = append(res.Charges, rating.Charge{Kind: rating.FlatCharge, Rule: rule.ID, Amount: "25"})
	res.Total = "40"
	s.Amount = "40"
	base, err := adjustmentDraft("service-edit", c)
	if err != nil || len(base.Lines) != 3 || base.Lines[2].ID != monthlyDocumentLine || base.Lines[2].Amount != "25" || base.Lines[2].Quantity != "1" {
		t.Fatal("monthly adjustment basis", err)
	}
	collision := cloneDocumentValue(t, c)
	collision.Envelope.Input.Lines[0].ID = monthlyDocumentLine
	if _, err := adjustmentDraft("collision", collision); err == nil {
		t.Fatal("reserved monthly line accepted")
	}
	b.ExpectedNet = "40"
	line := b.Lines[0]
	line.Line = monthlyDocumentLine
	line.Rule = rule.ID
	line.Quantity = "1"
	line.Tax = "0"
	line.Evidence = "policy-fee"
	b.Lines = append(b.Lines, line)
	sub, total, err := documentSubmission(b, c, s, "monthly")
	if err != nil || len(sub.Lines) != 3 || total.Net != "40.00" {
		t.Fatal(err, total, billingUse(*in), in.From, in.To)
	}
	monthlyBasis := cloneDocumentValue(t, b)
	evidence := erpTaxBundle(c, monthlyBasis)
	taxed := testERPExplicitSplit(t, monthlyBasis, c, s, evidence)
	if taxed.Calculation.Total.Gross != 4000 {
		t.Fatal("monthly quote")
	}
	evidence.Lines[2].Jurisdiction = ""
	if _, err := bindTaxQuotes(b.Workspace, c.Digest, c.Envelope, evidence, nil); err == nil {
		t.Fatal("missing fee jurisdiction")
	}
	evidence.Lines = evidence.Lines[:2]
	if _, err := bindTaxQuotes(b.Workspace, c.Digest, c.Envelope, evidence, nil); err == nil {
		t.Fatal("missing monthly evidence")
	}
	packet := financialERPResultPacket{}
	for i, l := range sub.Lines {
		var product string
		for _, m := range b.Mappings {
			if m.Mapping.Kind == "product" && m.Mapping.Platform == l.Product {
				product = m.Mapping.External
			}
		}
		packet.Rows = append(packet.Rows, financialERPResultRow{ID: "row-" + strconv.Itoa(i), Line: l.ID, Product: product, Unit: line.Unit, Net: l.Net, Tax: l.Tax, Quantity: l.Quantity})
	}
	issues, got, err := compareResult(packet, b, erpledger.SubmissionView{Submission: sub})
	if err != nil || len(issues) > 0 || got != total {
		t.Fatal(issues, got, err)
	}
	s.Amount = "41"
	src := financialIssuanceSource{Workspace: in.Workspace, Contract: n.Contract, Customer: in.Customer, Period: n.Binding.Period, Subject: s, Document: n.Document, Scale: 2, Net: got.Net, Tax: got.Tax, Rows: packet.Rows}
	draft, err := issuanceDraftFromEvidence(issuance.Kind{ID: "invoice", Class: issuance.ClassERP, Languages: []string{"ko"}}, "erp_issuance", "synthetic_erp_document_v1", src, "invoice-test", "ko")
	if err != nil || draft.Total != "41" || len(draft.Lines) != 5 || draft.Lines[4].Text != "월 고정 서비스 요금" || draft.Lines[4].Amount != "25" {
		t.Fatal(err, draft)
	}
	if !replayMonthlyMatches(src, "25") || replayMonthlyMatches(src, "") {
		t.Fatal("issued fee must match the portal charge")
	}
	usage := src
	usage.Rows = src.Rows[:2]
	if !replayMonthlyMatches(usage, "") || replayMonthlyMatches(usage, "25") {
		t.Fatal("missing or unexpected fee")
	}
	for _, mismatch := range []string{"offset", "duplicate", "quantity", "period", "contract", "workspace", "invalid"} {
		bad := cloneDocumentValue(t, src)
		switch mismatch {
		case "offset":
			bad.Rows[0].Net, bad.Rows[2].Net = bad.Rows[2].Net, bad.Rows[0].Net
		case "duplicate":
			bad.Rows = append(bad.Rows, bad.Rows[2])
		case "quantity":
			bad.Rows[2].Quantity = "2"
		case "period":
			bad.Period = "2026-11"
		case "contract":
			bad.Contract.ContractID = "another-contract"
		case "workspace":
			bad.Workspace = "another-workspace"
		case "invalid":
			bad.Rows[2].Net = "25/1"
		}
		if replayMonthlyMatches(bad, "25") {
			t.Fatal(mismatch)
		}
	}
	s.Amount = "40"
	for _, mode := range []string{"quantity", "amount", "missing", "approval", "duplicate", "product"} {
		bad := cloneDocumentValue(t, b)
		changed := cloneDocumentValue(t, c)
		switch mode {
		case "quantity":
			bad.Lines[2].Quantity = "2"
		case "amount":
			changed.Envelope.Result.Charges[2].Amount = "26"
		case "missing":
			bad.Lines = bad.Lines[:2]
		case "approval":
			changed.Envelope.Input.Normalized.Pricing.Approval = nil
		case "duplicate":
			bad.Lines[0] = line
		case "product":
			bad.Lines[2].Product = "other"
		}
		if _, _, err := documentSubmission(bad, changed, s, "monthly"); err == nil {
			t.Fatal(mode)
		}
	}
}
