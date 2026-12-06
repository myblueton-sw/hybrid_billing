package server

import (
	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/claims"
)

const (
	claimsLineOverhead  = 256
	claimsRecordMax     = appendjournal.MaxLine - claimsLineOverhead
	claimsSettingsMax   = 1 << 10
	claimsSettingsLimit = 1024
	claimsFixedBytes    = claimsSettingsLimit * (claimsSettingsMax + claimsLineOverhead)
	claimsRevisions     = 100
	claimsComponents    = 100
	claimsBatchMax      = 250
	claimsReserveRecord = 12640
)

var claimsSettings = []AccessSetting{
	{"claims_contracts", "claims-contracts", "contracts per workspace", 1000, 1, 100000, func(s *AccessSettings) *int { return &s.ClaimsContracts }},
	{"claims_applications", "claims-applications", "applications", 100000, 1, 1000000, func(s *AccessSettings) *int { return &s.ClaimsApplications }},
	{"claims_sources", "claims-sources", "sources", 100000, 1, 1000000, func(s *AccessSettings) *int { return &s.ClaimsSources }},
	{"claims_reversals", "claims-reversals", "reversals per application", 10, 1, 1000, func(s *AccessSettings) *int { return &s.ClaimsReversals }},
	{"claims_batch", "claims-batch", "applications per write", claimsBatchMax, 1, claimsBatchMax, func(s *AccessSettings) *int { return &s.ClaimsBatch }},
	{"claims_holds", "claims-holds", "holds", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.ClaimsHolds }},
	{"claims_dismissals", "claims-dismissals", "dismissals", 10000, 1, 1000000, func(s *AccessSettings) *int { return &s.ClaimsDismissals }},
	{"claims_workspaces", "claims-workspaces", "workspaces", 1, 1, 4096, func(s *AccessSettings) *int { return &s.ClaimsWorkspaces }},
	{"claims_journal_mib", "claims-journal-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.ClaimsJournalMiB }},
	{"claims_journal_reserve_mib", "claims-journal-reserve-mib", "MiB", 8, 1, 1024, func(s *AccessSettings) *int { return &s.ClaimsJournalReserveMiB }},
}

var claimsNotes = map[string]string{
	"claims_contracts":           "; start is refused when lowered below what the claims journal holds",
	"claims_applications":        "; divided equally among claims_workspaces; start is refused when lowered below what the claims journal holds",
	"claims_sources":             "; divided equally among claims_workspaces; start is refused when lowered below what the claims journal holds",
	"claims_reversals":           "; start is refused when lowered below what the claims journal holds",
	"claims_batch":               "; applications or identifiers in one claims record, at most 250 so the largest record fits one journal line; start is refused when lowered below a stored record",
	"claims_holds":               "; divided equally among claims_workspaces; start is refused when lowered below what the claims journal holds",
	"claims_dismissals":          "; divided equally among claims_workspaces; start is refused when lowered below what the claims journal holds",
	"claims_workspaces":          "; each workspace receives an equal share of applications, sources, holds and dismissals, so start is refused above the smallest of them; start is refused when lowered below what the claims journal holds",
	"claims_journal_mib":         "; start is refused unless the reserve, one record of 1 MiB and 1.25 MiB for settings records fit within it; the whole claims journal is replayed at start, so this bounds restart time",
	"claims_journal_reserve_mib": "; ordinary claims records stop this many MiB before claims_journal_mib, or more when the holds share of claims_holds times the largest release or reversal cancellation record is larger; releases and reversal cancellations may use it",
}

type claimsJournalSettings struct {
	Profile      string `json:"profile"`
	Contracts    int    `json:"contracts"`
	Revisions    int    `json:"revisions"`
	Components   int    `json:"components"`
	Applications int    `json:"applications"`
	Sources      int    `json:"sources"`
	Reversals    int    `json:"reversals"`
	Batch        int    `json:"batch"`
	Holds        int    `json:"holds"`
	Dismissals   int    `json:"dismissals"`
	Workspaces   int    `json:"workspaces"`
	JournalMiB   int    `json:"journal_mib"`
	ReserveMiB   int    `json:"journal_reserve_mib"`
}

func ClaimsSettingList() []AccessSetting { return append([]AccessSetting(nil), claimsSettings...) }

func claimsProfileName() string {
	spec := candidateProfile()
	return spec.ID + "@" + spec.Revision
}

func (s AccessSettings) claimsLimits() claims.Limits {
	return claims.Limits{Contracts: s.ClaimsContracts, Revisions: claimsRevisions, Components: claimsComponents, Applications: s.ClaimsApplications, Sources: s.ClaimsSources,
		Reversals: s.ClaimsReversals, Batch: s.ClaimsBatch, Holds: s.ClaimsHolds, Dismissals: s.ClaimsDismissals, Workspaces: s.ClaimsWorkspaces}
}

func (s AccessSettings) claimsJournalSettings() claimsJournalSettings {
	l := s.claimsLimits()
	return claimsJournalSettings{Profile: claimsProfileName(), Contracts: l.Contracts, Revisions: l.Revisions, Components: l.Components, Applications: l.Applications,
		Sources: l.Sources, Reversals: l.Reversals, Batch: l.Batch, Holds: l.Holds, Dismissals: l.Dismissals, Workspaces: l.Workspaces,
		JournalMiB: s.ClaimsJournalMiB, ReserveMiB: s.ClaimsJournalReserveMiB}
}

func (s AccessSettings) claimsReserveBytes() int64 {
	return max(int64(s.ClaimsJournalReserveMiB)*mib, int64(s.ClaimsHolds/max(s.ClaimsWorkspaces, 1))*(claimsReserveRecord+claimsLineOverhead))
}

func (s AccessSettings) claimsError() string {
	switch {
	case s.ClaimsWorkspaces > min(s.ClaimsApplications, s.ClaimsSources, s.ClaimsHolds, s.ClaimsDismissals):
		return "claims_workspaces"
	case s.claimsReserveBytes()+claimsRecordMax+claimsLineOverhead+claimsFixedBytes > int64(s.ClaimsJournalMiB)*mib:
		return "claims_journal_mib"
	}
	return ""
}
