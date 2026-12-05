package server

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/contracts"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

type chargeBindingRequest struct {
	Customer        string            `json:"customer"`
	Entity          string            `json:"entity"`
	Contract        string            `json:"contract"`
	BillingProfile  string            `json:"billing_profile"`
	From            string            `json:"from"`
	To              string            `json:"to"`
	Provider        string            `json:"provider"`
	SourceVersion   string            `json:"source_version"`
	MappingRevision string            `json:"mapping_revision"`
	Accounts        []string          `json:"accounts"`
	Fields          map[string]string `json:"fields"`
	Classes         map[string]string `json:"classes"`
	Usage           string            `json:"usage,omitempty"`
	Outcome         string            `json:"outcome,omitempty"`
}

func uniqueJSONKeys(d *json.Decoder, depth int) bool {
	token, err := d.Token()
	if err != nil || depth > 3 {
		return false
	}
	switch token {
	case json.Delim('{'):
		var seen []string
		for d.More() {
			key, err := d.Token()
			name, ok := key.(string)
			if err != nil || !ok || slices.ContainsFunc(seen, func(other string) bool { return other == name || depth == 0 && strings.EqualFold(other, name) }) || !uniqueJSONKeys(d, depth+1) {
				return false
			}
			seen = append(seen, name)
		}
		_, err = d.Token()
		return err == nil
	case json.Delim('['):
		for d.More() {
			if !uniqueJSONKeys(d, depth+1) {
				return false
			}
		}
		_, err = d.Token()
		return err == nil
	}
	return true
}

func bindingDay(text string) (time.Time, bool) {
	day, err := time.Parse(time.DateOnly, text)
	return day.UTC(), err == nil && day.Format(time.DateOnly) == text
}

func parseChargeBinding(raw, workspace string) (pricingpolicy.Spec, pricingpolicy.BindingMapping, error) {
	var in chargeBindingRequest
	var spec pricingpolicy.Spec
	var m pricingpolicy.BindingMapping
	if len(raw) == 0 || len(raw) > pricingPolicyFieldBytes || !pricingJSONUnicode(raw) {
		return spec, m, pricingpolicy.ErrInvalid
	}
	check := json.NewDecoder(strings.NewReader(raw))
	if !uniqueJSONKeys(check, 0) {
		return spec, m, pricingpolicy.ErrInvalid
	}
	if _, err := check.Token(); err != io.EOF {
		return spec, m, pricingpolicy.ErrInvalid
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		return spec, m, pricingpolicy.ErrInvalid
	}
	from, okFrom := bindingDay(in.From)
	to, okTo := bindingDay(in.To)
	if !okFrom || !okTo || len(in.Accounts) < 1 || len(in.Accounts) > 100 || len(in.Fields) > 100 || len(in.Classes) < 1 || len(in.Classes) > 100 {
		return spec, m, pricingpolicy.ErrInvalid
	}
	spec = pricingpolicy.Spec{Mode: "synthetic", Scope: pricingpolicy.Scope{Workspace: workspace, Customer: in.Customer, Entity: in.Entity, Contract: in.Contract, BillingProfile: in.BillingProfile}, From: from, To: to}
	m = pricingpolicy.BindingMapping{Provider: in.Provider, SourceVersion: in.SourceVersion, MappingRevision: in.MappingRevision, Accounts: slices.Clone(in.Accounts), Fields: map[string]string{},
		Classes: map[string]rating.Class{}, Usage: in.Usage, Outcome: in.Outcome}
	slices.Sort(m.Accounts)
	ids := []string{in.Customer, in.Entity, in.Contract, in.BillingProfile, in.Provider, in.SourceVersion, in.MappingRevision}
	ids = append(ids, m.Accounts...)
	for field, source := range in.Fields {
		m.Fields[field] = source
		ids = append(ids, field, source)
	}
	for value, class := range in.Classes {
		m.Classes[value] = rating.Class(class)
		ids = append(ids, value)
		if !slices.Contains([]rating.Class{rating.CSPUsage, rating.ServiceFee, rating.Licence, rating.Other}, rating.Class(class)) {
			return spec, m, pricingpolicy.ErrInvalid
		}
	}
	for _, id := range ids {
		if !validRequestID(id) {
			return spec, m, pricingpolicy.ErrInvalid
		}
	}
	for _, id := range []string{in.Usage, in.Outcome} {
		if id != "" && !validRequestID(id) {
			return spec, m, pricingpolicy.ErrInvalid
		}
	}
	if len(slices.Compact(slices.Clone(m.Accounts))) != len(m.Accounts) || !from.Before(to) {
		return spec, m, pricingpolicy.ErrInvalid
	}
	return spec, m, nil
}

func chargeBindingRequestOf(spec pricingpolicy.Spec, m pricingpolicy.BindingMapping) chargeBindingRequest {
	out := chargeBindingRequest{Customer: spec.Scope.Customer, Entity: spec.Scope.Entity, Contract: spec.Scope.Contract, BillingProfile: spec.Scope.BillingProfile,
		From: spec.From.UTC().Format(time.DateOnly), To: spec.To.UTC().Format(time.DateOnly), Provider: m.Provider, SourceVersion: m.SourceVersion, MappingRevision: m.MappingRevision,
		Accounts: append([]string{}, m.Accounts...), Fields: map[string]string{}, Classes: map[string]string{}, Usage: m.Usage, Outcome: m.Outcome}
	for field, source := range m.Fields {
		out.Fields[field] = source
	}
	for value, class := range m.Classes {
		out.Classes[value] = string(class)
	}
	return out
}

func chargeBindingText(record pricingpolicy.Record) (string, error) {
	if record.Proposal.Binding == nil {
		return "", pricingpolicy.ErrInvalid
	}
	body, err := json.Marshal(chargeBindingRequestOf(record.Proposal.Spec, *record.Proposal.Binding))
	return string(body), err
}

func chargeBindingPreparation(id string, spec pricingpolicy.Spec, m pricingpolicy.BindingMapping) (string, error) {
	return normalizedDigest(struct {
		Version, ID string
		Binding     chargeBindingRequest
	}{"synthetic-charge-binding-preparation-v1", id, chargeBindingRequestOf(spec, m)})
}

func (h pricingPolicyCommand) bindingScope(scope pricingpolicy.Scope, from time.Time) error {
	s := h.s
	day, err := contracts.NewDay(from.Year(), int(from.Month()), from.Day())
	if err != nil {
		return pricingpolicy.ErrInvalid
	}
	ref, err := s.contractRefs().Ref(scope.Workspace, scope.Contract, day)
	if err != nil {
		return err
	}
	meta := s.contracts.get(scope.Workspace, scope.Contract)
	if !ref.Known || ref.Voided || meta == nil || meta.profile != scope.BillingProfile {
		return pricingpolicy.ErrNotFound
	}
	contract, err := s.orgs.ContractRevision(scope.Workspace, scope.Contract, ref.Revision)
	if err != nil {
		return err
	}
	if contract.CustomerID != scope.Customer || contract.SellerID != scope.Entity {
		return pricingpolicy.ErrInvalid
	}
	return nil
}

func chargeBindingRecord(record pricingpolicy.Record) bool {
	return record.Proposal.Kind == pricingpolicy.KindBinding
}

func (h pricingPolicyCommand) applyBinding(ctx commands.Context, r *pricingpolicy.Registry) (commands.Outcome, error) {
	switch h.kind {
	case "link":
		return h.recordLink(ctx, r)
	case "prepare", "propose":
	default:
		return h.decide(ctx, r, chargeBindingRecord)
	}
	spec, mapping, err := parseChargeBinding(ctx.Fields["binding"], ctx.Workspace)
	if err == nil {
		err = h.bindingScope(spec.Scope, spec.From)
	}
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	digest, err := chargeBindingPreparation(ctx.Target, spec, mapping)
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	if h.kind == "prepare" {
		return commands.Outcome{Fields: map[string]string{"mode": "synthetic", "binding": ctx.Target, "preparation_digest": digest}}, nil
	}
	if ctx.Fields["preparation_digest"] != digest {
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	}
	family, supersedes, err := h.lineage(ctx, r, pricingpolicy.KindBinding)
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	draft := pricingpolicy.Draft{Kind: pricingpolicy.KindBinding, Family: family, Supersedes: supersedes, Spec: spec, Binding: &mapping}
	var record pricingpolicy.Record
	err = h.s.pricingWrite(ctx.User, func(r *pricingpolicy.Registry) (e error) {
		record, e = r.ProposeDraft(ctx.Target, ctx.User, ctx.Rationale, draft)
		return e
	})
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	return commands.Outcome{Fields: pricingPolicyReceipt(record), BusinessState: record.State, ResultRevision: h.s.Next()}, nil
}

func (p *normalizedCharges) linkRun(workspace, id string) (pricingpolicy.Run, error) {
	view, err := p.normal.Run(workspace, id)
	if errors.Is(err, normalize.ErrNotFound) {
		return pricingpolicy.Run{}, pricingpolicy.ErrNotFound
	}
	if err != nil {
		return pricingpolicy.Run{}, err
	}
	spec := view.Spec
	if spec.Window == nil {
		return pricingpolicy.Run{}, pricingpolicy.ErrRejected
	}
	effective, err := p.normal.Effective(workspace, normalize.CountKey{Provider: spec.Mapping.Provider, Scope: spec.Input.Scope, Period: spec.Input.Period, Target: spec.Mapping.Target})
	if err != nil {
		return pricingpolicy.Run{}, err
	}
	return pricingpolicy.Run{ID: id, Closed: view.State == normalize.Closed, Effective: effective.Standing == normalize.Counted && effective.Usable && effective.Run == id,
		Provider: spec.Mapping.Provider, Account: spec.Input.Scope, SourceVersion: spec.Mapping.SourceVersion, MappingRevision: strconv.FormatUint(spec.Revision, 10),
		From: spec.Window.From.UTC(), To: spec.Window.To.UTC()}, nil
}

func (s *chargeCandidates) live(workspace string, scope pricingpolicy.Scope, from, to time.Time, policies *pricingpolicy.Registry) (bool, error) {
	var priced []string
	s.mu.Lock()
	for key, record := range s.records {
		if key[0] != workspace {
			continue
		}
		var envelope struct {
			Input struct {
				From, To   string
				Normalized struct {
					Binding struct{ Contract, BillingProfile string }
					Pricing *struct{ Proposal struct{ ID string } }
				}
			}
		}
		if err := json.Unmarshal(record.envelope, &envelope); err != nil {
			s.mu.Unlock()
			return false, err
		}
		in := envelope.Input
		start, okStart := bindingDay(in.From)
		end, okEnd := bindingDay(in.To)
		if in.Normalized.Binding.Contract != scope.Contract || in.Normalized.Binding.BillingProfile != scope.BillingProfile {
			continue
		}
		if !okStart || !okEnd {
			s.mu.Unlock()
			return false, errCandidateInvalid
		}
		if !start.Before(to) || !from.Before(end.AddDate(0, 0, 1)) {
			continue
		}
		if in.Normalized.Pricing == nil {
			s.mu.Unlock()
			return true, nil
		}
		priced = append(priced, in.Normalized.Pricing.Proposal.ID)
	}
	s.mu.Unlock()
	for _, id := range priced {
		record, err := policies.Record(workspace, id)
		if err != nil && !errors.Is(err, pricingpolicy.ErrNotFound) {
			return false, err
		}
		if err != nil || record.State != pricingpolicy.Revoked {
			return true, nil
		}
	}
	return false, nil
}

func chargeLinkError(err error) error {
	switch {
	case errors.Is(err, pricingpolicy.ErrConflict):
		return commands.Fail(commands.RevisionConflict)
	case errors.Is(err, pricingpolicy.ErrRejected):
		return commands.Fail(commands.PrerequisiteFailed)
	}
	return pricingPolicyError(err)
}

func (h pricingPolicyCommand) recordLink(ctx commands.Context, r *pricingpolicy.Registry) (commands.Outcome, error) {
	p := h.s.chargeProducer
	record, err := r.Record(ctx.Workspace, ctx.Target)
	if err == nil && !chargeBindingRecord(record) {
		err = pricingpolicy.ErrNotFound
	}
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	run, err := p.linkRun(ctx.Workspace, ctx.Fields["run"])
	if errors.Is(err, pricingpolicy.ErrNotFound) {
		return commands.Outcome{}, commands.Fail(commands.PermissionDenied)
	}
	if err != nil {
		return commands.Outcome{}, chargeLinkError(err)
	}
	if ctx.Fields["period"] != run.From.Format(time.DateOnly) {
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	}
	scope := record.Proposal.Spec.Scope
	live, err := p.candidates.live(ctx.Workspace, scope, run.From, run.To, r)
	if err != nil {
		return commands.Outcome{}, commands.Fail(commands.DependencyUnavailable)
	}
	var link pricingpolicy.BindingLink
	err = h.s.pricingWrite(ctx.User, func(r *pricingpolicy.Registry) (e error) {
		link, e = r.RecordLink(scope, ctx.User, run, live)
		return e
	})
	if err != nil {
		return commands.Outcome{}, chargeLinkError(err)
	}
	return commands.Outcome{Fields: chargeLinkFields(link), BusinessState: "linked", ResultRevision: h.s.Next()}, nil
}

func chargeLinkFields(link pricingpolicy.BindingLink) map[string]string {
	return map[string]string{"mode": "synthetic", "binding": link.Binding.ID, "binding_version": strconv.Itoa(link.Binding.Number), "binding_digest": link.Binding.Digest, "run": link.Run,
		"account": link.Account, "contract": link.Scope.Contract, "billing_profile": link.Scope.BillingProfile, "from": link.From.Format(time.DateOnly), "to": link.To.Format(time.DateOnly),
		"receipt": "historical_link"}
}

func (s *Server) chargeBindingDefinitions() []commands.Definition {
	var out []commands.Definition
	for _, kind := range []string{"prepare", "propose", "approve", "revoke", "inspect", "link"} {
		mutation := kind != "prepare" && kind != "inspect"
		permission := commands.Permission{Action: pricingPolicyAction("pricing_policy." + kind), Kind: pricingauthority.ResourceKind}
		id := "charge_binding." + kind
		var fields []commands.Field
		switch kind {
		case "prepare":
			fields = []commands.Field{{Name: "binding", Type: commands.Text, Required: true}}
		case "propose":
			fields = append([]commands.Field{{Name: "binding", Type: commands.Text, Required: true}, {Name: "preparation_digest", Type: commands.Text, Required: true}}, pricingLineageFields(false)...)
		case "approve", "revoke":
			fields = []commands.Field{{Name: "digest", Type: commands.Text, Required: true}}
		case "link":
			id, permission.Action = "charge_link.record", gate.UsePricingPolicy
			fields = []commands.Field{{Name: "run", Type: commands.ID, Required: true}, {Name: "period", Type: commands.Text, Required: true}}
		}
		if !mutation {
			permission.Action, permission.Fields = gate.ViewCost, []string{pricingauthority.EvidenceField}
		}
		refusals := []commands.Code{commands.EvidenceStale}
		if kind == "approve" {
			refusals = append(refusals, commands.SelfApprovalDenied)
		}
		out = append(out, commands.Definition{ID: id, Permission: permission, Mutating: mutation, Rationale: mutation, Fields: fields, Refusals: refusals,
			Handler: pricingPolicyCommand{s: s, kind: kind, binding: true}})
	}
	return out
}
