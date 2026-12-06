package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/fx"
	"github.com/myblueton-sw/hybrid_billing/modules/fxsim"
)

const (
	FXJournalFormat  = "fx_journal_v1"
	fxJournalDir     = "fx"
	fxJournalName    = "journal"
	recordFXFormat   = "format"
	recordFXSettings = "settings"
	recordFXCommand  = "command"
	fxInstallation   = "installation"
)

var (
	errFXTooLarge     = errors.New("the fx record exceeds its maximum encoded size")
	errFXReserve      = errors.New("the fx record would enter the journal byte reserve")
	errFXFull         = errors.New("the fx record would exceed fx_journal_mib")
	errFXUnattributed = errors.New("an fx write without an actor and reason")
	errFXAppend       = errors.New("the fx journal append failed")
)

type fxFormat struct {
	Format string   `json:"format"`
	Quanta []string `json:"quanta"`
	Offset int      `json:"offset_minutes"`
}

type fxEntry struct {
	Actor  string          `json:"actor"`
	Reason string          `json:"reason"`
	Op     fx.Op           `json:"op"`
	Basis  *fxReleaseBasis `json:"basis,omitempty"`
}

type fxReleaseBasis struct {
	Provider       string `json:"fx_provider"`
	OwnerDecisions string `json:"fx_owner_decisions"`
	UnapprovedFeed bool   `json:"unapproved_feed"`
}

type fxCause struct {
	actor  string
	reason string
	basis  *fxReleaseBasis
}

type fxRecorder struct {
	journal *appendjournal.Journal
	bound   int64
	reserve int64
	next    *fxCause
	fault   func() bool
	header  []fxHeader
}

type fxHeader struct {
	kind string
	body any
}

type fxOwed struct {
	quanta bool
	offset bool
}

type fxBook struct {
	registry *fx.Registry
	recorder *fxRecorder
	journal  *appendjournal.Journal
	dropped  int64
	provider fx.Provider
	fetch    *fxFetchState
	recheck  chan struct{}
	rechecks *fxRecheckState
	postings map[[2]string]fxPosting
	failed   bool
}

func fxMaximum(op fx.Op) int64 {
	holidays := 0
	if op.Calendar != nil {
		holidays = len(op.Calendar.Holidays)
	}
	maximum := fxRecordBase + int64(len(op.Needs))*fxNeedBytes + int64(len(op.Marks))*fxMarkBytes + int64(len(op.Changed))*fxChangedBytes + int64(holidays)*fxHolidayBytes
	return min(maximum, appendjournal.MaxLine-fxLineOverhead)
}

func fxReservable(kind string) bool {
	return kind == fx.OpSnapshotWithdrawal || kind == fx.OpRecheckClear || kind == fx.OpSnapshotStale
}

func encodeFXEntry(entry fxEntry) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(entry); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

func (r *fxRecorder) Record(op fx.Op) error {
	if r.next == nil {
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXUnattributed)
	}
	var basis *fxReleaseBasis
	if op.Kind == fx.OpSnapshotRelease {
		if r.next.basis == nil {
			return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXUnattributed)
		}
		basis = r.next.basis
	}
	encoded, err := encodeFXEntry(fxEntry{Actor: r.next.actor, Reason: r.next.reason, Op: op, Basis: basis})
	if err != nil {
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, err)
	}
	size := r.journal.Size() + int64(len(encoded)) + fxLineOverhead + int64(len(r.header))*fxSettingsMaximum
	switch {
	case int64(len(encoded)) > fxMaximum(op):
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXTooLarge)
	case size > r.bound:
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXFull)
	case !fxReservable(op.Kind) && size > r.bound-r.reserve:
		return fmt.Errorf("%w: %w", fx.ErrNotRecorded, errFXReserve)
	case r.fault != nil && r.fault():
		return errFXAppend
	}
	for len(r.header) > 0 {
		if err := r.journal.Append(r.header[0].kind, r.header[0].body); err != nil {
			return err
		}
		r.header = r.header[1:]
	}
	return r.journal.AppendPlain(recordFXCommand, encoded)
}

func (r *fxRecorder) as(actor, reason string, write func() error) error {
	r.next = &fxCause{actor: actor, reason: reason}
	defer func() { r.next = nil }()
	return write()
}

func (s *Server) openFXJournal() (bool, error) {
	access := s.cfg.Access
	if access.FXProvider == FXProviderSynthetic && s.cfg.Seed != SeedSample {
		return false, fmt.Errorf("%w: fx_provider: synthetic is admitted only in a sample installation", ErrConfig)
	}
	profile, err := fx.PrelaunchProfile()
	if err != nil {
		return false, fmt.Errorf("%w: fx journal: %w", ErrConfig, err)
	}
	registry, err := fx.NewRegistry(profile, access.fxLimits(), s.clock)
	if err != nil {
		return false, fmt.Errorf("%w: fx journal: %w", ErrConfig, err)
	}
	bound := int64(access.FXJournalMiB) * mib
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, fxJournalDir), Name: fxJournalName, MaxBytes: bound, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: fx journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: fx journal: the stored journal exceeds fx_journal_mib", ErrConfig)
	case err != nil:
		return false, fmt.Errorf("%w: fx journal: %w", ErrConfig, err)
	}
	recorder := &fxRecorder{journal: journal, bound: bound, reserve: int64(access.FXJournalReserveMiB) * mib, fault: func() bool { return s.faulty("fx-append") }}
	postings, err := s.restoreFX(registry, recorder, entries)
	if err != nil {
		journal.Close()
		return false, err
	}
	for _, workspace := range registry.Planned() {
		if plan, _ := registry.Plan(workspace); len(plan.Pairs) > access.FXFetchPairs {
			journal.Close()
			return false, fmt.Errorf("%w: fx_fetch_pairs: a stored fetch plan holds %d pairs", ErrConfig, len(plan.Pairs))
		}
	}
	s.fx = &fxBook{registry: registry, recorder: recorder, journal: journal, dropped: journal.Dropped(), fetch: newFXFetchState(), rechecks: newFXRecheckState(), postings: postings}
	if access.FXProvider == FXProviderSynthetic {
		s.fx.provider, _ = fxsim.New(fxsim.FaultPlan{})
	}
	if s.fx.dropped > 0 {
		s.log.Warn("fx_journal_torn_line_dropped", "bytes", s.fx.dropped)
	}
	return false, nil
}

func readFXJournal(entries []appendjournal.Entry, initial fxFormat) ([]fx.Op, []fxPostingEntry, *fxJournalSettings, fxOwed, error) {
	ops := []fx.Op{}
	postings := []fxPostingEntry{}
	var settings *fxJournalSettings
	var owed fxOwed
	for index, entry := range entries {
		var err error
		switch {
		case index == 0 && entry.Kind != recordFXFormat:
			err = errors.New("the first record is not the format record")
		case index == 0:
			var format fxFormat
			err = strictDecode(entry.Body, &format)
			if err == nil && (format.Format != initial.Format || !slices.Equal(format.Quanta, initial.Quanta) || format.Offset != initial.Offset) {
				err = fmt.Errorf("the journal is not %s with its initial currency table and offset", FXJournalFormat)
			}
		case entry.Kind == recordFXSettings:
			var read fxJournalSettings
			err = strictDecode(entry.Body, &read)
			owed.quanta = owed.quanta || settings == nil || settings.Quanta != read.Quanta
			owed.offset = owed.offset || settings == nil || settings.Offset != read.Offset
			settings = &read
		case settings == nil && (entry.Kind == recordFXCommand || entry.Kind == recordFXPosting):
			err = errors.New("a command before the settings record")
		case entry.Kind == recordFXPosting:
			var posting fxPostingEntry
			err = strictDecode(entry.Body, &posting)
			postings = append(postings, posting)
		case entry.Kind != recordFXCommand:
			err = errors.New("an unknown or repeated record kind")
		default:
			var command fxEntry
			err = strictDecode(entry.Body, &command)
			if err == nil && (command.Actor == "" || command.Reason == "") {
				err = errors.New("a command without an actor and reason")
			}
			if err == nil && (command.Basis != nil) != (command.Op.Kind == fx.OpSnapshotRelease) {
				err = errors.New("a release record without its basis, or a basis on another record")
			}
			ops = append(ops, command.Op)
			owed.quanta = owed.quanta && command.Op.Kind != fx.OpQuanta
			owed.offset = owed.offset && command.Op.Kind != fx.OpOffset
		}
		if err != nil {
			return nil, nil, nil, fxOwed{}, fmt.Errorf("%w: fx journal record %d: %v", ErrConfig, entry.Seq, err)
		}
	}
	return ops, postings, settings, owed, nil
}

func (s *Server) restoreFX(registry *fx.Registry, recorder *fxRecorder, entries []appendjournal.Entry) (map[[2]string]fxPosting, error) {
	initial := fxFormat{Format: FXJournalFormat, Quanta: registry.Quanta(), Offset: registry.Offset()}
	ops, intents, settings, owed, err := readFXJournal(entries, initial)
	if err != nil {
		return nil, err
	}
	if err := registry.Restore(ops, recorder); err != nil {
		return nil, fmt.Errorf("%w: fx journal: %v; a limit lowered below what is stored, or a resolver change that alters a stored snapshot, refuses start", ErrConfig, err)
	}
	postings, err := restoreFXPostings(registry, intents)
	if err != nil {
		return nil, fmt.Errorf("%w: fx journal: %v", ErrConfig, err)
	}
	access := s.cfg.Access
	current := access.fxJournalSettings()
	if len(entries) == 0 {
		recorder.header = []fxHeader{{recordFXFormat, initial}, {recordFXSettings, current}}
	} else if settings == nil || *settings != current {
		if err := recorder.journal.Append(recordFXSettings, current); err != nil {
			return nil, fmt.Errorf("%w: fx journal: %w", ErrConfig, err)
		}
	}
	table, _ := parseFXQuanta(access.FXCurrencyQuanta)
	if (settings == nil || settings.Quanta != current.Quanta || owed.quanta) && fxQuantaText(registry.Quanta()) != current.Quanta {
		if err := recorder.as(fxInstallation, "fx_currency_quanta", func() error { return registry.SetQuanta(table) }); err != nil {
			return nil, fmt.Errorf("%w: fx_currency_quanta: %w", ErrConfig, err)
		}
	}
	if (settings == nil || settings.Offset != current.Offset || owed.offset) && registry.Offset() != access.FXOffsetMinutes {
		if err := recorder.as(fxInstallation, "fx_offset_minutes", func() error { return registry.SetOffset(access.FXOffsetMinutes) }); err != nil {
			return nil, fmt.Errorf("%w: fx_offset_minutes: %w", ErrConfig, err)
		}
	}
	return postings, nil
}

func (s *Server) fxUnavailable() bool { return s.fx == nil || s.fx.registry.Failed() || s.fx.failed }

func (s *Server) releaseFXJournal() {
	if s.fx != nil {
		s.fx.journal.Close()
		s.fx = nil
	}
}
