package server

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type vmOrgsKnown struct{}

func (vmOrgsKnown) Known(_, _ string) vmhistory.OrgAnswer { return vmhistory.OrgKnown }

type vmLockProbe struct {
	s       *Server
	armed   atomic.Bool
	asked   atomic.Int64
	unheld  atomic.Int64
	landed  atomic.Bool
	between atomic.Int64
	once    sync.Once
	first   func()
}

func (p *vmLockProbe) Standing(_, _ string) vmhistory.Standing {
	if !p.armed.Load() {
		return vmhistory.Effective
	}
	p.asked.Add(1)
	if p.s.domain.TryLock() {
		p.unheld.Add(1)
		p.s.domain.Unlock()
	}
	if p.landed.Load() {
		p.between.Add(1)
	}
	if p.first != nil {
		p.once.Do(p.first)
	}
	return vmhistory.Effective
}

func vmWireStatements(r *vmhistory.Registry, standing vmhistory.Collections) {
	r.Wire(vmhistory.Ports{Collections: standing, Organisations: vmOrgsKnown{}})
}

func vmOrgHost(t *testing.T, f world) *vmhistory.Registry {
	t.Helper()
	r := vmHostFacts(t, f, "on")
	vmWireStatements(r, vmEffective{})
	day := 24 * time.Hour
	f.must(r.PutAsset(SampleWorkspace, "vc-1", vmhistory.Asset{ID: "vm", Kind: vmhistory.VM, Created: vmCreated.Add(-10 * day), Revision: 1, Origins: vmFed}))
	if _, err := r.PutSpan(SampleWorkspace, "vc-1", vmhistory.Span{ID: "vm-s", Asset: "vm", From: vmCreated.Add(-day), To: vmCreated.Add(10 * day), CPUs: "2", Memory: vmhistory.Size{Value: "4", Unit: "GiB"},
		Disk: vmhistory.Size{Value: "10", Unit: "GiB"}, Organization: "cust-a", Basis: vmhistory.BasisEvent, Origins: vmFed}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutPlacement(SampleWorkspace, "vc-1", vmhistory.Placement{ID: "p-vm", VM: "vm", Host: "h", From: vmCreated.Add(-day), To: vmCreated.Add(10 * day), Basis: vmhistory.BasisEvent, Origins: vmFed}); err != nil {
		t.Fatal(err)
	}
	mapping := vmhistory.Proposal{ID: "map-p", Kind: vmhistory.ProposeOrgMap, Map: &vmhistory.OrgMap{ID: "map-a", Key: "cust-a", Organization: "org-1", From: vmCreated.Add(-10 * day)}}
	if _, err := r.Propose(SampleWorkspace, "vc-1", mapping, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveProposal(SampleWorkspace, "vc-1", "map-p", "bob", vmAnyone); err != nil {
		t.Fatal(err)
	}
	vmApproveDays(t, f, r, "h", "vm")
	vmScope(t, r)
	return r
}

func vmWireCoverage(s *Server, r *vmhistory.Registry) {
	s.energyUse.ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}, Pool: vmPoolNone{}})
}

func TestASealedStatementCitesOnlyRecordsWithTheirActiveUseAndBlocksTheirRelease(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	r := vmOrgHost(t, f)
	pending, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-1", "h", vmDayText(1), "carol")
	if !errors.Is(err, energyuse.ErrCoverage) {
		t.Fatalf("the ports are not wired yet: %v", err)
	}
	vmWireCoverage(f.s, r)
	taken, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-0", "h", vmDayText(0), "carol")
	if err != nil {
		t.Fatal(err)
	}
	check := f.s.vmUseCheck(SampleWorkspace, "vc-1")
	for name, c := range map[string]struct {
		record string
		change func(*vmhistory.Attribution)
		want   string
	}{
		"the matching use":    {"att-0", func(*vmhistory.Attribution) {}, ""},
		"another amount":      {"att-0", func(a *vmhistory.Attribution) { a.Energy = "1" }, vmhistory.EnergyStale},
		"another host":        {"att-0", func(a *vmhistory.Attribution) { a.Host = "h2" }, vmhistory.EnergyStale},
		"another end":         {"att-0", func(a *vmhistory.Attribution) { a.To = a.To.Add(time.Hour) }, vmhistory.EnergyStale},
		"a record never used": {"att-1", func(*vmhistory.Attribution) {}, vmhistory.UsePending},
	} {
		stated := taken.Attribution
		c.change(&stated)
		if got := check(c.record, stated); got != c.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	day := 24 * time.Hour
	both, err := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated, vmCreated.Add(2*day))
	if err != nil || len(both.Citations) != 1 || both.Citations[0].Record != "att-0" || len(both.Excluded) != 1 || both.Excluded[0].Reasons[0] != vmhistory.UsePending {
		t.Fatalf("a record without its use is excluded: %+v %v", both, err)
	}
	if _, err := f.s.vmStatementSeal(SampleWorkspace, "vc-1", "st-x", both, "carol"); !errors.Is(err, vmhistory.ErrUsePending) {
		t.Fatalf("the seal waits for the use: %v", err)
	}
	if _, err := f.s.vmEnergyTake(SampleWorkspace, "vc-1", "att-1", pending.Attribution, "carol"); err != nil {
		t.Fatal(err)
	}
	first, err := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated, vmCreated.Add(day))
	if err != nil || len(first.Citations) != 1 {
		t.Fatalf("%+v %v", first, err)
	}
	sealed, err := f.s.vmStatementSeal(SampleWorkspace, "vc-1", "st-1", first, "carol")
	if err != nil || sealed.Statement.Microjoules != first.Microjoules || sealed.Statement.Microjoules == "0" {
		t.Fatalf("%+v %v", sealed, err)
	}
	uses, err := f.s.energyUse.ledger.Uses(SampleWorkspace)
	if err != nil || len(uses) != 2 || uses[0].Use.Consumer.ID != "att-0" {
		t.Fatalf("%+v %v", uses, err)
	}
	for name, c := range map[string]struct {
		id       string
		entitled func(string) bool
		want     error
	}{
		"no rights callback":          {uses[0].ID, nil, energyuse.ErrRejected},
		"an actor without the right":  {uses[0].ID, func(string) bool { return false }, energyuse.ErrRejected},
		"a use cited by a sealed one": {uses[0].ID, vmAnyone, vmhistory.ErrStatementSealed},
		"an unknown use":              {"use-9", vmAnyone, energyuse.ErrNotFound},
	} {
		if _, err := f.s.vmEnergyRelease(SampleWorkspace, c.id, "dave", c.entitled); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if released, err := f.s.vmEnergyRelease(SampleWorkspace, uses[1].ID, "dave", vmAnyone); err != nil || released.State != energyuse.Released {
		t.Fatalf("an uncited use is released: %+v %v", released, err)
	}
	f.must(f.s.Close())
	g := setupWith(t, func(c *Config) { c.Data = dir })
	vmWireStatements(g.s.vmHistory.registry, vmEffective{})
	vmWireCoverage(g.s, g.s.vmHistory.registry)
	if _, err := g.s.vmEnergyRelease(SampleWorkspace, uses[0].ID, "dave", vmAnyone); !errors.Is(err, vmhistory.ErrStatementSealed) {
		t.Fatalf("after a restart: %v", err)
	}
	if held, _ := g.s.energyUse.ledger.InUse(SampleWorkspace, "vc-1", "h", vmCreated, vmCreated.Add(day)); !held {
		t.Fatal("the cited use stays active")
	}
	if _, err := g.s.vmStatementSeal(SampleWorkspace, "vc-1", "st-2", first, "carol"); !errors.Is(err, vmhistory.ErrQuantityClaimed) {
		t.Fatalf("a sealed share is not sealed again: %v", err)
	}
	if again, err := g.s.vmStatementSeal(SampleWorkspace, "vc-1", "st-1", first, "carol"); err != nil || again.Sealed != sealed.Sealed {
		t.Fatalf("an identical repeat after a restart: %+v %v", again, err)
	}
	later, err := g.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated.Add(day), vmCreated.Add(2*day))
	if err != nil || len(later.Citations) != 0 || later.Excluded[0].Reasons[0] != vmhistory.UsePending {
		t.Fatalf("a released use leaves its record uncitable: %+v %v", later, err)
	}
	f.must(g.s.Close())
}

func TestTheDomainLockIsHeldFromTheRecheckToTheAppend(t *testing.T) {
	f := setupWith(t, func(c *Config) {})
	r := vmOrgHost(t, f)
	vmWireCoverage(f.s, r)
	probe := &vmLockProbe{s: f.s}
	vmWireStatements(r, probe)
	probe.armed.Store(true)
	if _, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-0", "h", vmDayText(0), "carol"); err != nil {
		t.Fatal(err)
	}
	day := 24 * time.Hour
	drafted, err := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated, vmCreated.Add(day))
	if err != nil || len(drafted.Citations) != 1 {
		t.Fatalf("%+v %v", drafted, err)
	}
	var voided sync.WaitGroup
	landed := make(chan error, 1)
	probe.first = func() {
		voided.Add(1)
		go func() {
			defer voided.Done()
			f.s.domain.Lock()
			defer f.s.domain.Unlock()
			_, err := r.VoidReading(SampleWorkspace, "vc-1", "h-e", vmCreated.Add(300*time.Second), 1, vmhistory.WithdrawnAtSource)
			probe.landed.Store(true)
			landed <- err
		}()
		time.Sleep(20 * time.Millisecond)
	}
	sealed, err := f.s.vmStatementSeal(SampleWorkspace, "vc-1", "st-1", drafted, "carol")
	if err != nil || len(sealed.Statement.Citations) != 1 {
		t.Fatalf("the seal lands before the void: %+v %v", sealed, err)
	}
	voided.Wait()
	if err := <-landed; err != nil {
		t.Fatal(err)
	}
	if probe.asked.Load() < 2 || probe.unheld.Load() != 0 || probe.between.Load() != 0 {
		t.Fatalf("the collections port was asked %d times, %d without the domain lock, %d after the void landed", probe.asked.Load(), probe.unheld.Load(), probe.between.Load())
	}
	probe.armed.Store(false)
	after, err := f.s.vmStatementDraft(SampleWorkspace, "vc-1", "org-1", vmCreated, vmCreated.Add(day))
	if err != nil || len(after.Citations) != 0 {
		t.Fatalf("the void lands after the seal and the day is no longer current: %+v %v", after, err)
	}
}

func TestOnlyTheVMEnergyPathReleasesAUse(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") || name == "vmenergy.go" {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "ledger.Release(") {
			t.Errorf("%s releases an energy use outside vmEnergyRelease", name)
		}
	}
}

func TestEnergyQuantitiesAreFlooredToTheQuantumWithTheRemainderKept(t *testing.T) {
	for given, want := range map[string][2]string{
		"0":              {"0", "0"},
		"3599999":        {"0", "3599999"},
		"3600000":        {"0.000001", "0"},
		"3600000000000":  {"1", "0"},
		"7200003600005":  {"2.000001", "5"},
		"36000000000000": {"10", "0"},
		"5400001800000":  {"1.5", "1800000"},
	} {
		quantity, remainder, formed := vmKilowattHours(given)
		if !formed || quantity != want[0] || remainder != want[1] {
			t.Errorf("%s: %s %s %v", given, quantity, remainder, formed)
		}
	}
	for _, bad := range []string{"", "-1", "x"} {
		if _, _, formed := vmKilowattHours(bad); formed {
			t.Errorf("%q formed", bad)
		}
	}
}

func TestEnergyStatementLinesArePricedOnlyByQuantityRules(t *testing.T) {
	view := vmhistory.StatementView{ID: "st-1", Statement: vmhistory.Statement{Microjoules: "7200003600005"}}
	made, err := vmStatementLine(view, "KRW")
	want := rating.Line{ID: "st-1", Class: rating.Other, SKU: "vm.energy_kwh", Quantity: "2.000001", Currency: "KRW"}
	if err != nil || made.Line != want || made.Remainder != "5" {
		t.Fatalf("%+v %v", made, err)
	}
	if _, err := vmStatementLine(vmhistory.StatementView{Statement: vmhistory.Statement{Microjoules: "1"}}, "KRW"); err == nil {
		t.Fatal("a line without an id")
	}
	profile, err := decimal.NewProfile(decimal.ProfileSpec{ID: "synthetic", Revision: "1", InputIntegerDigits: 12, InputScale: 6, ResultIntegerDigits: 14, ResultScale: 6, IntermediateDigits: 60})
	if err != nil {
		t.Fatal(err)
	}
	limits := rating.Limits{Rules: 4, Tiers: 2, Discounts: 1, Lines: 4, Intermediate: 60}
	priced := func(rule rating.Rule) rating.Result {
		t.Helper()
		compiled, err := rating.Compile(profile, limits, rating.Policy{ID: "pol", Version: "v1", Currency: "KRW", CostBasis: rating.Billed, Quantum: "1", Mode: "half_even", Path: rating.Resale, Eligible: []rating.Class{rating.Other}, Rules: []rating.Rule{rule}})
		if err != nil {
			t.Fatal(err)
		}
		out, err := compiled.Rate([]rating.Line{made.Line})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	unit := priced(rating.Rule{ID: "kwh", Level: rating.SKU, Key: "vm.energy_kwh", Type: rating.UnitPrice, Price: rating.Price{Amount: "150", Per: 1}})
	if unit.Total != "300" || len(unit.Excluded) != 0 || len(unit.Charges) != 1 {
		t.Fatalf("a unit price: %+v", unit)
	}
	markup := priced(rating.Rule{ID: "markup", Level: rating.SKU, Key: "vm.energy_kwh", Type: rating.Markup, Rate: "0.2"})
	if markup.Total != "0" || len(markup.Excluded) != 1 || markup.Excluded[0].Reason != rating.CostNotKnown {
		t.Fatalf("a cost-based rule: %+v", markup)
	}
}
