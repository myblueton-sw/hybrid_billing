package connectors

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"testing"
	"time"
)

var (
	vcenterDigest = fmt.Sprintf("%x", sha256.Sum256([]byte("vcentersim-v1 fixture")))
	vcenterSim    = Condition{Contract: "synthetic", Region: "synthetic", Source: "vcentersim-v1"}
	historyDay    = time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)
)

func vcenterEvidence(verifier string) Evidence {
	return Evidence{Level: LevelSimulated, Reference: vcenterDigest, Verifier: verifier, ProductVersion: "vcentersim-v1", CheckedAt: start, ValidUntil: start.Add(90 * day)}
}

func vcenterCapability() Capability {
	return Capability{Provider: VCenterSimulatorProvider, Version: "vcentersim-v1", Operation: FetchVMHistory, Kind: SourceHistory, Condition: vcenterSim, State: Simulated,
		Evidence: vcenterEvidence(VCenterSimulatorVerifier)}
}

func vcenterBinding() Binding {
	return Binding{Connection: "conn-vc", Provider: VCenterSimulatorProvider, Mode: ModeSynthetic, Profile: VCenterSyntheticProfile, Condition: vcenterSim,
		SourceAccount: "vcenter-1", AccountRole: "vcenter", Credential: StageCollector, Scopes: []string{"inventory", "events", "samples"}, From: relation}
}

func historySpec(id, stream string) Spec {
	return Spec{ID: id, WorkspaceID: "w1", Connection: "conn-vc", Operation: FetchVMHistory, Kind: SourceHistory, ScopeID: stream, PeriodStart: historyDay,
		PeriodEnd: historyDay.Add(day), Version: "vcentersim-v1", Revision: 1, Shape: Pages, Cursor: window(0)}
}

func window(hour int) string {
	return historyDay.Add(time.Duration(hour) * time.Hour).Format(time.RFC3339)
}

func openHistory(t *testing.T) journaled {
	t.Helper()
	now := start
	config := configured(t, Config{Simulators: map[string]string{"synthetic-cloud": fixtureDigest, VCenterSimulatorProvider: vcenterDigest}, Validity: 90 * day,
		SubjectKey: KeySource, ValidateAttempts: 3})
	limits := testLimits
	limits.Pages = 48
	registry, err := NewRegistry(limits, func() time.Time { return now }, config)
	if err != nil {
		t.Fatal(err)
	}
	tape := &memory{}
	if err := registry.Restore(nil, tape); err != nil {
		t.Fatal(err)
	}
	b := bench{t: t, r: registry, now: &now}
	b.ok("bind", second(registry.Bind("w1", vcenterBinding())))
	b.ok("bind", second(registry.Bind("w1", simBinding())))
	b.ok("declare", second(registry.Declare(vcenterCapability())))
	b.ok("declare", second(registry.Declare(simulated(FetchCosts, ProviderOriginal))))
	return journaled{bench: b, config: config, limits: limits, tape: tape}
}

func TestOperationsPairOnlyWithTheirKinds(t *testing.T) {
	operations := []Operation{Discover, ValidateConnection, FetchCosts, FetchInvoices, Checkpoint, FetchVMHistory, "fetch_other", ""}
	kinds := []Kind{ProviderOriginal, ProForma, DistributorSales, NoKind, SourceHistory, "other", ""}
	want := map[Operation][]Kind{
		Discover: {NoKind}, ValidateConnection: {NoKind}, Checkpoint: {NoKind},
		FetchCosts: {ProviderOriginal, ProForma, DistributorSales}, FetchInvoices: {ProviderOriginal, ProForma, DistributorSales},
		FetchVMHistory: {SourceHistory},
	}
	for _, operation := range operations {
		for _, kind := range kinds {
			if got := paired(operation, kind); got != listed(want[operation], kind) {
				t.Errorf("paired(%q, %q) = %v", operation, kind, got)
			}
		}
	}
	for _, kind := range kinds {
		if kind.data() != (kind == ProviderOriginal || kind == ProForma || kind == DistributorSales) {
			t.Errorf("the cost kinds changed at %q", kind)
		}
	}
	for _, operation := range operations {
		if operation.fetches() != (operation == FetchCosts || operation == FetchInvoices) {
			t.Errorf("the cost operations changed at %q", operation)
		}
	}
	for value, text := range map[string]string{string(FetchVMHistory): "fetch_vm_history", string(SourceHistory): "source_history", string(ProcessRestarted): "process_restarted",
		VCenterSyntheticProfile: "vcentersim-v1", VCenterSimulatorProvider: "synthetic-vcenter", VCenterSimulatorVerifier: "system:vcentersim", SimulatorVerifier: "system:sourcesim"} {
		if value != text {
			t.Errorf("the encoding %q changed to %q", text, value)
		}
	}
}

func TestHistorySubjectsAreDayPages(t *testing.T) {
	spec := historySpec("vc-1", "samples")
	about := Subject{WorkspaceID: "w1", Provider: VCenterSimulatorProvider, Mode: ModeSynthetic, SourceAccount: "vcenter-1", ScopeID: "samples", Operation: FetchVMHistory,
		Kind: SourceHistory, PeriodStart: historyDay, PeriodEnd: historyDay.Add(day)}
	if !spec.valid() || !about.valid() {
		t.Fatalf("a history day: %v %v", spec.valid(), about.valid())
	}
	for name, change := range map[string]func(*Spec){
		"files shape":          func(s *Spec) { s.Shape, s.Cursor = Files, "" },
		"a cost kind":          func(s *Spec) { s.Kind = ProviderOriginal },
		"no kind":              func(s *Spec) { s.Kind = NoKind },
		"a cost operation":     func(s *Spec) { s.Operation = FetchCosts },
		"a checkpoint":         func(s *Spec) { s.Operation, s.Kind = Checkpoint, NoKind },
		"history on fetch_inv": func(s *Spec) { s.Operation = FetchInvoices },
	} {
		changed := spec
		change(&changed)
		if changed.valid() {
			t.Errorf("%s is a valid spec", name)
		}
	}
	for name, change := range map[string]func(*Subject){
		"a cost kind":      func(s *Subject) { s.Kind = ProForma },
		"a cost operation": func(s *Subject) { s.Operation = FetchInvoices },
		"discover":         func(s *Subject) { s.Operation, s.Kind = Discover, NoKind },
	} {
		changed := about
		change(&changed)
		if changed.valid() {
			t.Errorf("%s is a valid subject", name)
		}
	}
	cost := files("c", 1)
	cost.Kind = SourceHistory
	if cost.valid() {
		t.Error("a cost fetch of source history is valid")
	}
}

func TestTheVCenterProfileIsSyntheticAndHistoryOnly(t *testing.T) {
	j := openHistory(t)
	b := j.bench
	profiles, err := b.r.Profiles()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]Profile{}
	for _, profile := range profiles {
		seen[profile.ID] = profile
	}
	vc := seen[VCenterSyntheticProfile]
	if vc.Provider != VCenterSimulatorProvider || vc.Mode != ModeSynthetic || vc.Revision != RevisionFixture || vc.AsOfPlanning || len(vc.Kinds) != 1 || vc.Kinds[0] != SourceHistory {
		t.Errorf("the vCenter profile: %+v", vc)
	}
	if vmware := seen["vmware-planning"]; vmware.Revision != RevisionUndecided || vmware.Kinds[0] != ProviderOriginal || len(vmware.Kinds) != 1 {
		t.Errorf("the planned vmware profile changed: %+v", vmware)
	}
	cost := files("cost", 1)
	cost.Connection = "conn-vc"
	cost.ScopeID = "samples"
	unfit(t, "a cost fetch on the vCenter binding", b.r.Admissible(cost), ReasonWrongSourceKind, AnswerUnsupported, "approved_local_aggregate")
	history := historySpec("h", "inventory")
	history.Connection = "conn-sim"
	unfit(t, "a history fetch on the cost simulator", b.r.Admissible(history), ReasonWrongSourceKind, AnswerUnsupported, "approved_file_import")
	outside := historySpec("o", "elsewhere")
	unfit(t, "an unlisted stream", b.r.Admissible(outside), ReasonScopeUnbound, AnswerUnsupported, "approved_local_aggregate")
	b.ok("a listed stream", b.r.Admissible(historySpec("i", "events")))
	provider := vcenterBinding()
	provider.Connection, provider.Mode, provider.TrustConnection = "conn-vp", ModeProvider, "trust-1"
	refused(t, "a provider-mode binding of the simulator", second(b.r.Bind("w1", provider)), ReasonSimulatorProvider)
}

func TestTheVCenterSimulatorNamesItsOwnVerifier(t *testing.T) {
	j := openHistory(t)
	b := j.bench
	if answer, err := b.r.Permit(VCenterSimulatorProvider, "vcentersim-v1", FetchVMHistory, SourceHistory, vcenterSim); err != nil || answer != (Permission{Answer: AnswerSimulated, Revision: 1}) {
		t.Errorf("the declared capability: %+v %v", answer, err)
	}
	borrowed := vcenterCapability()
	borrowed.Evidence.Verifier = SimulatorVerifier
	refused(t, "the cost simulator's verifier", second(b.r.Declare(borrowed)), ReasonVerifierMismatch)
	other := simulated(FetchInvoices, ProviderOriginal)
	other.Evidence.Verifier = VCenterSimulatorVerifier
	refused(t, "the vCenter verifier on the cost simulator", second(b.r.Declare(other)), ReasonVerifierMismatch)
	real := verified(FetchCosts, ProviderOriginal)
	real.Evidence.Verifier = VCenterSimulatorVerifier
	refused(t, "a simulator verifier on verified evidence", second(open(t, testLimits).r.Declare(real)), ReasonVerifierMismatch)
	wrong := vcenterCapability()
	wrong.Evidence.Reference = otherDigest
	refused(t, "another fixture", second(b.r.Declare(wrong)), ReasonDigestMismatch)
	mixed := vcenterCapability()
	mixed.Kind = ProviderOriginal
	b.no("history with a cost kind", second(b.r.Declare(mixed)), ErrInvalid)
	if _, err := b.r.Permit(VCenterSimulatorProvider, "vcentersim-v1", FetchCosts, SourceHistory, vcenterSim); !errors.Is(err, ErrInvalid) {
		t.Errorf("a cost permit of source history: %v", err)
	}
}

func TestAHistoryDayCollectsWindowsAsPagesAndRestartsAsInterruptions(t *testing.T) {
	j := openHistory(t)
	b := j.bench
	spec := historySpec("vc-day", "samples")
	b.ok("start", b.r.Start(spec))
	b.no("a files manifest", second(b.r.DeclareManifest("w1", "vc-day", SourceListed, parts(1))), ErrRejected)
	b.state("the first window", first(b.r.ReceivePage("w1", "vc-day", window(0), window(1), 12, sum(100))), nil, Collecting)
	b.ok("restarted", b.r.AccessLost("w1", "vc-day", 1, ProcessRestarted))
	b.no("a page while interrupted", second(b.r.ReceivePage("w1", "vc-day", window(1), window(2), 12, sum(101))), ErrRejected)
	b.ok("the same restart again", b.r.AccessLost("w1", "vc-day", 1, ProcessRestarted))
	b.ok("resume", b.r.Resume("w1", "vc-day", 1))
	b.ok("restarted twice", b.r.AccessLost("w1", "vc-day", 2, ProcessRestarted))
	b.ok("resume twice", b.r.Resume("w1", "vc-day", 2))
	for hour := 1; hour < 24; hour++ {
		next := window(hour + 1)
		if hour == 23 {
			next = ""
		}
		rows := int64(12)
		if hour == 5 || hour == 6 {
			rows = 0
		}
		b.state(fmt.Sprintf("window %d", hour), first(b.r.ReceivePage("w1", "vc-day", window(hour), next, rows, sum(100+hour))), nil, Collecting)
	}
	if missing := b.gaps("vc-day"); missing != "completed" {
		t.Fatalf("the day did not complete: %s", missing)
	}
	view := b.view("vc-day")
	if view.State != Completed || view.Pages != 24 || view.Interruption != 2 || view.LossReason != ProcessRestarted || view.Declared {
		t.Errorf("the completed day: %+v", view)
	}
	effective, err := b.r.Effective(b.about(spec))
	if err != nil || effective.Collection == nil || effective.Collection.Spec.ID != "vc-day" || effective.Countable || effective.Mode != ModeSynthetic {
		t.Errorf("a synthetic day must be effective and never countable: %+v %v", effective, err)
	}
	cost := synthetic("cost", "w1")
	b.ok("start a cost collection", b.r.Start(cost))
	b.no("process_restarted on a cost collection", b.r.AccessLost("w1", "cost", 1, ProcessRestarted), ErrRejected)
	b.ok("permission withdrawn on a cost collection", b.r.AccessLost("w1", "cost", 1, PermissionWithdrawn))
	b.ok("abandon", b.r.Abandon("w1", "cost", Restarted))
	midday := historySpec("vc-mid", "events")
	midday.Cursor = window(13)
	b.ok("a day started at a mid-day checkpoint", b.r.Start(midday))
	b.no("a window before the checkpoint", second(b.r.ReceivePage("w1", "vc-mid", window(0), window(1), 0, sum(1))), ErrRejected)
	b.state("the checkpoint window", first(b.r.ReceivePage("w1", "vc-mid", window(13), "", 3, sum(7))), nil, Collecting)
	b.ok("complete from the checkpoint", second(b.r.Complete("w1", "vc-mid")))
	copied, err := j.restored()
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{"vc-day", "cost", "vc-mid"}
	subjects := []Subject{b.about(spec), b.about(midday)}
	if before, after := snapshot(b.r, ids, subjects), snapshot(copied, ids, subjects); before != after {
		t.Errorf("the restored registry differs:\n%s\n---\n%s", before, after)
	}
	losses := 0
	for _, op := range j.tape.ops {
		if op.Kind == OpAccessLost && op.Loss == ProcessRestarted {
			losses++
		}
	}
	if losses != 3 {
		t.Errorf("process_restarted records: %d", losses)
	}
}

func TestASecondHistoryBindingOfOneSourceIsRefusedInAWorkspace(t *testing.T) {
	j := openHistory(t)
	b := j.bench
	rebound := vcenterBinding()
	rebound.Connection = "conn-vc2"
	_, err := b.r.Bind("w1", rebound)
	unfit(t, "a second binding of the source", err, ReasonSourceBoundElsewhere, "", "")
	other := rebound
	other.Connection, other.SourceAccount = "conn-vc4", "vcenter-2"
	b.ok("another account", second(b.r.Bind("w1", other)))
	b.ok("the source in another workspace", second(b.r.Bind("w2", rebound)))
	costs := simBinding()
	costs.Connection = "conn-sim2"
	b.ok("a second cost binding of one account keeps its rule", second(b.r.Bind("w1", costs)))
	b.ok("the first binding rechecks", b.r.Recheck("w1", "conn-vc"))
	b.ok("retire the first", second(b.r.RetireBinding("w1", "conn-vc")))
	b.ok("a rebind after retirement", second(b.r.Bind("w1", rebound)))
	b.ok("the rebind rechecks", b.r.Recheck("w1", "conn-vc2"))
	spec := historySpec("vc-rebound", "samples")
	spec.Connection = "conn-vc2"
	b.ok("a day under the rebind", b.r.Start(spec))
	third := vcenterBinding()
	third.Connection = "conn-vc3"
	_, err = b.r.Bind("w1", third)
	unfit(t, "a third binding beside the rebind", err, ReasonSourceBoundElsewhere, "", "")
	copied, err := j.restored()
	if err != nil {
		t.Fatalf("the refusals replay: %v", err)
	}
	if _, err := copied.BindingOf("w1", "conn-vc3"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a refused binding after replay: %v", err)
	}
	for _, op := range j.tape.ops {
		if op.Kind == OpBind && op.Binding.Connection == "conn-vc3" {
			t.Errorf("a refused binding was recorded: %+v", op)
		}
	}
}

func TestAStoredSecondHistoryBindingFailsItsRecheck(t *testing.T) {
	j := openHistory(t)
	twin := vcenterBinding()
	twin.Connection = "conn-twin"
	j.tape.ops = append(j.tape.ops, Op{Kind: OpBind, At: *j.now, Workspace: "w1", Binding: &twin})
	b := j.bench
	copied, err := j.restored()
	if err != nil {
		t.Fatalf("a journal holding two bindings of one source must still replay: %v", err)
	}
	b.r = copied
	for _, connection := range []string{"conn-vc", "conn-twin"} {
		unfit(t, connection, b.r.Recheck("w1", connection), ReasonSourceBoundElsewhere, "", "")
	}
	unfit(t, "a day start", b.r.Start(historySpec("vc-twin", "samples")), ReasonSourceBoundElsewhere, "", "")
	if _, err := b.r.Collection("w1", "vc-twin"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a day started beside a twin: %v", err)
	}
	b.ok("retire the twin", second(b.r.RetireBinding("w1", "conn-twin")))
	b.ok("the remaining binding rechecks", b.r.Recheck("w1", "conn-vc"))
}
