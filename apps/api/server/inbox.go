package server

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/trust"
)

const (
	typeERPStatus     = "erp.submission_status"
	typeERPObserved   = "erp.submission_observed"
	erpEventSource    = "hybrid-billing/erp"
	inboxIdentity     = "system:erp-inbox"
	inboxReservation  = time.Minute
	observationPrefix = "webhook-"
	inboundStandIn    = "sample_stand_in"

	inboundInvalid             = "invalid"
	inboundUnavailable         = "unavailable"
	inboundConnectionMismatch  = "connection_mismatch"
	inboundObservationConflict = "observation_conflict"
	inboundObservationCapacity = "observation_capacity"
	inboundObservationRefused  = "observation_refused"
	inboundStageRefused        = "stage_refused"
	inboundStageFull           = "stage_full"
)

var erpStatusFields = map[string]bool{"submission": true, "external": true, "state": true}

type Inbound struct {
	PathWorkspace   string
	Endpoint        string
	Claimed         string
	PeerFingerprint trust.Fingerprint
	Push            trust.Push
	Event           events.Event
}

type Admitted struct {
	Workspace  string
	Connection string
	EventIDs   []string
}

type SourceVerifier interface {
	Verify(in Inbound) (Admitted, error)
	Mode() string
}

type standInVerifier struct{}

func (standInVerifier) Verify(in Inbound) (Admitted, error) {
	return Admitted{Workspace: in.PathWorkspace, Connection: in.Claimed, EventIDs: []string{in.Event.ID}}, nil
}

func (standInVerifier) Mode() string { return inboundStandIn }

type inboundRefusal struct{ Reason string }

func (e inboundRefusal) Error() string { return "inbound ERP event refused: " + e.Reason }

type erpReception struct {
	Decision     string
	Outcome      string
	Observation  string
	Verification string
	Committed    bool
}

func inboxActor() events.Actor { return events.Actor{ID: inboxIdentity, Kind: events.KindSystem} }

func observationID(source, id string) string {
	var buf []byte
	for _, part := range []string{source, id} {
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(part)))
		buf = append(buf, part...)
	}
	sum := sha256.Sum256(buf)
	return observationPrefix + hex.EncodeToString(sum[:20])
}

func erpObservation(connection string, e events.Event) (erpledger.Observation, bool) {
	if e.Type != typeERPStatus || e.SchemaVersion != schemaVersion || e.Subject == "" || e.ObjectRevision == "" || e.Data["state"] == "" {
		return erpledger.Observation{}, false
	}
	for name := range e.Data {
		if !erpStatusFields[name] {
			return erpledger.Observation{}, false
		}
	}
	revision, err := strconv.Atoi(e.ObjectRevision)
	if err != nil || revision < 1 {
		return erpledger.Observation{}, false
	}
	key, external := e.Data["submission"], e.Data["external"]
	if key != "" && e.Subject != key || key == "" && e.Subject != external {
		return erpledger.Observation{}, false
	}
	return erpledger.Observation{ID: observationID(e.Source, e.ID), Connection: connection, Key: key, External: external, Revision: revision,
		State: e.Data["state"], Source: erpledger.SourceWebhook}, true
}

var stagedOutcomes = map[string]bool{"applied": true, "diverged": true}

func erpObservedEvent(o erpledger.Observation, subject, outcome string) events.Event {
	return events.Event{ID: o.ID, Source: erpEventSource, Type: typeERPObserved, SchemaVersion: schemaVersion, Subject: subject,
		ObjectRevision: strconv.Itoa(o.Revision), Data: map[string]string{"connection": o.Connection, "subject": subject, "state": o.State, "outcome": outcome}}
}

func (s *Server) erpLedger() financialERPLedger {
	if s.documentERP == nil {
		return nil
	}
	return s.documentERP.ledger
}

func receptionRefusal(err error) error {
	var refusal events.Refusal
	if errors.As(err, &refusal) {
		return inboundRefusal{Reason: refusal.Reason}
	}
	if errors.Is(err, events.ErrInvalid) {
		return inboundRefusal{Reason: inboundInvalid}
	}
	return inboundRefusal{Reason: inboundUnavailable}
}

func observationRefusal(err error) error {
	var failure *commands.Failure
	var refusal erpledger.Refusal
	switch {
	case errors.As(err, &failure) && failure.Code == commands.PrerequisiteFailed:
		return inboundRefusal{Reason: inboundStageRefused}
	case errors.As(err, &failure) && failure.Code == commands.DependencyUnavailable:
		return inboundRefusal{Reason: inboundStageFull}
	case errors.As(err, &refusal):
		return inboundRefusal{Reason: inboundObservationRefused}
	case errors.Is(err, erpledger.ErrConflict):
		return inboundRefusal{Reason: inboundObservationConflict}
	case errors.Is(err, erpledger.ErrLimit):
		return inboundRefusal{Reason: inboundObservationCapacity}
	case errors.Is(err, erpledger.ErrNotFound):
		return inboundRefusal{Reason: inboundConnectionMismatch}
	case errors.Is(err, erpledger.ErrInvalid):
		return inboundRefusal{Reason: inboundInvalid}
	}
	return inboundRefusal{Reason: inboundUnavailable}
}

func (s *Server) erpWebhook(in Inbound) (erpReception, error) {
	verifier := s.verifierFor(in.PathWorkspace)
	admitted, err := verifier.Verify(in)
	if err != nil || admitted.Workspace != in.PathWorkspace || !slices.Contains(admitted.EventIDs, in.Event.ID) {
		return erpReception{Verification: verifier.Mode()}, inboundRefusal{Reason: events.ReasonUnverified}
	}
	out, err := s.receiveERPEvent(admitted.Workspace, admitted.Connection, admitted.EventIDs, in.Event)
	out.Verification = verifier.Mode()
	return out, err
}

func (s *Server) receiveERPEvent(workspace, connection string, verified []string, e events.Event) (erpReception, error) {
	s.domain.Lock()
	defer s.domain.Unlock()
	return s.receiveERPLocked(workspace, connection, verified, e)
}

func (s *Server) abandonReception(workspace, token string) {
	if err := s.eventCall("abandon", func() error { return s.events.Abandon(workspace, token, inboxActor()) }); err != nil {
		s.log.Warn("erp_inbox_abandon_failed", "workspace", workspace, "error", err.Error())
	}
}

func (s *Server) receiveERPLocked(workspace, connection string, verified []string, e events.Event) (erpReception, error) {
	out := erpReception{Verification: s.inbound.Mode()}
	o, ok := erpObservation(connection, e)
	if !ok {
		return out, inboundRefusal{Reason: inboundInvalid}
	}
	ledger := s.erpLedger()
	if ledger == nil {
		return out, inboundRefusal{Reason: inboundUnavailable}
	}
	var r events.Reception
	err := s.eventCall("receive", func() (err error) {
		r, err = s.events.Receive(workspace, connection, verified, e, inboxActor())
		return
	})
	if err != nil {
		return out, receptionRefusal(err)
	}
	out.Decision = r.Decision
	if r.Decision != events.DecisionAccepted {
		return out, nil
	}
	if _, err := ledger.ConnectionOf(workspace, connection); err != nil {
		s.abandonReception(workspace, r.Token)
		return out, inboundRefusal{Reason: inboundConnectionMismatch}
	}
	var view erpledger.ObservationView
	active := s.events.Active(workspace, typeERPObserved, schemaVersion)
	var prospective []events.Event
	if active {
		prospective = []events.Event{erpObservedEvent(o, e.Subject, "applied")}
	}
	observe := func() ([]events.Event, error) {
		if s.faulty("erp-observe") {
			return nil, erpledger.ErrLimit
		}
		var err error
		if view, err = ledger.Observe(workspace, o, erpledger.Actor{ID: inboxIdentity, Kind: erpledger.KindSystem}); err != nil || !active || !stagedOutcomes[view.Outcome] {
			return nil, err
		}
		return []events.Event{erpObservedEvent(o, e.Subject, view.Outcome)}, nil
	}
	err = s.withEventsFrom(workspace, prospective, observe)
	if err != nil {
		s.abandonReception(workspace, r.Token)
		return out, observationRefusal(err)
	}
	out.Outcome, out.Observation = view.Outcome, o.ID
	if err := s.eventCall("commit", func() (err error) { _, err = s.events.Commit(workspace, r.Token, inboxActor()); return }); err != nil {
		s.log.Warn("erp_inbox_commit_lost", "workspace", workspace, "observation", o.ID, "error", err.Error())
		return out, nil
	}
	out.Committed = true
	return out, nil
}
