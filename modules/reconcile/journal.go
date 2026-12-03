package reconcile

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

var ErrJournal = errors.New("the reconciliation journal failed or does not replay")

const (
	OpSettings        = "settings"
	OpProfileInstall  = "profile_install"
	OpProfilePropose  = "profile_propose"
	OpProfileApprove  = "profile_approve"
	OpProfileWithdraw = "profile_withdraw"
	OpOpen            = "open"
	OpPost            = "post"
	OpExplain         = "explain"
	OpClose           = "close"
	OpVoid            = "void"
	OpComplete        = "complete"
	OpCorrectPropose  = "correction_propose"
	OpCorrectApprove  = "correction_approve"
	OpCorrectWithdraw = "correction_withdraw"
	OpCheckLine       = "line_check"
	OpBillingLink     = "billing_link"
	OpBillingSealed   = "billing_sealed"
	OpPoolBalance     = "pool_balance"
	OpEvict           = "evict"
	OpVoidPropose     = "void_propose"
	OpVoidApprove     = "void_approve"
	OpVoidWithdraw    = "void_withdraw"
	OpVoidClose       = "void_close"
	OpCorrectClose    = "correction_close"
	OpProfileClose    = "profile_close"
)

type Settings struct {
	Limits   Limits              `json:"limits,omitempty"`
	Rounding map[string]string   `json:"rounding,omitempty"`
	Profile  decimal.ProfileSpec `json:"profile,omitempty"`
}

type Op struct {
	Kind       string         `json:"kind,omitempty"`
	At         time.Time      `json:"at,omitempty"`
	Workspace  string         `json:"workspace,omitempty"`
	ID         string         `json:"id,omitempty"`
	Settings   *Settings      `json:"settings,omitempty"`
	Version    int            `json:"version,omitempty"`
	Profile    *Profile       `json:"profile,omitempty"`
	Actor      string         `json:"actor,omitempty"`
	Spec       *RunSpec       `json:"spec,omitempty"`
	Part       *Part          `json:"part,omitempty"`
	Line       *Line          `json:"line,omitempty"`
	Void       VoidReason     `json:"void,omitempty"`
	Correction *Correction    `json:"correction,omitempty"`
	Document   *DocumentLink  `json:"document,omitempty"`
	Counted    *CountedLink   `json:"counted,omitempty"`
	Checked    *LineCheck     `json:"checked,omitempty"`
	Billing    *BillingRecord `json:"billing,omitempty"`
	Pool       *PoolBalance   `json:"pool,omitempty"`
	Gone       []string       `json:"gone,omitempty"`
	Reason     string         `json:"reason,omitempty"`
}

type Recorder interface {
	Record(op Op) error
}

type recorderBox struct{ recorder Recorder }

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

func (s Settings) build() (decimal.Profile, map[string]*number, bool) {
	profile, err := decimal.NewProfile(s.Profile)
	if err != nil || !s.Limits.valid() {
		return decimal.Profile{}, nil, false
	}
	bounds, formed := roundingBounds(profile, s.Rounding)
	return profile, bounds, formed
}

func roundingBounds(profile decimal.Profile, rounding map[string]string) (map[string]*number, bool) {
	bounds := map[string]*number{}
	for currency, text := range rounding {
		bound, parsed := parse(profile, text)
		if !validCurrency(currency) || !parsed || bound.sign() < 0 {
			return nil, false
		}
		bounds[currency] = bound
	}
	return bounds, true
}

func sameSettings(a, b Settings) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func allowAll(string) bool { return true }

func denyAll(string) bool { return false }

func (r *Registry) footprint(workspaceID, id string) string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ""
	}
	defer ws.mu.Unlock()
	held := ws.runs[id]
	if held == nil {
		return ""
	}
	linked, sealed := false, 0
	if held.billing != nil {
		linked, sealed = true, len(held.billing.bundles)
	}
	return fmt.Sprintf("%s %v %s %d %d %d %d %v %d %v", held.state, held.wasClosed, held.reason, len(held.parts), len(held.lines), len(held.closes), held.unchecked(), linked, sealed, held.pool != nil)
}

func (r *Registry) profileMark() string {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	pending := 0
	if r.pending != nil {
		pending = r.pending.number
	}
	return fmt.Sprintf("%d %d", len(r.versions), pending)
}

func closing(kind string) bool {
	return kind == OpVoidClose || kind == OpCorrectClose || kind == OpProfileClose
}

func (r *Registry) apply(op Op) error {
	if closing(op.Kind) != (op.Reason != "") || op.Reason != "" && op.Reason != RequesterLostRight {
		return errors.New("the record carries a closing reason that does not fit its kind")
	}
	switch op.Kind {
	case OpProfileInstall, OpProfilePropose, OpProfileApprove, OpProfileWithdraw, OpProfileClose:
		before := r.profileMark()
		if err := r.applyProfile(op); err != nil {
			return err
		}
		if r.profileMark() == before {
			return errors.New("the profile record repeats what is stored")
		}
		return nil
	case OpCorrectPropose, OpCorrectApprove, OpCorrectWithdraw, OpCorrectClose:
		return r.applyCorrection(op)
	case OpVoidPropose, OpVoidApprove, OpVoidWithdraw, OpVoidClose:
		return r.applyVoid(op)
	case OpEvict:
		return r.replayEvict(op)
	}
	workspaceID, id := op.Workspace, op.ID
	if op.Kind == OpOpen {
		if op.Spec == nil || op.Workspace != "" || op.ID != "" {
			return ErrInvalid
		}
		workspaceID, id = op.Spec.WorkspaceID, op.Spec.ID
	}
	before := r.footprint(workspaceID, id)
	var err error
	switch op.Kind {
	case OpOpen:
		if before != "" {
			return errors.New("the run already existed")
		}
		_, err = r.open(*op.Spec, op.Document)
		if err == nil && r.versionOf(workspaceID, id) != op.Version {
			return errors.New("the run was opened under another profile version")
		}
	case OpPost:
		if op.Part == nil {
			return ErrInvalid
		}
		_, err = r.post(workspaceID, id, *op.Part, op.Counted)
	case OpExplain:
		if op.Line == nil {
			return ErrInvalid
		}
		_, err = r.Explain(workspaceID, id, *op.Line)
	case OpClose:
		_, _, err = r.Close(workspaceID, id)
	case OpVoid:
		err = r.Void(workspaceID, id, op.Void)
	case OpComplete:
		_, err = r.Complete(workspaceID, id)
	case OpCheckLine:
		if op.Checked == nil {
			return ErrInvalid
		}
		_, err = r.recordCheck(workspaceID, id, op.Checked)
	case OpBillingLink, OpBillingSealed:
		err = r.applyBilling(op)
	case OpPoolBalance:
		if op.Pool == nil {
			return ErrInvalid
		}
		_, err = r.recordPool(workspaceID, id, op.Pool)
	default:
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	if r.footprint(workspaceID, id) == before {
		return errors.New("the record changes nothing that is stored")
	}
	return nil
}

func (r *Registry) correctionMark(workspaceID string, stated Correction) string {
	ws := r.locked(workspaceID)
	if ws == nil {
		return ""
	}
	defer ws.mu.Unlock()
	name := stated.key()
	return fmt.Sprintf("%v %d %d", ws.pending[name] != nil, len(ws.history[name]), ws.highest[name])
}

func (r *Registry) applyCorrection(op Op) error {
	if op.Correction == nil {
		return ErrInvalid
	}
	before := r.correctionMark(op.Workspace, *op.Correction)
	var err error
	switch op.Kind {
	case OpCorrectPropose:
		_, err = r.ProposeCorrection(op.Workspace, *op.Correction, op.Actor)
	case OpCorrectApprove:
		_, err = r.ApproveCorrection(op.Workspace, *op.Correction, op.Actor, allowAll)
	case OpCorrectClose:
		_, err = r.CloseCorrection(op.Workspace, *op.Correction, op.Actor, denyAll)
	default:
		err = r.WithdrawCorrection(op.Workspace, *op.Correction, op.Actor)
	}
	if err != nil {
		return err
	}
	if r.correctionMark(op.Workspace, *op.Correction) == before {
		return errors.New("the correction record changes nothing that is stored")
	}
	return nil
}

func (r *Registry) applyProfile(op Op) error {
	switch op.Kind {
	case OpProfileInstall:
		if op.Profile == nil || op.Version != 1 {
			return ErrInvalid
		}
		_, err := r.InstallProfile(*op.Profile)
		return err
	case OpProfilePropose:
		if op.Profile == nil {
			return ErrInvalid
		}
		_, err := r.ProposeProfile(op.Version-1, *op.Profile, op.Actor)
		return err
	case OpProfileApprove:
		stated, err := r.recordedBases(op)
		if err != nil {
			return err
		}
		_, err = r.ApproveProfile(op.Version, stated, op.Actor, allowAll)
		return err
	case OpProfileClose:
		_, err := r.CloseProfile(op.Version, op.Actor, denyAll)
		return err
	}
	stated, err := r.recordedBases(op)
	if err != nil {
		return err
	}
	return r.WithdrawProfile(op.Version, stated, op.Actor)
}

func (r *Registry) recordedBases(op Op) ([]Basis, error) {
	r.pmu.RLock()
	defer r.pmu.RUnlock()
	pending := r.pending
	if pending == nil {
		return nil, ErrNotFound
	}
	if op.Profile == nil {
		return pending.profile.Bases, nil
	}
	if recorded, formed := op.Profile.canonical(); !formed || !recorded.same(*op.Profile) || !recorded.same(pending.profile) {
		return nil, errors.New("the profile decision record names another profile than the pending proposal")
	}
	return op.Profile.Bases, nil
}

func (r *Registry) versionOf(workspaceID, id string) int {
	ws := r.locked(workspaceID)
	if ws == nil {
		return 0
	}
	defer ws.mu.Unlock()
	if held := ws.runs[id]; held != nil {
		return held.version
	}
	return 0
}

func (r *Registry) halt(format string, args ...any) error {
	r.replaying.Store(false)
	r.failed.Store(true)
	return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
}

func (r *Registry) fresh() bool {
	r.mu.Lock()
	empty := len(r.workspaces) == 0
	r.mu.Unlock()
	r.pmu.RLock()
	defined := len(r.versions) > 0 || r.pending != nil
	r.pmu.RUnlock()
	return empty && !defined && !r.failed.Load() && r.recorder.Load() == nil
}

func (r *Registry) Restore(ops []Op, recorder Recorder, current Settings, initial Profile) error {
	if r == nil || !r.built {
		return ErrInvalid
	}
	profile, bounds, formed := current.build()
	if _, canonical := initial.canonical(); !formed || !canonical || profile.ID() != r.profile.ID() || profile.Revision() != r.profile.Revision() {
		return ErrInvalid
	}
	if !r.fresh() {
		return ErrConflict
	}
	r.replaying.Store(true)
	var recorded *Settings
	for index, op := range ops {
		if op.At.IsZero() {
			return r.halt("record %d has no time", index+1)
		}
		r.mu.Lock()
		r.replayAt = op.At.UTC()
		r.mu.Unlock()
		if op.Kind == OpSettings {
			if op.Settings == nil {
				return r.halt("record %d holds no settings", index+1)
			}
			held, heldBounds, valid := op.Settings.build()
			if !valid {
				return r.halt("record %d holds settings that are not valid", index+1)
			}
			r.limits, r.profile, r.rounding, recorded = op.Settings.Limits, held, heldBounds, op.Settings
			continue
		}
		if recorded == nil {
			return r.halt("record %d comes before any settings", index+1)
		}
		if err := r.apply(op); err != nil {
			return r.halt("record %d (%s) does not replay: %v", index+1, op.Kind, err)
		}
	}
	r.replaying.Store(false)
	if err := r.Fits(current); err != nil {
		return r.halt("the current settings do not hold what is stored: %v", err)
	}
	r.limits, r.profile, r.rounding = current.Limits, profile, bounds
	if recorder != nil {
		r.recorder.Store(&recorderBox{recorder: recorder})
		at, err := r.tick()
		if err != nil {
			return err
		}
		if recorded == nil || !sameSettings(*recorded, current) {
			stored := current
			if err := r.note(Op{Kind: OpSettings, At: at, Settings: &stored}); err != nil {
				return err
			}
		}
	}
	r.pmu.RLock()
	defined := len(r.versions) > 0
	r.pmu.RUnlock()
	if !defined {
		if _, err := r.InstallProfile(initial); err != nil {
			return err
		}
	}
	return nil
}

func fitsText(profile decimal.Profile, texts ...string) bool {
	for _, text := range texts {
		if _, parsed := parse(profile, text); text != "" && !parsed {
			return false
		}
	}
	return true
}

func (r *Registry) Fits(current Settings) error {
	profile, bounds, formed := current.build()
	if !formed {
		return ErrInvalid
	}
	limits := current.Limits
	r.mu.Lock()
	spaces := make([]*workspace, 0, len(r.workspaces))
	for _, ws := range r.workspaces {
		spaces = append(spaces, ws)
	}
	over := len(spaces) > limits.Workspaces || r.runs.Load() > int64(limits.TotalRuns)
	r.mu.Unlock()
	for _, ws := range spaces {
		ws.mu.Lock()
		over = over || len(ws.runs) > limits.Runs
		for _, held := range ws.runs {
			spec := held.spec
			over = over || spec.Parts > limits.Parts || len(held.lines) > limits.Lines || !fitsText(profile, spec.Total, spec.Rounding, spec.Cost)
			if spec.Basis == ProviderDocument && held.rounding.sign() > 0 {
				bound := bounds[spec.Currency]
				over = over || bound == nil || held.rounding.exceeds(bound)
			}
			for _, posted := range held.parts {
				over = over || !fitsText(profile, posted.stated.Amount)
			}
			for _, made := range held.lines {
				over = over || !fitsText(profile, made.stated.Amount)
			}
		}
		ws.mu.Unlock()
	}
	if over {
		return ErrLimit
	}
	return nil
}
