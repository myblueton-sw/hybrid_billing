package normalize

import (
	"errors"
	"fmt"
)

var (
	ErrSubjectMismatch        = fmt.Errorf("subject_mismatch: %w", ErrRejected)
	ErrManifestNotLatest      = fmt.Errorf("manifest_not_latest: %w", ErrRejected)
	ErrOriginalsUnavailable   = fmt.Errorf("originals_unavailable: %w", ErrRejected)
	ErrRecordMismatch         = fmt.Errorf("record_mismatch: %w", ErrRejected)
	ErrCollectionNotCountable = fmt.Errorf("collection_not_countable: %w", ErrRejected)
	ErrInputsUnavailable      = fmt.Errorf("inputs_unavailable: %w", ErrRejected)
)

const (
	SubjectMismatch        = "subject_mismatch"
	ManifestNotLatest      = "manifest_not_latest"
	OriginalsUnavailable   = "originals_unavailable"
	RecordMismatch         = "record_mismatch"
	CollectionNotCountable = "collection_not_countable"
	InputsUnavailable      = "inputs_unavailable"
)

type Subject struct {
	WorkspaceID string
	Provider    string
	Scope       string
	Period      string
}

type LinkState struct {
	Collection string
	Effective  bool
	Countable  bool
	Stale      bool
}

type ManifestState struct {
	Number               uint64
	Latest               uint64
	Records              int
	OriginalsUnavailable bool
	Links                []LinkState
	Holds                func(key RowKey, digest string) bool `json:"-"`
	Evaluation           []string                             `json:",omitempty"`
}

type Inputs interface {
	Manifest(at Subject, number uint64) (ManifestState, error)
}

var ErrManifestMissing = errors.New("the manifest does not exist for this subject")

func (r *Registry) UseInputs(inputs Inputs) error {
	if r == nil || !r.built || inputs == nil {
		return ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.inputs != nil {
		return ErrConflict
	}
	r.inputs = inputs
	return nil
}

func (r *Registry) currentInputs() Inputs {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.inputs
}

func subjectOf(spec RunSpec) Subject {
	return Subject{WorkspaceID: spec.WorkspaceID, Provider: spec.Mapping.Provider, Scope: spec.Input.Scope, Period: spec.Input.Period}
}

func copiedState(state ManifestState) ManifestState {
	state.Links = append([]LinkState(nil), state.Links...)
	state.Evaluation = append([]string(nil), state.Evaluation...)
	return state
}

func (r *Registry) inspect(spec RunSpec) (ManifestState, string, error) {
	r.mu.Lock()
	inputs, replaying, replayed := r.inputs, r.replaying.Load(), r.replayed
	r.mu.Unlock()
	var state ManifestState
	var err error
	switch {
	case replaying && replayed == nil:
		return ManifestState{}, InputsUnavailable, ErrInputsUnavailable
	case replaying:
		state = *replayed
	case inputs == nil:
		return ManifestState{}, InputsUnavailable, ErrInputsUnavailable
	default:
		state, err = inputs.Manifest(subjectOf(spec), spec.Input.Manifest)
	}
	switch {
	case errors.Is(err, ErrManifestMissing):
		return ManifestState{}, SubjectMismatch, ErrSubjectMismatch
	case err != nil:
		return ManifestState{}, InputsUnavailable, ErrInputsUnavailable
	}
	state = copiedState(state)
	switch {
	case state.Number != spec.Input.Manifest:
		return state, SubjectMismatch, ErrSubjectMismatch
	case state.Latest != state.Number:
		return state, ManifestNotLatest, ErrManifestNotLatest
	case state.OriginalsUnavailable:
		return state, OriginalsUnavailable, ErrOriginalsUnavailable
	case state.Records != spec.Rows:
		return state, RecordMismatch, ErrRecordMismatch
	}
	for _, link := range state.Links {
		if !link.Effective || !link.Countable || link.Stale {
			return state, CollectionNotCountable, ErrCollectionNotCountable
		}
	}
	return state, "", nil
}

func (r *Registry) Recheck(workspaceID, id string) (ManifestState, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return ManifestState{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ManifestState{}, ErrNotFound
	}
	held := ws.runs[id]
	if held == nil {
		ws.mu.Unlock()
		return ManifestState{}, ErrNotFound
	}
	spec := held.spec
	ws.mu.Unlock()
	state, _, err := r.inspect(spec)
	return state, err
}

func (r *Registry) Recorded(workspaceID, id string) (ManifestState, *ManifestState, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return ManifestState{}, nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ManifestState{}, nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return ManifestState{}, nil, ErrNotFound
	}
	var closed *ManifestState
	if held.closedInputs != nil {
		state := copiedState(*held.closedInputs)
		closed = &state
	}
	return copiedState(held.openedInputs), closed, nil
}
