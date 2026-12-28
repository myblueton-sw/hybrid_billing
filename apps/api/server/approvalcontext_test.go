package server

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
)

type approvalContextWorld struct {
	world
	requester, decider actor
	period, customer   string
}

func approvalMonth(t *testing.T, period string, months int) string {
	t.Helper()
	at, err := time.Parse("2006-01", period)
	if err != nil {
		t.Fatal(err)
	}
	return at.AddDate(0, months, 0).Format("2006-01")
}

func approvalContextSetup(t *testing.T, approve bool) approvalContextWorld {
	t.Helper()
	f, requester, decider, digest := chargeWorld(t)
	p := chargeRequest(f, requester, "charge-one", digest)
	f.ok(t, "request", p, approvals.StatePending, "")
	if approve {
		f.ok(t, "approve", f.run(decider, "financial_charge.approve", "charge-one", map[string]string{"digest": field(p, "digest")}), approvals.StateApproved, "")
	}
	v, err := decodeCandidate(f.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}])
	if err != nil {
		t.Fatal(err)
	}
	b := v.Envelope.Input.Normalized.Binding
	customer := f.s.billRunCustomer(SampleWorkspace, b.Contract)
	if !closingPeriodForm.MatchString(b.Period) || customer == "" {
		t.Fatalf("fixture period %q customer %q", b.Period, customer)
	}
	return approvalContextWorld{world: f, requester: requester, decider: decider, period: b.Period, customer: customer}
}

func (w approvalContextWorld) candidate(t *testing.T, ws, id, period string) string {
	t.Helper()
	return w.candidateWith(t, ws, id, func(b *normalizedBinding) { b.Period = period })
}

func (w approvalContextWorld) candidateWith(t *testing.T, ws, id string, change func(*normalizedBinding)) string {
	t.Helper()
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	defer store.mu.Unlock()
	record := store.records[[2]string{SampleWorkspace, "subject-candidate"}]
	var envelope chargeEnvelope
	if err := json.Unmarshal(record.envelope, &envelope); err != nil {
		t.Fatal(err)
	}
	change(&envelope.Input.Normalized.Binding)
	encoded, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	record.envelope, record.digest = encoded, approvalHash(ws+":"+id)
	store.records[[2]string{ws, id}] = record
	return record.digest
}

func (w approvalContextWorld) pending(t *testing.T, id, candidate, digest, currency, amount string) {
	t.Helper()
	base := w.s.financialCharges["charge-one"]
	subject := base.Subject
	subject.ID, subject.Target, subject.Currency, subject.Amount = id, "target-"+id, currency, amount
	subject.Digests = maps.Clone(base.Subject.Digests)
	subject.Digests["result"] = digest
	v, err := w.s.approvals.Request(SampleWorkspace, subject, approvalHuman(SampleAdmin3))
	if err != nil {
		t.Fatal(err)
	}
	base.Candidate, base.CandidateDigest, base.Subject, base.Digest, base.Policy, base.Requester = candidate, digest, v.Subject, v.Digest, v.Policy, SampleAdmin3
	w.s.financialCharges[id] = base
}

func approvalPreviousText(p *approvalPrevious) string {
	if p == nil {
		return "null"
	}
	change := "null"
	if p.Change != nil {
		change = *p.Change
	}
	return p.Currency + " " + p.Amount + " " + change
}

func TestApprovalReadAdditionsFillCustomerAndPeriodFromTheCandidate(t *testing.T) {
	w := approvalContextSetup(t, true)
	name := w.s.orgLabel(SampleWorkspace, w.customer)
	if name == "" || name == w.customer {
		t.Fatalf("fixture name %q", name)
	}
	row := projectionRow(t, w.world, "charge-one")
	if row.Target.Period == nil || *row.Target.Period != w.period || row.Target.Customer == nil || *row.Target.Customer != w.customer || row.Customer == nil || *row.Customer != name || row.Origin != approvalOriginLive || row.Previous != nil {
		t.Fatalf("charge row %+v", row)
	}
	sample := projectionRow(t, w.world, "sample-approval-001")
	if sample.Target.Period != nil || sample.Target.Customer != nil || sample.Customer != nil || sample.Previous != nil || sample.Origin != approvalOriginSample {
		t.Fatalf("sample row %+v", sample)
	}
	got := w.approvalRead(w.decider, "view=history&q=sample-approval-001")
	record := readObject(t, got.body["records"].([]any)[0])
	for _, key := range []string{"customer_name", "previous_approved"} {
		if value, ok := record[key]; !ok || value != nil {
			t.Fatalf("%s is not an explicit null: %v", key, record)
		}
	}
	w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "mismatch"}] = w.s.chargeProducer.candidates.records[[2]string{SampleWorkspace, "subject-candidate"}]
	w.pending(t, "charge-mismatch", "mismatch", approvalHash("other digest"), "USD", "15")
	if row := projectionRow(t, w.world, "charge-mismatch"); row.Target.Period != nil || row.Target.Customer != nil || row.Customer != nil || row.Previous != nil {
		t.Fatalf("a candidate with another digest was used %+v", row)
	}
	for _, id := range []string{"", "absent-party", "sample-contract-01"} {
		if got := w.s.approvalCustomerName(SampleWorkspace, id); got != nil {
			t.Fatalf("%q resolved to %s", id, *got)
		}
	}
}

func TestApprovalReadAdditionsPreviousApprovedMonthOnly(t *testing.T) {
	w := approvalContextSetup(t, true)
	next, later := approvalMonth(t, w.period, 1), approvalMonth(t, w.period, 2)
	w.pending(t, "charge-next", "next-candidate", w.candidate(t, SampleWorkspace, "next-candidate", next), "USD", "20.5")
	w.pending(t, "charge-later", "later-candidate", w.candidate(t, SampleWorkspace, "later-candidate", later), "USD", "9")
	w.pending(t, "charge-euro", "euro-candidate", w.candidate(t, SampleWorkspace, "euro-candidate", next), "EUR", "20")
	w.pending(t, "charge-lower", "lower-candidate", w.candidate(t, SampleWorkspace, "lower-candidate", next), "USD", "3.25")
	for id, want := range map[string]string{
		"charge-one":   "null",
		"charge-next":  "USD 15 5.5",
		"charge-lower": "USD 15 -11.75",
		"charge-later": "null",
		"charge-euro":  "USD 15 null",
	} {
		if got := approvalPreviousText(projectionRow(t, w.world, id).Previous); got != want {
			t.Errorf("%s previous %s, want %s", id, got, want)
		}
	}
	if row := projectionRow(t, w.world, "charge-next"); row.Target.Period == nil || *row.Target.Period != next {
		t.Fatalf("next period %+v", row.Target)
	}
	got := w.approvalRead(w.decider, "view=pending&q=charge-next")
	if got.status != 200 || fmt.Sprint(got.body["total"]) != "1" {
		t.Fatalf("read %s", got.raw)
	}
	record := readObject(t, got.body["records"].([]any)[0])
	previous := readObject(t, record["previous_approved"])
	if previous["currency"] != "USD" || previous["amount"] != "15" || previous["change"] != "5.5" || readObject(t, record["target"])["period"] != next || record["customer_name"] == nil || record["origin"] != approvalOriginLive {
		t.Fatalf("record %v", record)
	}
}

func TestApprovalPreviousOfMatchesTheSameTargetInThePreviousMonth(t *testing.T) {
	target := func(period, currency, amount string, approved bool, bundle, supersedes string) approvalChargeFact {
		return approvalChargeFact{customer: "c", contract: "k", provider: "p", account: "a", period: period, currency: currency, amount: amount, approved: approved, bundle: bundle, supersedes: supersedes}
	}
	row := target("2026-01", "USD", "10", false, "row", "")
	previous := func(facts map[string]approvalChargeFact) string {
		t.Helper()
		superseded := map[string]bool{}
		for _, f := range facts {
			if f.supersedes != "" {
				superseded[f.supersedes] = true
			}
		}
		got, err := approvalPreviousOf(row, facts, superseded)
		if err != nil {
			t.Fatal(err)
		}
		return approvalPreviousText(got)
	}
	if got := previous(map[string]approvalChargeFact{"a": target("2025-12", "USD", "4.5", true, "a", "")}); got != "USD 4.5 5.5" {
		t.Fatalf("year boundary %s", got)
	}
	if got := previous(map[string]approvalChargeFact{"a": target("2025-12", "USD", "100", true, "a", ""), "b": target("2025-12", "USD", "90", true, "b", "a")}); got != "USD 90 -80" {
		t.Fatalf("a superseded approval was counted: %s", got)
	}
	if got := previous(map[string]approvalChargeFact{"a": target("2025-12", "USD", "100", true, "a", ""), "b": target("2025-12", "USD", "90", true, "b", "")}); got != "null" {
		t.Fatalf("two current approvals for one target were reduced to one: %s", got)
	}
	if got := previous(map[string]approvalChargeFact{"a": target("2025-12", "EUR", "7", true, "a", "")}); got != "EUR 7 null" {
		t.Fatalf("currency mismatch %s", got)
	}
	others := map[string]approvalChargeFact{
		"pending":  target("2025-12", "USD", "1", false, "pending", ""),
		"older":    target("2025-11", "USD", "1", true, "older", ""),
		"same":     target("2026-01", "USD", "1", true, "same", ""),
		"customer": {customer: "x", contract: "k", provider: "p", account: "a", period: "2025-12", currency: "USD", amount: "1", approved: true, bundle: "customer"},
		"contract": {customer: "c", contract: "x", provider: "p", account: "a", period: "2025-12", currency: "USD", amount: "1", approved: true, bundle: "contract"},
		"provider": {customer: "c", contract: "k", provider: "x", account: "a", period: "2025-12", currency: "USD", amount: "1", approved: true, bundle: "provider"},
		"account":  {customer: "c", contract: "k", provider: "p", account: "x", period: "2025-12", currency: "USD", amount: "1", approved: true, bundle: "account"},
	}
	if got := previous(others); got != "null" {
		t.Fatalf("another target, month or state was used: %s", got)
	}
	if _, err := approvalPreviousOf(row, map[string]approvalChargeFact{"a": target("2025-12", "USD", "1e3", true, "a", "")}, nil); err == nil {
		t.Fatal("inexact amount accepted")
	}
	row.account = ""
	if got := previous(map[string]approvalChargeFact{"a": target("2025-12", "USD", "1", true, "a", "")}); got != "null" {
		t.Fatalf("a row without a full target has a previous amount: %s", got)
	}
}

func TestApprovalReadAdditionsPreviousSkipsSupersededAndOtherAccounts(t *testing.T) {
	w := approvalContextSetup(t, true)
	next := approvalMonth(t, w.period, 1)
	fix := w.candidate(t, SampleWorkspace, "fix-candidate", w.period)
	w.pending(t, "charge-fix", "fix-candidate", fix, "USD", "9")
	if _, err := w.s.approvals.Decide(SampleWorkspace, "charge-fix", approvals.Decision{Verdict: approvals.VerdictApprove}, approvalHuman(SampleAdmin)); err != nil {
		t.Fatal(err)
	}
	v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-one")
	if err != nil || v.State != approvals.StateApproved {
		t.Fatal("fixture lost the first approval", v.State, err)
	}
	b := w.s.financialCharges["charge-fix"]
	w.pending(t, "charge-next", "next-candidate", w.candidate(t, SampleWorkspace, "next-candidate", next), "USD", "20")
	if got := approvalPreviousText(projectionRow(t, w.world, "charge-next").Previous); got != "null" {
		t.Fatalf("two current approvals were summed or one picked: %s", got)
	}
	b.Supersedes = bundleID(SampleWorkspace, "charge-one")
	w.s.financialCharges["charge-fix"] = b
	if got := approvalPreviousText(projectionRow(t, w.world, "charge-next").Previous); got != "USD 9 11" {
		t.Fatalf("superseded approval counted: %s", got)
	}
	other := w.candidateWith(t, SampleWorkspace, "other-account", func(n *normalizedBinding) { n.Period, n.Scope = next, n.Scope+"-other" })
	w.pending(t, "charge-other-account", "other-account", other, "USD", "20")
	if got := approvalPreviousText(projectionRow(t, w.world, "charge-other-account").Previous); got != "null" {
		t.Fatalf("another account's approval was used: %s", got)
	}
}

func TestApprovalReadOriginFilter(t *testing.T) {
	w := approvalContextSetup(t, false)
	all := w.approvalRead(w.decider, "view=pending")
	if all.status != 200 || fmt.Sprint(all.body["total"]) != "30" {
		t.Fatalf("absent origin %s", all.raw)
	}
	live := w.approvalRead(w.decider, "view=pending&origin=live")
	records := live.body["records"].([]any)
	if live.status != 200 || fmt.Sprint(live.body["total"]) != "1" || readObject(t, records[0])["id"] != "charge-one" || live.body["next_cursor"] != nil {
		t.Fatalf("live %s", live.raw)
	}
	sample := w.approvalRead(w.decider, "view=pending&origin=sample")
	if sample.status != 200 || fmt.Sprint(sample.body["total"]) != "29" {
		t.Fatalf("sample %s", sample.raw)
	}
	for _, item := range sample.body["records"].([]any) {
		if readObject(t, item)["origin"] != approvalOriginSample {
			t.Fatalf("sample filter kept %v", item)
		}
	}
	q := url.Values{"view": {"pending"}, "origin": {"sample"}, "cursor": {sample.body["next_cursor"].(string)}, "snapshot": {sample.body["snapshot"].(string)}, "permission_revision": {sample.body["permission_revision"].(string)}}
	if got := w.approvalRead(w.decider, q.Encode()); got.status != 200 || len(got.body["records"].([]any)) != 4 {
		t.Fatalf("sample page two %s", got.raw)
	}
	q.Del("origin")
	if got := w.approvalRead(w.decider, q.Encode()); got.status != 409 {
		t.Fatalf("an origin cursor was reused without origin %s", got.raw)
	}
	for _, query := range []string{"view=pending&origin=other", "view=pending&origin=", "view=pending&origin=LIVE", "view=pending&origin=live&origin=live", "view=pending&origin=live&origin=sample"} {
		if got := w.approvalRead(w.decider, query); got.status != 422 || !strings.Contains(got.raw, "invalid_request") {
			t.Errorf("%s: %d %s", query, got.status, got.raw)
		}
	}
}

func TestApprovalReadAdditionsStayInTheSessionWorkspace(t *testing.T) {
	w := approvalContextSetup(t, false)
	const other = "other-workspace"
	next := approvalMonth(t, w.period, 1)
	w.pending(t, "charge-next", "next-candidate", w.candidate(t, SampleWorkspace, "next-candidate", next), "USD", "20")
	foreign := w.s.financialCharges["charge-one"]
	foreign.Workspace = other
	w.s.financialCharges["foreign-approved"] = foreign
	w.candidate(t, other, "subject-candidate", w.period)
	planted := w.s.chargeProducer.candidates.records[[2]string{other, "subject-candidate"}]
	planted.digest = foreign.CandidateDigest
	w.s.chargeProducer.candidates.records[[2]string{other, "subject-candidate"}] = planted
	defer delete(w.s.financialCharges, "foreign-approved")
	rows, err := w.s.approvalRows(SampleWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == "foreign-approved" {
			t.Fatal("another workspace's request was projected")
		}
		if row.ID == "charge-next" && row.Previous != nil {
			t.Fatalf("previous approved read another workspace %+v", row.Previous)
		}
	}
	if w.s.approvalCustomerName(SampleWorkspace, w.customer) == nil {
		t.Fatal("fixture customer has no name")
	}
	if got := w.s.approvalCustomerName(other, w.customer); got != nil {
		t.Fatalf("a name was resolved in another workspace: %s", *got)
	}
	v, b, err := w.s.financialChargeRecord(SampleWorkspace, "charge-one")
	if err != nil {
		t.Fatal(err)
	}
	if fact := w.s.approvalChargeFact(other, b, v); fact.customer != "" || fact.period != "" {
		t.Fatalf("another workspace's candidate was used %+v", fact)
	}
	if fact := w.s.approvalChargeFact(SampleWorkspace, b, v); fact.customer != w.customer || fact.period != w.period {
		t.Fatalf("own workspace fact %+v", fact)
	}
}

func TestApprovalReviewOpenAPIDocumentsTheAdditions(t *testing.T) {
	f := setup(t, SeedSample).ready()
	raw, err := f.s.Document()
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	f.must(json.Unmarshal(raw, &doc))
	get := readObject(t, readObject(t, readObject(t, doc["x-approval-review"])["/api/approval-review"])["get"])
	var origin map[string]any
	for _, p := range get["parameters"].([]any) {
		if param := readObject(t, p); param["name"] == "origin" {
			origin = param
		}
	}
	if origin == nil || origin["required"] != false || fmt.Sprint(readObject(t, origin["schema"])["enum"]) != "[live sample]" {
		t.Fatalf("origin parameter %v", origin)
	}
	additions := readObject(t, get["x-record-additions"])
	for _, key := range []string{"customer_name", "previous_approved", "origin"} {
		if additions[key] == nil {
			t.Errorf("record addition %s is not documented", key)
		}
	}
	if !strings.Contains(fmt.Sprint(get["x-previous-approved"]), "immediately previous month") || !strings.Contains(fmt.Sprint(get["x-previous-approved"]), "never 0") || readObject(t, get["responses"])["422"] == nil {
		t.Fatalf("previous approved rule %v", get)
	}
}

func TestFinalApprovalCustomerAndMonth(t *testing.T) {
	w, digest := finalHTTPWorld(t)
	provisionFinalHTTPRights(t, w)
	f := w.f
	f.ok(t, "request", finalRequest(f, w.actors[Admin3Login], "context-final", digest), "pending", "")
	_, basis, err := f.s.documentERP.resultRecord(SampleWorkspace, "public-result", digest)
	f.must(err)
	rows, err := f.s.approvalRows(SampleWorkspace)
	f.must(err)
	for _, row := range rows {
		if row.ID != "context-final" {
			continue
		}
		if row.ChargeRequest != basis.Document.Request || row.Target.Customer == nil || *row.Target.Customer != basis.Packet.Customer || row.Target.Period == nil || *row.Target.Period != basis.Packet.Period {
			t.Fatal("missing ERP customer or period")
		}
		candidate := f.s.financialFinals[row.ID].Candidate
		facts := map[string]approvalChargeFact{basis.Document.Request: {approved: true, customer: basis.Packet.Customer, period: "1999-01"}}
		if _, ok := f.s.finalApprovalContext(SampleWorkspace, candidate, facts); ok {
			t.Fatal("mismatched period")
		}
		facts[basis.Document.Request] = approvalChargeFact{approved: true, customer: basis.Packet.Customer, period: basis.Packet.Period}
		if _, ok := f.s.finalApprovalContext("other", candidate, facts); ok {
			t.Fatal("foreign workspace")
		}
		candidate.ResultDigest = "invalid"
		if _, ok := f.s.finalApprovalContext(SampleWorkspace, candidate, facts); ok {
			t.Fatal("invalid result")
		}
		return
	}
	t.Fatal("missing request")
}
