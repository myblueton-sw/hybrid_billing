package server

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

const (
	sharedPoolFrom  = "2026-10-01T00:00:00Z"
	sharedPoolTo    = "2026-11-01T00:00:00Z"
	sharedPoolOther = "other-workspace"
)

func sharedPoolRun(f world, a actor, kind, target string, fields map[string]string) reply {
	f.t.Helper()
	return f.runWith(a, f.s.Revision(), sharedPoolCommand+kind, target, fields)
}

func sharedPoolGet(f world, a actor, path string) reply {
	return pricingGet(f, a, "/shared-pools"+path)
}

func sharedPoolOpenFields(version, amount, denominator, capacity, bearer string) map[string]string {
	fields := map[string]string{"version": version, "currency": "KRW", "period_start": sharedPoolFrom, "period_end": sharedPoolTo, "amount": amount, "quantum": "1",
		"denominator": denominator, "residual_bearer": bearer}
	if capacity != "" {
		fields["capacity"] = capacity
	}
	return fields
}

func sharedPoolRunFields(version, run string, extra ...string) map[string]string {
	fields := map[string]string{"version": version, "run": run}
	for index := 0; index+1 < len(extra); index += 2 {
		fields[extra[index]] = extra[index+1]
	}
	return fields
}

func sharedPoolApprovedVersion(t *testing.T, f world, pool string) {
	t.Helper()
	f.ok(t, "open "+pool, sharedPoolRun(f, f.as(AdminLogin), sharedPoolOpen, pool, sharedPoolOpenFields("1", "100", "capacity", "3", "msp")), sharedPoolOpened, "")
	f.code(t, "the opener approves "+pool, sharedPoolRun(f, f.as(AdminLogin), sharedPoolApprove, pool, map[string]string{"version": "1"}), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "approve "+pool, sharedPoolRun(f, f.as(Admin2Login), sharedPoolApprove, pool, map[string]string{"version": "1"}), sharedPoolApproved, "")
}

func sharedPoolSealedChargeback(t *testing.T, f world, pool, run string) {
	t.Helper()
	a1 := f.as(AdminLogin)
	f.ok(t, "start "+run, sharedPoolRun(f, a1, sharedPoolRunStart, pool, sharedPoolRunFields("1", run, "purpose", "chargeback", "chunks", "1")), string(sharedpool.Staging), "")
	weights := `[{"target":"org-a","bearer":"organization","weight":"1"},{"target":"org-b","bearer":"organization","weight":"1"}]`
	f.ok(t, "stage "+run, sharedPoolRun(f, a1, sharedPoolStage, pool, sharedPoolRunFields("1", run, "position", "1", "weights", weights)), string(sharedpool.Staging), "")
	f.ok(t, "seal "+run, sharedPoolRun(f, a1, sharedPoolSeal, pool, sharedPoolRunFields("1", run)), string(sharedpool.Sealed), "")
}

func sharedPoolPublished(t *testing.T, f world, pool, run string) string {
	t.Helper()
	sharedPoolSealedChargeback(t, f, pool, run)
	reviewed := sharedPoolRun(f, f.as(Admin2Login), sharedPoolReview, pool, sharedPoolRunFields("1", run))
	f.ok(t, "review "+run, reviewed, sharedPoolReviewed, "")
	digest, _ := readObject(t, reviewed.body["fields"])["digest"].(string)
	f.ok(t, "publish "+run, sharedPoolRun(f, f.as(Admin2Login), sharedPoolPublish, pool, sharedPoolRunFields("1", run, "digest", digest)), string(sharedpool.Published), "")
	return digest
}

func sharedPoolDetailRun(t *testing.T, got reply) map[string]any {
	t.Helper()
	if got.status != 200 {
		t.Fatalf("detail %s", got.raw)
	}
	return readObject(t, readObject(t, got.body["pool"])["run"])
}

func TestSharedPoolCatalogueRightsReasonsAndHoldRows(t *testing.T) {
	f := setup(t, SeedSample).ready()
	count := 0
	for _, entry := range f.s.commands.Catalogue() {
		kind, ok := strings.CutPrefix(entry.ID, sharedPoolCommand)
		if !ok {
			continue
		}
		count++
		refusals := "[]"
		if sharedPoolFourEyes[kind] {
			refusals = "[self_approval_denied]"
		}
		if entry.Permission.Action != gate.AdministerInstallation || entry.Permission.Kind != gate.InstallationKind || !entry.Mutating || !entry.Rationale || entry.Approval || entry.Author ||
			fmt.Sprint(entry.Refusals) != refusals || !slices.Equal(entry.Reasons, sharedPoolReasons) || !f.s.stepUp(entry.ID) {
			t.Errorf("%s: %+v", entry.ID, entry)
		}
		if holdTable[entry.ID] != (holdRule{holdRefuse, reasonChange}) {
			t.Errorf("%s hold %+v", entry.ID, holdTable[entry.ID])
		}
	}
	if count != len(sharedPoolCommandOrder) || count != 10 {
		t.Fatalf("shared pool commands %d", count)
	}
	doc, err := f.s.Document()
	text := string(doc)
	if err != nil || !strings.Contains(text, `"/shared-pools/{id}"`) || !strings.Contains(text, "allocated plus unallocated equals total") || !strings.Contains(text, "run_unreviewed") ||
		!strings.Contains(text, "must not have proposed it") {
		t.Fatal("shared pool document", err)
	}
}

func TestSharedPoolChargebackIsFourEyesAndConservesThePoolTotal(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	sharedPoolApprovedVersion(t, f, "sp-1")
	f.ok(t, "start", sharedPoolRun(f, a1, sharedPoolRunStart, "sp-1", sharedPoolRunFields("1", "r1", "purpose", "chargeback", "chunks", "1")), string(sharedpool.Staging), "")
	staging := sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-1?run=r1"))
	if calc := readObject(t, staging["calculation"]); calc["state"] != sharedPoolNotReady || fmt.Sprint(calc["reasons"]) != "[chunks_missing]" || staging["conservation"] != nil ||
		len(staging["shares"].([]any)) != 0 {
		t.Fatalf("staging %v", staging)
	}
	weights := `[{"target":"org-a","bearer":"organization","weight":"1"},{"target":"org-b","bearer":"organization","weight":"1"}]`
	f.ok(t, "stage", sharedPoolRun(f, a1, sharedPoolStage, "sp-1", sharedPoolRunFields("1", "r1", "position", "1", "weights", weights)), string(sharedpool.Staging), "")
	f.code(t, "malformed weights", sharedPoolRun(f, a1, sharedPoolStage, "sp-1", sharedPoolRunFields("1", "r1", "position", "1", "weights", `[{"target":"x","extra":1}]`)), 422,
		string(commands.InvalidRequest))
	f.ok(t, "seal", sharedPoolRun(f, a1, sharedPoolSeal, "sp-1", sharedPoolRunFields("1", "r1")), string(sharedpool.Sealed), "")

	review := sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-1?run=r1"))
	conservation := readObject(t, review["conservation"])
	if calc := readObject(t, review["calculation"]); calc["state"] != sharedPoolInReview || fmt.Sprint(calc["reasons"]) != "[review_pending]" ||
		conservation["currency"] != "KRW" || conservation["total"] != "100" || conservation["allocated"] != "66" || conservation["unallocated"] != "34" || conservation["balanced"] != true ||
		readObject(t, conservation["by_bearer"])["organization"] != "66" || readObject(t, conservation["by_bearer"])["msp"] != "34" || len(review["shares"].([]any)) != 3 {
		t.Fatalf("sealed run %v", review)
	}
	f.code(t, "the starter reviews", sharedPoolRun(f, a1, sharedPoolReview, "sp-1", sharedPoolRunFields("1", "r1")), 403, string(commands.SelfApprovalDenied))
	f.code(t, "the starter publishes", sharedPoolRun(f, a1, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r1")), 403, string(commands.SelfApprovalDenied))
	wantReasons(t, "publish before review", sharedPoolRun(f, a2, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r1")), "run_unreviewed")
	reviewed := sharedPoolRun(f, a2, sharedPoolReview, "sp-1", sharedPoolRunFields("1", "r1"))
	f.ok(t, "review", reviewed, sharedPoolReviewed, "")
	digest, _ := readObject(t, reviewed.body["fields"])["digest"].(string)
	wantReasons(t, "a stale digest", sharedPoolRun(f, a2, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r1", "digest", "other-digest")), "review_stale")
	f.ok(t, "publish", sharedPoolRun(f, a2, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r1", "digest", digest)), string(sharedpool.Published), "")
	f.ok(t, "the same publication again", sharedPoolRun(f, a2, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r1", "digest", digest)), string(sharedpool.Published), "")

	published := sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-1"))
	if published["id"] != "r1" || readObject(t, published["calculation"])["state"] != sharedPoolReady || published["digest"] != digest || published["publisher"] != SampleAdmin2 ||
		len(published["totals"].([]any)) != 3 || readObject(t, published["conservation"])["balanced"] != true {
		t.Fatalf("published run %v", published)
	}
	sum := 0
	for _, raw := range published["shares"].([]any) {
		var amount int
		fmt.Sscan(readObject(t, raw)["amount"].(string), &amount)
		sum += amount
	}
	if sum != 100 {
		t.Fatalf("shares sum to %d", sum)
	}
	sharedPoolSealedChargeback(t, f, "sp-1", "r2")
	wantReasons(t, "a second chargeback for the period", sharedPoolRun(f, a2, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r2", "digest",
		sharedPoolRun(f, a2, sharedPoolReview, "sp-1", sharedPoolRunFields("1", "r2")).body["fields"].(map[string]any)["digest"].(string))), "chargeback_overlap")

	list := sharedPoolGet(f, a1, "")
	pool := readObject(t, list.body["pools"].([]any)[0])
	chargebacks := pool["chargebacks"].([]any)
	if list.status != 200 || len(chargebacks) != 1 || readObject(t, chargebacks[0])["run"] != "r1" || readObject(t, readObject(t, chargebacks[0])["conservation"])["unallocated"] != "34" ||
		readObject(t, pool["latest"])["approval"] != sharedPoolApproved || readObject(t, pool["latest"])["total"] != "100" || len(pool["runs"].([]any)) != 2 {
		t.Fatalf("list %s", list.raw)
	}
	for _, raw := range pool["runs"].([]any) {
		if readObject(t, raw)["conservation"] != nil {
			t.Fatalf("a list run row carries amounts %v", raw)
		}
	}
}

func TestSharedPoolHoldsSettlementAndNotReadyReasons(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	sharedPoolApprovedVersion(t, f, "sp-1")
	f.ok(t, "start a showback", sharedPoolRun(f, a1, sharedPoolRunStart, "sp-1", sharedPoolRunFields("1", "s1", "purpose", "showback", "chunks", "1")), string(sharedpool.Staging), "")
	f.ok(t, "stage an unknown weight", sharedPoolRun(f, a1, sharedPoolStage, "sp-1", sharedPoolRunFields("1", "s1", "position", "1", "weights", `[{"target":"org-a","bearer":"organization"}]`)),
		string(sharedpool.Staging), "")
	f.ok(t, "seal into a hold", sharedPoolRun(f, a1, sharedPoolSeal, "sp-1", sharedPoolRunFields("1", "s1")), string(sharedpool.Held), "map[hold:weight_not_known pool:sp-1 run:s1 target:sp-1 version:1]")
	held := sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-1?run=s1"))
	if calc := readObject(t, held["calculation"]); calc["state"] != sharedPoolNotReady || fmt.Sprint(calc["reasons"]) != "[weight_not_known]" || held["conservation"] != nil {
		t.Fatalf("held %v", held)
	}

	f.ok(t, "open by weights", sharedPoolRun(f, a1, sharedPoolOpen, "sp-2", sharedPoolOpenFields("1", "50", "weights", "", "unattributed")), sharedPoolOpened, "")
	wantReasons(t, "a showback on an unapproved version", sharedPoolRun(f, a1, sharedPoolRunStart, "sp-2", sharedPoolRunFields("1", "z0", "purpose", "showback", "chunks", "1")), "purpose_not_served")
	f.ok(t, "start a simulation", sharedPoolRun(f, a1, sharedPoolRunStart, "sp-2", sharedPoolRunFields("1", "z1", "purpose", "simulation", "chunks", "1")), string(sharedpool.Staging), "")
	f.ok(t, "stage zero weights", sharedPoolRun(f, a1, sharedPoolStage, "sp-2", sharedPoolRunFields("1", "z1", "position", "1", "weights", `[{"target":"org-a","bearer":"organization","weight":"0"}]`)),
		string(sharedpool.Staging), "")
	f.ok(t, "seal into a zero denominator", sharedPoolRun(f, a1, sharedPoolSeal, "sp-2", sharedPoolRunFields("1", "z1")), string(sharedpool.Held), "")
	f.ok(t, "propose a settlement", sharedPoolRun(f, a1, sharedPoolSettlePropose, "sp-2", sharedPoolRunFields("1", "z1", "bearer", "unattributed", "reference", "ref-1")), sharedPoolSettlement, "")
	pending := sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-2?run=z1"))
	if calc := readObject(t, pending["calculation"]); fmt.Sprint(calc["reasons"]) != "[zero_denominator settlement_pending]" || readObject(t, pending["pending_settlement"])["proposer"] != SampleAdmin {
		t.Fatalf("pending %v", pending)
	}
	f.s.domain.Lock()
	settlements, errSettlements := sharedPoolSettlementTally(f.s)
	f.s.domain.Unlock()
	if errSettlements != nil || fmt.Sprint(settlements) != "map["+SampleAdmin+":1]" {
		t.Fatalf("settlements %v %v", settlements, errSettlements)
	}
	f.code(t, "the proposer approves", sharedPoolRun(f, a1, sharedPoolSettleApprove, "sp-2", sharedPoolRunFields("1", "z1")), 403, string(commands.SelfApprovalDenied))
	f.ok(t, "a second person approves", sharedPoolRun(f, a2, sharedPoolSettleApprove, "sp-2", sharedPoolRunFields("1", "z1")), string(sharedpool.Sealed), "")
	sealed := sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-2?run=z1"))
	if calc := readObject(t, sealed["calculation"]); calc["state"] != sharedPoolNotReady || fmt.Sprint(calc["reasons"]) != "[publication_pending]" || sealed["conservation"] != nil {
		t.Fatalf("sealed simulation %v", sealed)
	}
	f.ok(t, "publish the simulation", sharedPoolRun(f, a1, sharedPoolPublish, "sp-2", sharedPoolRunFields("1", "z1")), string(sharedpool.Published), "")
	shown := readObject(t, sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-2?run=z1"))["conservation"])
	if shown["total"] != "50" || shown["allocated"] != "0" || shown["unallocated"] != "50" || shown["balanced"] != true {
		t.Fatalf("settled conservation %v", shown)
	}
	f.ok(t, "withdraw", sharedPoolRun(f, a1, sharedPoolWithdraw, "sp-2", sharedPoolRunFields("1", "z1", "reason", "operator")), string(sharedpool.Withdrawn), "")
	if calc := readObject(t, sharedPoolDetailRun(t, sharedPoolGet(f, a1, "/sp-2?run=z1"))["calculation"]); calc["state"] != sharedPoolWithdrawnCalc || fmt.Sprint(calc["reasons"]) != "[operator]" {
		t.Fatalf("withdrawn %v", calc)
	}

	steps := `[{"kind":"direct","amount":"30","denominator":"weights","residual_bearer":"msp"},{"kind":"common","amount":"20","residual_bearer":"msp"}]`
	stepped := sharedPoolOpenFields("1", "50", "", "", "")
	delete(stepped, "denominator")
	delete(stepped, "residual_bearer")
	stepped["steps"] = steps
	f.ok(t, "open a stepped version", sharedPoolRun(f, a1, sharedPoolOpen, "sp-3", stepped), sharedPoolOpened, "")
	wantReasons(t, "approve a stepped version", sharedPoolRun(f, a2, sharedPoolApprove, "sp-3", map[string]string{"version": "1"}), "purpose_not_served")
	stepped["version"], stepped["steps"] = "2", strings.Replace(steps, `"20"`, `"21"`, 1)
	f.code(t, "steps that do not add up", sharedPoolRun(f, a1, sharedPoolOpen, "sp-3", stepped), 422, string(commands.InvalidRequest))
	if row := readObject(t, readObject(t, sharedPoolGet(f, a1, "").body["pools"].([]any)[2])["latest"]); row["approval"] != sharedPoolSimulationOnly {
		t.Fatalf("stepped row %v", row)
	}
	f.s.domain.Lock()
	versions, errVersions := sharedPoolVersionTally(f.s)
	f.s.domain.Unlock()
	if errVersions != nil || fmt.Sprint(versions) != "map["+SampleAdmin+":1]" {
		t.Fatalf("versions %v %v", versions, errVersions)
	}
}

func TestSharedPoolReplayRestoresTheSameReads(t *testing.T) {
	f := setup(t, SeedSample).ready()
	sharedPoolApprovedVersion(t, f, "sp-1")
	sharedPoolPublished(t, f, "sp-1", "r1")
	sharedPoolSealedChargeback(t, f, "sp-1", "r2")
	reads := func(g world) []string {
		a := g.as(Admin3Login)
		out := []string{}
		for _, path := range []string{"", "/sp-1", "/sp-1?run=r2", "/sp-1?version=1&run=r1"} {
			got := sharedPoolGet(g, a, path)
			if got.status != 200 {
				t.Fatalf("%s: %s", path, got.raw)
			}
			out = append(out, got.raw)
		}
		return out
	}
	before := reads(f)
	g := f.restart(nil)
	if after := reads(g); !slices.Equal(before, after) {
		t.Fatalf("replay differs\n%v\n%v", before, after)
	}
	f.ok(t, "a write after restart", sharedPoolRun(g, g.as(AdminLogin), sharedPoolOpen, "sp-2", sharedPoolOpenFields("1", "10", "weights", "", "msp")), sharedPoolOpened, "")
	again := reads(g)
	h := g.restart(nil)
	if after := reads(h); !slices.Equal(again, after) || !strings.Contains(sharedPoolGet(h, h.as(AdminLogin), "").raw, `"sp-2"`) {
		t.Fatalf("second replay differs")
	}
}

func TestSharedPoolTamperedJournalDoesNotStart(t *testing.T) {
	f := setup(t, SeedSample).ready()
	sharedPoolApprovedVersion(t, f, "sp-1")
	sharedPoolPublished(t, f, "sp-1", "r1")
	f.s.Close()
	dir := filepath.Join(f.s.cfg.Data, sharedPoolJournalDir)
	entries, _ := os.ReadDir(dir)
	changed := false
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(data), `"amount":"100"`) {
			changed = os.WriteFile(path, []byte(strings.Replace(string(data), `"amount":"100"`, `"amount":"101"`, 1)), 0o600) == nil
		}
	}
	if !changed {
		t.Fatal("no journal record to tamper")
	}
	if _, err := f.restartWith(nil); err == nil {
		t.Fatal("a tampered journal started")
	}
}

func TestSharedPoolAppendFailureStopsWritesAndReads(t *testing.T) {
	f := setup(t, SeedSample).ready()
	a1 := f.as(AdminLogin)
	f.s.fault = func(step string) bool { return step == "sharedpool-append" }
	f.code(t, "failed append", sharedPoolRun(f, a1, sharedPoolOpen, "sp-1", sharedPoolOpenFields("1", "10", "weights", "", "msp")), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	f.code(t, "a later write", sharedPoolRun(f, a1, sharedPoolOpen, "sp-2", sharedPoolOpenFields("1", "10", "weights", "", "msp")), 503, string(commands.DependencyUnavailable))
	f.code(t, "a later read", sharedPoolGet(f, a1, ""), 503, string(commands.DependencyUnavailable))
}

func TestSharedPoolWorkspacesAreIsolatedInReadsAndCommands(t *testing.T) {
	f := setup(t, SeedSample).ready()
	from, to := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	foreign := func(pool string) sharedpool.Spec {
		return sharedpool.Spec{WorkspaceID: sharedPoolOther, Pool: pool, Version: 1, Currency: "USD", PeriodStart: from, PeriodEnd: to, Amount: "77", Quantum: "1",
			Denominator: sharedpool.ByWeights, ResidualBearer: sharedpool.MSP}
	}
	f.s.domain.Lock()
	r := f.s.sharedPools.registry
	errOpen, errSame := r.OpenPool(foreign("foreign-pool"), "other-opener"), r.OpenPool(foreign("sp-1"), "other-opener")
	errApprove := r.ApproveVersion(sharedPoolOther, "foreign-pool", 1, "other-approver")
	_, errRun := r.StartRun(sharedPoolOther, "foreign-pool", 1, sharedpool.RunSpec{ID: "fr", Purpose: sharedpool.Chargeback, Chunks: 1}, "other-opener")
	f.s.domain.Unlock()
	if errOpen != nil || errSame != nil || errApprove != nil || errRun != nil {
		t.Fatal(errOpen, errSame, errApprove, errRun)
	}
	a1, a2 := f.as(AdminLogin), f.as(Admin2Login)
	sharedPoolApprovedVersion(t, f, "sp-1")
	list := sharedPoolGet(f, a1, "")
	if list.status != 200 || len(list.body["pools"].([]any)) != 1 || strings.Contains(list.raw, "foreign") || strings.Contains(list.raw, "other-opener") || strings.Contains(list.raw, "USD") {
		t.Fatalf("list %s", list.raw)
	}
	if own := sharedPoolGet(f, a1, "/sp-1"); own.status != 200 || strings.Contains(own.raw, "other-opener") || strings.Contains(own.raw, "77") {
		t.Fatalf("own detail %s", own.raw)
	}
	missing := sharedPoolGet(f, a1, "/no-such-pool")
	for name, got := range map[string]reply{"foreign": sharedPoolGet(f, a1, "/foreign-pool"), "missing version": sharedPoolGet(f, a1, "/sp-1?version=7"),
		"missing run": sharedPoolGet(f, a1, "/sp-1?run=fr"), "foreign run": sharedPoolGet(f, a1, "/foreign-pool?run=fr")} {
		if got.status != 404 || got.body["code"] != string(commands.UnsupportedCommand) || fmt.Sprint(got.body["fields"], got.body["next_action"]) != fmt.Sprint(missing.body["fields"], missing.body["next_action"]) ||
			strings.Contains(got.raw, "foreign-pool") {
			t.Fatalf("%s: %s", name, got.raw)
		}
	}
	for name, pair := range map[string][2]reply{
		"approve":  {sharedPoolRun(f, a2, sharedPoolApprove, "foreign-pool", map[string]string{"version": "1"}), sharedPoolRun(f, a2, sharedPoolApprove, "no-such-pool", map[string]string{"version": "1"})},
		"stage":    {sharedPoolRun(f, a1, sharedPoolStage, "foreign-pool", sharedPoolRunFields("1", "fr", "position", "1", "weights", `[{"target":"x","bearer":"msp","weight":"1"}]`)), sharedPoolRun(f, a1, sharedPoolStage, "no-such-pool", sharedPoolRunFields("1", "fr", "position", "1", "weights", `[{"target":"x","bearer":"msp","weight":"1"}]`))},
		"withdraw": {sharedPoolRun(f, a1, sharedPoolWithdraw, "foreign-pool", sharedPoolRunFields("1", "fr", "reason", "operator")), sharedPoolRun(f, a1, sharedPoolWithdraw, "no-such-pool", sharedPoolRunFields("1", "fr", "reason", "operator"))},
	} {
		if pair[0].status != 403 || pair[0].body["code"] != string(commands.PermissionDenied) || pair[0].body["code"] != pair[1].body["code"] || pair[0].status != pair[1].status {
			t.Fatalf("%s: %s / %s", name, pair[0].raw, pair[1].raw)
		}
	}
	wantReasons(t, "another workspace's run under an own pool", sharedPoolRun(f, a1, sharedPoolSeal, "sp-1", sharedPoolRunFields("1", "fr")), "not_found")
	f.s.domain.Lock()
	view, err := r.Run(sharedPoolOther, "foreign-pool", 1, "fr")
	f.s.domain.Unlock()
	if err != nil || view.State != sharedpool.Staging || view.Staged != 0 {
		t.Fatalf("the other workspace changed: %+v %v", view, err)
	}
	f.setPassword(MemberLogin, pw)
	member := f.as(MemberLogin)
	f.code(t, "a member reads", sharedPoolGet(f, member, ""), 403, string(commands.PermissionDenied))
	f.code(t, "a member writes", sharedPoolRun(f, member, sharedPoolOpen, "sp-6", sharedPoolOpenFields("1", "10", "weights", "", "msp")), 403, string(commands.PermissionDenied))
	f.code(t, "an unknown query", sharedPoolGet(f, a1, "?limit=5"), 422, string(commands.InvalidRequest))
	f.code(t, "a repeated query", sharedPoolGet(f, a1, "/sp-1?run=a&run=b"), 422, string(commands.InvalidRequest))
}

func TestSharedPoolChargebackRunsAwaitingPublicationAreCounted(t *testing.T) {
	f := setup(t, SeedSample).ready()
	sharedPoolApprovedVersion(t, f, "sp-1")
	sharedPoolSealedChargeback(t, f, "sp-1", "r1")
	f.s.domain.Lock()
	runs, errRuns := sharedPoolChargebackTally(f.s)
	versions, errVersions := sharedPoolVersionTally(f.s)
	f.s.domain.Unlock()
	if errRuns != nil || errVersions != nil || fmt.Sprint(runs) != "map["+SampleAdmin+":1]" || len(versions) != 0 {
		t.Fatalf("runs %v %v versions %v %v", runs, errRuns, versions, errVersions)
	}
	f.s.fault = func(step string) bool { return step == "sharedpool-impact" }
	f.s.domain.Lock()
	_, errFault := sharedPoolChargebackTally(f.s)
	f.s.domain.Unlock()
	f.s.fault = nil
	if errFault == nil {
		t.Fatal("an unavailable registry was counted")
	}
}

func TestSharedPoolOpenerAndStagerOtherThanTheStarterAreRefusedOnPublish(t *testing.T) {
	f := setup(t, SeedSample).ready()
	opener, approver, starter, stager := f.as(AdminLogin), f.as(Admin2Login), f.as(Admin3Login), f.as(Admin2Login)
	f.ok(t, "open", sharedPoolRun(f, opener, sharedPoolOpen, "sp-1", sharedPoolOpenFields("1", "100", "capacity", "3", "msp")), sharedPoolOpened, "")
	f.ok(t, "approve", sharedPoolRun(f, approver, sharedPoolApprove, "sp-1", map[string]string{"version": "1"}), sharedPoolApproved, "")
	f.ok(t, "start", sharedPoolRun(f, starter, sharedPoolRunStart, "sp-1", sharedPoolRunFields("1", "r1", "purpose", "chargeback", "chunks", "2")), string(sharedpool.Staging), "")
	f.ok(t, "the starter stages", sharedPoolRun(f, starter, sharedPoolStage, "sp-1", sharedPoolRunFields("1", "r1", "position", "1", "weights", `[{"target":"org-a","bearer":"organization","weight":"1"}]`)),
		string(sharedpool.Staging), "")
	f.ok(t, "another person stages", sharedPoolRun(f, stager, sharedPoolStage, "sp-1", sharedPoolRunFields("1", "r1", "position", "2", "weights", `[{"target":"org-b","bearer":"organization","weight":"1"}]`)),
		string(sharedpool.Staging), "")
	f.ok(t, "seal", sharedPoolRun(f, starter, sharedPoolSeal, "sp-1", sharedPoolRunFields("1", "r1")), string(sharedpool.Sealed), "")
	for name, a := range map[string]actor{"the opener": opener, "the stager": stager, "the starter": starter} {
		f.code(t, name+" reviews", sharedPoolRun(f, a, sharedPoolReview, "sp-1", sharedPoolRunFields("1", "r1")), 403, string(commands.SelfApprovalDenied))
		f.code(t, name+" publishes", sharedPoolRun(f, a, sharedPoolPublish, "sp-1", sharedPoolRunFields("1", "r1", "digest", "any-digest")), 403, string(commands.SelfApprovalDenied))
	}
	f.s.domain.Lock()
	view, err := f.s.sharedPools.registry.Run(SampleWorkspace, "sp-1", 1, "r1")
	f.s.domain.Unlock()
	if err != nil || view.State != sharedpool.Sealed || view.Review.Digest != "" || view.Starter != SampleAdmin3 {
		t.Fatalf("a refused publication changed the run: %+v %v", view, err)
	}
}
