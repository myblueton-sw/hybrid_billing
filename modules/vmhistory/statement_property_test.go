package vmhistory

import (
	"errors"
	"fmt"
	"math/big"
	"math/rand"
	"testing"
	"time"
)

const statementSeeds = 24

func TestAStatementFromTheFifteenthOfDecemberToTheFourteenthOfJanuaryCitesThirtyOneRecords(t *testing.T) {
	settings := sceneSettings()
	settings.Limits.Readings, settings.Limits.MaxPeriod = 10000, 40*day
	s := &scene{orgs: &orgPort{known: map[string][]string{"ws1": {"org-1"}}}, standings: collections{}, settings: settings}
	s.harness, s.journal = journaled(t, s.settings, s.ports())
	s.clock.at = time.Date(2027, 1, 20, 0, 0, 0, 0, time.UTC)
	s.chargeOn()
	first, days := 75, 31
	s.asset(host("host"))
	s.span(sized("host-s", "host", 24*74, 24*107, "8", "64 GiB", "100 GiB", ""))
	if _, err := s.r.PutCounter("ws1", "vc-1", energyInterval("host-e", "host")); err != nil {
		t.Fatal(err)
	}
	readings := make([]Reading, 0, days*288)
	for k := first * 288; k < (first+days)*288; k++ {
		readings = append(readings, Reading{At: granuleAt(k + 1), Value: pulse(k), Generation: 1, Revision: 1, Origins: delivery()})
	}
	for len(readings) > 0 {
		size := min(len(readings), 500)
		s.read("host-e", readings[:size]...)
		readings = readings[size:]
	}
	s.asset(machine("vm-1"))
	s.span(sized("vm-1-s", "vm-1", 24*74, 24*107, "2", "4 GiB", "10 GiB", "cust-a"))
	s.place("p-vm-1", "vm-1", "host", at(24*74), at(24*107))
	s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
	s.through(october.Add(time.Duration(first+days) * day))
	for n := first; n < first+days; n++ {
		s.aggregate(fmt.Sprintf("host-d%d", n), "host", dayText(n))
		s.aggregate(fmt.Sprintf("vm-1-d%d", n), "vm-1", dayText(n))
		s.record(fmt.Sprintf("att-%d", n), "host", n)
	}
	from, to := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC)
	uses := useBook{}
	got := s.draft("org-1", from, to, uses)
	if len(got.Citations) != 31 || len(got.Excluded) != 0 || got.Citations[0].Day != "2026-12-15" || got.Citations[30].Day != "2027-01-14" || citedSum(got).Cmp(amount(got.Microjoules)) != 0 {
		t.Fatalf("%d citations, %d excluded: %s", len(got.Citations), len(got.Excluded), citedText(got))
	}
	sealed, err := s.r.SealStatement("ws1", "vc-1", "st-dec", got, "carol", uses.check)
	if err != nil || len(sealed.Statement.Citations) != 31 {
		t.Fatalf("%v", err)
	}
	line := s.journal.lines[len(s.journal.lines)-1]
	if op := decodeOp(t, line); op.Kind != OpStatement || int64(len(line))+RecordFrame > RecordBound {
		t.Fatalf("the statement record: %s, %d bytes", op.Kind, len(line))
	}
	t.Logf("a 31-day statement record of one host is %d bytes", len(line))
	_, err = s.r.SealStatement("ws1", "vc-1", "st-jan", s.draft("org-1", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), to, uses), "carol", uses.check)
	wantErr(t, err, ErrQuantityClaimed, "January again")
	s.replayed(s.journal, s.settings, s.ports())
}

type sealedCheck struct {
	statement Statement
	records   map[string]bool
}

func overlapping(a, b Statement) bool {
	if a.Organization != b.Organization {
		return false
	}
	for _, x := range a.Citations {
		for _, y := range b.Citations {
			if x.Host == y.Host && x.From.Before(y.To) && y.From.Before(x.To) {
				return true
			}
		}
	}
	return false
}

func TestSealedStatementsCiteOnlyCurrentDaysExactlyOnce(t *testing.T) {
	organizations := []string{"org-1", "org-2"}
	standings := []string{"", "", "", UsePending, EnergyStale}
	sealedCount, refused, excluded := 0, 0, 0
	for seed := range statementSeeds {
		random := rand.New(rand.NewSource(int64(seed)))
		s := newScene(t)
		s.chargeOn()
		s.energyHost("host", "8", 3, pulse)
		s.vm("vm-1", "2", "cust-a")
		s.vm("vm-2", "3", "cust-b")
		s.place("p-vm-1", "vm-1", "host", at(-240), at(24*20))
		s.place("p-vm-2", "vm-2", "host", at(-240), at(24*20))
		s.mapKey("map-a", "cust-a", "org-1", october.Add(-10*day), time.Time{})
		s.mapKey("map-b", "cust-b", "org-2", october.Add(-10*day), time.Time{})
		s.seal(3, "host", "vm-1", "vm-2")
		uses := useBook{}
		var sealed []Statement
		for step := range 16 {
			n := random.Intn(3)
			switch random.Intn(5) {
			case 0, 1:
				_, _ = s.r.RecordAttribution("ws1", "vc-1", fmt.Sprintf("att-%d", step), "host", dayText(n), "carol")
			case 2:
				k := n*288 + random.Intn(288)
				_, _ = s.r.VoidReading("ws1", "vc-1", "host-e", granuleAt(k+1), 1, WithdrawnAtSource)
			case 3:
				for _, ref := range mustRecords(t, s) {
					uses[ref.ID] = standings[random.Intn(len(standings))]
				}
			default:
				head := random.Intn(3)
				tail := head + 1 + random.Intn(3-head)
				organization := organizations[random.Intn(2)]
				from, to := october.Add(time.Duration(head)*day), october.Add(time.Duration(tail)*day)
				drafted := s.draft(organization, from, to, uses)
				current := map[string]bool{}
				for _, each := range s.attributionDays("host", head, tail-1) {
					if each.Record != nil {
						current[each.Record.ID] = true
					}
				}
				for _, each := range drafted.Citations {
					if !current[each.Record] || uses[each.Record] != "" {
						t.Fatalf("seed %d: %s is cited although its day is not current or its use is not active", seed, each.Record)
					}
				}
				excluded += len(drafted.Excluded)
				view, err := s.r.SealStatement("ws1", "vc-1", fmt.Sprintf("st-%d", step), drafted, "carol", uses.check)
				clash := false
				for _, earlier := range sealed {
					clash = clash || overlapping(earlier, drafted)
				}
				switch {
				case err == nil && clash:
					t.Fatalf("seed %d: a share already sealed was sealed again", seed)
				case err == nil:
					sealed = append(sealed, view.Statement)
					sealedCount++
				case clash && errors.Is(err, ErrQuantityClaimed), errors.Is(err, ErrUsePending):
					refused++
				default:
					t.Fatalf("seed %d: %v", seed, err)
				}
			}
		}
		for _, each := range sealed {
			sum := new(big.Int)
			for _, cited := range each.Citations {
				sum.Add(sum, amount(cited.Microjoules))
				if held, err := s.r.Cited("ws1", "vc-1", cited.Record); err != nil || !held {
					t.Fatalf("seed %d: %s is not marked cited", seed, cited.Record)
				}
			}
			if sum.Cmp(amount(each.Microjoules)) != 0 {
				t.Fatalf("seed %d: the total %s is not the sum %s", seed, each.Microjoules, sum)
			}
		}
		s.replayed(s.journal, s.settings, s.ports())
	}
	if sealedCount < 40 || refused < 10 || excluded < 40 {
		t.Fatalf("coverage: %d sealed, %d refused, %d exclusions", sealedCount, refused, excluded)
	}
	t.Logf("%d seeds: %d sealed, %d refused, %d exclusions", statementSeeds, sealedCount, refused, excluded)
}

func mustRecords(t *testing.T, s *scene) []RecordRef {
	t.Helper()
	refs, err := s.r.Records("ws1")
	if err != nil {
		t.Fatal(err)
	}
	return refs
}
