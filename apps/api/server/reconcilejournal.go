package server

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/reconcile"
)

const (
	reconcileJournalDir  = "reconcile"
	reconcileJournalName = "journal"
)

type reconcileRecorder struct {
	journal *appendjournal.Journal
}

func (r reconcileRecorder) Record(op reconcile.Op) error { return r.journal.Append(recordOp, op) }

func readReconcileJournal(entries []appendjournal.Entry) ([]reconcile.Op, error) {
	var ops []reconcile.Op
	for _, entry := range entries {
		if entry.Kind != recordOp {
			return nil, fmt.Errorf("%w: reconcile journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		var op reconcile.Op
		if err := strictDecode(entry.Body, &op); err != nil {
			return nil, fmt.Errorf("%w: reconcile journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func (s *Server) reconcileSettings() (reconcile.Settings, bool) {
	p := s.chargeProducer
	if p == nil {
		return reconcile.Settings{}, false
	}
	return reconcile.Settings{Limits: s.cfg.Access.reconcileLimits(), Profile: p.profileSpec}, true
}

func (s *Server) openReconcileJournal() (bool, error) {
	settings, ok := s.reconcileSettings()
	if !ok {
		return false, nil
	}
	s.reconcileMemo = &documentMemo{}
	registry, err := reconcile.NewRegistry(settings.Limits, settings.Rounding, s.chargeProducer.sourceProfile, s.clock, reconcile.LinkedDocumentRunsOnly())
	if err == nil {
		err = registry.UseDocuments(reconcileDocuments{s: s, memo: s.reconcileMemo})
	}
	if err == nil {
		err = registry.UseCounted(reconcileCounted{p: s.chargeProducer}, s.cfg.Access.ReconcileSyncRows)
	}
	if err == nil {
		err = registry.UseEvidence(reconcileEvidence{p: s.chargeProducer})
	}
	if err == nil {
		err = registry.UseSealedBundles(reconcileSealed{s: s})
	}
	if err != nil {
		return false, fmt.Errorf("%w: reconcile journal: %w", ErrConfig, err)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, reconcileJournalDir), Name: reconcileJournalName,
		MaxBytes: int64(s.cfg.Access.ReconcileJournalMiB) * mib})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: reconcile journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: reconcile journal: %w", ErrConfig, err)
	}
	ops, err := readReconcileJournal(entries)
	if err == nil {
		if restoreErr := registry.Restore(ops, reconcileRecorder{journal: journal}, settings, reconcile.DefaultProfile()); restoreErr != nil {
			err = fmt.Errorf("%w: reconcile journal: %w", ErrConfig, restoreErr)
		}
	}
	if err != nil {
		journal.Close()
		return false, err
	}
	s.reconcileJournal, s.reconciliation = journal, registry
	return false, nil
}

func (s *Server) releaseReconcileJournal() {
	if s.reconcileJournal != nil {
		s.reconcileJournal.Close()
		s.reconcileJournal = nil
	}
}
