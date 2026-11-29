package server

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/events"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	reconcileKind    = "erp_status_reconcile"
	reconcileWorker  = "system:erp-status"
	reconcilePrefix  = "erp-status-"
	reconcileStarter = "scheduler:erp_status_reconcile"
	pollPrefix       = "poll-"
	statusSourceNone = "none"

	reconcileTimeout   = "status_timeout"
	reconcileError     = "status_error"
	reconcileConflict  = "status_conflict"
	reconcileInvalid   = "status_invalid"
	reconcileMismatch  = "connection_mismatch"
	reconcileMissing   = "submission_missing"
	reconcileStageFull = "stage_full"
	reconcileCapacity  = "observation_capacity"
)

var ErrStatusTimeout = errors.New("the ERP status read timed out")

type ERPStatus struct {
	Revision int
	State    string
	External string
}

type StatusSource interface {
	Status(workspace, connection, key string) (ERPStatus, error)
	Mode() string
}

type reconcileState struct {
	round     uint64
	open      map[[2]string]string
	conflicts map[[2]string]int
	behind    map[[2]string]int
	skipped   int
}

type reconcileView struct {
	Source    string
	Round     uint64
	Open      int
	Conflicts int
	Behind    int
	Skipped   int
}

func newReconcileState() *reconcileState {
	return &reconcileState{open: map[[2]string]string{}, conflicts: map[[2]string]int{}, behind: map[[2]string]int{}}
}

func reconcileKindEntry() jobKind {
	return jobKind{limits: jobs.KindLimits{PerType: 4, PerWorkspace: 2, Batch: 10, Workers: []string{reconcileWorker}, Repeatable: true, Cancellable: false},
		action: gate.ReprocessEvents, startedBy: reconcileStarter, scheduled: true}
}

func reconcileActor() erpledger.Actor {
	return erpledger.Actor{ID: reconcileWorker, Kind: erpledger.KindSystem}
}

func hasStatus(c erpledger.ConnectionView) bool {
	for _, name := range c.Connection.Capabilities {
		if name == erpledger.CommandStatus {
			return true
		}
	}
	return false
}

func pollObservationID(connection, key string, st ERPStatus) string {
	var buf []byte
	for _, part := range []string{connection, key, strconv.Itoa(st.Revision), st.State, st.External} {
		buf = binary.BigEndian.AppendUint64(buf, uint64(len(part)))
		buf = append(buf, part...)
	}
	sum := sha256.Sum256(buf)
	return pollPrefix + hex.EncodeToString(sum[:20])
}

func (s *Server) reconcileStatus() reconcileView {
	s.domain.RLock()
	defer s.domain.RUnlock()
	v := reconcileView{Source: statusSourceNone, Round: s.reconcile.round, Open: len(s.reconcile.open), Skipped: s.reconcile.skipped}
	if s.status != nil {
		v.Source = s.status.Mode()
	}
	for _, n := range s.reconcile.conflicts {
		v.Conflicts += n
	}
	for _, n := range s.reconcile.behind {
		v.Behind += n
	}
	return v
}

func (s *Server) scheduleReconcile() int {
	s.inDomain()
	ledger := s.erpLedger()
	if ledger == nil || s.status == nil {
		return 0
	}
	now := s.clock()
	s.reconcile.round++
	round := strconv.FormatUint(s.reconcile.round, 10)
	made := 0
	for _, workspace := range ledger.Workspaces() {
		keys, err := ledger.Due(workspace, now)
		if err != nil {
			continue
		}
		groups := map[string][]string{}
		for _, key := range keys {
			if v, err := ledger.SubmissionOf(workspace, key); err == nil {
				groups[v.Submission.Connection] = append(groups[v.Submission.Connection], key)
			}
		}
		connections := make([]string, 0, len(groups))
		for connection := range groups {
			connections = append(connections, connection)
		}
		sort.Strings(connections)
		for _, connection := range connections {
			if s.reconcileJob(ledger, workspace, connection, round, groups[connection]) {
				made++
			}
		}
	}
	return made
}

func (s *Server) reconcileJob(ledger financialERPLedger, workspace, connection, round string, keys []string) bool {
	slot := [2]string{workspace, connection}
	if id := s.reconcile.open[slot]; id != "" {
		if v, err := s.jobs.Job(workspace, id); err == nil && !v.State.Terminal() {
			return false
		}
		delete(s.reconcile.open, slot)
	}
	c, err := ledger.ConnectionOf(workspace, connection)
	if err != nil || !hasStatus(c) {
		return false
	}
	id := reconcilePrefix + connection + "-" + round
	if len(id) > maxJobIDBytes {
		s.reconcile.skipped++
		s.log.Warn("erp_reconcile_id_too_long", "workspace", workspace, "connection", connection)
		return false
	}
	keys = keys[:min(len(keys), s.cfg.Access.ERPReconcileBatch)]
	tasks := make([]jobs.TaskSpec, 0, len(keys))
	for n, key := range keys {
		tasks = append(tasks, jobs.TaskSpec{ID: "t-" + strconv.Itoa(n+1), Input: key, Repeatable: true})
	}
	created, err := s.jobs.Create(workspace, id, reconcileKind, s.cfg.Access.jobPolicy(), tasks)
	if err != nil {
		s.reconcile.skipped++
		s.log.Warn("erp_reconcile_not_started", "workspace", workspace, "connection", connection, "error", err.Error())
		return false
	}
	s.reconcile.open[slot] = id
	return created
}

func (s *Server) drainReconcile() int {
	done := 0
	for {
		s.domain.Lock()
		leases, err := s.jobs.Lease(reconcileWorker, []string{reconcileKind}, 1)
		s.domain.Unlock()
		if err != nil || len(leases) == 0 {
			return done
		}
		s.reconcileTask(leases[0])
		done++
	}
}

func (s *Server) reconcileRound() {
	s.domain.Lock()
	s.scheduleReconcile()
	s.domain.Unlock()
	s.drainReconcile()
}

func (s *Server) sweepObservations() {
	ledger := s.erpLedger()
	if ledger == nil {
		return
	}
	before := s.clock().Add(-time.Duration(s.cfg.Access.ERPObservationDays) * 24 * time.Hour)
	if _, err := ledger.EvictObservations(before); err != nil {
		s.log.Warn("erp_observation_eviction_failed", "error", err.Error())
	}
}

func (s *Server) reconcileTask(lease jobs.Lease) {
	ref, key := lease.Ref(), lease.Input
	ledger := s.erpLedger()
	if ledger == nil || s.status == nil {
		_, _ = s.jobs.Fail(ref, reconcileMismatch, true)
		return
	}
	before, err := ledger.SubmissionOf(lease.WorkspaceID, key)
	if err != nil {
		_, _ = s.jobs.Fail(ref, reconcileMissing, true)
		return
	}
	connection := before.Submission.Connection
	st, readErr := s.status.Status(lease.WorkspaceID, connection, key)
	s.domain.Lock()
	defer s.domain.Unlock()
	if _, err := s.jobs.Extend(ref); err != nil {
		return
	}
	c, err := ledger.ConnectionOf(lease.WorkspaceID, connection)
	current, subErr := ledger.SubmissionOf(lease.WorkspaceID, key)
	if err != nil || subErr != nil || current.Submission.Connection != connection || !hasStatus(c) {
		_, _ = s.jobs.Fail(ref, reconcileMismatch, true)
		return
	}
	code, permanent := s.applyStatus(ledger, lease.WorkspaceID, connection, current, st, readErr)
	if code == "" {
		_, _ = s.jobs.Complete(ref, key)
		return
	}
	_, _ = s.jobs.Fail(ref, code, permanent)
}

func (s *Server) checkedAfter(ledger financialERPLedger, workspace, key, outcome string) {
	if _, err := ledger.Checked(workspace, key, outcome, reconcileActor()); err != nil {
		s.log.Info("erp_reconcile_check_not_recorded", "workspace", workspace, "submission", key, "error", err.Error())
	}
}

func (s *Server) applyStatus(ledger financialERPLedger, workspace, connection string, current erpledger.SubmissionView, st ERPStatus, readErr error) (string, bool) {
	key := current.Submission.Key
	switch {
	case errors.Is(readErr, ErrStatusTimeout):
		s.checkedAfter(ledger, workspace, key, "timeout")
		return reconcileTimeout, true
	case readErr != nil:
		s.checkedAfter(ledger, workspace, key, "error")
		return reconcileError, true
	case st.Revision > current.Revision:
		return s.observePoll(ledger, workspace, connection, key, st)
	}
	_, err := ledger.Polled(workspace, key, st.Revision, st.State, reconcileActor())
	var refusal erpledger.Refusal
	switch {
	case err == nil && st.Revision < current.Revision:
		s.reconcile.behind[[2]string{workspace, connection}]++
		s.log.Info("erp_status_behind", "workspace", workspace, "connection", connection, "submission", key, "revision", st.Revision, "recorded", current.Revision)
		return "", false
	case err == nil:
		return "", false
	case errors.Is(err, erpledger.ErrConflict):
		s.reconcile.conflicts[[2]string{workspace, connection}]++
		s.log.Warn("erp_status_conflict", "workspace", workspace, "connection", connection, "submission", key, "revision", st.Revision, "recorded", current.Revision)
		s.checkedAfter(ledger, workspace, key, "error")
		return reconcileConflict, true
	case errors.As(err, &refusal) && refusal.Reason == erpledger.ReasonWrongState:
		return "", false
	}
	s.checkedAfter(ledger, workspace, key, "error")
	return reconcileInvalid, true
}

func (s *Server) observePoll(ledger financialERPLedger, workspace, connection, key string, st ERPStatus) (string, bool) {
	o := erpledger.Observation{ID: pollObservationID(connection, key, st), Connection: connection, Key: key, External: st.External, Revision: st.Revision,
		State: st.State, Source: erpledger.SourcePoll}
	active := s.events.Active(workspace, typeERPObserved, schemaVersion)
	var prospective []events.Event
	if active {
		prospective = []events.Event{erpObservedEvent(o, key, "applied")}
	}
	observe := func() ([]events.Event, error) {
		view, err := ledger.Observe(workspace, o, reconcileActor())
		if err != nil || !active || !stagedOutcomes[view.Outcome] {
			return nil, err
		}
		return []events.Event{erpObservedEvent(o, key, view.Outcome)}, nil
	}
	err := s.withEventsFrom(workspace, prospective, observe)
	switch {
	case err == nil:
		return "", false
	case errors.Is(err, erpledger.ErrConflict), errors.Is(err, erpledger.ErrInvalid), errors.Is(err, erpledger.ErrRejected), errors.Is(err, erpledger.ErrNotFound):
		s.checkedAfter(ledger, workspace, key, "error")
		return reconcileInvalid, true
	case errors.Is(err, erpledger.ErrLimit):
		return reconcileCapacity, false
	}
	return reconcileStageFull, false
}
