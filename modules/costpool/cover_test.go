package costpool

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

type stated map[string][]string

func (s stated) Hosts(workspaceID, source string, from, to time.Time) ([]string, bool) {
	hosts, known := s[workspaceID+"/"+source]
	return slices.Clone(hosts), known
}

func pooled(spec Spec, pool string, covers ...Cover) Spec {
	spec.Pool, spec.Covers = pool, covers
	return spec
}

func source(id string, excluding ...string) Cover {
	return Cover{Kind: VCenterSource, Source: id, Excluding: excluding}
}

func host(source, id string, excluding ...string) Cover {
	return Cover{Kind: HostCover, Source: source, ID: id, Excluding: excluding}
}

func claimed(id, amount, target string) Component {
	made := power(id, amount, Estimated, 10)
	made.Power.Source, made.Target = "claim:hk-"+id, target
	return made
}

func (h *harness) powerVersion(spec Spec) {
	h.t.Helper()
	if _, err := h.r.Open(spec, "operator-1"); err != nil {
		h.t.Fatalf("open %s/%d: %v", spec.Pool, spec.Version, err)
	}
	if _, err := h.r.PutComponent("ws1", spec.Pool, spec.Version, power("p1", "100", Estimated, int(spec.PeriodStart.Month())), "operator-1"); err != nil {
		h.t.Fatal(err)
	}
}

func TestAPowerComponentNeedsACover(t *testing.T) {
	h := newHarness(t, nil)
	h.open(header(1, 10, 0))
	h.put(1, power("p1", "1000", Estimated, 10))
	h.basis(1, shares("60", "20", "20"))
	before := h.r.dump()
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 1, approved)), ErrPowerScopeMissing, "no cover")
	h.unchanged(before, "a refusal")
	if got := h.view(1).Blockers; got == nil || !got.PowerScopeMissing || got.Uncited {
		t.Fatal("still a draft")
	}
	h.open(covered(header(2, 11, 0)))
	h.put(2, cost("fee", Facility, "100"))
	h.basis(2, shares("60", "20", "20"))
	h.record(2)
	h.open(covered(header(3, 10, 0)))
	h.put(3, power("p1", "1000", Estimated, 10))
	h.basis(3, shares("60", "20", "20"))
	h.record(3)
	if view := h.view(3); len(view.Spec.Covers) != 1 || view.Spec.Covers[0].Kind != VCenterSource || view.Spec.Covers[0].Source != "vc-1" {
		t.Fatalf("%+v", view.Spec.Covers)
	}
}

func TestCoversOfAnotherPool(t *testing.T) {
	h := newHarness(t, nil)
	h.r.UseInventory(stated{"ws1/vc-1": {"h1", "h2", "h3"}, "ws1/vc-9": {"a", "b"}})
	h.powerVersion(pooled(header(1, 10, 0), "dc-1", source("vc-1", "h3")))
	before := h.r.dump()
	for name, cover := range map[string]Cover{
		"the same source":                source("vc-1"),
		"a host the source excludes":     host("vc-1", "h3", "h1", "h2"),
		"a host of the source":           host("vc-1", "h1", "h2", "h3"),
		"a source with other exclusions": source("vc-1", "h1"),
	} {
		wantErr(t, second(h.r.Open(pooled(header(1, 10, 0), "dc-2", cover), "operator-1")), ErrCoverInOtherPool, name)
	}
	h.unchanged(before, "refused covers")
	if _, err := h.r.Open(pooled(header(1, 9, 0), "dc-2", source("vc-2"), source("vc-1")), "operator-1"); err != nil {
		t.Fatalf("an earlier month: %v", err)
	}
	for name, spec := range map[string]Spec{
		"another month":                 pooled(header(2, 11, 0), "dc-2", source("vc-1")),
		"another source":                pooled(header(3, 10, 0), "dc-2", source("vc-2")),
		"a HawkEye source of that name": pooled(header(4, 10, 0), "dc-2", Cover{Kind: HawkEyeSource, Source: "vc-1"}),
		"the same pool":                 pooled(header(5, 10, 0), "dc-1", source("vc-1")),
	} {
		if _, err := h.r.Open(spec, "operator-1"); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	wantErr(t, second(h.r.Open(pooled(header(6, 10, 0), "dc-3", Cover{Kind: HawkEyeSource, Source: "vc-1"}), "operator-1")), ErrCoverInOtherPool, "a HawkEye source twice")
	h.powerVersion(pooled(header(2, 12, 0), "dc-1", host("vc-9", "a", "b")))
	if _, err := h.r.Open(pooled(header(7, 12, 0), "dc-2", host("vc-9", "b", "a")), "operator-1"); err != nil {
		t.Fatalf("two hosts of one source in two pools: %v", err)
	}
	wantErr(t, second(h.r.Open(pooled(header(8, 12, 0), "dc-3", host("vc-9", "a", "b")), "operator-1")), ErrCoverInOtherPool, "the same host")
	if err := h.r.Withdraw("ws1", "dc-1", 1, ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Open(pooled(header(8, 10, 0), "dc-3", source("vc-1")), "operator-1"); err == nil {
		t.Fatal("dc-1/1 is withdrawn but dc-1/5 still covers vc-1 in October")
	}
	if err := h.r.Withdraw("ws1", "dc-1", 5, ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.Withdraw("ws1", "dc-2", 1, ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.Open(pooled(header(8, 10, 0), "dc-3", source("vc-1")), "operator-1"); err != nil {
		t.Fatalf("after withdrawal: %v", err)
	}
}

func TestCoveredIsExactInTimeAndHosts(t *testing.T) {
	h := newHarness(t, nil)
	h.r.UseInventory(stated{"ws1/vc-2": {"h1", "h2", "h3"}})
	from, to := month(10)
	h.powerVersion(pooled(header(1, 10, 0), "dc-1", source("vc-1", "x1")))
	h.powerVersion(pooled(header(1, 10, 0), "dc-2", host("vc-2", "h1", "h2", "h3")))
	if _, err := h.r.Open(pooled(header(1, 10, 0), "dc-3", Cover{Kind: HawkEyeSource, Source: "hk-1"}), "operator-1"); err != nil {
		t.Fatal(err)
	}
	ask := func(source, name string, a, b time.Time) string {
		t.Helper()
		got, err := h.r.Covered("ws1", source, name, a, b)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, c := range []struct {
		source, host string
		a, b         time.Time
		want         string
	}{
		{"vc-1", "any", from, to, Covered},
		{"vc-1", "any", to.Add(-time.Second), to, Covered},
		{"vc-1", "any", from, from.Add(time.Second), Covered},
		{"vc-1", "any", to, to.Add(time.Second), NotCovered},
		{"vc-1", "any", from.Add(-time.Second), from, NotCovered},
		{"vc-1", "any", from.Add(-day), from.Add(time.Second), Covered},
		{"vc-1", "x1", from, to, NotCovered},
		{"vc-1", "", from, to, Covered},
		{"vc-2", "h1", from, to, Covered},
		{"vc-2", "h2", from, to, NotCovered},
		{"vc-2", "h9", from, to, Covered},
		{"vc-2", "", from, to, Covered},
		{"vc-3", "h1", from, to, NotCovered},
		{"hk-1", "", from, to, NotCovered},
	} {
		if got := ask(c.source, c.host, c.a, c.b); got != c.want {
			t.Errorf("%s/%s %v-%v: %s", c.source, c.host, c.a, c.b, got)
		}
	}
	h.put(1, cost("lic", Licence, "1"))
	if _, err := h.r.PutComponent("ws1", "dc-3", 1, power("p1", "1", Estimated, 10), "operator-1"); err != nil {
		t.Fatal(err)
	}
	if got := ask("hk-1", "", from, to); got != Covered {
		t.Fatal("a power-bearing HawkEye cover")
	}
	if err := h.r.Withdraw("ws1", "dc-1", 1, ByOperator, "operator-1"); err != nil {
		t.Fatal(err)
	}
	if got := ask("vc-1", "any", from, to); got != NotCovered {
		t.Fatal("a withdrawn version covers nothing")
	}
	for _, c := range []struct{ ws, source, host string }{{"", "vc-1", ""}, {"ws1", "", ""}, {"ws1", "vc 1", ""}, {"ws1", "vc-1", "h 1"}} {
		wantErr(t, second(h.r.Covered(c.ws, c.source, c.host, from, to)), ErrInvalid, "covered form")
	}
	wantErr(t, second(h.r.Covered("ws1", "vc-1", "", to, from)), ErrInvalid, "backwards")
	wantErr(t, second(h.r.Covered("ws1", "vc-1", "", from.Add(time.Millisecond), to)), ErrInvalid, "a fraction")
	if got, _ := h.r.Covered("ws1", "vc-1", "", from.In(time.FixedZone("k", 9*3600)), to); got != NotCovered {
		t.Fatal("zone")
	}
}

func TestAHostCoverMustExcludeEveryOtherHost(t *testing.T) {
	h := newHarness(t, nil)
	spec := pooled(header(1, 10, 0), "dc-1", host("vc-1", "h1", "h2"))
	wantErr(t, second(h.r.Open(spec, "operator-1")), ErrCoverIncomplete, "no inventory port")
	inventory := stated{"ws1/vc-1": {"h1", "h2", "h3"}}
	h.r.UseInventory(inventory)
	wantErr(t, second(h.r.Open(spec, "operator-1")), ErrCoverIncomplete, "h3 neither listed nor excluded")
	wantErr(t, second(h.r.Open(pooled(header(1, 10, 0), "dc-1", host("vc-2", "h1")), "operator-1")), ErrCoverIncomplete, "an unknown inventory")
	if _, err := h.r.Open(pooled(header(1, 10, 0), "dc-1", host("vc-1", "h1", "h2", "h3", "gone")), "operator-1"); err != nil {
		t.Fatalf("a complete list: %v", err)
	}
	h.put(1, power("p1", "1000", Estimated, 10))
	h.basis(1, shares("60", "20", "20"))
	inventory["ws1/vc-1"] = []string{"h1", "h2", "h3", "h4"}
	before := h.r.dump()
	wantErr(t, second(h.r.RecordApproval("ws1", "dc-1", 1, approved)), ErrCoverIncomplete, "a host appeared before the record")
	h.unchanged(before, "a refusal")
	inventory["ws1/vc-1"] = []string{"h1", "h2"}
	h.record(1)
	if got, _ := h.r.Covered("ws1", "vc-1", "h4", time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)); got != Covered {
		t.Fatal("a host cover covers a host it does not exclude")
	}
	many := newHarness(t, nil)
	many.r.UseInventory(stated{"ws1/vc-1": {"a", "b", "c", "d", "e", "f", "g", "h", "i"}})
	wantErr(t, second(many.r.Open(pooled(header(1, 10, 0), "dc-1", host("vc-1", "a", "b", "c", "d", "e", "f", "g", "h", "i")), "operator-1")), ErrLimit, "an exclusion list over the bound")
	wantErr(t, second(many.r.Open(pooled(header(1, 10, 0), "dc-1", source("vc-2", "a", "b", "c", "d", "e", "f", "g", "h", "i")), "operator-1")), ErrLimit, "a source exclusion list over the bound")
	if _, err := many.r.Open(pooled(header(2, 11, 0), "dc-1", source("vc-2", "a", "b", "c", "d", "e", "f", "g", "h")), "operator-1"); err != nil {
		t.Fatalf("an exclusion list at the bound: %v", err)
	}
	wantErr(t, second(many.r.Open(pooled(header(1, 10, 0), "dc-1", host("vc-1", "a", "b")), "operator-1")), ErrLimit, "an inventory over the bound")
	for name, port := range map[string]Inventory{"no port": nil, "a nil map": stated(nil), "a nil pointer": (*pointerInventory)(nil)} {
		wantErr(t, newHarness(t, nil).r.UseInventory(port), ErrInvalid, name)
	}
	wantErr(t, many.r.UseInventory(stated{}), ErrConflict, "a second port")
	if _, err := many.r.Open(pooled(header(3, 10, 0), "dc-1", host("vc-1", "a", "b", "c", "d", "e", "f", "g", "h")), "operator-1"); !errors.Is(err, ErrLimit) {
		t.Fatalf("the first port stays: %v", err)
	}
}

func TestCoverForms(t *testing.T) {
	h := newHarness(t, func(l *Limits) { l.Covers = 5 })
	h.r.UseInventory(stated{"ws1/vc-1": {"h1", "h2"}})
	for name, covers := range map[string][]Cover{
		"a kind":                  {{Kind: "rack", Source: "vc-1"}},
		"no source":               {{Kind: VCenterSource}},
		"a source form":           {source("vc 1")},
		"a host without its id":   {{Kind: HostCover, Source: "vc-1"}},
		"a source with an id":     {{Kind: VCenterSource, Source: "vc-1", ID: "h1"}},
		"a HawkEye with an id":    {{Kind: HawkEyeSource, Source: "hk", ID: "h1"}},
		"a HawkEye exclusion":     {{Kind: HawkEyeSource, Source: "hk", Excluding: []string{"h1"}}},
		"an exclusion form":       {source("vc-1", "h 1")},
		"an exclusion twice":      {source("vc-1", "h1", "h1")},
		"a host excluding itself": {host("vc-1", "h1", "h1", "h2")},
		"a host form":             {host("vc-1", "h 1", "h2")},
		"a cover twice":           {source("vc-2"), source("vc-2", "h1")},
	} {
		wantErr(t, second(h.r.Open(pooled(header(1, 10, 0), "dc-1", covers...), "operator-1")), ErrInvalid, name)
	}
	wantErr(t, second(h.r.Open(pooled(header(1, 10, 0), "dc-1", source("a"), source("b"), source("c"), source("d"), source("e"), source("f")), "operator-1")), ErrLimit, "covers over the bound")
	spec := pooled(header(1, 10, 0), "dc-1", source("vc-3", "z", "y"), source("vc-2"), host("vc-1", "h2", "h1"), host("vc-1", "h1", "h2"), Cover{Kind: HawkEyeSource, Source: "hk"})
	h.open(spec)
	spec.Covers = []Cover{spec.Covers[4], spec.Covers[3], spec.Covers[2], spec.Covers[1], source("vc-3", "y", "z")}
	h.open(spec)
	for name, covers := range map[string][]Cover{"fewer": spec.Covers[:4], "other exclusions": {spec.Covers[0], spec.Covers[1], spec.Covers[2], spec.Covers[3], source("vc-3", "y")},
		"the same count of other exclusions": {spec.Covers[0], spec.Covers[1], spec.Covers[2], spec.Covers[3], source("vc-3", "y", "w")}, "none": nil} {
		wantErr(t, second(h.r.Open(pooled(header(1, 10, 0), "dc-1", covers...), "operator-1")), ErrConflict, name)
	}
	view := h.view(1)
	got := []string{}
	for _, cover := range view.Spec.Covers {
		got = append(got, string(cover.Kind)+"/"+cover.Source+"/"+cover.ID+fmt.Sprint(cover.Excluding))
	}
	if fmt.Sprint(got) != "[hawkeye_source/hk/[] host/vc-1/h1[h2] host/vc-1/h2[h1] vcenter_source/vc-2/[] vcenter_source/vc-3/[y z]]" {
		t.Fatalf("sorted: %v", got)
	}
	view.Spec.Covers[4].Excluding[0] = "changed"
	if again := h.view(1); again.Spec.Covers[4].Excluding[0] != "y" {
		t.Fatal("a view shares the covers")
	}
	plain := newHarness(t, nil)
	plain.open(header(1, 10, 0))
	if plain.r.find("ws1", "dc-1", 1).print != join("KRW", "2026-10-01T00:00:00Z", "2026-11-01T00:00:00Z", "owner-1", "1", "0") {
		t.Fatal("a version without covers keeps its print")
	}
}

func TestCitedGrades(t *testing.T) {
	h := newHarness(t, nil)
	h.open(covered(header(1, 10, 0)))
	from, to := month(10)
	for source, want := range map[string]error{"meter-1": ErrGradeUncited, "claim:": ErrInvalid, "document:": ErrGradeUncited, "claims:x": ErrGradeUncited, "document:doc 1": ErrInvalid} {
		made := Component{ID: "p", Kind: PowerCost, Amount: "1", Evidence: "doc", Power: &Power{Grade: Measured, Source: source, PUE: "1.2", From: from, To: to}}
		wantErr(t, second(h.r.PutComponent("ws1", "dc-1", 1, made, "operator-1")), want, source)
	}
	if !errors.Is(ErrGradeUncited, ErrInvalid) {
		t.Fatal("grade_uncited is a refusal of the form")
	}
	h.put(1, change(power("p1", "1", Measured, 10), func(c *Component) { c.Power.Source = "document:doc-7" }))
	h.put(1, change(power("p2", "1", Estimated, 10), func(c *Component) { c.Power.Source = "meter-7" }))
	h.put(1, change(power("p3", "1", GradeNotKnown, 10), func(c *Component) { c.Power.Source, c.Power.PUE = "", "" }))
}

func TestDirectComponents(t *testing.T) {
	h := newHarness(t, nil)
	h.open(covered(header(1, 10, 0)))
	h.put(1, cost("fee", Facility, "1100000"), claimed("p1", "100000", "t1"))
	h.basis(1, shares("60", "20", "20"))
	h.record(1)
	if got := h.shares(1); got != "t1=760000(organization/60) t2=220000(organization/20) t3=220000(msp/20)" {
		t.Fatal(got)
	}
	page, _ := h.r.Shares("ws1", "dc-1", 1, "", 4)
	if page[0].Direct != "100000" || page[1].Direct != "" {
		t.Fatalf("%+v", page)
	}
	if got := flat(h.view(1).Figures); got != "total=1200000 assets=0 included=0/0 prices=0/0 pool=1200000 rounding=0 residual=t3/0 bearer/msp=220000 bearer/organization=980000 grade/estimated=100000 kind/facility=1100000 kind/power=100000" {
		t.Fatal(got)
	}
	tenths := newHarness(t, nil)
	tenths.open(covered(header(1, 10, 0)))
	tenths.put(1, cost("fee", Facility, "100"), claimed("p1", "10.5", "t1"))
	tenths.basis(1, shares("60", "20", "20"))
	wantErr(t, second(tenths.r.RecordApproval("ws1", "dc-1", 1, approved)), ErrRejected, "a direct amount not a multiple of the quantum")
	other := newHarness(t, nil)
	other.open(covered(header(1, 10, 0)))
	other.put(1, cost("fee", Facility, "100"), claimed("p1", "10", "t3"))
	other.basis(1, shares("60", "20", "20"))
	wantErr(t, second(other.r.RecordApproval("ws1", "dc-1", 1, approved)), ErrRejected, "a direct target borne by msp")
	missing := newHarness(t, nil)
	missing.open(covered(header(1, 10, 0)))
	missing.put(1, cost("fee", Facility, "100"), claimed("p1", "10", "t9"))
	missing.basis(1, shares("60", "20", "20"))
	wantErr(t, second(missing.r.RecordApproval("ws1", "dc-1", 1, approved)), ErrRejected, "a direct target outside the basis")
	two := newHarness(t, nil)
	two.open(covered(header(1, 10, 0)))
	two.put(1, cost("fee", Facility, "7"), claimed("p1", "10", "t1"), claimed("p2", "5", "t1"), claimed("p3", "3", "t2"))
	two.basis(1, shares("1", "1", "1"))
	two.record(1)
	if got := two.shares(1); got != "t1=17(organization/1) t2=5(organization/1) t3=3(msp/1)" {
		t.Fatal(got)
	}
	for name, made := range map[string]Component{
		"a claim without a target": claimed("p9", "1", ""),
		"a target without a claim": change(power("p9", "1", Estimated, 10), func(c *Component) { c.Target = "t1" }),
		"a target on a cost":       change(cost("p9", Licence, "1"), func(c *Component) { c.Target = "t1" }),
		"a target form":            claimed("p9", "1", "t 1"),
		"an included direct cost":  change(claimed("p9", "1", "t1"), func(c *Component) { c.IncludedIn = "fee" }),
	} {
		wantErr(t, second(two.r.PutComponent("ws1", "dc-1", 1, made, "operator-1")), ErrInvalid, name)
	}
	prints := newHarness(t, nil)
	prints.open(covered(header(1, 10, 0)))
	prints.put(1, claimed("p1", "1", "t1"))
	wantErr(t, second(prints.r.PutComponent("ws1", "dc-1", 1, claimed("p1", "1", "t2"), "operator-1")), ErrConflict, "another target")
}

func TestPowerUsageEffectivenessIsShownNeverMultiplied(t *testing.T) {
	var results []string
	for _, ratio := range []string{"1", "1.4", "3.25"} {
		h := newHarness(t, nil)
		h.open(covered(header(1, 10, 0)))
		h.put(1, change(power("p1", "1000", Estimated, 10), func(c *Component) { c.Power.PUE = ratio }))
		h.basis(1, shares("60", "20", "20"))
		h.record(1)
		results = append(results, h.shares(1)+flat(h.view(1).Figures))
		page, _ := h.r.Components("ws1", "dc-1", 1, "", 4)
		if page[0].Power.PUE != ratio {
			t.Fatal("the PUE is shown as stated")
		}
	}
	if results[0] != results[1] || results[1] != results[2] {
		t.Fatalf("%v", results)
	}
}

type pointerInventory struct{}

func (*pointerInventory) Hosts(string, string, time.Time, time.Time) ([]string, bool) {
	return nil, true
}

func TestAHostCoverCoversHostsTheInventoryDidNotName(t *testing.T) {
	h := newHarness(t, nil)
	h.r.UseInventory(stated{"ws1/vc-1": {"h1", "h2"}})
	h.powerVersion(pooled(header(1, 10, 0), "dc-1", host("vc-1", "h1", "h2")))
	from, to := month(10)
	for name, want := range map[string]string{"h1": Covered, "h2": NotCovered, "h3": Covered} {
		if got, err := h.r.Covered("ws1", "vc-1", name, from, to); err != nil || got != want {
			t.Errorf("%s: %s %v", name, got, err)
		}
	}
}

func TestEveryQuantumIsAPowerOfTen(t *testing.T) {
	accepted := 0
	for _, text := range []string{"1", "0.1", "0.01", "0.001", "0.0001", "0.00001", "10", "2", "0.5", "0.2", "0.25", "0.10", "1.0", "01", "0.05", "100", "", "0"} {
		if !validQuantum(text) {
			continue
		}
		accepted++
		power := text == "1" || strings.HasPrefix(text, "0.") && strings.TrimLeft(text[2:], "0") == "1" && strings.HasSuffix(text, "1")
		if !power {
			t.Errorf("quantum %s is not 10^-k; approve.go:158 judges multiples of the quantum by scale and needs a multiple check", text)
		}
	}
	if accepted != 5 {
		t.Fatalf("accepted %d", accepted)
	}
}
