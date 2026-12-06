package server

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	fxFetchKind      = "fx_fetch"
	fxFetchWorker    = "system:fx-fetch"
	fxFetchPrefix    = "fx-fetch:"
	fxFetchLost      = "request_lost"
	fxFetchRefused   = "not_recorded"
	fxFetchReason    = "scheduled_fetch"
	fxFetchUnpublish = "not_published_today"
	fxFetchPace      = time.Second / 70
)

type fxFetchState struct {
	wake     chan struct{}
	open     map[string]string
	keys     map[string]fx.Key
	sequence uint64
}

func newFXFetchState() *fxFetchState {
	return &fxFetchState{wake: make(chan struct{}, 1), open: map[string]string{}, keys: map[string]fx.Key{}}
}

func fxFetchKindEntry() jobKind {
	return jobKind{limits: jobs.KindLimits{PerType: 1, PerWorkspace: 1, Batch: 1, Workers: []string{fxFetchWorker}, Repeatable: true, Cancellable: false},
		action: gate.MaintainFXRates, startedBy: fxCommand + fxFeedRun, scheduled: true}
}

func fxTaskKey(workspace, job, task string) string { return workspace + "/" + job + "/" + task }

func (s *Server) scheduleFXFetch() int {
	s.inDomain()
	if s.fxUnavailable() || s.fx.provider == nil {
		return 0
	}
	access, state, made := s.cfg.Access, s.fx.fetch, 0
	for _, workspace := range s.fx.registry.Planned() {
		if id := state.open[workspace]; id != "" {
			if v, err := s.jobs.Job(workspace, id); err == nil && !v.State.Terminal() {
				continue
			}
			delete(state.open, workspace)
		}
		keys, err := s.fx.registry.Due(workspace, access.FXLookbackDays, time.Duration(access.FXFetchBackoff)*time.Minute)
		if err != nil || len(keys) == 0 {
			continue
		}
		keys = keys[:min(len(keys), access.jobLimits().Tasks)]
		state.sequence++
		id := fxFetchPrefix + workspace + ":" + strconv.FormatUint(state.sequence, 10)
		tasks := make([]jobs.TaskSpec, 0, len(keys))
		for n := range keys {
			task := "t-" + strconv.Itoa(n+1)
			tasks = append(tasks, jobs.TaskSpec{ID: task, Input: task, Repeatable: true})
		}
		if _, err := s.jobs.Create(workspace, id, fxFetchKind, access.jobPolicy(), tasks); err != nil {
			s.log.Warn("fx_fetch_not_started", "workspace", workspace, "error", err.Error())
			continue
		}
		for n, key := range keys {
			state.keys[fxTaskKey(workspace, id, tasks[n].ID)] = key
		}
		state.open[workspace] = id
		made++
	}
	return made
}

type fxFetchCall struct {
	lease    jobs.Lease
	key      fx.Key
	registry *fx.Registry
	provider fx.Provider
	timeout  time.Duration
}

func (s *Server) leaseFXFetch() (fxFetchCall, bool) {
	s.domain.Lock()
	defer s.domain.Unlock()
	if s.fxUnavailable() || s.fx.provider == nil {
		return fxFetchCall{}, false
	}
	for {
		leases, err := s.jobs.Lease(fxFetchWorker, []string{fxFetchKind}, 1)
		if err != nil || len(leases) == 0 {
			return fxFetchCall{}, false
		}
		lease := leases[0]
		key, known := s.fx.fetch.keys[fxTaskKey(lease.WorkspaceID, lease.JobID, lease.TaskID)]
		if known {
			return fxFetchCall{lease: lease, key: key, registry: s.fx.registry, provider: s.fx.provider, timeout: time.Duration(s.cfg.Access.FXFetchTimeout) * time.Second}, true
		}
		_, _ = s.jobs.Fail(lease.Ref(), fxFetchLost, true)
	}
}

func (c fxFetchCall) fetch() fx.FetchOutcome {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	return c.registry.Fetch(ctx, c.provider, fx.FetchRequest{Source: c.key.Source, Series: c.key.Series, Base: c.key.Base, Quote: c.key.Quote, Date: c.key.Date})
}

func (s *Server) recordFXFetch(c fxFetchCall, outcome fx.FetchOutcome) {
	s.domain.Lock()
	defer s.domain.Unlock()
	ref, workspace := c.lease.Ref(), c.lease.WorkspaceID
	if _, err := s.jobs.Extend(ref); err != nil || s.fxUnavailable() || s.fx.registry != c.registry {
		return
	}
	registry := s.fx.registry
	delete(s.fx.fetch.keys, fxTaskKey(workspace, c.lease.JobID, c.lease.TaskID))
	if outcome.Outcome == fx.OutcomeNotPublished && c.key.Date == registry.Today() {
		_, _ = s.jobs.Complete(ref, fxFetchUnpublish)
		return
	}
	attempts, err := registry.Attempts(workspace, c.key)
	if err == nil || errors.Is(err, fx.ErrNotFound) {
		outcome.Key, outcome.Attempt, outcome.Provider, outcome.Actor = c.key, len(attempts)+1, s.cfg.Access.FXProvider, fxFetchWorker
		err = s.fx.recorder.as(fxFetchWorker, fxFetchReason, func() error {
			_, err := registry.RecordFetchOutcome(workspace, outcome)
			return err
		})
	}
	if err != nil {
		s.log.Warn("fx_fetch_not_recorded", "workspace", workspace, "error", err.Error())
		_, _ = s.jobs.Fail(ref, fxFetchRefused, true)
		return
	}
	_, _ = s.jobs.Complete(ref, outcome.Outcome)
	s.wakeFXRecheck()
}

func (s *Server) drainFXFetch(pace time.Duration) int {
	stopped, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-s.stop:
			cancel()
		case <-stopped.Done():
		}
	}()
	done := 0
	for {
		call, ok := s.leaseFXFetch()
		if !ok {
			return done
		}
		s.recordFXFetch(call, call.fetch())
		done++
		if pace > 0 && sleepFor(stopped, pace) != nil {
			return done
		}
	}
}

func (s *Server) fxFetchRound() {
	s.domain.Lock()
	s.scheduleFXFetch()
	s.domain.Unlock()
	s.drainFXFetch(fxFetchPace)
}

func (s *Server) runFXFetch() {
	if s.fx == nil {
		return
	}
	s.runFXRecheck()
	wake, interval := s.fx.fetch.wake, time.Duration(s.cfg.Access.FXFetchInterval)*time.Minute
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		every(interval, s.stop, wake, s.fxFetchRound)
	}()
}

func (s *Server) wakeFXFetch() {
	select {
	case s.fx.fetch.wake <- struct{}{}:
	default:
	}
}
