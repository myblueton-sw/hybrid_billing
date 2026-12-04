package fx

import "sort"

func (r *Registry) findSnapshot(workspace, id string) (*stored, error) {
	s := r.workspaces[workspace]
	if s == nil || s.snapshots[id] == nil {
		return nil, ErrNotFound
	}
	return s.snapshots[id], nil
}

func (r *Registry) ReleaseSnapshot(workspace, id, releaser, reference string) (Snapshot, error) {
	if !validID(workspace) || !validID(id) || !validID(releaser) || !validID(reference) {
		return Snapshot{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return Snapshot{}, err
	}
	if made := st.snapshot.Release; made != nil {
		if made.Releaser != releaser || made.Reference != reference {
			return Snapshot{}, ErrConflict
		}
		if st.snapshot.State == SnapshotReleased {
			return copySnapshot(st.snapshot), nil
		}
		return Snapshot{}, ErrRejected
	}
	if st.snapshot.State != SnapshotPrepared || releaser == st.snapshot.Preparer || st.snapshot.Request != nil && st.snapshot.Request.Request != reference {
		return Snapshot{}, ErrRejected
	}
	s := r.workspaces[workspace]
	entries, _, _, err := r.resolveAll(s, st.needs, now)
	if err != nil {
		return Snapshot{}, err
	}
	if contentDigest(workspace, entries) != st.snapshot.ContentDigest {
		return Snapshot{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpSnapshotRelease, At: now, Workspace: workspace, ID: id, Actor: releaser, Reference: reference}); err != nil {
		return Snapshot{}, err
	}
	fp := r.footprintOf(s, st.needs)
	st.snapshot.State = SnapshotReleased
	st.snapshot.Release = &Release{Releaser: releaser, Reference: reference, At: now}
	s.attach(id, fp)
	return copySnapshot(st.snapshot), nil
}

func (r *Registry) WithdrawSnapshot(workspace, id, withdrawer, reason string) (Snapshot, error) {
	if !validID(workspace) || !validID(id) || !validID(withdrawer) || !snapshotReason[reason] {
		return Snapshot{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return Snapshot{}, err
	}
	if made := st.snapshot.Withdrawal; made != nil {
		if made.Withdrawer != withdrawer || made.Reason != reason {
			return Snapshot{}, ErrConflict
		}
		return copySnapshot(st.snapshot), nil
	}
	if err := r.note(Op{Kind: OpSnapshotWithdrawal, At: now, Workspace: workspace, ID: id, Actor: withdrawer, Reason: reason}); err != nil {
		return Snapshot{}, err
	}
	st.snapshot.State = SnapshotWithdrawn
	st.snapshot.Withdrawal = &Withdrawal{Withdrawer: withdrawer, Reason: reason, At: now}
	r.workspaces[workspace].detach(id)
	return copySnapshot(st.snapshot), nil
}

func changedNeeds(workspace string, before, after []Entry) []string {
	changed := []string{}
	for index := range before {
		if contentDigest(workspace, before[index:index+1]) != contentDigest(workspace, after[index:index+1]) {
			changed = append(changed, before[index].Need.ID)
		}
	}
	return changed
}

func (r *Registry) Recheck(workspace, id string) (RecheckResult, error) {
	if !validID(workspace) || !validID(id) {
		return RecheckResult{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return RecheckResult{}, err
	}
	if st.snapshot.State != SnapshotRecheckPending {
		return RecheckResult{}, ErrRejected
	}
	entries, _, _, err := r.resolveAll(r.workspaces[workspace], st.needs, now)
	if err != nil {
		return RecheckResult{}, err
	}
	return RecheckResult{ContentDigest: contentDigest(workspace, entries), Changed: changedNeeds(workspace, st.snapshot.Entries, entries), Mark: st.snapshot.Mark}, nil
}

func (r *Registry) ClearRecheck(workspace, id string, mark int) (Snapshot, error) {
	if !validID(workspace) || !validID(id) || mark < 1 {
		return Snapshot{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return Snapshot{}, err
	}
	if st.snapshot.State == SnapshotReleased && st.snapshot.Mark == mark {
		return copySnapshot(st.snapshot), nil
	}
	if st.snapshot.State != SnapshotRecheckPending {
		return Snapshot{}, ErrRejected
	}
	if st.snapshot.Mark != mark {
		return Snapshot{}, ErrConflict
	}
	s := r.workspaces[workspace]
	entries, _, _, err := r.resolveAll(s, st.needs, now)
	if err != nil {
		return Snapshot{}, err
	}
	if contentDigest(workspace, entries) != st.snapshot.ContentDigest {
		return Snapshot{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpRecheckClear, At: now, Workspace: workspace, ID: id, Number: mark}); err != nil {
		return Snapshot{}, err
	}
	fp := r.footprintOf(s, st.needs)
	s.detach(id)
	st.snapshot.State = SnapshotReleased
	s.attach(id, fp)
	return copySnapshot(st.snapshot), nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func (r *Registry) MarkStale(workspace, id string, mark int, changed []string) (Snapshot, error) {
	if len(changed) > r.limits.Needs {
		return Snapshot{}, ErrLimit
	}
	seen := map[string]bool{}
	for _, need := range changed {
		if !validID(need) || seen[need] {
			return Snapshot{}, ErrInvalid
		}
		seen[need] = true
	}
	if !validID(workspace) || !validID(id) || mark < 1 || len(changed) == 0 {
		return Snapshot{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return Snapshot{}, err
	}
	known := map[string]bool{}
	for _, need := range st.needs {
		known[need.ID] = true
	}
	for _, need := range changed {
		if !known[need] {
			return Snapshot{}, ErrNotFound
		}
	}
	if st.snapshot.State == SnapshotStale {
		if st.snapshot.Mark != mark || !sameStrings(st.snapshot.Changed, changed) {
			return Snapshot{}, ErrConflict
		}
		return copySnapshot(st.snapshot), nil
	}
	if st.snapshot.State != SnapshotRecheckPending {
		return Snapshot{}, ErrRejected
	}
	if st.snapshot.Mark != mark {
		return Snapshot{}, ErrConflict
	}
	entries, _, _, err := r.resolveAll(r.workspaces[workspace], st.needs, now)
	if err != nil {
		return Snapshot{}, err
	}
	if !sameStrings(changedNeeds(workspace, st.snapshot.Entries, entries), changed) {
		return Snapshot{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpSnapshotStale, At: now, Workspace: workspace, ID: id, Number: mark, Changed: append([]string{}, changed...)}); err != nil {
		return Snapshot{}, err
	}
	st.snapshot.State = SnapshotStale
	st.snapshot.Changed = append([]string{}, changed...)
	r.workspaces[workspace].detach(id)
	return copySnapshot(st.snapshot), nil
}

func (r *Registry) RecheckPending(workspace string) ([]Pending, error) {
	if !validID(workspace) {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	out := []Pending{}
	s := r.workspaces[workspace]
	if s == nil {
		return out, nil
	}
	for id, st := range s.snapshots {
		if st.snapshot.State == SnapshotRecheckPending {
			out = append(out, Pending{Snapshot: id, Mark: st.snapshot.Mark})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Snapshot < out[b].Snapshot })
	return out, nil
}
