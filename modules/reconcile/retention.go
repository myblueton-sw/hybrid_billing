package reconcile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"sort"
	"time"
)

var ErrEvicted = errors.New("the run was evicted and its id is not reused")

type Held struct {
	WorkspaceID string
	Run         string
	Subject     Subject
	State       State
	Superseded  bool
	Version     int
	Document    *DocumentLink
	Changed     time.Time
}

type Tombstone struct {
	ID         string
	Print      string
	Subject    Subject
	Version    int
	State      State
	WasClosed  bool
	Verdict    string
	VoidReason VoidReason
	Corrected  bool
	Superseded bool
	Total      string
	Cost       string
	Internal   string
	Explained  string
	Residual   string
	Parts      int
	Lines      int
	Unchecked  int
	Closes     int
	Reconciled bool
	Counted    bool
	Rows       int
	Digest     string
	Artifact   string
	Content    string
	Sealed     bool
	Opened     time.Time
	Changed    time.Time
	Evicted    time.Time
}

type Evicted struct {
	Runs  int
	Parts int
	Lines int
}

func (ws *workspace) missing(id string) error {
	if _, gone := ws.gone[id]; gone {
		return ErrEvicted
	}
	return ErrNotFound
}

func (ws *workspace) protected(held *run) bool {
	switch {
	case held.state == Open, held.billing != nil, held.pool != nil, ws.voids[held.spec.ID] != nil:
		return true
	case held.state != Voided && !ws.superseded(held):
		return true
	case held.spec.Basis == ProviderDocument && ws.pending[held.document] != nil:
		return true
	}
	return false
}

func (held *run) due(now time.Time, retention time.Duration) bool {
	return (held.state == Closed || held.state == Voided) && !now.Before(held.changed.Add(retention))
}

func (held *run) artifacts() []string {
	var out []string
	if held.billing != nil {
		out = append(out, held.billing.artifact)
	}
	if held.link != nil {
		out = append(out, held.link.Artifact)
	}
	return out
}

type candidate struct {
	held      Held
	artifacts []string
}

func (r *Registry) Evict(now time.Time, retention time.Duration, keep func(Held) bool) (Evicted, error) {
	if _, err := r.tick(); err != nil {
		return Evicted{}, err
	}
	if now.IsZero() || retention <= 0 || keep == nil {
		return Evicted{}, ErrInvalid
	}
	r.mu.Lock()
	ids := make([]string, 0, len(r.workspaces))
	for id := range r.workspaces {
		ids = append(ids, id)
	}
	r.mu.Unlock()
	sort.Strings(ids)
	var out Evicted
	var refused error
	for _, id := range ids {
		chosen, err := r.choose(id, now, retention, keep)
		if errors.Is(err, ErrInputsUnavailable) {
			refused = err
			continue
		}
		if err != nil {
			return out, err
		}
		if err := r.bury(id, chosen, now, retention, &out); err != nil {
			return out, err
		}
	}
	return out, refused
}

func (r *Registry) choose(workspaceID string, now time.Time, retention time.Duration, keep func(Held) bool) ([]string, error) {
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil, nil
	}
	var due []candidate
	for id, held := range ws.runs {
		if !held.due(now, retention) || ws.protected(held) {
			continue
		}
		made := Held{WorkspaceID: workspaceID, Run: id, Subject: held.stated(), State: held.state, Superseded: ws.superseded(held), Version: held.version, Changed: held.changed}
		if held.link != nil {
			copied := *held.link
			made.Document = &copied
		}
		due = append(due, candidate{held: made, artifacts: held.artifacts()})
	}
	ws.mu.Unlock()
	sort.Slice(due, func(i, j int) bool { return due[i].held.Run < due[j].held.Run })
	box := r.bundles.Load()
	var chosen []string
	for _, next := range due {
		ready, err := r.Readiness(workspaceID, next.held.Run)
		if errors.Is(err, ErrNotFound) || errors.Is(err, ErrEvicted) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if ready.Verdict == Ready {
			continue
		}
		if box != nil && len(next.artifacts) > 0 {
			cited, err := box.sealed.Cited(workspaceID, next.artifacts)
			if err != nil {
				return nil, ErrInputsUnavailable
			}
			if cited {
				continue
			}
		}
		if !keep(next.held) {
			chosen = append(chosen, next.held.Run)
		}
	}
	return chosen, nil
}

func (held *run) stated() Subject {
	s := held.spec
	return Subject{Basis: s.Basis, Issuer: s.Issuer, Account: s.Account, Document: s.Document, Revision: s.Revision, Currency: s.Currency, Customer: s.Customer, Period: s.Period, Charge: s.Charge, Pool: s.Pool}
}

func (r *Registry) bury(workspaceID string, chosen []string, now time.Time, retention time.Duration, out *Evicted) error {
	if len(chosen) == 0 {
		return nil
	}
	at, err := r.tick()
	if err != nil {
		return err
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return nil
	}
	defer ws.mu.Unlock()
	var gone []string
	for _, id := range chosen {
		if held := ws.runs[id]; held != nil && held.due(now, retention) && !ws.protected(held) {
			gone = append(gone, id)
		}
	}
	if len(gone) == 0 {
		return nil
	}
	if err := r.entomb(ws, gone, at, out); err != nil {
		return err
	}
	return r.note(Op{Kind: OpEvict, At: at, Workspace: workspaceID, Gone: gone})
}

func (r *Registry) entomb(ws *workspace, gone []string, at time.Time, out *Evicted) error {
	for index, id := range gone {
		held := ws.runs[id]
		if held == nil || ws.protected(held) || index > 0 && gone[index-1] >= id {
			return errors.New("an evicted run is missing, protected or repeated")
		}
	}
	for _, id := range gone {
		held := ws.runs[id]
		ws.gone[id] = ws.tombstone(held, at)
		if ws.subjects[held.subject] == held {
			delete(ws.subjects, held.subject)
			ws.retired[held.subject] = id
		}
		ws.release(held)
		if held.spec.Basis == ProviderDocument {
			ws.byDoc[held.document] = slices.DeleteFunc(ws.byDoc[held.document], func(other *run) bool { return other == held })
			ws.buried[held.document] = append(ws.buried[held.document], id)
		}
		out.Runs++
		out.Parts += len(held.parts)
		out.Lines += len(held.lines)
		delete(ws.runs, id)
		delete(ws.decided, id)
		r.runs.Add(-1)
	}
	return nil
}

func (ws *workspace) tombstone(held *run, at time.Time) Tombstone {
	sum := sha256.Sum256([]byte(held.print))
	stone := Tombstone{ID: held.spec.ID, Print: hex.EncodeToString(sum[:]), Subject: held.stated(), Version: held.version, State: held.state, WasClosed: held.wasClosed, Verdict: held.verdict,
		VoidReason: held.reason, Corrected: held.reason == WrongRevision, Superseded: ws.superseded(held), Total: held.spec.Total, Cost: held.spec.Cost, Parts: len(held.parts),
		Lines: len(held.lines), Unchecked: held.unchecked(), Closes: len(held.closes), Reconciled: held.reconciled(), Sealed: held.sealed(), Opened: held.opened, Changed: held.changed, Evicted: at}
	if held.residual != nil {
		stone.Internal, stone.Explained, stone.Residual = held.internal.text(), held.explained.text(), held.residual.text()
	}
	if held.counted != nil {
		stone.Counted, stone.Rows, stone.Digest = true, held.counted.Rows, held.counted.Digest
	}
	if held.link != nil {
		stone.Artifact, stone.Content = held.link.Artifact, held.link.Content
	}
	return stone
}

func (r *Registry) Tombstone(workspaceID, id string) (Tombstone, error) {
	if _, err := r.tick(); err != nil {
		return Tombstone{}, err
	}
	if !validID(workspaceID) || !validID(id) {
		return Tombstone{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Tombstone{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	stone, gone := ws.gone[id]
	if !gone {
		return Tombstone{}, ErrNotFound
	}
	return stone, nil
}

func (r *Registry) replayEvict(op Op) error {
	at, err := r.tick()
	if err != nil {
		return err
	}
	if !validID(op.Workspace) || op.ID != "" || len(op.Gone) == 0 {
		return ErrInvalid
	}
	ws := r.locked(op.Workspace)
	if ws == nil {
		return ErrNotFound
	}
	defer ws.mu.Unlock()
	var out Evicted
	return r.entomb(ws, op.Gone, at, &out)
}
