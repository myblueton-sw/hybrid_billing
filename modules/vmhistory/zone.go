package vmhistory

import (
	"errors"
	"fmt"
	"time"
	_ "time/tzdata"
)

const (
	OpZonePropose  = "zone_propose"
	OpZoneApprove  = "zone_approve"
	OpZoneWithdraw = "zone_withdraw"
	OpZoneClose    = "zone_close"

	DefaultZone  = "UTC"
	maxZones     = 1000
	maxZoneBytes = 64
)

type ZoneChange struct {
	Zone string    `json:"zone,omitempty"`
	From time.Time `json:"from,omitempty"`
}

type ZoneState string

const (
	ZoneProposed ZoneState = "proposed"
	ZoneActive   ZoneState = "active"
	ZoneReplaced ZoneState = "replaced"
	ZoneClosed   ZoneState = "closed"
)

type ZoneView struct {
	Number   int
	Change   ZoneChange
	State    ZoneState
	Proposer string
	Approver string
	Closing  string
	Proposed time.Time
	Decided  time.Time
}

type zoneEntry struct {
	number   int
	change   ZoneChange
	proposer string
	approver string
	proposed time.Time
	decided  time.Time
}

type zoneBook struct {
	entries []*zoneEntry
	pending *zoneEntry
}

func zoneName(name string) bool {
	if name == "" || len(name) > maxZoneBytes || name == "Local" {
		return false
	}
	for index := 0; index < len(name); index++ {
		c := name[index]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '/' || c == '_' || c == '+' || c == '-') {
			return false
		}
	}
	return true
}

func (book *zoneBook) view(held *zoneEntry) ZoneView {
	state := ZoneReplaced
	switch {
	case held == book.pending:
		state = ZoneProposed
	case held == book.entries[len(book.entries)-1]:
		state = ZoneActive
	}
	return ZoneView{Number: held.number, Change: held.change, State: state, Proposer: held.proposer, Approver: held.approver, Proposed: held.proposed, Decided: held.decided}
}

func (r *Registry) zonesOf(workspaceID string) *zoneBook {
	r.mu.Lock()
	defer r.mu.Unlock()
	if book := r.zones[workspaceID]; book != nil {
		return book
	}
	return &zoneBook{entries: []*zoneEntry{{number: 1, change: ZoneChange{Zone: DefaultZone}}}}
}

func (r *Registry) keepZones(workspaceID string, book *zoneBook) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.zones[workspaceID] = book
}

func (r *Registry) midnight(change ZoneChange) error {
	location, err := time.LoadLocation(change.Zone)
	if err != nil {
		return ErrInvalid
	}
	year, month, number := change.From.In(location).Date()
	if !dayStart(year, month, number, location).Equal(change.From) {
		return ErrInvalid
	}
	if change.From.Unix()%settleGrid != 0 {
		return ErrMisaligned
	}
	return nil
}

func (r *Registry) ProposeZone(workspaceID string, stated ZoneChange, proposer string) (ZoneView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || !validID(proposer) || !zoneName(stated.Zone) || !instant(stated.From) {
		return ZoneView{}, ErrInvalid
	}
	change := ZoneChange{Zone: stated.Zone, From: stated.From.UTC().Round(0)}
	if r.stopped() {
		return ZoneView{}, ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return ZoneView{}, ErrNotFound
	}
	book := r.zonesOf(workspaceID)
	last := book.entries[len(book.entries)-1]
	if pending := book.pending; pending != nil {
		if pending.proposer == proposer && pending.change.Zone == change.Zone && pending.change.From.Equal(change.From) {
			return book.view(pending), nil
		}
		return ZoneView{}, ErrConflict
	}
	if !r.replaying.Load() {
		if err := r.midnight(change); err != nil {
			return ZoneView{}, err
		}
		if !change.From.After(now) {
			return ZoneView{}, ErrRejected
		}
	}
	switch {
	case !change.From.After(last.change.From):
		return ZoneView{}, ErrRejected
	case change.Zone == last.change.Zone:
		return ZoneView{}, ErrRejected
	case len(book.entries) >= maxZones:
		return ZoneView{}, ErrLimit
	}
	stored := change
	if err := r.commit(workspaceID, nil, Op{Kind: OpZonePropose, At: now, Workspace: workspaceID, Version: last.number + 1, Zone: &stored, Actor: proposer}); err != nil {
		return ZoneView{}, err
	}
	book.pending = &zoneEntry{number: last.number + 1, change: change, proposer: proposer, proposed: now}
	r.keepZones(workspaceID, book)
	return book.view(book.pending), nil
}

func (r *Registry) ApproveZone(workspaceID string, number int, approver string, entitled func(actor string) bool) (ZoneView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || number < 2 || !validID(approver) || entitled == nil {
		return ZoneView{}, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return ZoneView{}, ErrNotFound
	}
	book := r.zonesOf(workspaceID)
	pending := book.pending
	if pending == nil || pending.number != number {
		if number <= len(book.entries) && book.entries[number-1].approver == approver {
			return book.view(book.entries[number-1]), nil
		}
		if number <= len(book.entries) || pending != nil {
			return ZoneView{}, ErrConflict
		}
		return ZoneView{}, ErrNotFound
	}
	switch {
	case pending.proposer == approver || !entitled(pending.proposer) || !entitled(approver):
		return ZoneView{}, ErrRejected
	case !r.replaying.Load() && !pending.change.From.After(now):
		return ZoneView{}, ErrRejected
	case r.stopped():
		return ZoneView{}, ErrJournal
	}
	if err := r.commit(workspaceID, nil, Op{Kind: OpZoneApprove, At: now, Workspace: workspaceID, Version: number, Actor: approver}); err != nil {
		return ZoneView{}, err
	}
	pending.approver, pending.decided = approver, now
	book.entries, book.pending = append(book.entries, pending), nil
	return book.view(pending), nil
}

func (r *Registry) WithdrawZone(workspaceID string, number int, proposer string) error {
	now, built := r.tick()
	if !built || !validID(workspaceID) || number < 2 || !validID(proposer) {
		return ErrInvalid
	}
	if r.stopped() {
		return ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return ErrNotFound
	}
	book := r.zonesOf(workspaceID)
	switch pending := book.pending; {
	case pending == nil:
		return ErrNotFound
	case pending.number != number:
		return ErrConflict
	case pending.proposer != proposer:
		return ErrRejected
	}
	if err := r.commit(workspaceID, nil, Op{Kind: OpZoneWithdraw, At: now, Workspace: workspaceID, Version: number, Actor: proposer}); err != nil {
		return err
	}
	book.pending = nil
	return nil
}

func (r *Registry) CloseZone(workspaceID string, number int, trigger string, entitled func(actor string) bool) (ZoneView, error) {
	now, built := r.tick()
	if !built || !validID(workspaceID) || number < 2 || !validID(trigger) || entitled == nil {
		return ZoneView{}, ErrInvalid
	}
	if r.stopped() {
		return ZoneView{}, ErrJournal
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return ZoneView{}, ErrNotFound
	}
	book := r.zonesOf(workspaceID)
	pending := book.pending
	switch {
	case pending == nil:
		return ZoneView{}, ErrNotFound
	case pending.number != number:
		return ZoneView{}, ErrConflict
	case entitled(pending.proposer):
		return ZoneView{}, ErrRejected
	}
	if err := r.commit(workspaceID, nil, Op{Kind: OpZoneClose, At: now, Workspace: workspaceID, Version: number, Actor: trigger, Reason: RequesterLostRight}); err != nil {
		return ZoneView{}, err
	}
	closed := book.view(pending)
	closed.State, closed.Closing, closed.Decided = ZoneClosed, RequesterLostRight, now
	book.pending = nil
	return closed, nil
}

func (r *Registry) Zones(workspaceID string) ([]ZoneView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	if sources == nil {
		return nil, ErrNotFound
	}
	book := r.zonesOf(workspaceID)
	out := make([]ZoneView, 0, len(book.entries)+1)
	for _, held := range book.entries {
		out = append(out, book.view(held))
	}
	if book.pending != nil {
		out = append(out, book.view(book.pending))
	}
	return out, nil
}

func (r *Registry) zoneMark(workspaceID string) string {
	book := r.zonesOf(workspaceID)
	pending := 0
	if book.pending != nil {
		pending = book.pending.number
	}
	return fmt.Sprintf("%d %d", len(book.entries), pending)
}

func (r *Registry) applyZone(op Op) error {
	if !validID(op.Workspace) {
		return ErrInvalid
	}
	before := r.zoneMark(op.Workspace)
	var err error
	switch op.Kind {
	case OpZonePropose:
		var view ZoneView
		if view, err = r.ProposeZone(op.Workspace, *op.Zone, op.Actor); err == nil && view.Number != op.Version {
			err = errors.New("the zone record states another number")
		}
	case OpZoneApprove:
		_, err = r.ApproveZone(op.Workspace, op.Version, op.Actor, allowAll)
	case OpZoneClose:
		_, err = r.CloseZone(op.Workspace, op.Version, op.Actor, denyAll)
	default:
		err = r.WithdrawZone(op.Workspace, op.Version, op.Actor)
	}
	if err == nil && r.zoneMark(op.Workspace) == before {
		err = errors.New("the zone record repeats what is stored")
	}
	return err
}

type piece struct {
	day      string
	zone     string
	from, to time.Time
}

type zoneSpan struct {
	location *time.Location
	zone     string
	from, to time.Time
}

func (r *Registry) spans(workspaceID string) ([]zoneSpan, error) {
	book := r.zonesOf(workspaceID)
	out := make([]zoneSpan, 0, len(book.entries))
	for index, held := range book.entries {
		location, err := time.LoadLocation(held.change.Zone)
		if err != nil {
			return nil, ErrUnavailable
		}
		made := zoneSpan{location: location, zone: held.change.Zone, from: held.change.From}
		if index+1 < len(book.entries) {
			made.to = book.entries[index+1].change.From
		}
		out = append(out, made)
	}
	return out, nil
}

func (z zoneSpan) holds(from, to time.Time) bool {
	return !from.Before(z.from) && (z.to.IsZero() || !to.After(z.to))
}

func localDate(at time.Time, location *time.Location) time.Time {
	year, month, number := at.In(location).Date()
	return time.Date(year, month, number, 0, 0, 0, 0, time.UTC)
}

func dayStart(year int, month time.Month, number int, location *time.Location) time.Time {
	target := time.Date(year, month, number, 0, 0, 0, 0, time.UTC)
	low, high := target.Add(-15*time.Hour).Unix(), target.Add(15*time.Hour).Unix()
	for low < high {
		middle := low + (high-low)/2
		if localDate(time.Unix(middle, 0), location).Before(target) {
			low = middle + 1
		} else {
			high = middle
		}
	}
	return time.Unix(low, 0).UTC()
}

func (z zoneSpan) edges(date time.Time) (time.Time, time.Time) {
	year, month, number := date.Date()
	return dayStart(year, month, number, z.location), dayStart(year, month, number+1, z.location)
}

func (r *Registry) dayOf(workspaceID string, date time.Time) (piece, error) {
	spans, err := r.spans(workspaceID)
	if err != nil {
		return piece{}, err
	}
	for index := len(spans) - 1; index >= 0; index-- {
		from, to := spans[index].edges(date)
		if from.Before(spans[index].from) {
			continue
		}
		if !spans[index].holds(from, to) {
			return piece{}, ErrOverlap
		}
		return piece{day: date.Format(time.DateOnly), zone: spans[index].zone, from: from, to: to}, nil
	}
	return piece{}, ErrOverlap
}

func (r *Registry) pieces(workspaceID string, first, last time.Time) ([]piece, error) {
	head, err := r.dayOf(workspaceID, first)
	if err != nil {
		return nil, err
	}
	tail, err := r.dayOf(workspaceID, last)
	if err != nil {
		return nil, err
	}
	if !tail.to.After(head.from) || tail.to.Sub(head.from) > r.limits.MaxPeriod {
		return nil, ErrInvalid
	}
	spans, err := r.spans(workspaceID)
	if err != nil {
		return nil, err
	}
	var out []piece
	for at := head.from; at.Before(tail.to); {
		current := spans[0]
		for _, held := range spans {
			if !at.Before(held.from) {
				current = held
			}
		}
		from, to := current.edges(at.In(current.location))
		if !to.After(at) {
			return nil, ErrInvalid
		}
		switch {
		case !from.Equal(at):
			if !current.to.IsZero() {
				to = earlier(to, current.to)
			}
			out = append(out, piece{zone: current.zone, from: at, to: to})
		case !current.holds(from, to):
			out = append(out, piece{zone: current.zone, from: at, to: current.to})
			to = current.to
		default:
			out = append(out, piece{day: at.In(current.location).Format(time.DateOnly), zone: current.zone, from: from, to: to})
		}
		at = to
	}
	return out, nil
}
