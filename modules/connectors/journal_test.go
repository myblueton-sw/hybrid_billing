package connectors

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

type memory struct {
	ops  []Op
	fail bool
}

func (m *memory) Record(op Op) error {
	if m.fail {
		return errors.New("disk full")
	}
	data, err := json.Marshal(op)
	if err != nil {
		return err
	}
	var copied Op
	if err := json.Unmarshal(data, &copied); err != nil {
		return err
	}
	m.ops = append(m.ops, copied)
	return nil
}

type journaled struct {
	bench
	config Config
	limits Limits
	tape   *memory
}

func openJournaled(t *testing.T, limits Limits) journaled {
	t.Helper()
	now := start
	config := configured(t, verifying)
	registry, err := NewRegistry(limits, func() time.Time { return now }, config)
	if err != nil {
		t.Fatal(err)
	}
	tape := &memory{}
	if err := registry.Restore(nil, tape); err != nil {
		t.Fatal(err)
	}
	b := bench{t: t, r: registry, now: &now}
	b.bindAll()
	for _, operation := range []Operation{FetchCosts, FetchInvoices} {
		for _, kind := range []Kind{ProviderOriginal, ProForma} {
			b.ok("declare", second(registry.Declare(verified(operation, kind))))
		}
	}
	return journaled{bench: b, config: config, limits: limits, tape: tape}
}

func (j journaled) restored() (*Registry, error) {
	later := *j.now
	registry, err := NewRegistry(j.limits, func() time.Time { return later }, j.config)
	if err != nil {
		return nil, err
	}
	return registry, registry.Restore(j.tape.ops, nil)
}

func snapshot(r *Registry, ids []string, subjects []Subject) string {
	lines := []string{}
	for _, workspace := range []string{"w1", "w2"} {
		for _, id := range ids {
			view, err := r.Collection(workspace, id)
			lines = append(lines, fmt.Sprintf("%s/%s %+v %v", workspace, id, view, err))
		}
		for _, connection := range []string{"conn-1", "conn-sim", "conn-2"} {
			view, err := r.BindingOf(workspace, connection)
			lines = append(lines, fmt.Sprintf("%s/%s %+v %v", workspace, connection, view, err))
		}
	}
	for _, about := range subjects {
		view, err := r.Effective(about)
		shown := view.Collection
		view.Collection = nil
		text := fmt.Sprintf("%+v", view)
		if shown != nil {
			text += fmt.Sprintf(" %+v", *shown)
		}
		lines = append(lines, fmt.Sprintf("%+v %s %v", about, text, err))
	}
	for _, kind := range []Kind{ProviderOriginal, ProForma} {
		permit, err := r.Permit("aws", "v1", FetchCosts, kind, usEast)
		lines = append(lines, fmt.Sprintf("%+v %v", permit, err))
	}
	lines = append(lines, fmt.Sprintf("%+v", r.Running()))
	return strings.Join(lines, "\n")
}

func TestAScenarioReplaysToTheSameState(t *testing.T) {
	j := openJournaled(t, testLimits)
	b := j.bench
	b.completed(files("a", 3))
	b.ok("validate", second(b.r.Validate("w1", "conn-1", false)))
	b.ok("validate again", second(b.r.Validate("w1", "conn-1", true)))
	b.ok("start", b.r.Start(files("b", 4)))
	b.ok("manifest", second(b.r.DeclareManifest("w1", "b", SourceListed, parts(2))))
	wrong := parts(2)[0]
	wrong.Rows++
	b.ok("a mismatched part", second(b.r.ReceivePart("w1", "b", wrong)))
	b.ok("throttled", b.r.Throttled("w1", "b", time.Minute))
	b.ok("lost", b.r.AccessLost("w1", "b", 1, PermissionWithdrawn))
	b.pass(time.Hour)
	b.ok("resume", b.r.Resume("w1", "b", 1))
	for _, given := range parts(2) {
		b.ok("part", second(b.r.ReceivePart("w1", "b", given)))
	}
	b.ok("complete", second(b.r.Complete("w1", "b")))
	b.ok("adopt", b.r.Adopt("w1", "b", 1))
	b.ok("retire", b.r.Retire("w1", "a", RetireConflict))
	paged := pages("p", 4)
	paged.ScopeID = "paged"
	b.ok("start pages", b.r.Start(paged))
	b.ok("total", second(b.r.DeclareTotal("w1", "p", 2, 30)))
	b.ok("page", second(b.r.ReceivePage("w1", "p", "c0", "c1", 10, sum(1))))
	b.ok("changed", b.r.SourceChanged("w1", "p", 9))
	high := files("h", 9)
	high.ScopeID = "paged"
	b.ok("start at a revision too high", b.r.Start(high))
	b.ok("abandon", b.r.Abandon("w1", "h", ByOperator))
	about := b.about(paged)
	proposed, err := b.r.ProposeRevisionCorrection(about, 9, 4, "restated", alice)
	b.ok("propose", err)
	refused(t, "self-approval", second(b.r.ApproveRevisionCorrection(about, proposed.Proposal, alice)), ReasonSelfApproval)
	b.ok("approve", second(b.r.ApproveRevisionCorrection(about, proposed.Proposal, bobby)))
	stale := files("s", 4)
	stale.ScopeID = "payer-9"
	b.ok("start", b.r.Start(stale))
	b.ok("abandon", b.r.Abandon("w1", "s", ByOperator))
	staleAbout := b.about(stale)
	b.ok("propose", second(b.r.ProposeRevisionCorrection(staleAbout, 4, 2, "x", alice)))
	moved := files("m", 5)
	moved.ScopeID = "payer-9"
	b.ok("start", b.r.Start(moved))
	refused(t, "a stale approval", second(b.r.ApproveRevisionCorrection(staleAbout, 1, bobby)), ReasonFromNotCurrent)
	theirs := files("a", 2)
	theirs.WorkspaceID = "w2"
	b.completed(theirs)
	b.ok("retire binding", second(b.r.RetireBinding("w2", "conn-sim")))
	b.pass(24 * time.Hour)
	b.ok("validate on another day", second(b.r.Validate("w1", "conn-1", true)))
	ids := []string{"a", "b", "p", "h", "s", "m"}
	subjects := []Subject{b.about(files("a", 3)), about, staleAbout, b.about(theirs)}
	copied, err := j.restored()
	if err != nil {
		t.Fatal(err)
	}
	before, after := snapshot(b.r, ids, subjects), snapshot(copied, ids, subjects)
	if before != after {
		t.Errorf("the restored registry differs:\n%s\n---\n%s", before, after)
	}
	if view, _ := copied.Effective(staleAbout); len(view.Corrections) != 1 || view.Corrections[0].State != CorrectionStale {
		t.Errorf("the stale correction was not restored: %+v", view.Corrections)
	}
	kinds := map[string]bool{}
	for _, op := range j.tape.ops {
		kinds[op.Kind] = true
	}
	for _, kind := range []string{OpDeclare, OpBind, OpRetireBinding, OpValidate, OpStart, OpManifest, OpPart, OpTotal, OpPage, OpThrottled, OpAccessLost, OpResume,
		OpSourceChanged, OpAbandon, OpComplete, OpAdopt, OpRetire, OpProposeCorrect, OpApproveCorrect} {
		if !kinds[kind] {
			t.Errorf("no %s record", kind)
		}
	}
	if len(copied.Running()) != 1 || copied.Running()[0] != (Running{Workspace: "w1", ID: "m"}) {
		t.Errorf("running after the restore: %+v", copied.Running())
	}
}

func TestRandomHistoriesReplayToTheSameState(t *testing.T) {
	random := rand.New(rand.NewSource(1856))
	limits := Limits{Capabilities: 12, Collections: 40, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour}
	for round := 0; round < 40; round++ {
		j := openJournaled(t, limits)
		b := j.bench
		ids, subjects := []string{}, []Subject{}
		for step := 0; step < 120; step++ {
			id := fmt.Sprintf("c%d", random.Intn(len(ids)+1))
			if len(ids) > 0 && random.Intn(4) > 0 {
				id = ids[random.Intn(len(ids))]
			}
			scope := []string{"payer-1", "payer-2"}[random.Intn(2)]
			workspace := []string{"w1", "w2"}[random.Intn(2)]
			switch random.Intn(16) {
			case 0, 1:
				spec := files(id, uint64(1+random.Intn(5)))
				spec.ScopeID, spec.WorkspaceID = scope, workspace
				if random.Intn(2) == 0 {
					spec.Shape, spec.Cursor = Pages, "c0"
				}
				if b.r.Start(spec) == nil {
					ids = append(ids, id)
					subjects = append(subjects, b.about(spec))
				}
			case 2:
				b.r.DeclareManifest(workspace, id, SourceListed, parts(1+random.Intn(2)))
			case 3, 4:
				b.r.ReceivePart(workspace, id, parts(2)[random.Intn(2)])
			case 5:
				b.r.ReceivePage(workspace, id, fmt.Sprintf("c%d", random.Intn(2)), []string{"c1", ""}[random.Intn(2)], int64(random.Intn(3)), sum(random.Intn(4)))
			case 6:
				b.r.AccessLost(workspace, id, uint64(1+random.Intn(2)), PermissionWithdrawn)
			case 7:
				b.r.Resume(workspace, id, uint64(1+random.Intn(2)))
			case 8:
				b.r.SourceChanged(workspace, id, uint64(1+random.Intn(7)))
			case 9:
				b.r.Abandon(workspace, id, ByOperator)
			case 10, 11:
				b.r.Complete(workspace, id)
			case 12:
				b.r.Adopt(workspace, id, uint64(random.Intn(3)))
			case 13:
				b.r.Retire(workspace, id, RetireConflict)
			case 14:
				if len(subjects) > 0 {
					about := subjects[random.Intn(len(subjects))]
					b.r.ProposeRevisionCorrection(about, uint64(1+random.Intn(7)), uint64(1+random.Intn(7)), "x", []Actor{alice, bobby}[random.Intn(2)])
					b.r.ApproveRevisionCorrection(about, uint64(1+random.Intn(3)), []Actor{alice, bobby}[random.Intn(2)])
				}
			default:
				b.pass(time.Duration(random.Intn(90)) * time.Minute)
				b.r.Validate(workspace, "conn-1", random.Intn(2) == 0)
			}
		}
		copied, err := j.restored()
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if before, after := snapshot(b.r, ids, subjects), snapshot(copied, ids, subjects); before != after {
			t.Fatalf("round %d: the restored registry differs:\n%s\n---\n%s", round, before, after)
		}
	}
}

func TestRestoreFailsClosed(t *testing.T) {
	j := openJournaled(t, testLimits)
	j.completed(files("a", 3))
	if err := j.r.Restore(nil, nil); !errors.Is(err, ErrConflict) {
		t.Errorf("a restore into a registry in use: %v", err)
	}
	for name, change := range map[string]func([]Op) []Op{
		"a record that does not replay": func(ops []Op) []Op {
			return append(ops, Op{Kind: OpStart, At: ops[len(ops)-1].At, Spec: &Spec{ID: "z", WorkspaceID: "w9"}})
		},
		"an unknown kind":       func(ops []Op) []Op { return append(ops, Op{Kind: "erase", At: ops[len(ops)-1].At}) },
		"a record back in time": func(ops []Op) []Op { ops[len(ops)-1].At = start.Add(-time.Hour); return ops },
		"a record with no time": func(ops []Op) []Op { ops[0].At = time.Time{}; return ops },
		"a refusal stated as success": func(ops []Op) []Op {
			about := subjectOf("w1")
			return append(ops, Op{Kind: OpProposeCorrect, At: ops[len(ops)-1].At, Subject: &about, From: 3, To: 3, Rationale: "x", Actor: &alice})
		},
		"a success stated as a refusal": func(ops []Op) []Op {
			ops[len(ops)-1].Outcome = ReasonSelfApproval
			return ops
		},
		"a lost record": func(ops []Op) []Op {
			for index, op := range ops {
				if op.Kind == OpDeclare {
					return append(ops[:index:index], ops[index+1:]...)
				}
			}
			return ops
		},
		"settings that are not valid": func(ops []Op) []Op {
			broken := *ops[0].Settings
			broken.Validity = 0
			ops[0].Settings = &broken
			return ops
		},
		"settings with no body": func(ops []Op) []Op { ops[0].Settings = nil; return ops },
	} {
		ops := append([]Op(nil), j.tape.ops...)
		registry, _ := NewRegistry(j.limits, time.Now, j.config)
		if err := registry.Restore(change(ops), nil); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if _, err := registry.Permit("aws", "v1", FetchCosts, ProviderOriginal, usEast); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: a registry whose restore failed still answers: %v", name, err)
		}
	}
	var none *Registry
	if err := none.Restore(nil, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("a restore into nothing: %v", err)
	}
}

func TestARecorderFailureStopsTheRegistry(t *testing.T) {
	j := openJournaled(t, testLimits)
	j.tape.fail = true
	if err := j.r.Start(files("a", 1)); !errors.Is(err, ErrJournal) {
		t.Errorf("a start that could not be recorded: %v", err)
	}
	j.tape.fail = false
	if err := j.r.Start(files("b", 1)); !errors.Is(err, ErrInvalid) {
		t.Errorf("the registry kept working after a lost record: %v", err)
	}
	if _, err := j.r.Collection("w1", "a"); !errors.Is(err, ErrInvalid) {
		t.Errorf("a read after a lost record: %v", err)
	}
}

func TestTheValidationCacheEvictsEarlierDays(t *testing.T) {
	b := open(t, testLimits)
	b.ok("validate", second(b.r.Validate("w1", "conn-1", false)))
	held := b.r.spaces["w1"]
	yesterday := start.UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	held.validations = map[string]*validation{}
	for index := 0; index < maxBindings; index++ {
		held.validations[fmt.Sprintf("old-%d", index)] = &validation{day: yesterday}
	}
	if got, err := b.r.Validate("w1", "conn-1", false); err != nil || !got.Fits || len(held.validations) != 1 {
		t.Errorf("a validation with a full cache of earlier days: %+v %v %d", got, err, len(held.validations))
	}
	today := start.UTC().Truncate(24 * time.Hour)
	for index := 0; index < maxBindings; index++ {
		held.validations[fmt.Sprintf("new-%d", index)] = &validation{day: today}
	}
	another := awsBinding()
	another.Connection = "conn-2"
	b.ok("bind", second(b.r.Bind("w1", another)))
	if _, err := b.r.Validate("w1", "conn-2", false); !errors.Is(err, ErrLimit) {
		t.Errorf("a validation with a full cache of today: %v", err)
	}
}

func TestRestoreUnderChangedSettings(t *testing.T) {
	j := openJournaled(t, testLimits)
	b := j.bench
	b.completed(files("a", 3))
	b.ok("start", b.r.Start(files("b", 4)))
	b.ok("manifest", second(b.r.DeclareManifest("w1", "b", SourceListed, parts(2))))
	b.ok("validate", second(b.r.Validate("w1", "conn-1", false)))
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	b.ok("synthetic", b.r.Start(synthetic("s", "w1")))
	b.ok("manifest", second(b.r.DeclareManifest("w1", "s", SourceListed, parts(1))))
	b.ok("part", second(b.r.ReceivePart("w1", "s", parts(1)[0])))
	ids, subjects := []string{"a", "b", "s"}, []Subject{b.about(files("a", 3)), b.about(synthetic("s", "w1"))}
	before := snapshot(b.r, ids, subjects)
	for _, c := range []struct {
		name   string
		limits func(*Limits)
		config func(*Config)
		check  func(t *testing.T, r *Registry)
	}{
		{"fewer collections, parts and pages", func(l *Limits) { l.Collections, l.Parts, l.Pages = 3, 1, 1 }, nil, func(t *testing.T, r *Registry) {
			if _, err := r.DeclareManifest("w1", "b", SourceListed, parts(2)); err != nil {
				t.Errorf("a repeated manifest of the history: %v", err)
			}
			if err := r.Start(files("c", 4)); !errors.Is(err, ErrLimit) {
				t.Errorf("a new collection beyond the lowered limit: %v", err)
			}
		}},
		{"a shorter evidence validity", nil, func(c *Config) { c.Validity = MinValidity }, func(t *testing.T, r *Registry) {
			if _, err := r.Declare(simulated(FetchInvoices, ProviderOriginal)); !errors.Is(err, ErrRejected) {
				t.Errorf("a new declaration beyond the shorter validity: %v", err)
			}
		}},
		{"one validation attempt", nil, func(c *Config) { c.ValidateAttempts = 1 }, func(t *testing.T, r *Registry) {
			var refusal Refusal
			if _, err := r.Validate("w1", "conn-1", true); !errors.As(err, &refusal) || refusal.Reason != ReasonValidationRepeated {
				t.Errorf("a new attempt beyond the lowered setting: %v", err)
			}
		}},
		{"another fixture digest", nil, func(c *Config) { c.Simulators = map[string]string{"synthetic-cloud": otherDigest} }, func(t *testing.T, r *Registry) {
			if missing, err := r.Complete("w1", "s"); !errors.Is(err, ErrRejected) || len(missing) != 1 || missing[0].What != GapCapability {
				t.Errorf("a collection under the earlier digest completed: %+v %v", missing, err)
			}
			if err := r.Start(synthetic("s2", "w1")); !errors.Is(err, ErrRejected) {
				t.Errorf("a new collection under the earlier digest: %v", err)
			}
			renewed := simulated(FetchCosts, ProviderOriginal)
			renewed.Evidence.Reference = otherDigest
			if _, err := r.Declare(renewed); err != nil {
				t.Errorf("a declaration of the new digest: %v", err)
			}
			if err := r.Start(synthetic("s3", "w1")); err != nil {
				t.Errorf("a collection under the new digest: %v", err)
			}
		}},
	} {
		limits, config := j.limits, j.config
		if c.limits != nil {
			c.limits(&limits)
		}
		if c.config != nil {
			c.config(&config)
		}
		later := *j.now
		tape := &memory{ops: append([]Op(nil), j.tape.ops...)}
		restored, err := NewRegistry(limits, func() time.Time { return later }, config)
		if err != nil {
			t.Fatal(err)
		}
		if err := restored.Restore(tape.ops, tape); err != nil {
			t.Errorf("%s: start-up failed: %v", c.name, err)
			continue
		}
		if after := snapshot(restored, ids, subjects); after != before {
			t.Errorf("%s: the history changed:\n%s\n---\n%s", c.name, before, after)
		}
		last := tape.ops[len(tape.ops)-1]
		if last.Kind != OpSettings || last.Settings.Limits != limits || last.Settings.ValidateAttempts != config.ValidateAttempts {
			t.Errorf("%s: the new settings were not recorded: %+v", c.name, last)
		}
		c.check(t, restored)
		again, _ := NewRegistry(limits, func() time.Time { return later }, config)
		count := len(tape.ops)
		if err := again.Restore(append([]Op(nil), tape.ops...), tape); err != nil || len(tape.ops) != count {
			t.Errorf("%s: a second start under the same settings: %v, %d records added", c.name, err, len(tape.ops)-count)
		}
	}
}

func TestReplayDoesNotDependOnTodaysTrust(t *testing.T) {
	ledger := trusted(t, "w1", "w2")
	config := configured(t, Config{AllowVerified: true, Validity: 90 * 24 * time.Hour, SubjectKey: KeySource, ValidateAttempts: 3, Trust: ledger})
	now := start
	registry, _ := NewRegistry(testLimits, func() time.Time { return now }, config)
	tape := &memory{}
	if err := registry.Restore(nil, tape); err != nil {
		t.Fatal(err)
	}
	b := bench{t: t, r: registry, now: &now}
	b.bindAll()
	b.ok("declare", second(registry.Declare(verified(FetchCosts, ProviderOriginal))))
	b.completed(files("a", 1))
	if got, err := registry.BindingsOfTrust("w1", "trust-1"); err != nil || len(got) != 1 || got[0].Binding.Connection != "conn-1" {
		t.Errorf("the bindings of a trust connection: %+v %v", got, err)
	}
	if got, _ := registry.BindingsOfTrust("w2", "trust-9"); len(got) != 0 {
		t.Errorf("bindings of an unknown trust connection: %+v", got)
	}
	b.ok("retire", second(registry.RetireBinding("w2", "conn-1")))
	if got, _ := registry.BindingsOfTrust("w2", "trust-1"); len(got) != 0 {
		t.Errorf("a retired binding is listed: %+v", got)
	}
	b.no("a malformed request", second(registry.BindingsOfTrust("w 1", "trust-1")), ErrInvalid)
	if _, err := ledger.RevokeConnection("w1", "trust-1", ann); err != nil {
		t.Fatal(err)
	}
	later := now
	again, _ := NewRegistry(testLimits, func() time.Time { return later }, config)
	if err := again.Restore(tape.ops, nil); err != nil {
		t.Fatalf("a replay after the trust connection was revoked: %v", err)
	}
	if view, err := again.Collection("w1", "a"); err != nil || view.State != Completed {
		t.Errorf("the replayed collection: %+v %v", view, err)
	}
	refused(t, "a new start after the revocation", again.Start(files("b", 1)), ReasonTrustUnapproved)
}
