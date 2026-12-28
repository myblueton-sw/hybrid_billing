package server

import (
	"errors"
	"net/http"
	"slices"
	"sort"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/claims"
	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

type candidateSummary struct {
	ID        string `json:"id"`
	Digest    string `json:"digest"`
	Customer  string `json:"customer"`
	Entity    string `json:"legal_entity"`
	From      string `json:"from"`
	To        string `json:"to"`
	Total     string `json:"rating_total"`
	Currency  string `json:"currency"`
	CostBasis string `json:"cost_basis"`
	Lines     int    `json:"lines"`
	Excluded  int    `json:"excluded"`
	Held      bool   `json:"has_held_rule"`
	Converted string `json:"converted_total,omitempty"`
	Target    string `json:"converted_currency,omitempty"`
	Snapshot  string `json:"fx_snapshot,omitempty"`
}

type candidateLine struct {
	ID       string `json:"id"`
	Class    string `json:"class"`
	SKU      string `json:"sku"`
	Service  string `json:"service"`
	Group    string `json:"group"`
	Cost     string `json:"cost"`
	Quantity string `json:"quantity"`
	Currency string `json:"currency"`
	Account  string `json:"account"`
}

type candidateCharge struct {
	Rule   string `json:"rule"`
	Kind   string `json:"kind"`
	Line   string `json:"line"`
	Amount string `json:"amount"`
}

type candidateExclusion struct {
	Line   string `json:"line"`
	Reason string `json:"reason"`
}

type candidateStep struct {
	Name      string `json:"name"`
	Basis     string `json:"basis"`
	Parameter string `json:"parameter"`
	Outcome   string `json:"outcome"`
}

type candidateTrace struct {
	Rule  string          `json:"rule"`
	Total string          `json:"total"`
	Steps []candidateStep `json:"steps"`
}

type candidateOriginRow struct {
	Kind     string `json:"kind"`
	Document string `json:"document"`
	Key      string `json:"key"`
	Chunk    int    `json:"chunk"`
	Position int    `json:"position"`
	Digest   string `json:"digest"`
	Line     string `json:"line"`
}

type candidateProvenance struct {
	InputEligibility *candidateRecordedInput `json:"recorded_input,omitempty"`
	Binding          *candidateRecordedBind  `json:"recorded_binding,omitempty"`
	Source           candidateSource         `json:"source_manifest"`
	Lifecycle        candidateLifecycle      `json:"recorded_lifecycle"`
	Run              string                  `json:"normalization_run"`
	Provider         string                  `json:"provider"`
	SourceVersion    string                  `json:"source_version"`
	Target           string                  `json:"target"`
	MappingRevision  uint64                  `json:"mapping_revision"`
	Manifest         uint64                  `json:"manifest_reference"`
	Profile          string                  `json:"profile"`
	ProfileRevision  string                  `json:"profile_revision"`
	MappingDigest    string                  `json:"mapping_digest"`
	TargetDigest     string                  `json:"target_digest"`
	Rows             []candidateOriginRow    `json:"rows"`
}

type candidateRecordedInput struct {
	Review           string `json:"review"`
	Digest           string `json:"digest"`
	ScopeRevision    uint64 `json:"scope_revision"`
	SourceRun        string `json:"source_run"`
	Document         string `json:"document"`
	DocumentRevision int    `json:"document_revision"`
	DocumentDigest   string `json:"document_digest"`
	ConfirmedBy      string `json:"confirmed_by"`
	ConfirmedAt      string `json:"confirmed_at"`
}

type candidateRecordedBind struct {
	Binding     string `json:"binding"`
	Version     int    `json:"binding_version"`
	Digest      string `json:"binding_digest"`
	Run         string `json:"run"`
	Account     string `json:"account"`
	From        string `json:"from"`
	ToExclusive string `json:"to_exclusive"`
}

type candidateDetail struct {
	DemoRenewal string `json:"demo_renewal,omitempty"`
	candidateSummary
	InputLines []candidateLine      `json:"input_lines"`
	Charges    []candidateCharge    `json:"charges"`
	Exclusions []candidateExclusion `json:"exclusions"`
	Traces     []candidateTrace     `json:"traces"`
	NotSold    []candidateUnsold    `json:"not_sold"`
	Claimable  []candidateClaim     `json:"claimable"`
	Provenance candidateProvenance  `json:"provenance"`
}

type candidateUnsold struct {
	Line    string `json:"line"`
	Outcome string `json:"outcome"`
}

type candidateClaim struct {
	Row         string `json:"row"`
	Contract    string `json:"contract"`
	Rule        string `json:"rule"`
	Component   string `json:"component"`
	Instance    string `json:"instance"`
	Mode        string `json:"mode"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Source      string `json:"source"`
	Fingerprint string `json:"fingerprint"`
	CapQuantity string `json:"cap_quantity"`
	CapAmount   string `json:"cap_amount"`
	Quantity    string `json:"quantity"`
	Amount      string `json:"amount"`
	Credit      bool   `json:"credit"`
	Currency    string `json:"currency"`
	State       string `json:"state"`
}

const (
	claimMapped   = "mapped"
	claimUnmapped = "unmapped"
)

func claimPeriod(in chargeInput) (string, string, error) {
	if in.Period != nil {
		return in.Period.From, in.Period.To, nil
	}
	last, err := time.Parse(time.DateOnly, in.To)
	if err != nil {
		return "", "", errCandidateInvalid
	}
	return in.From, last.AddDate(0, 0, 1).Format(time.DateOnly), nil
}

func (s *Server) claimRuleScopes(workspace, contract, start, end string) map[string]claims.Scope {
	out := map[string]claims.Scope{}
	if s.claims == nil || s.claims.registry == nil || !s.claimsUsable() {
		return out
	}
	for number := 1; number <= 1000; number++ {
		view, err := s.claims.registry.Eligibility(workspace, contract, number)
		if err != nil {
			return out
		}
		if view.Approver == "" || view.Revision.From > start || end > view.EffectiveTo {
			continue
		}
		bound := map[string]int{}
		for _, c := range view.Revision.Components {
			for _, rule := range c.Rules {
				bound[rule.Rule]++
				out[rule.Rule] = claims.Scope{Contract: contract, Component: c.ID, Instance: rule.Instance}
			}
		}
		for rule, count := range bound {
			if count != 1 {
				delete(out, rule)
			}
		}
		return out
	}
	return out
}

func claimRuleLevel(rule rating.Rule) bool {
	return rule.Type == rating.MonthlyFee || rule.Type == rating.Flat || rule.Type == rating.BasisFee || rule.Minimum != "" || rule.Maximum != "" || len(rule.Discounts) > 0
}

func (s *Server) candidateClaimable(workspace string, v chargeCandidate) ([]candidateClaim, error) {
	in, result := v.Envelope.Input, v.Envelope.Result
	start, end, err := claimPeriod(in)
	if err != nil {
		return nil, err
	}
	b := in.Normalized.Binding
	scopes := s.claimRuleScopes(workspace, b.Contract, start, end)
	lines := map[string]rating.Line{}
	for _, line := range in.Lines {
		lines[line.ID] = line
	}
	members := map[string][]string{}
	for _, n := range result.Netted {
		members[n.Into] = append(members[n.Into], n.Line)
	}
	skip := map[string]bool{}
	for _, c := range result.Covered {
		skip[c.Line] = true
	}
	for _, c := range result.Basis {
		skip[c.Line] = true
	}
	for _, c := range result.NotSold {
		skip[c.Line] = true
	}
	sum := func(total string, add string) (string, error) {
		if total == "" {
			return add, nil
		}
		return candidateAmountAdd(in.Profile, total, add)
	}
	row := func(id, rule, mode string) candidateClaim {
		out := candidateClaim{Row: id, Contract: b.Contract, Rule: rule, Mode: mode, Start: start, End: end, State: claimUnmapped}
		if scope, ok := scopes[rule]; ok {
			out.Component, out.Instance, out.State = scope.Component, scope.Instance, claimMapped
			if mode == claims.ModeInterval {
				out.Instance += ".rule"
			}
		}
		return out
	}
	var usage []candidateClaim
	ruleSums, ruleSeen := map[string]string{}, map[string]bool{}
	claimed := map[string]bool{}
	for _, charge := range result.Charges {
		line, isLine := lines[charge.Line]
		if charge.Line != "" && isLine && (charge.Kind == rating.Rated || charge.Kind == rating.PassedAtCost) && (line.Class == rating.CSPUsage || line.Class == rating.Licence) {
			if skip[line.ID] || claimed[line.ID] {
				continue
			}
			claimed[line.ID] = true
			quantity, cost := line.Quantity, line.Cost
			for _, id := range members[line.ID] {
				if quantity, err = sum(quantity, lines[id].Quantity); err != nil {
					return nil, err
				}
				if cost, err = sum(cost, lines[id].Cost); err != nil {
					return nil, err
				}
			}
			fingerprint, err := normalizedDigest(struct{ Schema, Provider, Account, Period, Class, SKU, Service, Usage string }{"hb_claim_fingerprint_v1", b.Provider, b.Scope, b.Period, string(line.Class), line.SKU, line.Service, line.Usage})
			if err != nil {
				return nil, err
			}
			claim := row("usage:"+line.ID, charge.Rule, claims.ModeSource)
			claim.Source, claim.Fingerprint, claim.CapQuantity, claim.CapAmount, claim.Quantity, claim.Amount, claim.Currency = line.ID, fingerprint, quantity, cost, quantity, cost, line.Currency
			if _, negative, err := candidateAmount(in.Profile, cost); err != nil || negative {
				claim.Credit, claim.State = true, claimUnmapped
			}
			usage = append(usage, claim)
			continue
		}
		if charge.Line != "" && (charge.Kind == rating.Rated || charge.Kind == rating.PassedAtCost) && (!isLine || line.Class != rating.ServiceFee && line.Class != rating.Other) {
			continue
		}
		total, err := sum(ruleSums[charge.Rule], charge.Amount)
		if err != nil {
			return nil, err
		}
		ruleSums[charge.Rule], ruleSeen[charge.Rule] = total, true
	}
	var order []string
	for _, rule := range in.Policy.Rules {
		if ruleSeen[rule.ID] || claimRuleLevel(rule) {
			order = append(order, rule.ID)
		}
	}
	var extra []string
	for rule := range ruleSeen {
		if !slices.Contains(order, rule) {
			extra = append(extra, rule)
		}
	}
	sort.Strings(extra)
	out := usage
	for _, rule := range append(order, extra...) {
		amount := ruleSums[rule]
		if amount == "" {
			amount = "0"
		}
		value, negative, err := candidateAmount(in.Profile, amount)
		if err != nil {
			return nil, err
		}
		claim := row("rule:"+rule, rule, claims.ModeInterval)
		claim.Quantity, claim.Amount, claim.Currency, claim.Credit = "1", value, result.Currency, negative
		out = append(out, claim)
	}
	if out == nil {
		out = []candidateClaim{}
	}
	return out, nil
}

type candidateResponse struct {
	Schema            int                 `json:"schema"`
	ReadOnly          bool                `json:"read_only"`
	SourceMode        string              `json:"source_mode"`
	AmountBasis       string              `json:"amount_basis"`
	ApprovalReadiness string              `json:"approval_readiness"`
	Commands          string              `json:"commands"`
	Count             int                 `json:"count"`
	Records           *[]candidateSummary `json:"records,omitempty"`
	Record            *candidateDetail    `json:"record,omitempty"`
}

func summarizeCandidate(v chargeCandidate, workspace, id string) (candidateSummary, error) {
	in, result := v.Envelope.Input, v.Envelope.Result
	if v.Envelope.Schema != candidateSchema(in) || !validCandidateInput(in) || in.SourceMode != "synthetic" || in.Workspace != workspace || in.ID != id {
		return candidateSummary{}, errCandidateInvalid
	}
	if (in.FX == nil) != (v.Envelope.FXResult == nil) {
		return candidateSummary{}, errCandidateInvalid
	}
	out := candidateSummary{ID: in.ID, Digest: v.Digest, Customer: in.Customer, Entity: in.Entity, From: in.From, To: in.To, Total: result.Total, Currency: result.Currency,
		CostBasis: string(result.CostBasis), Lines: result.Lines, Excluded: len(result.Excluded), Held: !result.NoRuleHeld}
	if converted := v.Envelope.FXResult; converted != nil {
		out.Converted, out.Target, out.Snapshot = converted.Total, converted.Currency, in.FX.Snapshot
	}
	return out, nil
}

func (s *chargeCandidates) summaries(workspace string) ([]candidateSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := []string{}
	for key := range s.records {
		if key[0] == workspace {
			ids = append(ids, key[1])
		}
	}
	sort.Strings(ids)
	out := make([]candidateSummary, 0, len(ids))
	for _, id := range ids {
		v, err := decodeCandidate(s.records[[2]string{workspace, id}])
		if err != nil {
			return nil, err
		}
		row, err := summarizeCandidate(v, workspace, id)
		if err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, nil
}

func detailCandidate(v chargeCandidate, summary candidateSummary) candidateDetail {
	out := candidateDetail{candidateSummary: summary, InputLines: []candidateLine{}, Charges: []candidateCharge{}, Exclusions: []candidateExclusion{}, Traces: []candidateTrace{}}
	for _, line := range v.Envelope.Input.Lines {
		out.InputLines = append(out.InputLines, candidateLine{line.ID, string(line.Class), line.SKU, line.Service, line.Group, line.Cost, line.Quantity, line.Currency, v.Envelope.Input.Normalized.Binding.Scope})
	}
	for _, charge := range v.Envelope.Result.Charges {
		out.Charges = append(out.Charges, candidateCharge{charge.Rule, charge.Kind, charge.Line, charge.Amount})
	}
	for _, excluded := range v.Envelope.Result.Excluded {
		out.Exclusions = append(out.Exclusions, candidateExclusion{excluded.Line, excluded.Reason})
	}
	out.NotSold, out.Claimable = []candidateUnsold{}, []candidateClaim{}
	for _, unsold := range v.Envelope.Result.NotSold {
		out.NotSold = append(out.NotSold, candidateUnsold{unsold.Line, unsold.Outcome})
	}
	for _, trace := range v.Envelope.Result.Traces {
		row := candidateTrace{Rule: trace.Rule, Total: trace.Total, Steps: []candidateStep{}}
		for _, step := range trace.Steps {
			row.Steps = append(row.Steps, candidateStep{step.Name, step.Basis, step.Parameter, step.Outcome})
		}
		out.Traces = append(out.Traces, row)
	}
	origin := v.Envelope.Input.Normalized
	out.Provenance = candidateProvenance{Source: origin.Source, Lifecycle: origin.Lifecycle, Run: origin.Run, Provider: origin.Mapping.Provider, SourceVersion: origin.Mapping.SourceVersion, Target: origin.Mapping.Target,
		MappingRevision: origin.MappingRevision, Manifest: origin.Manifest, Profile: origin.Profile, ProfileRevision: origin.ProfileRevision, MappingDigest: origin.MappingDigest, TargetDigest: origin.TargetDigest, Rows: []candidateOriginRow{}}
	if input := origin.InputEligibility; input != nil {
		out.Provenance.InputEligibility = &candidateRecordedInput{Review: input.Review.ID, Digest: input.Review.Evidence.Digest, ScopeRevision: input.Publication.Revision, SourceRun: input.SourceRun, Document: input.Document, DocumentRevision: input.DocumentRevision, DocumentDigest: input.DocumentDigest, ConfirmedBy: input.Review.Decision.Actor, ConfirmedAt: stamp(input.Review.Decision.At)}
	}
	if use := v.Envelope.Input.Binding; use != nil {
		out.Provenance.Binding = &candidateRecordedBind{Binding: use.Binding.ID, Version: use.Binding.Number, Digest: use.Binding.Digest, Run: use.Run, Account: use.Account, From: use.From, ToExclusive: use.To}
	}
	for _, row := range origin.Rows {
		out.Provenance.Rows = append(out.Provenance.Rows, candidateOriginRow{string(row.Key.Kind), row.Key.Document, row.Key.Key, row.Chunk, row.Position, row.Digest, row.Line})
	}
	return out
}

func (s *Server) readChargeCandidates(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return
	}
	decision := s.gate.Decide(answer, ConsoleClient, gate.Request{Action: gate.ViewCost, Kind: candidateKind, Fields: []string{candidateField}, Resource: gate.Resource{WorkspaceID: answer.Workspace()}})
	if !decision.Allowed {
		code := commands.PermissionDenied
		if decision.Code == gate.AuthorityUnavailable {
			code = commands.AuthorityUnavailable
		}
		failCode(w, code, request)
		return
	}
	if r.URL.RawQuery != "" {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	out := candidateResponse{Schema: 1, ReadOnly: true, SourceMode: "synthetic", AmountBasis: "rating_total", ApprovalReadiness: "unverified", Commands: "unconnected"}
	id := r.PathValue("id")
	if id == "" {
		rows, err := s.chargeProducer.candidates.summaries(answer.Workspace())
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		out.Count, out.Records = len(rows), &rows
	} else {
		if !validRequestID(id) {
			failCode(w, commands.InvalidRequest, request)
			return
		}
		v, err := s.chargeProducer.candidates.read(answer.Workspace(), id)
		if errors.Is(err, errCandidateMissing) {
			failCode(w, commands.UnsupportedCommand, request)
			return
		}
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		summary, err := summarizeCandidate(v, answer.Workspace(), id)
		if err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		detail := detailCandidate(v, summary)
		if s.issuanceDemo() && s.gate.Decide(answer, ConsoleClient, gate.Request{Action: gate.RequestApproval, Kind: "charge_approval", Resource: gate.Resource{WorkspaceID: answer.Workspace()}}).Allowed {
			detail.DemoRenewal = s.demoRenewal(answer.Workspace(), v.Envelope.Input, v.Digest)
		}
		if detail.Claimable, err = s.candidateClaimable(answer.Workspace(), v); err != nil {
			failCode(w, commands.DependencyUnavailable, request)
			return
		}
		out.Count, out.Record = 1, &detail
	}
	writeJSON(w, http.StatusOK, request, out)
}

func candidateReadPath(detail bool) map[string]any {
	parameters := []any{}
	operation := "charge.candidates.list"
	if detail {
		operation = "charge.candidates.detail"
		parameters = append(parameters, map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}})
	}
	return map[string]any{"get": map[string]any{"operationId": operation, "x-action": string(gate.ViewCost), "x-field": candidateField, "parameters": parameters, "x-session": true, "x-csrf": true,
		"x-scope": "whole authenticated workspace", "x-query": "all query parameters refused", "x-complete-list-bound": 1000,
		"responses": map[string]any{
			"200": map[string]any{"description": "Complete sorted candidate summaries, or one allowlisted detail. Optional demo_renewal on detail is recalculated or blocked for previously sealed sample charges. Detail input_lines carry account, the normalization scope (account) the candidate was captured from. Exact decimal strings; synthetic rating totals, unverified approval readiness. The commands=unconnected marker describes downstream financial actions, not the separate pricing_policy.capture command. Optional provenance.recorded_input contains historical review/digest/scope_revision, source_run, document identity/revision/digest and confirmation actor/time; it does not assert current input eligibility. Optional provenance.recorded_binding is present for a candidate captured from a linked charge binding and contains the binding ID, binding_version, binding_digest, run, account, from and to_exclusive recorded at capture, equal to the capture receipt; it does not assert that the binding is still in force. Detail provenance.recorded_lifecycle contains contract, journal_sequence, from, to_exclusive and active segments with contract_revision. Detail provenance.source_manifest contains the recorded source subject, manifest, content and attribution digests, source amount/currency fields, admission observations and per-row identity/artifact/digest/amount/currency. Both describe evidence recorded at capture, not current source or lifecycle validity, settlement, ownership or financial eligibility. No raw source cells or complete internal envelope. Detail not_sold lists lines whose outcome the policy does not sell (line, outcome). Detail claimable is a read-only claim projection that reserves nothing: one source row per usage line (csp_usage or licence) with a line-level charge, carrying the net quantity and net cost of the line and its netted members in the cost currency and a fingerprint, and one interval row per rule with rule-level terms or fee-line charges, carrying the signed rule-level amount in the rating currency; netted members, covered, basis and not-sold lines have no row; a credit usage row and a rule without exactly one mapping in the claims revision covering the period are unmapped."},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"404": readCodes(readError(commands.UnsupportedCommand), string(commands.UnsupportedCommand)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.DependencyUnavailable), string(commands.DependencyUnavailable), string(commands.AuthorityUnavailable)),
		}}}
}
