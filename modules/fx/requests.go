package fx

func (r *Registry) RecordPolicyRequest(workspace, id string, number int, request, requester string) (VersionView, error) {
	if !validID(workspace) || !validID(id) || number < 1 || number > maxVersion || !validID(request) || !validID(requester) {
		return VersionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	v, err := r.findVersion(workspace, id, number)
	if err != nil {
		return VersionView{}, err
	}
	if v.request != nil && v.request.Request == request && v.request.Requester == requester {
		return viewVersion(v), nil
	}
	if v.approval != nil || v.withdrawal != nil || v.request != nil {
		return VersionView{}, ErrRejected
	}
	if v.requests >= maxRequests {
		return VersionView{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpApprovalRequest, At: now, Workspace: workspace, ID: id, Number: number, Reference: request, Actor: requester}); err != nil {
		return VersionView{}, err
	}
	v.request = &Requested{Request: request, Requester: requester, At: now}
	v.requests++
	return viewVersion(v), nil
}

func (r *Registry) ResetPolicyRequest(workspace, id string, number int, request, actor string) (VersionView, error) {
	if !validID(workspace) || !validID(id) || number < 1 || number > maxVersion || !validID(request) || !validID(actor) {
		return VersionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	v, err := r.findVersion(workspace, id, number)
	if err != nil {
		return VersionView{}, err
	}
	if v.approval != nil || v.request == nil || v.request.Request != request {
		return VersionView{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpApprovalReset, At: now, Workspace: workspace, ID: id, Number: number, Reference: request, Actor: actor}); err != nil {
		return VersionView{}, err
	}
	v.request = nil
	return viewVersion(v), nil
}

func (r *Registry) RecordSnapshotRequest(workspace, id, request, requester string) (Snapshot, error) {
	if !validID(workspace) || !validID(id) || !validID(request) || !validID(requester) {
		return Snapshot{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return Snapshot{}, err
	}
	snap := &st.snapshot
	if snap.Request != nil && snap.Request.Request == request && snap.Request.Requester == requester {
		return copySnapshot(*snap), nil
	}
	if snap.State != SnapshotPrepared || snap.Request != nil {
		return Snapshot{}, ErrRejected
	}
	if snap.Requests >= maxRequests {
		return Snapshot{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpApprovalRequest, At: now, Workspace: workspace, ID: id, Reference: request, Actor: requester}); err != nil {
		return Snapshot{}, err
	}
	snap.Request = &Requested{Request: request, Requester: requester, At: now}
	snap.Requests++
	return copySnapshot(*snap), nil
}

func (r *Registry) ResetSnapshotRequest(workspace, id, request, actor string) (Snapshot, error) {
	if !validID(workspace) || !validID(id) || !validID(request) || !validID(actor) {
		return Snapshot{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return Snapshot{}, err
	}
	snap := &st.snapshot
	if snap.State != SnapshotPrepared || snap.Request == nil || snap.Request.Request != request {
		return Snapshot{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpApprovalReset, At: now, Workspace: workspace, ID: id, Reference: request, Actor: actor}); err != nil {
		return Snapshot{}, err
	}
	snap.Request = nil
	return copySnapshot(*snap), nil
}

func (r *Registry) Check(workspace, id string) (RecheckResult, error) {
	if !validID(workspace) || !validID(id) {
		return RecheckResult{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	st, err := r.findSnapshot(workspace, id)
	if err != nil {
		return RecheckResult{}, err
	}
	if st.snapshot.State == SnapshotWithdrawn {
		return RecheckResult{}, ErrRejected
	}
	entries, _, _, err := r.resolveAll(r.workspaces[workspace], st.needs, now)
	if err != nil {
		return RecheckResult{}, err
	}
	return RecheckResult{ContentDigest: contentDigest(workspace, entries), Changed: changedNeeds(workspace, st.snapshot.Entries, entries), Mark: st.snapshot.Mark}, nil
}
