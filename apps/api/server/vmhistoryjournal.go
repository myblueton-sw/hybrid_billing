package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/appendjournal"
	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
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

func (s *Server) seedVMHistory(now time.Time) error {
	if !s.demoSignIn() || s.cfg.AWSCostAccount != "" || s.cfg.ReplayPath != "" {
		return nil
	}
	r := s.vmHistory.registry
	sources, err := r.Sources(SampleWorkspace)
	if err != nil || len(sources) != 0 {
		return err
	}
	end := now.UTC().Truncate(24 * time.Hour)
	start := end.AddDate(0, -4, 0)
	w := vmhistory.Window{ID: "demo-inventory", Collection: "demo-collection", Artifact: "demo-measurements"}
	add := func(f vmhistory.Fact) { f.Record = len(w.Facts) + 1; w.Facts = append(w.Facts, f) }
	for i, id := range []string{"host-east", "host-west", "vm-checkout", "vm-analytics", "vm-orders", "vm-gateway"} {
		kind := vmhistory.VM
		cpu, ram, disk, owner := "4", "16", "128", "retail"
		if i < 2 {
			kind = vmhistory.Host
			cpu, ram, disk, owner = "32", "128", "2048", ""
		} else if i%2 == 1 {
			cpu, ram, owner = "8", "32", "platform"
		}
		add(vmhistory.Fact{Asset: &vmhistory.Asset{ID: id, Kind: kind, Created: start, Revision: 1}})
		add(vmhistory.Fact{Span: &vmhistory.Span{ID: id + "-size", Asset: id, From: start, To: end, CPUs: cpu, Memory: vmhistory.Size{Value: ram, Unit: "GiB"}, Disk: vmhistory.Size{Value: disk, Unit: "GiB"}, Organization: owner, Basis: vmhistory.BasisEvent}})
		if i < 2 {
			counter := id + "-energy"
			add(vmhistory.Fact{Counter: &vmhistory.Counter{ID: counter, Asset: id, Unit: "J", MaxGap: min(900, s.cfg.Access.vmHistoryLimits().MaxGap), Quantity: vmhistory.QuantityEnergy, Kind: vmhistory.KindInterval, Role: vmhistory.RolePrimary, Interval: 300}})
			series := vmhistory.Series{Counter: counter}
			for j := 0; j < 12; j++ {
				series.Samples = append(series.Samples, vmhistory.Sample{At: end.Add(time.Duration(j-11) * 5 * time.Minute).Unix(), Value: fmt.Sprint(66000 + i*6000 + j*300), Generation: 1, Revision: 1, Record: 100 + i*12 + j})
			}
			w.Facts = append(w.Facts, vmhistory.Fact{Series: &series})
			continue
		}
		host := "host-east"
		if i%2 == 1 {
			host = "host-west"
		}
		from := start
		if i == 2 {
			from = end.AddDate(0, -1, 0)
			add(vmhistory.Fact{Placement: &vmhistory.Placement{ID: id + "-previous", VM: id, Host: "host-west", From: start, To: from, Basis: vmhistory.BasisEvent}})
		}
		add(vmhistory.Fact{Placement: &vmhistory.Placement{ID: id + "-placement", VM: id, Host: host, From: from, To: end, Basis: vmhistory.BasisEvent}})
	}
	_, err = r.ApplyWindow(SampleWorkspace, connectors.VCenterSimulatorProvider+":demo", w)
	return err
}
