package intake

import (
	"fmt"
	"sort"
	"time"
)

type Held struct {
	WorkspaceID string
	Subject     Subject
	Artifact    string
	Bytes       string
	Collection  string
	Manifest    uint64
}

type Evicted struct {
	Artifacts int
	Manifests int
}

type Tombstone struct {
	ID      string
	Bytes   string
	Digest  string
	State   State
	Evicted time.Time
}

func expired(at, now time.Time, keep time.Duration) bool {
	return !now.Before(at.Add(keep))
}

func (r *Registry) Evict(now time.Time, unsealed, retention time.Duration, keep func(Held) bool) (Evicted, error) {
	if _, ok := r.now(); !ok || now.IsZero() || unsealed <= 0 || retention <= 0 || keep == nil {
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
	for _, id := range ids {
		ws := r.locked(id)
		if ws == nil {
			continue
		}
		err := r.sweep(ws, id, now, unsealed, retention, keep, &out)
		ws.mu.Unlock()
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func (r *Registry) sweep(ws *workspace, id string, now time.Time, unsealed, retention time.Duration, keep func(Held) bool, out *Evicted) error {
	referenced := map[string]bool{}
	var gone []Held
	for at, sub := range ws.subjects {
		for index, held := range sub.manifests {
			if held.gone {
				continue
			}
			if index < len(sub.manifests)-1 && expired(held.superseded, now, retention) && !keep(Held{WorkspaceID: id, Subject: at, Manifest: held.view.Number}) {
				sub.manifests[index] = &manifest{view: ManifestView{Subject: at, Number: held.view.Number, Evicted: true, Records: held.view.Records,
					Content: held.view.Content, Attribution: held.view.Attribution, At: held.view.At, Evaluation: held.view.Evaluation}, gone: true}
				sub.evicted++
				out.Manifests++
				gone = append(gone, Held{WorkspaceID: id, Subject: at, Manifest: held.view.Number})
				continue
			}
			for _, record := range held.records {
				referenced[record.Artifact] = true
			}
		}
	}
	doomed := map[*artifact]bool{}
	for name, a := range ws.artifacts {
		var limit time.Duration
		if a.spec.Subject.Purpose == PurposeVMHistory {
			continue
		}
		switch a.state {
		case Staging, Rejected, Inconsistent, Abandoned:
			limit = unsealed
		case Retired:
			limit = retention
		default:
			continue
		}
		if referenced[name] || !expired(a.changed, now, limit) {
			continue
		}
		if keep(Held{WorkspaceID: id, Subject: a.spec.Subject, Artifact: name, Bytes: a.spec.Bytes, Collection: a.spec.Collection}) {
			continue
		}
		doomed[a] = true
	}
	for _, a := range ws.artifacts {
		if a.original != nil && !doomed[a] {
			delete(doomed, a.original)
		}
	}
	for a := range doomed {
		r.drop(ws, a)
		delete(ws.artifacts, a.spec.ID)
		r.artifacts.Add(-1)
		ws.gone[a.spec.ID] = Tombstone{ID: a.spec.ID, Bytes: a.spec.Bytes, Digest: a.digest, State: a.state, Evicted: now}
		doc := ws.documents[a.spec.Document]
		kept := doc.artifacts[:0]
		for _, other := range doc.artifacts {
			if other != a {
				kept = append(kept, other)
			}
		}
		doc.artifacts = kept
		out.Artifacts++
		gone = append(gone, Held{WorkspaceID: id, Artifact: a.spec.ID})
	}
	if len(gone) == 0 {
		return nil
	}
	sort.Slice(gone, func(i, j int) bool {
		if gone[i].Artifact != gone[j].Artifact {
			return gone[i].Artifact < gone[j].Artifact
		}
		if gone[i].Subject != gone[j].Subject {
			return fmt.Sprint(gone[i].Subject) < fmt.Sprint(gone[j].Subject)
		}
		return gone[i].Manifest < gone[j].Manifest
	})
	return r.note(Op{Kind: OpEvict, At: now, Unsealed: unsealed, Retention: retention, Gone: gone})
}

func (r *Registry) Tombstone(workspaceID, id string) (Tombstone, error) {
	if _, ok := r.now(); !ok || !validID(workspaceID) || !validID(id) {
		return Tombstone{}, ErrInvalid
	}
	ws := r.locked(workspaceID)
	if ws == nil {
		return Tombstone{}, ErrNotFound
	}
	defer ws.mu.Unlock()
	held, gone := ws.gone[id]
	if !gone {
		return Tombstone{}, ErrNotFound
	}
	return held, nil
}

func (r *Registry) Fits(limits Limits) error {
	if _, ok := r.now(); !ok || !limits.valid() {
		return ErrInvalid
	}
	if r.artifacts.Load() > int64(limits.TotalArtifacts) || r.records.Load() > int64(limits.TotalRecords) {
		return ErrLimit
	}
	r.mu.Lock()
	spaces := make([]*workspace, 0, len(r.workspaces))
	for _, ws := range r.workspaces {
		spaces = append(spaces, ws)
	}
	r.mu.Unlock()
	for _, ws := range spaces {
		ws.mu.Lock()
		over := len(ws.artifacts)-ws.windows > limits.Artifacts || ws.windows > limits.VMHistoryArtifacts || ws.records > limits.Records
		for _, sub := range ws.subjects {
			over = over || len(sub.manifests)-sub.evicted > limits.Manifests
		}
		ws.mu.Unlock()
		if over {
			return ErrLimit
		}
	}
	return nil
}
