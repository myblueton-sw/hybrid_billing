package server

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/normalize"
)

const (
	normalizeJournalDir  = "normalize"
	normalizeJournalName = "journal"
)

type normalizeRecorder struct {
	journal *appendjournal.Journal
}

func (r normalizeRecorder) Record(op normalize.Op) error { return r.journal.Append(recordOp, op) }

func readNormalizeJournal(entries []appendjournal.Entry) ([]normalize.Op, error) {
	var ops []normalize.Op
	for _, entry := range entries {
		if entry.Kind != recordOp {
			return nil, fmt.Errorf("%w: normalize journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		var op normalize.Op
		if err := strictDecode(entry.Body, &op); err != nil {
			return nil, fmt.Errorf("%w: normalize journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func (s *Server) openNormalizeJournal() (bool, error) {
	p := s.chargeProducer
	if p == nil {
		return false, nil
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, normalizeJournalDir), Name: normalizeJournalName,
		MaxBytes: int64(s.cfg.Access.NormalizeJournalMiB) * mib})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: normalize journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: normalize journal: %w", ErrConfig, err)
	}
	ops, err := readNormalizeJournal(entries)
	if err == nil {
		if restoreErr := p.normal.Restore(ops, normalizeRecorder{journal: journal}, normalize.Settings{Limits: p.limits, Profile: p.normalSpec}); restoreErr != nil {
			err = fmt.Errorf("%w: normalize journal: %w", ErrConfig, restoreErr)
		}
	}
	if err != nil {
		journal.Close()
		return false, err
	}
	for _, op := range ops {
		if op.Kind == normalize.OpOpen && op.Spec != nil {
			p.restoredRuns[[2]string{op.Spec.WorkspaceID, op.Spec.ID}] = true
		}
	}
	s.normalizeJournal = journal
	return false, nil
}

func (s *Server) releaseNormalizeJournal() {
	if s.normalizeJournal != nil {
		s.normalizeJournal.Close()
		s.normalizeJournal = nil
	}
}
