package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
)

const (
	roleJournalDir  = "roles"
	roleJournalName = "journal"
)

func (s *Server) openRoleJournal() (bool, error) {
	if s.roles == nil {
		return false, nil
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, roleJournalDir), Name: roleJournalName, MaxBytes: sourceRoleJournalMiB * mib})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: role journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: role journal: %w", ErrConfig, err)
	}
	if err := s.roles.restore(entries); err != nil {
		journal.Close()
		return false, err
	}
	s.roles.record = func(op roleOp) error { return journal.Append(recordOp, op) }
	s.roleJournal = journal
	return false, nil
}

func (r *sourceRoles) restore(entries []appendjournal.Entry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	defer r.clock.at(time.Time{})
	for _, entry := range entries {
		var op roleOp
		if entry.Kind != recordOp {
			return fmt.Errorf("%w: role journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		if err := strictDecode(entry.Body, &op); err != nil || op.At.IsZero() {
			return fmt.Errorf("%w: role journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		r.clock.at(op.At)
		if err := r.apply(op); err != nil {
			return fmt.Errorf("%w: role journal record %d does not replay: %v", ErrConfig, entry.Seq, err)
		}
	}
	return nil
}

func (s *Server) releaseRoleJournal() {
	if s.roleJournal != nil {
		s.roleJournal.Close()
		s.roleJournal = nil
	}
}
