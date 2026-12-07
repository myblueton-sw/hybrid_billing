package server

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
)

const (
	intakeCommand        = "intake."
	intakeTarget         = "intake"
	intakeArtifactTarget = "intake-artifact:"
	intakeProposalTarget = "intake-proposal:"
	intakePending        = "pending"
	intakeApproved       = "approved"
	intakeStale          = "stale"
	intakeOpen           = 1000
	intakeVerifyAttempts = 5
	intakeKept           = 1000

	intakeUploadKind          = "source_upload"
	intakeReattachKind        = "source_reattach"
	intakeAbandonKind         = "source_abandon"
	intakeVerifyKind          = "extraction_verify"
	intakePublishKind         = "source_publish"
	intakeRetireProposeKind   = "source_retire_propose"
	intakeRetireApproveKind   = "source_retire_approve"
	intakeWithdrawProposeKind = "source_revision_withdraw_propose"
	intakeWithdrawApproveKind = "source_revision_withdraw_approve"
)

var intakeRights = map[string]gate.Action{
	intakeUploadKind: gate.ImportSources, intakeReattachKind: gate.ImportSources, intakeAbandonKind: gate.ImportSources,
	intakeVerifyKind: gate.VerifyExtractions, intakePublishKind: gate.PublishInputs,
	intakeRetireProposeKind: gate.RetireSources, intakeRetireApproveKind: gate.RetireSources,
	intakeWithdrawProposeKind: gate.RetireSources, intakeWithdrawApproveKind: gate.RetireSources,
}

var intakeTargets = map[string]string{
	intakeUploadKind: intakeTarget, intakePublishKind: intakeTarget, intakeWithdrawProposeKind: intakeTarget,
	intakeReattachKind: intakeArtifactTarget, intakeAbandonKind: intakeArtifactTarget, intakeVerifyKind: intakeArtifactTarget, intakeRetireProposeKind: intakeArtifactTarget,
	intakeRetireApproveKind: intakeProposalTarget, intakeWithdrawApproveKind: intakeProposalTarget,
}

type intakeProposal struct {
	id        string
	workspace string
	kind      string
	artifact  string
	reason    intake.RetireReason
	document  string
	revision  uint64
	proposer  string
	state     string
}

type intakeBook struct {
	records map[string]*intakeProposal
	counter uint64
}

func newIntakeBook() *intakeBook { return &intakeBook{records: map[string]*intakeProposal{}} }

func (b *intakeBook) order() []string {
	ids := make([]string, 0, len(b.records))
	for id := range b.records {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, _ := strconv.ParseUint(ids[i], 10, 64)
		right, _ := strconv.ParseUint(ids[j], 10, 64)
		return left < right
	})
	return ids
}

func (b *intakeBook) add(p *intakeProposal) bool {
	open := 0
	for _, held := range b.records {
		if held.state == intakePending {
			open++
		}
	}
	if open >= intakeOpen {
		return false
	}
	b.counter++
	p.id, p.state = strconv.FormatUint(b.counter, 10), intakePending
	b.records[p.id] = p
	for _, id := range b.order() {
		if len(b.records) <= intakeKept {
			break
		}
		if b.records[id].state != intakePending {
			delete(b.records, id)
		}
	}
	return true
}

func (s *Server) intakeProposalOf(workspace, target string) (*intakeProposal, bool) {
	id, ok := strings.CutPrefix(target, intakeProposalTarget)
	if !ok {
		return nil, false
	}
	p := s.intakeBook.records[id]
	return p, p != nil && p.workspace == workspace
}

type intakeHandler struct {
	s    *Server
	kind string
}

func (h intakeHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	found := false
	switch intakeTargets[h.kind] {
	case intakeTarget:
		found = target == intakeTarget
	case intakeProposalTarget:
		_, found = s.intakeProposalOf(workspace, target)
	case intakeArtifactTarget:
		if id, ok := strings.CutPrefix(target, intakeArtifactTarget); ok && s.chargeProducer != nil {
			_, err := s.chargeProducer.intake.Artifact(workspace, id)
			found = err == nil
		}
	}
	if !found || s.chargeProducer == nil {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func mapIntake(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, intake.ErrVerifier):
		return refuse(commands.SelfApprovalDenied)
	case errors.Is(err, intake.ErrEvidence):
		return refuse(commands.InvalidStage, "evidence_mismatch")
	case errors.Is(err, intake.ErrUnavailable):
		return refuse(commands.InvalidStage, "originals_unavailable")
	case errors.Is(err, intake.ErrWithdrawn):
		return refuse(commands.InvalidStage, "revision_withdrawn")
	case errors.Is(err, intake.ErrConflict):
		return refuse(commands.ApprovalStale, "manifest_changed")
	case errors.Is(err, intake.ErrInvalid):
		return refuse(commands.InvalidRequest)
	case errors.Is(err, intake.ErrNotFound), errors.Is(err, intake.ErrRejected), errors.Is(err, intake.ErrEvicted):
		return refuse(commands.InvalidStage)
	case errors.Is(err, intake.ErrLimit), errors.Is(err, errCandidateLimit):
		return refuse(commands.PrerequisiteFailed)
	}
	return refuse(commands.DependencyUnavailable)
}

func (h intakeHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	}
	var fields map[string]string
	var err error
	switch h.kind {
	case intakeUploadKind:
		fields, err = s.applyUpload(ctx)
	case intakeReattachKind:
		fields, err = s.applyReattach(ctx)
	case intakeAbandonKind:
		fields, err = s.abandonSource(ctx)
	case intakeVerifyKind:
		fields, err = s.verifyExtraction(ctx)
	case intakePublishKind:
		fields, err = s.publishSource(ctx)
	case intakeRetireProposeKind, intakeWithdrawProposeKind:
		fields, err = s.proposeIntake(ctx, h.kind)
	default:
		fields, err = s.approveIntake(ctx, h.kind)
	}
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: fields["state"], Fields: fields}, nil
}

func (s *Server) abandonSource(ctx commands.Context) (map[string]string, error) {
	id := strings.TrimPrefix(ctx.Target, intakeArtifactTarget)
	if err := s.chargeProducer.intake.Abandon(ctx.Workspace, id, intake.AbandonedBy); err != nil {
		return nil, mapIntake(err)
	}
	s.log.Info("intake_source_abandoned", "artifact", id, "user", ctx.User)
	return map[string]string{"state": string(intake.Abandoned), "artifact": id}, nil
}

func parseEntries(text string) (map[string][2]string, bool) {
	out := map[string][2]string{}
	if strings.TrimSpace(text) == "" {
		return out, true
	}
	for _, entry := range strings.Split(text, ";") {
		key, value, ok := strings.Cut(entry, "=")
		amount, currency, both := strings.Cut(value, ":")
		if _, twice := out[key]; !ok || !both || twice || key == "" {
			return nil, false
		}
		out[key] = [2]string{amount, currency}
	}
	return out, true
}

func (s *Server) connectionApprovers(workspace, connection string) ([]string, error) {
	if s.sourceTrust == nil || s.connectors == nil {
		return nil, refuse(commands.DependencyUnavailable)
	}
	people, err := s.sourceTrust.People(workspace, connection)
	if err != nil {
		return nil, refuse(commands.PrerequisiteFailed, "connection_people_unknown")
	}
	bindings, err := s.connectors.BindingsOfTrust(workspace, connection)
	if err != nil {
		return nil, refuse(commands.PrerequisiteFailed, "binding_people_unknown")
	}
	for _, held := range bindings {
		known, ok := s.bindingPeople[[2]string{workspace, held.Binding.Connection}]
		if !ok {
			return nil, refuse(commands.PrerequisiteFailed, "binding_people_unknown")
		}
		people = append(people, known[0], known[1])
	}
	if len(people) == 0 {
		return nil, refuse(commands.PrerequisiteFailed, "connection_people_unknown")
	}
	return people, nil
}

func (s *Server) verifyExtraction(ctx commands.Context) (map[string]string, error) {
	inputs := s.chargeProducer.intake
	id := strings.TrimPrefix(ctx.Target, intakeArtifactTarget)
	held, err := inputs.Artifact(ctx.Workspace, id)
	if err != nil {
		return nil, mapIntake(err)
	}
	if held.Spec.Role != intake.Derived {
		return nil, refuse(commands.InvalidStage)
	}
	original, err := inputs.Artifact(ctx.Workspace, held.Spec.Original)
	if err != nil {
		return nil, mapIntake(err)
	}
	attempt := [2]string{ctx.Workspace, id}
	if s.verifyFailures[attempt] >= intakeVerifyAttempts {
		return nil, refuse(commands.PrerequisiteFailed, "verification_attempts_exceeded")
	}
	entries, ok := parseEntries(ctx.Fields["entries"])
	if !ok {
		return nil, refuse(commands.InvalidRequest, "entries")
	}
	staged, err := inputs.Staged(ctx.Workspace, id)
	if err != nil {
		return nil, mapIntake(err)
	}
	records, err := inputs.StagedRecords(ctx.Workspace, id)
	if err != nil {
		return nil, mapIntake(err)
	}
	claim := intake.Claim{Digest: staged.Digest, Verifier: intake.Actor{ID: ctx.User, Kind: intake.Human}, Evidence: ctx.Fields["evidence"]}
	for _, record := range records {
		entered, found := entries[record.Key]
		if !found {
			continue
		}
		claim.Confirmed = append(claim.Confirmed, intake.Confirmation{Key: record.Key, Locator: record.Locator, Amount: entered[0], Currency: entered[1], Digest: record.Digest})
	}
	if len(entries) != len(claim.Confirmed) {
		s.verifyFailures[attempt]++
		return nil, refuse(commands.InvalidStage, "evidence_mismatch")
	}
	if original.Spec.Uploader.Kind == intake.Connection {
		if claim.Approvers, err = s.connectionApprovers(ctx.Workspace, original.Spec.Uploader.ID); err != nil {
			return nil, err
		}
	}
	if err := inputs.Verify(ctx.Workspace, id, claim); err != nil {
		if errors.Is(err, intake.ErrEvidence) {
			s.verifyFailures[attempt]++
		}
		return nil, mapIntake(err)
	}
	s.log.Info("intake_extraction_verified", "artifact", id, "records", len(claim.Confirmed), "user", ctx.User)
	return map[string]string{"state": "verified", "artifact": id, "records": strconv.Itoa(len(claim.Confirmed))}, nil
}

func (s *Server) subjectArtifacts(at intake.Subject) []intake.ArtifactView {
	var out []intake.ArtifactView
	for _, stored := range s.chargeProducer.intake.StoredArtifacts() {
		if stored.WorkspaceID != at.WorkspaceID {
			continue
		}
		view, err := s.chargeProducer.intake.Artifact(stored.WorkspaceID, stored.ID)
		if err == nil && view.Spec.Subject == at {
			out = append(out, view)
		}
	}
	return out
}

func (s *Server) publishSource(ctx commands.Context) (map[string]string, error) {
	at := intake.Subject{WorkspaceID: ctx.Workspace, Provider: ctx.Fields["provider"], Scope: ctx.Fields["scope"], Period: ctx.Fields["period"]}
	expected, err := strconv.ParseUint(ctx.Fields["expected"], 10, 64)
	if err != nil {
		return nil, refuse(commands.InvalidRequest, "expected")
	}
	for _, view := range s.subjectArtifacts(at) {
		if view.State == intake.Sealed && view.Spec.Uploader.ID == ctx.User {
			return nil, refuse(commands.SelfApprovalDenied)
		}
	}
	published, err := s.chargeProducer.intake.Publish(at, expected)
	if err != nil {
		if published.BlockerTotal > 0 {
			return nil, refuse(commands.InvalidStage, "blocked")
		}
		return nil, mapIntake(err)
	}
	s.log.Info("intake_manifest_published", "provider", at.Provider, "scope", at.Scope, "period", at.Period, "number", published.Number, "written", published.Written, "user", ctx.User)
	state := "unchanged"
	if published.Written {
		state = "published"
	}
	return map[string]string{"state": state, "manifest": strconv.FormatUint(published.Number, 10)}, nil
}

func (s *Server) proposeIntake(ctx commands.Context, kind string) (map[string]string, error) {
	p := &intakeProposal{workspace: ctx.Workspace, proposer: ctx.User}
	switch kind {
	case intakeRetireProposeKind:
		p.kind, p.artifact, p.reason = intakeRetireApproveKind, strings.TrimPrefix(ctx.Target, intakeArtifactTarget), intake.RetireReason(ctx.Fields["reason"])
		view, err := s.chargeProducer.intake.Artifact(ctx.Workspace, p.artifact)
		if err != nil {
			return nil, mapIntake(err)
		}
		if view.State != intake.Sealed {
			return nil, refuse(commands.InvalidStage)
		}
	default:
		revision, err := strconv.ParseUint(ctx.Fields["revision"], 10, 64)
		if err != nil || revision == 0 {
			return nil, refuse(commands.InvalidRequest, "revision")
		}
		p.kind, p.document, p.revision = intakeWithdrawApproveKind, ctx.Fields["document"], revision
		if _, highest, err := s.chargeProducer.intake.DocumentOf(ctx.Workspace, p.document); err != nil || revision > highest {
			return nil, refuse(commands.InvalidStage)
		}
	}
	if !s.intakeBook.add(p) {
		return nil, refuse(commands.PrerequisiteFailed)
	}
	s.log.Info("intake_proposal_opened", "proposal", p.id, "kind", p.kind, "user", ctx.User)
	return map[string]string{"state": intakePending, "proposal": p.id, "target": intakeProposalTarget + p.id}, nil
}

func (s *Server) approveIntake(ctx commands.Context, kind string) (map[string]string, error) {
	p, found := s.intakeProposalOf(ctx.Workspace, ctx.Target)
	switch {
	case !found || p.kind != kind:
		return nil, refuse(commands.InvalidStage)
	case p.state != intakePending:
		return nil, refuse(commands.ApprovalStale)
	case p.proposer == ctx.User:
		return nil, refuse(commands.SelfApprovalDenied)
	}
	gone, err := s.starterCheck(p.proposer, gate.RetireSources)
	if err != nil {
		return nil, err
	}
	if gone {
		p.state = intakeStale
		s.log.Info("intake_proposal_closed", "proposal", p.id, "reason", blockedLostRight, "proposer", p.proposer, "user", ctx.User)
		return nil, refuse(commands.ApprovalStale)
	}
	fields := map[string]string{"proposal": p.id}
	switch kind {
	case intakeRetireApproveKind:
		err = s.chargeProducer.intake.Retire(ctx.Workspace, p.artifact, p.reason)
		fields["artifact"] = p.artifact
	default:
		var withdrawn intake.Withdrawal
		withdrawn, err = s.chargeProducer.intake.WithdrawRevision(ctx.Workspace, p.document, p.revision)
		fields["document"], fields["highest"] = p.document, strconv.FormatUint(withdrawn.Highest, 10)
	}
	if err != nil {
		p.state = intakeStale
		return nil, mapIntake(err)
	}
	p.state, fields["state"] = intakeApproved, intakeApproved
	s.log.Info("intake_proposal_approved", "proposal", p.id, "kind", kind, "proposer", p.proposer, "user", ctx.User)
	return fields, nil
}

func (s *Server) intakeDefinitions() []commands.Definition {
	define := func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition {
		return commands.Definition{ID: intakeCommand + kind, Permission: commands.Permission{Action: intakeRights[kind], Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: f, Refusals: refusals, Handler: intakeHandler{s: s, kind: kind}}
	}
	id := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.ID, Required: required}
	}
	text := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.Text, Required: required}
	}
	integer := func(name string) commands.Field {
		return commands.Field{Name: name, Type: commands.Integer, Required: true}
	}
	approvals := []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}
	subject := []commands.Field{id("provider", true), id("scope", true), id("period", true)}
	upload := append(append([]commands.Field{id("upload", true)}, subject...), id("document", true), integer("revision"), text("sender", true), text("recipient", true),
		text("original_number", true), text("stated_totals", true), id("source_version", true), id("mapping_target", true), integer("mapping_revision"),
		id("cost_field", true), id("currency_field", true), id("key_field", false), id("collection", false))
	return []commands.Definition{
		define(intakeUploadKind, nil, upload...),
		define(intakeReattachKind, nil, id("upload", true)),
		define(intakeAbandonKind, nil),
		define(intakeVerifyKind, []commands.Code{commands.SelfApprovalDenied}, id("evidence", true), text("entries", true)),
		define(intakePublishKind, []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}, append(subject, integer("expected"))...),
		define(intakeRetireProposeKind, nil, commands.Field{Name: "reason", Type: commands.Enum, Required: true,
			Values: []string{string(intake.WrongSource), string(intake.Reissued), string(intake.VerificationWithdrawn), string(intake.RetiredBy)}}),
		define(intakeRetireApproveKind, approvals),
		define(intakeWithdrawProposeKind, nil, id("document", true), integer("revision")),
		define(intakeWithdrawApproveKind, approvals),
	}
}

var activationIntakeRights = []gate.Action{gate.ImportSources, gate.VerifyExtractions, gate.PublishInputs}

func (s *Server) grantIntake(user string, rights []gate.Action, now time.Time) error {
	if s.faulty("intake-grant") {
		return errPartial
	}
	scope := gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range rights {
		terms := gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "intake-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "intake-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}

func (s *Server) seedIntakeGrants(now time.Time) error {
	return run(func() error { return s.grantIntake(SampleAdmin, gate.IntakeRights(), now) }, func() error { return s.grantIntake(SampleAdmin2, gate.IntakeRights(), now) })
}
