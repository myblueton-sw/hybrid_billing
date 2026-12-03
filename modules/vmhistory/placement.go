package vmhistory

import (
	"sort"
	"time"
)

type placement struct {
	spec   Placement
	print  string
	vm     *asset
	host   *asset
	state  State
	reason VoidReason
}

func placementOf(spec Placement) (*placement, bool) {
	if !validID(spec.ID) || !validID(spec.VM) || !validID(spec.Host) || spec.VM == spec.Host || !instant(spec.From) || !instant(spec.To) || !spec.To.After(spec.From) {
		return nil, false
	}
	made := &placement{spec: spec, state: Live}
	made.spec.From, made.spec.To = spec.From.UTC().Round(0), spec.To.UTC().Round(0)
	made.spec.Origins = copyOrigins(spec.Origins)
	made.print = join(spec.VM, spec.Host, stamp(made.spec.From), stamp(made.spec.To), string(spec.Basis))
	return made, true
}

func (owner *asset) placementsWithin(revised *asset) bool {
	if len(owner.on) > 0 && revised.spec.Kind != VM || len(owner.hosting) > 0 && revised.spec.Kind != Host {
		return false
	}
	for _, held := range append(append([]*placement(nil), owner.on...), owner.hosting...) {
		if !revised.holds(held.spec.From, held.spec.To) {
			return false
		}
	}
	return true
}

func (r *Registry) PutPlacement(workspaceID, name string, spec Placement) (State, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !spec.Basis.collected() {
		return "", ErrInvalid
	}
	origin, delivery := delivered(spec.Origins)
	made, formed := placementOf(spec)
	if !delivery || !formed {
		return "", ErrInvalid
	}
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.assets[spec.VM] == nil || home.assets[spec.Host] == nil {
		return "", ErrNotFound
	}
	if earlier := home.placements[spec.ID]; earlier != nil {
		if earlier.print != made.print {
			return "", ErrConflict
		}
		if origins, added := check.add(earlier.spec.Origins, origin); added && earlier.state == Live {
			earlier.spec.Origins = origins
			home.touch(earlier.vm)
			earlier.host.change = home.sequence
		}
		return earlier.state, nil
	}
	return r.storePlacement(home, made, now, false)
}

func (r *Registry) storePlacement(home *source, made *placement, now time.Time, dry bool) (State, error) {
	vm, host := home.assets[made.spec.VM], home.assets[made.spec.Host]
	from, to := made.spec.From, made.spec.To
	if vm.spec.Kind != VM || host.spec.Kind != Host || !vm.holds(from, to) || !host.holds(from, to) || to.After(now) {
		return "", ErrRejected
	}
	position := sort.Search(len(vm.on), func(index int) bool { return vm.on[index].spec.To.After(from) })
	if position < len(vm.on) && vm.on[position].spec.From.Before(to) {
		return "", ErrRejected
	}
	if vm.placed >= r.limits.Placements {
		return "", ErrLimit
	}
	if dry {
		return Live, nil
	}
	made.vm, made.host = vm, host
	vm.placed++
	vm.on = append(vm.on, nil)
	copy(vm.on[position+1:], vm.on[position:])
	vm.on[position] = made
	host.hosting = append(host.hosting, made)
	home.placements[made.spec.ID] = made
	home.touch(vm)
	host.change = home.sequence
	return Live, nil
}

func (r *Registry) VoidPlacement(workspaceID, name, id string, reason VoidReason) (State, error) {
	_, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !reason.known() {
		return "", ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.placements[id] == nil {
		return "", ErrNotFound
	}
	held := home.placements[id]
	if held.state == Voided {
		if held.reason != reason {
			return "", ErrConflict
		}
		return Voided, nil
	}
	if proposed(held.spec.Origins) {
		return "", ErrRejected
	}
	home.voidPlacement(held, reason)
	return Voided, nil
}

func without(list []*placement, held *placement) []*placement {
	out := list[:0]
	for _, other := range list {
		if other != held {
			out = append(out, other)
		}
	}
	return out
}

func (home *source) voidPlacement(held *placement, reason VoidReason) {
	held.vm.on = without(held.vm.on, held)
	held.host.hosting = without(held.host.hosting, held)
	held.state, held.reason = Voided, reason
	home.touch(held.vm)
	held.host.change = home.sequence
}

func (r *Registry) Placements(workspaceID, name, id string, after time.Time, limit int) (PlacementPage, error) {
	home, owner, unlock, err := r.owner(workspaceID, name, id, after.IsZero() || instant(after), limit)
	defer unlock()
	if err != nil {
		return PlacementPage{}, err
	}
	first := 0
	if !after.IsZero() {
		first = sort.Search(len(owner.on), func(index int) bool { return owner.on[index].spec.From.After(after) })
	}
	out := PlacementPage{Sequence: home.sequence, Change: owner.change}
	for _, held := range owner.on[first:] {
		if len(out.Items) == limit {
			out.More = true
			break
		}
		spec := held.spec
		spec.Origins = copyOrigins(spec.Origins)
		out.Items = append(out.Items, spec)
	}
	return out, nil
}
