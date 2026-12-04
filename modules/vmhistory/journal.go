package vmhistory

import (
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrJournal  = errors.New("the vm history journal failed or does not replay")
	ErrCapacity = errors.New("capacity_exhausted")
)

const (
	OpSettings         = "settings"
	OpProfileInstall   = "profile_install"
	OpProfilePropose   = "profile_propose"
	OpProfileApprove   = "profile_approve"
	OpProfileWithdraw  = "profile_withdraw"
	OpProfileClose     = "profile_close"
	OpAdmit            = "admit"
	OpAsset            = "asset"
	OpSpan             = "span"
	OpPlacement        = "placement"
	OpCounter          = "counter"
	OpReadings         = "readings"
	OpOriginAdd        = "origin_add"
	OpSpanVoid         = "span_void"
	OpPlacementVoid    = "placement_void"
	OpCounterVoid      = "counter_void"
	OpReadingVoid      = "reading_void"
	OpProposal         = "proposal"
	OpProposalApprove  = "proposal_approve"
	OpProposalWithdraw = "proposal_withdraw"
	OpProposalClose    = "proposal_close"
	OpWindow           = "window"
	OpWindowApplied    = "window_applied"

	RecordBound = 1 << 19
	RecordFrame = 200
)

type Settings struct {
	Limits         Limits `json:"limits"`
	JournalBytes   int64  `json:"journal_bytes,omitempty"`
	WorkspaceBytes int64  `json:"workspace_bytes,omitempty"`
}

func (s Settings) valid() bool {
	return s.Limits.valid() && s.JournalBytes > 0 && s.WorkspaceBytes > 0
}

type Op struct {
	Kind       string      `json:"kind,omitempty"`
	At         time.Time   `json:"at,omitempty"`
	Workspace  string      `json:"workspace,omitempty"`
	Source     string      `json:"source,omitempty"`
	ID         string      `json:"id,omitempty"`
	Settings   *Settings   `json:"settings,omitempty"`
	Version    int         `json:"version,omitempty"`
	Profile    *Profile    `json:"profile,omitempty"`
	Actor      string      `json:"actor,omitempty"`
	Asset      *Asset      `json:"asset,omitempty"`
	Span       *Span       `json:"span,omitempty"`
	Placement  *Placement  `json:"placement,omitempty"`
	Counter    *Counter    `json:"counter,omitempty"`
	Readings   []Reading   `json:"readings,omitempty"`
	Unix       int64       `json:"unix,omitempty"`
	Revision   int         `json:"revision,omitempty"`
	Void       VoidReason  `json:"void,omitempty"`
	Proposal   *Proposal   `json:"proposal,omitempty"`
	Window     *Window     `json:"window,omitempty"`
	Reason     string      `json:"reason,omitempty"`
	Checkpoint *Checkpoint `json:"checkpoint,omitempty"`
	Zone       *ZoneChange `json:"zone,omitempty"`

	Attribution *Attribution `json:"attribution,omitempty"`
	Statement   *Statement   `json:"statement,omitempty"`
	Eviction    *Eviction    `json:"eviction,omitempty"`

	Quantity *QuantityStatement `json:"quantity,omitempty"`
}

type Recorder interface {
	Record(op Op) error
	Size() int64
}

type recorderBox struct{ recorder Recorder }

type undo struct{ steps []func() }

func (u *undo) push(step func()) {
	if u != nil {
		u.steps = append(u.steps, step)
	}
}

func (u *undo) roll() {
	if u == nil {
		return
	}
	for index := len(u.steps) - 1; index >= 0; index-- {
		u.steps[index]()
	}
	u.steps = nil
}

func (home *source) mark(owner *asset, u *undo) {
	sequence, change := home.sequence, owner.change
	u.push(func() { home.sequence, owner.change = sequence, change })
	home.touch(owner)
}

func (home *source) markPair(vm, host *asset, u *undo) {
	change := host.change
	u.push(func() { host.change = change })
	home.mark(vm, u)
	host.change = home.sequence
}

func (r *Registry) Failed() bool { return r != nil && r.failed.Load() }

func (r *Registry) stopped() bool { return r.failed.Load() }

func (r *Registry) recording() Recorder {
	box := r.recorder.Load()
	if r.replaying.Load() || box == nil {
		return nil
	}
	return box.recorder
}

func sizeOf(ops ...Op) (int64, error) {
	var total int64
	for _, op := range ops {
		data, err := json.Marshal(op)
		if err != nil {
			return 0, ErrInvalid
		}
		total += int64(len(data)) + RecordFrame
	}
	return total, nil
}

func (r *Registry) reserve(workspaceID string, bytes int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.total+bytes > r.settings.JournalBytes || workspaceID != "" && r.spent[workspaceID]+bytes > r.settings.WorkspaceBytes {
		return false
	}
	r.total += bytes
	if workspaceID != "" {
		r.spent[workspaceID] += bytes
	}
	return true
}

func (r *Registry) release(workspaceID string, bytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total -= bytes
	if workspaceID != "" {
		if r.spent[workspaceID] -= bytes; r.spent[workspaceID] <= 0 {
			delete(r.spent, workspaceID)
		}
	}
}

func (r *Registry) write(recorder Recorder, ops []Op) error {
	for _, op := range ops {
		if recorder.Record(op) != nil {
			r.failed.Store(true)
			return ErrJournal
		}
	}
	return nil
}

func (r *Registry) commit(workspaceID string, u *undo, ops ...Op) error {
	recorder := r.recording()
	if recorder == nil {
		return nil
	}
	if r.stopped() {
		u.roll()
		return ErrJournal
	}
	size, err := sizeOf(ops...)
	if err != nil {
		u.roll()
		return err
	}
	if !r.reserve(workspaceID, size) {
		u.roll()
		return ErrCapacity
	}
	if err := r.write(recorder, ops); err != nil {
		r.release(workspaceID, size)
		u.roll()
		return err
	}
	return nil
}

func (r *Registry) spentBy(workspaceID string) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.spent[workspaceID]
}
