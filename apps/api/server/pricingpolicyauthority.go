package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

type serverPricingPolicyAuthority struct{ s *Server }

func pricingPolicyAction(action string) gate.Action {
	switch action {
	case pricingpolicy.ProposeAction:
		return gate.ProposePricingPolicy
	case pricingpolicy.ApproveAction:
		return gate.ApprovePricingPolicy
	case pricingpolicy.RevokeAction:
		return gate.RevokePricingPolicy
	case pricingpolicy.UseAction:
		return gate.UsePricingPolicy
	}
	return ""
}

func pricingPolicyDecision(allowed bool, code gate.Code, delegations []string) error {
	if code == gate.AuthorityUnavailable {
		return gate.ErrUnavailable
	}
	if !allowed || len(delegations) != 0 {
		return pricingpolicy.ErrRejected
	}
	return nil
}

func (a serverPricingPolicyAuthority) caller(workspace string, action gate.Action, fields []string) error {
	s := a.s
	if s.cfg.Seed != SeedSample || workspace != s.bootWorkspace || workspace != s.answer.Workspace() || s.answer.User() == "" || s.answer.Kind() != identity.Human {
		return pricingpolicy.ErrRejected
	}
	found, ok := s.sessions.get(s.caller)
	if !ok || found.workspace != workspace || s.sessions.isDenied(s.caller) || s.stale(found) {
		return pricingpolicy.ErrRejected
	}
	decision := s.gate.Decide(s.answer, ConsoleClient, gate.Request{Action: action, Kind: pricingauthority.ResourceKind, Fields: fields, Resource: gate.Resource{WorkspaceID: workspace}})
	return pricingPolicyDecision(decision.Allowed, decision.Code, decision.Delegations)
}

func (a serverPricingPolicyAuthority) Check(scope pricingpolicy.Scope, actor, action string) error {
	permission := pricingPolicyAction(action)
	if permission == "" || actor == "" {
		return pricingpolicy.ErrRejected
	}
	if actor == a.s.answer.User() {
		return a.caller(scope.Workspace, permission, nil)
	}
	if action != pricingpolicy.ProposeAction {
		return pricingpolicy.ErrRejected
	}
	if err := a.caller(scope.Workspace, gate.ApprovePricingPolicy, nil); err != nil {
		return err
	}
	user, ok, err := a.s.findUser(actor)
	if err != nil {
		return gate.ErrUnavailable
	}
	if !ok || user.State != identity.Active {
		return pricingpolicy.ErrRejected
	}
	decision := a.s.admin.Explain(actor, gate.Request{Action: permission, Kind: pricingauthority.ResourceKind, Resource: gate.Resource{WorkspaceID: scope.Workspace}})
	return pricingPolicyDecision(decision.Allowed, decision.Code, decision.Delegations)
}

func (a serverPricingPolicyAuthority) inspect(workspace string) error {
	return a.caller(workspace, gate.ViewCost, []string{pricingauthority.EvidenceField})
}

type pricingCycles struct{ s *Server }

func (c pricingCycles) cycle(scope pricingpolicy.Scope, day time.Time) (contracts.Day, contracts.Cycle, error) {
	day = day.UTC()
	d, err := contracts.NewDay(day.Year(), int(day.Month()), day.Day())
	if err != nil {
		return d, "", pricingpolicy.ErrInvalid
	}
	ref, err := c.s.contractRefs().Ref(scope.Workspace, scope.Contract, d)
	if err != nil {
		return d, "", err
	}
	if !ref.Known || ref.Voided {
		return d, "", pricingpolicy.ErrNotFound
	}
	return d, ref.Policy.Cycle, nil
}

func (c pricingCycles) Starts(scope pricingpolicy.Scope, day time.Time) (bool, error) {
	d, cycle, err := c.cycle(scope, day)
	return err == nil && d.PeriodStart(cycle), err
}

func (c pricingCycles) Period(scope pricingpolicy.Scope, from, to time.Time) (bool, error) {
	d, cycle, err := c.cycle(scope, from)
	if err != nil || !d.PeriodStart(cycle) {
		return false, err
	}
	months := 1
	if cycle == contracts.Quarterly {
		months = 3
	}
	return to.Equal(from.AddDate(0, months, 0)), nil
}
