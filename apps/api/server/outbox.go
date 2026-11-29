package server

import (
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	outboxRelayBatch  = 100
	outboxRelayEvery  = time.Second
	outboxDroppedKept = 100
	outboxGapsKept    = 100
	relayIdentity     = "system:outbox-relay"
	jobEventSource    = "hybrid-billing/jobs"
	maxJobIDBytes     = 107

	entryStaged   = "staged"
	entryRetrying = "retrying"
	entryDropped  = "dropped"

	reasonCapacity    = "capacity"
	reasonUnavailable = "unavailable"
	reasonConflict    = "conflict"
	reasonRefused     = "refused"
	reasonRevoked     = "type_revoked"
)

var errOutboxFault = errors.New("the outbox relay could not reach the event registry")

type outboxEntry struct {
	number   uint64
	event    events.Event
	state    string
	reason   string
	attempts int
	next     time.Time
}

type laneGap struct {
	From uint64
	To   uint64
}

type outboxSpace struct {
	entries   []*outboxEntry
	dropped   []outboxEntry
	removed   int
	published int
	retry     []jobs.Change
	gaps      []laneGap
	gapOpen   bool
	lane      int
	refused   int
}

type outbox struct {
	spaces  map[string]*outboxSpace
	staged  uint64
	cursor  uint64
	gaps    []laneGap
	skipped int
	skips   map[string]int
}

type outboxStatus struct {
	Staged    int
	Retrying  int
	Dropped   int
	Skipped   int
	Published int
	LaneRetry int
	LaneSent  int
	Refused   int
	LaneGaps  []laneGap
	Attention bool
}

type jobLaneStatus struct {
	Cursor    uint64
	Skipped   int
	Gaps      []laneGap
	Attention bool
}

func newOutbox() *outbox { return &outbox{spaces: map[string]*outboxSpace{}, skips: map[string]int{}} }

func (o *outbox) space(workspace string) *outboxSpace {
	sp := o.spaces[workspace]
	if sp == nil {
		sp = &outboxSpace{}
		o.spaces[workspace] = sp
	}
	return sp
}

func (o *outbox) names() []string {
	out := make([]string, 0, len(o.spaces))
	for name := range o.spaces {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (s *Server) inDomain() {
	if s.domain.TryRLock() {
		s.domain.RUnlock()
		panic("outbox staging requires the domain write lock")
	}
}

func copyOutboxEvent(e events.Event) events.Event {
	data := make(map[string]string, len(e.Data))
	for name, value := range e.Data {
		data[name] = value
	}
	e.Data = data
	return e
}

func (s *Server) stageRoom(workspace string, staged []events.Event) error {
	s.inDomain()
	for _, e := range staged {
		if !s.events.Active(workspace, e.Type, e.SchemaVersion) {
			return commands.Fail(commands.PrerequisiteFailed)
		}
	}
	held := 0
	if sp := s.outbox.spaces[workspace]; sp != nil {
		held = len(sp.entries)
	}
	if held+len(staged) > s.cfg.Access.OutboxStagedMax {
		return commands.Fail(commands.DependencyUnavailable)
	}
	return nil
}

func (s *Server) withEvents(workspace string, staged []events.Event, apply func() error) error {
	return s.withEventsFrom(workspace, staged, func() ([]events.Event, error) { return staged, apply() })
}

func (s *Server) withEventsFrom(workspace string, prospective []events.Event, apply func() ([]events.Event, error)) error {
	if err := s.stageRoom(workspace, prospective); err != nil {
		return err
	}
	staged, err := apply()
	if err != nil {
		return err
	}
	if len(staged) > len(prospective) {
		panic("staged events exceed the admitted room")
	}
	s.stageEvent(workspace, staged...)
	return nil
}

func (s *Server) stageEvent(workspace string, staged ...events.Event) {
	s.inDomain()
	sp := s.outbox.space(workspace)
	for _, e := range staged {
		s.outbox.staged++
		sp.entries = append(sp.entries, &outboxEntry{number: s.outbox.staged, event: copyOutboxEvent(e), state: entryStaged})
	}
}

func (s *Server) relayPublish(workspace string, e events.Event) error {
	if s.faulty("outbox-publish") {
		return errOutboxFault
	}
	_, err := s.events.Publish(workspace, e, events.Actor{ID: relayIdentity, Kind: events.KindSystem})
	return err
}

func refusedFor(err error, reason string) bool {
	var refusal events.Refusal
	return errors.As(err, &refusal) && refusal.Reason == reason
}

func transient(err error) bool {
	return errors.Is(err, events.ErrLimit) || errors.Is(err, errOutboxFault)
}

func (s *Server) relayBackoff(attempts int) time.Duration {
	base, limit := time.Duration(s.cfg.Access.JobBackoffBaseSeconds)*time.Second, time.Duration(s.cfg.Access.JobBackoffCapSeconds)*time.Second
	wait := base
	for n := 1; n < attempts && wait < limit; n++ {
		wait *= 2
	}
	return min(wait, limit)
}

func (s *Server) relayOutbox() {
	s.inDomain()
	now := s.clock()
	for _, workspace := range s.outbox.names() {
		s.relaySpace(workspace, s.outbox.spaces[workspace], now)
	}
	s.relayJobs()
}

func (s *Server) relaySpace(workspace string, sp *outboxSpace, now time.Time) {
	budget := outboxRelayBatch
	blocked := map[string]bool{}
	kept := make([]*outboxEntry, 0, len(sp.entries))
	for _, e := range sp.entries {
		subject := e.event.Subject
		if budget == 0 || subject != "" && blocked[subject] || now.Before(e.next) {
			blocked[subject] = true
			kept = append(kept, e)
			continue
		}
		budget--
		err := s.relayPublish(workspace, e.event)
		switch {
		case err == nil:
			sp.published++
		case refusedFor(err, events.ReasonUnknownType) && !s.events.Active(workspace, e.event.Type, e.event.SchemaVersion):
			s.dropEntry(sp, e, reasonRevoked)
		case transient(err):
			e.state, e.attempts = entryRetrying, e.attempts+1
			e.next, e.reason = now.Add(s.relayBackoff(e.attempts)), reasonUnavailable
			if errors.Is(err, events.ErrLimit) {
				e.reason = reasonCapacity
			}
			blocked[subject] = true
			kept = append(kept, e)
		case errors.Is(err, events.ErrConflict):
			s.dropEntry(sp, e, reasonConflict)
		default:
			s.dropEntry(sp, e, reasonRefused)
		}
	}
	clear(sp.entries)
	sp.entries = kept
}

func (s *Server) dropEntry(sp *outboxSpace, e *outboxEntry, reason string) {
	gone := *e
	gone.state, gone.reason = entryDropped, reason
	sp.removed++
	sp.dropped = append(sp.dropped, gone)
	if extra := len(sp.dropped) - outboxDroppedKept; extra > 0 {
		sp.dropped = append([]outboxEntry(nil), sp.dropped[extra:]...)
	}
}

func jobStateEvent(c jobs.Change) events.Event {
	revision := strconv.FormatUint(c.Revision, 10)
	data := map[string]string{"job_id": c.Job, "state": string(c.State)}
	if c.Reason != "" {
		data["reason"] = string(c.Reason)
	}
	return events.Event{ID: c.Job + ":" + revision, Source: jobEventSource, Type: typeJobState, SchemaVersion: schemaVersion, Subject: c.Job,
		ObjectRevision: revision, Data: data}
}

func (s *Server) jobLaneActive(workspace string) bool {
	return s.events.Active(workspace, typeJobState, schemaVersion)
}

func addGap(gaps []laneGap, open bool, from, to uint64) []laneGap {
	if n := len(gaps); n > 0 && (open || n >= outboxGapsKept) {
		gaps[n-1].To = to
		return gaps
	}
	return append(gaps, laneGap{From: from, To: to})
}

func (s *Server) sendChange(sp *outboxSpace, c jobs.Change) bool {
	err := s.relayPublish(c.Workspace, jobStateEvent(c))
	switch {
	case err == nil:
		sp.lane++
		sp.gapOpen = false
	case transient(err):
		return false
	case refusedFor(err, events.ReasonUnknownType):
		s.skipChange(c.Workspace)
	default:
		sp.refused++
	}
	return true
}

func (s *Server) skipChange(workspace string) {
	s.outbox.skipped++
	if _, known := s.outbox.skips[workspace]; known || len(s.outbox.skips) < s.cfg.Access.EventWorkspaces {
		s.outbox.skips[workspace]++
	}
}

func (s *Server) queueChange(sp *outboxSpace, c jobs.Change) {
	if len(sp.retry) < s.cfg.Access.JobLaneRetryMax {
		sp.retry = append(sp.retry, c)
		sp.gapOpen = false
		return
	}
	sp.gaps = addGap(sp.gaps, sp.gapOpen, c.Seq, c.Seq)
	sp.gapOpen = true
}

func (s *Server) drainLane(sp *outboxSpace) {
	done := 0
	for _, c := range sp.retry {
		if !s.jobLaneActive(c.Workspace) {
			s.skipChange(c.Workspace)
			done++
			continue
		}
		if !s.sendChange(sp, c) {
			break
		}
		done++
	}
	clear(sp.retry[:done])
	sp.retry = append([]jobs.Change(nil), sp.retry[done:]...)
}

func (s *Server) relayJobs() {
	for _, workspace := range s.outbox.names() {
		if sp := s.outbox.spaces[workspace]; len(sp.retry) > 0 {
			s.drainLane(sp)
		}
	}
	changes, _, err := s.jobs.Changes(s.outbox.cursor, outboxRelayBatch)
	var expired jobs.Expired
	if errors.As(err, &expired) {
		s.outbox.gaps = addGap(s.outbox.gaps, false, s.outbox.cursor+1, expired.Floor-1)
		s.outbox.cursor = expired.Floor - 1
		changes, _, err = s.jobs.Changes(s.outbox.cursor, outboxRelayBatch)
	}
	if err != nil {
		return
	}
	for _, c := range changes {
		s.outbox.cursor = c.Seq
		if !s.jobLaneActive(c.Workspace) {
			s.skipChange(c.Workspace)
			continue
		}
		sp := s.outbox.space(c.Workspace)
		if len(sp.retry) > 0 {
			s.queueChange(sp, c)
			continue
		}
		if !s.sendChange(sp, c) {
			s.queueChange(sp, c)
		}
	}
}

func (s *Server) outboxStatus(workspace string) outboxStatus {
	sp := s.outbox.spaces[workspace]
	if sp == nil {
		return outboxStatus{Skipped: s.outbox.skips[workspace], LaneGaps: []laneGap{}}
	}
	out := outboxStatus{Skipped: s.outbox.skips[workspace], Dropped: sp.removed, Published: sp.published, LaneRetry: len(sp.retry), LaneSent: sp.lane, Refused: sp.refused, LaneGaps: append([]laneGap{}, sp.gaps...)}
	for _, e := range sp.entries {
		switch e.state {
		case entryStaged:
			out.Staged++
		case entryRetrying:
			out.Retrying++
		}
	}
	out.Attention = out.Retrying > 0 || out.Dropped > 0 || out.LaneRetry > 0 || len(out.LaneGaps) > 0 || out.Refused > 0
	return out
}

func (s *Server) jobLane() jobLaneStatus {
	return jobLaneStatus{Cursor: s.outbox.cursor, Skipped: s.outbox.skipped, Gaps: append([]laneGap{}, s.outbox.gaps...),
		Attention: len(s.outbox.gaps) > 0}
}
