package server

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

func TestJobSettingDefaults(t *testing.T) {
	d := DefaultAccessSettings()
	if got := d.jobPolicy(); got != (jobs.Policy{Lease: 30 * time.Second, Life: time.Hour, Attempts: 3, BackoffBase: time.Second, BackoffCap: 10 * time.Second}) {
		t.Errorf("the default policy %+v", got)
	}
	limits := d.jobLimits()
	cleanup := limits.Kinds[cleanupKind]
	if limits.Jobs != jobsPerSpace || limits.Attempts != 10 || limits.Changes != 100000 || limits.UnknownDisplay != jobs.UnknownAlways || len(limits.Kinds) != 7 ||
		cleanup.PerType != 1 || cleanup.PerWorkspace != 1 || cleanup.Batch != 1 || !cleanup.Repeatable || cleanup.Cancellable ||
		len(cleanup.Workers) != 1 || cleanup.Workers[0] != cleanupWorker {
		t.Errorf("the default limits %+v", limits)
	}
	if vm := limits.Kinds[vmCollectKind]; vm.PerType != 8 || vm.PerWorkspace != 2 || vm.Batch != 1 || vm.Repeatable || vm.Cancellable || len(vm.Workers) != 1 || vm.Workers[0] != collectorWorker {
		t.Errorf("the vm collection kind %+v", vm)
	}
	if d.JobQueueDelaySeconds != 300 || d.JobRetentionDays != 30 || d.JobTerminalKept != 100 {
		t.Errorf("the default retention %+v", d)
	}
	f := setup(t, SeedSample)
	if f.s.cfg.Access.JobUnknownDisplay != JobUnknownAlways || f.s.cfg.Access.JobLeaseSeconds != 30 {
		t.Errorf("a server without job settings %+v", f.s.cfg.Access)
	}
	set := DefaultAccessSettings()
	set.JobLeaseSeconds, set.JobRetryAttempts, set.JobUnknownDisplay = 45, 5, JobUnknownWhenIdle
	g, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: set})
	if err != nil {
		t.Fatal(err)
	}
	if g.cfg.Access.jobPolicy().Lease != 45*time.Second || g.cfg.Access.jobPolicy().Attempts != 5 || g.cfg.Access.jobLimits().UnknownDisplay != jobs.UnknownWhenIdle {
		t.Errorf("settings given at start %+v", g.cfg.Access)
	}
}

func TestJobSettingsOutOfRangeAtStart(t *testing.T) {
	for name, change := range map[string]func(*AccessSettings){
		"job_lease_seconds":              func(s *AccessSettings) { s.JobLeaseSeconds = 4 },
		"job_lease_life_minutes":         func(s *AccessSettings) { s.JobLeaseLifeMinutes = 1441 },
		"job_retry_attempts":             func(s *AccessSettings) { s.JobRetryAttempts = 11 },
		"job_backoff_base_seconds":       func(s *AccessSettings) { s.JobBackoffBaseSeconds = 301 },
		"job_backoff_cap_seconds":        func(s *AccessSettings) { s.JobBackoffBaseSeconds, s.JobBackoffCapSeconds = 20, 19 },
		"job_queue_delay_target_seconds": func(s *AccessSettings) { s.JobQueueDelaySeconds = 9 },
		"job_terminal_retention_days":    func(s *AccessSettings) { s.JobRetentionDays = 3651 },
		"job_terminal_kept":              func(s *AccessSettings) { s.JobTerminalKept = 10001 },
		"job_change_ring":                func(s *AccessSettings) { s.JobChangeRing = 999 },
		"job_unknown_display":            func(s *AccessSettings) { s.JobUnknownDisplay = "sometimes" },
	} {
		set := DefaultAccessSettings()
		change(&set)
		if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: set}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	life := DefaultAccessSettings()
	life.JobLeaseSeconds, life.JobLeaseLifeMinutes = 600, 9
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: life}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "job_lease_life_minutes") {
		t.Errorf("a lease life below the lease: %v", err)
	}
	bulk := DefaultAccessSettings()
	bulk.BulkKept, bulk.JobTerminalKept, bulk.BulkRetainedMax = 101, 100, 2000000
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: bulk}); !errors.Is(err, ErrConfig) || !strings.HasSuffix(err.Error(), "job_terminal_kept") {
		t.Errorf("bulk entries kept beyond the finished jobs kept: %v", err)
	}
	bulk.JobTerminalKept = 101
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: bulk}); err != nil {
		t.Errorf("bulk entries kept equal to the finished jobs kept: %v", err)
	}
	life.JobLeaseLifeMinutes = 10
	if _, err := New(Config{Data: t.TempDir() + "/d", Seed: SeedNone, Access: life}); err != nil {
		t.Errorf("a lease life equal to the lease: %v", err)
	}
}

func TestTheSweepLoopEvictsFinishedJobs(t *testing.T) {
	f := setup(t, SeedSample).ready()
	ws := f.s.bootWorkspace
	policy := f.s.cfg.Access.jobPolicy()
	for _, id := range []string{"cleanup-a", "cleanup-b"} {
		if _, err := f.s.jobs.Create(ws, id, cleanupKind, policy, []jobs.TaskSpec{{ID: "chunk-1", Input: "0:0", Repeatable: true}}); err != nil {
			t.Fatal(err)
		}
		leases, err := f.s.jobs.Lease(cleanupWorker, []string{cleanupKind}, 1)
		if err != nil || len(leases) != 1 {
			t.Fatalf("%v %v", leases, err)
		}
		_, _ = f.s.jobs.Complete(leases[0].Ref(), "0")
	}
	if _, err := f.s.jobs.Lease("system:other", []string{cleanupKind}, 1); !errors.Is(err, jobs.ErrRejected) {
		t.Errorf("a worker outside the kind table: %v", err)
	}
	if err := f.s.jobs.Cancel(ws, "cleanup-a", jobs.Requested); !errors.Is(err, jobs.ErrRejected) {
		t.Errorf("a cleanup is not cancellable: %v", err)
	}
	f.s.cfg.Access.JobTerminalKept = 1
	f.advance(29 * 24 * time.Hour)
	f.s.sweepJobs()
	if _, err := f.s.jobs.Job(ws, "cleanup-a"); err != nil {
		t.Errorf("inside the retention: %v", err)
	}
	f.advance(24 * time.Hour)
	f.s.sweepJobs()
	if _, err := f.s.jobs.Job(ws, "cleanup-a"); !errors.Is(err, jobs.ErrNotFound) {
		t.Errorf("beyond the retention: %v", err)
	}
	if _, err := f.s.jobs.Job(ws, "cleanup-b"); err != nil {
		t.Errorf("the most recent one is kept: %v", err)
	}
	if _, err := f.s.jobs.Create(ws, "cleanup-a", cleanupKind, policy, []jobs.TaskSpec{{ID: "chunk-1", Input: "0:0", Repeatable: true}}); !errors.Is(err, jobs.ErrEvicted) {
		t.Errorf("the evicted id again: %v", err)
	}
	changes, _, err := f.s.jobs.Changes(0, 100)
	if err != nil || len(changes) != 6 {
		t.Errorf("the change stream %v %v", changes, err)
	}
}
