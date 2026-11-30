package intake

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

const (
	OpSettings = "settings"
	OpRegister = "register"
	OpStage    = "stage"
	OpVerify   = "verify"
	OpSeal     = "seal"
	OpAbandon  = "abandon"
	OpRetire   = "retire"
	OpPublish  = "publish"
	OpEvict    = "evict"
	OpReattach = "reattach"
	OpWithdraw = "withdraw"
)

type Op struct {
	Kind        string        `json:"kind"`
	At          time.Time     `json:"at"`
	Workspace   string        `json:"workspace,omitempty"`
	ID          string        `json:"id,omitempty"`
	Spec        *Spec         `json:"spec,omitempty"`
	Link        *LinkState    `json:"link,omitempty"`
	Number      int           `json:"number,omitempty"`
	Records     []Record      `json:"records,omitempty"`
	Claim       *Claim        `json:"claim,omitempty"`
	Abandon     AbandonReason `json:"abandon,omitempty"`
	Retire      RetireReason  `json:"retire,omitempty"`
	Subject     *Subject      `json:"subject,omitempty"`
	Expected    uint64        `json:"expected,omitempty"`
	Content     string        `json:"content,omitempty"`
	Attribution string        `json:"attribution,omitempty"`
	Unsealed    time.Duration `json:"unsealed,omitempty"`
	Retention   time.Duration `json:"retention,omitempty"`
	Gone        []Held        `json:"gone,omitempty"`
	Digest      string        `json:"digest,omitempty"`
	Limits      *Limits       `json:"limits,omitempty"`
}

type Recorder interface {
	Record(op Op) error
}

func (r *Registry) note(op Op) error {
	if r.replaying || r.recorder == nil {
		return nil
	}
	if r.recorder.Record(op) != nil {
		r.failed.Store(true)
		return ErrJournal
	}
	return nil
}

func (r *Registry) Failed() bool { return r != nil && r.failed.Load() }

func (r *Registry) halt(format string, args ...any) error {
	r.mu.Lock()
	r.replaying = false
	r.mu.Unlock()
	r.failed.Store(true)
	return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
}

func sameLimits(a, b Limits) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func keepUnless(gone []Held) func(Held) bool {
	listed := map[Held]bool{}
	for _, item := range gone {
		listed[item] = true
	}
	return func(item Held) bool {
		probe := Held{WorkspaceID: item.WorkspaceID, Subject: item.Subject, Artifact: item.Artifact, Manifest: item.Manifest}
		if item.Artifact != "" {
			probe.Subject = Subject{}
		}
		return !listed[probe]
	}
}

func (r *Registry) apply(op Op) error {
	switch op.Kind {
	case OpRegister:
		if op.Spec == nil {
			return ErrInvalid
		}
		r.replayLink = op.Link
		_, _, err := r.Register(*op.Spec)
		r.replayLink = nil
		return err
	case OpStage:
		_, err := r.Stage(op.Workspace, op.ID, op.Number, op.Records)
		return err
	case OpVerify:
		if op.Claim == nil {
			return ErrInvalid
		}
		return r.Verify(op.Workspace, op.ID, *op.Claim)
	case OpSeal:
		_, _, err := r.Seal(op.Workspace, op.ID)
		return err
	case OpAbandon:
		return r.Abandon(op.Workspace, op.ID, op.Abandon)
	case OpRetire:
		return r.Retire(op.Workspace, op.ID, op.Retire)
	case OpPublish:
		if op.Subject == nil {
			return ErrInvalid
		}
		out, err := r.Publish(*op.Subject, op.Expected)
		if err != nil {
			return err
		}
		view, err := r.Manifest(*op.Subject, out.Number)
		if err != nil || !out.Written || view.Content != op.Content || view.Attribution != op.Attribution {
			return errors.New("the manifest differs from the recorded one")
		}
		return nil
	case OpEvict:
		out, err := r.Evict(op.At, op.Unsealed, op.Retention, keepUnless(op.Gone))
		if err != nil {
			return err
		}
		if out.Artifacts+out.Manifests != len(op.Gone) {
			return errors.New("eviction removed something other than the recorded items")
		}
		return nil
	case OpReattach:
		return r.Reattach(op.Workspace, op.ID, op.Digest)
	case OpWithdraw:
		_, err := r.WithdrawRevision(op.Workspace, op.ID, op.Expected)
		return err
	}
	return ErrInvalid
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if r == nil || !r.built {
		return ErrInvalid
	}
	r.mu.Lock()
	fresh := !r.failed.Load() && r.recorder == nil && len(r.workspaces) == 0
	current := r.limits
	r.replaying = fresh
	r.mu.Unlock()
	if !fresh {
		return ErrConflict
	}
	var recorded *Limits
	for index, op := range ops {
		if op.At.IsZero() {
			return r.halt("record %d has no time", index+1)
		}
		r.mu.Lock()
		r.replayAt = op.At
		r.mu.Unlock()
		if op.Kind == OpSettings {
			if op.Limits == nil || !op.Limits.valid() {
				return r.halt("record %d holds settings that are not valid", index+1)
			}
			r.limits, recorded = *op.Limits, op.Limits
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
	r.replaying = false
	r.mu.Unlock()
	if err := r.Fits(current); err != nil {
		return r.halt("the current limits are below what is stored: %v", err)
	}
	r.limits = current
	r.forget()
	r.recorder = recorder
	if recorder == nil || recorded != nil && sameLimits(*recorded, current) {
		return nil
	}
	at, ok := r.now()
	if !ok {
		return ErrJournal
	}
	return r.note(Op{Kind: OpSettings, At: at, Limits: &current})
}

func (r *Registry) forget() {
	r.mu.Lock()
	spaces := make([]*workspace, 0, len(r.workspaces))
	for _, ws := range r.workspaces {
		spaces = append(spaces, ws)
	}
	r.mu.Unlock()
	for _, ws := range spaces {
		ws.mu.Lock()
		for _, sub := range ws.subjects {
			sub.cache = nil
		}
		ws.mu.Unlock()
	}
}

func (r *Registry) MarkUnavailable(workspaceID, id string) error {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return ws.missing(id)
	}
	if !a.unavailable {
		a.unavailable = true
		r.invalidate(ws, a)
	}
	return nil
}

func (r *Registry) invalidate(ws *workspace, a *artifact) {
	ws.touch(a)
	for _, other := range ws.artifacts {
		if other.original == a {
			ws.touch(other)
		}
	}
}

func (r *Registry) Reattach(workspaceID, id, digest string) error {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(id) || !validDigest(digest) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return ws.missing(id)
	}
	if a.spec.Bytes != digest {
		return ErrConflict
	}
	if a.unavailable {
		a.unavailable = false
		r.invalidate(ws, a)
	}
	return r.note(Op{Kind: OpReattach, At: now, Workspace: workspaceID, ID: id, Digest: digest})
}

type Stored struct {
	WorkspaceID string
	ID          string
	Bytes       string
	Size        int64
	Unavailable bool
}

func (r *Registry) StoredArtifacts() []Stored {
	if _, ok := r.now(); !ok {
		return nil
	}
	r.mu.Lock()
	ids := make([]string, 0, len(r.workspaces))
	for id := range r.workspaces {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	sort.Strings(ids)
	var out []Stored
	for _, id := range ids {
		ws := r.locked(id)
		if ws == nil {
			continue
		}
		for name, a := range ws.artifacts {
			out = append(out, Stored{WorkspaceID: id, ID: name, Bytes: a.spec.Bytes, Size: a.spec.Size, Unavailable: a.unavailable})
		}
		ws.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].WorkspaceID < out[j].WorkspaceID || out[i].WorkspaceID == out[j].WorkspaceID && out[i].ID < out[j].ID
	})
	return out
}
