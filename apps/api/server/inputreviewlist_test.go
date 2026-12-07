package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/inputreview"
)

func (f world) inputReviewList(a actor, query string) reply {
	f.t.Helper()
	return f.do("GET", "/api/v1/input-reviews"+query, "", func(r *http.Request) {
		if a.cookie != nil {
			r.AddCookie(a.cookie)
		}
		r.Header.Set(csrfHeader, a.csrf)
	})
}

func (f world) tick(d time.Duration) {
	f.mu.Lock()
	*f.now = f.now.Add(d)
	f.mu.Unlock()
}

func listedReviews(t *testing.T, got reply) []string {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("list %d %s", got.status, got.raw)
	}
	out := []string{}
	for _, row := range got.body["records"].([]any) {
		out = append(out, row.(map[string]any)["review"].(string))
	}
	return out
}

func listedRow(got reply, review string) map[string]any {
	for _, row := range got.body["records"].([]any) {
		if row.(map[string]any)["review"] == review {
			return row.(map[string]any)
		}
	}
	return nil
}

func TestTheInputReviewListIsNewestFirstFilteredAndBounded(t *testing.T) {
	w := newBillingWorld(t)
	reader, _, _ := provisionInputCapability(t, w.world, inputauthority.Inspect)
	w.tick(time.Minute)
	b := w.run(t, "run-b", "acct-b", "2026-12", "2026-12-01", "2027-01-01")
	w.tick(time.Minute)
	a := w.run(t, "run-a", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	w.tick(time.Minute)
	w.run(t, "run-d", "acct-b", "2027-01", "2027-01-01", "2027-02-01")
	w.run(t, "run-c", "acct-a", "2027-01", "2027-01-01", "2027-02-01")
	newest := []string{"run-c-review", "run-d-review", "run-a-review", "run-b-review", sampleInputReview}

	all := w.inputReviewList(reader, "")
	if got := listedReviews(t, all); !slices.Equal(got, newest) {
		t.Fatalf("order %v", got)
	}
	if fmt.Sprintf("%v %v %v %v [%v] %v %v", all.body["total"], all.body["count"], all.body["limit"], all.body["truncated"], all.body["state"], all.body["read_only"], all.body["schema"]) != "5 5 100 false [] true 1" {
		t.Fatalf("the envelope %s", all.raw)
	}
	if again := w.inputReviewList(reader, ""); again.raw != all.raw {
		t.Fatalf("a repeat differs\n%s\n%s", again.raw, all.raw)
	}
	if all.header.Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable list", all.header)
	}

	row := listedRow(all, "run-a-review")
	if row["recorded_state"] != inputreview.Eligible || row["digest"] != a.digest || row["recorded_scope_revision"] != a.revision || row["run"] != "run-a" || row["document"] != "run-a-provider-document" ||
		fmt.Sprint(row["document_revision"]) != "1" || row["account"] != "acct-a" || row["period"] != "2026-12" || row["mode"] != "synthetic" || row["decided_by"] == "" || row["decided_at"] == "" || row["prepared_by"] != "" {
		t.Fatalf("an eligible row %v", row)
	}
	if listedRow(all, "run-b-review")["digest"] != b.digest {
		t.Fatal("rows crossed")
	}
	seed := listedRow(all, sampleInputReview)
	for _, member := range []string{"decided_by", "decided_at", "recorded_scope_revision"} {
		if _, present := seed[member]; present {
			t.Fatalf("an undecided row carries %s: %v", member, seed)
		}
	}
	for _, review := range []string{"run-c-review", sampleInputReview} {
		inspected, listed := inspectInput(w.world, reader, review), listedRow(all, review)
		if inspected.status != 200 {
			t.Fatal(inspected.raw)
		}
		for _, member := range []string{"compared_at", "decided_at", "decided_by", "recorded_scope_revision", "digest", "mode"} {
			value, present := listed[member]
			text := ""
			if present {
				text = fmt.Sprint(value)
			}
			if text != field(inspected, member) || present != (field(inspected, member) != "") {
				t.Fatalf("%s %s: the list has %q, inspect has %q", review, member, text, field(inspected, member))
			}
		}
		if listed["recorded_state"] != field(inspected, "recorded_state") {
			t.Fatal("state differs from inspect")
		}
	}

	if got := listedReviews(t, w.inputReviewList(reader, "?state=eligible")); !slices.Equal(got, newest[:4]) {
		t.Fatalf("eligible %v", got)
	}
	if got := listedReviews(t, w.inputReviewList(reader, "?state=awaiting_confirmation")); !slices.Equal(got, newest[4:]) {
		t.Fatalf("awaiting %v", got)
	}
	rejected := w.inputReviewList(reader, "?state=rejected")
	if got := listedReviews(t, rejected); len(got) != 0 || !strings.Contains(rejected.raw, `"records":[]`) || rejected.body["state"] != inputreview.Rejected {
		t.Fatalf("rejected %s", rejected.raw)
	}

	cut := w.inputReviewList(reader, "?limit=2&state=eligible")
	if got := listedReviews(t, cut); !slices.Equal(got, newest[:2]) || fmt.Sprintf("%v %v %v %v", cut.body["total"], cut.body["count"], cut.body["limit"], cut.body["truncated"]) != "4 2 2 true" {
		t.Fatalf("limit %s", cut.raw)
	}
	under := w.inputReviewList(reader, "?limit=4")
	if got := listedReviews(t, under); !slices.Equal(got, newest[:4]) || under.body["truncated"] != true || fmt.Sprint(under.body["total"]) != "5" {
		t.Fatalf("one over the limit %s", under.raw)
	}
	exact := w.inputReviewList(reader, "?limit=5")
	if got := listedReviews(t, exact); !slices.Equal(got, newest) || exact.body["truncated"] != false {
		t.Fatalf("an exact limit %s", exact.raw)
	}
	for _, query := range []string{"?limit=0", "?limit=101", "?limit=01", "?limit=+1", "?limit=x", "?limit=", "?state=confirmed", "?state=", "?state=eligible&state=eligible", "?limit=1&limit=1", "?after=x", "?workspace=" + SampleWorkspace, "?%zz"} {
		w.code(t, query, w.inputReviewList(reader, query), 422, string(commands.InvalidRequest))
	}
}

func TestTheInputReviewListAdmitsOnlyTheInspectRight(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(MemberLogin, pw)
	root := f.as(AdminLogin)
	f.code(t, "an admin without inspection", f.inputReviewList(root, ""), 403, string(commands.PermissionDenied))
	f.code(t, "an admin without inspection and a bad query", f.inputReviewList(root, "?state=x"), 403, string(commands.PermissionDenied))
	confirmer, _, _ := provisionInputCapability(t, f, inputauthority.Confirm)
	f.code(t, "confirmation is not inspection", f.inputReviewList(confirmer, ""), 403, string(commands.PermissionDenied))
	reader, _, grant := provisionInputCapability(t, f, inputauthority.Inspect)
	if got := listedReviews(t, f.inputReviewList(reader, "")); !slices.Equal(got, []string{sampleInputReview}) {
		t.Fatalf("the seed review %v", got)
	}
	f.code(t, "no session", f.inputReviewList(actor{}, ""), 401, string(commands.Unauthenticated))
	f.code(t, "no session and a bad query", f.inputReviewList(actor{}, "?state=x"), 401, string(commands.Unauthenticated))
	f.code(t, "a wrong CSRF token", f.inputReviewList(actor{reader.cookie, "wrong"}, ""), 403, CodeCSRF)
	if err := f.s.admin.RevokeGrant(grant, 1); err != nil {
		t.Fatal(err)
	}
	f.code(t, "a revoked inspection", f.inputReviewList(reader, ""), 403, string(commands.PermissionDenied))
}

func TestTheInputReviewListReadsOnlyTheSessionWorkspace(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.setPassword(MemberLogin, pw)
	reader, _, _ := provisionInputCapability(t, f, inputauthority.Inspect)
	before := f.inputReviewList(reader, "")
	r := f.s.inputReviews
	f.s.domain.Lock()
	held := r.bindings[[2]string{SampleWorkspace, sampleInputReview}]
	r.bindings[[2]string{"foreign-workspace", "foreign-review"}] = held
	r.bindings[[2]string{"foreign-workspace", sampleInputReview}] = held
	r.bindings[[2]string{SampleWorkspace, "prepared-not-compared"}] = held
	foreign, err := r.listLocked("foreign-workspace", "")
	f.s.domain.Unlock()
	if err != nil || len(foreign) != 0 {
		t.Fatalf("a foreign workspace lists %v %v", foreign, err)
	}
	after := f.inputReviewList(reader, "")
	if after.raw != before.raw || !slices.Equal(listedReviews(t, after), []string{sampleInputReview}) {
		t.Fatalf("foreign or uncompared bindings surfaced\n%s\n%s", before.raw, after.raw)
	}
}

func TestACapturedCandidateReadsBackItsBinding(t *testing.T) {
	w := newBillingWorld(t)
	mappingDigest := approvedBinding(t, w.world, w.maker, w.checker, "bm", billingMapping(t, w.world, "sample-contract-01"), nil)
	digest := w.policy(t, "bp", billingSpec(), nil)
	dec := w.run(t, "run-dec", "acct-a", "2026-12", "2026-12-01", "2027-01-01")
	w.ok(t, "linked", linkRecord(w.world, w.maker, "bm", "run-dec", "2026-12-01"), "linked", "")
	receipt := w.capture("c-dec", "bm", "bp", digest, dec)
	w.ok(t, "captured", receipt, "captured", "")
	root := w.as(AdminLogin)
	detail := w.candidateRead(root, "/c-dec")
	if detail.status != 200 {
		t.Fatal(detail.raw)
	}
	bound := detail.body["record"].(map[string]any)["provenance"].(map[string]any)["recorded_binding"].(map[string]any)
	want := map[string]any{"binding": field(receipt, "binding"), "binding_version": field(receipt, "binding_version"), "binding_digest": mappingDigest, "run": field(receipt, "run"), "account": "acct-a", "from": "2026-12-01", "to_exclusive": "2027-01-01"}
	got := map[string]any{}
	for name, value := range bound {
		got[name] = fmt.Sprint(value)
	}
	if !reflect.DeepEqual(got, want) || want["binding"] != "bm" || want["binding_version"] != "1" || want["binding_digest"] != field(receipt, "binding_digest") {
		t.Fatalf("the recorded binding %v, the receipt %s", got, receipt.raw)
	}
	if again := w.candidateRead(root, "/c-dec"); again.raw != detail.raw {
		t.Fatal("a repeat differs")
	}
	seeded := w.candidateRead(root, "/sample-charge-01")
	if _, present := seeded.body["record"].(map[string]any)["provenance"].(map[string]any)["recorded_binding"]; seeded.status != 200 || present {
		t.Fatalf("a candidate without a stored binding %s", seeded.raw)
	}
}

func TestTheInputReviewListAndBindingAreDocumented(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc := contractDocument(t, f)
	get := doc["x-reads"].(map[string]any)["/input-reviews"].(map[string]any)["get"].(map[string]any)
	if get["operationId"] != "input.reviews.list" || get["x-action"] != string(gate.ViewCost) || get["x-kind"] != inputauthority.ResourceKind || get["x-field"] != inputauthority.EvidenceField || get["x-csrf"] != true || get["x-session"] != true {
		t.Fatalf("admission %v", get)
	}
	codes := map[string][]string{}
	for status, entry := range get["responses"].(map[string]any) {
		if listed, ok := entry.(map[string]any)["x-codes"].([]any); ok {
			for _, code := range listed {
				codes[status] = append(codes[status], code.(string))
			}
		}
	}
	want := map[string][]string{"401": {"unauthenticated"}, "403": {CodeCSRF, "permission_denied"}, "422": {"invalid_request"}, "503": {"authority_unavailable", "dependency_unavailable"}}
	if !reflect.DeepEqual(codes, want) {
		t.Fatalf("codes %v", codes)
	}
	if fmt.Sprint(get["x-list-bound"]) != "100" || !strings.Contains(fmt.Sprint(get["x-list-bound-rule"]), "input.inspect") {
		t.Fatalf("the list bound %v", get)
	}
	if fmt.Sprint(schemaOf(t, doc, "/input-reviews")["required"]) != "[schema read_only state limit total count truncated records]" {
		t.Fatal("the required members")
	}
	params := []string{}
	for _, p := range get["parameters"].([]any) {
		params = append(params, p.(map[string]any)["name"].(string))
	}
	if !slices.Equal(params, []string{"state", "limit"}) {
		t.Fatal(params)
	}
	body := schemaOf(t, doc, "/input-reviews")
	documentedMembers(t, "input review list", body, inputReviewList{})
	documentedMembers(t, "input review row", itemsOf(body, "records"), inputReviewRow{})
	if fmt.Sprint(itemsOf(body, "records")["properties"].(map[string]any)["recorded_state"].(map[string]any)["enum"]) != fmt.Sprint(inputReviewStates) {
		t.Fatal("state enum")
	}
	if !slices.Equal(jsonMembers(candidateRecordedBind{}), []string{"binding", "binding_version", "binding_digest", "run", "account", "from", "to_exclusive"}) {
		t.Fatal("the recorded binding members")
	}
	candidate := doc["x-reads"].(map[string]any)["/charge-candidates/{id}"].(map[string]any)["get"].(map[string]any)
	text, _ := json.Marshal(candidate["responses"].(map[string]any)["200"])
	if !strings.Contains(string(text), "provenance.recorded_binding") {
		t.Fatal("the candidate detail does not document recorded_binding")
	}
}
