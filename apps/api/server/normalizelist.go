package server

import (
	"net/http"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

func verdictResult(v *normalize.Verdict) string {
	if v == nil {
		return ""
	}
	return v.Result
}

func (s *Server) readNormalizationRuns(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, ok := s.intakeReader(w, r, gate.NormalizeRights(), "provider", "scope", "period", "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, intakeReadPage)
	q := r.URL.Query()
	named := 0
	for _, name := range []string{"provider", "scope", "period"} {
		if q.Get(name) != "" {
			named++
		}
	}
	if !ok || named != 0 && named != 3 {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	normal := s.chargeProducer.normal
	live, gone, err := normal.RunIDs(workspace)
	if err != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	type listed struct {
		row    map[string]any
		opened string
		id     string
	}
	var out []listed
	for _, id := range live {
		view, err := normal.Run(workspace, id)
		if err != nil {
			continue
		}
		if named == 3 && (view.Spec.Mapping.Provider != q.Get("provider") || view.Spec.Input.Scope != q.Get("scope") || view.Spec.Input.Period != q.Get("period")) {
			continue
		}
		standing, _ := normal.Standing(workspace, id)
		out = append(out, listed{id: id, opened: intakeTime(view.Opened), row: map[string]any{"run": id, "evicted": false, "state": string(view.State), "standing": string(standing),
			"model": string(view.Model), "provider": view.Spec.Mapping.Provider, "source_version": view.Spec.Mapping.SourceVersion, "revision": view.Spec.Revision,
			"scope": view.Spec.Input.Scope, "period": view.Spec.Input.Period, "manifest": view.Spec.Input.Manifest, "rows": view.Spec.Rows, "checked": view.Checked,
			"normal": view.Normal, "errors": view.Errors, "quarantined": view.Quarantined, "format": verdictResult(view.Format), "billing": verdictResult(view.Billing),
			"opener": view.Spec.Opener, "opened": intakeTime(view.Opened), "changed": intakeTime(view.Changed)}})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].opened != out[j].opened {
			return out[i].opened > out[j].opened
		}
		return out[i].id < out[j].id
	})
	if named == 0 {
		for _, id := range gone {
			stone, err := normal.Tombstone(workspace, id)
			if err != nil {
				continue
			}
			out = append(out, listed{id: id, row: map[string]any{"run": id, "evicted": true, "state": string(stone.State), "format": stone.Format, "billing": stone.Billing,
				"checked": stone.Checked, "normal": stone.Normal, "errors": stone.Errors, "quarantined": stone.Quarantined, "counted": stone.Counted, "superseded": stone.Superseded,
				"print": stone.Print, "evicted_at": intakeTime(stone.Evicted)}})
		}
	}
	rows := []any{}
	for index := after; index < len(out) && index < after+limit; index++ {
		rows = append(rows, out[index].row)
	}
	page := map[string]any{"total": len(out), "after": after, "limit": limit}
	if after+limit < len(out) {
		page["next"] = after + limit
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"revision": s.Revision(), "target": s.chargeProducer.target.ID, "sync": map[string]any{"rows": s.cfg.Access.NormalizeSyncRows,
		"mib": s.cfg.Access.NormalizeSyncMiB}, "page": page, "runs": rows})
}

func normalizeListPath(read func(string, string, []any) map[string]any, query func(...string) []any) map[string]any {
	return map[string]any{"/normalization/runs": read("normalization_runs.list",
		"runs of the caller's workspace, newest first, optionally of one subject (provider, scope and period together); without a subject, evicted runs follow as tombstones; with the revision, the target and the synchronous caps",
		query("provider", "scope", "period", "after", "limit"))}
}
