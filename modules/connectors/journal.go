package connectors

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

var ErrJournal = errors.New("the connector journal could not record or replay a change")

const (
	OpDeclare        = "declare"
	OpBind           = "bind"
	OpRetireBinding  = "retire_binding"
	OpValidate       = "validate"
	OpStart          = "start"
	OpManifest       = "manifest"
	OpPart           = "part"
	OpTotal          = "total"
	OpPage           = "page"
	OpThrottled      = "throttled"
	OpAccessLost     = "access_lost"
	OpResume         = "resume"
	OpSourceChanged  = "source_changed"
	OpAbandon        = "abandon"
	OpComplete       = "complete"
	OpAdopt          = "adopt"
	OpRetire         = "retire"
	OpProposeCorrect = "propose_correction"
	OpApproveCorrect = "approve_correction"
	OpSettings       = "settings"
	OpHold           = "hold"
	OpRelease        = "release_hold"
	OpEvict          = "evict"
)

type Op struct {
	Kind         string        `json:"kind"`
	At           time.Time     `json:"at"`
	Outcome      string        `json:"outcome,omitempty"`
	Workspace    string        `json:"workspace,omitempty"`
	Connection   string        `json:"connection,omitempty"`
	ID           string        `json:"id,omitempty"`
	Capability   *Capability   `json:"capability,omitempty"`
	Binding      *Binding      `json:"binding,omitempty"`
	Spec         *Spec         `json:"spec,omitempty"`
	Subject      *Subject      `json:"subject,omitempty"`
	Actor        *Actor        `json:"actor,omitempty"`
	Origin       Origin        `json:"origin,omitempty"`
	Parts        []Part        `json:"parts,omitempty"`
	Part         *Part         `json:"part,omitempty"`
	Pages        int           `json:"pages,omitempty"`
	Rows         int64         `json:"rows,omitempty"`
	Cursor       string        `json:"cursor,omitempty"`
	Next         string        `json:"next,omitempty"`
	Checksum     string        `json:"checksum,omitempty"`
	Wait         time.Duration `json:"wait,omitempty"`
	Interruption uint64        `json:"interruption,omitempty"`
	Loss         LossReason    `json:"loss,omitempty"`
	Abandon      AbandonReason `json:"abandon,omitempty"`
	Retire       RetireReason  `json:"retire,omitempty"`
	Revision     uint64        `json:"revision,omitempty"`
	Pointer      uint64        `json:"pointer,omitempty"`
	From         uint64        `json:"from,omitempty"`
	To           uint64        `json:"to,omitempty"`
	Rationale    string        `json:"rationale,omitempty"`
	Proposal     uint64        `json:"proposal,omitempty"`
	Again        bool          `json:"again,omitempty"`
	Settings     *Settings     `json:"settings,omitempty"`
	IDs          []string      `json:"ids,omitempty"`
}

type Settings struct {
	Limits           Limits            `json:"limits"`
	Simulators       map[string]string `json:"simulators"`
	AllowVerified    bool              `json:"allow_verified"`
	Validity         time.Duration     `json:"validity"`
	SubjectKey       SubjectKey        `json:"subject_key"`
	ValidateAttempts int               `json:"validate_attempts"`
	Profiles         []Profile         `json:"profiles"`
	CountStale       bool              `json:"count_stale"`
	CountWithdrawn   bool              `json:"count_withdrawn"`
}

type Recorder interface {
	Record(op Op) error
}

type Running struct {
	Workspace string
	ID        string
}

func (r *Registry) note(err error, op Op) error {
	if r == nil || err != nil || r.recorder == nil || r.replaying {
		return err
	}
	op.At = r.last
	if r.recorder.Record(op) != nil {
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) Declare(stated Capability) (uint64, error) {
	defer r.leave()
	revision, err := r.doDeclare(stated)
	return revision, r.note(err, Op{Kind: OpDeclare, Capability: &stated})
}

func (r *Registry) Bind(workspace string, stated Binding) (BindingView, error) {
	defer r.leave()
	view, err := r.doBind(workspace, stated)
	return view, r.note(err, Op{Kind: OpBind, Workspace: workspace, Binding: &stated})
}

func (r *Registry) RetireBinding(workspace, connection string) (BindingView, error) {
	defer r.leave()
	view, err := r.doRetireBinding(workspace, connection)
	return view, r.note(err, Op{Kind: OpRetireBinding, Workspace: workspace, Connection: connection})
}

func (r *Registry) Validate(workspace, connection string, again bool) (Validation, error) {
	defer r.leave()
	view, err := r.doValidate(workspace, connection, again)
	return view, r.note(err, Op{Kind: OpValidate, Workspace: workspace, Connection: connection, Again: again})
}

func (r *Registry) Start(spec Spec) error {
	defer r.leave()
	return r.note(r.doStart(spec), Op{Kind: OpStart, Spec: &spec})
}

func (r *Registry) DeclareManifest(workspace, id string, origin Origin, parts []Part) (State, error) {
	defer r.leave()
	state, err := r.doDeclareManifest(workspace, id, origin, parts)
	return state, r.note(err, Op{Kind: OpManifest, Workspace: workspace, ID: id, Origin: origin, Parts: parts})
}

func (r *Registry) ReceivePart(workspace, id string, given Part) (State, error) {
	defer r.leave()
	state, err := r.doReceivePart(workspace, id, given)
	return state, r.note(err, Op{Kind: OpPart, Workspace: workspace, ID: id, Part: &given})
}

func (r *Registry) DeclareTotal(workspace, id string, pages int, rows int64) (State, error) {
	defer r.leave()
	state, err := r.doDeclareTotal(workspace, id, pages, rows)
	return state, r.note(err, Op{Kind: OpTotal, Workspace: workspace, ID: id, Pages: pages, Rows: rows})
}

func (r *Registry) ReceivePage(workspace, id, cursor, next string, rows int64, checksum string) (State, error) {
	defer r.leave()
	state, err := r.doReceivePage(workspace, id, cursor, next, rows, checksum)
	return state, r.note(err, Op{Kind: OpPage, Workspace: workspace, ID: id, Cursor: cursor, Next: next, Rows: rows, Checksum: checksum})
}

func (r *Registry) Throttled(workspace, id string, wait time.Duration) error {
	defer r.leave()
	return r.note(r.doThrottled(workspace, id, wait), Op{Kind: OpThrottled, Workspace: workspace, ID: id, Wait: wait})
}

func (r *Registry) AccessLost(workspace, id string, interruption uint64, reason LossReason) error {
	defer r.leave()
	return r.note(r.doAccessLost(workspace, id, interruption, reason), Op{Kind: OpAccessLost, Workspace: workspace, ID: id, Interruption: interruption, Loss: reason})
}

func (r *Registry) Resume(workspace, id string, interruption uint64) error {
	defer r.leave()
	return r.note(r.doResume(workspace, id, interruption), Op{Kind: OpResume, Workspace: workspace, ID: id, Interruption: interruption})
}

func (r *Registry) SourceChanged(workspace, id string, revision uint64) error {
	defer r.leave()
	return r.note(r.doSourceChanged(workspace, id, revision), Op{Kind: OpSourceChanged, Workspace: workspace, ID: id, Revision: revision})
}

func (r *Registry) Abandon(workspace, id string, reason AbandonReason) error {
	defer r.leave()
	return r.note(r.doAbandon(workspace, id, reason), Op{Kind: OpAbandon, Workspace: workspace, ID: id, Abandon: reason})
}

func (r *Registry) Complete(workspace, id string) ([]Gap, error) {
	defer r.leave()
	missing, err := r.doComplete(workspace, id)
	return missing, r.note(err, Op{Kind: OpComplete, Workspace: workspace, ID: id})
}

func (r *Registry) Adopt(workspace, id string, pointer uint64) error {
	defer r.leave()
	return r.note(r.doAdopt(workspace, id, pointer), Op{Kind: OpAdopt, Workspace: workspace, ID: id, Pointer: pointer})
}

func (r *Registry) Retire(workspace, id string, reason RetireReason) error {
	defer r.leave()
	return r.note(r.doRetire(workspace, id, reason), Op{Kind: OpRetire, Workspace: workspace, ID: id, Retire: reason})
}

func (r *Registry) ProposeRevisionCorrection(about Subject, from, to uint64, rationale string, actor Actor) (CorrectionView, error) {
	defer r.leave()
	view, err := r.doProposeRevisionCorrection(about, from, to, rationale, actor)
	return view, r.note(err, Op{Kind: OpProposeCorrect, Subject: &about, From: from, To: to, Rationale: rationale, Actor: &actor})
}

func (r *Registry) ApproveRevisionCorrection(about Subject, proposal uint64, approver Actor) (CorrectionView, error) {
	defer r.leave()
	view, err := r.doApproveRevisionCorrection(about, proposal, approver)
	op := Op{Kind: OpApproveCorrect, Subject: &about, Proposal: proposal, Actor: &approver}
	var refusal Refusal
	if err != nil && view.State == CorrectionStale && errors.As(err, &refusal) {
		op.Outcome = refusal.Reason
		if r.note(nil, op) != nil {
			return view, ErrJournal
		}
		return view, err
	}
	return view, r.note(err, op)
}

func (r *Registry) apply(op Op) error {
	switch op.Kind {
	case OpDeclare:
		return errorOf(r.doDeclare(deref(op.Capability)))
	case OpBind:
		return errorOf(r.doBind(op.Workspace, deref(op.Binding)))
	case OpRetireBinding:
		return errorOf(r.doRetireBinding(op.Workspace, op.Connection))
	case OpValidate:
		return errorOf(r.doValidate(op.Workspace, op.Connection, op.Again))
	case OpStart:
		return r.doStart(deref(op.Spec))
	case OpManifest:
		return errorOf(r.doDeclareManifest(op.Workspace, op.ID, op.Origin, op.Parts))
	case OpPart:
		return errorOf(r.doReceivePart(op.Workspace, op.ID, deref(op.Part)))
	case OpTotal:
		return errorOf(r.doDeclareTotal(op.Workspace, op.ID, op.Pages, op.Rows))
	case OpPage:
		return errorOf(r.doReceivePage(op.Workspace, op.ID, op.Cursor, op.Next, op.Rows, op.Checksum))
	case OpThrottled:
		return r.doThrottled(op.Workspace, op.ID, op.Wait)
	case OpAccessLost:
		return r.doAccessLost(op.Workspace, op.ID, op.Interruption, op.Loss)
	case OpResume:
		return r.doResume(op.Workspace, op.ID, op.Interruption)
	case OpSourceChanged:
		return r.doSourceChanged(op.Workspace, op.ID, op.Revision)
	case OpAbandon:
		return r.doAbandon(op.Workspace, op.ID, op.Abandon)
	case OpComplete:
		return errorOf(r.doComplete(op.Workspace, op.ID))
	case OpAdopt:
		return r.doAdopt(op.Workspace, op.ID, op.Pointer)
	case OpRetire:
		return r.doRetire(op.Workspace, op.ID, op.Retire)
	case OpProposeCorrect:
		return errorOf(r.doProposeRevisionCorrection(deref(op.Subject), op.From, op.To, op.Rationale, deref(op.Actor)))
	case OpHold:
		return r.doHold(op.Workspace, op.ID, true, deref(op.Actor))
	case OpRelease:
		return r.doHold(op.Workspace, op.ID, false, deref(op.Actor))
	case OpEvict:
		if !r.enter() {
			return ErrInvalid
		}
		return r.doEvict(op.Workspace, op.IDs)
	case OpApproveCorrect:
		return errorOf(r.doApproveRevisionCorrection(deref(op.Subject), op.Proposal, deref(op.Actor)))
	}
	r.enter()
	return ErrInvalid
}

func deref[T any](value *T) T {
	if value == nil {
		var zero T
		return zero
	}
	return *value
}

func errorOf[T any](_ T, err error) error { return err }

func (r *Registry) settings() Settings {
	simulators := map[string]string{}
	for provider, digest := range r.config.Simulators {
		simulators[provider] = digest
	}
	profiles := make([]Profile, 0, len(r.profiles))
	for _, held := range r.profiles {
		profiles = append(profiles, held.copied())
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].ID < profiles[j].ID })
	return Settings{Limits: r.limits, Simulators: simulators, AllowVerified: r.config.AllowVerified, Validity: r.config.Validity, SubjectKey: r.config.SubjectKey,
		ValidateAttempts: r.config.ValidateAttempts, Profiles: profiles, CountStale: r.config.CountStale, CountWithdrawn: r.config.CountWithdrawn}
}

func (r *Registry) adopt(given Settings) bool {
	config := Config{Simulators: given.Simulators, AllowVerified: given.AllowVerified, Validity: given.Validity, SubjectKey: given.SubjectKey, ValidateAttempts: given.ValidateAttempts,
		CountStale: given.CountStale, CountWithdrawn: given.CountWithdrawn}
	if !given.Limits.valid() || !config.valid() {
		return false
	}
	profiles := map[string]Profile{}
	for _, held := range given.Profiles {
		if !held.valid() || profiles[held.ID].ID != "" {
			return false
		}
		profiles[held.ID] = held.copied()
	}
	simulators := map[string]string{}
	for provider, digest := range given.Simulators {
		simulators[provider] = digest
	}
	config.Simulators, config.Trust = simulators, r.config.Trust
	r.limits, r.config, r.profiles = given.Limits, config, profiles
	return true
}

func sameSettings(a, b Settings) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func (r *Registry) halt(format string, args ...any) error {
	r.mu.Lock()
	r.failed, r.replaying = true, false
	r.mu.Unlock()
	return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
}

func (r *Registry) Restore(ops []Op, recorder Recorder) error {
	if r == nil {
		return ErrInvalid
	}
	r.mu.Lock()
	fresh := r.built && !r.failed && r.recorder == nil && len(r.capabilities) == 0 && len(r.spaces) == 0
	r.replaying = fresh
	current := r.settings()
	r.mu.Unlock()
	if !fresh {
		return ErrConflict
	}
	var recorded *Settings
	for index, op := range ops {
		r.mu.Lock()
		back := op.At.Before(r.replayAt) || op.At.IsZero()
		if !back {
			r.replayAt = op.At
		}
		adopted := op.Kind != OpSettings || op.Settings != nil && (current.AllowVerified || !op.Settings.AllowVerified) && r.adopt(*op.Settings)
		r.mu.Unlock()
		switch {
		case back:
			return r.halt("record %d goes back in time", index+1)
		case !adopted:
			return r.halt("record %d holds settings that are not valid", index+1)
		case op.Kind == OpSettings:
			recorded = op.Settings
			continue
		}
		err := r.replay(op)
		var refusal Refusal
		matched := err == nil && op.Outcome == "" || err != nil && op.Outcome != "" && errors.As(err, &refusal) && refusal.Reason == op.Outcome
		if !matched {
			return r.halt("record %d (%s) does not replay: %v", index+1, op.Kind, err)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adopt(current)
	r.replaying, r.recorder = false, recorder
	if recorder == nil || recorded != nil && sameSettings(*recorded, current) {
		return nil
	}
	at := r.replayAt
	if read := r.clock(); read.After(at) {
		at = read
	}
	if at.After(r.last) {
		r.last = at
	}
	if recorder.Record(Op{Kind: OpSettings, At: r.last, Settings: &current}) != nil {
		r.failed = true
		return ErrJournal
	}
	return nil
}

func (r *Registry) replay(op Op) error {
	defer r.leave()
	return r.apply(op)
}

func (r *Registry) Running() []Running {
	defer r.leave()
	if !r.enter() {
		return nil
	}
	found := []Running{}
	for workspace, held := range r.spaces {
		for id, made := range held.collections {
			if made.state.running() {
				found = append(found, Running{Workspace: workspace, ID: id})
			}
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return found[i].Workspace < found[j].Workspace || found[i].Workspace == found[j].Workspace && found[i].ID < found[j].ID
	})
	return found
}
