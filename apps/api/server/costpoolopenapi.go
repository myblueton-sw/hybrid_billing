package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func costPoolDocument(paths, reads map[string]any) {
	for command, rule := range costPoolSeparation {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-separation"] = rule
		}
	}
	for command, shape := range costPoolBodies {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-body-json"] = shape
		}
	}
	for path, entry := range costPoolReadPaths() {
		reads[path] = entry
	}
}

func costPoolReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	rights := []string{}
	for _, right := range costPoolReadRights {
		rights = append(rights, string(right))
	}
	entry := func(operation, description, query, bounds string, params []any) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the cost pool journal is absent, has failed or does not restore; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query, "x-detail-bounds": bounds,
			"x-scope":       "the session's workspace only; another workspace's pool and a missing pool answer the same 404 body, which differs only in request_id",
			"x-money":       "every amount, weight, cap and quantity is an exact decimal string; idle and unattributed are always present once figures exist, 0 when no target carries them",
			"x-calculation": "calculation.state is ready when the approval is recorded and figures exist, not_ready for a draft, withdrawn for a withdrawn version; reasons name what blocks a draft: no_cost_components, amount_not_known, asset_without_component, basis_not_set, weight_not_known, total_not_multiple_of_quantum, overlaps_current_version, named_version_superseded, power_scope_missing (a power cost without covers), asset_not_cited (an asset copy or schedule entry that is no longer the approved one, or an entry that backs another current version), else approval_not_recorded; approval_not_recorded does not check the document retention, which approve still may refuse with document_retention_short",
			"responses":     responses}}
	}
	return map[string]any{
		"/cost-pools": entry("cost_pools", "the workspace's cost pools in identifier order, each with its version rows (version, period_start, period_end, state, superseded, standing, calculation), latest, currency, owner and calculation of the latest version, total, idle and unattributed of the latest version only when its calculation is ready, else null; and current_approved: when the latest version is not itself current but another version is (for example a draft that supersedes an approved version), that current version's version, period_start, period_end, total, idle and unattributed, else null",
			"after at most once and not empty; any other parameter is 422 invalid_request",
			"pages of at most 100 pools; next names the last pool of a page that has more, and after=next returns the following page; an after that names no pool is 422 invalid_request; at most 100 versions per pool",
			[]any{map[string]any{"name": costPoolReadAfter, "in": "query", "required": false, "schema": text}}),
		"/cost-pools/{id}": entry("cost_pools.detail", "the pool's version rows and one version (the latest, or the one named by version) with spec and covers, state, standing, opener, writers, approval (null until recorded), calculation with reasons and blockers, assets, components, basis with targets, figures (total, by_kind, pool_level, by_grade, by_bearer, idle, unattributed, rounding, residual, residual_target), shares, asset_sums and share uses; and registered_assets of the pool with the approved and pending revision and their schedule entries",
			"version at most once, a positive integer; any other parameter is 422 invalid_request",
			"one version with at most 100 assets, 200 components and 100 targets; a version that does not exist is the same 404 as a missing pool",
			[]any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}, map[string]any{"name": costPoolReadVersion, "in": "query", "required": false, "schema": map[string]any{"type": "integer", "minimum": 1}}}),
	}
}
