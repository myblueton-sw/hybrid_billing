package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

type ContractRef struct {
	Known    bool
	Voided   bool
	State    contracts.State
	Revision uint64
	Bound    bool
	Policy   contracts.Policy
	Sequence uint64
}

type contractRefs interface {
	Ref(workspace, contract string, day contracts.Day) (ContractRef, error)
}

type lifecycleRefs struct{ s *Server }

func (s *Server) contractRefs() contractRefs { return lifecycleRefs{s: s} }

func (l lifecycleRefs) Ref(workspace, contract string, day contracts.Day) (ContractRef, error) {
	s := l.s
	if s.contracts == nil || s.lifecycles == nil || s.orgs == nil || s.faulty("contract-ref") {
		return ContractRef{}, commands.Fail(commands.DependencyUnavailable)
	}
	m := s.contracts.get(workspace, contract)
	if m == nil || m.workspace != workspace || m.id != contract {
		return ContractRef{}, nil
	}
	v, err := s.contractRead(workspace, contract, day)
	if err != nil {
		return ContractRef{}, commands.Fail(commands.DependencyUnavailable)
	}
	ref := ContractRef{Known: true, Voided: len(v.events) == 0, State: v.position.State, Revision: v.position.Revision, Sequence: v.seq,
		Bound: s.bindingOf(m, v.events).bound()}
	ref.Policy, _ = contracts.PolicyOn(v.policies, day)
	return ref, nil
}

func (a *financialIssuance) issuableContract(workspace, contract string) (bool, error) {
	ref, err := a.server.contractRefs().Ref(workspace, contract, contractToday(a.server.clock()))
	if err != nil {
		return false, err
	}
	return ref.Known && !ref.Voided, nil
}

func (a *financialIssuance) requireIssuableContract(workspace, contract string) error {
	issuable, err := a.issuableContract(workspace, contract)
	if err != nil {
		return err
	}
	if !issuable {
		return commands.Fail(commands.PrerequisiteFailed)
	}
	return nil
}
