package fx

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/exact"
)

type calendarRevision struct {
	input      CalendarInput
	from       time.Time
	to         time.Time
	weekend    [7]bool
	holidays   map[time.Time]bool
	first      time.Time
	state      string
	recordedAt time.Time
	approval   *Approvals
}

type calendar struct {
	revisions []*calendarRevision
}

func (c *calendarRevision) covers(day time.Time) bool { return !day.Before(c.from) && !day.After(c.to) }

func (c *calendarRevision) business(day time.Time) bool {
	return c.covers(day) && !c.weekend[day.Weekday()] && !c.holidays[day]
}

func (c *calendarRevision) previous(day time.Time, window int) (time.Time, int, bool) {
	for back := 1; back <= window; back++ {
		earlier := day.AddDate(0, 0, -back)
		if earlier.Before(c.from) {
			break
		}
		if c.business(earlier) {
			return earlier, back, true
		}
	}
	return time.Time{}, 0, false
}

func daysBetween(from, to time.Time) int { return int(to.Sub(from) / (24 * time.Hour)) }

func copyCalendarInput(in CalendarInput) CalendarInput {
	in.Weekend = append([]int{}, in.Weekend...)
	in.Holidays = append([]string{}, in.Holidays...)
	return in
}

func sameCalendarInput(a, b CalendarInput) bool {
	if a.Revision != b.Revision || a.From != b.From || a.To != b.To || a.Evidence != b.Evidence || a.Author != b.Author ||
		len(a.Weekend) != len(b.Weekend) || len(a.Holidays) != len(b.Holidays) {
		return false
	}
	for index := range a.Weekend {
		if a.Weekend[index] != b.Weekend[index] {
			return false
		}
	}
	for index := range a.Holidays {
		if a.Holidays[index] != b.Holidays[index] {
			return false
		}
	}
	return true
}

func (r *Registry) formCalendar(workspace, id string, in CalendarInput) (*calendarRevision, bool) {
	from, okFrom := parseDate(in.From)
	to, okTo := parseDate(in.To)
	if !validID(workspace) || !validID(id) || in.Revision < 1 || in.Revision > r.limits.Revisions || !okFrom || !okTo ||
		to.Before(from) || daysBetween(from, to) > maxCalendarDays || len(in.Weekend) > 6 || !validID(in.Evidence) || !validID(in.Author) {
		return nil, false
	}
	made := &calendarRevision{input: copyCalendarInput(in), from: from, to: to, holidays: map[time.Time]bool{}}
	for index, day := range in.Weekend {
		if day < 0 || day > 6 || (index > 0 && day <= in.Weekend[index-1]) {
			return nil, false
		}
		made.weekend[day] = true
	}
	for index, text := range in.Holidays {
		day, ok := parseDate(text)
		if !ok || !made.covers(day) || (index > 0 && text <= in.Holidays[index-1]) {
			return nil, false
		}
		made.holidays[day] = true
	}
	for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
		if made.business(day) {
			made.first = day
			break
		}
	}
	return made, true
}

func viewCalendarRevision(c *calendarRevision) CalendarRevisionView {
	return CalendarRevisionView{CalendarInput: copyCalendarInput(c.input), State: c.state, RecordedAt: c.recordedAt, Approval: copyApprovals(c.approval)}
}

func (r *Registry) RecordCalendarRevision(workspace, id string, in CalendarInput) (CalendarRevisionView, error) {
	if len(in.Holidays) > r.limits.Holidays {
		return CalendarRevisionView{}, ErrLimit
	}
	made, ok := r.formCalendar(workspace, id, in)
	if !ok {
		return CalendarRevisionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	s := r.workspaces[workspace]
	var c *calendar
	if s != nil {
		c = s.calendars[id]
	}
	if c == nil && in.Revision != 1 {
		return CalendarRevisionView{}, ErrNotFound
	}
	if c != nil && in.Revision <= len(c.revisions) {
		if !sameCalendarInput(c.revisions[in.Revision-1].input, in) {
			return CalendarRevisionView{}, ErrConflict
		}
		return viewCalendarRevision(c.revisions[in.Revision-1]), nil
	}
	if c != nil && in.Revision > len(c.revisions)+1 {
		return CalendarRevisionView{}, ErrRejected
	}
	if r.crowded(s) || c == nil && s != nil && len(s.calendars) >= r.limits.Calendars {
		return CalendarRevisionView{}, ErrLimit
	}
	marks := r.calendarMarks(workspace, id)
	recorded := copyCalendarInput(in)
	if err := r.note(Op{Kind: OpCalendarRevision, At: now, Workspace: workspace, ID: id, Calendar: &recorded, Marks: marks}); err != nil {
		return CalendarRevisionView{}, err
	}
	made.state, made.recordedAt = VersionAwaiting, now
	if c == nil {
		c = &calendar{}
		r.space(workspace).calendars[id] = c
	}
	c.revisions = append(c.revisions, made)
	r.apply(marks)
	return viewCalendarRevision(made), nil
}

func validApprovers(approvers []string) bool {
	if len(approvers) < 1 || len(approvers) > maxApprovers {
		return false
	}
	for index, approver := range approvers {
		if !validID(approver) {
			return false
		}
		for _, earlier := range approvers[:index] {
			if earlier == approver {
				return false
			}
		}
	}
	return true
}

func sameApprovers(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

func (r *Registry) findCalendar(workspace, id string) *calendar {
	s := r.workspaces[workspace]
	if s == nil {
		return nil
	}
	return s.calendars[id]
}

func (r *Registry) RecordCalendarApproval(workspace, id string, number int, approvers []string, reference string) (CalendarRevisionView, error) {
	if !validID(workspace) || !validID(id) || number < 1 || number > r.limits.Revisions || !validApprovers(approvers) || !validID(reference) {
		return CalendarRevisionView{}, ErrInvalid
	}
	now := r.enter()
	defer r.leave()
	c := r.findCalendar(workspace, id)
	if c == nil || number > len(c.revisions) {
		return CalendarRevisionView{}, ErrNotFound
	}
	rev := c.revisions[number-1]
	if rev.approval != nil {
		if !sameApprovers(rev.approval.Approvers, approvers) || rev.approval.Reference != reference {
			return CalendarRevisionView{}, ErrConflict
		}
		return viewCalendarRevision(rev), nil
	}
	if number != len(c.revisions) {
		return CalendarRevisionView{}, ErrRejected
	}
	for _, approver := range approvers {
		if approver == rev.input.Author {
			return CalendarRevisionView{}, ErrRejected
		}
	}
	marks := r.calendarMarks(workspace, id)
	if err := r.note(Op{Kind: OpCalendarApproval, At: now, Workspace: workspace, ID: id, Number: number, Approvers: append([]string{}, approvers...), Reference: reference, Marks: marks}); err != nil {
		return CalendarRevisionView{}, err
	}
	rev.approval = &Approvals{Approvers: append([]string{}, approvers...), Reference: reference, At: now}
	rev.state = VersionApproved
	r.apply(marks)
	return viewCalendarRevision(rev), nil
}

func (r *Registry) Calendar(workspace, id string) (CalendarView, error) {
	if !validID(workspace) || !validID(id) {
		return CalendarView{}, ErrInvalid
	}
	r.enter()
	defer r.leave()
	c := r.findCalendar(workspace, id)
	if c == nil {
		return CalendarView{}, ErrNotFound
	}
	out := CalendarView{ID: id, Revisions: make([]CalendarRevisionView, 0, len(c.revisions))}
	for _, rev := range c.revisions {
		out.Revisions = append(out.Revisions, viewCalendarRevision(rev))
	}
	return out, nil
}

func (z *resolver) deciding(entry *Entry, id string) *calendarRevision {
	if z.fp != nil {
		z.fp.calendars[id] = true
	}
	if z.s == nil || z.s.calendars[id] == nil {
		return nil
	}
	revisions := z.s.calendars[id].revisions
	top := revisions[len(revisions)-1]
	entry.CalendarRevision = top.input.Revision
	return top
}

func calendarHold(c *calendarRevision) string {
	if c == nil {
		return ReasonCalendarNotCovered
	}
	if c.state != VersionApproved {
		return ReasonCalendarAwaiting
	}
	return ""
}

func (z *resolver) everyKeyGives(keys []Key) bool {
	for _, key := range keys {
		if state, _ := z.at(key); state != giveValue {
			return false
		}
	}
	return true
}

func (z *resolver) businessDated(entry *Entry, v *version, need Need, date time.Time) (exact.Fraction, int, string) {
	c := z.deciding(entry, v.input.Calendar)
	if !date.Before(z.local) && (calendarHold(c) != "" || !c.business(date) || !z.everyKeyGives(z.keys(v, need, date))) {
		return exact.Fraction{}, 0, ReasonDateNotReached
	}
	if held := calendarHold(c); held != "" {
		return exact.Fraction{}, 0, held
	}
	if !c.covers(date) {
		return exact.Fraction{}, 0, ReasonCalendarNotCovered
	}
	day := date
	if !c.business(date) {
		earlier, back, found := c.previous(date, v.input.MaxDays)
		if !found {
			if !c.first.IsZero() && c.first.Before(date) {
				return exact.Fraction{}, 0, ReasonBusinessDayOutOfRange
			}
			return exact.Fraction{}, 0, ReasonCalendarNotCovered
		}
		day = earlier
		entry.DateUsed, entry.DaysElapsed = dateText(earlier), back
	}
	keys := z.keys(v, need, day)
	found := make([]*revision, 0, len(keys))
	states := make([]give, len(keys))
	for index, key := range keys {
		state, rev := z.at(key)
		states[index] = state
		if state == giveValue {
			found = append(found, rev)
		}
	}
	for _, state := range states {
		if state == givePending {
			return exact.Fraction{}, 0, ReasonAwaitingApproval
		}
	}
	for _, state := range states {
		if state == giveVoid {
			entry.VoidsPassed++
		}
	}
	if len(found) != len(keys) {
		if held := z.unfetched(keys, true); held != "" {
			return exact.Fraction{}, 0, held
		}
		return exact.Fraction{}, 0, ReasonNoRateRecorded
	}
	quoted, unit := z.quoteOf(entry, v, found)
	return quoted, unit, ""
}

func (z *resolver) businessMonth(entry *Entry, v *version, start, end time.Time) (*calendarRevision, string) {
	c := z.deciding(entry, v.input.Calendar)
	if held := calendarHold(c); held != "" {
		return nil, held
	}
	if !c.covers(start) || !c.covers(end.AddDate(0, 0, -1)) {
		return nil, ReasonCalendarNotCovered
	}
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		if c.business(day) {
			return c, ""
		}
	}
	return nil, ReasonNotEnoughDays
}
