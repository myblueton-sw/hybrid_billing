package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	energyUseJournalDir    = "energyuse"
	energyUseJournalName   = "journal"
	energyUseJournalMiB    = 256
	energyUsesPerWorkspace = 100000
)

type energyUseBook struct {
	journal *appendjournal.Journal
	ledger  *energyuse.Ledger
}

type energyUseRecorder struct {
	journal *appendjournal.Journal
}

func (r energyUseRecorder) Record(op energyuse.Op) error { return r.journal.Append(recordOp, op) }

func (r energyUseRecorder) Size() int64 { return r.journal.Size() }

type vmHostScopes struct {
	registry *vmhistory.Registry
}

func (v vmHostScopes) HawkEye(workspaceID, source, host string, from, to time.Time) energyuse.Coverage {
	if scoped, err := v.registry.HostScoped(workspaceID, source, host, from, to); err == nil && scoped {
		return energyuse.None
	}
	return energyuse.Unavailable
}

func readEnergyUseJournal(entries []appendjournal.Entry) ([]energyuse.Op, error) {
	ops := make([]energyuse.Op, 0, len(entries))
	for _, entry := range entries {
		if entry.Kind != recordOp {
			return nil, fmt.Errorf("%w: energy use journal record %d: an unknown record kind", ErrConfig, entry.Seq)
		}
		var op energyuse.Op
		if err := strictDecode(entry.Body, &op); err != nil {
			return nil, fmt.Errorf("%w: energy use journal record %d: %v", ErrConfig, entry.Seq, err)
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func (s AccessSettings) energyUseSettings() energyuse.Settings {
	return energyuse.Settings{Limits: energyuse.Limits{Workspaces: s.VMWorkspaces, Uses: energyUsesPerWorkspace}, JournalBytes: energyUseJournalMiB * mib}
}

func (s *Server) openEnergyUseJournal() (bool, error) {
	if s.vmHistory == nil {
		return false, fmt.Errorf("%w: energy use journal: the vm history journal is not open", ErrConfig)
	}
	settings := s.cfg.Access.energyUseSettings()
	ledger, err := energyuse.NewLedger(s.clock)
	if err != nil {
		return false, fmt.Errorf("%w: energy use journal: %w", ErrConfig, err)
	}
	journal, entries, err := appendjournal.Open(appendjournal.Options{Dir: filepath.Join(s.cfg.Data, energyUseJournalDir), Name: energyUseJournalName, MaxBytes: settings.JournalBytes})
	if errors.Is(err, appendjournal.ErrLocked) {
		return false, fmt.Errorf("%w: energy use journal: %w", ErrStart, err)
	}
	if err != nil {
		return false, fmt.Errorf("%w: energy use journal: %w", ErrConfig, err)
	}
	ops, err := readEnergyUseJournal(entries)
	if err == nil {
		if restoreErr := ledger.Restore(ops, energyUseRecorder{journal: journal}, settings); restoreErr != nil {
			err = fmt.Errorf("%w: energy use journal: %w", ErrConfig, restoreErr)
		}
	}
	if err != nil {
		journal.Close()
		return false, err
	}
	ledger.Wire(energyuse.Ports{HawkEye: vmHostScopes{registry: s.vmHistory.registry}})
	s.energyUse = &energyUseBook{journal: journal, ledger: ledger}
	for _, item := range s.vmEnergyReconcile() {
		s.log.Warn("vm_energy_unreconciled", "workspace", item.Workspace, "source", item.Source, "record", item.Record, "use", item.Use, "standing", item.Standing)
	}
	return false, nil
}

func (s *Server) releaseEnergyUseJournal() {
	if s.energyUse != nil {
		s.energyUse.journal.Close()
		s.energyUse = nil
	}
}
