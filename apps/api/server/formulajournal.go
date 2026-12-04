package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/formula"
	"github.com/myblueton-sw/hybrid_billing/packages/primitives/decimal"
)

const (
	formulaJournalDir     = "formula"
	formulaJournalName    = "journal"
	recordFormulaSettings = "settings"
	recordFormulaCommand  = "command"
	recordFormulaDiscard  = "discard"
	recordFormulaStart    = "impact_started"
	formulaLineOverhead   = 256
	formulaSettingsMax    = 1 << 10
	formulaDraftMax       = 8 << 10
	formulaResetMax       = 2 << 10
	formulaStartMax       = 2 << 10
	formulaCommandMax     = 4 << 10
	formulaHeaderMax      = 4 << 10
	formulaPartMax        = 160 << 10
	formulaSettingsLimit  = 1024
	formulaFixedBytes     = formulaSettingsLimit * (formulaSettingsMax + formulaLineOverhead)
)

var (
	errFormulaTooLarge      = errors.New("the formula record exceeds its maximum encoded size")
	errFormulaReserve       = errors.New("the formula record would enter the journal byte reserve")
	errFormulaUnattributed  = errors.New("a formula write without an actor and reason")
	errFormulaJournalFailed = errors.New("the formula journal failed")
)

type formulaJournalSettings struct {
	Workspaces      int    `json:"workspaces"`
	Sets            int    `json:"sets"`
	Revisions       int    `json:"revisions"`
	Variables       int    `json:"variables"`
	Formulas        int    `json:"formulas"`
	Nodes           int    `json:"nodes"`
	Depth           int    `json:"depth"`
	Digits          int    `json:"digits"`
	Rows            int    `json:"rows"`
	Work            int    `json:"work"`
	TextBytes       int    `json:"text_bytes"`
	History         int    `json:"history"`
	Subjects        int    `json:"subjects"`
	Page            int    `json:"page"`
	JournalMiB      int    `json:"journal_mib"`
	ReserveMiB      int    `json:"journal_reserve_mib"`
	Profile         string `json:"profile"`
	ProfileRevision string `json:"profile_revision"`
}

type formulaEntry struct {
	Actor  string     `json:"actor"`
	Reason string     `json:"reason,omitzero"`
	Op     formula.Op `json:"op"`
}

type formulaDiscard struct {
	From    uint64 `json:"from"`
	Records int    `json:"records"`
}

type formulaHost struct {
	profile  decimal.Profile
	registry *formula.Registry
	journal  *appendjournal.Journal
	bound    int64
	reserve  int64
	next     *formulaEntry
	failed   bool
	dropped  *formulaDiscard
	fault    func(string) bool
	starts   map[formulaRevisionKey]int
	runs     map[string]*formulaRun
}

func (s AccessSettings) formulaJournalSettings() formulaJournalSettings {
	spec := formulaProfileSpec()
	return formulaJournalSettings{Workspaces: s.FormulaWorkspaces, Sets: s.FormulaSets, Revisions: s.FormulaRevisions, Variables: s.FormulaVariables,
		Formulas: s.FormulaFormulas, Nodes: s.FormulaNodes, Depth: s.FormulaDepth, Digits: s.FormulaDigits, Rows: s.FormulaRows, Work: s.FormulaWork,
		TextBytes: s.FormulaTextBytes, History: s.FormulaHistory, Subjects: s.FormulaSubjects, Page: s.FormulaPage, JournalMiB: s.FormulaJournalMiB,
		ReserveMiB: s.FormulaJournalReserveMiB, Profile: spec.ID, ProfileRevision: spec.Revision}
}

func formulaMaximum(kind string) int {
	switch kind {
	case formula.OpDraft:
		return formulaDraftMax
	case formula.OpApprovalReset:
		return formulaResetMax
	case formula.OpImpact:
		return formulaHeaderMax
	case formula.OpImpactPart:
		return formulaPartMax
	}
	return formulaCommandMax
}

func encodeFormulaRecord(record any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(record); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}

func (h *formulaHost) Record(ops []formula.Op) error {
	switch {
	case h.failed:
		return errFormulaJournalFailed
	case h.next == nil || h.next.Actor == "":
		return fmt.Errorf("%w: %w", formula.ErrNotRecorded, errFormulaUnattributed)
	}
	encoded := make([][]byte, 0, len(ops))
	total := int64(0)
	for _, op := range ops {
		entry := *h.next
		entry.Op = op
		if op.Kind == formula.OpImpactPart {
			entry.Reason = ""
		}
		data, err := encodeFormulaRecord(entry)
		if err != nil {
			return err
		}
		if len(data) > formulaMaximum(op.Kind) {
			return fmt.Errorf("%w: %w", formula.ErrNotRecorded, errFormulaTooLarge)
		}
		encoded = append(encoded, data)
		total += int64(len(data)) + formulaLineOverhead
	}
	reservable := len(ops) == 1 && ops[0].Kind == formula.OpWithdraw && ops[0].WasActive
	if !reservable && h.journal.Size()+total > h.bound-h.reserve {
		return fmt.Errorf("%w: %w", formula.ErrNotRecorded, errFormulaReserve)
	}
	for _, data := range encoded {
		if err := h.journal.AppendPlain(recordFormulaCommand, data); err != nil {
			h.failed = true
			return err
		}
		if h.fault != nil && h.fault("formula-append") {
			h.failed = true
			return errFormulaJournalFailed
		}
	}
	return nil
}

func (s *Server) formulaWrite(actor, reason string, call func(*formula.Registry) error) error {
	h := s.formula
	if h == nil || h.failed || h.registry.Failed() {
		return formula.ErrJournal
	}
	h.next = &formulaEntry{Actor: actor, Reason: reason}
	defer func() { h.next = nil }()
	return call(h.registry)
}

type formulaRead struct {
	ops       []formula.Op
	settings  *formulaJournalSettings
	settingsN int
	dropped   *formulaDiscard
	starts    map[formulaRevisionKey]int
}

func decodeFormulaCommand(entry appendjournal.Entry) (formulaEntry, error) {
	var command formulaEntry
	if err := strictDecode(entry.Body, &command); err != nil {
		return formulaEntry{}, err
	}
	if command.Actor == "" {
		return formulaEntry{}, errors.New("a command without an actor")
	}
	return command, nil
}

func readFormulaJournal(entries []appendjournal.Entry) (formulaRead, error) {
	read := formulaRead{starts: map[formulaRevisionKey]int{}}
	fail := func(seq uint64, err error) (formulaRead, error) {
		return formulaRead{}, fmt.Errorf("%w: formula journal record %d: %v", ErrConfig, seq, err)
	}
	for index := 0; index < len(entries); index++ {
		entry := entries[index]
		switch {
		case entry.Kind == recordFormulaSettings:
			var settings formulaJournalSettings
			if err := strictDecode(entry.Body, &settings); err != nil {
				return fail(entry.Seq, err)
			}
			read.settings = &settings
			read.settingsN++
			continue
		case index == 0:
			return fail(entry.Seq, errors.New("the first record is not the settings record"))
		case entry.Kind == recordFormulaStart:
			if err := read.start(entry); err != nil {
				return fail(entry.Seq, err)
			}
			continue
		case entry.Kind != recordFormulaCommand:
			return fail(entry.Seq, errors.New("a discard record without an incomplete impact before it, or an unknown record kind"))
		}
		command, err := decodeFormulaCommand(entry)
		if err != nil {
			return fail(entry.Seq, err)
		}
		op := command.Op
		if op.Kind == formula.OpImpactPart {
			return fail(entry.Seq, errors.New("an impact part outside its impact"))
		}
		if op.Kind != formula.OpImpact {
			read.ops = append(read.ops, op)
			continue
		}
		if op.Impact == nil || op.Impact.Parts < 0 || op.Impact.Parts > formula.MaxParts {
			return fail(entry.Seq, errors.New("an impact header without a valid part count"))
		}
		batch := []formula.Op{op}
		for len(batch) <= op.Impact.Parts && index+len(batch) < len(entries) {
			next := entries[index+len(batch)]
			if next.Kind != recordFormulaCommand {
				break
			}
			part, err := decodeFormulaCommand(next)
			if err != nil {
				return fail(next.Seq, err)
			}
			if part.Op.Kind != formula.OpImpactPart {
				break
			}
			batch = append(batch, part.Op)
		}
		end := index + len(batch)
		switch {
		case len(batch) == op.Impact.Parts+1:
			read.ops = append(read.ops, batch...)
		case end == len(entries):
			read.dropped = &formulaDiscard{From: entry.Seq, Records: len(batch)}
		case entries[end].Kind == recordFormulaDiscard:
			var discard formulaDiscard
			if err := strictDecode(entries[end].Body, &discard); err != nil || discard != (formulaDiscard{From: entry.Seq, Records: len(batch)}) {
				return fail(entries[end].Seq, errors.New("a discard record that does not name the incomplete impact before it"))
			}
			end++
		default:
			return fail(entry.Seq, errors.New("an incomplete impact that is not the last write"))
		}
		index = end - 1
	}
	return read, nil
}

type formulaCount struct {
	count   int
	what    string
	setting string
	allowed int
}

func formulaUsage(ops []formula.Op, access AccessSettings) []formulaCount {
	type revisionKey struct {
		workspace, set string
		revision       int
	}
	sets := map[string]map[string]map[int]bool{}
	impacts, resets := map[revisionKey]int{}, map[revisionKey]int{}
	subjects := 0
	for index, op := range ops {
		key := revisionKey{op.Workspace, op.Set, op.Revision}
		switch op.Kind {
		case formula.OpDraft:
			if sets[op.Workspace] == nil {
				sets[op.Workspace] = map[string]map[int]bool{}
			}
			if sets[op.Workspace][op.Set] == nil {
				sets[op.Workspace][op.Set] = map[int]bool{}
			}
			sets[op.Workspace][op.Set][op.Revision] = true
		case formula.OpImpact:
			impacts[key]++
			differences := 0
			for _, part := range ops[index+1 : index+1+op.Impact.Parts] {
				differences += len(part.Part.Differences)
			}
			subjects = max(subjects, differences)
		case formula.OpApprovalReset:
			resets[key]++
		}
	}
	most := func(values map[revisionKey]int, extra map[revisionKey]int) int {
		out := 0
		for key, count := range values {
			out = max(out, count-1+extra[key])
		}
		return out
	}
	setCount, revisionCount := 0, 0
	for _, workspace := range sets {
		setCount = max(setCount, len(workspace))
		for _, set := range workspace {
			revisionCount = max(revisionCount, len(set))
		}
	}
	return []formulaCount{
		{len(sets), "workspaces", "formula_workspaces", access.FormulaWorkspaces},
		{setCount, "sets in one workspace", "formula_sets", access.FormulaSets},
		{revisionCount, "revisions of one set", "formula_revisions", access.FormulaRevisions},
		{most(impacts, resets), "replaced impacts of one revision", "formula_history", access.FormulaHistory},
		{subjects, "subjects in one impact", "formula_impact_subjects", access.FormulaSubjects},
	}
}

func checkFormulaProfile(ops []formula.Op, spec decimal.ProfileSpec) error {
	for _, op := range ops {
		if op.Profile != nil && (op.Profile.ID != spec.ID || op.Profile.Revision != spec.Revision) {
			return fmt.Errorf("%w: formula journal: revision %d of %s was written under profile %s revision %s, the formula profile is %s revision %s; a profile change needs a migration: formula profile",
				ErrConfig, op.Revision, op.Set, op.Profile.ID, op.Profile.Revision, spec.ID, spec.Revision)
		}
	}
	return nil
}

func (s *Server) openFormulaJournal() (bool, error) {
	access := s.cfg.Access
	profile, err := decimal.NewProfile(formulaProfileSpec())
	if err != nil {
		return false, fmt.Errorf("%w: formula profile: %w", ErrConfig, err)
	}
	registry, err := formula.NewRegistry(profile, access.formulaLimits(), s.clock)
	if err != nil {
		return false, fmt.Errorf("%w: formula journal: %w", ErrConfig, err)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, formulaJournalDir), Name: formulaJournalName,
		MaxBytes: int64(access.FormulaJournalMiB) * mib, DropTorn: true})
	switch {
	case errors.Is(err, appendjournal.ErrLocked):
		return false, fmt.Errorf("%w: formula journal: %w", ErrStart, err)
	case errors.Is(err, appendjournal.ErrFull):
		return false, fmt.Errorf("%w: formula journal: the stored journal exceeds formula_journal_mib", ErrConfig)
	case err != nil:
		return false, fmt.Errorf("%w: formula journal: %w", ErrConfig, err)
	}
	host := &formulaHost{profile: profile, registry: registry, journal: journal, bound: int64(access.FormulaJournalMiB) * mib, reserve: int64(access.FormulaJournalReserveMiB) * mib,
		fault: s.faulty, runs: map[string]*formulaRun{}}
	if torn := journal.Dropped(); torn > 0 {
		s.log.Warn("formula journal: an unconfirmed torn final line was dropped", "bytes", torn)
	}
	if err := s.restoreFormulas(host, entries); err != nil {
		journal.Close()
		return false, err
	}
	s.formula = host
	return false, nil
}

func (s *Server) restoreFormulas(host *formulaHost, entries []appendjournal.Entry) error {
	read, err := readFormulaJournal(entries)
	if err != nil {
		return err
	}
	for _, usage := range formulaUsage(read.ops, s.cfg.Access) {
		if usage.count > usage.allowed {
			return fmt.Errorf("%w: formula journal: it holds %d %s, more than the setting allows (%d); lowering a limit below what is stored refuses start: %s",
				ErrConfig, usage.count, usage.what, usage.allowed, usage.setting)
		}
	}
	if err := checkFormulaProfile(read.ops, formulaProfileSpec()); err != nil {
		return err
	}
	if err := host.registry.Restore(read.ops, host); err != nil {
		return fmt.Errorf("%w: formula journal: %w", ErrConfig, err)
	}
	host.starts = read.starts
	if read.dropped != nil {
		if err := host.journal.Append(recordFormulaDiscard, *read.dropped); err != nil {
			return fmt.Errorf("%w: formula journal: %w", ErrConfig, err)
		}
		host.dropped = read.dropped
		s.log.Warn("formula journal: an incomplete impact at the end was dropped", "from", read.dropped.From, "records", read.dropped.Records)
	}
	current := s.cfg.Access.formulaJournalSettings()
	if read.settings == nil || *read.settings != current {
		if read.settingsN >= formulaSettingsLimit {
			return fmt.Errorf("%w: formula journal: it holds %d settings records, the most the capacity check allows for", ErrConfig, read.settingsN)
		}
		if err := host.journal.Append(recordFormulaSettings, current); err != nil {
			return fmt.Errorf("%w: formula journal: %w", ErrConfig, err)
		}
	}
	return nil
}

func (s *Server) releaseFormulaJournal() {
	if s.formula != nil {
		s.formula.journal.Close()
		s.formula = nil
	}
}
