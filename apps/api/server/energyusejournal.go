package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/organizations"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	energyUseJournalDir  = "energyuse"
	energyUseJournalName = "journal"
)

var energyUseSettings = []AccessSetting{
	{"energy_uses", "energy-uses", "active energy uses per workspace", 100000, 1000, 1000000, func(s *AccessSettings) *int { return &s.EnergyUses }},
	{"energyuse_journal_mib", "energyuse-journal-mib", "MiB", 256, 1, 4096, func(s *AccessSettings) *int { return &s.EnergyUseJournalMiB }},
}

func EnergyUseSettingList() []AccessSetting {
	return append([]AccessSetting(nil), energyUseSettings...)
}

type energyUseBook struct {
	journal    *appendjournal.Journal
	ledger     *energyuse.Ledger
	mu         sync.Mutex
	reconciled map[string]vmReconciled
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

type vmHostUses struct {
	ledger *energyuse.Ledger
}

func (v vmHostUses) InUse(workspaceID, source, asset string, from, to time.Time) vmhistory.UseAnswer {
	held, err := v.ledger.InUse(workspaceID, source, asset, from, to)
	switch {
	case err != nil:
		return vmhistory.UseUnknown
	case held:
		return vmhistory.UseHeld
	}
	return vmhistory.UseFree
}

type vmOrganisations struct {
	orgs *organizations.Registry
}

func (v vmOrganisations) Known(workspaceID, organization string) vmhistory.OrgAnswer {
	if v.orgs == nil {
		return vmhistory.OrgUnavailable
	}
	_, _, err := v.orgs.Party(workspaceID, organization)
	switch {
	case err == nil:
		return vmhistory.OrgKnown
	case errors.Is(err, organizations.ErrNotFound):
		return vmhistory.OrgNotFound
	}
	return vmhistory.OrgUnavailable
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
	return energyuse.Settings{Limits: energyuse.Limits{Workspaces: s.VMWorkspaces, Uses: s.EnergyUses}, JournalBytes: int64(s.EnergyUseJournalMiB) * mib}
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
	s.vmHistory.registry.Wire(vmhistory.Ports{Collections: vmCollections{registry: s.connectors}, Uses: vmHostUses{ledger: ledger}, Organisations: vmOrganisations{orgs: s.orgs}})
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
