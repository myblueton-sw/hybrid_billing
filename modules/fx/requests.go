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
