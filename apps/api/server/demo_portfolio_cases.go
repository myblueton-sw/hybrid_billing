package server

import (
	"bytes"
	"encoding/json"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
	"github.com/myblueton-sw/hybrid_billing/modules/identity"
	"io"
	"net/http"
	"slices"
)

func (s *Server) sampleWriteAllowed(a identity.Answer) bool {
	return s.gate.Decide(a, ConsoleClient, gate.Request{Action: gate.OperateClosing, Kind: gate.InstallationKind, Resource: gate.Resource{WorkspaceID: a.Workspace()}}).Allowed
}
func (s *Server) samplePortfolioCases(w http.ResponseWriter, r *http.Request) {
	req := r.Header.Get("X-Request-Id")
	deny := func() { fail(w, 404, "not_found", req) }
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.RawQuery != "" || r.Header.Get(clientHeader) != ConsoleClient || r.Method != "GET" && r.Method != "POST" {
		deny()
		return
	}
	var c portalCaseCommand
	if r.Method == "POST" && decodeCaseCommand(w, r, &c) != nil {
		deny()
		return
	}
	m := s.simulation
	m.mu.Lock()
	defer m.mu.Unlock()
	s.domain.RLock()
	defer s.domain.RUnlock()
	active, a, ok := s.self(w, r)
	if !ok {
		return
	}
	if s.portfolioMember(active, a, SampleMember) {
		s.memberCases(w, r, active, a, c)
		return
	}
	if r.Method == "POST" && (c.Reply != "reviewed" && c.Reply != "correction_review" || c.Topic != "" || c.Kind != "") {
		deny()
		return
	}
	if !active.directDemo || a.Workspace() != SampleWorkspace || a.Role() != identity.Administrator || a.User() != SampleAdmin || s.held() || s.closingReadAllowed(a) != "" {
		deny()
		return
	}
	if r.URL.Path == "/api/v1/portal/cases/access" {
		if r.Method != "GET" {
			deny()
			return
		}
		writeJSON(w, 200, req, map[string]bool{"operator": true})
		return
	}
	l, e := m.ledger(active, s.clock())
	if e != nil {
		fail(w, 503, "unavailable", req)
		return
	}
	can := s.sampleWriteAllowed(a)
	if r.Method == "POST" {
		current, grant, valid := s.self(w, r)
		if !valid {
			return
		}
		if !can || current.verifier != active.verifier || grant.User() != a.User() || s.closingReadAllowed(grant) != "" || !s.sampleWriteAllowed(grant) || r.Header.Get("If-Match") != l.version() {
			deny()
			return
		}
		next := l.state
		next.Cases = slices.Clone(next.Cases)
		i := slices.IndexFunc(next.Cases, func(x portalCaseRow) bool { return x.Document == c.Document && x.ID == c.ID && x.Reply == "" })
		if i < 0 || c.Reply == "correction_review" && next.Cases[i].Kind != "dispute" {
			deny()
			return
		}
		next.Cases[i].Reply = c.Reply
		if !l.validInput() {
			fail(w, 409, "state_changed", req)
			return
		}
		if l.commit(next) != nil {
			fail(w, 503, "unavailable", req)
			return
		}
	}
	ttl := int64(60000)
	if !active.idleUntil.IsZero() {
		ttl = min(ttl, active.idleUntil.Sub(s.clock()).Milliseconds())
	}
	if ttl <= 0 {
		deny()
		return
	}
	writeJSON(w, 200, req, map[string]any{"operator": true, "canAnswer": can, "rows": l.state.Cases, "version": l.version(), "tenant": l.state.Tenant, "expires_ms": ttl})
}
func decodeCaseCommand(w http.ResponseWriter, r *http.Request, c *portalCaseCommand) error {
	data, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	if e != nil || !json.Valid(data) || !uniqueJSONKeys(json.NewDecoder(bytes.NewReader(data)), 0) {
		return errSimulation
	}
	return strictDecode(data, c)
}
