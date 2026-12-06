package intake

import (
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

type ActorKind string

const (
	Human      ActorKind = "human"
	Assistant  ActorKind = "assistant"
	System     ActorKind = "system"
	Connection ActorKind = "connection"
	Replay     ActorKind = "replay"
)

type Actor struct {
	ID   string
	Kind ActorKind
}

type Confirmation struct {
	Key      string
	Locator  string
	Amount   string
	Currency string
	Digest   string
	Entry    string `json:",omitempty"`
}

type Claim struct {
	Digest    string
	Verifier  Actor
	Evidence  string
	Confirmed []Confirmation
	Approvers []string
}

func NewReplayRegistry(limits Limits, profile decimal.Profile, clock func() time.Time) (*Registry, error) {
	made, err := NewRegistry(limits, profile, clock)
	if err != nil {
		return nil, err
	}
	made.replay = true
	return made, nil
}

func (r *Registry) actor(a Actor, kinds ...ActorKind) bool {
	if !validID(a.ID) {
		return false
	}
	if a.Kind == Replay {
		return r.replay
	}
	for _, kind := range kinds {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

func (r *Registry) actors(s Spec) bool {
	switch s.Role {
	case Original:
		return r.actor(s.Uploader, Human, Connection, System) && s.Extractor == Actor{}
	case Derived:
		return r.actor(s.Extractor, Human, Assistant, System) && s.Uploader == Actor{}
	}
	return false
}

func (r *Registry) independent(a *artifact, claim Claim) bool {
	if !r.actor(claim.Verifier, Human) {
		return false
	}
	uploader := a.original.spec.Uploader
	if claim.Verifier.ID == a.spec.Extractor.ID || claim.Verifier.ID == uploader.ID {
		return false
	}
	if uploader.Kind != Connection {
		return claim.Approvers == nil
	}
	if len(claim.Approvers) == 0 {
		return false
	}
	for _, approver := range claim.Approvers {
		if !validID(approver) || approver == claim.Verifier.ID {
			return false
		}
	}
	return true
}

func (r *Registry) confirms(a *artifact, confirmed []Confirmation) bool {
	if len(confirmed) != len(a.rows) {
		return false
	}
	profile, _ := r.profileOf(a.spec.Profile)
	seen := make(map[string]bool, len(confirmed))
	for _, held := range confirmed {
		staged, found := a.rows[held.Key]
		if !found || seen[held.Key] {
			return false
		}
		seen[held.Key] = true
		amount, err := decimal.Parse(profile, held.Amount)
		if err != nil || !amount.Equal(staged.amount) || held.Currency != staged.currency || held.Digest != staged.digest || held.Locator != staged.locator || held.Entry != staged.entry {
			return false
		}
	}
	return true
}

func sameClaim(held *Verification, claim Claim) bool {
	return held.Digest == claim.Digest && held.Verifier == claim.Verifier && held.Evidence == claim.Evidence
}

func (r *Registry) Verify(workspaceID, id string, claim Claim) error {
	now, ok := r.now()
	if !ok || !validID(workspaceID) || !validID(id) || !validDigest(claim.Digest) || !validID(claim.Verifier.ID) || !validID(claim.Evidence) {
		return ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return ws.missing(id)
	}
	if a.spec.Role != Derived {
		return ErrRejected
	}
	if a.original.unavailable {
		return ErrUnavailable
	}
	if held := a.verified; held != nil {
		if !sameClaim(held, claim) {
			return ErrConflict
		}
		return nil
	}
	if a.state != Staging || len(a.chunks) != a.spec.Chunks {
		return ErrRejected
	}
	if recordDigest(a.rows) != claim.Digest {
		return ErrConflict
	}
	if !r.independent(a, claim) {
		return ErrVerifier
	}
	if !r.confirms(a, claim.Confirmed) {
		return ErrEvidence
	}
	a.verified = &Verification{Digest: claim.Digest, Verifier: claim.Verifier, Evidence: claim.Evidence, Confirmed: len(claim.Confirmed), At: now}
	return r.note(Op{Kind: OpVerify, At: now, Workspace: workspaceID, ID: id, Claim: &claim})
}

func (r *Registry) StagedRecords(workspaceID, id string) ([]Record, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return nil, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, ErrNotFound
	}
	defer ws.mu.Unlock()
	a := ws.artifacts[id]
	if a == nil {
		return nil, ws.missing(id)
	}
	if a.rows == nil {
		return nil, ErrRejected
	}
	out := make([]Record, 0, len(a.rows))
	for key, held := range a.rows {
		out = append(out, Record{Key: key, Digest: held.digest, Amount: held.amount.String(), Currency: held.currency, Locator: held.locator, Entry: held.entry})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}
