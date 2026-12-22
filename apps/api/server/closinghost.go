package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/closing"
)

const (
	closingJournalDir     = "closing"
	closingJournalName    = "journal"
	recordClosingSettings = "settings"
	recordClosingCommand  = "command"
	recordClosingClose    = "close"
	closingRecordVersion  = 1
	closingJournalMiB     = 64
	closingSettingsLimit  = 64
	closingRecordMax      = appendjournal.MaxLine - 256
	closingPolicyOn       = "on"
	closingPolicyOff      = "off"
	closingClosePending   = "pending"
	closingCloseClosed    = "closed"
)

var (
	errClosingFailed   = errors.New("the closing journal failed")
	errClosingTooLarge = errors.New("the closing record exceeds its maximum encoded size")
	errClosingReplay   = errors.New("the closing journal does not replay to its recorded state")
)

var closingLimits = closing.Limits{Workspaces: 4096, Calendars: 100, Cycles: 1200, Targets: 10000, History: 1000000, Claims: 1, Lead: 24 * time.Hour}

type closingJournalSettings struct {
	Workspaces int `json:"workspaces"`
	Calendars  int `json:"calendars"`
	Cycles     int `json:"cycles"`
	Targets    int `json:"targets"`
	History    int `json:"history"`
	JournalMiB int `json:"journal_mib"`
}

func currentClosingSettings() closingJournalSettings {
	l := closingLimits
	return closingJournalSettings{Workspaces: l.Workspaces, Calendars: l.Calendars, Cycles: l.Cycles, Targets: l.Targets, History: l.History, JournalMiB: closingJournalMiB}
}

type closingPolicy struct {
	Value string
	Actor string
	At    time.Time
}

type billRunCandidate struct {
	Candidate       string `json:"candidate"`
	CandidateDigest string `json:"candidate_digest"`
	Approval        string `json:"approval"`
	ApprovalDigest  string `json:"approval_digest"`
}

type billRunCustomer struct {
	Adjustment *adjustmentProof   `json:"adjustment,omitempty"`
	Contract   string             `json:"contract"`
	State      string             `json:"state"`
	Candidates []billRunCandidate `json:"candidates,omitempty"`
}

type billRunClose struct {
	Cycle     string
	Period    string
	State     string
	Proposer  string
	Proposed  time.Time
	Approver  string
	Approved  time.Time
	Digest    string
	Customers []billRunCustomer
}

type closingHost struct {
	registry *closing.Registry
	journal  *appendjournal.Journal
	at       time.Time
	policies map[string]closingPolicy
	closes   map[[2]string]*billRunClose
	failed   bool
	fault    func(string) bool
}

func newClosingHost(journal *appendjournal.Journal, fault func(string) bool) (*closingHost, error) {
	h := &closingHost{journal: journal, policies: map[string]closingPolicy{}, closes: map[[2]string]*billRunClose{}, fault: fault}
	registry, err := closing.NewRegistry(closing.Config{Zones: time.LoadLocation}, closingLimits, func() time.Time { return h.at })
	if err != nil {
		return nil, err
	}
	h.registry = registry
	return h, nil
}

func (h *closingHost) policy(workspace string) closingPolicy {
	if p, ok := h.policies[workspace]; ok {
		return p
	}
	return closingPolicy{Value: closingPolicyOn}
}

func (h *closingHost) close(workspace, cycle string) *billRunClose {
	return h.closes[[2]string{workspace, cycle}]
}

func (h *closingHost) closed(workspace, cycle string) bool {
	c := h.close(workspace, cycle)
	return c != nil && c.State == closingCloseClosed
}

func encodeClosingRecord(rec closingRecord) ([]byte, error) {
	data, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	if len(data) > closingRecordMax {
		return nil, errClosingTooLarge
	}
	return data, nil
}

func (h *closingHost) append(kind string, rec closingRecord) error {
	if h.failed {
		return errClosingFailed
	}
	data, err := encodeClosingRecord(rec)
	if err != nil {
		h.failed = true
		return err
	}
	if err := h.journal.AppendPlain(kind, data); err != nil {
		h.failed = true
		return err
	}
	if h.fault != nil && h.fault("closing-append") {
		h.failed = true
		return errClosingFailed
	}
	return nil
}

func (s *Server) closingUsable() bool { return s.closing != nil && !s.closing.failed }

func (s *Server) openClosingJournal() (bool, error) {
	if s.closing != nil {
		return false, fmt.Errorf("%w: closing journal: already open", ErrConfig)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, closingJournalDir), Name: closingJournalName,
		MaxBytes: closingJournalMiB * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: closing journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: closing journal: the stored journal exceeds %d MiB", ErrConfig, closingJournalMiB)
	case err != nil:
		return false, fmt.Errorf("%w: closing journal: %w", ErrConfig, err)
	}
	host, err := newClosingHost(journal, s.faulty)
	if err != nil {
		journal.Close()
		return false, fmt.Errorf("%w: closing journal: %w", ErrConfig, err)
	}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("closing journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := restoreClosing(host, entries); err != nil {
		journal.Close()
		return false, err
	}
	s.closing = host
	return false, nil
}

func restoreClosing(host *closingHost, entries []appendjournal.Entry) error {
	settings := []closingJournalSettings{}
	for index, entry := range entries {
		fail := func(err error) error {
			return fmt.Errorf("%w: closing journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		switch {
		case entry.Kind == recordClosingSettings:
			var stored closingJournalSettings
			if err := strictDecode(entry.Body, &stored); err != nil {
				return fail(err)
			}
			settings = append(settings, stored)
			continue
		case index == 0:
			return fail(errors.New("the first record is not the settings record"))
		case entry.Kind != recordClosingCommand && entry.Kind != recordClosingClose:
			return fail(errors.New("an unknown record kind"))
		}
		rec, err := decodeClosingRecord(entry.Body)
		if err != nil {
			return fail(err)
		}
		if entry.Kind == recordClosingClose {
			err = host.applyClose(rec)
		} else {
			_, err = host.apply(&rec, true)
		}
		if err != nil {
			return fail(err)
		}
	}
	current := currentClosingSettings()
	if n := len(settings); n == 0 || settings[n-1] != current {
		if n >= closingSettingsLimit {
			return fmt.Errorf("%w: closing journal: it holds %d settings records", ErrConfig, n)
		}
		if err := host.journal.Append(recordClosingSettings, current); err != nil {
			return fmt.Errorf("%w: closing journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releaseClosingJournal() {
	if s.closing != nil {
		s.closing.journal.Close()
		s.closing = nil
	}
}
