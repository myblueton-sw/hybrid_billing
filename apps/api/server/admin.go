package server

import (
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/accesshistory"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/passwords"
)

const usersTarget = "users"

var errPartial = errors.New("user administration stopped after a change")

type change struct {
	ctx     commands.Context
	user    identity.UserInfo
	login   string
	known   bool
	members map[string]identity.MemberInfo
	now     time.Time
}

type userCommand struct {
	s      *Server
	create bool
	apply  func(*Server, *change) (string, map[string]string, error)
}

func (h userCommand) Resolve(workspace, target string) (commands.Target, commands.Resolution) {
	s := h.s
	if workspace != s.bootWorkspace {
		return commands.Target{}, commands.NotFound
	}
	if h.create {
		if target != usersTarget {
			return commands.Target{}, commands.NotFound
		}
		return commands.Target{Revision: s.Revision()}, commands.Found
	}
	_, found, err := s.findUser(target)
	if err != nil {
		return commands.Target{}, commands.Unavailable
	}
	if !found {
		return commands.Target{}, commands.NotFound
	}
	return commands.Target{Revision: s.Revision()}, commands.Found
}

func (h userCommand) Apply(ctx commands.Context) (commands.Outcome, error) {
	s := h.s
	if len(ctx.Rationale) > maxRationale {
		return commands.Outcome{}, commands.Fail(commands.InvalidRequest)
	}
	c := &change{ctx: ctx, now: s.clock()}
	s.dir.prune(c.now)
	members, err := s.roster(s.caller)
	if !h.create && err == nil {
		c.user, _, err = s.findUser(ctx.Target)
		c.login, c.known = s.dir.loginOf(ctx.Target)
	}
	if err != nil {
		return commands.Outcome{}, mapIdentity(err)
	}
	c.members = members
	state, fields, err := h.apply(s, c)
	if err != nil {
		return commands.Outcome{}, err
	}
	return commands.Outcome{ResultRevision: s.Next(), BusinessState: state, Fields: fields}, nil
}

func (s *Server) faulty(step string) bool { return s.fault != nil && s.fault(step) }

func (s *Server) increaseAllowed(increase bool) error {
	if increase && s.ledgerBlocksIncrease() {
		return commands.Fail(commands.DependencyUnavailable)
	}
	return nil
}

func mapIdentity(err error) error {
	switch {
	case errors.Is(err, identity.ErrLastAdministrator):
		return commands.Fail(commands.PrerequisiteFailed)
	case errors.Is(err, identity.ErrLimit), errors.Is(err, identity.ErrUnavailable):
		return commands.Fail(commands.DependencyUnavailable)
	case errors.Is(err, identity.ErrInvalid):
		return commands.Fail(commands.InvalidRequest)
	}
	switch identity.ReasonOf(err) {
	case identity.ReasonSession, identity.ReasonNotAdministrator, identity.ReasonAnswer:
		return commands.Fail(commands.PermissionDenied)
	}
	return commands.Fail(commands.InvalidStage)
}

func (s *Server) users(after string) ([]identity.UserInfo, error) {
	if s.faulty("users") {
		return nil, identity.ErrUnavailable
	}
	return s.identity.Installation().Users(after, 100)
}

func (s *Server) findUser(id string) (identity.UserInfo, bool, error) {
	if s.faulty("users") {
		return identity.UserInfo{}, false, identity.ErrUnavailable
	}
	found, ok, err := s.identity.Installation().User(id)
	return found, ok && found.Kind == identity.Human, err
}

func (s *Server) roster(actor identity.Verifier) (map[string]identity.MemberInfo, error) {
	members := map[string]identity.MemberInfo{}
	after := ""
	for {
		if s.faulty("roster") {
			return nil, identity.ErrUnavailable
		}
		page, err := s.identity.Workspace().Members(actor, s.bootWorkspace, after, 100)
		if err != nil {
			return nil, err
		}
		for _, found := range page {
			members[found.User] = found
		}
		if len(page) < 100 {
			return members, nil
		}
		after = page[len(page)-1].User
	}
}

func activeAdministrators(members map[string]identity.MemberInfo) map[string]bool {
	out := map[string]bool{}
	for user, found := range members {
		if found.Role == identity.Administrator && found.Effective && found.UserState == identity.Active {
			out[user] = true
		}
	}
	return out
}

func (s *Server) protect(c *change) error {
	target := c.ctx.Target
	if target == c.ctx.User {
		return commands.Fail(commands.PrerequisiteFailed)
	}
	if !activeAdministrators(c.members)[target] {
		return nil
	}
	anchors := s.anchors(c.members, c.now)
	delete(anchors, target)
	if len(anchors) > 0 {
		return nil
	}
	return commands.Fail(commands.PrerequisiteFailed)
}

func operator(c *change) identity.Operator {
	return identity.Operator{Reference: c.ctx.User, Reason: c.ctx.Rationale}
}

func validEmail(email string) bool {
	return email != "" && len(email) <= 254 && strings.Contains(email, "@") && strings.TrimSpace(email) == email
}

func (s *Server) inviteUser(actor identity.Verifier, login, user string, role identity.Role, now, until time.Time) error {
	id := "invitation-" + hex.EncodeToString(random(12))
	verifier := verifierOf(random(tokenBytes))
	err := s.identity.Workspace().InviteUntil(actor, s.bootWorkspace, id, role, verifier, identity.Validity{NotBefore: now, NotAfter: now.Add(invitationValidity)}, user, until)
	if err != nil {
		return err
	}
	expires := now.Add(invitationValidity)
	if !until.IsZero() && until.Before(expires) {
		expires = until
	}
	s.dir.invite(login, invite{id: id, verifier: verifier, expires: expires})
	return nil
}

func (s *Server) recordLink(login, purpose string, now time.Time) (string, error) {
	token, err := s.passwords.Issue(LoginKey(login), purpose, setLinkValidity)
	if err != nil {
		return "", err
	}
	s.dir.issued(login, outstanding{purpose: purpose, expires: now.Add(setLinkValidity)})
	return token, nil
}

func (s *Server) issueLink(c *change, login, user, purpose string) (map[string]string, error) {
	token, err := s.recordLink(login, purpose, c.now)
	if err != nil {
		s.dir.dropLink(login)
		s.dir.dropPickups(func(p pickup) bool { return p.target == user })
		return nil, errPartial
	}
	s.dir.dropPickups(func(p pickup) bool { return p.target == user })
	ref := encode(random(16))
	s.dir.putPickup(ref, pickup{url: s.cfg.Origins[0] + "/activate#" + token, session: s.caller, target: user, expires: c.now.Add(pickupValidity)})
	return map[string]string{"link_ref": ref}, nil
}

func createUser(s *Server, c *change) (string, map[string]string, error) {
	login, ok := NormalizeLogin(c.ctx.Fields["login"])
	if !ok || strings.TrimSpace(login) != login {
		return "", nil, commands.Fail(commands.InvalidRequest, "login")
	}
	email := c.ctx.Fields["email"]
	if !validEmail(email) {
		return "", nil, commands.Fail(commands.InvalidRequest, "email")
	}
	until, err := s.checkUntil(c, c.ctx.Fields[fieldUntil])
	if err != nil {
		return "", nil, err
	}
	if err := s.increaseAllowed(identity.Role(c.ctx.Fields["role"]) == identity.Administrator); err != nil {
		return "", nil, err
	}
	if s.dir.taken[login] {
		return "", nil, commands.Fail(commands.PrerequisiteFailed)
	}
	if _, err := s.identity.Boundary().Resolve(LoginTriple(login)); err == nil {
		return "", nil, commands.Fail(commands.PrerequisiteFailed)
	}
	if s.dir.liveInvites(c.now) >= s.cfg.Identity.PendingInvitations || s.dir.liveLinks(c.now) >= s.cfg.Passwords.Links {
		return "", nil, commands.Fail(commands.DependencyUnavailable)
	}
	user := "user-" + hex.EncodeToString(random(8))
	if s.incarnation(user) != nil {
		return "", nil, commands.Fail(commands.DependencyUnavailable)
	}
	if err := s.identity.Installation().CreateUser(operator(c), user, LoginTriple(login), email); err != nil {
		return "", nil, mapIdentity(err)
	}
	s.dir.add(user, login, email)
	if s.faulty("invite") || s.inviteUser(s.caller, login, user, identity.Role(c.ctx.Fields["role"]), c.now, until) != nil {
		return "", nil, errPartial
	}
	fields, err := s.issueLink(c, login, user, passwords.PurposeSet)
	if s.faulty("link") || err != nil {
		return "", nil, errPartial
	}
	fields["user_id"] = user
	return "user_created", fields, nil
}

func inviteExisting(s *Server, c *change) (string, map[string]string, error) {
	until, err := s.checkUntil(c, c.ctx.Fields[fieldUntil])
	if err != nil {
		return "", nil, err
	}
	if err := s.increaseAllowed(identity.Role(c.ctx.Fields["role"]) == identity.Administrator); err != nil {
		return "", nil, err
	}
	if _, member := c.members[c.ctx.Target]; member || !c.known || c.user.State != identity.Active {
		return "", nil, commands.Fail(commands.InvalidStage)
	}
	if _, live := s.dir.invitation(c.login, c.now); live {
		return "", nil, commands.Fail(commands.InvalidStage)
	}
	if err := s.inviteUser(s.caller, c.login, c.ctx.Target, identity.Role(c.ctx.Fields["role"]), c.now, until); err != nil {
		return "", nil, mapIdentity(err)
	}
	return "invited", nil, nil
}

func issueSetLink(s *Server, c *change) (string, map[string]string, error) {
	if !c.known || c.user.State == identity.Departed || s.passwords.Has(LoginKey(c.login)) {
		return "", nil, commands.Fail(commands.InvalidStage)
	}
	fields, err := s.issueLink(c, c.login, c.ctx.Target, passwords.PurposeSet)
	return "link_issued", fields, err
}

func issueResetLink(s *Server, c *change) (string, map[string]string, error) {
	if c.members[c.ctx.Target].Role == identity.Administrator {
		return "", nil, commands.Fail(commands.PrerequisiteFailed)
	}
	if c.user.State != identity.Active || !s.passwords.Has(LoginKey(c.login)) {
		return "", nil, commands.Fail(commands.InvalidStage)
	}
	fields, err := s.issueLink(c, c.login, c.ctx.Target, passwords.PurposeReset)
	return "link_issued", fields, err
}

func suspendUser(s *Server, c *change) (string, map[string]string, error) {
	if err := s.protect(c); err != nil {
		return "", nil, err
	}
	if err := s.identity.Installation().SuspendUser(operator(c), c.ctx.Target, c.user.Epoch); err != nil {
		return "", nil, mapIdentity(err)
	}
	return "user_suspended", nil, nil
}

func reinstateUser(s *Server, c *change) (string, map[string]string, error) {
	if err := s.increaseAllowed(true); err != nil {
		return "", nil, err
	}
	in := s.identity.Installation()
	fields, err := s.runIncrease(c, increaseStep{kind: decisionledger.IncreaseReinstateUser, version: c.user.Epoch,
		check: func() error { return in.CheckReinstateUser(operator(c), c.ctx.Target, c.user.Epoch) },
		apply: func() error { return in.ReinstateUser(operator(c), c.ctx.Target, c.user.Epoch) }})
	if err != nil {
		return "", nil, err
	}
	return "user_active", fields, nil
}

func departUser(s *Server, c *change) (string, map[string]string, error) {
	if err := s.protect(c); err != nil {
		return "", nil, err
	}
	if err := s.identity.Installation().DepartUser(operator(c), c.ctx.Target, c.user.Epoch); err != nil {
		return "", nil, mapIdentity(err)
	}
	if c.known {
		s.passwords.Remove(LoginKey(c.login))
		s.dir.dropInvite(c.login)
		s.dir.dropLink(c.login)
		s.dir.dropHolder(c.ctx.Target)
		s.endSessions(c.login, accesshistory.CauseAdministrator)
	}
	s.dir.depart(c.ctx.Target)
	s.dir.dropPickups(func(p pickup) bool { return p.target == c.ctx.Target })
	return "user_departed", nil, nil
}

func (s *Server) roleEnd(c *change, m identity.MemberInfo) (time.Time, error) {
	end, raw := c.ctx.Fields["end"], c.ctx.Fields[fieldUntil]
	switch {
	case end == endNone && raw != "", end == endAt && raw == "":
		return time.Time{}, commands.Fail(commands.InvalidRequest, fieldUntil)
	case end == endNone:
		return s.checkUntil(c, "")
	case raw == "":
		if setter := c.members[c.ctx.User].Until; !setter.IsZero() && (m.Until.IsZero() || m.Until.After(setter)) {
			return time.Time{}, commands.Fail(commands.InvalidRequest, fieldUntil)
		}
		return m.Until, nil
	}
	return s.checkUntil(c, raw)
}

func promotes(role identity.Role, m identity.MemberInfo) bool {
	return role == identity.Administrator && m.Role != identity.Administrator
}

func changeRole(s *Server, c *change) (string, map[string]string, error) {
	role := identity.Role(c.ctx.Fields["role"])
	m := c.members[c.ctx.Target]
	until, err := s.roleEnd(c, m)
	if err != nil {
		return "", nil, err
	}
	longer, changed := periodIncrease(m.Until, until, restoring(m))
	increase := promotes(role, m) || longer
	if err := s.increaseAllowed(promotes(role, m) || longer); err != nil {
		return "", nil, err
	}
	if err := s.protect(c); err != nil {
		return "", nil, err
	}
	if _, live := s.dir.link(c.login, c.now); live && promotes(role, m) {
		return "", nil, commands.Fail(commands.PrerequisiteFailed)
	}
	ws := s.identity.Workspace()
	state := "role_" + string(role)
	if increase {
		fields, err := s.runIncrease(c, increaseStep{kind: decisionledger.IncreaseRolePeriod, version: m.Version, role: string(role), until: untilText(until),
			check: func() error {
				return ws.CheckChangeRoleUntil(s.caller, s.bootWorkspace, c.ctx.Target, role, until, m.Version, c.now)
			},
			apply: func() error {
				return ws.ChangeRoleUntil(s.caller, s.bootWorkspace, c.ctx.Target, role, until, m.Version, c.now)
			}})
		if err != nil {
			return "", nil, err
		}
		fields["role_until"] = untilText(until)
		return state, fields, nil
	}
	if err := s.decrease(func() error {
		return ws.ChangeRoleUntil(s.caller, s.bootWorkspace, c.ctx.Target, role, until, m.Version, c.now)
	}); err != nil {
		return "", nil, mapIdentity(err)
	}
	if !changed {
		return state, map[string]string{"role_until": untilText(until)}, nil
	}
	return state, s.recordDecrease(c, m, role, until), nil
}

func reinstateMembership(s *Server, c *change) (string, map[string]string, error) {
	if err := s.increaseAllowed(true); err != nil {
		return "", nil, err
	}
	ws, version := s.identity.Workspace(), c.members[c.ctx.Target].Version
	fields, err := s.runIncrease(c, increaseStep{kind: decisionledger.IncreaseReinstateMembership, version: version,
		check: func() error {
			return ws.CheckReinstateMembership(s.caller, s.bootWorkspace, c.ctx.Target, version, c.now)
		},
		apply: func() error { return ws.ReinstateMembershipAt(s.caller, s.bootWorkspace, c.ctx.Target, version, c.now) }})
	if err != nil {
		return "", nil, err
	}
	return "membership_active", fields, nil
}

func membershipStep(guarded bool, state string, run func(*Server, *change, uint64) error) func(*Server, *change) (string, map[string]string, error) {
	return func(s *Server, c *change) (string, map[string]string, error) {
		if guarded {
			if err := s.protect(c); err != nil {
				return "", nil, err
			}
		}
		if err := run(s, c, c.members[c.ctx.Target].Version); err != nil {
			return "", nil, mapIdentity(err)
		}
		return state, nil, nil
	}
}

func revokeInvitation(s *Server, c *change) (string, map[string]string, error) {
	found, live := s.dir.invitation(c.login, c.now)
	if !live {
		return "", nil, commands.Fail(commands.InvalidStage)
	}
	if err := s.identity.Workspace().RevokeInvitation(s.caller, s.bootWorkspace, found.id); err != nil {
		return "", nil, mapIdentity(err)
	}
	s.dir.dropInvite(c.login)
	return "invitation_revoked", nil, nil
}

func untilField() commands.Field { return commands.Field{Name: fieldUntil, Type: commands.Timestamp} }

func roleField() commands.Field {
	return commands.Field{Name: "role", Type: commands.Enum, Required: true, Values: []string{string(identity.Administrator), string(identity.Member)}}
}

func (s *Server) registerUsers() error {
	definitions := append(append(append(append(s.userDefinitions(), s.trustDefinitions()...), s.accessDefinitions()...), s.serviceDefinitions()...), s.relationshipDefinitions()...)
	definitions = append(definitions, s.organizationDefinitions()...)
	definitions = append(append(append(append(definitions, s.contractDefinitions()...), s.installationDefinitions()...), s.integrationDefinitions()...), s.egressDefinitions()...)
	definitions = append(append(append(definitions, s.jobDefinitions()...), s.eventTypeDefinitions()...), s.sourceDefinitions()...)
	definitions = append(append(definitions, s.recoveryDefinitions()...), s.retentionDefinitions()...)
	definitions = append(append(append(append(definitions, s.evidenceDefinitions()...), s.bulkDefinitions()...), s.targetListDefinitions()...), s.draftDefinitions()...)
	definitions = append(definitions, s.inputAuthorityDefinitions()...)
	definitions = append(definitions, s.pricingAuthorityDefinitions()...)
	definitions = append(definitions, s.inputReviewDefinitions()...)
	definitions = append(definitions, s.pricingPolicyDefinitions()...)
	definitions = append(definitions, s.claimsDefinitions()...)
	definitions = append(definitions, s.claimsOperationDefinitions()...)
	definitions = append(definitions, s.closingDefinitions()...)
	definitions = append(definitions, s.billRunIssueDefinitions()...)
	definitions = append(definitions, s.invoiceTaxDefinition())
	definitions = append(definitions, s.costPoolDefinitions()...)
	definitions = append(definitions, s.exportDefinitions()...)
	definitions = append(definitions, s.sharedPoolDefinitions()...)
	definitions = append(definitions, s.correctionDefinitions()...)
	definitions = append(definitions, s.adjustmentDefinitions()...)
	definitions = append(definitions, s.financialPolicyDefinitions()...)
	definitions = append(definitions, s.financialAuthorityDefinitions()...)
	definitions = append(definitions, s.financialPermissionDefinitions()...)
	definitions = append(definitions, s.financialChargeDefinitions()...)
	definitions = append(definitions, s.financialFinalDefinitions()...)
	definitions = append(definitions, s.issuanceDraftDefinitions()...)
	definitions = append(definitions, s.issuanceSetupDefinitions()...)
	definitions = append(definitions, s.issuanceSetupMutationDefinitions()...)
	definitions = append(definitions, s.protectedWriteDefinitions()...)
	definitions = append(definitions, s.termSetupDefinitions()...)
	definitions = append(definitions, s.documentDefinitions()...)
	definitions = append(definitions, s.resultDefinitions()...)
	definitions = append(definitions, s.grantAuthorityDefinitions(financialRequestDomain)...)
	definitions = append(definitions, s.grantAuthorityDefinitions(erpFinalRequestDomain)...)
	definitions = append(definitions, s.grantAuthorityDefinitions(documentGrantAuthority)...)
	definitions = append(definitions, s.grantAuthorityDefinitions(resultGrantAuthority)...)
	definitions = append(definitions, s.grantAuthorityDefinitions(protectedGrantAuthority)...)
	definitions = append(definitions, s.grantAuthorityDefinitions(termGrantAuthority)...)
	definitions = append(definitions, s.grantAuthorityDefinitions(draftGrantAuthority)...)
	definitions = append(definitions, s.resultAuthorityReadDefinitions()...)
	definitions = append(definitions, s.licenseDefinitions()...)
	definitions = append(definitions, s.licenseTrustDefinitions()...)
	definitions = append(definitions, s.preservationDefinitions()...)
	definitions = append(definitions, s.connectorDefinitions()...)
	definitions = append(definitions, s.vmHistoryDefinitions()...)
	definitions = append(definitions, s.formulaDefinitions()...)
	definitions = append(definitions, s.fxDefinitions()...)
	definitions = append(definitions, s.intakeDefinitions()...)
	definitions = append(definitions, s.normalizeDefinitions()...)
	definitions = append(definitions, s.reconcileDefinitions()...)
	for _, d := range definitions {
		if err := s.Register(d); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) userDefinitions() []commands.Definition {
	type entry struct {
		id     string
		fields []commands.Field
		create bool
		apply  func(*Server, *change) (string, map[string]string, error)
	}
	ws := s.identity.Workspace()
	entries := []entry{
		{"identity.create_user", []commands.Field{{Name: "login", Type: commands.Text, Required: true}, {Name: "email", Type: commands.Text, Required: true}, roleField(),
			untilField()}, true, createUser},
		{"identity.invite", []commands.Field{roleField(), untilField()}, false, inviteExisting},
		{"identity.issue_set_link", nil, false, issueSetLink},
		{"identity.issue_reset_link", nil, false, issueResetLink},
		{"identity.suspend_user", nil, false, suspendUser},
		{"identity.reinstate_user", nil, false, reinstateUser},
		{"identity.depart_user", nil, false, departUser},
		{"identity.change_role", []commands.Field{roleField(), untilField(), {Name: "end", Type: commands.Enum, Values: []string{endAt, endNone}}}, false, changeRole},
		{"identity.set_role_period", []commands.Field{{Name: "end", Type: commands.Enum, Required: true, Values: []string{endAt, endNone}}, untilField()}, false, setRolePeriod},
		{"identity.suspend_membership", nil, false, membershipStep(true, "membership_suspended", func(s *Server, c *change, v uint64) error {
			return ws.SuspendMembership(s.caller, s.bootWorkspace, c.ctx.Target, v)
		})},
		{"identity.reinstate_membership", nil, false, reinstateMembership},
		{"identity.remove_membership", nil, false, membershipStep(true, "membership_removed", func(s *Server, c *change, v uint64) error {
			return ws.RemoveMembership(s.caller, s.bootWorkspace, c.ctx.Target, v)
		})},
		{"identity.revoke_invitation", nil, false, revokeInvitation},
	}
	out := make([]commands.Definition, 0, len(entries))
	for _, e := range entries {
		out = append(out, commands.Definition{ID: e.id, Permission: commands.Permission{Action: gate.AdministerInstallation, Kind: gate.InstallationKind},
			Mutating: true, Rationale: true, Fields: e.fields, Handler: userCommand{s: s, create: e.create, apply: e.apply}})
	}
	return out
}
