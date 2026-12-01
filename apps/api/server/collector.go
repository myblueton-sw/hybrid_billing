package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/sourceenvelope"
	"github.com/myblueton-sw/hybrid_billing/modules/sourcesim"
)

const (
	collectorWorker = "system:collector"
	gapUnstored     = "envelopes_unstored"

	collectAssistant   = "assistant_not_allowed"
	collectUnbound     = "connection_unbound"
	collectNoAdapter   = "no_adapter"
	collectNotPermit   = "capability_not_permitted"
	collectBudgetSpent = "call_budget_spent"
	collectInvalid     = "request_invalid"
	collectJournal     = "journal_unavailable"
	maxIdleGates       = 1000

	actorAssistant = "assistant"
)

var ErrCollect = errors.New("the collection request is refused")

type collectRefusal struct {
	Reason string
	Cause  error
}

func (e collectRefusal) Error() string { return ErrCollect.Error() + ": " + e.Reason }

func (e collectRefusal) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrCollect}
	}
	return []error{ErrCollect, e.Cause}
}

type collectActor struct {
	ID   string
	Kind string
}

type collectRequest struct {
	ID          string
	Workspace   string
	Connection  string
	Scope       string
	Operation   connectors.Operation
	Kind        connectors.Kind
	PeriodStart time.Time
	PeriodEnd   time.Time
	Actor       collectActor
	Extend      func()
}

type collectResult struct {
	ID         string
	State      connectors.State
	Gaps       []connectors.Gap
	Calls      int
	Stored     int
	Duplicates int
	Restated   int
	Unstored   int
	Refused    int
}

type adapterEntry struct {
	adapter connectors.Adapter
	version string
}

type collector struct {
	s        *Server
	limits   collectorLimits
	adapters map[string]adapterEntry
	mu       sync.Mutex
	gates    map[[2]string]*callGate
	used     map[string]int
	journal  *appendjournal.Journal
	now      func() time.Time
	sleep    func(context.Context, time.Duration) error
}

func newCollector(s *Server, limits collectorLimits, adapters map[string]connectors.Adapter) *collector {
	entries := map[string]adapterEntry{}
	for provider, adapter := range adapters {
		version := ""
		if provider == sourcesim.Provider {
			version = sourcesim.Version
		}
		entries[provider] = adapterEntry{adapter: adapter, version: version}
	}
	return &collector{s: s, limits: limits, adapters: entries, gates: map[[2]string]*callGate{}, used: map[string]int{}, now: s.clock, sleep: sleepFor}
}

func (c *collector) gate(workspace, provider string) *callGate {
	c.mu.Lock()
	defer c.mu.Unlock()
	key := [2]string{workspace, provider}
	if c.gates[key] == nil && len(c.gates) >= maxIdleGates {
		c.prune()
	}
	if c.gates[key] == nil {
		c.gates[key] = newCallGate(c.limits)
	}
	return c.gates[key]
}

func (c *collector) prune() {
	at := c.now()
	for key, held := range c.gates {
		if held.idle(at) {
			delete(c.gates, key)
		}
	}
}

func (c *collector) spend(lineage string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used[lineage] >= c.limits.budget {
		return collectRefusal{Reason: collectBudgetSpent}
	}
	if c.journal != nil {
		if err := c.journal.Append(recordSpend, journalSpend{Lineage: lineage}); err != nil {
			return collectRefusal{Reason: collectJournal, Cause: err}
		}
	}
	c.used[lineage]++
	return nil
}

func (c *collector) spent(lineage string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.used[lineage]
}

func lineageOf(about connectors.Subject) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s|%s|%s", about.WorkspaceID, about.Provider, about.Mode, about.SourceAccount, about.ScopeID, about.Operation, about.Kind,
		about.PeriodStart.Format(time.RFC3339Nano), about.PeriodEnd.Format(time.RFC3339Nano), about.Connection)
}

type collecting struct {
	c       *collector
	req     collectRequest
	target  connectors.Target
	entry   adapterEntry
	lineage string
	gate    *callGate
	sink    sourceenvelope.Connection
	result  collectResult
	started bool
}

func (c *collector) run(ctx context.Context, req collectRequest) (collectResult, error) {
	if req.Actor.Kind == actorAssistant {
		return collectResult{}, collectRefusal{Reason: collectAssistant}
	}
	if req.Actor.ID == "" || req.Actor.Kind == "" {
		return collectResult{}, collectRefusal{Reason: collectInvalid}
	}
	x, err := c.prepare(req)
	if err != nil {
		return collectResult{}, err
	}
	var listing connectors.Listing
	err = x.call(ctx, func() (err error) { listing, err = x.entry.adapter.Checkpoint(ctx, x.target); return })
	if err != nil {
		return x.result, err
	}
	if err := x.begin(listing); err != nil {
		return x.result, err
	}
	if listing.Shape == connectors.Files {
		x.files(ctx, listing)
	} else {
		x.pages(ctx, listing)
	}
	return x.finish(), nil
}

func (c *collector) prepare(req collectRequest) (*collecting, error) {
	s := c.s
	s.domain.Lock()
	defer s.domain.Unlock()
	binding, err := s.connectors.BindingOf(req.Workspace, req.Connection)
	if err != nil {
		return nil, collectRefusal{Reason: collectUnbound, Cause: err}
	}
	if err := s.connectors.Recheck(req.Workspace, req.Connection); err != nil {
		return nil, collectRefusal{Reason: collectUnbound, Cause: err}
	}
	if !s.roles.reading(req.Workspace, req.Connection) {
		return nil, collectRefusal{Reason: collectReaderMissing}
	}
	stated := binding.Binding
	entry, known := c.adapters[stated.Provider]
	if !known {
		return nil, collectRefusal{Reason: collectNoAdapter}
	}
	permit, err := s.connectors.Permit(stated.Provider, entry.version, req.Operation, req.Kind, stated.Condition)
	if err != nil || (permit.Answer != connectors.AnswerSimulated && permit.Answer != connectors.Allowed) {
		return nil, collectRefusal{Reason: collectNotPermit, Cause: err}
	}
	probe := connectors.Spec{ID: req.ID, WorkspaceID: req.Workspace, Connection: req.Connection, Operation: req.Operation, Kind: req.Kind, ScopeID: req.Scope,
		PeriodStart: req.PeriodStart, PeriodEnd: req.PeriodEnd, Version: entry.version, Revision: 1, Shape: connectors.Files}
	about, err := s.connectors.SubjectOf(probe)
	if err != nil {
		return nil, collectRefusal{Reason: collectInvalid, Cause: err}
	}
	if err := s.connectors.Admissible(probe); err != nil {
		return nil, err
	}
	target := connectors.Target{Workspace: req.Workspace, Connection: req.Connection, Provider: stated.Provider, SourceAccount: stated.SourceAccount, ScopeID: req.Scope,
		Operation: req.Operation, Kind: req.Kind, PeriodStart: req.PeriodStart, PeriodEnd: req.PeriodEnd}
	envelope := sourceenvelope.Connection{ID: req.Connection, Workspace: req.Workspace, Source: connectors.EnvelopeSource(stated.Provider, stated.SourceAccount), Scopes: []string{req.Scope}}
	return &collecting{c: c, req: req, target: target, entry: entry, lineage: lineageOf(about), gate: c.gate(req.Workspace, stated.Provider), sink: envelope,
		result: collectResult{ID: req.ID}}, nil
}

func (x *collecting) call(ctx context.Context, attempt func() error) error {
	for {
		if !x.c.s.roles.reading(x.req.Workspace, x.req.Connection) {
			return collectRefusal{Reason: collectReaderMissing}
		}
		if err := x.c.spend(x.lineage); err != nil {
			x.exhausted()
			return err
		}
		x.result.Calls++
		if err := x.gate.enter(ctx, x.c.now, x.c.sleep); err != nil {
			return err
		}
		err := attempt()
		x.gate.leave()
		if x.req.Extend != nil {
			x.req.Extend()
		}
		var wait connectors.Throttle
		if !errors.As(err, &wait) {
			return err
		}
		wait.Wait = min(max(wait.Wait, 0), x.c.limits.maxWait)
		if x.started {
			x.locked(func() { _ = x.c.s.connectors.Throttled(x.req.Workspace, x.req.ID, wait.Wait) })
		}
		if err := x.c.sleep(ctx, wait.Wait); err != nil {
			return err
		}
	}
}

func (x *collecting) locked(step func()) {
	x.c.s.domain.Lock()
	defer x.c.s.domain.Unlock()
	step()
}

func (x *collecting) exhausted() {
	if x.started {
		x.locked(func() { _ = x.c.s.connectors.Abandon(x.req.Workspace, x.req.ID, connectors.LimitReached) })
	}
}

func (x *collecting) begin(listing connectors.Listing) error {
	s := x.c.s
	s.domain.Lock()
	defer s.domain.Unlock()
	if err := x.recheckBinding(); err != nil {
		return err
	}
	spec := connectors.Spec{ID: x.req.ID, WorkspaceID: x.req.Workspace, Connection: x.req.Connection, Operation: x.req.Operation, Kind: x.req.Kind, ScopeID: x.req.Scope,
		PeriodStart: x.req.PeriodStart, PeriodEnd: x.req.PeriodEnd, Version: x.entry.version, Revision: listing.Revision, Shape: listing.Shape, Cursor: listing.Cursor}
	if err := s.connectors.Start(spec); err != nil {
		return err
	}
	x.started = true
	if listing.Shape == connectors.Files {
		_, err := s.connectors.DeclareManifest(x.req.Workspace, x.req.ID, listing.Origin, listing.Parts)
		return err
	}
	if listing.Pages > 0 {
		_, err := s.connectors.DeclareTotal(x.req.Workspace, x.req.ID, listing.Pages, listing.Rows)
		return err
	}
	return nil
}

func (x *collecting) recheckBinding() error {
	if err := x.c.s.connectors.Recheck(x.req.Workspace, x.req.Connection); err != nil {
		return collectRefusal{Reason: collectUnbound, Cause: err}
	}
	return nil
}

func (x *collecting) standing() bool {
	s := x.c.s
	view, err := s.connectors.Collection(x.req.Workspace, x.req.ID)
	if err != nil || view.State != connectors.Collecting {
		return false
	}
	var refusal connectors.Refusal
	if err := s.connectors.Recheck(x.req.Workspace, x.req.Connection); err != nil {
		reason := connectors.BindingRetired
		if errors.As(err, &refusal) && refusal.Reason != connectors.ReasonBindingRetired {
			reason = connectors.CapabilityChanged
		}
		_ = s.connectors.Abandon(x.req.Workspace, x.req.ID, reason)
		return false
	}
	permit, err := s.connectors.Permit(view.Provider, view.Spec.Version, view.Spec.Operation, view.Spec.Kind, view.Condition)
	if err != nil || permit.Revision != view.Capability || (permit.Answer != connectors.AnswerSimulated && permit.Answer != connectors.Allowed) {
		_ = s.connectors.Abandon(x.req.Workspace, x.req.ID, connectors.CapabilityChanged)
		return false
	}
	return true
}

func (x *collecting) outcome(err error) bool {
	s := x.c.s
	var loss connectors.AccessLoss
	var moved connectors.Moved
	switch {
	case err == nil:
		return true
	case errors.Is(err, connectors.ErrPartGone):
		return true
	case errors.As(err, &loss):
		x.locked(func() {
			view, _ := s.connectors.Collection(x.req.Workspace, x.req.ID)
			_ = s.connectors.AccessLost(x.req.Workspace, x.req.ID, view.Interruption+1, loss.Reason)
		})
	case errors.As(err, &moved):
		x.locked(func() { _ = s.connectors.SourceChanged(x.req.Workspace, x.req.ID, moved.Revision) })
	}
	return false
}

func (x *collecting) files(ctx context.Context, listing connectors.Listing) {
	for _, part := range listing.Parts {
		var batch connectors.Batch
		err := x.call(ctx, func() (err error) {
			batch, err = x.entry.adapter.FetchCosts(ctx, connectors.Fetch{Target: x.target, Part: part.ID})
			return
		})
		if !x.outcome(err) {
			return
		}
		if err != nil {
			continue
		}
		reported := true
		x.locked(func() {
			if reported = x.standing(); !reported {
				return
			}
			if int64(len(batch.Lines)) != batch.Part.Rows {
				x.result.Refused++
				return
			}
			if _, err := x.c.s.connectors.ReceivePart(x.req.Workspace, x.req.ID, batch.Part); err == nil && x.verified(batch.Part) {
				x.store(batch.Lines)
			}
		})
		if !reported {
			return
		}
	}
}

func (x *collecting) pages(ctx context.Context, listing connectors.Listing) {
	for cursor := listing.Cursor; cursor != ""; {
		var batch connectors.Batch
		err := x.call(ctx, func() (err error) {
			batch, err = x.entry.adapter.FetchInvoices(ctx, connectors.Fetch{Target: x.target, Cursor: cursor})
			return
		})
		if !x.outcome(err) || err != nil {
			return
		}
		state := connectors.State("")
		x.locked(func() {
			if !x.standing() {
				return
			}
			if int64(len(batch.Lines)) != batch.Rows {
				x.result.Refused++
				return
			}
			state, err = x.c.s.connectors.ReceivePage(x.req.Workspace, x.req.ID, batch.Cursor, batch.Next, batch.Rows, batch.Checksum)
			if err == nil && state == connectors.Collecting {
				x.store(batch.Lines)
			}
		})
		if err != nil || state != connectors.Collecting {
			return
		}
		cursor = batch.Next
	}
}

func (x *collecting) verified(given connectors.Part) bool {
	view, err := x.c.s.connectors.Collection(x.req.Workspace, x.req.ID)
	if err != nil {
		return false
	}
	for _, held := range view.Parts {
		if held.Part.ID == given.ID {
			return held.Verified && held.Part == given
		}
	}
	return false
}

func (x *collecting) store(lines []connectors.Line) {
	envelopes := x.c.s.envelopes
	for _, line := range lines {
		got, err := envelopes.Submit(x.sink, line.Envelope)
		switch {
		case err == nil && got.Decision == sourceenvelope.DecisionStored:
			x.result.Stored++
		case err == nil:
			x.result.Duplicates++
		case errors.Is(err, sourceenvelope.ErrConflict) && x.restated(line.Envelope):
			x.result.Restated++
		default:
			x.result.Unstored++
		}
	}
}

func (x *collecting) restated(given sourceenvelope.Envelope) bool {
	envelopes := x.c.s.envelopes
	held, err := envelopes.Get(x.sink, given.Scope, given.SourceEventID)
	if err != nil || held.Envelope.SourceRevision == given.SourceRevision {
		return false
	}
	given.SourceRevision = held.Envelope.SourceRevision
	got, err := envelopes.Submit(x.sink, given)
	return err == nil && got.Decision == sourceenvelope.DecisionDuplicate
}

func (x *collecting) finish() collectResult {
	s := x.c.s
	s.domain.Lock()
	defer s.domain.Unlock()
	if x.standing() {
		if x.result.Unstored > 0 {
			x.result.Gaps = []connectors.Gap{{What: gapUnstored}}
		} else {
			x.result.Gaps, _ = s.connectors.Complete(x.req.Workspace, x.req.ID)
		}
	}
	if view, err := s.connectors.Collection(x.req.Workspace, x.req.ID); err == nil {
		x.result.State = view.State
	}
	return x.result
}
