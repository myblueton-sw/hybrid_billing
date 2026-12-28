package demoload

import (
	"encoding/json"
	"fmt"
	maputil "maps"
	"net/http"
	"strings"
	"time"
)

const (
	contractsTarget  = "contracts"
	resaleComponents = "cloud-usage,provider_charge," + seller + ",true;managed-service,seller_service,,true"
)

func (l *loader) customers() error {
	for _, c := range l.targets() {
		if c.Existing {
			continue
		}
		got, err := l.admin3.command("organization.party_create", "organizations", map[string]string{"id": c.ID, "kind": "legal_entity", "name": c.Name}, true)
		if _, err = l.expect("customer "+c.ID, got, err, "created"); err != nil {
			return err
		}
		profile := map[string]string{"id": c.Profile, "name": c.Name + " invoices", "path": "external_invoice", "issuer": seller, "buyer": c.ID, "payer": c.ID, "currency": datasetCurrency}
		got, err = l.admin3.command("organization.billing_profile_create", "organizations", profile, true)
		if _, err = l.expect("billing profile "+c.Profile, got, err, "created"); err != nil {
			return err
		}
		terms := map[string]string{"contract": c.Contract, "provider_ref": "demo-ref-" + strings.TrimPrefix(c.ID, "demo-"), "customer": c.ID, "seller": seller, "path": "resale",
			"components": resaleComponents}
		got, err = l.admin.command("contract.terms_propose", contractsTarget, terms, true)
		if got, err = l.expect("contract terms "+c.Contract, got, err, "proposed"); err != nil {
			return err
		}
		got, err = l.admin2.command("contract.terms_approve", contractsTarget, map[string]string{"contract": c.Contract, "digest": got.field("digest")}, true)
		if _, err = l.expect("contract terms approval "+c.Contract, got, err, "approved"); err != nil {
			return err
		}
		start := map[string]string{"contract": c.Contract, "name": strings.TrimSuffix(c.Name, " (synthetic)") + " managed cloud (synthetic)", "profile": c.Profile,
			"from": l.today.Format(time.DateOnly), "continuation": "until_ended"}
		got, err = l.admin.command("contract.start_propose", contractsTarget, start, true)
		if got, err = l.expect("contract start "+c.Contract, got, err, "proposed"); err != nil {
			return err
		}
		got, err = l.admin2.command("contract.start_approve", contractsTarget, map[string]string{"contract": c.Contract, "digest": got.field("digest")}, true)
		if _, err = l.expect("contract start approval "+c.Contract, got, err, "approved"); err != nil {
			return err
		}
		l.say("ok", "customer", fmt.Sprintf("%s with billing profile %s created by admin3; resale contract %s from %s, terms and start proposed by admin, approved by admin2",
			c.ID, c.Profile, c.Contract, l.today.Format(time.DateOnly)))
	}
	return nil
}

func (l *loader) onboard() error {
	got, err := l.admin.command("organization.party_create", "organizations", map[string]string{"id": "demo-customer", "kind": "legal_entity", "name": "Demo Customer"}, true)
	if _, err = l.expect("customer", got, err, "created"); err != nil {
		return err
	}
	profile := map[string]string{"id": "demo-profile", "name": "Demo Customer invoices", "path": "external_invoice", "issuer": seller, "buyer": "demo-customer", "payer": "demo-customer", "currency": datasetCurrency}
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
	for _, c := range l.targets() {
		if err := l.priceCustomer(c); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) priceCustomer(c DemoCustomer) error {
	f := l.primary(c.ID)
	state, ok := l.reviews[c.ID]
	if !ok {
		return fmt.Errorf("pricing %s: no confirmed input review", c.ID)
	}
	first, next := f.Period.Format(time.DateOnly), f.Period.AddDate(0, 1, 0).Format(time.DateOnly)
	binding, _ := json.Marshal(map[string]any{"customer": c.ID, "entity": seller, "contract": c.Contract, "billing_profile": c.Profile, "from": first, "to": next,
		"provider": f.Account.Provider, "source_version": sourceVersion, "mapping_revision": "1", "accounts": []string{f.Account.ID},
		"fields":  map[string]string{"class": "charge_category", "quantity": "pricing_quantity", "sku": "sku_price_id"},
		"classes": map[string]string{"Usage": "csp_usage", "Purchase": "service_fee", "Credit": "csp_usage"}, "usage": "sku_price_id"})
	id := state.run + "-binding"
	got, err := l.admin2.read("charge_binding.prepare", id, map[string]string{"binding": string(binding)})
	if got, err = l.expect("binding preparation "+id, got, err); err != nil {
		return err
	}
	got, err = l.admin2.command("charge_binding.propose", id, map[string]string{"binding": string(binding), "preparation_digest": got.field("preparation_digest")}, true)
	if got, err = l.expect("binding proposal "+id, got, err, "pending"); err != nil {
		return err
	}
	got, err = l.admin3.command("charge_binding.approve", id, map[string]string{"digest": got.field("digest")}, true)
	if _, err = l.expect("binding approval "+id, got, err, "approved"); err != nil {
		return err
	}
	l.say("ok", "charge binding", fmt.Sprintf("%s for %s %s (%s), %s to %s, proposed by admin2, approved by admin3", id, c.ID, f.Account.ID, providerOf(f.Account.Provider).Name, first, next))
	policy := state.run + "-policy"
	digest, err := l.policy(policy, c, f)
	if err != nil {
		return err
	}
	rule := "pass-through"
	if c.Markup != "" {
		rule = "markup " + c.Markup
	}
	l.say("ok", "pricing policy", policy+" "+rule+" in "+f.Currency+", proposed by admin2, approved by admin3")
	got, err = l.admin2.command("charge_link.record", id, map[string]string{"run": state.run, "period": first}, true)
	if _, err = l.expect("run link "+state.run, got, err, "linked"); err != nil {
		return err
	}
	l.say("ok", "run link", state.run+" linked to "+id+" by admin2")
	state.binding, state.policy, state.policyDigest = id, policy, digest
	l.reviews[c.ID] = state
	return nil
}

func (l *loader) policy(id string, c DemoCustomer, f DatasetFile) (string, error) {
	rule := map[string]any{"ID": "pass", "Level": "default", "Key": "", "Type": "pass_through", "Rate": "", "Margin": "", "Price": map[string]any{"Amount": "", "Per": 0},
		"Included": "", "Tiers": []any{}, "Amount": "", "Discounts": []any{}, "Minimum": "", "Maximum": ""}
	if c.Markup != "" {
		rule["ID"], rule["Type"], rule["Rate"] = "markup", "markup", c.Markup
	}
	rules := []any{rule}
	for _, line := range f.ReplayLines {
		if line.Discount == "" {
			continue
		}
		specific := maputil.Clone(rule)
		specific["ID"], specific["Level"], specific["Key"] = "contract-discount", "sku", line.SKU
		specific["Discounts"] = []any{map[string]string{"Percent": line.Discount, "Fixed": ""}}
		rules = append(rules, specific)
	}
	if len(f.ReplayLines) > 0 && len(rules) != 2 {
		return "", fmt.Errorf("expected one eligible replay SKU for %s", c.ID)
	}
	first := f.Period.Format(time.DateOnly)
	spec, _ := json.Marshal(map[string]any{"Mode": "synthetic",
		"Scope": map[string]string{"Workspace": "sample-workspace", "Customer": c.ID, "Entity": seller, "Contract": c.Contract, "BillingProfile": c.Profile},
		"From":  first + "T00:00:00Z", "To": f.Period.AddDate(0, 3, 0).Format(time.DateOnly) + "T00:00:00Z",
		"Policy": map[string]any{"ID": id, "Version": "1", "Currency": f.Currency, "CostBasis": "billed", "Quantum": "0.01", "Mode": "half_even", "Path": "resale",
			"Eligible": []string{"csp_usage", "service_fee"}, "Rules": rules},
		"Profile": map[string]any{"ID": "focus-rating", "Revision": "1", "InputIntegerDigits": 20, "InputScale": 18, "ResultIntegerDigits": 26, "ResultScale": 18, "IntermediateDigits": 80},
		"Limits":  map[string]any{"Rules": 20, "Tiers": 20, "Discounts": 20, "Lines": 1000, "Intermediate": 80}})
	got, err := l.admin2.read("pricing_policy.prepare", id, map[string]string{"spec": string(spec)})
	if got, err = l.expect("policy preparation "+id, got, err); err != nil {
		return "", err
	}
	fields := map[string]string{"spec": string(spec), "from": first}
	for _, name := range []string{"contract_revision", "billing_revision", "target_fingerprint", "preparation_digest"} {
		fields[name] = got.field(name)
	}
	got, err = l.admin2.command("pricing_policy.propose", id, fields, true)
	if got, err = l.expect("policy proposal "+id, got, err, "pending"); err != nil {
		return "", err
	}
	digest := got.field("digest")
	got, err = l.admin3.command("pricing_policy.approve", id, map[string]string{"digest": digest}, true)
	if _, err = l.expect("policy approval "+id, got, err, "approved"); err != nil {
		return "", err
	}
	return digest, nil
}
