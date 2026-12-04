package server

import (
	"errors"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	startPropose    = "start_propose"
	startApprove    = "start_approve"
	startWithdraw   = "start_withdraw"
	maxContractName = 120
	untilEnded      = "until_ended"
	fixedTerm       = "fixed_term"
)

type startRecord struct {
	Contract     string           `json:"contract"`
	Workspace    string           `json:"workspace"`
	Name         string           `json:"name"`
	Profile      string           `json:"profile"`
	Revision     uint64           `json:"revision"`
	From         contracts.Day    `json:"from"`
	Continuation string           `json:"continuation"`
	TermEnd      contracts.Day    `json:"term_end,omitzero"`
	Policy       contracts.Policy `json:"policy"`
}

func (r startRecord) event(id string) contracts.Event {
	return contracts.Event{ID: id, Kind: contracts.Start, From: r.From, Revision: r.Revision, TermEnd: r.TermEnd}
}

func contractText(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

func contractRationale(text string) bool {
	return len(text) <= maxRationale && contractText(text)
}

type startCommand struct {
	s    *Server
	kind string
}

func (h startCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	switch {
	case s.contractsUnavailable():
		return commands.Target{}, commands.Unavailable
	case workspace != s.bootWorkspace, target != contractsTarget:
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func (h startCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	contract := ctx.Fields["contract"]
	switch {
	case !contractRationale(ctx.Rationale):
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case contract == contractsTarget:
		return commands.Outcome{}, refuse(commands.InvalidRequest, "contract")
	}
	var fields map[string]string
	var err error
	switch h.kind {
	case startPropose:
		fields, err = s.proposeStart(ctx, contract)
	case startApprove:
		fields, err = s.approveStart(ctx, contract)
	default:
		fields, err = s.withdrawStart(ctx, contract)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	fields["contract"] = contract
	s.log.Info("contract_start", "kind", h.kind, "contract", contract, "state", fields["state"], "user", ctx.User)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func statedPolicy(f map[string]string) (contracts.Policy, string) {
	policy := *defaultContractPolicy()
	if v := f["day_basis"]; v != "" {
		policy.Days = contracts.DayBasis(v)
	}
	if v := f["suspended"]; v != "" {
		policy.Suspended = contracts.SuspendedRule(v)
	}
	if v := f["remainder"]; v != "" {
		policy.Remainder = contracts.Remainder(v)
	}
	if v := f["billing_cycle"]; v != "" {
		policy.Cycle = contracts.Cycle(v)
	}
	if v := f["grace_days"]; v != "" {
		days, err := strconv.Atoi(v)
		if err != nil || days < 0 || days > contracts.MaxGraceDays {
			return policy, "grace_days"
		}
		policy.GraceDays = days
	}
	return policy, ""
}

func (s *Server) statedStart(workspace, contract string, f map[string]string, today contracts.Day) (startRecord, string) {
	record := startRecord{Contract: contract, Workspace: workspace, Name: f["name"], Profile: f["profile"], Revision: s.revisionCount(workspace, contract),
		Continuation: f["continuation"]}
	if record.Name == "" || len(record.Name) > maxContractName || !contractText(record.Name) {
		return record, "name"
	}
	horizon := mustAdd(today, horizonDays)
	from, ok := parseContractDay(f["from"])
	if !ok || from.Before(today) || horizon.Before(from) {
		return record, "from"
	}
	record.From = from
	switch {
	case record.Continuation == untilEnded && f["term_end"] != "":
		return record, "term_end"
	case record.Continuation == fixedTerm:
		end, ok := parseContractDay(f["term_end"])
		if !ok || !from.Before(end) || horizon.Before(end) {
			return record, "term_end"
		}
		record.TermEnd = end
	}
	policy, bad := statedPolicy(f)
	record.Policy = policy
	return record, bad
}

func (s *Server) contractHeld(workspace, contract string) bool {
	if s.contracts.get(workspace, contract) != nil {
		return true
	}
	_, err := s.lifecycles.Sequence(workspace, contract)
	return !errors.Is(err, contracts.ErrNotFound)
}

func (s *Server) startChecks(record startRecord) error {
	if record.Revision == 0 {
		return refuse(commands.PrerequisiteFailed)
	}
	if rule := bindingRule(s.orgs, record.Workspace, record.Contract, record.Profile, []contracts.Event{record.event("ev-check")}); rule != "" {
		return refuse(commands.PrerequisiteFailed)
	}
	return nil
}

func (s *Server) startFields(record startRecord, digest, proposer string) map[string]string {
	gained, lost := s.startChange(record).changes()
	return map[string]string{"digest": digest, "proposer": proposer, "revision": strconv.FormatUint(record.Revision, 10), "from": record.From.String(),
		"term_end": record.TermEnd.String(), "eligibility_gained": strconv.Itoa(gained), "eligibility_lost": strconv.Itoa(lost)}
}

func (s *Server) proposeStart(ctx commands.Context, contract string) (map[string]string, error) {
	record, bad := s.statedStart(ctx.Workspace, contract, ctx.Fields, contractToday(s.clock()))
	if bad != "" {
		return nil, refuse(commands.InvalidRequest, bad)
	}
	if s.contractHeld(ctx.Workspace, contract) || s.contracts.pending(ctx.Workspace, contract, proposalStart) != nil {
		return nil, refuse(commands.RevisionConflict)
	}
	if err := s.termsRoom(ctx.Workspace, contract); err != nil {
		return nil, err
	}
	if err := s.startChecks(record); err != nil {
		return nil, err
	}
	digest := startDigest(record)
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &proposalRecord{Kind: proposalStart, Decision: proposalProposed, Workspace: ctx.Workspace,
		Contract: contract, Digest: digest, Start: &record}}
	if err := s.contractAppend(entry, ctx.Workspace, contract); err != nil {
		return nil, mapTermsAppend(err)
	}
	fields := s.startFields(record, digest, ctx.User)
	fields["state"] = proposalProposed
	return fields, nil
}

func (s *Server) approveStart(ctx commands.Context, contract string) (map[string]string, error) {
	pending := s.contracts.pending(ctx.Workspace, contract, proposalStart)
	switch {
	case pending == nil:
		return nil, refuse(commands.InvalidStage)
	case pending.proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	case pending.digest != ctx.Fields["digest"]:
		return nil, refuse(commands.ApprovalStale)
	}
	record := pending.start
	decision := proposalRecord{Kind: proposalStart, Decision: proposalApproved, Workspace: ctx.Workspace, Contract: contract, Digest: pending.digest}
	fields := s.startFields(record, pending.digest, pending.proposer)
	if !s.contractsEntitled(pending.proposer) {
		decision.Decision, decision.Reason = proposalClosed, requesterLostRight
		if err := s.contractAppend(contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, ctx.Workspace, contract); err != nil {
			return nil, mapTermsAppend(err)
		}
		fields["state"], fields["reason"] = proposalClosed, requesterLostRight
		return fields, nil
	}
	switch {
	case s.contractHeld(ctx.Workspace, contract), record.Revision != s.revisionCount(ctx.Workspace, contract):
		return nil, refuse(commands.ApprovalStale)
	case record.From.Before(contractToday(s.clock())):
		return nil, refuse(commands.InvalidStage)
	}
	if err := s.startChecks(record); err != nil {
		return nil, err
	}
	write, event := newWrite(), record.event(newEvent())
	entry := contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Contract: &contractRecord{Name: record.Name, Profile: record.Profile}, Proposal: &decision}
	policy := record.Policy
	err := s.contractWrite(ctx.Workspace, contract, write, entry, func() error {
		if s.faulty("contract-amend") {
			return contracts.ErrInvalid
		}
		_, err := s.lifecycles.Amend(ctx.Workspace, contract, 0, write, nil, []contracts.Event{event}, "", &policy)
		return err
	})
	if err != nil {
		return nil, mapContract(err, commands.InvalidStage)
	}
	s.contracts.get(ctx.Workspace, contract).cycle = string(policy.Cycle)
	fields["state"], fields["write"], fields["sequence"], fields["event"] = proposalApproved, write, "1", event.ID
	return fields, nil
}

func (s *Server) withdrawStart(ctx commands.Context, contract string) (map[string]string, error) {
	pending := s.contracts.pending(ctx.Workspace, contract, proposalStart)
	switch {
	case pending == nil, pending.proposer != ctx.User:
		return nil, refuse(commands.InvalidStage)
	case pending.digest != ctx.Fields["digest"]:
		return nil, refuse(commands.RevisionConflict)
	}
	decision := proposalRecord{Kind: proposalStart, Decision: proposalWithdrawn, Workspace: ctx.Workspace, Contract: contract, Digest: pending.digest}
	if err := s.contractAppend(contractEntry{Actor: ctx.User, Reason: ctx.Rationale, Proposal: &decision}, ctx.Workspace, contract); err != nil {
		return nil, mapTermsAppend(err)
	}
	return map[string]string{"state": proposalWithdrawn, "digest": pending.digest}, nil
}

func (s *Server) proposedStartReplays(entry contractEntry, pending *contractProposal) error {
	p := entry.Proposal
	switch {
	case pending != nil:
		return errors.New("a second pending proposal")
	case p.Start == nil || p.contents() != 1 || len(entry.Revisions) > 0 || entry.Op != nil:
		return errors.New("a start proposal without its content or with a revision or a lifecycle write")
	case p.Start.Workspace != p.Workspace || p.Start.Contract != p.Contract:
		return errors.New("a start of another contract")
	case startDigest(*p.Start) != p.Digest:
		return errors.New("a digest that does not match the start")
	case s.contracts.get(p.Workspace, p.Contract) != nil:
		return errors.New("a start proposal of a held contract")
	case p.Start.Revision == 0 || p.Start.Revision != s.revisionCount(p.Workspace, p.Contract):
		return errors.New("a start bound to a revision that is not the latest")
	}
	return nil
}

func startApprovalReplays(entry contractEntry, pending *contractProposal) error {
	op, start := entry.Op, pending.start
	switch {
	case entry.Actor == pending.proposer:
		return errors.New("an approval by the proposer")
	case op == nil || entry.Contract == nil || len(entry.Revisions) > 0:
		return errors.New("a start approval without its lifecycle write and metadata")
	case entry.Contract.Name != start.Name || entry.Contract.Profile != start.Profile:
		return errors.New("metadata other than proposed")
	}
	record := op.Record
	if op.Workspace != start.Workspace || op.Contract != start.Contract || record.Sequence != 1 || record.Kind != contracts.WriteBatch || len(record.Withdrawals) > 0 ||
		record.Cancel != "" || len(record.Events) != 1 || record.Events[0] != start.event(record.Events[0].ID) || record.Policy == nil || *record.Policy != start.Policy {
		return errors.New("a lifecycle write other than the proposed start")
	}
	return nil
}

func (s *Server) startDefinitions() []commands.Definition {
	define := func(kind string, right gate.Action, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: contractCommand + kind, Permission: commands.Permission{Action: right, Kind: gate.InstallationKind}, Mutating: true, Rationale: true,
			Fields: f, Refusals: refusals, Handler: startCommand{s: s, kind: kind}}
	}
	contract := commands.Field{Name: "contract", Type: commands.ID, Required: true}
	digest := commands.Field{Name: "digest", Type: commands.Text, Required: true}
	enum := func(name string, required bool, values ...string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: required, Values: values}
	}
	return []commands.Definition{
		define(startPropose, gate.OperateContractLifecycle, nil, contract, commands.Field{Name: "name", Type: commands.Text, Required: true},
			commands.Field{Name: "profile", Type: commands.ID, Required: true}, commands.Field{Name: "from", Type: commands.Text, Required: true},
			enum("continuation", true, untilEnded, fixedTerm), commands.Field{Name: "term_end", Type: commands.Text},
			enum("day_basis", false, string(contracts.ActualDays)), enum("suspended", false, string(contracts.SkipSuspended), string(contracts.BillSuspended)),
			enum("remainder", false, string(contracts.CreditOnApproval), string(contracts.NoRefund)), commands.Field{Name: "grace_days", Type: commands.Integer},
			enum("billing_cycle", false, string(contracts.Monthly), string(contracts.Quarterly))),
		define(startApprove, gate.ApproveContractChanges, []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}, contract, digest),
		define(startWithdraw, gate.OperateContractLifecycle, nil, contract, digest),
	}
}
