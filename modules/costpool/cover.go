package costpool

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	ErrCoverIncomplete   = fmt.Errorf("%w: cover_incomplete", ErrRejected)
	ErrCoverInOtherPool  = fmt.Errorf("%w: cover_in_other_pool", ErrRejected)
	ErrPowerScopeMissing = fmt.Errorf("%w: power_scope_missing", ErrRejected)
	ErrGradeUncited      = fmt.Errorf("%w: grade_uncited", ErrInvalid)
)

type Inventory interface {
	Hosts(workspaceID, source string, from, to time.Time) ([]string, bool)
}

func (r *Registry) UseInventory(port Inventory) error {
	defer r.leave()
	if !r.enter() || nilPort(port) {
		return ErrInvalid
	}
	if r.inventory != nil {
		return ErrConflict
	}
	r.inventory = port
	return nil
}

func nilPort(port Inventory) bool {
	if port == nil {
		return true
	}
	value := reflect.ValueOf(port)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}

func cited(source string) bool {
	for _, prefix := range []string{ClaimPrefix, DocumentForm} {
		if rest, found := strings.CutPrefix(source, prefix); found {
			return validID(rest)
		}
	}
	return false
}

func (r *Registry) covers(stated []Cover) ([]Cover, []string, error) {
	if len(stated) > r.limits.Covers {
		return nil, nil, ErrLimit
	}
	out := make([]Cover, 0, len(stated))
	for _, cover := range stated {
		host := cover.Kind == HostCover
		if cover.Kind != VCenterSource && !host && cover.Kind != HawkEyeSource || !validID(cover.Source) || host != (cover.ID != "") || host && !validID(cover.ID) ||
			cover.Kind == HawkEyeSource && len(cover.Excluding) > 0 {
			return nil, nil, ErrInvalid
		}
		if len(cover.Excluding) > r.limits.Hosts {
			return nil, nil, ErrLimit
		}
		cover.Excluding = slices.Clone(cover.Excluding)
		sort.Strings(cover.Excluding)
		for index, excluded := range cover.Excluding {
			if !validID(excluded) || excluded == cover.ID || index > 0 && cover.Excluding[index-1] == excluded {
				return nil, nil, ErrInvalid
			}
		}
		out = append(out, cover)
	}
	sort.Slice(out, func(a, b int) bool {
		x, y := out[a], out[b]
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		if x.Source != y.Source {
			return x.Source < y.Source
		}
		return x.ID < y.ID
	})
	prints := []string{}
	for index, cover := range out {
		if index > 0 && out[index-1].Kind == cover.Kind && out[index-1].Source == cover.Source && out[index-1].ID == cover.ID {
			return nil, nil, ErrInvalid
		}
		prints = append(prints, string(cover.Kind), cover.Source, cover.ID, strconv.Itoa(len(cover.Excluding)))
		prints = append(prints, cover.Excluding...)
	}
	if len(out) == 0 {
		return nil, nil, nil
	}
	return out, append([]string{"covers"}, prints...), nil
}

func (r *Registry) complete(workspaceID string, spec Spec) error {
	for _, cover := range spec.Covers {
		if cover.Kind != HostCover {
			continue
		}
		if r.inventory == nil {
			return ErrCoverIncomplete
		}
		hosts, known := r.inventory.Hosts(workspaceID, cover.Source, spec.PeriodStart, spec.PeriodEnd)
		if !known {
			return ErrCoverIncomplete
		}
		if len(hosts) > r.limits.Hosts {
			return ErrLimit
		}
		for _, host := range hosts {
			if host != cover.ID && !slices.Contains(cover.Excluding, host) {
				return ErrCoverIncomplete
			}
		}
	}
	return nil
}

func overlapping(a, b Cover) bool {
	switch {
	case a.Source != b.Source:
		return false
	case a.Kind == HawkEyeSource || b.Kind == HawkEyeSource:
		return a.Kind == b.Kind
	case a.Kind == VCenterSource || b.Kind == VCenterSource:
		return true
	}
	return a.ID == b.ID
}

func (r *Registry) claimedElsewhere(workspaceID, name string, spec Spec) bool {
	for other, home := range r.workspaces[workspaceID] {
		if other == name {
			continue
		}
		for _, held := range home.versions {
			if held.state == Withdrawn || !held.spec.PeriodStart.Before(spec.PeriodEnd) || !spec.PeriodStart.Before(held.spec.PeriodEnd) {
				continue
			}
			for _, mine := range spec.Covers {
				for _, theirs := range held.spec.Covers {
					if overlapping(mine, theirs) {
						return true
					}
				}
			}
		}
	}
	return false
}

func (held *version) powered() bool {
	for _, made := range held.components {
		if made.spec.Kind == PowerCost {
			return true
		}
	}
	return false
}

func (cover Cover) reaches(source, host string) bool {
	switch {
	case cover.Source != source:
		return false
	case host == "":
		return true
	case cover.Kind == VCenterSource:
		return !slices.Contains(cover.Excluding, host)
	}
	return cover.ID == host || !slices.Contains(cover.Excluding, host)
}

func (r *Registry) Covered(workspaceID, source, host string, from, to time.Time) (string, error) {
	defer r.leave()
	if !r.enter() || !validID(workspaceID) || !validID(source) || host != "" && !validID(host) || !whole(from, to) {
		return "", ErrInvalid
	}
	for _, home := range r.workspaces[workspaceID] {
		for _, held := range home.versions {
			if held.state == Withdrawn || !held.powered() || !held.spec.PeriodStart.Before(to) || !from.Before(held.spec.PeriodEnd) {
				continue
			}
			for _, cover := range held.spec.Covers {
				if cover.reaches(source, host) {
					return Covered, nil
				}
			}
		}
	}
	return NotCovered, nil
}

func copyCovers(covers []Cover) []Cover {
	if covers == nil {
		return nil
	}
	out := make([]Cover, len(covers))
	for index, cover := range covers {
		cover.Excluding = slices.Clone(cover.Excluding)
		out[index] = cover
	}
	return out
}

func (r *Registry) auditCovers(workspaceID string, pools map[string]*pool) error {
	for name, home := range pools {
		for number, held := range home.versions {
			if held.recorded && held.powered() && len(held.spec.Covers) == 0 {
				return fmt.Errorf("%s/%s/%d: a recorded power cost without covers", workspaceID, name, number)
			}
			if held.state != Withdrawn && r.claimedElsewhere(workspaceID, name, held.spec) {
				return fmt.Errorf("%s/%s/%d: a cover overlaps another pool", workspaceID, name, number)
			}
			for _, made := range held.components {
				if made.spec.Target != "" && held.recorded && !held.directShare(made.spec.Target) {
					return fmt.Errorf("%s/%s/%d: a direct cost without its share", workspaceID, name, number)
				}
			}
		}
	}
	return nil
}

func (held *version) directShare(target string) bool {
	for _, share := range held.shares {
		if share.Target == target {
			return share.Bearer == Organization && share.Direct != ""
		}
	}
	return false
}
