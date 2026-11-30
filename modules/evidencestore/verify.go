package evidencestore

import (
	"crypto/rand"
	"errors"
	"io"
	"sort"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

const (
	DefaultRecheckHours = 24
	MinRecheckHours     = 1
	MaxRecheckHours     = 720
	MaxVerifications    = 100000
)

type VerifierConfig struct {
	RecheckHours int
	Clock        func() time.Time
}

type Verification struct {
	Evidence      string
	Store         string
	Kind          RemoteKind
	Workspace     string
	Artifact      string
	Digest        string
	Size          int64
	Location      string
	Until         time.Time
	VerifiedUntil time.Time
	Checked       time.Time
	Withdrawn     bool
	Reason        evidence.LossReason
	Enforced      bool
	Assurance     string
}

func (v Verification) Custody() evidence.Custody {
	return evidence.Custody{Kind: evidence.Remote, Location: v.Location, VerifiedUntil: v.VerifiedUntil, Evidence: v.Evidence}
}

type Custodian interface {
	AddCustody(workspaceID, id string, custody evidence.Custody) (time.Time, error)
}

type check struct {
	view   Verification
	remote *RemoteStore
}

type Verifier struct {
	mu      sync.Mutex
	store   *Store
	clock   func() time.Time
	every   time.Duration
	random  io.Reader
	records map[string]*check
	byPlace map[string]string
}

func NewVerifier(store *Store, config VerifierConfig) (*Verifier, error) {
	if !store.ready() || config.Clock == nil || config.RecheckHours < MinRecheckHours || config.RecheckHours > MaxRecheckHours {
		return nil, ErrInvalid
	}
	made := &Verifier{store: store, clock: config.Clock, every: time.Duration(config.RecheckHours) * time.Hour, random: rand.Reader, records: map[string]*check{}, byPlace: map[string]string{}}
	store.mu.Lock()
	store.verifiers = append(store.verifiers, made)
	store.mu.Unlock()
	return made, nil
}

func (v *Verifier) attests(workspaceID, artifactID, digest string, size int64, custody evidence.Custody) (string, bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	held := v.records[custody.Evidence]
	if held == nil {
		return "", false
	}
	view := held.view
	if view.Withdrawn || view.Workspace != workspaceID || view.Artifact != artifactID || view.Digest != digest || view.Size != size || view.Location != custody.Location || !view.VerifiedUntil.Equal(custody.VerifiedUntil) {
		return "", false
	}
	return view.Assurance, view.Assurance != ""
}

func (v *Verifier) ready() bool {
	return v != nil && v.store.ready()
}

func verifiable(remote *RemoteStore) bool {
	return remote.ready() && (remote.config.Kind == Synthetic || remote.config.Kind == LocalFS) && remote.config.Mode.synthetic()
}

func place(remote *RemoteStore, workspaceID, location string) string {
	return string(bind(remote.config.Name, workspaceID, location))
}

func (v *Verifier) now() time.Time {
	return v.clock().UTC().Round(0)
}

func (v *Verifier) Verify(remote *RemoteStore, workspaceID, artifactID, digest string, size int64, location string, until time.Time) (Verification, error) {
	if !v.ready() || remote == nil || !validID(workspaceID) || !validID(artifactID) || !validDigest(digest) || size <= 0 || !validLocation(location) || until.IsZero() {
		return Verification{}, ErrInvalid
	}
	if !verifiable(remote) || remote.store != v.store {
		return Verification{}, ErrRejected
	}
	plain, lock, err := remote.Read(workspaceID, artifactID, digest, location)
	clear(plain)
	if err != nil {
		return Verification{}, err
	}
	if int64(len(plain)) != size {
		return Verification{}, ErrRejected
	}
	until = until.UTC().Round(0)
	if lock.Before(until) {
		return Verification{}, ErrRejected
	}
	now := v.now()
	v.mu.Lock()
	defer v.mu.Unlock()
	key := place(remote, workspaceID, location)
	if id, known := v.byPlace[key]; known {
		held := v.records[id]
		switch {
		case held.remote != remote || held.view.Artifact != artifactID || held.view.Digest != digest:
			return Verification{}, ErrConflict
		case held.view.Withdrawn:
			return Verification{}, ErrRejected
		}
		held.view.Checked = now
		if until.After(held.view.Until) {
			held.view.Until = until
		}
		return held.view, nil
	}
	if len(v.records) >= MaxVerifications {
		return Verification{}, ErrLimit
	}
	id, err := token(v.random, "rv-")
	if err != nil {
		return Verification{}, ErrRejected
	}
	made := &check{remote: remote, view: Verification{Evidence: id, Store: remote.config.Name, Kind: remote.config.Kind, Workspace: workspaceID, Artifact: artifactID, Digest: digest, Size: size, Location: location, Until: until, VerifiedUntil: lock, Checked: now, Enforced: false, Assurance: Assurance}}
	v.records[id] = made
	v.byPlace[key] = id
	return made.view, nil
}

func (v *Verifier) Attach(custodian Custodian, remote *RemoteStore, workspaceID, artifactID, digest string, size int64, location string, until time.Time) (Verification, error) {
	if custodian == nil {
		return Verification{}, ErrInvalid
	}
	made, err := v.Verify(remote, workspaceID, artifactID, digest, size, location, until)
	if err != nil {
		return Verification{}, err
	}
	if _, err := custodian.AddCustody(workspaceID, artifactID, made.Custody()); err != nil {
		return Verification{}, err
	}
	return made, nil
}

func (v *Verifier) Lookup(workspaceID, id string) (Verification, error) {
	if !v.ready() || !validID(workspaceID) || !validID(id) {
		return Verification{}, ErrInvalid
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	held := v.records[id]
	if held == nil || held.view.Workspace != workspaceID {
		return Verification{}, ErrNotFound
	}
	return held.view, nil
}

func withdrawal(err error, lock time.Time, held Verification) (evidence.LossReason, bool) {
	switch {
	case errors.Is(err, ErrNotFound):
		return evidence.LostDeleted, true
	case err != nil:
		return evidence.VerificationWithdrawn, true
	case !lock.Equal(held.VerifiedUntil):
		return evidence.VerificationWithdrawn, true
	}
	return "", false
}

func (v *Verifier) Recheck() (Sweep, error) {
	if !v.ready() {
		return Sweep{}, ErrInvalid
	}
	v.store.mu.RLock()
	ledger := v.store.ledger
	v.store.mu.RUnlock()
	if ledger == nil {
		return Sweep{}, ErrInvalid
	}
	now := v.now()
	v.mu.Lock()
	var due []*check
	for _, held := range v.records {
		if !held.view.Withdrawn && held.view.VerifiedUntil.After(now) && !held.view.Checked.Add(v.every).After(now) {
			due = append(due, held)
		}
	}
	v.mu.Unlock()
	sort.Slice(due, func(i, j int) bool { return due[i].view.Evidence < due[j].view.Evidence })
	var out Sweep
	for _, held := range due {
		listed := held.view
		plain, lock, err := held.remote.Read(listed.Workspace, listed.Artifact, listed.Digest, listed.Location)
		clear(plain)
		if err == nil && int64(len(plain)) != listed.Size {
			err = ErrCorrupted
		}
		reason, withdrawn := withdrawal(err, lock, listed)
		out.Checked++
		v.mu.Lock()
		switch {
		case held.view.Withdrawn:
			withdrawn = false
		case withdrawn:
			held.view.Withdrawn, held.view.Reason, held.view.Checked = true, reason, now
		default:
			held.view.Checked = now
		}
		v.mu.Unlock()
		if withdrawn {
			ledger.ReportLoss(listed.Workspace, listed.Artifact, evidence.Remote, listed.Location, reason)
			out.Failed = append(out.Failed, Failure{Workspace: listed.Workspace, Artifact: listed.Artifact, Location: listed.Location, Reason: reason})
		}
	}
	return out, nil
}
