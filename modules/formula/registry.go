package formula

import (
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type revision struct {
	number       int
	state        string
	author       string
	digest       string
	content      Set
	compiled     *Compiled
	findings     []Finding
	impact       *ImpactRecord
	history      []ImpactRecord
	withdrawal   string
	limits       Limits
	limitsDigest string
	profileID    string
	profileRev   string
	activatedBy  string
	effective    time.Time
	withdrawnBy  string
	draftedAt    time.Time
	checkedAt    time.Time
	activatedAt  time.Time
	supersededAt time.Time
	withdrawnAt  time.Time
}

type family struct {
	revisions map[int]*revision
	active    int
	epoch     int
	sequence  int
}

type Registry struct {
	mu         sync.Mutex
	profile    decimal.Profile
	limits     RegistryLimits
	clock      func() time.Time
	now        time.Time
	workspaces map[string]map[string]*family
}

func NewRegistry(profile decimal.Profile, limits RegistryLimits, clock func() time.Time) (*Registry, error) {
	if !profile.Valid() || !limits.valid() || clock == nil {
		return nil, ErrInvalid
	}
	return &Registry{profile: profile, limits: limits, clock: clock, workspaces: map[string]map[string]*family{}}, nil
}

func (r *Registry) enter() time.Time {
	r.mu.Lock()
	now := r.clock().UTC().Round(0)
	if now.After(r.now) {
		r.now = now
	}
	return r.now
}

func (r *Registry) leave() { r.mu.Unlock() }

func validRevision(number int) bool { return number >= 1 && number <= maxRevision }

func (r *Registry) find(workspace, set string, number int) (*family, *revision, bool) {
	f, ok := r.workspaces[workspace][set]
	if !ok {
		return nil, nil, false
	}
	rev, ok := f.revisions[number]
	return f, rev, ok
}

func copyImpact(impact Impact) Impact {
	if impact.Differences != nil {
		impact.Differences = append([]Difference{}, impact.Differences...)
	}
	return impact
}

func copyRecord(record ImpactRecord) ImpactRecord {
	record.Impact = copyImpact(record.Impact)
	if record.Approval != nil {
		approval := *record.Approval
		approval.Approvers = append([]string{}, approval.Approvers...)
		record.Approval = &approval
	}
	return record
}

func (f *family) view(set string, rev *revision) RevisionView {
	out := RevisionView{
		Set: set, Number: rev.number, State: rev.state, Author: rev.author, Digest: rev.digest,
		Findings: append([]Finding{}, rev.findings...), History: make([]ImpactRecord, 0, len(rev.history)), Withdrawal: rev.withdrawal,
		Limits: rev.limits, ProfileID: rev.profileID, ProfileRevision: rev.profileRev, ActivatedBy: rev.activatedBy, EffectiveFrom: rev.effective, WithdrawnBy: rev.withdrawnBy,
		DraftedAt: rev.draftedAt, CheckedAt: rev.checkedAt, ActivatedAt: rev.activatedAt, SupersededAt: rev.supersededAt, WithdrawnAt: rev.withdrawnAt,
	}
	if rev.impact != nil {
		record := copyRecord(*rev.impact)
		out.Impact, out.Current = &record, rev.impact.Impact.Epoch == f.epoch
	}
	for _, record := range rev.history {
		out.History = append(out.History, copyRecord(record))
	}
	return out
}

func (r *Registry) Draft(workspace, set string, number int, author string, content Set) (RevisionView, error) {
	copied, found := structure(r.profile, r.limits.Limits, content)
	malformed := false
	for _, finding := range found {
		if finding.Code != CodeMalformed {
			return RevisionView{}, ErrLimit
		}
		malformed = true
	}
	if malformed || !validID(workspace) || !validID(set) || !validRevision(number) || !validID(author) {
		return RevisionView{}, ErrInvalid
	}
	if len(Print(copied)) > r.limits.TextBytes {
		return RevisionView{}, ErrLimit
	}
	digest := contentDigest(copied)
	now := r.enter()
	defer r.leave()
	f, existing, ok := r.find(workspace, set, number)
	if ok {
		if existing.digest != digest || existing.author != author {
			return RevisionView{}, ErrConflict
		}
		return f.view(set, existing), nil
	}
	if f == nil && len(r.workspaces[workspace]) >= r.limits.Sets {
		return RevisionView{}, ErrLimit
	}
	if f != nil && len(f.revisions) >= r.limits.Revisions {
		return RevisionView{}, ErrLimit
	}
	if f == nil {
		if r.workspaces[workspace] == nil {
			r.workspaces[workspace] = map[string]*family{}
		}
		f = &family{revisions: map[int]*revision{}}
		r.workspaces[workspace][set] = f
	}
	rev := &revision{number: number, state: StateDraft, author: author, digest: digest, content: copied, draftedAt: now}
	f.revisions[number] = rev
	f.sequence++
	return f.view(set, rev), nil
}

func (r *Registry) RunCheck(workspace, set string, number int) (RevisionView, error) {
	now := r.enter()
	defer r.leave()
	if !validID(workspace) || !validID(set) || !validRevision(number) {
		return RevisionView{}, ErrInvalid
	}
	f, rev, ok := r.find(workspace, set, number)
	if !ok {
		return RevisionView{}, ErrNotFound
	}
	if rev.state == StateWithdrawn {
		return RevisionView{}, ErrRejected
	}
	if rev.state != StateDraft {
		return f.view(set, rev), nil
	}
	compiled, found, err := compile(r.profile, r.limits.Limits, rev.content)
	if err != nil {
		return RevisionView{}, err
	}
	rev.checkedAt, rev.limits, rev.profileID, rev.profileRev = now, r.limits.Limits, r.profile.ID(), r.profile.Revision()
	rev.limitsDigest = limitsDigest(rev.profileID, rev.profileRev, rev.limits)
	rev.state, rev.compiled, rev.findings = StateChecked, compiled, found
	if compiled == nil {
		rev.state = StateCheckFailed
	}
	f.sequence++
	return f.view(set, rev), nil
}
