package poolinputs

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type ledger struct {
	t         testing.TB
	workspace string
	calls     []string
	missing   map[string]error
	measure   map[string]string
	bend      func(*Statement)
}

func (l *ledger) Statement(workspace, source, organization string, from, until time.Time) (Statement, error) {
	l.calls = append(l.calls, fmt.Sprintf("%s/%s/%s/%s/%s", workspace, source, organization, from.Format(time.DateOnly), until.Format(time.DateOnly)))
	if workspace != l.workspace {
		l.t.Errorf("a statement asked for workspace %s", workspace)
	}
	if err := l.missing[organization]; err != nil {
		return Statement{}, err
	}
	days := int(until.Sub(from) / day)
	made := Statement{Workspace: workspace, Source: source, ID: "qs-" + organization, Organization: organization, From: from, Until: until,
		CPUSeconds: fmt.Sprint(days * 10), MemoryByteSeconds: fmt.Sprint(days * 1000), DiskByteSeconds: "0"}
	if text, stated := l.measure[organization]; stated {
		made.CPUSeconds = text
	}
	if l.bend != nil {
		l.bend(&made)
	}
	return made, nil
}

func basis() Basis {
	return Basis{From: date(6, 1), Until: date(7, 1), Source: "vm-source", Measure: CPUSeconds, Size: 2,
		Targets: []Target{
			{ID: "org-3", From: date(1, 1), Until: date(12, 1)},
			{ID: "org-1", From: date(1, 1), Until: date(12, 1)},
			{ID: "org-2", From: date(6, 11), Until: date(12, 1)},
			{ID: "org-4", From: date(1, 1), Until: date(6, 21)},
			{ID: "org-5", From: date(7, 1), Until: date(8, 1)},
		},
		Ratios:       map[string]string{"org-1": "1", "org-2": "2.5", "org-3": "0", "org-4": "4", "org-5": "-1"},
		Reservations: map[string]string{"org-1": "7", "org-2": "0", "org-3": "1.25", "org-4": "1"},
	}
}

func everyStep(t testing.TB) Result {
	t.Helper()
	result, err := classified(t, inputs(), newWorld(t,
		line("l1", "acct-a", "10", cells{"service": "db"}),
		line("l2", "acct-a", "5", cells{"service": "cache"}),
		line("l3", "acct-a", "3", cells{"service": "db"}),
		line("l4", "acct-a", "2", cells{"team": "blue"}),
		line("l5", "acct-a", "4", cells{"category": "network"}),
		line("l6", "acct-a", "6", cells{"category": "compute"}),
		line("l7", "acct-a", "8", cells{"pricing": "reserved"}),
		line("l8", "acct-a", "9", nil),
	))
	if err != nil || len(result.Steps) != 6 {
		t.Fatalf("%+v %v", result, err)
	}
	return result
}

func planText(plan Plan) string {
	var parts []string
	for _, chunk := range plan.Chunks {
		var weights []string
		for _, one := range chunk.Weights {
			weights = append(weights, one.Target+"="+one.Weight)
		}
		parts = append(parts, fmt.Sprintf("%s#%d[%s]", chunk.Step, chunk.Position, strings.Join(weights, " ")))
	}
	return strings.Join(parts, " ")
}

func TestWeightsComeFromLinesStatedValuesAndStatements(t *testing.T) {
	result := everyStep(t)
	statements := &ledger{t: t, workspace: "ws1"}
	plan, err := Weights(profileOf(t), "ws1", inputs(), basis(), result, statements, limits)
	if err != nil || plan.Held {
		t.Fatalf("%+v %v", plan, err)
	}
	if got := planText(plan); got != "direct#1[org-1=13 org-2=5] tag#1[org-3=2] ratio#1[org-1=1 org-2=2.5] ratio#2[org-3=0 org-4=4] usage#1[org-1=300 org-2=200] usage#2[org-3=300 org-4=200] reservation#1[org-1=7 org-2=0] reservation#2[org-3=1.25 org-4=1]" {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(plan.Declared, []Declared{{Direct, 1}, {Tag, 1}, {Ratio, 2}, {Usage, 2}, {Reservation, 2}, {Common, 0}}) {
		t.Fatalf("%+v", plan.Declared)
	}
	if !reflect.DeepEqual(statements.calls, []string{"ws1/vm-source/org-1/2026-06-01/2026-07-01", "ws1/vm-source/org-2/2026-06-11/2026-07-01", "ws1/vm-source/org-3/2026-06-01/2026-07-01", "ws1/vm-source/org-4/2026-06-01/2026-06-21"}) {
		t.Fatalf("%v", statements.calls)
	}
	if !reflect.DeepEqual(plan.Statements, []Pin{{"org-1", "qs-org-1"}, {"org-2", "qs-org-2"}, {"org-3", "qs-org-3"}, {"org-4", "qs-org-4"}}) {
		t.Fatalf("%+v", plan.Statements)
	}
	seen := map[string]bool{}
	for _, chunk := range plan.Chunks {
		if len(chunk.Source) != 64 || seen[chunk.Source] {
			t.Fatalf("%+v", chunk)
		}
		seen[chunk.Source] = true
	}
	if plan.Chunks[0].Source != "c31f89b4a44fe5a37eec5dd06c09d64c95af4e5d047abd873f89c357aecf0062" {
		t.Fatal("the chunk source format moved", plan.Chunks[0].Source)
	}
	if usage := plan.Chunks[4]; usage.Step != Usage || usage.Position != 1 || usage.Source != "f5ab5c25751df9225a9b68120af1704068510fdaed812aec98b3a2f526dc63ba" {
		t.Fatal("the usage source does not bind its statements, measure and intervals", usage)
	}
	statements.calls = nil
	again := basis()
	again.Pinned = map[string]string{"org-1": "qs-org-1", "org-2": "qs-org-2", "org-3": "qs-org-3", "org-4": "qs-org-4"}
	slicesReverse(again.Targets)
	same, err := Weights(profileOf(t), "ws1", inputs(), again, result, statements, limits)
	if err != nil || !reflect.DeepEqual(same, plan) {
		t.Fatal("the target order or a matching pin changes the plan", err)
	}
	again.Pinned["org-2"] = "qs-older"
	_, err = Weights(profileOf(t), "ws1", inputs(), again, result, statements, limits)
	want(t, err, ErrEvidenceStale, "a statement other than the pinned one")
	delete(again.Pinned, "org-2")
	_, err = Weights(profileOf(t), "ws1", inputs(), again, result, statements, limits)
	want(t, err, ErrEvidenceStale, "a statement the run did not pin")
}

func slicesReverse(targets []Target) {
	for i, j := 0, len(targets)-1; i < j; i, j = i+1, j-1 {
		targets[i], targets[j] = targets[j], targets[i]
	}
}

func TestAWeightThatIsNotKnownHoldsAndIsNeverZero(t *testing.T) {
	result := everyStep(t)
	statements := &ledger{t: t, workspace: "ws1", missing: map[string]error{"org-1": ErrStatementMissing, "org-2": fmt.Errorf("wrapped: %w", ErrMemberUnmapped)},
		measure: map[string]string{"org-3": "-1", "org-4": "1.000001"}}
	stated := basis()
	stated.Ratios = map[string]string{"org-1": "x", "org-2": "-0.5", "org-4": "1"}
	stated.Reservations["org-4"] = "1e3"
	plan, err := Weights(profileOf(t), "ws1", inputs(), stated, result, statements, limits)
	if err != nil || !plan.Held || plan.Chunks != nil || plan.Declared != nil || plan.Statements != nil {
		t.Fatalf("%+v %v", plan, err)
	}
	wanted := []WeightFinding{{Ratio, "org-1", WeightNotKnown}, {Ratio, "org-2", WeightNotKnown}, {Ratio, "org-3", WeightNotKnown},
		{Usage, "org-1", StatementMissing}, {Usage, "org-2", MemberUnmapped}, {Usage, "org-3", WeightNotKnown}, {Usage, "org-4", WeightNotKnown},
		{Reservation, "org-4", WeightNotKnown}}
	if !reflect.DeepEqual(plan.Findings, wanted) {
		t.Fatalf("%+v", plan.Findings)
	}
	empty := &ledger{t: t, workspace: "ws1", measure: map[string]string{"org-1": ""}}
	plan, err = Weights(profileOf(t), "ws1", inputs(), basis(), result, empty, limits)
	if err != nil || !reflect.DeepEqual(plan.Findings, []WeightFinding{{Usage, "org-1", WeightNotKnown}}) {
		t.Fatalf("an empty measure: %+v %v", plan, err)
	}
}

func TestAStatementOfAnotherWorkspaceSourceTargetOrPeriodIsRefused(t *testing.T) {
	result := everyStep(t)
	for name, bend := range map[string]func(*Statement){
		"another workspace":    func(s *Statement) { s.Workspace = "ws2" },
		"another source":       func(s *Statement) { s.Source = "other" },
		"another organisation": func(s *Statement) { s.Organization = "org-9" },
		"an earlier start":     func(s *Statement) { s.From = s.From.Add(-day) },
		"a later end":          func(s *Statement) { s.Until = s.Until.Add(day) },
		"no statement id":      func(s *Statement) { s.ID = "" },
	} {
		statements := &ledger{t: t, workspace: "ws1", bend: bend}
		_, err := Weights(profileOf(t), "ws1", inputs(), basis(), result, statements, limits)
		want(t, err, ErrPort, name)
	}
	failing := &ledger{t: t, workspace: "ws1", missing: map[string]error{"org-3": errors.New("down")}}
	_, err := Weights(profileOf(t), "ws1", inputs(), basis(), result, failing, limits)
	want(t, err, ErrPort, "a failing statement port")
}

func TestWeightsNeedConsistentArguments(t *testing.T) {
	result := everyStep(t)
	statements := &ledger{t: t, workspace: "ws1"}
	var none *ledger
	held := result
	held.Held = true
	stray := result
	stray.Direct = append([]TargetAmount{{"org-9", "1"}}, result.Direct...)
	strayTag := result
	strayTag.Tag = []TargetAmount{{"org-9", "2"}}
	for name, call := range map[string]func() error{
		"no workspace": func() error {
			_, err := Weights(profileOf(t), "", inputs(), basis(), result, statements, limits)
			return err
		},
		"no profile": func() error {
			_, err := Weights(decimal.Profile{}, "ws1", inputs(), basis(), result, statements, limits)
			return err
		},
		"no limits": func() error {
			_, err := Weights(profileOf(t), "ws1", inputs(), basis(), result, statements, Limits{})
			return err
		},
		"bad inputs": func() error {
			in := inputs()
			in.Pool = ""
			_, err := Weights(profileOf(t), "ws1", in, basis(), result, statements, limits)
			return err
		},
		"a held result": func() error {
			_, err := Weights(profileOf(t), "ws1", inputs(), basis(), held, statements, limits)
			return err
		},
		"no port": func() error {
			_, err := Weights(profileOf(t), "ws1", inputs(), basis(), result, nil, limits)
			return err
		},
		"a nil port": func() error {
			_, err := Weights(profileOf(t), "ws1", inputs(), basis(), result, none, limits)
			return err
		},
		"a stray direct": func() error {
			_, err := Weights(profileOf(t), "ws1", inputs(), basis(), stray, statements, limits)
			return err
		},
		"a stray tag": func() error {
			_, err := Weights(profileOf(t), "ws1", inputs(), basis(), strayTag, statements, limits)
			return err
		},
		"an empty period":   func() error { b := basis(); b.Until = b.From; return weigh(t, b, result) },
		"no chunk size":     func() error { b := basis(); b.Size = 0; return weigh(t, b, result) },
		"a twice target":    func() error { b := basis(); b.Targets = append(b.Targets, b.Targets[0]); return weigh(t, b, result) },
		"a bad target":      func() error { b := basis(); b.Targets[0].ID = "org 3"; return weigh(t, b, result) },
		"an empty interval": func() error { b := basis(); b.Targets[0].Until = b.Targets[0].From; return weigh(t, b, result) },
		"a direct target outside the period": func() error {
			b := basis()
			b.Targets[1].From, b.Targets[1].Until = date(7, 1), date(8, 1)
			_, err := Weights(profileOf(t), "ws1", inputs(), b, result, statements, limits)
			return err
		},
		"a tag target outside the period": func() error {
			b := basis()
			b.Targets[0].From, b.Targets[0].Until = date(1, 1), date(6, 1)
			_, err := Weights(profileOf(t), "ws1", inputs(), b, result, statements, limits)
			return err
		},
		"a mapped stranger": func() error {
			b := basis()
			b.Targets = b.Targets[1:]
			return weigh(t, b, result)
		},
		"a ratio stranger":       func() error { b := basis(); b.Ratios["org-9"] = "1"; return weigh(t, b, result) },
		"a reservation stranger": func() error { b := basis(); b.Reservations["org-9"] = "1"; return weigh(t, b, result) },
		"a pinned stranger":      func() error { b := basis(); b.Pinned = map[string]string{"org-9": "qs"}; return weigh(t, b, result) },
		"a pinned bad id":        func() error { b := basis(); b.Pinned = map[string]string{"org-1": ""}; return weigh(t, b, result) },
		"too many targets":       func() error { b := basis(); return weighWith(t, b, result, Limits{Lines: 400, Page: 7, Map: 4}) },
		"an unknown measure":     func() error { b := basis(); b.Measure = "gpu_seconds"; return weigh(t, b, result) },
		"no statement source":    func() error { b := basis(); b.Source = ""; return weigh(t, b, result) },
	} {
		want(t, call(), ErrInvalid, name)
	}
	if len(statements.calls) != 0 {
		t.Fatal("a refused plan asked for a statement")
	}
	exactly := bare3(basis())
	if err := weighWith(t, exactly, result, Limits{Lines: 400, Page: 7, Map: 4}); err != nil {
		t.Fatal("exactly the map limit", err)
	}
	noUsage := result
	noUsage.Steps = nil
	for _, step := range result.Steps {
		if step.Kind != Usage {
			noUsage.Steps = append(noUsage.Steps, step)
		}
	}
	b := basis()
	b.Measure, b.Source = "", ""
	if err := weigh(t, b, noUsage); err != nil {
		t.Fatal("a version without usage needs no measure", err)
	}
}

func bare3(b Basis) Basis {
	b.Targets = b.Targets[:4]
	b.Ratios = map[string]string{"org-1": "1", "org-2": "1", "org-3": "1"}
	b.Reservations = map[string]string{"org-1": "1", "org-2": "1", "org-3": "1"}
	return b
}

func weigh(t testing.TB, b Basis, result Result) error {
	return weighWith(t, b, result, limits)
}

func weighWith(t testing.TB, b Basis, result Result, l Limits) error {
	var stated []StepAmount
	for _, step := range result.Steps {
		if step.Kind != Direct && step.Kind != Tag {
			stated = append(stated, step)
		}
	}
	result.Steps, result.Direct, result.Tag = stated, nil, nil
	_, err := Weights(profileOf(t), "ws1", inputs(), b, result, &ledger{t: t, workspace: "ws1"}, l)
	return err
}

func TestEachMeasureIsReadFromItsOwnField(t *testing.T) {
	result := everyStep(t)
	for measure, want := range map[Measure]string{CPUSeconds: "usage#1[org-1=300 org-2=200]", MemoryByteSeconds: "usage#1[org-1=30000 org-2=20000]", DiskByteSeconds: "usage#1[org-1=0 org-2=0]"} {
		b := basis()
		b.Measure = measure
		plan, err := Weights(profileOf(t), "ws1", inputs(), b, result, &ledger{t: t, workspace: "ws1"}, limits)
		if err != nil || !strings.Contains(planText(plan), want) {
			t.Fatalf("%s: %s %v", measure, planText(plan), err)
		}
	}
}

func TestRecuttingChangesChunksButNotTheSeal(t *testing.T) {
	result := everyStep(t)
	var digests []string
	var flat []string
	for _, size := range []int{1, 2, 3, 100} {
		b := basis()
		b.Size = size
		plan, err := Weights(profileOf(t), "ws1", inputs(), b, result, &ledger{t: t, workspace: "ws1"}, limits)
		if err != nil {
			t.Fatal(err)
		}
		var weights []string
		for _, chunk := range plan.Chunks {
			if len(chunk.Weights) > size {
				t.Fatalf("a chunk of %d over the size %d", len(chunk.Weights), size)
			}
			for _, one := range chunk.Weights {
				weights = append(weights, string(chunk.Step)+":"+one.Target+"="+one.Weight)
			}
		}
		flat = append(flat, strings.Join(weights, " "))
		digests = append(digests, sealed(t, result, plan))
	}
	for index := range flat {
		if flat[index] != flat[0] || digests[index] != digests[0] {
			t.Fatalf("cut %d: %s / %s", index, flat[index], digests[index])
		}
	}
}

func sealed(t testing.TB, result Result, plan Plan) string {
	t.Helper()
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 4, ResultIntegerDigits: 12, ResultScale: 4, IntermediateDigits: 40})
	if err != nil {
		t.Fatal(err)
	}
	r, err := sharedpool.NewRegistry(sharedpool.Limits{Pools: 1, Versions: 1, Runs: 1, Chunks: 20, ChunkWeights: 100, Targets: 100, Page: 10, MaxPeriod: 40 * day, Intermediate: 40}, profile, func() time.Time { return date(7, 2) })
	if err != nil {
		t.Fatal(err)
	}
	spec := sharedpool.Spec{WorkspaceID: "ws1", Pool: "shared-1", Version: 1, Currency: "KRW", PeriodStart: date(6, 1), PeriodEnd: date(7, 1), Amount: result.Amount, Quantum: "1",
		Inputs: sharedpool.Inputs{CountKey: "key-1", Run: "run-1", Manifest: "m-1", Revision: "rev-1", Target: "pool-a"}}
	for _, step := range result.Steps {
		made := sharedpool.Step{Kind: sharedpool.StepKind(step.Kind), Amount: step.Amount, ResidualBearer: sharedpool.MSP, Lines: step.Lines, Digest: step.Digest, Denominator: sharedpool.ByWeights}
		switch step.Kind {
		case Direct, Tag:
			made.Denominator = sharedpool.ByAmount
		case Common:
			made.Denominator = ""
		}
		spec.Steps = append(spec.Steps, made)
	}
	if err := r.OpenPool(spec, "opener"); err != nil {
		t.Fatal("open", err)
	}
	run := sharedpool.RunSpec{ID: "run", Purpose: sharedpool.Simulation}
	for _, declared := range plan.Declared {
		run.Steps = append(run.Steps, sharedpool.StepChunks{Kind: sharedpool.StepKind(declared.Step), Chunks: declared.Chunks})
	}
	if _, err := r.StartRun("ws1", "shared-1", 1, run, "starter"); err != nil {
		t.Fatal("start", err)
	}
	for _, chunk := range plan.Chunks {
		weights := make([]sharedpool.Weight, len(chunk.Weights))
		for index, one := range chunk.Weights {
			weights[index] = sharedpool.Weight{Target: one.Target, Bearer: sharedpool.Organization, Weight: one.Weight}
		}
		if _, err := r.StageFrom("ws1", "shared-1", 1, "run", sharedpool.StepKind(chunk.Step), chunk.Position, weights, chunk.Source, "starter"); err != nil {
			t.Fatal("stage", err)
		}
	}
	if state, err := r.Seal("ws1", "shared-1", 1, "run", "starter"); err != nil || state != sharedpool.Sealed {
		t.Fatal("seal", state, err)
	}
	if _, err := r.Publish("ws1", "shared-1", 1, "run", sharedpool.Approval{Approver: "publisher"}); err != nil {
		t.Fatal("publish", err)
	}
	view, err := r.Run("ws1", "shared-1", 1, "run")
	if err != nil || len(view.Digest) != 64 {
		t.Fatal("run view", err)
	}
	return view.Digest
}
