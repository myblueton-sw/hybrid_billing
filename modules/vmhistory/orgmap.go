package vmhistory

import (
	"sort"
	"time"
)

const (
	ProposeOrgMap      ProposalKind = "org_map"
	VoidOrgMapProposal ProposalKind = "org_map_void"

	OrganisationUnmapped = "organisation_unmapped"
)

type OrgMap struct {
	ID           string    `json:",omitempty"`
	Key          string    `json:",omitempty"`
	Organization string    `json:",omitempty"`
	From         time.Time `json:",omitempty"`
	To           time.Time `json:",omitempty"`
	Origins      []Origin  `json:",omitempty"`
}

type OrgMapView struct {
	Map   OrgMap
	State State
}

type OrgAnswer string

const (
	OrgKnown       OrgAnswer = "known"
	OrgNotFound    OrgAnswer = "not_found"
	OrgUnavailable OrgAnswer = "dependency_unavailable"
)

type Organisations interface {
	Known(workspaceID, organization string) OrgAnswer
}

type orgMap struct {
	spec   OrgMap
	state  State
	reason VoidReason
}

func (spec OrgMap) canonical() (OrgMap, bool) {
	if !validID(spec.ID) || !validID(spec.Key) || !validID(spec.Organization) || !instant(spec.From) || !spec.To.IsZero() && (!instant(spec.To) || !spec.To.After(spec.From)) || len(spec.Origins) > 0 {
		return OrgMap{}, false
	}
	made := spec
	made.From = spec.From.UTC().Round(0)
	if !spec.To.IsZero() {
		made.To = spec.To.UTC().Round(0)
	}
	if made.From.Unix()%settleGrid != 0 || !made.To.IsZero() && made.To.Unix()%settleGrid != 0 {
		return OrgMap{}, false
	}
	return made, true
}

func (spec OrgMap) copied() OrgMap {
	made := spec
	made.Origins = copyOrigins(spec.Origins)
	return made
}

func (spec OrgMap) overlaps(from, to time.Time) bool {
	return (spec.To.IsZero() || from.Before(spec.To)) && (to.IsZero() || spec.From.Before(to))
}

func (r *Registry) checkMap(home *source, made OrgMap) error {
	if home.maps[made.ID] != nil {
		return ErrConflict
	}
	for _, other := range home.keyed[made.Key] {
		if other.state == Live && other.spec.overlaps(made.From, made.To) {
			return ErrRejected
		}
	}
	if len(home.maps) >= r.limits.Assets {
		return ErrLimit
	}
	return nil
}

func (r *Registry) known(workspaceID, organization string) error {
	if r.replaying.Load() {
		return nil
	}
	port := r.wired().Organisations
	if port == nil {
		return ErrUnavailable
	}
	switch port.Known(workspaceID, organization) {
	case OrgKnown:
		return nil
	case OrgNotFound:
		return ErrNotFound
	}
	return ErrUnavailable
}

func (r *Registry) attemptMap(home *source, p Proposal, made staged, dry bool) ([]reach, error) {
	if p.Kind == ProposeOrgMap {
		if err := r.checkMap(home, made.orgMap); err != nil || dry {
			return nil, err
		}
		stored := made.orgMap
		stored.Origins = []Origin{{Proposal: p.ID}}
		held := &orgMap{spec: stored, state: Live}
		home.maps[stored.ID] = held
		home.keyed[stored.Key] = append(home.keyed[stored.Key], held)
		return nil, nil
	}
	held := home.maps[p.Target]
	switch {
	case held == nil:
		return nil, ErrNotFound
	case held.state == Voided:
		return nil, ErrRejected
	case dry:
		return home.keyReaches(held.spec), nil
	}
	held.state, held.reason = Voided, p.Reason
	return nil, nil
}

func (home *source) keyReaches(spec OrgMap) []reach {
	ids := make([]string, 0, len(home.spans))
	for id := range home.spans {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var out []reach
	for _, id := range ids {
		held := home.spans[id]
		if held.spec.Organization != spec.Key || !spec.overlaps(held.spec.From, held.spec.To) {
			continue
		}
		from, to := later(held.spec.From, spec.From), held.spec.To
		if !spec.To.IsZero() && (to.IsZero() || spec.To.Before(to)) {
			to = spec.To
		}
		out = append(out, reach{asset: held.owner, from: from, to: to})
	}
	return out
}

type mapped struct {
	stretch
	organization string
}

func (home *source) mappedOver(key string, from, to time.Time) ([]mapped, bool) {
	var out []mapped
	var parts []stretch
	for _, held := range home.keyed[key] {
		if held.state != Live || !held.spec.overlaps(from, to) {
			continue
		}
		end := to
		if !held.spec.To.IsZero() {
			end = earlier(end, held.spec.To)
		}
		piece := stretch{from: later(held.spec.From, from), to: end}
		parts = append(parts, piece)
		out = append(out, mapped{stretch: piece, organization: held.spec.Organization})
	}
	return out, union(parts, from, to) == seconds(stretch{from: from, to: to})
}

func (r *Registry) OrgMaps(workspaceID, name, key string) ([]OrgMapView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(key) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil {
		return nil, ErrNotFound
	}
	out := make([]OrgMapView, 0, len(home.keyed[key]))
	for _, held := range home.keyed[key] {
		out = append(out, OrgMapView{Map: held.spec.copied(), State: held.state})
	}
	sort.Slice(out, func(a, b int) bool {
		if !out[a].Map.From.Equal(out[b].Map.From) {
			return out[a].Map.From.Before(out[b].Map.From)
		}
		return out[a].Map.ID < out[b].Map.ID
	})
	return out, nil
}
