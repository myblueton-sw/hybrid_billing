package normalize

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"time"
)

type Standing string

const (
	Counted                  Standing = "counted"
	Candidate                Standing = "candidate"
	InputSuperseded          Standing = "input_superseded"
	StandingUnavailable      Standing = "originals_unavailable"
	StandingNotCountable     Standing = "collection_not_countable"
	StandingInputsUnreadable Standing = "inputs_unavailable"
	StandingPartial          Standing = "partial"
	StandingNotReady         Standing = "not_ready"
	StandingNone             Standing = "none"
	CountedConflict          Standing = "counted_conflict"
)

type CountKey struct {
	Provider string
	Scope    string
	Period   string
	Target   string
}

func (k CountKey) valid() bool {
	return validID(k.Provider) && validID(k.Scope) && validID(k.Period) && validID(k.Target)
}

func countKeyOf(spec RunSpec) CountKey {
	return CountKey{Provider: spec.Mapping.Provider, Scope: spec.Input.Scope, Period: spec.Input.Period, Target: spec.Mapping.Target}
}

type pointer struct {
	run      string
	manifest uint64
}

type replacement struct {
	run      string
	proposer string
	proposed time.Time
}

type EffectiveView struct {
	Run        string
	Manifest   uint64
	Standing   Standing
	Usable     bool
	Superseded string
}

func (held *run) eligible() bool {
	return held.state == Closed && held.format != nil && FormatAccepted(held.format.Result) && held.billing != nil && held.billing.Result == Ready &&
		held.counts[inError] == 0 && held.counts[quarantined] == 0 && held.closedInputs != nil
}

func (ws *workspace) count(id string, held *run) {
	if !held.eligible() || ws.superseded[id] {
		return
	}
	held.content = held.digestRows()
	key := countKeyOf(held.spec)
	current := ws.counted[key]
	switch {
	case current == nil:
	case current.manifest < held.spec.Input.Manifest:
		ws.superseded[current.run] = true
		delete(ws.conflicts, key)
	default:
		if current.manifest == held.spec.Input.Manifest && ws.runs[current.run].content != held.content {
			if ws.conflicts[key] == nil {
				ws.conflicts[key] = map[string]bool{}
			}
			ws.conflicts[key][id] = true
		}
		return
	}
	ws.counted[key] = &pointer{run: id, manifest: held.spec.Input.Manifest}
	held.counted = true
}

func (held *run) digestRows() string {
	fields := held.revision.target.stated.Fields
	rows := append([]*record(nil), held.rows...)
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i].key, rows[j].key
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Document != b.Document {
			return a.Document < b.Document
		}
		return a.Key < b.Key
	})
	h := sha256.New()
	for _, made := range rows {
		put(h, string(made.key.Kind))
		put(h, made.key.Document)
		put(h, made.key.Key)
		for index, cell := range made.cells {
			put(h, fields[index].Name)
			put(h, string(cell.State))
			put(h, cell.Text)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (ws *workspace) settle(key CountKey, id string) {
	if conflicted := ws.conflicts[key]; conflicted != nil {
		delete(conflicted, id)
		if len(conflicted) == 0 {
			delete(ws.conflicts, key)
		}
	}
}

func standingOf(err error) Standing {
	switch {
	case errors.Is(err, ErrOriginalsUnavailable):
		return StandingUnavailable
	case errors.Is(err, ErrCollectionNotCountable):
		return StandingNotCountable
	}
	return StandingInputsUnreadable
}

func (r *Registry) Effective(workspaceID string, key CountKey) (EffectiveView, error) {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() {
		return EffectiveView{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return EffectiveView{Standing: StandingNone}, nil
	}
	current := ws.counted[key]
	var spec RunSpec
	if current != nil {
		spec = ws.runs[current.run].spec
	}
	ws.mu.Unlock()
	if current == nil {
		return EffectiveView{Standing: StandingNone}, nil
	}
	_, _, err := r.inspect(spec)
	view := EffectiveView{Run: current.run, Manifest: current.manifest, Standing: Counted, Usable: err == nil}
	ws.mu.Lock()
	conflicted := ws.counted[key] == current && len(ws.conflicts[key]) > 0
	ws.mu.Unlock()
	switch {
	case err == nil && conflicted:
		view.Standing, view.Usable = CountedConflict, false
	case err == nil:
	case errors.Is(err, ErrManifestNotLatest):
		ws.mu.Lock()
		var noted error
		if ws.counted[key] == current {
			delete(ws.counted, key)
			delete(ws.conflicts, key)
			ws.superseded[current.run] = true
			noted = r.note(Op{Kind: OpSupersede, At: at, Workspace: workspaceID, ID: current.run, Count: &key})
		}
		ws.mu.Unlock()
		if noted != nil {
			return EffectiveView{}, noted
		}
		return EffectiveView{Standing: InputSuperseded, Superseded: current.run}, nil
	default:
		view.Standing = standingOf(err)
	}
	return view, nil
}

func (r *Registry) Standing(workspaceID, id string) (Standing, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return "", ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	switch {
	case held == nil:
		return "", ws.missing(id)
	case ws.superseded[id]:
		return InputSuperseded, nil
	case ws.counted[countKeyOf(held.spec)] != nil && ws.counted[countKeyOf(held.spec)].run == id:
		return Counted, nil
	case held.state == Closed && held.format != nil && held.format.Result == Partial:
		return StandingPartial, nil
	case !held.eligible():
		return StandingNotReady, nil
	}
	return Candidate, nil
}

func (r *Registry) ProposeReplacement(workspaceID string, key CountKey, id, proposer string) error {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() || !validID(id) || !validID(proposer) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return ErrNotFound
	}
	current := ws.counted[key]
	if countKeyOf(held.spec) != key || current == nil || current.run == id || ws.superseded[id] || !held.eligible() {
		return ErrRejected
	}
	if pending := ws.replacing[key]; pending != nil {
		if pending.run != id || pending.proposer != proposer {
			return ErrConflict
		}
		return nil
	}
	ws.replacing[key] = &replacement{run: id, proposer: proposer, proposed: at}
	return r.note(Op{Kind: OpReplacePropose, At: at, Workspace: workspaceID, ID: id, Count: &key, Actor: proposer})
}

func (r *Registry) WithdrawReplacement(workspaceID string, key CountKey, id, proposer string) error {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() || !validID(id) || !validID(proposer) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	pending := ws.replacing[key]
	switch {
	case pending == nil:
		return ErrNotFound
	case pending.run != id:
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	delete(ws.replacing, key)
	return r.note(Op{Kind: OpReplaceWithdraw, At: at, Workspace: workspaceID, ID: id, Count: &key, Actor: proposer})
}

func (r *Registry) ApproveReplacement(workspaceID string, key CountKey, id, approver string, entitled func(actor string) bool) error {
	at, ok := r.now()
	if !ok || !validID(workspaceID) || !key.valid() || !validID(id) || !validID(approver) || entitled == nil {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	pending := ws.replacing[key]
	var spec RunSpec
	if pending != nil && ws.runs[pending.run] != nil {
		spec = ws.runs[pending.run].spec
	}
	ws.mu.Unlock()
	switch {
	case pending == nil:
		return ErrNotFound
	case pending.run != id:
		return ErrConflict
	case pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver):
		return ErrRejected
	}
	state, _, err := r.inspect(spec)
	if err != nil {
		return err
	}
	ws.mu.Lock()
	defer ws.mu.Unlock()
	held := ws.runs[id]
	current := ws.counted[key]
	if ws.replacing[key] != pending || current == nil || ws.superseded[id] || !held.eligible() || held.spec.Input.Manifest < current.manifest {
		return ErrConflict
	}
	ws.counted[key] = &pointer{run: id, manifest: held.spec.Input.Manifest}
	held.counted = true
	delete(ws.replacing, key)
	delete(ws.conflicts, key)
	return r.note(Op{Kind: OpReplaceApprove, At: at, Workspace: workspaceID, ID: id, Count: &key, Actor: approver, Inputs: &state})
}

func (r *Registry) Replacement(workspaceID string, key CountKey) (string, string, bool, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !key.valid() {
		return "", "", false, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return "", "", false, nil
	}
	defer ws.mu.Unlock()
	pending := ws.replacing[key]
	if pending == nil {
		return "", "", false, nil
	}
	return pending.run, pending.proposer, true, nil
}

func (r *Registry) Proposers(workspaceID string) []string {
	if _, ok := r.now(); !ok || !validID(workspaceID) {
		return nil
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil
	}
	defer ws.mu.Unlock()
	var out []string
	for _, pending := range ws.proposed {
		out = append(out, pending.proposer)
	}
	for _, pending := range ws.replacing {
		out = append(out, pending.proposer)
	}
	sort.Strings(out)
	return out
}
