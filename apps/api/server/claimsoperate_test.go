package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func claimsNorthUsage(id, source, fingerprint string) claims.Application {
	return claims.Application{ID: id, Scope: claims.Scope{Contract: claimsNorth, Component: "cloud-usage", Instance: claimsInstance}, Start: "2026-03-01", End: "2026-04-01",
		Mode: claims.ModeSource, Source: source, CapQuantity: "100", CapAmount: "50", Quantity: "10", Amount: "5", Currency: "USD", Calculation: "calc-1", Lifetime: 3600,
		Fingerprint: fingerprint}
}

func claimsReserved(t *testing.T, f world, confirm bool, apps ...claims.Application) {
	t.Helper()
	claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
		ids := []string{}
		for _, a := range apps {
			d, err := r.Reserve(SampleWorkspace, a, SampleAdmin)
			if err != nil || d.Reason != "" {
				t.Fatalf("reserve %s: %v %s", a.ID, err, d.Reason)
			}
			ids = append(ids, a.ID)
		}
		if confirm {
			_, refusal, err := r.Confirm(SampleWorkspace, ids, SampleAdmin)
			if refusal.Reason != "" {
				t.Fatalf("confirm %s", refusal.Reason)
			}
			return err
		}
		return nil
	})
}

func claimsOp(f world, a actor, kind, target string, fields map[string]string) reply {
	return f.run(a, claimsCommand+kind, target, fields)
}

func TestReversalsAreTwoPersonAndCancelledByTheAuthorOrAnApprover(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second, third := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login)
	claimsReserved(t, f, true, claimsNorthUsage("u-1", "line-1", ""))
	record := func(id string) string {
		return ok(t, "record "+id, claimsOp(f, root, claimsReversalRecord, "u-1", map[string]string{"reversal": id, "quantity": "1", "amount": "0.5"}))["digest"].(string)
	}
	digest := record("rv-1")
	approve := func(a actor, id, digest string) reply {
		return claimsOp(f, a, claimsReversalApprove, "u-1", map[string]string{"reversal": id, "digest": digest})
	}
	f.code(t, "the author approves", approve(root, "rv-1", digest), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", approve(second, "rv-1", strings.Repeat("0", 64)), http.StatusConflict, string(commands.EvidenceStale))
	f.code(t, "an unknown reversal", approve(second, "rv-9", digest), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	f.code(t, "no right", approve(third, "rv-1", digest), http.StatusForbidden, string(commands.PermissionDenied))
	if got := ok(t, "approve", approve(second, "rv-1", digest)); got["state"] != claims.ReversalEffective {
		t.Fatal(got)
	}
	cancel := func(a actor, id string) reply {
		return claimsOp(f, a, claimsReversalCancel, "u-1", map[string]string{"reversal": id})
	}
	f.code(t, "cancelling an effective reversal", cancel(root, "rv-1"), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	record("rv-2")
	if got := ok(t, "an approver cancels", cancel(second, "rv-2")); got["state"] != claims.ReversalCancelled {
		t.Fatal(got)
	}
	record("rv-3")
	f.code(t, "an administrator without the right cancels", cancel(third, "rv-3"), http.StatusForbidden, string(commands.PermissionDenied))
	f.must(f.s.admin.RevokeGrant("claims-"+string(gate.ApproveClaimChanges)+"-"+SampleAdmin2, 1))
	f.code(t, "a non-author without approval rights cancels", cancel(second, "rv-3"), http.StatusForbidden, string(commands.PermissionDenied))
	if got := ok(t, "the author cancels", cancel(root, "rv-3")); got["state"] != claims.ReversalCancelled {
		t.Fatal(got)
	}
	g := setup(t, SeedSample).ready()
	claimsReserved(t, g, true, claimsNorthUsage("u-1", "line-1", ""))
	digest = ok(t, "record", claimsOp(g, g.as(AdminLogin), claimsReversalRecord, "u-1", map[string]string{"reversal": "rv-1", "quantity": "1", "amount": "0.5"}))["digest"].(string)
	ok(t, "cancel", claimsOp(g, g.as(AdminLogin), claimsReversalCancel, "u-1", map[string]string{"reversal": "rv-1"}))
	f.code(t, "approving a cancelled reversal", claimsOp(g, g.as(Admin2Login), claimsReversalApprove, "u-1", map[string]string{"reversal": "rv-1", "digest": digest}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	digest = ok(t, "record", claimsOp(g, g.as(AdminLogin), claimsReversalRecord, "u-1", map[string]string{"reversal": "rv-2", "quantity": "1", "amount": "0.5"}))["digest"].(string)
	g.must(g.s.admin.RevokeGrant("claims-"+string(gate.OperateClaims)+"-"+SampleAdmin, 1))
	f.code(t, "a revoked author", claimsOp(g, g.as(Admin2Login), claimsReversalApprove, "u-1", map[string]string{"reversal": "rv-2", "digest": digest}),
		http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	f.code(t, "a revoked operator records", claimsOp(g, g.as(AdminLogin), claimsReversalRecord, "u-1", map[string]string{"reversal": "rv-3", "quantity": "1", "amount": "0.5"}),
		http.StatusForbidden, string(commands.PermissionDenied))
}

func TestReleaseIsSingleOperatorAndOnlyForReservations(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	claimsReserved(t, f, false, claimsNorthUsage("u-1", "line-1", ""))
	claimsReserved(t, f, true, claimsNorthUsage("u-2", "line-2", ""))
	f.code(t, "no right", claimsOp(f, f.as(Admin3Login), claimsRelease, "u-1", nil), http.StatusForbidden, string(commands.PermissionDenied))
	if got := ok(t, "release", claimsOp(f, root, claimsRelease, "u-1", nil)); got["state"] != claims.StateReleased || got["application"] != "u-1" {
		t.Fatal(got)
	}
	ok(t, "a repeat", claimsOp(f, root, claimsRelease, "u-1", nil))
	f.code(t, "a confirmed application", claimsOp(f, root, claimsRelease, "u-2", nil), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	claimsReserved(t, f, false, claimsNorthUsage("u-3", "line-3", ""))
	h := f.s.claims
	h.reserve = h.bound - h.journal.Size() - claimsLineOverhead
	f.code(t, "a reversal inside the reserve", claimsOp(f, root, claimsReversalRecord, "u-2", map[string]string{"reversal": "rv-1", "quantity": "1", "amount": "0.5"}),
		http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	ok(t, "a release inside the reserve", claimsOp(f, root, claimsRelease, "u-3", nil))
	g := setup(t, SeedSample).ready()
	pinned := claimsNorthUsage("u-pin", "line-pin", "")
	pinned.Pinned, pinned.Lifetime = true, 0
	claimsReserved(t, g, false, pinned)
	refused := claimsOperatorRefusal(t, g, g.as(AdminLogin), claimsRelease, SampleAdmin, "u-pin", map[string]string{})
	if refused.Code != commands.InvalidStage || len(refused.Fields) != 1 || refused.Fields[0] != claimsPinnedField {
		t.Fatalf("a pinned reservation %+v", refused)
	}
	if view, _ := g.s.claims.registry.Application(SampleWorkspace, "u-pin"); view.State != claims.StateReserved {
		t.Fatal(view.State)
	}
}

func TestTheCancellationRuleIsDocumented(t *testing.T) {
	f := setup(t, SeedSample).ready()
	doc, err := f.s.Document()
	f.must(err)
	var listed map[string]any
	f.must(json.Unmarshal(doc, &listed))
	post := listed["paths"].(map[string]any)["/commands/claim.reversal_cancel"].(map[string]any)["post"].(map[string]any)
	if post["x-authorization"] != claimsCancelRule || !strings.Contains(claimsCancelRule, string(gate.OperateClaims)) || !strings.Contains(claimsCancelRule, string(gate.ApproveClaimChanges)) {
		t.Fatal(post["x-authorization"])
	}
}

func TestARestatementDismissalIsTwoPerson(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	fingerprint := strings.Repeat("a", 64)
	claimsReserved(t, f, true, claimsNorthUsage("u-1", "line-1", fingerprint))
	restated := claimsNorthUsage("u-2", "line-2", fingerprint)
	reserve := func() string {
		var reason string
		claimsDo(t, f, claimsAuthor, gate.OperateClaims, func(r *claims.Registry) error {
			d, err := r.Reserve(SampleWorkspace, restated, SampleAdmin)
			reason = d.Reason
			return err
		})
		return reason
	}
	if reason := reserve(); reason != claims.ReasonUsageRestated {
		t.Fatal(reason)
	}
	f.code(t, "an approval without a dismissal", claimsOp(f, second, claimsDismissApprove, "line-1", map[string]string{"other": "line-2"}), http.StatusUnprocessableEntity,
		string(commands.InvalidStage))
	if got := ok(t, "dismiss", claimsOp(f, root, claimsDismiss, "line-1", map[string]string{"other": "line-2"})); got["state"] != claims.DismissalPending {
		t.Fatal(got)
	}
	f.code(t, "the author approves", claimsOp(f, root, claimsDismissApprove, "line-1", map[string]string{"other": "line-2"}), http.StatusForbidden,
		string(commands.SelfApprovalDenied))
	if reason := reserve(); reason != claims.ReasonUsageRestated {
		t.Fatal("a pending dismissal admitted the restatement")
	}
	if got := ok(t, "approve", claimsOp(f, second, claimsDismissApprove, "line-1", map[string]string{"other": "line-2"})); got["state"] != claims.DismissalEffective {
		t.Fatal(got)
	}
	if reason := reserve(); reason != "" {
		t.Fatal(reason)
	}
	g := setup(t, SeedSample).ready()
	claimsReserved(t, g, true, claimsNorthUsage("u-1", "line-1", fingerprint))
	ok(t, "dismiss", claimsOp(g, g.as(AdminLogin), claimsDismiss, "line-1", map[string]string{"other": "line-2"}))
	g.must(g.s.admin.RevokeGrant("claims-"+string(gate.AuthorClaimRoutes)+"-"+SampleAdmin, 1))
	f.code(t, "a revoked author", claimsOp(g, g.as(Admin2Login), claimsDismissApprove, "line-1", map[string]string{"other": "line-2"}), http.StatusUnprocessableEntity,
		string(commands.PrerequisiteFailed))
}

func claimsLedger(t *testing.T, f world) *erpledger.Registry {
	t.Helper()
	ledger, isRegistry := f.s.erpLedger().(*erpledger.Registry)
	if !isRegistry {
		t.Fatal("the sample ledger")
	}
	return ledger
}

func claimsAnchor(t *testing.T, f world, workspace, id, connection, customer, kind string) {
	t.Helper()
	ledger := claimsLedger(t, f)
	actor := erpledger.Actor{ID: "synthetic-anchor-author", Kind: erpledger.KindHuman}
	if _, err := ledger.ConnectionOf(workspace, connection); err != nil {
		if _, err := ledger.Connect(workspace, erpledger.Connection{ID: connection, Entity: "sample-le-other", System: "synthetic-erp", Transport: erpledger.TransportAPI,
			Capabilities: []string{erpledger.CommandPrepare}, Currency: "USD", Scale: 2, Interval: 3600e9, Owner: actor.ID}, actor); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ledger.Anchor(workspace, erpledger.Anchor{ID: id, Connection: connection, Kind: kind, External: "X-" + id, Customer: customer,
		Sources: []string{"s-" + id}}, actor); err != nil {
		t.Fatal(err)
	}
}

func claimsExternalWorld(t *testing.T) world {
	t.Helper()
	f := setup(t, SeedSample).ready()
	claimsAnchor(t, f, SampleWorkspace, "anchor-1", syntheticDocumentConnection, "sample-le-north", erpledger.AnchorContract)
	claimsAnchor(t, f, SampleWorkspace, "anchor-order", syntheticDocumentConnection, "sample-le-north", erpledger.AnchorSalesOrder)
	claimsAnchor(t, f, SampleWorkspace, "anchor-prepaid", syntheticDocumentConnection, "sample-le-north", erpledger.AnchorPrepaid)
	claimsAnchor(t, f, SampleWorkspace, "anchor-payable", syntheticDocumentConnection, "sample-le-north", erpledger.AnchorPayable)
	claimsAnchor(t, f, SampleWorkspace, "anchor-customer", syntheticDocumentConnection, "sample-le-south", erpledger.AnchorContract)
	claimsAnchor(t, f, SampleWorkspace, "anchor-connection", "synthetic-other-erp", "sample-le-north", erpledger.AnchorContract)
	claimsAnchor(t, f, "other-workspace", "anchor-elsewhere", syntheticDocumentConnection, "sample-le-north", erpledger.AnchorContract)
	rev := claimsDerived(t, f, claimsNorth, "2026-07-01", "2028-01-01")
	rev.Components[0].Route, rev.Components[0].Reference = claims.RouteExternal, "anchor-1"
	digest := ok(t, "revision", claimsRecordCall(f, f.as(AdminLogin), claimsNorth, 2, claimsText(t, rev)))["digest"].(string)
	ok(t, "approve revision", claimsApproveCall(f, f.as(Admin2Login), claimsNorth, 2, digest))
	return f
}

func claimsExternalFields(t *testing.T, id, reference string) map[string]string {
	t.Helper()
	a := claimsNorthUsage(id, "line-x", "")
	a.Start, a.End, a.Lifetime = "2026-08-01", "2026-09-01", 0
	body, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{"application": string(body), "reference": reference}
}

func TestAnExternalApplicationNamesAnAnchorOfTheContractCustomerAndConnection(t *testing.T) {
	f := claimsExternalWorld(t)
	root, second := f.as(AdminLogin), f.as(Admin2Login)
	missing := claimsOp(f, root, claimsExternalRecord, "sample-contract-99", claimsExternalFields(t, "x-1", "anchor-1"))
	for _, reference := range []string{"anchor-customer", "anchor-connection", "anchor-elsewhere", "anchor-none", "anchor-payable"} {
		got := claimsOp(f, root, claimsExternalRecord, claimsNorth, claimsExternalFields(t, "x-1", reference))
		if got.status != http.StatusForbidden || requestIDs.ReplaceAllString(got.raw, "") != requestIDs.ReplaceAllString(missing.raw, "") {
			t.Fatalf("%s: %s, not %s", reference, got.raw, missing.raw)
		}
	}
	f.s.domain.Lock()
	for _, kind := range []string{"anchor-1", "anchor-order", "anchor-prepaid"} {
		if !f.s.claimsAnchorFits(SampleWorkspace, claimsNorth, kind) {
			t.Errorf("%s does not fit", kind)
		}
	}
	f.s.domain.Unlock()
	interval := claimsExternalFields(t, "x-1", "anchor-1")
	interval["application"] = strings.Replace(interval["application"], `"mode":"source"`, `"mode":"interval"`, 1)
	refused := claimsOperatorRefusal(t, f, root, claimsExternalRecord, SampleAdmin, claimsNorth, interval)
	if refused.Code != commands.InvalidRequest || len(refused.Fields) != 1 || refused.Fields[0] != claimsApplicationField {
		t.Fatalf("an interval-mode order %+v", refused)
	}
	other := claimsExternalFields(t, "x-1", "anchor-1")
	other["application"] = strings.Replace(other["application"], claimsNorth, "sample-contract-02", 1)
	f.code(t, "an application of another contract", claimsOp(f, root, claimsExternalRecord, claimsNorth, other), http.StatusUnprocessableEntity, string(commands.InvalidRequest))
	recorded := ok(t, "record", claimsOp(f, root, claimsExternalRecord, claimsNorth, claimsExternalFields(t, "x-1", "anchor-1")))
	if recorded["state"] != claims.StatePending {
		t.Fatal(recorded)
	}
	approve := func(a actor, digest string) reply {
		return claimsOp(f, a, claimsExternalApprove, "x-1", map[string]string{"digest": digest})
	}
	f.code(t, "the recorder approves", approve(root, recorded["digest"].(string)), http.StatusForbidden, string(commands.SelfApprovalDenied))
	f.code(t, "another digest", approve(second, strings.Repeat("0", 64)), http.StatusConflict, string(commands.EvidenceStale))
	if got := ok(t, "approve", approve(second, recorded["digest"].(string))); got["state"] != claims.StateConfirmed {
		t.Fatal(got)
	}
	over := claimsExternalFields(t, "x-2", "anchor-1")
	over["application"] = strings.Replace(over["application"], `"quantity":"10"`, `"quantity":"95"`, 1)
	f.code(t, "a second order beyond the source capacity", claimsOp(f, root, claimsExternalRecord, claimsNorth, over), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	claimsReserved(t, f, true, claimsNorthUsage("u-1", "line-1", ""))
	f.code(t, "approving a platform application", claimsOp(f, second, claimsExternalApprove, "u-1", map[string]string{"digest": strings.Repeat("0", 64)}),
		http.StatusUnprocessableEntity, string(commands.InvalidStage))
	g := claimsExternalWorld(t)
	recorded = ok(t, "record", claimsOp(g, g.as(AdminLogin), claimsExternalRecord, claimsNorth, claimsExternalFields(t, "x-1", "anchor-1")))
	g.must(g.s.admin.RevokeGrant("claims-"+string(gate.AuthorClaimRoutes)+"-"+SampleAdmin, 1))
	f.code(t, "a revoked recorder", claimsOp(g, g.as(Admin2Login), claimsExternalApprove, "x-1", map[string]string{"digest": recorded["digest"].(string)}),
		http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
}

func TestUnknownClaimsTargetsAnswerTheSameBody(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	want := requestIDs.ReplaceAllString(claimsOp(f, root, claimsRelease, "u-none", nil).raw, "")
	for name, got := range map[string]reply{
		"a reversal of a missing application": claimsOp(f, root, claimsReversalRecord, "u-none", map[string]string{"reversal": "rv-1", "quantity": "1", "amount": "1"}),
		"a dismissal of a missing source":     claimsOp(f, root, claimsDismiss, "line-none", map[string]string{"other": "line-2"}),
		"an external of a missing contract":   claimsOp(f, root, claimsExternalRecord, "sample-contract-99", claimsExternalFields(t, "x-1", "anchor-1")),
		"an approval of a missing external":   claimsOp(f, root, claimsExternalApprove, "x-none", map[string]string{"digest": strings.Repeat("0", 64)}),
	} {
		if requestIDs.ReplaceAllString(got.raw, "") != want || got.status != http.StatusForbidden {
			t.Errorf("%s: %s", name, got.raw)
		}
	}
}

func TestConcurrentReleasesReleaseEachReservationOnce(t *testing.T) {
	f := setup(t, SeedSample).ready()
	root := f.as(AdminLogin)
	ids := []string{"u-1", "u-2", "u-3"}
	for index, id := range ids {
		claimsReserved(t, f, false, claimsNorthUsage(id, "line-"+string(rune('1'+index)), ""))
	}
	var wg sync.WaitGroup
	results := make(chan reply, 3*len(ids))
	for range 3 {
		for _, id := range ids {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for range 100 {
					got := claimsOp(f, root, claimsRelease, id, nil)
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
			t.Errorf("a concurrent release %d %s", got.status, got.raw)
		}
	}
	f.s.Close()
	releases := 0
	for _, op := range claimsOps(t, f) {
		if op.Kind == claims.OpRelease {
			releases++
		}
	}
	if releases != len(ids) {
		t.Fatalf("%d release records", releases)
	}
}

func TestClaimsOperationsNeverResolveAnotherWorkspace(t *testing.T) {
	f := claimsReadWorld(t)
	root := f.as(AdminLogin)
	for _, kind := range claimsOperationOrder {
		target := map[string]string{claimsContractTarget: "oc", claimsApplicationTarget: "o-fee", claimsSourceTarget: "o-src"}[claimsOperations[kind].target]
		f.s.domain.Lock()
		_, resolution := (claimsOperator{s: f.s, kind: kind}).Resolve(claimsOther, target)
		f.s.domain.Unlock()
		if resolution != commands.NotFound {
			t.Errorf("%s resolved %s in another workspace", kind, target)
		}
	}
	want := requestIDs.ReplaceAllString(claimsOp(f, root, claimsRelease, "missing", nil).raw, "")
	if got := claimsOp(f, root, claimsRelease, "o-fee", nil); requestIDs.ReplaceAllString(got.raw, "") != want {
		t.Fatalf("%s, not %s", got.raw, want)
	}
}

func claimsOperatorRefusal(t *testing.T, f world, a actor, kind, user, target string, fields map[string]string) *commands.Failure {
	t.Helper()
	err := inputAuthorityAs(f, a, func() error {
		_, err := (claimsOperator{s: f.s, kind: kind}).Apply(commands.Context{Workspace: SampleWorkspace, User: user, Client: ConsoleClient, Target: target, Fields: fields,
			Rationale: "review"})
		return err
	})
	var failure *commands.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("%s: %v", kind, err)
	}
	return failure
}
