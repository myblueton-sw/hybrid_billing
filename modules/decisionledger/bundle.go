package decisionledger

import (
	"strconv"
	"strings"
	"time"
)

const (
	BundleIssueIntent    = "bundle_issue_intent"
	BundleIssueConfirmed = "bundle_issue_confirmed"
	BundleIssueAborted   = "bundle_issue_aborted"

	BundleAdministration = "administration"
	BundlePreparer       = "data_preparer"
	BundleApprover       = "data_approver"

	BundleOriginActivation = "activation"
	BundleOriginGrant      = "grant"
	BundleOriginRenewal    = "renewal"

	BundleIssuePrefix = "bundle-"
	BundleGrantLimit  = 16
)

var bundleKinds = map[string]bool{BundleIssueIntent: true, BundleIssueConfirmed: true, BundleIssueAborted: true}

var bundleNames = map[string]bool{BundleAdministration: true, BundlePreparer: true, BundleApprover: true}

var bundleOrigins = map[string]bool{BundleOriginActivation: true, BundleOriginGrant: true, BundleOriginRenewal: true}

func BundleKind(decision string) bool { return bundleKinds[decision] }

func BundleIssueNumber(id string) (uint64, bool) {
	raw, ok := strings.CutPrefix(id, BundleIssuePrefix)
	if !ok || raw == "" || len(raw) > 20 || raw[0] == '0' || strings.TrimLeft(raw, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseUint(raw, 10, 64)
	return n, err == nil && n > 0
}

func validIssue(id string) bool {
	_, ok := BundleIssueNumber(id)
	return ok
}

func stampOrEmpty(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return stamp(at)
}

func parseStamp(raw string) time.Time {
	if raw == "" {
		return time.Time{}
	}
	at, _ := time.Parse(time.RFC3339Nano, raw)
	return at.UTC()
}

func (l line) bundleEmpty() bool {
	return l.Bundle == "" && l.Recipient == "" && len(l.Grants) == 0 && l.NotBefore == "" && l.NotAfter == "" && l.Origin == "" && l.Renews == ""
}

func (l line) bundleBare() bool {
	return l.Trust == nil && len(l.EndedDelegations) == 0 && len(l.EndedGrants) == 0 && l.TargetVersion == 0 && l.Revocation == "" && l.noRequest() && l.noCounts() &&
		l.Role == "" && l.Until == "" && l.Increase == "" && l.clockEmpty()
}

func (l line) bundleWindow() bool {
	if !validTime(l.NotBefore) || !validTime(l.NotAfter) {
		return false
	}
	return parseStamp(l.NotAfter).After(parseStamp(l.NotBefore))
}

func (l line) bundleShaped() bool {
	if !bundleKinds[l.Decision] || !l.bundleBare() || !validIssue(l.Target) {
		return false
	}
	if l.Decision != BundleIssueIntent {
		return l.RequestedBy == "" && l.bundleEmpty() && l.IntentSequence > 0 && l.IntentSequence < l.Seq
	}
	renewal := l.Origin == BundleOriginRenewal
	return l.RequestedBy != "" && l.IntentSequence == 0 && bundleNames[l.Bundle] && l.Recipient != "" && bundleOrigins[l.Origin] &&
		len(l.Grants) > 0 && len(l.Grants) <= BundleGrantLimit && distinctIDs(l.Grants, l.Target) && l.bundleWindow() &&
		renewal == (l.Renews != "") && (!renewal || validIssue(l.Renews) && l.Renews != l.Target)
}
