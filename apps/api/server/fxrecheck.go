package server

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/approvals"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	fxRecheckKind   = "fx_recheck"
	fxRecheckWorker = "system:fx-recheck"
	fxRecheckPrefix = "fx-recheck:"
	fxRecheckReason = "snapshot_recheck"
	fxRecheckEvery  = time.Minute

	fxRecheckCleared   = "cleared"
	fxRecheckStale     = "stale"
	fxRecheckSkipped   = "skipped"
	fxAwaitReapproval  = "awaiting_reapproval"
	fxWouldDiffer      = "would_differ"
	fxCandidateCurrent = "current"
	fxCorrectionRate   = "correction_at_recorded_rate"
	fxRecheckHold      = "recheck_not_running"
)

type fxRecheckState struct {
	open     map[string]string
	tasks    map[string]fx.Pending
	sequence uint64
}

func newFXRecheckState() *fxRecheckState {
	return &fxRecheckState{open: map[string]string{}, tasks: map[string]fx.Pending{}}
}

type fxBoundCandidate struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
	State  string `json:"state"`
}

type fxSnapshotView struct {
	fx.Snapshot
	Candidates []fxBoundCandidate `json:"bound_candidates"`
	Recheck    *fxRecheckView     `json:"recheck,omitempty"`
	Approval   *fxApprovalRead    `json:"approval_request"`
}

type fxRecheckView struct {
	Job  string `json:"job,omitempty"`
	Task string `json:"task_state,omitempty"`
	Hold string `json:"hold,omitempty"`
}

func (s *Server) fxCandidateUsable(in chargeInput) error {
	if in.FX == nil {
		return nil
	}
	if s.fxUnavailable() || in.Workspace != s.bootWorkspace {
		return refuse(commands.EvidenceStale, fxCaptureSnapshot)
	}
	snap, err := s.fx.registry.Snapshot(in.Workspace, in.FX.Snapshot)
	if err != nil || snap.State != fx.SnapshotReleased && in.FX.Corrects == "" || snap.Digest != in.FX.Digest || snap.ContentDigest != in.FX.ContentDigest {
		return refuse(commands.EvidenceStale, fxCaptureSnapshot)
	}
	return nil
}

func fxRecheckKindEntry() jobKind {
	return jobKind{limits: jobs.KindLimits{PerType: 1, PerWorkspace: 1, Batch: 1, Workers: []string{fxRecheckWorker}, Repeatable: true, Cancellable: false},
		action: gate.MaintainFXRates, startedBy: fxRecheckWorker, scheduled: true, outcomes: true}
}

func (s *Server) scheduleFXRecheck() bool {
	s.inDomain()
	if s.fxUnavailable() {
		return false
	}
	workspace, state := s.bootWorkspace, s.fx.rechecks
	if id := state.open[workspace]; id != "" {
		if v, err := s.jobs.Job(workspace, id); err == nil && !v.State.Terminal() {
			return false
		}
		delete(state.open, workspace)
	}
	pending, err := s.fx.registry.RecheckPending(workspace)
	if err != nil || len(pending) == 0 {
		return false
	}
	pending = pending[:min(len(pending), s.cfg.Access.jobLimits().Tasks)]
	mark := 0
	for _, item := range pending {
		mark = max(mark, item.Mark)
	}
	state.sequence++
	id := fxRecheckPrefix + workspace + ":" + strconv.Itoa(mark) + "-" + strconv.FormatUint(state.sequence, 10)
	tasks := make([]jobs.TaskSpec, 0, len(pending))
	for _, item := range pending {
		tasks = append(tasks, jobs.TaskSpec{ID: item.Snapshot, Input: item.Snapshot, Repeatable: true})
	}
	if _, err := s.jobs.Create(workspace, id, fxRecheckKind, s.cfg.Access.jobPolicy(), tasks); err != nil {
		s.log.Warn("fx_recheck_not_started", "workspace", workspace, "error", err.Error())
		return false
	}
	for n, item := range pending {
		state.tasks[fxTaskKey(workspace, id, tasks[n].ID)] = item
	}
	state.open[workspace] = id
	return true
}

func (s *Server) recheckFXSnapshot(workspace string, pending fx.Pending) (string, error) {
	registry := s.fx.registry
	result, err := registry.Recheck(workspace, pending.Snapshot)
	switch {
	case errors.Is(err, fx.ErrRejected):
		return fxRecheckSkipped, nil
	case err != nil:
		return "", err
	case result.Mark != pending.Mark:
		return fxRecheckSkipped, nil
	}
	snap, err := registry.Snapshot(workspace, pending.Snapshot)
	if err != nil {
		return "", err
	}
	outcome := fxRecheckCleared
	err = s.fx.recorder.as(fxRecheckWorker, fxRecheckReason, func() error {
		if result.ContentDigest == snap.ContentDigest {
			_, err := registry.ClearRecheck(workspace, pending.Snapshot, result.Mark)
			return err
		}
		outcome = fxRecheckStale
		_, err := registry.MarkStale(workspace, pending.Snapshot, result.Mark, result.Changed)
		return err
	})
	if err != nil {
		return "", err
	}
	s.log.Info("fx_recheck", "snapshot", pending.Snapshot, "mark", result.Mark, "outcome", outcome)
	return outcome, nil
}

func (s *Server) drainFXRecheck() map[string]string {
	s.domain.Lock()
	defer s.domain.Unlock()
	out := map[string]string{}
	if s.fxUnavailable() {
		return out
	}
	s.scheduleFXRecheck()
	for {
		leases, err := s.jobs.Lease(fxRecheckWorker, []string{fxRecheckKind}, 1)
		if err != nil || len(leases) == 0 {
			return out
		}
		lease := leases[0]
		key := fxTaskKey(lease.WorkspaceID, lease.JobID, lease.TaskID)
		pending, known := s.fx.rechecks.tasks[key]
		delete(s.fx.rechecks.tasks, key)
		if !known || s.fxUnavailable() {
			_, _ = s.jobs.Fail(lease.Ref(), fxFetchLost, true)
			continue
		}
		outcome, err := s.recheckFXSnapshot(lease.WorkspaceID, pending)
		if err != nil {
			s.log.Warn("fx_recheck_not_recorded", "snapshot", pending.Snapshot, "error", err.Error())
			out[pending.Snapshot] = fxFetchRefused
			_, _ = s.jobs.Fail(lease.Ref(), fxFetchRefused, true)
			continue
		}
		out[pending.Snapshot] = outcome
		_, _ = s.jobs.Complete(lease.Ref(), outcome)
	}
}

func (s *Server) runFXRecheck() {
	wake := make(chan struct{}, 1)
	s.fx.recheck = wake
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		every(fxRecheckEvery, s.stop, wake, func() { s.drainFXRecheck() })
	}()
	s.wakeFXRecheck()
}

func (s *Server) wakeFXRecheck() {
	if s.fx == nil || s.fx.recheck == nil {
		return
	}
	select {
	case s.fx.recheck <- struct{}{}:
	default:
	}
}

func (s *Server) fxBoundCandidates(workspace string, snap fx.Snapshot) []fxBoundCandidate {
	out := []fxBoundCandidate{}
	if s.chargeProducer == nil {
		return out
	}
	approved := map[string]bool{}
	for target, b := range s.financialCharges {
		if b.Workspace != workspace || s.approvals == nil {
			continue
		}
		if v, err := s.approvals.RequestOf(workspace, target); err == nil && v.State == approvals.StateApproved {
			approved[b.Candidate] = true
		}
	}
	store := &s.chargeProducer.candidates
	store.mu.Lock()
	defer store.mu.Unlock()
	for key, record := range store.records {
		if key[0] != workspace {
			continue
		}
		candidate, err := decodeCandidate(record)
		bound := candidate.Envelope.Input.FX
		if err != nil || bound == nil || bound.Snapshot != snap.ID {
			continue
		}
		state := fxCandidateCurrent
		switch {
		case bound.Corrects != "" && bound.Digest == snap.Digest && bound.ContentDigest == snap.ContentDigest:
			state = fxCorrectionRate
		case snap.State != fx.SnapshotReleased || bound.Digest != snap.Digest || bound.ContentDigest != snap.ContentDigest:
			state = fxAwaitReapproval
			if approved[key[1]] {
				state = fxWouldDiffer
			}
		}
		out = append(out, fxBoundCandidate{ID: key[1], Digest: record.digest, State: state})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

func (s *Server) fxReadSnapshot(registry *fx.Registry, workspace string, r *http.Request) (any, error) {
	snap, err := registry.Snapshot(workspace, r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	return fxSnapshotView{Snapshot: snap, Candidates: s.fxBoundCandidates(workspace, snap), Recheck: s.fxRecheckOf(workspace, snap), Approval: s.fxSnapshotApproval(workspace, snap)}, nil
}

func (s *Server) fxRecheckOf(workspace string, snap fx.Snapshot) *fxRecheckView {
	if snap.State != fx.SnapshotRecheckPending {
		return nil
	}
	out := &fxRecheckView{Hold: fxRecheckHold}
	id := s.fx.rechecks.open[workspace]
	if id == "" {
		return out
	}
	v, err := s.jobs.Job(workspace, id)
	if err != nil {
		return out
	}
	for _, task := range v.Tasks {
		if task.ID != snap.ID {
			continue
		}
		out.Job, out.Task = id, string(task.State)
		if !v.State.Terminal() && (task.State == jobs.Pending || task.State == jobs.Leased) {
			out.Hold = ""
		}
	}
	return out
}
