package server

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
	"github.com/myblueton-sw/hybrid_billing/modules/vcentersim"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmCollectKind     = "vm_collect"
	vmCollectStarter  = "scheduler:vm_collect"
	vmCollectPrefix   = "vmcollect-"
	vmQueryWindow     = time.Hour
	vmInventoryWindow = 24 * time.Hour
	vmWindowLag       = 10 * time.Minute
	vmSampleInterval  = 300
	vmDayAttempts     = 16

	vmCapacity       = "capacity_exhausted"
	vmUnavailable    = "dependency_unavailable"
	vmNotReady       = "window_not_ended"
	vmInventoryAhead = "inventory_pending"
	vmAbandoned      = "collection_abandoned"
	vmResumeDenied   = "resume_not_permitted"
	vmAccessLost     = "access_lost"
	vmReadFailed     = "read_failed"
	vmWindowRefused  = "window_refused"
	vmOutside        = "outside_relationship"
	vmHalted         = "halted"
	vmIncomplete     = "collection_incomplete"
	vmCollected      = "collected"
)

type vmRequest struct {
	ID         string
	Workspace  string
	Connection string
	Extend     func()
}

type vmStreamResult struct {
	Stream  vmhistory.Stream
	Windows int
	Expired int
	Facts   int
	Days    int
	Skipped map[string]int
	Stopped string
	Through time.Time
}

type vmResult struct {
	ID      string
	Calls   int
	Streams []vmStreamResult
}

func (r vmResult) stopped(reason string) bool {
	return slices.ContainsFunc(r.Streams, func(got vmStreamResult) bool { return got.Stopped == reason })
}

type vmCollector struct {
	s      *Server
	reader vmhistory.Reader
	halt   func(step string, stream vmhistory.Stream, from time.Time) bool
}

func vmCollectKindEntry() jobKind {
	return jobKind{limits: jobs.KindLimits{PerType: 8, PerWorkspace: 2, Batch: 1, Workers: []string{collectorWorker}, Repeatable: false, Cancellable: false},
		action: gate.OperateCollections, startedBy: vmCollectStarter, scheduled: true}
}

func (s *Server) queueVMCollection(workspace, connection string) (string, error) {
	if err := s.connectors.Recheck(workspace, connection); err != nil {
		return "", vmUnbound(err)
	}
	s.vmSequence++
	id := vmCollectPrefix + strconv.FormatInt(s.clock().UnixNano(), 36) + "-" + strconv.FormatUint(s.vmSequence, 10)
	if _, err := s.jobs.Create(workspace, id, vmCollectKind, s.cfg.Access.jobPolicy(), []jobs.TaskSpec{{ID: collectTask, Input: collectTask}}); err != nil {
		return "", refuse(commands.PrerequisiteFailed)
	}
	s.vmRuns[workspace+"/"+id] = vmRequest{ID: id, Workspace: workspace, Connection: connection}
	select {
	case s.collectWake <- struct{}{}:
	default:
	}
	s.log.Info("vm_collection_queued", "job", id, "connection", connection)
	return id, nil
}

func (s *Server) drainVMCollect() int {
	done := 0
	for {
		s.domain.Lock()
		leases, err := s.jobs.Lease(collectorWorker, []string{vmCollectKind}, 1)
		if err != nil || len(leases) == 0 {
			s.domain.Unlock()
			return done
		}
		lease := leases[0]
		key := lease.WorkspaceID + "/" + lease.JobID
		req, known := s.vmRuns[key]
		delete(s.vmRuns, key)
		if !known {
			_, _ = s.jobs.Fail(lease.Ref(), collectLost, true)
			s.domain.Unlock()
			done++
			continue
		}
		s.domain.Unlock()
		req.Extend = func() {
			s.domain.Lock()
			_, _ = s.jobs.Extend(lease.Ref())
			s.domain.Unlock()
		}
		result, err := s.vmCollector.run(context.Background(), req)
		for _, reason := range []string{vmCapacity, vmResumeDenied} {
			if err == nil && result.stopped(reason) {
				err = collectRefusal{Reason: reason}
			}
		}
		s.domain.Lock()
		if err != nil {
			reason := collectFailure(err)
			switch reason {
			case vmCapacity:
				s.log.Warn("vm_collection_capacity", "job", req.ID, "alert", vmCapacityAlert())
			case vmResumeDenied:
				s.log.Warn("vm_collection_resume_not_permitted", "job", req.ID, "alert", vmResumeAlert())
			}
			_, _ = s.jobs.Fail(lease.Ref(), reason, true)
		} else {
			_, _ = s.jobs.Complete(lease.Ref(), vmCollected)
		}
		s.domain.Unlock()
		done++
	}
}

type vmRun struct {
	v         *vmCollector
	req       vmRequest
	binding   connectors.Binding
	source    string
	streams   []vmhistory.Stream
	retention time.Duration
	gate      *callGate
	result    vmResult
}

func (v *vmCollector) run(ctx context.Context, req vmRequest) (vmResult, error) {
	x, err := v.prepare(req)
	if err != nil {
		return vmResult{ID: req.ID}, err
	}
	for _, stream := range x.streams {
		got := x.stream(ctx, stream)
		x.result.Streams = append(x.result.Streams, got)
		if got.Stopped == vmCapacity || got.Stopped == collectJournal || got.Stopped == vmHalted {
			break
		}
	}
	return x.result, nil
}

func profileStreams(stated vmhistory.Profile) []vmhistory.Stream {
	var out []vmhistory.Stream
	for _, stream := range vcentersim.Streams() {
		if slices.Contains(stated.Streams, string(stream)) {
			out = append(out, stream)
		}
	}
	return out
}

func sampleRetention(stated vmhistory.Profile) time.Duration {
	for _, kept := range stated.Retention {
		if kept.Interval == vmSampleInterval {
			return time.Duration(kept.Seconds) * time.Second
		}
	}
	return 0
}

func vmRegistryRefusal(err error) error {
	switch {
	case errors.Is(err, vmhistory.ErrCapacity), errors.Is(err, vmhistory.ErrLimit):
		return collectRefusal{Reason: vmCapacity, Cause: err}
	case errors.Is(err, vmhistory.ErrJournal):
		return collectRefusal{Reason: collectJournal, Cause: err}
	}
	return collectRefusal{Reason: vmUnavailable, Cause: err}
}

func (v *vmCollector) prepare(req vmRequest) (*vmRun, error) {
	s := v.s
	s.domain.Lock()
	defer s.domain.Unlock()
	before := s.vmShares.sizes(s)
	defer s.vmShares.measure(s, before)
	book := s.vmHistory
	switch {
	case book == nil || book.registry.Failed():
		return nil, collectRefusal{Reason: collectJournal}
	case s.chargeProducer == nil || v.reader == nil:
		return nil, collectRefusal{Reason: vmUnavailable}
	case s.cfg.Access.VMHistoryArtifacts < 1:
		return nil, collectRefusal{Reason: vmCapacity}
	}
	bound, err := s.connectors.BindingOf(req.Workspace, req.Connection)
	if err != nil {
		return nil, collectRefusal{Reason: collectUnbound, Cause: err}
	}
	stated := bound.Binding
	source := connectors.EnvelopeSource(stated.Provider, stated.SourceAccount)
	if err := s.connectors.Recheck(req.Workspace, req.Connection); err != nil {
		v.settleRetired(req.Workspace, req.Connection, source)
		return nil, vmUnbound(err)
	}
	if stop := v.settleRetired(req.Workspace, req.Connection, source); stop != "" {
		return nil, collectRefusal{Reason: stop}
	}
	if !s.roles.reading(req.Workspace, req.Connection) {
		return nil, collectRefusal{Reason: collectReaderMissing}
	}
	if stated.Provider != vcentersim.Provider {
		return nil, collectRefusal{Reason: collectNoAdapter}
	}
	if !v.permitted(stated) {
		return nil, collectRefusal{Reason: v.withdrawn(req)}
	}
	active, err := book.registry.ActiveProfile()
	if err != nil {
		return nil, vmRegistryRefusal(err)
	}
	if err := book.registry.Admit(req.Workspace); err != nil {
		return nil, vmRegistryRefusal(err)
	}
	return &vmRun{v: v, req: req, binding: stated, source: source, streams: profileStreams(active.Profile),
		retention: sampleRetention(active.Profile), gate: s.collector.gate(req.Workspace, stated.Provider), result: vmResult{ID: req.ID}}, nil
}

func (v *vmCollector) permitted(stated connectors.Binding) bool {
	permit, err := v.s.connectors.Permit(stated.Provider, vcentersim.Version, connectors.FetchVMHistory, connectors.SourceHistory, stated.Condition)
	return err == nil && (permit.Answer == connectors.AnswerSimulated || permit.Answer == connectors.Allowed)
}

func (x *vmRun) locked(step func()) {
	s := x.v.s
	s.domain.Lock()
	defer s.domain.Unlock()
	before := s.vmShares.sizes(s)
	defer s.vmShares.measure(s, before)
	step()
}

func (x *vmRun) halted(step string, plan vmPlan) bool {
	return x.v.halt != nil && x.v.halt(step, plan.stream, plan.from)
}

func windowArtifact(subject intake.Subject, id, collection, digest string, size int64) intake.Spec {
	return intake.Spec{ID: id, Subject: subject, Document: "window:" + id, Kind: intake.LocatorKeys, Revision: 1, Bytes: digest, Role: intake.Original, Holds: intake.Empty,
		Size: size, Expanded: size, Location: "collector:" + id, Collection: collection, Scan: intake.NotRun, Syntax: intake.Passed, Bodies: intake.NotRun,
		Uploader: intake.Actor{ID: collectorWorker, Kind: intake.System}}
}
