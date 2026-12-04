package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/rating"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmFamilyQuantity  = "quantity"
	vmDraftLineID     = "draft"
	vmQuantityDiskSKU = "vm.disk_gib_hour"
)

func (s *Server) vmQuantitySeal(ctx commands.Context) (map[string]string, error) {
	r := s.vmRegistry()
	f := ctx.Fields
	source := strings.TrimPrefix(ctx.Target, vmSourceTarget)
	from, err := vmInstant(f, "from")
	if err != nil {
		return nil, err
	}
	to, err := vmInstant(f, "to")
	if err != nil {
		return nil, err
	}
	draft, err := r.DraftQuantityStatement(ctx.Workspace, source, f["organization"], from, to)
	if err != nil {
		return nil, mapVMHistory(err)
	}
	if vmDigest(draft) != f["digest"] {
		return nil, refuse(commands.EvidenceStale)
	}
	view, err := r.SealQuantityStatement(ctx.Workspace, source, f["statement"], draft, ctx.User)
	if err != nil {
		return nil, mapVMHistory(err)
	}
	stated := view.Statement
	return map[string]string{"state": vmSealed, "statement": view.ID, "organization": stated.Organization, "cpu_seconds": stated.CPUSeconds,
		"memory_byte_seconds": stated.MemoryByteSeconds, "disk_byte_seconds": stated.DiskByteSeconds, "citations": strconv.Itoa(len(stated.Citations)),
		"exclusions": strconv.Itoa(len(stated.Excluded)), "digest": vmDigest(stated)}, nil
}

func vmQuantityLines(view vmhistory.QuantityStatementView, currency string) ([]VMStatementLine, error) {
	lines, err := vmhistory.QuantityLines(view.ID, view.Statement)
	if err != nil {
		return nil, err
	}
	out := make([]VMStatementLine, 0, len(lines))
	for _, line := range lines {
		if line.SKU == vmQuantityDiskSKU {
			continue
		}
		out = append(out, VMStatementLine{Line: rating.Line{ID: line.ID, Class: rating.Other, SKU: line.SKU, Quantity: line.Quantity, Currency: currency}, Remainder: line.Remainder})
	}
	return out, nil
}

func vmQuantityRows(id string, stated vmhistory.QuantityStatement) []any {
	named := id
	if named == "" {
		named = vmDraftLineID
	}
	lines, err := vmhistory.QuantityLines(named, stated)
	rows := []any{}
	if err != nil {
		return rows
	}
	for _, line := range lines {
		row := map[string]any{"sku": line.SKU, "class": string(rating.Other), "quantity": line.Quantity, "unit": line.Unit, "remainder": line.Remainder}
		if id != "" {
			row["id"] = line.ID
		}
		rows = append(rows, row)
	}
	return rows
}

func vmQuantityBody(view vmhistory.QuantityStatementView, superseded []bool) map[string]any {
	body := vmBody(view).(map[string]any)
	if statement, ok := body["statement"].(map[string]any); ok {
		citations, _ := statement["citations"].([]any)
		for index, each := range citations {
			if cited, ok := each.(map[string]any); ok && index < len(superseded) {
				cited["superseded"] = superseded[index]
			}
		}
	}
	body["lines"] = vmQuantityRows(view.ID, view.Statement)
	body["digest"] = vmDigest(view.Statement)
	return body
}

func (s *Server) vmOrganizationAsked(w http.ResponseWriter, r *http.Request, workspace string, required bool) (string, bool) {
	organization := r.URL.Query().Get("organization")
	if organization == "" && (required || workspace != s.bootWorkspace) {
		failCode(w, commands.InvalidRequest, r.Header.Get("X-Request-Id"))
		return "", false
	}
	return organization, true
}

func vmPeriodAsked(w http.ResponseWriter, r *http.Request) (time.Time, time.Time, bool) {
	from, fromErr := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, toErr := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if fromErr != nil || toErr != nil {
		failCode(w, commands.InvalidRequest, r.Header.Get("X-Request-Id"))
		return time.Time{}, time.Time{}, false
	}
	return from, to, true
}

func (s *Server) readVMQuantityStatements(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "organization", "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, min(vmReadPage, s.cfg.Access.VMPage))
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	organization, ok := s.vmOrganizationAsked(w, r, workspace, false)
	if !ok {
		return
	}
	source := r.PathValue("source")
	views, err := registry.QuantityStatements(workspace, source)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	listed := views[:0:0]
	for _, view := range views {
		if organization == "" || view.Statement.Organization == organization {
			listed = append(listed, view)
		}
	}
	rows := []any{}
	for _, view := range vmSlice(listed, after, limit) {
		marks, err := registry.QuantityStatementSuperseded(workspace, source, view.ID)
		if err != nil {
			vmReadFailure(w, err, request)
			return
		}
		rows = append(rows, vmQuantityBody(view, marks))
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"statements": rows, "total": len(listed), "after": after, "limit": limit, "server_revision": s.Revision()})
}

func (s *Server) readVMQuantityDraft(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "organization", "from", "to")
	if !ok {
		return
	}
	from, to, ok := vmPeriodAsked(w, r)
	if !ok {
		return
	}
	organization, ok := s.vmOrganizationAsked(w, r, workspace, true)
	if !ok {
		return
	}
	draft, err := registry.DraftQuantityStatement(workspace, r.PathValue("source"), organization, from, to)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"draft": vmBody(draft), "lines": vmQuantityRows("", draft), "digest": vmDigest(draft), "server_revision": s.Revision()})
}

func (s *Server) readVMEnergyDraft(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "organization", "from", "to")
	if !ok {
		return
	}
	from, to, ok := vmPeriodAsked(w, r)
	if !ok {
		return
	}
	organization, ok := s.vmOrganizationAsked(w, r, workspace, true)
	if !ok {
		return
	}
	if s.energyUse == nil || s.energyUse.ledger.Failed() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	source := r.PathValue("source")
	draft, err := registry.DraftStatement(workspace, source, organization, from, to, s.vmUseCheck(workspace, source))
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	body := map[string]any{"draft": vmBody(draft), "digest": vmDigest(draft), "server_revision": s.Revision()}
	if quantity, remainder, formed := vmKilowattHours(draft.Microjoules); formed {
		body["line"] = map[string]any{"sku": vmEnergySKU, "class": string(rating.Other), "quantity": quantity, "unit": "kWh", "remainder_microjoules": remainder}
	}
	writeJSON(w, http.StatusOK, request, body)
}
