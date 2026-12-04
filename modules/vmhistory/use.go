package vmhistory

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	ErrStale     = fmt.Errorf("%w: energy_stale", ErrRejected)
	ErrChargeOff = fmt.Errorf("%w: energy_charge_off", ErrRejected)
)

type RecordRef struct {
	Source      string
	ID          string
	State       AttributionState
	Attribution Attribution
}

func (r *Registry) UsableRecord(workspaceID, name, id string, stated Attribution) (AttributionView, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) || !validID(name) || !validID(id) {
		return AttributionView{}, ErrInvalid
	}
	profile, _ := r.activeProfile()
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	home := sources[name]
	if home == nil || home.records[id] == nil {
		return AttributionView{}, ErrNotFound
	}
	held := home.records[id]
	if held.state != AttributionRecorded {
		return AttributionView{}, ErrStale
	}
	date, err := time.Parse(time.DateOnly, held.spec.Day)
	if err != nil {
		return AttributionView{}, ErrStale
	}
	edges, err := r.dayOf(workspaceID, date)
	switch {
	case errors.Is(err, ErrUnavailable):
		return AttributionView{}, ErrUnavailable
	case err != nil:
		return AttributionView{}, ErrStale
	}
	return usableOf(r.attributionDay(workspaceID, name, home, held.owner, edges), id, stated, profile)
}

func usableOf(day AttributionDay, id string, stated Attribution, profile Profile) (AttributionView, error) {
	if err := temporaryOf(day.Blockers); err != nil {
		return AttributionView{}, err
	}
	switch {
	case day.Record == nil || day.Record.ID != id:
		return AttributionView{}, ErrStale
	case contentOf(day.Record.Attribution) != contentOf(stated) || day.Record.Attribution.Revision != stated.Revision || day.Record.Attribution.UseExpected != stated.UseExpected:
		return AttributionView{}, ErrStale
	case !day.Record.Attribution.UseExpected || profile.EnergyCharge != "on":
		return AttributionView{}, ErrChargeOff
	}
	return *day.Record, nil
}

func (r *Registry) EnergyCharged() bool {
	if _, built := r.tick(); !built {
		return false
	}
	profile, number := r.activeProfile()
	return number > 0 && profile.EnergyCharge == "on"
}

func (r *Registry) Records(workspaceID string) ([]RecordRef, error) {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return nil, ErrInvalid
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	var out []RecordRef
	for name, home := range sources {
		for id, held := range home.records {
			out = append(out, RecordRef{Source: name, ID: id, State: held.state, Attribution: held.spec.copied()})
		}
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].Source != out[b].Source {
			return out[a].Source < out[b].Source
		}
		return out[a].ID < out[b].ID
	})
	return out, nil
}

func (r *Registry) RecordMark(workspaceID string) int {
	if _, built := r.tick(); !built || !validID(workspaceID) {
		return -1
	}
	sources, unlock := r.enter(workspaceID)
	defer unlock()
	count := 0
	for _, home := range sources {
		count += len(home.records)
	}
	return count
}
