package server

import (
	"errors"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmHistoryCommand  = "vmhistory."
	vmAbandonKind     = "collection_abandon"
	vmAbandonedState  = "abandoned"
	vmSourceTarget    = "vm-source:"
	vmWorkspaceTarget = "vmhistory"
	vmSealed          = "sealed"

	vmPropose  = "propose"
	vmApprove  = "approve"
	vmWithdraw = "withdraw"
	vmSeal     = "seal"

	vmFamilyVoid      = "void"
	vmFamilyLoss      = "accept_loss"
	vmFamilyGroup     = "meter_group"
	vmFamilyScope     = "host_scope"
	vmFamilyMap       = "org_map"
	vmFamilyAggregate = "aggregate"
	vmFamilyZone      = "zone"
	vmFamilyProfile   = "profile"
	vmFamilyStatement = "statement"
)

var vmVoidKinds = map[string]vmhistory.ProposalKind{"span": vmhistory.VoidSpanProposal, "placement": vmhistory.VoidPlacementProposal, "meter_group": vmhistory.VoidGroupProposal,
	"accept_loss": vmhistory.VoidLossProposal, "org_map": vmhistory.VoidOrgMapProposal, "host_scope": vmhistory.VoidHostScopeProposal}

var vmFamilyKinds = map[string][]vmhistory.ProposalKind{
	vmFamilyVoid: {vmhistory.VoidSpanProposal, vmhistory.VoidPlacementProposal, vmhistory.VoidGroupProposal, vmhistory.VoidLossProposal, vmhistory.VoidOrgMapProposal,
		vmhistory.VoidHostScopeProposal},
	vmFamilyLoss: {vmhistory.ProposeAcceptLoss}, vmFamilyGroup: {vmhistory.ProposeMeterGroup}, vmFamilyScope: {vmhistory.ProposeHostScope}, vmFamilyMap: {vmhistory.ProposeOrgMap},
	vmFamilyAggregate: {vmhistory.ProposeAggregate},
}

var vmProfileKnobs = []string{"boundary_rule", "energy_charge", "redundant_tolerance_bp", "seal_after_hours", "still_seconds"}

func vmWorkspaceFamily(family string) bool {
	return family == vmFamilyZone || family == vmFamilyProfile
}

type vmHistoryHandler struct {
	s *Server
}

func vmFamilyFields(family string) []commands.Field {
	id := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.ID, Required: required}
	}
	stamp := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Timestamp, Required: required}
	}
	enum := func(name string, required bool, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: required, Values: values}
	}
	integer := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Integer, Required: required}
	}
	groups := []string{vmhistory.GroupEnergy, vmhistory.GroupCPUUsed, vmhistory.GroupMemoryUsed}
	switch family {
	case vmFamilyVoid:
		return []commands.Field{id("proposal", true), enum("kind", true, "accept_loss", "host_scope", "meter_group", "org_map", "placement", "span"), id("fact", true),
			enum("reason", true, string(vmhistory.WrongReport), string(vmhistory.ByOperator))}
	case vmFamilyLoss:
		return []commands.Field{id("proposal", true), id("loss", true), id("asset", true), enum("group", true, groups...), stamp("from", true), stamp("to", true), id("reference", true)}
	case vmFamilyGroup:
		return []commands.Field{id("proposal", true), id("meter_group", true), id("asset", true), enum("group", true, groups...),
			commands.Field{Name: "members", Type: commands.Text, Required: true}, commands.Field{Name: "additive", Type: commands.Boolean, Required: true}}
	case vmFamilyScope:
		return []commands.Field{id("proposal", true), id("scope", true), id("host", true), stamp("from", true), stamp("to", true)}
	case vmFamilyMap:
		return []commands.Field{id("proposal", true), id("map", true), id("key", true), id("organization", true), stamp("from", true), stamp("to", false)}
	case vmFamilyAggregate:
		return []commands.Field{id("proposal", true), id("asset", true), id("day", true)}
	case vmFamilyZone:
		return []commands.Field{{Name: "zone", Type: commands.Text, Required: true}, stamp("from", true)}
	case vmFamilyProfile:
		return []commands.Field{integer("base", true), enum("energy_charge", false, "off", "on"), enum("boundary_rule", false, vmhistory.RuleNone, vmhistory.RuleProRata),
			integer("still_seconds", false), integer("redundant_tolerance_bp", false), integer("seal_after_hours", false)}
	}
	return []commands.Field{id("statement", true), id("organization", true), stamp("from", true), stamp("to", true), {Name: "digest", Type: commands.Text, Required: true}}
}

func vmDecisionFields(family, step string) []commands.Field {
	digest := commands.Field{Name: "digest", Type: commands.Text, Required: true}
	key := commands.Field{Name: "proposal", Type: commands.ID, Required: true}
	switch family {
	case vmFamilyZone:
		key = commands.Field{Name: "number", Type: commands.Integer, Required: true}
	case vmFamilyProfile:
		key = commands.Field{Name: "version", Type: commands.Integer, Required: true}
	}
	if step == vmWithdraw {
		return []commands.Field{key}
	}
	return []commands.Field{key, digest}
}

func (s *Server) vmHistoryDefinitions() []commands.Definition {
	out := []commands.Definition{{ID: vmHistoryCommand + vmAbandonKind, Permission: commands.Permission{Action: gate.OperateCollections, Kind: gate.InstallationKind},
		Mutating: true, Rationale: true, Handler: vmHistoryHandler{s: s}}}
	define := func(family, step string, right gate.Action, refusals []commands.Code, fields []commands.Field) commands.Definition {
		return commands.Definition{ID: vmHistoryCommand + family + "_" + step, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true,
			Rationale: true, Fields: fields, Refusals: refusals, Handler: vmCommand{s: s, family: family, step: step}}
	}
	approvals := []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}
	for _, family := range []string{vmFamilyVoid, vmFamilyLoss, vmFamilyGroup, vmFamilyScope, vmFamilyMap, vmFamilyAggregate, vmFamilyZone, vmFamilyProfile} {
		out = append(out, define(family, vmPropose, gate.ApproveVMHistoryChanges, nil, vmFamilyFields(family)),
			define(family, vmApprove, gate.ApproveVMHistoryChanges, approvals, vmDecisionFields(family, vmApprove)),
			define(family, vmWithdraw, gate.ApproveVMHistoryChanges, nil, vmDecisionFields(family, vmWithdraw)))
	}
	out = append(out, define(vmFamilyStatement, vmSeal, gate.RecordVMBilling, []commands.Code{commands.EvidenceStale}, vmFamilyFields(vmFamilyStatement)),
		define(vmFamilyQuantity, vmSeal, gate.RecordVMBilling, []commands.Code{commands.EvidenceStale}, vmFamilyFields(vmFamilyStatement)))
	return append(out, s.vmBillingDefinitions(define)...)
}

func (s *Server) grantVMHistory(user string, now time.Time) error {
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.VMHistoryRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "vmhistory-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "vmhistory-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedVMHistoryGrants(now time.Time) error {
	return run(func() error { return s.grantVMHistory(SampleAdmin, now) }, func() error { return s.grantVMHistory(SampleAdmin2, now) })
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
