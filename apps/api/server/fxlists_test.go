package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

func fxListed(t *testing.T, got reply, field string) []string {
	t.Helper()
	if got.status != http.StatusOK {
		t.Fatalf("%s: %d %s", field, got.status, got.raw)
	}
	out := []string{}
	for _, item := range got.body[field].([]any) {
		entry := item.(map[string]any)
		if id, named := entry["id"]; named {
			out = append(out, fmt.Sprint(id))
			continue
		}
		out = append(out, fmt.Sprint(entry["cursor"]))
	}
	return out
}

func TestFXListReadsAndTheR22ReferenceStayInTheSessionWorkspace(t *testing.T) {
	logs := &logBuffer{}
	w := fxSetup(t, func(c *Config) {
		c.Access.FXWorkspaces = 2
		capturing(logs)(c)
	})
	other := fx.Key{Source: "bank", Series: "deal", Base: "EUR", Quote: "KRW", Date: "2026-11-17"}
	w.fxWrite(func(r *fx.Registry, ws string) error {
		_, err := r.RecordFetchOutcome(ws, fx.FetchOutcome{Key: fxKey, Attempt: 1, Outcome: fx.OutcomeFetched, Unit: 1, Value: "1350", Provider: "fxsim", Actor: "fx-fetch"})
		if err == nil {
			_, err = r.RecordObservation("other-workspace", fx.ObservationInput{Key: other, Revision: 1, Unit: 1, Value: "1500", Origin: fx.OriginManual, Evidence: "doc", Recorder: "clerk"})
		}
		if err == nil {
			_, err = r.RecordFetchOutcome("other-workspace", fx.FetchOutcome{Key: other, Attempt: 1, Outcome: fx.OutcomeNotPublished, Provider: "fxsim", Actor: "fx-fetch"})
		}
		if err == nil {
			_, err = r.RecordPolicyVersion("other-workspace", "elsewhere", fx.PolicyAttributes{Level: fx.LevelContract, Key: "con-9", Purpose: "billing", Source: "EUR", Target: "KRW"},
				fx.VersionInput{Version: 1, Effective: "2026-11-16", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal", Construction: fx.ConstructionDirect,
					Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1", AmountMode: "half_even", Order: fx.Order})
		}
		return err
	})
	record, approve := fxc(fxObservationRecord), fxc(fxObservationApprove)
	w.code(t, "beyond the feed", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 2, "1400")), http.StatusUnprocessableEntity, "prerequisite_failed")
	if !strings.Contains(logs.String(), "fx_finding") || !strings.Contains(logs.String(), "source="+fx.ReferenceFeed) {
		t.Errorf("the finding does not name its source: %s", logs.String())
	}
	ok(t, "within the feed", w.run(w.a, record, fxTarget, fxManual("2026-11-17", 2, "1360")))
	ok(t, "an earlier value", w.run(w.a, record, fxTarget, fxManual("2026-11-10", 1, "1300")))
	ok(t, "its approval", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-10", 1, nil)))
	ok(t, "a later value", w.run(w.a, record, fxTarget, fxManual("2026-11-12", 1, "1310")))
	ok(t, "the later approval", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-12", 1, nil)))
	ok(t, "a value with no reference", w.run(w.a, record, fxTarget, fxManual("2026-11-30", 1, "1400")))
	ok(t, "the feed value approved", w.run(w.b, approve, fxTarget, fxKeyFields("2026-11-17", 2, nil)))
	for _, policy := range []string{"usd", "gbp", "aud"} {
		w.fxWrite(func(r *fx.Registry, ws string) error {
			_, err := r.RecordPolicyVersion(ws, policy, fx.PolicyAttributes{Level: fx.LevelContract, Key: "con-" + policy, Purpose: "billing", Source: "USD", Target: "KRW"},
				fx.VersionInput{Version: 1, Effective: "2026-11-16", Author: "author", Method: fx.MethodDated, RateSource: "bank", Series: "deal", Construction: fx.ConstructionDirect,
					Rule: fx.RuleHold, Spread: "0", Fee: "0", QuoteScale: 2, QuoteMode: "half_even", Tolerance: "0.0001", Quantum: "1", AmountMode: "half_even", Order: fx.Order})
			return err
		})
	}

	against := func(path string, revision int) [2]string {
		got := w.fxGet(w.a, path)
		if got.status != http.StatusOK {
			t.Fatalf("%s: %d %s", path, got.status, got.raw)
		}
		for _, item := range got.body["revisions"].([]any) {
			rev := item.(map[string]any)
			if fmt.Sprint(rev["revision"]) == fmt.Sprint(revision) {
				recorded, _ := json.Marshal(rev["recorded_against"])
				approved, _ := json.Marshal(rev["approved_against"])
				return [2]string{string(recorded), string(approved)}
			}
		}
		t.Fatalf("%s holds no revision %d: %s", path, revision, got.raw)
		return [2]string{}
	}
	feed := `{"bps":200,"key":{"base":"USD","date":"2026-11-17","quote":"KRW","series":"deal","source":"bank"},"lookback_days":7,"revision":1,"source":"feed_same_key","unit":1,"value":"1350"}`
	if got := against("observations/bank/deal/USD/KRW/2026-11-17", 2); got != [2]string{feed, feed} {
		t.Errorf("against the feed: %v", got)
	}
	if got := against("observations/bank/deal/USD/KRW/2026-11-17", 1); got != [2]string{"null", "null"} {
		t.Errorf("a feed value: %v", got)
	}
	earlier := `{"bps":200,"key":{"base":"USD","date":"2026-11-10","quote":"KRW","series":"deal","source":"bank"},"lookback_days":7,"revision":1,"source":"approved_earlier_date","unit":1,"value":"1300"}`
	if got := against("observations/bank/deal/USD/KRW/2026-11-12", 1); got != [2]string{earlier, earlier} {
		t.Errorf("against an earlier date: %v", got)
	}
	if got := against("observations/bank/deal/USD/KRW/2026-11-30", 1); got != [2]string{`{"bps":200,"lookback_days":7,"source":"none"}`, "null"} {
		t.Errorf("without a reference: %v", got)
	}
	if got := w.fxGet(w.a, "observations/bank/deal/USD/KRW/2026-11-17"); len(got.body["attempts"].([]any)) != 1 {
		t.Errorf("the attempts of a key: %s", got.raw)
	}

	if got := fxListed(t, w.fxGet(w.a, "observations"), "observations"); strings.Join(got, ",") !=
		"bank/deal/USD/KRW/2026-11-10,bank/deal/USD/KRW/2026-11-12,bank/deal/USD/KRW/2026-11-17,bank/deal/USD/KRW/2026-11-30" {
		t.Errorf("observations: %v", got)
	}
	page := w.fxGet(w.a, "observations?limit=2")
	if got := fxListed(t, page, "observations"); len(got) != 2 || page.body["next"] != "bank/deal/USD/KRW/2026-11-12" {
		t.Errorf("a page of observations: %s", page.raw)
	}
	if got := fxListed(t, w.fxGet(w.a, "observations?limit=2&after=bank/deal/USD/KRW/2026-11-12"), "observations"); strings.Join(got, ",") != "bank/deal/USD/KRW/2026-11-17,bank/deal/USD/KRW/2026-11-30" {
		t.Errorf("the next page of observations: %v", got)
	}
	if got := w.fxGet(w.a, "observations?limit=5"); got.body["next"] != "" {
		t.Errorf("a short page has a next: %s", got.raw)
	}
	if got := fxListed(t, w.fxGet(w.a, "fetches"), "fetches"); strings.Join(got, ",") != "bank/deal/USD/KRW/2026-11-17" {
		t.Errorf("fetches: %v", got)
	}
	if got := w.fxGet(w.a, "fetches?limit=1"); got.body["next"] != "bank/deal/USD/KRW/2026-11-17" {
		t.Errorf("a full page of fetches: %s", got.raw)
	}
	if got := fxListed(t, w.fxGet(w.a, "policies"), "policies"); strings.Join(got, ",") != "aud,gbp,usd" {
		t.Errorf("policies: %v", got)
	}
	if got := w.fxGet(w.a, "policies?limit=2&after=aud"); strings.Join(fxListed(t, got, "policies"), ",") != "gbp,usd" || got.body["next"] != "usd" {
		t.Errorf("a page of policies: %s", got.raw)
	}
	for _, path := range []string{"observations?after=bank/deal/USD/KRW", "observations?after=x", "fetches?after=bank/deal/USD/USD/2026-11-17", "policies?after=a%2Fb",
		"observations?limit=01", "fetches?limit=0", "policies?limit=101", "observations/bank/deal/USD/KRW/2026-11-31"} {
		if got := w.fxGet(w.a, path); got.status != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", path, got.status, got.raw)
		}
	}

	missing := w.fxGet(w.a, "policies/missing")
	missing.raw = fxRequestID.ReplaceAllString(missing.raw, "")
	if missing.status != http.StatusNotFound {
		t.Fatalf("a missing policy: %s", missing.raw)
	}
	for _, path := range []string{"policies/elsewhere", "observations/bank/deal/EUR/KRW/2026-11-17", "observations/bank/deal/EUR/KRW/2026-11-18"} {
		if got := w.fxGet(w.a, path); fxRequestID.ReplaceAllString(got.raw, "") != missing.raw {
			t.Errorf("%s: %s", path, got.raw)
		}
	}
	for path, hidden := range map[string]string{"observations": "EUR", "fetches": "EUR", "policies": "elsewhere"} {
		if got := w.fxGet(w.a, path); strings.Contains(got.raw, hidden) {
			t.Errorf("%s shows another workspace: %s", path, got.raw)
		}
	}
	stats := w.fxGet(w.a, "status").body["workspace"].(map[string]any)
	if fmt.Sprint(stats["keys"]) != "4" || fmt.Sprint(stats["policies"]) != "3" {
		t.Errorf("the status counted another workspace: %v", stats)
	}
	for _, path := range []string{"observations", "fetches", "policies"} {
		if got := w.fxGet(w.m, path); got.status != http.StatusForbidden || got.body["code"] != "permission_denied" {
			t.Errorf("a member reads %s: %d %s", path, got.status, got.raw)
		}
		if got := w.fxGet(w.a, path+"?workspace=other-workspace"); got.status != http.StatusUnprocessableEntity {
			t.Errorf("a workspace parameter on %s: %d", path, got.status)
		}
	}

	paths := []string{"observations", "fetches", "policies", "observations/bank/deal/USD/KRW/2026-11-12", "observations/bank/deal/USD/KRW/2026-11-17"}
	before := map[string]string{}
	for _, path := range paths {
		before[path] = fxRequestID.ReplaceAllString(w.fxGet(w.a, path).raw, "")
	}
	again := w.restart(nil)
	b := again.as(AdminLogin)
	for _, path := range paths {
		if got := fxRequestID.ReplaceAllString(again.fxGet(b, path).raw, ""); got != before[path] {
			t.Errorf("%s after a restart: %s, want %s", path, got, before[path])
		}
	}
}
