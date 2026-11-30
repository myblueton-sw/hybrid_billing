package connectors

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"
)

var (
	september = time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	november  = time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	december  = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
)

func overlapBench(t testing.TB, config Config) bench {
	t.Helper()
	now := start
	registry, err := NewRegistry(Limits{Capabilities: 12, Collections: 400, Parts: 6, Pages: 6, MaxBytes: 1 << 40, MaxRows: 1 << 30, MaxWait: time.Hour},
		func() time.Time { return now }, configured(t, config))
	if err != nil {
		t.Fatal(err)
	}
	b := bench{t: t, r: registry, now: &now}
	b.bindAll()
	b.ok("declare", second(registry.Declare(verified(FetchCosts, ProviderOriginal))))
	parent := awsBinding()
	parent.Connection, parent.Scopes = "conn-parent", []string{"parent"}
	parent.Members = []Member{{Scope: "member-a", From: september, To: december}, {Scope: "member-b", From: october, To: november}}
	b.ok("bind the parent", second(registry.Bind("w1", parent)))
	member := awsBinding()
	member.Connection, member.SourceAccount, member.Scopes = "conn-member", "acct-m", []string{"member-a", "member-b", "parent"}
	b.ok("bind the member exports", second(registry.Bind("w1", member)))
	return b
}

func overlapSpec(id, connection, scope string, from, to time.Time) Spec {
	spec := files(id, 1)
	spec.Connection, spec.ScopeID, spec.PeriodStart, spec.PeriodEnd = connection, scope, from, to
	return spec
}

func (b bench) effective(spec Spec) EffectiveView {
	b.t.Helper()
	view, err := b.r.Effective(b.about(spec))
	if err != nil {
		b.t.Fatalf("effective %s: %v", spec.ID, err)
	}
	return view
}

func allowing() Config {
	return Config{AllowVerified: true, Validity: 90 * 24 * time.Hour, SubjectKey: KeySource, ValidateAttempts: 3}
}

func TestAParentCoversItsMembersWithinTheirMembership(t *testing.T) {
	b := overlapBench(t, allowing())
	parent := overlapSpec("parent-oct", "conn-parent", "parent", october, november)
	member := overlapSpec("member-a-oct", "conn-member", "member-a", october, november)
	b.completed(parent)
	b.completed(member)
	got := b.effective(member)
	if !got.Covered || got.CoveredBy != "parent-oct" || got.Countable || len(got.Overlapping) != 0 {
		t.Errorf("the member under its parent: %+v", got)
	}
	if view := b.effective(parent); !view.Countable || view.Covered || len(view.Overlapping) != 0 {
		t.Errorf("the parent: %+v", view)
	}
	attribution, err := b.r.Attribution(b.about(member))
	if err != nil || attribution.Parent != "parent-oct" || attribution.Member != "member-a" || !attribution.From.Equal(september) || !attribution.To.Equal(december) ||
		len(attribution.Parts) != 1 || attribution.ParentSubject != b.about(parent) {
		t.Errorf("the attribution: %+v %v", attribution, err)
	}
	again := overlapSpec("member-a-oct-2", "conn-member", "member-a", october, november)
	b.completed(again)
	refused(t, "an adoption of a covered member", b.r.Adopt("w1", "member-a-oct-2", b.effective(member).Pointer), ReasonCovered)
	outside := overlapSpec("member-b-sep", "conn-member", "member-b", september, october)
	b.completed(outside)
	if view := b.effective(outside); view.Covered || !view.Countable {
		t.Errorf("a member export before its membership: %+v", view)
	}
	if _, err := b.r.Attribution(b.about(outside)); !errors.Is(err, ErrNotFound) {
		t.Errorf("an attribution with no covering parent: %v", err)
	}
	b.no("an attribution of a malformed subject", second(b.r.Attribution(Subject{})), ErrInvalid)
	b.ok("retire the parent", b.r.Retire("w1", "parent-oct", RetireByOperator))
	if view := b.effective(member); view.Covered || !view.Countable {
		t.Errorf("the member after its parent was retired: %+v", view)
	}
}

func TestOtherOverlapNeverCounts(t *testing.T) {
	for _, c := range []struct {
		name  string
		one   Spec
		other Spec
	}{
		{"a containing period", overlapSpec("a", "conn-parent", "parent", october, november), overlapSpec("b", "conn-parent", "parent", october, december)},
		{"a partial period", overlapSpec("a", "conn-parent", "parent", october, november), overlapSpec("b", "conn-parent", "parent", october.AddDate(0, 0, 14), november.AddDate(0, 0, 14))},
		{"two source accounts claiming one scope", overlapSpec("a", "conn-parent", "parent", october, november), overlapSpec("b", "conn-member", "parent", october, november)},
		{"a member export over a longer period", overlapSpec("a", "conn-parent", "parent", october, november), overlapSpec("b", "conn-member", "member-a", october, december)},
		{"a member export partly in its membership", overlapSpec("a", "conn-parent", "parent", october, december), overlapSpec("b", "conn-member", "member-b", october, december)},
	} {
		b := overlapBench(t, allowing())
		b.completed(c.one)
		b.completed(c.other)
		one, other := b.effective(c.one), b.effective(c.other)
		if one.Countable || other.Countable || strings.Join(one.Overlapping, ",") != "b" || strings.Join(other.Overlapping, ",") != "a" || one.Covered || other.Covered {
			t.Errorf("%s: %+v / %+v", c.name, one, other)
		}
		b.ok("retire one side", b.r.Retire("w1", "b", RetireByOperator))
		if view := b.effective(c.one); !view.Countable || len(view.Overlapping) != 0 {
			t.Errorf("%s after a retirement: %+v", c.name, view)
		}
	}
	b := overlapBench(t, allowing())
	b.completed(overlapSpec("sep", "conn-parent", "parent", september, october))
	b.completed(overlapSpec("oct", "conn-parent", "parent", october, november))
	if sep, oct := b.effective(overlapSpec("sep", "conn-parent", "parent", september, october)), b.effective(overlapSpec("oct", "conn-parent", "parent", october, november)); !sep.Countable || !oct.Countable {
		t.Errorf("adjacent months overlap: %+v %+v", sep, oct)
	}
	invoices := overlapSpec("inv", "conn-parent", "parent", october, november)
	invoices.Operation = FetchInvoices
	b.ok("declare invoices", second(b.r.Declare(verified(FetchInvoices, ProviderOriginal))))
	b.completed(invoices)
	if view := b.effective(invoices); !view.Countable {
		t.Errorf("invoices of the same scope are another subject: %+v", view)
	}
	forma := overlapSpec("forma", "conn-parent", "parent", october, november)
	forma.Kind = ProForma
	b.ok("declare pro forma", second(b.r.Declare(verified(FetchCosts, ProForma))))
	b.completed(forma)
	if view := b.effective(forma); !view.Countable || len(view.Overlapping) != 0 {
		t.Errorf("a pro forma of the same scope is another kind: %+v", view)
	}
}

func TestStaleAndWithdrawnCountOnlyWhenTheSettingsAllow(t *testing.T) {
	for _, c := range []struct {
		stale, withdrawn bool
	}{{false, false}, {true, false}, {false, true}, {true, true}} {
		config := allowing()
		config.CountStale, config.CountWithdrawn = c.stale, c.withdrawn
		b := overlapBench(t, config)
		spec := overlapSpec("a", "conn-parent", "parent", october, november)
		b.completed(spec)
		b.ok("a newer revision", b.r.Start(overlapSpec("b", "conn-parent", "parent", october, november)))
		b.ok("source changed", b.r.SourceChanged("w1", "b", 2))
		if view := b.effective(spec); !view.Stale || view.Countable != c.stale {
			t.Errorf("%+v stale: %+v", c, view)
		}
		renewed := verified(FetchCosts, ProviderOriginal)
		renewed.Evidence.Reference = "evidence-2"
		b.ok("a renewed capability", second(b.r.Declare(renewed)))
		if view := b.effective(spec); view.Countable != (c.stale && c.withdrawn) {
			t.Errorf("%+v withdrawn by a new revision: %+v", c, view)
		}
	}
}

func TestNothingCountsWithoutVerificationEvenWhenTheSettingsAllow(t *testing.T) {
	config := simulating
	config.CountStale, config.CountWithdrawn = true, true
	b := openWith(t, config)
	b.ok("simulated", second(b.r.Declare(simulated(FetchCosts, ProviderOriginal))))
	b.completed(synthetic("s", "w1"))
	if view := b.effective(synthetic("s", "w1")); view.Countable {
		t.Errorf("a synthetic collection counts: %+v", view)
	}
	b.no("a provider collection without verification", b.r.Start(files("p", 1)), ErrRejected)
}

func TestARecordedSettingThatAllowsVerificationIsRefusedWithoutIt(t *testing.T) {
	j := openJournaled(t, testLimits)
	j.completed(files("a", 1))
	config := j.config
	config.AllowVerified = false
	registry, _ := NewRegistry(j.limits, time.Now, config)
	if err := registry.Restore(j.tape.ops, nil); !errors.Is(err, ErrJournal) {
		t.Errorf("a journal that recorded AllowVerified replayed without it: %v", err)
	}
}

func TestNoDoubleCountUnderParentMemberAndPeriodOverlap(t *testing.T) {
	random := rand.New(rand.NewSource(1859))
	periods := [][2]time.Time{{september, october}, {october, november}, {november, december}, {september, november}, {october.AddDate(0, 0, 14), november.AddDate(0, 0, 14)}}
	memberships := map[string][2]time.Time{"member-a": {september, december}, "member-b": {october, november}}
	reached := map[string]int{}
	for round := 0; round < 120; round++ {
		config := allowing()
		config.CountStale, config.CountWithdrawn = random.Intn(2) == 0, random.Intn(2) == 0
		b := overlapBench(t, config)
		specs := []Spec{}
		for step := 0; step < 30; step++ {
			switch choice := random.Intn(10); {
			case choice < 6:
				connection := []string{"conn-parent", "conn-member"}[random.Intn(2)]
				scope := []string{"parent", "member-a", "member-b"}[random.Intn(3)]
				period := periods[random.Intn(len(periods))]
				spec := overlapSpec(fmt.Sprintf("c%d", step), connection, scope, period[0], period[1])
				spec.Revision = uint64(1 + random.Intn(2))
				if b.r.Start(spec) != nil {
					continue
				}
				b.r.DeclareManifest("w1", spec.ID, SourceListed, parts(1))
				b.r.ReceivePart("w1", spec.ID, parts(1)[0])
				if _, err := b.r.Complete("w1", spec.ID); err == nil {
					specs = append(specs, spec)
					reached["completed"]++
				}
			case choice < 8 && len(specs) > 0:
				spec := specs[random.Intn(len(specs))]
				view, err := b.r.Effective(b.about(spec))
				if err == nil && b.r.Adopt("w1", spec.ID, view.Pointer) == nil {
					reached["adopted"]++
				}
			case choice < 9 && len(specs) > 0:
				if b.r.Retire("w1", specs[random.Intn(len(specs))].ID, RetireConflict) == nil {
					reached["retired"]++
				}
			default:
				renewed := verified(FetchCosts, ProviderOriginal)
				renewed.Evidence.Reference = fmt.Sprintf("evidence-%d", random.Intn(3))
				b.r.Declare(renewed)
			}
			counted := []Subject{}
			parents := map[Subject]bool{}
			seen := map[Subject]bool{}
			for _, spec := range specs {
				about := b.about(spec)
				if seen[about] {
					continue
				}
				seen[about] = true
				view, _ := b.r.Effective(about)
				if !view.Countable {
					continue
				}
				if view.Mode != ModeProvider || view.Collection.State != Completed || view.Present.Answer != Allowed && !config.CountWithdrawn {
					t.Fatalf("round %d step %d: %+v counts", round, step, view)
				}
				counted = append(counted, about)
				parents[about] = view.Collection.Spec.Connection == "conn-parent" && about.ScopeID == "parent"
				reached["counted"]++
			}
			for i, a := range counted {
				for _, c := range counted[i+1:] {
					if !intersects(a, c) {
						continue
					}
					double := a.ScopeID == c.ScopeID
					for _, pair := range [][2]Subject{{a, c}, {c, a}} {
						membership, isMember := memberships[pair[1].ScopeID]
						if parents[pair[0]] && isMember && intersects(Subject{PeriodStart: membership[0], PeriodEnd: membership[1]}, pair[1]) {
							double = true
						}
					}
					if double {
						t.Fatalf("round %d step %d: %+v and %+v both count", round, step, a, c)
					}
					reached["both counted apart"]++
				}
			}
		}
	}
	for _, name := range []string{"completed", "adopted", "retired", "counted", "both counted apart"} {
		if reached[name] < 20 {
			t.Errorf("%s was reached %d times", name, reached[name])
		}
	}
	t.Logf("%v", reached)
}
