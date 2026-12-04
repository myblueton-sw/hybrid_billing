package vmhistory

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

func allowAll(string) bool { return true }

func denyAll(string) bool { return false }

func sameSettings(a, b Settings) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func (r *Registry) halt(format string, args ...any) error {
	r.replaying.Store(false)
	r.failed.Store(true)
	return fmt.Errorf("%w: "+format, append([]any{ErrJournal}, args...)...)
}

func (r *Registry) fresh() bool {
	r.mu.Lock()
	empty := len(r.locks) == 0 && len(r.spent) == 0 && len(r.marks) == 0 && len(r.zones) == 0
	r.mu.Unlock()
	r.pmu.RLock()
	defined := len(r.versions) > 0 || r.pending != nil
	r.pmu.RUnlock()
	return empty && !defined && !r.failed.Load() && r.recorder.Load() == nil
}

func (r *Registry) footprint(workspaceID string) string {
	r.mu.Lock()
	admitted := len(r.locks)
	r.mu.Unlock()
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	out := fmt.Sprint(admitted)
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		home := sources[name]
		states := map[ProposalState]int{}
		for _, held := range home.proposals {
			states[held.state]++
		}
		out += fmt.Sprintf(" %s:%d:%d:%v", name, home.sequence, len(home.proposals), states)
	}
	return out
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

func (op Op) payloads() int {
	return Fact{Asset: op.Asset, Span: op.Span, Placement: op.Placement, Counter: op.Counter}.payloads()
}

func (op Op) shaped() bool {
	fact := op.payloads()
	switch op.Kind {
	case OpAsset:
		return fact == 1 && op.Asset != nil
	case OpSpan:
		return fact == 1 && op.Span != nil
	case OpPlacement:
		return fact == 1 && op.Placement != nil
	case OpCounter:
		return fact == 1 && op.Counter != nil
	case OpOriginAdd:
		return fact == 1
	case OpReadings:
		return fact == 0 && len(op.Readings) > 0
	}
	return fact == 0 && len(op.Readings) == 0
}

func (op Op) carried() bool {
	profiled := op.Kind == OpProfileInstall || op.Kind == OpProfilePropose
	windowed := op.Kind == OpWindow || op.Kind == OpWindowApplied
	return op.shaped() && (op.Settings != nil) == (op.Kind == OpSettings) && (op.Profile != nil) == profiled && (op.Proposal != nil) == (op.Kind == OpProposal) && (op.Window != nil) == windowed &&
		(op.Checkpoint != nil) == (op.Kind == OpCheckpoint) && (op.Zone != nil) == (op.Kind == OpZonePropose) && (op.Attribution != nil) == (op.Kind == OpAttribution) &&
		(op.Statement != nil) == (op.Kind == OpStatement) && (op.Eviction != nil) == (op.Kind == OpEvict) &&
		(op.Quantity != nil) == (op.Kind == OpQuantityStatement)
}

func closing(kind string) bool {
	return kind == OpProposalClose || kind == OpProfileClose || kind == OpZoneClose
}

func (r *Registry) apply(op Op, windows map[string][]Op) error {
	if !op.carried() || closing(op.Kind) != (op.Reason != "") || op.Reason != "" && op.Reason != RequesterLostRight {
		return errors.New("the record carries fields that do not fit its kind")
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
	case OpWindow:
		return r.bufferWindow(op, windows)
	case OpWindowApplied:
		return r.replayWindow(op, windows)
	case OpCheckpoint:
		return r.replayCheckpoint(op)
	case OpAttribution:
		return r.replayAttribution(op)
	case OpStatement:
		return r.replayStatement(op)
	case OpQuantityStatement:
		return r.replayQuantity(op)
	case OpEvict:
		return r.replayEvict(op)
	case OpZonePropose, OpZoneApprove, OpZoneWithdraw, OpZoneClose:
		return r.applyZone(op)
	case OpAsset, OpSpan, OpPlacement, OpCounter, OpOriginAdd:
		kind, err := r.replayFact(op)
		if err != nil {
			return err
		}
		if kind != op.Kind {
			return fmt.Errorf("the record states %s but replays as %q", op.Kind, kind)
		}
		return nil
	case OpReadings:
		_, changed, err := r.putReadings(op.Workspace, op.Source, op.ID, op.Readings)
		if err == nil && len(changed) != len(op.Readings) {
			return errors.New("the readings record holds readings that change nothing")
		}
		return err
	}
	before := r.footprint(op.Workspace)
	var err error
	switch op.Kind {
	case OpAdmit:
		if !validID(op.Workspace) {
			return ErrInvalid
		}
		_, unlock, created, admitted := r.admit(op.Workspace)
		unlock()
		if err = admitted; err == nil && !created {
			err = errors.New("the workspace was already admitted")
		}
	case OpSpanVoid:
		_, err = r.VoidSpan(op.Workspace, op.Source, op.ID, op.Void)
	case OpPlacementVoid:
		_, err = r.VoidPlacement(op.Workspace, op.Source, op.ID, op.Void)
	case OpCounterVoid:
		_, err = r.VoidCounter(op.Workspace, op.Source, op.ID, op.Void)
	case OpReadingVoid:
		_, err = r.VoidReading(op.Workspace, op.Source, op.ID, time.Unix(op.Unix, 0).UTC(), op.Revision, op.Void)
	case OpProposal:
		if op.Proposal == nil {
			return ErrInvalid
		}
		_, err = r.Propose(op.Workspace, op.Source, *op.Proposal, op.Actor)
	case OpProposalApprove:
		_, err = r.ApproveProposal(op.Workspace, op.Source, op.ID, op.Actor, allowAll)
	case OpProposalWithdraw:
		_, err = r.WithdrawProposal(op.Workspace, op.Source, op.ID, op.Actor)
	case OpProposalClose:
		_, err = r.CloseProposal(op.Workspace, op.Source, op.ID, op.Actor, denyAll)
	default:
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	if r.footprint(op.Workspace) == before {
		return errors.New("the record changes nothing that is stored")
	}
	return nil
}

func (r *Registry) replayFact(op Op) (string, error) {
	switch {
	case op.Asset != nil:
		return r.putAsset(op.Workspace, op.Source, *op.Asset)
	case op.Span != nil:
		kind, _, err := r.putSpan(op.Workspace, op.Source, *op.Span)
		return kind, err
	case op.Placement != nil:
		kind, _, err := r.putPlacement(op.Workspace, op.Source, *op.Placement)
		return kind, err
	}
	kind, _, err := r.putCounter(op.Workspace, op.Source, *op.Counter)
	return kind, err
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
		_, err := r.ApproveProfile(op.Version, op.Actor, allowAll)
		return err
	case OpProfileClose:
		_, err := r.CloseProfile(op.Version, op.Actor, denyAll)
		return err
	}
	return r.WithdrawProfile(op.Version, op.Actor)
}

func windowKey(op Op) string {
	return join(op.Workspace, op.Source, op.Window.ID)
}

func (r *Registry) bufferWindow(op Op, windows map[string][]Op) error {
	w := op.Window
	if !validID(op.Workspace) || !validID(op.Source) || !validID(w.ID) || !validID(w.Collection) || !validID(w.Artifact) || w.Part < 1 || w.Parts != 0 || w.Count != 0 || len(w.Facts) == 0 {
		return ErrInvalid
	}
	key := windowKey(op)
	if w.Part == 1 {
		windows[key] = []Op{op}
		return nil
	}
	held := windows[key]
	if len(held) != w.Part-1 {
		return errors.New("the window record does not follow its previous part")
	}
	first := held[0]
	if !first.At.Equal(op.At) || first.Window.Collection != w.Collection || first.Window.Artifact != w.Artifact {
		return errors.New("the window record does not match its first part")
	}
	windows[key] = append(held, op)
	return nil
}

func (r *Registry) replayWindow(op Op, windows map[string][]Op) error {
	w := op.Window
	if !validID(op.Workspace) || !validID(op.Source) || !validID(w.ID) || w.Collection != "" || w.Artifact != "" || w.Part != 0 || len(w.Facts) != 0 {
		return ErrInvalid
	}
	key := windowKey(op)
	held := windows[key]
	delete(windows, key)
	if len(held) == 0 || len(held) != w.Parts || !held[0].At.Equal(op.At) {
		return errors.New("the window marker does not match its records")
	}
	first := *held[0].Window
	var facts []Fact
	for index, part := range held {
		for position, fact := range part.Window.Facts {
			last := len(facts) - 1
			if index > 0 && position == 0 && fact.Series != nil && last >= 0 && facts[last].Series != nil && facts[last].Series.Counter == fact.Series.Counter {
				merged := Series{Counter: fact.Series.Counter, Samples: append(append([]Sample(nil), facts[last].Series.Samples...), fact.Series.Samples...)}
				facts[last] = Fact{Series: &merged}
				continue
			}
			facts = append(facts, fact)
		}
	}
	whole := Window{ID: first.ID, Collection: first.Collection, Artifact: first.Artifact, Facts: facts}
	if weightOf(facts) != w.Count || !whole.stated(Limits{Batch: w.Count}) {
		return errors.New("the window records do not form the window the marker states")
	}
	sources, unlock := r.enter(op.Workspace)
	defer unlock()
	if sources == nil {
		return ErrNotFound
	}
	check := r.judge(op.Workspace)
	for index, fact := range facts {
		kept, err := r.applyFact(sources, op.Source, whole, fact, op.At, check, nil)
		if err != nil {
			return fmt.Errorf("window fact %d: %w", index+1, err)
		}
		if kept == nil || kept.weight() != fact.weight() {
			return fmt.Errorf("window fact %d changes nothing that is stored", index+1)
		}
	}
	return nil
}

func (r *Registry) Restore(ops []Op, recorder Recorder, current Settings, initial Profile) error {
	if r == nil || !r.built {
		return ErrInvalid
	}
	if _, canonical := initial.canonical(); !current.valid() || !canonical {
		return ErrInvalid
	}
	if !r.fresh() {
		return ErrConflict
	}
	r.replaying.Store(true)
	windows := map[string][]Op{}
	var recorded *Settings
	for index, op := range ops {
		if op.At.IsZero() {
			return r.halt("record %d has no time", index+1)
		}
		size, err := sizeOf(op)
		if err != nil {
			return r.halt("record %d does not encode", index+1)
		}
		r.mu.Lock()
		r.replayAt = op.At.UTC()
		if op.Workspace != "" {
			r.spent[op.Workspace] += size
		}
		r.mu.Unlock()
		if op.Kind == OpSettings {
			if op.Settings == nil || !op.Settings.valid() || op.Workspace != "" || !op.carried() {
				return r.halt("record %d holds settings that are not valid", index+1)
			}
			recorded = op.Settings
			r.limits, r.settings = op.Settings.Limits.withDefaults(), *op.Settings
			continue
		}
		if recorded == nil {
			return r.halt("record %d comes before any settings", index+1)
		}
		if err := r.apply(op, windows); err != nil {
			return r.halt("record %d (%s) does not replay: %v", index+1, op.Kind, err)
		}
	}
	r.replaying.Store(false)
	if err := r.Fits(current); err != nil {
		return r.halt("the current settings do not hold what is stored: %v", err)
	}
	r.mu.Lock()
	r.limits, r.settings = current.Limits.withDefaults(), current
	if recorder != nil {
		r.total = recorder.Size()
	}
	r.mu.Unlock()
	if recorder != nil {
		r.recorder.Store(&recorderBox{recorder: recorder})
		if recorded == nil || !sameSettings(*recorded, current) {
			at, _ := r.tick()
			stored := current
			if err := r.commit("", nil, Op{Kind: OpSettings, At: at, Settings: &stored}); err != nil {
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

func (r *Registry) Fits(current Settings) error {
	if !current.valid() {
		return ErrInvalid
	}
	limits := current.Limits.withDefaults()
	r.mu.Lock()
	spaces := make([]map[string]*source, 0, len(r.workspaces))
	locks := make([]*sync.Mutex, 0, len(r.workspaces))
	for id, sources := range r.workspaces {
		spaces, locks = append(spaces, sources), append(locks, r.locks[id])
	}
	over := len(r.locks) > limits.Workspaces
	r.mu.Unlock()
	for index, sources := range spaces {
		locks[index].Lock()
		over = over || len(sources) > limits.Sources
		for _, home := range sources {
			over = over || len(home.assets) > limits.Assets || len(home.maps) > limits.Assets || home.pending > maxProposals
			for _, owner := range home.assets {
				over = over || owner.spans > limits.Spans || owner.placed > limits.Placements || len(owner.counters) > limits.Counters || len(owner.groups) > limits.Counters || len(owner.losses) > limits.Spans
				for _, meter := range owner.counters {
					over = over || len(meter.readings)+meter.buried > limits.Readings || meter.spec.MaxGap > limits.MaxGap
				}
			}
		}
		locks[index].Unlock()
	}
	if over {
		return ErrLimit
	}
	return nil
}
