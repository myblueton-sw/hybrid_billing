package vcentersim

import (
	"context"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func randomWindow(random *rand.Rand) (time.Time, time.Time) {
	steps := int64(december.Sub(september) / (interval * time.Second))
	from := september.Add(time.Duration(random.Int63n(steps-1)) * interval * time.Second)
	length := 1 + random.Int63n(min(288, int64(december.Sub(from)/(interval*time.Second))))
	return from, from.Add(time.Duration(length) * interval * time.Second)
}

func TestWindowsSplitAnywhereReadTheSameFacts(t *testing.T) {
	s := simulator(t, FaultPlan{})
	f := s.fixture
	edges := [][3]time.Time{
		{at("2026-11-08T02:00:00Z"), at("2026-11-08T02:05:00Z"), at("2026-11-08T04:00:00Z")},
		{at("2026-10-20T09:00:00Z"), at("2026-10-20T09:15:00Z"), at("2026-10-20T10:00:00Z")},
		{at("2026-10-28T11:00:00Z"), at("2026-10-28T12:00:00Z"), at("2026-10-28T13:00:00Z")},
		{at("2026-11-30T23:00:00Z"), at("2026-11-30T23:55:00Z"), december},
	}
	for _, seed := range []int64{1, 2, 3} {
		random := rand.New(rand.NewSource(seed))
		for trial := 0; trial < 40; trial++ {
			from, to := randomWindow(random)
			steps := int64(to.Sub(from) / (interval * time.Second))
			mid := from.Add(time.Duration(random.Int63n(steps+1)) * interval * time.Second)
			edges = append(edges, [3]time.Time{from, mid, to})
		}
	}
	for _, edge := range edges {
		from, mid, to := edge[0], edge[1], edge[2]
		joined := append(f.samples(from, mid), f.samples(mid, to)...)
		whole := f.samples(from, to)
		if len(joined) != len(whole) {
			t.Fatalf("%s %s %s: %d against %d samples", from, mid, to, len(joined), len(whole))
		}
		counted := map[vmhistory.SourceSample]int{}
		for _, sample := range whole {
			counted[sample]++
		}
		for _, sample := range joined {
			counted[sample]--
		}
		for sample, count := range counted {
			if count != 0 {
				t.Fatalf("%s %s %s: %+v counted %d", from, mid, to, sample, count)
			}
		}
		if events := append(f.events(from, mid), f.events(mid, to)...); !reflect.DeepEqual(events, f.events(from, to)) && len(events)+len(f.events(from, to)) > 0 {
			t.Fatalf("%s %s %s: events differ", from, mid, to)
		}
	}
}

func TestAnyPageSizeReadsTheSameWindow(t *testing.T) {
	s := simulator(t, FaultPlan{})
	ctx := context.Background()
	limits := []int{1, 2, 7, 999, 1000}
	random := rand.New(rand.NewSource(11))
	for trial := 0; trial < 12; trial++ {
		limits = append(limits, 1+random.Intn(1000))
	}
	for index, limit := range limits {
		from, to := randomWindow(rand.New(rand.NewSource(int64(index + 100))))
		if index < 3 {
			from, to = at("2026-11-08T02:00:00Z"), at("2026-11-08T04:00:00Z")
		}
		window := vmhistory.ReadWindow{Source: Account, From: from, To: to, Limit: limit}
		var read []vmhistory.SourceSample
		pages := 0
		for {
			got, err := s.Samples(ctx, window)
			if err != nil {
				t.Fatalf("limit %d from %s: %v", limit, from, err)
			}
			pages++
			read = append(read, got.Samples...)
			if got.Next == "" {
				break
			}
			if len(got.Samples) != limit {
				t.Fatalf("a short page before the end at limit %d", limit)
			}
			window.Cursor = got.Next
		}
		whole := s.fixture.samples(from, to)
		if !reflect.DeepEqual(read, whole) && len(whole) > 0 || pages != max(1, (len(whole)+limit-1)/limit) {
			t.Fatalf("limit %d from %s to %s: %d pages, %d of %d samples", limit, from, to, pages, len(read), len(whole))
		}
	}
}

func TestEveryHostEnergyReadingIsItsPowerLevelOverTheInterval(t *testing.T) {
	s := simulator(t, FaultPlan{})
	random := rand.New(rand.NewSource(5))
	for trial := 0; trial < 30; trial++ {
		from, to := randomWindow(random)
		levels := map[string]string{}
		samples := s.fixture.samples(from, to)
		for _, sample := range samples {
			if sample.Counter == power && sample.Asset[:4] == "host" {
				levels[sample.Asset+sample.At.String()] = sample.Value
			}
		}
		for _, sample := range samples {
			if sample.Counter != energy || sample.Value == "0" {
				continue
			}
			level, found := levels[sample.Asset+sample.At.String()]
			if !found || joules(t, sample.Value).Cmp(joules(t, level).Mul(joules(t, level), joules(t, "300"))) != 0 {
				t.Fatalf("%s at %s: %s J against %s W", sample.Asset, sample.At, sample.Value, level)
			}
		}
	}
}
