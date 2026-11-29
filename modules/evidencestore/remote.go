package evidencestore

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"sync"
	"time"
)

type RemoteKind string

const (
	Synthetic RemoteKind = "synthetic"
	LocalFS   RemoteKind = "local_fs"
)

type Mode string

const (
	Operational Mode = "operational"
	SampleSeed  Mode = "sample_seed"
	Testing     Mode = "test"
)

func (m Mode) synthetic() bool { return m == SampleSeed || m == Testing }

const (
	Assurance     = "declared, not enforced"
	remoteDomain  = "hb_evidencestore_remote_v1"
	recordVersion = 1
	maxRecord     = (MaxObject+tagBytes+2)/3*4 + 1<<16
)

type RemoteConfig struct {
	Kind RemoteKind
	Name string
	Root string
	Mode Mode
}

type RemoteView struct {
	Name      string
	Kind      RemoteKind
	Mode      Mode
	Enforced  bool
	Assurance string
}

type RemoteObject struct {
	Location  string
	KeyID     string
	Sealed    int64
	LockUntil time.Time
}

type backend interface {
	load(workspaceID, location string) ([]byte, error)
	save(workspaceID, location string, record []byte) error
}

type RemoteStore struct {
	config RemoteConfig
	store  *Store
	data   backend
}

type record struct {
	Version   int        `json:"version"`
	Store     string     `json:"store"`
	Kind      RemoteKind `json:"kind"`
	Workspace string     `json:"workspace"`
	Artifact  string     `json:"artifact"`
	Digest    string     `json:"digest"`
	Size      int64      `json:"size"`
	Location  string     `json:"location"`
	KeyID     string     `json:"key_id"`
	LockUntil string     `json:"lock_until"`
	Nonce     []byte     `json:"nonce"`
	Sealed    []byte     `json:"sealed"`
}

func (r record) aad() []byte {
	return bind(remoteDomain, r.Store, string(r.Kind), r.Workspace, r.Artifact, r.Digest, strconv.FormatInt(r.Size, 10), r.Location, r.KeyID, r.LockUntil)
}

func (s *Store) OpenRemote(config RemoteConfig) (*RemoteStore, error) {
	if !s.ready() || !validID(config.Name) {
		return nil, ErrInvalid
	}
	if config.Kind != Synthetic && config.Kind != LocalFS {
		return nil, ErrRejected
	}
	if !config.Mode.synthetic() {
		return nil, ErrRejected
	}
	made := &RemoteStore{config: config, store: s}
	switch config.Kind {
	case Synthetic:
		if config.Root != "" {
			return nil, ErrInvalid
		}
		made.data = &synthetic{records: map[string][]byte{}}
	case LocalFS:
		local, err := openLocalFS(config.Root)
		if err != nil {
			return nil, err
		}
		made.data = local
	}
	return made, nil
}

func (r *RemoteStore) ready() bool {
	return r != nil && r.store.ready() && r.data != nil
}

func (r *RemoteStore) Describe() RemoteView {
	if !r.ready() {
		return RemoteView{Enforced: false, Assurance: Assurance}
	}
	return RemoteView{Name: r.config.Name, Kind: r.config.Kind, Mode: r.config.Mode, Enforced: false, Assurance: Assurance}
}

func validLocation(location string) bool {
	if len(location) != 3+32 || location[:3] != "rl-" {
		return false
	}
	for index := 3; index < len(location); index++ {
		if c := location[index]; !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func stampUTC(at time.Time) string {
	return at.UTC().Round(0).Format(time.RFC3339Nano)
}

func take(source io.Reader, size int64, digest string) ([]byte, error) {
	plain := make([]byte, size)
	if _, err := io.ReadFull(source, plain); err != nil {
		clear(plain)
		return nil, ErrRejected
	}
	if extra, _ := source.Read(make([]byte, 1)); extra > 0 || !sameDigest(digestOf(plain), digest) {
		clear(plain)
		return nil, ErrRejected
	}
	return plain, nil
}

func (r *RemoteStore) Write(workspaceID, artifactID, digest string, size int64, lockUntil time.Time, source io.Reader) (RemoteObject, error) {
	if !r.ready() || !validID(workspaceID) || !validID(artifactID) || !validDigest(digest) || size <= 0 || lockUntil.IsZero() || source == nil {
		return RemoteObject{}, ErrInvalid
	}
	if size > MaxObject {
		return RemoteObject{}, ErrLimit
	}
	plain, err := take(source, size, digest)
	if err != nil {
		return RemoteObject{}, err
	}
	defer clear(plain)
	s := r.store
	s.mu.Lock()
	counted := s.ring.count()
	keyID := s.ring.current
	aead := s.ring.keys[keyID]
	s.mu.Unlock()
	if !counted {
		return RemoteObject{}, ErrLimit
	}
	location, err := token(s.random, "rl-")
	if err != nil {
		return RemoteObject{}, ErrRejected
	}
	iv, err := nonce(s.random)
	if err != nil {
		return RemoteObject{}, ErrRejected
	}
	made := record{Version: recordVersion, Store: r.config.Name, Kind: r.config.Kind, Workspace: workspaceID, Artifact: artifactID, Digest: digest, Size: size, Location: location, KeyID: keyID, LockUntil: stampUTC(lockUntil), Nonce: iv}
	made.Sealed = aead.Seal(nil, iv, plain, made.aad())
	encoded, err := json.Marshal(made)
	if err != nil {
		return RemoteObject{}, ErrRejected
	}
	if err := r.data.save(workspaceID, location, encoded); err != nil {
		return RemoteObject{}, err
	}
	until, _ := time.Parse(time.RFC3339Nano, made.LockUntil)
	return RemoteObject{Location: location, KeyID: keyID, Sealed: int64(len(made.Sealed)), LockUntil: until}, nil
}

func (r *RemoteStore) Read(workspaceID, artifactID, digest, location string) ([]byte, time.Time, error) {
	if !r.ready() || !validID(workspaceID) || !validID(artifactID) || !validDigest(digest) || !validLocation(location) {
		return nil, time.Time{}, ErrInvalid
	}
	raw, err := r.data.load(workspaceID, location)
	if err != nil {
		return nil, time.Time{}, err
	}
	var held record
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&held); err != nil || decoder.More() {
		return nil, time.Time{}, ErrCorrupted
	}
	switch {
	case held.Version != recordVersion || held.Store != r.config.Name || held.Kind != r.config.Kind || held.Workspace != workspaceID || held.Location != location:
		return nil, time.Time{}, ErrCorrupted
	case held.Artifact != artifactID || held.Digest != digest:
		return nil, time.Time{}, ErrNotFound
	}
	until, err := time.Parse(time.RFC3339Nano, held.LockUntil)
	if err != nil || stampUTC(until) != held.LockUntil || held.Size <= 0 || held.Size > MaxObject {
		return nil, time.Time{}, ErrCorrupted
	}
	r.store.mu.RLock()
	plain, err := r.store.ring.open(held.KeyID, held.Nonce, held.Sealed, held.Size, digest, held.aad())
	r.store.mu.RUnlock()
	if err != nil {
		return nil, time.Time{}, err
	}
	return plain, until, nil
}

func (s *Store) Import(remote *RemoteStore, workspaceID, artifactID, digest, location string) (Receipt, error) {
	if !s.ready() || !remote.ready() || remote.store != s {
		return Receipt{}, ErrInvalid
	}
	plain, _, err := remote.Read(workspaceID, artifactID, digest, location)
	if err != nil {
		return Receipt{}, err
	}
	defer clear(plain)
	return s.Put(workspaceID, artifactID, digest, int64(len(plain)), bytes.NewReader(plain))
}

type synthetic struct {
	mu      sync.RWMutex
	records map[string][]byte
}

func (m *synthetic) key(workspaceID, location string) string {
	return string(bind(workspaceID, location))
}

func (m *synthetic) load(workspaceID, location string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	held, known := m.records[m.key(workspaceID, location)]
	if !known {
		return nil, ErrNotFound
	}
	return bytes.Clone(held), nil
}

func (m *synthetic) save(workspaceID, location string, encoded []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := m.key(workspaceID, location)
	if _, taken := m.records[key]; taken {
		return ErrConflict
	}
	m.records[key] = bytes.Clone(encoded)
	return nil
}
