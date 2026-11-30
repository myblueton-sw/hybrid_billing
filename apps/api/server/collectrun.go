package server

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/jobs"
)

const (
	collectKind      = "connector_collect"
	collectStarter   = connectorCommand + runKind
	collectTask      = "run"
	collectLost      = "request_lost"
	collectAccepted  = "accepted"
	collectJobPrefix = "collect-"
)

func collectKindEntry() jobKind {
	return jobKind{limits: jobs.KindLimits{PerType: 8, PerWorkspace: 2, Batch: 1, Workers: []string{collectorWorker}, Repeatable: false, Cancellable: false},
		action: gate.OperateCollections, startedBy: collectStarter}
}

func (s *Server) startCollection(ctx commands.Context) (map[string]string, error) {
	f := ctx.Fields
	start, err := connectorStamp(f, "period_start")
	if err != nil {
		return nil, err
	}
	end, err := connectorStamp(f, "period_end")
	if err != nil {
		return nil, err
	}
	s.collectSequence++
	id := collectJobPrefix + strconv.FormatInt(s.clock().UnixNano(), 36) + "-" + strconv.FormatUint(s.collectSequence, 10)
	req := collectRequest{ID: id, Workspace: ctx.Workspace, Connection: f["connection"], Scope: f["scope"], Operation: connectors.Operation(f["operation"]),
		Kind: connectors.Kind(f["kind"]), PeriodStart: start, PeriodEnd: end, Actor: collectActor{ID: ctx.User, Kind: string(connectors.ActorHuman)}}
	if err := s.connectors.Recheck(ctx.Workspace, req.Connection); err != nil {
		return nil, mapConnector(err)
	}
	probe := connectors.Spec{ID: id, WorkspaceID: ctx.Workspace, Connection: req.Connection, Operation: req.Operation, Kind: req.Kind, ScopeID: req.Scope,
		PeriodStart: start, PeriodEnd: end, Version: "probe", Revision: 1, Shape: connectors.Files}
	if err := s.connectors.Admissible(probe); err != nil {
		return nil, mapConnector(err)
	}
	if _, err := s.jobs.Create(ctx.Workspace, id, collectKind, s.cfg.Access.jobPolicy(), []jobs.TaskSpec{{ID: collectTask, Input: collectTask}}); err != nil {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	s.collectRuns[ctx.Workspace+"/"+id] = req
	select {
	case s.collectWake <- struct{}{}:
	default:
	}
	s.log.Info("collection_accepted", "job", id, "connection", req.Connection, "scope", req.Scope, "user", ctx.User)
	return map[string]string{"job": id, "collection": id, "state": collectAccepted}, nil
}

func collectFailure(err error) string {
	var refusal collectRefusal
	var unfit connectors.Refusal
	switch {
	case errors.As(err, &refusal):
		return refusal.Reason
	case errors.As(err, &unfit):
		return unfit.Reason
	}
	return collectInvalid
}

func (s *Server) drainCollect() int {
	done := 0
	for {
		s.domain.Lock()
		leases, err := s.jobs.Lease(collectorWorker, []string{collectKind}, 1)
		if err != nil || len(leases) == 0 {
			s.domain.Unlock()
			return done
		}
		lease := leases[0]
		key := lease.WorkspaceID + "/" + lease.JobID
		req, known := s.collectRuns[key]
		delete(s.collectRuns, key)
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
		result, err := s.collector.run(context.Background(), req)
		s.domain.Lock()
		if err != nil {
			_, _ = s.jobs.Fail(lease.Ref(), collectFailure(err), true)
		} else {
			_, _ = s.jobs.Complete(lease.Ref(), string(result.State))
		}
		s.domain.Unlock()
		done++
	}
}

const collectEvery = 5 * time.Second
