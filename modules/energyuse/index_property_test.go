package energyuse

import (
	"math/rand"
	"strconv"
	"testing"
	"time"
)

func (b *book) scanned() (int, map[consumerKey]string, map[hostKey]int) {
	live, consumers, hosts := 0, map[consumerKey]string{}, map[hostKey]int{}
	for _, held := range b.order {
		if held.State != Active {
			continue
		}
		live++
		consumers[consumerKey{source: held.Use.Source, consumer: held.Use.Consumer}] = held.ID
		hosts[hostKey{source: held.Use.Source, host: held.Use.Host}]++
	}
	return live, consumers, hosts
}

func (b *book) indexed() (int, map[consumerKey]string, map[hostKey]int) {
	consumers, hosts := map[consumerKey]string{}, map[hostKey]int{}
	for key, held := range b.consumers {
		consumers[key] = held.ID
	}
	for key, held := range b.hosts {
		hosts[key] = len(held)
	}
	return b.live, consumers, hosts
}

func sameIndex(t *testing.T, seed int, what string, l *Ledger) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	for workspace, held := range l.books {
		live, consumers, hosts := held.scanned()
		gotLive, gotConsumers, gotHosts := held.indexed()
		if live != gotLive || len(consumers) != len(gotConsumers) || len(hosts) != len(gotHosts) {
			t.Fatalf("seed %d %s %s: counter %d against scan %d, consumers %d/%d, hosts %d/%d", seed, what, workspace, gotLive, live, len(gotConsumers), len(consumers), len(gotHosts), len(hosts))
		}
		for key, id := range consumers {
			if gotConsumers[key] != id {
				t.Fatalf("seed %d %s: consumer %+v indexed %q, scan %q", seed, what, key, gotConsumers[key], id)
			}
		}
		for key, count := range hosts {
			if gotHosts[key] != count {
				t.Fatalf("seed %d %s: host %+v indexed %d, scan %d", seed, what, key, gotHosts[key], count)
			}
		}
	}
}

func scanInUse(uses []UseView, source, host string, from, to time.Time) bool {
	for _, each := range uses {
		if each.State == Active && each.Use.Source == source && each.Use.Host == host && overlaps(from, to, each.Use.From, each.Use.To) {
			return true
		}
	}
	return false
}

func TestTheActiveUseIndexEqualsAScanLiveAndAfterReplay(t *testing.T) {
	settings := Settings{Limits: Limits{Workspaces: 2, Uses: 6}, JournalBytes: 1 << 24}
	taken, released, probes := 0, 0, 0
	for seed := range propertySeeds {
		random := rand.New(rand.NewSource(int64(seed)))
		f := newFixture(t, settings)
		var ids []string
		for range 60 {
			workspace := "ws" + strconv.Itoa(1+random.Intn(2))
			if random.Intn(3) == 0 && len(ids) > 0 {
				if view, err := f.l.Release(workspace, ids[random.Intn(len(ids))], "carol"); err == nil && view.Releaser == "carol" && view.Released.Equal(f.clock.at) {
					released++
				}
			} else {
				use := dayUse("vc-"+strconv.Itoa(1+random.Intn(2)), "host-"+strconv.Itoa(random.Intn(3)), random.Intn(5), 1+random.Intn(2), "1", "att-"+strconv.Itoa(random.Intn(8)))
				if view, err := f.l.Take(workspace, use, "system"); err == nil {
					ids = append(ids, view.ID)
					taken++
				}
			}
			sameIndex(t, seed, "live", f.l)
			for _, each := range []string{"ws1", "ws2"} {
				uses, _ := f.l.Uses(each)
				from := base.Add(time.Duration(random.Intn(6)) * day)
				to := time.Time{}
				if random.Intn(2) == 0 {
					to = from.Add(time.Duration(1+random.Intn(3)) * 12 * time.Hour)
				}
				source, host := "vc-"+strconv.Itoa(1+random.Intn(2)), "host-"+strconv.Itoa(random.Intn(3))
				got, err := f.l.InUse(each, source, host, from, to)
				if err != nil || got != scanInUse(uses, source, host, from, to) {
					t.Fatalf("seed %d: InUse %s %s %s %v-%v = %v %v", seed, each, source, host, from, to, got, err)
				}
				probes++
			}
			f.clock.at = f.clock.at.Add(time.Second)
		}
		again, _, err := restart(t, &testClock{at: base}, f.journal.ops(t), settings, f.ports)
		if err != nil || again.state() != f.l.state() {
			t.Fatalf("seed %d: replay: %v", seed, err)
		}
		sameIndex(t, seed, "replayed", again)
	}
	if taken < 2000 || released < 500 {
		t.Fatalf("coverage: %d taken, %d released", taken, released)
	}
	t.Logf("%d seeds: %d taken, %d released, %d InUse probes", propertySeeds, taken, released, probes)
}
