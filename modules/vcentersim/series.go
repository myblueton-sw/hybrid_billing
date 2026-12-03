package vcentersim

import (
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	interval = 300
	day      = 86400
)

type placed struct {
	host   string
	cpus   string
	memory vmhistory.Size
}

func (f *fixture) vmAt(given machine, at time.Time) (placed, bool) {
	state := placed{host: given.Host, cpus: given.CPUs, memory: given.Memory}
	if at.Before(given.Created) || !given.Removed.IsZero() && !at.Before(given.Removed) {
		return state, false
	}
	for _, change := range f.doc.Events {
		if change.At.After(at) {
			break
		}
		if change.Asset != given.ID {
			continue
		}
		switch change.Type {
		case eventResized:
			state.cpus, state.memory = change.CPUs, change.Memory
		case eventMigrated:
			state.host = change.Host
		}
	}
	return state, true
}

func (f *fixture) upThrough(host string, from, to time.Time) bool {
	for _, down := range f.downs[host] {
		if down[0].Before(to) && down[1].After(from) {
			return false
		}
	}
	return true
}

func (f *fixture) bootAt(given host, at time.Time) time.Time {
	boot := given.Boot
	for _, down := range f.downs[given.ID] {
		if !down[1].After(at) {
			boot = down[1]
		}
	}
	return boot
}

func within(stretches []stretch, asset, name string, at time.Time) bool {
	for _, given := range stretches {
		if given.Asset == asset && given.Counter == name && given.From.Before(at) && !at.After(given.To) {
			return true
		}
	}
	return false
}

func (f *fixture) instanceAt(given host, name string, at time.Time) string {
	instance := given.Instance
	for _, change := range f.doc.Replacements {
		if change.Asset == given.ID && change.Counter == name && at.After(change.At) {
			instance = change.Instance
		}
	}
	return instance
}

func watts(quarters int64) string {
	return strconv.FormatInt(quarters/4, 10) + "." + []string{"00", "25", "50", "75"}[quarters%4]
}

func hostQuarters(given host, index int, step int64) int64 {
	return given.Watts*4 + (step*7+int64(index)*3)%41
}

func (f *fixture) hostValue(given host, index int, measure, name string, at time.Time) string {
	quarters := hostQuarters(given, index, at.Unix()/interval)
	if measure == measurePower {
		return watts(quarters)
	}
	if within(f.doc.Still, given.ID, name, at) {
		return "0"
	}
	return strconv.FormatInt(quarters*75, 10)
}

func vmValue(given machine, index int, measure string, at time.Time) string {
	step := at.Unix() / interval
	switch measure {
	case measureCPU:
		tenths := given.MHz*10 + (step*11+int64(index)*5)%97*5
		return strconv.FormatInt(tenths/10, 10) + "." + strconv.FormatInt(tenths%10, 10)
	case measureMemory:
		return strconv.FormatInt(given.KiB+(step*13+int64(index))%29*1024, 10)
	}
	return watts(given.Watts*4 + (step*5+int64(index))%17)
}

func (f *fixture) vmSampled(given machine, at time.Time) bool {
	from := at.Add(-interval * time.Second)
	before, alive := f.vmAt(given, from)
	after, still := f.vmAt(given, at.Add(-time.Nanosecond))
	return alive && still && f.upThrough(before.host, from, at) && f.upThrough(after.host, from, at)
}

func (f *fixture) samples(from, to time.Time) []vmhistory.SourceSample {
	var out []vmhistory.SourceSample
	for at := from.Add(interval * time.Second); !at.After(to); at = at.Add(interval * time.Second) {
		for index, given := range f.doc.Hosts {
			if !f.upThrough(given.ID, at.Add(-interval*time.Second), at) {
				continue
			}
			for _, kind := range f.doc.Counters {
				if kind.Asset != "host" || within(f.doc.Gaps, given.ID, kind.Name, at) {
					continue
				}
				sample := vmhistory.SourceSample{Asset: given.ID, Counter: kind.Name, Unit: kind.Unit, Interval: interval, At: at, Value: f.hostValue(given, index, kind.Measure, kind.Name, at)}
				if kind.Measure == measureEnergy {
					sample.Instance = f.instanceAt(given, kind.Name, at)
				}
				out = append(out, sample)
			}
		}
		for index, given := range f.doc.VMs {
			if !f.vmSampled(given, at) {
				continue
			}
			for _, kind := range f.doc.Counters {
				if kind.Asset == "host" || kind.Asset == "estimate" && given.Watts == 0 {
					continue
				}
				out = append(out, vmhistory.SourceSample{Asset: given.ID, Counter: kind.Name, Unit: kind.Unit, Interval: interval, At: at, Value: vmValue(given, index, kind.Measure, at)})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Asset != b.Asset {
			return a.Asset < b.Asset
		}
		if a.Counter != b.Counter {
			return a.Counter < b.Counter
		}
		if a.Instance != b.Instance {
			return a.Instance < b.Instance
		}
		return a.At.Before(b.At)
	})
	return out
}

func (f *fixture) inventory(at time.Time) []vmhistory.SourceAsset {
	var out []vmhistory.SourceAsset
	for _, given := range f.doc.Hosts {
		power := "poweredOn"
		if !f.upThrough(given.ID, at.Add(-time.Nanosecond), at) {
			power = "poweredOff"
		}
		out = append(out, vmhistory.SourceAsset{ID: given.ID, Kind: vmhistory.Host, InstanceUUID: given.UUID, CPUs: given.CPUs, Memory: given.Memory, PowerState: power,
			BootTime: f.bootAt(given, at), Created: given.Created})
	}
	for _, given := range f.doc.VMs {
		state, alive := f.vmAt(given, at)
		if !alive {
			continue
		}
		power := "poweredOn"
		if !f.upThrough(state.host, at.Add(-time.Nanosecond), at) {
			power = "poweredOff"
		}
		out = append(out, vmhistory.SourceAsset{ID: given.ID, Kind: vmhistory.VM, InstanceUUID: given.UUID, Host: state.host, CPUs: state.cpus, Memory: state.memory,
			Disk: given.Disk, Organization: given.Organization, PowerState: power, Created: given.Created})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (f *fixture) events(from, to time.Time) []vmhistory.SourceEvent {
	var out []vmhistory.SourceEvent
	for _, given := range f.doc.Events {
		if given.At.Before(from) || !given.At.Before(to) {
			continue
		}
		out = append(out, vmhistory.SourceEvent{Key: given.Key, At: given.At, Type: given.Type, Asset: given.Asset, Host: given.Host, FromHost: given.FromHost, CPUs: given.CPUs,
			Memory: given.Memory, BootTime: given.BootTime})
	}
	return out
}
