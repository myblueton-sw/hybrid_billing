package demoload

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type charged struct {
	review, digest, revision      string
	binding, policy, policyDigest string
}

func (l *loader) ingest() error {
	fx := l.fx
	period := fx.label()
	adoption := map[string]string{"provider": provider, "source_version": sourceVersion, "revision": "1"}
	got, err := l.admin.command("normalization.mapping_declare", "normalization", map[string]string{"provider": provider, "source_version": sourceVersion, "expected": "0"}, true)
	if _, err = l.expect("mapping declare", got, err); err != nil {
		return err
	}
	got, err = l.admin.command("normalization.mapping_adopt_propose", "normalization", adoption, true)
	if _, err = l.expect("mapping adoption proposal", got, err); err != nil {
		return err
	}
	got, err = l.admin2.command("normalization.mapping_adopt_approve", "normalization", adoption, true)
	if _, err = l.expect("mapping adoption approval", got, err, "adopted"); err != nil {
		return err
	}
	l.say("ok", "mapping", fmt.Sprintf("%s %s revision 1 declared by admin, adopted by admin2", provider, sourceVersion))
	if l.deliver == nil {
		l.say("skip", "connection", l.manual+"; "+manualPath)
		if err := l.upload(); err != nil {
			return err
		}
	} else if err := l.connected(); err != nil {
		return err
	}
	stated := fx.currency + "=" + fx.total
	got, err = l.admin2.command("intake.source_publish", "intake", map[string]string{"provider": provider, "scope": fx.account, "period": period, "expected": "0"}, true)
	if got, err = l.expect("publication", got, err, "published"); err != nil {
		return err
	}
	l.say("ok", "publication", "manifest "+got.field("manifest")+" published by admin2")
	run := map[string]string{"run": l.id(""), "provider": provider, "source_version": sourceVersion, "scope": fx.account, "period": period, "manifest": got.field("manifest"),
		"cost_field": "BilledCost", "currency_field": "BillingCurrency", "expected": stated}
	got, err = l.admin.command("normalization.normalization_run", "normalization", run, true)
	if got, err = l.expect("normalization run", got, err, "closed"); err != nil {
		return err
	}
	if got.field("standing") != "counted" {
		return fmt.Errorf("normalization run: standing %q, want counted", got.field("standing"))
	}
	l.say("ok", "normalization run", fmt.Sprintf("%s closed, %s, billing %s, counted", l.id(""), got.field("format"), got.field("billing")))
	return l.review()
}

func (l *loader) upload() error {
	fx := l.fx
	period := fx.label()
	stated := fx.currency + "=" + fx.total
	fields := url.Values{"provider": {provider}, "scope": {fx.account}, "period": {period}, "document": {"invoice-" + period}, "revision": {"1"},
		"sender": {"Synthetic provider"}, "recipient": {"Sample workspace"}, "original_number": {"INV-" + period}, "stated_totals": {stated},
		"source_version": {sourceVersion}, "mapping_target": {mappingTarget}, "mapping_revision": {"1"}, "cost_field": {"BilledCost"}, "currency_field": {"BillingCurrency"}}
	got, err := l.admin.upload(fields, fx.raw)
	if got, err = l.expect("upload", got, err); err != nil {
		return err
	}
	l.say("ok", "upload", fmt.Sprintf("artifact %s, %s rows, %s, state %s", got.field("artifact"), got.field("rows"), stated, got.State))
	return nil
}

func (l *loader) review() error {
	prepare := map[string]string{"run": l.id(""), "document": "provider-invoice-" + l.fx.label(), "document_revision": "1", "currency": l.fx.currency, "field": "billed_cost", "total": l.fx.total}
	review := l.id("-review")
	got, err := l.admin.command("input.prepare", review, prepare, true)
	if got, err = l.expect("input review preparation", got, err, "awaiting_confirmation"); err != nil {
		return err
	}
	digest := got.field("digest")
	got, err = l.admin2.command("input.confirm_publish", review, map[string]string{"digest": digest, "scope_revision": "0"}, true)
	if got, err = l.expect("input review confirmation", got, err, "eligible"); err != nil {
		return err
	}
	revision := got.field("scope_revision")
	if revision == "" {
		revision = "1"
	}
	l.say("ok", "input review", review+" prepared by admin, confirmed by admin2, eligible")
	l.state.review, l.state.digest, l.state.revision = review, digest, revision
	return nil
}

func (l *loader) onboard() error {
	got, err := l.admin.command("organization.party_create", "organizations", map[string]string{"id": "demo-customer", "kind": "legal_entity", "name": "Demo Customer"}, true)
	if _, err = l.expect("customer", got, err, "created"); err != nil {
		return err
	}
	profile := map[string]string{"id": "demo-profile", "name": "Demo Customer invoices", "path": "external_invoice", "issuer": seller, "buyer": "demo-customer", "payer": "demo-customer", "currency": l.fx.currency}
	got, err = l.admin.command("organization.billing_profile_create", "organizations", profile, true)
	if _, err = l.expect("billing profile", got, err, "created"); err != nil {
		return err
	}
	l.say("ok", "customer", "demo-customer with billing profile demo-profile")
	attribution := map[string]string{"member": "demo-account", "target": "demo-customer", "from": l.today.Format(time.DateOnly)}
	got, err = l.admin.command("relationship.attribute_account", "relationships", attribution, true)
	if got, err = l.expect("attribution", got, err); err != nil {
		return err
	}
	plan := got.field("plan")
	got, err = l.admin2.command("relationship.activate", plan, map[string]string{}, true)
	if err != nil {
		return fmt.Errorf("activation: %w", err)
	}
	switch {
	case got.Status == http.StatusOK:
		l.say("ok", "attribution", "demo-account to demo-customer, plan "+plan+" proposed by admin, activated by admin2")
	case got.Code == "prerequisite_failed":
		l.say("skip", "attribution activation", "plan "+plan+" stays proposed: the API computes no plan impact, so activation answers prerequisite_failed")
	default:
		return fmt.Errorf("activation: %s", got.failure())
	}
	return nil
}

func (l *loader) price() error {
	fx := l.fx
	binding, _ := json.Marshal(map[string]any{"customer": customer, "entity": seller, "contract": contract, "billing_profile": billingProfile, "from": fx.firstDay(), "to": fx.nextMonth(),
		"provider": provider, "source_version": sourceVersion, "mapping_revision": "1", "accounts": []string{fx.account},
		"fields":  map[string]string{"class": "charge_category", "quantity": "pricing_quantity", "sku": "sku_price_id", "service": "service_name"},
		"classes": map[string]string{"Usage": "csp_usage"}, "usage": "sku_price_id"})
	id := l.id("-binding")
	got, err := l.admin2.read("charge_binding.prepare", id, map[string]string{"binding": string(binding)})
	if got, err = l.expect("binding preparation", got, err); err != nil {
		return err
	}
	got, err = l.admin2.command("charge_binding.propose", id, map[string]string{"binding": string(binding), "preparation_digest": got.field("preparation_digest")}, true)
	if got, err = l.expect("binding proposal", got, err, "pending"); err != nil {
		return err
	}
	got, err = l.admin3.command("charge_binding.approve", id, map[string]string{"digest": got.field("digest")}, true)
	if _, err = l.expect("binding approval", got, err, "approved"); err != nil {
		return err
	}
	l.say("ok", "charge binding", fmt.Sprintf("%s for %s, %s to %s, proposed by admin2, approved by admin3", id, fx.account, fx.firstDay(), fx.nextMonth()))
	policy := l.id("-policy")
	digest, err := l.policy(policy)
	if err != nil {
		return err
	}
	l.say("ok", "pricing policy", policy+" pass-through in "+fx.currency+", proposed by admin2, approved by admin3")
	got, err = l.admin2.command("charge_link.record", id, map[string]string{"run": l.id(""), "period": fx.firstDay()}, true)
	if _, err = l.expect("run link", got, err, "linked"); err != nil {
		return err
	}
	l.say("ok", "run link", l.id("")+" linked to "+id+" by admin2")
	l.state.binding, l.state.policy, l.state.policyDigest = id, policy, digest
	return nil
}

func (l *loader) policy(id string) (string, error) {
	fx := l.fx
	rule := map[string]any{"ID": "pass", "Level": "default", "Key": "", "Type": "pass_through", "Rate": "", "Margin": "", "Price": map[string]any{"Amount": "", "Per": 0},
		"Included": "", "Tiers": []any{}, "Amount": "", "Discounts": []any{}, "Minimum": "", "Maximum": ""}
	spec, _ := json.Marshal(map[string]any{"Mode": "synthetic",
		"Scope": map[string]string{"Workspace": "sample-workspace", "Customer": customer, "Entity": seller, "Contract": contract, "BillingProfile": billingProfile},
		"From":  fx.firstDay() + "T00:00:00Z", "To": fx.period.AddDate(0, 3, 0).Format(time.DateOnly) + "T00:00:00Z",
		"Policy": map[string]any{"ID": id, "Version": "1", "Currency": fx.currency, "CostBasis": "billed", "Quantum": "0.01", "Mode": "half_even", "Path": "resale",
			"Eligible": []string{"csp_usage"}, "Rules": []any{rule}},
		"Profile": map[string]any{"ID": "focus-rating", "Revision": "1", "InputIntegerDigits": 20, "InputScale": 18, "ResultIntegerDigits": 26, "ResultScale": 18, "IntermediateDigits": 80},
		"Limits":  map[string]any{"Rules": 20, "Tiers": 20, "Discounts": 20, "Lines": 1000, "Intermediate": 80}})
	got, err := l.admin2.read("pricing_policy.prepare", id, map[string]string{"spec": string(spec)})
	if got, err = l.expect("policy preparation", got, err); err != nil {
		return "", err
	}
	fields := map[string]string{"spec": string(spec), "from": fx.firstDay()}
	for _, name := range []string{"contract_revision", "billing_revision", "target_fingerprint", "preparation_digest"} {
		fields[name] = got.field(name)
	}
	got, err = l.admin2.command("pricing_policy.propose", id, fields, true)
	if got, err = l.expect("policy proposal", got, err, "pending"); err != nil {
		return "", err
	}
	digest := got.field("digest")
	got, err = l.admin3.command("pricing_policy.approve", id, map[string]string{"digest": digest}, true)
	if _, err = l.expect("policy approval", got, err, "approved"); err != nil {
		return "", err
	}
	return digest, nil
}
