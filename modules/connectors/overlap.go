package connectors

import (
	"sort"
	"time"
)

const (
	ReasonCovered     = "covered_by_parent"
	ReasonOverlapping = "overlapping"
)

type AttributionView struct {
	Member        string
	From          time.Time
	To            time.Time
	Parent        string
	ParentSubject Subject
	Parts         []PartView
}

func intersects(a, b Subject) bool {
	return a.PeriodStart.Before(b.PeriodEnd) && b.PeriodStart.Before(a.PeriodEnd)
}

func alike(a, b Subject) bool {
	return a.WorkspaceID == b.WorkspaceID && a.Mode == b.Mode && a.Provider == b.Provider && a.Operation == b.Operation && a.Kind == b.Kind
}

func (held *space) membership(parent *collection, member Subject) (Member, bool) {
	link := held.bindings[parent.spec.Connection]
	if link == nil || !listed(link.stated.Scopes, parent.about.ScopeID) {
		return Member{}, false
	}
	for _, listedMember := range link.stated.Members {
		if listedMember.Scope == member.ScopeID {
			return listedMember, true
		}
	}
	return Member{}, false
}

func samePeriod(a, b Subject) bool {
	return a.PeriodStart.Equal(b.PeriodStart) && a.PeriodEnd.Equal(b.PeriodEnd)
}

func membershipOf(m Member) Subject { return Subject{PeriodStart: m.From, PeriodEnd: m.To} }

func (held *space) relations(about Subject) (*collection, []string) {
	var cover *collection
	overlapping := []string{}
	var own *collection
	if topic := held.subjects[about]; topic != nil {
		own = topic.effective
	}
	for other, topic := range held.subjects {
		effective := topic.effective
		if other == about || effective == nil || !alike(other, about) || !intersects(other, about) {
			continue
		}
		if other.ScopeID == about.ScopeID {
			overlapping = append(overlapping, effective.spec.ID)
			continue
		}
		if member, isMember := held.membership(effective, about); isMember {
			switch {
			case samePeriod(other, about) && within(member.From, member.To, about.PeriodStart, about.PeriodEnd):
				cover = effective
			case intersects(membershipOf(member), about):
				overlapping = append(overlapping, effective.spec.ID)
			}
			continue
		}
		if own == nil {
			continue
		}
		if member, isMember := held.membership(own, other); isMember && intersects(membershipOf(member), other) &&
			!(samePeriod(other, about) && within(member.From, member.To, other.PeriodStart, other.PeriodEnd)) {
			overlapping = append(overlapping, effective.spec.ID)
		}
	}
	sort.Strings(overlapping)
	return cover, overlapping
}

func (r *Registry) countable(shown EffectiveView, effective *collection) bool {
	if shown.Collection == nil || effective == nil || shown.Mode != ModeProvider || shown.Covered || len(shown.Overlapping) > 0 {
		return false
	}
	for _, other := range shown.Others {
		if other.Standing == Conflicting {
			return false
		}
	}
	if shown.Stale && !r.config.CountStale {
		return false
	}
	withdrawn := shown.Present.Answer != Allowed || shown.Present.Revision != effective.capability
	return !withdrawn || r.config.CountWithdrawn
}

func (r *Registry) Attribution(member Subject) (AttributionView, error) {
	defer r.leave()
	if !r.enter() || !member.valid() || (r.config.SubjectKey == KeySource) != (member.Connection == "") {
		return AttributionView{}, ErrInvalid
	}
	member = member.normal()
	held := r.spaces[member.WorkspaceID]
	if held == nil {
		return AttributionView{}, ErrNotFound
	}
	cover, _ := held.relations(member)
	if cover == nil {
		return AttributionView{}, ErrNotFound
	}
	listedMember, _ := held.membership(cover, member)
	view := cover.view()
	return AttributionView{Member: member.ScopeID, From: listedMember.From, To: listedMember.To, Parent: cover.spec.ID, ParentSubject: cover.about, Parts: view.Parts}, nil
}
