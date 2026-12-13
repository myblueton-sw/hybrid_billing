package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/pricingpolicy"
)

const (
	pricingJournalDir     = "pricing"
	pricingJournalName    = "journal"
	recordPricingSettings = "settings"
	recordPricingCommand  = "command"
)

var (
	errPricingTooLarge      = errors.New("the pricing record exceeds its maximum encoded size")
	errPricingReserve       = errors.New("the pricing record would enter the journal byte reserve")
	errPricingUnattributed  = errors.New("a pricing write without its command actor")
	errPricingCapacity      = errors.New("the pricing write exceeds a pricing setting")
	errPricingJournalFailed = errors.New("the pricing journal failed")
)

type pricingJournalSettings struct {
	Workspaces  int    `json:"workspaces"`
	Records     int    `json:"records"`
	Versions    int    `json:"versions"`
	RatingTypes string `json:"rating_types"`
	Discounts   int    `json:"discounts_per_rule"`
	JournalMiB  int    `json:"journal_mib"`
	ReserveMiB  int    `json:"journal_reserve_mib"`
}

type pricingEntry struct {
	Actor  string           `json:"actor"`
	Reason string           `json:"reason,omitzero"`
	Op     pricingpolicy.Op `json:"op"`
}

type pricingStoredEntry struct {
	Actor  string          `json:"actor"`
	Reason string          `json:"reason,omitzero"`
	Op     json.RawMessage `json:"op"`
}

type pricingUsage struct {
	records  map[string]int
	families map[[2]string]int
}

type pricingHost struct {
	registry *pricingpolicy.Registry
	journal  *appendjournal.Journal
	access   AccessSettings
	bound    int64
	reserve  int64
	actor    string
	failed   bool
	fault    func(string) bool
	usage    pricingUsage
}

func (s AccessSettings) pricingJournalSettings() pricingJournalSettings {
	return pricingJournalSettings{Workspaces: s.PricingWorkspaces, Records: s.PricingRecords, Versions: s.PricingVersions, RatingTypes: s.RatingTypes,
		Discounts: s.RatingDiscounts, JournalMiB: s.PricingJournalMiB, ReserveMiB: s.PricingJournalReserveMiB}
}

func pricingMaximum(kind string) int {
	if kind == pricingpolicy.OpRevoke {
		return pricingRevokeMax
	}
	return pricingCommandMax
}

func pricingCreates(op pricingpolicy.Op) bool {
	return op.Kind == pricingpolicy.OpPropose || op.Kind == pricingpolicy.OpDraft
}

func newPricingUsage() pricingUsage {
	return pricingUsage{records: map[string]int{}, families: map[[2]string]int{}}
}

func (u pricingUsage) add(op pricingpolicy.Op) {
	if !pricingCreates(op) {
		return
	}
	u.records[op.Workspace]++
	if op.Kind == pricingpolicy.OpDraft && op.Draft != nil {
		u.families[[2]string{op.Workspace, op.Draft.Family}]++
	}
}

func (u pricingUsage) admits(op pricingpolicy.Op, access AccessSettings) bool {
	if !pricingCreates(op) {
		return true
	}
	if _, known := u.records[op.Workspace]; !known && len(u.records) >= access.PricingWorkspaces {
		return false
	}
	if u.records[op.Workspace] >= access.PricingRecords {
		return false
	}
	return op.Kind != pricingpolicy.OpDraft || op.Draft == nil || u.families[[2]string{op.Workspace, op.Draft.Family}] < access.PricingVersions
}

func (h *pricingHost) Record(op pricingpolicy.Op) error {
	switch {
	case h.failed:
		return errPricingJournalFailed
	case h.actor == "" || h.actor != op.Actor:
		return fmt.Errorf("%w: %w", pricingpolicy.ErrNotRecorded, errPricingUnattributed)
	case !h.usage.admits(op, h.access):
		return fmt.Errorf("%w: %w", pricingpolicy.ErrNotRecorded, errPricingCapacity)
	}
	data, err := encodeFormulaRecord(pricingEntry{Actor: op.Actor, Reason: op.Reason, Op: op})
	if err != nil {
		return fmt.Errorf("%w: %w", pricingpolicy.ErrNotRecorded, err)
	}
	if len(data) > pricingMaximum(op.Kind) {
		return fmt.Errorf("%w: %w", pricingpolicy.ErrNotRecorded, errPricingTooLarge)
	}
	limit := h.bound - h.reserve
	if op.Kind == pricingpolicy.OpRevoke {
		limit = h.bound
	}
	if h.journal.Size()+int64(len(data))+pricingLineOverhead > limit {
		return fmt.Errorf("%w: %w", pricingpolicy.ErrNotRecorded, errPricingReserve)
	}
	if err := h.journal.AppendPlain(recordPricingCommand, data); err != nil {
		h.failed = true
		return err
	}
	if h.fault != nil && h.fault("pricing-append") {
		h.failed = true
		return errPricingJournalFailed
	}
	h.usage.add(op)
	return nil
}

func (s *Server) pricingUsable() bool {
	policies := s.chargeProducer.pricingPolicies
	return s.pricing != nil && !s.pricing.failed && policies != nil && !policies.Failed()
}

func (s *Server) pricingWrite(actor string, call func(*pricingpolicy.Registry) error) error {
	h := s.pricing
	if h == nil || h.failed || h.registry.Failed() {
		return pricingpolicy.ErrJournal
	}
	h.actor = actor
	defer func() { h.actor = "" }()
	return call(h.registry)
}

type pricingRead struct {
	ops       []pricingpolicy.Op
	settings  *pricingJournalSettings
	settingsN int
}

var pricingOpKinds = map[string]bool{pricingpolicy.OpPropose: true, pricingpolicy.OpDraft: true, pricingpolicy.OpApprove: true, pricingpolicy.OpRevoke: true, pricingpolicy.OpLink: true}

func decodePricingCommand(entry appendjournal.Entry) (pricingpolicy.Op, error) {
	var stored pricingStoredEntry
	if err := strictDecode(entry.Body, &stored); err != nil {
		return pricingpolicy.Op{}, err
	}
	op, err := pricingpolicy.DecodeOp(stored.Op)
	switch {
	case err != nil:
		return pricingpolicy.Op{}, errors.New("an operation that does not decode strictly")
	case !pricingOpKinds[op.Kind]:
		return pricingpolicy.Op{}, errors.New("an unknown operation kind")
	case stored.Actor == "" || stored.Actor != op.Actor || stored.Reason != op.Reason:
		return pricingpolicy.Op{}, errors.New("a command whose actor or reason differs from its operation")
	}
	return op, nil
}

func readPricingJournal(entries []appendjournal.Entry) (pricingRead, error) {
	read := pricingRead{}
	fail := func(seq uint64, err error) (pricingRead, error) {
		return pricingRead{}, fmt.Errorf("%w: pricing journal record %d: %v", ErrConfig, seq, err)
	}
	for index, entry := range entries {
		switch {
		case entry.Kind == recordPricingSettings:
			var settings pricingJournalSettings
			if err := strictDecode(entry.Body, &settings); err != nil {
				return fail(entry.Seq, err)
			}
			read.settings = &settings
			read.settingsN++
			continue
		case index == 0:
			return fail(entry.Seq, errors.New("the first record is not the settings record"))
		case entry.Kind != recordPricingCommand:
			return fail(entry.Seq, errors.New("an unknown record kind"))
		}
		op, err := decodePricingCommand(entry)
		if err != nil {
			return fail(entry.Seq, err)
		}
		read.ops = append(read.ops, op)
	}
	return read, nil
}

func pricingStoredUsage(ops []pricingpolicy.Op, access AccessSettings) (pricingUsage, error) {
	usage := newPricingUsage()
	for _, op := range ops {
		usage.add(op)
	}
	records, versions := 0, 0
	for _, count := range usage.records {
		records = max(records, count)
	}
	for _, count := range usage.families {
		versions = max(versions, count)
	}
	for _, c := range []struct {
		count   int
		what    string
		setting string
		allowed int
	}{
		{len(usage.records), "workspaces", "pricing_workspaces", access.PricingWorkspaces},
		{records, "records in one workspace", "pricing_records", access.PricingRecords},
		{versions, "versions of one family", "pricing_versions", access.PricingVersions},
	} {
		if c.count > c.allowed {
			return usage, fmt.Errorf("%w: pricing journal: it holds %d %s, more than the setting allows (%d); lowering a limit below what is stored refuses start: %s",
				ErrConfig, c.count, c.what, c.allowed, c.setting)
		}
	}
	return usage, nil
}

func (s *Server) openPricingJournal() (bool, error) {
	registry := s.chargeProducer.pricingPolicies
	if registry == nil {
		return false, nil
	}
	if s.pricing != nil {
		return false, fmt.Errorf("%w: pricing journal: already open", ErrConfig)
	}
	access := s.cfg.Access
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, pricingJournalDir), Name: pricingJournalName,
		MaxBytes: int64(access.PricingJournalMiB) * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: pricing journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: pricing journal: the stored journal exceeds pricing_journal_mib", ErrConfig)
	case err != nil:
		return false, fmt.Errorf("%w: pricing journal: %w", ErrConfig, err)
	}
	host := &pricingHost{registry: registry, journal: journal, access: access, bound: int64(access.PricingJournalMiB) * mib,
		reserve: int64(access.PricingJournalReserveMiB) * mib, fault: s.faulty}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("pricing journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := s.restorePricing(host, entries); err != nil {
		journal.Close()
		return false, err
	}
	s.pricing = host
	return false, nil
}

func (s *Server) restorePricing(host *pricingHost, entries []appendjournal.Entry) error {
	read, err := readPricingJournal(entries)
	if err != nil {
		return err
	}
	usage, err := pricingStoredUsage(read.ops, host.access)
	if err != nil {
		return err
	}
	if err := host.registry.Restore(read.ops, host); err != nil {
		return fmt.Errorf("%w: pricing journal: %w", ErrConfig, err)
	}
	host.usage = usage
	workspaces := make([]string, 0, len(read.ops))
	for _, op := range read.ops {
		workspaces = append(workspaces, op.Workspace)
	}
	if err := s.chargeProducer.rebuildLinkIndex(workspaces); err != nil {
		return fmt.Errorf("%w: pricing journal: %w", ErrConfig, err)
	}
	current := host.access.pricingJournalSettings()
	if read.settings == nil || *read.settings != current {
		if read.settingsN >= pricingSettingsLimit {
			return fmt.Errorf("%w: pricing journal: it holds %d settings records, the most the capacity check allows for", ErrConfig, read.settingsN)
		}
		if err := host.journal.Append(recordPricingSettings, current); err != nil {
			return fmt.Errorf("%w: pricing journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releasePricingJournal() {
	if s.pricing != nil {
		s.pricing.journal.Close()
		s.pricing = nil
	}
}
