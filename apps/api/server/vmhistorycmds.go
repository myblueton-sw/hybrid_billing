package server

import (
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	vmHistoryCommand = "vmhistory."
	vmAbandonKind    = "collection_abandon"
	vmAbandonedState = "abandoned"
)

type vmHistoryHandler struct {
	s *Server
}

func (s *Server) vmHistoryDefinitions() []commands.Definition {
	return []commands.Definition{{ID: vmHistoryCommand + vmAbandonKind, Permission: commands.Permission{Action: gate.OperateCollections, Kind: gate.InstallationKind},
		Mutating: true, Rationale: true, Handler: vmHistoryHandler{s: s}}}
}

func (s *Server) vmDay(workspace, target string) (connectors.CollectionView, bool) {
	id, ok := strings.CutPrefix(target, collectionTarget)
	if !ok || s.connectors == nil {
		return connectors.CollectionView{}, false
	}
	view, err := s.connectors.Collection(workspace, id)
	return view, err == nil && view.Spec.Operation == connectors.FetchVMHistory
}

func (h vmHistoryHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	if _, found := h.s.vmDay(workspace, target); !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: h.s.Revision()}, commands.Found
}

func (h vmHistoryHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	view, found := s.vmDay(ctx.Workspace, ctx.Target)
	if !found {
		return commands.Outcome{}, refuse(commands.InvalidStage)
	}
	before := s.vmShares.sizes(s)
	err := s.connectors.Abandon(ctx.Workspace, view.Spec.ID, connectors.ByOperator)
	s.vmShares.measure(s, before)
	if err != nil {
		return commands.Outcome{}, mapConnector(err)
	}
	day := view.Spec.PeriodStart.UTC().Format(time.DateOnly)
	s.log.Info("vm_collection_abandoned", "collection", view.Spec.ID, "stream", view.Spec.ScopeID, "day", day, "user", ctx.User)
	fields := map[string]string{"collection": view.Spec.ID, "state": vmAbandonedState, "stream": view.Spec.ScopeID, "day": day}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: vmAbandonedState, Fields: fields}, nil
}
