package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func zoned(t *testing.T, name string, year int, month time.Month, number int) ZoneChange {
	location, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return ZoneChange{Zone: name, From: time.Date(year, month, number, 0, 0, 0, 0, location).UTC()}
}

func zoneHost(t *testing.T, settings *Settings) (*harness, *memoryJournal) {
	var h *harness
	var journal *memoryJournal
	if settings != nil {
		h, journal = journaled(t, *settings, Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	} else {
		h = newHarness(t, aggregateLimits)
		h.r.Wire(Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
		if _, err := h.r.InstallProfile(DefaultProfile()); err != nil {
			t.Fatal(err)
		}
	}
	h.asset(host("host"))
	h.counter("wh", "host", "Wh")
	return h, journal
}

func pieceText(views []DayView) string {
	var out []string
	for _, view := range views {
		out = append(out, fmt.Sprintf("%s/%s %s+%s %s", absent(view.Day), view.Zone, view.From.Format("01-02T15"), view.To.Sub(view.From), absent(view.Aggregate)))
	}
	return fmt.Sprint(out)
}

func TestAZoneChangeNeedsTwoPersonsAndIsNeverRetroactive(t *testing.T) {
	h, _ := zoneHost(t, nil)
	seoul := zoned(t, "Asia/Seoul", 2026, 11, 20)
	for name, c := range map[string]struct {
		ws     string
		change ZoneChange
		want   error
	}{
		"the local zone":      {"ws1", ZoneChange{Zone: "Local", From: seoul.From}, ErrInvalid},
		"an unknown zone":     {"ws1", ZoneChange{Zone: "Mars/Base", From: seoul.From}, ErrInvalid},
		"a zone with a space": {"ws1", ZoneChange{Zone: "Asia/ Seoul", From: seoul.From}, ErrInvalid},
		"no time":             {"ws1", ZoneChange{Zone: "Asia/Seoul"}, ErrInvalid},
		"not a midnight":      {"ws1", ZoneChange{Zone: "Asia/Seoul", From: seoul.From.Add(time.Hour)}, ErrInvalid},
		"a past midnight":     {"ws1", zoned(t, "Asia/Seoul", 2026, 11, 1), ErrRejected},
		"the same zone":       {"ws1", zoned(t, "UTC", 2026, 11, 20), ErrRejected},
		"another workspace":   {"ws2", seoul, ErrNotFound},
	} {
		_, err := h.r.ProposeZone(c.ws, c.change, "alice")
		wantErr(t, err, c.want, name)
	}
	view, err := h.r.ProposeZone("ws1", seoul, "alice")
	if err != nil || view.Number != 2 || view.State != ZoneProposed {
		t.Fatalf("%+v %v", view, err)
	}
	if again, err := h.r.ProposeZone("ws1", seoul, "alice"); err != nil || again.Number != 2 {
		t.Fatalf("a repeat: %v", err)
	}
	_, err = h.r.ProposeZone("ws1", zoned(t, "Asia/Tokyo", 2026, 11, 21), "carol")
	wantErr(t, err, ErrConflict, "a second pending change")
	_, err = h.r.ApproveZone("ws1", 2, "alice", everyone)
	wantErr(t, err, ErrRejected, "the proposer approves")
	_, err = h.r.ApproveZone("ws1", 2, "bob", onlyBob)
	wantErr(t, err, ErrRejected, "a proposer without the right")
	_, err = h.r.ApproveZone("ws1", 3, "bob", everyone)
	wantErr(t, err, ErrConflict, "another number")
	if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	if again, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil || again.State != ZoneActive {
		t.Fatalf("a repeated approval: %v", err)
	}
	zones, err := h.r.Zones("ws1")
	if err != nil || len(zones) != 2 || zones[0].State != ZoneReplaced || zones[0].Change.Zone != DefaultZone || zones[1].State != ZoneActive || zones[1].Approver != "bob" {
		t.Fatalf("%+v %v", zones, err)
	}
	_, err = h.r.Zones("ws2")
	wantErr(t, err, ErrNotFound, "the zones of another workspace")
	late := zoned(t, "Asia/Tokyo", 2026, 11, 25)
	if _, err := h.r.ProposeZone("ws1", late, "alice"); err != nil {
		t.Fatal(err)
	}
	h.clock.at = late.From
	_, err = h.r.ApproveZone("ws1", 3, "bob", everyone)
	wantErr(t, err, ErrRejected, "an approval once the change has begun")
	wantErr(t, h.r.WithdrawZone("ws1", 3, "bob"), ErrRejected, "another person withdraws")
	if err := h.r.WithdrawZone("ws1", 3, "alice"); err != nil {
		t.Fatal(err)
	}
	wantErr(t, h.r.WithdrawZone("ws1", 3, "alice"), ErrNotFound, "a withdrawn change")
	if _, err := h.r.ProposeZone("ws1", zoned(t, "Asia/Tokyo", 2026, 12, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	_, err = h.r.CloseZone("ws1", 3, "sweep", everyone)
	wantErr(t, err, ErrRejected, "a close while the proposer holds the right")
	closed, err := h.r.CloseZone("ws1", 3, "sweep", onlyBob)
	if err != nil || closed.State != ZoneClosed || closed.Closing != RequesterLostRight {
		t.Fatalf("%+v %v", closed, err)
	}
}

func TestDaysAcrossAZoneChangeNeverOverlapAndTheStraddledHoursStayRaw(t *testing.T) {
	h, _ := zoneHost(t, nil)
	if _, err := h.r.ProposeZone("ws1", zoned(t, "Asia/Seoul", 2026, 11, 20), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	h.through(time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC))
	h.clock.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	views := h.days("host", "2026-11-18", "2026-11-21")
	if got := pieceText(views); got != "[2026-11-18/UTC 11-18T00+24h0m0s - -/UTC 11-19T00+15h0m0s - 2026-11-20/Asia/Seoul 11-19T15+24h0m0s - 2026-11-21/Asia/Seoul 11-20T15+24h0m0s -]" {
		t.Fatal(got)
	}
	_, err := h.r.ProposeAggregate("ws1", "vc-1", "a19", "host", "2026-11-19", "alice")
	wantErr(t, err, ErrOverlap, "the straddled day")
	_, err = h.r.Days("ws1", "vc-1", "host", "2026-11-19", "2026-11-21")
	wantErr(t, err, ErrOverlap, "a read from the straddled day")
	h.aggregate("a18", "host", "2026-11-18")
	h.aggregate("a20", "host", "2026-11-20")
	views = h.days("host", "2026-11-18", "2026-11-21")
	if got := pieceText(views); got != "[2026-11-18/UTC 11-18T00+24h0m0s a18 -/UTC 11-19T00+15h0m0s - 2026-11-20/Asia/Seoul 11-19T15+24h0m0s a20 2026-11-21/Asia/Seoul 11-20T15+24h0m0s -]" {
		t.Fatal(got)
	}
	if views[1].Result.WindowStart != views[0].To || views[1].Result.WindowEnd != views[2].From || views[1].Result.Window != 15*3600 {
		t.Fatalf("the straddled hours are read raw: %+v", views[1].Result)
	}
}

func TestADaylightSavingDayAndAMisalignedZone(t *testing.T) {
	h, _ := zoneHost(t, nil)
	if _, err := h.r.ProposeZone("ws1", zoned(t, "America/New_York", 2027, 3, 1), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	h.clock.at = time.Date(2027, 3, 20, 0, 0, 0, 0, time.UTC)
	if got := pieceText(h.days("host", "2027-03-13", "2027-03-15")); got != "[2027-03-13/America/New_York 03-13T05+24h0m0s - 2027-03-14/America/New_York 03-14T05+23h0m0s - 2027-03-15/America/New_York 03-15T04+24h0m0s -]" {
		t.Fatal(got)
	}
	g, _ := zoneHost(t, nil)
	if _, err := g.r.ProposeZone("ws1", zoned(t, "Asia/Kolkata", 2026, 11, 20), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	g.put(alter(energyInterval("hourly", "host"), func(c *Counter) { c.Interval = 3600 }))
	g.asset(host("host-b"))
	g.through(time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC))
	g.clock.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	_, err := g.r.ProposeAggregate("ws1", "vc-1", "a1", "host", "2026-11-20", "alice")
	wantErr(t, err, ErrMisaligned, "a day edge off an hourly counter's grid")
	if _, err := g.r.ProposeAggregate("ws1", "vc-1", "a2", "host-b", "2026-11-20", "alice"); err != nil {
		t.Fatalf("a day edge on the 900 second grid: %v", err)
	}
}

func TestAggregateAndZoneRecordsReplayAndArePinned(t *testing.T) {
	settings := journalSettings()
	settings.Limits.Readings, settings.Limits.Batch, settings.Limits.Spans = 2000, 1000, 100
	h, journal := zoneHost(t, &settings)
	h.read("wh", hourly(0, 49, climbing)...)
	h.through(at(48))
	h.aggregate("a1", "host", dayText(0))
	if _, err := h.r.ProposeAggregate("ws1", "vc-1", "a2", "host", dayText(1), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.WithdrawProposal("ws1", "vc-1", "a2", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.VoidReading("ws1", "vc-1", "wh", at(4), 1, WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	h.aggregate("a3", "host", dayText(0))
	if _, err := h.r.ProposeZone("ws1", zoned(t, "Asia/Seoul", 2026, 11, 20), "alice"); err != nil {
		t.Fatal(err)
	}
	if err := h.r.WithdrawZone("ws1", 2, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeZone("ws1", zoned(t, "Asia/Seoul", 2026, 11, 21), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.CloseZone("ws1", 2, "sweep", onlyBob); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ProposeZone("ws1", zoned(t, "Asia/Seoul", 2026, 11, 22), "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	firsts := map[string]string{}
	for index, line := range journal.lines {
		op := decodeOp(t, line)
		again, err := json.Marshal(op)
		if err != nil || !bytes.Equal(again, line) {
			t.Fatalf("record %d does not re-encode byte-identically:\n%s\n%s", index+1, line, again)
		}
		kind := op.Kind
		if op.Proposal != nil && op.Proposal.Kind == ProposeAggregate {
			kind = "proposal/aggregate"
		}
		if _, seen := firsts[kind]; !seen {
			sum := sha256.Sum256(line)
			firsts[kind] = hex.EncodeToString(sum[:8])
		}
	}
	want := map[string]string{
		"proposal/aggregate": "6f5024c265c6a3ca",
		"zone_propose":       "ea3fae38756adaa3",
		"zone_approve":       "a8cd6d3a69c2e516",
		"zone_withdraw":      "114ba822d69a63d9",
		"zone_close":         "26727fb6bc1f02e7",
	}
	for kind, sum := range want {
		if firsts[kind] != sum {
			t.Errorf("%s pin: %s", kind, firsts[kind])
		}
	}
	replayed, _ := h.replayed(journal, settings, Ports{Collections: collections{}, Uses: &usesPort{answer: UseFree}})
	for _, r := range []*Registry{h.r, replayed} {
		views, err := r.Aggregates("ws1", "vc-1", "host")
		if err != nil || len(views) != 2 || views[0].State != AggregateSuperseded || views[1].Aggregate.Supersedes != "a1" || views[1].Standing != "" {
			t.Fatalf("%+v %v", views, err)
		}
		zones, err := r.Zones("ws1")
		if err != nil || len(zones) != 2 || zones[1].Change.Zone != "Asia/Seoul" {
			t.Fatalf("%+v %v", zones, err)
		}
	}
	forged := journal.ops(t)
	for index, op := range forged {
		if op.Kind == OpZoneApprove {
			forged = append(forged[:index:index], forged[index], forged[index])
			break
		}
	}
	if _, _, err := restart(t, &testClock{at: h.clock.at}, forged, settings, Ports{}); err == nil {
		t.Fatal("a repeated zone approval replays")
	}
}

func TestAMissingOrRepeatedLocalMidnightGivesExactEdgesAndNoEmptyPiece(t *testing.T) {
	for _, c := range []struct {
		zone        string
		first, last string
		want        string
	}{
		{"America/Santiago", "2027-09-03", "2027-09-06", "[2027-09-03/America/Santiago 09-03T04+24h0m0s - 2027-09-04/America/Santiago 09-04T04+24h0m0s - 2027-09-05/America/Santiago 09-05T04+23h0m0s - 2027-09-06/America/Santiago 09-06T03+24h0m0s -]"},
		{"America/Havana", "2028-03-11", "2028-03-13", "[2028-03-11/America/Havana 03-11T05+24h0m0s - 2028-03-12/America/Havana 03-12T05+23h0m0s - 2028-03-13/America/Havana 03-13T04+24h0m0s -]"},
		{"America/Havana", "2027-11-06", "2027-11-08", "[2027-11-06/America/Havana 11-06T04+24h0m0s - 2027-11-07/America/Havana 11-07T04+25h0m0s - 2027-11-08/America/Havana 11-08T05+24h0m0s -]"},
	} {
		h, _ := zoneHost(t, nil)
		location, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		if c.zone == "America/Santiago" {
			_, err := h.r.ProposeZone("ws1", ZoneChange{Zone: c.zone, From: time.Date(2027, 9, 5, 0, 0, 0, 0, location)}, "alice")
			wantErr(t, err, ErrInvalid, "a local midnight that does not exist")
			if _, err := h.r.ProposeZone("ws1", ZoneChange{Zone: c.zone, From: dayStart(2027, 9, 5, location)}, "alice"); err != nil {
				t.Fatalf("the first instant of a day without a midnight: %v", err)
			}
			if err := h.r.WithdrawZone("ws1", 2, "alice"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := h.r.ProposeZone("ws1", zoned(t, c.zone, 2026, 12, 20), "alice"); err != nil {
			t.Fatal(err)
		}
		if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
			t.Fatal(err)
		}
		first, _ := time.Parse(time.DateOnly, c.first)
		h.through(first.AddDate(0, 0, 5))
		h.clock.at = first.AddDate(0, 0, 20)
		views := h.days("host", c.first, c.last)
		if got := pieceText(views); got != c.want {
			t.Fatalf("%s: %s", c.zone, got)
		}
		for _, view := range views {
			h.aggregate("a"+view.Day, "host", view.Day)
		}
	}
}
