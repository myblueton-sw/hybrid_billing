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

func collectedPlacement(spec Placement) (*placement, Origin, bool) {
	if !spec.Basis.collected() {
		return nil, Origin{}, false
	}
	origin, delivery := delivered(spec.Origins)
	made, formed := placementOf(spec)
	return made, origin, delivery && formed
}

func (r *Registry) PutPlacement(workspaceID, name string, spec Placement) (State, error) {
	_, state, err := r.putPlacement(workspaceID, name, spec)
	return state, err
}

func (r *Registry) putPlacement(workspaceID, name string, spec Placement) (string, State, error) {
	now, built := r.tick()
	made, origin, formed := collectedPlacement(spec)
	if !built || !validID(workspaceID) || !validID(name) || !formed {
		return "", "", ErrInvalid
	}
	if r.stopped() {
		return "", "", ErrJournal
	}
	check := r.judge(workspaceID)
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	u := &undo{}
	kind, state, err := r.storeCollectedPlacement(sources[name], made, origin, now, check, u)
	if err != nil || kind == "" {
		return kind, state, err
	}
	stored := made.spec
	stored.Origins = []Origin{origin}
	return kind, state, r.commit(workspaceID, u, Op{Kind: kind, At: now, Workspace: workspaceID, Source: name, Placement: &stored})
}

func (r *Registry) storeCollectedPlacement(home *source, made *placement, origin Origin, now time.Time, check *judge, u *undo) (string, State, error) {
	if home == nil || home.assets[made.spec.VM] == nil || home.assets[made.spec.Host] == nil {
		return "", "", ErrNotFound
	}
	if earlier := home.placements[made.spec.ID]; earlier != nil {
		if earlier.print != made.print {
			return "", "", ErrConflict
		}
		if origins, added := check.add(earlier.spec.Origins, origin); added && earlier.state == Live {
			before := earlier.spec.Origins
			u.push(func() { earlier.spec.Origins = before })
			earlier.spec.Origins = origins
			home.markPair(earlier.vm, earlier.host, u)
			return OpOriginAdd, earlier.state, nil
		}
		return "", earlier.state, nil
	}
	state, err := r.storePlacement(home, made, now, false, u)
	if err != nil {
		return "", "", err
	}
	return OpPlacement, state, nil
}

func (r *Registry) storePlacement(home *source, made *placement, now time.Time, dry bool, u *undo) (State, error) {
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
	if u != nil {
		previous, hosting := append([]*placement(nil), vm.on...), host.hosting
		u.push(func() {
			vm.on, host.hosting = previous, hosting
			vm.placed--
			delete(home.placements, made.spec.ID)
		})
	}
	made.vm, made.host = vm, host
	vm.placed++
	vm.on = append(vm.on, nil)
	copy(vm.on[position+1:], vm.on[position:])
	vm.on[position] = made
	host.hosting = append(host.hosting, made)
	home.placements[made.spec.ID] = made
	home.markPair(vm, host, u)
	return Live, nil
}

func (r *Registry) VoidPlacement(workspaceID, name, id string, reason VoidReason) (State, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !reason.known() {
		return "", ErrInvalid
	}
	if r.stopped() {
		return "", ErrJournal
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
	if err := r.commit(workspaceID, nil, Op{Kind: OpPlacementVoid, At: now, Workspace: workspaceID, Source: name, ID: id, Void: reason}); err != nil {
		return "", err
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
