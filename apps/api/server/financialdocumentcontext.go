package server

import (
	"encoding/json"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/erpledger"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

func (a *financialERP) documentContextERP(workspace string, c chargeCandidate) (erpledger.ConnectionView, error) {
	connection, err := a.ledger.ConnectionOf(workspace, syntheticDocumentConnection)
	if err != nil {
		return connection, commands.Fail(commands.DependencyUnavailable)
	}
	conn := connection.Connection
	if conn.ID != syntheticDocumentConnection || !validRequestID(connection.Author) || !slices.Contains(conn.Capabilities, erpledger.CommandPrepare) {
		return connection, commands.Fail(commands.PrerequisiteFailed)
	}
	for _, key := range [][2]string{{"customer", c.Envelope.Input.Customer}, {"product", syntheticDocumentProduct}, {"tax", syntheticDocumentTax}} {
		mapping, err := a.ledger.MappingOf(workspace, conn.ID, key[0], key[1])
		if err != nil {
			return connection, commands.Fail(commands.DependencyUnavailable)
		}
		if mapping.Mapping.Connection != conn.ID || mapping.Mapping.Kind != key[0] || mapping.Mapping.Platform != key[1] || !validRequestID(mapping.Mapping.External) || !validRequestID(mapping.Author) || mapping.Revision < 1 || mapping.At.IsZero() {
			return connection, commands.Fail(commands.EvidenceStale)
		}
	}
	survey, err := a.ledger.SurveyOf(workspace, conn.ID, c.Envelope.Input.Customer, c.Envelope.Input.Normalized.Binding.Period)
	if err != nil {
		return connection, commands.Fail(commands.DependencyUnavailable)
	}
	if survey.Survey.Connection != conn.ID || survey.Survey.Customer != c.Envelope.Input.Customer || survey.Survey.Period != c.Envelope.Input.Normalized.Binding.Period || survey.Survey.Outcome != erpledger.SurveyComplete || !validRequestID(survey.Author) || !validRequestID(survey.Survey.Evidence) || survey.At.IsZero() {
		return connection, commands.Fail(commands.EvidenceStale)
	}
	return connection, nil
}

func (a *financialERP) documentContextLocked(ctx commands.Context) (map[string]string, error) {
	if err := a.documentPermission(ctx.Workspace, ctx.User, gate.ViewCost); err != nil {
		return nil, err
	}
	subject, err := a.server.currentFinancialChargeLocked(ctx.Workspace, ctx.Target, ctx.Fields["digest"], ctx.User)
	if err != nil {
		return nil, err
	}
	_, binding, err := a.server.financialChargeRecord(ctx.Workspace, ctx.Target)
	if err != nil {
		return nil, financialChargeEvidenceError(err)
	}
	if a.server.chargeProducer == nil {
		return nil, commands.Fail(commands.UnsupportedCapability)
	}
	candidate, err := a.server.chargeProducer.candidates.financialCandidate(ctx.Workspace, binding.Candidate)
	if err != nil {
		return nil, financialChargeEvidenceError(err)
	}
	if candidate.Digest != binding.CandidateDigest || candidate.Envelope.Input.ID != binding.Candidate || candidate.Envelope.Input.Workspace != ctx.Workspace {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	connection, err := a.documentContextERP(ctx.Workspace, candidate)
	if err != nil {
		return nil, err
	}
	charges, _, err := documentCandidateShape(a.server.replayERP(candidate), subject, connection)
	if err != nil {
		return nil, financialChargeEvidenceError(err)
	}
	proof, err := a.server.adjustmentForDocument(candidate)
	if err != nil || restateAdjustment(proof, candidate, charges, connection.Connection.Scale) != nil {
		return nil, commands.Fail(commands.EvidenceStale)
	}
	in := candidate.Envelope.Input
	facts := map[string]any{"candidate": binding.Candidate, "candidate_digest": binding.CandidateDigest, "profile": "synthetic_individual_net_v1", "currency": subject.Currency, "total": subject.Amount, "customer": in.Customer, "period": in.Normalized.Binding.Period, "organization": in.Normalized.Document, "erp": map[string]any{"connection": connection.Connection.ID, "product": syntheticDocumentProduct, "tax_code": syntheticDocumentTax, "scale": connection.Connection.Scale}}
	if proof != nil {
		facts["rated_total"] = subject.Amount
		facts["adjustment_id"] = proof.ID
		facts["adjustment_subject"] = proof.Subject
		adjusted, parseErr := parseBillRunAmount(proof.Total)
		if parseErr != nil {
			return nil, commands.Fail(commands.EvidenceStale)
		}
		facts["total"] = adjusted.String()
	}
	conversion, indexed := documentFXFacts(candidate)
	if conversion != nil {
		facts["fx"] = conversion
	}
	lines := map[string]map[string]string{}
	for index, row := range indexed {
		lines[candidate.Envelope.Result.Charges[index].Line] = row
	}
	header, err := json.Marshal(facts)
	if err != nil {
		return nil, commands.Fail(commands.DependencyUnavailable)
	}
	var rows []documentHistoryRow
	for _, charge := range charges {
		value := map[string]string{"line": charge.Line, "rule": charge.Rule, "kind": charge.Kind, "amount": charge.Amount}
		for name, text := range lines[charge.Line] {
			value[name] = text
		}
		rows = append(rows, documentHistoryRow{id: charge.Line, value: value})
	}
	permission, err := json.Marshal(documentPermissionAdvice(a.documentPermission(ctx.Workspace, ctx.User, gate.ProposeDocumentEvidence)))
	if err != nil {
		return nil, commands.Fail(commands.DependencyUnavailable)
	}
	fields, err := documentPage(rows, map[string]string{"mode": "synthetic", "request": ctx.Target, "request_digest": ctx.Fields["digest"], "header": string(header), "proposal_permission": string(permission)}, ctx.Fields["after"], ctx.Fields["snapshot"], ctx.Resolved)
	if err != nil {
		return nil, err
	}
	if err = a.boundedDocumentFields(fields); err != nil {
		return nil, err
	}
	return fields, nil
}
