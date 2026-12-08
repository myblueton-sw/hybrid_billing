package server

import (
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/accesschange"
	"github.com/myblueton-sw/hybrid_billing/modules/bulkrevoke"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	cleanupKind    = "bulk_revocation_cleanup"
	cleanupWorker  = "system:bulk-cleanup"
	cleanupChunk   = 100
	jobsPerSpace   = 100000
	jobAttemptsMax = 10
)

func jobKinds() map[string]jobs.KindLimits {
	out := map[string]jobs.KindLimits{}
	for name, kind := range jobKindTable() {
		out[name] = kind.limits
	}
	return out
}

func cleanupTasks(maxMatching int) int { return max(100, (maxMatching+cleanupChunk-1)/cleanupChunk) }

func (s AccessSettings) jobLimits() jobs.Limits {
	return jobs.Limits{Jobs: jobsPerSpace, Tasks: max(cleanupTasks(s.BulkMaxMatching), s.ERPReconcileBatch), Attempts: jobAttemptsMax, Changes: s.JobChangeRing,
		UnknownDisplay: jobs.UnknownDisplay(s.JobUnknownDisplay), Kinds: jobKinds()}
}

func (s AccessSettings) jobPolicy() jobs.Policy {
	return jobs.Policy{Lease: time.Duration(s.JobLeaseSeconds) * time.Second, Life: time.Duration(s.JobLeaseLifeMinutes) * time.Minute, Attempts: s.JobRetryAttempts,
		BackoffBase: time.Duration(s.JobBackoffBaseSeconds) * time.Second, BackoffCap: time.Duration(s.JobBackoffCapSeconds) * time.Second}
}

func (s *Server) sweepJobs() {
	_ = s.jobs.Sweep()
	_, _ = s.jobs.Evict(s.clock(), time.Duration(s.cfg.Access.JobRetentionDays)*24*time.Hour, s.cfg.Access.JobTerminalKept)
}

func bulkCleanupItems(restarted bool) []bulkrevoke.Cleanup {
	reason := "sessions_ended"
	if restarted {
		reason = "server_restarted"
	}
	return []bulkrevoke.Cleanup{
		{Item: "B1", State: accesschange.ItemDone, Reason: "deny_applied"},
		{Item: "B2", State: accesschange.ItemDone, Reason: reason},
		{Item: "B3", State: accesschange.ItemDone, Reason: reason},
		{Item: "B4", State: accesschange.ItemDone, Reason: reason},
		{Item: "B5", State: accesschange.ItemNotApplicable, Reason: "links_give_no_access_while_suspended"},
		{Item: "B6", State: accesschange.ItemNotApplicable, Reason: "people_hold_no_api_keys"},
		{Item: "B7", State: accesschange.ItemOutside, Reason: "service_users_not_changed"},
		{Item: "B8", State: accesschange.ItemOutside, Reason: "in_flight_until_restart"},
		{Item: "B9", State: accesschange.ItemOutside, Reason: "no_person_jobs"},
		{Item: "B10", State: accesschange.ItemOutside, Reason: "cannot_recall"},
	}
}

func (s *Server) startCleanup(v bulkrevoke.View) {
	tasks := []jobs.TaskSpec{}
	first, n := -1, 0
	flush := func(last int) {
		tasks = append(tasks, jobs.TaskSpec{ID: "chunk-" + strconv.Itoa(len(tasks)+1), Input: strconv.Itoa(first) + ":" + strconv.Itoa(last), Repeatable: true})
		first, n = -1, 0
	}
	current, _ := s.bulk.Get(v.Workspace, v.Owner, v.ID)
	last := -1
	for _, item := range current.Items {
		if item.State != bulkrevoke.DenyConfirmed {
			continue
		}
		if first < 0 {
			first = item.Index
		}
		last, n = item.Index, n+1
		if n == cleanupChunk {
			flush(last)
		}
	}
	if first >= 0 {
		flush(last)
	}
	if len(tasks) == 0 {
		return
	}
	_, err := s.jobs.Create(v.Workspace, v.ID, cleanupKind, s.cfg.Access.jobPolicy(), tasks)
	if s.faulty("cleanup-create") || err != nil {
		s.log.Error("bulk_cleanup_not_started", "bulk", v.ID)
		_ = s.bulk.Cleanup(v.Workspace, v.ID, false)
		return
	}
	_ = s.bulk.Cleanup(v.Workspace, v.ID, true)
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Server) drainCleanup() int {
	s.domain.Lock()
	done := s.drainSelfEnds()
	s.domain.Unlock()
	for {
		s.domain.Lock()
		leases, err := s.jobs.Lease(cleanupWorker, []string{cleanupKind}, 1)
		if err != nil || len(leases) == 0 {
			s.domain.Unlock()
			return done
		}
		s.cleanTask(leases[0])
		s.domain.Unlock()
		done++
	}
}

func taskSpan(input string) (int, int) {
	a, b, _ := strings.Cut(input, ":")
	from, _ := strconv.Atoi(a)
	to, _ := strconv.Atoi(b)
	return from, to
}

func (s *Server) cleanTask(lease jobs.Lease) {
	ref := lease.Ref()
	if _, err := s.jobs.Extend(ref); err != nil {
		return
	}
	from, to := taskSpan(lease.Input)
	if lease.Checkpoint != "" {
		done, _ := strconv.Atoi(lease.Checkpoint)
		from = done + 1
	}
	v, err := s.bulk.Span(lease.WorkspaceID, lease.JobID, from, to)
	if err != nil {
		_, _ = s.jobs.Fail(ref, "job_missing", true)
		return
	}
	side := s.cleanupSide()
	checkpoint := lease.Checkpoint
	for n, item := range v.Items {
		if item.State != bulkrevoke.DenyConfirmed && item.State != bulkrevoke.CleanupRunning {
			continue
		}
		_ = s.bulk.Cleaning(v.Workspace, v.ID, item.Index)
		if s.faulty("cleanup") {
			report, _ := s.jobs.Fail(ref, "cleanup_failed", false)
			if report.State == jobs.TaskFailed {
				for _, rest := range v.Items[n:] {
					_ = s.bulk.Failed(v.Workspace, v.ID, rest.Index, "retry_budget_spent")
				}
			}
			return
		}
		s.cleanPerson(side, item.Target.User, v.DenyAt)
		_ = s.bulk.Cleaned(v.Workspace, v.ID, item.Index, bulkCleanupItems(false))
		checkpoint = strconv.Itoa(item.Index)
		_ = s.jobs.Checkpoint(ref, checkpoint)
	}
	_, _ = s.jobs.Complete(ref, checkpoint)
}

type cleanupSide struct {
	sessions  map[string][]identity.Verifier
	byTarget  map[string][]string
	bySession map[identity.Verifier][]string
}

func (s *Server) cleanupSide() cleanupSide {
	out := cleanupSide{sessions: s.sessions.logins(), byTarget: map[string][]string{}, bySession: map[identity.Verifier][]string{}}
	for ref, p := range s.dir.pickups {
		out.byTarget[p.target] = append(out.byTarget[p.target], ref)
		out.bySession[p.session] = append(out.bySession[p.session], ref)
	}
	return out
}

func (s *Server) cleanPerson(side cleanupSide, user string, denyAt time.Time) {
	login, _ := s.dir.loginOf(user)
	for _, v := range side.sessions[login] {
		found, ok := s.sessions.get(v)
		if !ok || found.created.After(denyAt) {
			continue
		}
		s.cleanSession(v)
		s.dir.dropPickupRefs(side.bySession[v])
	}
	s.dir.dropPickupRefs(side.byTarget[user])
}

func (s *Server) cleaning(v bulkrevoke.View) bulkrevoke.Cleaning {
	job, err := s.jobs.Job(v.Workspace, v.ID)
	if err != nil {
		return bulkrevoke.Cleaning{}
	}
	return bulkrevoke.Cleaning{State: string(job.State), Reason: string(job.Reason)}
}

func (s *Server) cleanupProgress(v bulkrevoke.View) (int, int) {
	done, total := 0, 0
	for _, item := range v.Items {
		if item.Outcome == bulkrevoke.OutcomeExcluded || item.Outcome == bulkrevoke.OutcomeHeld {
			continue
		}
		total++
		if item.Outcome == bulkrevoke.OutcomeSucceeded || item.Outcome == bulkrevoke.OutcomeFailed {
			done++
		}
	}
	return done, total
}

func (s *Server) relayRound() {
	s.domain.Lock()
	defer s.domain.Unlock()
	s.relayOutbox()
}

func (s *Server) runWorker() {
	if s.manual {
		return
	}
	s.workers.Add(5)
	go func() {
		defer s.workers.Done()
		every(cleanupEvery, s.stop, s.wake, func() {
			s.drainCleanup()
			s.drainFormulaImpact()
		})
	}()
	s.runFXFetch()
	s.runFocusConns()
	go func() {
		defer s.workers.Done()
		every(outboxRelayEvery, s.stop, nil, s.relayRound)
	}()
	go func() {
		defer s.workers.Done()
		every(collectEvery, s.stop, s.collectWake, func() {
			s.drainCollect()
			s.drainVMCollect()
		})
	}()
	go func() {
		defer s.workers.Done()
		every(sweepEvery, s.stop, nil, func() {
			s.domain.Lock()
			s.sweepRoles()
			s.sweepJobs()
			s.sweepObservations()
			s.domain.Unlock()
			s.evictCollections()
			s.preserve.maintain()
		})
	}()
	go func() {
		defer s.workers.Done()
		every(time.Duration(s.cfg.Access.ERPReconcileSeconds)*time.Second, s.stop, nil, s.reconcileRound)
	}()
}
