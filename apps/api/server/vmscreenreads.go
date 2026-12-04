package server

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

func vmSourceRows(sources []vmhistory.SourceView) []any {
	rows := vmList(sources)
	for index, source := range sources {
		if row, shaped := rows[index].(map[string]any); shaped {
			row["synthetic"] = strings.HasPrefix(source.Name, connectors.VCenterSimulatorProvider+":")
		}
	}
	return rows
}

func (s *Server) vmBillingZone(registry *vmhistory.Registry, workspace string) (string, map[string]any, error) {
	zones, err := registry.Zones(workspace)
	if errors.Is(err, vmhistory.ErrNotFound) {
		return vmhistory.DefaultZone, map[string]any{}, nil
	}
	if err != nil {
		return "", nil, err
	}
	now, zone, next := s.clock(), vmhistory.DefaultZone, map[string]any{}
	for _, view := range zones {
		switch {
		case view.State == vmhistory.ZoneProposed:
		case view.Change.From.After(now):
			if len(next) > 0 {
				return zone, next, nil
			}
			next = map[string]any{"zone": view.Change.Zone, "from": view.Change.From.UTC().Format(time.RFC3339)}
		default:
			zone = view.Change.Zone
		}
	}
	return zone, next, nil
}

func vmAttributionRows(days []vmhistory.AttributionDay) []any {
	rows := vmList(days)
	for index, day := range days {
		row, _ := rows[index].(map[string]any)
		for name, held := range map[string]*vmhistory.AttributionView{"record": day.Record, "frozen": day.Frozen} {
			if shaped, ok := row[name].(map[string]any); ok && held != nil {
				shaped["digest"] = vmDigest(held.Attribution)
			}
		}
	}
	return rows
}

func vmFamilyOf(kind vmhistory.ProposalKind) string {
	for family, kinds := range vmFamilyKinds {
		if slices.Contains(kinds, kind) {
			return family
		}
	}
	return ""
}

func vmPendingRow(view vmhistory.ProposalView) map[string]any {
	row := map[string]any{"family": vmFamilyOf(view.Proposal.Kind), "kind": string(view.Proposal.Kind), "proposal": view.Proposal.ID, "proposer": view.Proposer,
		"proposed": view.Proposed.UTC().Format(time.RFC3339), "digest": vmDigest(view.Proposal), "asset": "", "day": "", "summary": map[string]any{}, "stated": vmBody(view.Proposal)}
	if stated := view.Proposal.Aggregate; stated != nil {
		row["asset"], row["day"] = stated.Asset, stated.Day
		if result := stated.Result; result != nil {
			row["summary"] = map[string]any{"configuration_result": result.Configuration.Result, "configuration_reasons": append([]string{}, result.Configuration.Reasons...),
				"energy_result": result.Energy.Result, "energy_reasons": append([]string{}, result.Energy.Reasons...), "revision": stated.Revision, "supersedes": stated.Supersedes}
		}
	}
	return row
}

func (s *Server) readVMProposals(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "family", "after", "limit")
	if !ok {
		return
	}
	family := r.URL.Query().Get("family")
	after, limit, paged := readPage(r, min(vmReadPage, s.cfg.Access.VMPage))
	if _, known := vmFamilyKinds[family]; !paged || family != "" && !known {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	source := r.PathValue("source")
	sources, err := registry.Sources(workspace)
	if err == nil && !slices.ContainsFunc(sources, func(view vmhistory.SourceView) bool { return view.Name == source }) {
		err = vmhistory.ErrNotFound
	}
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	pending, err := registry.PendingProposals(workspace)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	views := []vmhistory.ProposalView{}
	for _, item := range pending {
		if item.Source != source {
			continue
		}
		view, err := registry.ProposalOf(workspace, source, item.ID)
		if err != nil {
			vmReadFailure(w, err, request)
			return
		}
		if owner := vmFamilyOf(view.Proposal.Kind); view.State == vmhistory.ProposalPending && owner != "" && (family == "" || owner == family) {
			views = append(views, view)
		}
	}
	rows := []any{}
	for _, view := range vmSlice(views, after, limit) {
		rows = append(rows, vmPendingRow(view))
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"proposals": rows, "total": len(views), "after": after, "limit": limit, "server_revision": s.Revision()})
}

func vmFamilyNames() []string {
	names := []string{}
	for family := range vmFamilyKinds {
		names = append(names, family)
	}
	slices.Sort(names)
	return names
}
