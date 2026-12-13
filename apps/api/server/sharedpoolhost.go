package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/sharedpool"
)

const (
	sharedPoolJournalDir     = "sharedpool"
	sharedPoolJournalName    = "journal"
	recordSharedPoolSettings = "settings"
	recordSharedPoolOp       = "op"
	sharedPoolRecordVersion  = 1
	sharedPoolJournalMiB     = 64
	sharedPoolSettingsLimit  = 64
	sharedPoolRecordMax      = appendjournal.MaxLine - 256
)

var errSharedPoolFailed = errors.New("the shared pool journal failed")

var sharedPoolLimits = sharedpool.Limits{Pools: 200, Versions: 100, Runs: 50, Chunks: 100, ChunkWeights: 100, Targets: 1000, Page: 100, MaxPeriod: 31 * 24 * time.Hour, Intermediate: 80}

type sharedPoolProfileRecord struct {
	ID                  string `json:"id"`
	Revision            string `json:"revision"`
	InputIntegerDigits  int    `json:"input_integer_digits"`
	InputScale          int    `json:"input_scale"`
	ResultIntegerDigits int    `json:"result_integer_digits"`
	ResultScale         int    `json:"result_scale"`
	IntermediateDigits  int    `json:"intermediate_digits"`
}

type sharedPoolJournalSettings struct {
	Profile      sharedPoolProfileRecord `json:"profile"`
	Pools        int                     `json:"pools"`
	Versions     int                     `json:"versions"`
	Runs         int                     `json:"runs"`
	Chunks       int                     `json:"chunks"`
	ChunkWeights int                     `json:"chunk_weights"`
	Targets      int                     `json:"targets"`
	Page         int                     `json:"page"`
	PeriodHours  int                     `json:"period_hours"`
	Intermediate int                     `json:"intermediate"`
	JournalMiB   int                     `json:"journal_mib"`
}

func currentSharedPoolSettings() sharedPoolJournalSettings {
	l, p := sharedPoolLimits, sharedPoolProfile()
	profile := sharedPoolProfileRecord{ID: p.ID, Revision: p.Revision, InputIntegerDigits: p.InputIntegerDigits, InputScale: p.InputScale, ResultIntegerDigits: p.ResultIntegerDigits,
		ResultScale: p.ResultScale, IntermediateDigits: p.IntermediateDigits}
	return sharedPoolJournalSettings{Profile: profile, Pools: l.Pools, Versions: l.Versions, Runs: l.Runs, Chunks: l.Chunks, ChunkWeights: l.ChunkWeights, Targets: l.Targets,
		Page: l.Page, PeriodHours: int(l.MaxPeriod / time.Hour), Intermediate: l.Intermediate, JournalMiB: sharedPoolJournalMiB}
}

type sharedPoolRecord struct {
	V         int             `json:"v"`
	Rationale string          `json:"rationale,omitempty"`
	Op        json.RawMessage `json:"op"`
}

type sharedPoolHost struct {
	registry  *sharedpool.Registry
	journal   *appendjournal.Journal
	pools     map[string]map[string]bool
	rationale string
	failed    bool
	fault     func(string) bool
}

func newSharedPoolHost(journal *appendjournal.Journal, clock func() time.Time, fault func(string) bool) (*sharedPoolHost, error) {
	profile, err := sharedPoolDecimalProfile()
	if err != nil {
		return nil, err
	}
	registry, err := sharedpool.NewRegistry(sharedPoolLimits, profile, clock)
	if err != nil {
		return nil, err
	}
	return &sharedPoolHost{registry: registry, journal: journal, pools: map[string]map[string]bool{}, fault: fault}, nil
}

func encodeSharedPoolRecord(rationale string, op sharedpool.Op) ([]byte, error) {
	body, err := json.Marshal(op)
	if err != nil {
		return nil, err
	}
	return json.Marshal(sharedPoolRecord{V: sharedPoolRecordVersion, Rationale: rationale, Op: body})
}

func decodeSharedPoolRecord(body []byte) (sharedpool.Op, error) {
	var rec sharedPoolRecord
	if err := strictDecode(body, &rec); err != nil {
		return sharedpool.Op{}, err
	}
	if rec.V != sharedPoolRecordVersion {
		return sharedpool.Op{}, errors.New("a record without its version")
	}
	op, err := sharedpool.DecodeOp(rec.Op)
	if err != nil {
		return sharedpool.Op{}, err
	}
	canonical, err := encodeSharedPoolRecord(rec.Rationale, op)
	if err != nil || !bytes.Equal(canonical, body) {
		return sharedpool.Op{}, errors.New("a record that is not in its canonical form")
	}
	return op, nil
}

func (h *sharedPoolHost) index(op sharedpool.Op) {
	if op.Kind != sharedpool.OpOpen || op.Spec == nil {
		return
	}
	if h.pools[op.Workspace] == nil {
		h.pools[op.Workspace] = map[string]bool{}
	}
	h.pools[op.Workspace][op.Spec.Pool] = true
}

func (h *sharedPoolHost) Record(op sharedpool.Op) error {
	if h.failed {
		return errSharedPoolFailed
	}
	data, err := encodeSharedPoolRecord(h.rationale, op)
	if err != nil || len(data) > sharedPoolRecordMax {
		return sharedpool.ErrNotRecorded
	}
	if err := h.journal.AppendPlain(recordSharedPoolOp, data); err != nil {
		h.failed = true
		return err
	}
	if h.fault != nil && h.fault("sharedpool-append") {
		h.failed = true
		return errSharedPoolFailed
	}
	h.index(op)
	return nil
}

func (h *sharedPoolHost) usable() bool { return h != nil && !h.failed && !h.registry.Failed() }

func (s *Server) sharedPoolUsable() bool { return s.sharedPools.usable() }

func (s *Server) openSharedPoolJournal() (bool, error) {
	if s.sharedPools != nil {
		return false, fmt.Errorf("%w: shared pool journal: already open", ErrConfig)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, sharedPoolJournalDir), Name: sharedPoolJournalName,
		MaxBytes: sharedPoolJournalMiB * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: shared pool journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: shared pool journal: the stored journal exceeds %d MiB", ErrConfig, sharedPoolJournalMiB)
	case err != nil:
		return false, fmt.Errorf("%w: shared pool journal: %w", ErrConfig, err)
	}
	host, err := newSharedPoolHost(journal, func() time.Time { return s.clock() }, s.faulty)
	if err != nil {
		journal.Close()
		return false, fmt.Errorf("%w: shared pool journal: %w", ErrConfig, err)
	}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("shared pool journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := restoreSharedPools(host, entries); err != nil {
		journal.Close()
		return false, err
	}
	s.sharedPools = host
	return false, nil
}

func restoreSharedPools(host *sharedPoolHost, entries []appendjournal.Entry) error {
	settings := []sharedPoolJournalSettings{}
	ops := []sharedpool.Op{}
	for index, entry := range entries {
		fail := func(err error) error {
			return fmt.Errorf("%w: shared pool journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		switch {
		case entry.Kind == recordSharedPoolSettings:
			var stored sharedPoolJournalSettings
			if err := strictDecode(entry.Body, &stored); err != nil {
				return fail(err)
			}
			if canonical, err := json.Marshal(stored); err != nil || !bytes.Equal(canonical, entry.Body) {
				return fail(errors.New("a settings record that is not in its canonical form"))
			}
			if stored.Profile != currentSharedPoolSettings().Profile {
				return fmt.Errorf("%w: shared pool journal: it was written under another decimal profile (%s/%s); a profile change needs a versioned migration", ErrConfig, stored.Profile.ID, stored.Profile.Revision)
			}
			settings = append(settings, stored)
			continue
		case index == 0:
			return fail(errors.New("the first record is not the settings record"))
		case entry.Kind != recordSharedPoolOp:
			return fail(errors.New("an unknown record kind"))
		}
		op, err := decodeSharedPoolRecord(entry.Body)
		if err != nil {
			return fail(err)
		}
		ops = append(ops, op)
	}
	if err := host.registry.Restore(ops, host); err != nil {
		return fmt.Errorf("%w: shared pool journal: %v", ErrConfig, err)
	}
	for _, op := range ops {
		host.index(op)
	}
	current := currentSharedPoolSettings()
	if n := len(settings); n == 0 || settings[n-1] != current {
		if n >= sharedPoolSettingsLimit {
			return fmt.Errorf("%w: shared pool journal: it holds %d settings records", ErrConfig, n)
		}
		if err := host.journal.Append(recordSharedPoolSettings, current); err != nil {
			return fmt.Errorf("%w: shared pool journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releaseSharedPoolJournal() {
	if s.sharedPools != nil {
		s.sharedPools.journal.Close()
		s.sharedPools = nil
	}
}
