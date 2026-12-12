package server

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/myblueton-sw/hybrid_billing/modules/commands"
	"github.com/myblueton-sw/hybrid_billing/modules/gate"
)

const (
	auditDefaultLimit = 50
	auditMaxLimit     = 100
	auditScanBudget   = 5000
	auditWindow       = 256
	auditOther        = "other"
)

var auditGroups = []struct {
	name     string
	prefixes []string
}{
	{"contract", []string{"contract."}},
	{"pricing", []string{"pricing_policy.", "pricing_template.", "pricing_authority.", "charge_binding.", "charge_link."}},
	{"charge", []string{"financial_charge.", "financial_request_permission.", "financial_permission.", "financial_policy.", "financial_authority.", "claim."}},
	{"closing", []string{"closing.", "bill_run.", "issuance_draft."}},
	{"organization", []string{"organization.", "relationship.", "view_group."}},
	{"access", []string{"access.", "identity.", "bulk_revocation.", "target_list.", "service."}},
	{"sources", []string{"onboarding.", "intake.", "input.", "normalization.", "connectors.", "reconciliation."}},
}

var auditParams = map[string]bool{"group": true, "actor": true, "from": true, "to": true, "before": true, "limit": true}

type auditEntry struct {
	Sequence   uint64 `json:"sequence"`
	At         string `json:"at"`
	Actor      string `json:"actor"`
	ActorName  string `json:"actor_name"`
	Path       string `json:"path"`
	Command    string `json:"command"`
	Group      string `json:"group"`
	Target     string `json:"target"`
	TargetName string `json:"target_name"`
	Outcome    string `json:"outcome"`
	Replay     bool   `json:"replay"`
}

type auditPage struct {
	Schema         int          `json:"schema"`
	ReadOnly       bool         `json:"read_only"`
	Now            string       `json:"now"`
	RetentionHours int          `json:"retention_hours"`
	RetainedFrom   string       `json:"retained_from"`
	Entries        []auditEntry `json:"entries"`
	Next           string       `json:"next"`
	ScanStopped    bool         `json:"scan_stopped"`
	ScanBudget     int          `json:"scan_budget"`
	Actors         []namedRow   `json:"actors"`
	Groups         []string     `json:"groups"`
}

type auditQuery struct {
	group  string
	actor  string
	from   time.Time
	to     time.Time
	before uint64
	limit  int
}

type auditJournal interface {
	Journal(after uint64, limit int) []commands.Record
	JournalStart() uint64
}

func auditGroup(command string) string {
	for _, g := range auditGroups {
		for _, p := range g.prefixes {
			if strings.HasPrefix(command, p) {
				return g.name
			}
		}
	}
	return auditOther
}

func auditGroupNames() []string {
	out := make([]string, 0, len(auditGroups)+1)
	for _, g := range auditGroups {
		out = append(out, g.name)
	}
	return append(out, auditOther)
}

func auditInstant(raw string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, raw)
	return t, err == nil
}

func parseAuditQuery(r *http.Request) (auditQuery, bool) {
	q := r.URL.Query()
	out := auditQuery{limit: auditDefaultLimit}
	for name, values := range q {
		if !auditParams[name] || len(values) != 1 || values[0] == "" {
			return out, false
		}
	}
	if g := q.Get("group"); g != "" {
		known := false
		for _, name := range auditGroupNames() {
			known = known || name == g
		}
		if !known {
			return out, false
		}
		out.group = g
	}
	if a := q.Get("actor"); a != "" {
		if !auditID(a) {
			return out, false
		}
		out.actor = a
	}
	var ok bool
	if raw := q.Get("from"); raw != "" {
		if out.from, ok = auditInstant(raw); !ok {
			return out, false
		}
	}
	if raw := q.Get("to"); raw != "" {
		if out.to, ok = auditInstant(raw); !ok {
			return out, false
		}
	}
	if !out.from.IsZero() && !out.to.IsZero() && !out.from.Before(out.to) {
		return out, false
	}
	if raw := q.Get("before"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || n < 1 || strconv.FormatUint(n, 10) != raw {
			return out, false
		}
		out.before = n
	}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > auditMaxLimit || strconv.Itoa(n) != raw {
			return out, false
		}
		out.limit = n
	}
	return out, true
}

func auditID(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == ':' || c == '-') {
			return false
		}
	}
	return true
}

func auditReaches(j auditJournal, seq uint64) bool { return len(j.Journal(seq-1, 1)) > 0 }

func auditLast(j auditJournal) (uint64, uint64, bool) {
	first := j.JournalStart()
	if first == 0 || !auditReaches(j, first) {
		return 0, 0, false
	}
	lo, hi := first, first+1
	for step := uint64(2); auditReaches(j, hi); step *= 2 {
		lo, hi = hi, first+step
	}
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		if auditReaches(j, mid) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return first, lo, true
}

func auditMatch(rec commands.Record, workspace string, mutating map[string]bool, q auditQuery) bool {
	switch {
	case rec.Workspace != workspace || !mutating[rec.Command]:
		return false
	case q.group != "" && auditGroup(rec.Command) != q.group:
		return false
	case q.actor != "" && rec.User != q.actor:
		return false
	case !q.from.IsZero() && rec.At.Before(q.from):
		return false
	case !q.to.IsZero() && !rec.At.Before(q.to):
		return false
	}
	return true
}

type auditScan struct {
	records []commands.Record
	next    uint64
	stopped bool
}

func scanAudit(j auditJournal, workspace string, mutating map[string]bool, q auditQuery) auditScan {
	out := auditScan{}
	first, last, ok := auditLast(j)
	if !ok {
		return out
	}
	hi := last
	if q.before != 0 {
		if q.before <= first {
			return out
		}
		hi = min(last, q.before-1)
	}
	examined := 0
	for hi >= first {
		lo := first
		if hi-first+1 > auditWindow {
			lo = hi - auditWindow + 1
		}
		window := j.Journal(lo-1, int(hi-lo+1))
		for i := len(window) - 1; i >= 0; i-- {
			rec := window[i]
			if rec.Sequence > hi || rec.Sequence < lo {
				continue
			}
			examined++
			if auditMatch(rec, workspace, mutating, q) {
				out.records = append(out.records, rec)
				if len(out.records) == q.limit {
					if rec.Sequence > first {
						out.next = rec.Sequence
					}
					return out
				}
			}
			if examined >= auditScanBudget {
				if rec.Sequence > first {
					out.next, out.stopped = rec.Sequence, true
				}
				return out
			}
		}
		if lo == first {
			break
		}
		hi = lo - 1
	}
	return out
}

func auditRetainedFrom(j auditJournal) string {
	first := j.JournalStart()
	if first == 0 {
		return ""
	}
	if head := j.Journal(first-1, 1); len(head) == 1 {
		return stampIf(head[0].At)
	}
	return ""
}

func (s *Server) auditNames(ws string) (map[string]string, []namedRow) {
	contracts := map[string]string{}
	for _, m := range s.workspaceContracts(ws) {
		contracts[m.id] = m.name
	}
	actors := []namedRow{}
	if ws == s.bootWorkspace {
		for user, p := range s.dir.people {
			actors = append(actors, namedRow{ID: user, Name: p.login})
		}
	}
	sort.Slice(actors, func(a, b int) bool {
		if actors[a].Name != actors[b].Name {
			return actors[a].Name < actors[b].Name
		}
		return actors[a].ID < actors[b].ID
	})
	return contracts, actors
}

func (s *Server) readCommandHistory(w http.ResponseWriter, r *http.Request) {
	request := r.Header.Get("X-Request-Id")
	s.domain.RLock()
	defer s.domain.RUnlock()
	_, answer, ok := s.admitted(w, r)
	if !ok {
		return
	}
	q, ok := parseAuditQuery(r)
	if !ok {
		failCode(w, commands.InvalidRequest, request)
		return
	}
	ws := answer.Workspace()
	scan := scanAudit(s.commands, ws, s.mutating, q)
	contracts, actors := s.auditNames(ws)
	people := map[string]string{}
	for _, a := range actors {
		people[a.ID] = a.Name
	}
	page := auditPage{Schema: 1, ReadOnly: true, Now: stamp(s.clock()), RetentionHours: int(s.cfg.Commands.Retention / time.Hour), RetainedFrom: auditRetainedFrom(s.commands),
		Entries: make([]auditEntry, 0, len(scan.records)), ScanStopped: scan.stopped, ScanBudget: auditScanBudget, Actors: actors, Groups: auditGroupNames()}
	if scan.next != 0 {
		page.Next = strconv.FormatUint(scan.next, 10)
	}
	for _, rec := range scan.records {
		target, name := rec.Target, ""
		if target == commands.Marker {
			target = ""
		}
		if target != "" {
			if name = contracts[target]; name == "" {
				name = s.orgLabel(ws, target)
			}
		}
		path := rec.Client
		if path == commands.Marker {
			path = ""
		}
		page.Entries = append(page.Entries, auditEntry{Sequence: rec.Sequence, At: stampIf(rec.At), Actor: rec.User, ActorName: people[rec.User], Path: path,
			Command: rec.Command, Group: auditGroup(rec.Command), Target: target, TargetName: name, Outcome: rec.Outcome, Replay: rec.Replay})
	}
	writeJSON(w, http.StatusOK, request, page)
}

func auditReadPath() map[string]any {
	text := map[string]any{"type": "string", "pattern": "^[A-Za-z0-9._:-]{1,128}$"}
	instant := map[string]any{"type": "string", "format": "date-time"}
	params := []any{
		map[string]any{"name": "group", "in": "query", "schema": map[string]any{"type": "string", "enum": auditGroupNames()}},
		map[string]any{"name": "actor", "in": "query", "schema": text},
		map[string]any{"name": "from", "in": "query", "schema": instant, "description": "inclusive"},
		map[string]any{"name": "to", "in": "query", "schema": instant, "description": "exclusive; after from"},
		map[string]any{"name": "before", "in": "query", "schema": map[string]any{"type": "string", "pattern": "^[1-9][0-9]{0,19}$"}},
		map[string]any{"name": "limit", "in": "query", "schema": map[string]any{"type": "integer", "minimum": 1, "maximum": auditMaxLimit, "default": auditDefaultLimit}},
	}
	return map[string]any{"get": map[string]any{"operationId": "history.commands", "x-action": string(gate.AdministerInstallation), "x-kind": gate.InstallationKind,
		"parameters": params, "x-session": true, "x-csrf": true,
		"x-query":         "each parameter at most once and non-empty; any other parameter, a repeat or a bad value is 422 invalid_request",
		"x-scope":         "the session's workspace only; registered mutating commands only; no parameter names a workspace",
		"x-order":         "newest first by journal sequence",
		"x-detail-bounds": "pages of at most 100 entries; one request examines at most scan_budget journal records; next is the sequence to pass as before; scan_stopped is true when the budget ran out before the page filled",
		"x-redacted":      "payload digest, request id, operation id, field values, rationale and workspace are not returned",
		"x-retention":     "the command journal is in memory, kept for retention_hours and cleared on restart",
		"responses": map[string]any{"200": map[string]any{"description": "entries with sequence, at, actor, actor_name, path, command, group, target, target_name, outcome and replay; next, scan_stopped, scan_budget, retained_from, retention_hours, actors and groups"},
			"401": readCodes(readError(commands.Unauthenticated), string(commands.Unauthenticated)),
			"403": readCodes(readError(commands.PermissionDenied), CodeCSRF, string(commands.PermissionDenied)),
			"422": readCodes(readError(commands.InvalidRequest), string(commands.InvalidRequest)),
			"503": readCodes(readError(commands.AuthorityUnavailable), string(commands.AuthorityUnavailable))}}}
}
