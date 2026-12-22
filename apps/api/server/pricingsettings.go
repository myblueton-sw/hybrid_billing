package server

import (
	"slices"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/rating"
)

const (
	pricingLineOverhead  = 256
	pricingSettingsMax   = 1 << 10
	pricingCommandMax    = 32 << 10
	pricingRevokeMax     = 8 << 10
	pricingSettingsLimit = 1024
	pricingFixedBytes    = pricingSettingsLimit * (pricingSettingsMax + pricingLineOverhead)
)

var pricingTypes = []rating.Type{rating.BasisFee, rating.Flat, rating.MonthlyFee, rating.Formula, rating.Graduated, rating.Markup, rating.PassThrough, rating.TargetMargin, rating.UnitPrice, rating.Volume}

var pricingSettings = []AccessSetting{
	{"pricing_workspaces", "pricing-workspaces", "workspaces", 1, 1, 4096, func(s *AccessSettings) *int { return &s.PricingWorkspaces }},
	{"pricing_records", "pricing-records", "records per workspace", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.PricingRecords }},
	{"pricing_versions", "pricing-versions", "versions per family", 100, 1, 9999, func(s *AccessSettings) *int { return &s.PricingVersions }},
	{"rating_discounts_per_rule", "rating-discounts-per-rule", "discounts per rule", 1, 1, 1000, func(s *AccessSettings) *int { return &s.RatingDiscounts }},
	{"pricing_journal_mib", "pricing-journal-mib", "MiB", 256, 1, 1024, func(s *AccessSettings) *int { return &s.PricingJournalMiB }},
	{"pricing_journal_reserve_mib", "pricing-journal-reserve-mib", "MiB", 16, 1, 1024, func(s *AccessSettings) *int { return &s.PricingJournalReserveMiB }},
}

func PricingSettingList() []AccessSetting { return append([]AccessSetting(nil), pricingSettings...) }

func PricingDefaultTypes() string {
	names := make([]string, len(pricingTypes))
	for i, kind := range pricingTypes {
		names[i] = string(kind)
	}
	return strings.Join(names, ",")
}

func parseRatingTypes(text string) ([]rating.Type, bool) {
	out := []rating.Type{}
	for _, name := range strings.Split(text, ",") {
		kind := rating.Type(name)
		if !slices.Contains(pricingTypes, kind) || slices.Contains(out, kind) {
			return nil, false
		}
		out = append(out, kind)
	}
	slices.Sort(out)
	return out, true
}

func (s AccessSettings) pricingError() string {
	reserve := int64(s.PricingJournalReserveMiB) * mib
	revocations := int64(s.PricingWorkspaces) * int64(s.PricingRecords) * (pricingRevokeMax + pricingLineOverhead)
	switch {
	case reserve < revocations:
		return "pricing_journal_reserve_mib"
	case reserve+pricingCommandMax+pricingLineOverhead+pricingFixedBytes > int64(s.PricingJournalMiB)*mib:
		return "pricing_journal_mib"
	}
	if _, ok := parseRatingTypes(s.RatingTypes); !ok {
		return "rating_types"
	}
	return ""
}

func (s AccessSettings) pricingRecordLimit() int { return s.PricingWorkspaces * s.PricingRecords }
