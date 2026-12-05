package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

func pricingEntries(t testing.TB, dir string) []appendjournal.Entry {
	t.Helper()
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, pricingJournalDir), Name: pricingJournalName, MaxBytes: 1 << 34})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	return entries
}

func copyPricingEntries(t testing.TB, dir string, entries []appendjournal.Entry) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, pricingJournalDir), Name: pricingJournalName, MaxBytes: 1 << 34})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	for _, entry := range entries {
		if err := journal.AppendPlain(entry.Kind, entry.Body); err != nil {
			t.Fatal(err)
		}
	}
}

func rewritePricingJournal(t testing.TB, dir string, change func([]byte) []byte) {
	t.Helper()
	path := filepath.Join(dir, pricingJournalDir, pricingJournalName+".jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, change(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func pricingHistoryEntries(t *testing.T) (world, pricingHistory, []appendjournal.Entry) {
	t.Helper()
	f, maker, checker, _, _ := policyHTTPWorld(t)
	h := buildPricingHistory(t, f, maker, checker)
	f.s.Close()
	return f, h, pricingEntries(t, f.s.cfg.Data)
}

func forgePricing(t *testing.T, entries []appendjournal.Entry, index int, from, to string) []appendjournal.Entry {
	t.Helper()
	forged := append([]appendjournal.Entry{}, entries...)
	if !bytes.Contains(forged[index].Body, []byte(from)) {
		t.Fatalf("record %d has no %s: %s", index, from, forged[index].Body)
	}
	forged[index].Body = bytes.ReplaceAll(forged[index].Body, []byte(from), []byte(to))
	return forged
}

func TestADamagedPricingJournalStopsTheStart(t *testing.T) {
	f, _, entries := pricingHistoryEntries(t)
	last := len(entries) - 1
	approval := 2
	var approve pricingEntry
	if err := json.Unmarshal(entries[approval].Body, &approve); err != nil || approve.Op.Kind != pricingpolicy.OpApprove {
		t.Fatalf("record %d is not an approval: %s", approval, entries[approval].Body)
	}
	lines := func(data []byte) [][]byte {
		return bytes.SplitAfter(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	}
	cases := map[string]struct {
		damage func(t *testing.T, dir string)
		want   string
	}{
		"a changed byte breaks the hash chain": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, entries)
			rewritePricingJournal(t, dir, func(data []byte) []byte {
				return bytes.Replace(data, []byte(`"sample reason"`), []byte(`"sample reasoN"`), 1)
			})
		}, appendjournal.ErrCorrupt.Error()},
		"a dropped final record": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, entries)
			rewritePricingJournal(t, dir, func(data []byte) []byte {
				all := lines(data)
				return bytes.Join(all[:len(all)-1], nil)
			})
		}, appendjournal.ErrTruncated.Error()},
		"a truncated final record": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, entries)
			rewritePricingJournal(t, dir, func(data []byte) []byte { return data[:len(data)-20] })
		}, appendjournal.ErrTruncated.Error()},
		"a removed middle record": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, append(append([]appendjournal.Entry{}, entries[:1]...), entries[2:]...))
		}, "does not replay"},
		"a command before the settings": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, entries[1:])
		}, "pricing journal record 1: the first record is not the settings record"},
		"an unknown record kind": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, append(append([]appendjournal.Entry{}, entries...), appendjournal.Entry{Kind: "note", Body: []byte(`{}`)}))
		}, "an unknown record kind"},
		"an unknown entry member": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, forgePricing(t, entries, last, `{"actor":`, `{"extra":1,"actor":`))
		}, "unknown field"},
		"an unknown operation member": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, forgePricing(t, entries, last, `"op":{"kind":`, `"op":{"extra":1,"kind":`))
		}, "an operation that does not decode strictly"},
		"an unknown operation kind": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, forgePricing(t, entries, last, `"kind":"revoke"`, `"kind":"withdraw"`))
		}, "an unknown operation kind"},
		"a command actor that differs from its operation": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, forgePricing(t, entries, last, `{"actor":"`+SampleAdmin3+`"`, `{"actor":"`+SampleAdmin+`"`))
		}, "a command whose actor or reason differs from its operation"},
		"a command without an actor": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, forgePricing(t, entries, last, `"actor":"`+SampleAdmin3+`"`, `"actor":""`))
		}, "a command whose actor or reason differs from its operation"},
		"a forged approval by the proposer": {func(t *testing.T, dir string) {
			copyPricingEntries(t, dir, forgePricing(t, entries, approval, `"actor":"`+SampleAdmin3+`"`, `"actor":"`+SampleMember+`"`))
		}, "does not replay"},
	}
	for name, c := range cases {
		dir := t.TempDir() + "/data"
		c.damage(t, dir)
		_, err := f.restartWith(func(cfg *Config) { cfg.Data = dir })
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), "pricing journal") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestPricingSettingsAreRecordedAndLimitsBelowTheJournalRefuseStart(t *testing.T) {
	f, h, entries := pricingHistoryEntries(t)
	var settings pricingJournalSettings
	if entries[0].Kind != recordPricingSettings || json.Unmarshal(entries[0].Body, &settings) != nil || settings != DefaultAccessSettings().pricingJournalSettings() {
		t.Fatalf("first record %s %s", entries[0].Kind, entries[0].Body)
	}
	again := f.restart(nil)
	again.s.Close()
	if got := pricingEntries(t, f.s.cfg.Data); len(got) != len(entries) {
		t.Fatalf("an unchanged restart appended %d records", len(got)-len(entries))
	}
	changed := f.restart(func(c *Config) {
		c.Access.PricingRecords, c.Access.RatingDiscounts, c.Access.RatingTypes = 4, 2, "pass_through,flat"
	})
	for _, id := range []string{h.template, h.first, h.second, h.plain} {
		if _, err := changed.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, id); err != nil {
			t.Fatal(id, err)
		}
	}
	if guards := changed.s.pricingGuards(); guards.Discounts != 2 || len(guards.Types) != 2 || guards.Types[0] != rating.Flat {
		t.Fatalf("guards do not follow the settings: %+v", guards)
	}
	changed.s.Close()
	got := pricingEntries(t, f.s.cfg.Data)
	if len(got) != len(entries)+1 || got[len(got)-1].Kind != recordPricingSettings ||
		string(got[len(got)-1].Body) != `{"workspaces":1,"records":4,"versions":100,"rating_types":"pass_through,flat","discounts_per_rule":2,"journal_mib":256,"journal_reserve_mib":16}` {
		t.Fatalf("settings change %s", got[len(got)-1].Body)
	}
	for _, c := range []struct {
		change func(*Config)
		want   string
	}{
		{func(c *Config) { c.Access.PricingRecords = 3 }, "it holds 4 records in one workspace, more than the setting allows (3); lowering a limit below what is stored refuses start: pricing_records"},
		{func(c *Config) { c.Access.PricingVersions = 1 }, "it holds 2 versions of one family, more than the setting allows (1); lowering a limit below what is stored refuses start: pricing_versions"},
	} {
		_, err := f.restartWith(c.change)
		if !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v", err)
		}
	}
	tight := f.restart(func(c *Config) { c.Access.PricingRecords, c.Access.PricingVersions = 5, 2 })
	defer tight.s.Close()
	provisionPricingCapability(t, tight, "inspect", SampleAdmin3)
	provisionPricingCapability(t, tight, "propose", SampleAdmin3)
	writer := tight.as(Admin3Login)
	tight.code(t, "a third version of one family", proposeVersion(tight, writer, "composed-c", policySpecText(t, composedHTTPSpec("2027-02-01", "2027-03-01", "3")),
		map[string]string{"supersedes": h.second, "supersedes_digest": h.digests[h.second]}), 422, string(commands.PrerequisiteFailed))
	tight.ok(t, "a fifth record", proposeTemplate(tight, writer, "fifth-template", policySpecText(t, templateHTTPSpec()), nil), pricingpolicy.Pending, "")
	tight.code(t, "a sixth record", proposeTemplate(tight, writer, "sixth-template", policySpecText(t, templateHTTPSpec()), nil), 422, string(commands.PrerequisiteFailed))
}

func pricingTestHost(t *testing.T, access AccessSettings) *pricingHost {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(t.TempDir(), pricingJournalDir), Name: pricingJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { journal.Close() })
	return &pricingHost{journal: journal, access: access, bound: 1 << 30, usage: newPricingUsage(), actor: "actor-a"}
}

func pricingLargestDraft() pricingpolicy.Op {
	long := func(c string) string { return strings.Repeat(c, 128) }
	spec := policyHTTPSpec()
	spec.Policy.ID = long("p")
	for i := 0; ; i++ {
		rule := rating.Rule{ID: long(string(rune('a' + i%26))), Level: rating.Group, Key: long("k"), Type: rating.PassThrough}
		next := spec
		next.Policy.Rules = append(append([]rating.Rule{}, spec.Policy.Rules...), rule)
		if text, _ := json.Marshal(next); len(text) > pricingPolicyFieldBytes {
			break
		}
		spec = next
	}
	quanta := map[string]string{}
	for i := 0; i < fxQuantaMax; i++ {
		quanta[string([]byte{'A' + byte(i/26), 'A' + byte(i%26), 'X'})] = "0.0001"
	}
	ref := &pricingpolicy.Ref{ID: long("r"), Number: 1 << 20, Digest: strings.Repeat("f", 64)}
	draft := pricingpolicy.Draft{Kind: pricingpolicy.KindPolicy, Family: long("f"), Supersedes: &pricingpolicy.Ref{ID: long("s"), Digest: ref.Digest}, Template: ref, Spec: spec,
		Guards: pricingpolicy.Guards{Types: pricingTypes, Discounts: 1000, Quanta: quanta}}
	target := pricingpolicy.Target{ContractRevision: 1 << 62, BillingRevision: 1 << 62, Currency: "USD", Path: rating.Resale, Fingerprint: ref.Digest}
	return pricingpolicy.Op{Kind: pricingpolicy.OpDraft, At: time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC), Workspace: long("w"), Actor: "actor-a", ID: long("i"),
		Reason: strings.Repeat(`"`, 1024), Draft: &draft, Target: &target, Digest: ref.Digest}
}

func TestPricingRecordSizesAndTheReserve(t *testing.T) {
	access := DefaultAccessSettings()
	h := pricingTestHost(t, access)
	largest := pricingLargestDraft()
	data, err := encodeFormulaRecord(pricingEntry{Actor: largest.Actor, Reason: largest.Reason, Op: largest})
	if err != nil {
		t.Fatal(err)
	}
	revoke := pricingpolicy.Op{Kind: pricingpolicy.OpRevoke, At: largest.At, Workspace: largest.Workspace, Actor: "actor-a", ID: largest.ID, Reason: largest.Reason, Digest: largest.Digest}
	revoked, _ := encodeFormulaRecord(pricingEntry{Actor: revoke.Actor, Reason: revoke.Reason, Op: revoke})
	t.Logf("largest draft %d bytes (maximum %d), largest revocation %d bytes (maximum %d)", len(data), pricingCommandMax, len(revoked), pricingRevokeMax)
	if len(data) > pricingCommandMax || len(data) < pricingCommandMax/4 || len(revoked) > pricingRevokeMax || len(revoked) < pricingRevokeMax/4 {
		t.Fatal("record maxima do not fit the measured records")
	}
	if err := h.Record(largest); err != nil {
		t.Fatal("the largest draft refused", err)
	}
	size := h.journal.Size()
	oversized := largest
	oversized.Reason = strings.Repeat(`"`, pricingCommandMax/2)
	revokeOversized := revoke
	revokeOversized.Reason = strings.Repeat(`"`, pricingRevokeMax/2)
	other := largest
	other.Actor = "actor-b"
	for name, c := range map[string]struct {
		op   pricingpolicy.Op
		want error
	}{
		"an oversized draft":      {oversized, errPricingTooLarge},
		"an oversized revocation": {revokeOversized, errPricingTooLarge},
		"another actor":           {other, errPricingUnattributed},
	} {
		if err := h.Record(c.op); !errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, c.want) || h.journal.Size() != size {
			t.Errorf("%s: %v", name, err)
		}
	}
	h.bound, h.reserve = size+int64(len(revoked))+pricingLineOverhead, int64(len(revoked))+pricingLineOverhead
	small := pricingpolicy.Op{Kind: pricingpolicy.OpPropose, At: largest.At, Workspace: largest.Workspace, Actor: "actor-a", ID: "small", Reason: "r"}
	if err := h.Record(small); !errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, errPricingReserve) || h.journal.Size() != size {
		t.Fatal("a proposal entered the reserve", err)
	}
	if err := h.Record(revoke); err != nil {
		t.Fatal("the reserve refused a revocation", err)
	}
	if err := h.Record(revoke); !errors.Is(err, errPricingReserve) {
		t.Fatal("a revocation beyond the journal bound", err)
	}
	h.bound, h.reserve = 1<<30, 0
	h.access.PricingRecords = 1
	if err := h.Record(small); !errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, errPricingCapacity) {
		t.Fatal("a second record admitted", err)
	}
	h.access.PricingRecords = 2
	small.Workspace = "w2"
	if err := h.Record(small); !errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, errPricingCapacity) {
		t.Fatal("a second workspace admitted", err)
	}
	h.access.PricingWorkspaces = 2
	if err := h.Record(small); err != nil {
		t.Fatal("a second workspace refused within the setting", err)
	}
	h.access.PricingVersions = 1
	if err := h.Record(largest); !errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, errPricingCapacity) {
		t.Fatal("a second version of one family admitted", err)
	}
	h.access.PricingVersions = 2
	if err := h.Record(largest); err != nil {
		t.Fatal("a second version refused within the setting", err)
	}
	h.actor = ""
	if err := h.Record(revoke); !errors.Is(err, errPricingUnattributed) {
		t.Fatal("an unattributed write", err)
	}
	h.actor, h.failed = "actor-a", true
	if err := h.Record(revoke); errors.Is(err, pricingpolicy.ErrNotRecorded) || !errors.Is(err, errPricingJournalFailed) {
		t.Fatal("a failed journal took a write", err)
	}
}

func TestAFailedPricingAppendStopsWritesAndItsOutcomeIsKnownAfterRestart(t *testing.T) {
	f, maker, checker, spec, _ := policyHTTPWorld(t)
	prepared := policyRead(f, maker, "prepare", "lost-policy", map[string]string{"spec": spec})
	f.s.fault = func(step string) bool { return step == "pricing-append" }
	f.code(t, "a failed append", policyMutate(f, maker, "propose", "lost-policy", policyProposalFields(prepared, spec)), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	if _, err := f.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "lost-policy"); !errors.Is(err, pricingpolicy.ErrNotFound) {
		t.Fatal("memory changed after a failed append", err)
	}
	f.code(t, "writes stop", templateMutate(f, checker, "approve", "lost-policy", map[string]string{"digest": strings.Repeat("0", 64)}), 503, string(commands.DependencyUnavailable))
	f.code(t, "proposals stop", proposeTemplate(f, maker, "after-failure", policySpecText(t, templateHTTPSpec()), nil), 503, string(commands.DependencyUnavailable))
	g := f.restart(nil)
	record, err := g.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, "lost-policy")
	if err != nil || record.State != pricingpolicy.Pending || record.Proposal.Proposer != SampleMember {
		t.Fatal("an appended write of unknown outcome is not restored", record, err)
	}
}

func TestFormulaBoundPoliciesRestoreThroughTheJournal(t *testing.T) {
	w := pricingWorld(t)
	view := w.state(t, "pricing", 1)
	w.approvedAt(t, 1, 0)
	proposed := ok(t, "bind revision 1", w.proposeBinding(w.m, "bind-1", w.bindingSpec(t, 1, view.Digest)))
	ok(t, "approve binding 1", policyMutate(w.world, w.c, "approve", "bind-1", map[string]string{"digest": proposed["digest"].(string)}))
	before, err := w.s.chargeProducer.pricingPolicies.Records(SampleWorkspace)
	if err != nil || len(before) != 1 || before[0].Proposal.Spec.Policy.Rules[0].Formula == nil {
		t.Fatal(before, err)
	}
	g := w.restart(nil)
	after, err := g.s.chargeProducer.pricingPolicies.Records(SampleWorkspace)
	want, _ := json.Marshal(before)
	got, _ := json.Marshal(after)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("restored %s\nwant %s", got, want)
	}
}

func TestAFailedRevocationStopsEveryUseOfPricingPolicies(t *testing.T) {
	f, maker, checker, fields, digest := subjectWorld(t)
	evidence := reconcileEvidence{p: f.s.chargeProducer}
	ref := reconcile.PriceRef{Customer: "sample-le-north", Period: "2026-10", Charge: "http-policy", Evidence: fields["policy"]}
	if _, err := readSubject(f, "financial-before", "subject-candidate", digest); err != nil {
		t.Fatal("financial evidence before the failure", err)
	}
	if err := evidence.Price(SampleWorkspace, ref); err != nil {
		t.Fatal("reconcile evidence before the failure", err)
	}
	f.s.fault = func(step string) bool { return step == "pricing-append" }
	f.code(t, "a revocation whose append fails", policyMutate(f, checker, "revoke", fields["policy"], map[string]string{"digest": fields["policy_digest"]}), 503, string(commands.DependencyUnavailable))
	f.s.fault = nil
	if f.s.pricingUsable() {
		t.Fatal("the pricing policies stay usable after a failed append")
	}
	f.code(t, "capture after the failure", policyMutate(f, maker, "capture", "after-failure-candidate", fields), 503, string(commands.DependencyUnavailable))
	_, err := readSubject(f, "financial-after", "subject-candidate", digest)
	if failure, ok := err.(*commands.Failure); !ok || failure.Code != commands.DependencyUnavailable {
		t.Fatal("financial evidence after the failure", err)
	}
	if err := evidence.Price(SampleWorkspace, ref); !errors.Is(err, reconcile.ErrInputsUnavailable) {
		t.Fatal("reconcile evidence after the failure", err)
	}
	if _, err := f.s.chargeProducer.captureGovernedLocked(f.s.chargeProducer.pricingPolicies, pricingpolicy.Scope{Contract: "c", BillingProfile: "b"}, fields["policy"], fields["policy_digest"], SampleMember, "run", "direct-candidate", normalizedBinding{Contract: "c", BillingProfile: "b", From: "2026-10-01", To: "2026-10-31"}); !errors.Is(err, pricingpolicy.ErrJournal) {
		t.Fatal("the producer captured from a failed registry", err)
	}
	g := f.restart(nil)
	record, err := g.s.chargeProducer.pricingPolicies.Record(SampleWorkspace, fields["policy"])
	if err != nil || record.State != pricingpolicy.Revoked {
		t.Fatal("the revocation on disk is not restored", record.State, err)
	}
}
