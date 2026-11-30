package connectors

import (
	"sort"
	"time"
)

const (
	ActorHuman     = "human"
	ActorAssistant = "assistant"
	ActorSystem    = "system"

	CorrectionOpen     = "open"
	CorrectionApproved = "approved"
	CorrectionStale    = "stale"

	ReasonAINotAllowed     = "ai_not_allowed"
	ReasonNotHuman         = "not_human"
	ReasonSelfApproval     = "self_approval"
	ReasonCorrectionOpen   = "correction_open"
	ReasonNoCorrection     = "no_open_correction"
	ReasonProposalChanged  = "proposal_changed"
	ReasonFromNotCurrent   = "from_not_current"
	ReasonBelowCompletion  = "below_completion"
	ReasonNotLower         = "not_lower"
	ReasonRunningAbove     = "collection_running_above"
	maxRationaleBytes      = 2000
	maxCorrectionsRecorded = 1000
)

type Actor struct {
	ID   string
	Kind string
}

type CorrectionView struct {
	Proposal   uint64
	From       uint64
	To         uint64
	Rationale  string
	Proposer   string
	Approver   string
	State      string
	Reason     string
	ProposedAt time.Time
	DecidedAt  time.Time
}

type correction struct {
	view CorrectionView
}

func (a Actor) check() error {
	switch {
	case !validID(a.ID):
		return ErrInvalid
	case a.Kind == ActorAssistant:
		return Refusal{Reason: ReasonAINotAllowed}
	case a.Kind != ActorHuman:
		return Refusal{Reason: ReasonNotHuman}
	}
	return nil
}

func validRationale(text string) bool {
	if text == "" || len(text) > maxRationaleBytes {
		return false
	}
	for _, r := range text {
		if r < ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

func (s *subject) highestCompleted() uint64 {
	highest := s.highest
	for _, member := range s.members {
		if (member.state == Completed || member.state == Retired) && member.spec.Revision > highest {
			highest = member.spec.Revision
		}
	}
	return highest
}

func (s *subject) highestRunning() uint64 {
	highest := uint64(0)
	for _, member := range s.members {
		if member.state.running() && member.spec.Revision > highest {
			highest = member.spec.Revision
		}
	}
	return highest
}

func (s *subject) corrections() []CorrectionView {
	shown := append([]CorrectionView{}, s.history...)
	if s.open != nil {
		shown = append(shown, s.open.view)
	}
	return shown
}

func (s *subject) close(state, reason string, at time.Time) {
	s.open.view.State, s.open.view.Reason, s.open.view.DecidedAt = state, reason, at
	s.history = append(s.history, s.open.view)
	s.open = nil
}

func (r *Registry) topic(about Subject) (*subject, error) {
	if !about.valid() || (r.config.SubjectKey == KeySource) != (about.Connection == "") {
		return nil, ErrInvalid
	}
	about = about.normal()
	held := r.spaces[about.WorkspaceID]
	if held == nil || held.subjects[about] == nil {
		return nil, ErrNotFound
	}
	return held.subjects[about], nil
}

func (r *Registry) doProposeRevisionCorrection(about Subject, from, to uint64, rationale string, actor Actor) (CorrectionView, error) {
	if !r.enter() || from == 0 || to == 0 || !validRationale(rationale) {
		return CorrectionView{}, ErrInvalid
	}
	if err := actor.check(); err != nil {
		return CorrectionView{}, err
	}
	topic, err := r.topic(about)
	if err != nil {
		return CorrectionView{}, err
	}
	switch {
	case topic.open != nil:
		return CorrectionView{}, Refusal{Reason: ReasonCorrectionOpen}
	case to >= from:
		return CorrectionView{}, Refusal{Reason: ReasonNotLower}
	case from != topic.known:
		return CorrectionView{}, Refusal{Reason: ReasonFromNotCurrent}
	case to < topic.highestCompleted():
		return CorrectionView{}, Refusal{Reason: ReasonBelowCompletion}
	case to < topic.highestRunning():
		return CorrectionView{}, Refusal{Reason: ReasonRunningAbove}
	case len(topic.history) >= maxCorrectionsRecorded:
		return CorrectionView{}, ErrLimit
	}
	topic.proposals++
	topic.open = &correction{view: CorrectionView{Proposal: topic.proposals, From: from, To: to, Rationale: rationale, Proposer: actor.ID, State: CorrectionOpen, ProposedAt: r.last}}
	return topic.open.view, nil
}

func (r *Registry) doApproveRevisionCorrection(about Subject, proposal uint64, approver Actor) (CorrectionView, error) {
	if !r.enter() || proposal == 0 {
		return CorrectionView{}, ErrInvalid
	}
	if err := approver.check(); err != nil {
		return CorrectionView{}, err
	}
	topic, err := r.topic(about)
	if err != nil {
		return CorrectionView{}, err
	}
	switch {
	case topic.open == nil:
		return CorrectionView{}, Refusal{Reason: ReasonNoCorrection}
	case topic.open.view.Proposal != proposal:
		return CorrectionView{}, Refusal{Reason: ReasonProposalChanged}
	case topic.open.view.Proposer == approver.ID:
		return CorrectionView{}, Refusal{Reason: ReasonSelfApproval}
	case topic.open.view.From != topic.known:
		topic.close(CorrectionStale, ReasonFromNotCurrent, r.last)
		return topic.history[len(topic.history)-1], Refusal{Reason: ReasonFromNotCurrent}
	case topic.open.view.To < topic.highestCompleted():
		topic.close(CorrectionStale, ReasonBelowCompletion, r.last)
		return topic.history[len(topic.history)-1], Refusal{Reason: ReasonBelowCompletion}
	case topic.open.view.To < topic.highestRunning():
		topic.close(CorrectionStale, ReasonRunningAbove, r.last)
		return topic.history[len(topic.history)-1], Refusal{Reason: ReasonRunningAbove}
	}
	topic.open.view.Approver = approver.ID
	topic.known = topic.open.view.To
	topic.close(CorrectionApproved, "", r.last)
	return topic.history[len(topic.history)-1], nil
}

func (r *Registry) OpenProposers(workspace string) []string {
	defer r.leave()
	found := []string{}
	if !r.enter() {
		return found
	}
	held := r.spaces[workspace]
	if held == nil {
		return found
	}
	for _, topic := range held.subjects {
		if topic.open != nil {
			found = append(found, topic.open.view.Proposer)
		}
	}
	sort.Strings(found)
	return found
}
