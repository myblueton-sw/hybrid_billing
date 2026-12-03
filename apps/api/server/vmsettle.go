package server

import (
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
)

const vmDayPrefix = "vmday-"

func vmResumeAlert() string {
	return "vm history resume_not_permitted: abandon the day by the " + vmHistoryCommand + vmAbandonKind +
		" command; a current " + connectors.VCenterSimulatorProvider + " " + string(connectors.FetchVMHistory) +
		" capability declaration is needed only to re-collect it"
}

func vmUnbound(err error) collectRefusal {
	var refusal connectors.Refusal
	if errors.As(err, &refusal) && refusal.Reason == connectors.ReasonSourceBoundElsewhere {
		return collectRefusal{Reason: connectors.ReasonSourceBoundElsewhere, Cause: err}
	}
	return collectRefusal{Reason: collectUnbound, Cause: err}
}

func (s *Server) vmRunning(workspace string) []connectors.CollectionView {
	var out []connectors.CollectionView
	for _, running := range s.connectors.Running() {
		if running.Workspace != workspace {
			continue
		}
		if view, err := s.connectors.Collection(workspace, running.ID); err == nil && view.Spec.Operation == connectors.FetchVMHistory {
			out = append(out, view)
		}
	}
	return out
}

func (s *Server) bindingRetired(workspace, connection string) bool {
	view, err := s.connectors.BindingOf(workspace, connection)
	return err == nil && view.Retired
}

func (v *vmCollector) settleRetired(workspace, connection, source string) string {
	s := v.s
	stop := ""
	for _, view := range s.vmRunning(workspace) {
		if connectors.EnvelopeSource(view.Subject.Provider, view.Subject.SourceAccount) != source {
			continue
		}
		switch {
		case s.bindingRetired(workspace, view.Spec.Connection):
			_ = s.connectors.Abandon(workspace, view.Spec.ID, connectors.BindingRetired)
		case view.Spec.Connection != connection:
			stop = connectors.ReasonSourceBoundElsewhere
		}
	}
	return stop
}

func (v *vmCollector) withdrawn(req vmRequest) string {
	s := v.s
	reason := collectNotPermit
	for _, view := range s.vmRunning(req.Workspace) {
		if view.Spec.Connection != req.Connection {
			continue
		}
		if view.State == connectors.Collecting {
			_ = s.connectors.AccessLost(req.Workspace, view.Spec.ID, view.Interruption+1, connectors.PermissionWithdrawn)
		}
		reason = vmResumeDenied
	}
	return reason
}

func (x *vmRun) resumeRefused(id string) string {
	s := x.v.s
	if s.bindingRetired(x.req.Workspace, x.req.Connection) {
		_ = s.connectors.Abandon(x.req.Workspace, id, connectors.BindingRetired)
		return collectUnbound
	}
	return vmResumeDenied
}

func (x *vmRun) recollect(id string) (time.Time, bool) {
	view, err := x.v.s.connectors.Collection(x.req.Workspace, id)
	if err != nil || view.State != connectors.Abandoned || view.Spec.Operation != connectors.FetchVMHistory {
		return time.Time{}, false
	}
	return view.Spec.PeriodStart, true
}
