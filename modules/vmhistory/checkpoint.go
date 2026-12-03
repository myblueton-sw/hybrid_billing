package vmhistory

import (
	"errors"
	"slices"
	"time"
)

const (
	OpCheckpoint = "checkpoint"

	maxCheckpointSpan = daySeconds * time.Second
)

type Checkpoint struct {
	Stream     Stream    `json:"stream,omitempty"`
	From       time.Time `json:"from,omitempty"`
	To         time.Time `json:"to,omitempty"`
	Collection string    `json:"collection,omitempty"`
	Expired    bool      `json:"expired,omitempty"`
	Rebased    bool      `json:"rebased,omitempty"`
}

func (s Stream) known() bool {
	return s == StreamInventory || s == StreamEvents || s == StreamSamples
}

func (c Checkpoint) formed() bool {
	return c.Stream.known() && instant(c.From) && instant(c.To) && c.To.After(c.From) && c.To.Sub(c.From) <= maxCheckpointSpan && validID(c.Collection)
}

func (c Checkpoint) normal() Checkpoint {
	c.From, c.To = c.From.UTC().Round(0), c.To.UTC().Round(0)
	return c
}

type marks struct {
	latest  map[string]Checkpoint
	expired map[string][]Checkpoint
}

func markKey(name string, stream Stream) string { return join(name, string(stream)) }

func (r *Registry) marksOf(workspaceID string) *marks {
	held := r.marks[workspaceID]
	if held == nil {
		held = &marks{latest: map[string]Checkpoint{}, expired: map[string][]Checkpoint{}}
		r.marks[workspaceID] = held
	}
	return held
}

func (r *Registry) Admit(workspaceID string) error {
	now, built := r.tick()
	if !built || !validID(workspaceID) {
		return ErrInvalid
	}
	if r.stopped() {
		return ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	unlock()
	if sources != nil {
		return nil
	}
	_, unlock, err := r.admitAt(workspaceID, now)
	unlock()
	return err
}

func (r *Registry) PutCheckpoint(workspaceID, name string, stated Checkpoint) (bool, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !stated.formed() {
		return false, ErrInvalid
	}
	if r.stopped() {
		return false, ErrJournal
	}
	given := stated.normal()
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return false, ErrNotFound
	}
	key := markKey(name, given.Stream)
	r.mu.Lock()
	var held Checkpoint
	found := false
	if stored := r.marks[workspaceID]; stored != nil {
		held, found = stored.latest[key]
	}
	r.mu.Unlock()
	switch {
	case found && held == given:
		return false, nil
	case found && !given.From.Equal(held.To) && (!given.Rebased || given.Collection == held.Collection):
		return false, ErrRejected
	}
	op := Op{Kind: OpCheckpoint, At: now, Workspace: workspaceID, Source: name, Checkpoint: &given}
	if err := r.commit(workspaceID, nil, op); err != nil {
		return false, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := r.marksOf(workspaceID)
	stored.latest[key] = given
	if given.Expired {
		stored.expired[key] = append(stored.expired[key], given)
	}
	return true, nil
}

func (r *Registry) CheckpointOf(workspaceID, name string, stream Stream) (Checkpoint, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !stream.known() {
		return Checkpoint{}, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	stored := r.marks[workspaceID]
	if stored == nil {
		return Checkpoint{}, ErrNotFound
	}
	held, found := stored.latest[markKey(name, stream)]
	if !found {
		return Checkpoint{}, ErrNotFound
	}
	return held, nil
}

func (r *Registry) ExpiredWindows(workspaceID, name string, stream Stream) ([]Checkpoint, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !stream.known() {
		return nil, ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if stored := r.marks[workspaceID]; stored != nil {
		return slices.Clone(stored.expired[markKey(name, stream)]), nil
	}
	return nil, nil
}

func (r *Registry) replayCheckpoint(op Op) error {
	changed, err := r.PutCheckpoint(op.Workspace, op.Source, *op.Checkpoint)
	if err == nil && !changed {
		return errors.New("the checkpoint record repeats what is stored")
	}
	return err
}
