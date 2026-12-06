package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

func (f world) previewGet(a actor, id string) reply {
	f.t.Helper()
	return f.do(http.MethodGet, "/api/v1/financial-charges/"+id+"/preview", "", func(r *http.Request) {
		r.AddCookie(a.cookie)
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func previewBody(t *testing.T, got reply) chargePreview {
	t.Helper()
	if got.status != http.StatusOK {
		t.Fatalf("preview %d %s", got.status, got.raw)
	}
	var out chargePreview
	decoder := json.NewDecoder(strings.NewReader(got.raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("preview body %v %s", err, got.raw)
	}
	keys := map[string]any{}
	if err := json.Unmarshal([]byte(got.raw), &keys); err != nil {
		t.Fatal(err)
	}
	for key := range keys {
		if strings.Contains(key, "number") || strings.Contains(key, "issu") {
			t.Fatalf("the preview carries %s", key)
		}
	}
	if out.Schema != "hb_charge_preview_v1" || out.State != "preview_not_issued" || out.Tax != "not_computed" {
		t.Fatalf("preview label %s", got.raw)
	}
	return out
}

func previewRefusedWith(t *testing.T, name string, got reply, status int, code commands.Code, reason string) {
	t.Helper()
	if got.status != status || got.body["code"] != string(code) || fmt.Sprint(got.body["fields"]) != "["+reason+"]" {
		t.Errorf("%s: %d %s", name, got.status, got.raw)
	}
}

func previewWithoutRequest(got reply) string {
	body := map[string]any{}
	for key, value := range got.body {
		if key != "request_id" {
			body[key] = value
		}
	}
	return fmt.Sprint(body, got.header.Get("Content-Type"), got.header.Get("Cache-Control"))
}

func dataSizes(t *testing.T, root string) map[string]int64 {
	t.Helper()
	out := map[string]int64{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err == nil {
			out[path] = info.Size()
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAnApprovedChargePreviewsItsInvoiceWithoutTheERPStepAndChangesNothing(t *testing.T) {
	f, _, digest := approvedCharge(t)
	reader := f.as(AdminLogin)
	revision, sizes, finals := f.s.Revision(), dataSizes(t, f.s.cfg.Data), len(f.s.financialFinals)
	first := f.previewGet(reader, "current-charge")
	preview := previewBody(t, first)
	v, err := f.s.approvals.RequestOf(SampleWorkspace, "current-charge")
	f.must(err)
	if preview.Request != "current-charge" || preview.RequestDigest != digest || preview.SealLabel != "hb_charge_candidate_v7" || preview.Net != v.Subject.Amount || preview.Currency != v.Subject.Currency ||
		preview.SourceCurrency != preview.Currency || len(preview.Lines) == 0 || preview.FX != nil || preview.Parties.Customer == "" || preview.Parties.Issuer == "" || preview.Parties.Contract == "" || preview.Period == "" {
		t.Fatalf("v7 preview %s", first.raw)
	}
	second := f.previewGet(reader, "current-charge")
	if second.raw != first.raw {
		t.Fatalf("preview bytes differ\n%s\n%s", first.raw, second.raw)
	}
	after, err := f.s.approvals.RequestOf(SampleWorkspace, "current-charge")
	f.must(err)
	if f.s.Revision() != revision || len(after.Executed) != 0 || len(f.s.financialFinals) != finals || fmt.Sprint(dataSizes(t, f.s.cfg.Data)) != fmt.Sprint(sizes) {
		t.Fatal("the preview changed recorded state")
	}
	if _, err := readIssuanceSource(f, reader, SampleWorkspace, digest, SampleAdmin); err == nil {
		t.Fatal("a previewed charge produced an issuance source without an ERP final")
	}
	missing := f.previewGet(reader, "no-such-charge")
	f.s.domain.Lock()
	b := f.s.financialCharges["current-charge"]
	b.Workspace = "other-workspace"
	f.s.financialCharges["current-charge"] = b
	f.s.domain.Unlock()
	foreign := f.previewGet(reader, "current-charge")
	if missing.status != http.StatusNotFound || missing.body["code"] != string(commands.UnsupportedCommand) || previewWithoutRequest(foreign) != previewWithoutRequest(missing) || foreign.status != missing.status {
		t.Fatalf("missing %d %s foreign %d %s", missing.status, missing.raw, foreign.status, foreign.raw)
	}
	if got := f.do(http.MethodGet, "/api/v1/financial-charges/no-such-charge/preview?x=1", "", func(r *http.Request) {
		r.AddCookie(reader.cookie)
		r.Header.Set(csrfHeader, reader.csrf)
	}); got.status != http.StatusUnprocessableEntity || got.body["code"] != string(commands.InvalidRequest) {
		t.Fatalf("a query parameter %d %s", got.status, got.raw)
	}
	if got := f.do(http.MethodGet, "/api/v1/financial-charges/current-charge/preview", "", func(r *http.Request) { r.AddCookie(reader.cookie) }); got.status != http.StatusForbidden || got.body["code"] != CodeCSRF {
		t.Fatalf("a read without the CSRF header %d %s", got.status, got.raw)
	}
	if got := f.previewGet(f.as(MemberLogin), "no-such-charge"); got.status != http.StatusForbidden {
		t.Fatalf("a member %d %s", got.status, got.raw)
	}
}

func TestAPreviewOfAChargeWhoseApprovalIsNoLongerCurrentIsRefusedWithAReason(t *testing.T) {
	for _, mode := range []string{"policy", "limit-revoked"} {
		t.Run(mode, func(t *testing.T) {
			f, a, _ := approvedCharge(t)
			switch mode {
			case "policy":
				subjectPolicy(t, f, "replacement", "3", "attribution,input,mapping,result,rule")
			case "limit-revoked":
				r, err := f.s.financialAuthorityRecord(SampleWorkspace, "charge-limit")
				f.must(err)
				f.ok(t, "revoke", f.run(a, "financial_authority.revoke", "charge-limit", map[string]string{"digest": r.proposal.Digest}), "revoked", "")
			}
			previewRefusedWith(t, mode, f.previewGet(f.as(AdminLogin), "current-charge"), http.StatusUnprocessableEntity, commands.PrerequisiteFailed, previewNotCurrent)
		})
	}
}

func TestAFormulaChargePreviewsItsTwoRatedLines(t *testing.T) {
	x := formulaIssuanceWorld(t)
	got := x.f.previewGet(x.f.as(AdminLogin), "document-charge")
	preview := previewBody(t, got)
	if preview.SealLabel != chargeFormulaSchema || preview.Net != "30" || len(preview.Lines) != 2 || preview.FX != nil || preview.Lines[0].Amount == "" || preview.Lines[0].Source != "" {
		t.Fatalf("v8 preview %s", got.raw)
	}
}

func TestAConvertedChargePreviewsInItsBillingCurrencyWithTheAppliedRate(t *testing.T) {
	w, _, _ := fxApprovedCharge(t)
	got := w.previewGet(w.as(AdminLogin), "charge-krw")
	preview := previewBody(t, got)
	rate, _ := preview.FX["rate"].(map[string]any)
	if preview.SealLabel != chargeFXSchema || preview.Currency != "KRW" || preview.SourceCurrency != "USD" || preview.FX["snapshot"] != "krw-snap" || rate == nil || rate["policy"] == "" || rate["amount_mode"] == "" || rate["sales_rate"] == "" {
		t.Fatalf("v9 preview %s", got.raw)
	}
	for _, line := range preview.Lines {
		if line.Source == "" || line.Converted == "" || line.Fee == "" || line.Amount == line.Source {
			t.Fatalf("v9 preview line %+v", line)
		}
	}
}

func TestDocumentBilledRefusesLinesWhoseConvertedPartsDoNotAddUp(t *testing.T) {
	w, _, _ := fxApprovedCharge(t)
	candidate, err := w.s.chargeProducer.candidates.financialCandidate(SampleWorkspace, "krw-candidate")
	w.must(err)
	v, err := w.s.approvals.RequestOf(SampleWorkspace, "charge-krw")
	w.must(err)
	if _, _, ok := documentBilled(candidate, v.Subject); !ok {
		t.Fatal("the recorded converted candidate was refused")
	}
	for name, change := range map[string]func(c *chargeCandidate){
		"a line amount":   func(c *chargeCandidate) { c.Envelope.FXResult.Charges.Lines[0].Amount += "1" },
		"a line fee":      func(c *chargeCandidate) { c.Envelope.FXResult.Charges.Lines[0].Fee = "1" },
		"the group sum":   func(c *chargeCandidate) { c.Envelope.FXResult.Charges.Groups[0].Amounts += "1" },
		"the group fees":  func(c *chargeCandidate) { c.Envelope.FXResult.Charges.Groups[0].Fees = "1" },
		"an unparsed fee": func(c *chargeCandidate) { c.Envelope.FXResult.Charges.Lines[0].Fee = "x" },
		"a total moved between lines": func(c *chargeCandidate) {
			lines := c.Envelope.FXResult.Charges.Lines
			first, _ := new(big.Rat).SetString(lines[0].Total)
			second, _ := new(big.Rat).SetString(lines[1].Total)
			lines[0].Total = new(big.Rat).Add(first, big.NewRat(1, 1)).RatString()
			lines[1].Total = new(big.Rat).Sub(second, big.NewRat(1, 1)).RatString()
		},
	} {
		tampered := candidate
		converted := *candidate.Envelope.FXResult
		converted.Charges.Lines = append(converted.Charges.Lines[:0:0], converted.Charges.Lines...)
		converted.Charges.Groups = append(converted.Charges.Groups[:0:0], converted.Charges.Groups...)
		tampered.Envelope.FXResult = &converted
		change(&tampered)
		if _, _, ok := documentBilled(tampered, v.Subject); ok {
			t.Errorf("%s was billed", name)
		}
	}
}

func TestAV10ChargePreviewsItsBillingPeriodBindingAndClaimProjection(t *testing.T) {
	c := billingChargeWorld(t)
	c.ok(t, "the v10 charge", c.approve(t, "charge-dec", "c-dec", c.candidate), approvals.StateApproved, "")
	reader := c.as(AdminLogin)
	got := c.previewGet(reader, "charge-dec")
	preview := previewBody(t, got)
	b := preview.Billing
	if preview.SealLabel != chargeBillingSchema || preview.Net != "15" || preview.Currency != "USD" || preview.FX != nil || b == nil || b.From != "2026-12-01" || b.ToExclusive != "2027-01-01" ||
		b.Run != "run-dec" || b.Account != "acct-a" || b.Binding != "bm" || b.BindingNumber != 1 || len(b.BindingDigest) != 64 || b.NotSold == nil || b.Netted == nil || b.Covered == nil || len(b.Claims) == 0 {
		t.Fatalf("v10 preview %s", got.raw)
	}
	for _, claim := range b.Claims {
		if claim.Row == "" || claim.Rule == "" || claim.Start != b.From || claim.End != b.ToExclusive || claim.State != claimMapped && claim.State != claimUnmapped {
			t.Fatalf("v10 claim row %+v", claim)
		}
	}
	for _, hidden := range []string{"cap_amount", "cap_quantity", "fingerprint", "\"cost\""} {
		if strings.Contains(got.raw, hidden) {
			t.Fatalf("the preview carries %s: %s", hidden, got.raw)
		}
	}
	if again := c.previewGet(reader, "charge-dec"); again.raw != got.raw {
		t.Fatal("v10 preview bytes differ")
	}
	c.s.domain.Lock()
	v, bound, err := c.s.financialChargeRecord(SampleWorkspace, "charge-dec")
	c.must(err)
	candidate, envelope, err := c.s.chargeProducer.candidates.financialRecord(SampleWorkspace, bound.Candidate)
	c.must(err)
	c.s.pricing.failed = true
	_, unusable := c.s.chargePreviewOf(SampleWorkspace, "charge-dec", v.Digest, v.Subject, candidate, envelope)
	c.s.pricing.failed = false
	c.s.domain.Unlock()
	var refusal *previewRefusal
	if !errors.As(unusable, &refusal) || refusal.reason != previewNotSealable {
		t.Fatalf("a v10 candidate with an unusable pricing journal was previewed: %v", unusable)
	}
	c.ok(t, "revoked", policyMutate(c.world, c.as(Admin3Login), "revoke", "bp", map[string]string{"digest": c.digest}), pricingpolicy.Revoked, "")
	previewRefusedWith(t, "a revoked pricing version", c.previewGet(reader, "charge-dec"), http.StatusConflict, commands.EvidenceStale, previewChanged)
}

func TestAPreviewRefusesAnUnsealedOrMisshapenCandidate(t *testing.T) {
	f, _, digest := approvedCharge(t)
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	v, b, err := f.s.financialChargeRecord(SampleWorkspace, "current-charge")
	f.must(err)
	candidate, envelope, err := f.s.chargeProducer.candidates.financialRecord(SampleWorkspace, b.Candidate)
	f.must(err)
	if _, err := f.s.chargePreviewOf(SampleWorkspace, "current-charge", digest, v.Subject, candidate, envelope); err != nil {
		t.Fatalf("the recorded candidate was refused: %v", err)
	}
	reason := func(err error) string {
		var refusal *previewRefusal
		if !errors.As(err, &refusal) {
			return fmt.Sprint(err)
		}
		return refusal.reason
	}
	if _, err := f.s.chargePreviewOf(SampleWorkspace, "another-request", digest, v.Subject, candidate, envelope); reason(err) != previewSealMissing {
		t.Errorf("a request without a seal: %v", err)
	}
	for name, change := range map[string]func(c *chargeCandidate){
		"lines that do not add up": func(c *chargeCandidate) {
			c.Envelope.Result.Charges = append(c.Envelope.Result.Charges[:0:0], c.Envelope.Result.Charges...)
			c.Envelope.Result.Charges[0].Amount += "1"
		},
		"a line in another currency": func(c *chargeCandidate) {
			c.Envelope.Input.Lines = append(c.Envelope.Input.Lines[:0:0], c.Envelope.Input.Lines...)
			c.Envelope.Input.Lines[0].Currency = "EUR"
		},
		"another workspace": func(c *chargeCandidate) { c.Envelope.Input.Workspace = "other-workspace" },
		"two charges on one line": func(c *chargeCandidate) {
			c.Envelope.Result.Charges = append(c.Envelope.Result.Charges[:0:0], c.Envelope.Result.Charges...)
			c.Envelope.Result.Charges[1].Line = c.Envelope.Result.Charges[0].Line
		},
		"a rated charge without a line": func(c *chargeCandidate) {
			c.Envelope.Result.Charges = append(c.Envelope.Result.Charges[:0:0], c.Envelope.Result.Charges...)
			c.Envelope.Result.Charges[0].Line = ""
		},
		"an unknown line": func(c *chargeCandidate) {
			c.Envelope.Result.Charges = append(c.Envelope.Result.Charges[:0:0], c.Envelope.Result.Charges...)
			c.Envelope.Result.Charges[0].Line = "unknown-line"
		},
	} {
		tampered := candidate
		change(&tampered)
		if _, err := f.s.chargePreviewOf(SampleWorkspace, "current-charge", digest, v.Subject, tampered, envelope); reason(err) != previewDocumentShape {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTwoConvertedRuleLevelChargesKeepTheirOwnFXFacts(t *testing.T) {
	charges := fx.Charges{Use: fx.UseBilling, Result: fx.Result{Snapshot: "snap", Lines: []fx.Converted{
		{Line: "charge-1", Need: "need", Kind: fx.ResultConverted, Currency: "KRW", Amount: "-6750", Fee: "10", Total: "-6740"},
		{Line: "charge-2", Need: "need", Kind: fx.ResultConverted, Currency: "KRW", Amount: "10800", Fee: "20", Total: "10820"},
	}}, Groups: []fx.Group{{Need: "need", Currency: "KRW", Lines: 2, Source: "3", Amounts: "4050", Fees: "30", Total: "4080"}}}
	candidate := chargeCandidate{Envelope: chargeEnvelope{Schema: chargeFXSchema, Input: chargeInput{FX: &fxBinding{Snapshot: "snap"}},
		Result:   rating.Result{Currency: "USD", Total: "3", Charges: []rating.Charge{{Rule: "discount", Kind: rating.DiscountCharge, Amount: "-5"}, {Rule: "minimum", Kind: rating.MinimumTopUp, Amount: "8"}}},
		FXResult: &fxCaptureResult{Currency: "KRW", Total: "4080", Charges: charges}}}
	source, billed, ok := documentBilled(candidate, approvals.Subject{Currency: "KRW", Amount: "4080"})
	if !ok || source != "USD" || len(billed) != 2 {
		t.Fatalf("the converted rule-level charges were not billed %v %v", ok, billed)
	}
	header, rows := documentFXFacts(candidate)
	items, err := previewItems(billed, map[string]rating.Line{}, rows)
	if err != nil {
		t.Fatal(err)
	}
	want := [][4]string{{"-5", "-6750", "10", "-6740"}, {"8", "10800", "20", "10820"}}
	converted, fees, total := new(big.Rat), new(big.Rat), new(big.Rat)
	for i, item := range items {
		if got := [4]string{item.Source, item.Converted, item.Fee, item.Amount}; got != want[i] || item.Line != "" {
			t.Fatalf("line %d %+v", i, item)
		}
		for _, pair := range []struct {
			sum  *big.Rat
			text string
		}{{converted, item.Converted}, {fees, item.Fee}, {total, item.Amount}} {
			value, _ := new(big.Rat).SetString(pair.text)
			pair.sum.Add(pair.sum, value)
		}
	}
	if !sameAmount(converted.RatString(), header["amounts"].(string)) || !sameAmount(fees.RatString(), header["fees"].(string)) || !sameAmount(total.RatString(), header["total"].(string)) {
		t.Fatalf("the lines do not add up to the fx header %v", header)
	}
	if _, err := previewItems(billed, map[string]rating.Line{}, rows[:1]); err == nil {
		t.Fatal("facts for fewer lines than charges were accepted")
	}
}

func TestAPreviewNeedsViewCostAndDoesNotRevealWhetherTheRequestExists(t *testing.T) {
	f, _, _ := approvedCharge(t)
	reader := f.as(AdminLogin)
	previewBody(t, f.previewGet(reader, "current-charge"))
	revoked := 0
	for _, grant := range f.s.admin.Grants() {
		if grant.SubjectID == SampleAdmin && grant.Terms.Action == gate.ViewCost && grant.Terms.Kind == candidateKind {
			f.must(f.s.admin.RevokeGrant(grant.ID, grant.Version))
			revoked++
		}
	}
	if revoked == 0 {
		t.Fatal("the fixture holder had no view_cost grant")
	}
	reader = f.as(AdminLogin)
	if got := chargeRead(f, reader, "current-charge"); got.status != http.StatusOK {
		t.Fatalf("the holder lost the approval view right %d %s", got.status, got.raw)
	}
	existing, missing := f.previewGet(reader, "current-charge"), f.previewGet(reader, "no-such-charge")
	if existing.status != http.StatusForbidden || existing.body["code"] != string(commands.PermissionDenied) || previewWithoutRequest(existing) != previewWithoutRequest(missing) || existing.status != missing.status {
		t.Fatalf("without view_cost: %d %s / %d %s", existing.status, existing.raw, missing.status, missing.raw)
	}
}
