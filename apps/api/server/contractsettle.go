package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	proposalSettle  = "settle"
	settlePropose   = "settle"
	settleApprove   = "settle_approve"
	settleWithdraw  = "settle_withdraw"
	settlePending   = "proposal_pending"
	proposalLimited = "proposal_limit"
)

type contractSettleRecord struct {
	Contract  string        `json:"contract"`
	Workspace string        `json:"workspace"`
	Sequence  uint64        `json:"sequence"`
	AsOf      contracts.Day `json:"as_of"`
}

func contractSettleDigest(settle contractSettleRecord) string {
	encoded, _ := json.Marshal(struct {
		Kind   string               `json:"kind"`
		Settle contractSettleRecord `json:"settle"`
	}{proposalSettle, settle})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

type settleCommand struct {
	s    *Server
	kind string
}

func (h settleCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	return amendCommand{s: h.s}.Resolve(workspace, target)
}

func (h settleCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case !contractRationale(ctx.Rationale):
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case h.kind != settlePropose && ctx.Fields["contract"] != ctx.Target:
		return commands.Outcome{}, refuse(commands.InvalidRequest, "contract")
	}
	m := s.contracts.get(ctx.Workspace, ctx.Target)
	var fields map[string]string
	var err error
	switch h.kind {
	case settlePropose:
		fields, err = s.proposeSettlement(ctx, m)
	case settleApprove:
		fields, err = s.approveSettlement(ctx, m)
	default:
		fields, err = s.withdrawProposal(ctx, proposalSettle, m.id)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	fields["proposal"], fields["contract"] = fields["state"], m.id
	delete(fields, "state")
	seq, _ := s.lifecycles.Sequence(m.workspace, m.id)
	settlement, _ := s.lifecycles.Settlement(m.workspace, m.id, seq)
	s.log.Info("contract_settle", "kind", h.kind, "contract", m.id, "proposal", fields["proposal"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: string(settlement.State), Fields: fields}, nil
}

func mapSettle(err error) error {
	if errors.Is(err, contracts.ErrConflict) {
		return refuse(commands.ApprovalStale)
	}
	return mapContract(err, commands.PrerequisiteFailed)
}

func (s *Server) settlementChecks(m *contractMeta, v contractView, record contractSettleRecord) error {
	var err error
	if s.faulty("contract-settle-check") {
		err = contracts.ErrInvalid
	} else {
		err = s.lifecycles.SettleCheck(m.workspace, m.id, record.Sequence, record.AsOf)
	}
	switch {
	case err != nil:
		return mapSettle(err)
	case len(v.events) == 0:
		return nil
	case !s.bindingOf(m, v.events).bound():
		return refuse(commands.PrerequisiteFailed)
	}
	return requireHeld(s.settlementReference(m.workspace, v.settlement))
}

func settleFields(record contractSettleRecord, digest, proposer string) map[string]string {
	return map[string]string{"digest": digest, "proposer": proposer, "as_of": record.AsOf.String(), "contract_sequence": strconv.FormatUint(record.Sequence, 10)}
}

func (s *Server) proposeSettlement(ctx commands.Context, m *contractMeta) (map[string]string, error) {
	today := contractToday(s.clock())
	asOf, ok := parseContractDay(ctx.Fields["as_of"])
	if !ok || today.Before(asOf) {
		return nil, refuse(commands.InvalidRequest, "as_of")
	}
	if s.contracts.pending(m.workspace, m.id, proposalSettle) != nil {
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.termsRoom(m.workspace, m.id); err != nil {
		return nil, err
	}
	v, err := s.contractRead(m.workspace, m.id, today)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	record := contractSettleRecord{Contract: m.id, Workspace: m.workspace, Sequence: v.seq, AsOf: asOf}
	if err := s.settlementChecks(m, v, record); err != nil {
		return nil, err
	}
	digest := contractSettleDigest(record)
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &proposalRecord{Kind: proposalSettle, Decision: proposalProposed, Workspace: m.workspace,
		Contract: m.id, Digest: digest, Settle: &record}}
	if err := s.contractAppend(entry, m.workspace, m.id); err != nil {
		return nil, mapTermsAppend(err)
	}
	fields := settleFields(record, digest, ctx.User)
	fields["state"] = proposalProposed
	return fields, nil
}

func (s *Server) approveSettlement(ctx commands.Context, m *contractMeta) (map[string]string, error) {
	pending, err := s.approvable(ctx, proposalSettle, m.id)
	if err != nil {
		return nil, err
	}
	if fields, closed, err := s.closeIfLost(ctx, pending); closed {
		return fields, err
	}
	record := pending.settle
	v, err := s.contractRead(m.workspace, m.id, contractToday(s.clock()))
	switch {
	case err != nil:
		return nil, refuse(commands.DependencyUnavailable)
	case v.seq != record.Sequence:
		return nil, refuse(commands.ApprovalStale)
	}
	if err := s.settlementChecks(m, v, record); err != nil {
		return nil, err
	}
	write := newWrite()
	decision := proposalRecord{Kind: proposalSettle, Decision: proposalApproved, Workspace: m.workspace, Contract: m.id, Digest: pending.digest}
	err = s.contractWrite(m.workspace, m.id, write, contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, func() error {
		if s.faulty("contract-settle") {
			return contracts.ErrInvalid
		}
		_, err := s.lifecycles.Settle(m.workspace, m.id, record.Sequence, write, record.AsOf)
		return err
	})
	if err != nil {
		return nil, mapSettle(err)
	}
	fields := settleFields(record, pending.digest, pending.proposer)
	fields["state"], fields["write"], fields["sequence"] = proposalApproved, write, strconv.FormatUint(record.Sequence+1, 10)
	return fields, nil
}

func (s *Server) settleDefinitions() []commands.Definition {
	define := func(kind string, right gate.Action, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: contractCommand + kind, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: f, Refusals: refusals, Handler: settleCommand{s: s, kind: kind}}
	}
	contract := commands.Field{Name: "contract", Type: commands.ID, Required: true}
	digest := commands.Field{Name: "digest", Type: commands.Text, Required: true}
	return []commands.Definition{
		define(settlePropose, gate.OperateContractLifecycle, nil, commands.Field{Name: "as_of", Type: commands.Text, Required: true}),
		define(settleApprove, gate.ApproveContractChanges, []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}, contract, digest),
		define(settleWithdraw, gate.OperateContractLifecycle, nil, contract, digest),
	}
}

func (s *Server) settleBlocked(workspace, contract string, actions map[string]actionRow) {
	blocked := ""
	switch {
	case s.contracts.pending(workspace, contract, proposalSettle) != nil:
		blocked = settlePending
	case s.contracts.proposalRecords(workspace, contract)+2 > s.cfg.Access.ContractProposals:
		blocked = proposalLimited
	default:
		return
	}
	row := actions["contract.settle"]
	row.Allowed, row.Blocked = false, blocked
	actions["contract.settle"] = row
}

func settleApprovalReplays(record contracts.Record, settle contractSettleRecord) error {
	if record.Sequence != settle.Sequence+1 || record.Kind != contracts.WriteSettle || record.AsOf != settle.AsOf || len(record.Events) > 0 || len(record.Withdrawals) > 0 ||
		record.Policy != nil || record.Evidence.Kind != "" || record.Cancel != "" || record.Reopen != "" || record.Today.Valid() {
		return errors.New("a lifecycle write other than the proposed settlement")
	}
	return nil
}
