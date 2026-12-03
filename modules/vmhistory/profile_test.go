package vmhistory

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

func everyone(string) bool { return true }

func TestTheDefaultProfileIsProvisionalAndCanonical(t *testing.T) {
	made, formed := DefaultProfile().canonical()
	if !formed || made.Name != "vmhistory-profile-v1" || !made.Provisional {
		t.Fatalf("%+v %v", made, formed)
	}
	if made.BoundaryRule != "none" || made.EnergyCharge != "off" || made.CPUBasis != "allocated" || made.MemoryBasis != "allocated" || made.Granule != 300 || made.StillSeconds != 3600 ||
		made.RedundantToleranceBP != 200 || made.SealAfterHours != 48 || made.Quantum != "0.000001" || made.Rounding != "floor" || made.CapacityUnit != "logical_cpu" {
		t.Fatalf("%+v", made)
	}
	collected := 0
	for _, label := range made.Labels {
		if label.Collected {
			collected++
			if label.Asset != Host || label.Quantity != "energy" || label.Role != "primary" || label.Unit != "J" || label.Interval != 300 {
				t.Errorf("collected %+v", label)
			}
		}
		if label.Name == "mem.consumed.average" && (label.SourceUnit != "KB" || label.Unit != "KiB") {
			t.Errorf("memory label %+v", label)
		}
	}
	if collected != 1 {
		t.Fatalf("%d collected series", collected)
	}
	encoded, err := json.Marshal(Profile{})
	if err != nil || string(encoded) != "{}" {
		t.Fatalf("an empty profile encodes as %s %v", encoded, err)
	}
	reordered := DefaultProfile()
	reordered.Labels[0], reordered.Labels[4] = reordered.Labels[4], reordered.Labels[0]
	reordered.Streams = []string{"samples", "inventory", "events"}
	reordered.Bases = []string{"operator", "event", "bracketed"}
	reordered.Retention[0], reordered.Retention[1] = reordered.Retention[1], reordered.Retention[0]
	again, formed := reordered.canonical()
	if !formed || !reflect.DeepEqual(again, made) {
		t.Fatalf("the order changed the profile:\n%+v\n%+v", again, made)
	}
}

func TestProfileFormsAreRefused(t *testing.T) {
	for name, change := range map[string]func(*Profile){
		"another name":                    func(p *Profile) { p.Name = "vmhistory-profile-v2" },
		"no labels":                       func(p *Profile) { p.Labels = nil },
		"no retention":                    func(p *Profile) { p.Retention = nil },
		"no streams":                      func(p *Profile) { p.Streams = nil },
		"an unknown stream":               func(p *Profile) { p.Streams = append(p.Streams, "alarms") },
		"a repeated stream":               func(p *Profile) { p.Streams = append(p.Streams, "events") },
		"no bases":                        func(p *Profile) { p.Bases = nil },
		"an extended basis":               func(p *Profile) { p.Bases = append(p.Bases, "extended") },
		"an empty boundary rule":          func(p *Profile) { p.BoundaryRule = "" },
		"an interpolating boundary rule":  func(p *Profile) { p.BoundaryRule = "interpolate" },
		"a still meter below 300 s":       func(p *Profile) { p.StillSeconds = 299 },
		"a still meter beyond a day":      func(p *Profile) { p.StillSeconds = 86401 },
		"a negative tolerance":            func(p *Profile) { p.RedundantToleranceBP = -1 },
		"a tolerance beyond the whole":    func(p *Profile) { p.RedundantToleranceBP = 10001 },
		"an empty energy charge":          func(p *Profile) { p.EnergyCharge = "" },
		"an empty cpu basis":              func(p *Profile) { p.CPUBasis = "" },
		"both bases for memory":           func(p *Profile) { p.MemoryBasis = "allocated_and_used" },
		"a granule that splits a second":  func(p *Profile) { p.Granule = 7 },
		"a granule below 20 s":            func(p *Profile) { p.Granule = 10 },
		"a granule not dividing a day":    func(p *Profile) { p.Granule = 7000 },
		"physical cores":                  func(p *Profile) { p.CapacityUnit = "physical_core" },
		"a coarser quantum":               func(p *Profile) { p.Quantum = "0.01" },
		"half up":                         func(p *Profile) { p.Rounding = "half_up" },
		"a seal before a day":             func(p *Profile) { p.SealAfterHours = 23 },
		"a seal beyond 30 days":           func(p *Profile) { p.SealAfterHours = 721 },
		"a label without a role":          func(p *Profile) { p.Labels[0].Role = "" },
		"a label without a quantity":      func(p *Profile) { p.Labels[0].Quantity = "" },
		"cumulative power":                func(p *Profile) { p.Labels[1].Kind = "cumulative" },
		"a level of energy":               func(p *Profile) { p.Labels[0].Kind = "level" },
		"kW as energy":                    func(p *Profile) { p.Labels[0].Unit = "kW" },
		"an interval not dividing a day":  func(p *Profile) { p.Labels[0].Interval = 7 * 3600 },
		"no interval":                     func(p *Profile) { p.Labels[0].Interval = 0 },
		"a datastore asset":               func(p *Profile) { p.Labels[0].Asset = "datastore" },
		"a repeated label":                func(p *Profile) { p.Labels = append(p.Labels, p.Labels[0]) },
		"MB redefined as MiB":             func(p *Profile) { p.Labels[3].SourceUnit = "MB"; p.Labels[3].Unit = "MiB" },
		"a malformed source unit":         func(p *Profile) { p.Labels[3].SourceUnit = "K B" },
		"a retention shorter than a step": func(p *Profile) { p.Retention[1].Seconds = 299 },
		"a repeated retention interval":   func(p *Profile) { p.Retention = append(p.Retention, p.Retention[0]) },
		"a retention beyond ten years":    func(p *Profile) { p.Retention[1].Seconds = longestRetention + 1 },
	} {
		stated := DefaultProfile()
		change(&stated)
		if _, formed := stated.canonical(); formed {
			t.Errorf("%s was accepted", name)
		}
	}
	for name, change := range map[string]func(*Profile){
		"pro rata seconds":    func(p *Profile) { p.BoundaryRule = "pro_rata_seconds" },
		"energy charge on":    func(p *Profile) { p.EnergyCharge = "on" },
		"used cpu":            func(p *Profile) { p.CPUBasis = "used" },
		"a zero tolerance":    func(p *Profile) { p.RedundantToleranceBP = 0 },
		"a day granule":       func(p *Profile) { p.Granule = 86400 },
		"KB stated as itself": func(p *Profile) { p.Labels[3].SourceUnit = "KiB" },
		"energy cumulative":   func(p *Profile) { p.Labels[0].Kind = "cumulative"; p.Labels[0].Unit = "kWh" },
		"only events":         func(p *Profile) { p.Streams = []string{"events"} },
	} {
		stated := DefaultProfile()
		change(&stated)
		if _, formed := stated.canonical(); !formed {
			t.Errorf("%s was refused", name)
		}
	}
}

func TestAProfileChangeNeedsTwoPersons(t *testing.T) {
	h := newHarness(t, nil)
	wantErr(t, second(h.r.ActiveProfile()), ErrNotFound, "no profile yet")
	wantErr(t, second(h.r.ProposeProfile(1, DefaultProfile(), "ann")), ErrRejected, "a proposal before installation")
	installed, err := h.r.InstallProfile(DefaultProfile())
	if err != nil || installed.Version != 1 || installed.State != ProfileActive || !installed.Installed || installed.Proposer != "" {
		t.Fatalf("%+v %v", installed, err)
	}
	if again, err := h.r.InstallProfile(DefaultProfile()); err != nil || again.Version != 1 {
		t.Fatalf("an identical installation: %+v %v", again, err)
	}
	changed := DefaultProfile()
	changed.EnergyCharge = "on"
	wantErr(t, second(h.r.InstallProfile(changed)), ErrConflict, "a second installation")
	wantErr(t, second(h.r.ProposeProfile(1, DefaultProfile(), "ann")), ErrRejected, "an unchanged proposal")
	wantErr(t, second(h.r.ProposeProfile(2, changed, "ann")), ErrConflict, "a stale base")
	wantErr(t, second(h.r.ProposeProfile(1, Profile{}, "ann")), ErrInvalid, "an empty profile")
	wantErr(t, second(h.r.ProposeProfile(1, changed, "a b")), ErrInvalid, "a malformed proposer")
	h.clock.advance(time.Hour)
	proposed, err := h.r.ProposeProfile(1, changed, "ann")
	if err != nil || proposed.Version != 2 || proposed.State != ProfileProposed || proposed.Proposer != "ann" || !proposed.Proposed.Equal(start.Add(time.Hour)) {
		t.Fatalf("%+v %v", proposed, err)
	}
	if repeat, err := h.r.ProposeProfile(1, changed, "ann"); err != nil || repeat.Version != 2 {
		t.Fatalf("an identical proposal: %+v %v", repeat, err)
	}
	wantErr(t, second(h.r.ProposeProfile(1, changed, "bob")), ErrConflict, "a second pending proposal")
	if active, err := h.r.ActiveProfile(); err != nil || active.Version != 1 || active.Profile.EnergyCharge != "off" {
		t.Fatalf("a proposal changed the active profile: %+v %v", active, err)
	}
	wantErr(t, second(h.r.ApproveProfile(2, "ann", everyone)), ErrRejected, "the proposer approves")
	wantErr(t, second(h.r.ApproveProfile(2, "bob", func(actor string) bool { return actor == "ann" })), ErrRejected, "an approver without the right")
	wantErr(t, second(h.r.ApproveProfile(2, "bob", func(actor string) bool { return actor == "bob" })), ErrRejected, "a proposer without the right")
	wantErr(t, second(h.r.ApproveProfile(3, "bob", everyone)), ErrNotFound, "an unknown version")
	wantErr(t, second(h.r.ApproveProfile(2, "bob", nil)), ErrInvalid, "no rights check")
	wantErr(t, h.r.WithdrawProfile(2, "bob"), ErrRejected, "another person withdraws")
	h.clock.advance(time.Hour)
	approved, err := h.r.ApproveProfile(2, "bob", everyone)
	if err != nil || approved.State != ProfileActive || approved.Approver != "bob" || approved.Profile.EnergyCharge != "on" || !approved.Decided.Equal(start.Add(2*time.Hour)) {
		t.Fatalf("%+v %v", approved, err)
	}
	if repeat, err := h.r.ApproveProfile(2, "bob", everyone); err != nil || repeat.Version != 2 {
		t.Fatalf("an identical approval: %+v %v", repeat, err)
	}
	wantErr(t, second(h.r.ApproveProfile(2, "cid", everyone)), ErrConflict, "a decided version")
	if first, err := h.r.ProfileVersion(1); err != nil || first.State != ProfileReplaced || first.Profile.EnergyCharge != "off" {
		t.Fatalf("the replaced version %+v %v", first, err)
	}
	view, _ := h.r.ActiveProfile()
	view.Profile.Labels[0].Unit = "MWh"
	view.Profile.Streams[0] = "alarms"
	if again, _ := h.r.ActiveProfile(); again.Profile.Labels[0].Unit == "MWh" || again.Profile.Streams[0] == "alarms" {
		t.Fatal("a view shares storage with the registry")
	}
	wantErr(t, second(h.r.PendingProfile()), ErrNotFound, "nothing pending")
	wantErr(t, second(h.r.ProfileVersion(0)), ErrInvalid, "version zero")
	wantErr(t, second(h.r.ProfileVersion(3)), ErrNotFound, "a future version")
}

func TestAPendingProfileIsWithdrawnOrClosed(t *testing.T) {
	h := newHarness(t, nil)
	if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
		t.Fatal(err)
	}
	changed := DefaultProfile()
	changed.BoundaryRule = "pro_rata_seconds"
	if _, err := h.r.ProposeProfile(1, changed, "ann"); err != nil {
		t.Fatal(err)
	}
	if pending, err := h.r.PendingProfile(); err != nil || pending.Version != 2 {
		t.Fatalf("%+v %v", pending, err)
	}
	wantErr(t, h.r.WithdrawProfile(3, "ann"), ErrConflict, "another version")
	if err := h.r.WithdrawProfile(2, "ann"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.WithdrawProfile(2, "ann"), ErrNotFound, "a withdrawn proposal")
	if _, err := h.r.ProposeProfile(1, changed, "ann"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, second(h.r.CloseProfile(2, "system", everyone)), ErrRejected, "a proposer who keeps the right")
	wantErr(t, second(h.r.CloseProfile(3, "system", everyone)), ErrConflict, "another version")
	closed, err := h.r.CloseProfile(2, "system", func(string) bool { return false })
	if err != nil || closed.State != ProfileClosed || closed.Approver != "" {
		t.Fatalf("%+v %v", closed, err)
	}
	wantErr(t, second(h.r.CloseProfile(2, "system", func(string) bool { return false })), ErrNotFound, "a closed proposal")
	if active, err := h.r.ActiveProfile(); err != nil || active.Version != 1 || active.Profile.BoundaryRule != "none" {
		t.Fatalf("%+v %v", active, err)
	}
	var unbuilt Registry
	wantErr(t, second(unbuilt.InstallProfile(DefaultProfile())), ErrInvalid, "an unbuilt registry")
	wantErr(t, second(unbuilt.ActiveProfile()), ErrInvalid, "an unbuilt read")
}
