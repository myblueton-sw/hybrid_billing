package server

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencelink"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	preservationCommand  = "preservation."
	preservationBundle   = "bundle:"
	preservationArtifact = "artifact:"
	preservationHold     = "hold:"
	preservationGap      = "gap:"
	preservationProposal = "proposal:"
	preservationScope    = "evidence-scope"
	preservationGaps     = "evidence-gaps"
	preservationVersions = "evidence-versions"

	preserveHoldKind     = "place_hold"
	preserveReleaseKind  = "propose_release"
	preserveApproveKind  = "approve"
	preserveWithdrawKind = "withdraw"
	preserveExtendKind   = "extend"
	preserveShortenKind  = "propose_shorten"
	preservePurgeKind    = "purge"
	preserveDeleteKind   = "delete_artifact"
	preserveRestrictKind = "restrict"
	preserveGapKind      = "record_gap"
	preserveCloseKind    = "close_gap"
	preserveReplayKind   = "reproduce"

	proposeRelease = "release"
	proposePurge   = "purge"
	proposeDelete  = "delete"
	proposeShorten = "shorten"
	proposeClose   = "close_gap"

	reproductionsPerWorkspace    = 1
	reproductionsPerInstallation = 4

	preservationPending   = "pending"
	preservationApproved  = "approved"
	preservationWithdrawn = "withdrawn"
	preservationClosed    = "closed"
	preservationStale     = "stale"
	preservationProposed  = "proposed"

	preservationKept       = 1000
	preservationOpenPerWS  = 100
	preservationKind       = "evidence_preservation"
	preservationField      = "preserved_evidence"
	preservationMaxExtend  = 36500 * 24 * time.Hour
	preservationVerifiedBy = "the installation's boot workspace, the only tenant in which plugin workspaces are proposed and approved"
)

var preservationGapReasons = []string{string(evidence.CaptureFailed), string(evidence.EmergencyRevocation), string(evidence.ReceivedAfterEnd)}

type preservationProposalRecord struct {
	id        string
	workspace string
	kind      string
	subject   string
	reason    string
	proposer  string
	approver  string
	rationale string
	state     string
	preview   evidence.ShortenImpact
	artifact  string
	at        time.Time
}

type preservationBook struct {
	records map[string]*preservationProposalRecord
	order   []string
	counter uint64
	holds   map[string]uint64
	gaps    map[string]uint64
	running map[string]int
	busy    int
	mu      sync.Mutex
}

func newPreservationBook() *preservationBook {
	return &preservationBook{records: map[string]*preservationProposalRecord{}, holds: map[string]uint64{}, gaps: map[string]uint64{}, running: map[string]int{}}
}

func (b *preservationBook) enter(workspace string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running[workspace] >= reproductionsPerWorkspace || b.busy >= reproductionsPerInstallation {
		return false
	}
	b.running[workspace]++
	b.busy++
	return true
}

func (b *preservationBook) leave(workspace string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running[workspace]--
	if b.running[workspace] == 0 {
		delete(b.running, workspace)
	}
	b.busy--
}

func (b *preservationBook) open(workspace string) int {
	n := 0
	for _, id := range b.order {
		if r := b.records[id]; r.workspace == workspace && r.state == preservationPending {
			n++
		}
	}
	return n
}

func (b *preservationBook) add(r *preservationProposalRecord) bool {
	if b.open(r.workspace) >= preservationOpenPerWS {
		return false
	}
	b.counter++
	r.id = strconv.FormatUint(b.counter, 10)
	b.records[r.id] = r
	b.order = append(b.order, r.id)
	for len(b.order) > preservationKept {
		index := -1
		for at, id := range b.order {
			if b.records[id].state != preservationPending {
				index = at
				break
			}
		}
		if index < 0 {
			break
		}
		delete(b.records, b.order[index])
		b.order = append(b.order[:index:index], b.order[index+1:]...)
	}
	return true
}

func (b *preservationBook) pending(workspace, kind, subject string) *preservationProposalRecord {
	for _, id := range b.order {
		r := b.records[id]
		if r.state == preservationPending && r.workspace == workspace && r.kind == kind && r.subject == subject {
			return r
		}
	}
	return nil
}

func (b *preservationBook) of(workspace, target string) *preservationProposalRecord {
	id, ok := strings.CutPrefix(target, preservationProposal)
	r := b.records[id]
	if !ok || r == nil || r.workspace != workspace {
		return nil
	}
	return r
}

func (b *preservationBook) page(workspace string, after, limit int) ([]*preservationProposalRecord, int) {
	var mine []*preservationProposalRecord
	for _, id := range b.order {
		if r := b.records[id]; r.workspace == workspace {
			mine = append(mine, r)
		}
	}
	total := len(mine)
	if after > total {
		after = total
	}
	end := total
	if limit < end-after {
		end = after + limit
	}
	return mine[after:end], total
}

func mapPreservation(err error) error {
	var refusal evidence.Refusal
	var failure *commands.Failure
	switch {
	case err == nil:
		return nil
	case errors.As(err, &failure):
		return err
	case errors.As(err, &refusal) && refusal.Code == evidence.ImpactChanged:
		return refuse(commands.ApprovalStale)
	case errors.As(err, &refusal) && refusal.Code == evidence.SelfApproval:
		return refuse(commands.SelfApprovalDenied)
	case errors.Is(err, evidence.ErrRejected), errors.Is(err, evidence.ErrLimit), errors.Is(err, evidencestore.ErrLimit):
		return refuse(commands.PrerequisiteFailed)
	case errors.Is(err, evidence.ErrNotFound), errors.Is(err, evidence.ErrConflict):
		return refuse(commands.InvalidStage)
	case errors.Is(err, evidence.ErrInvalid):
		return refuse(commands.InvalidRequest)
	}
	return refuse(commands.DependencyUnavailable)
}

type preservationHandler struct {
	s    *Server
	kind string
}

func (s *Server) preservedBundle(workspace, target string) (evidence.BundleView, bool) {
	id, ok := strings.CutPrefix(target, preservationBundle)
	if !ok || !validRequestID(id) {
		return evidence.BundleView{}, false
	}
	v, err := s.preserve.registry.Bundle(workspace, id)
	return v, err == nil
}

func (s *Server) preservedArtifact(workspace, target string) (evidence.ArtifactView, bool) {
	id, ok := strings.CutPrefix(target, preservationArtifact)
	if !ok || !validRequestID(id) {
		return evidence.ArtifactView{}, false
	}
	v, err := s.preserve.registry.Artifact(workspace, id)
	return v, err == nil
}

func (s *Server) preservedHold(workspace, target string) (evidence.HoldView, bool) {
	id, ok := strings.CutPrefix(target, preservationHold)
	if !ok || !validRequestID(id) {
		return evidence.HoldView{}, false
	}
	v, err := s.preserve.registry.Hold(workspace, id)
	return v, err == nil
}

func (s *Server) preservedGap(workspace, target string) (evidence.GapRecord, bool) {
	id, ok := strings.CutPrefix(target, preservationGap)
	if !ok || !validRequestID(id) {
		return evidence.GapRecord{}, false
	}
	v, err := s.preserve.registry.Gap(workspace, id)
	return v, err == nil
}

func (h preservationHandler) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if s.preserve == nil {
		return commands.Target{}, commands.NotFound
	}
	found, author := false, ""
	switch h.kind {
	case preserveHoldKind:
		_, found = s.preservedBundle(workspace, target)
		found = found || target == preservationScope
	case preserveExtendKind, preserveShortenKind, preservePurgeKind, preserveReplayKind:
		_, found = s.preservedBundle(workspace, target)
	case preserveDeleteKind:
		_, found = s.preservedArtifact(workspace, target)
	case preserveReleaseKind:
		_, found = s.preservedHold(workspace, target)
	case preserveCloseKind:
		_, found = s.preservedGap(workspace, target)
	case preserveGapKind:
		found = target == preservationGaps
	case preserveRestrictKind:
		found = target == preservationVersions && workspace == s.bootWorkspace
	default:
		if r := s.preserve.book.of(workspace, target); r != nil {
			found, author = true, r.proposer
		}
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision(), AuthorID: author}, commands.Found
}

func (s *Server) preservationHoldCommand(ctx commands.Context) (integrationResult, error) {
	p := s.preserve
	customer, period := ctx.Fields["customer"], ctx.Fields["period"]
	spec := evidence.HoldSpec{WorkspaceID: ctx.Workspace, Reason: ctx.Fields["reason"], Placer: ctx.User}
	if v, ok := s.preservedBundle(ctx.Workspace, ctx.Target); ok {
		switch {
		case customer != "":
			return integrationResult{}, refuse(commands.InvalidRequest, "customer")
		case period != "":
			return integrationResult{}, refuse(commands.InvalidRequest, "period")
		case v.State != evidence.Confirmed:
			return integrationResult{}, refuse(commands.InvalidStage)
		}
		spec.Bundles = []string{v.Spec.ID}
	} else {
		switch {
		case !validRequestID(customer):
			return integrationResult{}, refuse(commands.InvalidRequest, "customer")
		case !validRequestID(period):
			return integrationResult{}, refuse(commands.InvalidRequest, "period")
		}
		spec.Scope = evidence.Scope{Customer: customer, Period: period}
	}
	p.book.holds[ctx.Workspace]++
	spec.ID = "ph-" + strconv.FormatUint(p.book.holds[ctx.Workspace], 10)
	holding, err := p.placeHold(spec)
	if err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	state := retentionHeld
	if holding.Exposed.Total > 0 {
		state = retentionPartlyHeld
	}
	return integrationResult{state: state, fields: map[string]string{"hold": spec.ID, "target": preservationHold + spec.ID, "exposed": strconv.Itoa(holding.Exposed.Total),
		"remote_only": strconv.Itoa(holding.RemoteOnly.Total), "copies": strconv.Itoa(len(holding.CopyNeeded))}}, nil
}

func (s *Server) preservationPropose(ctx commands.Context, r *preservationProposalRecord) (integrationResult, error) {
	book := s.preserve.book
	if book.pending(ctx.Workspace, r.kind, r.subject) != nil {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	r.workspace, r.proposer, r.rationale, r.state, r.at = ctx.Workspace, ctx.User, ctx.Rationale, preservationPending, s.clock()
	if !book.add(r) {
		return integrationResult{}, refuse(commands.PrerequisiteFailed)
	}
	s.log.Info("preservation_proposed", "proposal", r.id, "kind", r.kind, "subject", r.subject, "user", ctx.User)
	return integrationResult{state: preservationProposed, fields: map[string]string{"proposal": r.id, "target": preservationProposal + r.id, "kind": r.kind, "subject": r.subject}}, nil
}

func (s *Server) preservationRelease(ctx commands.Context) (integrationResult, error) {
	v, _ := s.preservedHold(ctx.Workspace, ctx.Target)
	if v.State != evidence.Active {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	return s.preservationPropose(ctx, &preservationProposalRecord{kind: proposeRelease, subject: v.Spec.ID, reason: ctx.Fields["reason"]})
}

func (s *Server) preservationPurge(ctx commands.Context) (integrationResult, error) {
	v, _ := s.preservedBundle(ctx.Workspace, ctx.Target)
	if v.State != evidence.Confirmed {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	seen, err := s.preserve.registry.Inspect(ctx.Workspace, v.Spec.ID)
	switch {
	case err != nil:
		return integrationResult{}, mapPreservation(err)
	case seen.Protected:
		return integrationResult{}, refuse(commands.PrerequisiteFailed)
	}
	return s.preservationPropose(ctx, &preservationProposalRecord{kind: proposePurge, subject: v.Spec.ID, reason: ctx.Fields["reason"]})
}

func (s *Server) preservationDelete(ctx commands.Context) (integrationResult, error) {
	v, _ := s.preservedArtifact(ctx.Workspace, ctx.Target)
	switch {
	case v.State != evidence.Registered:
		return integrationResult{}, refuse(commands.InvalidStage)
	case v.Bundles > 0:
		return integrationResult{}, refuse(commands.PrerequisiteFailed)
	}
	return s.preservationPropose(ctx, &preservationProposalRecord{kind: proposeDelete, subject: v.Spec.ID, reason: ctx.Fields["reason"]})
}

func (s *Server) preservationShorten(ctx commands.Context) (integrationResult, error) {
	v, _ := s.preservedBundle(ctx.Workspace, ctx.Target)
	preview, err := s.preserve.registry.ShortenPreview(ctx.Workspace, v.Spec.ID)
	if err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	seen, err := s.preserve.registry.Inspect(ctx.Workspace, v.Spec.ID)
	switch {
	case err != nil:
		return integrationResult{}, mapPreservation(err)
	case len(seen.Holds) > 0, seen.External != evidence.ExternalNone:
		return integrationResult{}, refuse(commands.PrerequisiteFailed)
	}
	result, err := s.preservationPropose(ctx, &preservationProposalRecord{kind: proposeShorten, subject: v.Spec.ID, preview: preview})
	if err == nil {
		result.fields["retained"], result.fields["until"], result.fields["items"] = stamp(preview.Retained), stamp(preview.Until), strconv.Itoa(preview.Items)
	}
	return result, err
}

func (p *preservation) shorten(workspace, id string, by evidence.Approval, preview evidence.ShortenImpact) error {
	p.holds.Lock()
	defer p.holds.Unlock()
	_, err := p.registry.Shorten(workspace, id, by, preview)
	return err
}

func (s *Server) preservationExecute(r *preservationProposalRecord, approver string) error {
	p := s.preserve
	switch r.kind {
	case proposeRelease:
		return p.registry.ReleaseHold(r.workspace, r.subject, evidence.ReleaseReason(r.reason))
	case proposePurge:
		return p.purge(r.workspace, r.subject, evidence.PurgeReason(r.reason))
	case proposeDelete:
		_, err := p.deleteArtifact(r.workspace, r.subject, evidence.DeleteReason(r.reason))
		return err
	case proposeClose:
		if err := s.gapCloser(r.workspace, r.subject, r.artifact); err != nil {
			return err
		}
		return p.registry.CloseGap(r.workspace, r.subject, r.artifact)
	}
	return p.shorten(r.workspace, r.subject, evidence.Approval{Proposer: r.proposer, Approver: approver}, r.preview)
}

func (s *Server) preservationApprove(ctx commands.Context) (integrationResult, error) {
	r := s.preserve.book.of(ctx.Workspace, ctx.Target)
	switch {
	case r.state != preservationPending:
		return integrationResult{}, refuse(commands.InvalidStage)
	case r.proposer == ctx.User:
		return integrationResult{}, refuse(commands.SelfApprovalDenied)
	}
	gone, err := s.starterCheck(r.proposer, gate.AdministerInstallation)
	if err != nil {
		return integrationResult{}, err
	}
	if gone {
		r.state = preservationClosed
		s.log.Info("preservation_closed", "proposal", r.id, "kind", r.kind, "reason", blockedLostRight, "user", ctx.User)
		return closedResult(ctx.Target), nil
	}
	if err := mapPreservation(s.preservationExecute(r, ctx.User)); err != nil {
		var failure *commands.Failure
		if errors.As(err, &failure) && failure.Code == commands.ApprovalStale {
			r.state = preservationStale
		}
		return integrationResult{}, err
	}
	r.state, r.approver = preservationApproved, ctx.User
	s.log.Info("preservation_approved", "proposal", r.id, "kind", r.kind, "subject", r.subject, "proposer", r.proposer, "user", ctx.User)
	return integrationResult{state: preservationApproved, fields: map[string]string{"proposal": r.id, "kind": r.kind, "subject": r.subject, "target": ctx.Target}}, nil
}

func (s *Server) preservationWithdraw(ctx commands.Context) (integrationResult, error) {
	r := s.preserve.book.of(ctx.Workspace, ctx.Target)
	if r.state != preservationPending || r.proposer != ctx.User {
		return integrationResult{}, refuse(commands.InvalidStage)
	}
	r.state = preservationWithdrawn
	return integrationResult{state: preservationWithdrawn, fields: map[string]string{"proposal": r.id, "target": ctx.Target}}, nil
}

func (s *Server) preservationExtend(ctx commands.Context) (integrationResult, error) {
	v, _ := s.preservedBundle(ctx.Workspace, ctx.Target)
	until, err := time.Parse(time.RFC3339Nano, ctx.Fields["until"])
	now := s.clock()
	if err != nil || !until.After(now) || until.After(now.Add(preservationMaxExtend)) {
		return integrationResult{}, refuse(commands.InvalidRequest, "until")
	}
	out, err := s.preserve.registry.Extend(ctx.Workspace, v.Spec.ID, until)
	if err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	return integrationResult{state: "extended", fields: map[string]string{"bundle": v.Spec.ID, "until": stamp(out.Until), "not_held": strconv.Itoa(out.NotHeld),
		"at_risk": strconv.Itoa(out.AtRisk), "target": ctx.Target}}, nil
}

func (s *Server) preservationRestrict(ctx commands.Context) (integrationResult, error) {
	kind, version, plugin, reason := evidence.Kind(ctx.Fields["kind"]), ctx.Fields["version"], ctx.Fields["plugin"], ctx.Fields["reason"]
	key := version
	switch {
	case kind == evidence.Module:
		made, err := evidencelink.ModuleVersion(plugin, version)
		if err != nil {
			return integrationResult{}, refuse(commands.InvalidRequest, "plugin")
		}
		key = made
	case plugin != "":
		return integrationResult{}, refuse(commands.InvalidRequest, "plugin")
	case !validRequestID(version):
		return integrationResult{}, refuse(commands.InvalidRequest, "version")
	}
	if err := s.preserve.registry.Restrict(kind, key, reason); err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	s.log.Info("preservation_restricted", "kind", string(kind), "version", key, "user", ctx.User)
	return integrationResult{state: "restricted", fields: map[string]string{"kind": string(kind), "version": key, "target": ctx.Target}}, nil
}

func (s *Server) preservationRecordGap(ctx commands.Context) (integrationResult, error) {
	owner := ctx.Fields["owner"]
	grantees, err := s.grantees(s.caller)
	if err != nil {
		return integrationResult{}, mapIdentity(err)
	}
	known := false
	for _, g := range grantees {
		known = known || g.UserID == owner
	}
	if !known {
		return integrationResult{}, refuse(commands.InvalidRequest, "owner")
	}
	p := s.preserve
	p.book.gaps[ctx.Workspace]++
	spec := evidence.GapSpec{WorkspaceID: ctx.Workspace, ID: "pg-" + strconv.FormatUint(p.book.gaps[ctx.Workspace], 10), Customer: ctx.Fields["customer"], Period: ctx.Fields["period"],
		Role: evidence.Kind(ctx.Fields["role"]), Reason: evidence.GapReason(ctx.Fields["reason"]), Owner: owner, Path: ctx.Fields["path"]}
	state, err := p.registry.RecordGap(spec)
	if err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	return integrationResult{state: string(state), fields: map[string]string{"gap": spec.ID, "target": preservationGap + spec.ID}}, nil
}

func (s *Server) gapCloser(workspace, gap, artifact string) error {
	reg := s.preserve.registry
	g, err := reg.Gap(workspace, gap)
	if err != nil {
		return err
	}
	if g.State != evidence.GapOpen {
		return evidence.ErrConflict
	}
	a, err := reg.Artifact(workspace, artifact)
	switch {
	case err != nil:
		return err
	case a.Spec.Kind != g.Spec.Role:
		return evidence.ErrRejected
	}
	for after := 0; ; after += preservationPage {
		ids, _, err := reg.BundleIDs(workspace, after, preservationPage)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			return evidence.ErrRejected
		}
		for _, id := range ids {
			b, err := reg.Bundle(workspace, id)
			if err != nil || b.State != evidence.Confirmed || b.Spec.Customer != g.Spec.Customer || b.Spec.Period != g.Spec.Period {
				continue
			}
			for at := 0; ; at += preservationPage {
				items, err := reg.Items(workspace, id, at, preservationPage)
				if err != nil || len(items) == 0 {
					break
				}
				for _, item := range items {
					if item.Artifact == artifact && item.Role == g.Spec.Role {
						return nil
					}
				}
			}
		}
	}
}

func (s *Server) preservationCloseGap(ctx commands.Context) (integrationResult, error) {
	v, _ := s.preservedGap(ctx.Workspace, ctx.Target)
	artifact := ctx.Fields["artifact"]
	if err := s.gapCloser(ctx.Workspace, v.Spec.ID, artifact); err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	if s.cfg.Access.EvidenceOpenGaps == string(evidence.RefuseGaps) {
		return s.preservationPropose(ctx, &preservationProposalRecord{kind: proposeClose, subject: v.Spec.ID, artifact: artifact})
	}
	if err := s.preserve.registry.CloseGap(ctx.Workspace, v.Spec.ID, artifact); err != nil {
		return integrationResult{}, mapPreservation(err)
	}
	return integrationResult{state: string(evidence.GapClosed), fields: map[string]string{"gap": v.Spec.ID, "artifact": artifact, "target": ctx.Target}}, nil
}

func (s *Server) verificationTenant(within string) string {
	if s.plugins == nil || !validRequestID(within) {
		return ""
	}
	view, err := s.plugins.Workspace(within)
	if err != nil || !view.Verification {
		return ""
	}
	return s.bootWorkspace
}

func (s *Server) preservationReproduce(ctx commands.Context) (map[string]string, error) {
	v, _ := s.preservedBundle(ctx.Workspace, ctx.Target)
	within := ctx.Fields["within"]
	if within != "" && s.verificationTenant(within) != ctx.Workspace {
		return nil, refuse(commands.InvalidRequest, "within")
	}
	if within != "" {
		d := s.gate.Decide(s.answer, ConsoleClient, gate.Request{Action: gate.AdministerModules, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: ctx.Workspace}})
		switch {
		case d.Code == gate.AuthorityUnavailable:
			return nil, refuse(commands.AuthorityUnavailable)
		case !d.Allowed:
			return nil, refuse(commands.PermissionDenied)
		}
	}
	if !s.preserve.book.enter(ctx.Workspace) {
		s.log.Info("preservation_reproduction_busy", "workspace", ctx.Workspace, "per_workspace", reproductionsPerWorkspace, "per_installation", reproductionsPerInstallation)
		return nil, refuse(commands.DependencyUnavailable)
	}
	defer s.preserve.book.leave(ctx.Workspace)
	out, err := s.preserve.reproducer.Reproduce(evidencelink.Replay{WorkspaceID: ctx.Workspace, Bundle: v.Spec.ID, Within: within})
	if err != nil {
		return nil, mapPreservation(err)
	}
	fields := map[string]string{"bundle": v.Spec.ID, "outcome": out.Outcome, "context": "operational"}
	if within != "" {
		fields["context"], fields["within"] = "verification", within
	}
	for name, value := range map[string]string{"reason": out.Reason, "step": out.Step, "artifact": out.Artifact, "want": out.Want, "got": out.Got} {
		if value != "" {
			fields[name] = value
		}
	}
	return fields, nil
}

func (h preservationHandler) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	switch {
	case len(ctx.Rationale) > maxRationale:
		return commands.Outcome{}, refuse(commands.InvalidRequest)
	case ctx.Client != ConsoleClient, s.answer.Kind() != identity.Human:
		return commands.Outcome{}, refuse(commands.PermissionDenied)
	case s.preserve == nil:
		return commands.Outcome{}, refuse(commands.DependencyUnavailable)
	}
	if h.kind == preserveReplayKind {
		fields, err := s.preservationReproduce(ctx)
		if err != nil {
			return commands.Outcome{}, err
		}
		return commands.Outcome{Fields: fields}, nil
	}
	run := map[string]func(commands.Context) (integrationResult, error){
		preserveHoldKind: s.preservationHoldCommand, preserveReleaseKind: s.preservationRelease, preserveApproveKind: s.preservationApprove,
		preserveWithdrawKind: s.preservationWithdraw, preserveExtendKind: s.preservationExtend, preserveShortenKind: s.preservationShorten,
		preservePurgeKind: s.preservationPurge, preserveDeleteKind: s.preservationDelete, preserveRestrictKind: s.preservationRestrict,
		preserveGapKind: s.preservationRecordGap, preserveCloseKind: s.preservationCloseGap,
	}[h.kind]
	result, err := run(ctx)
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: result.state, Fields: result.fields}, nil
}

func enumValues[T ~string](values ...T) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}
	return out
}

var preservationRights = map[string]gate.Action{
	preserveHoldKind: gate.AdministerInstallation, preserveReleaseKind: gate.AdministerInstallation, preserveApproveKind: gate.AdministerInstallation,
	preserveWithdrawKind: gate.AdministerInstallation, preserveExtendKind: gate.AdministerInstallation, preserveShortenKind: gate.AdministerInstallation,
	preservePurgeKind: gate.AdministerInstallation, preserveDeleteKind: gate.AdministerInstallation, preserveRestrictKind: gate.AdministerModules,
	preserveGapKind: gate.AdministerInstallation, preserveCloseKind: gate.AdministerInstallation, preserveReplayKind: gate.View,
}

func (s *Server) preservationDefinitions() []commands.Definition {
	define := func(kind string, refusals []commands.Code, f ...commands.Field) commands.Definition {
		permission := commands.Permission{Action: preservationRights[kind], Kind: gate.InstallationKind}
		if kind == preserveReplayKind {
			permission = commands.Permission{Action: gate.View, Kind: preservationKind, Fields: []string{preservationField}}
		}
		return commands.Definition{ID: preservationCommand + kind, Permission: permission, Author: kind == preserveWithdrawKind, Mutating: kind != preserveReplayKind, Rationale: true,
			Fields: f, Refusals: refusals, Handler: preservationHandler{s: s, kind: kind}}
	}
	text := func(name string, required bool) commands.Field {
		return commands.Field{Name: name, Type: commands.ID, Required: required}
	}
	enum := func(name string, values []string) commands.Field {
		return commands.Field{Name: name, Type: commands.Enum, Required: true, Values: values}
	}
	return []commands.Definition{
		define(preserveHoldKind, nil, text("reason", true), text("customer", false), text("period", false)),
		define(preserveReleaseKind, nil, enum("reason", enumValues(evidence.MatterClosed, evidence.PlacedInError, evidence.ReleasedBy))),
		define(preserveApproveKind, []commands.Code{commands.SelfApprovalDenied, commands.ApprovalStale}),
		define(preserveWithdrawKind, nil),
		define(preserveExtendKind, nil, commands.Field{Name: "until", Type: commands.Timestamp, Required: true}),
		define(preserveShortenKind, nil),
		define(preservePurgeKind, nil, enum("reason", enumValues(evidence.PurgeRetentionEnded, evidence.PurgedBy))),
		define(preserveDeleteKind, nil, enum("reason", enumValues(evidence.DeleteRetentionEnded, evidence.WrongRegistration, evidence.DeletedBy))),
		define(preserveRestrictKind, nil, enum("kind", enumValues(evidence.Engine, evidence.Module)), commands.Field{Name: "version", Type: commands.Text, Required: true},
			commands.Field{Name: "plugin", Type: commands.Text}, text("reason", true)),
		define(preserveGapKind, nil, text("customer", true), text("period", true), enum("role", enumValues(evidenceKinds...)), enum("reason", preservationGapReasons),
			text("owner", true), text("path", true)),
		define(preserveCloseKind, nil, text("artifact", true)),
		define(preserveReplayKind, nil, text("within", false)),
	}
}

func (s *Server) grantPreservation(user string, now time.Time) error {
	if s.faulty("preservation-grant") {
		return errPartial
	}
	validity := gate.Validity{NotBefore: now, NotAfter: now.Add(installationGrants)}
	steps := []func() error{}
	for _, right := range []gate.Action{gate.View, gate.Download} {
		terms := gate.Terms{Action: right, Kind: preservationKind, Fields: []string{preservationField}, Period: gate.AnyPeriod(),
			Scope: gate.Scope{WorkspaceID: s.Workspace(), Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}}
		steps = append(steps, func() error {
			if err := s.admin.AddGrant(gate.Grant{ID: "preservation-" + string(right) + "-console", ClientID: ConsoleClient, Terms: terms, Validity: validity}); !errors.Is(err, gate.ErrConflict) {
				return err
			}
			return nil
		}, func() error {
			return s.admin.AddGrant(gate.Grant{ID: "preservation-" + string(right) + "-" + user, SubjectID: user, Terms: terms, Validity: validity})
		})
	}
	return run(steps...)
}
