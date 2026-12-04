package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const impactText = "row cost money(USD);formula price target price rank 1 output money(USD) quantum 0.01 mode half_even = mul(sum(var(cost)),num(%s));"

var impactProfile = decimal.ProfileSpec{ID: "impact-test", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 14, ResultScale: 4, IntermediateDigits: 60}

func (w formulaWorld) checked(t testing.TB, set string, number int, factor string) string {
	t.Helper()
	ok(t, "draft", w.run(w.a, fc(formulaDraft), formulaTarget, revisionFields(set, number, "text", fmt.Sprintf(impactText, factor))))
	return ok(t, "check", w.run(w.a, fc(formulaCheck), formulaTarget, revisionFields(set, number)))["digest"].(string)
}

func (w formulaWorld) startImpact(a actor, set string, number, epoch int) reply {
	w.t.Helper()
	return w.run(a, fc(formulaImpactStart), formulaTarget, revisionFields(set, number, "expected_epoch", fmt.Sprint(epoch)))
}

func (w formulaWorld) started(t testing.TB, set string, number, epoch int) map[string]any {
	t.Helper()
	return ok(t, "impact start", w.startImpact(w.a, set, number, epoch))
}

func (w formulaWorld) plant(t testing.TB, workspace, set string, number int, currency, cost string, ids ...string) {
	t.Helper()
	w.plantWith(t, workspace, set, number, currency, cost, nil, ids...)
}

func (w formulaWorld) plantWith(t testing.TB, workspace, set string, number int, currency, cost string, change func(*chargeInput), ids ...string) {
	t.Helper()
	profile, err := decimal.NewProfile(impactProfile)
	if err != nil {
		t.Fatal(err)
	}
	view, err := w.s.formula.registry.Revision(w.s.Workspace(), set, number)
	if err != nil {
		t.Fatal(err)
	}
	content, _ := w.s.formula.registry.Content(w.s.Workspace(), set, number)
	compiled, _, err := formula.Compile(profile, view.Limits, content)
	if err != nil {
		t.Fatal(err)
	}
	in := chargeInput{SourceMode: "synthetic", Workspace: workspace, Customer: "customer-1", Entity: "entity-1", From: "2026-11-01", To: "2026-12-01", Profile: impactProfile,
		Limits: rating.Limits{Rules: 8, Tiers: 4, Discounts: 3, Lines: 50, Intermediate: 60},
		Policy: rating.Policy{ID: "pol-1", Version: "v1", Currency: currency, CostBasis: rating.Billed, Quantum: "0.01", Mode: "half_even", Path: rating.Resale,
			Eligible: []rating.Class{rating.CSPUsage}, Rules: []rating.Rule{{ID: "pool", Level: rating.Default, Type: rating.Formula,
				Formula: &rating.FormulaRef{Set: set, Target: "price", Revision: number, Digest: view.Digest}}}},
		Lines: []rating.Line{{ID: "line-1", Class: rating.CSPUsage, Cost: cost, Quantity: "1", Currency: currency, Unit: "gb"}}}
	result := rating.Result{Currency: currency, Total: cost}
	if made, err := rating.CompileWith(profile, in.Limits, in.Policy, []rating.FormulaRevision{{Set: set, Revision: number, Digest: view.Digest, Compiled: compiled}}); err == nil {
		if result, err = made.Rate(in.Lines); err != nil {
			t.Fatal(err)
		}
	}
	if change != nil {
		change(&in)
	}
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	defer store.mu.Unlock()
	if store.records == nil {
		store.records = map[[2]string]chargeRecord{}
	}
	for _, id := range ids {
		in.ID = id
		input, _ := json.Marshal(in)
		envelope, _ := json.Marshal(chargeEnvelope{Schema: "hb_charge_candidate_v8", Input: in, Result: result})
		sum := sha256.Sum256(envelope)
		store.records[[2]string{workspace, id}] = chargeRecord{input: input, envelope: envelope, digest: hex.EncodeToString(sum[:])}
	}
}

func (w formulaWorld) refusal(set string, number, epoch int) string {
	w.s.domain.Lock()
	defer w.s.domain.Unlock()
	_, err := formulaHandler{s: w.s, kind: formulaImpactStart}.startImpact(commands.Context{Workspace: w.s.Workspace(), User: SampleAdmin, Client: ConsoleClient,
		Target: formulaTarget, Rationale: "sample reason", Fields: revisionFields(set, number, "expected_epoch", fmt.Sprint(epoch)), At: w.s.clock()})
	failure, _ := err.(*commands.Failure)
	if failure == nil {
		return fmt.Sprint(err)
	}
	return fmt.Sprint(failure.Code, failure.Fields)
}

func (w formulaWorld) digestOf(workspace, id string) string {
	c, _ := w.s.chargeProducer.candidates.read(workspace, id)
	return c.Digest
}

func (w formulaWorld) drain() { w.s.drainFormulaImpact() }

func (w formulaWorld) job(t testing.TB, id string) jobs.JobView {
	t.Helper()
	v, err := w.s.jobs.Job(w.s.Workspace(), id)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (w formulaWorld) failedWith(t testing.TB, name, id, code string) {
	t.Helper()
	v := w.job(t, id)
	found := false
	for _, task := range v.Tasks {
		found = found || task.Code == code
	}
	if v.State != jobs.Failed || !found {
		t.Errorf("%s: %s %+v", name, v.State, v.Tasks)
	}
}

func (w formulaWorld) state(t testing.TB, set string, number int) formula.RevisionView {
	t.Helper()
	view, err := w.s.formula.registry.Revision(w.s.Workspace(), set, number)
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func handPrint(label string, fields ...string) string {
	var out bytes.Buffer
	for _, text := range append([]string{label}, fields...) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(text)))
		out.Write(size[:])
		out.WriteString(text)
	}
	sum := sha256.Sum256(out.Bytes())
	return hex.EncodeToString(sum[:])
}

func TestFormulaImpactStartIsAJobOfItsOwnKind(t *testing.T) {
	f := setup(t, SeedSample).ready()
	entry, found := commands.Entry{}, false
	for _, each := range f.s.commands.Catalogue() {
		if each.ID == fc(formulaImpactStart) {
			entry, found = each, true
		}
	}
	if !found || entry.Permission.Action != gate.RunFormulaImpact || !entry.Mutating || !entry.Rationale || !f.s.stepUp(entry.ID) ||
		holdTable[entry.ID] != (holdRule{holdRefuse, reasonChange}) {
		t.Fatalf("impact start %+v", entry)
	}
	kind := f.s.jobKindTable[formulaImpactKind]
	if kind.action != gate.RunFormulaImpact || kind.startedBy != "formula.impact_start" || kind.limits.PerType != 2 || kind.limits.PerWorkspace != 1 ||
		kind.limits.Batch != 1 || kind.limits.Repeatable || !kind.limits.Cancellable || fmt.Sprint(kind.limits.Workers) != "[system:formula-impact]" {
		t.Fatalf("job kind %+v", kind)
	}
	pairs := []formulaPair{{ID: "c-1", Digest: formulaDigestA}, {ID: "c-2", Digest: formulaDigestB}}
	if got := formulaManifestDigest("ws", "pricing", 2, 7, pairs); got != handPrint("formula_impact_manifest_v1", "ws", "pricing", "2", "7", "2", "c-1", formulaDigestA, "c-2", formulaDigestB) {
		t.Errorf("manifest digest %s", got)
	}
	subjects := []formulaSubject{{ID: "c-1", Digest: formulaDigestA, State: "changed", Baseline: "20", New: "30", Delta: "10", Currency: "USD"},
		{ID: "c-2", Digest: formulaDigestB, State: formulaUnchanged, Baseline: "5", Currency: "USD"}}
	if got := formulaResultDigest(formulaDigestA, subjects); got != handPrint("formula_impact_result_v1", formulaDigestA, "c-1", formulaDigestA, "changed", "20", "30", "10", "USD",
		"c-2", formulaDigestB, "unchanged", "5", "", "", "USD") {
		t.Errorf("result digest %s", got)
	}
	if got := formulaImpactBytes(100000); got != 2048+4096+2*256+400*(160*1024+256) || got+16*mib+formulaFixedBytes > 256*mib {
		t.Errorf("the room for the largest impact %d does not fit the 256 MiB default", got)
	}
}

func TestAnEmptyManifestRecordsAFullImpactOverZeroSubjects(t *testing.T) {
	w := formulaSetup(t, nil)
	ws := w.s.Workspace()
	digest := w.checked(t, "pricing", 1, "2")
	w.plant(t, "other-ws", "pricing", 1, "USD", "10.00", "c-other")
	w.code(t, "a stale epoch", w.startImpact(w.a, "pricing", 1, 1), http.StatusConflict, string(commands.RevisionConflict))
	w.code(t, "an administrator without the right", w.startImpact(w.c, "pricing", 1, 0), http.StatusForbidden, string(commands.PermissionDenied))
	w.code(t, "a missing revision", w.startImpact(w.a, "pricing", 2, 0), http.StatusUnprocessableEntity, string(commands.InvalidStage))
	fields := w.started(t, "pricing", 1, 0)
	manifest := handPrint("formula_impact_manifest_v1", ws, "pricing", "1", "0", "0")
	job := "formula-impact:" + manifest[:24] + ":1"
	if fields["state"] != formulaImpactStarted || fields["manifest_digest"] != manifest || fields["job"] != job || fields["attempt"] != "1" || fields["subjects"] != "0" ||
		fields["parts"] != "1" || fields["digest"] != digest {
		t.Fatalf("start %v", fields)
	}
	if v := w.job(t, job); v.Type != formulaImpactKind || len(v.Tasks) != 1 || v.Tasks[0].Input != "0:0" {
		t.Fatalf("job %+v", v)
	}
	w.drain()
	if v := w.job(t, job); v.State != jobs.Succeeded {
		t.Fatalf("job %+v", v)
	}
	view := w.state(t, "pricing", 1)
	impact := view.Impact.Impact
	if view.State != formula.StateImpactRecorded || impact.Manifest != job || impact.ManifestDigest != manifest || impact.Evaluated != 0 || impact.Absolute != "0" ||
		impact.Currency != "USD" || impact.Requester != SampleAdmin || impact.Coverage != formula.CoverageFull || len(impact.Differences) != 0 ||
		impact.ResultDigest != handPrint("formula_impact_result_v1", manifest) || view.Impact.RecordedBy != SampleAdmin {
		t.Fatalf("impact %+v", view.Impact)
	}
	starts := 0
	for _, record := range fxRecords(t, formulaJournalPath(w.s.cfg.Data)) {
		if string(record["kind"]) == `"`+recordFormulaStart+`"` {
			starts++
			var start formulaStartRecord
			if err := strictDecode(record["body"], &start); err != nil || start.Attempt != 1 || start.Job != job || start.Actor != SampleAdmin || start.Subjects != 0 {
				t.Errorf("start record %+v %v", start, err)
			}
		}
	}
	if starts != 1 {
		t.Fatalf("start records %d", starts)
	}
}

func TestImpactPartsHoldAtMostTwoHundredFiftySubjects(t *testing.T) {
	for _, n := range []int{249, 250, 251} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			w := formulaSetup(t, nil)
			w.checked(t, "pricing", 1, "2")
			w.checked(t, "pricing", 2, "3")
			ids := []string{}
			for index := range n {
				ids = append(ids, fmt.Sprintf("c-%04d", index))
			}
			w.plant(t, w.s.Workspace(), "pricing", 1, "USD", "10.00", ids...)
			fields := w.started(t, "pricing", 2, 0)
			inputs := []string{}
			for _, task := range w.job(t, fields["job"].(string)).Tasks {
				inputs = append(inputs, task.Input)
			}
			want := map[int]string{249: "[0:249]", 250: "[0:250]", 251: "[0:250 250:251]"}[n]
			if fmt.Sprint(inputs) != want || fields["subjects"] != fmt.Sprint(n) {
				t.Fatalf("parts %v %v", inputs, fields)
			}
			w.drain()
			if v := w.job(t, fields["job"].(string)); v.State != jobs.Succeeded {
				t.Fatalf("job %+v", v)
			}
			impact := w.state(t, "pricing", 2).Impact.Impact
			subjects := []string{}
			for _, id := range ids {
				subjects = append(subjects, id, w.digestOf(w.s.Workspace(), id), "changed", "20", "30", "10", "USD")
			}
			if impact.Evaluated != n || impact.Changed != n || len(impact.Differences) != n || impact.Absolute != fmt.Sprintf("%d0", n) ||
				impact.Differences[n-1] != (formula.Difference{Subject: ids[n-1], SubjectDigest: w.digestOf(w.s.Workspace(), ids[n-1]), State: "changed", Baseline: "20", New: "30", Delta: "10"}) ||
				impact.ResultDigest != handPrint("formula_impact_result_v1", append([]string{impact.ManifestDigest}, subjects...)...) {
				t.Fatalf("impact %d %d %s %+v", impact.Evaluated, impact.Changed, impact.Absolute, impact.Differences[n-1])
			}
		})
	}
}

func TestFailedOrCancelledImpactsRecordNothingAndASecondAttemptRuns(t *testing.T) {
	cases := []struct {
		name, code string
		currency   string
		before     func(w formulaWorld, job string)
	}{
		{"a part failure", impactPartFailed, "USD", func(w formulaWorld, _ string) {
			w.s.fault = func(step string) bool { return step == "formula-impact-part" }
		}},
		{"a cancellation", "", "USD", func(w formulaWorld, job string) { ok(w.t, "cancel", w.run(w.a, "jobs.cancel", jobTarget+job, nil)) }},
		{"a stale subject", impactStale, "USD", func(w formulaWorld, _ string) {
			w.plant(w.t, w.s.Workspace(), "pricing", 1, "USD", "11.00", "c-1")
		}},
		{"a mixed currency", impactMixedCurrency, "EUR", func(formulaWorld, string) {}},
		{"a withdrawal between start and finish", impactSuperseded, "USD", func(w formulaWorld, _ string) {
			ok(w.t, "withdraw", w.run(w.a, fc(formulaWithdraw), formulaTarget, revisionFields("pricing", 2, "reason", "mistake")))
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := formulaSetup(t, nil)
			w.checked(t, "pricing", 1, "2")
			w.checked(t, "pricing", 2, "3")
			w.plant(t, w.s.Workspace(), "pricing", 1, "USD", "10.00", "c-1")
			w.plant(t, w.s.Workspace(), "pricing", 1, c.currency, "10.00", "c-2")
			first := w.started(t, "pricing", 2, 0)["job"].(string)
			c.before(w, first)
			w.drain()
			w.s.fault = nil
			view := w.state(t, "pricing", 2)
			if view.Impact != nil || (view.State != formula.StateChecked && view.State != formula.StateWithdrawn) {
				t.Fatalf("recorded %+v", view)
			}
			if c.code == "" {
				if v := w.job(t, first); v.State != jobs.Cancelled {
					t.Fatalf("cancelled %+v", v)
				}
			} else {
				w.failedWith(t, c.name, first, c.code)
			}
			if view.State == formula.StateWithdrawn {
				return
			}
			w.plant(t, w.s.Workspace(), "pricing", 1, "USD", "10.00", "c-1", "c-2")
			second := w.started(t, "pricing", 2, 0)
			if second["attempt"] != "2" || !strings.HasSuffix(second["job"].(string), ":2") {
				t.Fatalf("second attempt %v", second)
			}
			w.drain()
			if view := w.state(t, "pricing", 2); view.State != formula.StateImpactRecorded || view.Impact.Impact.Manifest != second["job"] || view.Impact.Impact.Changed != 2 {
				t.Fatalf("second attempt recorded %+v", view.Impact)
			}
		})
	}
}

func TestAnActivationBetweenStartAndFinishRecordsNothing(t *testing.T) {
	w := formulaSetup(t, nil)
	ws := w.s.Workspace()
	w.checked(t, "pricing", 1, "2")
	w.checked(t, "pricing", 2, "3")
	formulaDo(t, w.s, "impact", func(r *formula.Registry) error {
		return errOf(r.RecordImpact(ws, "pricing", 1, "worker", formulaImpact(0, 0)))
	})
	view := w.state(t, "pricing", 1)
	grant := formula.Approval{Request: "req-1", RequestDigest: formulaDigestA, Policy: "policy-1", Requester: "requester", Approvers: []string{"approver"}, Subject: view.Impact.Subject, Amount: "1000"}
	formulaDo(t, w.s, "approval", func(r *formula.Registry) error { return errOf(r.RecordApproval(ws, "pricing", 1, grant)) })
	job := w.started(t, "pricing", 2, 0)["job"].(string)
	formulaDo(t, w.s, "activate", func(r *formula.Registry) error {
		return errOf(r.Activate(ws, "pricing", 1, "activator", w.s.clock().UTC().Truncate(24*time.Hour)))
	})
	w.drain()
	w.failedWith(t, "an activation", job, impactSuperseded)
	if view := w.state(t, "pricing", 2); view.Impact != nil {
		t.Fatalf("recorded %+v", view.Impact)
	}
}

func TestImpactLimitsRoomAndWorkspaces(t *testing.T) {
	w := formulaSetup(t, func(c *Config) { c.Access.FormulaSubjects = 100000 })
	ws := w.s.Workspace()
	w.checked(t, "pricing", 1, "2")
	w.checked(t, "pricing", 2, "3")
	tasks := w.s.cfg.Access.jobLimits().Tasks
	ids := []string{}
	for index := range tasks*formula.PartSize + 1 {
		ids = append(ids, fmt.Sprintf("c-%06d", index))
	}
	w.plant(t, ws, "pricing", 1, "USD", "10.00", ids...)
	w.code(t, "parts beyond the task limit", w.startImpact(w.a, "pricing", 2, 0), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if got := w.refusal("pricing", 2, 0); got != "prerequisite_failed[limit_exceeded]" {
		t.Fatalf("parts beyond the task limit: %s", got)
	}
	store := &w.s.chargeProducer.candidates
	store.mu.Lock()
	delete(store.records, [2]string{ws, ids[len(ids)-1]})
	store.mu.Unlock()
	at := w.started(t, "pricing", 2, 0)
	if at["parts"] != fmt.Sprint(tasks) {
		t.Fatalf("parts at the task limit %v", at)
	}
	w.code(t, "a second job in the workspace", w.startImpact(w.a, "pricing", 1, 0), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if got := w.refusal("pricing", 1, 0); got != "prerequisite_failed[limit_exceeded]" {
		t.Fatalf("a second job in the workspace: %s", got)
	}
	ok(t, "cancel", w.run(w.a, "jobs.cancel", jobTarget+at["job"].(string), nil))
	store.mu.Lock()
	store.records = map[[2]string]chargeRecord{}
	store.mu.Unlock()
	w.plant(t, "other-ws", "pricing", 1, "USD", "10.00", "c-other")
	w.plant(t, ws, "pricing", 1, "USD", "10.00", "c-own")
	own := w.started(t, "pricing", 1, 0)
	if own["subjects"] != "1" || own["manifest_digest"] != handPrint("formula_impact_manifest_v1", ws, "pricing", "1", "0", "1", "c-own", w.digestOf(ws, "c-own")) {
		t.Fatalf("another workspace's candidate entered %v", own)
	}
	w.drain()
	host := w.s.formula
	for host.journal.Size()+formulaImpactBytes(1) <= host.bound-host.reserve {
		if err := host.journal.AppendPlain(recordFormulaDiscard, json.RawMessage(`"`+strings.Repeat("f", 1<<19)+`"`)); err != nil {
			t.Fatal(err)
		}
	}
	before := host.journal.Size()
	w.code(t, "no journal room", w.startImpact(w.a, "pricing", 2, 0), http.StatusUnprocessableEntity, string(commands.PrerequisiteFailed))
	if got := w.refusal("pricing", 2, 0); got != "prerequisite_failed[journal_room]" || host.journal.Size() != before {
		t.Fatalf("no journal room: %s", got)
	}
}

func TestARestartDuringAnImpactRecordsNothingAndANewStartWorks(t *testing.T) {
	w := formulaSetup(t, nil)
	w.checked(t, "pricing", 1, "2")
	first := w.started(t, "pricing", 1, 0)
	leases, err := w.s.jobs.Lease(formulaImpactWorker, []string{formulaImpactKind}, 1)
	if err != nil || len(leases) != 1 {
		t.Fatalf("lease %v %v", leases, err)
	}
	g := formulaWorld{world: w.restart(nil)}
	g.a = g.as(AdminLogin)
	if _, err := g.s.jobs.Job(g.s.Workspace(), first["job"].(string)); err == nil {
		t.Fatal("the job survived the restart")
	}
	g.drain()
	if view := g.state(t, "pricing", 1); view.Impact != nil || view.State != formula.StateChecked {
		t.Fatalf("recorded across a restart %+v", view)
	}
	second := g.started(t, "pricing", 1, 0)
	if second["attempt"] != "2" || second["manifest_digest"] != first["manifest_digest"] {
		t.Fatalf("after a restart %v", second)
	}
	g.drain()
	if view := g.state(t, "pricing", 1); view.State != formula.StateImpactRecorded || view.Impact.Impact.Manifest != second["job"] {
		t.Fatalf("after a restart %+v", view)
	}
}

func TestAJournalFailureInAnImpactBatchIsAnUnknownOutcome(t *testing.T) {
	for _, c := range []struct {
		name     string
		changed  bool
		recorded bool
	}{
		{"the complete batch is on disk", false, true},
		{"only the header is on disk", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := formulaSetup(t, nil)
			w.checked(t, "pricing", 1, "2")
			w.checked(t, "pricing", 2, "3")
			number := 1
			if c.changed {
				w.plant(t, w.s.Workspace(), "pricing", 1, "USD", "10.00", "c-1")
				number = 2
			}
			job := w.started(t, "pricing", number, 0)["job"].(string)
			w.s.fault = func(step string) bool { return step == "formula-append" }
			w.drain()
			w.s.fault = nil
			if v := w.job(t, job); v.State != jobs.Waiting || v.Reason != jobs.OutcomeUnknown || v.Tasks[0].Code != impactJournalUnknown {
				t.Fatalf("job %+v", v)
			}
			w.code(t, "a write after the failure", w.run(w.a, fc(formulaDraft), formulaTarget, draftFields("other", 1, "2")), http.StatusServiceUnavailable,
				string(commands.DependencyUnavailable))
			g := formulaWorld{world: w.restart(nil)}
			view := g.state(t, "pricing", number)
			if (view.Impact != nil) != c.recorded || (view.State == formula.StateImpactRecorded) != c.recorded {
				t.Fatalf("after restart %+v", view)
			}
		})
	}
}

func TestImpactStartRecordsMustCountAttemptsInOrder(t *testing.T) {
	w := formulaSetup(t, nil)
	w.checked(t, "pricing", 1, "2")
	w.started(t, "pricing", 1, 0)
	w.s.Close()
	entries := formulaEntries(t, w.s.cfg.Data)
	for index, entry := range entries {
		if entry.Kind != recordFormulaStart {
			continue
		}
		dir := t.TempDir() + "/data"
		copyFormulaEntries(t, dir, append(append([]appendjournal.Entry(nil), entries[:index+1]...), entries[index:]...))
		_, err := startFormulas(t, dir, &formulaClock{now: formulaStart}, nil)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "out of attempt order") {
			t.Fatalf("a repeated attempt: %v", err)
		}
		return
	}
	t.Fatal("no start record")
}

func TestHeldAndFailedSubjectsAreListedWithoutAmounts(t *testing.T) {
	w := formulaSetup(t, nil)
	ws := w.s.Workspace()
	w.checked(t, "pricing", 1, "2")
	w.checked(t, "pricing", 2, "3")
	w.plant(t, ws, "pricing", 1, "USD", "10.00", "c-1", "c-same")
	w.plant(t, ws, "pricing", 1, "USD", "-5.00", "c-held")
	w.plantWith(t, ws, "pricing", 1, "USD", "10.00", func(in *chargeInput) { in.Limits.Rules = 0 }, "c-failed")
	w.plantWith(t, ws, "pricing", 1, "USD", "0", nil, "c-zero")
	w.started(t, "pricing", 2, 0)
	w.drain()
	impact := w.state(t, "pricing", 2).Impact.Impact
	states := map[string]formula.Difference{}
	for _, d := range impact.Differences {
		states[d.Subject] = d
	}
	if impact.Evaluated != 5 || impact.Changed != 2 || impact.WithoutValue != 2 || impact.Failed != 1 || len(impact.Differences) != 5 || impact.Absolute != "20" ||
		states["c-held"].State != formula.DifferenceWithout || states["c-held"].New != "" || states["c-held"].Delta != "" ||
		states["c-failed"].State != formula.DifferenceFailed || states["c-failed"].New != "" || states["c-zero"].State != formula.DifferenceWithout {
		t.Fatalf("impact %+v", impact)
	}
	w.started(t, "pricing", 1, 0)
	w.drain()
	same := w.state(t, "pricing", 1).Impact.Impact
	if same.Evaluated != 5 || same.Changed != 0 || same.WithoutValue != 2 || same.Failed != 1 || len(same.Differences) != 3 || same.Absolute != "0" {
		t.Fatalf("an unchanged revision %+v", same)
	}
}
