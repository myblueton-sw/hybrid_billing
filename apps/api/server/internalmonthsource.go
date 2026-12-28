package server

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/myblueton-sw/hybrid_billing/modules/focusread"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
	"github.com/myblueton-sw/hybrid_billing/modules/relationships"
)

type monthSource struct {
	Connection, Artifact, Execution                              string
	Revision                                                     int
	Provider, Billing, Account, Period, Currency, Amount, Digest string
	Rows                                                         int
}
type monthMatch struct {
	Customer, Contract, Profile, Fingerprint string
	Relationship, Revision, ProfileRevision  uint64
}

var monthAccount = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,95}$`)
var monthCurrency = regexp.MustCompile(`^[A-Z]{3}$`)

func monthProvider(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "microsoft azure", "azure", "microsoft":
		return "azure"
	case "google cloud", "google cloud platform", "gcp":
		return "gcp"
	case "oracle cloud infrastructure", "oci", "oracle":
		return "oci"
	}
	return ""
}

func importMonth(text string, sample bool) (monthSource, string) {
	var src monthSource
	if len(text) > 900000 || !utf8.ValidString(text) || strings.ContainsAny(text, "\x00\ufffd") {
		return src, "invalid"
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	reader.ReuseRecord = true
	header, err := reader.Read()
	if err != nil || len(header) > 256 {
		return src, "invalid"
	}
	columns := map[string]int{}
	for i, k := range header {
		if _, ok := columns[k]; ok || k == "" {
			return src, "invalid"
		}
		columns[k] = i
	}
	for _, k := range []string{"ProviderName", "BillingAccountId", "SubAccountId", "BillingPeriodStart", "BillingPeriodEnd", "BillingCurrency", "BilledCost"} {
		if _, ok := columns[k]; !ok {
			return src, "columns"
		}
	}
	var sum monthAmount
	for {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil || src.Rows >= 50000 {
			return src, "invalid"
		}
		get := func(k string) string { return row[columns[k]] }
		provider := monthProvider(get("ProviderName"))
		account, bill, currency := get("SubAccountId"), get("BillingAccountId"), get("BillingCurrency")
		start, e1 := time.Parse(time.RFC3339Nano, get("BillingPeriodStart"))
		end, e2 := time.Parse(time.RFC3339Nano, get("BillingPeriodEnd"))
		v, e3 := parseMonthAmount(get("BilledCost"))
		period := start.UTC().Format("2006-01")
		first, _ := time.Parse("2006-01", period)
		if focusread.CheckPeriod(period) != nil || provider == "" || e1 != nil || e2 != nil || e3 != nil || !first.Equal(start) || !first.AddDate(0, 1, 0).Equal(end) || !monthAccount.MatchString(account) || !monthAccount.MatchString(bill) || !monthCurrency.MatchString(currency) {
			return src, "invalid"
		}
		if sample && (bill != "sample-billing" || !strings.HasPrefix(account, "sample-acct-")) || !sample && bill == "sample-billing" {
			return src, "scope"
		}
		if src.Rows == 0 {
			src = monthSource{Provider: provider, Billing: bill, Account: account, Period: period, Currency: currency}
			sum = v
		} else {
			if src.Provider != provider || src.Billing != bill || src.Account != account || src.Period != period || src.Currency != currency {
				return src, "mixed"
			}
			sum, err = sum.plus(v)
			if err != nil {
				return src, "invalid"
			}
		}
		src.Rows++
	}
	if src.Rows == 0 {
		return src, "invalid"
	}
	if sample && text != monthExamples()[src.Provider] {
		return monthSource{}, "scope"
	}
	hash := sha256.Sum256([]byte(text))
	src.Digest = hex.EncodeToString(hash[:])
	src.Amount = sum.String()
	return src, ""
}

func (s *Server) awsMonth(ws, conn, period string) (monthSource, string) {
	var src monthSource
	if s.cfg.Seed != SeedNone || s.focusConns == nil || s.chargeProducer == nil || focusread.CheckPeriod(period) != nil {
		return src, "waiting"
	}
	v, ok := s.focusConns.store.Get(ws, conn, s.clock())
	if !ok || v.Connection.Provider != focusread.ProviderAWS {
		return src, "waiting"
	}
	for i := len(v.Revisions) - 1; i >= 0; i-- {
		rev := v.Revisions[i]
		if rev.Period != period {
			continue
		}
		a, err := s.chargeProducer.intake.Artifact(ws, rev.Artifact)
		if err != nil || a.State != intake.Sealed || a.Unavailable || a.Contradiction != 0 || a.Spec.Subject.Period != period || a.Spec.Uploader.ID != conn || !s.currentAWSArtifact(a.Spec.Subject, a.Spec) {
			return src, "waiting"
		}
		if len(a.Sums) != 1 {
			return src, "mixed"
		}
		for unit, n := range a.Sums {
			if !monthCurrency.MatchString(unit) {
				return src, "invalid"
			}
			src = monthSource{Provider: "aws", Billing: v.Connection.Account, Account: v.Connection.Account, Period: period, Currency: unit, Amount: n, Digest: a.Spec.Bytes, Rows: a.Rows, Connection: conn, Artifact: rev.Artifact, Execution: rev.ExecutionID, Revision: rev.Revision}
		}
		return src, ""
	}
	return src, "waiting"
}

func (s *Server) matchMonth(ws string, src monthSource) (monthMatch, string) {
	var match monthMatch
	if s.rels == nil || s.chargeProducer == nil || s.contracts == nil {
		return match, "unmatched"
	}
	provider, member := src.Provider, src.Provider+":"+src.Billing+":"+src.Account
	if provider == "aws" {
		member = provider + ":" + src.Account
	}
	if s.cfg.Seed == SeedSample {
		if src.Account != "sample-acct-01" || src.Billing != "sample-billing" {
			return match, "unmatched"
		}
		provider, member = focusConnSampleSource, src.Account
	}
	plan, err := s.rels.Active(ws)
	if err != nil || plan == 0 {
		return match, "unmatched"
	}
	start, err := time.Parse("2006-01", src.Period)
	if err != nil {
		return match, "invalid"
	}
	end := start.AddDate(0, 1, 0)
	payer := ""
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		day, _ := relationships.NewDay(d.Year(), int(d.Month()), d.Day())
		id, ok, e := s.rels.TargetOn(ws, plan, relationships.Payer, member, day)
		if e != nil || !ok || id == "" || payer != "" && payer != id {
			return match, "unmatched"
		}
		payer = id
	}
	day, _ := parseContractDay(start.Format(time.DateOnly))
	for _, m := range s.workspaceContracts(ws) {
		row, v, e := s.contractRow(m, day)
		if e != nil {
			return monthMatch{}, "unmatched"
		}
		if row.Payer != payer || row.Currency != src.Currency || row.Voided || !s.bindingOf(m, v.events).bound() {
			continue
		}
		contract, e := s.orgs.ContractRevision(ws, m.id, row.Revision)
		if e != nil || contract.ProviderRef != provider {
			continue
		}
		target, e := (candidatePricingTargets{s.chargeProducer}).Current(pricingpolicy.Scope{Workspace: ws, Customer: contract.CustomerID, Contract: m.id, Entity: row.Issuer, BillingProfile: m.profile}, start, end)
		if e != nil || target.ContractRevision != row.Revision || target.Currency != src.Currency {
			continue
		}
		if match.Contract != "" {
			return monthMatch{}, "ambiguous"
		}
		match = monthMatch{contract.CustomerID, m.id, m.profile, target.Fingerprint, plan, row.Revision, target.BillingRevision}
	}
	if match.Contract == "" {
		return match, "unmatched"
	}
	return match, ""
}

func monthExamples() map[string]string {
	out := map[string]string{}
	for k, name := range map[string]string{"azure": "Microsoft Azure", "gcp": "Google Cloud", "oci": "Oracle Cloud Infrastructure"} {
		header := "ProviderName,BillingAccountId,SubAccountId,BillingPeriodStart,BillingPeriodEnd,BillingCurrency,ServiceName,BilledCost\n"
		line := name + ",sample-billing,sample-acct-01,2026-11-01T00:00:00Z,2026-12-01T00:00:00Z,USD,"
		out[k] = header + line + "Compute,120.75\n" + line + "Storage,10.25\n" + line + "Credit,-5.50\n"
	}
	return out
}
