package marketplace

import (
	"sort"
	"strconv"
)

type Task struct {
	Transaction string
	Event       string
	Kind        string
	Source      string
	Due         string
	State       string
	Resolution  string
}

type TaskFilter struct {
	Transaction      string
	Kind             string
	State            string
	AfterTransaction string
	AfterEvent       string
}

func sealedTop(st *stored, month string) *revision {
	s := st.statements[month]
	if s == nil || s.highest().state != StateSealed {
		return nil
	}
	return s.highest()
}

func statementRecord(month string, rev *revision) string {
	return "statement:" + month + ":" + strconv.Itoa(rev.number)
}

func versionRecord(v *storedVersion) string { return "version:" + strconv.Itoa(v.v.Number) }

func (r *Registry) creditMatches(st *stored, e Event, month string, credit Line) bool {
	if e.Source != credit.Source || e.Original.Month != month || !credit.Credit || !same(r.sum(credit.Charged), r.sum(e.Amount)) {
		return false
	}
	original, _ := lineOf(st.statements[month].revisions[e.Original.Revision-1].facts, e.Original.Source)
	return credit.Kind == original.Kind && credit.Discount.State == original.Discount.State
}

func (r *Registry) refundApplied(st *stored, e Event) string {
	rev := sealedTop(st, e.Original.Month)
	if rev == nil {
		return ""
	}
	credit, found := lineOf(rev.facts, e.Source)
	if !found || !r.creditMatches(st, e, e.Original.Month, credit) {
		return ""
	}
	return statementRecord(e.Original.Month, rev)
}

func (r *Registry) resolution(st *stored, item *storedEvent) string {
	e := item.e
	switch e.Kind {
	case EventRefund:
		return r.refundApplied(st, e)
	case EventRenewal:
		for _, v := range st.versions {
			if v.state == VersionApproved && v.v.Number > item.after && v.v.TermEnd > item.baseline {
				return versionRecord(v)
			}
		}
	case EventEnd:
		if v := st.inForce(e.Month); v.v.TermEnd <= e.Month {
			return versionRecord(v)
		}
	case EventExcess:
		if rev := sealedTop(st, e.Month); rev != nil {
			if line, found := lineOf(rev.facts, e.Source); found && !line.Credit && line.Kind == KindOther {
				return statementRecord(e.Month, rev)
			}
		}
	case EventInstalment:
		if rev := sealedTop(st, e.Due); rev != nil {
			return statementRecord(e.Due, rev)
		}
	}
	return ""
}

func dueOf(e Event) string {
	switch e.Kind {
	case EventRefund:
		return e.Original.Month
	case EventRenewal, EventInstalment:
		return e.Due
	}
	return e.Month
}

func (r *Registry) Tasks(workspace string, filter TaskFilter) ([]Task, error) {
	if !validID(workspace) || !optionalID(filter.Transaction) || filter.Kind != "" && !eventKinds[filter.Kind] ||
		filter.State != "" && filter.State != TaskOpen && filter.State != TaskResolved ||
		!optionalID(filter.AfterTransaction) || !optionalID(filter.AfterEvent) || filter.AfterTransaction == "" && filter.AfterEvent != "" {
		return nil, ErrInvalid
	}
	r.enter()
	defer r.leave()
	members := []*stored{}
	if filter.Transaction != "" {
		st, err := r.find(workspace, filter.Transaction)
		if err != nil {
			return nil, err
		}
		members = append(members, st)
	} else if s := r.space(workspace, false); s != nil {
		for _, st := range s.transactions {
			members = append(members, st)
		}
		sort.Slice(members, func(a, b int) bool { return members[a].t.ID < members[b].t.ID })
	}
	out := []Task{}
	for _, st := range members {
		if st.t.ID < filter.AfterTransaction {
			continue
		}
		for _, item := range st.sortedEvents() {
			e := item.e
			if st.t.ID == filter.AfterTransaction && e.ID <= filter.AfterEvent {
				continue
			}
			if len(out) == r.limits.Lines {
				return out, nil
			}
			task := Task{Transaction: st.t.ID, Event: e.ID, Kind: e.Kind, Source: e.Source, Due: dueOf(e), State: TaskOpen, Resolution: r.resolution(st, item)}
			if task.Resolution != "" {
				task.State = TaskResolved
			}
			if filter.Kind != "" && filter.Kind != task.Kind || filter.State != "" && filter.State != task.State {
				continue
			}
			out = append(out, task)
		}
	}
	return out, nil
}
