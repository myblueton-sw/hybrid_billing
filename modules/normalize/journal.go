package normalize

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var ErrJournal = errors.New("the normalization journal failed or does not replay")

const (
	OpSettings        = "settings"
	OpTarget          = "target"
	OpMapping         = "mapping"
	OpPropose         = "adoption_propose"
	OpApprove         = "adoption_approve"
	OpWithdraw        = "adoption_withdraw"
	OpOpen            = "open"
	OpCheck           = "check"
	OpClose           = "close"
	OpAbandon         = "abandon"
	OpDiscard         = "discard"
	OpSupersede       = "supersede"
	OpReplacePropose  = "replacement_propose"
	OpReplaceApprove  = "replacement_approve"
	OpReplaceWithdraw = "replacement_withdraw"
	OpEvict           = "evict"
)

type Settings struct {
	Limits  Limits              `json:"limits"`
	Profile decimal.ProfileSpec `json:"profile"`
}

type Op struct {
	Kind      string         `json:"kind"`
	At        time.Time      `json:"at"`
	Workspace string         `json:"workspace,omitempty"`
	ID        string         `json:"id,omitempty"`
	Settings  *Settings      `json:"settings,omitempty"`
	Target    *Target        `json:"target,omitempty"`
	Key       *MappingKey    `json:"key,omitempty"`
	Expected  uint64         `json:"expected,omitempty"`
	Entries   []Entry        `json:"entries,omitempty"`
	Recorded  bool           `json:"recorded,omitempty"`
	Ignored   []string       `json:"ignored_columns,omitempty"`
	Revision  uint64         `json:"revision,omitempty"`
	Actor     string         `json:"actor,omitempty"`
	Spec      *RunSpec       `json:"spec,omitempty"`
	Inputs    *ManifestState `json:"inputs,omitempty"`
	Chunk     int            `json:"chunk,omitempty"`
	Rows      []Row          `json:"rows,omitempty"`
	Abandon   AbandonReason  `json:"abandon,omitempty"`
	Discard   DiscardReason  `json:"discard,omitempty"`
	Count     *CountKey      `json:"count,omitempty"`
	Gone      []string       `json:"gone,omitempty"`
}

type Recorder interface {
	Record(op Op) error
}

type recorderBox struct{ recorder Recorder }

func (r *Registry) isReplaying() bool { return r.replaying.Load() }

func (r *Registry) note(op Op) error {
	box := r.recorder.Load()
	if r.replaying.Load() || box == nil || box.recorder == nil {
		return nil
	}
	if box.recorder.Record(op) != nil {
		r.failed.Store(true)
		return ErrJournal
	}
	return nil
}

func (r *Registry) Failed() bool { return r != nil && r.failed.Load() }

func (r *Registry) refreshHolds(workspaceID, id string, replaying bool) (func(RowKey, string) bool, error) {
	if replaying {
		return nil, nil
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil
	}
	held := ws.runs[id]
	stale := held != nil && held.state == Open && held.openedInputs.Holds == nil
	var spec RunSpec
	if stale {
		spec = held.spec
	}
	ws.mu.Unlock()
	if !stale {
		return nil, nil
	}
	state, _, err := r.inspect(spec)
	if err != nil {
		return nil, err
	}
	return state.Holds, nil
}

func allowAll(string) bool { return true }

func (r *Registry) replayWith(state *ManifestState) {
	r.mu.Lock()
	r.replayed = state
	r.mu.Unlock()
}

func (r *Registry) apply(op Op) error {
	switch op.Kind {
	case OpTarget:
		if op.Target == nil {
			return ErrInvalid
		}
		return r.DeclareTarget(*op.Target)
	case OpMapping:
		if op.Key == nil {
			return ErrInvalid
		}
		number, err := r.declare(*op.Key, op.Expected, op.Entries, op.Ignored, op.Recorded)
		if err == nil && number != op.Expected+1 {
			return errors.New("the mapping revision differs from the recorded one")
		}
		return err
	case OpPropose:
		if op.Key == nil {
			return ErrInvalid
		}
		_, err := r.ProposeAdoption(op.Workspace, *op.Key, op.Revision, op.Actor)
		return err
	case OpApprove:
		if op.Key == nil {
			return ErrInvalid
		}
		view, err := r.ApproveAdoption(op.Workspace, *op.Key, op.Revision, op.Actor, allowAll)
		if err == nil && view.State != AdoptionAdopted {
			return errors.New("the adoption differs from the recorded one")
		}
		return err
	case OpWithdraw:
		if op.Key == nil {
			return ErrInvalid
		}
		return r.WithdrawAdoption(op.Workspace, *op.Key, op.Revision, op.Actor)
	case OpOpen:
		if op.Spec == nil || op.Inputs == nil {
			return ErrInvalid
		}
		r.replayWith(op.Inputs)
		state, err := r.Open(*op.Spec)
		if err == nil && state != Open {
			return errors.New("the run already existed")
		}
		return err
	case OpCheck:
		_, err := r.Check(op.Workspace, op.ID, op.Chunk, op.Rows)
		return err
	case OpClose:
		if op.Inputs == nil {
			return ErrInvalid
		}
		r.replayWith(op.Inputs)
		state, _, err := r.Close(op.Workspace, op.ID)
		if err == nil && state != Closed {
			return errors.New("the run did not close")
		}
		return err
	case OpAbandon:
		return r.Abandon(op.Workspace, op.ID, op.Abandon)
	case OpDiscard:
		return r.Discard(op.Workspace, op.ID, op.Discard)
	case OpSupersede:
		if op.Count == nil {
			return ErrInvalid
		}
		return r.supersede(op.Workspace, *op.Count, op.ID)
	case OpReplacePropose:
		if op.Count == nil {
			return ErrInvalid
		}
		return r.ProposeReplacement(op.Workspace, *op.Count, op.ID, op.Actor)
	case OpReplaceApprove:
		if op.Count == nil || op.Inputs == nil {
			return ErrInvalid
		}
		r.replayWith(op.Inputs)
		return r.ApproveReplacement(op.Workspace, *op.Count, op.ID, op.Actor, allowAll)
	case OpEvict:
		return r.replayEvict(op.Workspace, op.Gone)
	case OpReplaceWithdraw:
		if op.Count == nil {
			return ErrInvalid
		}
		return r.WithdrawReplacement(op.Workspace, *op.Count, op.ID, op.Actor)
	}
	return ErrInvalid
}

func (r *Registry) supersede(workspaceID string, key CountKey, id string) error {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	current := ws.counted[key]
	if current == nil || current.run != id {
		return errors.New("the counted run differs from the recorded one")
	}
	delete(ws.counted, key)
	delete(ws.conflicts, key)
	ws.superseded[id] = true
	return nil
}

func (r *Registry) halt(format string, args ...any) error {
	r.mu.Lock()
	r.replayed = nil
	r.mu.Unlock()
	r.replaying.Store(false)
	r.failed.Store(true)
	return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
}

func sameSettings(a, b Settings) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func (r *Registry) Restore(ops []Op, recorder Recorder, current Settings) error {
	if r == nil || !r.built {
		return ErrInvalid
	}
	profile, err := decimal.NewProfile(current.Profile)
	if err != nil || !current.Limits.valid() || profile.ID() != r.profile.ID() || profile.Revision() != r.profile.Revision() {
		return ErrInvalid
	}
	r.defs.RLock()
	declared := len(r.mappings) == 0
	r.defs.RUnlock()
	r.mu.Lock()
	fresh := declared && !r.failed.Load() && r.recorder.Load() == nil && len(r.workspaces) == 0
	r.mu.Unlock()
	r.replaying.Store(fresh)
	if !fresh {
		return ErrConflict
	}
	var recorded *Settings
	for index, op := range ops {
		if op.At.IsZero() {
			return r.halt("record %d has no time", index+1)
		}
		r.mu.Lock()
		r.replayAt, r.replayed = op.At, nil
		r.mu.Unlock()
		if op.Kind == OpSettings {
			if op.Settings == nil || !op.Settings.Limits.valid() {
				return r.halt("record %d holds settings that are not valid", index+1)
			}
			held, err := decimal.NewProfile(op.Settings.Profile)
			if err != nil {
				return r.halt("record %d holds a profile that is not valid", index+1)
			}
			r.limits, r.profile, recorded = op.Settings.Limits, held, op.Settings
			continue
		}
		if recorded == nil {
			return r.halt("record %d comes before any settings", index+1)
		}
		if err := r.apply(op); err != nil {
			return r.halt("record %d (%s) does not replay: %v", index+1, op.Kind, err)
		}
	}
	r.mu.Lock()
	r.replayed = nil
	r.mu.Unlock()
	r.replaying.Store(false)
	if err := r.Fits(current.Limits); err != nil {
		return r.halt("the current limits are below what is stored: %v", err)
	}
	r.limits, r.profile = current.Limits, profile
	if recorder == nil {
		return nil
	}
	r.recorder.Store(&recorderBox{recorder: recorder})
	at, ok := r.now()
	if !ok {
		return ErrJournal
	}
	if recorded == nil || !sameSettings(*recorded, current) {
		if err := r.note(Op{Kind: OpSettings, At: at, Settings: &current}); err != nil {
			return err
		}
	}
	r.defs.RLock()
	targets := make([]Target, 0, len(r.targets))
	for _, held := range r.targets {
		stated := held.stated
		stated.Fields = append([]Field(nil), held.stated.Fields...)
		targets = append(targets, stated)
	}
	r.defs.RUnlock()
	for _, stated := range targets {
		if !replayedTarget(ops, stated.ID) {
			if err := r.note(Op{Kind: OpTarget, At: at, Target: &stated}); err != nil {
				return err
			}
		}
	}
	return nil
}

func replayedTarget(ops []Op, id string) bool {
	for _, op := range ops {
		if op.Kind == OpTarget && op.Target != nil && op.Target.ID == id {
			return true
		}
	}
	return false
}

func (r *Registry) Fits(limits Limits) error {
	if !limits.valid() {
		return ErrInvalid
	}
	if r.rows.Load() > int64(limits.TotalRows) {
		return ErrLimit
	}
	r.defs.RLock()
	over := len(r.targets) > limits.Targets || len(r.mappings) > limits.Mappings
	for _, held := range r.mappings {
		over = over || len(held) > limits.Revisions
	}
	r.defs.RUnlock()
	r.mu.Lock()
	spaces := make([]*workspace, 0, len(r.workspaces))
	for _, ws := range r.workspaces {
		spaces = append(spaces, ws)
	}
	over = over || r.active.Load() > int64(limits.Workspaces)
	r.mu.Unlock()
	for _, ws := range spaces {
		ws.mu.Lock()
		over = over || len(ws.runs) > limits.Runs || ws.rows > limits.WorkspaceRows
		for _, held := range ws.runs {
			over = over || held.spec.Rows > limits.Rows || held.spec.Chunks > limits.Chunks
		}
		ws.mu.Unlock()
	}
	if over {
		return ErrLimit
	}
	return nil
}
