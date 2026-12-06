package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type billingCharge struct {
	billingWorld
	digest    string
	candidate string
	dec       billingInput
}

func billingChargeWorld(t *testing.T) billingCharge {
	t.Helper()
	w := newBillingWorld(t)
	approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	policy := w.policy(t, "bp", billingSpec(), nil)
	dec := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	got := w.capture("c-dec", "bm", "bp", policy, dec)
	w.ok(t, "captured", got, "captured", "")
	subjectPolicy(t, w.world, "subject-policy", "2", "attribution,input,mapping,result,rule")
	approvalAdminister(t, w.s, approvals.Proposal{ID: "charge-governor", Kind: approvals.ProposeAddAdmin, Admin: SampleAdmin3})
	ceiling := provisionRequestCeiling(t, w.world)
	chargeRequestGrant(t, w.world, SampleAdmin3, "requester", field(ceiling, "grant"))
	chargeDecisionGrant(t, w.world, SampleAdmin, "decider")
	limit := financialAuthorityFields(w.world)
	limit["recipient"], limit["limit"] = SampleAdmin, "1000"
	p := w.world.run(w.as(Admin2Login), "financial_authority.propose", "billing-limit", limit)
	w.ok(t, "limit proposal", p, approvals.StatePending, "")
	w.ok(t, "limit confirm", w.world.run(w.as(Admin3Login), "financial_authority.confirm", "billing-limit", map[string]string{"digest": field(p, "digest")}), approvals.StateConfirmed, "")
	return billingCharge{billingWorld: w, digest: policy, candidate: field(got, "digest"), dec: dec}
}

func (c billingCharge) approve(t *testing.T, request, candidate, digest string) reply {
	t.Helper()
	p := c.runWith(c.as(Admin3Login), c.s.Revision(), "financial_charge.request", request, map[string]string{"candidate": candidate, "digest": digest})
	c.ok(t, request+" requested", p, approvals.StatePending, "")
	return c.world.run(c.as(AdminLogin), "financial_charge.approve", request, map[string]string{"digest": field(p, "digest")})
}

func (c billingCharge) sealable(id string) bool {
	c.s.domain.Lock()
	defer c.s.domain.Unlock()
	record := c.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, id}]
	value, err := decodeCandidate(record)
	return err == nil && c.s.chargeProducer.candidates.sealable(value.Envelope.Schema, value.Envelope.Input, record.envelope)
}

func TestAV10ChargeSealsUnderItsLabelAndReRatesByTheRecordedVersion(t *testing.T) {
	c := billingChargeWorld(t)
	subject, err := readSubject(c.world, "probe-dec", "c-dec", c.candidate)
	if err != nil || subject.Amount != "15" || subject.Currency != "USD" || subject.Digests["result"] != c.candidate {
		t.Fatalf("the v10 charge subject %+v %v", subject, err)
	}
	c.ok(t, "the v10 seal", c.approve(t, "charge-dec", "c-dec", c.candidate), approvals.StateApproved, "")
	envelope := c.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "c-dec"}].envelope
	if label, err := c.s.preserve.sealedResult(SampleWorkspace, "charge-dec", envelope); err != nil || label != chargeBillingSchema {
		t.Fatalf("the sealed result is labelled %q: %v", label, err)
	}

	jan := c.run(t, "run-jan", "acct-a", "2027-01", "2027-01-01", "2027-02-01")
	c.ok(t, "January linked", linkRecord(c.world, c.maker, "bm", "run-jan", "2027-01-01"), "linked", "")
	captured := c.capture("c-jan", "bm", "bp", c.digest, jan)
	c.ok(t, "January captured", captured, "captured", "")
	later := billingSpec()
	later.From = pricingDay("2027-01-01")
	later.Policy.Rules = []rating.Rule{{ID: "pass", Level: rating.Default, Type: rating.Markup, Rate: "0.1"}}
	c.policy(t, "bp-v2", later, map[string]string{"supersedes": "bp", "supersedes_digest": c.digest})
	if subject, err := readSubject(c.world, "probe-dec-2", "c-dec", c.candidate); err != nil || subject.Amount != "15" {
		t.Fatalf("a period inside the shortened window left the recorded version: %+v %v", subject, err)
	}
	if !c.sealable("c-dec") {
		t.Fatal("the seal refuses a period inside the shortened window")
	}
	if _, err := readSubject(c.world, "probe-jan", "c-jan", field(captured, "digest")); !errors.Is(err, errCandidateConflict) {
		t.Fatalf("a period outside the shortened window: %v", err)
	}
	if c.sealable("c-jan") {
		t.Fatal("the seal accepts a period outside the shortened window")
	}

	c.ok(t, "revoked", policyMutate(c.world, c.as(Admin3Login), "revoke", "bp", map[string]string{"digest": c.digest}), pricingpolicy.Revoked, "")
	if _, err := readSubject(c.world, "probe-dec-3", "c-dec", c.candidate); !errors.Is(err, errCandidateConflict) {
		t.Fatalf("a candidate of a revoked version: %v", err)
	}
	if c.sealable("c-dec") {
		t.Fatal("the seal accepts a candidate of a revoked version")
	}
}

func TestTheV10SealAndRateRefuseEveryOtherShape(t *testing.T) {
	c := billingChargeWorld(t)
	record := c.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "c-dec"}]
	value, err := decodeCandidate(record)
	c.must(err)
	in := value.Envelope.Input
	store := &c.s.chargeProducer.candidates
	if !c.sealable("c-dec") {
		t.Fatal("a current v10 candidate is not sealable")
	}
	for name, schema := range map[string]string{"v7": chargeEnvelopeSchema, "v8": chargeFormulaSchema, "v9": chargeFXSchema} {
		if store.sealable(schema, in, record.envelope) {
			t.Fatalf("a v10 input sealed under %s", name)
		}
	}
	changed := in
	changed.Lines = append([]rating.Line(nil), in.Lines...)
	changed.Lines[0].Cost = "11"
	if store.sealable(chargeBillingSchema, changed, record.envelope) {
		t.Fatal("a re-rating that differs from the envelope bytes sealed")
	}
	held := store.billing
	store.billing = nil
	if store.sealable(chargeBillingSchema, in, record.envelope) {
		t.Fatal("a store without the v10 check sealed")
	}
	store.billing = held
	c.s.pricing.failed = true
	if c.sealable("c-dec") {
		t.Fatal("an unusable pricing journal sealed")
	}
	c.s.pricing.failed = false
	other := in
	other.Binding = &chargeBindingUse{Binding: pricingpolicy.Ref{ID: "bm", Number: 2, Digest: in.Binding.Binding.Digest}, Run: in.Binding.Run, Account: in.Binding.Account, From: in.Binding.From, To: in.Binding.To}
	if c.s.billingEnvelope(other, record.envelope) == nil {
		t.Fatal("a mapping version not in force sealed")
	}
	for name, label := range map[string]string{"a v7 label": chargeEnvelopeSchema, "no label": ""} {
		relabelled, err := json.Marshal(chargeEnvelope{Schema: label, Input: in, Result: value.Envelope.Result})
		c.must(err)
		if _, err := (chargeRater{}).Rate(relabelled, nil, evidencelink.Bound{}); !errors.Is(err, errCandidateInvalid) {
			t.Fatalf("Rate took a v10 input under %s: %v", name, err)
		}
	}
	plain := value.Envelope
	plain.Input.Period, plain.Input.Binding, plain.Input.Template = nil, nil, nil
	plain.Schema = chargeBillingSchema
	mislabelled, err := json.Marshal(plain)
	c.must(err)
	if _, err := (chargeRater{}).Rate(mislabelled, nil, evidencelink.Bound{}); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("Rate took a v7 input under the v10 label: %v", err)
	}
	if _, err := (chargeRater{}).Rate(record.envelope, nil, evidencelink.Bound{}); !errors.Is(err, evidencelink.ErrProfileDiffer) {
		t.Fatalf("Rate refused the v10 label before the evidence checks: %v", err)
	}
}

func TestTheFormulaImpactRatesAV10InputLikeCapture(t *testing.T) {
	c := billingChargeWorld(t)
	value, err := c.s.chargeProducer.candidates.read(SampleWorkspace, "c-dec")
	c.must(err)
	in := value.Envelope.Input
	in.Lines = append([]rating.Line(nil), in.Lines...)
	in.Lines = append(in.Lines, rating.Line{ID: "outside", Class: rating.CSPUsage, Cost: "5", Quantity: "1", Currency: "USD"})
	in.Policy.Rules = []rating.Rule{{ID: "pass", Level: rating.Default, Type: rating.PassThrough, From: "2027-01-01"}}
	profile, err := decimal.NewProfile(in.Profile)
	c.must(err)
	want, err := rateCandidateInput(in, nil)
	c.must(err)
	got, err := c.s.rateUnderImpact(&formulaRun{}, profile, in, value.Envelope.Result)
	if err != nil || fmt.Sprint(got) != fmt.Sprint(want) || len(got.Excluded) == 0 || got.Excluded[0].Reason != rating.PriceNotEffective {
		t.Fatalf("the impact rating %+v, capture %+v: %v", got, want, err)
	}
}

func claimsTotal(t *testing.T, rows []candidateClaim, mode string) string {
	t.Helper()
	profile, err := decimal.NewProfile(candidateProfile())
	if err != nil {
		t.Fatal(err)
	}
	total, _ := decimal.Parse(profile, "0")
	for _, row := range rows {
		if row.Mode != mode {
			continue
		}
		amount, err := decimal.Parse(profile, row.Amount)
		if err != nil {
			t.Fatal(err)
		}
		if total, err = decimal.Add(profile, total, amount); err != nil {
			t.Fatal(err)
		}
	}
	return total.String()
}

func TestTheClaimProjectionFollowsTheRowRules(t *testing.T) {
	s := &Server{}
	in := billingFixture()
	in.Normalized.Binding.Provider, in.Normalized.Binding.Period = "provider", "2026-10"
	in.Policy.Eligible = []rating.Class{rating.CSPUsage, rating.ServiceFee}
	in.Policy.Rules = []rating.Rule{
		{ID: "vm", Level: rating.Service, Key: "vm", Type: rating.PassThrough},
		{ID: "support", Level: rating.Service, Key: "support", Type: rating.PassThrough},
		{ID: "rack", Level: rating.Service, Key: "rack", Type: rating.Flat, Amount: "0"},
	}
	in.Lines = []rating.Line{
		{ID: "a", Class: rating.CSPUsage, Service: "vm", Cost: "10", Quantity: "2", Currency: "USD", Usage: "u1"},
		{ID: "a-reversal", Class: rating.CSPUsage, Service: "vm", Cost: "-4", Quantity: "-1", Currency: "USD", Usage: "u1"},
		{ID: "credit", Class: rating.CSPUsage, Service: "vm", Cost: "-3", Quantity: "1", Currency: "USD", Usage: "u2"},
		{ID: "base", Class: rating.CSPUsage, Service: "db", Cost: "100", Quantity: "1", Currency: "USD"},
		{ID: "fee-line", Class: rating.ServiceFee, Service: "support", Cost: "7", Quantity: "1", Currency: "USD"},
	}
	result, err := rateCandidateInput(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := s.candidateClaimable(SampleWorkspace, chargeCandidate{Envelope: chargeEnvelope{Schema: chargeBillingSchema, Input: in, Result: result}})
	if err != nil {
		t.Fatal(err)
	}
	byRow := map[string]candidateClaim{}
	for _, row := range rows {
		byRow[row.Row] = row
		if row.Start != "2026-10-01" || row.End != "2026-11-01" || row.Contract != "contract" || row.State == claimMapped {
			t.Fatalf("row %+v", row)
		}
	}
	usage, credit := byRow["usage:a"], byRow["usage:credit"]
	if usage.Mode != claims.ModeSource || usage.Source != "a" || usage.Amount != "6" || usage.CapAmount != "6" || usage.Quantity != "1" || usage.Credit || len(usage.Fingerprint) != 64 || usage.Currency != "USD" {
		t.Fatalf("the netted usage row %+v", usage)
	}
	if !credit.Credit || credit.State != claimUnmapped || credit.Amount != "-3" {
		t.Fatalf("the credit usage row %+v", credit)
	}
	for _, absent := range []string{"usage:a-reversal", "usage:base", "usage:fee-line", "rule:vm"} {
		if _, found := byRow[absent]; found {
			t.Fatalf("%s produced a row", absent)
		}
	}
	if got := claimsTotal(t, rows, claims.ModeSource); got != "3" {
		t.Fatalf("usage rows sum to %s, not the net costs of the claimed lines", got)
	}
	ruleTotals := map[string]string{}
	for _, charge := range result.Charges {
		line := ""
		for _, l := range in.Lines {
			if l.ID == charge.Line {
				line = string(l.Class)
			}
		}
		if charge.Line == "" || line == string(rating.ServiceFee) {
			profile, _ := decimal.NewProfile(in.Profile)
			prior, _ := decimal.Parse(profile, "0")
			if ruleTotals[charge.Rule] != "" {
				prior, _ = decimal.Parse(profile, ruleTotals[charge.Rule])
			}
			amount, _ := decimal.Parse(profile, charge.Amount)
			sum, _ := decimal.Add(profile, prior, amount)
			ruleTotals[charge.Rule] = sum.String()
		}
	}
	for _, rule := range []string{"support", "rack"} {
		row, found := byRow["rule:"+rule]
		want := ruleTotals[rule]
		if want == "" {
			want = "0"
		}
		if !found || row.Mode != claims.ModeInterval || row.Quantity != "1" || row.Amount != want || row.Source != "" || row.Currency != result.Currency {
			t.Fatalf("the rule-level row of %s %+v, want %s", rule, row, want)
		}
	}
	if _, found := byRow["rule:vm"]; found {
		t.Fatal("a pass-through rule without rule-level terms produced a rule-level row")
	}
	if len(rows) != 4 {
		t.Fatalf("%d rows %+v", len(rows), rows)
	}

	fee := billingFixture()
	fee.Policy.Path, fee.Policy.Eligible = rating.Direct, nil
	fee.Policy.Rules = []rating.Rule{{ID: "fee", Level: rating.Default, Type: rating.BasisFee, Rate: "0.1", BasisClasses: []rating.Class{rating.CSPUsage}}}
	feeResult, err := rateCandidateInput(fee, nil)
	if err != nil || len(feeResult.Basis) != 2 {
		t.Fatalf("the basis fixture %+v %v", feeResult, err)
	}
	feeRows, err := s.candidateClaimable(SampleWorkspace, chargeCandidate{Envelope: chargeEnvelope{Schema: chargeBillingSchema, Input: fee, Result: feeResult}})
	if err != nil || len(feeRows) != 1 || feeRows[0].Row != "rule:fee" || feeRows[0].Amount != feeResult.Total {
		t.Fatalf("a basis fee %+v %v", feeRows, err)
	}

	covered := billingFixture()
	covered.Policy.Rules = []rating.Rule{
		{ID: "power", Level: rating.Service, Key: "power", Type: rating.Flat, Amount: "20", Includes: []rating.Inclusion{{Level: rating.Service, Key: "vm"}}},
	}
	covered.Lines = []rating.Line{{ID: "in", Class: rating.CSPUsage, Service: "vm", Cost: "10", Quantity: "1", Currency: "USD"}}
	coveredResult, err := rateCandidateInput(covered, nil)
	if err != nil || len(coveredResult.Covered) != 1 {
		t.Fatalf("the covered fixture %+v %v", coveredResult, err)
	}
	coveredRows, err := s.candidateClaimable(SampleWorkspace, chargeCandidate{Envelope: chargeEnvelope{Schema: chargeBillingSchema, Input: covered, Result: coveredResult}})
	if err != nil || len(coveredRows) != 1 || coveredRows[0].Row != "rule:power" || coveredRows[0].Amount != "20" {
		t.Fatalf("a covered line %+v %v", coveredRows, err)
	}
}

func TestTheCandidateDetailCarriesTheClaimProjection(t *testing.T) {
	c := billingChargeWorld(t)
	read := func() []candidateClaim {
		t.Helper()
		got := c.candidateRead(c.as(AdminLogin), "/c-dec")
		if got.status != 200 {
			t.Fatalf("detail %s", got.raw)
		}
		var body struct {
			Record struct {
				Claimable []candidateClaim  `json:"claimable"`
				NotSold   []candidateUnsold `json:"not_sold"`
			} `json:"record"`
		}
		c.must(json.Unmarshal([]byte(got.raw), &body))
		if body.Record.NotSold == nil {
			t.Fatal("no not_sold member")
		}
		return body.Record.Claimable
	}
	rows := read()
	if len(rows) != 2 || rows[0].State != claimUnmapped || claimsTotal(t, rows, claims.ModeSource) != "15" {
		t.Fatalf("unmapped rows %+v", rows)
	}
	rev := claimsDerived(t, c.world, claimsNorth, "2026-07-01", "2028-01-01")
	rev.Components[0].Rules = []claims.RuleBinding{{Rule: "pass", Instance: rev.Components[0].Instances[0]}}
	digest := ok(t, "the rule map", claimsRecordCall(c.world, c.as(AdminLogin), claimsNorth, 2, claimsText(t, rev)))["digest"].(string)
	ok(t, "approved", claimsApproveCall(c.world, c.as(Admin2Login), claimsNorth, 2, digest))
	for _, row := range read() {
		if row.State != claimMapped || row.Component != rev.Components[0].ID || row.Instance != rev.Components[0].Instances[0] || row.Mode != claims.ModeSource || row.Rule != "pass" {
			t.Fatalf("a mapped row %+v", row)
		}
	}

	value, err := c.s.chargeProducer.candidates.read(SampleWorkspace, "c-dec")
	c.must(err)
	flat := value
	flat.Envelope.Input.Policy.Rules = []rating.Rule{{ID: "pass", Level: rating.Default, Type: rating.Flat, Amount: "5"}}
	flat.Envelope.Result.Charges = []rating.Charge{{Rule: "pass", Kind: rating.FlatCharge, Amount: "5"}}
	ruleRows, err := c.s.candidateClaimable(SampleWorkspace, flat)
	if err != nil || len(ruleRows) != 1 || ruleRows[0].State != claimMapped || ruleRows[0].Instance != rev.Components[0].Instances[0]+".rule" || ruleRows[0].Mode != claims.ModeInterval || ruleRows[0].Amount != "5" {
		t.Fatalf("a mapped rule-level row %+v %v", ruleRows, err)
	}
	if rows, err := c.s.candidateClaimable("other-workspace", value); err != nil || len(rows) != 2 || rows[0].State != claimUnmapped {
		t.Fatalf("another workspace's rule map applied %+v %v", rows, err)
	}

	missing := c.candidateRead(c.as(AdminLogin), "/c-none")
	store := &c.s.chargeProducer.candidates
	store.mu.Lock()
	store.records[[2]string{"other-workspace", "c-foreign"}] = store.records[[2]string{SampleWorkspace, "c-dec"}]
	store.mu.Unlock()
	foreign := c.candidateRead(c.as(AdminLogin), "/c-foreign")
	if missing.status != 404 || foreign.status != 404 || missing.body["code"] != foreign.body["code"] {
		t.Fatalf("a foreign candidate %s, a missing one %s", foreign.raw, missing.raw)
	}

	c.s.claims.failed.Store(true)
	if rows := read(); len(rows) != 2 || rows[0].State != claimUnmapped || rows[1].State != claimUnmapped {
		t.Fatalf("a failed claims journal still maps %+v", rows)
	}
}

func billingIssuanceWorld(t *testing.T) (billingCharge, actor, string) {
	t.Helper()
	c := billingChargeWorld(t)
	f := c.world
	c.ok(t, "the v10 seal", c.approve(t, "charge-dec", "c-dec", c.candidate), approvals.StateApproved, "")
	v, err := f.s.approvals.RequestOf(SampleWorkspace, "charge-dec")
	f.must(err)
	candidate, err := f.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "c-dec")
	f.must(err)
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
		mapped, err := ledger.Map(SampleWorkspace, m, fixture)
		f.must(err)
		mappings = append(mappings, mapped)
	}
	period := input.Normalized.Binding.Period
	survey, err := ledger.Survey(SampleWorkspace, erpledger.Survey{Connection: conn.Connection.ID, Customer: input.Customer, Period: period, Outcome: erpledger.SurveyComplete, Evidence: "synthetic-survey"}, fixture)
	f.must(err)
	b := financialDocumentBasis{ID: "explicit-document-basis", Mode: "synthetic", Profile: "synthetic_individual_net_v1", Evidence: "explicit-synthetic-document-v1", Workspace: SampleWorkspace, Request: "charge-dec", RequestDigest: v.Digest, Candidate: "c-dec", CandidateDigest: candidate.Digest, Path: erpledger.PathDirect, Document: input.Normalized.Document, Connection: conn, Mappings: mappings, Survey: survey, ExpectedNet: candidate.Envelope.Result.Total, ExpectedTax: "0"}
	for i, charge := range candidate.Envelope.Result.Charges {
		b.Lines = append(b.Lines, financialDocumentLine{Line: charge.Line, Rule: charge.Rule, Kind: charge.Kind, Product: "document-product", Quantity: "1", Unit: "document-unit", TaxCode: "document-tax", Tax: "0", Evidence: fmt.Sprintf("explicit-line-%d", i)})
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
		proposed, e = a.proposeDocumentLocked(b, SampleAdmin2, "Explicit synthetic v10 document packet")
		return e
	}))
	f.must(inputAuthorityAs(f, actors[Admin3Login], func() error {
		_, e := a.decideDocumentLocked(SampleWorkspace, b.ID, proposed.Review.Digest, SampleAdmin3, "Independent document evidence confirmation", false)
		return e
	}))
	dw, packet := resultWorldFromDocument(t, documentWorld{f: f, a: a, ledger: ledger, consumer: actors[Admin2Login], actors: actors, basis: b, digest: proposed.Review.Digest})
	packet.Currency, packet.Period = "USD", period
	for i := range packet.Rows {
		packet.Rows[i].Net, packet.Rows[i].Tax, packet.Rows[i].Quantity = candidate.Envelope.Result.Charges[i].Amount, "0", "1"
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
	limit["recipient"], limit["limit"] = SampleAdmin, "1000"
	p = f.run(dw.actors[Admin2Login], "erp_final_authority.propose", "command-gross-limit", limit)
	f.ok(t, "final limit proposal", p, "pending", "")
	f.ok(t, "final limit confirm", f.run(dw.actors[Admin3Login], "erp_final_authority.confirm", "command-gross-limit", map[string]string{"digest": field(p, "digest")}), "confirmed", "")
	final := finalRequest(f, dw.actors[Admin3Login], "issuance-final", resultDigest)
	f.ok(t, "request final", final, approvals.StatePending, "")
	f.ok(t, "approve final", f.run(dw.actors[AdminLogin], "erp_final.approve", "issuance-final", map[string]string{"digest": field(final, "digest")}), approvals.StateApproved, "")
	return c, dw.actors[Admin3Login], field(final, "digest")
}

func TestAV10ChargeReachesTheIssuanceSourceInItsSourceCurrency(t *testing.T) {
	c, requester, digest := billingIssuanceWorld(t)
	got, err := readIssuanceSource(c.world, requester, SampleWorkspace, digest, SampleAdmin3)
	if err != nil || got.Basis.Candidate != "c-dec" || got.Basis.Subject.Currency != "USD" || got.Basis.Subject.Amount != "15" || got.Basis.Net != "15.00" {
		t.Fatalf("the v10 issuance source %v: candidate %s subject %s %s net %s", err, got.Basis.Candidate, got.Basis.Subject.Amount, got.Basis.Subject.Currency, got.Basis.Net)
	}
}

func TestAPolicyChangeAfterTheFinalApprovalRefusesTheV10IssuanceSource(t *testing.T) {
	c, requester, digest := billingIssuanceWorld(t)
	if _, err := readIssuanceSource(c.world, requester, SampleWorkspace, digest, SampleAdmin3); err != nil {
		t.Fatalf("the v10 issuance source before the change %v", err)
	}
	c.ok(t, "revoked", policyMutate(c.world, c.as(Admin3Login), "revoke", "bp", map[string]string{"digest": c.digest}), pricingpolicy.Revoked, "")
	if _, err := readIssuanceSource(c.world, requester, SampleWorkspace, digest, SampleAdmin3); !isCode(err, commands.EvidenceStale) {
		t.Fatalf("a v10 charge of a revoked version reached issuance: %v", err)
	}
}
