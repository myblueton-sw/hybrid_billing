package server

import (
	"errors"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

var contractRights = map[string]gate.Action{
	"suspend": gate.OperateContractLifecycle, "resume": gate.OperateContractLifecycle, "renew": gate.OperateContractLifecycle,
	"end": gate.OperateContractLifecycle, "withdraw": gate.OperateContractLifecycle, "settle": gate.OperateContractLifecycle,
	"reopen": gate.OperateContractLifecycle, "void": gate.OperateContractLifecycle, "evidence": gate.RecordContractEvidence,
}

func contractPermission(kind string) commands.Permission {
	return commands.Permission{Action: contractRights[kind], Kind: gate.InstallationKind}
}

func (s *Server) contractViewerRights(answer identity.Answer) (map[string]bool, commands.Code) {
	rights := map[string]bool{}
	for _, right := range gate.ContractRights() {
		decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
		if decision.Code == gate.AuthorityUnavailable {
			return nil, commands.AuthorityUnavailable
		}
		rights[string(right)] = decision.Allowed
	}
	return rights, ""
}

func (s *Server) grantContracts(user string, now time.Time) error {
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range gate.ContractRights() {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "contract-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "contract-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedContractGrants(now time.Time) error {
	return run(func() error { return s.grantContracts(SampleAdmin, now) }, func() error { return s.grantContracts(SampleAdmin2, now) })
}
