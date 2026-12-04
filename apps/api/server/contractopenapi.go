package server

import (
	"reflect"
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const contractDigestRule = "lowercase hex SHA-256 of the bytes of Go encoding/json Marshal (HTML escaping on, members in the listed order, members marked omitzero left out when zero, days as YYYY-MM-DD) of {\"kind\": <kind>, <kind>: <record>}; clients echo the digest from the proposal outcome or the proposal row unchanged and never need to recompute it"

var (
	contractBindingRules  = []string{bindingProfile, bindingRevision, bindingInvoiceParties, bindingChargebackParties, bindingWorkspace}
	contractWithdrawBlock = []string{"", withdrawUseVoid, notWithdrawable, "settled", "breaks_lifecycle", "binding_broken", "write_limit"}
	contractActionBlocks  = []string{"", "settled", "ended", "not_active", "not_suspended", "lapsed", "horizon", "binding_broken", "write_limit", "nothing_withdrawable",
		"not_pending_final", "end_not_reached", "open_gaps", "evidence_needed", "grace_period", "reference_unavailable", "reference_not_held", "not_settled",
		"not_voidable", "voided", settlePending, proposalLimited}
	contractProposalKinds = []string{proposalTerms, proposalStart, proposalChange, proposalPolicy, proposalSettle}
)

func jsonMembers(record any) []string {
	out := []string{}
	t := reflect.TypeOf(record)
	for i := range t.NumField() {
		name, options, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if options == "omitzero" {
			name += " (omitzero)"
		}
		out = append(out, name)
	}
	return out
}

func contractDigestDefinitions() map[string]any {
	records := map[string]any{proposalTerms: revisionRecord{}, proposalStart: startRecord{}, proposalChange: contractChangeRecord{}, proposalPolicy: contractPolicyRecord{},
		proposalSettle: contractSettleRecord{}}
	out := map[string]any{}
	for kind, record := range records {
		out[kind] = map[string]any{"members": jsonMembers(record), "envelope": []string{"kind", kind}}
	}
	return map[string]any{"rule": contractDigestRule, "records": out,
		"x-nested": map[string]any{"policy": jsonMembers(contracts.Policy{}), "components": jsonMembers(componentRecord{})}}
}

func contractEnum(values ...string) map[string]any {
	return map[string]any{"type": "string", "enum": values}
}

func contractObject(properties map[string]any) map[string]any {
	return map[string]any{"type": "object", "properties": properties}
}

func contractPolicySchema() map[string]any {
	str, count := map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}
	return contractObject(map[string]any{"from": str, "day_basis": contractEnum(string(contracts.ActualDays)),
		"suspended": contractEnum(string(contracts.BillSuspended), string(contracts.SkipSuspended)),
		"remainder": contractEnum(string(contracts.CreditOnApproval), string(contracts.NoRefund)), "grace_days": count,
		"billing_cycle": contractEnum(string(contracts.Monthly), string(contracts.Quarterly))})
}

func contractProposalSchema() map[string]any {
	str, count, flag := map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}, map[string]any{"type": "boolean"}
	eligibility := contractObject(map[string]any{"id": str, "kind": str, "provider_payment_responsible": str, "seller_billable": flag, "proposed": flag,
		"eligibility": str, "previous_eligibility": str, "change": contractEnum(eligibilityGained, eligibilityLost, "")})
	eligibility["x-meaning"] = "one row per component of the proposed revision and of the revision it replaces; change is gained or lost when eligibility moves, empty otherwise; a change proposal compares with the revision in force on its from day"
	terms := contractObject(map[string]any{"revision": count, "customer": str, "seller": str, "path": str, "previous_revision": count, "previous_seller": str,
		"previous_path": str, "components": map[string]any{"type": "array", "items": eligibility}})
	return contractObject(map[string]any{
		"kind": contractEnum(contractProposalKinds...), "state": contractEnum(proposalProposed), "digest": str, "proposer": str, "proposer_login": str,
		"viewer_may_approve":  map[string]any{"type": "boolean", "x-meaning": "the reader holds approve_contract_changes and is not the proposer; the approval command still rechecks"},
		"viewer_may_withdraw": map[string]any{"type": "boolean", "x-meaning": "the reader is the proposer and holds operate_contract_lifecycle"},
		"terms":               terms,
		"start": contractObject(map[string]any{"name": str, "profile": str, "revision": count, "from": str, "continuation": str, "term_end": str,
			"policy": contractPolicySchema()}),
		"change": contractObject(map[string]any{"contract_sequence": count, "from": str, "revision": count, "term_end": str,
			"event_kind": contractEnum(string(contracts.Change), string(contracts.Renew))}),
		"policy": contractObject(map[string]any{"contract_sequence": count, "policy": contractPolicySchema()}),
		"settle": contractObject(map[string]any{"contract_sequence": count, "as_of": str}),
	})
}

func contractRowsParameters(extra ...map[string]any) []any {
	params := []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string"}},
		map[string]any{"name": "after", "in": "query", "schema": map[string]any{"type": "string", "pattern": `^[0-9a-f]{16}\.[1-9][0-9]*$`}},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": contractRowsMax, "default": contractRowsDefault}}}
	for _, p := range extra {
		params = append(params, p)
	}
	return params
}

func contractReadResponses(schema map[string]any, fields ...string) map[string]any {
	responses := map[string]any{"200": map[string]any{"description": "the contract read", "content": map[string]any{"application/json": map[string]any{"schema": schema}}},
		"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
		"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
		"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
		"422": readCodes(readError(commands.InvalidRequest, fields...), string(commands.InvalidRequest)),
		"503": readCodes(readError(commands.DependencyUnavailable), string(commands.AuthorityUnavailable), string(commands.DependencyUnavailable))}
	if slices.Contains(fields, "after") {
		responses["409"] = readCodes(readError(commands.RevisionConflict, "after"), string(commands.RevisionConflict))
		responses["422"].(map[string]any)["x-fields-unknown"] = "an unknown, repeated or empty query parameter is refused naming that parameter, the first in byte order when several are; then limit, after and at are checked in that order and the first bad one is named"
	}
	return responses
}

func contractReadPaths() map[string]any {
	str, count, flag := map[string]any{"type": "string"}, map[string]any{"type": "integer", "minimum": 0}, map[string]any{"type": "boolean"}
	rights := map[string]any{"type": "object", "x-meaning": "the reader's own contract rights, one boolean each", "x-keys": []string{}}
	for _, right := range gate.ContractRights() {
		rights["x-keys"] = append(rights["x-keys"].([]string), string(right))
	}
	binding := contractObject(map[string]any{"state": contractEnum(bindingBound, bindingBroken), "rule": contractEnum(slices.Concat([]string{""}, contractBindingRules)...)})
	binding["x-meaning"] = "the binding of the contract to modules/organizations: profile active on a supported path; every revision named by a start or change event held for this contract; external_invoice buyer is the customer and the issuer the seller when one is named; internal_chargeback issuer is the customer and the buyer an internal unit of it; the workspace active. rule names the first broken rule; the contract reference port uses the same rule"
	row := contractObject(map[string]any{"id": str, "name": str, "profile": str, "profile_name": str, "buyer": str, "payer": str, "issuer": str, "path": str,
		"currency": str, "timezone": str,
		"cycle": map[string]any{"type": "string", "x-meaning": "billing_cycle of the policy version in force on the read day (today on the detail, on on the list); before step 6b it was the cycle recorded at the start"},
		"state": contractEnum(slices.Concat(contractStates, []string{string(contracts.Lapsed)})...), "lifecycle_revision": count,
		"settlement": contractEnum(contractSettlements...), "sequence": count, "start": str, "end": str, "open_gaps": count,
		"voided": map[string]any{"type": "boolean", "x-meaning": "the lifecycle is empty after contract.void or a withdrawn future start; start and end are empty"}})
	evidence := contractObject(map[string]any{"sequence": count, "write": str, "kind": contractEnum(string(contracts.Secured), string(contracts.Missing)), "reference": str,
		"covered_until": str, "resolves": map[string]any{"type": "array", "items": str}, "reason": str, "owner": str, "owner_login": str, "follow_up": str, "resolved": flag,
		"reference_standing": contractEnum("", referenceHeld, referenceNotHeld, referenceNotFound, referenceUnavailable),
		"coverage":           contractEnum("", coverageNotChecked),
		"owner_standing":     contractEnum("", ownerMember, ownerLost, ownerUnknown),
		"follow_up_standing": contractEnum("", followUpUnverified)})
	evidence["x-meaning"] = "secured rows carry reference_standing (whether the preservation registry holds the reference in the session workspace now) and coverage not_checked; gap rows carry owner_standing (whether the owner is still a member) and follow_up_standing unverified when a follow-up label is given; the other members are empty"
	event := contractObject(map[string]any{"id": str, "kind": str, "from": str, "revision": count, "withdraw_blocked": contractEnum(contractWithdrawBlock...), "cancel_required": flag})
	event["x-meaning"] = "withdraw_blocked use_void: a future start of a contract that is not settled is removed with contract.void, not contract.withdraw (which refuses it with invalid_request event)"
	action := contractObject(map[string]any{"allowed": flag, "blocked": contractEnum(contractActionBlocks...), "earliest": str,
		"hint":        map[string]any{"type": "string", "enum": []string{endOrExtend}, "x-meaning": "end_or_extend_needed on contract.end and contract.renew while the contract is lapsed: end it or extend the term through a change proposal with term_end after from"},
		"grace_until": map[string]any{"type": "string", "x-meaning": "on contract.settle of an ended contract: the end plus grace_days of the policy in force on the end"}})
	action["x-meaning"] = "keyed by command ID; proposal_pending and proposal_limit come ahead of every other contract.settle blocker; hint and grace_until are omitted when empty"
	impactKeys := map[string]any{}
	for key := range contractImpact {
		impactKeys[key] = contractEnum("not_computed")
	}
	impact := contractObject(impactKeys)
	impact["x-meaning"] = "the money, proration, publication, ERP and final amount effects of a contract action are not computed by these reads"
	component := contractObject(map[string]any{"id": str, "kind": str, "provider_payment_responsible": str, "seller_billable": flag})
	termsRow := contractObject(map[string]any{"revision": count, "customer": str, "seller": str, "path": str, "components": map[string]any{"type": "array", "items": component}})
	termsRow["x-meaning"] = "every approved terms revision of the contract held in modules/organizations, in revision order"
	ids := map[string]any{"type": "array", "items": str}
	record := contractObject(map[string]any{"sequence": count, "at": str, "write": str,
		"kind":  contractEnum(string(contracts.WriteBatch), string(contracts.WriteEvidence), string(contracts.WriteSettle), string(contracts.WriteReopen), string(contracts.WriteVoid), string(contracts.WritePolicy)),
		"added": ids, "withdrawn": ids, "cancel": contractEnum("", string(contracts.RecordedInError), string(contracts.ContractContinues)), "as_of": str,
		"reopen": contractEnum("", string(contracts.LateSource), string(contracts.LateCredit), string(contracts.Correcting)),
		"state":  contractEnum(contractSettlements...), "actor": str, "actor_login": str, "reason": str})
	record["x-meaning"] = "the latest lifecycle records, newest first, at most 100; earlier_records counts the rest. added and withdrawn are event IDs; state is the settlement state after the write; actor and reason come from the contracts journal"
	detail := contractObject(map[string]any{"revision": str, "today": str, "from": str, "until": str, "impact": impact, "contract": row,
		"terms": map[string]any{"type": "array", "items": termsRow}, "events": map[string]any{"type": "array", "items": event},
		"segments":   map[string]any{"type": "array", "items": contractObject(map[string]any{"from": str, "until": str, "days": count, "state": contractEnum(slices.Concat(contractStates, []string{string(contracts.Lapsed)})...), "revision": count})},
		"reopenings": count, "evidence": map[string]any{"type": "array", "items": evidence}, "records": map[string]any{"type": "array", "maxItems": recordsShown, "items": record}, "earlier_records": count,
		"term_end": map[string]any{"type": "string", "x-meaning": "the term end in force today (on the start day for a contract that has not started): the term_end of the start, or of the last change or renew that set one, whose from is on or before that day; empty when the term is open-ended or the contract is voided. The contract is lapsed from this day unless it is ended or extended first"},
		"actions":  map[string]any{"type": "object", "additionalProperties": action}, "viewer_rights": rights, "binding": binding,
		"proposals": map[string]any{"type": "array", "items": contractProposalSchema(), "x-meaning": "every pending proposal of the contract, unpaged; /contracts/{id}/proposals pages them"}})
	proposals := contractObject(map[string]any{"revision": str, "contract": str, "lifecycle": flag, "viewer_rights": rights, "count": count,
		"proposals": map[string]any{"type": "array", "maxItems": contractRowsMax, "items": contractProposalSchema()}, "next": str})
	version := contractPolicySchema()
	version["properties"].(map[string]any)["until"] = str
	version["properties"].(map[string]any)["in_force"] = flag
	policy := contractObject(map[string]any{"revision": str, "contract": str, "today": str, "at": str, "contract_sequence": count, "voided": flag,
		"in_force": map[string]any{"oneOf": []any{version, map[string]any{"type": "null"}}}, "count": count,
		"versions": map[string]any{"type": "array", "maxItems": contractRowsMax, "items": version}, "next": str})
	at := map[string]any{"name": "at", "in": "query", "schema": map[string]any{"type": "string", "format": "date"}}
	cursor := "after is <mark>.<offset> from next; the mark binds the contract, the read kind, at and the server revision, and a different one or an offset past the rows answers 409 revision_conflict on after; limit 1 to 100, other values and unknown parameters 422 invalid_request"
	return map[string]any{
		"/contracts/{id}": map[string]any{"get": map[string]any{"operationId": "contracts.detail", "responses": contractReadResponses(detail),
			"parameters": []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": str},
				map[string]any{"name": "from", "in": "query", "schema": map[string]any{"type": "string", "format": "date"}},
				map[string]any{"name": "until", "in": "query", "schema": map[string]any{"type": "string", "format": "date"}}},
			"x-period": "segments cover [from, until): from defaults to the first day of the current month and until to the first day of the month after from; until must be after from and the period at most 366 days; an unparsable day, an empty or reversed period or a longer one answers 422 invalid_request",
			"x-tenant": "the workspace comes from the session; another workspace's contract answers exactly as a missing one (404 unsupported_command)"}},
		"/contracts/{id}/proposals": map[string]any{"get": map[string]any{"operationId": "contracts.proposals", "parameters": contractRowsParameters(),
			"responses": contractReadResponses(proposals, "limit", "after"), "x-cursor": cursor, "x-order": "proposal kind order of the store",
			"x-known":  "a contract with only a pending start proposal is readable here with lifecycle false",
			"x-digest": contractDigestRule}},
		"/contracts/{id}/policy": map[string]any{"get": map[string]any{"operationId": "contracts.policy", "parameters": contractRowsParameters(at),
			"responses": contractReadResponses(policy, "limit", "after", "at"), "x-cursor": cursor, "x-order": "version from ascending; the first version has an empty from",
			"x-meaning": "at defaults to today; in_force is the version whose from is on or before at and whose until (the next version's from) is after at"}},
	}
}

func contractProposalCommands() map[string]map[string]any {
	family := func(kind string) map[string]any {
		return map[string]any{"kind": kind, "x-state": []string{proposalProposed, proposalApproved, proposalWithdrawn, proposalClosed}, "x-digest": contractDigestRule,
			"x-separation": "approve by another member with approve_contract_changes (self_approval_denied); another digest approval_stale; a proposer who lost operate_contract_lifecycle closes the proposal with reason requester_lost_right"}
	}
	out := map[string]map[string]any{}
	for _, kind := range []string{proposalTerms, proposalStart, proposalChange, proposalPolicy} {
		for _, step := range []string{"propose", "approve", "withdraw"} {
			entry := family(kind)
			entry["step"] = step
			entry["x-outcome"] = "business_state and state are the proposal decision; digest, proposer and, on approval, write and sequence"
			if kind == proposalChange || kind == proposalPolicy {
				entry["x-outcome"] = "business_state and state are the proposal decision; digest, proposer, contract_sequence pinned at proposal and, on approval, write and sequence; a contract whose sequence moved answers approval_stale"
			}
			out["contract."+kind+"_"+step] = entry
		}
	}
	for command, step := range map[string]string{"contract.settle": "propose", "contract.settle_approve": "approve", "contract.settle_withdraw": "withdraw"} {
		entry := family(proposalSettle)
		entry["step"] = step
		entry["x-outcome"] = "business_state is the settlement state after the command (pending_final after a proposal, a withdrawal or a close; settled after an approval); the field proposal carries the decision (proposed, approved, withdrawn, closed) with digest, proposer, as_of, contract_sequence and, on approval, write and sequence"
		entry["x-changed"] = "before HYB-179 step 7 contract.settle settled at once; it now records a proposal that another administrator approves, rerunning every settlement check"
		entry["x-hints"] = "the contract.settle action row is blocked proposal_pending while a settlement proposal is pending and proposal_limit when contract_proposals has no room; grace_until gives the first day settlement may be proposed"
		out[command] = entry
	}
	return out
}
