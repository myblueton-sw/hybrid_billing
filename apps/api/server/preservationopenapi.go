package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/evidence"
	"github.com/myblueton-sw/hybrid_billing/modules/evidencestore"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

var preservationLossReasons = []string{string(evidence.Expired), string(evidence.LostDeleted), string(evidence.AccessRevoked), string(evidence.Corrupted), string(evidence.VerificationWithdrawn)}

func preservationRead(operation, action, summary string, parameters ...any) map[string]any {
	responses := map[string]any{"200": map[string]any{"description": summary},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
		"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest), string(commands.PrerequisiteFailed)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}
	if parameters == nil {
		parameters = []any{}
	}
	return map[string]any{"get": map[string]any{"operationId": operation, "x-action": action, "x-kind": preservationKind, "x-field": preservationField, "parameters": parameters,
		"x-scope":   "the caller's authenticated workspace only; a missing object or one of another workspace is 404; no workspace parameter is accepted",
		"x-never":   []string{"key", "key_id", "location", "receipt", "deletion_token", "verification_evidence", "store_root", "stored_bytes"},
		"x-without": "installation-wide counts or state: taken product locations, the total of restrictions, workspaces, tombstones and the product store budget",
		"responses": responses}}
}

func pageParameters() []any {
	return []any{map[string]any{"name": "after", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 0, "default": 0}},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": preservationPage, "default": preservationDefaultPage}}}
}

func pathParameter(name string) map[string]any {
	return map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}}
}

func preservationReadPaths() map[string]any {
	view, download := string(gate.View), string(gate.Download)
	bundle := pathParameter("id")
	items := preservationRead("preservation.items", view, "one page of a bundle's items, each with its instances: custody kind, store name and kind, loss and its reason, verification end and verification", append([]any{bundle}, pageParameters()...)...)
	items["get"].(map[string]any)["x-verification"] = map[string]any{"product": productCopy, "remote_verified": evidencestore.Assurance, "remote_unverified": remoteUnverified}
	items["get"].(map[string]any)["x-loss-reasons"] = preservationLossReasons
	items["get"].(map[string]any)["x-restricted"] = "an item is marked restricted only when its own kind and version are restricted; the list of restrictions is never shown"
	stores := preservationRead("preservation.stores", view, "the product store and each remote store that holds an instance of this workspace, with this workspace's instance and loss counts")
	stores["get"].(map[string]any)["x-key"] = "one installation key, held in memory for the life of the process; customer-managed keys are not available"
	stores["get"].(map[string]any)["x-remote"] = "synthetic and local_fs only, under the sample seed or in tests; every verification is " + evidencestore.Assurance
	content := preservationRead("preservation.download", download, "the item's exact bytes after their SHA-256 and size were checked again; application/octet-stream with X-Evidence-Digest",
		bundle, pathParameter("artifact"), map[string]any{"name": "role", "in": "query", "required": true, "schema": map[string]any{"type": "string", "enum": enumValues(evidenceKinds...)}})
	content["get"].(map[string]any)["x-every-request"] = "checks download and the item's held state on every request; an item that is not held is 422 prerequisite_failed"
	content["get"].(map[string]any)["x-never"] = []string{"key", "key_id", "location", "receipt", "deletion_token", "verification_evidence", "store_root"}
	return map[string]any{
		"/preservation/bundles":                                preservationRead("preservation.bundles", view, "one page of the workspace's bundles with state, target, current flag, retention, verdict, rerun mode and protection", pageParameters()...),
		"/preservation/bundles/{id}":                           preservationRead("preservation.bundle", view, "a bundle's header, correction, shortening, digest, counts, rules, verdict, protecting holds, broken and at-risk items, bound and open gaps", bundle),
		"/preservation/bundles/{id}/items":                     items,
		"/preservation/bundles/{id}/items/{artifact}/download": content,
		"/preservation/current": preservationRead("preservation.current", view, "the current bundle of a financial target", map[string]any{"name": "target", "in": "query", "required": true,
			"schema": map[string]any{"type": "string"}}),
		"/preservation/exposed":   preservationRead("preservation.exposed", view, "bundles with broken or at-risk items, bounded with a total and a complete flag"),
		"/preservation/gaps":      preservationRead("preservation.gaps", view, "one page of the workspace's evidence gaps", pageParameters()...),
		"/preservation/holds":     preservationRead("preservation.holds", view, "one page of the workspace's evidence holds, by list or by scope, with a pending release proposal", pageParameters()...),
		"/preservation/proposals": preservationRead("preservation.proposals", view, "one page of the workspace's two-person proposals: release, purge, delete, shorten and close_gap under refuse", pageParameters()...),
		"/preservation/stores":    stores,
	}
}

func preservationCommandDocument() map[string]any {
	return map[string]any{
		"x-two-person": map[string]any{"proposals": []string{preservationCommand + preserveReleaseKind, preservationCommand + preservePurgeKind, preservationCommand + preserveDeleteKind,
			preservationCommand + preserveShortenKind}, "approval": preservationCommand + preserveApproveKind, "withdrawal": preservationCommand + preserveWithdrawKind,
			"x-rules": []string{"proposer and approver are different people with administer_installation", "a proposer who lost the right closes the proposal",
				"human subjects and the console client only"}},
		"x-correction": "a bundle is superseded only through financial_charge.request with correction; there is no separate supersede command",
		"x-within":     "reproduce names a verification workspace in within only when it belongs to the bundle's tenant: " + preservationVerifiedBy,
		"x-restrict":   "restrictions are installation-wide and irreversible; restrict is accepted only in the boot workspace with administer_modules",
		"x-reproduce": map[string]any{"within_right": string(gate.AdministerModules), "per_workspace": reproductionsPerWorkspace, "per_installation": reproductionsPerInstallation,
			"busy": "503 dependency_unavailable with retry, while the workspace or the installation is at its limit"},
		"x-close-gap": "the artifact must have the gap's role and be an item of a confirmed bundle of the gap's customer and period; under evidence_confirm_open_gaps refuse, closing is a two-person proposal approved with preservation.approve",
	}
}
