package vmhistory

import (
	"os"
	"testing"
	"time"
	"unsafe"
)

func TestAnEnergySealRefusesTheIdOrALineIdOfAQuantityStatement(t *testing.T) {
	s := chargedOrgs(t)
	s.record("att-0", "host", 0)
	s.qseal("q-1", "org-1", october, october.Add(day))
	if err := s.r.PutAsset("ws1", "vc-2", machine("vm-9")); err != nil {
		t.Fatal(err)
	}
	uses := useBook{}
	drafted := s.draft("org-1", october, october.Add(day), uses)
	elsewhere, err := s.r.DraftStatement("ws1", "vc-2", "org-1", october, october.Add(day), uses.check)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"q-1", "q-1.vcpu", "q-1.memory", "q-1.disk"} {
		_, err := s.r.SealStatement("ws1", "vc-1", id, drafted, "carol", uses.check)
		wantErr(t, err, ErrConflict, "the energy id "+id+" in the quantity statement's source")
		_, err = s.r.SealStatement("ws1", "vc-2", id, elsewhere, "carol", uses.check)
		wantErr(t, err, ErrConflict, "the energy id "+id+" in another source")
	}
	if view, err := s.r.SealStatement("ws1", "vc-1", "q-1.cpu", drafted, "carol", uses.check); err != nil || view.ID != "q-1.cpu" {
		t.Fatalf("an id no quantity statement holds: %+v %v", view, err)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestTheHostDaysBoundIsCheckedBeforeAnyDayIsRecomputed(t *testing.T) {
	settings := sceneSettings()
	settings.Limits.EnergyHostDays = 3
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, settings, s.ports())
	for _, id := range []string{"h-1", "h-2"} {
		s.asset(host(id))
		s.span(sized(id+"-s", id, -240, 24*20, "8", "64 GiB", "100 GiB", ""))
	}
	if got := s.draft("org-1", october, october.Add(day), useBook{}); len(got.Excluded) != 2 {
		t.Fatalf("2 host-days: %s", citedText(got))
	}
	_, err := s.r.DraftStatement("ws1", "vc-1", "org-1", october, october.Add(2*day), useBook{}.check)
	wantErr(t, err, ErrLimit, "4 host-days")
	_, err = s.r.SealStatement("ws1", "vc-1", "st-1", Statement{Organization: "org-1", From: october, To: october.Add(2 * day)}, "carol", useBook{}.check)
	wantErr(t, err, ErrLimit, "a seal of 4 host-days")
	for _, bad := range []int{-1, MaxEnergyHostDays + 1} {
		limits := testLimits()
		limits.EnergyHostDays = bad
		if _, err := NewRegistry(limits, (&testClock{at: start}).read); err != ErrInvalid {
			t.Fatalf("%d: %v", bad, err)
		}
	}
	if (Limits{}).energyHostDays() != DefaultEnergyHostDays {
		t.Fatal("0 takes the default")
	}
}

func TestAQuantitySealPastTheJournalBudgetIsRefusedBeforeAppend(t *testing.T) {
	s := quantityScene(t)
	drafted := s.qdraft("org-1", october, october.Add(day))
	s.r.mu.Lock()
	budget := s.r.settings.WorkspaceBytes
	s.r.settings.WorkspaceBytes = s.r.spent["ws1"] + 100
	s.r.mu.Unlock()
	written := s.journal.count()
	_, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-1", drafted, "carol")
	wantErr(t, err, ErrCapacity, "a quantity seal past the workspace budget")
	if s.r.Failed() || s.journal.count() != written {
		t.Fatalf("a refusal at the budget wrote: %v", err)
	}
	if views, _ := s.r.QuantityStatements("ws1", "vc-1"); len(views) != 0 {
		t.Fatalf("a refused seal was kept: %+v", views)
	}
	s.r.mu.Lock()
	s.r.settings.WorkspaceBytes = budget
	s.r.mu.Unlock()
	if view, err := s.r.SealQuantityStatement("ws1", "vc-1", "q-1", drafted, "carol"); err != nil || view.ID != "q-1" {
		t.Fatalf("the seal once the budget allows it: %+v %v", view, err)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestMeasuredQuantityClaimIndexMemory(t *testing.T) {
	const vms, days = 15, 10
	settings := sceneSettings()
	settings.Limits.Assets = vms + 5
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, settings, s.ports())
	key := uuidLike("c", 3)
	ids := make([]string, vms)
	for n := range vms {
		ids[n] = uuidLike("d", n)
		s.asset(machine(ids[n]))
		s.span(sized(ids[n]+"s", ids[n], -240, 24*20, "4", "16 GiB", "200 GiB", key))
	}
	s.mapKey("map", key, "org-1", october.Add(-10*day), time.Time{})
	s.seal(days, ids...)
	s.qseal("q-ref", "org-1", october, october.Add(days*day))
	sources, unlock := s.r.enter("ws1")
	claims := sources["vc-1"].qclaims
	entries, held := 0, uintptr(0)
	for vm, each := range claims {
		entries += len(each)
		held += uintptr(cap(each))*unsafe.Sizeof(qclaim{}) + unsafe.Sizeof(vm) + unsafe.Sizeof(each) + 16
	}
	unlock()
	perDay := int(held) / entries
	if entries != vms*days || perDay > 200 {
		t.Fatalf("%d claimed VM-days, %d B each", entries, perDay)
	}
	t.Logf("the claim index holds %d claimed VM-days in %d B, %d B per claimed VM-day (identifier strings are shared with the sealed statement); a reference source-year of 500 VMs is about %d MB", entries, held, perDay, 500*365*perDay/1000000)
}

func TestMeasuredEnergyDraftTimeAtTheHostDaysBound(t *testing.T) {
	if os.Getenv("VMHISTORY_MEASURE") == "" {
		t.Skip("set VMHISTORY_MEASURE=1 to build the default host-days bound with readings and placed VMs and time the energy draft, without the race detector")
	}
	const perHost, days = 10, 31
	hosts := DefaultEnergyHostDays / days
	settings := sceneSettings()
	settings.Limits.Assets, settings.Limits.MaxPeriod, settings.Limits.Readings = hosts*(perHost+1)+10, 40*day, days*288+10
	settings.JournalBytes, settings.WorkspaceBytes = 1<<34, 1<<33
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, settings, s.ports())
	s.chargeOn()
	key := uuidLike("c", 3)
	var assets []string
	for h := range hosts {
		hostID := uuidLike("e", h)
		s.asset(host(hostID))
		s.span(sized(hostID+"-s", hostID, -240, 24*(days+5), "64", "512 GiB", "100 GiB", ""))
		if state, err := s.r.PutCounter("ws1", "vc-1", energyInterval(hostID+"-e", hostID)); err != nil || state != Live {
			t.Fatalf("counter: %v %v", state, err)
		}
		readings := make([]Reading, 0, days*288)
		for k := range days * 288 {
			readings = append(readings, Reading{At: granuleAt(k + 1), Value: pulse(k), Generation: 1, Revision: 1, Origins: delivery()})
		}
		for len(readings) > 0 {
			size := min(len(readings), 500)
			s.read(hostID+"-e", readings[:size]...)
			readings = readings[size:]
		}
		if h == 0 {
			s.mapKey("map", key, "org-1", october.Add(-10*day), time.Time{})
		}
		assets = append(assets, hostID)
		for v := range perHost {
			vm := uuidLike("f", h*perHost+v)
			s.asset(machine(vm))
			s.span(sized(vm+"s", vm, -240, 24*(days+5), "4", "16 GiB", "200 GiB", key))
			s.place("p"+vm, vm, hostID, at(-240), at(24*(days+5)))
			assets = append(assets, vm)
		}
	}
	built := time.Now()
	s.seal(days, assets...)
	t.Logf("%d host and VM day aggregates approved in %s", len(assets)*days, time.Since(built))
	began := time.Now()
	drafted := s.draft("org-1", october, october.Add(days*day), useBook{})
	took := time.Since(began)
	if hosts*days != DefaultEnergyHostDays || len(drafted.Excluded) != hosts*days || took > 20*time.Second {
		t.Fatalf("%d exclusions in %s", len(drafted.Excluded), took)
	}
	t.Logf("at %d host-days with %d placed VMs each and no records: the energy draft took %s", hosts*days, perHost, took)
}
