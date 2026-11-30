package evidence

import (
	"crypto/rand"
	"crypto/subtle"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type instance struct {
	custody   Custody
	lost      bool
	reason    LossReason
	order     uint64
	assurance string
}

type confirmation struct {
	digest    string
	size      int64
	assurance string
}

func (c Custody) confirmable() bool {
	return c.Kind == Product || c.Evidence != ""
}

func (a *artifact) confirmedBy(c *confirmation) bool {
	return c != nil && c.digest == a.spec.Digest && c.size == a.spec.Size
}

func (r *Registry) confirm(workspaceID, id, digest string, size int64, c Custody) (string, bool) {
	if c.Kind == Product {
		return "", r.receipts.Confirm(workspaceID, id, digest, c.Location, c.Receipt)
	}
	assurance, ok := r.receipts.ConfirmRemote(workspaceID, id, digest, size, c)
	return assurance, ok && assurance != ""
}

type artifact struct {
	spec       ArtifactSpec
	print      string
	state      ArtifactState
	reason     DeleteReason
	instances  []*instance
	bundles    map[string]*bundle
	tokens     map[string]*token
	registered time.Time
	changed    time.Time
}

type token struct {
	value string
	used  bool
}

type owner struct {
	workspace string
	artifact  string
}

type workspace struct {
	mu        sync.Mutex
	now       time.Time
	losses    uint64
	artifacts map[string]*artifact
	bundles   map[string]*bundle
	holds     map[string]*hold
	gaps      map[string]*gap
	tombs     map[string]time.Time
	current   map[string]string
	scoped    map[string]map[string]bool
}

type Registry struct {
	mu         sync.RWMutex
	built      bool
	limits     Limits
	config     Config
	clock      func() time.Time
	receipts   Receipts
	tombstones int
	locations  map[string]owner
	restricted map[string]string
	workspaces map[string]*workspace
}

func NewRegistry(limits Limits, clock func() time.Time, receipts Receipts) (*Registry, error) {
	return NewConfiguredRegistry(limits, clock, receipts, DefaultConfig())
}

func NewConfiguredRegistry(limits Limits, clock func() time.Time, receipts Receipts, config Config) (*Registry, error) {
	config, ok := config.clean()
	if !ok || !limits.valid() || clock == nil || receipts == nil {
		return nil, ErrInvalid
	}
	return &Registry{built: true, limits: limits, config: config, clock: clock, receipts: receipts, locations: map[string]owner{}, restricted: map[string]string{}, workspaces: map[string]*workspace{}}, nil
}

func fresh() *workspace {
	return &workspace{artifacts: map[string]*artifact{}, bundles: map[string]*bundle{}, holds: map[string]*hold{}, gaps: map[string]*gap{}, tombs: map[string]time.Time{},
		current: map[string]string{}, scoped: map[string]map[string]bool{}}
}

func (r *Registry) ready() bool {
	return r != nil && r.built
}

func (r *Registry) find(id string) *workspace {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.workspaces[id]
}

func (r *Registry) obtain(id string) (*workspace, error) {
	if ws := r.find(id); ws != nil {
		return ws, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if ws := r.workspaces[id]; ws != nil {
		return ws, nil
	}
	if len(r.workspaces) >= r.limits.Workspaces {
		return nil, ErrLimit
	}
	ws := fresh()
	r.workspaces[id] = ws
	return ws, nil
}

func (r *Registry) enter(ws *workspace) {
	ws.mu.Lock()
	if read := r.clock().UTC().Round(0); read.After(ws.now) {
		ws.now = read
	}
}

func join(fields ...string) string {
	var out strings.Builder
	for _, field := range fields {
		out.WriteString(strconv.Itoa(len(field)))
		out.WriteByte(':')
		out.WriteString(field)
	}
	return out.String()
}

func stamp(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339Nano)
}

const (
	artifactRecord = "artifact"
	bundleRecord   = "bundle"
	holdRecord     = "hold"
	gapRecord      = "gap"
)

func (ws *workspace) buried(record, id string) bool {
	_, known := ws.tombs[join(record, id)]
	return known
}

func (r *Registry) taken(c Custody, workspaceID, id string) bool {
	held, known := r.locations[c.Location]
	return c.Kind == Product && known && held != owner{workspaceID, id}
}

func (r *Registry) listed(items []string) Listed {
	sort.Strings(items)
	shown := items
	if len(shown) > r.limits.Listed {
		shown = shown[:r.limits.Listed]
	}
	return Listed{Total: len(items), Items: shown}
}

func (a *artifact) heldUntil(now, until time.Time) bool {
	if a.state == Deleted {
		return false
	}
	if until.Before(now) {
		until = now
	}
	for _, held := range a.instances {
		if held.lost {
			continue
		}
		if held.custody.Kind == Product || !held.custody.VerifiedUntil.IsZero() && !held.custody.VerifiedUntil.Before(until) {
			return true
		}
	}
	return false
}

func (a *artifact) copied() bool {
	for _, held := range a.instances {
		if !held.lost && held.custody.Kind == Product {
			return true
		}
	}
	return false
}

func (a *artifact) cause() (string, LossReason) {
	var order uint64
	var reason LossReason
	for _, held := range a.instances {
		if !held.lost {
			return CauseUnverified, ""
		}
		if held.order > order {
			order, reason = held.order, held.reason
		}
	}
	return CauseLost, reason
}

func (r *Registry) Register(spec ArtifactSpec) (ArtifactState, error) {
	if !r.ready() || !validID(spec.WorkspaceID) || !validID(spec.ID) || spec.Kind.rank() < 0 || !validID(spec.Version) || !validDigest(spec.Digest) || spec.Size <= 0 || !spec.Custody.valid() || !spec.Marker.fits(spec.Kind) || !spec.linksValid() {
		return "", ErrInvalid
	}
	print := join(spec.ID, string(spec.Kind), spec.Version, spec.Digest, strconv.FormatInt(spec.Size, 10), string(spec.Custody.Kind), spec.Custody.Location, spec.Custody.Receipt, stamp(spec.Custody.VerifiedUntil), spec.Custody.Evidence, string(spec.Marker), join(spec.Links...))
	var confirmed *confirmation
	if !spec.Custody.confirmable() {
		confirmed = &confirmation{digest: spec.Digest, size: spec.Size}
	}
	for {
		ws := r.find(spec.WorkspaceID)
		if confirmed != nil && ws == nil {
			made, err := r.obtain(spec.WorkspaceID)
			if err != nil {
				return "", err
			}
			ws = made
		}
		if ws != nil {
			if state, done, err := r.register(ws, spec, print, confirmed); done {
				return state, err
			}
		}
		assurance, ok := r.confirm(spec.WorkspaceID, spec.ID, spec.Digest, spec.Size, spec.Custody)
		if !ok {
			return "", ErrRejected
		}
		confirmed = &confirmation{digest: spec.Digest, size: spec.Size, assurance: assurance}
	}
}

func (r *Registry) register(ws *workspace, spec ArtifactSpec, print string, confirmed *confirmation) (ArtifactState, bool, error) {
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(artifactRecord, spec.ID) {
		return "", true, ErrConflict
	}
	if held := ws.artifacts[spec.ID]; held != nil {
		if held.print != print {
			return "", true, ErrConflict
		}
		return held.state, true, nil
	}
	if confirmed == nil {
		return "", false, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken(spec.Custody, spec.WorkspaceID, spec.ID) {
		return "", true, ErrConflict
	}
	if len(ws.artifacts) >= r.limits.Artifacts {
		return "", true, ErrLimit
	}
	spec.Custody.VerifiedUntil = spec.Custody.VerifiedUntil.UTC()
	spec.Links = append([]string(nil), spec.Links...)
	made := &artifact{spec: spec, print: print, state: Registered, instances: []*instance{{custody: spec.Custody, assurance: confirmed.assurance}}, bundles: map[string]*bundle{}, registered: ws.now, changed: ws.now}
	if spec.Custody.Kind == Product {
		r.locations[spec.Custody.Location] = owner{spec.WorkspaceID, spec.ID}
	}
	ws.artifacts[spec.ID] = made
	return made.state, true, nil
}

func (a *artifact) find(kind CustodyKind, location string) *instance {
	for _, held := range a.instances {
		if held.custody.Kind == kind && held.custody.Location == location {
			return held
		}
	}
	return nil
}

func (r *Registry) AddCustody(workspaceID, id string, custody Custody) (time.Time, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !custody.valid() {
		return time.Time{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return time.Time{}, ErrNotFound
	}
	custody.VerifiedUntil = custody.VerifiedUntil.UTC()
	until, need, err := r.addCustody(ws, workspaceID, id, custody, nil)
	if need == nil {
		return until, err
	}
	assurance, ok := r.confirm(workspaceID, id, need.digest, need.size, custody)
	if !ok {
		return time.Time{}, ErrRejected
	}
	until, need, err = r.addCustody(ws, workspaceID, id, custody, &confirmation{digest: need.digest, size: need.size, assurance: assurance})
	if need != nil {
		return time.Time{}, ErrConflict
	}
	return until, err
}

func (r *Registry) addCustody(ws *workspace, workspaceID, id string, custody Custody, confirmed *confirmation) (time.Time, *confirmation, error) {
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(artifactRecord, id) {
		return time.Time{}, nil, ErrConflict
	}
	held := ws.artifacts[id]
	if held == nil {
		return time.Time{}, nil, ErrNotFound
	}
	if held.state == Deleted {
		return time.Time{}, nil, ErrRejected
	}
	need := &confirmation{digest: held.spec.Digest, size: held.spec.Size}
	if stored := held.find(custody.Kind, custody.Location); stored != nil {
		switch {
		case stored.lost:
			return time.Time{}, nil, ErrRejected
		case custody.Kind == Product && stored.custody.Receipt != custody.Receipt:
			return time.Time{}, nil, ErrConflict
		case custody.VerifiedUntil.After(stored.custody.VerifiedUntil):
			if !held.confirmedBy(confirmed) {
				return time.Time{}, need, nil
			}
			stored.custody.VerifiedUntil, stored.custody.Evidence, stored.assurance = custody.VerifiedUntil, custody.Evidence, confirmed.assurance
			held.changed = ws.now
		}
		return stored.custody.VerifiedUntil, nil, nil
	}
	if custody.confirmable() && !held.confirmedBy(confirmed) {
		return time.Time{}, need, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.taken(custody, workspaceID, id) {
		return time.Time{}, nil, ErrConflict
	}
	if len(held.instances) >= r.limits.Instances {
		return time.Time{}, nil, ErrLimit
	}
	if custody.Kind == Product {
		r.locations[custody.Location] = owner{workspaceID, id}
	}
	made := &instance{custody: custody}
	if confirmed != nil {
		made.assurance = confirmed.assurance
	}
	held.instances = append(held.instances, made)
	held.changed = ws.now
	return custody.VerifiedUntil, nil, nil
}

func (r *Registry) ReportLoss(workspaceID, id string, kind CustodyKind, location string, reason LossReason) (Listed, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) || (kind != Product && kind != Remote) || !validID(location) || !reason.known() {
		return Listed{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return Listed{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(artifactRecord, id) {
		return Listed{}, ErrConflict
	}
	held := ws.artifacts[id]
	if held == nil {
		return Listed{}, ErrNotFound
	}
	if held.state == Deleted {
		return Listed{}, ErrRejected
	}
	stored := held.find(kind, location)
	switch {
	case stored == nil:
		return Listed{}, ErrNotFound
	case stored.lost && stored.reason != reason:
		return Listed{}, ErrConflict
	case !stored.lost && reason == VerificationWithdrawn && kind == Product:
		return Listed{}, ErrRejected
	case !stored.lost && reason == KeyUnavailable && kind == Remote:
		return Listed{}, ErrRejected
	case !stored.lost:
		ws.losses++
		stored.lost, stored.reason, stored.order = true, reason, ws.losses
		held.changed = ws.now
	}
	var exposed []string
	for name, dependant := range held.bundles {
		if !held.heldUntil(ws.now, ws.now) || ws.risky(dependant, held) {
			exposed = append(exposed, name)
		}
	}
	return r.listed(exposed), nil
}

func (a *artifact) pending() []DeletionToken {
	var out []DeletionToken
	for _, held := range a.instances {
		if made := a.tokens[held.custody.Location]; held.custody.Kind == Product && made != nil && !made.used {
			out = append(out, DeletionToken{Location: held.custody.Location, Token: made.value})
		}
	}
	return out
}

func (r *Registry) DeleteArtifact(workspaceID, id string, reason DeleteReason) (Deletion, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !reason.known() {
		return Deletion{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return Deletion{}, ErrNotFound
	}
	external := r.externalArtifact(workspaceID, ws, id)
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(artifactRecord, id) {
		return Deletion{}, ErrConflict
	}
	held := ws.artifacts[id]
	if held == nil {
		return Deletion{}, ErrNotFound
	}
	if held.state == Deleted {
		if held.reason != reason {
			return Deletion{}, ErrConflict
		}
		return Deletion{Tokens: held.pending()}, nil
	}
	if len(held.bundles) > 0 {
		names := make([]string, 0, len(held.bundles))
		for name := range held.bundles {
			names = append(names, name)
		}
		return Deletion{Blocking: r.listed(names)}, ErrRejected
	}
	if external != ExternalNone {
		return Deletion{}, heldRefusal(external)
	}
	held.tokens = map[string]*token{}
	for _, stored := range held.instances {
		if stored.custody.Kind == Product {
			held.tokens[stored.custody.Location] = &token{value: rand.Text()}
		}
	}
	held.state, held.reason, held.changed = Deleted, reason, ws.now
	return Deletion{Tokens: held.pending()}, nil
}

func (r *Registry) ConsumeDeletion(workspaceID, id string, deletion DeletionToken) error {
	if !r.ready() || !validID(workspaceID) || !validID(id) || !validID(deletion.Location) || !validID(deletion.Token) {
		return ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	if ws.buried(artifactRecord, id) {
		return ErrConflict
	}
	held := ws.artifacts[id]
	if held == nil {
		return ErrNotFound
	}
	made := held.tokens[deletion.Location]
	switch {
	case held.state != Deleted || made == nil || subtle.ConstantTimeCompare([]byte(made.value), []byte(deletion.Token)) != 1:
		return ErrRejected
	case made.used:
		return ErrConflict
	}
	made.used = true
	return nil
}

func (a *artifact) settled() bool {
	for _, made := range a.tokens {
		if !made.used {
			return false
		}
	}
	return true
}

func (r *Registry) Restrict(kind Kind, version, reason string) error {
	if !r.ready() || (kind != Engine && kind != Module) || !validID(version) || !validID(reason) {
		return ErrInvalid
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	key := join(string(kind), version)
	if stored, known := r.restricted[key]; known {
		if stored != reason {
			return ErrConflict
		}
		return nil
	}
	if len(r.restricted) >= r.limits.Restricted {
		return ErrLimit
	}
	r.restricted[key] = reason
	return nil
}

func (r *Registry) barred(a *artifact) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, known := r.restricted[join(string(a.spec.Kind), a.spec.Version)]
	return known
}

func (r *Registry) Artifact(workspaceID, id string) (ArtifactView, error) {
	if !r.ready() || !validID(workspaceID) || !validID(id) {
		return ArtifactView{}, ErrInvalid
	}
	ws := r.find(workspaceID)
	if ws == nil {
		return ArtifactView{}, ErrNotFound
	}
	r.enter(ws)
	defer ws.mu.Unlock()
	held := ws.artifacts[id]
	if held == nil {
		return ArtifactView{}, ErrNotFound
	}
	view := ArtifactView{Spec: held.spec, State: held.state, DeleteReason: held.reason, Restricted: r.barred(held), Bundles: len(held.bundles), Registered: held.registered, Changed: held.changed}
	view.Spec.Links = append([]string(nil), held.spec.Links...)
	for _, stored := range held.instances {
		view.Instances = append(view.Instances, InstanceView{Custody: stored.custody, Lost: stored.lost, Reason: stored.reason, Assurance: stored.assurance})
	}
	return view, nil
}
