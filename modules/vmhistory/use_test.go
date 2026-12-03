package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"
)

func scopeProposal(id, scopeID, hostID string, from, to time.Time) Proposal {
	return Proposal{ID: id, Kind: ProposeHostScope, Scope: &HostScope{ID: scopeID, Host: hostID, Scope: ScopeNone, From: from, To: to}}
}

func (s *scene) chargeOn() {
	s.t.Helper()
	changed := DefaultProfile()
	changed.EnergyCharge = "on"
	if _, err := s.r.ProposeProfile(1, changed, "alice"); err != nil {
		s.t.Fatal(err)
	}
	if _, err := s.r.ApproveProfile(2, "bob", everyone); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scene) scoped(hostID string, from, to time.Time) bool {
	s.t.Helper()
	got, err := s.r.HostScoped("ws1", "vc-1", hostID, from, to)
	if err != nil {
		s.t.Fatal(err)
	}
	return got
}

func TestAHostScopeNeedsTwoPersonsAGridPeriodAndALiveHost(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 2, pulse)
	s.vm("vm-1", "2", "")
	first, last := october, october.Add(2*day)
	for name, c := range map[string]struct {
		p    Proposal
		want error
	}{
		"a partial scope":       {alter(scopeProposal("p1", "sc", "host", first, last), func(p *Proposal) { p.Scope.Scope = "partial" }), ErrInvalid},
		"an edge off the grid":  {scopeProposal("p1", "sc", "host", first.Add(time.Minute), last), ErrInvalid},
		"an open end":           {scopeProposal("p1", "sc", "host", first, time.Time{}), ErrInvalid},
		"a reversed period":     {scopeProposal("p1", "sc", "host", last, first), ErrInvalid},
		"stated origins":        {alter(scopeProposal("p1", "sc", "host", first, last), func(p *Proposal) { p.Scope.Origins = delivery() }), ErrInvalid},
		"a scope beside a span": {alter(scopeProposal("p1", "sc", "host", first, last), func(p *Proposal) { p.Span = &Span{} }), ErrInvalid},
		"a VM":                  {scopeProposal("p1", "sc", "vm-1", first, last), ErrRejected},
		"an unknown host":       {scopeProposal("p1", "sc", "host-z", first, last), ErrNotFound},
		"before the host lived": {scopeProposal("p1", "sc", "host", october.Add(-30*day), last), ErrRejected},
	} {
		_, err := s.r.Propose("ws1", "vc-1", c.p, "alice")
		wantErr(t, err, c.want, name)
	}
	if _, err := s.r.Propose("ws1", "vc-1", scopeProposal("p1", "sc-1", "host", first, last), "alice"); err != nil {
		t.Fatal(err)
	}
	if s.scoped("host", first, october.Add(day)) {
		t.Fatal("a proposed scope declares nothing")
	}
	_, err := s.r.ApproveProposal("ws1", "vc-1", "p1", "alice", everyone)
	wantErr(t, err, ErrRejected, "approval by the proposer")
	if _, err := s.r.ApproveProposal("ws1", "vc-1", "p1", "bob", everyone); err != nil {
		t.Fatal(err)
	}
	if !s.scoped("host", first, october.Add(day)) || !s.scoped("host", first, last) || s.scoped("host", first, last.Add(300*time.Second)) {
		t.Fatal("the scope covers exactly its period")
	}
	_, err = s.r.Propose("ws1", "vc-1", scopeProposal("p2", "sc-2", "host", october.Add(day), last.Add(day)), "alice")
	wantErr(t, err, ErrRejected, "an overlapping scope")
	s.approved(scopeProposal("p3", "sc-3", "host", last, last.Add(day)))
	if !s.scoped("host", first, last.Add(day)) {
		t.Fatal("adjoining scopes cover their union")
	}
	if _, err := s.r.HostScoped("ws2", "vc-1", "host", first, last); err != ErrNotFound {
		t.Fatalf("another workspace: %v", err)
	}
	if _, err := s.r.HostScoped("ws1", "vc-1", "host", last, first); err != ErrInvalid {
		t.Fatalf("a reversed read: %v", err)
	}
	uses := &usesPort{answer: UseHeld}
	s.r.Wire(Ports{Collections: s.standings, Uses: uses, Organisations: s.orgs})
	void := Proposal{ID: "v1", Kind: VoidHostScopeProposal, Target: "sc-1", Reason: ByOperator}
	_, err = s.r.Propose("ws1", "vc-1", void, "alice")
	wantErr(t, err, ErrInUse, "a void under an active use")
	if len(uses.asked) != 1 || uses.asked[0] != "ws1/vc-1/host "+stamp(first)+" "+stamp(last) {
		t.Fatalf("the void asks for the host and the scope's period: %v", uses.asked)
	}
	uses.answer = UseUnknown
	_, err = s.r.Propose("ws1", "vc-1", void, "alice")
	wantErr(t, err, ErrUnavailable, "a void while uses are unknown")
	uses.answer = UseFree
	s.approved(void)
	if s.scoped("host", first, october.Add(day)) || !s.scoped("host", last, last.Add(day)) {
		t.Fatal("a voided scope declares nothing")
	}
	_, err = s.r.Propose("ws1", "vc-1", Proposal{ID: "v2", Kind: VoidHostScopeProposal, Target: "sc-1", Reason: ByOperator}, "alice")
	wantErr(t, err, ErrRejected, "a second void")
	views, err := s.r.HostScopes("ws1", "vc-1", "host")
	if err != nil || len(views) != 2 || views[0].State != Voided || views[1].State != Live || views[1].Scope.Origins[0].Proposal != "p3" {
		t.Fatalf("%+v %v", views, err)
	}
	firsts := map[string]string{}
	for _, line := range s.journal.lines {
		op := decodeOp(t, line)
		again, _ := json.Marshal(op)
		if !bytes.Equal(again, line) {
			t.Fatalf("not byte-identical:\n%s\n%s", line, again)
		}
		if op.Kind == OpProposal && (op.Proposal.Kind == ProposeHostScope || op.Proposal.Kind == VoidHostScopeProposal) {
			if _, seen := firsts[string(op.Proposal.Kind)]; !seen {
				sum := sha256.Sum256(line)
				firsts[string(op.Proposal.Kind)] = hex.EncodeToString(sum[:8])
			}
		}
	}
	for kind, want := range map[string]string{"host_scope": "1161d258c42d8b4c", "host_scope_void": "cc9afa3a945910d1"} {
		if firsts[kind] != want {
			t.Errorf("%s pin: %s", kind, firsts[kind])
		}
	}
	s.replayed(s.journal, s.settings, s.ports())
}

func chargedThreeVMs(t *testing.T) *scene {
	s := newScene(t)
	s.chargeOn()
	s.energyHost("host", "8", 2, pulse)
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-3", "1", "")
	s.place("p-vm-1", "vm-1", "host", at(-240), at(24*20))
	s.place("p-vm-3", "vm-3", "host", at(-240), at(24*20))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.seal(2, "host", "vm-1", "vm-3")
	return s
}

func TestOnlyTheCurrentRecordOfItsDayIsUsable(t *testing.T) {
	s := chargedThreeVMs(t)
	read := s.record("att-1", "host", 0)
	if !read.Attribution.UseExpected {
		t.Fatal("the record expects a use")
	}
	got, err := s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution)
	if err != nil || got.ID != "att-1" || got.Standing != "" || contentOf(got.Attribution) != contentOf(read.Attribution) {
		t.Fatalf("%+v %v", got, err)
	}
	for name, c := range map[string]struct {
		workspace, id string
		stated        Attribution
		want          error
	}{
		"another amount":           {"ws1", "att-1", alter(read.Attribution, func(a *Attribution) { a.Energy = "1" }), ErrStale},
		"another share":            {"ws1", "att-1", alter(read.Attribution, func(a *Attribution) { a.Idle = a.Energy }), ErrStale},
		"another revision":         {"ws1", "att-1", alter(read.Attribution, func(a *Attribution) { a.Revision = 2 }), ErrStale},
		"no use expected":          {"ws1", "att-1", alter(read.Attribution, func(a *Attribution) { a.UseExpected = false }), ErrStale},
		"another day":              {"ws1", "att-1", alter(read.Attribution, func(a *Attribution) { a.Day = dayText(1) }), ErrStale},
		"a missing record":         {"ws1", "att-9", read.Attribution, ErrNotFound},
		"another workspace":        {"ws2", "att-1", read.Attribution, ErrNotFound},
		"a malformed workspace id": {"w s", "att-1", read.Attribution, ErrInvalid},
	} {
		_, err := s.r.UsableRecord(c.workspace, "vc-1", c.id, c.stated)
		wantErr(t, err, c.want, name)
	}
	s.standings["col-1"] = Running
	_, err = s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution)
	wantErr(t, err, ErrRunning, "a running collection")
	s.standings["col-1"] = Unavailable
	_, err = s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution)
	wantErr(t, err, ErrUnavailable, "an unavailable collections port")
	delete(s.standings, "col-1")
	if _, err := s.r.VoidPlacement("ws1", "vc-1", "p-vm-3", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	_, err = s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution)
	wantErr(t, err, ErrStale, "a change between read and use")
	if day := s.attributionDays("host", 0, 0)[0]; day.Record != nil || day.Frozen == nil {
		t.Fatalf("the day shows no usable record: %+v", day)
	}
	second := s.record("att-2", "host", 0)
	_, err = s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution)
	wantErr(t, err, ErrStale, "a superseded record")
	if got, err := s.r.UsableRecord("ws1", "vc-1", "att-2", second.Attribution); err != nil || got.ID != "att-2" {
		t.Fatalf("the new revision: %+v %v", got, err)
	}
	refs, err := s.r.Records("ws1")
	if err != nil || len(refs) != 2 || refs[0].ID != "att-1" || refs[0].State != AttributionSuperseded || refs[1].State != AttributionRecorded || refs[1].Source != "vc-1" {
		t.Fatalf("%+v %v", refs, err)
	}
	if refs, err := s.r.Records("ws2"); err != nil || len(refs) != 0 {
		t.Fatalf("another workspace: %+v %v", refs, err)
	}
}

func TestARecordWrittenWithTheEnergyChargeOffIsNeverUsable(t *testing.T) {
	s := newScene(t)
	s.energyHost("host", "8", 1, pulse)
	s.seal(1, "host")
	read := s.record("att", "host", 0)
	_, err := s.r.UsableRecord("ws1", "vc-1", "att", read.Attribution)
	wantErr(t, err, ErrChargeOff, "a record that expects no use")
	s.chargeOn()
	_, err = s.r.UsableRecord("ws1", "vc-1", "att", read.Attribution)
	wantErr(t, err, ErrChargeOff, "switching the charge on does not change an older record")
}

func TestTheStraddledHoursOfAZoneChangeAreNeverRecordedForUse(t *testing.T) {
	h, _ := zoneHost(t, nil)
	if _, err := h.r.ProposeZone("ws1", zoned(t, "Asia/Seoul", 2026, 11, 20), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	h.through(time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC))
	h.clock.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, err := h.r.RecordAttribution("ws1", "vc-1", "att", "host", "2026-11-19", "carol")
	wantErr(t, err, ErrOverlap, "the straddled day")
	_, err = h.r.Attributions("ws1", "vc-1", "host", "2026-11-19", "2026-11-19")
	wantErr(t, err, ErrOverlap, "a read of the straddled day")
	days, err := h.r.Attributions("ws1", "vc-1", "host", "2026-11-18", "2026-11-20")
	if err != nil || len(days) != 3 || days[1].Day != "" || days[1].Record != nil || len(days[1].Blockers) == 0 {
		t.Fatalf("the straddled hours are an unnamed piece without a record: %+v %v", days, err)
	}
}

func TestARecordExpectingAUseIsNotUsableWhileTheChargeIsOff(t *testing.T) {
	s := chargedThreeVMs(t)
	read := s.record("att-1", "host", 0)
	if !s.r.EnergyCharged() {
		t.Fatal("the charge is on")
	}
	off := DefaultProfile()
	if _, err := s.r.ProposeProfile(2, off, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveProfile(3, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	if s.r.EnergyCharged() {
		t.Fatal("the charge is off")
	}
	_, err := s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution)
	wantErr(t, err, ErrChargeOff, "a record that expected a use after the charge was switched off")
	if day := s.attributionDays("host", 0, 0)[0]; day.Record == nil || day.Record.ID != "att-1" {
		t.Fatalf("the record itself stays current: %+v", day)
	}
	on := DefaultProfile()
	on.EnergyCharge = "on"
	if _, err := s.r.ProposeProfile(3, on, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.ApproveProfile(4, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	if got, err := s.r.UsableRecord("ws1", "vc-1", "att-1", read.Attribution); err != nil || got.ID != "att-1" {
		t.Fatalf("switched on again: %+v %v", got, err)
	}
}
