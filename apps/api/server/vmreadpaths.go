package server

import (
	"strconv"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func vmReadPaths() map[string]any {
	rights := []string{}
	for _, right := range gate.VMHistoryRights() {
		rights = append(rights, string(right))
	}
	parameter := func(name, in, kind string, required bool) map[string]any {
		schema := map[string]any{"type": "string"}
		switch kind {
		case "limit":
			schema = map[string]any{"type": "integer", "minimum": 1, "maximum": vmReadPage, "default": vmReadPage}
		case "date-time", "date":
			schema["format"] = kind
		}
		return map[string]any{"name": name, "in": in, "required": required, "schema": schema}
	}
	source, id := parameter("source", "path", "", true), parameter("id", "path", "", true)
	after, limit := parameter("after", "query", "", false), parameter("limit", "query", "limit", false)
	read := func(operation, description string, parameters []any, installation bool) map[string]any {
		tenant := "the workspace comes from the session; another workspace's source, asset or host answers 404 exactly as a missing one"
		forbidden := readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied))
		if installation {
			tenant = "installation-wide; only a session in the installation workspace may read it, any other answers 403"
		}
		return map[string]any{"get": map[string]any{"operationId": operation, "x-additive": true, "x-admission": rights, "parameters": parameters, "x-tenant": tenant,
			"x-order": "session 401, CSRF 403, unknown parameter 422, right 403 (503 when the authority is unavailable), a missing or stopped vm history registry 503, then the read's own refusals",
			"x-body":  "Go field names in snake case; a missing list or object is empty; a zero time is the empty string",
			"responses": map[string]any{"200": map[string]any{"description": description}, "401": readError(commands.Unauthenticated), "403": forbidden,
				"404": readError(commands.UnsupportedCommand), "422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest), string(commands.InvalidStage)),
				"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}}}
	}
	window := []any{source, id, parameter("from", "query", "date-time", true), parameter("to", "query", "date-time", true)}
	days := []any{source, id, parameter("from", "query", "date", true), parameter("to", "query", "date", true)}
	pageLimit := "limit 1 to " + strconv.Itoa(vmReadPage) + " (and at most vm_page); 0 or above answers invalid_request"
	return map[string]any{
		"/vmhistory/sources": read("vmhistory_sources.list", "every vm history source of the caller's workspace with its sequence, counts of assets, spans, placements, counters, pending proposals, attribution records and sealed statements, and synthetic (the source id starts with "+connectors.VCenterSimulatorProvider+":); the workspace's billing_zone in effect now, billing_zone_next (zone and from of an approved later change, else empty) and rights (whether the commands would accept the session for each vm history right; approve_vm_history_changes only in the installation workspace; display hint; step-up and trust hold are not reflected and the command still rechecks)", []any{}, false),
		"/vmhistory/sources/{source}/proposals": read("vmhistory_proposals.list", "a page of the source's pending proposals that a vm history command family decides, in id order, optionally of one command family, each with family, kind, proposal, proposer, proposed, the digest the family's approve command accepts, asset and day (aggregates only), a summary of the proposed result (aggregates only) and the stated proposal; a family other than "+strings.Join(vmFamilyNames(), ", ")+" answers invalid_request; "+pageLimit,
			[]any{source, parameter("family", "query", "", false), after, limit}, false),
		"/vmhistory/sources/{source}/assets": read("vmhistory_assets.list", "a page of assets in id order after the given id with their origins; "+pageLimit, []any{source, after, limit}, false),
		"/vmhistory/sources/{source}/assets/{id}": read("vmhistory_asset.read", "one asset with its origins and one page each of spans (after spans_after), placements (after placements_after) and counters (after counters_after), each with more; a host's placements are read through attribution; "+pageLimit,
			[]any{source, id, limit, parameter("spans_after", "query", "date-time", false), parameter("placements_after", "query", "date-time", false), parameter("counters_after", "query", "", false)}, false),
		"/vmhistory/sources/{source}/assets/{id}/usage":      read("vmhistory_usage.read", "the raw usage result of the asset over [from, to) with configuration, energy (read joules only from a complete or settled result) and used series; a window above vm_max_period_days answers invalid_request", window, false),
		"/vmhistory/sources/{source}/assets/{id}/aggregates": read("vmhistory_aggregates.list", "a page of the asset's approved and superseded daily aggregates in day and revision order, each frozen result with its standing; "+pageLimit, []any{source, id, after, limit}, false),
		"/vmhistory/sources/{source}/hosts/{id}/attribution": read("vmhistory_attribution.read", "per billing-zone day from from to to (at most 31 days) the usable record, or the frozen record with its standing, each with the digest vmhistory.energy_take accepts, or the blockers of an unrecorded day; a VM id answers invalid_stage", days, false),
		"/vmhistory/sources/{source}/checkpoints":            read("vmhistory_checkpoints.read", "per collected stream the latest checkpoint, the count and latest expired windows, and for samples the windows at risk: unfetched windows whose source retention ends within six window lags; resume_not_permitted days and refused windows wait for 12c", []any{source}, false),
		"/vmhistory/sources/{source}/statements": read("vmhistory_statements.list", "a page of sealed energy statements of one organization (required outside the installation workspace, optional inside it), each with its kWh line with the floored-away remainder in microjoules and only the exclusions of hosts it cites or on which the organization held an attribution share when it was sealed; the others are counted in exclusions_withheld; the digest of the sealed statement is shown only when nothing is withheld; "+pageLimit,
			[]any{source, parameter("organization", "query", "", false), after, limit}, false),
		"/vmhistory/sources/{source}/statements/draft": read("vmhistory_statement_draft.read", "the energy statement the seal would record for one organization (required) over whole billing-zone days [from, to), unfiltered, with its kWh line and the digest vmhistory.statement_seal accepts; an operator view before sealing, not a customer view; a period that is not whole days answers invalid_stage, more host-days than vm_energy_statement_host_days invalid_request, and an organization unknown in the workspace 404",
			[]any{source, parameter("organization", "query", "", true), parameter("from", "query", "date-time", true), parameter("to", "query", "date-time", true)}, false),
		"/vmhistory/sources/{source}/quantity-statements": read("vmhistory_quantity_statements.list", "a page of sealed vCPU, memory and disk quantity statements of one organization (required outside the installation workspace, optional inside it) in id order, each with its digest, its citations marked superseded when their aggregate is no longer current, its exclusions (only the organization's own VMs) and three lines (vm.vcpu_hour, vm.memory_gib_hour, vm.disk_gib_hour; class other; quantity floored to 0.000001 with the remainder in millionths of a vCPU-second or byte-second, not carried); "+pageLimit,
			[]any{source, parameter("organization", "query", "", false), after, limit}, false),
		"/vmhistory/sources/{source}/quantity-statements/draft": read("vmhistory_quantity_statement_draft.read", "the quantity statement vmhistory.quantity_seal would record for one organization (required) over whole billing-zone days [from, to), with its lines and the digest the seal accepts; a period that is not whole days or a used basis answers invalid_stage, more candidate VM-days than vm_quantity_statement_vm_days invalid_request, an organization unknown in the workspace 404 and an unavailable organizations check 503",
			[]any{source, parameter("organization", "query", "", true), parameter("from", "query", "date-time", true), parameter("to", "query", "date-time", true)}, false),
		"/vmhistory/uses":     read("vmhistory_uses.list", "a page of the workspace's energy uses in source, host and time order, and the unreconciled records and uses (use_pending, energy_stale), at most 100 with their total; "+pageLimit, []any{after, limit}, false),
		"/vmhistory/profile":  read("vmhistory_profile.read", "the active vm history profile version and any pending change with their digests, and the billing-zone changes of the caller's workspace with their digests", []any{}, true),
		"/vmhistory/capacity": read("vmhistory_capacity.read", "the vm history journal bound, workspace budget, measured journal size, held readings and proposals, the shares of the intake and connectors journals, projected exhaustion, the energy use journal and limits, the sealed statements' share of a source-year and the claim index memory per source-year, the statement draft and seal bounds, and the alert naming the settings to raise", []any{}, true),
	}
}
