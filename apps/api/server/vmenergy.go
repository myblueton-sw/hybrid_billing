package server

import (
	"errors"
	"slices"
	"sort"

	"github.com/myblueton-sw/hybrid_billing/modules/energyuse"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmUsePending = "use_pending"
	vmUseStale   = "energy_stale"
)

type VMEnergyItem struct {
	Workspace string
	Source    string
	Record    string `json:",omitempty"`
	Use       string `json:",omitempty"`
	Standing  string
}

func vmConsumer(record string) energyuse.Consumer {
	return energyuse.Consumer{Kind: energyuse.KindVMAttribution, ID: record}
}

func (s *Server) vmEnergyTake(workspace, source, record string, stated vmhistory.Attribution, actor string) (energyuse.UseView, error) {
	s.domain.Lock()
	defer s.domain.Unlock()
	return s.vmEnergyTakeHeld(workspace, source, record, stated, actor)
}

func (s *Server) vmEnergyTakeHeld(workspace, source, record string, stated vmhistory.Attribution, actor string) (energyuse.UseView, error) {
	if s.vmHistory == nil || s.energyUse == nil {
		return energyuse.UseView{}, vmhistory.ErrUnavailable
	}
	view, err := s.vmHistory.registry.UsableRecord(workspace, source, record, stated)
	if err != nil {
		return energyuse.UseView{}, err
	}
	use := energyuse.Use{Source: source, Host: view.Attribution.Host, From: view.Attribution.From, To: view.Attribution.To, Microjoules: view.Attribution.Energy, Consumer: vmConsumer(record)}
	return s.energyUse.ledger.Take(workspace, use, actor)
}

type vmRecorded struct {
	view  vmhistory.AttributionView
	use   energyuse.UseView
	taken error
}

func (s *Server) vmRecordAttribution(workspace, source, id, host, day, actor string) (vmhistory.AttributionView, error) {
	s.domain.Lock()
	defer s.domain.Unlock()
	got, err := s.vmRecordAttributionHeld(workspace, source, id, host, day, actor)
	if err == nil {
		err = got.taken
	}
	return got.view, err
}

func (s *Server) vmRecordAttributionHeld(workspace, source, id, host, day, actor string) (vmRecorded, error) {
	if s.vmHistory == nil || s.energyUse == nil {
		return vmRecorded{}, vmhistory.ErrUnavailable
	}
	view, err := s.vmHistory.registry.RecordAttribution(workspace, source, id, host, day, actor)
	if err != nil || !view.Attribution.UseExpected {
		return vmRecorded{view: view}, err
	}
	use, taken := s.vmEnergyTakeHeld(workspace, source, view.ID, view.Attribution, actor)
	return vmRecorded{view: view, use: use, taken: taken}, nil
}

func (s *Server) vmEnergyRelease(workspace, id, actor string, entitled func(actor string) bool) (energyuse.UseView, error) {
	s.domain.Lock()
	defer s.domain.Unlock()
	return s.vmEnergyReleaseHeld(workspace, id, actor, entitled)
}

func (s *Server) vmEnergyReleaseHeld(workspace, id, actor string, entitled func(actor string) bool) (energyuse.UseView, error) {
	if s.vmHistory == nil || s.energyUse == nil {
		return energyuse.UseView{}, vmhistory.ErrUnavailable
	}
	if entitled == nil || !entitled(actor) {
		return energyuse.UseView{}, energyuse.ErrRejected
	}
	held, err := s.energyUse.ledger.UseOf(workspace, id)
	if err != nil {
		return energyuse.UseView{}, err
	}
	if held.Use.Consumer.Kind == energyuse.KindVMAttribution {
		cited, err := s.vmHistory.registry.Cited(workspace, held.Use.Source, held.Use.Consumer.ID)
		switch {
		case err != nil && !errors.Is(err, vmhistory.ErrNotFound):
			return energyuse.UseView{}, err
		case cited:
			return energyuse.UseView{}, vmhistory.ErrStatementSealed
		}
	}
	return s.energyUse.ledger.Release(workspace, id, actor)
}

func vmUseMatches(use energyuse.Use, record vmhistory.RecordRef) bool {
	a := record.Attribution
	return record.State == vmhistory.AttributionRecorded && a.UseExpected && use.Host == a.Host && use.From.Equal(a.From) && use.To.Equal(a.To) && use.Microjoules == a.Energy
}

func (s *Server) vmEnergyWorkspaces() []string {
	seen := map[string]bool{}
	for _, workspace := range append(s.vmHistory.registry.Workspaces(), s.energyUse.ledger.Workspaces()...) {
		seen[workspace] = true
	}
	out := make([]string, 0, len(seen))
	for workspace := range seen {
		out = append(out, workspace)
	}
	sort.Strings(out)
	return out
}

func (s *Server) vmEnergyReconcile() []VMEnergyItem {
	if s.vmHistory == nil || s.energyUse == nil {
		return nil
	}
	var out []VMEnergyItem
	for _, workspace := range s.vmEnergyWorkspaces() {
		out = append(out, s.vmEnergyReconcileIn(workspace)...)
	}
	return out
}

type vmReconcileKey struct {
	records int
	uses    int
	charged bool
}

type vmReconciled struct {
	key   vmReconcileKey
	items []VMEnergyItem
}

func (s *Server) vmReconcileKey(workspace string) (vmReconcileKey, bool) {
	key := vmReconcileKey{records: s.vmHistory.registry.RecordMark(workspace), uses: s.energyUse.ledger.Mark(workspace), charged: s.vmHistory.registry.EnergyCharged()}
	return key, key.records >= 0 && key.uses >= 0
}

func (s *Server) vmEnergyReconcileCached(workspace string) []VMEnergyItem {
	book := s.energyUse
	before, keyed := s.vmReconcileKey(workspace)
	book.mu.Lock()
	held, found := book.reconciled[workspace]
	book.mu.Unlock()
	if keyed && found && held.key == before {
		return slices.Clone(held.items)
	}
	items := s.vmEnergyReconcileIn(workspace)
	if after, still := s.vmReconcileKey(workspace); keyed && still && after == before {
		book.mu.Lock()
		if book.reconciled == nil {
			book.reconciled = map[string]vmReconciled{}
		}
		book.reconciled[workspace] = vmReconciled{key: before, items: slices.Clone(items)}
		book.mu.Unlock()
	}
	return items
}

func (s *Server) vmEnergyReconcileIn(workspace string) []VMEnergyItem {
	records, _ := s.vmHistory.registry.Records(workspace)
	uses, _ := s.energyUse.ledger.Uses(workspace)
	byRecord := map[[2]string]vmhistory.RecordRef{}
	for _, record := range records {
		byRecord[[2]string{record.Source, record.ID}] = record
	}
	active := map[[2]string]bool{}
	var out []VMEnergyItem
	for _, use := range uses {
		if use.State != energyuse.Active || use.Use.Consumer.Kind != energyuse.KindVMAttribution {
			continue
		}
		key := [2]string{use.Use.Source, use.Use.Consumer.ID}
		active[key] = true
		if record, found := byRecord[key]; !found || !vmUseMatches(use.Use, record) {
			out = append(out, VMEnergyItem{Workspace: workspace, Source: use.Use.Source, Record: use.Use.Consumer.ID, Use: use.ID, Standing: vmUseStale})
		}
	}
	charged := s.vmHistory.registry.EnergyCharged()
	for _, record := range records {
		if charged && record.State == vmhistory.AttributionRecorded && record.Attribution.UseExpected && !active[[2]string{record.Source, record.ID}] {
			out = append(out, VMEnergyItem{Workspace: workspace, Source: record.Source, Record: record.ID, Standing: vmUsePending})
		}
	}
	return out
}
