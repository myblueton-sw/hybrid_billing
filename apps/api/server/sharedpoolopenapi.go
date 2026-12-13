package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func sharedPoolDocument(paths, reads map[string]any) {
	for command, rule := range sharedPoolSeparation {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-separation"] = rule
		}
	}
	for command, shape := range sharedPoolBodies {
		if item, ok := paths["/commands/"+command].(map[string]any); ok {
			item["post"].(map[string]any)["x-body-json"] = shape
		}
	}
	for path, entry := range sharedPoolReadPaths() {
		reads[path] = entry
	}
}

func sharedPoolReadPaths() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	rights := []string{}
	for _, right := range sharedPoolReadRights {
		rights = append(rights, string(right))
	}
	entry := func(operation, description, query, bounds string, params []any) map[string]any {
		responses := map[string]any{"200": map[string]any{"description": description},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable))}
		responses["503"].(map[string]any)["description"] = "dependency_unavailable while the shared pool journal is absent, has failed or does not restore; authority_unavailable"
		return map[string]any{"get": map[string]any{"operationId": operation, "x-admission": rights, "x-admission-rule": "any one of the listed installation rights in the session's workspace", "x-kind": gate.InstallationKind,
			"parameters": params, "x-session": true, "x-csrf": true, "x-query": query, "x-detail-bounds": bounds,
			"x-scope":        "the session's workspace only; another workspace's pool and a missing pool answer the same 404 body, which differs only in request_id",
			"x-money":        "every amount, weight and capacity is an exact decimal string in the version's currency; amounts are never summed across currencies or versions",
			"x-conservation": "conservation is present only when the run's amounts are calculated (calculation.state ready, review, or withdrawn after publication), else null; it states the version's currency, total (the version's pool amount), allocated (the sum of shares to staged targets), unallocated (the sum of residual shares: unused capacity, rounding, common cost to the residual bearer or a recorded settlement), by_bearer, and balanced, which is true exactly when allocated plus unallocated equals total",
			"x-calculation":  "calculation.state is ready for a published run, review for a sealed chargeback run awaiting review (review_pending) or publication (publication_pending), with its amounts shown for the review, not_ready with reasons chunks_missing, seal_pending, a hold (weight_not_known, zero_denominator, over_capacity, attribution_mismatch) with settlement_pending when a settlement awaits approval, or publication_pending for a sealed showback or simulation run, whose amounts the module reveals only at publication; withdrawn with the withdraw reason",
			"responses":      responses}}
	}
	return map[string]any{
		"/shared-pools": entry("shared_pools", "the workspace's shared pools in identifier order, each with its latest version row (version, currency, period_start, period_end, total, algorithm, opener, approver, approval: awaiting_approval, approved or simulation_only), the number of versions, the latest version's run rows (id, purpose, state, was_published, calculation; conservation is null in the list) and chargebacks: every currently published chargeback run of the pool in period order with its version, run, period and conservation",
			"after at most once and not empty; any other parameter is 422 invalid_request",
			"pages of at most 100 pools; next names the last pool of a page that has more, and after=next returns the following page; an after that names no pool is 422 invalid_request; at most 100 versions and 50 runs per version",
			[]any{map[string]any{"name": sharedPoolReadAfter, "in": "query", "required": false, "schema": text}}),
		"/shared-pools/{id}": entry("shared_pools.detail", "the pool's version rows, one version (the latest, or the one named by version) with quantum, denominator, capacity, residual_bearer, steps and every run row with calculation and conservation; and run: the run named by run, else the version's published chargeback run, else null, with staging counts, hold, steps, pending and settled settlements, review (reviewer, digest, current_chargeback and per-target differences while a chargeback awaits publication), publisher, digest, supersedes, superseded_by, withdrawal, residual, shares (each with step, target, bearer, weight, amount and residual), per-target totals once published and share uses",
			"version at most once, a positive integer; run at most once, an identifier; any other parameter is 422 invalid_request",
			"one version with at most 50 runs and one run with at most 1000 targets; a version or run that does not exist is the same 404 as a missing pool",
			[]any{map[string]any{"name": "id", "in": "path", "required": true, "schema": text}, map[string]any{"name": sharedPoolReadVersion, "in": "query", "required": false, "schema": map[string]any{"type": "integer", "minimum": 1}},
				map[string]any{"name": sharedPoolReadRun, "in": "query", "required": false, "schema": text}}),
	}
}
