package server

import (
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/accesshistory"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
)

const (
	bundleGrantKind  = "grant"
	bundleRevokeKind = "revoke"
	bundleRenewKind  = "renew"
)

type bundleCommand struct {
	s    *Server
	kind string
}

func (h bundleCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	found := target == bundlesTarget
	if h.kind != bundleGrantKind {
		_, found = s.bundles.get(target)
	}
	if !found || workspace != s.bootWorkspace {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func (h bundleCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if len(ctx.Rationale) > maxRationale {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest)
	}
	if err := s.humanActor(ctx.User); err != nil {
		return commands.Outcome{}, err
	}
	members, err := s.roster(s.caller)
	if err != nil {
		return commands.Outcome{}, mapIdentity(err)
	}
	now := s.clock()
	switch h.kind {
	case bundleGrantKind:
		return h.grant(ctx, members, now)
	case bundleRenewKind:
		return h.renew(ctx, members, now)
	}
	return h.revoke(ctx, members, now)
}

func (h bundleCommand) days(ctx commands.Context) (int, error) {
	days, ok := minutes(ctx.Fields["days"], 1, bundleMaxDays)
	if !ok {
		return 0, commands.Fail(commands.InvalidRequest, "days")
	}
	return days, nil
}

func (h bundleCommand) issued(issue *bundleIssue, durable, state string, extra map[string]string) commands.Outcome {
	fields := map[string]string{"issue": issue.ID, "bundle": issue.Bundle, "member": issue.Recipient, "not_after": stamp(issue.NotAfter), "durable": durable}
	for k, v := range extra {
		fields[k] = v
	}
	return commands.Outcome{ResultRevision: h.s.Next(), BusinessState: state, Fields: fields}
}

func (h bundleCommand) grant(ctx commands.Context, members map[string]identity.MemberInfo, now time.Time) (commands.Outcome, error) {
	s := h.s
	bundle, recipient := ctx.Fields["bundle"], ctx.Fields["member"]
	if s.bundleTerms(bundle) == nil {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest, "bundle")
	}
	if err := s.bundleRecipient(members, recipient); err != nil {
		return commands.Outcome{}, err
	}
	days, err := h.days(ctx)
	if err != nil {
		return commands.Outcome{}, err
	}
	switch {
	case bundle == decisionledger.BundleAdministration && recipient == ctx.User:
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	case !s.holdsBundle(ctx.User, bundle, now):
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	case s.bundles.open(recipient, bundle, now):
		return commands.Outcome{}, commands.Fail(commands.InvalidStage)
	case s.ledgerBlocksIncrease():
		return commands.Outcome{}, commands.Fail(commands.DependencyUnavailable)
	}
	issue, durable, err := s.issueBundle(issueRequest{bundle: bundle, recipient: recipient, granter: ctx.User, origin: decisionledger.BundleOriginGrant,
		reason: ctx.Rationale, now: now, until: now.Add(time.Duration(days) * 24 * time.Hour)})
	if err != nil {
		return commands.Outcome{}, err
	}
	s.recordAccessChange(recipient, accesshistory.ReasonBundleIssued)
	return h.issued(issue, durable, "granted", nil), nil
}

func (h bundleCommand) current(ctx commands.Context, now time.Time) (*bundleIssue, error) {
	issue, ok := h.s.bundles.get(ctx.Target)
	if !ok {
		return nil, commands.Fail(commands.InvalidStage)
	}
	switch issue.state(now) {
	case issueActive, issueExpired:
		return issue, nil
	case issuePartial:
		if h.kind == bundleRevokeKind {
			return issue, nil
		}
	}
	return nil, commands.Fail(commands.InvalidStage)
}

func (h bundleCommand) renew(ctx commands.Context, members map[string]identity.MemberInfo, now time.Time) (commands.Outcome, error) {
	s := h.s
	old, err := h.current(ctx, now)
	if err != nil {
		return commands.Outcome{}, err
	}
	if err := s.bundleRecipient(members, old.Recipient); err != nil {
		return commands.Outcome{}, err
	}
	days, err := h.days(ctx)
	if err != nil {
		return commands.Outcome{}, err
	}
	switch {
	case !s.holdsBundle(ctx.User, old.Bundle, now):
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	case s.ledgerBlocksIncrease():
		return commands.Outcome{}, commands.Fail(commands.DependencyUnavailable)
	}
	issue, durable, err := s.issueBundle(issueRequest{bundle: old.Bundle, recipient: old.Recipient, granter: ctx.User, origin: decisionledger.BundleOriginRenewal,
		renews: old.ID, reason: ctx.Rationale, now: now, until: now.Add(time.Duration(days) * 24 * time.Hour)})
	if err != nil {
		return commands.Outcome{}, err
	}
	old.RenewedBy = issue.ID
	ledger, end := s.endIssue(old, ctx.User)
	if end != nil {
		ledger = "failed"
	}
	s.recordAccessChange(old.Recipient, accesshistory.ReasonBundleRenewed)
	return h.issued(issue, durable, "renewed", map[string]string{"renews": old.ID, "renewed_state": old.State, "revocation_ledger": ledger}), nil
}

func (h bundleCommand) revoke(ctx commands.Context, members map[string]identity.MemberInfo, now time.Time) (commands.Outcome, error) {
	s := h.s
	issue, err := h.current(ctx, now)
	if err != nil {
		return commands.Outcome{}, err
	}
	if issue.Recipient == ctx.User {
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	}
	if issue.Bundle == decisionledger.BundleAdministration && !s.holdsElsewhere(issue, now) && s.strandsAnchors(members, map[string]bool{issue.Recipient: true}, now) {
		return commands.Outcome{}, commands.Fail(commands.PrerequisiteFailed)
	}
	ledger, err := s.endIssue(issue, ctx.User)
	if err != nil {
		return commands.Outcome{}, mapChange(err)
	}
	s.recordAccessChange(issue.Recipient, accesshistory.ReasonBundleRevoked)
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: issue.State, Fields: map[string]string{"issue": issue.ID, "bundle": issue.Bundle,
		"member": issue.Recipient, "ledger": ledger}}, nil
}

func (s *Server) holdsElsewhere(issue *bundleIssue, now time.Time) bool {
	mine := map[string]bool{}
	for _, id := range issue.Grants {
		mine[id] = true
	}
	for _, g := range s.admin.Grants() {
		if !mine[g.ID] && g.SubjectID == issue.Recipient && !g.Closed && g.Terms.Action == gate.AdministerInstallation && g.Terms.Scope.WorkspaceID == s.bootWorkspace &&
			now.Before(g.Validity.NotAfter) {
			return true
		}
	}
	return false
}

func (s *Server) bundleDefinitions(permission commands.Permission) []commands.Definition {
	days := commands.Field{Name: "days", Type: commands.Integer, Required: true}
	grant := []commands.Field{{Name: "member", Type: commands.ID, Required: true}, {Name: "bundle", Type: commands.Enum, Required: true, Values: bundleNames()}, days}
	return []commands.Definition{
		{ID: "access.grant_bundle", Permission: permission, Mutating: true, Rationale: true, Fields: grant, Handler: bundleCommand{s: s, kind: bundleGrantKind}},
		{ID: "access.revoke_bundle", Permission: permission, Mutating: true, Rationale: true, Handler: bundleCommand{s: s, kind: bundleRevokeKind}},
		{ID: "access.renew_bundle", Permission: permission, Mutating: true, Rationale: true, Fields: []commands.Field{days}, Handler: bundleCommand{s: s, kind: bundleRenewKind}},
	}
}
