package server

import (
	"strconv"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingauthority"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

func pricingLineageFields(policy bool) []commands.Field {
	fields := []commands.Field{{Name: "supersedes", Type: commands.ID}, {Name: "supersedes_digest", Type: commands.Text}}
	if policy {
		fields = append(fields, commands.Field{Name: "template", Type: commands.ID}, commands.Field{Name: "template_digest", Type: commands.Text}, commands.Field{Name: "from", Type: commands.Text})
	}
	return fields
}

func (s *Server) pricingGuards() pricingpolicy.Guards {
	types, _ := parseRatingTypes(s.cfg.Access.RatingTypes)
	text := s.cfg.Access.FXCurrencyQuanta
	if s.fx != nil && s.fx.registry != nil {
		text = fxQuantaText(s.fx.registry.Quanta())
	}
	quanta, _ := parseFXQuanta(text)
	return pricingpolicy.Guards{Types: types, Discounts: s.cfg.Access.RatingDiscounts, Quanta: quanta}
}

func pricingPair(fields map[string]string, id, digest string) (string, string, error) {
	if (fields[id] == "") != (fields[digest] == "") {
		return "", "", pricingpolicy.ErrInvalid
	}
	return fields[id], fields[digest], nil
}

func (h pricingPolicyCommand) lineage(ctx commands.Context, r *pricingpolicy.Registry, kind string) (string, *pricingpolicy.Ref, error) {
	id, digest, err := pricingPair(ctx.Fields, "supersedes", "supersedes_digest")
	if err != nil || id == "" {
		return ctx.Target, nil, err
	}
	prior, err := r.Record(ctx.Workspace, id)
	if err == nil && prior.Proposal.Kind != kind {
		err = pricingpolicy.ErrNotFound
	}
	if err != nil {
		return "", nil, err
	}
	return prior.Proposal.Family, &pricingpolicy.Ref{ID: id, Digest: digest}, nil
}

func (h pricingPolicyCommand) proposePolicy(ctx commands.Context, r *pricingpolicy.Registry, spec pricingpolicy.Spec) (pricingpolicy.Record, error) {
	var record pricingpolicy.Record
	template, templateDigest, err := pricingPair(ctx.Fields, "template", "template_digest")
	if err != nil {
		return record, err
	}
	from := ctx.Fields["from"]
	if from != "" && from != spec.From.UTC().Format(time.DateOnly) {
		return record, pricingpolicy.ErrInvalid
	}
	if template == "" && from == "" && ctx.Fields["supersedes"] == "" && ctx.Fields["supersedes_digest"] == "" {
		if billingPolicyMembers(spec.Policy) {
			return record, pricingpolicy.ErrInvalid
		}
		err = h.s.pricingWrite(ctx.User, func(r *pricingpolicy.Registry) (e error) {
			record, e = r.Propose(ctx.Target, ctx.User, ctx.Rationale, spec)
			return e
		})
		return record, err
	}
	family, supersedes, err := h.lineage(ctx, r, pricingpolicy.KindPolicy)
	if err != nil {
		return record, err
	}
	draft := pricingpolicy.Draft{Kind: pricingpolicy.KindPolicy, Family: family, Supersedes: supersedes, Spec: spec, Guards: h.s.pricingGuards()}
	if template != "" {
		found, err := r.Record(ctx.Workspace, template)
		if err == nil && found.Proposal.Kind != pricingpolicy.KindTemplate {
			err = pricingpolicy.ErrNotFound
		}
		if err != nil {
			return record, err
		}
		draft.Template = &pricingpolicy.Ref{ID: template, Number: found.Proposal.Number, Digest: templateDigest}
	}
	err = h.s.pricingWrite(ctx.User, func(r *pricingpolicy.Registry) (e error) {
		record, e = r.ProposeDraft(ctx.Target, ctx.User, ctx.Rationale, draft)
		return e
	})
	return record, err
}

func pricingVersionFields(record pricingpolicy.Record, fields map[string]string) {
	p := record.Proposal
	if p.Kind == "" {
		return
	}
	to := p.Spec.To
	if !record.Until.IsZero() {
		to = record.Until
	}
	fields["kind"], fields["family"], fields["version"] = p.Kind, p.Family, strconv.Itoa(p.Number)
	fields["from"], fields["to"] = p.Spec.From.UTC().Format(time.DateOnly), to.UTC().Format(time.DateOnly)
	for _, ref := range []struct {
		name  string
		value *pricingpolicy.Ref
	}{{"supersedes", p.Supersedes}, {"template", p.Template}, {"superseded_by", record.SupersededBy}} {
		if ref.value == nil {
			continue
		}
		fields[ref.name], fields[ref.name+"_digest"] = ref.value.ID, ref.value.Digest
		if ref.value.Number > 0 {
			fields[ref.name+"_version"] = strconv.Itoa(ref.value.Number)
		}
	}
}

func templatePreparation(id string, spec pricingpolicy.Spec) (string, error) {
	return normalizedDigest(struct {
		Version, ID string
		Spec        pricingpolicy.Spec
	}{"synthetic-pricing-template-preparation-v1", id, spec})
}

func pricingTemplateRecord(record pricingpolicy.Record) bool {
	return record.Proposal.Kind == pricingpolicy.KindTemplate
}

func (h pricingPolicyCommand) applyTemplate(ctx commands.Context, r *pricingpolicy.Registry) (commands.Outcome, error) {
	if h.kind != "prepare" && h.kind != "propose" {
		return h.decide(ctx, r, pricingTemplateRecord)
	}
	spec, err := parseTemplateSpec(ctx.Fields["spec"], ctx.Workspace, formulaPricing{s: h.s})
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	digest, err := templatePreparation(ctx.Target, spec)
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	if h.kind == "prepare" {
		return commands.Outcome{Fields: map[string]string{"mode": "synthetic", "template": ctx.Target, "preparation_digest": digest}}, nil
	}
	if ctx.Fields["preparation_digest"] != digest {
		return commands.Outcome{}, commands.Fail(commands.EvidenceStale)
	}
	family, supersedes, err := h.lineage(ctx, r, pricingpolicy.KindTemplate)
	if err != nil {
		return commands.Outcome{}, pricingPolicyError(err)
	}
	draft := pricingpolicy.Draft{Kind: pricingpolicy.KindTemplate, Family: family, Supersedes: supersedes, Spec: spec, Guards: h.s.pricingGuards()}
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

func (s *Server) pricingTemplateDefinitions() []commands.Definition {
	var out []commands.Definition
	for _, kind := range []string{"prepare", "propose", "approve", "revoke", "inspect"} {
		mutation := kind == "propose" || kind == "approve" || kind == "revoke"
		permission := commands.Permission{Action: pricingPolicyAction("pricing_policy." + kind), Kind: pricingauthority.ResourceKind}
		if !mutation {
			permission.Action, permission.Fields = gate.ViewCost, []string{pricingauthority.EvidenceField}
		}
		var fields []commands.Field
		switch kind {
		case "prepare":
			fields = []commands.Field{{Name: "spec", Type: commands.Text, Required: true}}
		case "propose":
			fields = append([]commands.Field{{Name: "spec", Type: commands.Text, Required: true}, {Name: "preparation_digest", Type: commands.Text, Required: true}}, pricingLineageFields(false)...)
		case "approve", "revoke":
			fields = []commands.Field{{Name: "digest", Type: commands.Text, Required: true}}
		}
		refusals := []commands.Code{commands.EvidenceStale}
		if kind == "approve" {
			refusals = append(refusals, commands.SelfApprovalDenied)
		}
		out = append(out, commands.Definition{ID: "pricing_template." + kind, Permission: permission, Mutating: mutation, Rationale: mutation, Fields: fields, Refusals: refusals,
			Handler: pricingPolicyCommand{s: s, kind: kind, template: true}})
	}
	return out
}
