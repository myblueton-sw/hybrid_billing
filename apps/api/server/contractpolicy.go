package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
)

type contractPolicyRecord struct {
	Contract  string           `json:"contract"`
	Workspace string           `json:"workspace"`
	Sequence  uint64           `json:"sequence"`
	Policy    contracts.Policy `json:"policy"`
}

func contractPolicyDigest(version contractPolicyRecord) string {
	encoded, _ := json.Marshal(struct {
		Kind   string               `json:"kind"`
		Policy contractPolicyRecord `json:"policy"`
	}{proposalPolicy, version})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func statedVersion(f map[string]string, today contracts.Day) (contracts.Policy, string) {
	from, ok := parseContractDay(f["from"])
	if !ok || !today.Before(from) || mustAdd(today, horizonDays).Before(from) {
		return contracts.Policy{}, "from"
	}
	policy, bad := statedPolicy(f)
	if bad != "" {
		return policy, bad
	}
	policy.From = from
	if !from.PeriodStart(policy.Cycle) {
		return policy, "from"
	}
	return policy, ""
}

func (s *Server) lastCaptured(workspace, contract string) (contracts.Day, error) {
	last := contracts.Day{}
	p := s.chargeProducer
	if p == nil {
		return last, nil
	}
	for key := range p.captureBindings {
		if key[0] != workspace {
			continue
		}
		owned, err := p.captureBinding(workspace, key[1])
		if err != nil {
			return last, err
		}
		if owned.Binding.Contract != contract {
			continue
		}
		day, ok := parseContractDay(owned.Binding.To)
		if !ok {
			return last, errCandidateInvalid
		}
		if last.Before(day) {
			last = day
		}
	}
	return last, nil
}

func (s *Server) policyChecks(m *contractMeta, v contractView, policy contracts.Policy) error {
	if len(v.events) == 0 || v.settlement.State == contracts.Settled {
		return refuse(commands.InvalidStage)
	}
	if day, ended := endDay(v.events); ended && !policy.From.Before(day) {
		return refuse(commands.InvalidStage)
	}
	current, held := contracts.PolicyOn(v.policies, policy.From)
	if !held {
		return refuse(commands.InvalidStage)
	}
	if !policy.From.PeriodStart(current.Cycle) {
		return refuse(commands.InvalidRequest, "from")
	}
	last, err := s.lastCaptured(m.workspace, m.id)
	switch {
	case err != nil || s.faulty("contract-captured"):
		return refuse(commands.DependencyUnavailable)
	case last.Valid() && !last.Before(policy.From):
		return refuse(commands.InvalidStage)
	case !s.bindingOf(m, v.events).bound(), roomOf(s.lifecycleLimits, v.records).full(false):
		return refuse(commands.PrerequisiteFailed)
	}
	return nil
}

func policyFields(version contractPolicyRecord, digest, proposer string) map[string]string {
	p := version.Policy
	return map[string]string{"digest": digest, "proposer": proposer, "from": p.From.String(), "day_basis": string(p.Days), "suspended": string(p.Suspended),
		"remainder": string(p.Remainder), "grace_days": strconv.Itoa(p.GraceDays), "billing_cycle": string(p.Cycle)}
}

func (s *Server) proposeContractPolicy(ctx commands.Context, m *contractMeta) (map[string]string, error) {
	today := contractToday(s.clock())
	policy, bad := statedVersion(ctx.Fields, today)
	if bad != "" {
		return nil, refuse(commands.InvalidRequest, bad)
	}
	if s.contracts.pending(m.workspace, m.id, proposalPolicy) != nil {
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.termsRoom(m.workspace, m.id); err != nil {
		return nil, err
	}
	v, err := s.contractRead(m.workspace, m.id, today)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	if err := s.policyChecks(m, v, policy); err != nil {
		return nil, err
	}
	version := contractPolicyRecord{Contract: m.id, Workspace: m.workspace, Sequence: v.seq, Policy: policy}
	digest := contractPolicyDigest(version)
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &proposalRecord{Kind: proposalPolicy, Decision: proposalProposed, Workspace: m.workspace,
		Contract: m.id, Digest: digest, Policy: &version}}
	if err := s.contractAppend(entry, m.workspace, m.id); err != nil {
		return nil, mapTermsAppend(err)
	}
	fields := policyFields(version, digest, ctx.User)
	fields["state"] = proposalProposed
	return fields, nil
}

func (s *Server) approveContractPolicy(ctx commands.Context, m *contractMeta) (map[string]string, error) {
	pending, err := s.approvable(ctx, proposalPolicy, m.id)
	if err != nil {
		return nil, err
	}
	if fields, closed, err := s.closeIfLost(ctx, pending); closed {
		return fields, err
	}
	version, today := pending.policy, contractToday(s.clock())
	v, err := s.contractRead(m.workspace, m.id, today)
	switch {
	case err != nil:
		return nil, refuse(commands.DependencyUnavailable)
	case v.seq != version.Sequence:
		return nil, refuse(commands.ApprovalStale)
	case !today.Before(version.Policy.From):
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.policyChecks(m, v, version.Policy); err != nil {
		return nil, err
	}
	write := newWrite()
	decision := proposalRecord{Kind: proposalPolicy, Decision: proposalApproved, Workspace: m.workspace, Contract: m.id, Digest: pending.digest}
	err = s.contractWrite(m.workspace, m.id, write, contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, func() error {
		if s.faulty("contract-policy") {
			return contracts.ErrInvalid
		}
		_, err := s.lifecycles.SetPolicy(m.workspace, m.id, version.Sequence, write, version.Policy, today)
		return err
	})
	if err != nil {
		return nil, mapApproval(err)
	}
	fields := policyFields(version, pending.digest, pending.proposer)
	fields["state"], fields["write"], fields["sequence"] = proposalApproved, write, strconv.FormatUint(version.Sequence+1, 10)
	return fields, nil
}
