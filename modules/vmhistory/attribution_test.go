package vmhistory

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type orgPort struct {
	mu    sync.Mutex
	known map[string][]string
	down  bool
	asked []string
}

func (o *orgPort) Known(workspaceID, organization string) OrgAnswer {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.asked = append(o.asked, workspaceID+"/"+organization)
	switch {
	case o.down:
		return OrgUnavailable
	case slices.Contains(o.known[workspaceID], organization):
		return OrgKnown
	}
	return OrgNotFound
}

type scene struct {
	*harness
	journal   *memoryJournal
	orgs      *orgPort
	standings collections
	settings  Settings
}

func sceneSettings() Settings {
	settings := propertySettings()
	settings.Limits.Assets, settings.Limits.Placements = 20, 200
	return settings
}

func (s *scene) ports() Ports {
	return Ports{Collections: s.standings, Uses: &usesPort{answer: UseFree}, Organisations: s.orgs}
}

func newScene(t *testing.T) *scene {
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1", "org-2", "org-3"}, "ws2": {"org-9"}}}, standings: collections{}, settings: sceneSettings()}
	s.harness, s.journal = journaled(t, s.settings, s.ports())
	return s
}

func granuleAt(k int) time.Time { return october.Add(time.Duration(k) * 300 * time.Second) }

func pulse(k int) string {
	return fmt.Sprintf("%d.%06d", 900+k%13, (k*7919)%1000000)
}

func (s *scene) energyHost(id string, cpus string, days int, value func(int) string) {
	s.t.Helper()
	s.asset(host(id))
	s.span(sized(id+"-s", id, -240, 24*20, cpus, "64 GiB", "100 GiB", ""))
	if state, err := s.r.PutCounter("ws1", "vc-1", energyInterval(id+"-e", id)); err != nil || state != Live {
		s.t.Fatalf("counter: %v %v", state, err)
	}
	readings := make([]Reading, 0, days*288)
	for k := range days * 288 {
		readings = append(readings, Reading{At: granuleAt(k + 1), Value: value(k), Generation: 1, Revision: 1, Origins: delivery()})
	}
	for len(readings) > 0 {
		size := min(len(readings), 500)
		s.read(id+"-e", readings[:size]...)
		readings = readings[size:]
	}
}

func (s *scene) vm(id, cpus, key string) {
	s.t.Helper()
	s.asset(machine(id))
	s.span(sized(id+"-s", id, -240, 24*20, cpus, "4 GiB", "10 GiB", key))
}

func (s *scene) place(id, vm, hostID string, from, to time.Time) {
	s.t.Helper()
	if state, err := s.r.PutPlacement("ws1", "vc-1", Placement{ID: id, VM: vm, Host: hostID, From: from, To: to, Basis: BasisEvent, Origins: delivery()}); err != nil || state != Live {
		s.t.Fatalf("placement %s: %v %v", id, state, err)
	}
}

func orgMapProposal(id, mapID, key, organization string, from, to time.Time) Proposal {
	return Proposal{ID: id, Kind: ProposeOrgMap, Map: &OrgMap{ID: mapID, Key: key, Organization: organization, From: from, To: to}}
}

func (s *scene) mapKey(mapID, key, organization string, from, to time.Time) {
	s.t.Helper()
	s.approved(orgMapProposal("p-"+mapID, mapID, key, organization, from, to))
}

func (s *scene) seal(days int, assets ...string) {
	s.t.Helper()
	s.through(october.Add(time.Duration(days) * day))
	for n := range days {
		for _, id := range assets {
			s.aggregate(fmt.Sprintf("%s-d%d", id, n), id, dayText(n))
		}
	}
}

func (s *scene) record(id, hostID string, n int) AttributionView {
	s.t.Helper()
	view, err := s.r.RecordAttribution("ws1", "vc-1", id, hostID, dayText(n), "carol")
	if err != nil {
		s.t.Fatalf("record %s: %v", id, err)
	}
	return view
}

func (s *scene) attributionDays(hostID string, first, last int) []AttributionDay {
	s.t.Helper()
	out, err := s.r.Attributions("ws1", "vc-1", hostID, dayText(first), dayText(last))
	if err != nil {
		s.t.Fatal(err)
	}
	return out
}

func sharesText(a Attribution) string {
	var parts []string
	for _, share := range a.Shares {
		parts = append(parts, share.Organization+"="+share.Microjoules)
	}
	return fmt.Sprintf("energy=%s %s unattributed=%s idle=%s", a.Energy, strings.Join(parts, " "), a.Unattributed, a.Idle)
}

func conserved(t *testing.T, a Attribution) {
	t.Helper()
	sum := new(big.Int).Add(amount(a.Unattributed), amount(a.Idle))
	for _, share := range a.Shares {
		sum.Add(sum, amount(share.Microjoules))
	}
	if sum.Cmp(amount(a.Energy)) != 0 || !a.formed() {
		t.Fatalf("the shares do not sum to the attributed whole: %s", sharesText(a))
	}
}

func frozenMicro(t *testing.T, s *scene, hostID string, n int) string {
	t.Helper()
	view := s.days(hostID, dayText(n), dayText(n))[0]
	micro, formed := microOf(view.Result.Energy.Joules, big.NewInt(1))
	if !formed || view.Standing != "" || !payable(view.Result.Energy.Result) {
		t.Fatalf("the host day is not usable: %+v", view)
	}
	return micro.String()
}

func threeVMs(t *testing.T) *scene {
	s := newScene(t)
	s.energyHost("host", "8", 2, pulse)
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-2", "4", "cust-b")
	s.vm("vm-3", "1", "")
	for _, vm := range []string{"vm-1", "vm-2", "vm-3"} {
		s.place("p-"+vm, vm, "host", at(-240), at(24*20))
	}
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
	s.seal(2, "host", "vm-1", "vm-2", "vm-3")
	return s
}

func floorShare(energy *big.Int, weight, divisor int64) *big.Int {
	out := new(big.Int).Mul(energy, big.NewInt(weight))
	return out.Quo(out, big.NewInt(divisor))
}

func TestAttributionFloorsEachGranuleShareAndIdleTakesEveryRemainder(t *testing.T) {
	s := threeVMs(t)
	view := s.record("att-1", "host", 0)
	got := view.Attribution
	conserved(t, got)
	if got.Energy != frozenMicro(t, s, "host", 0) || got.Aggregate != "host-d0" || got.Profile != 1 || got.Granule != 300 || got.Revision != 1 || got.UseExpected || got.Zone != DefaultZone || !got.From.Equal(october) || !got.To.Equal(october.Add(day)) {
		t.Fatalf("%+v", got)
	}
	want := map[string]*big.Int{"org-1": new(big.Int), "org-2": new(big.Int), "": new(big.Int)}
	idle := new(big.Int)
	for k := range 288 {
		energy, _ := microOf(pulse(k), big.NewInt(1))
		parts := map[string]*big.Int{"org-1": floorShare(energy, 600, 2400), "org-2": floorShare(energy, 1200, 2400), "": floorShare(energy, 300, 2400)}
		rest := new(big.Int).Set(energy)
		for key, part := range parts {
			want[key].Add(want[key], part)
			rest.Sub(rest, part)
		}
		idle.Add(idle, rest)
	}
	expected := fmt.Sprintf("energy=%s org-1=%s org-2=%s unattributed=%s idle=%s", got.Energy, want["org-1"], want["org-2"], want[""], idle)
	if text := sharesText(got); text != expected || text != "energy=261048276432 org-1=65262069000 org-2=130524138144 unattributed=32631034428 idle=32631034860" {
		t.Fatalf("%s\nwant %s", text, expected)
	}
	days := s.attributionDays("host", 0, 1)
	if len(days) != 2 || days[0].Record == nil || days[0].Record.ID != "att-1" || days[0].Standing != "" || days[0].Frozen != nil || len(days[0].Blockers) != 0 {
		t.Fatalf("%+v", days)
	}
	if days[1].Record != nil || len(days[1].Blockers) != 0 {
		t.Fatalf("an unrecorded usable day shows no blockers: %+v", days[1])
	}
	if !slices.Contains(s.orgs.asked, "ws1/org-1") || slices.ContainsFunc(s.orgs.asked, func(asked string) bool { return !strings.HasPrefix(asked, "ws1/") }) {
		t.Fatalf("the organisations port is asked only for the workspace: %v", s.orgs.asked)
	}
}

func TestAnOvercommittedHostSplitsByTheSumOfWeightsAndIdleKeepsOnlyRemainders(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "4", 1, pulse)
	s.vm("vm-1", "3", "cust-a")
	s.vm("vm-2", "3", "cust-b")
	s.place("p1", "vm-1", "host", at(-240), at(24*20))
	s.place("p2", "vm-2", "host", at(-240), at(24*20))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
	s.seal(1, "host", "vm-1", "vm-2")
	got := s.record("att", "host", 0).Attribution
	conserved(t, got)
	share, idle := new(big.Int), new(big.Int)
	for k := range 288 {
		energy, _ := microOf(pulse(k), big.NewInt(1))
		half := floorShare(energy, 900, 1800)
		share.Add(share, half)
		idle.Add(idle, new(big.Int).Sub(energy, new(big.Int).Mul(half, big.NewInt(2))))
	}
	if got.Shares[0].Microjoules != share.String() || got.Shares[1].Microjoules != share.String() || got.Idle != idle.String() || idle.Cmp(big.NewInt(288)) > 0 {
		t.Fatalf("%s, want each %s and idle %s", sharesText(got), share, idle)
	}
}

func TestAVMotionInsideAGranuleSplitsItBySecondsOnEachHost(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 1, func(int) string { return "1200" })
	s.energyHost("host-b", "8", 1, func(int) string { return "2400" })
	s.vm("vm-1", "4", "cust-a")
	move := october.Add(10*time.Hour + 100*time.Second)
	s.place("p1", "vm-1", "host", at(-240), move)
	s.place("p2", "vm-1", "host-b", move, at(24*20))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.seal(1, "host", "host-b", "vm-1")
	first, second := s.record("a1", "host", 0).Attribution, s.record("a2", "host-b", 0).Attribution
	conserved(t, first)
	conserved(t, second)
	wantFirst := int64(120)*600000000 + 1200000000*4*100/2400
	wantSecond := int64(288-121)*1200000000 + 2400000000*4*200/2400
	if first.Shares[0].Microjoules != fmt.Sprint(wantFirst) || second.Shares[0].Microjoules != fmt.Sprint(wantSecond) {
		t.Fatalf("%s / %s, want %d and %d", sharesText(first), sharesText(second), wantFirst, wantSecond)
	}
}

func TestBlockersWithholdTheWholeHostDay(t *testing.T) {
	for name, c := range map[string]struct {
		build func(*scene)
		want  []string
		err   error
	}{
		"a VM day without an approved aggregate": {func(s *scene) {
			s.place("p2", "vm-2", "host", at(-240), at(24*20))
			s.seal(1, "host", "vm-1")
		}, []string{VMIncomplete}, ErrAttributionBlocked},
		"a key without a mapping": {func(s *scene) {
			s.vm("vm-4", "1", "cust-z")
			s.place("p4", "vm-4", "host", at(2), at(3))
			s.seal(1, "host", "vm-1", "vm-4")
		}, []string{OrganisationUnmapped}, ErrAttributionBlocked},
		"a placement of a basis that is not billable": {func(s *scene) {
			if _, err := s.r.PutPlacement("ws1", "vc-1", Placement{ID: "p2", VM: "vm-2", Host: "host", From: at(1), To: at(2), Basis: BasisExtended, Origins: delivery()}); err != nil {
				s.t.Fatal(err)
			}
			s.seal(1, "host", "vm-1", "vm-2")
		}, []string{BasisNotBillable}, ErrAttributionBlocked},
		"a host day without an approved aggregate": {func(s *scene) {
			s.seal(1, "vm-1")
		}, []string{HostIncomplete}, ErrAttributionBlocked},
		"a running collection of a placement": {func(s *scene) {
			if _, err := s.r.PutPlacement("ws1", "vc-1", Placement{ID: "p2", VM: "vm-2", Host: "host", From: at(1), To: at(2), Basis: BasisEvent, Origins: []Origin{{Collection: "col-9", Artifact: "art-9"}}}); err != nil {
				s.t.Fatal(err)
			}
			s.seal(1, "host", "vm-1", "vm-2")
			s.standings["col-9"] = Running
		}, []string{string(Running)}, ErrRunning},
		"an organisation unknown in the workspace": {func(s *scene) {
			s.seal(1, "host", "vm-1")
			s.orgs.known["ws1"] = []string{"org-2"}
		}, []string{OrganisationUnmapped}, ErrAttributionBlocked},
		"the organisations port down": {func(s *scene) {
			s.seal(1, "host", "vm-1")
			s.orgs.down = true
		}, []string{string(Unavailable)}, ErrUnavailable},
		"a granule off the grid of its counter": {func(s *scene) {
			changed := DefaultProfile()
			changed.Granule = 200
			if _, err := s.r.ProposeProfile(1, changed, "alice"); err != nil {
				s.t.Fatal(err)
			}
			if _, err := s.r.ApproveProfile(2, "bob", everyone); err != nil {
				s.t.Fatal(err)
			}
			s.seal(1, "host", "vm-1")
		}, []string{HostIncomplete, BoundaryNotRead}, ErrAttributionBlocked},
	} {
		s := newScene(t)
		s.energyHost("host", "8", 1, pulse)
		s.vm("vm-1", "2", "cust-a")
		s.vm("vm-2", "2", "cust-b")
		s.place("p1", "vm-1", "host", at(-240), at(24*20))
		s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
		s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
		c.build(s)
		days := s.attributionDays("host", 0, 0)
		for _, blocker := range c.want {
			if !slices.Contains(days[0].Blockers, blocker) || days[0].Record != nil {
				t.Fatalf("%s: %+v", name, days[0])
			}
		}
		before := s.journal.count()
		_, err := s.r.RecordAttribution("ws1", "vc-1", "att", "host", dayText(0), "carol")
		wantErr(t, err, c.err, name)
		if s.journal.count() != before {
			t.Fatalf("%s: a refused attribution was journaled", name)
		}
	}
}

func TestAHostWithoutStatedCPUsAttributesNothing(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "", 1, pulse)
	s.vm("vm-1", "2", "")
	s.place("p1", "vm-1", "host", at(-240), at(24*20))
	s.seal(1, "host", "vm-1")
	if days := s.attributionDays("host", 0, 0); !slices.Equal(days[0].Blockers, []string{HostCapacityUnknown}) {
		t.Fatalf("%+v", days[0])
	}
	_, err := s.r.RecordAttribution("ws1", "vc-1", "att", "host", dayText(0), "carol")
	wantErr(t, err, ErrAttributionBlocked, "a host without stated CPUs")
}

func TestARecordIsFrozenAndANewRevisionFollowsAChange(t *testing.T) {
	s := threeVMs(t)
	first := s.record("att-1", "host", 0)
	again, err := s.r.RecordAttribution("ws1", "vc-1", "att-1", "host", dayText(0), "carol")
	if err != nil || again.ID != "att-1" || again.Standing != "" || contentOf(again.Attribution) != contentOf(first.Attribution) {
		t.Fatalf("a repeat returns the earlier record: %+v %v", again, err)
	}
	for name, c := range map[string]struct {
		id, hostID, day, actor string
		want                   error
	}{
		"the identifier of another day":   {"att-1", "host", dayText(1), "carol", ErrConflict},
		"the identifier by another":       {"att-1", "host", dayText(0), "dave", ErrConflict},
		"a second record of a usable day": {"att-2", "host", dayText(0), "carol", ErrAttributionCurrent},
		"a VM":                            {"att-2", "vm-1", dayText(0), "carol", ErrRejected},
		"an unknown host":                 {"att-2", "host-z", dayText(0), "carol", ErrNotFound},
		"another workspace":               {"att-2", "host", dayText(0), "carol", ErrNotFound},
		"a malformed date":                {"att-2", "host", "2026-10-1", "carol", ErrInvalid},
	} {
		workspace := "ws1"
		if name == "another workspace" {
			workspace = "ws2"
		}
		_, err := s.r.RecordAttribution(workspace, "vc-1", c.id, c.hostID, c.day, c.actor)
		wantErr(t, err, c.want, name)
	}
	if _, err := s.r.VoidPlacement("ws1", "vc-1", "p-vm-3", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	days := s.attributionDays("host", 0, 0)
	if days[0].Record != nil || days[0].Frozen == nil || days[0].Standing != SupersededPending || !slices.Equal(days[0].Blockers, []string{SupersededPending}) {
		t.Fatalf("a changed placement withholds the record: %+v", days[0])
	}
	if s.days("host", dayText(0), dayText(0))[0].Standing != "" {
		t.Fatal("the host aggregate does not depend on placements")
	}
	second := s.record("att-2", "host", 0)
	conserved(t, second.Attribution)
	if second.Attribution.Revision != 2 || second.Attribution.Supersedes != "att-1" || second.Attribution.Unattributed != "0" || amount(second.Attribution.Idle).Cmp(amount(first.Attribution.Idle)) <= 0 {
		t.Fatalf("%+v", second.Attribution)
	}
	records, err := s.r.AttributionRecords("ws1", "vc-1", "host")
	if err != nil || len(records) != 2 || records[0].State != AttributionSuperseded || records[0].Standing != "" || records[1].State != AttributionRecorded || records[1].Standing != "" {
		t.Fatalf("%+v %v", records, err)
	}
	if sharesText(records[0].Attribution) != sharesText(first.Attribution) {
		t.Fatal("the superseded record is kept as it was")
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestEnergyChargeOnMarksTheRecordAsExpectingAUse(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 1, pulse)
	s.seal(1, "host")
	changed := DefaultProfile()
	changed.EnergyCharge = "on"
	if _, err := s.r.ProposeProfile(1, changed, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveProfile(2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	got := s.record("att", "host", 0).Attribution
	conserved(t, got)
	if !got.UseExpected || got.Profile != 1 || got.Idle != got.Energy || len(got.Shares) != 0 || got.Unattributed != "0" {
		t.Fatalf("%+v", got)
	}
}

func TestAMappingNeedsTwoPersonsAKnownOrganisationAndNoOverlap(t *testing.T) {
	s := newScene(t)
	s.asset(host("host"))
	s.mapKey("map-a", "cust-a", "org-1", october, october.Add(10*day))
	for name, c := range map[string]struct {
		workspace string
		p         Proposal
		want      error
	}{
		"an overlapping mapping of the key":    {"ws1", orgMapProposal("x1", "map-b", "cust-a", "org-2", october.Add(9*day), time.Time{}), ErrRejected},
		"a start off the grid":                 {"ws1", orgMapProposal("x2", "map-c", "cust-a", "org-2", october.Add(10*day+time.Minute), time.Time{}), ErrInvalid},
		"an organisation of another workspace": {"ws1", orgMapProposal("x3", "map-d", "cust-a", "org-9", october.Add(10*day), time.Time{}), ErrNotFound},
		"an identifier in use":                 {"ws1", orgMapProposal("x4", "map-a", "cust-z", "org-2", october, time.Time{}), ErrConflict},
		"an end before the start":              {"ws1", orgMapProposal("x5", "map-e", "cust-z", "org-2", october, october.Add(-day)), ErrInvalid},
	} {
		_, err := s.r.Propose(c.workspace, "vc-1", c.p, "alice")
		wantErr(t, err, c.want, name)
	}
	if _, err := s.r.Propose("ws1", "vc-1", orgMapProposal("x6", "map-f", "cust-a", "org-2", october.Add(10*day), time.Time{}), "alice"); err != nil {
		t.Fatal(err)
	}
	_, err := s.r.ApproveProposal("ws1", "vc-1", "x6", "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves")
	s.orgs.known["ws1"] = []string{"org-1"}
	_, err = s.r.ApproveProposal("ws1", "vc-1", "x6", "bob", everyone)
	wantErr(t, err, ErrNotFound, "the organisation left the workspace before approval")
	s.orgs.known["ws1"] = []string{"org-1", "org-2"}
	if _, err := s.r.ApproveProposal("ws1", "vc-1", "x6", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	maps, err := s.r.OrgMaps("ws1", "vc-1", "cust-a")
	if err != nil || len(maps) != 2 || maps[0].Map.Organization != "org-1" || maps[1].Map.Organization != "org-2" || maps[1].Map.Origins[0].Proposal != "x6" {
		t.Fatalf("%+v %v", maps, err)
	}
	if _, err := s.r.OrgMaps("ws2", "vc-1", "cust-a"); err != ErrNotFound {
		t.Fatalf("another workspace: %v", err)
	}
	s.approved(Proposal{ID: "x7", Kind: VoidOrgMapProposal, Target: "map-a", Reason: ByOperator})
	if maps, _ := s.r.OrgMaps("ws1", "vc-1", "cust-a"); maps[0].State != Voided {
		t.Fatalf("%+v", maps)
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func TestAMappingChangeInsideADaySplitsTheVMShareByItsSeconds(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 1, func(int) string { return "800" })
	s.vm("vm-1", "8", "cust-a")
	s.place("p1", "vm-1", "host", at(-240), at(24*20))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), at(6))
	s.mapKey("map-b", "cust-a", "org-2", at(6), time.Time{})
	s.seal(1, "host", "vm-1")
	got := s.record("att", "host", 0).Attribution
	conserved(t, got)
	if text := sharesText(got); text != "energy=230400000000 org-1=57600000000 org-2=172800000000 unattributed=0 idle=0" {
		t.Fatal(text)
	}
}

func TestAVMDayThatIsNoLongerUsableBlocksItsHostDay(t *testing.T) {
	s := threeVMs(t)
	if state, err := s.r.PutCounter("ws1", "vc-1", level("cpu", "vm-3", QuantityCPUUsed, "MHz", RolePrimary)); err != nil || state != Live {
		t.Fatal(state, err)
	}
	s.read("cpu", Reading{At: granuleAt(10), Value: "100", Generation: 1, Revision: 1})
	if view := s.days("vm-3", dayText(0), dayText(0))[0]; view.Standing != SupersededPending {
		t.Fatalf("%+v", view)
	}
	days := s.attributionDays("host", 0, 0)
	if !slices.Equal(days[0].Blockers, []string{VMIncomplete}) {
		t.Fatalf("%+v", days[0])
	}
	_, err := s.r.RecordAttribution("ws1", "vc-1", "att", "host", dayText(0), "carol")
	wantErr(t, err, ErrAttributionBlocked, "a VM day withheld after its approval")
}

func (s *scene) profileChange(version int, change func(*Profile)) {
	s.t.Helper()
	changed := DefaultProfile()
	change(&changed)
	if _, err := s.r.ProposeProfile(version-1, changed, "alice"); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.r.ApproveProfile(version, "bob", everyone); err != nil {
		s.t.Fatal(err)
	}
}

func TestAVMDayFrozenUnderAnotherProfileBlocksItsHostDay(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 1, pulse)
	s.vm("vm-1", "2", "")
	s.place("p1", "vm-1", "host", at(-240), at(24*20))
	s.seal(1, "vm-1")
	s.profileChange(2, func(p *Profile) { p.StillSeconds = 7200 })
	s.aggregate("host-d0", "host", dayText(0))
	if days := s.attributionDays("host", 0, 0); !slices.Equal(days[0].Blockers, []string{VMIncomplete}) {
		t.Fatalf("%+v", days[0])
	}
}

func TestGranulesOffTheirGridAreNotRead(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 1, pulse)
	s.profileChange(2, func(p *Profile) { p.Granule = 3600 })
	if split := s.grains("host", october.Add(30*time.Minute), october.Add(90*time.Minute)); len(split.grains) != 0 || !slices.Equal(split.blocked(), []string{BoundaryNotRead}) {
		t.Fatalf("%+v", split)
	}
	if split := s.grains("host", october, october.Add(2*time.Hour)); len(split.grains) != 2 || len(split.blockers) != 0 {
		t.Fatalf("%+v", split)
	}
}

func TestAVMDayThatIsNotBillableOrNotCountableBlocksItsHostDay(t *testing.T) {
	for name, span := range map[string]func(Span) Span{
		"an extended span":                     func(s Span) Span { s.Basis = BasisExtended; return s },
		"a span from a collection not counted": func(s Span) Span { s.Origins = []Origin{{Collection: "col-nc", Artifact: "art-nc"}}; return s },
	} {
		s := newScene(t)
		s.standings["col-nc"] = NotCountable
		s.energyHost("host", "8", 2, pulse)
		s.asset(machine("vm-1"))
		s.span(span(sized("vm-1-s", "vm-1", -240, 24*20, "2", "4 GiB", "10 GiB", "")))
		s.place("p1", "vm-1", "host", at(-240), at(24*20))
		s.seal(2, "host", "vm-1")
		for n := range 2 {
			if days := s.attributionDays("host", n, n); !slices.Equal(days[0].Blockers, []string{VMIncomplete}) {
				t.Fatalf("%s day %d: %+v", name, n, days[0])
			}
			_, err := s.r.RecordAttribution("ws1", "vc-1", fmt.Sprintf("att-%d", n), "host", dayText(n), "carol")
			wantErr(t, err, ErrAttributionBlocked, name)
		}
	}
}

func TestAPlacementFromACollectionNotCountedBlocksItsHostDay(t *testing.T) {
	s := newScene(t)
	s.standings["col-nc"] = NotCountable
	s.energyHost("host", "8", 1, pulse)
	s.vm("vm-1", "2", "")
	if _, err := s.r.PutPlacement("ws1", "vc-1", Placement{ID: "p1", VM: "vm-1", Host: "host", From: at(-240), To: at(24 * 20), Basis: BasisEvent, Origins: []Origin{{Collection: "col-nc", Artifact: "art-nc"}}}); err != nil {
		t.Fatal(err)
	}
	s.seal(1, "host", "vm-1")
	if days := s.attributionDays("host", 0, 0); !slices.Equal(days[0].Blockers, []string{string(NotCountable), VMIncomplete}) {
		t.Fatalf("%+v", days[0])
	}
	_, err := s.r.RecordAttribution("ws1", "vc-1", "att", "host", dayText(0), "carol")
	wantErr(t, err, ErrAttributionBlocked, "a placement that is not countable")
}

func TestAnOrganisationLostAfterRecordingWithholdsTheRecordAndBlocksTheNextDay(t *testing.T) {
	s := threeVMs(t)
	s.record("att-0", "host", 0)
	s.orgs.known["ws1"] = []string{"org-2"}
	days := s.attributionDays("host", 0, 1)
	if days[0].Record != nil || days[0].Standing != SupersededPending || !slices.Equal(days[1].Blockers, []string{OrganisationUnmapped}) {
		t.Fatalf("%+v", days)
	}
	_, err := s.r.RecordAttribution("ws1", "vc-1", "att-1", "host", dayText(1), "carol")
	wantErr(t, err, ErrAttributionBlocked, "an organisation the port no longer knows")
}

func TestAPlacementOutsideTheVMsLifeIsRefused(t *testing.T) {
	s := newScene(t)
	s.asset(host("host"))
	s.asset(alter(machine("vm-1"), func(a *Asset) { a.Created, a.Deleted = at(0), at(48) }))
	for name, c := range map[string][2]time.Time{
		"before the VM existed": {at(-1), at(10)},
		"after the VM was gone": {at(40), at(49)},
	} {
		_, err := s.r.PutPlacement("ws1", "vc-1", Placement{ID: "p", VM: "vm-1", Host: "host", From: c[0], To: c[1], Basis: BasisEvent, Origins: delivery()})
		wantErr(t, err, ErrRejected, name)
	}
	s.place("p", "vm-1", "host", at(0), at(48))
	err := s.r.PutAsset("ws1", "vc-1", alter(machine("vm-1"), func(a *Asset) { a.Created, a.Deleted, a.Revision = at(0), at(24), 2 }))
	if err == nil {
		t.Fatal("a VM's life shrinks below its placement")
	}
}
