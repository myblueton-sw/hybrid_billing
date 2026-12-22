package demoload

import (
	"fmt"
	"net/url"
	"strings"
)

const ignoredColumns = "BillingAccountName,ChargeDescription,RegionId,RegionName,SkuId,SubAccountName"

type charged struct {
	review, digest, revision      string
	binding, policy, policyDigest string
	run                           string
}

func (l *loader) mappings() error {
	names := []string{}
	providers := demoProviders
	if l.data.Version == "FOCUS 1.0 replay" {
		providers = append(DemoProviders(), oracleProvider)
	}
	for _, p := range providers {
		if l.data.Version == "FOCUS 1.0 replay" && p.Short == "vsphere" {
			continue
		}
		adoption := map[string]string{"provider": p.ID, "source_version": sourceVersion, "revision": "1"}
		got, err := l.admin.command("normalization.mapping_declare", "normalization", map[string]string{"provider": p.ID, "source_version": sourceVersion, "expected": "0",
			"ignored_columns": ignoredColumns}, true)
		if _, err = l.expect("mapping declare "+p.ID, got, err); err != nil {
			return err
		}
		got, err = l.admin.command("normalization.mapping_adopt_propose", "normalization", adoption, true)
		if _, err = l.expect("mapping adoption proposal "+p.ID, got, err); err != nil {
			return err
		}
		got, err = l.admin2.command("normalization.mapping_adopt_approve", "normalization", adoption, true)
		if _, err = l.expect("mapping adoption approval "+p.ID, got, err, "adopted"); err != nil {
			return err
		}
		names = append(names, p.ID+" ("+p.Name+")")
	}
	l.say("ok", "mapping", sourceVersion+" revision 1 declared by admin, adopted by admin2 for "+strings.Join(names, ", "))
	return nil
}

func (l *loader) ingest() error {
	var connected []DatasetFile
	for _, f := range l.data.Files {
		if f.Account.Connected && f.Offset >= 0 && l.deliver != nil {
			connected = append(connected, f)
			continue
		}
		if err := l.upload(f); err != nil {
			return err
		}
		if err := l.normalize(f, "upload"); err != nil {
			return err
		}
	}
	if l.deliver == nil {
		l.say("skip", "connection", l.manual+"; "+manualPath)
		return nil
	}
	if err := l.connected(connected); err != nil {
		return err
	}
	for _, f := range connected {
		if err := l.normalize(f, "connection"); err != nil {
			return err
		}
	}
	return nil
}

func (l *loader) upload(f DatasetFile) error {
	period := f.Label()
	stated := f.Currency + "=" + f.Total
	document := "invoice-" + period + "-" + f.Account.Key
	fields := url.Values{"provider": {f.Account.Provider}, "scope": {f.Account.ID}, "period": {period}, "document": {document}, "revision": {"1"},
		"sender": {providerOf(f.Account.Provider).Issuer + " (synthetic)"}, "recipient": {"Sample workspace"}, "original_number": {"INV-" + period + "-" + f.Account.Key}, "stated_totals": {stated},
		"source_version": {sourceVersion}, "mapping_target": {mappingTarget}, "mapping_revision": {"1"}, "cost_field": {"BilledCost"}, "currency_field": {"BillingCurrency"}}
	got, err := l.admin.upload(fields, f.Raw)
	if _, err = l.expect("upload "+f.Account.Key+" "+period, got, err); err != nil {
		return err
	}
	return nil
}

func (l *loader) normalize(f DatasetFile, via string) error {
	period := f.Label()
	step := f.Account.Key + " " + period
	publisher, runner := l.admin2, l.admin
	got, err := publisher.command("intake.source_publish", "intake", map[string]string{"provider": f.Account.Provider, "scope": f.Account.ID, "period": period, "expected": "0"}, true)
	if got, err = l.expect("publication "+step, got, err, "published"); err != nil {
		return err
	}
	run := l.runID(f)
	fields := map[string]string{"run": run, "provider": f.Account.Provider, "source_version": sourceVersion, "scope": f.Account.ID, "period": period, "manifest": got.field("manifest"),
		"cost_field": "BilledCost", "currency_field": "BillingCurrency", "expected": f.Currency + "=" + f.Total}
	got, err = runner.command("normalization.normalization_run", "normalization", fields, true)
	if got, err = l.expect("normalization run "+run, got, err, "closed"); err != nil {
		return err
	}
	if got.field("standing") != "counted" {
		return fmt.Errorf("normalization run %s: standing %q, want counted", run, got.field("standing"))
	}
	l.say("ok", "data", fmt.Sprintf("%s %s (%s) %s via %s: %d rows, %s %s; published by %s, run %s closed by %s, counted",
		f.Account.Key, f.Account.ID, providerOf(f.Account.Provider).Name, period, via, f.Rows, f.Currency, f.Total, publisher.short(), run, runner.short()))
	if f.Offset == 1 && f.Account.Primary {
		return l.review(f, run)
	}
	return nil
}

func (l *loader) review(f DatasetFile, run string) error {
	prepare := map[string]string{"run": run, "document": "provider-invoice-" + f.Label() + "-" + f.Account.Key, "document_revision": "1", "currency": f.Currency, "field": "billed_cost", "total": f.Total}
	review := run + "-review"
	got, err := l.admin.command("input.prepare", review, prepare, true)
	if got, err = l.expect("input review preparation "+review, got, err, "awaiting_confirmation"); err != nil {
		return err
	}
	digest := got.field("digest")
	got, err = l.admin2.command("input.confirm_publish", review, map[string]string{"digest": digest, "scope_revision": "0"}, true)
	if got, err = l.expect("input review confirmation "+review, got, err, "eligible"); err != nil {
		return err
	}
	revision := got.field("scope_revision")
	if revision == "" {
		revision = "1"
	}
	l.say("ok", "input review", review+" prepared by admin, confirmed by admin2, eligible")
	l.reviews[f.Account.Customer] = charged{review: review, digest: digest, revision: revision, run: run}
	return nil
}
