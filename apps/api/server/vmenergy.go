package server

import (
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

func (s *Server) vmRecordAttribution(workspace, source, id, host, day, actor string) (vmhistory.AttributionView, error) {
	if s.vmHistory == nil || s.energyUse == nil {
		return vmhistory.AttributionView{}, vmhistory.ErrUnavailable
	}
	view, err := s.vmHistory.registry.RecordAttribution(workspace, source, id, host, day, actor)
	if err != nil || !view.Attribution.UseExpected {
		return view, err
	}
	_, err = s.vmEnergyTake(workspace, source, view.ID, view.Attribution, actor)
	return view, err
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
