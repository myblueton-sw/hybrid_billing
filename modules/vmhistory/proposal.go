package vmhistory

import (
	"reflect"
	"sort"
	"time"
)

const (
	maxProposals       = 10000
	RequesterLostRight = "requester_lost_right"
)

type ProposalKind string

const (
	ProposeSpan           ProposalKind = "span"
	ProposePlacement      ProposalKind = "placement"
	ProposeMeterGroup     ProposalKind = "meter_group"
	VoidSpanProposal      ProposalKind = "span_void"
	VoidPlacementProposal ProposalKind = "placement_void"
	VoidGroupProposal     ProposalKind = "meter_group_void"
	ProposeAcceptLoss     ProposalKind = "accept_loss"
	VoidLossProposal      ProposalKind = "accept_loss_void"
)

type Proposal struct {
	ID        string       `json:",omitempty"`
	Kind      ProposalKind `json:",omitempty"`
	Span      *Span        `json:",omitempty"`
	Placement *Placement   `json:",omitempty"`
	Group     *MeterGroup  `json:",omitempty"`
	Target    string       `json:",omitempty"`
	Reason    VoidReason   `json:",omitempty"`
	Loss      *AcceptLoss  `json:",omitempty"`
	Aggregate *Aggregate   `json:",omitempty"`
	Map       *OrgMap      `json:",omitempty"`
	Scope     *HostScope   `json:",omitempty"`
}

type ProposalState string

const (
	ProposalPending   ProposalState = "proposed"
	ProposalApproved  ProposalState = "approved"
	ProposalWithdrawn ProposalState = "withdrawn"
	ProposalClosed    ProposalState = "closed"
)

type ProposalView struct {
	Proposal Proposal
	State    ProposalState
	Proposer string
	Approver string
	Closer   string
	Closing  string
	Proposed time.Time
	Decided  time.Time
}

type proposal struct {
	spec     Proposal
	state    ProposalState
	proposer string
	approver string
	closer   string
	proposed time.Time
	decided  time.Time
}

func (p Proposal) copied() Proposal {
	made := p
	if p.Span != nil {
		held := *p.Span
		held.Origins = copyOrigins(p.Span.Origins)
		made.Span = &held
	}
	if p.Placement != nil {
		held := *p.Placement
		held.Origins = copyOrigins(p.Placement.Origins)
		made.Placement = &held
	}
	if p.Group != nil {
		held := *p.Group
		held.Members = append([]string(nil), p.Group.Members...)
		held.Origins = copyOrigins(p.Group.Origins)
		made.Group = &held
	}
	if p.Loss != nil {
		held := p.Loss.copied()
		made.Loss = &held
	}
	if p.Aggregate != nil {
		held := p.Aggregate.copied()
		made.Aggregate = &held
	}
	if p.Map != nil {
		held := p.Map.copied()
		made.Map = &held
	}
	if p.Scope != nil {
		held := p.Scope.copied()
		made.Scope = &held
	}
	return made
}

func (held *proposal) view() ProposalView {
	out := ProposalView{Proposal: held.spec.copied(), State: held.state, Proposer: held.proposer, Approver: held.approver, Closer: held.closer, Proposed: held.proposed, Decided: held.decided}
	if held.state == ProposalClosed {
		out.Closing = RequesterLostRight
	}
	return out
}

type staged struct {
	span      *span
	placement *placement
	group     MeterGroup
	loss      AcceptLoss
	orgMap    OrgMap
	scope     HostScope
}

func (r *Registry) formed(p Proposal) (Proposal, staged, bool) {
	var out staged
	if !validID(p.ID) || p.Kind != ProposeAggregate && p.Aggregate != nil || p.Kind != ProposeOrgMap && p.Map != nil || p.Kind != ProposeHostScope && p.Scope != nil {
		return Proposal{}, out, false
	}
	made := Proposal{ID: p.ID, Kind: p.Kind}
	switch p.Kind {
	case ProposeSpan:
		if p.Span == nil || p.Placement != nil || p.Group != nil || p.Loss != nil || p.Target != "" || p.Reason != "" || p.Span.Basis != BasisOperator || len(p.Span.Origins) > 0 {
			return Proposal{}, out, false
		}
		held, formed := r.spanOf(*p.Span)
		if !formed {
			return Proposal{}, out, false
		}
		made.Span, out.span = &held.spec, held
	case ProposePlacement:
		if p.Placement == nil || p.Span != nil || p.Group != nil || p.Loss != nil || p.Target != "" || p.Reason != "" || p.Placement.Basis != BasisOperator || len(p.Placement.Origins) > 0 {
			return Proposal{}, out, false
		}
		held, formed := placementOf(*p.Placement)
		if !formed {
			return Proposal{}, out, false
		}
		made.Placement, out.placement = &held.spec, held
	case ProposeMeterGroup:
		if p.Group == nil || p.Span != nil || p.Placement != nil || p.Loss != nil || p.Target != "" || p.Reason != "" || len(p.Group.Origins) > 0 {
			return Proposal{}, out, false
		}
		group, formed := p.Group.canonical(r.limits)
		if !formed {
			return Proposal{}, out, false
		}
		made.Group, out.group = &group, group
	case ProposeAcceptLoss:
		if p.Loss == nil || p.Span != nil || p.Placement != nil || p.Group != nil || p.Target != "" || p.Reason != "" {
			return Proposal{}, out, false
		}
		stated, formed := p.Loss.canonical(r.limits)
		if !formed {
			return Proposal{}, out, false
		}
		made.Loss, out.loss = &stated, stated
	case ProposeAggregate:
		if p.Aggregate == nil || p.Span != nil || p.Placement != nil || p.Group != nil || p.Loss != nil || p.Target != "" || p.Reason != "" || !p.Aggregate.formed() {
			return Proposal{}, out, false
		}
		held := p.Aggregate.copied()
		made.Aggregate = &held
	case ProposeOrgMap:
		if p.Map == nil || p.Span != nil || p.Placement != nil || p.Group != nil || p.Loss != nil || p.Target != "" || p.Reason != "" {
			return Proposal{}, out, false
		}
		stated, formed := p.Map.canonical()
		if !formed {
			return Proposal{}, out, false
		}
		made.Map, out.orgMap = &stated, stated
	case ProposeHostScope:
		if p.Scope == nil || p.Span != nil || p.Placement != nil || p.Group != nil || p.Loss != nil || p.Target != "" || p.Reason != "" {
			return Proposal{}, out, false
		}
		stated, formed := p.Scope.canonical()
		if !formed {
			return Proposal{}, out, false
		}
		made.Scope, out.scope = &stated, stated
	case VoidSpanProposal, VoidPlacementProposal, VoidGroupProposal, VoidLossProposal, VoidOrgMapProposal, VoidHostScopeProposal:
		if p.Span != nil || p.Placement != nil || p.Group != nil || p.Loss != nil || !validID(p.Target) || (p.Reason != WrongReport && p.Reason != ByOperator) {
			return Proposal{}, out, false
		}
		made.Target, made.Reason = p.Target, p.Reason
	default:
		return Proposal{}, out, false
	}
	return made.copied(), out, true
}

type reach struct {
	asset    *asset
	from, to time.Time
}

func lifetime(owner *asset) reach {
	return reach{asset: owner, from: owner.spec.Created, to: owner.spec.Deleted}
}

func (r *Registry) attempt(home *source, p Proposal, made staged, now time.Time, dry bool) ([]reach, error) {
	switch p.Kind {
	case ProposeSpan:
		if home.assets[p.Span.Asset] == nil {
			return nil, ErrNotFound
		}
		if earlier := home.spans[p.Span.ID]; earlier != nil {
			return nil, ErrConflict
		}
		owner := home.assets[p.Span.Asset]
		if dry {
			_, err := r.storeSpan(home, made.span, now, true, nil)
			return []reach{{asset: owner, from: made.span.spec.From, to: made.span.spec.To}}, err
		}
		applied := *made.span
		applied.spec.Origins = []Origin{{Proposal: p.ID}}
		_, err := r.storeSpan(home, &applied, now, false, nil)
		return nil, err
	case ProposePlacement:
		vm, host := home.assets[p.Placement.VM], home.assets[p.Placement.Host]
		if vm == nil || host == nil {
			return nil, ErrNotFound
		}
		if home.placements[p.Placement.ID] != nil {
			return nil, ErrConflict
		}
		if dry {
			_, err := r.storePlacement(home, made.placement, now, true, nil)
			return []reach{{asset: vm, from: made.placement.spec.From, to: made.placement.spec.To}, {asset: host, from: made.placement.spec.From, to: made.placement.spec.To}}, err
		}
		applied := *made.placement
		applied.spec.Origins = []Origin{{Proposal: p.ID}}
		_, err := r.storePlacement(home, &applied, now, false, nil)
		return nil, err
	case ProposeMeterGroup:
		owner, earlier, err := r.checkGroup(home, made.group)
		switch {
		case err != nil:
			return nil, err
		case earlier != nil:
			return nil, ErrConflict
		case dry:
			return []reach{lifetime(owner)}, nil
		}
		_, err = r.storeGroup(home, made.group, Origin{Proposal: p.ID})
		return nil, err
	case VoidSpanProposal:
		held := home.spans[p.Target]
		switch {
		case held == nil:
			return nil, ErrNotFound
		case held.state == Voided:
			return nil, ErrRejected
		case dry:
			return []reach{{asset: held.owner, from: held.spec.From, to: held.spec.To}}, nil
		}
		home.voidSpan(held, p.Reason)
		return nil, nil
	case ProposeAcceptLoss, VoidLossProposal:
		return r.attemptLoss(home, p, made, dry)
	case ProposeAggregate:
		if !dry {
			home.storeAggregate(p)
		}
		return nil, nil
	case ProposeOrgMap, VoidOrgMapProposal:
		return r.attemptMap(home, p, made, dry)
	case ProposeHostScope, VoidHostScopeProposal:
		return r.attemptScope(home, p, made, dry)
	case VoidPlacementProposal:
		held := home.placements[p.Target]
		switch {
		case held == nil:
			return nil, ErrNotFound
		case held.state == Voided:
			return nil, ErrRejected
		case dry:
			return []reach{{asset: held.vm, from: held.spec.From, to: held.spec.To}, {asset: held.host, from: held.spec.From, to: held.spec.To}}, nil
		}
		home.voidPlacement(held, p.Reason)
		return nil, nil
	}
	held := home.groups[p.Target]
	switch {
	case held == nil:
		return nil, ErrNotFound
	case held.state == Voided:
		return nil, ErrRejected
	case dry:
		return []reach{lifetime(held.owner)}, nil
	}
	_, err := home.voidGroup(p.Target, p.Reason, false)
	return nil, err
}

func (home *source) hostReaches(reaches []reach) []reach {
	out := append([]reach(nil), reaches...)
	ids := make([]string, 0, len(home.placements))
	for id := range home.placements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, scope := range reaches {
		if scope.asset.spec.Kind == Host {
			continue
		}
		for _, id := range ids {
			held := home.placements[id]
			if held.vm != scope.asset || !held.spec.From.Before(scope.to) && !scope.to.IsZero() || !scope.from.Before(held.spec.To) {
				continue
			}
			end := held.spec.To
			if !scope.to.IsZero() {
				end = earlier(end, scope.to)
			}
			out = appendReach(out, reach{asset: held.host, from: later(held.spec.From, scope.from), to: end})
		}
	}
	return out
}

func appendReach(list []reach, made reach) []reach {
	for _, held := range list {
		if held.asset == made.asset && held.from.Equal(made.from) && held.to.Equal(made.to) {
			return list
		}
	}
	return append(list, made)
}

func (r *Registry) inUse(workspaceID, name string, home *source, reaches []reach) error {
	if r.replaying.Load() || len(reaches) == 0 {
		return nil
	}
	port := r.wired().Uses
	if port == nil {
		return ErrUnavailable
	}
	for _, scope := range home.hostReaches(reaches) {
		switch port.InUse(workspaceID, name, scope.asset.spec.ID, scope.from, scope.to) {
		case UseFree:
		case UseHeld:
			return ErrInUse
		default:
			return ErrUnavailable
		}
	}
	return nil
}

func (r *Registry) check(workspaceID, name string, home *source, p Proposal, made staged, now time.Time) error {
	if p.Kind == ProposeAggregate {
		return r.checkAggregate(workspaceID, name, home, p.ID, *p.Aggregate, now)
	}
	reaches, err := r.attempt(home, p, made, now, true)
	if err != nil {
		return err
	}
	if p.Kind == ProposeOrgMap {
		return r.known(workspaceID, p.Map.Organization)
	}
	return r.inUse(workspaceID, name, home, reaches)
}

func (r *Registry) Propose(workspaceID, name string, stated Proposal, proposer string) (ProposalView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(proposer) {
		return ProposalView{}, ErrInvalid
	}
	p, made, formed := r.formed(stated)
	if !formed || p.Kind == ProposeAggregate && !r.replaying.Load() {
		return ProposalView{}, ErrInvalid
	}
	if r.stopped() {
		return ProposalView{}, ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return ProposalView{}, ErrNotFound
	}
	if earlier := home.proposals[p.ID]; earlier != nil {
		if earlier.proposer != proposer || !reflect.DeepEqual(earlier.spec, p) || earlier.state != ProposalPending && earlier.state != ProposalApproved {
			return ProposalView{}, ErrConflict
		}
		return earlier.view(), nil
	}
	if err := r.check(workspaceID, name, home, p, made, now); err != nil {
		return ProposalView{}, err
	}
	return r.record(workspaceID, name, home, p, proposer, now)
}

func (r *Registry) record(workspaceID, name string, home *source, p Proposal, proposer string, now time.Time) (ProposalView, error) {
	if home.pending >= maxProposals {
		return ProposalView{}, ErrLimit
	}
	stored := p.copied()
	if err := r.commit(workspaceID, nil, Op{Kind: OpProposal, At: now, Workspace: workspaceID, Source: name, Proposal: &stored, Actor: proposer}); err != nil {
		return ProposalView{}, err
	}
	held := &proposal{spec: p, state: ProposalPending, proposer: proposer, proposed: now}
	home.proposals[p.ID] = held
	home.pending++
	return held.view(), nil
}

func (r *Registry) held(workspaceID, name, id string) (*proposal, ProposalView, error) {
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.proposals[id] == nil {
		return nil, ProposalView{}, ErrNotFound
	}
	return home.proposals[id], home.proposals[id].view(), nil
}

func (r *Registry) ApproveProposal(workspaceID, name, id, approver string, entitled func(actor string) bool) (ProposalView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !validID(approver) || entitled == nil {
		return ProposalView{}, ErrInvalid
	}
	held, seen, err := r.held(workspaceID, name, id)
	switch {
	case err != nil:
		return ProposalView{}, err
	case seen.State == ProposalApproved && seen.Approver == approver:
		return seen, nil
	case seen.State != ProposalPending:
		return ProposalView{}, ErrConflict
	case seen.Proposer == approver || !entitled(seen.Proposer) || !entitled(approver):
		return ProposalView{}, ErrRejected
	case r.stopped():
		return ProposalView{}, ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if held.state != ProposalPending {
		return ProposalView{}, ErrConflict
	}
	p, made, ok := r.formed(held.spec)
	if !ok {
		return ProposalView{}, ErrRejected
	}
	if err := r.check(workspaceID, name, home, p, made, now); err != nil {
		return ProposalView{}, err
	}
	if err := r.commit(workspaceID, nil, Op{Kind: OpProposalApprove, At: now, Workspace: workspaceID, Source: name, ID: id, Actor: approver}); err != nil {
		return ProposalView{}, err
	}
	if _, err := r.attempt(home, p, made, now, false); err != nil {
		if r.recording() != nil {
			r.failed.Store(true)
		}
		return ProposalView{}, err
	}
	held.state, held.approver, held.decided = ProposalApproved, approver, now
	home.pending--
	return held.view(), nil
}

func (r *Registry) WithdrawProposal(workspaceID, name, id, proposer string) (ProposalView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !validID(proposer) {
		return ProposalView{}, ErrInvalid
	}
	if r.stopped() {
		return ProposalView{}, ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.proposals[id] == nil {
		return ProposalView{}, ErrNotFound
	}
	held := home.proposals[id]
	switch {
	case held.proposer != proposer:
		return ProposalView{}, ErrRejected
	case held.state == ProposalWithdrawn:
		return held.view(), nil
	case held.state != ProposalPending:
		return ProposalView{}, ErrConflict
	}
	if err := r.commit(workspaceID, nil, Op{Kind: OpProposalWithdraw, At: now, Workspace: workspaceID, Source: name, ID: id, Actor: proposer}); err != nil {
		return ProposalView{}, err
	}
	held.state, held.decided = ProposalWithdrawn, now
	home.pending--
	return held.view(), nil
}

func (r *Registry) CloseProposal(workspaceID, name, id, trigger string, entitled func(actor string) bool) (ProposalView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(name) || !validID(id) || !validID(trigger) || entitled == nil {
		return ProposalView{}, ErrInvalid
	}
	held, seen, err := r.held(workspaceID, name, id)
	switch {
	case err != nil:
		return ProposalView{}, err
	case seen.State != ProposalPending:
		return ProposalView{}, ErrConflict
	case entitled(seen.Proposer):
		return ProposalView{}, ErrRejected
	case r.stopped():
		return ProposalView{}, ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if held.state != ProposalPending {
		return ProposalView{}, ErrConflict
	}
	if err := r.commit(workspaceID, nil, Op{Kind: OpProposalClose, At: now, Workspace: workspaceID, Source: name, ID: id, Actor: trigger, Reason: RequesterLostRight}); err != nil {
		return ProposalView{}, err
	}
	held.state, held.closer, held.decided = ProposalClosed, trigger, now
	sources[name].pending--
	return held.view(), nil
}

func (r *Registry) ProposalOf(workspaceID, name, id string) (ProposalView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return ProposalView{}, ErrInvalid
	}
	_, seen, err := r.held(workspaceID, name, id)
	return seen, err
}

type PendingProposal struct {
	Source   string `json:",omitempty"`
	ID       string `json:",omitempty"`
	Zone     int    `json:",omitempty"`
	Proposer string
}

func (r *Registry) PendingProposals(workspaceID string) ([]PendingProposal, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return nil, nil
	}
	var out []PendingProposal
	for name, home := range sources {
		for id, held := range home.proposals {
			if held.state == ProposalPending {
				out = append(out, PendingProposal{Source: name, ID: id, Proposer: held.proposer})
			}
		}
	}
	sort.Slice(out, func(a, b int) bool {
		return out[a].Source < out[b].Source || out[a].Source == out[b].Source && out[a].ID < out[b].ID
	})
	if pending := r.zonesOf(workspaceID).pending; pending != nil {
		out = append(out, PendingProposal{Zone: pending.number, Proposer: pending.proposer})
	}
	return out, nil
}
