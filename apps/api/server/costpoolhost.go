package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/costpool"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	costPoolJournalDir     = "costpool"
	costPoolJournalName    = "journal"
	recordCostPoolSettings = "settings"
	recordCostPoolOp       = "op"
	costPoolRecordVersion  = 1
	costPoolJournalMiB     = 64
	costPoolSettingsLimit  = 64
	costPoolRecordMax      = appendjournal.MaxLine - 256
)

var errCostPoolFailed = errors.New("the cost pool journal failed")

var costPoolLimits = costpool.Limits{Pools: 200, Versions: 100, Assets: 100, Components: 200, Targets: 100, Page: 100, Listed: 20, MaxPeriod: 31 * 24 * time.Hour,
	Intermediate: 80, Registered: 2000, Revisions: 50, Entries: 120, Provenance: 50, Covers: 50, Hosts: 1000}

func costPoolProfile() decimal.ProfileSpec {
	return decimal.ProfileSpec{ID: "costpool", Revision: "1", InputIntegerDigits: 14, InputScale: 8, ResultIntegerDigits: 16, ResultScale: 8, IntermediateDigits: 80}
}

type costPoolProfileRecord struct {
	ID                  string `json:"id"`
	Revision            string `json:"revision"`
	InputIntegerDigits  int    `json:"input_integer_digits"`
	InputScale          int    `json:"input_scale"`
	ResultIntegerDigits int    `json:"result_integer_digits"`
	ResultScale         int    `json:"result_scale"`
	IntermediateDigits  int    `json:"intermediate_digits"`
}

type costPoolJournalSettings struct {
	Profile      costPoolProfileRecord `json:"profile"`
	Pools        int                   `json:"pools"`
	Versions     int                   `json:"versions"`
	Assets       int                   `json:"assets"`
	Components   int                   `json:"components"`
	Targets      int                   `json:"targets"`
	Page         int                   `json:"page"`
	PeriodHours  int                   `json:"period_hours"`
	Registered   int                   `json:"registered"`
	Revisions    int                   `json:"revisions"`
	Entries      int                   `json:"entries"`
	Covers       int                   `json:"covers"`
	Hosts        int                   `json:"hosts"`
	Intermediate int                   `json:"intermediate"`
	JournalMiB   int                   `json:"journal_mib"`
}

func currentCostPoolSettings() costPoolJournalSettings {
	l, p := costPoolLimits, costPoolProfile()
	profile := costPoolProfileRecord{ID: p.ID, Revision: p.Revision, InputIntegerDigits: p.InputIntegerDigits, InputScale: p.InputScale, ResultIntegerDigits: p.ResultIntegerDigits,
		ResultScale: p.ResultScale, IntermediateDigits: p.IntermediateDigits}
	return costPoolJournalSettings{Profile: profile, Pools: l.Pools, Versions: l.Versions, Assets: l.Assets, Components: l.Components, Targets: l.Targets,
		Page: l.Page, PeriodHours: int(l.MaxPeriod / time.Hour), Registered: l.Registered, Revisions: l.Revisions, Entries: l.Entries, Covers: l.Covers, Hosts: l.Hosts,
		Intermediate: l.Intermediate, JournalMiB: costPoolJournalMiB}
}

type costPoolRecord struct {
	V         int             `json:"v"`
	Rationale string          `json:"rationale,omitempty"`
	Op        json.RawMessage `json:"op"`
}

type costPoolHost struct {
	registry  *costpool.Registry
	journal   *appendjournal.Journal
	pools     map[string]map[string]bool
	assets    map[string]map[string]bool
	rationale string
	failed    bool
	fault     func(string) bool
}

func newCostPoolHost(journal *appendjournal.Journal, clock func() time.Time, fault func(string) bool) (*costPoolHost, error) {
	profile, err := decimal.NewProfile(costPoolProfile())
	if err != nil {
		return nil, err
	}
	registry, err := costpool.NewRegistry(costPoolLimits, profile, clock)
	if err != nil {
		return nil, err
	}
	return &costPoolHost{registry: registry, journal: journal, pools: map[string]map[string]bool{}, assets: map[string]map[string]bool{}, fault: fault}, nil
}

func encodeCostPoolRecord(rationale string, op costpool.Op) ([]byte, error) {
	body, err := json.Marshal(op)
	if err != nil {
		return nil, err
	}
	return json.Marshal(costPoolRecord{V: costPoolRecordVersion, Rationale: rationale, Op: body})
}

func decodeCostPoolRecord(body []byte) (costpool.Op, error) {
	var rec costPoolRecord
	if err := strictDecode(body, &rec); err != nil {
		return costpool.Op{}, err
	}
	if rec.V != costPoolRecordVersion {
		return costpool.Op{}, errors.New("a record without its version")
	}
	op, err := costpool.DecodeOp(rec.Op)
	if err != nil {
		return costpool.Op{}, err
	}
	canonical, err := encodeCostPoolRecord(rec.Rationale, op)
	if err != nil || !bytes.Equal(canonical, body) {
		return costpool.Op{}, errors.New("a record that is not in its canonical form")
	}
	return op, nil
}

func (h *costPoolHost) index(op costpool.Op) {
	add := func(into map[string]map[string]bool, id string) {
		if into[op.Workspace] == nil {
			into[op.Workspace] = map[string]bool{}
		}
		into[op.Workspace][id] = true
	}
	switch {
	case op.Kind == costpool.OpOpen && op.Spec != nil:
		add(h.pools, op.Spec.Pool)
	case op.Kind == costpool.OpRegister && op.Record != nil:
		add(h.assets, op.Record.ID)
	}
}

func (h *costPoolHost) Record(op costpool.Op) error {
	if h.failed {
		return errCostPoolFailed
	}
	data, err := encodeCostPoolRecord(h.rationale, op)
	if err != nil || len(data) > costPoolRecordMax {
		return costpool.ErrNotRecorded
	}
	if err := h.journal.AppendPlain(recordCostPoolOp, data); err != nil {
		h.failed = true
		return err
	}
	if h.fault != nil && h.fault("costpool-append") {
		h.failed = true
		return errCostPoolFailed
	}
	h.index(op)
	return nil
}

func (h *costPoolHost) usable() bool { return h != nil && !h.failed && !h.registry.Failed() }

func (s *Server) costPoolUsable() bool { return s.costPools.usable() }

func (s *Server) openCostPoolJournal() (bool, error) {
	if s.costPools != nil {
		return false, fmt.Errorf("%w: cost pool journal: already open", ErrConfig)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, costPoolJournalDir), Name: costPoolJournalName,
		MaxBytes: costPoolJournalMiB * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: cost pool journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: cost pool journal: the stored journal exceeds %d MiB", ErrConfig, costPoolJournalMiB)
	case err != nil:
		return false, fmt.Errorf("%w: cost pool journal: %w", ErrConfig, err)
	}
	host, err := newCostPoolHost(journal, func() time.Time { return s.clock() }, s.faulty)
	if err != nil {
		journal.Close()
		return false, fmt.Errorf("%w: cost pool journal: %w", ErrConfig, err)
	}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("cost pool journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := restoreCostPools(host, entries); err != nil {
		journal.Close()
		return false, err
	}
	s.costPools = host
	return false, nil
}

func restoreCostPools(host *costPoolHost, entries []appendjournal.Entry) error {
	settings := []costPoolJournalSettings{}
	ops := []costpool.Op{}
	for index, entry := range entries {
		fail := func(err error) error {
			return fmt.Errorf("%w: cost pool journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		switch {
		case entry.Kind == recordCostPoolSettings:
			var stored costPoolJournalSettings
			if err := strictDecode(entry.Body, &stored); err != nil {
				return fail(err)
			}
			if canonical, err := json.Marshal(stored); err != nil || !bytes.Equal(canonical, entry.Body) {
				return fail(errors.New("a settings record that is not in its canonical form"))
			}
			if stored.Profile != currentCostPoolSettings().Profile {
				return fmt.Errorf("%w: cost pool journal: it was written under another decimal profile (%s/%s); a profile change needs a versioned migration", ErrConfig, stored.Profile.ID, stored.Profile.Revision)
			}
			settings = append(settings, stored)
			continue
		case index == 0:
			return fail(errors.New("the first record is not the settings record"))
		case entry.Kind != recordCostPoolOp:
			return fail(errors.New("an unknown record kind"))
		}
		op, err := decodeCostPoolRecord(entry.Body)
		if err != nil {
			return fail(err)
		}
		ops = append(ops, op)
	}
	if err := host.registry.Restore(ops, host); err != nil {
		return fmt.Errorf("%w: cost pool journal: %v", ErrConfig, err)
	}
	for _, op := range ops {
		host.index(op)
	}
	current := currentCostPoolSettings()
	if n := len(settings); n == 0 || settings[n-1] != current {
		if n >= costPoolSettingsLimit {
			return fmt.Errorf("%w: cost pool journal: it holds %d settings records", ErrConfig, n)
		}
		if err := host.journal.Append(recordCostPoolSettings, current); err != nil {
			return fmt.Errorf("%w: cost pool journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releaseCostPoolJournal() {
	if s.costPools != nil {
		s.costPools.journal.Close()
		s.costPools = nil
	}
}
