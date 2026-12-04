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
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
)

const (
	proposalChange   = "change"
	proposalPolicy   = "policy"
	changePropose    = "change_propose"
	changeApprove    = "change_approve"
	changeWithdraw   = "change_withdraw"
	policyPropose    = "policy_propose"
	policyApprove    = "policy_approve"
	policyWithdraw   = "policy_withdraw"
	endOrExtend      = "end_or_extend_needed"
	withdrawUseVoid  = "use_void"
	notWithdrawable  = "not_withdrawable"
	changeCheckEvent = "ev-check"
)

type contractChangeRecord struct {
	Contract  string        `json:"contract"`
	Workspace string        `json:"workspace"`
	Sequence  uint64        `json:"sequence"`
	From      contracts.Day `json:"from"`
	Revision  uint64        `json:"revision,omitzero"`
	TermEnd   contracts.Day `json:"term_end,omitzero"`
}

func (r contractChangeRecord) event(id string) contracts.Event {
	if r.Revision == 0 {
		return contracts.Event{ID: id, Kind: contracts.Renew, From: r.From, TermEnd: r.TermEnd}
	}
	return contracts.Event{ID: id, Kind: contracts.Change, From: r.From, Revision: r.Revision, TermEnd: r.TermEnd}
}

func contractChangeDigest(change contractChangeRecord) string {
	encoded, _ := json.Marshal(struct {
		Kind   string               `json:"kind"`
		Change contractChangeRecord `json:"change"`
	}{proposalChange, change})
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

type amendCommand struct {
	s    *Server
	kind string
}

func (h amendCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case s.contractsUnavailable():
		return commands.Target{}, commands.Unavailable
	case workspace != s.bootWorkspace, s.contracts.get(workspace, target) == nil:
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func (h amendCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	contract := ctx.Fields["contract"]
	switch {
	case !contractRationale(ctx.Rationale):
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case contract != ctx.Target:
		return commands.Outcome{}, refuse(commands.InvalidRequest, "contract")
	}
	m := s.contracts.get(ctx.Workspace, contract)
	var fields map[string]string
	var err error
	switch h.kind {
	case changePropose:
		fields, err = s.proposeContractChange(ctx, m)
	case changeApprove:
		fields, err = s.approveContractChange(ctx, m)
	case policyPropose:
		fields, err = s.proposeContractPolicy(ctx, m)
	case policyApprove:
		fields, err = s.approveContractPolicy(ctx, m)
	case changeWithdraw:
		fields, err = s.withdrawProposal(ctx, proposalChange, contract)
	default:
		fields, err = s.withdrawProposal(ctx, proposalPolicy, contract)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	fields["contract"] = contract
	s.log.Info("contract_amend", "kind", h.kind, "contract", contract, "state", fields["state"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (s *Server) approvable(ctx commands.Context, kind, contract string) (*contractProposal, error) {
	pending := s.contracts.pending(ctx.Workspace, contract, kind)
	switch {
	case pending == nil:
		return nil, refuse(commands.InvalidStage)
	case pending.proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	case pending.digest != ctx.Fields["digest"]:
		return nil, refuse(commands.ApprovalStale)
	}
	return pending, nil
}

func (s *Server) closeIfLost(ctx commands.Context, pending *contractProposal) (map[string]string, bool, error) {
	if s.contractsEntitled(pending.proposer) {
		return nil, false, nil
	}
	decision := proposalRecord{Kind: pending.kind, Decision: proposalClosed, Workspace: pending.workspace, Contract: pending.contract, Digest: pending.digest,
		Reason: requesterLostRight}
	if err := s.contractAppend(contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, pending.workspace, pending.contract); err != nil {
		return nil, true, mapTermsAppend(err)
	}
	return map[string]string{"state": proposalClosed, "reason": requesterLostRight, "digest": pending.digest, "proposer": pending.proposer}, true, nil
}

func (s *Server) withdrawProposal(ctx commands.Context, kind, contract string) (map[string]string, error) {
	pending := s.contracts.pending(ctx.Workspace, contract, kind)
	switch {
	case pending == nil, pending.proposer != ctx.User:
		return nil, refuse(commands.InvalidStage)
	case pending.digest != ctx.Fields["digest"]:
		return nil, refuse(commands.RevisionConflict)
	}
	decision := proposalRecord{Kind: kind, Decision: proposalWithdrawn, Workspace: ctx.Workspace, Contract: contract, Digest: pending.digest}
	if err := s.contractAppend(contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, ctx.Workspace, contract); err != nil {
		return nil, mapTermsAppend(err)
	}
	return map[string]string{"state": proposalWithdrawn, "digest": pending.digest}, nil
}

func mapApproval(err error) error {
	if errors.Is(err, contracts.ErrConflict) {
		return refuse(commands.ApprovalStale)
	}
	return mapContract(err, commands.InvalidStage)
}

func statedChange(m *contractMeta, f map[string]string, today contracts.Day) (contractChangeRecord, string) {
	record := contractChangeRecord{Contract: m.id, Workspace: m.workspace}
	horizon := mustAdd(today, horizonDays)
	from, ok := parseContractDay(f["from"])
	if !ok || from.Before(today) || horizon.Before(from) {
		return record, "from"
	}
	record.From = from
	if raw := f["revision"]; raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || n == 0 {
			return record, "revision"
		}
		record.Revision = n
	}
	if raw := f["term_end"]; raw != "" {
		end, ok := parseContractDay(raw)
		if !ok || !from.Before(end) || horizon.Before(end) {
			return record, "term_end"
		}
		record.TermEnd = end
	}
	if record.Revision == 0 && !record.TermEnd.Valid() {
		return record, "revision"
	}
	return record, ""
}

func changeLowers(events []contracts.Event, record contractChangeRecord) bool {
	current, fixed := contracts.TermOn(events, record.From)
	return record.Revision == 0 && fixed && !current.Before(record.TermEnd)
}

func (s *Server) changeChecks(m *contractMeta, v contractView, record contractChangeRecord) error {
	after := append(append([]contracts.Event{}, v.events...), record.event(changeCheckEvent))
	switch {
	case len(v.events) == 0, v.settlement.State == contracts.Settled, !validAfter(after):
		return refuse(commands.InvalidStage)
	case record.Revision > s.revisionCount(m.workspace, m.id):
		return refuse(commands.PrerequisiteFailed)
	case !changeLowers(v.events, record) && bindingRule(s.orgs, m.workspace, m.id, m.profile, after) != "":
		return refuse(commands.PrerequisiteFailed)
	case roomOf(s.lifecycleLimits, v.records).full(false):
		return refuse(commands.PrerequisiteFailed)
	}
	return nil
}

func revisionAt(events []contracts.Event, day contracts.Day) uint64 {
	period, err := contracts.Between(day, mustAdd(day, 1))
	if err != nil {
		return 0
	}
	segments, err := contracts.Segments(events, period)
	if err != nil {
		return 0
	}
	return segments[0].Revision
}

func (s *Server) changeView(events []contracts.Event, record contractChangeRecord) termsChangeRow {
	previous := organizations.ContractRevision{}
	if number := revisionAt(events, record.From); number > 0 {
		previous, _ = s.orgs.ContractRevision(record.Workspace, record.Contract, number)
	}
	proposed := previous
	if record.Revision > 0 {
		proposed, _ = s.orgs.ContractRevision(record.Workspace, record.Contract, record.Revision)
		if proposed.Revision != record.Revision {
			proposed = organizations.ContractRevision{Revision: record.Revision}
		}
	}
	return eligibilityChange(proposed, previous)
}

func (s *Server) changeFields(events []contracts.Event, record contractChangeRecord, digest, proposer string) map[string]string {
	view := s.changeView(events, record)
	gained, lost := view.changes()
	revision := ""
	if record.Revision > 0 {
		revision = strconv.FormatUint(record.Revision, 10)
	}
	return map[string]string{"digest": digest, "proposer": proposer, "from": record.From.String(), "revision": revision, "term_end": record.TermEnd.String(),
		"event_kind": string(record.event("").Kind), "previous_revision": strconv.FormatUint(view.PreviousNumber, 10), "eligibility_gained": strconv.Itoa(gained),
		"eligibility_lost": strconv.Itoa(lost)}
}

func (s *Server) proposeContractChange(ctx commands.Context, m *contractMeta) (map[string]string, error) {
	today := contractToday(s.clock())
	record, bad := statedChange(m, ctx.Fields, today)
	if bad != "" {
		return nil, refuse(commands.InvalidRequest, bad)
	}
	if s.contracts.pending(m.workspace, m.id, proposalChange) != nil {
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.termsRoom(m.workspace, m.id); err != nil {
		return nil, err
	}
	v, err := s.contractRead(m.workspace, m.id, today)
	if err != nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	record.Sequence = v.seq
	if err := s.changeChecks(m, v, record); err != nil {
		return nil, err
	}
	digest := contractChangeDigest(record)
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &proposalRecord{Kind: proposalChange, Decision: proposalProposed, Workspace: m.workspace,
		Contract: m.id, Digest: digest, Change: &record}}
	if err := s.contractAppend(entry, m.workspace, m.id); err != nil {
		return nil, mapTermsAppend(err)
	}
	fields := s.changeFields(v.events, record, digest, ctx.User)
	fields["state"] = proposalProposed
	return fields, nil
}

func (s *Server) approveContractChange(ctx commands.Context, m *contractMeta) (map[string]string, error) {
	pending, err := s.approvable(ctx, proposalChange, m.id)
	if err != nil {
		return nil, err
	}
	if fields, closed, err := s.closeIfLost(ctx, pending); closed {
		return fields, err
	}
	record, today := pending.change, contractToday(s.clock())
	v, err := s.contractRead(m.workspace, m.id, today)
	switch {
	case err != nil:
		return nil, refuse(commands.DependencyUnavailable)
	case v.seq != record.Sequence:
		return nil, refuse(commands.ApprovalStale)
	case record.From.Before(today):
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.changeChecks(m, v, record); err != nil {
		return nil, err
	}
	fields := s.changeFields(v.events, record, pending.digest, pending.proposer)
	write, event := newWrite(), record.event(newEvent())
	decision := proposalRecord{Kind: proposalChange, Decision: proposalApproved, Workspace: m.workspace, Contract: m.id, Digest: pending.digest}
	err = s.contractWrite(m.workspace, m.id, write, contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, func() error {
		if s.faulty("contract-amend") {
			return contracts.ErrInvalid
		}
		_, err := s.lifecycles.Amend(m.workspace, m.id, record.Sequence, write, nil, []contracts.Event{event}, "", nil)
		return err
	})
	if err != nil {
		return nil, mapApproval(err)
	}
	fields["state"], fields["write"], fields["sequence"], fields["event"] = proposalApproved, write, strconv.FormatUint(record.Sequence+1, 10), event.ID
	return fields, nil
}

func (s *Server) amendDefinitions() []commands.Definition {
	define := func(kind string, right gate.Action, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: contractCommand + kind, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: f, Refusals: refusals, Handler: amendCommand{s: s, kind: kind}}
	}
	contract := commands.Field{Name: "contract", Type: commands.ID, Required: true}
	digest := commands.Field{Name: "digest", Type: commands.Text, Required: true}
	from := commands.Field{Name: "from", Type: commands.Text, Required: true}
	enum := func(name string, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: true, Values: values}
	}
	approval := []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}
	return []commands.Definition{
		define(changePropose, gate.OperateContractLifecycle, nil, contract, from, commands.Field{Name: "revision", Type: commands.Integer},
			commands.Field{Name: "term_end", Type: commands.Text}),
		define(changeApprove, gate.ApproveContractChanges, approval, contract, digest),
		define(changeWithdraw, gate.OperateContractLifecycle, nil, contract, digest),
		define(policyPropose, gate.OperateContractLifecycle, nil, contract, from, enum("day_basis", string(contracts.ActualDays)),
			enum("suspended", string(contracts.SkipSuspended), string(contracts.BillSuspended)), enum("remainder", string(contracts.CreditOnApproval), string(contracts.NoRefund)),
			commands.Field{Name: "grace_days", Type: commands.Integer, Required: true}, enum("billing_cycle", string(contracts.Monthly), string(contracts.Quarterly))),
		define(policyApprove, gate.ApproveContractChanges, approval, contract, digest),
		define(policyWithdraw, gate.OperateContractLifecycle, nil, contract, digest),
	}
}

func (s *Server) proposedAmendReplays(entry contractEntry, pending *contractProposal) error {
	p := entry.Proposal
	if pending != nil {
		return errors.New("a second pending proposal")
	}
	if p.contents() != 1 || len(entry.Revisions) > 0 || entry.Op != nil {
		return errors.New("a change or policy proposal without its content or with a revision or a lifecycle write")
	}
	var workspace, contract, digest string
	switch {
	case p.Kind == proposalChange && p.Change != nil:
		workspace, contract, digest = p.Change.Workspace, p.Change.Contract, contractChangeDigest(*p.Change)
	case p.Kind == proposalPolicy && p.Policy != nil:
		workspace, contract, digest = p.Policy.Workspace, p.Policy.Contract, contractPolicyDigest(*p.Policy)
	case p.Kind == proposalSettle && p.Settle != nil:
		workspace, contract, digest = p.Settle.Workspace, p.Settle.Contract, contractSettleDigest(*p.Settle)
	default:
		return errors.New("a proposal whose content is of another kind")
	}
	switch {
	case workspace != p.Workspace || contract != p.Contract:
		return errors.New("content of another contract")
	case digest != p.Digest:
		return errors.New("a digest that does not match the content")
	case s.contracts.get(p.Workspace, p.Contract) == nil:
		return errors.New("a proposal of a contract without a lifecycle")
	}
	return nil
}

func amendApprovalReplays(entry contractEntry, pending *contractProposal) error {
	op := entry.Op
	switch {
	case entry.Actor == pending.proposer:
		return errors.New("an approval by the proposer")
	case op == nil || entry.Contract != nil || len(entry.Revisions) > 0:
		return errors.New("an approval without its lifecycle write or with metadata or a revision")
	case op.Workspace != pending.workspace || op.Contract != pending.contract:
		return errors.New("an approval writing another contract")
	}
	record := op.Record
	if pending.kind == proposalSettle {
		return settleApprovalReplays(record, pending.settle)
	}
	if pending.kind == proposalChange {
		change := pending.change
		if record.Sequence != change.Sequence+1 || record.Kind != contracts.WriteBatch || len(record.Withdrawals) > 0 || record.Cancel != "" || record.Policy != nil ||
			len(record.Events) != 1 || record.Events[0] != change.event(record.Events[0].ID) {
			return errors.New("a lifecycle write other than the proposed change")
		}
		return nil
	}
	version := pending.policy
	if record.Sequence != version.Sequence+1 || record.Kind != contracts.WritePolicy || record.Policy == nil || *record.Policy != version.Policy {
		return errors.New("a lifecycle write other than the proposed policy")
	}
	return nil
}
