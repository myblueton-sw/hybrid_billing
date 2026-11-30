package server

import (
	"errors"
	"math/rand"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	hookConnection  = "erp-hook"
	otherConnection = "erp-other"
	hookSource      = "urn:erp-hook:status"
	hookKey         = "sub-1"
)

type countingLedger struct {
	financialERPLedger
	mu    *sync.Mutex
	calls map[string]int
}

func (l countingLedger) Observe(workspace string, o erpledger.Observation, actor erpledger.Actor) (erpledger.ObservationView, error) {
	l.mu.Lock()
	l.calls[o.Connection+"|"+o.Key+o.External+"|"+strconv.Itoa(o.Revision)]++
	l.mu.Unlock()
	return l.financialERPLedger.Observe(workspace, o, actor)
}

func (l countingLedger) total() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, c := range l.calls {
		n += c
	}
	return n
}

type inboxWorld struct {
	world
	ledger   *erpledger.Registry
	counting countingLedger
}

func hookConnectionOf(id string) erpledger.Connection {
	return erpledger.Connection{ID: id, Entity: "seller-a", System: "erp-test", Transport: erpledger.TransportAPI,
		Capabilities: []string{erpledger.CommandPrepare, erpledger.CommandMapping, erpledger.CommandSubmit, erpledger.CommandStatus}, Currency: "USD", Scale: 2,
		Interval: time.Hour, Owner: "erp-ops"}
}

func newInboxWorld(t *testing.T) inboxWorld {
	t.Helper()
	f := setup(t, SeedSample).ready()
	numbers, err := decimal.NewProfile(candidateProfile())
	f.must(err)
	ledger, err := erpledger.NewRegistry(numbers, erpledger.Limits{Workspaces: 4, Connections: 4, Mappings: 100, Anchors: 10, Submissions: 10, Lines: 10, Documents: 10,
		Rows: 10, Observations: 1000, Links: 10, Surveys: 10}, f.s.clock)
	f.must(err)
	admin := erpledger.Actor{ID: "erp-admin", Kind: erpledger.KindHuman}
	for _, c := range [][2]string{{SampleWorkspace, hookConnection}, {otherSpace, otherConnection}} {
		_, err = ledger.Connect(c[0], hookConnectionOf(c[1]), admin)
		f.must(err)
		for _, m := range []erpledger.Mapping{{Connection: c[1], Kind: "customer", Platform: "acme", External: "C-1"}, {Connection: c[1], Kind: "product", Platform: "compute", External: "P-1"},
			{Connection: c[1], Kind: "tax", Platform: "vat", External: "T-1"}} {
			_, err = ledger.Map(c[0], m, admin)
			f.must(err)
		}
		_, err = ledger.Survey(c[0], erpledger.Survey{Connection: c[1], Customer: "acme", Period: "2026-10", Outcome: erpledger.SurveyComplete, Evidence: "survey"}, admin)
		f.must(err)
	}
	sub := erpledger.Submission{Key: hookKey, Connection: hookConnection, Purpose: erpledger.PurposeInvoice, Customer: "acme", Period: "2026-10", Path: erpledger.PathDirect,
		Lines: []erpledger.Line{{ID: "l1", Source: "src-1", Product: "compute", TaxCode: "vat", Quantity: "1", Net: "10", Tax: "0"}}}
	biller := erpledger.Actor{ID: "biller", Kind: erpledger.KindHuman}
	_, err = ledger.Prepare(SampleWorkspace, sub, biller)
	f.must(err)
	_, err = ledger.Command(SampleWorkspace, hookKey, erpledger.CommandSubmit, biller)
	f.must(err)
	counting := countingLedger{financialERPLedger: ledger, mu: &sync.Mutex{}, calls: map[string]int{}}
	f.s.documentERP.ledger = counting
	return inboxWorld{world: f, ledger: ledger, counting: counting}
}

func (f inboxWorld) bindDirect(workspace, source, connection string) {
	f.t.Helper()
	ann, bob := events.Actor{ID: SampleAdmin, Kind: events.KindHuman}, events.Actor{ID: SampleAdmin2, Kind: events.KindHuman}
	_, err := f.s.events.BindSource(workspace, source, connection, ann)
	f.must(err)
	_, err = f.s.events.ApproveSource(workspace, source, bob)
	f.must(err)
}

func status(id, revision, state string) events.Event {
	return events.Event{ID: id, Source: hookSource, Type: typeERPStatus, SchemaVersion: schemaVersion, Subject: hookKey, ObjectRevision: revision,
		Data: map[string]string{"submission": hookKey, "external": "ERP-1", "state": state}}
}

func (f inboxWorld) receive(workspace, connection string, e events.Event) (erpReception, error) {
	return f.s.receiveERPEvent(workspace, connection, []string{e.ID}, e)
}

func (f inboxWorld) accepted(t *testing.T, name string, e events.Event, outcome string) {
	t.Helper()
	got, err := f.receive(SampleWorkspace, hookConnection, e)
	if err != nil || got.Decision != events.DecisionAccepted || got.Outcome != outcome || !got.Committed || got.Verification != inboundStandIn {
		t.Fatalf("%s: %+v %v", name, got, err)
	}
}

func (f inboxWorld) decided(t *testing.T, name, workspace, connection string, e events.Event, decision string) {
	t.Helper()
	got, err := f.receive(workspace, connection, e)
	if err != nil || got.Decision != decision || got.Outcome != "" {
		t.Errorf("%s: %+v %v", name, got, err)
	}
}

func (f inboxWorld) refused(t *testing.T, name, workspace, connection string, e events.Event, reason string) {
	t.Helper()
	_, err := f.receive(workspace, connection, e)
	var refusal inboundRefusal
	if !errors.As(err, &refusal) || refusal.Reason != reason {
		t.Errorf("%s: %v, want %s", name, err, reason)
	}
}

func (f inboxWorld) submission() erpledger.SubmissionView {
	f.t.Helper()
	v, err := f.ledger.SubmissionOf(SampleWorkspace, hookKey)
	f.must(err)
	return v
}

func (f inboxWorld) staged(workspace string) int {
	f.s.domain.Lock()
	defer f.s.domain.Unlock()
	return f.s.outboxStatus(workspace).Staged
}

func TestInboxAppliesEachRevisionOnce(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.accepted(t, "draft", status("e1", "1", erpledger.StateDraft), "applied")
	f.decided(t, "the same event again", SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft), events.DecisionDuplicate)
	f.decided(t, "the same revision under another id", SampleWorkspace, hookConnection, status("e1b", "1", erpledger.StateDraft), events.DecisionStale)
	f.accepted(t, "posted", status("e3", "3", erpledger.StatePosted), "applied")
	f.decided(t, "an older revision after a newer one", SampleWorkspace, hookConnection, status("e2", "2", erpledger.StateRejected), events.DecisionStale)
	f.decided(t, "a changed event under a seen id", SampleWorkspace, hookConnection, status("e3", "3", erpledger.StateRejected), events.DecisionConflict)
	if n := f.counting.total(); n != 2 {
		t.Errorf("Observe reached %d times %v", n, f.counting.calls)
	}
	for key, n := range f.counting.calls {
		if n != 1 {
			t.Errorf("%s observed %d times", key, n)
		}
	}
	if v := f.submission(); v.State != erpledger.StatePosted || v.Revision != 3 || v.External != "ERP-1" || v.Diverged {
		t.Errorf("submission %+v", v)
	}
	if n := f.staged(SampleWorkspace); n != 2 {
		t.Errorf("staged %d", n)
	}
	f.s.relayRound()
	page, err := f.s.events.Read(SampleWorkspace, 0, 100, outboxReaderActor)
	f.must(err)
	observed := []string{}
	for _, e := range page.Events {
		if e.Event.Type == typeERPObserved {
			observed = append(observed, e.Event.ObjectRevision+":"+e.Event.Data["state"]+":"+e.Event.Data["outcome"])
			if e.Event.Source != erpEventSource || e.Event.Data["connection"] != hookConnection || e.Event.Subject != hookKey {
				t.Errorf("staged event %+v", e.Event)
			}
		}
	}
	if !same(observed, []string{"1:draft:applied", "3:posted:applied"}) {
		t.Errorf("published %v", observed)
	}
}

func TestInboxRefusesUnboundAndCrossTenantSources(t *testing.T) {
	f := newInboxWorld(t)
	e := status("e1", "1", erpledger.StateDraft)
	f.refused(t, "an unbound source", SampleWorkspace, hookConnection, e, events.ReasonSourceNotBound)
	ann := events.Actor{ID: SampleAdmin, Kind: events.KindHuman}
	_, err := f.s.events.BindSource(SampleWorkspace, hookSource, hookConnection, ann)
	f.must(err)
	f.refused(t, "a proposed source", SampleWorkspace, hookConnection, e, events.ReasonSourceNotBound)
	_, err = f.s.events.ApproveSource(SampleWorkspace, hookSource, events.Actor{ID: SampleAdmin2, Kind: events.KindHuman})
	f.must(err)
	f.refused(t, "another connection", SampleWorkspace, syntheticDocumentConnection, e, events.ReasonSourceNotBound)
	f.refused(t, "another workspace", otherSpace, hookConnection, e, events.ReasonSourceNotBound)
	f.bindDirect(otherSpace, hookSource, hookConnection)
	f.refused(t, "a binding whose connection is in another workspace", otherSpace, hookConnection, e, inboundConnectionMismatch)
	f.refused(t, "the same mismatch again, not held in progress", otherSpace, hookConnection, e, inboundConnectionMismatch)
	f.bindDirect(otherSpace, "urn:other:status", otherConnection)
	other := status("e1", "1", erpledger.StateDraft)
	other.Source = "urn:other:status"
	if got, err := f.receive(otherSpace, otherConnection, other); err != nil || got.Outcome != "orphan" || !got.Committed {
		t.Errorf("another workspace's key is not kept apart %+v %v", got, err)
	}
	if _, err := f.s.receiveERPEvent(SampleWorkspace, hookConnection, []string{"other-id"}, e); err == nil || err.(inboundRefusal).Reason != events.ReasonUnverified {
		t.Errorf("an id outside the verified list %v", err)
	}
	if n := f.counting.total(); n != 1 {
		t.Errorf("Observe reached %d times %v", n, f.counting.calls)
	}
	if v := f.submission(); v.State != erpledger.StateSent || v.Revision != 0 {
		t.Errorf("a refused event changed the submission %+v", v)
	}
	if a, b := f.staged(SampleWorkspace), f.staged(otherSpace); a != 0 || b != 0 {
		t.Errorf("a refused event staged %d %d", a, b)
	}
	f.accepted(t, "after the refusals", e, "applied")
}

func TestInboxRefusesMalformedEvents(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	cases := map[string]func(*events.Event){
		"another type":           func(e *events.Event) { e.Type = typeInvoice },
		"another schema":         func(e *events.Event) { e.SchemaVersion = "2" },
		"no subject":             func(e *events.Event) { e.Subject = "" },
		"no revision":            func(e *events.Event) { e.ObjectRevision = "" },
		"revision zero":          func(e *events.Event) { e.ObjectRevision = "0" },
		"an oversized revision":  func(e *events.Event) { e.ObjectRevision = "99999999999999999999" },
		"no state":               func(e *events.Event) { delete(e.Data, "state") },
		"a workspace field":      func(e *events.Event) { e.Data["workspace"] = otherSpace },
		"a subject mismatch":     func(e *events.Event) { e.Subject = "sub-2" },
		"an external subject":    func(e *events.Event) { delete(e.Data, "submission"); e.Subject = "ERP-2" },
		"an unknown state":       func(e *events.Event) { e.Data["state"] = "paid" },
		"an absent from webhook": func(e *events.Event) { e.Data["state"] = erpledger.StateAbsent },
	}
	n := 0
	for name, change := range cases {
		n++
		id := "bad-" + strconv.Itoa(n)
		if name == "an unknown state" {
			id = "bad-state"
		}
		e := status(id, "1", erpledger.StateDraft)
		change(&e)
		f.refused(t, name, SampleWorkspace, hookConnection, e, inboundInvalid)
	}
	if n := f.counting.total(); n != 2 {
		t.Errorf("Observe reached %d times, only for the two states the ledger refuses", n)
	}
	if v := f.submission(); v.State != erpledger.StateSent || f.staged(SampleWorkspace) != 0 {
		t.Errorf("a malformed event changed state %+v", v)
	}
	f.accepted(t, "a valid event with a refused id", status("bad-state", "1", erpledger.StateDraft), "applied")
}

func TestInboxStagesThroughTheOutboxOrRefuses(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.s.fault = func(step string) bool { return step == "erp-observe" }
	f.refused(t, "a refused observation", SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft), inboundObservationCapacity)
	f.s.fault = nil
	_, err := f.s.events.RevokeType(SampleWorkspace, typeERPObserved, schemaVersion, events.Actor{ID: SampleAdmin, Kind: events.KindHuman})
	f.must(err)
	f.accepted(t, "an inactive staged type applies without an event", status("e1", "1", erpledger.StateDraft), "applied")
	if n, staged := f.counting.total(), f.staged(SampleWorkspace); n != 1 || staged != 0 || f.submission().State != erpledger.StateDraft {
		t.Errorf("inactive type: observed %d staged %d", n, staged)
	}
	g := newInboxWorld(t)
	g.bindDirect(SampleWorkspace, hookSource, hookConnection)
	g.s.cfg.Access.OutboxStagedMax = 1
	g.accepted(t, "the first", status("e1", "1", erpledger.StateDraft), "applied")
	g.refused(t, "a full stage", SampleWorkspace, hookConnection, status("e2", "2", erpledger.StatePosted), inboundStageFull)
	if v := g.submission(); v.State != erpledger.StateDraft || g.counting.total() != 1 {
		t.Errorf("a full stage applied %+v", v)
	}
	g.s.relayRound()
	g.accepted(t, "after the relay frees the stage", status("e2", "2", erpledger.StatePosted), "applied")
}

func TestInboxLostCommitIsSafe(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.s.fault = func(step string) bool { return step == "events-commit" }
	got, err := f.receive(SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft))
	if err != nil || got.Decision != events.DecisionAccepted || got.Outcome != "applied" || got.Committed {
		t.Fatalf("lost commit %+v %v", got, err)
	}
	f.s.fault = nil
	f.decided(t, "while reserved", SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft), events.DecisionInProgress)
	f.advance(2 * inboxReservation)
	f.accepted(t, "redelivered", status("e1", "1", erpledger.StateDraft), "applied")
	if v := f.submission(); v.State != erpledger.StateDraft || v.Revision != 1 {
		t.Errorf("submission %+v", v)
	}
	f.decided(t, "after the commit", SampleWorkspace, hookConnection, status("e1", "1", erpledger.StateDraft), events.DecisionDuplicate)
	f.s.relayRound()
	page, err := f.s.events.Read(SampleWorkspace, 0, 100, outboxReaderActor)
	f.must(err)
	n := 0
	for _, e := range page.Events {
		if e.Event.Type == typeERPObserved {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the replayed observation was published %d times", n)
	}
}

func TestInboxUnderDuplicatesAndReordering(t *testing.T) {
	for seed := int64(1); seed <= 30; seed++ {
		f := newInboxWorld(t)
		f.bindDirect(SampleWorkspace, hookSource, hookConnection)
		r := rand.New(rand.NewSource(seed))
		deliveries := []int{}
		for rev := 1; rev <= 8; rev++ {
			for copies := 1 + r.Intn(3); copies > 0; copies-- {
				deliveries = append(deliveries, rev)
			}
		}
		r.Shuffle(len(deliveries), func(i, j int) { deliveries[i], deliveries[j] = deliveries[j], deliveries[i] })
		highest, applied := 0, map[int]bool{}
		for _, rev := range deliveries {
			got, err := f.receive(SampleWorkspace, hookConnection, status("e"+strconv.Itoa(rev), strconv.Itoa(rev), erpledger.StateDraft))
			if err != nil {
				t.Fatalf("seed %d revision %d: %v", seed, rev, err)
			}
			switch got.Decision {
			case events.DecisionAccepted:
				if rev <= highest || applied[rev] {
					t.Fatalf("seed %d: revision %d accepted after %d", seed, rev, highest)
				}
				applied[rev], highest = true, rev
			case events.DecisionDuplicate, events.DecisionStale:
			default:
				t.Fatalf("seed %d: decision %s", seed, got.Decision)
			}
		}
		if f.counting.total() != len(applied) || f.submission().Revision != highest || highest != 8 {
			t.Fatalf("seed %d: observed %d applied %d revision %d", seed, f.counting.total(), len(applied), f.submission().Revision)
		}
		for key, n := range f.counting.calls {
			if n != 1 {
				t.Fatalf("seed %d: %s observed %d times", seed, key, n)
			}
		}
	}
}

type refusingVerifier struct{}

func (refusingVerifier) Verify(Inbound) (Admitted, error) {
	return Admitted{}, errStandIn
}

func (refusingVerifier) Mode() string { return "refusing" }

func TestERPWebhookUsesTheMarkedStandIn(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	if _, ok := f.s.inbound.(standInVerifier); !ok || f.s.inbound.Mode() != inboundStandIn {
		t.Fatalf("verifier %T", f.s.inbound)
	}
	got, err := f.s.erpWebhook(Inbound{PathWorkspace: SampleWorkspace, Claimed: hookConnection, Event: status("e1", "1", erpledger.StateDraft)})
	if err != nil || got.Verification != inboundStandIn || got.Decision != events.DecisionAccepted {
		t.Errorf("stand-in %+v %v", got, err)
	}
	f.s.inbound = refusingVerifier{}
	_, err = f.s.erpWebhook(Inbound{PathWorkspace: SampleWorkspace, Claimed: hookConnection, Event: status("e2", "2", erpledger.StatePosted)})
	if refusal, ok := err.(inboundRefusal); !ok || refusal.Reason != events.ReasonUnverified {
		t.Errorf("refusing verifier %v", err)
	}
	doc, err := f.s.Document()
	f.must(err)
	for _, want := range []string{`"x-inbound"`, `"mode": "sample_stand_in"`, `"x-residual"`, `"x-endpoint": "not_connected"`} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the inbound document lacks %s", want)
		}
	}
}

func TestInboxAcceptsUnderATrustHold(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	f.s.enterHold("synthetic-test")
	f.accepted(t, "under a hold", status("e1", "1", erpledger.StateDraft), "applied")
}

func TestInboxSettings(t *testing.T) {
	d := DefaultAccessSettings()
	l := d.eventLimits()
	if d.InboxRetentionHours != 72 || l.InboxRetention != 72*time.Hour || l.Sources != 16 || l.Seen != 100000 || l.Revisions != 100000 || l.Reservation != time.Minute {
		t.Errorf("limits %+v", l)
	}
	for name, change := range map[string]func(*AccessSettings){
		"event_inbox_retention_hours": func(s *AccessSettings) { s.InboxRetentionHours = 721 },
		"event_inbox_sources":         func(s *AccessSettings) { s.InboxSources = 0 },
		"event_inbox_seen":            func(s *AccessSettings) { s.InboxSeen = 99 },
		"event_inbox_revisions":       func(s *AccessSettings) { s.InboxRevisions = 10000001 },
	} {
		set := DefaultAccessSettings()
		change(&set)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: set}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	f := setup(t, SeedNone).ready()
	if _, err := f.s.receiveERPEvent(f.s.bootWorkspace, hookConnection, []string{"e1"}, status("e1", "1", erpledger.StateDraft)); err == nil || err.(inboundRefusal).Reason != inboundUnavailable {
		t.Errorf("no ledger %v", err)
	}
}

func TestInboxStagesOnlyAppliedOrDivergedOutcomes(t *testing.T) {
	f := newInboxWorld(t)
	f.bindDirect(SampleWorkspace, hookSource, hookConnection)
	byExternal := func(id, external, revision, state string) events.Event {
		e := status(id, revision, state)
		delete(e.Data, "submission")
		e.Data["external"], e.Subject = external, external
		return e
	}
	steps := []struct {
		name    string
		e       events.Event
		outcome string
		staged  int
	}{
		{"applied", status("e1", "1", erpledger.StateDraft), "applied", 1},
		{"repeated", status("e2", "2", erpledger.StateDraft), "repeated", 1},
		{"orphan", byExternal("e3", "ERP-9", "1", erpledger.StateDraft), "orphan", 1},
		{"posted", status("e4", "4", erpledger.StatePosted), "applied", 2},
		{"stale in the ledger", byExternal("e5", "ERP-1", "3", erpledger.StateRejected), "stale", 2},
		{"diverged", status("e6", "6", erpledger.StateRejected), "diverged", 3},
	}
	for _, st := range steps {
		f.accepted(t, st.name, st.e, st.outcome)
		if n := f.staged(SampleWorkspace); n != st.staged {
			t.Errorf("%s: staged %d, want %d", st.name, n, st.staged)
		}
	}
	f.s.relayRound()
	page, err := f.s.events.Read(SampleWorkspace, 0, 100, outboxReaderActor)
	f.must(err)
	got := []string{}
	for _, e := range page.Events {
		if e.Event.Type == typeERPObserved {
			got = append(got, e.Event.ObjectRevision+":"+e.Event.Data["outcome"])
		}
	}
	if !same(got, []string{"1:applied", "4:applied", "6:diverged"}) {
		t.Errorf("published %v", got)
	}
}
