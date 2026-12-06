package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

const claimsNorth = "sample-contract-01"

func claimsDerived(t testing.TB, f world, contract, from, to string) claims.Revision {
	t.Helper()
	f.s.domain.Lock()
	terms, err := f.s.claimsTermsOf(SampleWorkspace, contract)
	f.s.domain.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	rev := terms.derived()
	rev.From, rev.To = from, to
	return rev
}

func claimsText(t testing.TB, rev claims.Revision) string {
	t.Helper()
	body, err := json.Marshal(rev)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func claimsRecordCall(f world, a actor, contract string, number int, text string) reply {
	return f.run(a, "claim.revision_record", contract, map[string]string{"number": strconv.Itoa(number), "revision": text})
}

func claimsApproveCall(f world, a actor, contract string, number int, digest string) reply {
	return f.run(a, "claim.revision_approve", contract, map[string]string{"number": strconv.Itoa(number), "digest": digest})
}

func claimsWithdrawCall(f world, a actor, contract string, number int) reply {
	return f.run(a, "claim.revision_withdraw", contract, map[string]string{"number": strconv.Itoa(number)})
}

func claimsHandlerRefusal(t *testing.T, f world, a actor, kind, user, contract string, fields map[string]string) *commands.Failure {
	t.Helper()
	err := inputAuthorityAs(f, a, func() error {
		_, err := (claimsHandler{s: f.s, kind: kind}).Apply(commands.Context{Workspace: SampleWorkspace, User: user, Client: ConsoleClient, Target: contract, Fields: fields,
			Rationale: "review"})
		return err
	})
	var failure *commands.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("%s: %v", kind, err)
	}
	return failure
}

func TestTheSeedApprovesOneDerivedRevisionPerSampleContractAndBootsIdentically(t *testing.T) {
	f := setup(t, SeedSample).ready()
	for _, c := range sampleContracts() {
		view, err := f.s.claims.registry.Eligibility(SampleWorkspace, c.id, 1)
		if err != nil || view.Author != SampleAdmin || view.Approver != SampleAdmin2 || view.Revision.From != claimsSeedFrom || view.Revision.To != claimsSeedTo {
			t.Fatalf("%s: %+v %v", c.id, view, err)
		}
		if !strings.Contains(claimsText(t, view.Revision), `"route":"platform"`) {
			t.Fatalf("%s route", c.id)
		}
	}
	north, _ := f.s.claims.registry.Eligibility(SampleWorkspace, claimsNorth, 1)
	billable := map[string]bool{}
	for _, c := range north.Revision.Components {
		billable[c.ID] = c.Billable
	}
	if len(billable) != 3 || !billable["cloud-usage"] || billable["managed-service"] || billable["support-plus"] {
		t.Fatalf("derived billability %v", billable)
	}
	direct, _ := f.s.claims.registry.Eligibility(SampleWorkspace, "sample-contract-05", 1)
	if direct.Revision.Path != claims.PathDirect || direct.Revision.Components[0].Billable {
		t.Fatalf("the direct contract %+v", direct.Revision)
	}
	journal := filepath.Join(f.s.cfg.Data, claimsJournalDir, claimsJournalName+".jsonl")
	before, err := os.ReadFile(journal)
	if err != nil {
		t.Fatal(err)
	}
	reads := map[string]string{}
	for _, c := range sampleContracts() {
		reads[c.id] = requestIDs.ReplaceAllString(pricingGet(f, f.as(AdminLogin), "/claims/contracts/"+c.id).raw, "")
	}
	again := f.restart(nil)
	after, err := os.ReadFile(journal)
	if err != nil || string(after) != string(before) {
		t.Fatalf("a second boot changed the claims journal: %d to %d bytes, %v", len(before), len(after), err)
	}
	for id, read := range reads {
		if got := requestIDs.ReplaceAllString(pricingGet(again, again.as(AdminLogin), "/claims/contracts/"+id).raw, ""); got != read {
			t.Fatalf("%s after a second boot:\n%s\n%s", id, got, read)
		}
	}
}

func TestARevisionMustAgreeWithTheContractTerms(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	good := claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01")
	for name, change := range map[string]func(*claims.Revision){
		"another path":                 func(r *claims.Revision) { r.Path = claims.PathDirect },
		"a billable service":           func(r *claims.Revision) { r.Components[1].Billable = true },
		"a usage component not billed": func(r *claims.Revision) { r.Components[0].Billable = false },
		"a kind the terms do not give": func(r *claims.Revision) { r.Components[1].Kind = claims.KindCSPUsage },
		"a component the terms lack":   func(r *claims.Revision) { r.Components[2].ID = "unlisted" },
	} {
		rev := claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01")
		change(&rev)
		f.code(t, name, claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, rev)), http.StatusConflict, string(commands.EvidenceStale))
	}
	direct := claimsDerived(t, f, "sample-contract-05", "2026-07-01", "2028-01-01")
	direct.Components[0].Billable = true
	f.code(t, "a billable usage component under a direct contract", claimsRecordCall(f, root, "sample-contract-05", 2, claimsText(t, direct)), http.StatusConflict,
		string(commands.EvidenceStale))
	other := good
	other.Components = append([]claims.Component{}, good.Components...)
	other.Components[1].Kind = claims.KindOther
	recorded := ok(t, "a revision that agrees", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, other)))
	if recorded["state"] != claims.StatePending || recorded["number"] != "2" || len(recorded["digest"].(string)) != 64 {
		t.Fatalf("recorded %v", recorded)
	}
	if views, _ := claimsRevisionViews(f.s.claims.registry, SampleWorkspace, claimsNorth); len(views) != 2 {
		t.Fatalf("revisions %d", len(views))
	}
}

func TestTheRuleMapNamesKnownRulesOnce(t *testing.T) {
	f, maker, checker, spec, _ := policyHTTPWorld(t)
	root := f.as(AdminLogin)
	rev := claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01")
	rev.Components[0].Rules = []claims.RuleBinding{{Rule: "pass", Instance: claimsInstance}}
	f.code(t, "a rule of no approved policy", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, rev)), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	proposed := proposeVersion(f, maker, "claims-rules", spec, nil)
	f.ok(t, "a pending policy", proposed, pricingpolicy.Pending, "")
	f.code(t, "a rule of a pending policy", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, rev)), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	f.ok(t, "approved", policyMutate(f, checker, "approve", "claims-rules", map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Approved, "")
	twice := rev
	twice.Components = append([]claims.Component{}, rev.Components...)
	twice.Components[1].Rules = []claims.RuleBinding{{Rule: "pass", Instance: claimsInstance}}
	f.code(t, "a rule mapped twice", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, twice)), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	digest := ok(t, "a known rule mapped once", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, rev)))["digest"].(string)
	ok(t, "another revision with the rule", claimsRecordCall(f, root, claimsNorth, 3, claimsText(t, rev)))
	f.ok(t, "revoked", policyMutate(f, checker, "revoke", "claims-rules", map[string]string{"digest": field(proposed, "digest")}), pricingpolicy.Revoked, "")
	second := f.as(Admin2Login)
	f.code(t, "approval after the policy was revoked", claimsApproveCall(f, second, claimsNorth, 2, digest), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	refused := claimsHandlerRefusal(t, f, second, claimsRevisionApprove, SampleAdmin2, claimsNorth, map[string]string{"number": "2", "digest": digest})
	if refused.Code != commands.InvalidRequest || len(refused.Fields) != 1 || refused.Fields[0] != claimsRulesField {
		t.Fatalf("refusal %+v", refused)
	}
	f.s.pricing.failed = true
	f.code(t, "an unusable pricing journal", claimsRecordCall(f, root, claimsNorth, 4, claimsText(t, rev)), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	f.s.pricing.failed = false
}

func TestTheRevisionShapeIsBoundedBelowTheRecordMaximum(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	for name, text := range map[string]string{
		"not a revision":       `{"from":"2026-07-01","to":"2028-01-01","path":"resale","components":[],"extra":1}`,
		"no components":        `{"from":"2026-07-01","to":"2028-01-01","path":"resale","components":[]}`,
		"trailing text":        `{"from":"2026-07-01"} x`,
		"over the text bound":  strings.Repeat(" ", claimsRevisionText+1),
		"a malformed revision": `{"from":"2026-07-01","to":"2026-01-01","path":"resale","components":[{"id":"cloud-usage","kind":"csp_usage","billable":true,"route":"platform","instances":["main"]}]}`,
	} {
		f.code(t, name, claimsRecordCall(f, root, claimsNorth, 2, text), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	}
	many := claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01")
	for index := range claimsRevisionEntries {
		many.Components[1].Instances = append(many.Components[1].Instances, "i"+strconv.Itoa(index))
	}
	if _, err := claimsRevisionShape(claimsText(t, many)); err == nil {
		t.Fatal("too many entries")
	}
	widest := claims.Revision{From: "2026-07-01", To: "2028-01-01", Path: claims.PathResale}
	for index := 0; len(claimsText(t, widest)) < claimsRevisionText-140; index++ {
		widest.Components = append(widest.Components, claims.Component{ID: strings.Repeat("c", 40) + strconv.Itoa(index), Kind: claims.KindOther, Route: claims.RoutePlatform,
			Instances: []string{strings.Repeat("i", 40)}})
	}
	text := claimsText(t, widest)
	parsed, err := claimsRevisionShape(text)
	if err != nil {
		t.Fatalf("the widest revision %d bytes: %v", len(text), err)
	}
	long := strings.Repeat("x", 128)
	data, err := encodeClaimsEntry(long, strings.Repeat("<", 2000), claims.Op{Kind: claims.OpEligibility, Workspace: long, Actor: long, Contract: long, Number: claimsRevisions,
		Revision: &parsed})
	if err != nil || len(data) > 32*1024 || len(data) > claimsRecordMax {
		t.Fatalf("the largest revision record is %d bytes: %v", len(data), err)
	}
}

func TestRevisionApprovalIsTwoPersonCurrentAndRecheckedAgainstTheAuthor(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	text := claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))
	digest := ok(t, "record", claimsRecordCall(f, root, claimsNorth, 2, text))["digest"].(string)
	f.code(t, "the author approves", claimsApproveCall(f, root, claimsNorth, 2, digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "an administrator without the right", claimsApproveCall(f, third, claimsNorth, 2, digest), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "another digest", claimsApproveCall(f, second, claimsNorth, 2, strings.Repeat("0", 64)), http.StatusConflict, string(commands.EvidenceStale))
	f.code(t, "an unknown number", claimsApproveCall(f, second, claimsNorth, 3, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.must(f.s.admin.RevokeGrant("claims-"+string(gate.AuthorClaimRoutes)+"-"+SampleAdmin, 1))
	f.code(t, "a revoked author", claimsApproveCall(f, second, claimsNorth, 2, digest), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	refused := claimsHandlerRefusal(t, f, second, claimsRevisionApprove, SampleAdmin2, claimsNorth, map[string]string{"number": "2", "digest": digest})
	if refused.Code != commands.PrerequisiteFailed || len(refused.Fields) != 1 || refused.Fields[0] != claimsAuthorRevoked {
		t.Fatalf("refusal %+v", refused)
	}
	f.code(t, "the revoked author records", claimsRecordCall(f, root, "sample-contract-02", 2, text), http.StatusForbidden, string(commands.PermissionDenied))

	g := setup(t, SeedSample).ready()
	root, second = g.as(AdminLogin), g.as(Admin2Login)
	digest = ok(t, "record", claimsRecordCall(g, root, claimsNorth, 2, claimsText(t, claimsDerived(t, g, claimsNorth, "2026-07-01", "2028-01-01"))))["digest"].(string)
	claimsMoveTerms(t, g)
	f.code(t, "terms moved before the approval", claimsApproveCall(g, second, claimsNorth, 2, digest), http.StatusConflict, string(commands.EvidenceStale))
	text = claimsText(t, claimsDerived(t, g, claimsNorth, "2026-07-01", "2028-01-01"))
	digest = ok(t, "a revision on the new terms", claimsRecordCall(g, root, claimsNorth, 3, text))["digest"].(string)
	approved := ok(t, "approve", claimsApproveCall(g, second, claimsNorth, 3, digest))
	if approved["state"] != claimsApproved || approved["effective_to"] != "2028-01-01" {
		t.Fatalf("approved %v", approved)
	}
	ok(t, "a repeat", claimsApproveCall(g, second, claimsNorth, 3, digest))
	if view, _ := g.s.claims.registry.Eligibility(SampleWorkspace, claimsNorth, 1); view.EffectiveTo != "2026-07-01" {
		t.Fatalf("the seed revision was not ended %+v", view)
	}
}

func claimsMoveTerms(t testing.TB, f world) {
	t.Helper()
	latest, err := f.s.orgs.ContractRevision(SampleWorkspace, claimsNorth, 2)
	if err != nil {
		t.Fatal(err)
	}
	moved := latest
	moved.Revision = 3
	moved.Components = append([]organizations.Component{}, latest.Components...)
	moved.Components[0].SellerBillable = false
	f.must(f.s.orgs.AppendContractRevision(moved))
}

func TestMovedTermsMakeTheCoveringRevisionStaleUntilANewOneIsApproved(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	current := func(start, end string) error {
		f.s.domain.Lock()
		defer f.s.domain.Unlock()
		return f.s.claimsTermsCurrent(SampleWorkspace, claimsNorth, start, end)
	}
	if err := current("2026-08-01", "2026-09-01"); err != nil {
		t.Fatal(err)
	}
	claimsMoveTerms(t, f)
	for _, month := range [][2]string{{"2026-03-01", "2026-04-01"}, {"2026-08-01", "2026-09-01"}} {
		var failure *commands.Failure
		if err := current(month[0], month[1]); !errors.As(err, &failure) || failure.Code != commands.EvidenceStale {
			t.Fatalf("%v after the terms moved: %v", month, err)
		}
	}
	digest := ok(t, "record", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))))["digest"].(string)
	if err := current("2026-08-01", "2026-09-01"); err == nil {
		t.Fatal("a pending revision made the terms current")
	}
	ok(t, "approve", claimsApproveCall(f, second, claimsNorth, 2, digest))
	if err := current("2026-08-01", "2026-09-01"); err != nil {
		t.Fatalf("after the new revision: %v", err)
	}
	var failure *commands.Failure
	if err := current("2026-03-01", "2026-04-01"); !errors.As(err, &failure) || failure.Code != commands.EvidenceStale {
		t.Fatalf("the old interval stays stale: %v", err)
	}
	ok(t, "a pending later revision", claimsRecordCall(f, root, claimsNorth, 3, claimsText(t, claimsDerived(t, f, claimsNorth, "2028-01-01", "2030-01-01"))))
	if err := current("2029-01-01", "2029-02-01"); !errors.As(err, &failure) || failure.Code != commands.PrerequisiteFailed {
		t.Fatalf("an interval covered only by a pending revision: %v", err)
	}
}

func TestOnlyTheAuthorWithdrawsAPendingRevision(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	digest := ok(t, "record", claimsRecordCall(f, root, claimsNorth, 2, claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))))["digest"].(string)
	f.code(t, "another administrator withdraws", claimsWithdrawCall(f, second, claimsNorth, 2), http.StatusForbidden, string(commands.PermissionDenied))
	f.code(t, "an approved revision", claimsWithdrawCall(f, root, claimsNorth, 1), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	withdrawn := ok(t, "withdraw", claimsWithdrawCall(f, root, claimsNorth, 2))
	if withdrawn["state"] != claimsWithdrawn || withdrawn["number"] != "2" {
		t.Fatalf("withdrawn %v", withdrawn)
	}
	ok(t, "a repeat", claimsWithdrawCall(f, root, claimsNorth, 2))
	claimsMoveTerms(t, f)
	f.code(t, "approving a withdrawn revision", claimsApproveCall(f, second, claimsNorth, 2, digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	refused := claimsHandlerRefusal(t, f, second, claimsRevisionApprove, SampleAdmin2, claimsNorth, map[string]string{"number": "2", "digest": digest})
	if refused.Code != commands.InvalidStage {
		t.Fatalf("a withdrawn revision under moved terms %+v", refused)
	}
	ok(t, "the next revision keeps counting", claimsRecordCall(f, root, claimsNorth, 3, claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))))
	read := pricingGet(f, root, "/claims/contracts/"+claimsNorth)
	revisions := read.body["revisions"].([]any)
	row := revisions[1].(map[string]any)
	if len(revisions) != 3 || row["state"] != claimsWithdrawn || row["withdrawn_by"] != SampleAdmin || row["withdrawn_at"] == nil ||
		row["components"].([]any)[0].(map[string]any)["billing"] != claimsWithdrawn {
		t.Fatalf("read %s", read.raw)
	}
	approved := ok(t, "approve the next revision", claimsApproveCall(f, second, claimsNorth, 3,
		pricingGet(f, root, "/claims/contracts/"+claimsNorth).body["revisions"].([]any)[2].(map[string]any)["digest"].(string)))
	if approved["state"] != claimsApproved {
		t.Fatal(approved)
	}
	f.code(t, "withdrawing an approved revision of the author", claimsWithdrawCall(f, root, claimsNorth, 3), http.StatusUnprocessableEntity, string(commands.InvalidStage))
}

func TestClaimsCommandsAreBoundToTheSessionWorkspaceAndHumans(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	text := claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))
	missing := claimsRecordCall(f, root, "sample-contract-99", 2, text)
	elsewhere := claimsRecordCall(f, root, "c1-elsewhere", 2, text)
	if missing.status != http.StatusForbidden || requestIDs.ReplaceAllString(missing.raw, "") != requestIDs.ReplaceAllString(elsewhere.raw, "") {
		t.Fatalf("not found bodies differ:\n%s\n%s", missing.raw, elsewhere.raw)
	}
	f.setPassword(MemberLogin, pw)
	f.code(t, "the member", f.runWith(f.as(MemberLogin), f.s.Revision(), "claim.revision_record", claimsNorth, map[string]string{"number": "2", "revision": text}), http.StatusForbidden, string(commands.PermissionDenied))
	err := inputAuthorityAs(f, root, func() error {
		_, err := (claimsHandler{s: f.s, kind: claimsRevisionRecord}).Apply(commands.Context{Workspace: SampleWorkspace, User: SampleAdmin, Client: "reporting-app",
			Target: claimsNorth, Fields: map[string]string{"number": "2", "revision": text}})
		return err
	})
	var failure *commands.Failure
	if !errors.As(err, &failure) || failure.Code != commands.PermissionDenied {
		t.Fatalf("an API client: %v", err)
	}
	for _, number := range []string{"0", "101", "x"} {
		failure := claimsHandlerRefusal(t, f, root, claimsRevisionRecord, SampleAdmin, claimsNorth, map[string]string{"number": number, "revision": text})
		if failure.Code != commands.InvalidRequest {
			t.Fatalf("number %s: %+v", number, failure)
		}
	}
	f.s.claims.failed.Store(true)
	f.code(t, "an unusable journal", claimsRecordCall(f, root, claimsNorth, 2, text), http.StatusServiceUnavailable, string(commands.DependencyUnavailable))
	failure = claimsHandlerRefusal(t, f, root, claimsRevisionRecord, SampleAdmin, claimsNorth, map[string]string{"number": "2", "revision": text})
	if failure.Code != commands.DependencyUnavailable {
		t.Fatalf("an unusable journal in the handler: %+v", failure)
	}
}

func TestClaimsErrorsMapToTheirRefusals(t *testing.T) {
	for err, want := range map[error]commands.Code{
		errClaimsDenied:                     commands.PermissionDenied,
		claims.ErrNotRecorded:               commands.PrerequisiteFailed,
		claims.ErrLimit:                     commands.PrerequisiteFailed,
		claims.ErrInvalid:                   commands.InvalidRequest,
		claims.ErrNotFound:                  commands.InvalidStage,
		claims.ErrConflict:                  commands.InvalidStage,
		claims.ErrRejected:                  commands.InvalidStage,
		claims.ErrJournal:                   commands.DependencyUnavailable,
		errors.New("other"):                 commands.DependencyUnavailable,
		refuse(commands.EvidenceStale, "x"): commands.EvidenceStale,
	} {
		var failure *commands.Failure
		if got := claimsRefusal(err); !errors.As(got, &failure) || failure.Code != want {
			t.Errorf("%v: %v", err, got)
		}
	}
	if claimsRefusal(nil) != nil {
		t.Fatal("nil")
	}
}

func TestAFullJournalRefusesARevisionAsAPrerequisite(t *testing.T) {
	f := setup(t, SeedSample)
	f.s.cfg.Access.ClaimsJournalMiB, f.s.cfg.Access.ClaimsJournalReserveMiB, f.s.cfg.Access.ClaimsHolds = 4, 1, 50
	f = f.ready()
	h := f.s.claims
	h.reserve = h.bound - h.journal.Size() - claimsLineOverhead
	text := claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))
	f.code(t, "no room", claimsRecordCall(f, f.as(AdminLogin), claimsNorth, 2, text), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if !f.s.claimsUsable() {
		t.Fatal("a clean refusal failed the journal")
	}
}

func TestPendingRevisionsAreCountedForTheirAuthor(t *testing.T) {
	f := setup(t, SeedSample).ready()
	text := claimsText(t, claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01"))
	ok(t, "record", claimsRecordCall(f, f.as(AdminLogin), claimsNorth, 2, text))
	ok(t, "record", claimsRecordCall(f, f.as(Admin2Login), "sample-contract-02", 2, claimsText(t, claimsDerived(t, f, "sample-contract-02", "2026-07-01", "2028-01-01"))))
	ok(t, "withdraw", claimsWithdrawCall(f, f.as(Admin2Login), "sample-contract-02", 2))
	f.s.domain.Lock()
	tally, err := claimsRevisionTally(f.s)
	f.s.fault = func(at string) bool { return at == "claims-revision-impact" }
	_, faulted := claimsRevisionTally(f.s)
	f.s.fault = nil
	f.s.domain.Unlock()
	if err != nil || len(tally) != 1 || tally[SampleAdmin] != 1 || !errors.Is(faulted, gate.ErrUnavailable) {
		t.Fatal(tally, err, faulted)
	}
	if !claimsProposalStores[0].rechecked {
		t.Fatal("the store is rechecked at approval")
	}
}

func TestTheReserveIsSizedFromTheHoldsShare(t *testing.T) {
	s := DefaultAccessSettings()
	if got := s.claimsReserveBytes(); got != int64(s.ClaimsHolds)*(claimsReserveRecord+claimsLineOverhead) {
		t.Fatalf("default reserve %d", got)
	}
	s.ClaimsWorkspaces = 2
	if got := s.claimsReserveBytes(); got != int64(s.ClaimsHolds/2)*(claimsReserveRecord+claimsLineOverhead) {
		t.Fatalf("shared reserve %d", got)
	}
	s.ClaimsHolds = 10
	if got := s.claimsReserveBytes(); got != int64(s.ClaimsJournalReserveMiB)*mib {
		t.Fatalf("the configured reserve %d", got)
	}
	s = DefaultAccessSettings()
	if s.claimsError() != "" {
		t.Fatal("the defaults")
	}
	s.ClaimsJournalMiB = 64
	if s.claimsError() != "claims_journal_mib" {
		t.Fatal("a journal below the holds reserve")
	}
	s.ClaimsHolds = 1000
	if s.claimsError() != "" {
		t.Fatal("a journal above the holds reserve")
	}
}

func TestConcurrentRevisionApprovalsKeepOneApproval(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	contracts := []string{claimsNorth, "sample-contract-02", "sample-contract-03"}
	digests := map[string]string{}
	for _, contract := range contracts {
		digests[contract] = ok(t, "record", claimsRecordCall(f, root, contract, 2, claimsText(t, claimsDerived(t, f, contract, "2026-07-01", "2028-01-01"))))["digest"].(string)
	}
	var wg sync.WaitGroup
	results := make(chan reply, 3*len(contracts))
	for range 3 {
		for _, contract := range contracts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 100 {
					got := claimsApproveCall(f, second, contract, 2, digests[contract])
					if got.status != http.StatusConflict || !strings.Contains(got.raw, "revision_conflict") {
						results <- got
						return
					}
				}
				results <- reply{status: http.StatusConflict}
			}()
		}
	}
	wg.Wait()
	close(results)
	for got := range results {
		if got.status != http.StatusOK {
			t.Errorf("a concurrent approval %d %s", got.status, got.raw)
		}
	}
	approvals := 0
	f.s.Close()
	for _, op := range claimsOps(t, f) {
		if op.Kind == claims.OpEligibilityApproval && op.Number == 2 {
			approvals++
		}
	}
	if approvals != len(contracts) {
		t.Fatalf("%d approval records", approvals)
	}
}

func claimsOps(t testing.TB, f world) []claims.Op {
	t.Helper()
	read, err := readClaimsJournal(claimsEntries(t, f.s.cfg.Data))
	if err != nil {
		t.Fatal(err)
	}
	return read.ops
}

func claimsSeedIndex(t *testing.T, entries []appendjournal.Entry, kind, contract string) int {
	t.Helper()
	for index, entry := range entries {
		if bytes.Contains(entry.Body, []byte(`"kind":"`+kind+`"`)) && bytes.Contains(entry.Body, []byte(`"contract":"`+contract+`"`)) {
			return index
		}
	}
	t.Fatalf("no seed %s for %s", kind, contract)
	return 0
}

func TestTheSeedLeavesAWithdrawnOrStaleFirstRevisionAlone(t *testing.T) {
	f := setup(t, SeedSample).ready()
	f.s.Close()
	entries := claimsEntries(t, f.s.cfg.Data)
	approval := claimsSeedIndex(t, entries, claims.OpEligibilityApproval, claimsNorth)
	record := claimsSeedIndex(t, entries, claims.OpEligibility, claimsNorth)
	withdrawn := forgeClaims(t, entries, approval, `"kind":"eligibility_approval"`, `"kind":"eligibility_withdrawal"`)
	withdrawn = forgeClaims(t, withdrawn, approval, `{"actor":"`+SampleAdmin2+`"`, `{"actor":"`+SampleAdmin+`"`)
	withdrawn = forgeClaims(t, withdrawn, approval, `"actor":"`+SampleAdmin2+`"`, `"actor":"`+SampleAdmin+`"`)
	stale := append(append([]appendjournal.Entry{}, entries[:approval]...), entries[approval+1:]...)
	stale = forgeClaims(t, stale, record, `"id":"cloud-usage","kind":"csp_usage","billable":true`, `"id":"cloud-usage","kind":"csp_usage","billable":false`)
	pending := append(append([]appendjournal.Entry{}, entries[:approval]...), entries[approval+1:]...)
	for name, c := range map[string]struct {
		entries  []appendjournal.Entry
		approver string
		by       string
	}{
		"withdrawn": {withdrawn, "", SampleAdmin},
		"stale":     {stale, "", ""},
		"pending":   {pending, SampleAdmin2, ""},
	} {
		dir := t.TempDir() + "/data"
		copyClaimsEntries(t, dir, c.entries)
		g, err := f.restartWith(func(cfg *Config) { cfg.Data = dir })
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		view, err := g.s.claims.registry.Eligibility(SampleWorkspace, claimsNorth, 1)
		if err != nil || view.Approver != c.approver || view.WithdrawnBy != c.by {
			t.Errorf("%s: %+v %v", name, view, err)
		}
		if other, err := g.s.claims.registry.Eligibility(SampleWorkspace, "sample-contract-02", 1); err != nil || other.Approver != SampleAdmin2 {
			t.Errorf("%s: the other contracts %+v %v", name, other, err)
		}
		g.s.Close()
	}
}
