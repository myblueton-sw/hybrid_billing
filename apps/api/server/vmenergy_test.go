package server

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

type vmEffective struct{}

func (vmEffective) Standing(_, _ string) vmhistory.Standing { return vmhistory.Effective }

type vmPoolNone struct{}

func (vmPoolNone) Pool(_, _, _ string, _, _ time.Time) energyuse.Coverage { return energyuse.None }

var vmFed = []vmhistory.Origin{{Collection: "col-1", Artifact: "art-1"}}

func vmAnyone(string) bool { return true }

func vmDayText(n int) string { return vmCreated.AddDate(0, 0, n).Format(time.DateOnly) }

func vmChargedHost(t *testing.T, f world, charge string) *vmhistory.Registry {
	t.Helper()
	r := vmHostFacts(t, f, charge)
	vmApproveDays(t, f, r, "h")
	return r
}

func vmHostFacts(t *testing.T, f world, charge string) *vmhistory.Registry {
	t.Helper()
	r := f.s.vmHistory.registry
	r.Wire(vmhistory.Ports{Collections: vmEffective{}})
	if charge == "on" {
		changed := vmhistory.DefaultProfile()
		changed.EnergyCharge = "on"
		if _, err := r.ProposeProfile(1, changed, "alice"); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ApproveProfile(2, "bob", vmAnyone); err != nil {
			t.Fatal(err)
		}
	}
	day := 24 * time.Hour
	f.must(r.PutAsset(SampleWorkspace, "vc-1", vmhistory.Asset{ID: "h", Kind: vmhistory.Host, Created: vmCreated.Add(-10 * day), Revision: 1, Origins: vmFed}))
	if _, err := r.PutSpan(SampleWorkspace, "vc-1", vmhistory.Span{ID: "h-s", Asset: "h", From: vmCreated.Add(-day), To: vmCreated.Add(10 * day), CPUs: "8", Memory: vmhistory.Size{Value: "64", Unit: "GiB"},
		Disk: vmhistory.Size{Value: "100", Unit: "GiB"}, Basis: vmhistory.BasisEvent, Origins: vmFed}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.PutCounter(SampleWorkspace, "vc-1", vmhistory.Counter{ID: "h-e", Asset: "h", Unit: "J", MaxGap: 900, Quantity: vmhistory.QuantityEnergy, Kind: vmhistory.KindInterval,
		Role: vmhistory.RolePrimary, Interval: 300, Origins: vmFed}); err != nil {
		t.Fatal(err)
	}
	for first := 0; first < 2*288; first += 288 {
		readings := make([]vmhistory.Reading, 0, 288)
		for k := first; k < first+288; k++ {
			readings = append(readings, vmhistory.Reading{At: vmCreated.Add(time.Duration(k+1) * 300 * time.Second), Value: "1000", Generation: 1, Revision: 1, Origins: vmFed})
		}
		if _, err := r.PutReadings(SampleWorkspace, "vc-1", "h-e", readings); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func vmApproveDays(t *testing.T, f world, r *vmhistory.Registry, assets ...string) {
	t.Helper()
	day := 24 * time.Hour
	for n := range 2 {
		for _, stream := range []vmhistory.Stream{vmhistory.StreamInventory, vmhistory.StreamEvents, vmhistory.StreamSamples} {
			if _, err := r.PutCheckpoint(SampleWorkspace, "vc-1", vmhistory.Checkpoint{Stream: stream, From: vmCreated.Add(time.Duration(n) * day), To: vmCreated.Add(time.Duration(n+1) * day), Collection: "col-1"}); err != nil {
				t.Fatal(err)
			}
		}
		for _, asset := range assets {
			id := fmt.Sprintf("agg-%d", n)
			if asset != "h" {
				id = fmt.Sprintf("agg-%s-%d", asset, n)
			}
			if _, err := r.ProposeAggregate(SampleWorkspace, "vc-1", id, asset, vmDayText(n), "alice"); err != nil {
				t.Fatal(err)
			}
			if _, err := r.ApproveProposal(SampleWorkspace, "vc-1", id, "bob", vmAnyone); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func vmScope(t *testing.T, r *vmhistory.Registry) {
	t.Helper()
	p := vmhistory.Proposal{ID: "scope-p", Kind: vmhistory.ProposeHostScope, Scope: &vmhistory.HostScope{ID: "scope", Host: "h", Scope: vmhistory.ScopeNone, From: vmCreated, To: vmCreated.Add(48 * time.Hour)}}
	if _, err := r.Propose(SampleWorkspace, "vc-1", p, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveProposal(SampleWorkspace, "vc-1", "scope-p", "bob", vmAnyone); err != nil {
		t.Fatal(err)
	}
}

func vmItems(items []VMEnergyItem) string {
	var out []string
	for _, item := range items {
		out = append(out, fmt.Sprintf("%s/%s %s %s %s", item.Workspace, item.Source, item.Record, item.Use, item.Standing))
	}
	return fmt.Sprint(out)
}

func TestTheVMEnergyPathTakesAUseOnlyForACurrentRecordUnderDeclaredScopes(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	r := vmChargedHost(t, f, "on")
	ledger := f.s.energyUse.ledger
	view, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-0", "h", vmDayText(0), "carol")
	if !errors.Is(err, energyuse.ErrCoverage) || view.ID != "att-0" || !view.Attribution.UseExpected {
		t.Fatalf("no declared scope: %+v %v", view, err)
	}
	if got := vmItems(f.s.vmEnergyReconcile()); got != "["+SampleWorkspace+"/vc-1 att-0  use_pending]" {
		t.Fatal(got)
	}
	vmScope(t, r)
	_, err = f.s.vmEnergyTake(SampleWorkspace, "vc-1", "att-0", view.Attribution, "carol")
	if !errors.Is(err, energyuse.ErrCoverage) {
		t.Fatalf("the cost-pool port is unwired and answers unavailable: %v", err)
	}
	ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}, Pool: vmPoolNone{}})
	if _, err := r.VoidReading(SampleWorkspace, "vc-1", "h-e", vmCreated.Add(300*time.Second), 1, vmhistory.WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	_, err = f.s.vmEnergyTake(SampleWorkspace, "vc-1", "att-0", view.Attribution, "carol")
	if !errors.Is(err, vmhistory.ErrStale) {
		t.Fatalf("a change between read and use: %v", err)
	}
	first, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-1", "h", vmDayText(1), "carol")
	if err != nil || first.Attribution.Energy != "288000000000" {
		t.Fatalf("%+v %v", first, err)
	}
	again, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-1", "h", vmDayText(1), "carol")
	if err != nil || again.ID != "att-1" {
		t.Fatalf("a repeat: %+v %v", again, err)
	}
	uses, err := ledger.Uses(SampleWorkspace)
	want := energyuse.Use{Source: "vc-1", Host: "h", From: vmCreated.Add(24 * time.Hour), To: vmCreated.Add(48 * time.Hour), Microjoules: "288000000000", Consumer: energyuse.Consumer{Kind: energyuse.KindVMAttribution, ID: "att-1"}}
	if err != nil || len(uses) != 1 || uses[0].Use != want || uses[0].State != energyuse.Active {
		t.Fatalf("%+v %v", uses, err)
	}
	if got := vmItems(f.s.vmEnergyReconcile()); got != "["+SampleWorkspace+"/vc-1 att-0  use_pending]" {
		t.Fatalf("the changed record still waits and is shown: %s", got)
	}
	f.must(f.s.Close())
	g := setupWith(t, func(c *Config) { c.Data = dir })
	replayed, err := g.s.energyUse.ledger.Uses(SampleWorkspace)
	if err != nil || !slices.Equal(replayed, uses) {
		t.Fatalf("the uses replay: %+v %v", replayed, err)
	}
	if got := vmItems(g.s.vmEnergyReconcile()); got != "["+SampleWorkspace+"/vc-1 att-0  use_pending]" {
		t.Fatalf("after a restart: %s", got)
	}
	if _, err := g.s.energyUse.ledger.Release(SampleWorkspace, uses[0].ID, "dave"); err != nil {
		t.Fatal(err)
	}
	if got := vmItems(g.s.vmEnergyReconcile()); got != "["+SampleWorkspace+"/vc-1 att-0  use_pending "+SampleWorkspace+"/vc-1 att-1  use_pending]" {
		t.Fatalf("a released use leaves its record waiting: %s", got)
	}
	f.must(g.s.Close())
}

func appendEnergyUse(t *testing.T, dir string, op energyuse.Op) {
	t.Helper()
	journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, energyUseJournalDir), Name: energyUseJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	defer journal.Close()
	if err := journal.Append(recordOp, op); err != nil {
		t.Fatal(err)
	}
}

func TestACrashBetweenTheRecordAndItsUseLeavesUsePendingOnlyWhenAUseIsExpected(t *testing.T) {
	for _, charge := range []string{"on", "off"} {
		dir := t.TempDir() + "/data"
		f := setupWith(t, func(c *Config) { c.Data = dir })
		r := vmChargedHost(t, f, charge)
		vmScope(t, r)
		f.s.energyUse.ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}, Pool: vmPoolNone{}})
		f.must(f.s.energyUse.journal.Close())
		view, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-1", "h", vmDayText(1), "carol")
		switch {
		case charge == "on" && (!errors.Is(err, energyuse.ErrJournal) || !view.Attribution.UseExpected || !f.s.energyUse.ledger.Failed()):
			t.Fatalf("on: the use append fails after the record: %+v %v", view, err)
		case charge == "off" && (err != nil || view.Attribution.UseExpected || f.s.energyUse.ledger.Failed()):
			t.Fatalf("off: no use is taken: %+v %v", view, err)
		}
		f.must(f.s.Close())
		g := setupWith(t, func(c *Config) { c.Data = dir })
		want := "[]"
		if charge == "on" {
			want = "[" + SampleWorkspace + "/vc-1 att-1  use_pending]"
		}
		if got := vmItems(g.s.vmEnergyReconcile()); got != want {
			t.Fatalf("%s: %s", charge, got)
		}
		if uses, _ := g.s.energyUse.ledger.Uses(SampleWorkspace); len(uses) != 0 {
			t.Fatalf("%s: %+v", charge, uses)
		}
		f.must(g.s.Close())
	}
}

func TestAUseWithoutItsRecordAnswersEnergyStaleUntilReleased(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	f.must(f.s.Close())
	use := energyuse.Use{Source: "vc-1", Host: "h", From: vmCreated, To: vmCreated.Add(24 * time.Hour), Microjoules: "5", Consumer: energyuse.Consumer{Kind: energyuse.KindVMAttribution, ID: "att-gone"}}
	appendEnergyUse(t, dir, energyuse.Op{Kind: energyuse.OpTake, At: start, Workspace: SampleWorkspace, ID: "use-1", Actor: "system", Use: &use})
	g := setupWith(t, func(c *Config) { c.Data = dir })
	if got := vmItems(g.s.vmEnergyReconcile()); got != "["+SampleWorkspace+"/vc-1 att-gone use-1 energy_stale]" {
		t.Fatal(got)
	}
	if held, err := g.s.energyUse.ledger.InUse(SampleWorkspace, "vc-1", "h", vmCreated, time.Time{}); err != nil || !held {
		t.Fatal("a stale use still holds its host until it is released")
	}
	if _, err := g.s.energyUse.ledger.Release(SampleWorkspace, "use-1", "dave"); err != nil {
		t.Fatal(err)
	}
	if got := g.s.vmEnergyReconcile(); len(got) != 0 {
		t.Fatalf("released explicitly: %+v", got)
	}
	f.must(g.s.Close())
}

func TestTheEnergyUseJournalOpensAtStartWithItsSettings(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	if f.s.energyUse == nil {
		t.Fatal("no energy use ledger")
	}
	path := filepath.Join(dir, energyUseJournalDir, energyUseJournalName+".jsonl")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", info, err)
	}
	_, err := f.s.energyUse.ledger.Take(SampleWorkspace, energyuse.Use{Source: "vc-1", Host: "h", From: vmCreated, To: vmCreated.Add(time.Hour), Microjoules: "1",
		Consumer: energyuse.Consumer{Kind: energyuse.KindVMAttribution, ID: "a"}}, "system")
	if !errors.Is(err, energyuse.ErrCoverage) {
		t.Fatalf("the production ports refuse every use: %v", err)
	}
	f.must(f.s.Close())
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, energyUseJournalDir), Name: energyUseJournalName, MaxBytes: 1 << 30})
	if err != nil {
		t.Fatal(err)
	}
	ops, err := readEnergyUseJournal(entries)
	journal.Close()
	if err != nil || len(ops) != 1 || ops[0].Kind != energyuse.OpSettings || *ops[0].Settings != (energyuse.Settings{Limits: energyuse.Limits{Workspaces: 2, Uses: 100000}, JournalBytes: 256 * mib}) {
		t.Fatalf("%+v %v", ops, err)
	}
	for name, damage := range map[string]func(){
		"an unknown record kind": func() {
			journal, _, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(dir, energyUseJournalDir), Name: energyUseJournalName, MaxBytes: 1 << 30})
			if err != nil {
				t.Fatal(err)
			}
			defer journal.Close()
			f.must(journal.Append("other", map[string]string{"kind": "take"}))
		},
		"a release that does not replay": func() {
			appendEnergyUse(t, dir, energyuse.Op{Kind: energyuse.OpRelease, At: start, Workspace: SampleWorkspace, ID: "use-7", Actor: "dave"})
		},
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		head, _ := os.ReadFile(filepath.Join(dir, energyUseJournalDir, energyUseJournalName+".head"))
		damage()
		if err := startReconcile(t, dir, nil); !errors.Is(err, ErrConfig) {
			t.Errorf("%s: %v", name, err)
		}
		f.must(os.WriteFile(path, data, 0o600))
		f.must(os.WriteFile(filepath.Join(dir, energyUseJournalDir, energyUseJournalName+".head"), head, 0o600))
	}
	if err := startReconcile(t, dir, nil); err != nil {
		t.Fatalf("the restored journal starts: %v", err)
	}
}

func TestTheHawkEyePortAnswersNoneOnlyForADeclaredHostScope(t *testing.T) {
	f := setupWith(t, func(c *Config) {})
	r := vmChargedHost(t, f, "off")
	port := vmHostScopes{registry: r}
	day := vmCreated.Add(24 * time.Hour)
	if got := port.HawkEye(SampleWorkspace, "vc-1", "h", vmCreated, day); got != energyuse.Unavailable {
		t.Fatal(got)
	}
	vmScope(t, r)
	for name, c := range map[string]struct {
		workspace, host string
		from, to        time.Time
		want            energyuse.Coverage
	}{
		"inside the scope":    {SampleWorkspace, "h", vmCreated, day, energyuse.None},
		"past the scope":      {SampleWorkspace, "h", day, day.Add(48 * time.Hour), energyuse.Unavailable},
		"another workspace":   {"ws-other", "h", vmCreated, day, energyuse.Unavailable},
		"an unknown host":     {SampleWorkspace, "h2", vmCreated, day, energyuse.Unavailable},
		"a malformed period":  {SampleWorkspace, "h", day, vmCreated, energyuse.Unavailable},
		"the scope's last 5m": {SampleWorkspace, "h", day.Add(24*time.Hour - 5*time.Minute), day.Add(24 * time.Hour), energyuse.None},
	} {
		if got := port.HawkEye(c.workspace, "vc-1", c.host, c.from, c.to); got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestAUseMatchesOnlyTheCurrentRecordItNames(t *testing.T) {
	record := vmhistory.RecordRef{Source: "vc-1", ID: "att", State: vmhistory.AttributionRecorded, Attribution: vmhistory.Attribution{Host: "h", From: vmCreated, To: vmCreated.Add(24 * time.Hour), Energy: "7", UseExpected: true}}
	use := energyuse.Use{Source: "vc-1", Host: "h", From: vmCreated, To: vmCreated.Add(24 * time.Hour), Microjoules: "7", Consumer: vmConsumer("att")}
	if !vmUseMatches(use, record) {
		t.Fatal("the matching record")
	}
	for name, change := range map[string]func(*energyuse.Use, *vmhistory.RecordRef){
		"a superseded record":        func(_ *energyuse.Use, r *vmhistory.RecordRef) { r.State = vmhistory.AttributionSuperseded },
		"a record without use":       func(_ *energyuse.Use, r *vmhistory.RecordRef) { r.Attribution.UseExpected = false },
		"another host":               func(u *energyuse.Use, _ *vmhistory.RecordRef) { u.Host = "h2" },
		"another start":              func(u *energyuse.Use, _ *vmhistory.RecordRef) { u.From = u.From.Add(time.Hour) },
		"another end":                func(u *energyuse.Use, _ *vmhistory.RecordRef) { u.To = u.To.Add(time.Hour) },
		"another amount":             func(u *energyuse.Use, _ *vmhistory.RecordRef) { u.Microjoules = "8" },
		"a record of another amount": func(_ *energyuse.Use, r *vmhistory.RecordRef) { r.Attribution.Energy = "70" },
	} {
		u, r := use, record
		change(&u, &r)
		if vmUseMatches(u, r) {
			t.Errorf("%s matches", name)
		}
	}
}

func TestAPendingUseIsNeitherShownNorTakenOnceTheChargeIsSwitchedOff(t *testing.T) {
	dir := t.TempDir() + "/data"
	f := setupWith(t, func(c *Config) { c.Data = dir })
	r := vmChargedHost(t, f, "on")
	view, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-1", "h", vmDayText(1), "carol")
	if !errors.Is(err, energyuse.ErrCoverage) || !view.Attribution.UseExpected {
		t.Fatalf("%+v %v", view, err)
	}
	if got := vmItems(f.s.vmEnergyReconcile()); got != "["+SampleWorkspace+"/vc-1 att-1  use_pending]" {
		t.Fatal(got)
	}
	if _, err := r.ProposeProfile(2, vmhistory.DefaultProfile(), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveProfile(3, "bob", vmAnyone); err != nil {
		t.Fatal(err)
	}
	vmScope(t, r)
	f.s.energyUse.ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}, Pool: vmPoolNone{}})
	if got := f.s.vmEnergyReconcile(); len(got) != 0 {
		t.Fatalf("no use_pending while the charge is off: %+v", got)
	}
	_, err = f.s.vmEnergyTake(SampleWorkspace, "vc-1", "att-1", view.Attribution, "carol")
	if !errors.Is(err, vmhistory.ErrChargeOff) {
		t.Fatalf("a take while the charge is off: %v", err)
	}
	if uses, _ := f.s.energyUse.ledger.Uses(SampleWorkspace); len(uses) != 0 {
		t.Fatalf("%+v", uses)
	}
	f.must(f.s.Close())
	g := setupWith(t, func(c *Config) { c.Data = dir })
	if got := g.s.vmEnergyReconcile(); len(got) != 0 {
		t.Fatalf("a restart with the charge off reports no use_pending: %+v", got)
	}
	f.must(g.s.Close())
}

func TestTheCachedReconciliationEqualsAFreshOneAfterEveryChange(t *testing.T) {
	f := setupWith(t, func(c *Config) {})
	r := vmChargedHost(t, f, "on")
	ledger := f.s.energyUse.ledger
	hits := 0
	check := func(step, want string) {
		t.Helper()
		cached, fresh := vmItems(f.s.vmEnergyReconcileCached(SampleWorkspace)), vmItems(f.s.vmEnergyReconcileIn(SampleWorkspace))
		if cached != fresh || cached != want {
			t.Fatalf("%s: cached %s, fresh %s, want %s", step, cached, fresh, want)
		}
		key, _ := f.s.vmReconcileKey(SampleWorkspace)
		f.s.energyUse.mu.Lock()
		held := f.s.energyUse.reconciled[SampleWorkspace]
		f.s.energyUse.mu.Unlock()
		if held.key != key {
			t.Fatalf("%s: the cache holds %+v, not %+v", step, held.key, key)
		}
		if again := vmItems(f.s.vmEnergyReconcileCached(SampleWorkspace)); again == cached {
			hits++
		}
	}
	pending := func(records ...string) string {
		var out []string
		for _, record := range records {
			out = append(out, SampleWorkspace+"/vc-1 "+record+"  use_pending")
		}
		return fmt.Sprint(out)
	}
	check("nothing recorded", "[]")
	if _, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-0", "h", vmDayText(0), "carol"); !errors.Is(err, energyuse.ErrCoverage) {
		t.Fatal(err)
	}
	check("a record without its use", pending("att-0"))
	vmScope(t, r)
	ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: r}, Pool: vmPoolNone{}})
	view, err := f.s.vmRecordAttribution(SampleWorkspace, "vc-1", "att-1", "h", vmDayText(1), "carol")
	if err != nil {
		t.Fatal(err)
	}
	check("a second record with its use", pending("att-0"))
	uses, _ := ledger.Uses(SampleWorkspace)
	if _, err := f.s.vmEnergyRelease(SampleWorkspace, uses[0].ID, "carol", vmAnyone); err != nil {
		t.Fatal(err)
	}
	check("its use released", pending("att-0", "att-1"))
	if _, err := f.s.vmEnergyTake(SampleWorkspace, "vc-1", "att-1", view.Attribution, "carol"); err != nil {
		t.Fatal(err)
	}
	check("taken again", pending("att-0"))
	if _, err := r.ProposeProfile(2, vmhistory.DefaultProfile(), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ApproveProfile(3, "bob", vmAnyone); err != nil {
		t.Fatal(err)
	}
	check("the charge switched off", "[]")
	if hits != 6 {
		t.Fatalf("%d repeated reads agreed", hits)
	}
}
