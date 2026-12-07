package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/decisionledger"
)

func (s *Server) replayBundles() {
	records := s.ledger.Decisions()
	settled := map[uint64]bool{}
	revoked := map[string]bool{}
	for _, rec := range records {
		d := rec.Decision
		switch d.Decision {
		case decisionledger.BundleIssueConfirmed, decisionledger.BundleIssueAborted:
			settled[d.IntentSequence] = d.Decision == decisionledger.BundleIssueConfirmed
		case decisionledger.RevokeGrant:
			revoked[d.Target] = true
			for _, id := range d.EndedGrants {
				revoked[id] = true
			}
		}
	}
	for _, rec := range records {
		d := rec.Decision
		if n, ok := decisionledger.BundleIssueNumber(d.Target); ok && decisionledger.BundleKind(d.Decision) {
			s.bundles.next = max(s.bundles.next, n)
		}
		if d.Decision != decisionledger.BundleIssueIntent || d.Workspace != s.bootWorkspace || !settled[rec.Sequence] {
			continue
		}
		state := issueEnded
		for _, id := range d.Grants {
			if revoked[id] {
				state = issueRevoked
			}
		}
		s.bundles.put(&bundleIssue{ID: d.Target, Bundle: d.Bundle, Recipient: d.Recipient, Granter: d.RequestedBy, Origin: d.Origin, Renews: d.Renews, State: state,
			Grants: append([]string(nil), d.Grants...), NotBefore: d.NotBefore, NotAfter: d.NotAfter})
	}
}
