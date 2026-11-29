package organizations

func (r *Registry) Snapshot(workspaceID string) (Workspace, map[string]Party, error) {
	if !validID(workspaceID) {
		return Workspace{}, nil, ErrInvalid
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	found := r.workspaces[workspaceID]
	if found.version == 0 {
		return Workspace{}, nil, ErrNotFound
	}
	ids := r.partyIndex[workspaceID]
	parties := make(map[string]Party, len(ids))
	for _, id := range ids {
		parties[id] = r.parties[scoped{workspaceID, id}].value
	}
	return found.value, parties, nil
}
