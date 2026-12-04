package vmhistory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"testing"
	"time"
)

type useBook map[string]string

func (u useBook) check(record string, _ Attribution) string { return u[record] }

func chargedOrgs(t *testing.T) *scene {
	s := newScene(t)
	s.chargeOn()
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

func (s *scene) draft(organization string, from, to time.Time, uses useBook) Statement {
	s.t.Helper()
	out, err := s.r.DraftStatement("ws1", "vc-1", organization, from, to, uses.check)
	if err != nil {
		s.t.Fatalf("draft %s: %v", organization, err)
	}
	return out
}

func citedText(st Statement) string {
	var parts []string
	for _, each := range st.Citations {
		parts = append(parts, fmt.Sprintf("%s/%s/%s=%s", each.Host, each.Day, each.Record, each.Microjoules))
	}
	for _, each := range st.Excluded {
		parts = append(parts, fmt.Sprintf("%s/%s/%s-%s:%v", each.Host, absent(each.Day), each.From.Format("01-02T15"), each.To.Format("01-02T15"), each.Reasons))
	}
	return fmt.Sprintf("%s %v", st.Microjoules, parts)
}

func citedSum(st Statement) *big.Int {
	sum := new(big.Int)
	for _, each := range st.Citations {
		sum.Add(sum, amount(each.Microjoules))
	}
	return sum
}

func TestAStatementCitesTheOrganisationsShareOfEachWholeDay(t *testing.T) {
	s := chargedOrgs(t)
	first, second := s.record("att-0", "host", 0), s.record("att-1", "host", 1)
	uses := useBook{}
	period, end := october, october.Add(2*day)
	got := s.draft("org-1", period, end, uses)
	one, _ := shareOf(first.Attribution, "org-1")
	two, _ := shareOf(second.Attribution, "org-1")
	if want := fmt.Sprintf("%s [host/%s/att-0=%s host/%s/att-1=%s]", new(big.Int).Add(amount(one), amount(two)), dayText(0), one, dayText(1), two); citedText(got) != want {
		t.Fatalf("%s\n%s", citedText(got), want)
	}
	if citedSum(got).Cmp(amount(got.Microjoules)) != 0 || !got.formed() {
		t.Fatal("the total is the exact sum of the cited shares")
	}
	sealed, err := s.r.SealStatement("ws1", "vc-1", "st-1", got, "carol", uses.check)
	if err != nil || sealed.ID != "st-1" || sealed.Source != "vc-1" || encoded(sealed.Statement) != encoded(got) {
		t.Fatalf("%+v %v", sealed, err)
	}
	if again, err := s.r.SealStatement("ws1", "vc-1", "st-1", got, "carol", uses.check); err != nil || encoded(again.Statement) != encoded(got) || !again.Sealed.Equal(sealed.Sealed) {
		t.Fatalf("an identical repeat: %+v %v", again, err)
	}
	other := s.draft("org-2", period, end, uses)
	for name, c := range map[string]struct {
		workspace, source, id string
		stated                Statement
		actor                 string
		want                  error
	}{
		"the same id by another actor":      {"ws1", "vc-1", "st-1", got, "dave", ErrConflict},
		"the same id for another org":       {"ws1", "vc-1", "st-1", other, "carol", ErrConflict},
		"the same shares again":             {"ws1", "vc-1", "st-2", got, "carol", ErrQuantityClaimed},
		"one of the days again":             {"ws1", "vc-1", "st-2", s.draft("org-1", october.Add(day), end, uses), "carol", ErrQuantityClaimed},
		"another workspace":                 {"ws2", "vc-1", "st-9", got, "carol", ErrNotFound},
		"another source":                    {"ws1", "vc-9", "st-9", got, "carol", ErrNotFound},
		"a malformed id":                    {"ws1", "vc-1", "s t", got, "carol", ErrInvalid},
		"no organisation":                   {"ws1", "vc-1", "st-9", alter(got, func(st *Statement) { st.Organization = "" }), "carol", ErrInvalid},
		"a period that ends where it began": {"ws1", "vc-1", "st-9", alter(got, func(st *Statement) { st.To = st.From }), "carol", ErrInvalid},
	} {
		_, err := s.r.SealStatement(c.workspace, c.source, c.id, c.stated, c.actor, uses.check)
		wantErr(t, err, c.want, name)
	}
	if _, err := s.r.SealStatement("ws1", "vc-1", "st-1", got, "carol", nil); err != ErrInvalid {
		t.Fatalf("no use check: %v", err)
	}
	if view, err := s.r.SealStatement("ws1", "vc-1", "st-2", other, "carol", uses.check); err != nil || len(view.Statement.Citations) != 2 {
		t.Fatalf("another organisation cites the same records: %+v %v", view, err)
	}
	for record, want := range map[string]bool{"att-0": true, "att-1": true, "att-9": false} {
		if cited, err := s.r.Cited("ws1", "vc-1", record); err != nil || cited != want {
			t.Fatalf("%s: %v %v", record, cited, err)
		}
	}
	if _, err := s.r.Cited("ws2", "vc-1", "att-0"); err != ErrNotFound {
		t.Fatalf("another workspace: %v", err)
	}
	views, err := s.r.Statements("ws1", "vc-1")
	if err != nil || len(views) != 2 || views[0].ID != "st-1" || views[1].Statement.Organization != "org-2" {
		t.Fatalf("%+v %v", views, err)
	}
	if _, err := s.r.Statements("ws2", "vc-1"); err != ErrNotFound {
		t.Fatalf("another workspace: %v", err)
	}
	if _, err := s.r.VoidPlacement("ws1", "vc-1", "p-vm-3", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	s.record("att-2", "host", 0)
	revised := s.draft("org-1", period, october.Add(day), uses)
	if len(revised.Citations) != 1 || revised.Citations[0].Record != "att-2" {
		t.Fatalf("the new revision: %s", citedText(revised))
	}
	_, err = s.r.SealStatement("ws1", "vc-1", "st-3", revised, "carol", uses.check)
	wantErr(t, err, ErrQuantityClaimed, "a new revision of a sealed day")
	s.replayed(s.journal, s.settings, s.ports())
}

func TestAPeriodThatIsNotWholeDaysIsRefused(t *testing.T) {
	s := chargedOrgs(t)
	uses := useBook{}
	for name, c := range map[string]struct {
		from, to time.Time
		want     error
	}{
		"a start inside a day":    {october.Add(time.Hour), october.Add(2 * day), ErrNotWholeDays},
		"an end inside a day":     {october, october.Add(day + time.Second), ErrNotWholeDays},
		"half a day":              {october, october.Add(12 * time.Hour), ErrNotWholeDays},
		"longer than the maximum": {october, october.Add(s.settings.Limits.MaxPeriod + day), ErrLimit},
		"an end before the start": {october.Add(day), october, ErrInvalid},
	} {
		_, err := s.r.DraftStatement("ws1", "vc-1", "org-1", c.from, c.to, uses.check)
		wantErr(t, err, c.want, name)
		_, err = s.r.SealStatement("ws1", "vc-1", "st", Statement{Organization: "org-1", From: c.from, To: c.to, Microjoules: "0"}, "carol", uses.check)
		wantErr(t, err, c.want, "seal: "+name)
	}
}

func TestASealRefusesTemporaryPendingAndStaleShares(t *testing.T) {
	s := chargedOrgs(t)
	s.record("att-0", "host", 0)
	s.record("att-1", "host", 1)
	period, end := october, october.Add(2*day)
	pending := useBook{"att-0": UsePending}
	drafted := s.draft("org-1", period, end, pending)
	if len(drafted.Citations) != 1 || len(drafted.Excluded) != 1 || !slices.Equal(drafted.Excluded[0].Reasons, []string{UsePending}) {
		t.Fatalf("a record without its use is never cited: %s", citedText(drafted))
	}
	_, err := s.r.SealStatement("ws1", "vc-1", "st", drafted, "carol", pending.check)
	wantErr(t, err, ErrUsePending, "a pending use")
	stale := useBook{"att-1": EnergyStale}
	if got := s.draft("org-1", period, end, stale); len(got.Citations) != 1 || !slices.Equal(got.Excluded[0].Reasons, []string{EnergyStale}) {
		t.Fatalf("a use that no longer matches its record: %s", citedText(got))
	}
	uses := useBook{}
	ready := s.draft("org-1", period, end, uses)
	s.standings["col-1"] = Running
	if got := s.draft("org-1", period, end, uses); len(got.Citations) != 0 || len(got.Excluded) != 2 || !slices.Equal(got.Excluded[0].Reasons, []string{EnergyUnavailable}) {
		t.Fatalf("a running collection: %s", citedText(got))
	}
	_, err = s.r.SealStatement("ws1", "vc-1", "st", ready, "carol", uses.check)
	wantErr(t, err, ErrEnergyUnavailable, "a running collection")
	delete(s.standings, "col-1")
	_, err = s.r.SealStatement("ws1", "vc-1", "st", alter(ready, func(st *Statement) { st.Microjoules = "1" }), "carol", uses.check)
	wantErr(t, err, ErrStale, "another total")
	if _, err := s.r.VoidPlacement("ws1", "vc-1", "p-vm-3", WithdrawnAtSource); err != nil {
		t.Fatal(err)
	}
	_, err = s.r.SealStatement("ws1", "vc-1", "st", ready, "carol", uses.check)
	wantErr(t, err, ErrStale, "a change between read and seal")
	after := s.draft("org-1", period, end, uses)
	if len(after.Citations) != 0 || len(after.Excluded) != 2 || !slices.Equal(after.Excluded[0].Reasons, []string{EnergyStale}) {
		t.Fatalf("a day whose record is no longer current is never cited: %s", citedText(after))
	}
	if view, err := s.r.SealStatement("ws1", "vc-1", "st", after, "carol", uses.check); err != nil || view.Statement.Microjoules != "0" {
		t.Fatalf("a statement of exclusions only: %+v %v", view, err)
	}
	if cited, _ := s.r.Cited("ws1", "vc-1", "att-0"); cited {
		t.Fatal("an excluded record is not cited")
	}
	s.record("att-2", "host", 0)
	again := s.draft("org-1", period, october.Add(day), uses)
	if len(again.Citations) != 1 || again.Citations[0].Record != "att-2" || again.Citations[0].Revision != 2 {
		t.Fatalf("the new revision: %s", citedText(again))
	}
}

func TestWithTheEnergyChargeOffNoStatementCarriesEnergy(t *testing.T) {
	s := threeVMs(t)
	s.record("att-0", "host", 0)
	got := s.draft("org-1", october, october.Add(2*day), useBook{})
	if got.Microjoules != "0" || len(got.Citations) != 0 || len(got.Excluded) != 2 || !slices.Equal(got.Excluded[0].Reasons, []string{EnergyChargeOff}) ||
		!slices.Equal(got.Excluded[1].Reasons, []string{AttributionUnrecorded}) {
		t.Fatalf("%s", citedText(got))
	}
}

func TestTheStraddledHoursOfAZoneChangeAreExcludedFromStatements(t *testing.T) {
	h, _ := zoneHost(t, nil)
	seoul := zoned(t, "Asia/Seoul", 2026, 11, 20)
	if _, err := h.r.ProposeZone("ws1", seoul, "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.ApproveZone("ws1", 2, "bob", everyone); err != nil {
		t.Fatal(err)
	}
	h.clock.at = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	uses := useBook{}
	from, to := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), seoul.From.Add(day)
	got, err := h.r.DraftStatement("ws1", "vc-1", "org-1", from, to, uses.check)
	if err != nil || len(got.Citations) != 0 || len(got.Excluded) != 3 || got.Excluded[1].Day != "" || !slices.Equal(got.Excluded[1].Reasons, []string{ZoneStraddled}) ||
		!got.Excluded[1].From.Equal(from.Add(day)) || !got.Excluded[1].To.Equal(seoul.From) || got.Excluded[2].Day != "2026-11-20" {
		t.Fatalf("%s %v", citedText(got), err)
	}
	for name, period := range map[string][2]time.Time{
		"an end at the zone change":    {from, seoul.From},
		"a start on the straddled day": {from.Add(day), to},
	} {
		_, err := h.r.DraftStatement("ws1", "vc-1", "org-1", period[0], period[1], uses.check)
		wantErr(t, err, ErrNotWholeDays, name)
	}
}

func TestStatementRecordsReplayAndArePinned(t *testing.T) {
	s := chargedOrgs(t)
	s.record("att-0", "host", 0)
	s.record("att-1", "host", 1)
	uses := useBook{}
	if _, err := s.r.SealStatement("ws1", "vc-1", "st-1", s.draft("org-1", october, october.Add(2*day), uses), "carol", uses.check); err != nil {
		t.Fatal(err)
	}
	if _, err := s.r.SealStatement("ws1", "vc-1", "st-2", s.draft("org-2", october, october.Add(day), uses), "carol", uses.check); err != nil {
		t.Fatal(err)
	}
	var first []byte
	for index, line := range s.journal.lines {
		op := decodeOp(t, line)
		again, err := json.Marshal(op)
		if err != nil || !bytes.Equal(again, line) {
			t.Fatalf("record %d does not re-encode byte-identically:\n%s\n%s", index+1, line, again)
		}
		if op.Kind == OpStatement && first == nil {
			first = line
		}
	}
	sum := sha256.Sum256(first)
	if got := hex.EncodeToString(sum[:8]); got != "feea860d01cc0307" {
		t.Errorf("statement pin: %s %d bytes", got, len(first))
	}
	replayed, _ := s.replayed(s.journal, s.settings, Ports{})
	if cited, err := replayed.Cited("ws1", "vc-1", "att-1"); err != nil || !cited {
		t.Fatalf("%v %v", cited, err)
	}
	ops := s.journal.ops(t)
	at := slices.IndexFunc(ops, func(op Op) bool { return op.Kind == OpStatement })
	forged := func(change func(*Statement)) func([]Op) []Op {
		return func(ops []Op) []Op {
			out := slices.Clone(ops)
			made := out[at].Statement.copied()
			change(&made)
			out[at].Statement = &made
			return out
		}
	}
	for name, forge := range map[string]func([]Op) []Op{
		"a statement repeated under another id": func(ops []Op) []Op {
			again := ops[at]
			again.ID = "st-9"
			return append(slices.Clone(ops), again)
		},
		"a total that is not the sum": forged(func(st *Statement) { st.Microjoules = "1" }),
		"a share the record does not hold": forged(func(st *Statement) {
			st.Citations[0].Microjoules = "1"
			st.Microjoules = new(big.Int).Add(amount(st.Citations[1].Microjoules), big.NewInt(1)).String()
		}),
		"a record that does not exist":  forged(func(st *Statement) { st.Citations[0].Record = "att-9" }),
		"another organisation":          forged(func(st *Statement) { st.Organization = "org-3" }),
		"citations out of order":        forged(func(st *Statement) { st.Citations[0], st.Citations[1] = st.Citations[1], st.Citations[0] }),
		"an exclusion without a reason": forged(func(st *Statement) { st.Excluded = []Exclusion{{Host: "host", From: st.From, To: st.To}} }),
		"a statement record without a statement": func(ops []Op) []Op {
			out := slices.Clone(ops)
			out[at].Statement = nil
			return out
		},
	} {
		if _, _, err := restart(t, &testClock{at: s.clock.at}, forge(ops), s.settings, Ports{}); err == nil {
			t.Fatalf("%s: replayed", name)
		}
	}
}

func TestAStatementShowsTheOrganisationsHostsAsOfItsSeal(t *testing.T) {
	s := newScene(t)
	s.chargeOn()
	s.energyHost("host", "8", 1, pulse)
	s.energyHost("host-2", "8", 1, pulse)
	s.vm("vm-1", "2", "cust-a")
	s.vm("vm-2", "4", "cust-b")
	s.vm("vm-4", "2", "cust-a")
	s.place("p-vm-1", "vm-1", "host", at(-240), at(24*20))
	s.place("p-vm-2", "vm-2", "host", at(-240), at(24*20))
	s.place("p-vm-4", "vm-4", "host-2", at(-240), at(24*20))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
	s.seal(1, "host", "host-2", "vm-1", "vm-2", "vm-4")
	s.record("att-0", "host", 0)
	uses := useBook{}
	drafted := s.draft("org-1", october, october.Add(day), uses)
	if len(drafted.Excluded) != 1 || drafted.Excluded[0].Host != "host-2" {
		t.Fatalf("the unrecorded host is excluded: %s", citedText(drafted))
	}
	if _, err := s.r.SealStatement("ws1", "vc-1", "st-1", drafted, "carol", uses.check); err != nil {
		t.Fatal(err)
	}
	other := s.draft("org-2", october, october.Add(day), uses)
	if _, err := s.r.SealStatement("ws1", "vc-1", "st-2", other, "carol", uses.check); err != nil {
		t.Fatal(err)
	}
	s.record("att-1", "host-2", 0)
	for name, r := range map[string]*Registry{"live": s.r, "replayed": func() *Registry { again, _ := s.replayed(s.journal, s.settings, s.ports()); return again }()} {
		for id, want := range map[string]string{"st-1": "map[host:true]", "st-2": "map[host:true]"} {
			if got, err := r.StatementHosts("ws1", "vc-1", id); err != nil || fmt.Sprint(got) != want {
				t.Fatalf("%s %s: %v %v", name, id, got, err)
			}
		}
	}
	for name, c := range map[string][3]string{"another workspace": {"ws2", "vc-1", "st-1"}, "another source": {"ws1", "vc-9", "st-1"}, "no statement": {"ws1", "vc-1", "st-9"}} {
		if _, err := s.r.StatementHosts(c[0], c[1], c[2]); err != ErrNotFound {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := s.r.StatementHosts("ws1", "vc-1", "s t"); err != ErrInvalid {
		t.Fatalf("a malformed id: %v", err)
	}
}

func TestAStatementIDIsUniqueAcrossTheSourcesOfAWorkspace(t *testing.T) {
	s := chargedOrgs(t)
	s.record("att-0", "host", 0)
	if err := s.r.PutAsset("ws1", "vc-2", machine("vm-9")); err != nil {
		t.Fatal(err)
	}
	uses := useBook{}
	sealed, err := s.r.SealStatement("ws1", "vc-1", "st-1", s.draft("org-1", october, october.Add(day), uses), "carol", uses.check)
	if err != nil {
		t.Fatal(err)
	}
	elsewhere, err := s.r.DraftStatement("ws1", "vc-2", "org-1", october, october.Add(day), uses.check)
	if err != nil || elsewhere.Microjoules != "0" {
		t.Fatalf("an empty statement of the other source: %+v %v", elsewhere, err)
	}
	_, err = s.r.SealStatement("ws1", "vc-2", "st-1", elsewhere, "carol", uses.check)
	wantErr(t, err, ErrConflict, "the id of a statement of another source")
	if again, err := s.r.SealStatement("ws1", "vc-1", "st-1", sealed.Statement, "carol", uses.check); err != nil || again.Source != "vc-1" {
		t.Fatalf("the identical repeat in its own source: %+v %v", again, err)
	}
	if view, err := s.r.SealStatement("ws1", "vc-2", "st-2", elsewhere, "carol", uses.check); err != nil || view.Source != "vc-2" {
		t.Fatalf("another id: %+v %v", view, err)
	}
}
