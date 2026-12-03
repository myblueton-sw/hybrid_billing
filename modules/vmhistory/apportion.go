package vmhistory

import (
	"math/big"
	"slices"
	"sort"
	"time"
)

const (
	HostIncomplete      = "host_incomplete"
	HostCapacityUnknown = "host_capacity_unknown"
	VMIncomplete        = "vm_incomplete"
)

type portion struct {
	vm     string
	bearer string
	weight *big.Int
	share  *big.Int
}

type grain struct {
	from     time.Time
	energy   *big.Int
	capacity *big.Int
	portions []portion
	idle     *big.Int
}

type apportioned struct {
	grains   []grain
	blockers map[string]bool
}

func payable(result string) bool { return result == Complete || result == Settled }

func cpuIntegral(given Configuration) (*big.Int, bool) {
	total := new(big.Int)
	entries := slices.Clone(given.Entries)
	if given.None != nil {
		entries = append(entries, *given.None)
	}
	for _, entry := range entries {
		value, formed := new(big.Int).SetString(entry.CPU.Integral, 10)
		if !formed || entry.CPU.NotStatedSeconds != 0 {
			return nil, false
		}
		total.Add(total, value)
	}
	return total, true
}

func temporaryOf(blockers []string) error {
	switch {
	case slices.Contains(blockers, string(Running)):
		return ErrRunning
	case slices.Contains(blockers, string(Unavailable)):
		return ErrUnavailable
	}
	return nil
}

func (out apportioned) block(reasons ...string) {
	for _, reason := range reasons {
		out.blockers[reason] = true
	}
}

func (out apportioned) blocked() []string {
	list := make([]string, 0, len(out.blockers))
	for reason := range out.blockers {
		list = append(list, reason)
	}
	sort.Strings(list)
	return list
}

func temporaries(reasons []string) []string {
	var out []string
	for _, reason := range reasons {
		if reason == string(Running) || reason == string(Unavailable) {
			out = append(out, reason)
		}
	}
	return out
}

func (home *source) weigh(vm *asset, from, to time.Time, weights map[[2]string]*big.Int, out apportioned) bool {
	var covered []stretch
	first := sort.Search(len(vm.live), func(index int) bool { return vm.live[index].spec.To.After(from) })
	for _, held := range vm.live[first:] {
		if !held.spec.From.Before(to) {
			break
		}
		part := stretch{from: later(held.spec.From, from), to: earlier(held.spec.To, to)}
		if held.cpus == nil {
			out.block(VMIncomplete)
			return false
		}
		covered = append(covered, part)
		pieces := []mapped{{stretch: part}}
		if key := held.spec.Organization; key != "" {
			found, whole := home.mappedOver(key, part.from, part.to)
			if !whole {
				out.block(OrganisationUnmapped)
				return false
			}
			pieces = found
		}
		for _, each := range pieces {
			key := [2]string{vm.spec.ID, each.organization}
			if weights[key] == nil {
				weights[key] = new(big.Int)
			}
			weights[key].Add(weights[key], new(big.Int).Mul(held.cpus, big.NewInt(seconds(each.stretch))))
		}
	}
	if union(covered, from, to) != seconds(stretch{from: from, to: to}) {
		out.block(VMIncomplete)
		return false
	}
	return true
}

func divide(energy *big.Int, weights map[[2]string]*big.Int, capacity *big.Int) ([]portion, *big.Int) {
	keys := make([][2]string, 0, len(weights))
	total := new(big.Int)
	for key, weight := range weights {
		keys = append(keys, key)
		total.Add(total, weight)
	}
	sort.Slice(keys, func(a, b int) bool {
		if keys[a][0] != keys[b][0] {
			return keys[a][0] < keys[b][0]
		}
		return keys[a][1] < keys[b][1]
	})
	divisor := capacity
	if total.Cmp(divisor) > 0 {
		divisor = total
	}
	idle := new(big.Int).Set(energy)
	out := make([]portion, 0, len(keys))
	for _, key := range keys {
		share := new(big.Int)
		if divisor.Sign() > 0 {
			share.Mul(energy, weights[key]).Quo(share, divisor)
		}
		idle.Sub(idle, share)
		out = append(out, portion{vm: key[0], bearer: key[1], weight: new(big.Int).Set(weights[key]), share: share})
	}
	return out, idle
}

func (r *Registry) apportion(workspaceID, name string, home *source, host *asset, from, to time.Time, profile Profile, number int, usable func(*asset) bool) apportioned {
	out := apportioned{blockers: map[string]bool{}}
	size := profile.Granule
	if size <= 0 || !to.After(from) || from.Unix()%size != 0 || to.Unix()%size != 0 {
		out.block(BoundaryNotRead)
		return out
	}
	settings := gaugeFrom(profile, number)
	check := r.judge(workspaceID)
	placed := check.fork()
	step := time.Duration(size) * time.Second
	for at := from; at.Before(to); at = at.Add(step) {
		end := at.Add(step)
		result := r.usageOf(workspaceID, name, home, host, at, end, settings, check)
		if result.Energy.Result == NotApplicable {
			continue
		}
		energy, formed := microOf(result.Energy.Joules, big.NewInt(1))
		switch {
		case !payable(result.Energy.Result):
			out.block(result.Energy.Reasons...)
			out.block(HostIncomplete)
			continue
		case !formed || !result.WindowStart.Equal(at) || !result.WindowEnd.Equal(end):
			out.block(HostIncomplete)
			continue
		}
		capacity, stated := cpuIntegral(result.Configuration)
		if result.Configuration.Result != Complete || !stated {
			out.block(temporaries(result.Configuration.Reasons)...)
			out.block(HostCapacityUnknown)
			continue
		}
		weights := map[[2]string]*big.Int{}
		whole := true
		for _, held := range host.hosting {
			if !held.spec.From.Before(end) || !at.Before(held.spec.To) {
				continue
			}
			placed.note(held.spec.Origins)
			switch {
			case !slices.Contains(profile.Bases, string(held.spec.Basis)):
				out.block(BasisNotBillable)
				whole = false
			case !usable(held.vm):
				out.block(VMIncomplete)
				whole = false
			case !home.weigh(held.vm, later(held.spec.From, at), earlier(held.spec.To, end), weights, out):
				whole = false
			}
		}
		if !whole {
			continue
		}
		portions, idle := divide(energy, weights, capacity)
		out.grains = append(out.grains, grain{from: at, energy: energy, capacity: capacity, portions: portions, idle: idle})
	}
	for _, reason := range placed.reasons() {
		out.block(reason)
		if reason != string(Running) && reason != string(Unavailable) {
			out.block(VMIncomplete)
		}
	}
	return out
}
