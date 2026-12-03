package server

import (
	"encoding/json"
	"strings"
	"sync"

	"github.com/myblueton-sw/hybrid_billing/modules/connectors"
	"github.com/myblueton-sw/hybrid_billing/modules/intake"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmLineFrame            = 256
	vmIntakeWindowBytes    = 4096
	vmConnectorWindowBytes = 2048
)

type vmShareUse struct {
	mu         sync.Mutex
	intake     int64
	connectors int64
	intakeCap  int64
	connCap    int64
}

func (u *vmShareUse) limit(settings AccessSettings) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.intakeCap, u.connCap = settings.vmIntakeShare().ShareBytes, settings.vmConnectorShare().ShareBytes
}

func (u *vmShareUse) used() (int64, int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.intake, u.connectors
}

func (u *vmShareUse) room() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.intake+vmIntakeWindowBytes <= u.intakeCap && u.connectors+vmConnectorWindowBytes <= u.connCap
}

func (u *vmShareUse) add(intakeBytes, connectorBytes int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.intake += max(intakeBytes, 0)
	u.connectors += max(connectorBytes, 0)
}

func (u *vmShareUse) spent(lineage string) {
	size, _ := json.Marshal(journalSpend{Lineage: lineage})
	u.add(0, int64(len(size))+vmLineFrame)
}

func (u *vmShareUse) sizes(s *Server) [2]int64 {
	var out [2]int64
	if s.intakeJournal != nil {
		out[0] = s.intakeJournal.Size()
	}
	if s.connectorJournal != nil {
		out[1] = s.connectorJournal.Size()
	}
	return out
}

func (u *vmShareUse) measure(s *Server, before [2]int64) {
	after := u.sizes(s)
	u.add(after[0]-before[0], after[1]-before[1])
}

func encodedSize(value any) int64 {
	data, err := json.Marshal(value)
	if err != nil {
		return vmLineFrame
	}
	return int64(len(data)) + vmLineFrame
}

func vmIntakeUse(ops []intake.Op) int64 {
	windows := map[[2]string]bool{}
	total := int64(0)
	for _, op := range ops {
		key := [2]string{op.Workspace, op.ID}
		if op.Kind == intake.OpRegister && op.Spec != nil && op.Spec.Subject.Purpose == intake.PurposeVMHistory {
			windows[[2]string{op.Spec.Subject.WorkspaceID, op.Spec.ID}] = true
			total += encodedSize(op)
			continue
		}
		if windows[key] {
			total += encodedSize(op)
		}
	}
	return total
}

func vmConnectorUse(ops []connectors.Op, spends []string) int64 {
	collections := map[[2]string]bool{}
	total := int64(0)
	for _, op := range ops {
		if op.Kind == connectors.OpStart && op.Spec != nil && op.Spec.Operation == connectors.FetchVMHistory {
			collections[[2]string{op.Spec.WorkspaceID, op.Spec.ID}] = true
		}
		if collections[[2]string{op.Workspace, op.ID}] || op.Spec != nil && collections[[2]string{op.Spec.WorkspaceID, op.Spec.ID}] {
			total += encodedSize(op)
		}
	}
	marker := "|" + string(connectors.FetchVMHistory) + "|"
	for _, lineage := range spends {
		if strings.Contains(lineage, marker) {
			total += encodedSize(journalSpend{Lineage: lineage})
		}
	}
	return total
}

type vmCollections struct {
	registry *connectors.Registry
}

func (p vmCollections) Standing(workspaceID, collection string) vmhistory.Standing {
	view, err := p.registry.Collection(workspaceID, collection)
	switch {
	case err != nil:
		return vmhistory.Unavailable
	case view.Spec.Operation != connectors.FetchVMHistory:
		return vmhistory.NotCountable
	case view.State == connectors.Collecting || view.State == connectors.Interrupted:
		return vmhistory.Running
	}
	effective, err := p.registry.Effective(view.Subject)
	switch {
	case err != nil || effective.Collection == nil:
		return vmhistory.Unavailable
	case effective.Collection.Spec.ID == collection && effective.Countable:
		return vmhistory.Effective
	case effective.Collection.Spec.ID == collection:
		return vmhistory.NotCountable
	}
	return vmhistory.Superseded
}
