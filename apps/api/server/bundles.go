package server

import (
	"sort"
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/accesshistory"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"github.com/myblueton-sw/hybrid_billing/modules/inputauthority"
)

const (
	bundlesTarget     = "bundles"
	bundleGrantPrefix = decisionledger.BundleIssuePrefix
	bundleMaxDays     = 30
	bundleIssuesKept  = 1024

	issueActive  = "active"
	issueExpired = "expired"
	issueRevoked = "revoked"
	issuePartial = "partially_revoked"
	issueEnded   = "ended_by_restart"
)

type bundleIssue struct {
	ID        string
	Bundle    string
	Recipient string
	Granter   string
	Origin    string
	Renews    string
	RenewedBy string
	Reason    string
	State     string
	Grants    []string
	NotBefore time.Time
	NotAfter  time.Time
}

type bundleBook struct {
	issues map[string]*bundleIssue
	order  []string
	next   uint64
}

func newBundleBook() *bundleBook { return &bundleBook{issues: map[string]*bundleIssue{}} }

func (b *bundleBook) reserve() string {
	b.next++
	return bundleGrantPrefix + strconv.FormatUint(b.next, 10)
}

func (b *bundleBook) put(issue *bundleIssue) {
	if _, known := b.issues[issue.ID]; !known {
		b.order = append(b.order, issue.ID)
	}
	b.issues[issue.ID] = issue
	for i := 0; len(b.order) > bundleIssuesKept && i < len(b.order); {
		found := b.issues[b.order[i]]
		if found.State == issueRevoked || found.State == issueEnded {
			delete(b.issues, b.order[i])
			b.order = append(b.order[:i], b.order[i+1:]...)
			continue
		}
		i++
	}
}

func (b *bundleBook) get(id string) (*bundleIssue, bool) {
	found, ok := b.issues[id]
	return found, ok
}

func (i *bundleIssue) state(now time.Time) string {
	if i.State == issueActive && !now.Before(i.NotAfter) {
		return issueExpired
	}
	return i.State
}

func (b *bundleBook) open(recipient, bundle, except string, now time.Time) bool {
	for id, found := range b.issues {
		if id != except && found.Recipient == recipient && found.Bundle == bundle && found.state(now) == issueActive {
			return true
		}
	}
	return false
}

func bundleNames() []string {
	return []string{decisionledger.BundleAdministration, decisionledger.BundlePreparer, decisionledger.BundleApprover}
}

func (s *Server) bundleTerms(bundle string) []gate.Terms {
	scope := gate.Scope{WorkspaceID: s.bootWorkspace, Customer: gate.All(), LegalEntity: gate.All(), Contract: gate.All()}
	installation := func(rights ...gate.Action) []gate.Terms {
		out := []gate.Terms{}
		for _, right := range rights {
			out = append(out, gate.Terms{Action: right, Kind: gate.InstallationKind, Period: gate.AnyPeriod(), Scope: scope})
		}
		return out
	}
	switch bundle {
	case decisionledger.BundleAdministration:
		return installation(gate.AdministerInstallation)
	case decisionledger.BundlePreparer:
		return installation(gate.ImportSources, gate.DeclareMappings, gate.RunNormalization, gate.RunReconciliation)
	case decisionledger.BundleApprover:
		return append(installation(gate.VerifyExtractions, gate.PublishInputs, gate.AdoptMappings),
			gate.Terms{Action: gate.ConfirmInput, Kind: inputauthority.ResourceKind, Period: gate.AnyPeriod(), Scope: scope},
			gate.Terms{Action: gate.ViewCost, Kind: inputauthority.ResourceKind, Fields: []string{inputauthority.EvidenceField}, Period: gate.AnyPeriod(), Scope: scope})
	}
	return nil
}

func issueGrantIDs(issue, recipient string, terms []gate.Terms) ([]string, []string) {
	people, ceilings := []string{}, []string{}
	for _, t := range terms {
		people = append(people, issue+"-"+string(t.Action)+"-"+recipient)
		ceilings = append(ceilings, issue+"-"+string(t.Action)+"-console")
	}
	return people, ceilings
}

func (s *Server) holdsTerms(user string, t gate.Terms, now time.Time) bool {
	for _, g := range s.admin.Grants() {
		if g.SubjectID == user && !g.Closed && g.Effective && g.Terms.Action == t.Action && g.Terms.Kind == t.Kind && g.Terms.Scope.WorkspaceID == s.bootWorkspace &&
			fullScope(g.Terms) && covers(g.Terms.Fields, t.Fields) && !now.Before(g.Validity.NotBefore) && now.Before(g.Validity.NotAfter) {
			return true
		}
	}
	return false
}

func (s *Server) holdsBundle(user, bundle string, now time.Time) bool {
	for _, t := range s.bundleTerms(bundle) {
		if !s.holdsTerms(user, t, now) {
			return false
		}
	}
	return true
}

func (s *Server) bundleRecipient(members map[string]identity.MemberInfo, user string) error {
	m, ok := members[user]
	if !ok || m.Role != identity.Administrator || !m.Effective || m.UserState != identity.Active {
		return commands.Fail(commands.InvalidRequest, "member")
	}
	_, human, err := s.findUser(user)
	switch {
	case err != nil:
		return commands.Fail(commands.DependencyUnavailable)
	case !human:
		return commands.Fail(commands.InvalidRequest, "member")
	}
	return nil
}

type issueRequest struct {
	bundle    string
	recipient string
	granter   string
	origin    string
	renews    string
	reason    string
	now       time.Time
	until     time.Time
}

func (s *Server) issueFault() bool { return s.faulty("bundle-issue") }

func (s *Server) issueBundle(in issueRequest) (*bundleIssue, string, error) {
	terms := s.bundleTerms(in.bundle)
	id := s.bundles.reserve()
	people, ceilings := issueGrantIDs(id, in.recipient, terms)
	issue := &bundleIssue{ID: id, Bundle: in.bundle, Recipient: in.recipient, Granter: in.granter, Origin: in.origin, Renews: in.renews, Reason: in.reason,
		State: issueActive, Grants: append(append([]string{}, people...), ceilings...), NotBefore: in.now, NotAfter: in.until}
	intent, reason := s.commitIdentity(decisionledger.Decision{Decision: decisionledger.BundleIssueIntent, Target: id, RequestedBy: in.granter, Bundle: in.bundle,
		Recipient: in.recipient, Grants: issue.Grants, NotBefore: in.now, NotAfter: in.until, Origin: in.origin, Renews: in.renews})
	if reason != "" {
		return nil, "", commands.Fail(commands.DependencyUnavailable)
	}
	validity := gate.Validity{NotBefore: in.now, NotAfter: in.until}
	added := []string{}
	var err error
	for i, t := range terms {
		if err = s.admin.AddGrant(gate.Grant{ID: ceilings[i], ClientID: ConsoleClient, Terms: t, Validity: validity}); err != nil {
			break
		}
		added = append(added, ceilings[i])
		if s.issueFault() {
			err = gate.ErrUnavailable
			break
		}
		if err = s.admin.AddGrant(gate.Grant{ID: people[i], SubjectID: in.recipient, Terms: t, Validity: validity}); err != nil {
			break
		}
		added = append(added, people[i])
	}
	if err != nil {
		issue.Grants = issueOrder(added, people, ceilings)
		issue.State = issuePartial
		s.bundles.put(issue)
		if _, end := s.endIssue(issue, in.granter); end != nil {
			s.log.Error("bundle_issue_cleanup_failed", "issue", id)
		}
		s.commitIdentity(decisionledger.Decision{Decision: decisionledger.BundleIssueAborted, Target: id, IntentSequence: intent.Sequence})
		return nil, "", mapAccess(err)
	}
	s.bundles.put(issue)
	s.keepHolder(in.recipient, in.now)
	_, reason = s.commitIdentity(decisionledger.Decision{Decision: decisionledger.BundleIssueConfirmed, Target: id, IntentSequence: intent.Sequence})
	durable := durableYes
	switch reason {
	case "":
	case decisionledger.ReasonCommitUnknown:
		durable = durableUnknown
	default:
		durable = durableNo
	}
	if reason != "" {
		s.ledger.Stop()
		s.log.Error("bundle_issue_not_durable", "issue", id, "intent", intent.Sequence, "reason", reason)
	}
	return issue, durable, nil
}

func issueOrder(added, people, ceilings []string) []string {
	have := map[string]bool{}
	for _, id := range added {
		have[id] = true
	}
	out := []string{}
	for _, id := range append(append([]string{}, people...), ceilings...) {
		if have[id] {
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) keepHolder(user string, now time.Time) {
	var until time.Time
	for _, g := range s.admin.Grants() {
		if s.administers(g, user, now) && g.Validity.NotAfter.After(until) {
			until = g.Validity.NotAfter
		}
	}
	if until.IsZero() {
		s.dir.dropHolder(user)
		return
	}
	s.dir.grant(user, until)
}

func (s *Server) administers(g gate.GrantView, user string, now time.Time) bool {
	t := s.bundleTerms(decisionledger.BundleAdministration)[0]
	return g.SubjectID == user && !g.Closed && g.Terms.Action == t.Action && g.Terms.Kind == t.Kind && g.Terms.Scope.WorkspaceID == s.bootWorkspace &&
		now.Before(g.Validity.NotAfter)
}

func (s *Server) openGrants(issue *bundleIssue) []gate.GrantView {
	out := []gate.GrantView{}
	for _, id := range issue.Grants {
		if g, ok := s.grantView(id); ok && !g.Closed {
			out = append(out, g)
		}
	}
	return out
}

func (s *Server) endIssue(issue *bundleIssue, actor string) (string, error) {
	open := s.openGrants(issue)
	if len(open) == 0 {
		issue.State = issueRevoked
		s.keepHolder(issue.Recipient, s.clock())
		return "", nil
	}
	last := open[len(open)-1]
	rv, err := s.changes.Revoke(accesschangeRevocation(s.bootWorkspace, last, actor), s.grantEffects(last, open[:len(open)-1]...))
	remaining := s.openGrants(issue)
	s.keepHolder(issue.Recipient, s.clock())
	if err != nil {
		if len(remaining) < len(open) {
			issue.State = issuePartial
		}
		s.log.Error("bundle_revoke_partial", "issue", issue.ID, "ended", endedGrantIDs(open, remaining), "remaining", grantIDs(remaining))
		return "", err
	}
	issue.State = issueRevoked
	ledger := ledgerOK
	if rv.Reason != "" {
		ledger = ledgerNot
	}
	return ledger, nil
}

func grantIDs(grants []gate.GrantView) []string {
	out := []string{}
	for _, g := range grants {
		out = append(out, g.ID)
	}
	return out
}

func endedGrantIDs(before, after []gate.GrantView) []string {
	still := map[string]bool{}
	for _, g := range after {
		still[g.ID] = true
	}
	out := []string{}
	for _, g := range before {
		if !still[g.ID] {
			out = append(out, g.ID)
		}
	}
	sort.Strings(out)
	return out
}

func (s *Server) recordAccessChange(user, reason string) {
	s.offer(accesshistory.Record{Kind: accesshistory.KindAccessChanged, Reason: reason, User: user, Workspace: s.bootWorkspace})
}

func (s *Server) adoptActivationAdministration(user string) {
	person, ok := s.grantView("installation-" + user)
	ceiling, found := s.grantView("installation-console")
	if !ok || !found || person.Closed || ceiling.Closed {
		return
	}
	id := s.bundles.reserve()
	issue := &bundleIssue{ID: id, Bundle: decisionledger.BundleAdministration, Recipient: user, Granter: user, Origin: decisionledger.BundleOriginActivation,
		State: issueActive, Grants: []string{person.ID, ceiling.ID}, NotBefore: person.Validity.NotBefore, NotAfter: person.Validity.NotAfter}
	intent, reason := s.commitIdentity(decisionledger.Decision{Decision: decisionledger.BundleIssueIntent, Target: id, RequestedBy: user, Bundle: issue.Bundle,
		Recipient: user, Grants: issue.Grants, NotBefore: issue.NotBefore, NotAfter: issue.NotAfter, Origin: issue.Origin})
	s.bundles.put(issue)
	if reason == "" {
		_, reason = s.commitIdentity(decisionledger.Decision{Decision: decisionledger.BundleIssueConfirmed, Target: id, IntentSequence: intent.Sequence})
	}
	if reason != "" {
		s.log.Error("activation administration issue not recorded", "issue", id, "reason", reason)
	}
}

func (s *Server) activationBundles(user string, now time.Time) {
	s.adoptActivationAdministration(user)
	for _, bundle := range []string{decisionledger.BundlePreparer, decisionledger.BundleApprover} {
		if _, _, err := s.issueBundle(issueRequest{bundle: bundle, recipient: user, granter: user, origin: decisionledger.BundleOriginActivation, now: now,
			until: now.Add(installationGrants)}); err != nil {
			s.log.Error("bundle grants failed at activation", "bundle", bundle)
		}
	}
}
