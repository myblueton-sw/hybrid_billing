package claims

import "time"

type dismissal struct {
	v DismissalView
}

func pairKey(a, b string) [2]string {
	if b < a {
		a, b = b, a
	}
	return [2]string{a, b}
}

func (r *Registry) restated(s *space, a Application, skip *application, now time.Time) bool {
	if a.Mode != ModeSource || a.Fingerprint == "" {
		return false
	}
	for _, other := range s.scopes[a.Scope] {
		if other == skip || other.a.Mode != ModeSource || other.a.Source == a.Source || other.a.Fingerprint != a.Fingerprint || !r.active(other, now) {
			continue
		}
		if d := s.dismissals[pairKey(a.Source, other.a.Source)]; d != nil && d.v.State == DismissalEffective {
			continue
		}
		if a.CorrectsKind == CorrectsReversal {
			if rev := s.reversals[a.Corrects]; rev != nil && rev.state == ReversalEffective && s.applications[rev.r.Application].a.Source == other.a.Source {
				continue
			}
		}
		return true
	}
	return false
}

func viewDismissal(d *dismissal) DismissalView { return d.v }

func (r *Registry) DismissRestatement(workspace, source, other, author string) (DismissalView, error) {
	if !validID(workspace) || !validID(source) || !validID(other) || source == other || !validID(author) {
		return DismissalView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.sources[source] == nil && s.sources[other] == nil {
		return DismissalView{}, ErrNotFound
	}
	key := pairKey(source, other)
	if d := s.dismissals[key]; d != nil {
		if d.v.Author != author {
			return DismissalView{}, ErrConflict
		}
		return viewDismissal(d), nil
	}
	if len(s.dismissals) >= r.limits.share(r.limits.Dismissals) {
		return DismissalView{}, ErrLimit
	}
	if err := r.note(Op{Kind: OpDismissal, At: now, Workspace: workspace, Actor: author, Source: source, Other: other}); err != nil {
		return DismissalView{}, err
	}
	d := &dismissal{v: DismissalView{Source: key[0], Other: key[1], State: DismissalPending, Author: author, WrittenAt: now}}
	s.dismissals[key] = d
	return viewDismissal(d), nil
}

func (r *Registry) ApproveDismissal(workspace, source, other, approver string) (DismissalView, error) {
	if !validID(workspace) || !validID(source) || !validID(other) || source == other || !validID(approver) {
		return DismissalView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.dismissals[pairKey(source, other)] == nil {
		return DismissalView{}, ErrNotFound
	}
	d := s.dismissals[pairKey(source, other)]
	switch {
	case d.v.Approver == approver:
		return viewDismissal(d), nil
	case d.v.Approver != "":
		return DismissalView{}, ErrConflict
	case d.v.Author == approver:
		return DismissalView{}, ErrRejected
	}
	if err := r.note(Op{Kind: OpDismissalApproval, At: now, Workspace: workspace, Actor: approver, Source: source, Other: other}); err != nil {
		return DismissalView{}, err
	}
	d.v.State, d.v.Approver, d.v.ApprovedAt = DismissalEffective, approver, now
	return viewDismissal(d), nil
}

func (r *Registry) Dismissal(workspace, source, other string) (DismissalView, error) {
	if !validID(workspace) || !validID(source) || !validID(other) || source == other {
		return DismissalView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	if s == nil || s.dismissals[pairKey(source, other)] == nil {
		return DismissalView{}, ErrNotFound
	}
	return viewDismissal(s.dismissals[pairKey(source, other)]), nil
}
