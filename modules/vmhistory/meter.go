package vmhistory

import (
	"slices"
	"sort"
	"strings"
)

type meterGroup struct {
	spec   MeterGroup
	print  string
	owner  *asset
	state  State
	reason VoidReason
}

func (owner *asset) epochFits(spec Counter) bool {
	if spec.Meter == "" {
		return true
	}
	for _, other := range owner.counters {
		if other.state == Live && other.spec.Meter == spec.Meter && !spec.epochOf(other.spec) {
			return false
		}
	}
	return true
}

func (owner *asset) epochsApart(meter *counter, next []*reading) bool {
	from, to, held := reachOf(meter.spec, next)
	if meter.spec.Meter == "" || !held {
		return true
	}
	for _, other := range owner.counters {
		if other == meter || other.state != Live || other.spec.Meter != meter.spec.Meter {
			continue
		}
		if first, last, present := other.reach(); present && !apart(from, to, first, last) {
			return false
		}
	}
	return true
}

func (owner *asset) additive() map[*counter]string {
	out := map[*counter]string{}
	for _, group := range owner.groups {
		if group.state != Live || !group.spec.Additive {
			continue
		}
		for _, meter := range owner.counters {
			if slices.Contains(group.spec.Members, meter.spec.ID) {
				out[meter] = group.spec.ID
			}
		}
	}
	return out
}

func (spec MeterGroup) canonical(limits Limits) (MeterGroup, bool) {
	if !validID(spec.ID) || !validID(spec.Asset) || !slices.Contains([]string{GroupEnergy, GroupCPUUsed, GroupMemoryUsed}, spec.Group) || len(spec.Members) < 2 || len(spec.Members) > limits.Counters {
		return MeterGroup{}, false
	}
	made := spec
	made.Members = append([]string(nil), spec.Members...)
	sort.Strings(made.Members)
	for index, member := range made.Members {
		if !validID(member) || index > 0 && made.Members[index-1] == member {
			return MeterGroup{}, false
		}
	}
	return made, true
}

func (r *Registry) PutMeterGroup(workspaceID, name string, spec MeterGroup) (State, error) {
	_, built := r.tick()
	made, formed := spec.canonical(r.limits)
	if !built || !validID(workspaceID) || !validID(name) || !formed {
		return "", ErrInvalid
	}
	print := join(made.Asset, made.Group, strings.Join(made.Members, ","), map[bool]string{true: "additive", false: "parallel"}[made.Additive])
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[made.Asset] == nil {
		return "", ErrNotFound
	}
	owner := home.assets[made.Asset]
	if earlier := home.groups[made.ID]; earlier != nil {
		if earlier.print != print {
			return "", ErrConflict
		}
		return earlier.state, nil
	}
	for _, member := range made.Members {
		meter := home.counters[member]
		switch {
		case meter == nil:
			return "", ErrNotFound
		case meter.owner != owner || meter.state != Live || meter.spec.Role != RolePrimary || meter.spec.Quantity.group() != made.Group:
			return "", ErrRejected
		}
		for _, other := range owner.groups {
			if other.state == Live && slices.Contains(other.spec.Members, member) {
				return "", ErrRejected
			}
		}
	}
	if len(owner.groups) >= r.limits.Counters {
		return "", ErrLimit
	}
	held := &meterGroup{spec: made, print: print, owner: owner, state: Live}
	owner.groups = append(owner.groups, held)
	home.groups[made.ID] = held
	home.touch(owner)
	return Live, nil
}

func (r *Registry) VoidMeterGroup(workspaceID, name, id string, reason VoidReason) (State, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !reason.known() {
		return "", ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.groups[id] == nil {
		return "", ErrNotFound
	}
	held := home.groups[id]
	if held.state == Voided {
		if held.reason != reason {
			return "", ErrConflict
		}
		return Voided, nil
	}
	held.state, held.reason = Voided, reason
	home.touch(held.owner)
	return Voided, nil
}

func (r *Registry) MeterGroups(workspaceID, name, id string) ([]MeterGroupView, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[id] == nil {
		return nil, ErrNotFound
	}
	out := make([]MeterGroupView, 0, len(home.assets[id].groups))
	for _, held := range home.assets[id].groups {
		spec := held.spec
		spec.Members = append([]string(nil), held.spec.Members...)
		out = append(out, MeterGroupView{Group: spec, State: held.state})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Group.ID < out[b].Group.ID })
	return out, nil
}
