package server

import (
	"sort"
	"strings"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
)

const (
	FXProviderOff           = "off"
	FXProviderSynthetic     = "synthetic"
	FXOwnerDecisionsPending = "pending"
	FXOwnerDecisionsNamed   = "named"
	FXDefaultQuanta         = "EUR:0.01,JPY:1,KRW:1,USD:0.01"
	fxOffsetLow             = -720
	fxOffsetHigh            = 840
	fxQuantaMax             = 50
	fxRecordBase            = 4 << 10
	fxNeedBytes             = 1 << 10
	fxMarkBytes             = 320
	fxChangedBytes          = 136
	fxHolidayBytes          = 16
	fxLineOverhead          = 256
	fxSettingsMaximum       = 4 << 10
)

var fxQuantumValues = map[string]bool{"1": true, "0.1": true, "0.01": true, "0.001": true, "0.0001": true}

var fxSettings = []AccessSetting{
	{"fx_keys", "fx-keys", "observation keys per workspace", 100000, 1, 1000000, func(s *AccessSettings) *int { return &s.FXKeys }},
	{"fx_revisions", "fx-revisions", "revisions per key or calendar", 50, 1, 1000, func(s *AccessSettings) *int { return &s.FXRevisions }},
	{"fx_attempts", "fx-attempts", "fetch attempts per key", 5, 1, 20, func(s *AccessSettings) *int { return &s.FXAttempts }},
	{"fx_policies", "fx-policies", "policies per workspace", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.FXPolicies }},
	{"fx_versions", "fx-versions", "versions per policy", 100, 1, 10000, func(s *AccessSettings) *int { return &s.FXVersions }},
	{"fx_calendars", "fx-calendars", "calendars per workspace", 10, 1, 1000, func(s *AccessSettings) *int { return &s.FXCalendars }},
	{"fx_holidays", "fx-holidays", "holidays per calendar revision", 200, 1, 1000, func(s *AccessSettings) *int { return &s.FXHolidays }},
	{"fx_needs", "fx-needs", "needs per snapshot", 1000, 1, 1000, func(s *AccessSettings) *int { return &s.FXNeeds }},
	{"fx_snapshots", "fx-snapshots", "snapshots per workspace", 1000, 1, 3000, func(s *AccessSettings) *int { return &s.FXSnapshots }},
	{"fx_lines", "fx-lines", "lines per conversion", 10000, 1, 100000, func(s *AccessSettings) *int { return &s.FXLines }},
	{"fx_digits", "fx-digits", "digits of an exact intermediate value", 200, 1, 10000, func(s *AccessSettings) *int { return &s.FXDigits }},
	{"fx_page", "fx-page", "items per page", 100, 1, 1000, func(s *AccessSettings) *int { return &s.FXPage }},
	{"fx_journal_mib", "fx-journal-mib", "MiB", 256, 1, 1024, func(s *AccessSettings) *int { return &s.FXJournalMiB }},
	{"fx_journal_reserve_mib", "fx-journal-reserve-mib", "MiB", 16, 1, 1024, func(s *AccessSettings) *int { return &s.FXJournalReserveMiB }},
	{"fx_workspaces", "fx-workspaces", "workspaces", 1, 1, 4096, func(s *AccessSettings) *int { return &s.FXWorkspaces }},
	{"fx_manual_deviation_bps", "fx-manual-deviation-bps", "basis points", 200, 1, 10000, func(s *AccessSettings) *int { return &s.FXDeviationBPS }},
	{"fx_fetch_lookback_days", "fx-fetch-lookback-days", "days", 7, 0, 31, func(s *AccessSettings) *int { return &s.FXLookbackDays }},
	{"fx_fetch_interval_minutes", "fx-fetch-interval-minutes", "minutes", 60, 15, 1440, func(s *AccessSettings) *int { return &s.FXFetchInterval }},
	{"fx_fetch_backoff_minutes", "fx-fetch-backoff-minutes", "minutes", 30, 1, 1440, func(s *AccessSettings) *int { return &s.FXFetchBackoff }},
	{"fx_fetch_pairs", "fx-fetch-pairs", "pairs per fetch plan", 20, 1, fx.MaxFeedPairs, func(s *AccessSettings) *int { return &s.FXFetchPairs }},
	{"fx_fetch_timeout_seconds", "fx-fetch-timeout-seconds", "seconds", 30, 1, 300, func(s *AccessSettings) *int { return &s.FXFetchTimeout }},
}

func FXSettingList() []AccessSetting { return append([]AccessSetting(nil), fxSettings...) }

func parseFXQuanta(text string) (map[string]string, bool) {
	table := map[string]string{}
	entries := strings.Split(text, ",")
	if len(entries) > fxQuantaMax {
		return nil, false
	}
	for _, entry := range entries {
		code, quantum, found := strings.Cut(entry, ":")
		if !found || len(code) != 3 || strings.Trim(code, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" || !fxQuantumValues[quantum] || table[code] != "" {
			return nil, false
		}
		table[code] = quantum
	}
	return table, true
}

func fxQuantaText(list []string) string {
	sorted := append([]string(nil), list...)
	sort.Strings(sorted)
	return strings.Join(sorted, ",")
}

func (s AccessSettings) fxError() string {
	line := int64(appendjournal.MaxLine)
	switch {
	case fxRecordBase+int64(s.FXNeeds)*fxNeedBytes+fxLineOverhead > line:
		return "fx_needs"
	case fxRecordBase+int64(s.FXSnapshots)*fxMarkBytes+fxLineOverhead > line:
		return "fx_snapshots"
	case s.FXJournalReserveMiB >= s.FXJournalMiB:
		return "fx_journal_reserve_mib"
	case s.FXOffsetMinutes < fxOffsetLow || s.FXOffsetMinutes > fxOffsetHigh:
		return "fx_offset_minutes"
	case s.FXProvider != FXProviderOff && s.FXProvider != FXProviderSynthetic:
		return "fx_provider"
	case s.FXOwnerDecisions != FXOwnerDecisionsPending && s.FXOwnerDecisions != FXOwnerDecisionsNamed:
		return "fx_owner_decisions"
	}
	table, ok := parseFXQuanta(s.FXCurrencyQuanta)
	if !ok {
		return "fx_currency_quanta"
	}
	if s.FXBooksCurrency != "" && table[s.FXBooksCurrency] == "" {
		return "fx_books_currency"
	}
	return ""
}

func (s AccessSettings) fxLimits() fx.Limits {
	return fx.Limits{Keys: s.FXKeys, Revisions: s.FXRevisions, Policies: s.FXPolicies, Versions: s.FXVersions, Needs: s.FXNeeds, Snapshots: s.FXSnapshots,
		Lines: s.FXLines, Digits: s.FXDigits, Page: s.FXPage, Calendars: s.FXCalendars, Holidays: s.FXHolidays, Attempts: s.FXAttempts,
		Workspaces: s.FXWorkspaces}
}

func (s AccessSettings) fxBound() fx.Bound {
	return fx.Bound{BPS: s.FXDeviationBPS, Lookback: s.FXLookbackDays}
}

type fxJournalSettings struct {
	Keys       int    `json:"keys"`
	Revisions  int    `json:"revisions"`
	Attempts   int    `json:"attempts"`
	Policies   int    `json:"policies"`
	Versions   int    `json:"versions"`
	Calendars  int    `json:"calendars"`
	Holidays   int    `json:"holidays"`
	Needs      int    `json:"needs"`
	Snapshots  int    `json:"snapshots"`
	Lines      int    `json:"lines"`
	Digits     int    `json:"digits"`
	Page       int    `json:"page"`
	JournalMiB int    `json:"journal_mib"`
	ReserveMiB int    `json:"journal_reserve_mib"`
	Workspaces int    `json:"workspaces"`
	Deviation  int    `json:"manual_deviation_bps"`
	Lookback   int    `json:"fetch_lookback_days"`
	Offset     int    `json:"offset_minutes"`
	Quanta     string `json:"currency_quanta"`
	Provider   string `json:"provider"`
	Decisions  string `json:"owner_decisions"`
	Books      string `json:"books_currency,omitzero"`
}

func (s AccessSettings) fxJournalSettings() fxJournalSettings {
	table, _ := parseFXQuanta(s.FXCurrencyQuanta)
	list := []string{}
	for code, quantum := range table {
		list = append(list, code+":"+quantum)
	}
	return fxJournalSettings{Keys: s.FXKeys, Revisions: s.FXRevisions, Attempts: s.FXAttempts, Policies: s.FXPolicies, Versions: s.FXVersions,
		Calendars: s.FXCalendars, Holidays: s.FXHolidays, Needs: s.FXNeeds, Snapshots: s.FXSnapshots, Lines: s.FXLines, Digits: s.FXDigits,
		Page: s.FXPage, JournalMiB: s.FXJournalMiB, ReserveMiB: s.FXJournalReserveMiB, Workspaces: s.FXWorkspaces, Deviation: s.FXDeviationBPS,
		Lookback: s.FXLookbackDays, Offset: s.FXOffsetMinutes, Quanta: fxQuantaText(list), Provider: s.FXProvider, Decisions: s.FXOwnerDecisions, Books: s.FXBooksCurrency}
}
