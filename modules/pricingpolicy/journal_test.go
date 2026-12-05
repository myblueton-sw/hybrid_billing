package pricingpolicy

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type tape struct {
	ops []Op
	err error
}

func (t *tape) Record(op Op) error {
	if t.err != nil {
		return t.err
	}
	body, err := json.Marshal(op)
	if err != nil {
		return err
	}
	decoded, err := DecodeOp(body)
	if err != nil {
		return err
	}
	t.ops = append(t.ops, decoded)
	return nil
}

type silent struct{ calls int }

func (s *silent) Check(Scope, string, string) error { s.calls++; return ErrRejected }
func (s *silent) Current(Scope, time.Time, time.Time) (Target, error) {
	s.calls++
	return Target{}, ErrRejected
}
func (s *silent) Starts(Scope, time.Time) (bool, error) { s.calls++; return false, ErrRejected }
func (s *silent) Period(Scope, time.Time, time.Time) (bool, error) {
	s.calls++
	return false, ErrRejected
}
func (s *silent) Revisions(string, decimal.Profile, rating.Policy) ([]rating.FormulaRevision, error) {
	s.calls++
	return nil, ErrRejected
}

func journaled(t *testing.T) (*v2, *tape) {
	t.Helper()
	f := newV2(t)
	recorder := &tape{}
	if err := f.r.Restore(nil, recorder); err != nil {
		t.Fatal(err)
	}
	return f, recorder
}

func restoredFrom(t *testing.T, ops []Op, limit int) (*Registry, *silent, error) {
	t.Helper()
	ports := &silent{}
	r, err := New(limit, ports, ports, func() time.Time { return day("2000-01-01") })
	if err != nil {
		t.Fatal(err)
	}
	if err = r.UseCycles(ports); err != nil {
		t.Fatal(err)
	}
	if err = r.UseFormulas(ports); err != nil {
		t.Fatal(err)
	}
	return r, ports, r.Restore(ops, &tape{})
}

func dump(t *testing.T, r *Registry) string {
	t.Helper()
	var parts []any
	for _, workspace := range []string{"ws", "ws2"} {
		records, err := r.Records(workspace)
		if err != nil {
			t.Fatal(err)
		}
		links, err := r.Links(workspace)
		if err != nil {
			t.Fatal(err)
		}
		parts = append(parts, records, links)
	}
	body, err := json.Marshal(parts)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func (f *v2) tick() { f.now = f.now.Add(7 * time.Minute) }

func everyKind(t *testing.T, f *v2) {
	t.Helper()
	legacy := f.spec
	legacy.Scope.Contract = "contract-legacy"
	legacy.Policy.ID = "legacy"
	old, err := f.r.Propose("legacy", "maker", "Synthetic policy", legacy)
	if err != nil {
		t.Fatal(err)
	}
	f.tick()
	f.approve(t, old)
	f.tick()
	tmpl := f.approve(t, f.template(t, "tmpl", "ws", nil))
	f.tick()
	d := f.draft("family", nil)
	d.Template = &Ref{ID: "tmpl", Number: 1, Digest: tmpl.Digest}
	d.Spec.Policy.Rules = []rating.Rule{{ID: "group-a2", Level: rating.Group, Key: "a", Type: rating.Flat, Amount: "10"}}
	v1 := f.approve(t, f.propose(t, "v1", d))
	f.tick()
	d.Supersedes = &Ref{ID: "v1", Digest: v1.Digest}
	d.Spec.From = day("2027-03-01")
	f.tick()
	v2 := f.approve(t, f.propose(t, "v2", d))
	f.tick()
	b1 := f.approve(t, f.binding(t, "b1", "contract", "azure", []string{"acct-1"}, nil))
	f.tick()
	run := Run{ID: "run-1", Closed: true, Effective: true, Provider: "azure", Account: "acct-1", SourceVersion: "v1", MappingRevision: "m1", From: day("2027-01-01"), To: day("2027-02-01")}
	if _, err = f.r.RecordLink(b1.Proposal.Spec.Scope, "consumer", run, true); err != nil {
		t.Fatal(err)
	}
	f.tick()
	if _, err = f.r.Revoke("ws", "v2", v2.Digest, "revoker", "Stop"); err != nil {
		t.Fatal(err)
	}
	f.tick()
	if _, err = f.r.Revoke("ws", "legacy", old.Digest, "revoker", "Stop"); err != nil {
		t.Fatal(err)
	}
}

func TestEveryOpKindRestoresWithoutAskingThePorts(t *testing.T) {
	f, recorder := journaled(t)
	everyKind(t, f)
	kinds := map[string]int{}
	for _, op := range recorder.ops {
		kinds[op.Kind]++
	}
	if len(recorder.ops) != 13 || kinds[OpPropose] != 1 || kinds[OpDraft] != 4 || kinds[OpApprove] != 5 || kinds[OpRevoke] != 2 || kinds[OpLink] != 1 {
		t.Fatalf("%d ops: %v", len(recorder.ops), kinds)
	}
	again, ports, err := restoredFrom(t, recorder.ops, 40)
	if err != nil {
		t.Fatal(err)
	}
	if ports.calls != 0 {
		t.Fatalf("restore asked the ports %d times", ports.calls)
	}
	if dump(t, again) != dump(t, f.r) {
		t.Fatalf("restored:\n%s\nlive:\n%s", dump(t, again), dump(t, f.r))
	}
	if again.Failed() {
		t.Fatal("a restored registry is failed")
	}
	v1, _ := again.Record("ws", "v1")
	if v1.State != Superseded || !v1.Until.Equal(day("2027-03-01")) || v1.SupersededBy.ID != "v2" {
		t.Fatalf("%+v", v1)
	}
	approve := recorder.ops[7]
	if approve.Kind != OpApprove || approve.ID != "v2" || approve.Predecessor.ID != "v1" || approve.Predecessor.Number != 1 || approve.Predecessor.Digest != v1.Digest || !approve.Until.Equal(v1.Until) || *approve.SupersededBy != *v1.SupersededBy {
		t.Fatalf("the approval does not carry the predecessor: %+v", approve)
	}
	for _, limit := range []int{4, 1} {
		if _, _, err = restoredFrom(t, recorder.ops, limit); !errors.Is(err, ErrConfig) {
			t.Fatalf("a journal over the limit %d restores: %v", limit, err)
		}
	}
	if _, err = again.Revoke("ws", "v1", v1.Digest, "revoker", "Stop"); !errors.Is(err, ErrRejected) {
		t.Fatal("the restored registry asks its authority again for new writes", err)
	}
}

func TestReplayDoesNotAskTheFormulasPort(t *testing.T) {
	spec := newV2(t).spec
	spec.Policy.Rules = []rating.Rule{{ID: "pool", Level: rating.Default, Type: rating.Formula, Formula: &rating.FormulaRef{Set: "set", Target: "price", Revision: 1, Digest: strings.Repeat("d", 64)}}}
	target := Target{ContractRevision: 1, BillingRevision: 1, Currency: "USD", Path: rating.Resale, Fingerprint: strings.Repeat("a", 64)}
	sum, err := digest(Proposal{Schema: Schema, Algorithm: rating.Algorithm, ID: "bound", Proposer: "maker", Rationale: "Synthetic policy", Spec: spec, Target: target})
	if err != nil {
		t.Fatal(err)
	}
	op := Op{Kind: OpPropose, At: day("2026-11-20"), Workspace: "ws", Actor: "maker", ID: "bound", Reason: "Synthetic policy", Spec: &spec, Target: &target, Digest: sum}
	r, ports, err := restoredFrom(t, []Op{op}, 5)
	if err != nil || ports.calls != 0 {
		t.Fatal("a formula-bound record does not replay from its record", err, ports.calls)
	}
	if record, _ := r.Record("ws", "bound"); record.Digest != sum {
		t.Fatal(record.Digest)
	}
	spec.Policy.Rules = []rating.Rule{{ID: "a", Level: rating.Default, Type: rating.PassThrough, To: "2027-01-01"}, {ID: "b", Level: rating.Default, Type: rating.PassThrough, From: "2027-01-01"}}
	spec.Limits.Rules = 1
	if !form(spec) || compile(spec, nil) == nil {
		t.Fatal("the fixture must pass the form and fail only compilation")
	}
	op.Spec = &spec
	if op.Digest, err = digest(Proposal{Schema: Schema, Algorithm: rating.Algorithm, ID: "bound", Proposer: "maker", Rationale: "Synthetic policy", Spec: spec, Target: target}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = restoredFrom(t, []Op{op}, 5); !errors.Is(err, ErrConfig) || !strings.Contains(err.Error(), ErrInvalid.Error()) {
		t.Fatal("a policy that does not compile replays", err)
	}
}

func TestReplayNeedsNoCyclesPort(t *testing.T) {
	f, recorder := journaled(t)
	everyKind(t, f)
	ports := &silent{}
	r, err := New(40, ports, ports, func() time.Time { return day("2000-01-01") })
	if err != nil {
		t.Fatal(err)
	}
	if err = r.Restore(recorder.ops, &tape{}); err != nil || ports.calls != 0 {
		t.Fatal("a restore without the cycles and formulas ports", err, ports.calls)
	}
	if dump(t, r) != dump(t, f.r) {
		t.Fatal("the restored registry differs")
	}
}

func TestRestoreRefusesBrokenJournals(t *testing.T) {
	f, recorder := journaled(t)
	everyKind(t, f)
	ops := recorder.ops
	for name, change := range map[string]func([]Op) []Op{
		"a repeated proposal":     func(o []Op) []Op { return append(o[:1:1], o...) },
		"a repeated approval":     func(o []Op) []Op { return append(append(o[:2:2], o[1]), o[2:]...) },
		"a repeated link":         func(o []Op) []Op { return append(append(o[:11:11], o[10]), o[11:]...) },
		"an earlier time":         func(o []Op) []Op { o[1].At = o[0].At.Add(-time.Minute); return o },
		"a local time":            func(o []Op) []Op { o[0].At = o[0].At.In(time.FixedZone("x", 3600)); return o },
		"no time":                 func(o []Op) []Op { o[0].At = time.Time{}; return o },
		"an unknown kind":         func(o []Op) []Op { o[3].Kind = "rename"; return o },
		"another workspace":       func(o []Op) []Op { o[0].Workspace = "ws2"; return o },
		"another proposal digest": func(o []Op) []Op { o[2].Digest = strings.Repeat("b", 64); return o },
		"another approval digest": func(o []Op) []Op { o[3].Digest = strings.Repeat("b", 64); return o },
		"another recorded target": func(o []Op) []Op {
			target := *o[0].Target
			target.ContractRevision = 9
			o[0].Target = &target
			return o
		},
		"no recorded target":          func(o []Op) []Op { o[0].Target = nil; return o },
		"a target on a template":      func(o []Op) []Op { o[2].Target = o[0].Target; return o },
		"no spec":                     func(o []Op) []Op { o[0].Spec = nil; return o },
		"no draft":                    func(o []Op) []Op { o[2].Draft = nil; return o },
		"no run":                      func(o []Op) []Op { o[10].Run = nil; return o },
		"no predecessor":              func(o []Op) []Op { o[7].Predecessor = nil; return o },
		"another until":               func(o []Op) []Op { o[7].Until = day("2027-04-01"); return o },
		"another successor":           func(o []Op) []Op { ref := *o[7].SupersededBy; ref.Number = 3; o[7].SupersededBy = &ref; return o },
		"a predecessor on a first":    func(o []Op) []Op { o[5].Predecessor = o[7].Predecessor; return o },
		"another linked binding":      func(o []Op) []Op { ref := *o[10].Binding; ref.Number = 2; o[10].Binding = &ref; return o },
		"a revocation before":         func(o []Op) []Op { return append(append(append([]Op{}, o[:7]...), o[11]), o[7:11]...) },
		"an approval by the proposer": func(o []Op) []Op { o[1].Actor = "maker"; return o },
		"a dropped proposal":          func(o []Op) []Op { return o[1:] },
	} {
		broken := change(append([]Op{}, ops...))
		r, ports, err := restoredFrom(t, broken, 40)
		if !errors.Is(err, ErrConfig) || !r.Failed() || ports.calls != 0 {
			t.Errorf("%s restores: %v (port calls %d)", name, err, ports.calls)
			continue
		}
		if _, err = r.Propose("after", "maker", "Synthetic", f.spec); !errors.Is(err, ErrJournal) {
			t.Errorf("%s: a failed restore takes writes: %v", name, err)
		}
	}
}

func TestRestorePreconditions(t *testing.T) {
	f := newV2(t)
	if err := f.r.Restore(nil, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("no recorder", err)
	}
	var typed *tape
	if err := f.r.Restore(nil, typed); !errors.Is(err, ErrInvalid) {
		t.Fatal("a typed nil recorder", err)
	}
	if err := f.r.Restore(nil, &tape{}); err != nil {
		t.Fatal(err)
	}
	if err := f.r.Restore(nil, &tape{}); !errors.Is(err, ErrConflict) {
		t.Fatal("a second restore", err)
	}
	broken, _, err := restoredFrom(t, []Op{{Kind: "unknown", At: day("2026-11-20"), Workspace: "ws", Actor: "maker"}}, 5)
	if !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
	if err = broken.Restore(nil, &tape{}); !errors.Is(err, ErrConflict) {
		t.Fatal("a restore after a failed restore", err)
	}
	g := newV2(t)
	g.propose(t, "live", g.draft("family", nil))
	if err := g.r.Restore(nil, &tape{}); !errors.Is(err, ErrConflict) {
		t.Fatal("a restore after a live write", err)
	}
	h := newV2(t)
	if _, err := h.r.Records("ws"); err != nil {
		t.Fatal(err)
	}
	h.r.Resolve(h.spec.Scope, "none", strings.Repeat("a", 64), "consumer", day("2027-01-01"), day("2027-02-01"))
	if err := h.r.Restore(nil, &tape{}); err != nil {
		t.Fatal("a read before the restore", err)
	}
}

func TestEveryWriteJournalsBeforeItChanges(t *testing.T) {
	f, recorder := journaled(t)
	everyKind(t, f)
	before := dump(t, f.r)
	recorder.err = ErrNotRecorded
	f.tick()
	f.spec.Scope.Contract = "contract-9"
	d := f.draft("late", nil)
	stamp(&d)
	_, err := f.r.ProposeDraft("late", "maker", "Synthetic", d)
	want(t, err, ErrNotRecorded, "a refused draft")
	legacy := f.spec
	legacy.Policy.ID = "legacy-2"
	_, err = f.r.Propose("late-legacy", "maker", "Synthetic", legacy)
	want(t, err, ErrNotRecorded, "a refused proposal")
	b1, _ := f.r.Record("ws", "b1")
	_, err = f.r.Revoke("ws", "b1", b1.Digest, "revoker", "Stop")
	want(t, err, ErrNotRecorded, "a refused revocation")
	run := Run{ID: "run-2", Closed: true, Effective: true, Provider: "azure", Account: "acct-1", SourceVersion: "v1", MappingRevision: "m1", From: day("2027-02-01"), To: day("2027-03-01")}
	_, err = f.r.RecordLink(b1.Proposal.Spec.Scope, "consumer", run, false)
	want(t, err, ErrNotRecorded, "a refused link")
	if dump(t, f.r) != before || f.r.Failed() {
		t.Fatal("a refused record changed the registry")
	}
	recorder.err = nil
	pending := f.propose(t, "pending", d)
	recorder.err = ErrNotRecorded
	_, err = f.r.Approve("ws", "pending", pending.Digest, "checker", "Independent review")
	want(t, err, ErrNotRecorded, "a refused approval")
	if record, _ := f.r.Record("ws", "pending"); record.State != Pending {
		t.Fatal(record.State)
	}
	recorder.err = errors.New("disk full")
	_, err = f.r.Approve("ws", "pending", pending.Digest, "checker", "Independent review")
	want(t, err, ErrJournal, "a failed recorder")
	if record, _ := f.r.Record("ws", "pending"); record.State != Pending || !f.r.Failed() {
		t.Fatal("a failed record changed the registry")
	}
	recorder.err = nil
	_, err = f.r.RecordLink(b1.Proposal.Spec.Scope, "consumer", run, false)
	want(t, err, ErrJournal, "a write after the recorder failed")
	again, _, err := restoredFrom(t, recorder.ops, 40)
	if err != nil {
		t.Fatal(err)
	}
	live := dump(t, f.r)
	if dump(t, again) != live {
		t.Fatal("the journal and the registry differ after refusals")
	}
}

func TestDecodeOpIsStrict(t *testing.T) {
	for _, body := range []string{``, `{`, `[]`, `{"kind":"approve","extra":1}`, `{"kind":"approve"} {"kind":"approve"}`,
		`{"kind":"propose","spec":{"Mode":"synthetic","Unknown":1}}`, `{"kind":"draft","draft":{"Kind":"policy","Guards":{"Extra":1}}}`, `{"kind":"link","run":{"ID":"r","Other":1}}`} {
		if _, err := DecodeOp([]byte(body)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%q: %v", body, err)
		}
	}
}
