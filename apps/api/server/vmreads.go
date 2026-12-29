package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/vmhistory"
)

const (
	vmReadPage        = 100
	vmAttributionDays = 31
	vmRiskLags        = 6
	vmZeroTime        = "0001-01-01T00:00:00Z"
)

var vmSnakeNames = map[string]string{"CPUs": "cpus"}

func vmSnake(name string) string {
	if fixed, ok := vmSnakeNames[name]; ok {
		return fixed
	}
	runes := []rune(name)
	out := make([]rune, 0, len(runes)+4)
	for index, c := range runes {
		if unicode.IsUpper(c) {
			if index > 0 && (unicode.IsLower(runes[index-1]) || unicode.IsDigit(runes[index-1]) || unicode.IsUpper(runes[index-1]) && index+1 < len(runes) && unicode.IsLower(runes[index+1])) {
				out = append(out, '_')
			}
			c = unicode.ToLower(c)
		}
		out = append(out, c)
	}
	return string(out)
}

func vmShaped(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for name, inner := range typed {
			if inner == nil {
				continue
			}
			out[vmSnake(name)] = vmShaped(inner)
		}
		return out
	case []any:
		out := make([]any, 0, len(typed))
		for _, inner := range typed {
			out = append(out, vmShaped(inner))
		}
		return out
	case string:
		if typed == vmZeroTime {
			return ""
		}
	}
	return value
}

func vmBody(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var decoded any
	if json.Unmarshal(raw, &decoded) != nil {
		return nil
	}
	return vmShaped(decoded)
}

func vmList[T any](items []T) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		out = append(out, vmBody(item))
	}
	return out
}

func (s *Server) vmReader(w http.ResponseWriter, r *http.Request, installation bool, params ...string) (string, *vmhistory.Registry, bool) {
	workspace, registry, _, ok := s.vmReaderHeld(w, r, installation, params...)
	return workspace, registry, ok
}

func (s *Server) vmReaderHeld(w http.ResponseWriter, r *http.Request, installation bool, params ...string) (string, *vmhistory.Registry, map[string]bool, bool) {
	request := r.Header.Get("X-Request-Id")
	found, ok := s.lookup(r)
	if !ok {
		failCode(w, commands.Unauthenticated, request)
		return "", nil, nil, false
	}
	if !sameToken(r.Header.Get(csrfHeader), found.csrf) {
		fail(w, http.StatusForbidden, CodeCSRF, request)
		return "", nil, nil, false
	}
	answer, code := s.access(found)
	if code != "" {
		failCode(w, code, request)
		return "", nil, nil, false
	}
	for name := range r.URL.Query() {
		known := false
		for _, param := range params {
			known = known || param == name
		}
		if !known {
			failCode(w, commands.InvalidRequest, request)
			return "", nil, nil, false
		}
	}
	workspace, allowed, unavailable, held := answer.Workspace(), false, false, map[string]bool{}
	for _, right := range gate.VMHistoryRights() {
		decision := s.gate.Decide(gate.Answer(answer), ConsoleClient, gate.Request{Action: right, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: workspace}})
		allowed, held[string(right)] = allowed || decision.Allowed, decision.Allowed
		unavailable = unavailable || decision.Code == gate.AuthorityUnavailable
	}
	switch {
	case !allowed && unavailable:
		failCode(w, commands.AuthorityUnavailable, request)
		return "", nil, nil, false
	case !allowed, installation && workspace != s.bootWorkspace:
		failCode(w, commands.PermissionDenied, request)
		return "", nil, nil, false
	}
	registry := s.vmRegistry()
	if registry == nil {
		failCode(w, commands.DependencyUnavailable, request)
		return "", nil, nil, false
	}
	return workspace, registry, held, true
}

func vmReadFailure(w http.ResponseWriter, err error, request string) {
	switch {
	case errors.Is(err, vmhistory.ErrNotFound):
		failCode(w, commands.UnsupportedCommand, request)
	case errors.Is(err, vmhistory.ErrInvalid), errors.Is(err, vmhistory.ErrLimit):
		failCode(w, commands.InvalidRequest, request)
	case errors.Is(err, vmhistory.ErrRejected):
		failModule(w, commands.InvalidStage, http.StatusUnprocessableEntity, false, commands.NextCorrect, request)
	default:
		failCode(w, commands.DependencyUnavailable, request)
	}
}

func (s *Server) vmLimit(r *http.Request) (int, bool) {
	most := min(vmReadPage, s.cfg.Access.VMPage)
	text := r.URL.Query().Get("limit")
	if text == "" {
		return most, true
	}
	limit, err := strconv.Atoi(text)
	return limit, err == nil && limit >= 1 && limit <= most
}

func vmAfterTime(r *http.Request, name string) (time.Time, bool) {
	text := r.URL.Query().Get(name)
	if text == "" {
		return time.Time{}, true
	}
	at, err := time.Parse(time.RFC3339, text)
	return at, err == nil
}

func vmSlice[T any](items []T, after, limit int) []T {
	head := min(after, len(items))
	return items[head:min(head+limit, len(items))]
}

func restrictVMApproval(held map[string]bool, workspace, bootWorkspace string) {
	held[string(gate.ApproveVMHistoryChanges)] = held[string(gate.ApproveVMHistoryChanges)] && workspace == bootWorkspace
}

func (s *Server) readVMSources(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, held, ok := s.vmReaderHeld(w, r, false)
	if !ok {
		return
	}
	sources, err := registry.Sources(workspace)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	restrictVMApproval(held, workspace, s.bootWorkspace)
	zone, next, err := s.vmBillingZone(registry, workspace)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"sources": vmSourceRows(sources), "billing_zone": zone, "billing_zone_next": next, "rights": held, "server_revision": s.Revision()})
}

func (s *Server) readVMAssets(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "after", "limit")
	if !ok {
		return
	}
	limit, ok := s.vmLimit(r)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	page, err := registry.Assets(workspace, r.PathValue("source"), r.URL.Query().Get("after"), limit)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"assets": vmList(page.Items), "more": page.More, "sequence": page.Sequence, "limit": limit, "server_revision": s.Revision()})
}

func (s *Server) readVMAsset(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "limit", "spans_after", "placements_after", "counters_after")
	if !ok {
		return
	}
	limit, limited := s.vmLimit(r)
	spansAfter, spansOK := vmAfterTime(r, "spans_after")
	placementsAfter, placementsOK := vmAfterTime(r, "placements_after")
	if !limited || !spansOK || !placementsOK {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	source, id := r.PathValue("source"), r.PathValue("id")
	asset, err := registry.Asset(workspace, source, id)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	spans, err := registry.Spans(workspace, source, id, spansAfter, limit)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	placements, err := registry.Placements(workspace, source, id, placementsAfter, limit)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	counters, err := registry.Counters(workspace, source, id, r.URL.Query().Get("counters_after"), limit)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"asset": vmBody(asset), "limit": limit, "sequence": spans.Sequence, "change": spans.Change,
		"spans": map[string]any{"items": vmList(spans.Items), "more": spans.More}, "placements": map[string]any{"items": vmList(placements.Items), "more": placements.More},
		"counters": map[string]any{"items": vmList(counters.Items), "more": counters.More}, "server_revision": s.Revision()})
}

func (s *Server) readVMUsage(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "from", "to")
	if !ok {
		return
	}
	from, fromErr := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
	to, toErr := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
	if fromErr != nil || toErr != nil {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	result, err := registry.Usage(workspace, r.PathValue("source"), r.PathValue("id"), from, to)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"result": vmBody(result), "server_revision": s.Revision()})
}

func (s *Server) readVMAggregates(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "after", "limit")
	if !ok {
		return
	}
	after, limit, ok := readPage(r, min(vmReadPage, s.cfg.Access.VMPage))
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	views, err := registry.Aggregates(workspace, r.PathValue("source"), r.PathValue("id"))
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"aggregates": vmList(vmSlice(views, after, limit)), "total": len(views), "after": after, "limit": limit,
		"server_revision": s.Revision()})
}

func (s *Server) readVMAttribution(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false, "from", "to")
	if !ok {
		return
	}
	first, last := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	head, headErr := time.Parse(time.DateOnly, first)
	tail, tailErr := time.Parse(time.DateOnly, last)
	if headErr != nil || tailErr != nil || tail.Before(head) || tail.Sub(head) >= vmAttributionDays*24*time.Hour {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	days, err := registry.Attributions(workspace, r.PathValue("source"), r.PathValue("id"), first, last)
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"days": vmAttributionRows(days), "server_revision": s.Revision()})
}

func (s *Server) readVMCheckpoints(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, false)
	if !ok {
		return
	}
	source := r.PathValue("source")
	active, err := registry.ActiveProfile()
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	_, missing := registry.Assets(workspace, source, "", 1)
	now, retention := s.clock().UTC(), sampleRetention(active.Profile)
	streams := []any{}
	seen := missing == nil
	for _, stream := range profileStreams(active.Profile) {
		body := map[string]any{"stream": string(stream)}
		expired, err := registry.ExpiredWindows(workspace, source, stream)
		if err != nil {
			vmReadFailure(w, err, request)
			return
		}
		body["expired"] = len(expired)
		body["expired_latest"] = vmList(expired[max(0, len(expired)-vmReadPage):])
		held, err := registry.CheckpointOf(workspace, source, stream)
		if err == nil {
			seen = true
			body["checkpoint"] = vmBody(held)
			if stream == vmhistory.StreamSamples && retention > 0 {
				horizon := now.Add(-retention).Add(vmRiskLags * vmWindowLag)
				windows := int64(0)
				if horizon.After(held.To) {
					windows = int64((horizon.Sub(held.To) + vmQueryWindow - 1) / vmQueryWindow)
				}
				body["at_risk"] = map[string]any{"windows": windows, "from": held.To.Format(time.RFC3339), "until": horizon.Format(time.RFC3339)}
			}
		}
		streams = append(streams, body)
	}
	if !seen {
		failCode(w, commands.UnsupportedCommand, request)
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"source": source, "streams": streams, "retention_seconds": int64(retention / time.Second),
		"window_lag_seconds": int64(vmWindowLag / time.Second), "server_time": now.Format(time.RFC3339), "server_revision": s.Revision()})
}

func (s *Server) readVMUses(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, _, ok := s.vmReader(w, r, false, "after", "limit")
	if !ok {
		return
	}
	if s.energyUse == nil || s.energyUse.ledger.Failed() {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	after, limit, ok := readPage(r, min(vmReadPage, s.cfg.Access.VMPage))
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	uses, err := s.energyUse.ledger.Uses(workspace)
	if err != nil {
		failCode(w, commands.DependencyUnavailable, request)
		return
	}
	unreconciled := s.vmEnergyReconcileCached(workspace)
	writeJSON(w, http.StatusOK, request, map[string]any{"uses": vmList(vmSlice(uses, after, limit)), "total": len(uses), "after": after, "limit": limit,
		"unreconciled": vmList(vmSlice(unreconciled, 0, vmReadPage)), "unreconciled_total": len(unreconciled), "server_revision": s.Revision()})
}

func vmStatementBody(view vmhistory.StatementView, hosts map[string]bool) map[string]any {
	shown := vmhistory.Statement{Organization: view.Statement.Organization, From: view.Statement.From, To: view.Statement.To, Microjoules: view.Statement.Microjoules,
		Citations: view.Statement.Citations}
	withheld := 0
	for _, excluded := range view.Statement.Excluded {
		if hosts[excluded.Host] {
			shown.Excluded = append(shown.Excluded, excluded)
			continue
		}
		withheld++
	}
	body := vmBody(vmhistory.StatementView{ID: view.ID, Source: view.Source, Statement: shown, Actor: view.Actor, Sealed: view.Sealed}).(map[string]any)
	body["exclusions_withheld"] = withheld
	if withheld == 0 {
		body["digest"] = vmDigest(view.Statement)
	}
	if quantity, remainder, formed := vmKilowattHours(view.Statement.Microjoules); formed {
		body["line"] = map[string]any{"sku": vmEnergySKU, "class": "other", "quantity": quantity, "unit": "kWh", "remainder_microjoules": remainder}
	}
	return body
}

func (s *Server) readVMStatements(w http.ResponseWriter, r *http.Request) {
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
	source, organization := r.PathValue("source"), r.URL.Query().Get("organization")
	if organization == "" && workspace != s.bootWorkspace {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	views, err := registry.Statements(workspace, source)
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
		hosts, err := registry.StatementHosts(workspace, source, view.ID)
		if err != nil {
			vmReadFailure(w, err, request)
			return
		}
		rows = append(rows, vmStatementBody(view, hosts))
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"statements": rows, "total": len(listed), "after": after, "limit": limit, "server_revision": s.Revision()})
}

func (s *Server) readVMProfile(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	workspace, registry, ok := s.vmReader(w, r, true)
	if !ok {
		return
	}
	active, err := registry.ActiveProfile()
	if err != nil {
		vmReadFailure(w, err, request)
		return
	}
	body := map[string]any{"active": vmBody(active), "active_digest": vmDigest(active.Profile), "zones": []any{}, "server_revision": s.Revision()}
	if pending, err := registry.PendingProfile(); err == nil {
		body["pending"], body["pending_digest"] = vmBody(pending), vmDigest(pending.Profile)
	}
	if zones, err := registry.Zones(workspace); err == nil {
		rows := []any{}
		for _, zone := range zones {
			row := vmBody(zone).(map[string]any)
			row["digest"] = vmDigest(zone.Change)
			rows = append(rows, row)
		}
		body["zones"] = rows
	}
	writeJSON(w, http.StatusOK, request, body)
}

func (s *Server) readVMCapacity(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	if _, _, ok := s.vmReader(w, r, true); !ok {
		return
	}
	writeJSON(w, http.StatusOK, request, map[string]any{"capacity": s.vmHistoryCapacityRead(), "server_revision": s.Revision()})
}
