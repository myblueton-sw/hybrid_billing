package evidencestore

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"sort"
	"sync"

	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
)

const locationAttempts = 4

type Store struct {
	mu        sync.RWMutex
	ring      *keyring
	random    io.Reader
	data      *memory
	ledger    Ledger
	verifiers []*Verifier
}

func New(config Config) (*Store, error) {
	return newStore(config, rand.Reader)
}

func newStore(config Config, keySource io.Reader) (*Store, error) {
	if !config.valid() || keySource == nil {
		return nil, ErrInvalid
	}
	ring, err := newKeyring(keySource)
	if err != nil {
		return nil, ErrInvalid
	}
	return &Store{ring: ring, random: rand.Reader, data: newMemory(int64(config.BudgetMiB) << 20)}, nil
}

func (s *Store) Format(state fmt.State, _ rune) {
	io.WriteString(state, "evidencestore.Store("+Backend+")")
}

func (s *Store) ready() bool {
	return s != nil && s.ring != nil
}

func (s *Store) Bind(ledger Ledger) error {
	if !s.ready() || ledger == nil {
		return ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ledger != nil {
		return ErrConflict
	}
	s.ledger = ledger
	return nil
}

func (s *Store) Put(workspaceID, artifactID, digest string, size int64, source io.Reader) (Receipt, error) {
	if !s.ready() || !validID(workspaceID) || !validID(artifactID) || !validDigest(digest) || size <= 0 || source == nil {
		return Receipt{}, ErrInvalid
	}
	if size > MaxObject {
		return Receipt{}, ErrLimit
	}
	sealed := size + tagBytes
	s.mu.Lock()
	reserved := s.data.reserve(sealed)
	s.mu.Unlock()
	if !reserved {
		return Receipt{}, ErrLimit
	}
	kept := false
	defer func() {
		if !kept {
			s.mu.Lock()
			s.data.release(sealed)
			s.mu.Unlock()
		}
	}()
	plain := make([]byte, size)
	defer clear(plain)
	if _, err := io.ReadFull(source, plain); err != nil {
		return Receipt{}, ErrRejected
	}
	if extra, _ := source.Read(make([]byte, 1)); extra > 0 {
		return Receipt{}, ErrRejected
	}
	if !sameDigest(digestOf(plain), digest) {
		return Receipt{}, ErrRejected
	}
	receipt, err := token(s.random, "rc-")
	if err != nil {
		return Receipt{}, ErrRejected
	}
	for attempt := 0; attempt < locationAttempts; attempt++ {
		s.mu.Lock()
		counted := s.ring.count()
		s.mu.Unlock()
		if !counted {
			return Receipt{}, ErrLimit
		}
		made, err := s.sealed(workspaceID, artifactID, digest, size, receipt, plain)
		if err != nil {
			return Receipt{}, ErrRejected
		}
		s.mu.Lock()
		if s.data.free(made.location) {
			s.data.keep(made)
			kept = true
		}
		s.mu.Unlock()
		if kept {
			return Receipt{Location: made.location, KeyID: made.keyID, Sealed: int64(len(made.sealed)), Receipt: receipt}, nil
		}
	}
	return Receipt{}, ErrConflict
}

func (s *Store) sealed(workspaceID, artifactID, digest string, size int64, receipt string, plain []byte) (*object, error) {
	location, err := token(s.random, "pl-")
	if err != nil {
		return nil, err
	}
	iv, err := nonce(s.random)
	if err != nil {
		return nil, err
	}
	made := &object{workspace: workspaceID, artifact: artifactID, digest: digest, size: size, location: location, keyID: s.ring.current, nonce: iv, receipt: receipt}
	made.seal(s.ring.keys[s.ring.current], plain)
	return made, nil
}

func (s *Store) Confirm(workspaceID, artifactID, digest, location, receipt string) bool {
	if !s.ready() {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	held := s.data.objects[location]
	return held != nil && held.failed == nil && held.workspace == workspaceID && held.artifact == artifactID && held.digest == digest && sameDigest(held.receipt, receipt)
}

func (s *Store) ConfirmRemote(workspaceID, artifactID, digest string, size int64, custody evidence.Custody) (string, bool) {
	if !s.ready() || custody.Kind != evidence.Remote || custody.Evidence == "" {
		return "", false
	}
	s.mu.RLock()
	verifiers := append([]*Verifier(nil), s.verifiers...)
	s.mu.RUnlock()
	for _, v := range verifiers {
		if assurance, ok := v.attests(workspaceID, artifactID, digest, size, custody); ok {
			return assurance, true
		}
	}
	return "", false
}

func reasonOf(err error) evidence.LossReason {
	if errors.Is(err, ErrKeyUnavailable) {
		return evidence.KeyUnavailable
	}
	return evidence.Corrupted
}

func (s *Store) read(workspaceID, artifactID, digest, location string) ([]byte, error) {
	s.mu.RLock()
	ledger := s.ledger
	held := s.data.objects[location]
	if ledger == nil {
		s.mu.RUnlock()
		return nil, ErrInvalid
	}
	if held == nil || held.workspace != workspaceID || held.artifact != artifactID || held.digest != digest {
		s.mu.RUnlock()
		return nil, ErrNotFound
	}
	failed := held.failed
	var plain []byte
	if failed == nil {
		plain, failed = held.open(s.ring)
	}
	s.mu.RUnlock()
	if failed == nil {
		return plain, nil
	}
	s.mu.Lock()
	if s.data.objects[location] == held && held.failed == nil {
		held.failed = failed
	}
	s.mu.Unlock()
	ledger.ReportLoss(workspaceID, artifactID, evidence.Product, location, reasonOf(failed))
	return nil, failed
}

func (s *Store) Get(workspaceID, artifactID, digest, location string) ([]byte, error) {
	if !s.ready() || !validID(workspaceID) || !validID(artifactID) || !validDigest(digest) || !validID(location) {
		return nil, ErrInvalid
	}
	return s.read(workspaceID, artifactID, digest, location)
}

func (s *Store) Copy(workspaceID, artifactID, digest, location string) (Receipt, error) {
	plain, err := s.Get(workspaceID, artifactID, digest, location)
	if err != nil {
		return Receipt{}, err
	}
	defer clear(plain)
	return s.Put(workspaceID, artifactID, digest, int64(len(plain)), bytes.NewReader(plain))
}

func (s *Store) Remove(workspaceID string, receipt Receipt, deletion evidence.DeletionToken) error {
	if !s.ready() || !validID(workspaceID) || !validID(receipt.Location) || !validID(receipt.Receipt) || !validID(deletion.Location) || !validID(deletion.Token) {
		return ErrInvalid
	}
	if deletion.Location != receipt.Location {
		return ErrRejected
	}
	s.mu.RLock()
	ledger := s.ledger
	held := s.data.objects[receipt.Location]
	s.mu.RUnlock()
	switch {
	case ledger == nil:
		return ErrInvalid
	case held == nil || held.workspace != workspaceID:
		return ErrNotFound
	case !sameDigest(held.receipt, receipt.Receipt):
		return ErrRejected
	}
	if err := ledger.ConsumeDeletion(held.workspace, held.artifact, deletion); err != nil {
		if errors.Is(err, evidence.ErrConflict) {
			return ErrConflict
		}
		return ErrRejected
	}
	s.mu.Lock()
	if s.data.objects[receipt.Location] == held {
		s.data.drop(receipt.Location)
	}
	s.mu.Unlock()
	return nil
}

func (s *Store) Sweep() (Sweep, error) {
	if !s.ready() {
		return Sweep{}, ErrInvalid
	}
	type entry struct{ workspace, artifact, digest, location string }
	s.mu.RLock()
	if s.ledger == nil {
		s.mu.RUnlock()
		return Sweep{}, ErrInvalid
	}
	entries := make([]entry, 0, len(s.data.objects))
	for location, held := range s.data.objects {
		entries = append(entries, entry{held.workspace, held.artifact, held.digest, location})
	}
	s.mu.RUnlock()
	sort.Slice(entries, func(i, j int) bool { return entries[i].location < entries[j].location })
	var out Sweep
	for _, listed := range entries {
		plain, err := s.read(listed.workspace, listed.artifact, listed.digest, listed.location)
		clear(plain)
		switch {
		case errors.Is(err, ErrNotFound):
			continue
		case err != nil:
			out.Failed = append(out.Failed, Failure{Workspace: listed.workspace, Artifact: listed.artifact, Location: listed.location, Reason: reasonOf(err)})
		}
		out.Checked++
	}
	return out, nil
}
