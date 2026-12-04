package server

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmHistoryJournalDir  = "vmhistory"
	vmHistoryJournalName = "journal"
)

type vmHistoryBook struct {
	journal  *appendjournal.Journal
	registry *vmhistory.Registry
}

type vmHistoryRecorder struct {
	journal *appendjournal.Journal
}

func (r vmHistoryRecorder) Record(op vmhistory.Op) error { return r.journal.Append(recordOp, op) }

func (r vmHistoryRecorder) Size() int64 { return r.journal.Size() }

func readVMHistoryJournal(entries []appendjournal.Entry) ([]vmhistory.Op, error) {
	ops := make([]vmhistory.Op, 0, len(entries))
	for _, entry := range entries {
		if entry.Kind != recordOp {
			return nil, fmt.Errorf("%w: vm history journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		var op vmhistory.Op
		if err := strictDecode(entry.Body, &op); err != nil {
			return nil, fmt.Errorf("%w: vm history journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func (s AccessSettings) vmHistoryJournalSettings() vmhistory.Settings {
	return vmhistory.Settings{Limits: s.vmHistoryLimits(), JournalBytes: int64(s.VMHistoryJournalMiB) * mib, WorkspaceBytes: int64(s.VMWorkspaceJournalMiB) * mib}
}

func (s *Server) openVMHistoryJournal() (bool, error) {
	if vmhistory.RecordBound+vmhistory.RecordFrame > appendjournal.MaxLine {
		return false, fmt.Errorf("%w: vm history journal: a record may pass the journal line", ErrConfig)
	}
	settings := s.cfg.Access.vmHistoryJournalSettings()
	registry, err := vmhistory.NewRegistry(settings.Limits, s.clock)
	if err != nil {
		return false, fmt.Errorf("%w: vm history journal: %w", ErrConfig, err)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, vmHistoryJournalDir), Name: vmHistoryJournalName, MaxBytes: settings.JournalBytes})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: vm history journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: vm history journal: %w", ErrConfig, err)
	}
	ops, err := readVMHistoryJournal(entries)
	if err == nil {
		if restoreErr := registry.Restore(ops, vmHistoryRecorder{journal: journal}, settings, vmhistory.DefaultProfile()); restoreErr != nil {
			err = fmt.Errorf("%w: vm history journal: %w", ErrConfig, restoreErr)
		}
	}
	if err != nil {
		journal.Close()
		return false, err
	}
	registry.Wire(vmhistory.Ports{Collections: vmCollections{registry: s.connectors}})
	s.vmHistory = &vmHistoryBook{journal: journal, registry: registry}
	return false, nil
}

func (s *Server) releaseVMHistoryJournal() {
	if s.vmHistory != nil {
		s.vmHistory.journal.Close()
		s.vmHistory = nil
	}
}

func (s *Server) vmHistoryCapacityRead() VMHistoryCapacity {
	book := s.vmHistory
	if book == nil {
		return s.cfg.Access.vmHistoryCapacity(0, nil)
	}
	var held []vmhistory.Held
	for _, workspace := range book.registry.Workspaces() {
		if count, err := book.registry.Held(workspace); err == nil {
			held = append(held, count)
		}
	}
	out := s.cfg.Access.vmHistoryCapacity(book.registry.Admitted(), held)
	out.JournalBytes, out.JournalMeasured = book.journal.Size(), true
	if s.energyUse == nil {
		return out
	}
	ledger := s.energyUse.ledger
	out.EnergyUse.JournalBytes, out.EnergyUse.JournalMeasured = s.energyUse.journal.Size(), true
	for _, workspace := range ledger.Workspaces() {
		uses, _ := ledger.Uses(workspace)
		for _, use := range uses {
			if use.State == energyuse.Active {
				out.EnergyUse.ActiveUses++
			} else {
				out.EnergyUse.ReleasedUses++
			}
		}
	}
	return out
}
