package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"strconv"
	"time"
)

func publishedCaseKey(g portalGrant, d portalRelease) string {
	if d.CasePermission != "case.write" || len(d.CaseOperators) == 0 || len(d.CaseOperators) > 32 || !validRequestID(g.Customer) || !validRequestID(g.User) {
		return ""
	}
	seen := map[string]bool{}
	for _, op := range d.CaseOperators {
		v, err := strconv.ParseUint(op.MembershipVersion, 10, 64)
		if err != nil || v == 0 || strconv.FormatUint(v, 10) != op.MembershipVersion || !validRequestID(op.User) || op.User == g.User || seen[op.User] {
			return ""
		}
		seen[op.User] = true
	}
	key, _ := normalizedDigest([]any{"published-case-v1", g.Workspace, g.User, g.MembershipVersion, g.Customer, g.Recipient, d.Invoice})
	return key
}

func (s *Server) publishedCaseTargets(a identity.Answer, operator bool, targets map[string]portalCaseTarget, owners map[string]replayRecipient, resolutions map[string]portalResolution) time.Time {
	grants := readPortalGrants(s.publicationPath())
	now := s.clock()
	var until time.Time
	for _, g := range grants {
		if g.Workspace != a.Workspace() || !operator && g.User != a.User() {
			continue
		}
		version := a.MembershipVersion()
		if operator {
			member, found, err := s.identity.Installation().Member(identity.Operator{Reference: "system:portal-cases", Reason: "verify invoice recipient membership"}, g.Workspace, g.User)
			if err != nil || !found || !member.Effective || member.UserState != identity.Active || member.Role != identity.Member {
				continue
			}
			version = member.Version
		}
		grant, ok := s.selectPortalGrant(grants, g.Workspace, g.User, version, now)
		if !ok {
			continue
		}
		links := s.portalResolutions(grant)
		for _, doc := range grant.Documents {
			key := publishedCaseKey(grant, doc)
			if key == "" {
				continue
			}
			assigned := !operator
			for _, op := range doc.CaseOperators {
				if op.User == a.User() && op.MembershipVersion == strconv.FormatUint(a.MembershipVersion(), 10) {
					assigned = true
				}
			}
			if !assigned {
				continue
			}
			if until.IsZero() || grant.Until.Before(until) {
				until = grant.Until
			}
			v := doc.Invoice
			if link, found := links[v.Number]; found {
				resolutions[key] = link
			}
			targets[key] = portalCaseTarget{Document: key, Recipient: g.Recipient, Period: v.Period, Number: v.Number, Total: v.Total, Currency: v.Currency}
			owners[key] = replayRecipient{user: g.User, customer: g.Customer}
		}
	}
	return until
}
