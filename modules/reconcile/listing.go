package reconcile

import (
	"fmt"
	"sort"
)

var ErrLinkRequired = fmt.Errorf("%w: document_link_required", ErrRejected)

const (
	LinesCurrent       = "lines_current"
	LinesNotApplicable = "not_applicable"
)

type Option func(*Registry)

func LinkedDocumentRunsOnly() Option {
	return func(r *Registry) { r.linkedOnly = true }
}

type RunID struct {
	ID      string
	Evicted bool
}

func (r *Registry) RunIDs(workspaceID string) ([]RunID, error) {
	if _, err := r.tick(); err != nil {
		return nil, err
	}
	if !validID(workspaceID) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return []RunID{}, nil
	}
	out := make([]RunID, 0, len(ws.runs)+len(ws.gone))
	for id := range ws.runs {
		out = append(out, RunID{ID: id})
	}
	for id := range ws.gone {
		out = append(out, RunID{ID: id, Evicted: true})
	}
	ws.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *Registry) LineStanding(workspaceID, id string) (string, error) {
	if _, err := r.tick(); err != nil {
		return "", err
	}
	if !validID(workspaceID) || !validID(id) {
		return "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	held := ws.runs[id]
	if held == nil {
		defer ws.mu.Unlock()
		return "", ws.missing(id)
	}
	applicable := held.link != nil && held.state == Closed
	ws.mu.Unlock()
	if !applicable {
		return LinesNotApplicable, nil
	}
	if standing := r.lineStanding(workspaceID, id); standing != "" {
		return standing, nil
	}
	return LinesCurrent, nil
}
