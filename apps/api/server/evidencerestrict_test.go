package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/plugins"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func pricedEnvelope(t *testing.T, alter func(*chargeEnvelope)) ([]byte, evidencelink.Bound) {
	t.Helper()
	in := candidateFixture()
	var store chargeCandidates
	if _, err := store.capture(in); err != nil {
		t.Fatal(err)
	}
	var held chargeEnvelope
	if err := json.Unmarshal(store.records[[2]string{in.Workspace, in.ID}].envelope, &held); err != nil {
		t.Fatal(err)
	}
	record := pricingpolicy.Record{Digest: strings.Repeat("c", 64), State: "approved", Proposal: pricingpolicy.Proposal{ID: "policy-1", Spec: pricingpolicy.Spec{Policy: in.Policy, Profile: in.Profile, Limits: in.Limits}}}
	held.Input.Normalized.Pricing = &record
	profile, err := evidencelink.EncodeProfile(in.Profile)
	if err != nil {
		t.Fatal(err)
	}
	rule, err := financialEvidenceBytes("rule", record)
	if err != nil {
		t.Fatal(err)
	}
	if alter != nil {
		alter(&held)
	}
	data, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	return data, evidencelink.Bound{Profile: profile, Rule: rule}
}

func TestChargeRaterReproducesTheCapturedResult(t *testing.T) {
	envelope, bound := pricedEnvelope(t, nil)
	rater, descriptor, err := newChargeRater(1000)
	if err != nil {
		t.Fatal(err)
	}
	version, engine := rater.Engine()
	again, _, err := newChargeRater(1000)
	if err != nil || !strings.HasPrefix(version, "build-") || engine != evidencelink.Digest(descriptor) || again != rater {
		t.Fatalf("engine %q %q %v", version, engine, err)
	}
	var value engineValue
	if err := json.Unmarshal(descriptor, &value); err != nil || value.Schema != engineSchema || value.Go == "" {
		t.Fatalf("descriptor %s %v", descriptor, err)
	}
	plan, err := rater.Plan(envelope)
	if err != nil || plan.ChunkRows != 1000 || plan.Window != nil {
		t.Fatalf("plan %+v %v", plan, err)
	}
	rated, err := rater.Rate(envelope, nil, bound)
	if err != nil || !bytes.Equal(rated, envelope) {
		t.Fatalf("rerun differs: %v", err)
	}
	digest, err := financialEvidenceDigest("rule", pricingpolicy.Record{Digest: strings.Repeat("c", 64), State: "approved", Proposal: pricingpolicy.Proposal{ID: "policy-1", Spec: pricingpolicy.Spec{Policy: candidateFixture().Policy, Profile: candidateFixture().Profile, Limits: candidateFixture().Limits}}})
	if err != nil || digest != evidencelink.Digest(bound.Rule) {
		t.Fatalf("the stored rule bytes are not the bytes the subject digest hashes: %v", err)
	}
	if _, _, err := newChargeRater(0); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("chunk 0: %v", err)
	}
}

func TestChargeRaterRefusesAnotherProfileOrPolicy(t *testing.T) {
	rater, _, err := newChargeRater(1000)
	if err != nil {
		t.Fatal(err)
	}
	envelope, bound := pricedEnvelope(t, nil)
	wider := candidateFixture().Profile
	wider.IntermediateDigits = 61
	otherProfile, err := evidencelink.EncodeProfile(wider)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rater.Rate(envelope, nil, evidencelink.Bound{Profile: otherProfile, Rule: bound.Rule}); !errors.Is(err, evidencelink.ErrProfileDiffer) {
		t.Fatalf("a bundle profile other than the rated one: %v", err)
	}
	changedInput, _ := pricedEnvelope(t, func(e *chargeEnvelope) { e.Input.Profile.IntermediateDigits = 61 })
	if _, err := rater.Rate(changedInput, nil, bound); !errors.Is(err, evidencelink.ErrProfileDiffer) {
		t.Fatalf("a rated profile other than the bundle's: %v", err)
	}
	otherRule, err := financialEvidenceBytes("rule", pricingpolicy.Record{Digest: strings.Repeat("d", 64)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rater.Rate(envelope, nil, evidencelink.Bound{Profile: bound.Profile, Rule: otherRule}); !errors.Is(err, evidencelink.ErrPolicyDiffer) {
		t.Fatalf("a bundle rule other than the rated policy: %v", err)
	}
	if _, err := rater.Rate(envelope, nil, evidencelink.Bound{Profile: bound.Profile}); !errors.Is(err, evidencelink.ErrPolicyDiffer) {
		t.Fatalf("no rule item: %v", err)
	}
	for name, alter := range map[string]func(*chargeEnvelope){
		"no pricing":     func(e *chargeEnvelope) { e.Input.Normalized.Pricing = nil },
		"another policy": func(e *chargeEnvelope) { e.Input.Policy.Quantum = "0.001" },
		"another spec":   func(e *chargeEnvelope) { e.Input.Normalized.Pricing.Proposal.Spec.Policy.ID = "policy-2" },
		"another record": func(e *chargeEnvelope) { e.Input.Normalized.Pricing.State = "revoked" },
	} {
		changed, _ := pricedEnvelope(t, alter)
		if _, err := rater.Rate(changed, nil, bound); !errors.Is(err, evidencelink.ErrPolicyDiffer) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestChargeRaterDetectsAMismatch(t *testing.T) {
	envelope, keep := pricedEnvelope(t, nil)
	rater, _, err := newChargeRater(1000)
	if err != nil {
		t.Fatal(err)
	}
	var held chargeEnvelope
	if err := json.Unmarshal(envelope, &held); err != nil {
		t.Fatal(err)
	}
	held.Input.Lines[0].Cost = "11.25"
	tampered, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	rated, err := rater.Rate(tampered, nil, keep)
	if err != nil || evidencelink.Digest(rated) == evidencelink.Digest(tampered) {
		t.Fatalf("a result that the input does not give was accepted: %v", err)
	}
	row := normalize.OutRow{Chunk: 1, Position: 1, Key: normalize.RowKey{Kind: normalize.EventKeys, Key: "k1"}, Cells: map[string]normalize.OutCell{"billed": {State: normalize.Value, Text: "10.25"}}}
	if _, err := rater.Rate(envelope, []normalize.OutRow{row}, keep); !errors.Is(err, evidencelink.ErrRowsDiffer) {
		t.Fatalf("an extra row: %v", err)
	}
	rowDigest, err := normalizedDigest(row)
	if err != nil {
		t.Fatal(err)
	}
	held.Input.Lines[0].Cost = "10.25"
	held.Input.Normalized.Rows = []normalizedRowOrigin{{Key: row.Key, Chunk: 1, Position: 1, Digest: rowDigest, Line: "one"}}
	held.Input.Normalized.WindowFrom, held.Input.Normalized.WindowTo = "2026-10-01T00:00:00Z", "2026-11-01T00:00:00Z"
	bound, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	rated, err = rater.Rate(bound, []normalize.OutRow{row}, keep)
	if err != nil || !bytes.Equal(rated, bound) {
		t.Fatalf("bound rows: %v", err)
	}
	plan, err := rater.Plan(bound)
	if err != nil || plan.Window == nil || !plan.Window.From.Equal(time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)) || !plan.Window.To.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("window plan %+v %v", plan, err)
	}
	for name, change := range map[string]func(*normalize.OutRow){
		"position": func(r *normalize.OutRow) { r.Position = 2 },
		"chunk":    func(r *normalize.OutRow) { r.Chunk = 2 },
		"key":      func(r *normalize.OutRow) { r.Key.Key = "k2" },
		"cell": func(r *normalize.OutRow) {
			r.Cells = map[string]normalize.OutCell{"billed": {State: normalize.Value, Text: "10.26"}}
		},
	} {
		moved := row
		change(&moved)
		if _, err := rater.Rate(bound, []normalize.OutRow{moved}, keep); !errors.Is(err, evidencelink.ErrRowsDiffer) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	held.Input.Normalized.WindowTo = "not a time"
	broken, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := rater.Plan(broken); !errors.Is(err, errCandidateInvalid) {
		t.Fatalf("broken window: %v", err)
	}
	if _, err := rater.Rate([]byte("{"), nil, keep); err == nil {
		t.Fatal("malformed result accepted")
	}
}

type moduleEvidence struct {
	t        *testing.T
	registry *evidence.Registry
	store    *evidencestore.Store
}

func newModuleEvidence(t *testing.T) moduleEvidence {
	t.Helper()
	store, err := evidencestore.New(evidencestore.Config{BudgetMiB: 16})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := evidence.NewRegistry(evidence.Limits{Workspaces: 4, Tombstones: 10, RecordDays: 30, Artifacts: 20, Bundles: 4, Holds: 4, Gaps: 4, Instances: 2, Items: 20, HoldBundles: 4, Restricted: 10, Page: 10, Listed: 10},
		func() time.Time { return start }, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Bind(registry); err != nil {
		t.Fatal(err)
	}
	return moduleEvidence{t: t, registry: registry, store: store}
}

func (m moduleEvidence) module(workspace, id, version string) {
	m.t.Helper()
	body := []byte(`{"module":"` + version + `"}`)
	digest := evidencelink.Digest(body)
	receipt, err := m.store.Put(workspace, id, digest, int64(len(body)), bytes.NewReader(body))
	if err != nil {
		m.t.Fatal(err)
	}
	spec := evidence.ArtifactSpec{WorkspaceID: workspace, ID: id, Kind: evidence.Module, Version: version, Digest: digest, Size: int64(len(body)),
		Custody: evidence.Custody{Kind: evidence.Product, Location: receipt.Location, Receipt: receipt.Receipt}}
	if _, err := m.registry.Register(spec); err != nil {
		m.t.Fatal(err)
	}
}

func (m moduleEvidence) restricted() map[string]bool {
	m.t.Helper()
	out := map[string]bool{}
	for _, at := range [][2]string{{"tenant-a", "mod-a"}, {"tenant-a", "mod-a-next"}, {"tenant-b", "mod-b"}, {"tenant-b", "mod-b-other"}, {"tenant-b", "mod-b-unknown"}} {
		view, err := m.registry.Artifact(at[0], at[1])
		if err != nil {
			m.t.Fatal(err)
		}
		out[at[1]] = view.Restricted
	}
	return out
}

type recordedRestrictions struct {
	inner evidenceRestrictions
	calls []string
}

func (r *recordedRestrictions) Restrict(kind evidence.Kind, version, reason string) error {
	r.calls = append(r.calls, string(kind)+":"+version+":"+reason)
	return r.inner.Restrict(kind, version, reason)
}

func sameMarks(got, want map[string]bool) bool {
	for id, value := range want {
		if got[id] != value {
			return false
		}
	}
	return len(got) == len(want)
}

func moduleKey(t *testing.T, plugin, version string) string {
	t.Helper()
	key, err := evidencelink.ModuleVersion(plugin, version)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func pluginEvidenceFixture(t *testing.T) (world, moduleEvidence) {
	t.Helper()
	f := setup(t, SeedSample).ready()
	m := newModuleEvidence(t)
	m.module("tenant-a", "mod-a", moduleKey(t, samplePlugin, "1.0.0"))
	m.module("tenant-a", "mod-a-next", moduleKey(t, samplePlugin, "1.1.0"))
	m.module("tenant-b", "mod-b", moduleKey(t, samplePlugin, "1.0.0"))
	m.module("tenant-b", "mod-b-other", moduleKey(t, "another-plugin", "1.0.0"))
	m.module("tenant-b", "mod-b-unknown", moduleKey(t, samplePlugin, "9.9.9"))
	return f, m
}

func (r *recordedRestrictions) joined() string {
	return strings.Join(r.calls, " ")
}

func restrictionOf(t *testing.T, plugin, version string) string {
	return "module:" + moduleKey(t, plugin, version) + ":" + pluginRestrictedReason
}

func TestVulnerablePluginMarkRestrictsOnlyItsVersion(t *testing.T) {
	f, m := pluginEvidenceFixture(t)
	calls := &recordedRestrictions{inner: m.registry}
	bridge := pluginEvidenceBridge{plugins: f.s.plugins, evidence: calls}
	none := map[string]bool{"mod-a": false, "mod-a-next": false, "mod-b": false, "mod-b-other": false, "mod-b-unknown": false}
	if got := m.restricted(); !sameMarks(got, none) {
		t.Fatalf("before any mark: %v", got)
	}
	marked := map[string]bool{"mod-a": true, "mod-a-next": false, "mod-b": true, "mod-b-other": false, "mod-b-unknown": false}
	if _, err := bridge.MarkVulnerable(samplePlugin, "1.0.0", "sample finding", sampleAdminPlugin); err != nil {
		t.Fatal(err)
	}
	if got := m.restricted(); !sameMarks(got, marked) {
		t.Fatalf("after the mark: %v", got)
	}
	target := plugins.Target{Kind: plugins.MarkVulnerable, Plugin: samplePlugin, Version: "1.0.0"}
	if _, err := bridge.ConfirmMark(target, sampleAdminPlugin); err == nil {
		t.Fatal("self-confirmation accepted")
	}
	if _, err := bridge.ConfirmMark(target, sampleAdmin2Plugin); err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.ConfirmMark(target, sampleAdmin2Plugin); err != nil {
		t.Fatalf("a repeated confirmation: %v", err)
	}
	if _, err := f.s.plugins.CompromiseKey(samplePublisher, samplePluginKey, "sample compromise", sampleAdminPlugin); err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.ConfirmMark(plugins.Target{Kind: plugins.MarkCompromise, Publisher: samplePublisher, Key: samplePluginKey}, sampleAdmin2Plugin); err != nil {
		t.Fatal(err)
	}
	if got := m.restricted(); !sameMarks(got, marked) {
		t.Fatalf("after confirmation and a key compromise: %v", got)
	}
	one := restrictionOf(t, samplePlugin, "1.0.0")
	if want := strings.Join([]string{one, one, one, one}, " "); calls.joined() != want {
		t.Fatalf("restrictions %q, want %q", calls.joined(), want)
	}
	if _, err := bridge.MarkVulnerable(samplePlugin, "9.9.9", "sample finding", sampleAdminPlugin); err == nil {
		t.Fatal("a mark on an unknown version succeeded")
	}
	marked["mod-b-unknown"] = true
	if got := m.restricted(); !sameMarks(got, marked) {
		t.Fatalf("a refused mark must still leave its conservative restriction: %v", got)
	}
	if _, err := m.registry.Artifact("tenant-b", "mod-a"); !errors.Is(err, evidence.ErrNotFound) {
		t.Fatalf("another tenant's artifact: %v", err)
	}
}

type failingRestrictions struct{}

func (failingRestrictions) Restrict(evidence.Kind, string, string) error { return evidence.ErrLimit }

func TestPluginMarkIsNotWrittenWithoutItsRestriction(t *testing.T) {
	f, _ := pluginEvidenceFixture(t)
	bridge := pluginEvidenceBridge{plugins: f.s.plugins, evidence: failingRestrictions{}}
	if _, err := bridge.MarkVulnerable(samplePlugin, "1.1.0", "sample finding", sampleAdminPlugin); !errors.Is(err, evidence.ErrLimit) {
		t.Fatalf("mark: %v", err)
	}
	view, err := f.s.plugins.Version(samplePlugin, "1.1.0")
	if err != nil || view.Vulnerable != nil {
		t.Fatalf("the mark was written without its restriction: %+v %v", view.Vulnerable, err)
	}
	if _, err := f.s.plugins.MarkVulnerable(samplePlugin, "1.1.0", "sample finding", sampleAdminPlugin); err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.ConfirmMark(plugins.Target{Kind: plugins.MarkVulnerable, Plugin: samplePlugin, Version: "1.1.0"}, sampleAdmin2Plugin); !errors.Is(err, evidence.ErrLimit) {
		t.Fatalf("confirm: %v", err)
	}
	view, err = f.s.plugins.Version(samplePlugin, "1.1.0")
	if err != nil || view.Vulnerable == nil || view.Vulnerable.ConfirmedBy != "" {
		t.Fatalf("the confirmation was written without its restriction: %+v %v", view.Vulnerable, err)
	}
}

func TestStartupSyncRestrictsExistingMarks(t *testing.T) {
	f, m := pluginEvidenceFixture(t)
	if _, err := f.s.plugins.MarkVulnerable(samplePlugin, "1.1.0", "seeded finding", sampleAdminPlugin); err != nil {
		t.Fatal(err)
	}
	calls := &recordedRestrictions{inner: m.registry}
	if err := syncPluginRestrictions(f.s.plugins, f.s.integ.plugins, calls); err != nil {
		t.Fatal(err)
	}
	if want := restrictionOf(t, samplePlugin, "1.1.0"); calls.joined() != want {
		t.Fatalf("restrictions %q, want %q", calls.joined(), want)
	}
	want := map[string]bool{"mod-a": false, "mod-a-next": true, "mod-b": false, "mod-b-other": false, "mod-b-unknown": false}
	if got := m.restricted(); !sameMarks(got, want) {
		t.Fatalf("after the sync: %v", got)
	}
	if err := syncPluginRestrictions(f.s.plugins, f.s.integ.plugins, calls); err != nil {
		t.Fatalf("a repeated sync: %v", err)
	}
	if err := syncPluginRestrictions(f.s.plugins, f.s.integ.plugins, failingRestrictions{}); !errors.Is(err, evidence.ErrLimit) {
		t.Fatalf("a failing restriction: %v", err)
	}
	if err := syncPluginRestrictions(f.s.plugins, []*pluginRecord{{id: samplePlugin, versions: []string{"9.9.9"}}}, calls); !errors.Is(err, plugins.ErrNotFound) {
		t.Fatalf("an unknown version: %v", err)
	}
}

func TestPluginVerificationWorkspaceIsTheIsolatedContext(t *testing.T) {
	f := setup(t, SeedSample).ready()
	bridge := pluginEvidenceBridge{plugins: f.s.plugins, evidence: newModuleEvidence(t).registry}
	if bridge.Isolated(f.s.Workspace()) || bridge.Isolated("unknown-ws") || bridge.Isolated("") {
		t.Fatal("an operational or unknown workspace counted as isolated")
	}
	entry, err := f.s.pluginPropose(plugins.Change{Kind: plugins.ChangeWorkspace, Workspace: plugins.Workspace{ID: "verify-ws", Verification: true, Runtime: "verify-runtime"}}, sampleAdminPlugin, installSeedReason)
	if err != nil {
		t.Fatal(err)
	}
	if bridge.Isolated("verify-ws") {
		t.Fatal("a proposed workspace counted as isolated")
	}
	if err := f.s.pluginApprove(entry, sampleAdmin2Plugin, installSeedReason); err != nil {
		t.Fatal(err)
	}
	if !bridge.Isolated("verify-ws") {
		t.Fatal("the approved verification workspace is not isolated")
	}
}
